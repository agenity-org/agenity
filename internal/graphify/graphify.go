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
// there, for reading and for writing. So it gets a copy of the files, made by the
// daemon, which leaves out links to elsewhere, and the graph lands in the
// daemon's own state folder.
//
// The pinned graphify version lives in the Containerfile, not in Go.
package graphify

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// DefaultBin is the graphify console script (pip package "graphifyy").
const DefaultBin = "graphify"

// GraphFile is the name that graphify gives the graph.
const GraphFile = "graph.json"

// Client invokes the graphify CLI. Tests inject a stub via Bin.
type Client struct {
	Bin      string        // graphify binary path/name; "" → DefaultBin
	StateDir string        // the daemon's state folder; the graphs lie in it
	Limit    time.Duration // for one build; 0 → 90 seconds

	running sync.Map   // repo → *build
	one     sync.Mutex // held by the build that works: it takes every processor
}

// build is one that runs. Its err is there when done is closed.
type build struct {
	done chan struct{}
	err  error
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
	return filepath.Join(c.StateDir, "graphs", fmt.Sprintf("%x", sha256.Sum256([]byte(repoPath)))[:16], GraphFile)
}

func (c *Client) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.bin(), args...)
	cmd.Env = append(os.Environ(), "GRAPHIFY_QUERY_LOG_DISABLE=1")
	return cmd
}

// BuildCodeOnly (re)builds the repo's code graph with NO LLM/token cost:
// `graphify update <copy of the repo> --no-cluster`. This is the default-on
// path. It is idempotent — the same call serves both first-build and refresh.
// files is the repo, opened so that no link leads out of it.
// The agents of a team start in one repo at the same time: a call shares the
// build that runs there. A repo in which no file changed is not built again.
// Returns an error (with captured CLI output) if the command fails or if the
// graph file is not present afterward.
func (c *Client) BuildCodeOnly(ctx context.Context, repoPath string, files *os.Root) error {
	if repoPath == "" {
		return fmt.Errorf("graphify: repoPath required")
	}
	b := &build{done: make(chan struct{})}
	if other, runs := c.running.LoadOrStore(repoPath, b); runs {
		b = other.(*build)
		<-b.done
		return b.err
	}
	defer close(b.done)
	defer c.running.Delete(repoPath)
	_ = os.Remove(c.whyNot(repoPath))
	c.one.Lock()
	defer c.one.Unlock()
	ctx, cancel := context.WithTimeout(ctx, c.limit()) // from here on, not while it waited
	defer cancel()
	b.err = c.build(ctx, repoPath, files)
	var tooMuch errTooMuch
	switch {
	case b.err == nil || errors.Is(b.err, context.Canceled): // the daemon ends
	case errors.As(b.err, &tooMuch):
		c.keepWhy(repoPath, tooMuch.Error())
	default:
		c.keepWhy(repoPath, "graphify made no graph: it found no code, or it failed")
	}
	return b.err
}

func (c *Client) limit() time.Duration {
	if c.Limit > 0 {
		return c.Limit
	}
	return 90 * time.Second
}

// WhyNot is the reason, for an agent, that the last build made no graph; "" when
// it made one, or when there was none.
func (c *Client) WhyNot(repoPath string) string {
	b, _ := os.ReadFile(c.whyNot(repoPath))
	return string(b)
}

func (c *Client) whyNot(repoPath string) string {
	return filepath.Join(filepath.Dir(c.GraphPath(repoPath)), "why-not")
}

func (c *Client) keepWhy(repoPath, why string) {
	path := c.whyNot(repoPath)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o700), os.WriteFile(path, []byte(why), 0o600)); err != nil {
		fmt.Fprintf(os.Stderr, "[graphify] %v\n", err)
	}
}

// Wait returns when no build works. When the context of the builds has ended,
// that is at once, and none leaves its copy of the files.
func (c *Client) Wait() {
	c.one.Lock()
	defer c.one.Unlock()
}

// RemoveCopies removes the files that a build left when the daemon was killed. It
// is called before the first build.
func (c *Client) RemoveCopies() error {
	graphs := filepath.Join(c.StateDir, "graphs")
	left, err := fs.Glob(os.DirFS(graphs), "*/source")
	for _, copied := range left {
		err = errors.Join(err, os.RemoveAll(filepath.Join(graphs, copied)))
	}
	return err
}

func (c *Client) build(ctx context.Context, repoPath string, files *os.Root) error {
	graph := c.GraphPath(repoPath)
	out := filepath.Dir(graph)
	is, err := c.fingerprint(ctx, files)
	if err != nil {
		return fmt.Errorf("graphify: %q: %w", repoPath, err)
	}
	made, slow := filepath.Join(out, "made-of"), filepath.Join(out, "too-slow")
	same := func(path string) bool {
		was, err := os.ReadFile(path)
		return err == nil && string(was) == is
	}
	if _, err := os.Stat(graph); err == nil && same(made) {
		return nil
	}
	// It would take every processor for as long again: graphify begins anew each time.
	tooSlow := errTooMuch(fmt.Sprintf("it was not made within %v, and Agenity tries again only when a file here has changed", c.limit()))
	if same(slow) {
		return tooSlow
	}
	err = c.makeGraph(ctx, repoPath, files, graph)
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.Join(tooSlow, err, os.WriteFile(slow, []byte(is), 0o600))
	}
	if err != nil {
		return err
	}
	return os.WriteFile(made, []byte(is), 0o600)
}

