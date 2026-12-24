package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// No test here reaches the real token endpoint: one that sets up no stand-in
// gets no answer.
func init() { claudeOAuthTokenEndpointOverride = "http://127.0.0.1:1" }

// tokenEndpoint stands in for the real one: a refresh token works once.
type tokenEndpoint struct {
	mu     sync.Mutex
	live   map[string]bool
	sent   []string
	during func()           // happens while the call is under way
	answer http.HandlerFunc // instead of the normal answer
}

// answers makes the service answer like this from now on, nil for normally.
func (e *tokenEndpoint) answers(how http.HandlerFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.answer = how
}

// asked is what was sent to the service since the last call of asked.
func (e *tokenEndpoint) asked() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	sent := e.sent
	e.sent = nil
	return sent
}

// says is an answer with only a status.
func says(status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) { http.Error(w, http.StatusText(status), status) }
}

// refuses is what the service answers about a token that is spent or revoked.
var refuses = replies(http.StatusUnauthorized, `{"error":"invalid_grant","error_description":"Refresh token not found or invalid"}`)

// replies is an answer with a body.
func replies(status int, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		fmt.Fprint(w, body)
	}
}

// newTokenEndpoint takes the refresh token of each of these accounts.
func newTokenEndpoint(t *testing.T, accounts ...string) *tokenEndpoint {
	t.Helper()
	e := &tokenEndpoint{live: map[string]bool{}}
	for _, name := range accounts {
		e.live["RT-"+name] = true
	}
	srv := httptest.NewServer(e)
	prev := claudeOAuthTokenEndpointOverride
	claudeOAuthTokenEndpointOverride = srv.URL
	t.Cleanup(func() {
		claudeOAuthTokenEndpointOverride = prev
		srv.Close()
	})
	return e
}

func (e *tokenEndpoint) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	raw, _ := io.ReadAll(req.Body)
	_ = json.Unmarshal(raw, &body)
	e.mu.Lock()
	e.sent = append(e.sent, body.RefreshToken)
	if how := e.answer; how != nil {
		e.mu.Unlock()
		how(w, req)
		return
	}
	defer e.mu.Unlock()
	if e.during != nil {
		e.during()
	}
	if !e.live[body.RefreshToken] {
		refuses(w, req)
		return
	}
	delete(e.live, body.RefreshToken)
	name := strings.TrimPrefix(body.RefreshToken, "RT-")
	fmt.Fprintf(w, `{"access_token":"AT-%[1]s-new","refresh_token":"RT-%[1]s-new","expires_in":3600}`, name)
}

