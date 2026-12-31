package runtime

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
)

// A stopped agent is still there. It stays stopped also when Agenity starts anew, and a
// start goes on with its conversation.
func TestAStoppedAgentStays(t *testing.T) {
	for name, comesBack := range map[string]bool{"the agents come back": true, "they do not": false} {
		t.Run(name, func(t *testing.T) {
			p := newPlace(t)
			r := p.daemon()
			was := p.start(r, SpawnSpec{Name: "a", Team: "crew", Role: "tech-lead"})
			p.start(r, SpawnSpec{Name: "b", Team: "crew"})
			p.talked(was)
			ok(t, r.StopAndKeep(Doer{Actor: "tester"}, "a"))
			look := func(r *Runtime) {
				t.Helper()
				if a := waiting(r, "a"); a == nil || a.State != stateStopped || a.Reason != "" || slices.Contains(running(r), "a") {
					t.Errorf("a is %+v, and %v run", a, running(r))
				}
				if s, _ := r.Standing("a"); s.Team != "crew" || !s.Leads() || !s.Stopped || s.Off {
					t.Errorf("a is %+v in its team", s)
				}
			}
			look(r)
			if got := noted(r, "agent_stopped"); len(got) != 1 {
				t.Errorf("the events of the stop are %q", got)
			}
			if err := r.StopAndKeep(Doer{Actor: "tester"}, "a"); err != nil {
				t.Errorf("a second stop: %v", err)
			}
			if _, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code"}); err == nil || !strings.Contains(err.Error(), "an agent that is stopped") {
				t.Errorf("a new agent of that name: %v", err)
			}
			r.Shutdown(10 * time.Second)

			next := p.daemon()
			ok(t, next.LoadAgents(context.Background(), comesBack))
			if comesBack {
				bring(t, next)
				until(t, "b is back", func() bool { return slices.Equal(running(next), []string{"b"}) })
			}
			time.Sleep(100 * time.Millisecond)
			look(next)
			now, err := next.Start("a")
			ok(t, err)
			if now.ClaudeUUID != was.ClaudeUUID || !now.Resumed || now.AgentID != was.AgentID || now.Note != "" || now.AgentHomeDir != was.AgentHomeDir {
				t.Errorf("a was %+v, and is now %+v", was, now)
			}
			if got := p.starts("a", 2)[1]; !strings.Contains(got, "--resume "+was.ClaudeUUID) {
				t.Errorf("a was started with %s", got)
			}
			if !now.AgentCreatedAt.Equal(was.AgentCreatedAt) || now.AgentCreatedAt.IsZero() || !now.CreatedAt.After(was.CreatedAt) {
				t.Errorf("a was created at %s and %s, started at %s and %s", was.AgentCreatedAt, now.AgentCreatedAt, was.CreatedAt, now.CreatedAt)
			}
			next.Shutdown(10 * time.Second)
			last := p.daemon()
			ok(t, last.LoadAgents(context.Background(), true))
			if a := waiting(last, "a"); a == nil || a.State == stateStopped {
				t.Errorf("after its start and a new daemon a is %+v", a)
			}
		})
	}
}