func (c *Client) makeGraph(ctx context.Context, repoPath string, files *os.Root, graph string) error {
	out := filepath.Dir(graph)
	source, work := filepath.Join(out, "source"), filepath.Join(out, "work")
	_ = os.RemoveAll(source)
	defer os.RemoveAll(source)
	// graphify looks for .gitignore in the folders above too, up to one with .git. That
	// of a person who keeps their home in git would count for the copy.
	if err := errors.Join(os.MkdirAll(filepath.Join(source, ".git"), 0o700), os.MkdirAll(work, 0o700)); err != nil {
		return err
	}
	if err := copyFiles(ctx, files, source); err != nil {
		return fmt.Errorf("graphify: copy of %q: %w", repoPath, err)
	}
	cmd := c.command(ctx, "update", source, "--no-cluster")
	// It asks git for a commit in its working folder, and writes a file there.
	cmd.Dir = out
	cmd.Env = append(cmd.Env, "GRAPHIFY_OUT="+work, "GIT_DIR="+os.DevNull)
	// It starts a process for each processor, and they have to end with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	said, err := cmd.CombinedOutput()
	if cmd.Process != nil {
		_ = cmd.Cancel() // also when graphify itself was killed
	}
	if ctx.Err() != nil {
		err = ctx.Err()
	}
	if err != nil {
		return fmt.Errorf("graphify update %q: %w (output: %s)", repoPath, err, truncate(said, 600))
	}
	// It does not stay in work: graphify 0.8.35 adds all calls of a graph that it
	// finds to the new one, once more, and also those that are gone from the code.
	if err := os.Rename(filepath.Join(work, GraphFile), graph); err != nil {
		return fmt.Errorf("graphify update %q: graph not produced: %w (output: %s)", repoPath, err, truncate(said, 600))
	}
	return nil
}

// fingerprint changes when graphify or a file that it may read does: also when
// another commit is checked out.
func (c *Client) fingerprint(ctx context.Context, files *os.Root) (string, error) {
	sum := sha256.New()
	if bin, err := exec.LookPath(c.bin()); err == nil {
		if is, err := os.Stat(bin); err == nil {
			fmt.Fprintln(sum, is.Size(), is.ModTime().UnixNano())
		}
	}
	err := eachFile(ctx, files, func(name string, _ io.Reader, is fs.FileInfo) error {
		_, err := fmt.Fprintf(sum, "%q %d %d\n", name, is.Size(), is.ModTime().UnixNano())
		return err
	})
	return fmt.Sprintf("%x", sum.Sum(nil)), err
}

// skipped are folders that graphify does not look into either. There is no need
// to copy them.
var skipped = map[string]bool{
	".git": true, "graphify-out": true, "node_modules": true, "venv": true, ".venv": true, "env": true, ".env": true,
	"__pycache__": true, "site-packages": true, "dist": true, "build": true, "target": true, "out": true, ".next": true,
	".nuxt": true, ".turbo": true, ".cache": true, ".terraform": true, ".tox": true, "coverage": true, ".worktrees": true,
}

const (
	mostOfAFile = 2 << 20   // a larger one is made by a program
	mostOfAll   = 512 << 20 // of the copy
	mostFiles   = 20_000
)

// errTooMuch says, in words for an agent, that a repo is too large for a graph.
type errTooMuch string

func (e errTooMuch) Error() string { return string(e) }

// unheld opens what is in a folder and does not wait at a pipe that an agent put
// in the place of a file.
type unheld struct{ *os.Root }

func (u unheld) Open(name string) (fs.File, error) {
	return u.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
}

// eachFile calls do with every file that graphify may read. One that cannot be
// read is left out, and so is a link that leads elsewhere: files refuses it. The
// error is errTooMuch when there are too many, or too much is in them.
func eachFile(ctx context.Context, files *os.Root, do func(name string, from io.Reader, is fs.FileInfo) error) error {
	n, left := 0, int64(mostOfAll)
	return fs.WalkDir(unheld{files}, ".", func(name string, d fs.DirEntry, err error) error {
		if d == nil {
			return err
		}
		if !d.IsDir() {
			if n++; n > mostFiles {
				return errTooMuch(fmt.Sprintf("this folder holds more than %d files", mostFiles))
			}
		}
		if d.IsDir() && (skipped[d.Name()] || strings.HasSuffix(d.Name(), "_venv")) {
			return fs.SkipDir
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if d.Name() == ".git" {
			return nil // a file in a worktree and in a submodule
		}
		if err != nil || !d.Type().IsRegular() && d.Type() != fs.ModeSymlink {
			return nil
		}
		from, err := unheld{files}.Open(name)
		if err != nil {
			return nil
		}
		defer from.Close()
		is, err := from.Stat()
		if err != nil || !is.Mode().IsRegular() || is.Size() > mostOfAFile {
			return nil
		}
		if left -= is.Size(); left < 0 {
			return errTooMuch(fmt.Sprintf("the files in this folder are larger than %d MiB in all", mostOfAll>>20))
		}
		return do(name, io.LimitReader(from, is.Size()), is) // it may grow meanwhile
	})
}

func copyFiles(ctx context.Context, files *os.Root, to string) error {
	return eachFile(ctx, files, func(name string, from io.Reader, _ fs.FileInfo) error {
		dest := filepath.Join(to, name)
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, from)
		return errors.Join(err, f.Close())
	})
}

func truncate(b []byte, n int) string {
	if len(b) <= n {
		return string(b)
	}
	return string(b[:n]) + "…"
}
