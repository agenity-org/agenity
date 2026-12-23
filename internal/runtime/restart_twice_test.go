package runtime

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// startHook does something while an agent is being started.
type startHook struct {
	AgentSpawner
	during func() error
}

func (s startHook) Spawn(ctx context.Context, req SpawnRequest) (*SpawnArtifact, error) {
	if err := s.during(); err != nil {
		return nil, err
	}
	return s.AgentSpawner.Spawn(ctx, req)
}

// The moments of a restart, in their order.
var moments = []string{"the account is chosen", "the old one stops", "the new one starts"}

// at runs what once when the next restart or handoff of a crew reaches the moment.
func at(t *testing.T, moment string, r *Runtime, vault listedVault, what func()) {
	t.Helper()
	var done atomic.Bool
	during := func() {
		if done.CompareAndSwap(false, true) {
			what()
		}
	}
	switch moment {
	case moments[0]:
		newTokenEndpoint(t, "work").during = during
		_ = vault.UpdateValue("work", signIn("work", -time.Minute))
	case moments[1]:
		whileStopping(r, during)
	case moments[2]:
		r.spawner = startHook{r.spawner, func() error { during(); return nil }}
	}
}

// atOnce is the error of a call. A call that waits or panics is an error of its
// own, and the lock is given back so that the test can go on.
func atOnce(r *Runtime, call func() error) error {
	done := make(chan error, 1)
	go func() {
		defer func() {
			if p := recover(); p != nil {
				err := fmt.Errorf("panic: %v", p)
				time.Sleep(50 * time.Millisecond)
				if !r.mu.TryLock() {
					err = fmt.Errorf("%w, and the lock is held for good", err)
				}
				r.mu.Unlock()
				done <- err
			}
		}()
		done <- call()
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(2 * time.Second):
		return errors.New("it does not return")
	}
}

// ids are the sessions that the daemon has for the agent.
func ids(r *Runtime, name string) (out []string) {
	for _, info := range r.List() {
		if info.Name == name {
			out = append(out, info.ID)
		}
	}
	return out
}

func restart(r *Runtime, name string) error { _, err := r.Restart(name); return err }
func handoff(r *Runtime, source, target string) error {
	_, err := r.Handoff(source, target)
	return err
}

// newB are the calls that stop b to start it again. A handoff stops a as well.
var newB = map[string]func(*Runtime) error{
	"restart": func(r *Runtime) error { return restart(r, "b") },
	"handoff": func(r *Runtime) error { return handoff(r, "a", "b") },
	"replacement": func(r *Runtime) error {
		sess, _ := r.Get("b")
		_, _, err := r.ReplaceShepherd(SpawnSpec{Name: "b", AgentSlug: "claude-code", Role: RoleShepherd, ClaudeTokenID: "work"}, sess)
		return err
	},
}

// While an agent is restarted, handed off or replaced, a second Restart or Handoff
// of it returns at once and says why. It changes nothing, and works afterwards.
func TestASecondRestartLeavesTheFirstAlone(t *testing.T) {
	for name, first := range map[string]struct {
		busy []string
		from int // the first moment in which they are busy
	}{
		"restart": {[]string{"b"}, 0},
		"handoff": {[]string{"a", "b"}, 0},
		// It may wait for an account for hours, and a person can restart the agent then.
		"replacement": {[]string{"b"}, 1},
	} {
		for _, moment := range moments[first.from:] {
			t.Run(name+", "+moment, func(t *testing.T) {
				r, _, vault := crew(t, map[string]Role{"a": RoleWorker, "b": RoleWorker, "c": RoleWorker})
				was := map[string][]string{"a": ids(r, "a"), "b": ids(r, "b"), "c": ids(r, "c")}
				reached := false
				at(t, moment, r, vault, func() {
					reached = true
					for _, agent := range first.busy {
						for what, second := range map[string]func() error{
							"restart of":   func() error { return restart(r, agent) },
							"handoff from": func() error { return handoff(r, agent, "c") },
							"handoff to":   func() error { return handoff(r, "c", agent) },
						} {
							if err := atOnce(r, second); err == nil || !strings.Contains(err.Error(), `"`+agent+`" is being restarted or handed off`) {
								t.Errorf("a %s %s: %v", what, agent, err)
							}
						}
					}
				})
				if err := newB[name](r); err != nil {
					t.Error(err)
				}
				if !reached {
					t.Fatal("the test did not reach the moment")
				}
				if is := ids(r, "c"); !slices.Equal(is, was["c"]) {
					t.Errorf("c was %v and is now %v", was["c"], is)
				}
				if is := ids(r, "b"); len(is) != 1 || is[0] == was["b"][0] {
					t.Errorf("b was %v and is now %v, want one new session", was["b"], is)
				}
				if t.Failed() {
					return
				}
				if name == "handoff" { // it stopped the source
					if _, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code", ClaudeTokenID: "work"}); err != nil {
						t.Fatal(err)
					}
				}
				for _, agent := range first.busy {
					if err := restart(r, agent); err != nil {
						t.Errorf("a restart of %s afterwards: %v", agent, err)
					}
				}
			})
		}
	}
}