// signIn is a credentials file of an account whose token lives for left.
func signIn(account string, left time.Duration) string {
	return fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"AT-%[1]s","refreshToken":"RT-%[1]s","expiresAt":%[2]d}}`, account, time.Now().Add(left).UnixMilli())
}

func accessTokenIn(payload string) string {
	var doc struct {
		ClaudeAiOauth struct {
			AccessToken string `json:"accessToken"`
		} `json:"claudeAiOauth"`
	}
	_ = json.Unmarshal([]byte(payload), &doc)
	return doc.ClaudeAiOauth.AccessToken
}

// machineSignIn puts a sign-in into a new home and returns its path.
func machineSignIn(t *testing.T, payload string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".claude", ".credentials.json")
	write(t, path, payload)
	return path
}

// A person who picks an account gets that account, also when the sign-in of the
// machine lives longer. Only an account that is dead gives way.
func TestAPickedAccountIsUsedAsLongAsItWorks(t *testing.T) {
	for name, c := range map[string]struct {
		pick             string
		account, machine time.Duration // how long each one lives
		renewable        []string
		token, runsOn    string
	}{
		"works":                       {"test-token", time.Hour, 8 * time.Hour, nil, "AT-mine", "test-token"},
		"can be renewed":              {"test-token", -time.Hour, 8 * time.Hour, []string{"mine"}, "AT-mine-new", "test-token"},
		"is dead":                     {"test-token", -time.Hour, 8 * time.Hour, nil, "AT-machine", hostAccount},
		"is dead, the machine's ends": {"test-token", -time.Hour, -time.Minute, []string{"machine"}, "AT-machine-new", hostAccount},
		"none picked":                 {"", time.Hour, 8 * time.Hour, nil, "AT-machine", hostAccount},
		"the machine's picked":        {hostAccount, 8 * time.Hour, time.Hour, nil, "AT-machine", hostAccount},
	} {
		t.Run(name, func(t *testing.T) {
			machineSignIn(t, signIn("machine", c.machine))
			newTokenEndpoint(t, c.renewable...)
			vault := &inMemoryVault{data: map[string]string{"test-token": signIn("mine", c.account)}}
			r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
			dir, runsOn, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", ClaudeTokenID: c.pick})
			if err != nil {
				t.Fatal(err)
			}
			if got := accessTokenIn(mustRead(t, filepath.Join(dir, "claude-credentials"))); got != c.token {
				t.Errorf("the agent got %s, want %s", got, c.token)
			}
			if runsOn != c.runsOn {
				t.Errorf("noted as running on %q, want %q", runsOn, c.runsOn)
			}
		})
	}
}

// listedVault is a vault with more than one account, the newest one last.
type listedVault struct {
	*inMemoryVault
	ids []string
}

func (v listedVault) ListByProvider(string) []VaultCredMeta {
	var out []VaultCredMeta
	for _, id := range v.ids {
		if _, err := v.GetValue(id); err == nil {
			out = append(out, VaultCredMeta{ID: id, Provider: "claude-oauth", Label: map[string]string{"old": "work"}[id]})
		}
	}
	return out
}

// fullVault cannot store anything.
type fullVault struct{ VaultProvider }

func (fullVault) UpdateValue(string, string) error { return errors.New("disk full") }

// An account that neither works nor can be renewed counts as none at the next
// start, whether a person picked it or a restored session ran on it. The agent
// gets the account it would get if none had been named.
func TestADeadAccountCountsAsNone(t *testing.T) {
	const dead, gone = -time.Hour, time.Duration(0)
	for name, c := range map[string]struct {
		stored                string
		older, newer, machine time.Duration // how long each one lives
		locked                bool          // the machine's file cannot be written
		renewable             []string
		token, runsOn         string // none: the start is refused
	}{
		"a new sign-in is there":         {"older", dead, time.Hour, gone, false, nil, "AT-newer", "newer"},
		"the new one can be renewed":     {"older", dead, dead, gone, false, []string{"newer"}, "AT-newer-new", "newer"},
		"it was deleted":                 {"older", gone, time.Hour, gone, false, nil, "AT-newer", "newer"},
		"the machine's lives longer":     {"older", dead, time.Hour, 8 * time.Hour, false, nil, "AT-machine", hostAccount},
		"the vault's lives longer":       {"older", dead, 8 * time.Hour, time.Hour, false, nil, "AT-newer", "newer"},
		"it is the newest":               {"newer", time.Hour, dead, gone, false, nil, "AT-older", "older"},
		"the newest is dead as well":     {"removed", time.Hour, dead, gone, false, nil, "AT-older", "older"},
		"the machine's file is gone":     {hostAccount, gone, time.Hour, gone, false, nil, "AT-newer", "newer"},
		"the machine's is refused":       {hostAccount, gone, time.Hour, dead, false, nil, "AT-newer", "newer"},
		"the machine's cannot be stored": {hostAccount, gone, time.Hour, dead, true, []string{"machine"}, "AT-newer", "newer"},
		"no account works":               {"older", dead, dead, dead, false, nil, "", ""},
		"no account works, not stored":   {"older", dead, dead, dead, true, nil, "", ""},
		"the machine's alone is dead":    {hostAccount, gone, gone, dead, false, nil, "", ""},
		"the machine's alone is gone":    {hostAccount, gone, gone, gone, false, nil, "", ""},
	} {
		for how, spec := range map[string]SpawnSpec{
			"picked":   {Name: "a", ClaudeTokenID: c.stored},
			"restored": {Name: "a", ClaudeAccount: c.stored},
		} {
			t.Run(name+"/"+how, func(t *testing.T) {
				if c.locked && os.Geteuid() == 0 {
					t.Skip("root writes anywhere")
				}
				t.Setenv("HOME", t.TempDir())
				if c.machine != gone {
					path := machineSignIn(t, signIn("machine", c.machine))
					if c.locked {
						if err := os.Chmod(path, 0o400); err != nil {
							t.Fatal(err)
						}
					}
				}
				newTokenEndpoint(t, c.renewable...)
				vault := listedVault{&inMemoryVault{data: map[string]string{}}, []string{"older", "newer"}}
				for id, left := range map[string]time.Duration{"older": c.older, "newer": c.newer} {
					if left != gone {
						_ = vault.UpdateValue(id, signIn(id, left))
					}
				}
				r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
				dir, runsOn, err := r.materializeAgentSecrets(spec)
				if c.token == "" {
					if err == nil || !strings.Contains(err.Error(), "no Claude credential available") {
						t.Fatalf("started on %q with the error %v, want the one for no account", runsOn, err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				if got := accessTokenIn(mustRead(t, filepath.Join(dir, "claude-credentials"))); got != c.token || runsOn != c.runsOn {
					t.Errorf("the agent got %s and is noted on %q, want %s and %q", got, runsOn, c.token, c.runsOn)
				}
			})
		}
	}
}

// A long-lived token names neither an end nor a way to renew it. It works as far
// as anybody can tell, so it is no reason to leave the picked account.
func TestATokenWithoutAnEndWorks(t *testing.T) {
	machineSignIn(t, signIn("machine", time.Hour))
	vault := &inMemoryVault{data: map[string]string{"test-token": `{"claudeAiOauth":{"accessToken":"AT-long"}}`}}
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
	if _, runsOn, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", ClaudeTokenID: "test-token"}); err != nil || runsOn != "test-token" {
		t.Errorf("runs on %q, %v; want the picked account", runsOn, err)
	}
}

// The log says which account gave way and what the agent runs on, and claims no
// account that nobody reads. Each case is a process of its own, because the log
// goes to standard error, which every test shares.
func TestTheLogNamesTheAccountThatIsUsed(t *testing.T) {
	cases := map[string]struct {
		pick        string
		old, newest time.Duration
		machine     time.Duration
		bare        bool
		want, never string
		service     int      // what the service answers, 0 for normally
		renewable   []string // the accounts it renews
		full        bool     // the vault cannot store
	}{
		"to the machine": {"old", -time.Hour, -time.Hour, time.Hour, false,
			"agent-7: the account \"work\" (old) has expired and cannot be renewed; the sign-in of this machine is used", "", 0, nil, false},
		"to the vault": {"old", -time.Hour, time.Hour, -time.Hour, false,
			"agent-7: the account \"work\" (old) has expired and cannot be renewed; the account newest is used", "", 0, nil, false},
		"from the machine": {hostAccount, -time.Hour, time.Hour, -time.Hour, false,
			"agent-7: the sign-in of this machine has expired and cannot be renewed; the account newest is used", "", 0, nil, false},
		"deleted": {"removed", -time.Hour, time.Hour, -time.Hour, false,
			"agent-7: the account removed is not there any more; the account newest is used", "", 0, nil, false},
		"nothing works": {"old", -time.Hour, -time.Hour, -time.Hour, false,
			"agent-7: the account \"work\" (old) has expired and cannot be renewed; no other account works", "", 0, nil, false},
		"without containers": {"old", time.Hour, time.Hour, time.Hour, true,
			"agent-7: without containers all agents share the sign-in of this machine; the account \"work\" (old) is not used", "payload from", 0, nil, false},
		"without containers, none picked": {"", time.Hour, 8 * time.Hour, time.Hour, true,
			"agent-7: without containers all agents share the sign-in of this machine\n", "payload from", 0, nil, false},
		"no answer": {pick: "old", old: -time.Hour, newest: time.Hour, machine: time.Hour, service: http.StatusServiceUnavailable,
			want: "agent-7: the account \"work\" (old) has expired: the service that renews Claude sign-ins gives no usable answer; try again in a few minutes (503 ", never: "is used"},
		"not stored": {pick: "old", old: -time.Hour, newest: time.Hour, machine: time.Hour, renewable: []string{"old"}, full: true,
			want: "the account \"work\" (old) was renewed, but the new pair could not be stored: disk full. The stored one is spent", never: "RT-"},
	}
	if c, ok := cases[os.Getenv("ACCOUNT_LOG_CASE")]; ok {
		machineSignIn(t, signIn("machine", c.machine))
		if e := newTokenEndpoint(t, c.renewable...); c.service != 0 {
			e.answers(says(c.service))
		}
		var vault VaultProvider = listedVault{&inMemoryVault{data: map[string]string{
			"old":    signIn("old", c.old),
			"newest": signIn("newest", c.newest),
		}}, []string{"old", "newest"}}
		if c.full {
			vault = fullVault{vault}
		}
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
		if c.bare {
			r.containerRuntime = &BareExecRuntime{}
		}
		_, _, _ = r.materializeAgentSecrets(SpawnSpec{Name: "agent-7", ClaudeTokenID: c.pick})
		return
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(os.Args[0], "-test.run=^TestTheLogNamesTheAccountThatIsUsed$")
			cmd.Env = append(os.Environ(), "ACCOUNT_LOG_CASE="+name)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			if !strings.Contains(string(out), c.want) {
				t.Errorf("the log does not say %q:\n%s", c.want, out)
			}
			if c.never != "" && strings.Contains(string(out), c.never) {
				t.Errorf("the log says %q:\n%s", c.never, out)
			}
		})
	}
}

// While a start waits for its turn, another one renews the same account. What
// the waiting one sends must be what is there when its turn comes.
func TestAStartReadsTheAccountWhenItsTurnComes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	e := newTokenEndpoint(t)
	vault := &inMemoryVault{data: map[string]string{"test-token": signIn("mine", -time.Minute)}}
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
	r.claudeRefreshMu.Lock()
	done := make(chan string)
	go func() {
		dir, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", ClaudeTokenID: "test-token"})
		if err != nil {
			t.Error(err)
		}
		done <- dir
	}()
	time.Sleep(200 * time.Millisecond) // it waits now
	_ = vault.UpdateValue("test-token", signIn("mine-new", time.Hour))
	r.claudeRefreshMu.Unlock()
	if got := accessTokenIn(mustRead(t, filepath.Join(<-done, "claude-credentials"))); got != "AT-mine-new" {
		t.Errorf("got %s, want the pair the other start put into the vault", got)
	}
	if len(e.sent) != 0 {
		t.Errorf("sent the spent refresh token: %v", e.sent)
	}
}

// Somebody signs in on the machine while its old sign-in is being renewed. The
// new one stays, and the agent gets it, whether the renewal worked or not.
func TestASignInDuringARenewalStays(t *testing.T) {
	for name, renewable := range map[string][]string{"renewed": {"machine"}, "refused": nil} {
		t.Run(name, func(t *testing.T) {
			path := machineSignIn(t, signIn("machine", -time.Minute))
			another := signIn("another", 8*time.Hour)
			e := newTokenEndpoint(t, renewable...)
			e.during = func() { write(t, path, another) }
			r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}}
			dir, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", ClaudeTokenID: hostAccount})
			if err != nil {
				t.Fatal(err)
			}
			if got := mustRead(t, path); got != another {
				t.Errorf("the new sign-in was changed to %s", got)
			}
			if got := accessTokenIn(mustRead(t, filepath.Join(dir, "claude-credentials"))); got != "AT-another" {
				t.Errorf("the agent got %s, want AT-another", got)
			}
		})
	}
}

// A file that is half written during the renewal says nothing about who is
// signed in. The new pair must land: the old one is spent.
func TestARenewalSurvivesAHalfWrittenFile(t *testing.T) {
	path := machineSignIn(t, signIn("machine", -time.Minute))
	e := newTokenEndpoint(t, "machine")
	e.during = func() { write(t, path, `{"claudeAiOauth":{"accessTo`) }
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}}
	if _, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "a", ClaudeTokenID: hostAccount}); err != nil {
		t.Fatal(err)
	}
	if got := mustRead(t, path); !strings.Contains(got, "RT-machine-new") {
		t.Errorf("the file is now %s", got)
	}
}

