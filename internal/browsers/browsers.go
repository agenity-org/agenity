// Package browsers keeps the browsers that the tests of a project drive, each in the version that the lock file of the
// project names. Agenity fetches them itself, so the code of a change needs no way to where they lie.
// docs/adr/0058-a-browser-for-the-checks.md.
//
// It knows Playwright and its Chromium.
package browsers

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/md5" //nolint:gosec // the sum that the store of Google publishes; it finds a broken file and is no proof of its maker
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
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
	// Where they come from. Tests change it.
	From Sources
	// Free is how many bytes the disk of a folder has free. Nil for what the system says; tests change it.
	Free func(folder string) (int64, error)
}

// NoRoom is why one was not fetched: too little would be left for all else.
type NoRoom struct{ Needs, Free int64 } // in bytes

func (n *NoRoom) Error() string {
	return fmt.Sprintf("the disk has %s free, and it needs %s. %s more stay free for all else", gb(n.Free), gb(n.Needs), gb(staysFree))
}

func gb(bytes int64) string { return fmt.Sprintf("%.1f GB", float64(bytes)/(1<<30)) }

// Sources are the only addresses that anything is fetched from, also when one of them sends on to another.
type Sources struct {
	Packages string   // the registry of npm
	Google   []string // Chrome for Testing, by its version
	Builds   []string // what Playwright builds itself, by its number
}

var usual = Sources{
	Packages: "https://registry.npmjs.org/",
	Google:   []string{"https://storage.googleapis.com/chrome-for-testing-public/", "https://cdn.playwright.dev/builds/cft/"},
	Builds:   []string{"https://playwright.download.prss.microsoft.com/dbazure/download/playwright/", "https://cdn.playwright.dev/dbazure/download/playwright/"},
}

// Hosts are those that Agenity itself has to reach for it. The second address of each kind is asked only when the first fails.
const Hosts = "registry.npmjs.org, storage.googleapis.com and playwright.download.prss.microsoft.com"

const (
	takes       = 15 * time.Minute
	mostPackage = 64 << 20
	mostPacked  = 1 << 30
	mostFiles   = 4 << 30
	again       = time.Minute         // after which one that failed is tried once more
	unused      = 30 * 24 * time.Hour // after which one that no round has wanted goes
	idle        = 24 * time.Hour      // the same, where the disk has no room for another one
	left        = time.Hour           // after which nobody works any more on one that is half there
	staysFree   = 1 << 30             // on the disk, which holds all that Agenity keeps
	unpacked    = 3                   // times as much as what is fetched: it unpacks to 2.2 times that, and what is fetched lies beside it
	complete    = "INSTALLATION_COMPLETE"
)

// ─── which one ───────────────────────────────────────────────────

// LockFiles are those that name the version, as patterns for git.
var LockFiles = []string{":(glob)**/package-lock.json", ":(glob)**/npm-shrinkwrap.json", ":(glob)**/pnpm-lock.yaml", ":(glob)**/yarn.lock", ":(glob)**/bun.lock"}

var (
	aVersion = regexp.MustCompile(`^\d{1,4}\.\d{1,4}\.\d{1,4}$`)
	named    = regexp.MustCompile(`\bplaywright-core@(?:npm:)?(\d{1,4}\.\d{1,4}\.\d{1,4})\b`)
)

// Wanted is the version of Playwright that a lock file names, "" for none.
func Wanted(name string, text []byte) string {
	if !strings.HasSuffix(name, ".json") {
		if is := named.FindSubmatch(text); is != nil {
			return string(is[1])
		}
		return ""
	}
	var lock struct {
		Packages map[string]struct{ Version string }
	}
	if !bytes.Contains(text, []byte(`playwright-core"`)) || json.Unmarshal(text, &lock) != nil {
		return ""
	}
	for at, its := range lock.Packages {
		if (at == "node_modules/playwright-core" || strings.HasSuffix(at, "/node_modules/playwright-core")) && aVersion.MatchString(its.Version) {
			return its.Version
		}
	}
	return ""
}

// Near is the version that a lock file at the top of a folder names, or one in a folder right below it, "" for none. It
// is for a quick look into what somebody else writes, and runs nothing there.
func Near(folder string) string {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return ""
	}
	defer root.Close()
	folders := []string{"."}
	all, _ := fs.ReadDir(root.FS(), ".")
	for _, one := range all {
		if one.IsDir() && one.Name() != "node_modules" {
			folders = append(folders, one.Name())
		}
	}
	for _, folder := range folders {
		for _, pattern := range LockFiles {
			name := path.Join(folder, path.Base(pattern))
			file, err := root.OpenFile(name, os.O_RDONLY|unix.O_NONBLOCK, 0) // a pipe that has this name holds up nobody
			if err != nil {
				continue
			}
			var text []byte
			if is, err := file.Stat(); err == nil && is.Mode().IsRegular() {
				text, _ = io.ReadAll(io.LimitReader(file, mostPackage))
			}
			_ = file.Close()
			if version := Wanted(name, text); version != "" {
				return version
			}
		}
	}
	return ""
}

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

