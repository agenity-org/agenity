package runtime

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

const demoConfig = "[core]\n\trepositoryformatversion = 0\n[remote \"origin\"]\n\turl = https://git.example.org/o/r.git\n"

// account is one of git.example.org whose identity is known.
func account(name, email string) *GitProvider {
	return &GitProvider{ID: "gitea:https://git.example.org", Kind: GitProviderGitea, RepoURL: "https://git.example.org",
		User: "ada", Token: "leakme", CommitName: name, CommitEmail: email}
}

// noPerson is a machine where nobody has told git a name.
func noPerson(t *testing.T) (home string) {
	t.Helper()
	home = t.TempDir()
	for name, value := range map[string]string{"HOME": home, "XDG_CONFIG_HOME": "", "GIT_CONFIG_GLOBAL": "", "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "", "GIT_AUTHOR_EMAIL": "", "GIT_COMMITTER_NAME": "", "GIT_COMMITTER_EMAIL": "", "EMAIL": ""} {
		t.Setenv(name, value)
		if value == "" {
			_ = os.Unsetenv(name)
		}
	}
	return home
}

// realClone is a clone as git makes it, without a commit.
func realClone(t *testing.T, state, name string) (dir string) {
	t.Helper()
	dir = filepath.Join(state, "workspaces", name)
	if out, err := exec.Command("git", "init", "--quiet", dir).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if out, err := exec.Command("git", "-C", dir, "remote", "add", "origin", "https://git.example.org/o/r.git").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return dir
}

// commit makes one as an agent does, in this home, and says whose it is.
func commit(t *testing.T, dir, home string) string {
	t.Helper()
	for _, args := range [][]string{
		{"-c", "user.useConfigOnly=true", "-c", "commit.gpgsign=false", "commit", "--quiet", "--allow-empty", "-m", "work"},
		{"log", "-1", "--format=%an <%ae> %cn <%ce>"},
	} {
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		cmd.Env = append(os.Environ(), "HOME="+home)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
		if args[0] == "log" {
			author, committer, _ := strings.Cut(strings.TrimSpace(string(out)), "> ")
			if author+">" != committer {
				t.Errorf("the author is %s> and the committer %s", author, committer)
			}
			return committer
		}
	}
	return ""
}

// "Commit it" works in every clone, whoever set nothing, and says who it was.
func TestAnAgentCanCommitInAClone(t *testing.T) {
	const ofAccount = "Ada Lovelace <ada@noreply.git.example.org>"
	for name, c := range map[string]struct {
		account   *GitProvider
		inClone   string // what the person set in the repository
		ofPerson  string // and for themselves on the machine
		ofAgent   string // and in the home that the agent has
		container bool
		want      string
	}{
		"an account":                             {account: account("Ada Lovelace", "ada@noreply.git.example.org"), want: ofAccount},
		"an account, in a container":             {account: account("Ada Lovelace", "ada@noreply.git.example.org"), container: true, want: ofAccount},
		"no account":                             {want: "Agenity <agenity@localhost>"},
		"no account, in a container":             {container: true, want: "Agenity <agenity@localhost>"},
		"a name with signs of its own":           {account: account(`A "da" \ #; Lovelace`, "ada@noreply.git.example.org"), want: `A "da" \ #; Lovelace <ada@noreply.git.example.org>`},
		"the repository has a name":              {account: account("Ada Lovelace", "ada@noreply.git.example.org"), inClone: "[user]\n\tname = Repo\n\temail = repo@example.com\n", want: "Repo <repo@example.com>"},
		"the repository has only an address":     {account: account("Ada Lovelace", "ada@noreply.git.example.org"), inClone: "[user]\n\temail = repo@example.com\n", want: "Ada Lovelace <repo@example.com>"},
		"the person has a name":                  {account: account("Ada Lovelace", "ada@noreply.git.example.org"), ofPerson: "[user]\n\tname = Me\n\temail = me@example.com\n", want: "Me <me@example.com>"},
		"the person has a name, in a container":  {account: account("Ada Lovelace", "ada@noreply.git.example.org"), ofPerson: "[user]\n\tname = Me\n\temail = me@example.com\n", container: true, want: "Me <me@example.com>"},
		"the home of the agent has one":          {account: account("Ada Lovelace", "ada@noreply.git.example.org"), ofPerson: "[user]\n\tname = Me\n\temail = me@example.com\n", ofAgent: "[user]\n\tname = There\n\temail = there@example.com\n", container: true, want: "There <there@example.com>"},
		"the repository before all others":       {account: account("Ada Lovelace", "ada@noreply.git.example.org"), inClone: "[user]\n\tname = Repo\n\temail = repo@example.com\n", ofPerson: "[user]\n\tname = Me\n\temail = me@example.com\n", container: true, want: "Repo <repo@example.com>"},
		"an account of another server than this": {account: &GitProvider{ID: "github:https://github.com", Kind: GitProviderGitHub, RepoURL: "https://github.com", Token: "x", CommitName: "Eve", CommitEmail: "eve@example.com"}, want: "Agenity <agenity@localhost>"},
	} {
		t.Run(name, func(t *testing.T) {
			person := noPerson(t)
			var r *Runtime
			home := person
			if c.container {
				r, home = withContainers(t), t.TempDir()
				person = os.Getenv("HOME")
			} else {
				r, _ = bareRuntime(t)
			}
			state, err := r.stateFolder()
			if err != nil {
				t.Fatal(err)
			}
			if c.account != nil {
				if err := SaveGitProviders(r.stateDir, []*GitProvider{c.account}); err != nil {
					t.Fatal(err)
				}
			}
			dir := realClone(t, state, "github.com-o-r")
			config := filepath.Join(dir, ".git", "config")
			put(t, config, got(t, config)+c.inClone)
			if c.ofPerson != "" {
				put(t, filepath.Join(person, ".gitconfig"), c.ofPerson)
			}
			if c.ofAgent != "" {
				put(t, filepath.Join(home, ".gitconfig"), c.ofAgent)
			}
			r.prepareWorkspace(dir)
			r.prepareIdentity(dir, home, "")
			if who := commit(t, dir, home); who != c.want {
				t.Errorf("the commit is by %s, want %s", who, c.want)
			}
			before := got(t, config)
			r.prepareWorkspace(dir)
			r.prepareIdentity(filepath.Join(dir, "sub"), home, "")
			if after := got(t, config); after != before {
				t.Errorf("a second start changes the settings:\n%s\n%s", before, after)
			}
			if c.inClone != "" && !strings.Contains(before, c.inClone) {
				t.Errorf("the settings of the person are gone:\n%s", before)
			}
		})
	}
}

