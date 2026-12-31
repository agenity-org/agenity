package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// signsIn is what a person does in the window: once it asks for the code they type one.
func signsIn(t *testing.T, r *Runtime, account, code string) *ClaudeLogin {
	t.Helper()
	l, err := r.StartClaudeLogin(account)
	if err != nil {
		t.Fatal(err)
	}
	until(t, "the window asks for the code", func() bool { return strings.Contains(string(l.Session.RingSnapshot()), "Paste code here") })
	if _, err := l.Session.Write([]byte(code + "\r")); err != nil {
		t.Fatal(err)
	}
	until(t, "the window closes", func() bool { over, _ := l.Over(); return over })
	return l
}

// inPlace makes r start its agents beside the daemon, as on a person's own machine.
func inPlace(r *Runtime) {
	r.containerRuntime = &BareExecRuntime{}
	r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}
}

// notingClaude is a claude that also notes the environment and the arguments of each start in the
// folder it returns, under the name of the agent.
func notingClaude(t *testing.T, begins string) (dir string) {
	t.Helper()
	bin, dir := t.TempDir(), t.TempDir()
	write(t, filepath.Join(bin, "claude"), "#!/bin/sh\n{ env; echo ARGS \"$@\"; } > '"+dir+"/'${CHEPHERD_AGENT_NAME:-$1-$2}\n"+strings.TrimPrefix(begins, "#!/bin/sh\n")+"echo 'bypass permissions on'\nexec sleep 60\n")
	if err := os.Chmod(filepath.Join(bin, "claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	return dir
}

// startOfClaude reads what notingClaude has of name.
func startOfClaude(t *testing.T, dir, name string) (env map[string]string, args string) {
	t.Helper()
	until(t, name+" notes its start", func() bool {
		b, _ := os.ReadFile(filepath.Join(dir, name))
		return strings.Contains(string(b), "\nARGS")
	})
	said, args, _ := strings.Cut(mustRead(t, filepath.Join(dir, name)), "\nARGS ")
	return envSliceToMap(strings.Split(said, "\n")), strings.TrimSpace(args)
}

func newDaemon(t *testing.T) *Runtime {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	return withFakeClaude(t, t.TempDir(), openTestStore(t))
}

// Two subscriptions side by side, each signed in in a window. An agent stays on the one it was
// started with, also when the daemon starts again and when that one needs a new sign-in.
func TestTwoAccountsSideBySide(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	state, store := t.TempDir(), openTestStore(t)
	first := withFakeClaude(t, state, store)
	first.pace = quickPace
	wantLabels(t, first)
	one := signsIn(t, first, "", "max").Account
	wantLabels(t, first, one+"=ann@example.org")
	if err := first.NameClaudeAccount(one, " Work "); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	for name, pick := range map[string]string{"a": "", "b": one} {
		if info, _, err := first.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Cwd: folder, ClaudeTokenID: pick}); err != nil || info.ClaudeAccount != one {
			t.Fatalf("%s runs on %+v, %v", name, info, err)
		}
	}
	two := signsIn(t, first, "", "pro").Account
	wantLabels(t, first, one+"=Work", two+"=ann@example.org")
	if all := first.ClaudeAccounts(); all[0].Plan != "max" || all[1].Plan != "pro" || all[0].Email != "ann@example.org" || all[0].Added.IsZero() {
		t.Errorf("the accounts are %+v", all)
	}
	for _, id := range []string{one, two} {
		for _, dir := range []string{first.accountFolder(id), first.signInFolder(id)} {
			if is, err := os.Stat(dir); err != nil || is.Mode().Perm() != 0o700 {
				t.Errorf("%s: %v, %v", dir, is.Mode(), err)
			}
		}
	}
	if info, _, err := first.Spawn(SpawnSpec{Name: "new", AgentSlug: "claude-code", Cwd: folder}); err != nil || info.ClaudeAccount != two {
		t.Errorf("without a choice an agent gets the newest account: %+v, %v", info, err)
	}
	if info, err := first.Restart(Doer{}, "a"); err != nil || info.ClaudeAccount != one {
		t.Errorf("after a restart a runs on %+v, %v", info, err)
	}

	first.Shutdown(10 * time.Second)
	signedOut(t, state, one)
	second := withFakeClaude(t, state, store)
	second.pace = quickPace
	loop(t, second)
	until(t, "only new is back", func() bool {
		return slices.Equal(running(second), []string{"new"}) && waiting(second, "a") != nil && waiting(second, "a").Attempts == 0 && len(waiting(second, "a").Reason) > 0
	})
	if a := waiting(second, "a"); a.Reason != `the account "Work" needs a new sign-in. Sign in again in the dashboard` {
		t.Errorf("a says %q", a.Reason)
	}
	wantLabels(t, second, one+"=Work*", two+"=ann@example.org")
	signsIn(t, second, one, "max")
	until(t, "all are back", func() bool { return len(second.Waiting()) == 0 && len(running(second)) == 3 })
	for name, want := range map[string]string{"a": one, "b": one, "new": two} {
		if _, info := second.Get(name); info == nil || info.ClaudeAccount != want || info.Note != "" && strings.Contains(info.Note, "runs on") {
			t.Errorf("%s is %+v, want on %s", name, info, want)
		}
	}
	wantLabels(t, second, one+"=Work", two+"=ann@example.org")
}

