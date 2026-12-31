package safety

import (
	"archive/zip"
	"bufio"
	"bytes"
	"cmp"
	"compress/flate"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// What is known of libraries is a copy of the records of https://osv.dev, all of a kind of library at once: so nobody outside learns
// which ones a project has. It is fetched again each day while somebody asks for it, and says its day.
//
// The whole of it makes osv-scanner read for eleven seconds (npm has 230,000 records). So an index says where in the file the
// records of a library lie, and each search gets those of its own libraries alone.

// OSV is where the records are, one all.zip for each kind of library.
const OSV = "https://osv-vulnerabilities.storage.googleapis.com/"

// kinds says for the name of a lock file which kind of library stands in it, as OSV calls them.
var kinds = map[string]string{
	"go.mod":            "Go",
	"package-lock.json": "npm", "npm-shrinkwrap.json": "npm", "pnpm-lock.yaml": "npm", "yarn.lock": "npm", "bun.lock": "npm",
	"uv.lock": "PyPI", "poetry.lock": "PyPI", "Pipfile.lock": "PyPI", "pdm.lock": "PyPI", "requirements.txt": "PyPI",
	"Cargo.lock": "crates.io", "composer.lock": "Packagist", "Gemfile.lock": "RubyGems", "gradle.lockfile": "Maven", "packages.lock.json": "NuGet",
	"mix.lock": "Hex", "pubspec.lock": "Pub",
}

const (
	eachDay = 20 * time.Hour      // after that somebody looks for a newer copy
	tooOld  = 14 * 24 * time.Hour // after that a copy does not say any more that all is well
	mostOSV = 2 << 30             // bytes of one copy
)

// Data are the copies in a folder of Agenity.
type Data struct {
	Dir  string
	From string           // another address, for an installation with a mirror and for tests
	Now  func() time.Time // for tests

	mu   sync.Mutex
	gets map[string]*getting
}

// getting is a copy that somebody fetches just now.
type getting struct {
	over  chan struct{}
	err   error
	ended time.Time
}

// again says that it is over, and that somebody can begin once more. A server that is down is not asked all the time.
func (g *getting) again() bool {
	select {
	case <-g.over:
		return g.err == nil || time.Since(g.ended) > time.Minute
	default:
		return false
	}
}

func (g *getting) runs(most time.Duration, fetch func(context.Context) error) {
	defer close(g.over)
	ctx, cancel := context.WithTimeout(context.Background(), most)
	defer cancel()
	if g.err = fetch(ctx); g.err != nil {
		fmt.Fprintf(os.Stderr, "safety: %v\n", g.err)
	}
	g.ended = time.Now()
}

// copied is what is known of a copy.
type copied struct {
	Tag  string    `json:"tag"`  // of the server, to ask whether there is a newer one
	Seen time.Time `json:"seen"` // when the server said last that this is the newest
}

func (d *Data) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *Data) folder(kind string) string { return filepath.Join(d.Dir, kind) }

func (d *Data) about(kind string) (is copied, there bool) {
	text, err := os.ReadFile(filepath.Join(d.folder(kind), "about.json"))
	return is, err == nil && json.Unmarshal(text, &is) == nil
}

// Wants makes sure that there is a copy of each of these kinds, and returns the day of the oldest one. A copy that is there counts
// at once, and a newer one is fetched beside. Without one it waits, as long as ctx lasts, and with fresh also for the newer one. none are the
// kinds of which there is no copy.
func (d *Data) Wants(ctx context.Context, some []string, fresh bool) (day time.Time, none []string, err error) {
	for _, kind := range some {
		is, there := d.about(kind)
		old := there && d.now().Sub(is.Seen) > eachDay
		if !there || old && fresh {
			g := d.fetches(kind)
			select {
			case <-g.over:
				is, there = d.about(kind)
				if !there {
					err = cmp.Or(err, g.err)
				}
			case <-ctx.Done():
				if !there {
					err = cmp.Or(err, context.Cause(ctx))
				}
			}
		} else if old {
			d.fetches(kind)
		}
		if !there {
			none = append(none, kind)
		} else if day.IsZero() || is.Seen.Before(day) {
			day = is.Seen
		}
	}
	return day, none, err
}

// fetches begins to fetch a copy, unless somebody does already. It goes on when whoever asked has gone.
func (d *Data) fetches(kind string) *getting {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.gets == nil {
		d.gets = map[string]*getting{}
	}
	if g := d.gets[kind]; g != nil && !g.again() {
		return g
	}
	g := &getting{over: make(chan struct{})}
	d.gets[kind] = g
	go g.runs(30*time.Minute, func(ctx context.Context) error {
		if err := d.fetch(ctx, kind); err != nil {
			return fmt.Errorf("what is known of %s libraries could not be fetched from osv.dev: %w", kind, err)
		}
		return nil
	})
	return g
}

