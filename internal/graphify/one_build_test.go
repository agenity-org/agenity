package graphify

import (
	"context"
	"errors"
	"os"
	"os/exec"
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

// later lets time pass for a graph.
func later(t *testing.T, c *Client, repo string, d time.Duration) {
	t.Helper()
	k := c.known(repo)
	for _, at := range []*time.Time{&k.Updated, &k.Completed, &k.Failed} {
		*at = at.Add(-d)
	}
	if err := c.keep(&k); err != nil {
		t.Fatal(err)
	}
}

// Also when it fails: else each agent of a team begins the same anew.
func TestAgentsThatStartTogetherShareABuild(t *testing.T) {
	repo, dir := repository(t), t.TempDir()
	log, end := filepath.Join(dir, "log"), filepath.Join(dir, "end")
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "echo x >> '"+log+"'\nwhile ! [ -e '"+end+"' ]; do sleep 0.05; done\nexit 1\n")}
	var wg sync.WaitGroup
	for range 3 {
		root := folder(t, repo)
		wg.Go(func() {
			if err := c.BuildCodeOnly(context.Background(), root); err == nil {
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

// kinds writes a line per call into log: "update" when it finds the graph from before, else
// "complete".
func kinds(t *testing.T, log, more string) string {
	t.Helper()
	return writeStub(t, "if [ -e \"$GRAPHIFY_OUT/graph.json\" ]; then echo update; else echo complete; fi >> '"+log+"'\n"+more+
		"\necho '{}' > \"$GRAPHIFY_OUT/new\" && mv \"$GRAPHIFY_OUT/new\" \"$GRAPHIFY_OUT/graph.json\"\n")
}

func TestARepositoryIsBuiltAgainWhenAFileChanged(t *testing.T) {
	repo, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Bin: kinds(t, log, "")}
	at := func(path string) string { return filepath.Join(repo, path) }
	put(t, at("main.py"), "a = 1")
	for i := range 40 {
		put(t, at("rest/"+strconv.Itoa(i)+".py"), "")
	}
	put(t, at(".gitignore"), "made/\n")
	want := ""
	for _, step := range []struct {
		what  string
		do    func() error
		kinds string
	}{
		{"the first start", func() error { return nil }, "complete"},
		{"nothing changed", func() error { return nil }, ""},
		{"a file changed and kept its size", func() error {
			put(t, at("main.py"), "a = 2")
			return os.Chtimes(at("main.py"), time.Time{}, time.Now().Add(time.Minute))
		}, "update"},
		{"a new file", func() error { put(t, at("other.py"), "b"); return nil }, "update"},
		{"a file that git ignores", func() error { put(t, at("made/x.py"), "x"); return nil }, ""},
		{"a text", func() error { put(t, at("README.md"), "x"); return nil }, ""},
		{"a picture", func() error { put(t, at("a.png"), "PNG\x00"); return nil }, ""},
		{"another picture", func() error { put(t, at("a.png"), "PNG\x00\x00"); return nil }, ""},
		{"another name", func() error { return os.Rename(at("other.py"), at("another.py")) }, "update"},
		{"a file is gone", func() error { return os.Remove(at("another.py")) }, "update"},
		{"more than a tenth is another", func() error {
			for i := range 6 {
				put(t, at("rest/"+strconv.Itoa(i)+".py"), "another")
			}
			return nil
		}, "complete"},
		{"the graph is gone", func() error { return os.Remove(c.GraphPath(repo)) }, "complete"},
		{"another graphify", func() error { return os.Chtimes(c.Bin, time.Time{}, time.Now().Add(time.Minute)) }, "complete"},
		{"nothing changed since", func() error { return nil }, ""},
		{"nothing changed, so nothing is read", func() error { return errors.Join(os.Chmod(at("main.py"), 0), os.Chmod(at("a.png"), 0)) }, ""},
	} {
		if err := step.do(); err != nil {
			t.Fatal(err)
		}
		later(t, c, repo, restAfterUpdate*c.known(repo).UpdateTook)
		if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
			t.Fatalf("%s: %v", step.what, err)
		}
		if step.kinds != "" {
			want += step.kinds + "\n"
		}
		if got, _ := os.ReadFile(log); string(got) != want {
			t.Fatalf("%s: the builds were %q, want %q", step.what, got, want)
		}
		if k := c.known(repo); step.kinds != "" && time.Since(k.AsOf) > time.Minute || !k.Whole {
			t.Errorf("%s: the graph is of %v, and whole: %v", step.what, k.AsOf, k.Whole)
		}
		if step.kinds == "complete" { // it is as if it had been long ago
			later(t, c, repo, time.Hour)
			k := c.known(repo)
			k.CompleteTook = time.Hour / (restOfComplete - 2)
			if err := c.keep(&k); err != nil {
				t.Fatal(err)
			}
		}
	}
	if out := c.known(repo).Out; len(out) != 1 || out["a.png"] == "" {
		t.Errorf("of the picture it knows %q", out)
	}
}

// graphify's own update loses some links, and each build costs. So an update is followed by a
// complete build, once, and neither comes before the computer had its rest.
func TestAnUpdateIsFollowedByACompleteBuild(t *testing.T) {
	repo, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Bin: kinds(t, log, "")}
	for i := range 40 {
		put(t, filepath.Join(repo, strconv.Itoa(i)+".py"), "")
	}
	change := func() { put(t, filepath.Join(repo, "1.py"), time.Now().String()+strings.Repeat("x", calls(t, log))) }
	want := ""
	for _, step := range []struct {
		what   string
		change bool
		after  time.Duration // since the last one; an update takes a minute, a complete one five
		kind   string
	}{
		{"the first", true, 0, "complete"},
		{"a change at once", true, time.Second, "update"},
		{"one more", true, 4 * time.Minute, ""},
		{"it comes later, also when nothing changes any more", false, 2 * time.Minute, "update"},
		{"nothing changed", false, 80 * time.Minute, ""},
		{"what an update has lost", false, 15 * time.Minute, "complete"},
		{"nothing is owed", false, 1000 * time.Hour, ""},
		{"a change after a long time", true, time.Second, "update"},
		{"agents that write all the time", true, 1000 * time.Hour, "complete"},
	} {
		if step.change {
			change()
		}
		later(t, c, repo, step.after)
		if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
			t.Fatalf("%s: %v", step.what, err)
		}
		if step.kind != "" {
			want += step.kind + "\n"
			k := c.known(repo)
			k.UpdateTook, k.CompleteTook = time.Minute, 5*time.Minute
			if err := c.keep(&k); err != nil {
				t.Fatal(err)
			}
		}
		if got, _ := os.ReadFile(log); string(got) != want {
			t.Fatalf("%s: the builds were %q, want %q", step.what, got, want)
		}
	}
}