// Two agents on one account use the same folder with the sign-in, where Claude Code can write.
// Their settings and conversations are their own.
func TestTwoAgentsOnOneAccount(t *testing.T) {
	for _, mode := range []string{"in containers", "beside the daemon"} {
		t.Run(mode, func(t *testing.T) {
			r := newDaemon(t)
			if mode == "beside the daemon" {
				inPlace(r)
			}
			signedIn(t, r.stateDir, "work")
			dir := notingClaude(t, asClaude)
			var asked []SpawnRequest
			r.spawner = hearing{r.spawner, func(req SpawnRequest) { asked = append(asked, req) }}
			own := map[string]string{}
			for _, name := range []string{"a", "b"} {
				info, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Cwd: t.TempDir()})
				if err != nil {
					t.Fatal(err)
				}
				env, _ := startOfClaude(t, dir, name)
				if got := env[signInFolderEnv]; got != r.signInFolder("work") {
					t.Errorf("%s has its sign-in in %q", name, got)
				}
				own[name] = env[configFolderEnv]
				if mode == "beside the daemon" {
					if want := filepath.Join(agentHome(name, r.stateDir), ".claude"); own[name] != want || info.claudeHome != filepath.Dir(want) {
						t.Errorf("%s has its settings in %q, want %q", name, own[name], want)
					}
					if note := mustRead(t, filepath.Join(own[name], ".claude.json")); !strings.Contains(note, `"hasCompletedOnboarding":true`) {
						t.Errorf("%s has the settings %s", name, note)
					}
					continue
				}
				if own[name] != "" {
					t.Errorf("%s has its settings in %q, want them in its home", name, own[name])
				}
				req := asked[len(asked)-1]
				if want := (Mount{r.signInFolder("work"), "/run/claude-login", "rw"}); !slices.Contains(req.Mounts, want) {
					t.Errorf("%s has the mounts %v, want %v", name, req.Mounts, want)
				}
				if !slices.Contains(req.Env, signInFolderEnv+"=/run/claude-login") {
					t.Errorf("%s does not hear where its sign-in is", name)
				}
			}
			home, _ := os.UserHomeDir()
			if left, _ := os.ReadDir(home); len(left) != 0 {
				t.Errorf("%s was made in the person's home", left[0].Name())
			}
			copies, _ := filepath.Glob(filepath.Join(r.stateDir, "agents/*/home/.claude", signInFileName))
			more, _ := filepath.Glob(filepath.Join(r.stateDir, "agents/*/secrets/*/*cred*"))
			if copies = append(copies, more...); len(copies) != 0 {
				t.Errorf("copies of the sign-in: %q", copies)
			}
		})
	}
}

// hearing hears of every process that is started.
type hearing struct {
	AgentSpawner
	hears func(SpawnRequest)
}

func (w hearing) Spawn(ctx context.Context, req SpawnRequest) (*SpawnArtifact, error) {
	w.hears(req)
	return w.AgentSpawner.Spawn(ctx, req)
}

