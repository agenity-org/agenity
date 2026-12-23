package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// crew starts agents that a person picked the account "work" for. The vault may
// also get the newer account "private".
func crew(t *testing.T, roles map[string]Role) (*Runtime, persistence.Store, listedVault) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	vault := listedVault{&inMemoryVault{data: map[string]string{"work": signIn("work", time.Hour)}}, []string{"work", "private"}}
	store, folder := openTestStore(t), t.TempDir()
	r, _ := withFakeClaude(t, t.TempDir(), store, vault)
	for name, role := range roles {
		info, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Team: "crew", Role: role, Cwd: folder, SystemPrompt: "the briefing of " + name, ClaudeTokenID: "work"})
		if err != nil {
			t.Fatal(err)
		}
		r.mu.Lock()
		r.info[info.ID].ClaudeUUID = "talk-" + name
		r.mu.Unlock()
		write(t, conversation(info, name), "{}\n")
	}
	return r, store, vault
}

// conversation is the file of name's conversation in the home of info's agent.
func conversation(info *SessionInfo, name string) string {
	return filepath.Join(info.AgentHomeDir, ".claude", "projects", "-"+strings.ReplaceAll(filepath.ToSlash(info.Cwd), "/", "-"), "talk-"+name+".jsonl")
}

// known is everything the daemon has on an agent: the entry in the list, the row
// and the file.
func known(t *testing.T, r *Runtime, store persistence.Store, name string) string {
	t.Helper()
	sess, info := r.Get(name)
	if info == nil {
		return name + " is gone"
	}
	row, err := store.Sessions().Get(context.Background(), info.ID)
	if err != nil {
		return fmt.Sprintf("%s has no row: %v", name, err)
	}
	b, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%p %s exited=%v role=%s team=%s folder=%s briefing=%q pick=%s account=%s\nrow %s\nfile %s", sess, info.ID, info.Exited,
		info.Role, info.Team, info.Cwd, info.SystemPrompt, info.ClaudeTokenID, info.ClaudeAccount, b, mustRead(t, filepath.Join(r.stateDir, "sessions", info.ID+".json")))
}

// No account works for the next start. Then nobody is stopped for it, and
// everything about the agents is as it was. Once one works, the same call does.
func TestARefusedStartStopsNobody(t *testing.T) {
	for name, call := range map[string]func(*Runtime) (*SessionInfo, error){
		"restart": func(r *Runtime) (*SessionInfo, error) { return r.Restart("b") },
		"handoff": func(r *Runtime) (*SessionInfo, error) { return r.Handoff("a", "b") },
	} {
		for why, status := range map[string]int{"refused": http.StatusUnauthorized, "no answer": http.StatusServiceUnavailable} {
			t.Run(name+"/"+why, func(t *testing.T) {
				r, store, vault := crew(t, map[string]Role{"a": RoleWorker, "b": RoleShepherd})
				e := newTokenEndpoint(t, "work")
				e.answers(says(status))
				_ = vault.UpdateValue("work", signIn("work", -time.Minute))
				before := map[string]string{"a": known(t, r, store, "a"), "b": known(t, r, store, "b")}
				_, target := r.Get("b")

				if info, err := call(r); err == nil {
					t.Errorf("started on %q without an account that works", info.ClaudeAccount)
				}
				for agent, was := range before {
					if is := known(t, r, store, agent); is != was {
						t.Errorf("%s was\n%s\nand is now\n%s", agent, was, is)
					}
				}
				if _, err := os.Stat(conversation(target, "a")); err == nil {
					t.Error("the conversation of a is already with b")
				}
				if t.Failed() {
					return
				}

				want := "work"
				if status == http.StatusUnauthorized {
					want = "private" // the person signs in again
					_ = vault.UpdateValue(want, signIn(want, time.Hour))
				} else {
					e.answers(nil)
				}
				info, err := call(r)
				if err != nil {
					t.Fatal(err)
				}
				if info.ClaudeAccount != want || info.Role != RoleShepherd || info.SystemPrompt != "the briefing of b" {
					t.Errorf("started on %q as %s with the briefing %q", info.ClaudeAccount, info.Role, info.SystemPrompt)
				}
			})
		}
	}
}