// Folder is where Playwright of this version finds its browsers (PLAYWRIGHT_BROWSERS_PATH) on such a processor (amd64 or
// arm64), here is false when they have to be fetched first.
func (k *Kept) Folder(version, processor string) (folder string, here bool) {
	folder = filepath.Join(k.Dir, "playwright-"+version+"-"+processor)
	_, err := os.Stat(filepath.Join(folder, complete))
	return folder, err == nil
}

// Playwright is that folder, with all in it. The first time it is fetched, once for all who ask, and it goes on when
// whoever asked has gone.
func (k *Kept) Playwright(ctx context.Context, version, processor string) (string, error) {
	if !aVersion.MatchString(version) {
		return "", fmt.Errorf("%q is no version of Playwright", version)
	}
	if placeOf[processor] == "" {
		return "", fmt.Errorf("there is no Chromium for the processor %q", processor)
	}
	folder, here := k.Folder(version, processor)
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
			if g.err = k.fetches(ctx, version, processor, folder); g.err != nil {
				fmt.Fprintf(os.Stderr, "browsers: Chromium for Playwright %s: %v\n", version, g.err)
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

// sweep takes away what no round has wanted for so long, and what somebody left who was ended in the middle.
func (k *Kept) sweep(unused time.Duration) {
	all, _ := filepath.Glob(filepath.Join(k.Dir, "playwright-*"))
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
func (k *Kept) room(ctx context.Context, parts []part) (over func(), err error) {
	needs := int64(0)
	for _, one := range parts {
		// What its server does not say is looked at once it is here.
		if answer, err := k.opens(ctx, http.MethodHead, k.addresses(one.from[0])[0], k.allowed()); err == nil {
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

func (k *Kept) fetches(ctx context.Context, version, processor, folder string) error {
	k.sweep(unused)
	if err := os.MkdirAll(k.Dir, 0o755); err != nil {
		return err
	}
	parts, err := k.parts(ctx, version, processor)
	if err != nil {
		return err
	}
	over, err := k.room(ctx, parts)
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
		if err := k.part(ctx, one, filepath.Join(work, one.folder)); err != nil {
			return fmt.Errorf("%s: %w", one.folder, err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, complete), nil, 0o644); err != nil {
		return err
	}
	return os.Rename(work, folder)
}

// ─── what Playwright of this version names ───────────────────────

// part is one thing to fetch.
type part struct {
	folder string   // as Playwright looks for it
	from   []string // the same file at several places
}

var kinds = []struct {
	name, folder string
	is           *regexp.Regexp // its file
}{
	{"chromium", "chromium-", regexp.MustCompile(`^(?:(?:linux64|linux-arm64)/chrome|builds/chromium/%s/chromium)-linux(?:64|-arm64)?\.zip$`)},
	{"chromium-headless-shell", "chromium_headless_shell-", regexp.MustCompile(`^(?:(?:linux64|linux-arm64)/chrome|builds/chromium/%s/chromium)-headless-shell-linux(?:64|-arm64)?\.zip$`)},
	{"ffmpeg", "ffmpeg-", regexp.MustCompile(`^builds/ffmpeg/%s/ffmpeg-linux(?:-arm64)?\.zip$`)},
}

// placeOf is the name that Playwright has for a Linux with such a processor. The files are the same for every Linux.
var placeOf = map[string]string{"amd64": "ubuntu22.04-x64", "arm64": "ubuntu22.04-arm64"}

// parts reads out of the package of Playwright what it would fetch itself: the numbers stand in a file of their own,
// the addresses in its program, which is read and not run. The package has a sum in the registry.
func (k *Kept) parts(ctx context.Context, version, processor string) ([]part, error) {
	registry := cmp.Or(k.From.Packages, usual.Packages)
	about, err := k.reads(ctx, registry+"playwright-core/"+version, []string{registry})
	if err != nil {
		return nil, err
	}
	var is struct{ Dist struct{ Integrity string } }
	if err := json.Unmarshal(about, &is); err != nil {
		return nil, err
	}
	sum, has := strings.CutPrefix(is.Dist.Integrity, "sha512-")
	if !has {
		return nil, errors.New("the registry gives no sum for playwright-core " + version)
	}
	packed, err := k.reads(ctx, registry+"playwright-core/-/playwright-core-"+version+".tgz", []string{registry})
	if err != nil {
		return nil, err
	}
	if got := sha512.Sum512(packed); base64.StdEncoding.EncodeToString(got[:]) != sum {
		return nil, errors.New("playwright-core " + version + " is not what the registry says: its sum is another one")
	}
	return partsOf(packed, placeOf[processor])
}

func partsOf(packed []byte, place string) (all []part, err error) {
	unzipped, err := gzip.NewReader(bytes.NewReader(packed))
	if err != nil {
		return nil, err
	}
	var list struct {
		Browsers []struct {
			Name, Revision, BrowserVersion string
			RevisionOverrides              map[string]string
		}
	}
	address := regexp.MustCompile(`["']` + regexp.QuoteMeta(place) + `["']:\s*(?:cftUrl\()?["']([^"'\n]+)["']`)
	named := map[string]string{} // by the kind
	files := tar.NewReader(io.LimitReader(unzipped, 4*mostPackage))
	for {
		head, err := files.Next()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, err
		}
		if head.Name == "package/browsers.json" {
			if err := json.NewDecoder(files).Decode(&list); err != nil {
				return nil, err
			}
			continue
		}
		if !strings.HasPrefix(head.Name, "package/lib/") || !strings.HasSuffix(head.Name, ".js") {
			continue
		}
		text, err := io.ReadAll(files)
		if err != nil {
			return nil, err
		}
		for _, is := range address.FindAllSubmatch(text, -1) {
			for _, kind := range kinds {
				if named[kind.name] == "" && kind.is.Match(is[1]) {
					named[kind.name] = string(is[1])
				}
			}
		}
	}
	number := func(name string) (revision, version string) {
		for _, one := range list.Browsers {
			if one.Name == name {
				return cmp.Or(one.RevisionOverrides[place], one.Revision), one.BrowserVersion
			}
		}
		return "", ""
	}
	for _, kind := range kinds {
		revision, version := number(kind.name)
		if revision == "" && kind.name == "chromium-headless-shell" { // it had no line of its own before 1.51
			revision, version = number("chromium")
		}
		file := named[kind.name]
		if file == "" && kind.name == "chromium-headless-shell" { // it came with 1.49
			continue
		}
		if file == "" || !regexp.MustCompile(`^\d+$`).MatchString(revision) {
			return nil, fmt.Errorf("this version of Playwright does not say in a way that Agenity knows where its %s lies", kind.name)
		}
		one := part{folder: kind.folder + revision}
		if strings.HasPrefix(file, "builds/") {
			one.from = []string{"builds " + fmt.Sprintf(file, revision)}
		} else if regexp.MustCompile(`^\d+(\.\d+){3}$`).MatchString(version) {
			one.from = []string{"google " + version + "/" + file}
		} else {
			return nil, fmt.Errorf("this version of Playwright names no version of its %s", kind.name)
		}
		all = append(all, one)
	}
	return all, nil
}

// addresses are all where a file lies.
func (k *Kept) addresses(file string) (all []string) {
	kind, name, _ := strings.Cut(file, " ")
	from := k.From.Builds
	if from == nil {
		from = usual.Builds
	}
	if kind == "google" {
		if from = k.From.Google; from == nil {
			from = usual.Google
		}
	}
	for _, one := range from {
		all = append(all, one+name)
	}
	return all
}

func (k *Kept) allowed() []string {
	from := k.From
	if from.Packages == "" {
		from = usual
	}
	return slices.Concat(from.Google, from.Builds)
}

// ─── fetching ────────────────────────────────────────────────────

// opens asks for an address. It follows no way that leads out of the allowed ones.
func (k *Kept) opens(ctx context.Context, method, address string, allowed []string) (*http.Response, error) {
	client := http.Client{}
	if k.Client != nil {
		client = *k.Client
	}
	client.CheckRedirect = func(next *http.Request, before []*http.Request) error {
		to := next.URL.String()
		if len(before) > 5 || strings.Contains(next.URL.Path, "/../") || !slices.ContainsFunc(allowed, func(from string) bool { return strings.HasPrefix(to, from) }) {
			return fmt.Errorf("it sends on to %s, where nothing is fetched from", next.URL.Host)
		}
		return nil
	}
	ask, err := http.NewRequestWithContext(ctx, method, address, nil)
	if err != nil {
		return nil, err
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
func (k *Kept) part(ctx context.Context, one part, to string) (err error) {
	for _, file := range one.from {
		for _, address := range k.addresses(file) {
			var fault error
			if fault = k.zipped(ctx, address, to); fault == nil {
				return nil
			}
			_ = os.RemoveAll(to)
			if no := (*NoRoom)(nil); errors.As(fault, &no) {
				return no // it is as large from anywhere else
			}
			err = errors.Join(err, fault)
		}
	}
	return err
}

func (k *Kept) zipped(ctx context.Context, address, to string) error {
	answer, err := k.opens(ctx, http.MethodGet, address, k.allowed())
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
	sum := md5.New() //nolint:gosec // see the import
	size, err := io.Copy(io.MultiWriter(file, sum), io.LimitReader(answer.Body, mostPacked+1))
	switch {
	case err != nil:
		return err
	case size > mostPacked:
		return errors.New("it is larger than any browser was")
	case answer.ContentLength < 0 || size != answer.ContentLength:
		return fmt.Errorf("%d bytes came of %d", size, answer.ContentLength)
	}
	for _, line := range answer.Header.Values("X-Goog-Hash") {
		for said := range strings.SplitSeq(line, ",") {
			if want, is := strings.CutPrefix(strings.TrimSpace(said), "md5="); is && want != base64.StdEncoding.EncodeToString(sum.Sum(nil)) {
				return errors.New("its sum is another one than its server says")
			}
		}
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
	return os.WriteFile(filepath.Join(to, complete), nil, 0o644) // as Playwright marks it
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
