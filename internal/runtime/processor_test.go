package runtime

import (
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// An agent beside the daemon comes after it when both want the processor. One with a container of
// its own does not: there the machine shares it out. Agenity itself does not either: a person
// waits for its answer.
func TestAgentsComeAfterTheDaemon(t *testing.T) {
	if goruntime.GOOS != "linux" {
		t.Skip("only Linux has a priority for each thread")
	}
	out, err := exec.Command("nice").Output()
	if err != nil {
		t.Fatal(err)
	}
	own, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	for name, c := range map[string]struct {
		beside bool
		id     string
		want   int
	}{
		"beside the daemon":          {true, "", min(own+agentsAfter, 19)},
		"in a container":             {false, "", own},
		"Agenity itself, beside it":  {true, itselfID, own},
		"Agenity itself, in its own": {false, itselfID, own},
	} {
		r := &Runtime{containerRuntime: &fakeContainerRuntime{}}
		if c.beside {
			r.containerRuntime = &BareExecRuntime{}
		}
		if got := own + r.after(c.id); got != c.want && !(c.want == 19 && got > 19) {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}

	// A real start: the program itself says it.
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	home, bin, said := t.TempDir(), t.TempDir(), filepath.Join(t.TempDir(), "said")
	t.Setenv("HOME", home)
	program := asClaude + "nice > " + said + ".new; mv " + said + ".new " + said + "\nexec sleep 60\n"
	write(t, filepath.Join(home, ".claude", signInFileName), "max") // somebody is signed in
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte(program), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: t.TempDir(), ByPerson: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("ann") })
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if b, err := os.ReadFile(said); err == nil {
			if got := strings.TrimSpace(string(b)); got != strconv.Itoa(min(own+agentsAfter, 19)) {
				t.Errorf("the program of the agent runs with %s, and the daemon with %d", got, own)
			}
			return
		}
		if time.Now().After(end) {
			t.Fatal("the program of the agent said nothing")
		}
	}
}

// The number of agents waits for nobody. While somebody else works with the state it is the last one.
func TestTheNumberOfAgentsWaitsForNobody(t *testing.T) {
	r := &Runtime{info: map[string]*SessionInfo{"1": {ID: "1"}, "2": {ID: "2", AgentID: itselfID}}}
	if n := r.Count(); n != 1 {
		t.Fatalf("%d agents, want 1: no list has Agenity itself", n)
	}
	r.mu.Lock()
	r.info["3"] = &SessionInfo{ID: "3"}
	got := make(chan int, 1)
	go func() { got <- r.Count() }()
	select {
	case n := <-got:
		if n != 1 {
			t.Errorf("%d agents while somebody works with them, want the last number, 1", n)
		}
	case <-time.After(5 * time.Second):
		t.Error("the number waits for whoever works with the agents")
	}
	r.mu.Unlock()
	if n := r.Count(); n != 2 {
		t.Errorf("%d agents afterwards, want 2", n)
	}
}