// The service that renews accounts is out of reach for a while, and another
// account works. The agent stays on the one that was picked for it.
func TestAnOutageMovesNoAgentToAnotherAccount(t *testing.T) {
	r, _, vault := crew(t, map[string]Role{"a": RoleWorker})
	_ = vault.UpdateValue("private", signIn("private", 8*time.Hour))
	e := newTokenEndpoint(t, "work")
	e.answers(says(http.StatusTooManyRequests))
	_ = vault.UpdateValue("work", signIn("work", -time.Minute))
	if info, err := r.Restart("a"); err == nil {
		t.Errorf("started on %q during the outage", info.ClaudeAccount)
	}
	e.answers(nil)
	info, err := r.Restart("a")
	if err != nil {
		t.Fatal(err)
	}
	if info.ClaudeAccount != "work" || info.ClaudeTokenID != "work" {
		t.Errorf("after the outage the agent runs on %q and its pick is %q, want work", info.ClaudeAccount, info.ClaudeTokenID)
	}
}

// Only a clear refusal says that an account is dead.
func TestOnlyARefusalMakesAnAccountDead(t *testing.T) {
	hangs := func(_ http.ResponseWriter, req *http.Request) { <-req.Context().Done() }
	loginPage := func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "<html>Welcome to our network</html>") }
	for name, c := range map[string]struct {
		answer http.HandlerFunc // nil: nobody listens
		dead   bool
	}{
		"400": {says(http.StatusBadRequest), true}, "401": {says(http.StatusUnauthorized), true}, "403": {says(http.StatusForbidden), true},
		"408": {says(http.StatusRequestTimeout), false}, "429": {says(http.StatusTooManyRequests), false},
		"500": {says(http.StatusInternalServerError), false}, "503": {says(http.StatusServiceUnavailable), false},
		"never answers": {hangs, false}, "nobody listens": {nil, false}, "another page": {loginPage, false},
	} {
		for _, stored := range []string{"work", hostAccount} {
			t.Run(name+"/"+stored, func(t *testing.T) {
				shortRenewals(t)
				machineSignIn(t, signIn("machine", -time.Minute))
				if c.answer != nil {
					newTokenEndpoint(t).answers(c.answer)
				}
				vault := listedVault{&inMemoryVault{data: map[string]string{
					"work":    signIn("work", -time.Minute),
					"private": signIn("private", time.Hour),
				}}, []string{"work", "private"}}
				r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
				_, runsOn, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", ClaudeTokenID: stored})
				switch {
				case c.dead && (err != nil || runsOn != "private"):
					t.Errorf("runs on %q, %v; want the account that works", runsOn, err)
				case !c.dead && (err == nil || !strings.Contains(err.Error(), "cannot be reached; try again")):
					t.Errorf("runs on %q, %v; want an error that says to try again", runsOn, err)
				}
			})
		}
	}
}

// shortRenewals makes a renewal without an answer end soon.
func shortRenewals(t *testing.T) {
	prev := claudeOAuthTimeout
	claudeOAuthTimeout = 300 * time.Millisecond
	t.Cleanup(func() { claudeOAuthTimeout = prev })
}

// Every other start waits while one asks the service, and each question without
// an answer takes ten seconds. So one start asks a silent service once, however
// many expired accounts there are.
func TestOneStartAsksASilentServiceOnce(t *testing.T) {
	for name, c := range map[string]struct {
		pick    string
		oldest  time.Duration // how long the oldest account lives; the others have ended
		refuses string        // the one account the service answers for
		sent    []string
		runsOn  string // none: refused
	}{
		"none picked, an old one works": {"", time.Hour, "", []string{"RT-d"}, "a"},
		"none picked, none works":       {"", -time.Hour, "", []string{"RT-d"}, "d"}, // as always
		"picked":                        {"b", time.Hour, "", []string{"RT-b"}, ""},
		"picked, and refused":           {"b", -time.Hour, "RT-b", []string{"RT-b", "RT-d"}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			shortRenewals(t)
			machineSignIn(t, signIn("machine", -time.Hour))
			e := newTokenEndpoint(t)
			calls := 0
			e.answers(func(w http.ResponseWriter, req *http.Request) {
				if calls++; calls == 1 && c.refuses != "" {
					says(http.StatusUnauthorized)(w, req)
					return
				}
				<-req.Context().Done()
			})
			vault := listedVault{&inMemoryVault{data: map[string]string{"a": signIn("a", c.oldest)}}, []string{"a", "b", "c", "d"}}
			for _, id := range vault.ids[1:] {
				_ = vault.UpdateValue(id, signIn(id, -time.Hour))
			}
			r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
			_, runsOn, err := r.materializeAgentSecrets(SpawnSpec{Name: "agent", ClaudeTokenID: c.pick})
			if runsOn != c.runsOn || (err != nil) != (c.runsOn == "") {
				t.Errorf("runs on %q, %v; want %q", runsOn, err, c.runsOn)
			}
			if err != nil && !strings.Contains(err.Error(), "cannot be reached; try again") {
				t.Errorf("the error does not say what to do: %v", err)
			}
			if sent := e.asked(); !slices.Equal(sent, c.sent) {
				t.Errorf("asked for %v, want %v", sent, c.sent)
			}
		})
	}
}