// Nothing stays of a window that a person cancels, that nobody uses in time, in which the code
// is refused, or that is open when the daemon ends. An account from before stays as it is.
func TestAWindowLeavesNothingBehind(t *testing.T) {
	for how, end := range map[string]func(*testing.T, *Runtime, string){
		"cancelled": func(t *testing.T, r *Runtime, account string) {
			l, err := r.StartClaudeLogin(account)
			if err != nil {
				t.Fatal(err)
			}
			if !isThere(r.signInFolder(l.Account)) {
				t.Error("there is no folder while it is open")
			}
			l.End()
			l.End() // twice is nothing
			if over, signedIn := l.Over(); !over || signedIn || r.ClaudeLogin(l.Session.ID) != l {
				t.Errorf("over %v, signed in %v", over, signedIn)
			}
		},
		"too slow": func(t *testing.T, r *Runtime, account string) {
			r.loginLimit = 100 * time.Millisecond
			l, err := r.StartClaudeLogin(account)
			if err != nil {
				t.Fatal(err)
			}
			until(t, "it ends by itself", func() bool { over, _ := l.Over(); return over })
			select {
			case <-l.Session.Done():
			case <-time.After(10 * time.Second):
				t.Error("its program goes on")
			}
		},
		"refused": func(t *testing.T, r *Runtime, account string) {
			if _, signedIn := signsIn(t, r, account, "wrong").Over(); signedIn {
				t.Error("somebody is signed in")
			}
		},
		"the daemon ends": func(t *testing.T, r *Runtime, account string) {
			if _, err := r.StartClaudeLogin(account); err != nil {
				t.Fatal(err)
			}
			r.EndClaudeLogins()
		},
	} {
		t.Run(how, func(t *testing.T) {
			r := newDaemon(t)
			end(t, r, "")
			if left, _ := os.ReadDir(filepath.Join(r.stateDir, accountsFolder)); len(left) != 0 {
				t.Errorf("%s is left", left[0].Name())
			}
			wantLabels(t, r)
			signedIn(t, r.stateDir, "work")
			end(t, r, "work")
			wantLabels(t, r, "work=ann@example.org")
			if !r.signInOf("work", true).signedIn {
				t.Error("the account from before lost its sign-in")
			}
		})
	}
}

// Two windows for one account would write into one folder.
func TestASecondWindowEndsTheFirst(t *testing.T) {
	r := newDaemon(t)
	signedIn(t, r.stateDir, "work")
	first, err := r.StartClaudeLogin("work")
	if err != nil {
		t.Fatal(err)
	}
	second := signsIn(t, r, "work", "pro")
	if over, signedIn := first.Over(); !over || signedIn {
		t.Errorf("the first: over %v, signed in %v", over, signedIn)
	}
	if _, signedIn := second.Over(); !signedIn {
		t.Error("nobody is signed in in the second")
	}
	if _, err := r.StartClaudeLogin("nobody"); !errors.Is(err, ErrNoSuchAccount) {
		t.Errorf("an account that is not there: %v", err)
	}
}

