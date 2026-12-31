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

// The programs that look. Each is one file, fetched from the release page of its maker and taken only with the sum below. Their licences
// are open: Apache-2.0, MIT and LGPL-2.1; Agenity starts them and passes none of them on. One that is new for some days only is not taken.
const (
	Libraries = "osv-scanner" // known vulnerabilities, https://github.com/google/osv-scanner
	Leaks     = "betterleaks" // secrets, https://github.com/betterleaks/betterleaks
	Code      = "opengrep"    // insecure code, https://github.com/opengrep/opengrep
)

// program is one of them.
type program struct {
	version string
	from    string               // the folder of its release
	files   map[string][2]string // for each kind of computer the file there and its sha256
	packed  string               // its name in a .tar.gz, "" for a file that is the program itself
}

var programs = map[string]program{
	Libraries: {version: "2.7.1", from: "https://github.com/google/osv-scanner/releases/download/v2.7.1/", files: map[string][2]string{
		"linux/amd64":  {"osv-scanner_linux_amd64", "fb7dab19a8bd9bbe5c3189f09d4b7ee1820c9553a23bac202648a56efd2f6ee8"},
		"linux/arm64":  {"osv-scanner_linux_arm64", "983d22fbad9724514e3fcc6acc83b5fa64c5ffa6b0d9f510028f22c1b223ff81"},
		"darwin/amd64": {"osv-scanner_darwin_amd64", "b8420d5485ba792626315f1bf9a5a2046e971d38eea75bf9090c38852dbc3b1b"},
		"darwin/arm64": {"osv-scanner_darwin_arm64", "b22c02877a811c8f78956e8643efa554932b7378f590d13f8e97d4e9448a29f3"},
	}},
	Leaks: {version: "1.10.1", from: "https://github.com/betterleaks/betterleaks/releases/download/v1.10.1/", packed: "betterleaks", files: map[string][2]string{
		"linux/amd64":  {"betterleaks_1.10.1_linux_x64.tar.gz", "c174b42d7aa60caf58c0c3e555c0e4bed01fe6b0d99a412bce777b5af4ce913e"},
		"linux/arm64":  {"betterleaks_1.10.1_linux_arm64.tar.gz", "62a63199f9f61a6b5e5a6f58f048493db20fbc8c770014f4d903a4d97886e1bf"},
		"darwin/amd64": {"betterleaks_1.10.1_darwin_x64.tar.gz", "1ae2e3885d161918d8ad2e911e205e73f0d9ffba52c85b38126586c52d355ef4"},
		"darwin/arm64": {"betterleaks_1.10.1_darwin_arm64.tar.gz", "ca91eb3b006f15478411f235b5e2712fb15cea74f6701ebadc2364efe0af1403"},
	}},
	Code: {version: "2.1.0", from: "https://github.com/opengrep/opengrep/releases/download/v2.1.0/", files: map[string][2]string{
		"linux/amd64":  {"opengrep_linux_x86", "d6a68a84c01a3d8ee933f60847decf1b4d0fd7791a26833b32b95922baf28974"},
		"linux/arm64":  {"opengrep_linux_aarch64", "3abfc87d66f208efd143a1b408d489af934cea7d9968ab1f37dca001f9886092"},
		"darwin/amd64": {"opengrep_osx_x86", "4009b6fa5c45e027835b54837eedf7aa5ea7d778c77a9f98f27cfbc463b2a0da"},
		"darwin/arm64": {"opengrep_osx_arm64", "0beb60121c3f1702c0aee34c0a7ca02599902f16676f54e4a95f317838f19bdd"},
	}},
}

func (p program) server() string { return strings.Split(p.from, "/")[2] }

// VersionOf is the version of a program.
func VersionOf(name string) string { return programs[name].version }

// Programs are those in a folder of Agenity.
type Programs struct {
	Dir string
	// From is another folder that has the files, for an installation without a way to github.com and for tests. The sums hold there too.
	From string

	mu    sync.Mutex
	locks map[string]*sync.Mutex
	gets  map[string]*getting // by the folder
}

// takes is how long it may take to fetch one, and mostProgram how much it may have.
const (
	takes       = 10 * time.Minute
	mostProgram = 400 << 20
)

// The tools of a step that needs a key (docs/adr/0059). Nobody fetches them before a step asks for one.
const (
	Helm  = "helm"
	Crane = "crane"
)