// What an update cannot do, a complete build can, and that is no failure.
func TestAnUpdateThatFailsIsMadeAnew(t *testing.T) {
	repo, log := repository(t), filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Bin: kinds(t, log, "[ -e \"$GRAPHIFY_OUT/graph.json\" ] && exit 1"), Tell: func(says string) { t.Errorf("a person is told: %s", says) }}
	for i := range 20 {
		put(t, filepath.Join(repo, strconv.Itoa(i)+".py"), "")
	}
	for range 2 {
		if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
			t.Fatal(err)
		}
		put(t, filepath.Join(repo, "new.py"), "x")
	}
	if got, _ := os.ReadFile(log); string(got) != "complete\nupdate\ncomplete\n" {
		t.Errorf("the builds were %q", got)
	}
}

func TestTheTimeOfABuildDoesNotCountTheWaiting(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Limit: 6 * time.Second,
		Bin: writeStub(t, "echo begin >> '"+log+"'\nsleep 4\necho end >> '"+log+"'\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")}
	var wg sync.WaitGroup
	for range 2 {
		root := folder(t, repository(t))
		wg.Go(func() {
			if err := c.BuildCodeOnly(context.Background(), root); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if b, _ := os.ReadFile(log); string(b) != "begin\nend\nbegin\nend\n" {
		t.Errorf("not one build after the other: %q", b)
	}
}

// graphify starts processes of its own. One that lives on keeps its processor,
// and the daemon waits for it.
func TestABuildThatTakesTooLongEndsWithAllItsProcesses(t *testing.T) {
	repo, late := repository(t), filepath.Join(t.TempDir(), "late")
	c := &Client{StateDir: t.TempDir(), Limit: time.Second, Bin: writeStub(t, "(sleep 4; echo x > '"+late+"') &\nwait\n")}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("the error does not say that it took too long: %v", err)
	}
	if why := c.WhyNot(repo); !strings.Contains(why, "it was not made within 1s; Agenity tries again after an hour") {
		t.Errorf("an agent is told: %q", why)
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
	repo, late := repository(t), filepath.Join(t.TempDir(), "late")
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "(sleep 3; echo x > '"+late+"') > /dev/null 2>&1 &\nkill -9 $$\n")}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err == nil {
		t.Error("a graph without graphify")
	}
	if why := c.WhyNot(repo); !strings.Contains(why, "graphify ended with an error, which stands in the log of Agenity") {
		t.Errorf("an agent is told: %q", why)
	}
	time.Sleep(4 * time.Second)
	if _, err := os.Stat(late); !os.IsNotExist(err) {
		t.Errorf("a process of it lived on: %v", err)
	}
}