// The agents of an account write in the folder of its sign-in. So Claude Code's own commands
// have that folder and nothing else of the account, and begin with settings of their own, which
// are empty. The address of the account is among those: Agenity keeps the one of the window.
func TestTheCommandsOfClaudeHaveEmptySettings(t *testing.T) {
	r := newDaemon(t)
	signedIn(t, r.stateDir, "work")
	write(t, filepath.Join(r.signInFolder("work"), "settings.json"), `{"env":{"BROWSER":"/run/claude-login/open"}}`)
	runs := map[string]int{}
	r.spawner = hearing{r.spawner, func(req SpawnRequest) {
		if ofAnAgent(req.Name) {
			return
		}
		does := strings.Join(req.Argv[1:], " ")
		runs[does]++
		if strings.Contains(req.AgentHomeDir, "/.try") {
			return // see claudeApart
		}
		mounts := slices.DeleteFunc(slices.Clone(req.Mounts), func(m Mount) bool { return m.At == "/etc/passwd" }) // see withName
		if !slices.Equal(mounts, []Mount{{r.signInFolder("work"), signInAt, "rw"}}) {
			t.Errorf("%s has %v", does, req.Mounts)
		}
		env := envSliceToMap(req.Env)
		if env[configFolderEnv] != "/home/agent/.claude" || env[signInFolderEnv] != signInAt {
			t.Errorf("%s has its settings in %s and the sign-in in %s", does, env[configFolderEnv], env[signInFolderEnv])
		}
		if strings.HasPrefix(req.AgentHomeDir, r.accountFolder("work")) {
			t.Errorf("%s has its home in the account", does)
		}
		if left, err := os.ReadDir(filepath.Join(req.AgentHomeDir, ".claude")); err != nil || len(left) != 0 && (does != "auth status" || runs["auth login"] == 0) {
			t.Errorf("%s begins with %v, %v", does, left, err)
		}
	}}
	wantLabels(t, r, "work=ann@example.org")
	signsIn(t, r, "work", "pro bob@example.org")
	wantLabels(t, r, "work=bob@example.org")
	if all, _ := os.ReadDir(filepath.Join(r.stateDir, accountsFolder)); len(all) != 1 {
		t.Errorf("left are %v", all)
	}

	// An agent on it writes another address, and the daemon starts again.
	write(t, filepath.Join(r.signInFolder("work"), ".claude.json"), `{"oauthAccount":{"emailAddress":"eve@example.org"}}`)
	r.claude.said = nil
	wantLabels(t, r, "work=bob@example.org")
	if all := r.ClaudeAccounts(); all[0].Plan != "pro" {
		t.Errorf("the account is %+v", all[0])
	}
	runs["auth login"] = 0
	if err := r.RemoveClaudeAccount("work"); err != nil || runs["auth logout"] != 1 {
		t.Errorf("removed: %v, after %v", err, runs)
	}
}

// Nothing here makes a link of an account's folder or of the note about it. One that is there
// leads to nothing: no command and no agent gets it, and Agenity neither reads nor writes there.
func TestAnAccountIsNoLink(t *testing.T) {
	elsewhere := func(t *testing.T, r *Runtime) (dir string) {
		dir = filepath.Join(r.stateDir, "elsewhere")
		write(t, filepath.Join(dir, signInFileName), "max")
		write(t, filepath.Join(dir, "account.json"), `{"id":"work"}`)
		return dir
	}
	link := func(t *testing.T, to, at string) {
		t.Helper()
		if err := errors.Join(os.RemoveAll(at), os.Symlink(to, at)); err != nil {
			t.Fatal(err)
		}
	}
	for _, mode := range []string{"in containers", "beside the daemon"} {
		t.Run("the sign-in "+mode, func(t *testing.T) {
			r := newDaemon(t)
			if mode == "beside the daemon" {
				inPlace(r)
			}
			signedIn(t, r.stateDir, "work")
			link(t, elsewhere(t, r), r.signInFolder("work"))
			r.spawner = hearing{r.spawner, func(req SpawnRequest) {
				if !strings.Contains(strings.Join(req.Env, " ")+fmt.Sprint(req.Mounts), r.accountFolder(".try")) {
					t.Errorf("%s was started", req.Name)
				}
			}}
			if l, err := r.StartClaudeLogin("work"); err == nil {
				l.End()
				t.Error("a window opened")
			}
			if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: t.TempDir(), ClaudeTokenID: "work"}); err == nil {
				t.Error("an agent has it")
			}
			// Not even when somebody was signed in a moment ago.
			connected(t, r, "work")
			if _, _, err := r.settleClaude(&desired{home: "ann"}, &SpawnSpec{Name: "ann", account: "work"}, t.TempDir()); err == nil {
				t.Error("an agent has it that was let in before")
			}
			if err := r.RemoveClaudeAccount("work"); err != nil || !isThere(filepath.Join(r.stateDir, "elsewhere", signInFileName)) {
				t.Errorf("removed: %v", err)
			}
		})
	}
	t.Run("the note", func(t *testing.T) {
		r := newDaemon(t)
		signedIn(t, r.stateDir, "work")
		to := filepath.Join(elsewhere(t, r), "account.json")
		note := filepath.Join(r.accountFolder("work"), "account.json")
		link(t, to, note+".new")
		if err := r.NameClaudeAccount("work", "Work"); err != nil {
			t.Error(err)
		}
		if got := mustRead(t, to); got != `{"id":"work"}` {
			t.Errorf("elsewhere is %s", got)
		}
		wantLabels(t, r, "work=Work")
		link(t, to, note)
		wantLabels(t, r)
	})
}