// Whatever ends a restart or a handoff, the agents can be restarted again.
func TestAFailedRestartKeepsNobodyBusy(t *testing.T) {
	for why, fails := range map[string]func() error{
		"an error": func() error { return errors.New("no room") },
		"a panic":  func() error { panic("broken") },
	} {
		for name, call := range newB {
			t.Run(name+", "+why, func(t *testing.T) {
				r, _, _ := crew(t, map[string]Role{"a": RoleWorker, "b": RoleWorker})
				works := r.spawner
				r.spawner = startHook{works, fails}
				func() {
					defer func() { _ = recover() }() // as the web server does
					if call(r) == nil {
						t.Error("no error")
					}
				}()
				r.spawner = works
				for _, agent := range []string{"a", "b"} {
					if len(ids(r, agent)) == 0 {
						if _, _, err := r.Spawn(SpawnSpec{Name: agent, AgentSlug: "claude-code", ClaudeTokenID: "work"}); err != nil {
							t.Fatal(err)
						}
					}
					if err := restart(r, agent); err != nil {
						t.Errorf("a restart of %s afterwards: %v", agent, err)
					}
				}
			})
		}
	}
}

// An agent that a person stops stays stopped, also when a restart, a handoff or a
// replacement of it waits for its account just then. Once the old session is
// gone there is nothing to stop, and Stop says so instead of reporting a success.
func TestAStopDuringARestart(t *testing.T) {
	for name, call := range newB {
		for _, moment := range moments {
			t.Run(name+", "+moment, func(t *testing.T) {
				r, _, vault := crew(t, map[string]Role{"a": RoleWorker, "b": RoleWorker})
				source := ids(r, "a")
				var stop error
				at(t, moment, r, vault, func() { stop = r.Stop("b") })
				err := call(r)
				if moment == moments[0] {
					if stop != nil || err == nil || len(ids(r, "b")) != 0 {
						t.Errorf("the stop: %v; the %s: %v; sessions of b: %v; want b stopped", stop, name, err, ids(r, "b"))
					}
					if is := ids(r, "a"); !slices.Equal(is, source) {
						t.Errorf("a was %v and is now %v", source, is)
					}
					return
				}
				if stop == nil || !strings.Contains(stop.Error(), `"b" is being restarted or handed off`) {
					t.Errorf("the stop: %v", stop)
				}
				if err != nil || len(ids(r, "b")) != 1 {
					t.Errorf("the %s: %v; sessions of b: %v", name, err, ids(r, "b"))
				}
				if err := r.Stop("b"); err != nil || len(ids(r, "b")) != 0 {
					t.Errorf("a stop afterwards: %v; sessions of b: %v", err, ids(r, "b"))
				}
			})
		}
	}
}

// An agent that was stopped and started anew while the account was chosen is
// another one, and is left alone.
func TestAnotherAgentOfThatNameIsLeftAlone(t *testing.T) {
	for name, call := range newB {
		t.Run(name, func(t *testing.T) {
			r, _, vault := crew(t, map[string]Role{"a": RoleWorker, "b": RoleWorker})
			want := map[string][]string{"a": ids(r, "a")}
			at(t, moments[0], r, vault, func() {
				_ = r.Stop("b")
				if _, _, err := r.Spawn(SpawnSpec{Name: "b", AgentSlug: "claude-code", ClaudeTokenID: noAccount}); err != nil {
					t.Error(err)
				}
				want["b"] = ids(r, "b")
			})
			if call(r) == nil {
				t.Error("no error")
			}
			for agent, was := range want {
				if is := ids(r, agent); !slices.Equal(is, was) {
					t.Errorf("%s was %v and is now %v", agent, was, is)
				}
			}
		})
	}
}