// Else a project that gets no graph costs the same again at each start of an agent, for ever.
func TestWhatFailsIsTriedLessAndLess(t *testing.T) {
	repo, log, ok := repository(t), filepath.Join(t.TempDir(), "log"), filepath.Join(t.TempDir(), "ok")
	for i := range 20 {
		put(t, filepath.Join(repo, strconv.Itoa(i)+".py"), "")
	}
	var told []string
	again := func(c *Client) *Client {
		return &Client{StateDir: c.StateDir, Bin: c.Bin, Tell: func(says string) { told = append(told, says) }}
	}
	c := again(&Client{StateDir: t.TempDir(), Bin: writeStub(t, "echo x >> '"+log+"'\n[ -e '"+ok+"' ] || exit 1\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")})
	change := func() {
		put(t, filepath.Join(repo, "main.py"), strings.Repeat("x", 1+len(told)+int(time.Now().UnixNano()%1000)))
	}
	for _, step := range []struct {
		what   string
		do     func()
		builds int
		says   string // to an agent
		told   int
	}{
		{"the first", func() {}, 1, "after an hour", 1},
		{"a file changed", change, 1, "after an hour", 1},
		{"Agenity started again", func() { c = again(c) }, 1, "after an hour", 1},
		{"an hour later", func() { later(t, c, repo, time.Hour) }, 2, "after a day, when a file here has changed", 1},
		{"a day later", func() { later(t, c, repo, 24*time.Hour) }, 2, "after a day, when a file here has changed", 1},
		{"a file changed", change, 3, "after a week, when a file here has changed", 1},
		{"six days later", func() { change(); later(t, c, repo, 6*24*time.Hour) }, 3, "after a week, when a file here has changed", 1},
		{"a week later", func() { later(t, c, repo, 24*time.Hour) }, 4, "after a week, when a file here has changed", 1},
		{"it works again", func() { change(); put(t, ok, ""); later(t, c, repo, 7*24*time.Hour) }, 5, "", 1},
		{"and fails anew", func() { change(); _ = os.Remove(ok) }, 7, "after an hour", 2}, // the update, and the complete one after it
	} {
		step.do()
		err := c.BuildCodeOnly(context.Background(), folder(t, repo))
		if why := c.WhyNot(repo); (err != nil) != (step.says != "") || !strings.HasSuffix(why, step.says) || step.says == "" && why != "" {
			t.Errorf("%s: %v, and an agent is told %q, want %q", step.what, err, why, step.says)
		}
		if got := calls(t, log); got != step.builds || len(told) != step.told {
			t.Errorf("%s: %d builds in all, want %d; a person was told %d times, want %d", step.what, got, step.builds, len(told), step.told)
		}
	}
	name := filepath.Base(repo)
	for i, want := range []string{
		"There is no code map of " + name + ": graphify ended with an error, which stands in the log of Agenity; Agenity tries again after an hour. The agents work without it and read the files themselves.",
		"The code map of " + name + " stays as it was: graphify ended with an error, which stands in the log of Agenity; Agenity tries again after an hour. The agents hear from which time it is.",
	} {
		if len(told) <= i || told[i] != want {
			t.Errorf("a person reads %q, want %q as number %d", told, want, i)
		}
	}
}