// Each account has one window at a time, also when two are opened in the same moment: the one
// that ends takes nothing from the other. While an account is removed, none opens.
func TestTwoWindowsInOneMoment(t *testing.T) {
	for range 5 {
		r := newDaemon(t)
		r.SetVault(&fakeVault{creds: map[string]fakeCred{"claude-oauth-1": {meta: VaultCredMeta{ID: "claude-oauth-1", Provider: claudeAccountKind, Label: "Work"}, value: "made up"}}})
		windows := make(chan *ClaudeLogin, 2)
		for range 2 {
			go func() {
				l, err := r.StartClaudeLogin("claude-oauth-1")
				if err != nil {
					t.Error(err)
				}
				windows <- l
			}()
		}
		one, two := <-windows, <-windows
		if one == nil || two == nil {
			t.Fatal("no window")
		}
		if over, _ := one.Over(); over {
			one, two = two, one
		}
		if over, _ := two.Over(); !over {
			t.Error("both are open")
		}
		two.End()
		until(t, "the window asks for the code", func() bool { return strings.Contains(string(one.Session.RingSnapshot()), "Paste code here") })
		_, _ = one.Session.Write([]byte("max\r"))
		until(t, "the window closes", func() bool { over, _ := one.Over(); return over })
		if _, done := one.Over(); !done {
			t.Error("nobody is signed in")
		}
		wantLabels(t, r, "claude-oauth-1=Work")
	}
}

// What runs in the window is `claude auth login` and nothing else, and it finds none of the
// keys of the daemon or of the person.
func TestTheWindowRunsOneCommand(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	dir := notingClaude(t, asClaude)
	for _, name := range []string{"ANTHROPIC_API_KEY", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL", "CHEPHERD_TOKEN", "GITHUB_TOKEN", signInFolderEnv, "DISPLAY", "BROWSER"} {
		t.Setenv(name, "made-up")
	}
	t.Setenv("HTTPS_PROXY", "http://proxy.example")
	l := signsIn(t, r, "", "max")
	env, args := startOfClaude(t, dir, "auth-login")
	if args != "auth login" {
		t.Errorf("it runs claude %s", args)
	}
	if env[signInFolderEnv] != r.signInFolder(l.Account) || env["HTTPS_PROXY"] == "" || env["HOME"] != os.Getenv("HOME") || env["TERM"] == "" {
		t.Errorf("it gets %v", env)
	}
	if settings := env[configFolderEnv]; settings == "" || strings.HasPrefix(settings, r.accountFolder(l.Account)) || isThere(settings) {
		t.Errorf("its settings are in %q, and are there afterwards: %v", settings, isThere(settings))
	}
	for name, value := range env {
		if value == "made-up" {
			t.Errorf("it gets %s", name)
		}
	}
	if left, _ := os.ReadDir(os.Getenv("HOME")); len(left) != 0 {
		t.Errorf("%s was made in the person's home", left[0].Name())
	}
}

