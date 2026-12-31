package graphify

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// An agent works in the repository and may put links there. graphify would follow
// them, for its own files too.
func TestTheGraphLeadsNowhereElse(t *testing.T) {
	repo, outside, state := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(path, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	link := func(to, path string) {
		t.Helper()
		if err := os.Symlink(to, filepath.Join(repo, path)); err != nil {
			t.Fatal(err)
		}
	}
	for path, body := range map[string]string{
		"graph.json": "the person's", "manifest.json": "the person's", "private.py": "private", "folder/private.py": "private",
	} {
		write(filepath.Join(outside, path), body)
	}
	write(filepath.Join(repo, "main.py"), "main")
	write(filepath.Join(repo, "pkg/part.py"), "part")
	write(filepath.Join(repo, ".git"), "gitdir: private") // a worktree or a submodule
	write(filepath.Join(repo, "node_modules/x.py"), "not needed")
	write(filepath.Join(repo, "large.json"), strings.Repeat("x", mostOfAFile+1))
	link(outside, "graphify-out")
	link(filepath.Join(outside, "private.py"), "stolen.py")
	link(filepath.Join(outside, "folder"), "stolen")
	link("../"+filepath.Base(outside)+"/private.py", "relative.py")
	link("pkg/part.py", "same.py") // it would be in the graph twice
	if err := syscall.Mkfifo(filepath.Join(repo, "pipe.py"), 0o600); err != nil {
		t.Fatal(err)
	}

	// It says what it got, and writes where graphify 0.8.35 does.
	stub := writeStub(t, "cd \"$2\" || exit 1\nfind . -type f -exec cat {} + > \"$GRAPHIFY_OUT/seen\"\nfind . | sort >> \"$GRAPHIFY_OUT/seen\"\ncd - > /dev/null\n"+
		"mkdir -p graphify-out && echo x > graphify-out/manifest.json\necho '{\"nodes\":[]}' > \"$GRAPHIFY_OUT/graph.json\"\n")
	c := &Client{Bin: stub, StateDir: state}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for range 2 {
		if err := c.BuildCodeOnly(ctx, folder(t, repo)); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"graph.json", "manifest.json"} {
		if b, _ := os.ReadFile(filepath.Join(outside, name)); string(b) != "the person's" {
			t.Errorf("%s outside was overwritten: %q", name, b)
		}
	}
	out := filepath.Dir(c.GraphPath(repo))
	seen, err := os.ReadFile(filepath.Join(out, "work/seen"))
	if err != nil {
		t.Fatal(err)
	}
	for _, not := range []string{"private", "stolen", "relative", "pipe", "large", "not needed", "graphify-out", "same.py"} {
		if strings.Contains(string(seen), not) {
			t.Errorf("graphify got %s: %s", not, seen)
		}
	}
	// With .git graphify reads no .gitignore of the folders above the copy.
	for _, want := range []string{"./main.py", "./pkg/part.py", "./.git/HEAD"} {
		if !strings.Contains(string(seen), want) {
			t.Errorf("graphify did not get %s: %s", want, seen)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "source")); !os.IsNotExist(err) {
		t.Errorf("the copy of the files stays: %v", err)
	}
}

// An agent can put a pipe in the place of a file after the daemon saw a file there.
func TestAPipeHoldsNoBuildUp(t *testing.T) {
	repo := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(repo, "pipe.py"), 0o600); err != nil {
		t.Fatal(err)
	}
	files, done := unheld{open(t, repo)}, make(chan bool)
	go func() {
		if f, err := files.Open("pipe.py"); err == nil {
			_ = f.Close()
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Error("the daemon waits at the pipe of an agent")
	}
}
