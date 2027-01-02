package codemap

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Each repository has a graph of its own, in the daemon's folder.
func TestGraphPath(t *testing.T) {
	c := (&Maps{StateDir: "/state"}).By(stub(""))
	one, other := c.GraphPath("/repo"), c.GraphPath("/other/repo")
	if filepath.Dir(filepath.Dir(one)) != "/state/graphs" || filepath.Base(one) != file || one == other || one != (&Maps{StateDir: "/state"}).By(stub("")).GraphPath("/repo") {
		t.Fatalf("GraphPath = %q and %q", one, other)
	}
}

func open(t *testing.T, repo string) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(repo)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = root.Close() })
	return root
}

func folder(t *testing.T, repo string) Folder {
	t.Helper()
	return Folder{Path: repo, Files: open(t, repo)}
}

// repository is one with a file of code in it.
func repository(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	put(t, filepath.Join(repo, "main.py"), "a = 1\n")
	return repo
}

// script is a tool for maps that is a shell script. It gets the word draw and the source, and $OUT is the folder of its work, in which it
// leaves the map as graph.json. It keeps "cache" there, also when it begins anew.
type script string

func stub(path string) Drawer { return Drawer{"stub", "Stub", script(path)} }

// writeStub writes such a script. body is what follows its first line.
func writeStub(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "stub")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func (s script) Version() (string, error) {
	is, err := os.Stat(string(s))
	if err != nil {
		return "", err
	}
	return is.ModTime().String(), nil
}

func (script) ToDraw(files int, anew bool) int64 {
	if anew {
		return 100<<20 + int64(files)*220<<10
	}
	return 100<<20 + int64(files)*300<<10
}

func (script) ToAnswer(size int64) int64 { return 50<<20 + 5*size }

var reads = regexp.MustCompile(`read (\d+)/(\d+)`)

func (s script) Draw(ctx context.Context, d Drawing) error {
	if in, _ := os.ReadDir(d.Work); d.Anew {
		for _, one := range in {
			if one.Name() != "cache" {
				_ = os.RemoveAll(filepath.Join(d.Work, one.Name()))
			}
		}
	}
	cmd := builtin.Command(ctx, string(s), "draw", d.Source)
	cmd.Dir, cmd.Env = filepath.Dir(d.Work), append(cmd.Env, "OUT="+d.Work)
	said := &said{far: d.Far}
	cmd.Stdout, cmd.Stderr = said, said
	if err := errors.Join(os.MkdirAll(d.Work, 0o700), builtin.Run(cmd, 19)); err != nil {
		if strings.Contains(said.text, "no code") {
			return NoCode
		}
		return fmt.Errorf("%w: %s", err, said.text)
	}
	return os.Link(filepath.Join(d.Work, "graph.json"), d.Map)
}

type said struct {
	text string
	far  func(read, of int)
}

func (s *said) Write(p []byte) (int, error) {
	s.text += string(p)
	if all := reads.FindAllStringSubmatch(s.text, -1); len(all) > 0 {
		read, _ := strconv.Atoi(all[len(all)-1][1])
		of, _ := strconv.Atoi(all[len(all)-1][2])
		s.far(read, of)
	}
	return len(p), nil
}

func (s script) Explain(ctx context.Context, file, node string) (string, error) {
	out, err := builtin.Command(ctx, string(s), "explain", node, file).CombinedOutput()
	return string(out), err
}

func (s script) Path(ctx context.Context, file, from, to string) (string, error) {
	out, err := builtin.Command(ctx, string(s), "path", from, to, file).CombinedOutput()
	return string(out), err
}

func TestBuildCodeOnly_CLIFailureReturnsError(t *testing.T) {
	repo := repository(t)
	at := writeStub(t, "echo boom >&2\nexit 1\n")
	c := (&Maps{StateDir: t.TempDir()}).By(stub(at))
	if err := c.Draw(context.Background(), folder(t, repo)); err == nil {
		t.Fatal("expected error when the tool exits non-zero, got nil")
	}
}

func TestBuildCodeOnly_GraphNotProducedReturnsError(t *testing.T) {
	repo := repository(t)
	// exits 0 but writes nothing — wrapper must still fail.
	at := writeStub(t, "exit 0\n")
	c := (&Maps{StateDir: t.TempDir()}).By(stub(at))
	if err := c.Draw(context.Background(), folder(t, repo)); err == nil {
		t.Fatal("expected error when no graph.json produced, got nil")
	}
}

func TestBuildCodeOnly_EmptyRepoPath(t *testing.T) {
	if err := (&Maps{StateDir: t.TempDir()}).By(stub("")).Draw(context.Background(), Folder{}); err == nil {
		t.Fatal("expected error for empty repoPath")
	}
}