// A container that uses too much memory ends with all that is in it. When a build is what did it,
// Agenity comes back, starts its agents and must not do the same again.
func TestABuildWithWhichAgenityEndedIsNotRepeatedAtOnce(t *testing.T) {
	repo, log := repository(t), filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Bin: kinds(t, log, "")}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Fatal(err)
	}
	k := c.known(repo)
	k.Began = "these files"
	if err := c.keep(&k); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(repo, "main.py"), "another")
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err == nil || !strings.Contains(c.WhyNot(repo), "Agenity itself ended while it was being made; Agenity tries again after an hour") || calls(t, log) != 1 {
		t.Errorf("%v, an agent is told %q, and there were %d builds", err, c.WhyNot(repo), calls(t, log))
	}
	later(t, c, repo, time.Hour)
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Error(err)
	}
	// Nobody knows what the killed one had written.
	if b, _ := os.ReadFile(log); string(b) != "complete\ncomplete\n" {
		t.Errorf("an hour later the builds were %q", b)
	}
}

// Agenity is ended for a new version of it. The next one goes on from what was read.
func TestABuildThatWasCutOffGoesOn(t *testing.T) {
	repo, log, begun := repository(t), filepath.Join(t.TempDir(), "log"), filepath.Join(t.TempDir(), "begun")
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "find \"$GRAPHIFY_OUT\" -type f -exec basename {} \\; >> '"+log+"'\nmkdir -p \"$GRAPHIFY_OUT/cache/ast\"\necho half > \"$GRAPHIFY_OUT/manifest.json\"\n"+
		"echo x > \"$GRAPHIFY_OUT/cache/ast/main\"\n[ -e '"+begun+"' ] || { echo x > '"+begun+"'; sleep 60; }\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n"),
		Tell: func(says string) { t.Errorf("a person is told: %s", says) }}
	ctx, end := context.WithCancel(context.Background())
	go func() {
		for _, err := os.Stat(begun); err != nil; _, err = os.Stat(begun) {
			time.Sleep(20 * time.Millisecond)
		}
		end()
	}()
	if err := c.BuildCodeOnly(ctx, folder(t, repo)); !errors.Is(err, context.Canceled) || c.WhyNot(repo) != "" {
		t.Errorf("the daemon ends: %v, and an agent is told after its next start: %q", err, c.WhyNot(repo))
	}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Error(err)
	}
	if b, _ := os.ReadFile(log); string(b) != "main\n" {
		t.Errorf("the next one found %q of what was read", b)
	}
}

// The agents work beside it, on the same computer.
func TestABuildGivesWayToTheAgents(t *testing.T) {
	repo, log := repository(t), filepath.Join(t.TempDir(), "log")
	stub := writeStub(t, "sleep 1\nnice >> '"+log+"'\ncat /proc/self/oom_score_adj >> '"+log+"'\n[ $GRAPHIFY_MAX_WORKERS -le 2 ] && echo few >> '"+log+"'\n[ $1 = update ] && echo '{}' > \"$GRAPHIFY_OUT/graph.json\"\nexit 0\n")
	c := &Client{StateDir: t.TempDir(), Bin: stub}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(log); string(b) != "19\n1000\nfew\n" {
		t.Errorf("its priority, how early it goes when the memory is full, and its processes: %q", b)
	}
	if _, err := c.Explain(context.Background(), c.GraphPath(repo), "a"); err != nil {
		t.Fatal(err)
	}
	usual, err := exec.Command("nice").Output()
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(log); !strings.Contains(string(b), "few\n"+string(usual)+"1000\n") {
		t.Errorf("a question, for which an agent waits: %q", b)
	}
}

