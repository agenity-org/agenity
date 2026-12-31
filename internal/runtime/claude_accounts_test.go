package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// asClaude is how a stand-in for Claude Code begins: it says who is signed in, and signs in
// and out, all in the folder that the real one takes for that. The person types the plan, and
// an address when it is not ann's. Like the real one it has the address with the settings, and
// not with the sign-in.
const asClaude = `#!/bin/sh
login=${CLAUDE_SECURESTORAGE_CONFIG_DIR:-${CLAUDE_CONFIG_DIR:-$HOME/.claude}}/.credentials.json
settings=${CLAUDE_CONFIG_DIR:-$HOME/.claude}
[ "$1" = --version ] && { echo '2.1.357 (Claude Code)'; exit 0; }
case "$1 $2" in
"auth status")
	[ -s "$login" ] || { echo '{"loggedIn": false}'; exit 1; }
	plan=$(cat "$login")
	case "$plan" in *[!a-z]*) plan=max ;; esac
	mail=$(sed -n 's/.*"emailAddress":\("[^"]*"\).*/\1/p' "$settings/.claude.json" 2>/dev/null)
	printf '{\n  "loggedIn": true,\n  "email": %s,\n  "subscriptionType": "%s"\n}\n' "${mail:-null}" "$plan"
	exit 0 ;;
"auth logout") rm -f "$login"; exit 0 ;;
"auth login")
	printf 'Paste code here if prompted > '
	read -r plan mail
	[ "$plan" = wrong ] && exit 1
	printf %s "$plan" > "$login"
	printf '{"oauthAccount":{"emailAddress":"%s"}}' "${mail:-ann@example.org}" > "$settings/.claude.json"
	exit 0 ;;
esac
`

// ofAnAgent says whether a process is an agent's. The questions to Claude Code are not.
func ofAnAgent(name string) bool { return !strings.HasPrefix(name, ".claude-") }

// signedIn is an account in the state folder to which somebody is signed in.
func signedIn(t *testing.T, state, id string) {
	t.Helper()
	dir := filepath.Join(state, accountsFolder, id)
	write(t, filepath.Join(dir, ".claude", signInFileName), "max")
	if !isThere(filepath.Join(dir, "account.json")) {
		write(t, filepath.Join(dir, "account.json"), fmt.Sprintf(`{"id":%q,"email":"ann@example.org","added":%q}`, id, time.Now().Format(time.RFC3339Nano)))
	}
}

// signedOut leaves the account without its sign-in, as claude-code does.
func signedOut(t *testing.T, state, id string) {
	t.Helper()
	if err := os.Remove(filepath.Join(state, accountsFolder, id, ".claude", signInFileName)); err != nil {
		t.Fatal(err)
	}
}

// connected is signedIn where the stand-in of a test answers no question: what Claude Code
// would say is known already.
func connected(t *testing.T, r *Runtime, id string) string {
	t.Helper()
	signedIn(t, r.stateDir, id)
	_, stamp := r.signInFileOf(id)
	yes := true
	r.claude.mu.Lock()
	defer r.claude.mu.Unlock()
	if r.claude.said == nil {
		r.claude.said = map[string]signInState{}
	}
	r.claude.said[id], r.claude.apart = signInState{signedIn: true, stamp: stamp, asked: time.Now()}, &yes
	return id
}

// machineSignIn is the sign-in of the person's own claude, in a new home.
func machineSignIn(t *testing.T) (path string) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	path = filepath.Join(home, ".claude", signInFileName)
	write(t, path, "pro")
	return path
}

// withFakeClaude returns a runtime whose agents run a claude that only waits.
func withFakeClaude(t *testing.T, state string, store persistence.Store) *Runtime {
	t.Helper()
	if _, err := os.Stat("/usr/bin/claude"); err == nil {
		t.Skip("a real claude is installed at the catalog's path")
	}
	bin := t.TempDir()
	write(t, filepath.Join(bin, "claude"), asClaude+"exec sleep 60\n")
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
	t.Cleanup(func() {
		for _, info := range r.List() {
			_ = r.Stop(info.Name)
		}
		r.EndClaudeLogins()
		r.Close()
	})
	return r
}

// crew starts agents that a person picked the account "work" for.
func crew(t *testing.T, roles map[string]Role) (*Runtime, persistence.Store) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	state, store, folder := t.TempDir(), openTestStore(t), t.TempDir()
	signedIn(t, state, "work")
	r := withFakeClaude(t, state, store)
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
	return r, store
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

