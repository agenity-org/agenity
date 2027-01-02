// Package browsers keeps the browsers that the tests of a project drive, each in the version that a file of the project
// names. Agenity fetches them itself, so the code of a change needs no way to where they lie.
// docs/adr/0058-a-browser-for-the-checks.md.
//
// Which files they are, and how a project names a version, says the tool that was chosen for it: see Tool and
// docs/adr/0104-the-browser-for-tests-is-a-connector.md.
package browsers

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/md5" //nolint:gosec // the sum that some stores publish; it finds a broken file and is no proof of its maker
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// Kept are those in a folder of Agenity.
type Kept struct {
	Dir    string
	Client *http.Client // nil for the usual one, which takes the proxy of the environment
	// Free is how many bytes the disk of a folder has free. Nil for what the system says; tests change it.
	Free func(folder string) (int64, error)
}

// NoRoom is why one was not fetched: too little would be left for all else.
type NoRoom struct{ Needs, Free int64 } // in bytes

func (n *NoRoom) Error() string {
	return fmt.Sprintf("the disk has %s free, and it needs %s. %s more stay free for all else", gb(n.Free), gb(n.Needs), gb(staysFree))
}

func gb(bytes int64) string { return fmt.Sprintf("%.1f GB", float64(bytes)/(1<<30)) }

const (
	takes       = 15 * time.Minute
	mostPackage = 64 << 20
	mostPacked  = 1 << 30
	mostFiles   = 4 << 30
	mostParts   = 20
	again       = time.Minute         // after which one that failed is tried once more
	unused      = 30 * 24 * time.Hour // after which one that no round has wanted goes
	idle        = 24 * time.Hour      // the same, where the disk has no room for another one
	left        = time.Hour           // after which nobody works any more on one that is half there
	staysFree   = 1 << 30             // on the disk, which holds all that Agenity keeps
	unpacked    = 3                   // times as much as what is fetched: it unpacks to 2.2 times that, and what is fetched lies beside it
	// complete is an empty file in the folder of a version, and in that of each of its parts: some tools look there whether all of it came.
	complete = "INSTALLATION_COMPLETE"
)

// ─── the folder ──────────────────────────────────────────────────

var getting = struct {
	sync.Mutex
	all      map[string]*get
	promised map[string]int64 // by the folder: what those that are being fetched may still take
}{all: map[string]*get{}, promised: map[string]int64{}}

// half is how a folder begins in which one is being fetched.
const half = ".fetching-"

type get struct {
	over  chan struct{}
	err   error
	ended time.Time
}

func (g *get) stale() bool {
	select {
	case <-g.over:
		return g.err == nil || time.Since(g.ended) > again
	default:
		return false
	}
}

// Folder is where the browser of a tool lies in this version, for such a processor (amd64 or arm64). here is false when it has to be
// fetched first. An ID has no dot, so nobody else has this folder.
func (k *Kept) Folder(by By, version, processor string) (folder string, here bool) {
	of := by.ID
	if by.Mark != "" {
		of += "." + by.Mark
	}
	folder = filepath.Join(k.Dir, of+"-"+version+"-"+processor)
	_, err := os.Stat(filepath.Join(folder, complete))
	return folder, err == nil
}

// Get is that folder, with all in it. The first time it is fetched, once for all who ask, and it goes on when whoever
// asked has gone.
func (k *Kept) Get(ctx context.Context, by By, version, processor string) (string, error) {
	if !aVersion.MatchString(version) {
		return "", fmt.Errorf("%q is no version of %s", version, by.Name)
	}
	if processor != "amd64" && processor != "arm64" {
		return "", fmt.Errorf("there is no %s for the processor %q", by.Has, processor)
	}
	folder, here := k.Folder(by, version, processor)
	if here {
		now := time.Now()
		_ = os.Chtimes(filepath.Join(folder, complete), now, now)
		return folder, nil
	}
	getting.Lock()
	g := getting.all[folder]
	if g == nil || g.stale() {
		g = &get{over: make(chan struct{})}
		getting.all[folder] = g
		go func() {
			defer close(g.over)
			ctx, end := context.WithTimeout(context.Background(), takes)
			defer end()
			if g.err = k.fetches(ctx, by, version, processor, folder); g.err != nil {
				fmt.Fprintf(os.Stderr, "browsers: %s: %v\n", by.Called(version), g.err)
			}
			g.ended = time.Now()
		}()
	}
	getting.Unlock()
	select {
	case <-g.over:
		return folder, g.err
	case <-ctx.Done():
		return "", errors.New("it is still being fetched")
	}
}