// Whoever types /exit in the terminal of an agent does not lose it: it is stopped, as
// after StopAndKeep, and says why.
func TestAnAgentThatEndsByItselfIsStopped(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	was := p.start(r, SpawnSpec{Name: "a", Team: "crew", Role: "tech-lead"})
	p.talked(was)
	leaves := func(r *Runtime) {
		t.Helper()
		types(t, r, "a", "/exit")
		until(t, "a is listed as stopped", func() bool {
			a := waiting(r, "a")
			return a != nil && a.State == stateStopped && a.Reason == endedByItself
		})
		until(t, "that is saved", func() bool {
			rows, _ := p.saved()
			return len(rows) == 1 && strings.Contains(string(rows[0].Spec), `"stopped":true`)
		})
	}
	look := func(r *Runtime) {
		t.Helper()
		if a := waiting(r, "a"); a == nil || a.State != stateStopped || len(running(r)) != 0 {
			t.Errorf("a is %+v, and %v run", a, running(r))
		}
		if s, _ := r.Standing("a"); s.Team != "crew" || !s.Leads() || !s.Stopped || s.Off {
			t.Errorf("a is %+v in its team", s)
		}
		if err := r.WhyNot("a"); err == nil || !strings.Contains(err.Error(), "is stopped. Start it first") {
			t.Errorf("whoever writes to it is told: %v", err)
		}
		if _, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code"}); err == nil || !strings.Contains(err.Error(), "an agent that is stopped") {
			t.Errorf("a new agent of that name: %v", err)
		}
	}
	leaves(r)
	look(r)
	r.Shutdown(10 * time.Second)

	next := p.daemon()
	ok(t, next.LoadAgents(context.Background(), true))
	bring(t, next)
	time.Sleep(100 * time.Millisecond)
	look(next)
	now, err := next.Start("a")
	ok(t, err)
	if now.ClaudeUUID != was.ClaudeUUID || !now.Resumed || now.AgentID != was.AgentID || now.Note != "" || now.AgentHomeDir != was.AgentHomeDir {
		t.Errorf("a was %+v, and is now %+v", was, now)
	}
	if got := p.starts("a", 2); len(got) != 2 || !strings.Contains(got[1], "--resume "+was.ClaudeUUID) {
		t.Errorf("a was started with %q", got)
	}

	leaves(next)
	now, err = next.Start("a") // in the same daemon
	ok(t, err)
	if now.ClaudeUUID != was.ClaudeUUID || !now.Resumed {
		t.Errorf("a was %+v, and is now %+v", was, now)
	}
	p.starts("a", 3)
	leaves(next)
	ok(t, next.Stop("a"))
	if rows, _ := p.saved(); len(rows) != 0 || waiting(next, "a") != nil {
		t.Errorf("a deleted one is still there, in %d rows", len(rows))
	}
}

// What 0.12.2 has saved has no word about it, and is no stopped agent. What is not
// stopped is written as 0.12.2 writes it.
func TestAStoppedAgentInTheTable(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a"})
	saved := func() string {
		rows, err := p.store.DesiredAgents().List(context.Background())
		ok(t, err)
		return string(rows[0].Spec)
	}
	if strings.Contains(saved(), "stopped") {
		t.Errorf("the row of one that runs is %s", saved())
	}
	ok(t, r.StopAndKeep(Doer{Actor: "tester"}, "a"))
	if !strings.Contains(saved(), `"stopped":true`) {
		t.Errorf("the row of a stopped one is %s", saved())
	}
}

// One that waits to be started again can be stopped too, and is not tried any more.
func TestOneThatWaitsIsStopped(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	p.talked(p.start(first, SpawnSpec{Name: "a"}))
	first.Shutdown(10 * time.Second)
	r := p.daemon()
	ok(t, r.LoadAgents(context.Background(), true))
	ok(t, r.StopAndKeep(Doer{Actor: "tester"}, "a"))
	bring(t, r)
	time.Sleep(200 * time.Millisecond)
	if a := waiting(r, "a"); a == nil || a.State != stateStopped || len(p.starts("a", 1)) != 1 {
		t.Errorf("a is %+v, and was started %d times", a, len(p.starts("a", 1)))
	}
	ok(t, r.Stop("a"))
	if waiting(r, "a") != nil || p.attempts("a") != -1 {
		t.Error("a deleted one is still there")
	}
}

// A stop that is not saved says so. One whose container does not end says so too.
func TestWhatAStopCannotDo(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a"})
	p.start(r, SpawnSpec{Name: "b"})
	r.containerRuntime = stubborn{r.containerRuntime.(*fakeContainerRuntime), "a"}
	if err := r.StopAndKeep(Doer{Actor: "tester"}, "a"); !errors.Is(err, errStillRuns) || waiting(r, "a") == nil {
		t.Errorf("a stop of a container that goes on: %v; a is %+v", err, waiting(r, "a"))
	}
	r.mu.Lock()
	r.desiredRepo = full{r.desiredRepo}
	r.mu.Unlock()
	if err := r.StopAndKeep(Doer{Actor: "tester"}, "b"); !errors.Is(err, ErrNotSaved) || !strings.Contains(err.Error(), "starts again when Agenity does") || waiting(r, "b") == nil {
		t.Errorf("a stop that is not saved: %v; b is %+v", err, waiting(r, "b"))
	}
	if err := r.StopAndKeep(Doer{Actor: "tester"}, "nobody"); err == nil {
		t.Error("nobody was stopped")
	}
}

