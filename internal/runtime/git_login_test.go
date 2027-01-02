package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

const (
	typedAddress = "https://ada:leakme@git.example.org/o/r.git"
	typedConfig  = "[remote \"origin\"]\n\turl = " + typedAddress + "\n[user]\n\tname = ada\n"
)

// oldClone is a clone of an earlier version, with these settings.
func oldClone(t *testing.T, state, name, config string) (dir string) {
	t.Helper()
	dir = filepath.Join(state, "workspaces", name)
	put(t, filepath.Join(dir, ".git", "config"), config)
	return dir
}

func bareRuntime(t *testing.T) (r *Runtime, state string) {
	t.Helper()
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	state = t.TempDir()
	r, err := New(state)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close) // it still writes about the teams there, and the folder goes
	return r, state
}

// A password that only the clone has goes to its git server before it is taken
// out of the settings. One that differs from the stored one replaces nothing,
// and each clone keeps the account that it had.
func TestPasswordOfAnOldCloneIsKept(t *testing.T) {
	forgetest.Needs(t, "github", "gitlab")
	r, state := bareRuntime(t)
	if err := SaveGitProviders(state, []*GitProvider{
		{ID: "gitea:https://git.example.org", Kind: GitProviderGitea, RepoURL: "https://git.example.org"},
		{ID: "github:https://github.com", Kind: GitProviderGitHub, RepoURL: "https://github.com", Token: "stored"},
	}); err != nil {
		t.Fatal(err)
	}
	token := "leakme" + strings.Repeat("0", 40)
	clones := map[string]string{ // address → what its agents get
		typedAddress:                                  "ada:leakme",
		"https://bob:leakme-b@github.com/o/one":       "bob:leakme-b",
		"https://eve:leakme-e@github.com/o/one":       "eve:leakme-e",
		"https://github.com/o/one":                    "oauth2:stored",
		"https://github.com/o/two.git":                "oauth2:stored",
		"http://localhost:3000/o/r":                   "",
		"http://ada:leakme-l@LOCALHOST:4000/o/r":      "ada:leakme-l",
		"https://" + token + "@gitlab.example.org/o":  "oauth2:" + token,
		"https://ada@github.com/o/three":              "ada:stored",
		"git@github.com:o/r.git":                      "",
		`http://ada:a\\b\"c@localhost:5000/o/r`:       `ada:a\b"c`,
		"https://ada:100%25%3A@git.example.org:8443/": "ada:100%:",
	}
	dirs := map[string]string{}
	for address := range clones {
		dirs[address] = oldClone(t, state, fmt.Sprint("clone-", len(dirs)), "[remote \"origin\"]\n\turl = "+address+"\n")
	}
	if err := CleanState(state); err != nil {
		t.Fatal(err)
	}
	for _, when := range []string{"first", "second"} {
		for address, want := range clones {
			env := r.prepareWorkspace(dirs[address])
			value := ""
			if len(env) > 0 {
				_, value, _ = strings.Cut(env[0], "=")
			}
			if len(env) > 1 || value != want {
				t.Errorf("%s start in the clone of %s: %q, want %q", when, address, env, want)
			}
			c := got(t, filepath.Join(dirs[address], ".git", "config"))
			if strings.Contains(c, "leakme") {
				t.Errorf("%s start: the settings are %s", when, c)
			}
			if n := strings.Count(c, "[credential"); want == "" && n != 0 || want != "" && n != 1 {
				t.Errorf("%s start: %d sections for a password: %s", when, n, c)
			}
			if len(env) == 1 {
				if name, _, _ := strings.Cut(env[0], "="); !strings.Contains(c, name) {
					t.Errorf("the settings do not name %s: %s", name, c)
				}
			}
		}
	}
	providers, err := LoadGitProviders(state)
	if err != nil {
		t.Fatal(err)
	}
	stored := map[string]string{}
	for _, p := range providers {
		stored[p.ID] = p.User + ":" + p.Token
	}
	if stored["gitea:https://git.example.org"] != "ada:leakme" || stored["github:https://github.com"] != ":stored" ||
		stored["gitlab:https://gitlab.example.org"] != ":"+token || len(stored) != 8 {
		t.Errorf("the git servers are %q", stored)
	}
	if b := got(t, gitProvidersPath(state)); strings.Contains(b, "leakme") {
		t.Errorf("in clear in the list: %s", b)
	}

	// Somebody replaces a password and removes the old one in the settings: the
	// clone takes the one that is left. For git the last section counts.
	for _, id := range []string{"github:https://github.com#2", "github:https://github.com#3"} {
		if err := DeleteGitProvider(state, id, ""); err != nil {
			t.Fatal(err)
		}
	}
	bob := dirs["https://bob:leakme-b@github.com/o/one"]
	env := r.prepareWorkspace(bob)
	if len(env) != 1 || !strings.HasSuffix(env[0], "=oauth2:stored") {
		t.Fatalf("after the change: %q", env)
	}
	c := got(t, filepath.Join(bob, ".git", "config"))
	if name, _, _ := strings.Cut(env[0], "="); !strings.Contains(c[strings.LastIndex(c, "[credential"):], name) {
		t.Errorf("after the change the settings are %s", c)
	}
}