// sweep takes away what no round has wanted for so long, whoever brought it, and what somebody left who was ended in the middle.
func (k *Kept) sweep(unused time.Duration) {
	all, _ := filepath.Glob(filepath.Join(k.Dir, "*"))
	for _, one := range all {
		if is, err := os.Stat(filepath.Join(one, complete)); err == nil && time.Since(is.ModTime()) > unused {
			_ = os.RemoveAll(one)
		}
	}
	all, _ = filepath.Glob(filepath.Join(k.Dir, half+"*"))
	for _, one := range all {
		if is, err := os.Stat(one); err == nil && time.Since(is.ModTime()) > left {
			_ = os.RemoveAll(one)
		}
	}
}

// free is what the disk has for a browser, false where nobody knows.
func (k *Kept) free() (int64, bool) {
	look := k.Free
	if look == nil {
		look = func(folder string) (int64, error) {
			var is unix.Statfs_t
			err := unix.Statfs(folder, &is)
			return int64(is.Bavail) * int64(is.Bsize), err //nolint:unconvert // each system has other kinds of numbers there
		}
	}
	has, err := look(k.Dir)
	return has, err == nil
}

// room looks before anything is written whether the disk has room for what is to be fetched, and keeps it until over is called.
func (k *Kept) room(ctx context.Context, from []string, parts []File) (over func(), err error) {
	needs := int64(0)
	for _, one := range parts {
		// What its server does not say is looked at once it is here.
		if answer, err := k.opens(ctx, http.MethodHead, one.From[0], from); err == nil {
			_ = answer.Body.Close()
			needs += unpacked * max(answer.ContentLength, 0)
		}
	}
	getting.Lock()
	defer getting.Unlock()
	fits := func() bool {
		has, known := k.free()
		if known && has-getting.promised[k.Dir]-staysFree < needs {
			err = &NoRoom{Needs: needs, Free: has}
			return false
		}
		err = nil
		return true
	}
	if !fits() {
		if k.sweep(idle); !fits() {
			return nil, err
		}
	}
	getting.promised[k.Dir] += needs
	return func() {
		getting.Lock()
		defer getting.Unlock()
		getting.promised[k.Dir] -= needs
	}, nil
}

