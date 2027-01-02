// Package codemap keeps a map of the code of each folder that an agent works in, so that agents ask how things belong together instead of
// reading the files. Which tool draws it is a choice (port.go): this package knows when a map is made, of which files, and what an agent
// hears about it, and the name of no tool.
//
// Agents write in the repository, and a tool may follow every link that it finds there, for reading and for writing. So it gets a copy of
// the project's code (files.go), made by Agenity, which leaves out links, and the map lands in the state folder of Agenity.
//
// What was read stays there between two builds, and a change goes into the map that is there (docs/adr/0051). When which kind of build
// is made says next.
package codemap

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// file is the name of a map, also of one that an earlier version made.
const file = "graph.json"

// Maps are those of this Agenity, by whichever tool, see By.
type Maps struct {
	StateDir string        // the daemon's state folder; the graphs lie in it
	Limit    time.Duration // for one build; 0 → 30 minutes

	// Room is how much memory something beside the agents may take for some minutes. known is
	// false where nobody can say it. nil: nobody can.
	Room func() (bytes int64, known bool)
	// Tell gets one sentence for a person when a graph cannot be made or renewed, and then none
	// about this folder until one was made again. nil: nobody hears it.
	Tell func(says string)

	running sync.Map   // folder → *build
	looked  sync.Map   // folder → time.Time, of the last look for an agent that asked
	one     sync.Mutex // held by the build that works
	asks    sync.Mutex // held by the question that is answered: each one reads a whole graph
}

// build is one that runs. Its err is there when done is closed.
type build struct {
	done chan struct{}
	err  error

	mu       sync.Mutex
	read, of int // files
}

// far is Drawing.Far.
func (b *build) far(read, of int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.read, b.of = read, of
}

// GraphPath is where the map of a folder lies.
func (c *Drawn) GraphPath(repoPath string) string { return filepath.Join(c.folder(repoPath), file) }

func nameOf(repoPath string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(repoPath)))[:16] }

// Between two builds.
const (
	restAfterUpdate = 5  // times as long as it took, before the next one
	restOfComplete  = 20 // times as long as it took, before the next one that is owed
	restWhenMuch    = 5  // the same, when more than a tenth of the files changed
)

// waits are how long after the first failure, the second and all further ones the next try comes.
var waits = []time.Duration{time.Hour, 24 * time.Hour, 7 * 24 * time.Hour}

// known is what is written down of a graph between two builds.
type known struct {
	Folder string
	By     string            // the version of the tool that made it
	Files  map[string]string // what it was made of
	Out    map[string]string // files that stayed out because of what is in them
	AsOf   time.Time         // when these were read
	NoCode bool              // there was nothing to make a graph of

	// Whole: the last build ended well, so its work can be brought up to date. Owed: it was brought
	// up to date since the last complete build.
	Whole, Owed bool

	Updated, Completed       time.Time // the end of the last one of each kind
	UpdateTook, CompleteTook time.Duration

	Why      string    // there is no graph, or no newer one
	Told     bool      // the person knows it
	Failures int       // since the last one that ended well
	Failed   time.Time // the last of them
	FailedOf string    // of which files, and by which version; "" when not even that is known
	Began    string    // the same of a build that is at work, or was when Agenity was killed
}

func (c *Drawn) known(repoPath string) (k known) {
	b, _ := os.ReadFile(filepath.Join(c.folder(repoPath), "known.json"))
	if json.Unmarshal(b, &k) != nil {
		k = known{} // the next build is a complete one
	}
	k.Folder = repoPath
	return k
}

func (c *Drawn) keep(k *known) error {
	b, err := json.Marshal(k)
	if err != nil {
		return err
	}
	path := filepath.Join(c.folder(k.Folder), "known.json")
	return errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path+".new", b, 0o600), os.Rename(path+".new", path))
}

// Draw makes the map of a folder, or brings it up to date. The agents of a team start in one repo at the
// same time: a call shares the build that runs there. It does nothing when no file changed, and
// nothing yet when the last build is too short ago. An error says that there is no map, or that
// the one that is there could not be renewed; WhyNot says it to an agent.
func (c *Drawn) Draw(ctx context.Context, f Folder) error {
	if f.Path == "" {
		return errors.New("code map: a folder is required")
	}
	b := &build{done: make(chan struct{})}
	if other, runs := c.running.LoadOrStore(c.folder(f.Path), b); runs {
		b = other.(*build)
		<-b.done
		return b.err
	}
	defer close(b.done)
	defer c.running.Delete(c.folder(f.Path))
	c.one.Lock()
	defer c.one.Unlock()
	if b.err = ctx.Err(); b.err != nil {
		return b.err
	}
	limited, cancel := context.WithTimeout(ctx, c.limit()) // from here on, not while it waited
	defer cancel()
	k := c.known(f.Path)
	was := k
	err := c.build(limited, f, &k, b)
	switch {
	case ctx.Err() != nil: // the daemon ends, which is nobody's failure
		k = was
		k.Whole = false
		err = ctx.Err()
	case err != nil:
		if k.Why != "" && !k.Told && !k.NoCode && c.Tell != nil {
			k.Told = true
			c.Tell(c.forPerson(&k))
		}
	default:
		k.Why, k.Told, k.Failures = "", false, 0
	}
	if b.err = errors.Join(err, c.keep(&k)); b.err != nil {
		b.err = fmt.Errorf("code map: %q: %w", f.Path, b.err)
	}
	return b.err
}