func TestABuildLeavesTheMemoryToTheAgents(t *testing.T) {
	repo, log := repository(t), filepath.Join(t.TempDir(), "log")
	for i := range 40 {
		put(t, filepath.Join(repo, strconv.Itoa(i)+".py"), "")
	}
	room, told := int64(0), 0
	c := &Client{StateDir: t.TempDir(), Bin: kinds(t, log, ""), Room: func() (int64, bool) { return room, true }, Tell: func(string) { told++ }}
	for _, step := range []struct {
		what   string
		room   int64
		change bool
		says   string
		builds string
		told   int
	}{
		{"nothing is free", -5 << 20, false, "it needs about 0.1 GB of memory for some minutes, and 0.0 GB are free beside the agents", "", 1},
		{"still", 0, false, "it needs about 0.1 GB of memory", "", 1},
		{"enough, and nobody has to wait for it", needs(41, true), false, "", "complete\n", 1},
		{"too little for an update", needs(41, true), true, "", "complete\ncomplete\n", 1},
		{"enough for one", needs(41, false), true, "", "complete\ncomplete\nupdate\n", 1},
		{"nothing is free, and there is a graph", 0, true, "it needs about 0.1 GB of memory", "complete\ncomplete\nupdate\n", 2},
	} {
		room = step.room
		if step.change {
			put(t, filepath.Join(repo, "main.py"), step.what)
		}
		later(t, c, repo, 6*max(c.known(repo).UpdateTook, c.known(repo).CompleteTook))
		err := c.BuildCodeOnly(context.Background(), folder(t, repo))
		if why := c.WhyNot(repo); (err != nil) != (step.says != "") || !strings.HasPrefix(why, step.says) || step.says == "" && why != "" {
			t.Errorf("%s: %v, and an agent is told %q", step.what, err, why)
		}
		if b, _ := os.ReadFile(log); string(b) != step.builds || told != step.told {
			t.Errorf("%s: the builds were %q, want %q, and a person was told %d times", step.what, b, step.builds, told)
		}
	}
	if _, err := c.Explain(context.Background(), c.GraphPath(repo), "a"); err == nil || !strings.Contains(err.Error(), "ask again later, or read the files") {
		t.Errorf("a question without memory: %v", err)
	}
}

func TestAnAgentHearsHowFarItIs(t *testing.T) {
	repo, dir := repository(t), t.TempDir()
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "step() { while ! [ -e '"+dir+"'/$1 ]; do sleep 0.02; done; }\nstep 1\necho '  AST extraction: 0/7752 uncached files (0%)'\nprintf '  AST extraction: 800/7752 unca'\nstep 2\n"+
		"echo 'ched files (10%) [2 workers]'\nseq 1 500\necho '  AST extraction: 7752/7752 uncached files (100%)'\nstep 3\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")}
	if says, runs := c.Progress(repo); runs {
		t.Errorf("no build runs, and it says %q", says)
	}
	done := make(chan error)
	go func() { done <- c.BuildCodeOnly(context.Background(), folder(t, repo)) }()
	for i, want := range []string{"it has just begun, or waits for another one", "800 of 7752 files are read", "all files are read, and what they say is being joined"} {
		says := ""
		for end := time.Now().Add(10 * time.Second); says != want && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			says, _ = c.Progress(repo)
		}
		if says != want {
			t.Errorf("it says %q, want %q", says, want)
		}
		put(t, filepath.Join(dir, strconv.Itoa(i+1)), "")
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
}

