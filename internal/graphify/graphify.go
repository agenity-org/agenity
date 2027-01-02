// Package graphify wraps the graphify CLI (graphify.net / safishamsi/graphify)
// so the chepherd daemon can build and serve a per-repo codebase knowledge
// graph — letting agents query structure instead of grepping raw files
// (the context-budget win behind #725).
//
// Decided design (#725): daemon-central single source of truth, default
// code-only. Code extraction is local tree-sitter — no LLM, no tokens, no
// network — via `graphify update <repo> --no-cluster` (clustering's
// community-naming is the only LLM step, so --no-cluster guarantees a free,
// deterministic, sovereign build). Docs/media extraction
// (paid, LLM-backed) is a separate opt-in handled by callers, not here.
//
// Agents write in the repository, and graphify follows every link that it finds
// there, for reading and for writing. So it gets a copy of the project's code
// (files.go), made by the daemon, which leaves out links, and the graph lands in
// the daemon's own state folder.
//
// What was read stays there between two builds, and a change goes into the graph
// that is there (docs/adr/0051). When which kind of build is made says next.
//
// The pinned graphify version lives in the Containerfile, not in Go.
package graphify

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"sync"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
)

// DefaultBin is the graphify console script (pip package "graphifyy").
const DefaultBin = "graphify"

// GraphFile is the name that graphify gives the graph.
const GraphFile = "graph.json"

// Client invokes the graphify CLI. Tests inject a stub via Bin.
type Client struct {
	Bin      string        // graphify binary path/name; "" → DefaultBin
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
	said     []byte // the end of what graphify has printed
	read, of int    // files
}

// New returns a Client using the graphify binary on PATH.
func New(stateDir string) *Client { return &Client{StateDir: stateDir} }

func (c *Client) bin() string {
	if c.Bin != "" {
		return c.Bin
	}
	return DefaultBin
}

// Available reports whether the graphify CLI is resolvable. The daemon image
// bundles it (Containerfile); dev hosts may not, so callers gate optional
// behavior — and the real-graphify test — on this.
func (c *Client) Available() bool {
	_, err := exec.LookPath(c.bin())
	return err == nil
}

// GraphPath is the graph.json location for a repo working tree.
func (c *Client) GraphPath(repoPath string) string {
	return filepath.Join(c.folder(repoPath), GraphFile)
}

func (c *Client) folder(repoPath string) string {
	return filepath.Join(c.StateDir, "graphs", fmt.Sprintf("%x", sha256.Sum256([]byte(repoPath)))[:16])
}

// environment is that of Agenity. Where no agent runs beside it Python loads only the modules of the image, and none out of the home or the
// folder in which it starts: an agent that ran here before could have written them.
func environment() []string {
	if !apart.Only() {
		return os.Environ()
	}
	return append(os.Environ(), "PYTHONNOUSERSITE=1", "PYTHONSAFEPATH=1")
}

func (c *Client) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.bin(), args...)
	cmd.Env = append(environment(), "GRAPHIFY_QUERY_LOG_DISABLE=1")
	// It starts processes of its own, and they have to end with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// run is cmd.Run for a program that goes before the agents when the memory is full.
func run(cmd *exec.Cmd, nice int) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	if nice > 0 {
		const group = 1 // PRIO_PGRP
		_ = syscall.Setpriority(group, cmd.Process.Pid, nice)
	}
	_ = os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", cmd.Process.Pid), []byte("1000"), 0o600)
	err := cmd.Wait()
	_ = cmd.Cancel() // also when graphify itself was killed
	return err
}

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
	By     string            // the graphify that made it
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
	FailedOf string    // of which files, and by which graphify; "" when not even that is known
	Began    string    // the same of a build that is at work, or was when Agenity was killed
}

func (c *Client) known(repoPath string) (k known) {
	b, _ := os.ReadFile(filepath.Join(c.folder(repoPath), "known.json"))
	if json.Unmarshal(b, &k) != nil {
		k = known{} // the next build is a complete one
	}
	k.Folder = repoPath
	return k
}

func (c *Client) keep(k *known) error {
	b, err := json.Marshal(k)
	if err != nil {
		return err
	}
	path := filepath.Join(c.folder(k.Folder), "known.json")
	return errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path+".new", b, 0o600), os.Rename(path+".new", path))
}