// A new beginning keeps the agent and its files, and forgets the conversation.
func TestStartFresh(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	was := p.start(r, SpawnSpec{Name: "a"})
	p.talked(was)
	now, err := r.StartFresh("a")
	ok(t, err)
	if now.ClaudeUUID == was.ClaudeUUID || now.AgentID != was.AgentID || now.Resumed || now.AgentHomeDir != was.AgentHomeDir || now.Note != "" {
		t.Errorf("a was %+v, and is now %+v", was, now)
	}
	if got := p.starts("a", 2)[1]; !strings.Contains(got, "--session-id "+now.ClaudeUUID) {
		t.Errorf("a was started with %s", got)
	}
	p.talked(now)
	ok(t, r.StopAndKeep(Doer{Actor: "tester"}, "a"))
	third, err := r.StartFresh("a")
	ok(t, err)
	if third.ClaudeUUID == now.ClaudeUUID || third.Resumed || third.Note != "" || !slices.Equal(running(r), []string{"a"}) {
		t.Errorf("a stopped one is now %+v", third)
	}

	// It is forgotten also when the start fails: what is tried again later begins anew too.
	p.talked(third)
	good := r.spawner
	r.comeBack, r.spawner = true, failing{good, errors.New("no process can be started")}
	if _, err := r.StartFresh("a"); err == nil {
		t.Fatal("it was started all the same")
	}
	r.mu.Lock()
	r.spawner = good
	r.mu.Unlock()
	bring(t, r)
	until(t, "a is back", func() bool { return slices.Equal(running(r), []string{"a"}) })
	if _, last := r.Get("a"); last.ClaudeUUID == third.ClaudeUUID {
		t.Error("it went on with the conversation that it was to forget")
	}
}

// While somebody stops an agent or starts it again, it is listed: else it is gone from
// every list, and from its place on the page, for a moment.
func TestAnAgentIsListedWhileItRestarts(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a"})
	for state, call := range map[comingBack]func() error{
		stateStarting: func() error { _, err := r.Restart(Doer{}, "a"); return err },
		stateStopped:  func() error { return r.StopAndKeep(Doer{Actor: "tester"}, "a") },
	} {
		if state == stateStopped && !slices.Equal(running(r), []string{"a"}) {
			_, err := r.Start("a")
			ok(t, err)
		} else if waiting(r, "a") != nil {
			_, err := r.Start("a")
			ok(t, err)
		}
		seen := map[comingBack]int{}
		done := make(chan error, 1)
		go func() { done <- call() }()
		for ended := false; !ended; time.Sleep(time.Millisecond) {
			select {
			case err := <-done:
				ok(t, err)
				ended = true // and one more look: a stop can be over between two of them
			default:
			}
			r.mu.Lock()
			runs, between := r.info[r.byName["a"]] != nil || r.byName["a"] == spawnPendingSentinel, r.waitingLocked()
			r.mu.Unlock()
			switch {
			case len(between) == 1:
				seen[between[0].ComingBack.State]++
			case !runs || len(between) > 1:
				t.Fatalf("it is listed %d times", len(between))
			}
		}
		if seen[state] == 0 {
			t.Errorf("it was never listed as %s: %v", state, seen)
		}
	}
}

// Who writes to a stopped agent hears that it is stopped, by its name and by its ID.
func TestAWordToAStoppedAgent(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	info := p.start(r, SpawnSpec{Name: "a"})
	if err := errors.Join(r.WhyNot("a"), r.WhyNot(info.AgentID), r.WhyNot("nobody")); err != nil {
		t.Errorf("of one that runs, and of nobody: %v", err)
	}
	deliver := func(to string) error {
		_, err := NewA2ADeliverer(r).Deliver(context.Background(), a2a.Message{MessageID: "m-" + to, ContextID: to, Role: "user", Parts: []a2a.Part{{Text: "hello"}}})
		return err
	}
	ok(t, r.StopAndKeep(Doer{Actor: "tester"}, "a"))
	for _, agent := range []string{"a", info.AgentID} {
		if err := r.WhyNot(agent); err == nil || !strings.Contains(err.Error(), `"a" is stopped`) {
			t.Errorf("of a stopped one: %v", err)
		}
	}
	if err := deliver("a"); err == nil || !strings.Contains(err.Error(), `"a" is stopped`) {
		t.Errorf("a message to it: %v", err)
	}
	if err := deliver("nobody"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("a message to nobody: %v", err)
	}
}

