package graphify

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// calls is how often a stub that writes a line per call was started.
func calls(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return strings.Count(string(b), "\n")
}

func put(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// Also when it fails: else each agent of a team takes every processor in turn.
func TestAgentsThatStartTogetherShareABuild(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	log, end := filepath.Join(dir, "log"), filepath.Join(dir, "end")
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "echo x >> '"+log+"'\nwhile ! [ -e '"+end+"' ]; do sleep 0.05; done\nexit 1\n")}
	var wg sync.WaitGroup
	for range 3 {
		root := open(t, repo)
		wg.Go(func() {
			if err := c.BuildCodeOnly(context.Background(), repo, root); err == nil {
				t.Error("an agent was told that the graph is there")
			}
		})
	}
	time.Sleep(time.Second)
	put(t, end, "")
	wg.Wait()
	if n := calls(t, log); n != 1 {
		t.Errorf("%d builds, want 1", n)
	}
}

func TestARepositoryIsBuiltAgainWhenAFileChanged(t *testing.T) {
	repo, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "echo x >> '"+log+"'\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")}
	main, other := filepath.Join(repo, "main.py"), filepath.Join(repo, "pkg/other.py")
	put(t, main, "a = 1")
	want := 0
	for _, step := range []struct {
		what  string
		do    func() error
		again bool
	}{
		{"the first start", func() error { return nil }, true},
		{"nothing changed", func() error { return nil }, false},
		{"a file changed and kept its size", func() error {
			put(t, main, "a = 2")
			return os.Chtimes(main, time.Time{}, time.Now().Add(time.Minute))
		}, true},
		{"a new file", func() error { put(t, other, "b"); return nil }, true},
		{"a file that graphify does not read", func() error { put(t, filepath.Join(repo, "node_modules/x.py"), "x"); return nil }, false},
		{"another name", func() error { return os.Rename(other, other+".py") }, true},
		{"a file is gone", func() error { return os.Remove(other + ".py") }, true},
		{"the graph is gone", func() error { return os.Remove(c.GraphPath(repo)) }, true},
		{"another graphify", func() error { return os.Chtimes(c.Bin, time.Time{}, time.Now().Add(time.Minute)) }, true},
		{"nothing changed since", func() error { return nil }, false},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		if err := c.BuildCodeOnly(context.Background(), repo, open(t, repo)); err != nil {
			t.Fatalf("%s: %v", step.what, err)
		}
		if step.again {
			want++
		}
		if n := calls(t, log); n != want {
			t.Fatalf("%s: %d builds in all, want %d", step.what, n, want)
		}
	}
}