// withFakeClaude returns a runtime whose agents run a claude that only waits,
// and the tokens that the daemon pushed into their containers.
func withFakeClaude(t *testing.T, state string, store persistence.Store, vault VaultProvider) (*Runtime, map[string]string) {
	t.Helper()
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude is installed at the catalog's path")
	}
	bin := t.TempDir()
	write(t, filepath.Join(bin, "claude"), "#!/bin/sh\nexec sleep 60\n")
	if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1") // look for no podman
	r, err := NewWithStore(state, store)
	if err != nil {
		t.Fatal(err)
	}
	r.containerRuntime = &fakeContainerRuntime{}
	r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}
	r.vault = vault
	pushed := map[string]string{}
	r.credPusher = func(agent, _, payload string) error {
		pushed[agent] = accessTokenIn(payload)
		return nil
	}
	t.Cleanup(func() {
		for _, info := range r.List() {
			_ = r.Stop(info.Name)
		}
		r.Close()
	})
	return r, pushed
}

// The daemon renews for each agent the account it started with and no other,
// also after a restart of the daemon, when another account lives longer.
func TestTheRenewalKeepsEachAgentOnItsAccount(t *testing.T) {
	ctx := context.Background()
	machine := machineSignIn(t, signIn("machine", 8*time.Hour))
	vault := &inMemoryVault{data: map[string]string{ // "test-token" is the newest entry
		"test-token": signIn("newest", time.Hour),
		"other":      signIn("other", time.Hour),
	}}
	store, state := openTestStore(t), t.TempDir()
	picks := map[string]string{"on-machine": hostAccount, "on-other": "other", "not-picked": ""}
	want := map[string]string{"on-machine": "AT-machine-new", "on-other": "AT-other-new", "not-picked": "AT-machine-new"}

	renews := func(t *testing.T, r *Runtime, pushed map[string]string) {
		t.Helper()
		write(t, machine, signIn("machine", -time.Minute))
		_ = vault.UpdateValue("test-token", signIn("newest", -time.Minute))
		_ = vault.UpdateValue("other", signIn("other", -time.Minute))
		e := newTokenEndpoint(t, "machine", "newest", "other")
		for name := range picks {
			write(t, filepath.Join(state, "agents", name, "home", ".claude", ".credentials.json"), signIn("ending", time.Minute))
		}
		r.refreshClaudeCredsOnce()
		for name, token := range want {
			if pushed[name] != token {
				t.Errorf("%s got %q, want %s", name, pushed[name], token)
			}
		}
		if slices.Contains(e.sent, "RT-newest") {
			t.Error("the account that no agent runs on was renewed")
		}
	}

	first, pushed := withFakeClaude(t, state, store, vault)
	for name, pick := range picks {
		if _, _, err := first.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Team: name, ClaudeTokenID: pick}); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("started", func(t *testing.T) { renews(t, first, pushed) })

	// The daemon ends: the agents go with it, and their rows stay.
	ids, err := store.Sessions().List(ctx)
	if err != nil || len(ids) != len(picks) {
		t.Fatalf("%d rows, %v", len(ids), err)
	}
	for _, id := range ids {
		row, err := store.Sessions().Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		row["claude_uuid"] = "conversation-" + id
		if err := store.Sessions().Save(ctx, id, row); err != nil {
			t.Fatal(err)
		}
	}
	write(t, machine, signIn("machine", time.Hour))
	_ = vault.UpdateValue("test-token", signIn("newest", 8*time.Hour))
	_ = vault.UpdateValue("other", signIn("other", time.Hour))

	second, pushed := withFakeClaude(t, state, store, vault)
	specs, err := second.ResumableSessions(ctx)
	if err != nil || len(specs) != len(picks) {
		t.Fatalf("%d sessions to restore, %v", len(specs), err)
	}
	for _, spec := range specs {
		info, _, err := second.Spawn(spec)
		if err != nil {
			t.Fatal(err)
		}
		if info.ClaudeTokenID != picks[info.Name] {
			t.Errorf("%s: picked is now %q, was %q", info.Name, info.ClaudeTokenID, picks[info.Name])
		}
	}
	t.Run("restored", func(t *testing.T) { renews(t, second, pushed) })
}