// stopHook does something while an agent is being stopped.
type stopHook struct {
	*fakeContainerRuntime
	during func()
}

func (s stopHook) StopContainer(name string) error {
	s.during()
	return s.fakeContainerRuntime.StopContainer(name)
}

// The account is chosen before the stop, and the start uses that one: it does not
// choose again when the accounts change in between, and renews nothing twice.
func TestAStartUsesTheAccountChosenBeforeTheStop(t *testing.T) {
	r, _, vault := crew(t, map[string]Role{"a": RoleWorker})
	_ = vault.UpdateValue("private", signIn("private", 8*time.Hour))
	e := newTokenEndpoint(t, "work")
	_ = vault.UpdateValue("work", signIn("work", -time.Minute))
	r.containerRuntime = stopHook{&fakeContainerRuntime{}, func() { _ = vault.UpdateValue("work", signIn("work", -time.Hour)) }}
	info, err := r.Restart("a")
	if err != nil {
		t.Fatal(err)
	}
	if info.ClaudeAccount != "work" || info.ClaudeTokenID != "work" {
		t.Errorf("runs on %q and its pick is %q, want work", info.ClaudeAccount, info.ClaudeTokenID)
	}
	starts, _ := filepath.Glob(filepath.Join(r.stateDir, "agents", "a", "secrets", "spawn-*", "claude-credentials"))
	if len(starts) == 0 || accessTokenIn(mustRead(t, starts[len(starts)-1])) != "AT-work-new" {
		t.Errorf("the agent did not get the renewed token: %v", starts)
	}
	if sent := e.asked(); !slices.Equal(sent, []string{"RT-work"}) {
		t.Errorf("asked for %v, want one renewal", sent)
	}
}

// A shepherd that is to be replaced stays while there is no account for the new
// one. It is tried again until there is, and the new one has the same pick.
func TestTheShepherdIsReplacedOnceAnAccountWorks(t *testing.T) {
	for why, c := range map[string]struct {
		status  int
		private bool // a newer account works all the time
		then    func(*tokenEndpoint, listedVault)
		account string
		pick    string
	}{
		"no answer": {http.StatusServiceUnavailable, true, func(e *tokenEndpoint, _ listedVault) { e.answers(nil) }, "work", "work"},
		"refused": {http.StatusUnauthorized, false, func(_ *tokenEndpoint, v listedVault) {
			_ = v.UpdateValue("private", signIn("private", time.Hour)) // the person signs in again
		}, "private", ""},
	} {
		t.Run(why, func(t *testing.T) {
			r, store, vault := crew(t, map[string]Role{"boss": RoleShepherd})
			if c.private {
				_ = vault.UpdateValue("private", signIn("private", 8*time.Hour))
			}
			r.shepherdHandoffTime, r.credRefreshInterval = 0, 20*time.Millisecond
			e := newTokenEndpoint(t, "work")
			e.answers(says(c.status))
			_ = vault.UpdateValue("work", signIn("work", -time.Minute))
			before := known(t, r, store, "boss")
			sess, old := r.Get("boss")

			done := make(chan struct{})
			go func() { r.respawnShepherd("boss", sess); close(done) }()
			for tries := 0; tries < 3; { // it asks again and again
				select {
				case <-done:
					t.Fatalf("given up; the shepherd was\n%s\nand is now\n%s", before, known(t, r, store, "boss"))
				case <-time.After(10 * time.Millisecond):
					tries += len(e.asked())
				}
			}
			if is := known(t, r, store, "boss"); is != before {
				t.Fatalf("the shepherd was\n%s\nand is now\n%s", before, is)
			}
			c.then(e, vault)
			<-done
			_, info := r.Get("boss")
			if info == nil || info.ID == old.ID {
				t.Fatal("the shepherd was not replaced")
			}
			if info.ClaudeAccount != c.account || info.ClaudeTokenID != c.pick || info.Role != RoleShepherd || info.Team != "crew" {
				t.Errorf("the new shepherd runs on %q with the pick %q, as %s of %s", info.ClaudeAccount, info.ClaudeTokenID, info.Role, info.Team)
			}
			said := 0
			for _, ev := range r.Events(100) {
				if ev.Kind == "shepherd_respawn_failed" {
					said++
				}
			}
			if said != 1 {
				t.Errorf("the refusal is noted %d times, want once", said)
			}
		})
	}
}