// A restart that is under way when a shepherd is to be replaced may still fail, and
// then nobody has replaced it. So the replacement is tried again, with the account
// that works by then.
func TestTheReplacementWaitsForARestart(t *testing.T) {
	r, _, vault := crew(t, map[string]Role{"boss": RoleShepherd})
	r.shepherdHandoffTime, r.credRefreshInterval = 0, 20*time.Millisecond
	sess, old := r.Get("boss")
	_, release, err := r.claim("boss")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { r.respawnShepherd("boss", sess); close(done) }()
	for len(noted(r, "shepherd_respawn_failed")) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond) // some more tries
	if is := ids(r, "boss"); !slices.Equal(is, []string{old.ID}) {
		t.Errorf("the shepherd was %s and is now %v", old.ID, is)
	}
	_ = vault.UpdateValue("work", "{}") // it dies meanwhile
	_ = vault.UpdateValue("private", signIn("private", time.Hour))
	release()
	<-done
	_, info := r.Get("boss")
	if info == nil || info.ID == old.ID || info.ClaudeAccount != "private" {
		t.Errorf("the shepherd is now %+v, want a new one on the account that works", info)
	}
	if said := noted(r, "shepherd_respawn_failed"); len(said) != 1 || !strings.Contains(said[0], "is being restarted or handed off") {
		t.Errorf("noted: %q", said)
	}
}

// noted are the texts of the events of this kind.
func noted(r *Runtime, kind string) (out []string) {
	for _, ev := range r.Events(100) {
		if ev.Kind == kind {
			out = append(out, ev.Body)
		}
	}
	return out
}

// The name of an agent is taken before there is an agent. Whoever asks for it by
// name until then gets an error. It was a panic, most of them with the lock held.
func TestAnAgentThatStillStarts(t *testing.T) {
	r, _, _ := crew(t, map[string]Role{"a": RoleWorker})
	works := r.spawner
	r.shepherdHandoffTime = 0
	r.spawner = startHook{works, func() error {
		for what, call := range map[string]func() error{
			"Assign":          func() error { return r.Assign("new", "crew", RoleWorker) },
			"SetScorecard":    func() error { return r.SetScorecard("a", "new", Scorecard{}) },
			"RecordVerdict":   func() error { return r.RecordVerdict("a", "new", "praise", "") },
			"UpdateStatSheet": func() error { return r.UpdateStatSheet("new", AgentStatSheet{}) },
			"PokePrompt":      func() error { return r.PokePrompt("new", "hello") },
			"Pause":           func() error { return r.Pause("new", true) },
			"SetIcon":         func() error { return r.SetIcon("new", "x") },
			"Rename":          func() error { return r.Rename("new", "newer") },
			"Restart":         func() error { return restart(r, "new") },
			"Handoff from":    func() error { return handoff(r, "new", "a") },
			"Handoff to":      func() error { return handoff(r, "a", "new") },
			"Stop":            func() error { return r.Stop("new") },
		} {
			if err := atOnce(r, call); err == nil || !strings.Contains(err.Error(), `"new" is still being started`) {
				t.Errorf("%s: %v", what, err)
			}
		}
		if err := atOnce(r, func() error { r.respawnShepherd("new", nil); return nil }); err != nil {
			t.Errorf("respawnShepherd: %v", err)
		}
		return nil
	}}
	if _, _, err := r.Spawn(SpawnSpec{Name: "new", AgentSlug: "claude-code", ClaudeTokenID: "work"}); err != nil {
		t.Fatal(err)
	}
	if n := len(ids(r, "new")); n != 1 {
		t.Errorf("%d sessions of the new agent, want one", n)
	}
	if err := r.Pause("new", true); err != nil {
		t.Errorf("Pause once it runs: %v", err)
	}
}
