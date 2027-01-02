// Package graphify draws the map of the code with the program graphify, which is part of the image (Containerfile says which release).
//
// It reads code with the grammars that it brings along: no model, no network and no cost. Only the names of groups would need a model, and
// --no-cluster leaves those out.
package graphify

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/codemap"
)

//go:embed connector.yaml
var file []byte

func init() { codemap.Built.Register(file, program("graphify")) }

// program is the command, as a name or a path.
type program string

const graph = "graph.json" // the name that it gives the map

// Version changes when another release is installed.
func (p program) Version() (string, error) {
	at, err := exec.LookPath(string(p))
	if err != nil {
		return "", errors.New("its program is not installed where Agenity runs")
	}
	is, err := os.Stat(at)
	if err != nil {
		return "", err
	}
	return fmt.Sprint(is.Size(), is.ModTime().UnixNano()), nil
}

// ToDraw was measured with release 0.9.139 and up to 10,437 files. An update holds the old map beside the new one.
func (program) ToDraw(files int, anew bool) int64 {
	if anew {
		return 100<<20 + int64(files)*220<<10
	}
	return 100<<20 + int64(files)*300<<10
}

// ToAnswer: it reads the whole map for a question, which takes about five times its size.
func (program) ToAnswer(size int64) int64 { return 50<<20 + 5*size }

func (p program) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := builtin.Command(ctx, string(p), args...)
	cmd.Env = append(cmd.Env, "GRAPHIFY_QUERY_LOG_DISABLE=1")
	return cmd
}

// Draw runs "graphify update <source> --no-cluster".
func (p program) Draw(ctx context.Context, d codemap.Drawing) error {
	if d.Anew {
		if err := clean(d.Work, d.Files); err != nil {
			return err
		}
	}
	// It looks for .gitignore in the folders above too, up to one with .git. That of a person who keeps their home in git would count for
	// the copy. And what git ignores is not in the copy, so nothing there is to be left out once more.
	git := filepath.Join(d.Source, ".git")
	if err := errors.Join(os.MkdirAll(filepath.Join(git, "objects"), 0o700), os.MkdirAll(filepath.Join(git, "refs"), 0o700),
		os.WriteFile(filepath.Join(git, "HEAD"), []byte("ref: refs/heads/main\n"), 0o600), os.MkdirAll(d.Work, 0o700)); err != nil {
		return err
	}
	said := &printed{far: d.Far}
	cmd := p.command(ctx, "update", d.Source, "--no-cluster")
	// It asks git for a commit in its working folder, and writes a file there.
	cmd.Dir = filepath.Dir(d.Work)
	cmd.Env = append(cmd.Env, "GRAPHIFY_OUT="+d.Work, "GIT_DIR="+os.DevNull, "GRAPHIFY_NO_TIPS=1", "PYTHONUNBUFFERED=1",
		fmt.Sprintf("GRAPHIFY_MAX_WORKERS=%d", min(2, max(1, runtime.GOMAXPROCS(0)/4))))
	cmd.Stdout, cmd.Stderr = said, said // one writer, so that only one of them writes at a time
	err := builtin.Run(cmd, 19)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	end := bytes.TrimSpace(said.end)
	if err != nil && bytes.Contains(end, []byte("No code files found")) {
		return codemap.NoCode
	}
	if err != nil {
		return fmt.Errorf("graphify update: %w (output: %s)", err, end)
	}
	// It puts a new file in the place of the old one, and never writes into it. So a second name for it takes no room on the disk, and
	// whoever reads it reads one map to the end.
	if err := os.Link(filepath.Join(d.Work, graph), d.Map); err != nil {
		return fmt.Errorf("graphify update: no map came of it: %w (output: %s)", err, end)
	}
	return nil
}

// clean leaves in work only what was read of each file, and also that not when it is mostly of files as they were once: graphify forgets
// none of them.
func clean(work string, files int) error {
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

// printed takes what the program prints, and keeps the end of it.
type printed struct {
	end []byte
	far func(read, of int)
}

// readSoFar is how it says how far it is: "AST extraction: 800/7752 uncached files (10%)".
var readSoFar = regexp.MustCompile(`AST extraction: (\d+)/(\d+) `)

func (w *printed) Write(p []byte) (int, error) {
	w.end = append(w.end, p...)
	if all := readSoFar.FindAllSubmatch(w.end, -1); len(all) > 0 && w.far != nil {
		read, _ := strconv.Atoi(string(all[len(all)-1][1]))
		of, _ := strconv.Atoi(string(all[len(all)-1][2]))
		w.far(read, of)
	}
	if n := len(w.end); n > 600 {
		w.end = append(w.end[:0], w.end[n-600:]...)
	}
	return len(p), nil
}

// Explain runs "graphify explain <node> --graph <file>".
func (p program) Explain(ctx context.Context, file, node string) (string, error) {
	return p.ask(ctx, "explain", node, "--graph", file)
}

// Path runs "graphify path <from> <to> --undirected --graph <file>".
func (p program) Path(ctx context.Context, file, from, to string) (string, error) {
	return p.ask(ctx, "path", from, to, "--undirected", "--graph", file)
}

func (p program) ask(ctx context.Context, args ...string) (string, error) {
	cmd := p.command(ctx, args...)
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	err := builtin.Run(cmd, 0)
	// 3: several things have this name, and it lists them. 4: none has it. Both are answers.
	if failed := (*exec.ExitError)(nil); errors.As(err, &failed) && (failed.ExitCode() == 3 || failed.ExitCode() == 4) {
		err = nil
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w (output: %.400s)", args[0], err, said.Bytes())
	}
	return said.String(), nil
}