// whileStopping does something while an agent of r is being stopped.
func whileStopping(r *Runtime, during func()) {
	f := r.containerRuntime.(*fakeContainerRuntime)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.during = during
}

// Nobody is signed in to the account for the next start. Then nobody is stopped for it, and
// everything about the agents is as it was, also when another account works. After the
// sign-in the same call does it.
func TestARefusedStartStopsNobody(t *testing.T) {
	for name, call := range map[string]func(*Runtime) (*SessionInfo, error){
		"restart": func(r *Runtime) (*SessionInfo, error) { return r.Restart(Doer{}, "b") },
		"handoff": func(r *Runtime) (*SessionInfo, error) { return r.Handoff(Doer{}, "a", "b") },
	} {
		t.Run(name, func(t *testing.T) {
			r, store := crew(t, map[string]Role{"a": RoleWorker, "b": RoleShepherd})
			signedOut(t, r.stateDir, "work")
			signedIn(t, r.stateDir, "private")
			before := map[string]string{"a": known(t, r, store, "a"), "b": known(t, r, store, "b")}
			_, target := r.Get("b")

			if info, err := call(r); !errors.Is(err, errNoClaudeAccount) || !strings.Contains(err.Error(), `the account "ann@example.org" needs a new sign-in`) {
				t.Errorf("started on %+v, %v", info, err)
			}
			for agent, was := range before {
				if is := known(t, r, store, agent); is != was {
					t.Errorf("%s was\n%s\nand is now\n%s", agent, was, is)
				}
			}
			if isThere(conversation(target, "a")) {
				t.Error("the conversation of a is already with b")
			}
			if t.Failed() {
				return
			}

			signedIn(t, r.stateDir, "work")
			info, err := call(r)
			if err != nil {
				t.Fatal(err)
			}
			if info.ClaudeAccount != "work" || info.ClaudeTokenID != "work" || info.Role != RoleShepherd || info.SystemPrompt != "the briefing of b" {
				t.Errorf("started on %q as %s with the briefing %q", info.ClaudeAccount, info.Role, info.SystemPrompt)
			}
		})
	}
}

// A shepherd that is to be replaced stays while nobody is signed in to its account. It is
// tried again until somebody is, and the new one has the same pick.
func TestTheShepherdIsReplacedOnceItsAccountWorks(t *testing.T) {
	r, store := crew(t, map[string]Role{"boss": RoleShepherd})
	r.shepherdHandoffTime, r.accountsEvery = 0, 20*time.Millisecond
	signedOut(t, r.stateDir, "work")
	before := known(t, r, store, "boss")
	sess, old := r.Get("boss")

	done := make(chan struct{})
	go func() { r.respawnShepherd("boss", sess); close(done) }()
	until(t, "the refusal is noted", func() bool { return len(noted(r, "shepherd_respawn_failed")) == 1 })
	select {
	case <-done:
		t.Fatal("given up")
	case <-time.After(200 * time.Millisecond): // some more tries
	}
	if is := known(t, r, store, "boss"); is != before {
		t.Fatalf("the shepherd was\n%s\nand is now\n%s", before, is)
	}
	signedIn(t, r.stateDir, "work")
	<-done
	_, info := r.Get("boss")
	if info == nil || info.ID == old.ID {
		t.Fatal("the shepherd was not replaced")
	}
	if info.ClaudeAccount != "work" || info.ClaudeTokenID != "work" || info.Role != RoleShepherd || info.Team != "crew" {
		t.Errorf("the new shepherd runs on %q with the pick %q, as %s of %s", info.ClaudeAccount, info.ClaudeTokenID, info.Role, info.Team)
	}
	if said := noted(r, "shepherd_respawn_failed"); len(said) != 1 {
		t.Errorf("the refusal is noted %d times, want once", len(said))
	}
}

// The clean-up of a start runs late. It must not take the folder of the next
// start of the same agent, which then failed for want of what lies there.
func TestCleanUpLeavesALaterStartAlone(t *testing.T) {
	parent := t.TempDir()
	old, own, later := filepath.Join(parent, "spawn-100"), filepath.Join(parent, "spawn-200"), filepath.Join(parent, "spawn-300")
	for _, dir := range []string{old, own, later} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cleanupStaleSecretsDirs(parent, own)
	for dir, stays := range map[string]bool{old: false, own: true, later: true} {
		if _, err := os.Stat(dir); (err == nil) != stays {
			t.Errorf("%s stays: %v, want %v", filepath.Base(dir), err == nil, stays)
		}
	}
}