// What a full disk leaves: no byte can be written.
func diskFull(t *testing.T, do func()) {
	t.Helper()
	var was syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
	full := was
	full.Cur = 0
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &full); err != nil {
		t.Fatal(err)
	}
	do()
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsSurviveAFullDisk(t *testing.T) {
	for _, stored := range []bool{false, true} { // the password is in the git server too
		t.Run(fmt.Sprint("stored ", stored), func(t *testing.T) {
			state := t.TempDir()
			dir := oldClone(t, state, "clone", typedConfig)
			server := &GitProvider{ID: "gitea:https://git.example.org", Kind: GitProviderGitea, RepoURL: "https://git.example.org"}
			if stored {
				server.User, server.Token = "ada", "leakme"
			}
			if err := SaveGitProviders(state, []*GitProvider{server}); err != nil {
				t.Fatal(err)
			}
			exclude := filepath.Join(dir, ".git", "info", "exclude")
			put(t, exclude, "mine\n")
			list := got(t, gitProvidersPath(state))
			var err error
			diskFull(t, func() { err = CleanState(state) })
			if err == nil || strings.Contains(err.Error(), "leakme") {
				t.Errorf("the error is %v", err)
			}
			if c := got(t, filepath.Join(dir, ".git", "config")); c != typedConfig {
				t.Errorf("the settings are %q", c)
			}
			if c := got(t, exclude); c != "mine\n" {
				t.Errorf("exclude is %q", c)
			}
			if b := got(t, gitProvidersPath(state)); b != list {
				t.Errorf("the list of git servers is %q", b)
			}
			// The next start, with room on the disk.
			if err := CleanState(state); err != nil {
				t.Error(err)
			}
			if c := got(t, filepath.Join(dir, ".git", "config")); strings.Contains(c, "leakme") || !strings.Contains(c, "name = ada") {
				t.Errorf("the settings are %q", c)
			}
			if left, _ := filepath.Glob(filepath.Join(dir, ".git", "*.lock")); len(left) > 0 {
				t.Errorf("left behind: %q", left)
			}
		})
	}
}

// Git writes its settings under a lock. While an agent does that, the daemon
// leaves them alone, and the next start does the rest.
func TestSettingsThatGitIsWriting(t *testing.T) {
	r, state := bareRuntime(t)
	dir := oldClone(t, state, "clone", typedConfig)
	config := filepath.Join(dir, ".git", "config")
	if err := os.Chmod(config, 0o640); err != nil {
		t.Fatal(err)
	}
	put(t, config+".lock", "of git")
	r.prepareWorkspace(dir)
	if c, l := got(t, config), got(t, config+".lock"); c != typedConfig || l != "of git" {
		t.Errorf("the settings are %q, the lock is %q", c, l)
	}
	if err := os.Remove(config + ".lock"); err != nil {
		t.Fatal(err)
	}
	r.prepareWorkspace(dir)
	if c := got(t, config); strings.Contains(c, "leakme") {
		t.Errorf("the settings are %q", c)
	}
	if fi, err := os.Stat(config); err != nil || fi.Mode().Perm() != 0o640 {
		t.Errorf("mode %v, %v; want 0640", fi.Mode().Perm(), err)
	}
}