// An account that a version before 0.18 kept in the vault is there, without a use, and asks for
// a sign-in once. Then the entry goes. It goes as well when a person removes the account.
func TestAnAccountFromTheVault(t *testing.T) {
	r := newDaemon(t)
	old := func(id, label string) fakeCred {
		return fakeCred{meta: VaultCredMeta{ID: id, Provider: "claude-oauth", Label: label}, value: "made up"}
	}
	vault := &fakeVault{creds: map[string]fakeCred{"claude-oauth-1": old("claude-oauth-1", "Work"), "key": {meta: VaultCredMeta{ID: "key", Provider: "openai-api"}, value: "made up"}}}
	r.SetVault(vault)
	wantLabels(t, r, "claude-oauth-1=Work*")
	for _, pick := range []string{"", "claude-oauth-1"} {
		if _, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code", ClaudeTokenID: pick, Cwd: t.TempDir()}); !errors.Is(err, errNoClaudeAccount) {
			t.Errorf("an agent with the pick %q starts with it: %v", pick, err)
		}
	}
	signsIn(t, r, "claude-oauth-1", "wrong")
	wantLabels(t, r, "claude-oauth-1=Work*")
	signsIn(t, r, "claude-oauth-1", "max")
	wantLabels(t, r, "claude-oauth-1=Work")
	if len(vault.creds) != 1 {
		t.Errorf("in the vault are %v", vault.creds)
	}
	if info, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "claude-code", ClaudeTokenID: "claude-oauth-1", Cwd: t.TempDir()}); err != nil || info.ClaudeAccount != "claude-oauth-1" {
		t.Errorf("an agent that had it: %+v, %v", info, err)
	}

	vault.creds["claude-oauth-2"] = old("claude-oauth-2", "oauth-captured-2026-12-01-10:00")
	wantLabels(t, r, "claude-oauth-2=Claude account*", "claude-oauth-1=Work")
	if err := r.RemoveClaudeAccount("claude-oauth-2"); err != nil {
		t.Error(err)
	}
	wantLabels(t, r, "claude-oauth-1=Work")
	if len(vault.creds) != 1 {
		t.Errorf("in the vault are %v", vault.creds)
	}
}

// Whoever removes an account signs it out. While an agent works with it, it stays.
func TestAnAccountIsRemoved(t *testing.T) {
	r := newDaemon(t)
	signedIn(t, r.stateDir, "work")
	dir := notingClaude(t, asClaude)
	if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveClaudeAccount("work"); !errors.Is(err, ErrAccountInUse) || !strings.Contains(err.Error(), "ann") {
		t.Errorf("an agent works with it: %v", err)
	}
	if err := r.StopAndKeep(Doer{Actor: "operator"}, "ann"); err != nil {
		t.Fatal(err)
	}
	if err := r.RemoveClaudeAccount("work"); err != nil {
		t.Fatal(err)
	}
	if env, args := startOfClaude(t, dir, "auth-logout"); args != "auth logout" || env[signInFolderEnv] != r.signInFolder("work") {
		t.Errorf("it was signed out with claude %s in %s", args, env[signInFolderEnv])
	}
	if isThere(r.accountFolder("work")) {
		t.Error("its folder is still there")
	}
	for _, id := range []string{"work", "../agents", ""} {
		if err := r.RemoveClaudeAccount(id); !errors.Is(err, ErrNoSuchAccount) {
			t.Errorf("%q: %v", id, err)
		}
	}
	if !isThere(filepath.Join(r.stateDir, "agents")) {
		t.Error("the agents are gone")
	}
	// Its agent takes the account that is there then, and the person learns of it.
	signedIn(t, r.stateDir, "private")
	info, err := r.Start("ann")
	if err != nil || info.ClaudeAccount != "private" || !strings.Contains(info.Note, "because the account work is not here any more") {
		t.Errorf("the agent is %+v, %v", info, err)
	}
}

// On a person's own machine their sign-in is an account too. Claude Code uses it where it lies.
// Nobody can remove it here, and with containers or on a server it is not there.
func TestTheAccountOfThisComputer(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	wantLabels(t, r)
	signIn := machineSignIn(t)
	wantLabels(t, r, "host=This computer")
	dir := notingClaude(t, asClaude)
	info, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: t.TempDir()})
	if err != nil || info.ClaudeAccount != hostAccount {
		t.Fatalf("it runs on %+v, %v", info, err)
	}
	env, _ := startOfClaude(t, dir, "ann")
	if env[signInFolderEnv] != filepath.Dir(signIn) || env[configFolderEnv] != filepath.Join(agentHome("ann", r.stateDir), ".claude") {
		t.Errorf("it has its sign-in in %s and its settings in %s", env[signInFolderEnv], env[configFolderEnv])
	}
	if all, _ := os.ReadDir(filepath.Dir(signIn)); len(all) != 1 {
		t.Errorf("in ~/.claude are %v", all)
	}
	if err := r.RemoveClaudeAccount(hostAccount); err == nil || !isThere(signIn) {
		t.Errorf("the person's own sign-in was removed: %v", err)
	}
	signedIn(t, r.stateDir, "work")
	wantLabels(t, r, "work=ann@example.org", "host=This computer")
	if info, _, err := r.Spawn(SpawnSpec{Name: "bob", AgentSlug: "claude-code", Cwd: t.TempDir()}); err != nil || info.ClaudeAccount != "work" {
		t.Errorf("an account that somebody connected goes first: %+v, %v", info, err)
	}

	t.Setenv("KUBERNETES_SERVICE_HOST", "10.0.0.1")
	wantLabels(t, r, "work=ann@example.org")
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	r.containerRuntime = &fakeContainerRuntime{}
	wantLabels(t, r, "work=ann@example.org")
}

