package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/forge/forgetest"
	"github.com/agenity-org/agenity/internal/runtime"
)

func TestTheAddressOfARepository(t *testing.T) {
	forgetest.Needs(t, "github", "gitlab", "bitbucket")
	for typed, want := range map[string]string{
		"https://github.com/ada/app":                             "https://github.com/ada/app.git",
		" https://github.com/ada/app.git\n":                      "https://github.com/ada/app.git",
		"https://www.GitHub.com/ada/app/tree/main/docs?tab=x#y":  "https://github.com/ada/app.git",
		"HTTPS://gitlab.com/group/part/app/-/tree/main":          "https://gitlab.com/group/part/app.git",
		"https://git.example.org:8443/scm/ada/app.git":           "https://git.example.org:8443/scm/ada/app.git",
		"https://git.example.org:443/ada/app/":                   "https://git.example.org/ada/app",
		"https://www.example.org/ada/app":                        "https://www.example.org/ada/app",
		"https://bitbucket.org/ada/app/src/main/":                "https://bitbucket.org/ada/app.git",
		"https://10.0.0.8/ada/app.git":                           "https://10.0.0.8/ada/app.git",
		"https://git.example.org/ada/app.git;--upload-pack=true": "https://git.example.org/ada/app.git;--upload-pack=true",
	} {
		if got, err := repoAddress(typed); got != want || err != nil {
			t.Errorf("%q: %q %v, want %q", typed, got, err, want)
		}
	}

	for typed, want := range map[string]struct{ words, meant string }{
		"git@github.com:ada/app.git":                    {"needs an ssh key", "https://github.com/ada/app.git"},
		"git.example.org:ada/app.git":                   {"needs an ssh key", "https://git.example.org/ada/app.git"},
		"ssh://git@github.com/ada/app.git":              {"needs an ssh key", "https://github.com/ada/app.git"},
		"ssh://git@ssh.github.com:443/ada/app.git":      {"needs an ssh key", "https://github.com/ada/app.git"},
		"ssh://git@git.example.org:2222/ada/app.git":    {"needs an ssh key", "https://git.example.org/ada/app.git"},
		"git+ssh://git@git.example.org/ada/app.git":     {"needs an ssh key", "https://git.example.org/ada/app.git"},
		"github.com/ada/app":                            {"https:// at the beginning is missing", "https://github.com/ada/app.git"},
		"http://github.com/ada/app":                     {"only over https", "https://github.com/ada/app.git"},
		"git://git.example.org/ada/app.git":             {"only over https", "https://git.example.org/ada/app.git"},
		"https://ada:" + leak + "@github.com/ada/app":   {"password or a token", "https://github.com/ada/app.git"},
		"http://ada:" + leak + "@git.example.org/a/app": {"only over https", "https://git.example.org/a/app"},
		"https://github.com":                            {"address of a server", ""},
		"https://github.com/ada":                        {"address of a server", ""},
		"https://git.example.org/":                      {"address of a server", ""},
		"https://localhost/ada/app":                     {"computer itself", ""},
		"https://git.localhost:3000/ada/app":            {"computer itself", ""},
		"https://127.0.0.1/ada/app":                     {"computer itself", ""},
		"https://127.1/ada/app":                         {"computer itself", ""},
		"https://2130706433/ada/app":                    {"computer itself", ""},
		"https://0x7f000001/ada/app":                    {"computer itself", ""},
		"https://[::1]/ada/app":                         {"computer itself", ""},
		"https://[::ffff:127.0.0.1]/ada/app":            {"computer itself", ""},
		"https://0.0.0.0/ada/app":                       {"computer itself", ""},
		"https://169.254.169.254/ada/app":               {"computer itself", ""},
		"http://localhost:3000/ada/app":                 {"only over https", ""},
		"git@localhost:ada/app.git":                     {"needs an ssh key", ""},
		"":                                              {"not the address of a repository", ""},
		"-uhttps://github.com/ada/app":                  {"not the address of a repository", ""},
		"--upload-pack=touch /x":                        {"not the address of a repository", ""},
		"ext::sh -c touch% /x":                          {"not the address of a repository", ""},
		"ext::https://github.com/ada/app":               {"not the address of a repository", ""},
		"file:///srv/app":                               {"not the address of a repository", ""},
		"ftp://git.example.org/ada/app":                 {"not the address of a repository", ""},
		"/srv/app":                                      {"not the address of a repository", ""},
		"../app":                                        {"not the address of a repository", ""},
		"~/app":                                         {"not the address of a repository", ""},
		"app":                                           {"not the address of a repository", ""},
		"https://github.com/ada/app\nx":                 {"not the address of a repository", ""},
		"https:///ada/app":                              {"not the address of a repository", ""},
	} {
		got, err := repoAddress(typed)
		var not *notAnAddress
		if got != "" || !errors.As(err, &not) || !strings.Contains(not.words, want.words) || not.meant != want.meant {
			t.Errorf("%q: %q %v, want …%s… and %q", typed, got, err, want.words, want.meant)
		} else if strings.Contains(err.Error(), leak) {
			t.Errorf("%q: the password is in the answer: %v", typed, err)
		}
	}
}