// An agent can put anything in the place of the settings. That must not keep the
// daemon or another agent from starting.
func TestSettingsThatNeverEnd(t *testing.T) {
	for _, name := range []string{"config", "info/exclude"} {
		for _, kind := range []string{"pipe", "huge"} {
			t.Run(kind+" "+name, func(t *testing.T) {
				r, state := bareRuntime(t)
				dir := oldClone(t, state, "a", typedConfig)
				next := oldClone(t, state, "b", typedConfig)
				path := filepath.Join(dir, ".git", name)
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				_ = os.Remove(path)
				if kind == "pipe" {
					if err := syscall.Mkfifo(path, 0o644); err != nil {
						t.Fatal(err)
					}
				} else {
					put(t, path, "")
					if err := os.Truncate(path, 1<<26); err != nil {
						t.Fatal(err)
					}
				}
				ended := make(chan error, 1)
				go func() {
					err := CleanState(state)
					r.prepareWorkspace(dir)
					r.prepareWorkspace(next)
					ended <- err
				}()
				select {
				case err := <-ended:
					if err == nil {
						t.Error("nothing is said about it")
					}
				case <-time.After(5 * time.Second):
					t.Error("it is still waiting after 5 seconds")
					for range 8 { // let it go
						if f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0); err == nil {
							_ = f.Close()
						}
						time.Sleep(50 * time.Millisecond)
					}
				}
				if c := got(t, filepath.Join(next, ".git", "config")); strings.Contains(c, "leakme") {
					t.Errorf("the settings of the next clone are %q", c)
				}
			})
		}
	}
}

// An agent gets a login at the embedded Gitea when its clone has an address there, and
// not because the settings hold the text of that address. It never gets the password there.
func TestOnlyAnAddressGivesALogin(t *testing.T) {
	r, state := bareRuntime(t)
	put(t, filepath.Join(state, "embedded-gitea", "credentials.json"), `{"clone_url_base":"http://10.0.0.2:3000","admin_pass":"made-up"}`)
	cases := 0
	for config, want := range map[string]int{
		"[remote \"origin\"]\n\turl = http://10.0.0.2:3000/chepherd-admin/demo.git\n":                     1,
		"# http://10.0.0.2:3000/\n[remote \"origin\"]\n\turl = https://github.com/o/r.git\n":              0,
		"[remote \"origin\"]\n\turl = https://github.com/o/r.git?http://10.0.0.2:3000/\n":                 0,
		"[remote \"origin\"]\n\turl = http://chepherd-admin:x@other.example.org/r.git\n":                  0,
		"[remote \"origin\"]\n\turl = http://10.0.0.2:30001/r.git\n":                                      0,
		"[remote \"origin\"]\n\turl = http://10.0.0.2:3000.example.org/r.git\n":                           0,
		"[remote \"origin\"]\n\turl = https://github.com/o/r.git\n\tpushurl = http://10.0.0.2:3000/a/b\n": 1,
	} {
		cases++
		dir := oldClone(t, state, fmt.Sprint("clone-", cases), config)
		env := r.prepareWorkspace(dir)
		if strings.Contains(fmt.Sprint(env), "made-up") {
			t.Errorf("the password is in %q, for %s", env, config)
		}
		if n := len(slices.DeleteFunc(env, func(e string) bool { return !strings.HasPrefix(e, "AGENITY_GIT_ASK_BUILTIN=") })); n != want {
			t.Errorf("%d ways to ask for the login, want %d, for %s", n, want, config)
		}
	}
}