func TestTheTimeOfABuildDoesNotCountTheWaiting(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Limit: 6 * time.Second,
		Bin: writeStub(t, "echo begin >> '"+log+"'\nsleep 4\necho end >> '"+log+"'\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")}
	var wg sync.WaitGroup
	for range 2 {
		repo := t.TempDir()
		root := open(t, repo)
		wg.Go(func() {
			if err := c.BuildCodeOnly(context.Background(), repo, root); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if b, _ := os.ReadFile(log); string(b) != "begin\nend\nbegin\nend\n" {
		t.Errorf("not one build after the other: %q", b)
	}
}

// graphify starts a process for each processor. One that lives on keeps its
// processor, and the daemon waits for it.
func TestABuildThatTakesTooLongEndsWithAllItsProcesses(t *testing.T) {
	repo, late := t.TempDir(), filepath.Join(t.TempDir(), "late")
	c := &Client{StateDir: t.TempDir(), Limit: time.Second, Bin: writeStub(t, "(sleep 4; echo x > '"+late+"') &\nwait\n")}
	if err := c.BuildCodeOnly(context.Background(), repo, open(t, repo)); err == nil || !strings.Contains(err.Error(), "deadline") {
		t.Errorf("the error does not say that it took too long: %v", err)
	}
	if why := c.WhyNot(repo); !strings.Contains(why, "within 1s") {
		t.Errorf("an agent is told: %q", why)
	}
	ended, end := context.WithCancel(context.Background())
	end()
	if err := c.BuildCodeOnly(ended, repo, open(t, repo)); err == nil || c.WhyNot(repo) != "" {
		t.Errorf("the daemon ends: %v, and an agent is told after its next start: %q", err, c.WhyNot(repo))
	}
	time.Sleep(5 * time.Second)
	if _, err := os.Stat(late); !os.IsNotExist(err) {
		t.Errorf("a process of it lived on: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(c.StateDir, "graphs/*/source")); len(left) > 0 {
		t.Errorf("the copy of the files stays: %q", left)
	}
}

// The kernel can end graphify when the memory is full, and its processes live on.
func TestABuildThatFailsEndsWithAllItsProcesses(t *testing.T) {
	repo, late := t.TempDir(), filepath.Join(t.TempDir(), "late")
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "(sleep 3; echo x > '"+late+"') > /dev/null 2>&1 &\nkill -9 $$\n")}
	if err := c.BuildCodeOnly(context.Background(), repo, open(t, repo)); err == nil {
		t.Error("a graph without graphify")
	}
	if why := c.WhyNot(repo); !strings.Contains(why, "it found no code, or it failed") {
		t.Errorf("an agent is told: %q", why)
	}
	time.Sleep(4 * time.Second)
	if _, err := os.Stat(late); !os.IsNotExist(err) {
		t.Errorf("a process of it lived on: %v", err)
	}
}

// Else each start of an agent in a large repository takes every processor for the
// whole time, and no graph comes of it.
func TestABuildThatTookTooLongIsNotRepeated(t *testing.T) {
	repo, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Limit: 5 * time.Second,
		Bin: writeStub(t, "echo x >> '"+log+"'\n[ -e \"$2/large.py\" ] && sleep 60\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")}
	large := filepath.Join(repo, "large.py")
	put(t, filepath.Join(repo, "main.py"), "")
	for n, step := range []struct {
		what   string
		do     func()
		builds int
		slow   bool
	}{
		{"a small repository", func() {}, 1, false},
		{"it became large", func() { put(t, large, "a") }, 2, true},
		{"nothing changed", func() {}, 2, true},
		{"the daemon started again", func() { c = &Client{StateDir: c.StateDir, Limit: c.Limit, Bin: c.Bin} }, 2, true},
		{"a file changed", func() { put(t, large, "ab") }, 3, true},
		{"it is small again", func() { _ = os.Remove(large); put(t, filepath.Join(repo, "new.py"), "") }, 4, false},
	} {
		step.do()
		err := c.BuildCodeOnly(context.Background(), repo, open(t, repo))
		if why := c.WhyNot(repo); (err != nil) != step.slow || strings.Contains(why, "within 5s, and Agenity tries again only when a file here has changed") != step.slow {
			t.Errorf("%d %s: %v, and an agent is told: %q", n, step.what, err, why)
		}
		if got := calls(t, log); got != step.builds {
			t.Errorf("%d %s: %d builds in all, want %d", n, step.what, got, step.builds)
		}
	}
}

// graphify adds what is in a graph that it finds to the new one.
func TestAGraphTakesNothingFromTheOneBefore(t *testing.T) {
	repo := t.TempDir()
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "echo x >> \"$GRAPHIFY_OUT/graph.json\"\n")}
	for _, file := range []string{"a.py", "b.py", "c.py"} {
		put(t, filepath.Join(repo, file), "")
		if file == "c.py" {
			c.Bin = writeStub(t, "exit 1\n")
		}
		if err := c.BuildCodeOnly(context.Background(), repo, open(t, repo)); (err != nil) != (file == "c.py") {
			t.Fatal(err)
		}
		if b, err := os.ReadFile(c.GraphPath(repo)); err != nil || string(b) != "x\n" {
			t.Errorf("after %s: %v, %q", file, err, b)
		}
	}
}

// An agent asks for its graph and has to know that waiting does not help.
func TestAFolderThatIsTooLargeGetsNoGraph(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "echo x >> '"+log+"'\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")}
	many, large := t.TempDir(), t.TempDir()
	for i := range mostFiles + 1 {
		put(t, filepath.Join(many, strconv.Itoa(i%100), strconv.Itoa(i)+".py"), "")
	}
	for i := range mostOfAll/mostOfAFile + 1 {
		path := filepath.Join(large, strconv.Itoa(i)+".py")
		put(t, path, "")
		if err := os.Truncate(path, mostOfAFile); err != nil {
			t.Fatal(err)
		}
	}
	for repo, want := range map[string]string{many: "more than 20000 files", large: "larger than 512 MiB"} {
		if err := c.BuildCodeOnly(context.Background(), repo, open(t, repo)); err == nil || !strings.Contains(c.WhyNot(repo), want) {
			t.Errorf("%v; an agent is told: %q, want %q", err, c.WhyNot(repo), want)
		}
	}
	if n := calls(t, log); n != 0 {
		t.Errorf("graphify was started %d times", n)
	}
	if err := os.RemoveAll(filepath.Join(many, "7")); err != nil {
		t.Fatal(err)
	}
	if err := c.BuildCodeOnly(context.Background(), many, open(t, many)); err != nil || c.WhyNot(many) != "" {
		t.Errorf("with fewer files: %v, %q", err, c.WhyNot(many))
	}
}

func TestACopyThatWasLeftIsRemoved(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "a [name] of a person"))
	if err := c.RemoveCopies(); err != nil {
		t.Errorf("without any graph: %v", err)
	}
	put(t, filepath.Join(c.StateDir, "graphs/one/source/.ssh/id"), "private")
	put(t, filepath.Join(c.StateDir, "graphs/one/graph.json"), "{}")
	if err := c.RemoveCopies(); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(filepath.Join(c.StateDir, "graphs/one/source")); !os.IsNotExist(err) {
		t.Errorf("the copy is there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(c.StateDir, "graphs/one/graph.json")); err != nil {
		t.Errorf("the graph is gone: %v", err)
	}
}