// An account that is dead stays dead for a running agent: it gets no token of
// somebody else. An agent the daemon gave no account gets none later either.
func TestTheRenewalSwitchesNoAccount(t *testing.T) {
	for name, runsOn := range map[string]string{"dead": "other", "gone": "removed", "none": ""} {
		t.Run(name, func(t *testing.T) {
			machineSignIn(t, signIn("machine", 8*time.Hour))
			newTokenEndpoint(t)
			state := t.TempDir()
			write(t, filepath.Join(state, "agents", "a", "home", ".claude", ".credentials.json"), signIn("ending", time.Minute))
			r := &Runtime{
				stateDir:         state,
				containerRuntime: &fakeContainerRuntime{},
				vault: &inMemoryVault{data: map[string]string{
					"test-token": signIn("newest", 8*time.Hour),
					"other":      signIn("other", -time.Minute),
				}},
				info: map[string]*SessionInfo{"1": {ID: "1", Name: "a", AgentSlug: "claude-code", ClaudeAccount: runsOn}},
				credPusher: func(_, _, payload string) error {
					t.Errorf("the agent got %s", accessTokenIn(payload))
					return nil
				},
			}
			r.refreshClaudeCredsOnce()
		})
	}
}

// A new start of the same agent by the daemon asks for the same account.
func TestAPickedAccountOutlivesARestart(t *testing.T) {
	machineSignIn(t, signIn("machine", 8*time.Hour))
	vault := &inMemoryVault{data: map[string]string{
		"test-token": signIn("newest", time.Hour),
		"other":      signIn("other", time.Hour),
	}}
	r, _ := withFakeClaude(t, t.TempDir(), openTestStore(t), vault)
	for _, name := range []string{"a", "b"} {
		if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Team: name, ClaudeTokenID: "other"}); err != nil {
			t.Fatal(err)
		}
	}
	info, err := r.Restart("a")
	if err != nil {
		t.Fatal(err)
	}
	if info.ClaudeAccount != "other" {
		t.Errorf("after a restart the agent runs on %q, want other", info.ClaudeAccount)
	}

	r.mu.Lock()
	source := r.info[r.byName["b"]]
	source.ClaudeUUID = "conversation"
	r.mu.Unlock()
	write(t, filepath.Join(source.AgentHomeDir, ".claude", "projects", "-", "conversation.jsonl"), "{}\n")
	if info, err = r.Handoff("b", "a"); err != nil {
		t.Fatal(err)
	}
	if info.ClaudeAccount != "other" {
		t.Errorf("after a handoff the agent runs on %q, want other", info.ClaudeAccount)
	}
}