func (c *Drawn) limit() time.Duration {
	if c.Limit > 0 {
		return c.Limit
	}
	return 30 * time.Minute
}

// build decides whether a build is made now and of which kind, makes it, and writes into k what
// came of it. The caller keeps k.
func (c *Drawn) build(ctx context.Context, f Folder, k *known, b *build) error {
	_, err := os.Stat(c.GraphPath(f.Path))
	there := err == nil
	by, err := c.Tool.Version()
	if err != nil {
		return err
	}
	if k.Began != "" {
		// Agenity was killed meanwhile, and the build may have been the cause: a container that
		// uses too much memory ends with all that is in it.
		k.failed(k.Began, "Agenity itself ended while it was being made")
	}
	if k.Failures > 0 && time.Since(k.Failed) < k.wait() {
		return errors.New(k.Why)
	}

	asOf := time.Now()
	all, out, err := c.sources(ctx, f, k.Files, k.Out)
	if out != nil {
		k.Out = out
	}
	var tooMuch errTooMuch
	if errors.As(err, &tooMuch) {
		k.Why = tooMuch.Error()
		return err
	}
	if err != nil {
		k.failed("", "git could not say which files belong to it")
		return err
	}
	is := make(map[string]string, len(all))
	sum := sha256.New()
	fmt.Fprintln(sum, by)
	for _, one := range all {
		is[one.name] = one.is
		fmt.Fprintf(sum, "%q %s\n", one.name, one.is)
	}
	of := fmt.Sprintf("%x", sum.Sum(nil))
	if k.Failures > 1 && k.FailedOf == of { // it would fail in the same way
		return errors.New(k.Why)
	}

	changed := changes(k.Files, is)
	whole := there && k.Whole && k.By == by
	switch {
	case k.NoCode && k.By == by && changed == 0:
		return NoCode
	case len(all) == 0:
		return c.noCode(k, by, is)
	case whole && changed == 0 && !k.Owed:
		return nil
	}
	rested := func(times int) bool { return time.Since(k.Completed) >= time.Duration(times)*k.CompleteTook }
	complete := !whole || k.Owed && rested(restOfComplete) || changed > len(all)/10 && rested(restWhenMuch)
	if !complete && (changed == 0 || time.Since(k.Updated) < restAfterUpdate*k.UpdateTook) {
		return nil // later, when somebody asks again
	}
	if c.Room != nil {
		if room, known := c.Room(); known && room < c.Tool.ToDraw(len(all), complete) {
			if complete || room < c.Tool.ToDraw(len(all), true) || !rested(restWhenMuch) {
				k.Why = fmt.Sprintf("it needs about %s of memory for some minutes, and %s are free beside the agents", inGB(c.Tool.ToDraw(len(all), complete)), inGB(max(room, 0)))
				return errors.New(k.Why)
			}
			complete = true
		}
	}

	k.Began = of
	if err := c.keep(k); err != nil {
		return err
	}
	began := time.Now()
	err = c.makeGraph(ctx, f, all, complete, b)
	if err != nil && !complete && !errors.Is(err, NoCode) && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "[code map] %q is made anew, because it could not be brought up to date: %v\n", f.Path, err)
		complete, began = true, time.Now()
		err = c.makeGraph(ctx, f, all, complete, b)
	}
	k.Began, k.Whole = "", err == nil
	switch took := time.Since(began); {
	case errors.Is(err, NoCode):
		return c.noCode(k, by, is)
	case errors.Is(err, context.DeadlineExceeded):
		k.failed(of, "it was not made within "+inWords(c.limit()))
		return err
	case err != nil:
		k.failed(of, c.Name+" ended with an error, which stands in the log of Agenity")
		return err
	case complete:
		k.Completed, k.CompleteTook, k.Owed = time.Now(), took, false
	default:
		k.Updated, k.UpdateTook, k.Owed = time.Now(), took, true
	}
	k.By, k.Files, k.AsOf, k.NoCode = by, is, asOf, false
	return nil
}