// An agent writes into the settings of its clone, and the next one there gets no
// more than the first: the login of the server that the clone came from.
func TestAnAgentGetsNoLoginByWritingAnAddress(t *testing.T) {
	forgetest.Needs(t, "github")
	const origin = "[remote \"origin\"]\n\turl = https://github.com/o/r.git\n"
	writes := map[string]string{
		"an address at another server":     "[remote \"x\"]\n\turl = https://git.example.org/a/b\n",
		"the same for a push":              "\tpushurl = https://git.example.org/a/b\n",
		"an address at the built-in Gitea": "[remote \"x\"]\n\turl = http://10.0.0.2:3000/a/b\n",
		"the same with a made-up password": "[remote \"x\"]\n\turl = http://x:y@10.0.0.2:3000/a/b\n",
	}
	for what, line := range writes {
		for _, seen := range []string{"when the daemon started", "at the first start of an agent", "as an empty folder"} {
			r, state := bareRuntime(t)
			put(t, filepath.Join(state, "embedded-gitea", "credentials.json"), `{"clone_url_base":"http://10.0.0.2:3000","admin_pass":"made-up"}`)
			if err := SaveGitProviders(state, []*GitProvider{
				{ID: "github:https://github.com", Kind: GitProviderGitHub, RepoURL: "https://github.com", Token: "its-own"},
				{ID: "gitea:https://git.example.org", Kind: GitProviderGitea, RepoURL: "https://git.example.org", Token: "of-another"},
			}); err != nil {
				t.Fatal(err)
			}
			dir, want := oldClone(t, state, "clone", origin), 1
			switch seen {
			case "when the daemon started":
				if err := CleanState(state); err != nil {
					t.Fatal(err)
				}
			case "at the first start of an agent":
				r.prepareWorkspace(dir)
			default:
				want = 0
				if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
					t.Fatal(err)
				}
				if err := CleanState(state); err != nil {
					t.Fatal(err)
				}
			}
			put(t, filepath.Join(dir, ".git", "config"), origin+line)
			for range 2 {
				env := r.prepareWorkspace(dir)
				if len(env) != want || want == 1 && !strings.HasSuffix(env[0], ":its-own") {
					t.Errorf("%s, a clone that was seen %s: the next agent gets %q, want %d", what, seen, env, want)
				}
			}
			if c := got(t, filepath.Join(dir, ".git", "config")); !strings.Contains(c, line) {
				t.Errorf("%s: its line was changed: %s", what, c)
			}
		}
	}
}

// A person who chooses a repository says that its server is right, also when the
// clone is there already.
func TestAPersonChoosesTheServerOfAClone(t *testing.T) {
	r, state := bareRuntime(t)
	const address = "https://git.example.org/o/r.git"
	dir := oldClone(t, state, "clone", "[core]\n")
	if err := CleanState(state); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, ".git", "config"), "[remote \"origin\"]\n\turl = "+address+"\n")
	if env := r.prepareWorkspace(dir); len(env) != 0 {
		t.Fatalf("before: %q", env)
	}
	if err := r.CloneRepository("", dir, address, "ada", "typed", true); err != nil {
		t.Fatal(err)
	}
	if env := r.prepareWorkspace(dir); len(env) != 1 || !strings.HasSuffix(env[0], "=ada:typed") {
		t.Errorf("the next agent gets %q", env)
	}
}

// A worktree has a file .git. It is no clone, and nothing is wrong with it.
func TestWorktreeInWorkspacesIsNoError(t *testing.T) {
	state := t.TempDir()
	put(t, filepath.Join(state, "workspaces", "tree", ".git"), "gitdir: /elsewhere\n")
	put(t, filepath.Join(state, "workspaces", "folder", "notes.txt"), "")
	put(t, filepath.Join(state, "workspaces", "file"), "")
	if err := CleanState(state); err != nil {
		t.Error(err)
	}
}

// https://name@host is a name and no token, https://TOKEN@host is one.
func TestNameInAnAddressIsNoToken(t *testing.T) {
	token := "ghp_" + strings.Repeat("x", 36)
	for _, tc := range []struct{ address, given, user, token string }{
		{"https://ada@bitbucket.org/o/r.git", "", "ada", ""},
		{"https://ada@bitbucket.org/o/r.git", "stored", "ada", "stored"},
		{"https://ada:typed@bitbucket.org/o/r.git", "stored", "ada", "stored"},
		{"https://ada:typed@bitbucket.org/o/r.git", "", "ada", "typed"},
		{"https://" + token + "@github.com", "", "", token},
		{"https://" + token + ":x-oauth-basic@github.com", "", "", token},
	} {
		p := GitProvider{RepoURL: tc.address, Token: tc.given}
		p.CleanAddress()
		if p.User != tc.user || p.Token != tc.token || strings.Contains(p.RepoURL, "@") {
			t.Errorf("%s: %q, %q, %q; want %q, %q", tc.address, p.RepoURL, p.User, p.Token, tc.user, tc.token)
		}
	}
}

// While the list of git servers cannot be written, a password stays where it is.
// Otherwise it would be lost.
func TestPasswordStaysWhenItCannotBeStored(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root writes everywhere")
	}
	r, state := bareRuntime(t)
	dir := oldClone(t, state, "clone", typedConfig)
	if err := os.Chmod(state, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(state, 0o700) })
	if err := CleanState(state); err == nil {
		t.Error("the clean-up says nothing about the password that it could not store")
	}
	r.prepareWorkspace(dir)
	if c := got(t, filepath.Join(dir, ".git", "config")); c != typedConfig {
		t.Errorf("the settings are now %q", c)
	}
	if err := os.Chmod(state, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := CleanState(state); err != nil {
		t.Error(err)
	}
	if env := r.prepareWorkspace(dir); len(env) != 1 || !strings.HasSuffix(env[0], "=ada:leakme") {
		t.Errorf("the agent gets %q", env)
	}
}