// Versions before 0.18 left the home of every sign-in helper, and in the home and the secrets
// of each agent a copy of the sign-in. Whoever began to sign in here and did not end it left a
// folder too.
func TestOldSignInsGoAtTheStart(t *testing.T) {
	rt := newTestRuntime(t, &fakeContainerRuntime{})
	agent := func(name string) string {
		dir := filepath.Join(rt.stateDir, "agents", name)
		write(t, filepath.Join(dir, "home/.claude", signInFileName), "made up")
		write(t, filepath.Join(dir, "home/.claude/projects/-x/talk.jsonl"), "{}")
		return dir
	}
	saved := &desired{id: "1", home: "oauth-capture-1766500000000000003", spec: SpawnSpec{Name: "renamed"}}
	rt.desired = map[string]*desired{"1": saved}
	rt.byName["oauth-capture-1766500000000000004"] = "4"
	stays := []string{"worker", "oauth-capture-", "oauth-capture-me", "oauth-capture-1-b", saved.home, "oauth-capture-1766500000000000004"}
	for _, name := range stays {
		agent(name)
	}
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	write(t, elsewhere, "")
	helper := agent("oauth-capture-1766500000000000001")
	if err := os.Symlink(elsewhere, filepath.Join(helper, "home", "link")); err != nil {
		t.Fatal(err)
	}
	copied := filepath.Join(rt.stateDir, "agents/worker/secrets/spawn-1/claude-credentials")
	write(t, copied, "made up")
	begun := filepath.Join(rt.stateDir, accountsFolder, "claude-1")
	write(t, filepath.Join(begun, ".claude/.claude.json"), "{}")
	signedIn(t, rt.stateDir, "work")

	rt.ReapOrphanContainers()
	for _, left := range []string{helper, copied, begun} {
		if isThere(left) {
			t.Errorf("%s is still there", left)
		}
	}
	for _, name := range stays {
		home := filepath.Join(rt.stateDir, "agents", name, "home/.claude")
		if !isThere(filepath.Join(home, "projects/-x/talk.jsonl")) {
			t.Errorf("the home of %s is gone", name)
		}
		if isThere(filepath.Join(home, signInFileName)) {
			t.Errorf("a sign-in is still in the home of %s", name)
		}
	}
	if !isThere(elsewhere) {
		t.Error("what a link in the home leads to is gone")
	}
	if !isThere(filepath.Join(rt.signInFolder("work"), signInFileName)) {
		t.Error("the sign-in of an account is gone")
	}
}

// When the list of the agents cannot be read, one of them may have such a name.
func TestOldSignInsStayWhenNobodyKnowsTheAgents(t *testing.T) {
	store := openTestStore(t)
	rt := newTestRuntime(t, &fakeContainerRuntime{})
	rt.sessionsRepo = store.Sessions()
	talk := filepath.Join(rt.stateDir, "agents/oauth-capture-1766500000000000001/home/.claude/projects/-x/talk.jsonl")
	write(t, talk, "{}")
	rt.ReapOrphanContainers()
	if !isThere(talk) {
		t.Error("it is gone")
	}
}

// An agent also gets the note that answers claude-code's first questions. Of the folders it
// trusts only its own, and nothing of the person's own settings is in it.
func TestAnAgentIsAskedNothingAtItsStart(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	write(t, filepath.Join(home, ".claude.json"), `{"theme":"dark","userID":"u","oauthAccount":{"emailAddress":"ann@example.org"},"projects":{"/secret":{"hasTrustDialogAccepted":true}}}`)
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &fakeContainerRuntime{}}
	dir, err := r.materializeAgentSecrets(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: "/work/shop/"})
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"bypassPermissionsModeAccepted":true,"hasCompletedOnboarding":true,"projects":{"/work/shop":{"hasTrustDialogAccepted":true}}}`
	if got := mustRead(t, filepath.Join(dir, claudeNote)); got != want {
		t.Errorf("the note is %s, want %s", got, want)
	}
	if all, _ := os.ReadDir(dir); len(all) != 1 {
		t.Errorf("it gets %d files, want only the note", len(all))
	}
}

// labels are the accounts in a list, as ID=label, with a * where a sign-in is needed.
func labels(all []ClaudeAccount) (out []string) {
	for _, a := range all {
		s := a.ID + "=" + a.Label
		if a.Ended {
			s += "*"
		}
		out = append(out, s)
	}
	return out
}