// An agent reads a graph while the next one is made.
func TestAGraphIsReplacedAsAWhole(t *testing.T) {
	repo := repository(t)
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "echo \"$(cat \"$2/main.py\")\" > \"$GRAPHIFY_OUT/new\" && mv \"$GRAPHIFY_OUT/new\" \"$GRAPHIFY_OUT/graph.json\"\n")}
	put(t, filepath.Join(repo, "main.py"), "first")
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Fatal(err)
	}
	old, err := os.Open(c.GraphPath(repo))
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	put(t, filepath.Join(repo, "main.py"), "second")
	later(t, c, repo, time.Hour)
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 100)
	n, _ := old.Read(b)
	if now, _ := os.ReadFile(c.GraphPath(repo)); string(b[:n]) != "first\n" || string(now) != "second\n" {
		t.Errorf("who had the old one open reads %q, and the new one is %q", b[:n], now)
	}
}

// graphify keeps what it has read of a file under what stands in it, and forgets nothing.
func TestWhatWasReadDoesNotGrowForEver(t *testing.T) {
	repo, log := repository(t), filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Bin: kinds(t, log, "mkdir -p \"$GRAPHIFY_OUT/cache/ast\"; ls \"$GRAPHIFY_OUT/cache/ast\" | wc -l >> '"+log+"'")}
	work := filepath.Join(c.folder(repo), "work")
	want := ""
	for _, entries := range []int{102, 103} { // twice the one file, and a hundred
		for i := range entries {
			put(t, filepath.Join(work, "cache/ast", strconv.Itoa(i)), "")
		}
		_ = os.Remove(c.GraphPath(repo))
		if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
			t.Fatal(err)
		}
		want += "complete\n" + map[int]string{102: "102", 103: "0"}[entries] + "\n"
		if b, _ := os.ReadFile(log); string(b) != want {
			t.Errorf("with %d the builds found %q, want %q", entries, b, want)
		}
	}
}

// An agent asks for its graph and has to know that waiting does not help.
func TestAFolderThatIsTooLargeGetsNoGraph(t *testing.T) {
	log := filepath.Join(t.TempDir(), "log")
	told := 0
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "echo x >> '"+log+"'\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n"), Tell: func(string) { told++ }}
	many, large := t.TempDir(), t.TempDir()
	for i := range mostFiles + 1 {
		put(t, filepath.Join(many, strconv.Itoa(i%100), strconv.Itoa(i)+".py"), "")
	}
	for i := range mostOfAll/mostOfAFile + 1 {
		put(t, filepath.Join(large, strconv.Itoa(i)+".py"), strings.Repeat("x", mostOfAFile))
		picture := filepath.Join(many, strconv.Itoa(i)+".png") // these do not count
		put(t, picture, "")
		if err := os.Truncate(picture, mostOfAFile); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		for repo, want := range map[string]string{many: "more than 20000 files of code", large: "larger than 512 MiB"} {
			if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err == nil || !strings.Contains(c.WhyNot(repo), want) {
				t.Errorf("%v; an agent is told: %q, want %q", err, c.WhyNot(repo), want)
			}
		}
	}
	if n := calls(t, log); n != 0 || told != 2 {
		t.Errorf("graphify was started %d times, and a person was told %d times", n, told)
	}
	if err := os.RemoveAll(filepath.Join(many, "7")); err != nil {
		t.Fatal(err)
	}
	if err := c.BuildCodeOnly(context.Background(), folder(t, many)); err != nil || c.WhyNot(many) != "" {
		t.Errorf("with fewer files: %v, %q", err, c.WhyNot(many))
	}
}