func TestAnAddressIsCheckedBeforeTheLaunch(t *testing.T) {
	s, _, state := bareServer(t)
	ask := func(address string) (status int, answer struct{ Error, Meant string }) {
		body, _ := json.Marshal(map[string]string{"address": address})
		rec := call(t, s, http.MethodPost, "/api/v1/repo-address", string(body))
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
			t.Errorf("%s: %s", address, rec.Body)
		}
		return rec.Code, answer
	}
	if status, got := ask("git@github.com:ada/app.git"); status != http.StatusUnprocessableEntity || got.Meant != "https://github.com/ada/app.git" {
		t.Errorf("ssh: %d %+v", status, got)
	}
	if status, got := ask("https://nowhere.invalid/ada/app"); status != http.StatusUnprocessableEntity || got.Error != "nowhere.invalid does not answer. Check the address and the connection, and try again." {
		t.Errorf("a server that is not there: %d %+v", status, got)
	}

	// The launch itself takes no other address either.
	for _, address := range []string{"file://" + state, state, "--upload-pack=x", "https://localhost/ada/app", "ext::sh"} {
		body, _ := json.Marshal(map[string]any{"name": "a", "agent": "sovereign-shell", "clone_url": address})
		if rec := call(t, s, http.MethodPost, "/api/v1/sessions", string(body)); rec.Code != http.StatusBadRequest {
			t.Errorf("a launch at %s: %d %s", address, rec.Code, rec.Body)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(state, "workspaces", "*")); len(left) != 0 {
		t.Errorf("it left %q", left)
	}
}

// Without a choice of the person the account of the server is taken, and none for a
// repository that everybody may read.
func TestWhichAccountOpensARepository(t *testing.T) {
	s, _, state := bareServer(t)
	h := newGitHost(t, "ada", leak)
	_, err := s.rt.RepositoryAccess(h.url+"/ada/demo.git", "")
	if err == nil || !strings.Contains(err.Error(), "This repository is private, or there is none at this address.") {
		t.Errorf("without an account: %v", err)
	}
	accounts := []*runtime.GitProvider{
		{ID: "other", Kind: "gitea", RepoURL: "https://git.example.org", User: "ada", Token: leak},
		{ID: "old", Kind: "gitea", RepoURL: h.url, User: "ada", Token: "ended"},
	}
	if err := runtime.SaveGitProviders(state, accounts); err != nil {
		t.Fatal(err)
	}
	if _, err = s.rt.RepositoryAccess(h.url+"/ada/demo.git", ""); err == nil || !strings.Contains(err.Error(), "does not accept the token of your account any more") {
		t.Errorf("with an old token: %v", err)
	}
	accounts = append(accounts, &runtime.GitProvider{ID: "good", Kind: "gitea", RepoURL: h.url + "/", User: "ada", Token: leak})
	if err := runtime.SaveGitProviders(state, accounts); err != nil {
		t.Fatal(err)
	}
	if p, err := s.rt.RepositoryAccess(h.url+"/ada/demo.git", ""); err != nil || p == nil || p.ID != "good" {
		t.Errorf("with a good one: %+v %v", p, err)
	}
	u, _ := url.Parse(h.url)
	if _, err := s.rt.RepositoryAccess("http://"+u.Host+"/ada/none.git", ""); err == nil || strings.Contains(err.Error(), "fatal") {
		t.Errorf("a repository that is not there: %v", err)
	}
	noPassword(t, s, h, state)
	if b, err := os.ReadFile(filepath.Join(state, "git-providers.json")); err != nil || strings.Contains(string(b), leak) {
		t.Errorf("the list: %v", err)
	}
}
