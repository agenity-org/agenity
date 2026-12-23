package runtime

import (
	"context"
	"encoding/json"
	"fmt"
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
	during func() // happens while the call is under way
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
	e.mu.Lock()
	defer e.mu.Unlock()
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.NewDecoder(req.Body).Decode(&body)
	e.sent = append(e.sent, body.RefreshToken)
	if e.during != nil {
		e.during()
	}
	if !e.live[body.RefreshToken] {
		http.Error(w, "refused", http.StatusUnauthorized)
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

// The person asked for another account, so the log has to say it. A process of
// its own, because the log goes to standard error, which every test shares.
func TestTheLogSaysThatAPickedAccountGaveWay(t *testing.T) {
	if os.Getenv("ACCOUNT_GIVES_WAY") == "1" {
		machineSignIn(t, signIn("machine", time.Hour))
		vault := &inMemoryVault{data: map[string]string{"test-token": signIn("mine", -time.Hour)}}
		r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}, vault: vault}
		if _, _, err := r.materializeAgentSecrets(SpawnSpec{Name: "agent-7", ClaudeTokenID: "test-token"}); err != nil {
			t.Fatal(err)
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^"+t.Name()+"$")
	cmd.Env = append(os.Environ(), "ACCOUNT_GIVES_WAY=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	if want := "agent-7: the account test-token has expired and cannot be renewed; the sign-in of this machine is used"; !strings.Contains(string(out), want) {
		t.Errorf("the log does not say %q:\n%s", want, out)
	}
}

// What was read before the lock may be spent by the time the lock is there.
func TestARenewalReadsTheAccountAgainUnderTheLock(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	e := newTokenEndpoint(t)
	readBefore := signIn("mine", -time.Minute)
	vault := &inMemoryVault{data: map[string]string{"test-token": signIn("mine-new", time.Hour)}}
	r := &Runtime{vault: vault}
	r.claudeRefreshMu.Lock()
	got, err := r.freshClaudeCreds(readBefore, "test-token", false, *oauthCredsSpecFor("claude-code"))
	r.claudeRefreshMu.Unlock()
	if err != nil || accessTokenIn(got) != "AT-mine-new" {
		t.Errorf("got %s, %v; want the pair the other start put into the vault", got, err)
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
