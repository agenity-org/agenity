// Package safety looks a project through for what is not safe: known vulnerabilities of its libraries, secrets, and insecure
// code. It also counts what its source is like. docs/adr/0046-each-change-is-looked-through.md.
//
// It knows nothing of rounds and boxes: whoever calls it runs the programs where they belong (Place) and tells the agents.
package safety

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Program is one that Agenity fetches from the release page of its maker and takes only with the sum below. Agenity starts it and passes it on to nobody.
type Program struct {
	Name, Version string
	From          string               // the folder of its release
	Files         map[string][2]string // for each kind of computer the file there and its sha256
	Packed        string               // its name in a .tar.gz, "" for a file that is the program itself
}

func (p Program) server() string { return strings.Split(p.From, "/")[2] }

// Programs are those in a folder of Agenity.
type Programs struct {
	Dir string
	// From is another folder that has the files, for an installation without a way to the release pages and for tests. The sums hold there too.
	From string

	mu    sync.Mutex
	locks map[string]*sync.Mutex
	gets  Fetches // by the folder
}

// takes is how long it may take to fetch one, and mostProgram how much it may have.
const (
	takes       = 10 * time.Minute
	mostProgram = 400 << 20
)

// Path is where a program for a kind of computer lies ("linux", "arm64"). The first time it is fetched.
func (p *Programs) Path(ctx context.Context, its Program, system, processor string) (string, error) {
	name := its.Name
	file, known := its.Files[system+"/"+processor]
	if !known {
		return "", fmt.Errorf("there is no %s for %s on %s", name, system, processor)
	}
	folder := filepath.Join(p.Dir, name+"-"+its.Version+"-"+system+"-"+processor)
	at := filepath.Join(folder, name)
	if is, err := os.Stat(at); err == nil && is.Mode().IsRegular() {
		return at, nil
	}
	g := p.gets.Begin(folder, takes, func(ctx context.Context) error {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		if err := p.fetch(ctx, its, file, at); err != nil {
			return fmt.Errorf("%s could not be fetched from %s: %w", name, its.server(), err)
		}
		p.sweep(its, folder)
		return nil
	})
	select {
	case <-g.Over:
		return at, g.Err
	case <-ctx.Done():
		return "", fmt.Errorf("%s is still being fetched from %s", name, its.server())
	}
}

// Fetches are what somebody fetches just now, each thing once.
type Fetches struct {
	mu   sync.Mutex
	gets map[string]*Fetch
}

// Fetch is one of them. Over is closed when it has ended, with Err.
type Fetch struct {
	Over chan struct{}
	Err  error

	ended time.Time
}

// Begin begins to fetch something, unless somebody does already or it went wrong just now. It goes on when whoever asked has gone.
func (f *Fetches) Begin(what string, most time.Duration, fetch func(context.Context) error) *Fetch {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gets == nil {
		f.gets = map[string]*Fetch{}
	}
	if g := f.gets[what]; g != nil && !g.again() {
		return g
	}
	g := &Fetch{Over: make(chan struct{})}
	f.gets[what] = g
	go g.runs(most, fetch)
	return g
}

// again says that it is over, and that somebody can begin once more. A server that is down is not asked all the time.
func (g *Fetch) again() bool {
	select {
	case <-g.Over:
		return g.Err == nil || time.Since(g.ended) > time.Minute
	default:
		return false
	}
}

func (g *Fetch) runs(most time.Duration, fetch func(context.Context) error) {
	defer close(g.Over)
	ctx, cancel := context.WithTimeout(context.Background(), most)
	defer cancel()
	if g.Err = fetch(ctx); g.Err != nil {
		fmt.Fprintf(os.Stderr, "safety: %v\n", g.Err)
	}
	g.ended = time.Now()
}

// Here is Path for this computer.
func (p *Programs) Here(ctx context.Context, its Program) (string, error) {
	return p.Path(ctx, its, runtime.GOOS, runtime.GOARCH)
}

// Packed is a program as a box takes it: a .tar.zst that has it in BinFolder. It is packed once.
func (p *Programs) Packed(ctx context.Context, its Program, processor string) (string, error) {
	plain, err := p.Path(ctx, its, "linux", processor)
	if err != nil {
		return "", err
	}
	at := plain + ".tar.zst"
	defer p.lock(at)()
	if _, err := os.Stat(at); err == nil {
		return at, nil
	}
	from, err := os.Open(plain)
	if err != nil {
		return "", err
	}
	defer from.Close()
	is, err := from.Stat()
	if err != nil {
		return "", err
	}
	return at, Wholly(at, 0o644, func(to io.Writer) error {
		pack, err := NewPack(to)
		if err != nil {
			return err
		}
		err = pack.Add(BinFolder+"/"+its.Name, 0o755, is.Size(), from)
		return errors.Join(err, pack.Close())
	})
}

func (p *Programs) lock(what string) (unlock func()) {
	p.mu.Lock()
	if p.locks == nil {
		p.locks = map[string]*sync.Mutex{}
	}
	one := p.locks[what]
	if one == nil {
		one = &sync.Mutex{}
		p.locks[what] = one
	}
	p.mu.Unlock()
	one.Lock()
	return one.Unlock
}