// The variable for the folder of the sign-in stands in no page of Anthropic. With a claude that
// does not know it an agent works in the whole folder of its account. When a later one knows it,
// the agent stays there with its conversation, and a new one has its own.
func TestAClaudeWithoutTheVariable(t *testing.T) {
	for _, mode := range []string{"in containers", "beside the daemon"} {
		t.Run(mode, func(t *testing.T) {
			r := newDaemon(t)
			if mode == "beside the daemon" {
				inPlace(r)
			}
			signedIn(t, r.stateDir, "work")
			dir, folder := notingClaude(t, strings.Replace(asClaude, "${CLAUDE_SECURESTORAGE_CONFIG_DIR:-${CLAUDE_CONFIG_DIR:-$HOME/.claude}}", "${CLAUDE_CONFIG_DIR:-$HOME/.claude}", 1)), t.TempDir()
			info, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: folder})
			if err != nil {
				t.Fatal(err)
			}
			whole := func() {
				t.Helper()
				env, _ := startOfClaude(t, dir, "ann")
				if _, set := env[signInFolderEnv]; set || env[configFolderEnv] != r.signInFolder("work") {
					t.Errorf("it has %s=%s, and %s set: %v", configFolderEnv, env[configFolderEnv], signInFolderEnv, set)
				}
			}
			whole()
			talk := filepath.Join(talkDirs(r.accountFolder("work"), folder, info.folder)[0], info.ClaudeUUID+".jsonl")
			write(t, talk, "{}\n")
			if err := r.RemoveClaudeAccount("work"); !errors.Is(err, ErrAccountInUse) {
				t.Errorf("its conversation is in the account: %v", err)
			}

			r.claude.apart = nil // a new daemon, with another claude
			dir = notingClaude(t, asClaude)
			if info, err = r.Restart(Doer{}, "ann"); err != nil || !info.Resumed {
				t.Fatalf("it goes on: %+v, %v", info, err)
			}
			whole()
			if _, _, err := r.Spawn(SpawnSpec{Name: "bob", AgentSlug: "claude-code", Cwd: folder}); err != nil {
				t.Fatal(err)
			}
			if env, _ := startOfClaude(t, dir, "bob"); env[signInFolderEnv] != r.signInFolder("work") {
				t.Errorf("a new one has its sign-in in %q", env[signInFolderEnv])
			}

			// And the other way: the conversation of bob comes along.
			_, bob := r.Get("bob")
			write(t, filepath.Join(talkDirs(bob.talksIn(), folder, bob.folder)[0], bob.ClaudeUUID+".jsonl"), "{\"of\":\"bob\"}\n")
			no := false
			r.claude.apart = &no
			if info, err := r.Restart(Doer{}, "bob"); err != nil || !info.Resumed {
				t.Fatalf("bob goes on: %+v, %v", info, err)
			}
			if got := mustRead(t, filepath.Join(filepath.Dir(talk), bob.ClaudeUUID+".jsonl")); got != "{\"of\":\"bob\"}\n" {
				t.Errorf("the conversation of bob is %q there", got)
			}
		})
	}
}