// The account of two agents dies, and the person signs in again in the
// dashboard, which makes a new account. The background moves nobody. Restart and
// Handoff bring the agents back on the new one, and from then on that one is
// renewed for them.
func TestANewSignInReachesTheAgentAtItsNextStart(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	e := newTokenEndpoint(t, "new")
	vault := listedVault{&inMemoryVault{data: map[string]string{"old": signIn("old", time.Hour)}}, []string{"old", "new"}}
	state := t.TempDir()
	store := openTestStore(t)
	r, pushed := withFakeClaude(t, state, store, vault)
	inContainer := func(name string) string {
		return filepath.Join(state, "agents", name, "home", ".claude", ".credentials.json")
	}
	for _, name := range []string{"a", "b"} {
		if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Team: name, ClaudeTokenID: "old"}); err != nil {
			t.Fatal(err)
		}
		write(t, inContainer(name), signIn("ending", time.Minute))
	}
	_ = vault.UpdateValue("old", signIn("old", -time.Hour))
	_ = vault.UpdateValue("new", signIn("new", time.Hour))
	r.refreshClaudeCredsOnce()
	if len(pushed) != 0 {
		t.Errorf("the background moved a running agent: %v", pushed)
	}

	check := func(after string, info *SessionInfo, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", after, err)
		}
		if info.ClaudeAccount != "new" || info.ClaudeTokenID != "" {
			t.Errorf("after the %s the agent runs on %q and its pick is %q, want new and none", after, info.ClaudeAccount, info.ClaudeTokenID)
		}
		row, err := store.Sessions().Get(context.Background(), info.ID)
		if err != nil || row["claude_account"] != "new" || row["claude_token_id"] != "" {
			t.Errorf("after the %s the stored session is on %v, picked %v, %v", after, row["claude_account"], row["claude_token_id"], err)
		}
	}
	info, err := r.Restart("a")
	check("restart", info, err)

	r.mu.Lock()
	source := r.info[r.byName["a"]]
	source.ClaudeUUID = "conversation"
	r.mu.Unlock()
	write(t, filepath.Join(source.AgentHomeDir, ".claude", "projects", "-", "conversation.jsonl"), "{}\n")
	info, err = r.Handoff("a", "b")
	check("handoff", info, err)

	_ = vault.UpdateValue("new", signIn("new", -time.Minute))
	e.sent = nil
	r.refreshClaudeCredsOnce()
	if pushed["b"] != "AT-new-new" || !slices.Equal(e.sent, []string{"RT-new"}) {
		t.Errorf("renewed %v and pushed %v, want the account the agent runs on", e.sent, pushed)
	}
}