// An agent that is off when a new one takes its name leaves it its home, also when that
// one has a number because another agent had the name before.
func TestTheHomeOfTheOneBefore(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	first := p.start(r, SpawnSpec{Name: "worker"})
	ok(t, r.Rename(Doer{}, "worker", "frontend"))
	second := p.start(r, SpawnSpec{Name: "worker"})
	if second.AgentHomeDir == first.AgentHomeDir {
		t.Skip("the agents have one home here")
	}
	r.Shutdown(10 * time.Second)

	next := p.daemon()
	ok(t, next.LoadAgents(context.Background(), false))
	third := p.start(next, SpawnSpec{Name: "worker"})
	if third.AgentHomeDir != second.AgentHomeDir {
		t.Errorf("the home was %s, and the next one has %s", second.AgentHomeDir, third.AgentHomeDir)
	}
	// Also when the one that has the plain home is gone.
	ok(t, errors.Join(next.Stop("frontend"), next.Stop("worker")))
	fourth := p.start(next, SpawnSpec{Name: "worker"})
	if fourth.AgentHomeDir != second.AgentHomeDir {
		t.Errorf("without the other the home was %s, and the next one has %s", second.AgentHomeDir, fourth.AgentHomeDir)
	}
}

// slowStop is an engine that ends a container when it is told to, and says when it begins.
type slowStop struct {
	*fakeContainerRuntime
	begun, end chan struct{}
}

func (s slowStop) StopContainer(name string) error {
	close(s.begun)
	<-s.end
	return s.fakeContainerRuntime.StopContainer(name)
}

// A place is free only when its container has ended. A new agent there would be ended by
// the stop of the one before.
func TestAPlaceIsFreeWhenItsContainerHasEnded(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a"})
	engine := r.containerRuntime.(*fakeContainerRuntime)
	slow := slowStop{engine, make(chan struct{}), make(chan struct{})}
	r.containerRuntime = slow
	stopped := make(chan error, 1)
	go func() { stopped <- r.Stop("a") }()
	<-slow.begun
	_, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code", Cwd: p.folder})
	if !errors.Is(err, ErrBusy) || !strings.Contains(err.Error(), "is still being stopped") {
		t.Errorf("a new one while the container ends: %v", err)
	}
	close(slow.end)
	ok(t, <-stopped)
	r.containerRuntime = engine
	p.start(r, SpawnSpec{Name: "a"})
}

// While a new agent takes the place of one that is off, nobody else gets that place.
func TestTheHomeOfOneThatIsReplaced(t *testing.T) {
	r := &Runtime{stateDir: t.TempDir(), desired: map[string]*desired{}, byName: map[string]string{}, memberships: map[string]*Membership{}, teams: map[string]*Team{}}
	off := &desired{id: "1", home: "worker", state: stateOff, spec: SpawnSpec{Name: "helper"}}
	r.desired["1"] = off
	first, err := r.reserve(SpawnSpec{Name: "helper"})
	ok(t, err)
	second, err := r.reserve(SpawnSpec{Name: "worker"})
	ok(t, err)
	if first.home != "worker" || second.home == "worker" || second.place == first.place {
		t.Errorf("the one that takes its place has the home %q in %q, the other %q in %q", first.home, first.place, second.home, second.place)
	}

	// Two that have one home since before 0.12.2: the place of the one that is off is its
	// own, also while another start is there instead of it. It is listed again when that fails.
	r.byName = map[string]string{}
	r.desired = map[string]*desired{
		"1": {id: "1", home: "worker", place: "worker", state: stateRuns, spec: SpawnSpec{Name: "worker"}},
		"2": {id: "2", home: "worker", place: "worker-2", state: stateOff, spec: SpawnSpec{Name: "helper"}},
	}
	_, err = r.reserve(SpawnSpec{Name: "helper"})
	ok(t, err)
	third, err := r.reserve(SpawnSpec{Name: "worker-2"})
	ok(t, err)
	if third.place == "worker-2" {
		t.Errorf("another one has its place")
	}
}

func TestNewNames(t *testing.T) {
	for name, want := range map[string]string{"my agent": `Try "my-agent"`, " a": `Try "a"`, "a\tb": `Try "a-b"`, "web/api": "", "": "", "ü.1": "fine"} {
		if err := CheckNewName(name); (err == nil) != (want == "fine") || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", name, err)
		}
	}
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "old one"}) // from before
	p.start(r, SpawnSpec{Name: "b"})
	if err := r.Rename(Doer{}, "b", "my agent"); err == nil || !strings.Contains(err.Error(), "cannot have a space") {
		t.Errorf("a new name with a space: %v", err)
	}
	ok(t, r.StopAndKeep(Doer{Actor: "tester"}, "old one"))
	if _, err := r.Start("old one"); err != nil {
		t.Errorf("one that has such a name: %v", err)
	}
}