func (d *Data) fetch(ctx context.Context, kind string) error {
	dir := d.folder(kind)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	is, _ := d.about(kind)
	all := filepath.Join(dir, "all.zip")
	if _, err := os.Stat(all); err != nil {
		is.Tag = ""
	}
	asked := d.now()
	res, err := get(ctx, strings.TrimSuffix(cmp.Or(d.From, OSV), "/")+"/"+kind+"/all.zip", is.Tag)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode == 200 {
		// The index is of one very file, so both change at once: the new file gets a name of its own.
		part := filepath.Join(dir, "next.zip")
		defer os.Remove(part)
		if err := wholly(part, 0o644, func(to io.Writer) error {
			n, err := io.Copy(to, io.LimitReader(res.Body, mostOSV))
			if err == nil && res.ContentLength > 0 && n != res.ContentLength {
				err = fmt.Errorf("%d of %d bytes came", n, res.ContentLength)
			}
			return err
		}); err != nil {
			return err
		}
		index := filepath.Join(dir, "next.index")
		defer os.Remove(index)
		if err := indexes(kind, part, index); err != nil {
			return err
		}
		d.mu.Lock()
		err := errors.Join(os.Rename(part, all), os.Rename(index, filepath.Join(dir, "index")))
		d.mu.Unlock()
		if err != nil {
			return err
		}
		is.Tag = res.Header.Get("ETag")
	}
	is.Seen = asked
	text, err := json.Marshal(is)
	if err != nil {
		return err
	}
	return wholly(filepath.Join(dir, "about.json"), 0o644, func(to io.Writer) error { _, err := to.Write(text); return err })
}

var blanksOfPython = regexp.MustCompile(`[-_.]+`)

// keyOf is a library as the index has it. Some kinds do not care about large and small letters; for the others one record too many does
// no harm, because osv-scanner compares again.
func keyOf(kind, name string) string {
	name = strings.ToLower(name)
	if kind == "PyPI" {
		name = blanksOfPython.ReplaceAllString(name, "-")
	}
	return name
}

// indexes writes a line for each library: its key, and then for each record its name, where it begins, its size there and its size.
func indexes(kind, file, to string) error {
	all, err := zip.OpenReader(file)
	if err != nil {
		return err
	}
	defer all.Close()
	lines := map[string][]byte{}
	for _, f := range all.File {
		if f.Method != zip.Deflate && f.Method != zip.Store || strings.ContainsAny(f.Name, " \t\n") {
			continue
		}
		var is struct {
			Affected []struct {
				Package struct{ Ecosystem, Name string }
			}
		}
		from, err := f.Open()
		if err != nil {
			return err
		}
		err = json.NewDecoder(from).Decode(&is)
		_ = from.Close()
		if err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
		at, err := f.DataOffset()
		if err != nil {
			return err
		}
		names := map[string]bool{}
		for _, one := range is.Affected {
			if strings.HasPrefix(one.Package.Ecosystem, kind) {
				names[keyOf(kind, one.Package.Name)] = true
			}
		}
		for name := range names {
			lines[name] = fmt.Appendf(lines[name], "\t%s %d %d %d %d", f.Name, at, f.CompressedSize64, f.UncompressedSize64, f.Method)
		}
	}
	if len(lines) == 0 {
		return errors.New("there is no record in it")
	}
	return wholly(to, 0o644, func(out io.Writer) error {
		into := bufio.NewWriter(out)
		for _, name := range slices.Sorted(maps.Keys(lines)) {
			if strings.ContainsAny(name, "\t\n") {
				continue
			}
			_, _ = into.WriteString(name)
			_, _ = into.Write(lines[name])
			_ = into.WriteByte('\n')
		}
		return into.Flush()
	})
}

// Records writes an all.zip with the records of these libraries alone, and says how many there are.
func (d *Data) Records(kind string, names []string, to io.Writer) (n int, err error) {
	d.mu.Lock() // nobody puts another file in its place meanwhile
	all, err := os.Open(filepath.Join(d.folder(kind), "all.zip"))
	index, no := os.Open(filepath.Join(d.folder(kind), "index"))
	d.mu.Unlock()
	if err = errors.Join(err, no); err != nil {
		return 0, err
	}
	defer all.Close()
	defer index.Close()
	wanted := map[string]bool{}
	for _, name := range names {
		wanted[keyOf(kind, name)] = true
	}
	out, has := zip.NewWriter(to), map[string]bool{}
	lines := bufio.NewReaderSize(index, 1<<20)
	for {
		line, err := lines.ReadString('\n')
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return n, err
		}
		name, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if !wanted[name] {
			continue
		}
		for one := range strings.SplitSeq(rest, "\t") {
			var id string
			var at, packed, plain int64
			var method uint16
			if _, err := fmt.Sscan(one, &id, &at, &packed, &plain, &method); err != nil {
				return n, fmt.Errorf("the index of %s: %w", kind, err)
			}
			if has[id] {
				continue
			}
			has[id] = true
			var from io.Reader = io.NewSectionReader(all, at, packed)
			if method == zip.Deflate {
				from = flate.NewReader(from)
			}
			into, err := out.Create(path.Base(id))
			if err != nil {
				return n, err
			}
			if _, err := io.CopyN(into, from, plain); err != nil {
				return n, err
			}
			n++
		}
	}
	return n, out.Close()
}

// empty is an all.zip without a record. With it osv-scanner only says what stands in the lock files.
func empty() []byte {
	var b bytes.Buffer
	_ = zip.NewWriter(&b).Close()
	return b.Bytes()
}