func init() {
	programs[Helm] = program{version: "4.3.2", from: "https://get.helm.sh/", packed: "helm", files: map[string][2]string{
		"linux/amd64": {"helm-v4.3.2-linux-amd64.tar.gz", "d1c0278d46beab79582d7e50f5b3dc206944ba8e577cde618513fd07daa53983"},
		"linux/arm64": {"helm-v4.3.2-linux-arm64.tar.gz", "df31cb61680ef728f82c770e5280dd565617bee6b039d37e85c677288be4bbb0"},
	}}
	programs[Crane] = program{version: "0.22.1", from: "https://github.com/google/go-containerregistry/releases/download/v0.22.1/", packed: "crane", files: map[string][2]string{
		"linux/amd64": {"go-containerregistry_Linux_x86_64.tar.gz", "0ab7a1d6932a213aed964ce97666c3077fe691c8606413674a8b3e0b9ec4cda0"},
		"linux/arm64": {"go-containerregistry_Linux_arm64.tar.gz", "898c0cff975f898a33e8c4580bdafb0e7c02c7faa33374e946762f97c4ab7110"},
	}}
}

// Path is where a program for a kind of computer lies ("linux", "arm64"). The first time it is fetched.
func (p *Programs) Path(ctx context.Context, name, system, processor string) (string, error) {
	its := programs[name]
	file, known := its.files[system+"/"+processor]
	if !known {
		return "", fmt.Errorf("there is no %s for %s on %s", name, system, processor)
	}
	folder := filepath.Join(p.Dir, name+"-"+its.version+"-"+system+"-"+processor)
	at := filepath.Join(folder, name)
	if is, err := os.Stat(at); err == nil && is.Mode().IsRegular() {
		return at, nil
	}
	g := p.fetches(folder, func(ctx context.Context) error {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			return err
		}
		if err := p.fetch(ctx, its, file, at); err != nil {
			return fmt.Errorf("%s could not be fetched from %s: %w", name, its.server(), err)
		}
		p.sweep(name, folder)
		return nil
	})
	select {
	case <-g.over:
		return at, g.err
	case <-ctx.Done():
		return "", fmt.Errorf("%s is still being fetched from %s", name, its.server())
	}
}

// fetches begins to fetch a program, unless somebody does already or it went wrong just now. It goes on when whoever asked has gone.
func (p *Programs) fetches(folder string, fetch func(context.Context) error) *getting {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.gets == nil {
		p.gets = map[string]*getting{}
	}
	if g := p.gets[folder]; g != nil && !g.again() {
		return g
	}
	g := &getting{over: make(chan struct{})}
	p.gets[folder] = g
	go g.runs(takes, fetch)
	return g
}

// Here is Path for this computer.
func (p *Programs) Here(ctx context.Context, name string) (string, error) {
	return p.Path(ctx, name, runtime.GOOS, runtime.GOARCH)
}

// Packed is a program as a box takes it: a .tar.zst that has it in BinFolder. It is packed once.
func (p *Programs) Packed(ctx context.Context, name, processor string) (string, error) {
	plain, err := p.Path(ctx, name, "linux", processor)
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
	return at, wholly(at, 0o644, func(to io.Writer) error {
		pack, err := NewPack(to)
		if err != nil {
			return err
		}
		err = pack.Add(BinFolder+"/"+name, 0o755, is.Size(), from)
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
func (p *Programs) sweep(name, but string) {
	kind := but[len(filepath.Join(p.Dir, name+"-"+programs[name].version)):]
	old, _ := filepath.Glob(filepath.Join(p.Dir, name+"-*"+kind))
	for _, one := range old {
		if one != but {
			_ = os.RemoveAll(one)
		}
	}
}

func (p *Programs) fetch(ctx context.Context, its program, file [2]string, to string) error {
	var body io.ReadCloser
	if p.From != "" {
		f, err := os.Open(filepath.Join(p.From, file[0]))
		if err != nil {
			return err
		}
		body = f
	} else {
		res, err := get(ctx, its.from+file[0], "")
		if err != nil {
			return err
		}
		body = res.Body
	}
	defer body.Close()
	return wholly(to, 0o755, func(out io.Writer) error {
		sum := sha256.New()
		from := io.TeeReader(io.LimitReader(body, mostProgram), sum)
		var err error
		if its.packed == "" {
			_, err = io.Copy(out, from)
		} else {
			err = takeOut(from, its.packed, out)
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

// get asks for an address. known is the tag of what is here already: then the answer can be 304.
func get(ctx context.Context, address, known string) (*http.Response, error) {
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

// wholly writes a file that is there only when all of it is right.
func wholly(at string, mode os.FileMode, write func(io.Writer) error) error {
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
