package graphify

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Each repository has a graph of its own, in the daemon's folder.
func TestGraphPath(t *testing.T) {
	c := New("/state")
	one, other := c.GraphPath("/repo"), c.GraphPath("/other/repo")
	if filepath.Dir(filepath.Dir(one)) != "/state/graphs" || filepath.Base(one) != GraphFile || one == other || one != New("/state").GraphPath("/repo") {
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

// writeStub drops an executable shell script named "graphify" in its own dir
// and returns its path. body is the script after the shebang.
func writeStub(t *testing.T, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("stub graphify uses a POSIX shell script")
	}
	dir := t.TempDir()
	p := filepath.Join(dir, "graphify")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestBuildCodeOnly_InvokesUpdateNoClusterAndDetectsGraph(t *testing.T) {
	repo := repository(t)
	argsFile := filepath.Join(t.TempDir(), "args.txt")
	// $1=update $2=<copy> $3=--no-cluster ; record args + emit a graph.json.
	stub := writeStub(t,
		"printf '%s\\n' \"$@\" > "+argsFile+"\n"+
			"printf '{\"nodes\":[],\"links\":[]}' > \"$GRAPHIFY_OUT/"+GraphFile+"\"\n")

	c := &Client{Bin: stub, StateDir: t.TempDir()}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Fatalf("BuildCodeOnly: %v", err)
	}
	got, _ := os.ReadFile(argsFile)
	for _, want := range []string{"update", filepath.Join(filepath.Dir(c.GraphPath(repo)), "source"), "--no-cluster"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("graphify args missing %q; got:\n%s", want, got)
		}
	}
	if _, err := os.Stat(c.GraphPath(repo)); err != nil {
		t.Errorf("graph.json not detected after build: %v", err)
	}
}

func TestBuildCodeOnly_CLIFailureReturnsError(t *testing.T) {
	repo := repository(t)
	stub := writeStub(t, "echo boom >&2\nexit 1\n")
	c := &Client{Bin: stub, StateDir: t.TempDir()}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err == nil {
		t.Fatal("expected error when graphify exits non-zero, got nil")
	}
}

func TestBuildCodeOnly_GraphNotProducedReturnsError(t *testing.T) {
	repo := repository(t)
	// exits 0 but writes nothing — wrapper must still fail.
	stub := writeStub(t, "exit 0\n")
	c := &Client{Bin: stub, StateDir: t.TempDir()}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err == nil {
		t.Fatal("expected error when no graph.json produced, got nil")
	}
}

func TestBuildCodeOnly_EmptyRepoPath(t *testing.T) {
	if err := New(t.TempDir()).BuildCodeOnly(context.Background(), Folder{}); err == nil {
		t.Fatal("expected error for empty repoPath")
	}
}

// Real-byte coverage: when graphify is actually installed (dev hosts + the
// daemon image), drive it for real and assert a code-only build yields a
// non-empty node set. Skips in environments without graphify (e.g. the bare
// CI image) — the stub tests above cover the wrapper contract there.
func TestBuildCodeOnly_RealGraphify(t *testing.T) {
	c := New(t.TempDir())
	if !c.Available() {
		t.Skip("real graphify not on PATH")
	}
	// A person who keeps their home in git, and lets it ignore everything else there.
	home := t.TempDir()
	t.Setenv("HOME", home)
	put(t, filepath.Join(home, ".git/HEAD"), "ref: refs/heads/main\n")
	put(t, filepath.Join(home, ".gitignore"), "*\n")
	c.StateDir = filepath.Join(home, ".local/state/chepherd")
	repo := t.TempDir()
	src := "package main\nfunc add(a, b int) int { return a + b }\nfunc main() { println(add(1, 2)) }\n"
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Fatalf("real graphify build: %v", err)
	}
	data, err := os.ReadFile(c.GraphPath(repo))
	if err != nil {
		t.Fatalf("read graph.json: %v", err)
	}
	var g struct {
		Nodes []json.RawMessage `json:"nodes"`
	}
	if err := json.Unmarshal(data, &g); err != nil {
		t.Fatalf("parse graph.json: %v", err)
	}
	if len(g.Nodes) == 0 {
		t.Errorf("real graphify produced 0 nodes for a non-empty repo")
	}
}