func (c *Drawn) noCode(k *known, by string, is map[string]string) error {
	k.Began, k.By, k.Files, k.NoCode, k.Whole, k.Why, k.Failures = "", by, is, true, false, NoCode.Error(), 0
	if err := os.Remove(c.GraphPath(k.Folder)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return NoCode
}

func (k *known) failed(of, why string) {
	k.Began, k.Whole, k.FailedOf, k.Failed = "", false, of, time.Now()
	k.Failures++
	next := map[int]string{1: "after an hour", 2: "after a day, when a file here has changed"}[k.Failures]
	if next == "" {
		next = "after a week, when a file here has changed"
	}
	k.Why = why + "; Agenity tries again " + next
}

func (k *known) wait() time.Duration { return waits[min(k.Failures, len(waits))-1] }

// forPerson says once what the agents miss.
func (c *Drawn) forPerson(k *known) string {
	name := filepath.Base(k.Folder)
	if _, err := os.Stat(c.GraphPath(k.Folder)); err == nil {
		return fmt.Sprintf("The code map of %s stays as it was: %s. The agents hear from which time it is.", name, k.Why)
	}
	return fmt.Sprintf("There is no code map of %s: %s. The agents work without it and read the files themselves.", name, k.Why)
}

// changes is how many files are new, gone or other than they were.
func changes(was, is map[string]string) (n int) {
	both := 0
	for name, now := range is {
		before, there := was[name]
		if there {
			both++
		}
		if !there || before != now {
			n++
		}
	}
	return n + len(was) - both
}

func inGB(bytes int64) string { return fmt.Sprintf("%.1f GB", float64(bytes)/1e9) }

func inWords(d time.Duration) string {
	if d >= time.Minute {
		return strconv.Itoa(int(d.Minutes())) + " minutes"
	}
	return d.String()
}

// WhyNot is the reason, for an agent, that there is no graph, or no newer one; "" when there is
// nothing to say.
func (c *Drawn) WhyNot(repoPath string) string { return c.known(repoPath).Why }

// AsOf is when the files were read that the graph is made of. Of one that an earlier version has
// made, only the end of that is known.
func (c *Drawn) AsOf(repoPath string) time.Time {
	at := c.known(repoPath).AsOf
	if is, err := os.Stat(c.GraphPath(repoPath)); at.IsZero() && err == nil {
		return is.ModTime()
	}
	return at
}

// Progress says how far the build is that runs for this folder; runs is false when there is none.
func (c *Drawn) Progress(repoPath string) (says string, runs bool) {
	is, runs := c.running.Load(c.folder(repoPath))
	if !runs {
		return "", false
	}
	b := is.(*build)
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.of == 0:
		return "it has just begun, or waits for another one", true
	case b.read < b.of:
		return fmt.Sprintf("%d of %d files are read", b.read, b.of), true
	}
	return "all files are read, and what they say is being joined", true
}

// Due says whether somebody should look if the files of a graph changed. An agent has asked, and it
// has its answer already. It is true once a minute at most.
func (c *Drawn) Due(repoPath string) bool {
	last, before := c.looked.Swap(c.folder(repoPath), time.Now())
	if before && time.Since(last.(time.Time)) < time.Minute {
		c.looked.Store(c.folder(repoPath), last)
		return false
	}
	return true
}

// Wait returns when no build works. When the context of the builds has ended,
// that is at once, and none leaves its copy of the files.
func (c *Maps) Wait() {
	c.one.Lock()
	defer c.one.Unlock()
}

// CleanUp removes the files that a build left when the daemon was killed, and the maps of folders that are gone, or of tools for which
// there() is false. It is called before the first build. before is the tool of the maps of an earlier version, which name none.
func (c *Maps) CleanUp(before string, there func(tool string) bool) error {
	graphs := filepath.Join(c.StateDir, "graphs")
	of, err := os.ReadDir(graphs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, one := range of {
		dir := filepath.Join(graphs, one.Name())
		_, tool, named := strings.Cut(one.Name(), "-")
		if !named && before != "" {
			tool = before
			if no := os.Rename(dir, dir+"-"+tool); no != nil {
				err = errors.Join(err, no)
				continue
			}
			dir += "-" + tool
		}
		for _, left := range []string{"source", file + ".new", "made-of", "too-slow", "why-not"} { // the last three are of earlier versions
			err = errors.Join(err, os.RemoveAll(filepath.Join(dir, left)))
		}
		if tool != "" && !there(tool) {
			err = errors.Join(err, os.RemoveAll(dir))
			continue
		}
		var k known
		b, _ := os.ReadFile(filepath.Join(dir, "known.json"))
		if json.Unmarshal(b, &k) != nil || k.Folder == "" {
			continue
		}
		if _, gone := os.Lstat(k.Folder); errors.Is(gone, fs.ErrNotExist) {
			err = errors.Join(err, os.RemoveAll(dir))
		}
	}
	return err
}

// makeGraph has the tool draw. A complete build keeps only what it has read of each file before.
func (c *Drawn) makeGraph(ctx context.Context, f Folder, all []source, complete bool, b *build) error {
	out := c.folder(f.Path)
	source, next := filepath.Join(out, "source"), filepath.Join(out, file+".new")
	if err := errors.Join(os.RemoveAll(source), os.RemoveAll(next)); err != nil {
		return err
	}
	defer os.RemoveAll(source)
	n, err := f.copyTo(ctx, all, source)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	if n == 0 {
		return NoCode
	}
	err = c.Tool.Draw(ctx, Drawing{Source: source, Files: n, Map: next, Work: filepath.Join(out, "work"), Anew: complete, Far: b.far})
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return err
	}
	return os.Rename(next, c.GraphPath(f.Path)) // whoever reads the one before reads it to the end
}