// A project that has only begun is no failure, and nobody is told.
func TestAProjectWithoutCode(t *testing.T) {
	repo, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	c := &Client{StateDir: t.TempDir(), Tell: func(says string) { t.Errorf("a person is told: %s", says) },
		Bin: writeStub(t, "echo x >> '"+log+"'\n[ -e \"$2/main.py\" ] || { echo '[graphify watch] No code files found - nothing to rebuild.'; exit 1; }\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")}
	for _, step := range []struct {
		what   string
		do     func()
		builds int
		says   string
	}{
		{"only a text", func() { put(t, filepath.Join(repo, "README.md"), "x") }, 0, errNoCode.Error()},
		{"something that graphify does not know", func() { put(t, filepath.Join(repo, "LICENSE"), "x") }, 1, errNoCode.Error()},
		{"the same", func() {}, 1, errNoCode.Error()},
		{"code", func() { put(t, filepath.Join(repo, "main.py"), "x") }, 2, ""},
		{"it is gone", func() { _ = os.Remove(filepath.Join(repo, "main.py")) }, 3, errNoCode.Error()},
	} {
		step.do()
		err := c.BuildCodeOnly(context.Background(), folder(t, repo))
		_, there := os.Stat(c.GraphPath(repo))
		if why := c.WhyNot(repo); why != step.says || (err != nil) != (step.says != "") || (there == nil) != (step.says == "") {
			t.Errorf("%s: %v, an agent is told %q, and of the graph: %v", step.what, err, why, there)
		}
		if n := calls(t, log); n != step.builds {
			t.Errorf("%s: %d builds, want %d", step.what, n, step.builds)
		}
	}
}

func TestWhoAsksHasSomebodyLookOnceAMinute(t *testing.T) {
	c := New(t.TempDir())
	if !c.Due("/a") || c.Due("/a") || !c.Due("/b") {
		t.Error("not once for each folder")
	}
	c.looked.Store("/a", time.Now().Add(-time.Minute))
	if !c.Due("/a") || c.Due("/a") {
		t.Error("not once more a minute later")
	}
}

func TestFromWhenAGraphIs(t *testing.T) {
	repo, before := repository(t), time.Now()
	c := &Client{StateDir: t.TempDir(), Bin: writeStub(t, "sleep 1\necho '{}' > \"$GRAPHIFY_OUT/graph.json\"\n")}
	if at := c.AsOf(repo); !at.IsZero() {
		t.Errorf("there is none, and it is of %v", at)
	}
	made := before.Add(-time.Hour).Truncate(time.Second) // by an earlier version
	put(t, c.GraphPath(repo), "{}")
	if err := os.Chtimes(c.GraphPath(repo), made, made); err != nil {
		t.Fatal(err)
	}
	if at := c.AsOf(repo); !at.Equal(made) {
		t.Errorf("one of an earlier version is of %v, want %v", at, made)
	}
	if err := c.BuildCodeOnly(context.Background(), folder(t, repo)); err != nil {
		t.Fatal(err)
	}
	// What changes while it is made is not in it.
	if at := c.AsOf(repo); at.Before(before) || time.Since(at) < time.Second {
		t.Errorf("it was begun at %v, and is of %v", before, at)
	}
}

func TestWhatWasLeftIsRemoved(t *testing.T) {
	c := New(filepath.Join(t.TempDir(), "a [name] of a person"))
	if err := c.CleanUp(); err != nil {
		t.Errorf("without any graph: %v", err)
	}
	put(t, filepath.Join(c.StateDir, "graphs/one/source/.ssh/id"), "private")
	put(t, filepath.Join(c.StateDir, "graphs/one/graph.json"), "{}")
	put(t, filepath.Join(c.StateDir, "graphs/one/made-of"), "an earlier version")
	here, gone := repository(t), filepath.Join(t.TempDir(), "gone")
	for _, repo := range []string{here, gone} {
		put(t, c.GraphPath(repo), "{}")
		if err := c.keep(&known{Folder: repo}); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.CleanUp(); err != nil {
		t.Error(err)
	}
	for path, stays := range map[string]bool{
		filepath.Join(c.StateDir, "graphs/one/source"):     false,
		filepath.Join(c.StateDir, "graphs/one/made-of"):    false,
		filepath.Join(c.StateDir, "graphs/one/graph.json"): true,
		c.GraphPath(here):               true,
		filepath.Dir(c.GraphPath(gone)): false,
	} {
		if _, err := os.Stat(path); (err == nil) != stays {
			t.Errorf("%s: %v, want it to stay: %v", path, err, stays)
		}
	}
}