// Without containers claude-code uses the sign-in in the home, whatever was
// picked. Neither the dashboard nor the stored session may say otherwise.
func TestWithoutContainersNoSessionShowsAPick(t *testing.T) {
	machineSignIn(t, signIn("machine", time.Hour))
	vault := &inMemoryVault{data: map[string]string{"test-token": signIn("mine", time.Hour)}}
	store := openTestStore(t)
	r, _ := withFakeClaude(t, t.TempDir(), store, vault)
	r.containerRuntime = &BareExecRuntime{}
	r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}
	info, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code", ClaudeTokenID: "test-token"})
	if err != nil {
		t.Fatal(err)
	}
	row, err := store.Sessions().Get(context.Background(), info.ID)
	if err != nil {
		t.Fatal(err)
	}
	for where, v := range map[string]any{"the dashboard's answer": info, "the stored session": row} {
		b, err := json.Marshal(v)
		if err != nil || strings.Contains(string(b), "test-token") {
			t.Errorf("%s names the picked account: %s %v", where, b, err)
		}
	}
}

// An agent that gets a sign-in also gets the note that answers claude-code's first
// questions, whatever the machine has. Of the folders it trusts only its own.
func TestAnAgentWithASignInIsNotAskedToSignIn(t *testing.T) {
	const note = `{"bypassPermissionsModeAccepted":true,"hasCompletedOnboarding":true,"projects":{"/work/shop":{"hasTrustDialogAccepted":true}}`
	for name, c := range map[string]struct{ machine, want string }{
		"nobody used claude-code here": {"", note + `}`},
		"the file is broken":           {`{"theme":`, note + `}`},
		"the file is too long":         {strings.Repeat(" ", 16*mostOfAFile) + `{"theme":"dark"}`, note + `}`},
		"the first run is not done":    {`{"hasCompletedOnboarding":false,"theme":"dark"}`, note + `,"theme":"dark"}`},
		"only what an agent may know":  {`{"theme":"dark","userID":"u","projects":{"/secret":{"hasTrustDialogAccepted":true}},"mcpServers":{"x":{}}}`, note + `,"theme":"dark","userID":"u"}`},
	} {
		t.Run(name, func(t *testing.T) {
			if got := string(mustRead(t, filepath.Join(startFiles(t, c.machine, "test-token"), "claude-onboarding"))); got != c.want {
				t.Errorf("the note for the agent's ~/.claude.json is %s, want %s", got, c.want)
			}
		})
	}
}

// The start that is made to sign in gets nothing of all that: with the note
// claude-code would say "Not logged in" and show no address.
func TestTheStartThatSignsInGetsNoNote(t *testing.T) {
	files, err := os.ReadDir(startFiles(t, `{"hasCompletedOnboarding":true,"theme":"dark"}`, noAccount))
	if err != nil || len(files) != 0 {
		t.Errorf("it gets %v (%v), want nothing", files, err)
	}
}

// startFiles returns the folder with what a claude-code agent in /work/shop gets at
// its start, on a machine with that ~/.claude.json.
func startFiles(t *testing.T, machine, account string) (dir string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if machine != "" {
		write(t, filepath.Join(home, ".claude.json"), machine)
	}
	vault := &inMemoryVault{data: map[string]string{"test-token": signIn("mine", time.Hour)}}
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
	dir, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "ann", AgentSlug: "claude-code", ClaudeTokenID: account, Cwd: "/work/shop/"})
	if err != nil {
		t.Fatal(err)
	}
	return dir
}