func (k *Kept) fetches(ctx context.Context, by By, version, processor, folder string) error {
	k.sweep(unused)
	if err := os.MkdirAll(k.Dir, 0o755); err != nil {
		return err
	}
	if by.Tool == nil {
		return fmt.Errorf("nobody says which files the %s is", by.Called(version))
	}
	parts, err := by.Tool.Files(ctx, func(ctx context.Context, address string) ([]byte, error) { return k.reads(ctx, address, by.From) }, version, processor)
	if err == nil {
		err = by.Usable(parts)
	}
	if err != nil {
		return err
	}
	over, err := k.room(ctx, by.From, parts)
	if err != nil {
		return err
	}
	defer over()
	work, err := os.MkdirTemp(k.Dir, half)
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	if err := os.Chmod(work, 0o755); err != nil {
		return err
	}
	for _, one := range parts {
		if err := k.part(ctx, by.From, one, filepath.Join(work, one.Folder)); err != nil {
			return fmt.Errorf("%s: %w", one.Folder, err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, complete), nil, 0o644); err != nil {
		return err
	}
	return os.Rename(work, folder)
}

var (
	aFolder = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,60}$`)
	aSum    = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// Usable says what is wrong with the files that a tool names.
func (b By) Usable(parts []File) error {
	if len(parts) == 0 || len(parts) > mostParts {
		return fmt.Errorf("%s names %d files, and not 1 to %d", b.Name, len(parts), mostParts)
	}
	for i, one := range parts {
		switch {
		case !aFolder.MatchString(one.Folder) || one.Folder == complete:
			return fmt.Errorf("%s names %q, which is no name of a folder", b.Name, one.Folder)
		case slices.ContainsFunc(parts[:i], func(o File) bool { return o.Folder == one.Folder }):
			return fmt.Errorf("%s names the folder %s twice", b.Name, one.Folder)
		case len(one.From) == 0 || len(one.From) > mostParts:
			return fmt.Errorf("%s does not say where its %s lies", b.Name, one.Folder)
		case one.SHA256 != "" && !aSum.MatchString(one.SHA256):
			return fmt.Errorf("%s gives a sum for its %s that is none", b.Name, one.Folder)
		}
		for _, address := range one.From {
			if !b.below(address) {
				return fmt.Errorf("%s names a file at %q, and its connector does not name that place", b.Name, address)
			}
			if one.SHA256 == "" && !strings.HasPrefix(address, "https://") {
				return fmt.Errorf("%s gives no sum for its %s, and the address does not begin with https, so nobody can tell whether it is the right one", b.Name, one.Folder)
			}
		}
	}
	return nil
}

// below says whether an address lies where its files do.
func (b By) below(address string) bool {
	at, err := url.Parse(address)
	return err == nil && lies(at, b.From)
}

func lies(at *url.URL, below []string) bool {
	return !strings.Contains(at.Path+"/", "/../") && slices.ContainsFunc(below, func(from string) bool { return strings.HasPrefix(at.String(), from) })
}

// ─── fetching ────────────────────────────────────────────────────

// opens asks for an address. It follows no way that leads out of the allowed ones.
func (k *Kept) opens(ctx context.Context, method, address string, allowed []string) (*http.Response, error) {
	client := http.Client{}
	if k.Client != nil {
		client = *k.Client
	}
	ask, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return nil, err
	}
	leadsOut := func(to *http.Request) bool { return !lies(to.URL, allowed) }
	if leadsOut(ask) {
		return nil, fmt.Errorf("it lies at %s, where nothing is fetched from", ask.URL.Host)
	}
	client.CheckRedirect = func(next *http.Request, before []*http.Request) error {
		if len(before) > 5 || leadsOut(next) {
			return fmt.Errorf("it sends on to %s, where nothing is fetched from", next.URL.Host)
		}
		return nil
	}
	answer, err := client.Do(ask)
	if err != nil {
		return nil, err
	}
	if answer.StatusCode != http.StatusOK {
		_ = answer.Body.Close()
		return nil, fmt.Errorf("%s answers with %s", ask.URL.Host, answer.Status)
	}
	return answer, nil
}

func (k *Kept) reads(ctx context.Context, address string, allowed []string) ([]byte, error) {
	answer, err := k.opens(ctx, http.MethodGet, address, allowed)
	if err != nil {
		return nil, err
	}
	defer answer.Body.Close()
	text, err := io.ReadAll(io.LimitReader(answer.Body, mostPackage+1))
	if err == nil && len(text) > mostPackage {
		err = errors.New("it is larger than any version of it was")
	}
	return text, err
}

// part fetches one, looks whether all of it came, and unpacks it.
func (k *Kept) part(ctx context.Context, allowed []string, one File, to string) (err error) {
	for _, address := range one.From {
		var fault error
		if fault = k.zipped(ctx, allowed, address, one.SHA256, to); fault == nil {
			return nil
		}
		_ = os.RemoveAll(to)
		if no := (*NoRoom)(nil); errors.As(fault, &no) {
			return no // it is as large from anywhere else
		}
		err = errors.Join(err, fault)
	}
	return err
}

func (k *Kept) zipped(ctx context.Context, allowed []string, address, sum, to string) error {
	answer, err := k.opens(ctx, http.MethodGet, address, allowed)
	if err != nil {
		return err
	}
	defer answer.Body.Close()
	file, err := os.CreateTemp(filepath.Dir(to), ".zip-")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	known, said := sha256.New(), md5.New() //nolint:gosec // see the import
	size, err := io.Copy(io.MultiWriter(file, known, said), io.LimitReader(answer.Body, mostPacked+1))
	switch {
	case err != nil:
		return err
	case size > mostPacked:
		return errors.New("it is larger than any browser was")
	case answer.ContentLength < 0 || size != answer.ContentLength:
		return fmt.Errorf("%d bytes came of %d", size, answer.ContentLength)
	case sum != "" && hex.EncodeToString(known.Sum(nil)) != sum:
		return errors.New("its sum is another one than was said")
	}
	if want := sumIn(answer.Header); want != "" && want != base64.StdEncoding.EncodeToString(said.Sum(nil)) {
		return errors.New("its sum is another one than its server says")
	}
	pack, err := zip.NewReader(file, size)
	if err != nil {
		return err
	}
	needs := int64(0)
	for _, one := range pack.File {
		needs += int64(min(one.UncompressedSize64, mostFiles))
	}
	if has, known := k.free(); known && has-staysFree < needs { // now it is known, and others write there too
		return &NoRoom{Needs: needs, Free: has}
	}
	return unzips(pack, to)
}

// sumIn is the sum that a store sends along with a file, such as in "X-Store-Hash: crc32c=...,md5=...", "" when it sends none.
func sumIn(header http.Header) string {
	for name, lines := range header {
		if !strings.HasSuffix(name, "-Hash") {
			continue
		}
		for _, line := range lines {
			for said := range strings.SplitSeq(line, ",") {
				if sum, is := strings.CutPrefix(strings.TrimSpace(said), "md5="); is {
					return sum
				}
			}
		}
	}
	return ""
}

// unzips lays the files out so that nobody changes them by accident. Nothing lies outside of the folder, and there are no links.
func unzips(pack *zip.Reader, to string) error {
	if err := os.Mkdir(to, 0o755); err != nil {
		return err
	}
	root, err := os.OpenRoot(to)
	if err != nil {
		return err
	}
	defer root.Close()
	left := int64(mostFiles)
	for _, file := range pack.File {
		if !filepath.IsLocal(file.Name) {
			return fmt.Errorf("%q would lie outside of its folder", file.Name)
		}
		if file.Mode().IsDir() {
			if err := root.MkdirAll(strings.TrimSuffix(file.Name, "/"), 0o755); err != nil {
				return err
			}
			continue
		}
		if !file.Mode().IsRegular() {
			return fmt.Errorf("%q is no file", file.Name)
		}
		if err := root.MkdirAll(filepath.Dir(file.Name), 0o755); err != nil {
			return err
		}
		n, err := unzip(root, file, left)
		if err != nil {
			return err
		}
		if left -= n; left <= 0 {
			return errors.New("it unpacks to more than any browser was")
		}
	}
	return os.WriteFile(filepath.Join(to, complete), nil, 0o644)
}

func unzip(root *os.Root, file *zip.File, most int64) (n int64, err error) {
	from, err := file.Open()
	if err != nil {
		return 0, err
	}
	defer from.Close()
	mode := fs.FileMode(0o444)
	if file.Mode()&0o111 != 0 {
		mode = 0o555
	}
	to, err := root.OpenFile(file.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return 0, err
	}
	n, err = io.Copy(to, io.LimitReader(from, most))
	return n, cmp.Or(err, to.Close())
}