// sweep takes the older versions of a program away.
func (p *Programs) sweep(its Program, but string) {
	kind := but[len(filepath.Join(p.Dir, its.Name+"-"+its.Version)):]
	old, _ := filepath.Glob(filepath.Join(p.Dir, its.Name+"-*"+kind))
	for _, one := range old {
		if _, err := os.Stat(filepath.Join(one, its.Name)); one != but && err == nil { // else it is of a program whose name begins like this one
			_ = os.RemoveAll(one)
		}
	}
}

func (p *Programs) fetch(ctx context.Context, its Program, file [2]string, to string) error {
	var body io.ReadCloser
	if p.From != "" {
		f, err := os.Open(filepath.Join(p.From, file[0]))
		if err != nil {
			return err
		}
		body = f
	} else {
		res, err := Get(ctx, its.From+file[0], "")
		if err != nil {
			return err
		}
		body = res.Body
	}
	defer body.Close()
	return Wholly(to, 0o755, func(out io.Writer) error {
		sum := sha256.New()
		from := io.TeeReader(io.LimitReader(body, mostProgram), sum)
		var err error
		if its.Packed == "" {
			_, err = io.Copy(out, from)
		} else {
			err = takeOut(from, its.Packed, out)
		}
		if err == nil { // what stands behind it belongs to the sum too
			_, err = io.Copy(io.Discard, from)
		}
		if err != nil {
			return err
		}
		if hex.EncodeToString(sum.Sum(nil)) != file[1] {
			return errors.New("what came has another checksum, so it was thrown away")
		}
		return nil
	})
}

func takeOut(from io.Reader, name string, out io.Writer) error {
	plain, err := gzip.NewReader(from)
	if err != nil {
		return err
	}
	for files := tar.NewReader(io.LimitReader(plain, mostProgram)); ; {
		f, err := files.Next()
		if err != nil {
			return fmt.Errorf("the archive has no program in it: %w", err)
		}
		if filepath.Base(f.Name) == name && f.Typeflag == tar.TypeReg {
			_, err = io.Copy(out, files)
			return err
		}
	}
}

// Get asks for an address. known is the tag of what is here already: then the answer can be 304.
func Get(ctx context.Context, address, known string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	if known != "" {
		req.Header.Set("If-None-Match", known)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, NotReached(err)
	}
	if res.StatusCode != http.StatusOK && (known == "" || res.StatusCode != http.StatusNotModified) {
		_ = res.Body.Close()
		return nil, fmt.Errorf("the server said %s", res.Status)
	}
	return res, nil
}

// NotReached is an error of net/http with the host and the reason alone. It has the whole address otherwise, and the one that a
// release page sends on to is signed: over 600 letters, and good for whoever reads them, for a while.
func NotReached(err error) error {
	if asked := (*url.Error)(nil); errors.As(err, &asked) {
		return &notReached{asked}
	}
	return err
}

type notReached struct{ asked *url.Error }

func (e *notReached) Unwrap() error { return e.asked.Err }

var query = regexp.MustCompile(`\?[^\s"]+`)

func (e *notReached) Error() string {
	why := query.ReplaceAllString(e.asked.Err.Error(), "")
	if at, err := url.Parse(e.asked.URL); err == nil && at.Host != "" {
		return at.Host + ": " + why
	}
	return why
}

// Wholly writes a file that is there only when all of it is right.
func Wholly(at string, mode os.FileMode, write func(io.Writer) error) error {
	part, err := os.CreateTemp(filepath.Dir(at), ".part-")
	if err != nil {
		return err
	}
	defer os.Remove(part.Name()) // it is not there any more when all went well
	if err := errors.Join(write(part), part.Chmod(mode), part.Close()); err != nil {
		return err
	}
	return os.Rename(part.Name(), at)
}

// Pack is a .tar.zst that a box takes.
type Pack struct {
	small *zstd.Encoder
	all   *tar.Writer
	has   map[string]bool // the folders that are in it
}

// NewPack begins one.
func NewPack(to io.Writer) (*Pack, error) {
	small, err := zstd.NewWriter(to, zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		return nil, err
	}
	return &Pack{small: small, all: tar.NewWriter(small), has: map[string]bool{}}, nil
}

// Add puts a file in. Its name has slashes and begins with none; the folders on the way to it come first.
func (p *Pack) Add(name string, mode int64, size int64, from io.Reader) error {
	var above []string
	for at := name; ; {
		if at = slashDir(at); at == "." || p.has[at] {
			break
		}
		p.has[at] = true
		above = append(above, at)
	}
	for _, dir := range slices.Backward(above) {
		if err := p.all.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: dir, Mode: 0o755}); err != nil {
			return err
		}
	}
	if err := p.all.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Mode: mode, Size: size, ModTime: time.Unix(1, 0)}); err != nil {
		return err
	}
	_, err := io.CopyN(p.all, from, size)
	return err
}

// Close ends it.
func (p *Pack) Close() error { return errors.Join(p.all.Close(), p.small.Close()) }