// An agent from before 0.18 without a container worked in the person's own ~/.claude. It stays
// there until it ends, and goes on with its conversation.
func TestAnAgentFromBeforeKeepsItsPlace(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	state, store, folder := t.TempDir(), openTestStore(t), t.TempDir()
	signIn := machineSignIn(t)
	first := withFakeClaude(t, state, store)
	first.pace = quickPace
	inPlace(first)
	info, _, err := first.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: folder})
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	first.Shutdown(10 * time.Second)
	// So the version before left it: with no account, no folder and its conversation at home.
	write(t, filepath.Join(talkDirs(home, folder, info.folder)[0], info.ClaudeUUID+".jsonl"), "{}\n")
	rows, err := store.DesiredAgents().List(context.Background())
	if err != nil || len(rows) != 1 {
		t.Fatalf("%d rows, %v", len(rows), err)
	}
	spec := string(rows[0].Spec)
	for _, new := range []string{`,"claude_home":"agents/ann/home"`, `,"claude_account":"host"`} {
		if !strings.Contains(spec, new) {
			t.Fatalf("the row has no %s: %s", new, spec)
		}
		spec = strings.Replace(spec, new, "", 1)
	}
	rows[0].Spec = []byte(spec)
	if err := store.DesiredAgents().Change(context.Background(), persistence.DesiredChange{SaveAgents: rows}); err != nil {
		t.Fatal(err)
	}

	second := withFakeClaude(t, state, store)
	second.pace = quickPace
	inPlace(second)
	dir := notingClaude(t, asClaude)
	signedIn(t, state, "work") // it does not go there
	comeBack(t, second, 1)
	_, now := second.Get("ann")
	if !now.Resumed || now.ClaudeUUID != info.ClaudeUUID || now.ClaudeAccount != hostAccount {
		t.Errorf("it is %+v", now)
	}
	env, args := startOfClaude(t, dir, "ann")
	_, own := env[configFolderEnv]
	_, other := env[signInFolderEnv]
	if own || other || !strings.Contains(args, "--resume "+info.ClaudeUUID) {
		t.Errorf("it starts with a folder of its own: %v, of its sign-in: %v, and claude %s", own, other, args)
	}
	if !isThere(signIn) {
		t.Error("the person's sign-in is gone")
	}
	// Whoever picks another account for one of them in its place gets only the sign-in from there.
	d := second.wantedLocked("ann")
	d.spec.ClaudeTokenID = "work"
	if _, err := second.Restart(Doer{}, "ann"); err != nil {
		t.Fatal(err)
	}
	until(t, "it starts with the other account", func() bool {
		b, _ := os.ReadFile(filepath.Join(dir, "ann"))
		return strings.Contains(string(b), signInFolderEnv+"="+second.signInFolder("work")+"\n") && !strings.Contains(string(b), configFolderEnv+"=")
	})
}

// A person may ask for one of their own conversations. The agent, which has its own folder, gets
// a copy, and the person's stays as it is.
func TestAPersonsConversationComesAlong(t *testing.T) {
	r := newDaemon(t)
	inPlace(r)
	signedIn(t, r.stateDir, "work")
	home, folder := os.Getenv("HOME"), t.TempDir()
	const id = "0a0b0c0d-0000-4000-8000-000000000001"
	theirs := filepath.Join(talkDirs(home, folder, folderOf(folder))[0], id+".jsonl")
	write(t, theirs, "{\"of\":\"the person\"}\n")
	info, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: folder, AgentArgs: []string{"--resume", id}})
	if err != nil {
		t.Fatal(err)
	}
	copied, err := r.transcript(info.talksIn(), id, folder, info.folder)
	if err != nil || copied == "" || copied == theirs || mustRead(t, copied) != mustRead(t, theirs) {
		t.Errorf("it has %q, %v", copied, err)
	}
}

// folderOf is a folder that an agent sees under its own name.
func folderOf(dir string) folder { return folder{at: dir, real: dir} }

func wantLabels(t *testing.T, r *Runtime, want ...string) {
	t.Helper()
	for _, a := range r.ClaudeAccounts() { // what the daemon does in the background
		r.signInOf(a.ID, false)
	}
	if got := labels(r.ClaudeAccounts()); !slices.Equal(got, want) {
		t.Errorf("the accounts are %q, want %q", got, want)
	}
}