// What a person sets later counts, and a folder of their own stays as it is.
func TestTheNameOfAPersonComesBeforeTheAccounts(t *testing.T) {
	home := noPerson(t)
	r, state := bareRuntime(t)
	if err := SaveGitProviders(state, []*GitProvider{account("Ada", "ada@noreply.git.example.org")}); err != nil {
		t.Fatal(err)
	}
	dir := realClone(t, state, "o-r")
	r.prepareIdentity(dir, home, "")
	if who := commit(t, dir, home); who != "Ada <ada@noreply.git.example.org>" {
		t.Fatalf("the commit is by %s", who)
	}
	for _, args := range [][]string{{"user.name", "Later"}, {"user.email", "later@example.com"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir, "config"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}
	r.prepareIdentity(dir, home, "")
	if who := commit(t, dir, home); who != "Later <later@example.com>" {
		t.Errorf("the commit is by %s", who)
	}

	own := t.TempDir()
	put(t, filepath.Join(own, ".git", "config"), demoConfig)
	r.prepareIdentity(own, home, "")
	if config := got(t, filepath.Join(own, ".git", "config")); config != demoConfig || exists(filepath.Join(own, identityFile)) {
		t.Errorf("the folder of the person is changed:\n%s", config)
	}
}

// An agent may write in its clone: nothing outside of it is read or written.
func TestAnIdentityFollowsNoLink(t *testing.T) {
	home := noPerson(t)
	r, state := bareRuntime(t)
	outside := filepath.Join(t.TempDir(), "outside")
	put(t, outside, "secret\n")
	dir := oldClone(t, state, "o-r", demoConfig)
	link(t, outside, filepath.Join(dir, identityFile))
	r.prepareIdentity(dir, home, "")
	if text := got(t, outside); text != "secret\n" {
		t.Errorf("a file outside of the clone is written: %q", text)
	}
	other := oldClone(t, state, "o-s", demoConfig)
	if err := os.Remove(filepath.Join(other, ".git", "config")); err != nil {
		t.Fatal(err)
	}
	link(t, outside, filepath.Join(other, ".git", "config"))
	r.prepareIdentity(other, home, "")
	if text := got(t, outside); text != "secret\n" {
		t.Errorf("a file outside of the clone is written: %q", text)
	}
}

// gitAPI answers as a git server does when it is asked who somebody is.
func gitAPI(t *testing.T, answers map[string]any) (address string) {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer, ok := answers[r.URL.Path]
		if r.URL.Path == "/api/v1/users/ada" && r.Header.Get("Authorization") != "" {
			t.Error("asked who others see with the token of the person")
		}
		if !ok {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(answer)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// The commits carry the address that the server gives for them, and never one that
// the person has not published.
func TestNoPrivateAddressIsPublished(t *testing.T) {
	const private = "private@example.com"
	for name, c := range map[string]struct {
		kind    GitProviderKind
		answers map[string]any
		want    string
	}{
		"GitHub of a company": {GitProviderGitHub, map[string]any{"/api/v3/user": map[string]any{"id": 42, "login": "ada", "name": "Ada Lovelace", "email": private}},
			"Ada Lovelace <42+ada@users.noreply.127.0.0.1>"},
		"GitHub without a name": {GitProviderGitHub, map[string]any{"/api/v3/user": map[string]any{"id": 12345678901, "login": "ada", "name": nil}},
			"ada <12345678901+ada@users.noreply.127.0.0.1>"},
		"GitLab, the private address is the one for commits": {GitProviderGitLab, map[string]any{"/api/v4/user": map[string]any{"id": 42, "username": "ada", "name": "Ada", "email": private, "commit_email": private}},
			"Ada <42-ada@users.noreply.127.0.0.1>"},
		"GitLab, chosen": {GitProviderGitLab, map[string]any{"/api/v4/user": map[string]any{"id": 42, "username": "ada", "name": "Ada", "email": private, "commit_email": "work@example.com"}},
			"Ada <work@example.com>"},
		"GitLab, not said which one is private": {GitProviderGitLab, map[string]any{"/api/v4/user": map[string]any{"id": 42, "username": "ada", "name": "Ada", "commit_email": private}},
			"Ada <42-ada@users.noreply.127.0.0.1>"},
		"GitLab, published": {GitProviderGitLab, map[string]any{"/api/v4/user": map[string]any{"id": 42, "username": "ada", "name": "Ada", "email": "open@example.com", "public_email": "open@example.com", "commit_email": "open@example.com"}},
			"Ada <open@example.com>"},
		"Gitea": {GitProviderGitea, map[string]any{"/api/v1/user": map[string]any{"id": 7, "login": "ada", "full_name": "Ada Lovelace", "email": private}, "/api/v1/users/ada": map[string]any{"login": "ada", "email": "ada@noreply.git.example.org"}},
			"Ada Lovelace <ada@noreply.git.example.org>"},
		"Gitea that shows addresses": {GitProviderGitea, map[string]any{"/api/v1/user": map[string]any{"id": 7, "login": "ada", "full_name": "", "email": private}, "/api/v1/users/ada": map[string]any{"login": "ada", "email": private}},
			"ada <ada@noreply.127.0.0.1>"},
		"a name that is none": {GitProviderGitea, map[string]any{"/api/v1/user": map[string]any{"login": "ada", "full_name": "<>\n\x00 . ", "email": private}},
			"ada <ada@noreply.127.0.0.1>"},
	} {
		t.Run(name, func(t *testing.T) {
			forgetest.Needs(t, c.kind)
			p := &GitProvider{Kind: c.kind, RepoURL: gitAPI(t, c.answers), Token: "leakme"}
			if err := p.Look(t.Context()); err != nil {
				t.Fatal(err)
			}
			if who := p.CommitName + " <" + p.CommitEmail + ">"; who != c.want {
				t.Errorf("the commits are by %s, want %s", who, c.want)
			}
		})
	}
	if err := (&GitProvider{Kind: GitProviderGitea, RepoURL: gitAPI(t, map[string]any{"/api/v1/user": map[string]any{}}), Token: "x"}).Look(t.Context()); err == nil {
		t.Error("a server that names no user counts as one")
	}
}

// An account that an earlier version stored has no identity: the clone gets the
// default at once, and that of the account as soon as the server has said it.
func TestAnAccountOfAnEarlierVersionIsAsked(t *testing.T) {
	home := noPerson(t)
	r, state := bareRuntime(t)
	address := gitAPI(t, map[string]any{"/api/v1/user": map[string]any{"login": "ada", "full_name": "Ada Lovelace"}})
	if err := SaveGitProviders(state, []*GitProvider{{ID: "gitea:" + address, Kind: GitProviderGitea, RepoURL: address, Token: "leakme"}}); err != nil {
		t.Fatal(err)
	}
	dir := oldClone(t, state, "o-r", strings.ReplaceAll(demoConfig, "https://git.example.org", address))
	r.prepareIdentity(dir, home, "")
	file := filepath.Join(dir, identityFile)
	if text := got(t, file); !strings.Contains(text, "[user]") {
		t.Fatalf("the clone has no name yet:\n%s", text)
	}
	for end := time.Now().Add(20 * time.Second); !strings.Contains(got(t, file), "Ada Lovelace"); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the name of the account does not come:\n%s", got(t, file))
		}
	}
	if providers, err := LoadGitProviders(state); err != nil || providers[0].CommitName != "Ada Lovelace" || providers[0].Token != "leakme" {
		t.Errorf("the account is stored as %+v, %v", providers, err)
	}
}