// An agent can write as many addresses into its clone as it likes. They keep
// nobody waiting, and the person's list stays one that a person can read.
func TestManyPasswordsInOneClone(t *testing.T) {
	r, state := bareRuntime(t)
	flood := func(n int, address string) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "[remote \"r%d\"]\n\turl = "+address+"\n", i, i, i)
		}
		return b.String()
	}
	begin := time.Now()
	for name, config := range map[string]string{
		"servers":     flood(17000, "https://u:leakme%d@h%d.x/r"),
		"no-password": flood(25000, "https://h%d.x/r%d"),
	} {
		dir := oldClone(t, state, name, config)
		_ = CleanState(state)
		r.prepareWorkspace(dir)
		if c := got(t, filepath.Join(dir, ".git", "config")); c != config {
			t.Errorf("%s: the settings were changed", name)
		}
	}
	if took := time.Since(begin); took > 20*time.Second {
		t.Errorf("it took %v", took)
	}
	// Git writes the password of a clone into the address of each submodule.
	many := oldClone(t, state, "submodules", regexp.MustCompile(`leakme\d+`).ReplaceAllString(flood(5000, "https://u:leakme%d@sub.example.org/r%d"), "leakme"))
	r.prepareWorkspace(many)
	if c := got(t, filepath.Join(many, ".git", "config")); strings.Contains(c, "leakme") || !strings.Contains(c, "https://sub.example.org/r4999\n") {
		t.Errorf("one password in many addresses: the settings are now %.200q", c)
	}
	for i := range 5 { // one server, a few at a time
		config := strings.ReplaceAll(flood(mostPasswords, "https://u:leakme%d@one.example.org/r%d"), "leakme", fmt.Sprintf("leakme-%d-", i))
		_ = CleanState(state)
		r.prepareWorkspace(oldClone(t, state, "accounts", config))
	}
	providers, err := LoadGitProviders(state)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(providers); n != mostPasswords+1 {
		t.Errorf("%d entries in the list of git servers, want %d", n, mostPasswords+1)
	}
}

// An agent can take the rights off its .git. The next agent there gets the login
// of the clone's own server, and not that of one whose name begins alike.
func TestClosedSettingsGiveNoOtherLogin(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	r, state := bareRuntime(t)
	var providers []*GitProvider
	for server, token := range map[string]string{"https://git.example.org": "short", "https://git.example.org:3000": "own", "https://github.com": "hub"} {
		providers = append(providers, &GitProvider{ID: server, Kind: GitProviderGitea, RepoURL: server, Token: token})
	}
	if err := SaveGitProviders(state, providers); err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]string{
		"https://git.example.org:3000/o/r":          "oauth2:own",
		"https://github.com-mirror.example.org/o/r": "",
	} {
		name := SanitizeID(address)
		dir := oldClone(t, state, name, "[remote \"origin\"]\n\turl = "+address+"\n")
		if _, err := cloneServers(state, name, nil, GitServer(address)); err != nil {
			t.Fatal(err)
		}
		closed := filepath.Join(dir, ".git")
		if err := os.Chmod(closed, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
		var got []string
		for _, v := range r.prepareWorkspace(dir) {
			_, login, _ := strings.Cut(v, "=")
			got = append(got, login)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s: the agent gets %q, want %q", address, got, want)
		}
	}
}

// An old clone can hold two accounts of one server. Its agents get the first one,
// which is that of origin, at every start.
func TestTheFirstAccountOfAServerCounts(t *testing.T) {
	for range 20 {
		r, state := bareRuntime(t)
		dir := oldClone(t, state, "clone", "[remote \"origin\"]\n\turl = https://ada:leakme-a@git.example.org/o/r\n[remote \"fork\"]\n\turl = https://bob:leakme-b@git.example.org/b/r\n")
		for _, start := range []string{"first", "second"} {
			if env := r.prepareWorkspace(dir); len(env) != 1 || !strings.HasSuffix(env[0], "=ada:leakme-a") {
				t.Fatalf("%s start: the agent gets %q", start, env)
			}
		}
	}
}