// BuildCodeOnly makes the graph of a folder, or brings it up to date, with NO LLM/token cost:
// `graphify update <copy of its code> --no-cluster`. The agents of a team start in one repo at the
// same time: a call shares the build that runs there. It does nothing when no file changed, and
// nothing yet when the last build is too short ago. An error says that there is no graph, or that
// the one that is there could not be renewed; WhyNot says it to an agent.
func (c *Client) BuildCodeOnly(ctx context.Context, f Folder) error {
	if f.Path == "" {
		return fmt.Errorf("graphify: a folder is required")
	}
	b := &build{done: make(chan struct{})}
	if other, runs := c.running.LoadOrStore(f.Path, b); runs {
		b = other.(*build)
		<-b.done
		return b.err
	}
	defer close(b.done)
	defer c.running.Delete(f.Path)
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
		b.err = fmt.Errorf("graphify: %q: %w", f.Path, b.err)
	}
	return b.err
}

func (c *Client) limit() time.Duration {
	if c.Limit > 0 {
		return c.Limit
	}
	return 30 * time.Minute
}

var errNoCode = errors.New("there is no code in this folder that graphify can read")

// build decides whether a build is made now and of which kind, makes it, and writes into k what
// came of it. The caller keeps k.
func (c *Client) build(ctx context.Context, f Folder, k *known, b *build) error {
	_, err := os.Stat(c.GraphPath(f.Path))
	there, by := err == nil, c.version()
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
		return errNoCode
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
		if room, known := c.Room(); known && room < needs(len(all), complete) {
			if complete || room < needs(len(all), true) || !rested(restWhenMuch) {
				k.Why = fmt.Sprintf("it needs about %s of memory for some minutes, and %s are free beside the agents", inGB(needs(len(all), complete)), inGB(max(room, 0)))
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
	if err != nil && !complete && !errors.Is(err, errNoCode) && ctx.Err() == nil {
		fmt.Fprintf(os.Stderr, "[graphify] %q is made anew, because it could not be brought up to date: %v\n", f.Path, err)
		complete, began = true, time.Now()
		err = c.makeGraph(ctx, f, all, complete, b)
	}
	k.Began, k.Whole = "", err == nil
	switch took := time.Since(began); {
	case errors.Is(err, errNoCode):
		return c.noCode(k, by, is)
	case errors.Is(err, context.DeadlineExceeded):
		k.failed(of, "it was not made within "+inWords(c.limit()))
		return err
	case err != nil:
		k.failed(of, "graphify ended with an error, which stands in the log of Agenity")
		return err
	case complete:
		k.Completed, k.CompleteTook, k.Owed = time.Now(), took, false
	default:
		k.Updated, k.UpdateTook, k.Owed = time.Now(), took, true
	}
	k.By, k.Files, k.AsOf, k.NoCode = by, is, asOf, false
	return nil
}

func (c *Client) noCode(k *known, by string, is map[string]string) error {
	k.Began, k.By, k.Files, k.NoCode, k.Whole, k.Why, k.Failures = "", by, is, true, false, errNoCode.Error(), 0
	if err := os.Remove(c.GraphPath(k.Folder)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return errNoCode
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
func (c *Client) forPerson(k *known) string {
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

// needs is how much memory a build takes at most, measured with graphify 0.9.139 and up to 10,437
// files. An update holds the old graph beside the new one.
func needs(files int, complete bool) int64 {
	if complete {
		return 100<<20 + int64(files)*220<<10
	}
	return 100<<20 + int64(files)*300<<10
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
func (c *Client) WhyNot(repoPath string) string { return c.known(repoPath).Why }

// AsOf is when the files were read that the graph is made of. Of one that an earlier version has
// made, only the end of that is known.
func (c *Client) AsOf(repoPath string) time.Time {
	at := c.known(repoPath).AsOf
	if is, err := os.Stat(c.GraphPath(repoPath)); at.IsZero() && err == nil {
		return is.ModTime()
	}
	return at
}

// Progress says how far the build is that runs for this folder; runs is false when there is none.
func (c *Client) Progress(repoPath string) (says string, runs bool) {
	is, runs := c.running.Load(repoPath)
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
func (c *Client) Due(repoPath string) bool {
	last, before := c.looked.Swap(repoPath, time.Now())
	if before && time.Since(last.(time.Time)) < time.Minute {
		c.looked.Store(repoPath, last)
		return false
	}
	return true
}

// Wait returns when no build works. When the context of the builds has ended,
// that is at once, and none leaves its copy of the files.
func (c *Client) Wait() {
	c.one.Lock()
	defer c.one.Unlock()
}

// CleanUp removes the files that a build left when the daemon was killed, and the graphs of folders
// that are gone. It is called before the first build.
func (c *Client) CleanUp() error {
	graphs := filepath.Join(c.StateDir, "graphs")
	of, err := os.ReadDir(graphs)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, one := range of {
		dir := filepath.Join(graphs, one.Name())
		for _, left := range []string{"source", "made-of", "too-slow", "why-not"} { // the last three are of earlier versions
			err = errors.Join(err, os.RemoveAll(filepath.Join(dir, left)))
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

// makeGraph runs graphify. A complete build keeps only what it has read of each file before.
func (c *Client) makeGraph(ctx context.Context, f Folder, all []source, complete bool, b *build) error {
	out := c.folder(f.Path)
	source, work := filepath.Join(out, "source"), filepath.Join(out, "work")
	_ = os.RemoveAll(source)
	defer os.RemoveAll(source)
	if complete {
		if err := clearWork(work, len(all)); err != nil {
			return err
		}
	}
	// graphify looks for .gitignore in the folders above too, up to one with .git. That
	// of a person who keeps their home in git would count for the copy. And what git ignores is
	// not in the copy, so nothing there is to be left out once more.
	git := filepath.Join(source, ".git")
	if err := errors.Join(os.MkdirAll(filepath.Join(git, "objects"), 0o700), os.MkdirAll(filepath.Join(git, "refs"), 0o700),
		os.WriteFile(filepath.Join(git, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600), os.MkdirAll(work, 0o700)); err != nil {
		return err
	}
	n, err := f.copyTo(ctx, all, source)
	if err != nil {
		return fmt.Errorf("copy: %w", err)
	}
	if n == 0 {
		return errNoCode
	}
	cmd := c.command(ctx, "update", source, "--no-cluster")
	// It asks git for a commit in its working folder, and writes a file there.
	cmd.Dir = out
	cmd.Env = append(cmd.Env, "GRAPHIFY_OUT="+work, "GIT_DIR="+os.DevNull, "GRAPHIFY_NO_TIPS=1", "PYTHONUNBUFFERED=1",
		fmt.Sprintf("GRAPHIFY_MAX_WORKERS=%d", min(2, max(1, runtime.GOMAXPROCS(0)/4))))
	cmd.Stdout, cmd.Stderr = b, b
	err = run(cmd, 19)
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	said := b.end()
	if err != nil && bytes.Contains(said, []byte("No code files found")) {
		return errNoCode
	}
	if err != nil {
		return fmt.Errorf("graphify update: %w (output: %s)", err, said)
	}
	// graphify puts a new file in the place of the old one, and never writes into it. So a second
	// name for it takes no room on the disk, and whoever reads it reads one graph to the end.
	made, next := filepath.Join(work, GraphFile), filepath.Join(out, GraphFile+".new")
	_ = os.Remove(next)
	if err := errors.Join(os.Link(made, next), os.Rename(next, c.GraphPath(f.Path))); err != nil {
		return fmt.Errorf("graphify update: graph not produced: %w (output: %s)", err, said)
	}
	return nil
}

// clearWork leaves in work only what graphify has read of each file, and also that not when it is
// mostly of files as they were once: graphify forgets none of them.
func clearWork(work string, files int) error {
	in, err := os.ReadDir(work)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, one := range in {
		path := filepath.Join(work, one.Name())
		if one.Name() == "cache" {
			n := 0
			_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, _ error) error {
				if d != nil && !d.IsDir() {
					n++
				}
				return nil
			})
			if n <= 2*files+100 {
				continue
			}
		}
		err = errors.Join(err, os.RemoveAll(path))
	}
	return err
}

// readSoFar is how graphify says how far it is: "AST extraction: 800/7752 uncached files (10%)".
var readSoFar = regexp.MustCompile(`AST extraction: (\d+)/(\d+) `)

// Write takes what graphify prints.
func (b *build) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.said = append(b.said, p...)
	if all := readSoFar.FindAllSubmatch(b.said, -1); len(all) > 0 {
		b.read, _ = strconv.Atoi(string(all[len(all)-1][1]))
		b.of, _ = strconv.Atoi(string(all[len(all)-1][2]))
	}
	if n := len(b.said); n > 600 {
		b.said = append(b.said[:0], b.said[n-600:]...)
	}
	return len(p), nil
}

func (b *build) end() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return bytes.TrimSpace(bytes.Clone(b.said))
}

// version changes when another graphify is installed.
func (c *Client) version() string {
	bin, err := exec.LookPath(c.bin())
	if err != nil {
		return ""
	}
	is, err := os.Stat(bin)
	if err != nil {
		return ""
	}
	return fmt.Sprint(is.Size(), is.ModTime().UnixNano())
}
