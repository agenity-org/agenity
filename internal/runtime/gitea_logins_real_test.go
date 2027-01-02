package runtime

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
)

// These run where AGENITY_REAL_GITEA names a folder with the program gitea, as
// TestBuiltInGitWithTheRealProgram does.

type signedAs struct{ user, word string }

// realServer is the built-in Git server of a runtime, asked past Agenity.
type realServer struct {
	t    *testing.T
	base string
}

func withRealGitea(t *testing.T) *Runtime {
	t.Helper()
	bin := os.Getenv("AGENITY_REAL_GITEA")
	if bin == "" {
		t.Skip("AGENITY_REAL_GITEA names no folder with the program gitea")
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &BareExecRuntime{}}
	t.Cleanup(r.endBuiltInGit)
	return r
}

func (g realServer) ask(as signedAs, method, path string, body any) (int, []byte) {
	g.t.Helper()
	b, _ := json.Marshal(body)
	req, err := http.NewRequest(method, g.base+"/api/v1"+path, bytes.NewReader(b))
	if err != nil {
		g.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	if as.user != "" {
		req.SetBasicAuth(as.user, as.word)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		g.t.Fatal(err)
	}
	defer resp.Body.Close()
	said, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, said
}

func (g realServer) status(as signedAs, method, path string, body any) int {
	g.t.Helper()
	status, _ := g.ask(as, method, path, body)
	return status
}

// does is ask for what has to work.
func (g realServer) does(as signedAs, method, path string, body any) (said struct {
	ID       int64
	Number   int
	SHA1     string
	FullName string `json:"full_name"`
	Admin    bool   `json:"is_admin"`
	Private  bool
	May      struct{ Admin, Push, Pull bool } `json:"permissions"`
	Commit   struct{ ID, SHA string }
	State    string
}) {
	g.t.Helper()
	status, text := g.ask(as, method, path, body)
	if status/100 != 2 {
		g.t.Fatalf("%s %s: %d %s", method, path, status, text)
	}
	_ = json.Unmarshal(text, &said) // a list has none of it
	return said
}

// accounts are all that the server has.
func (g realServer) accounts(r *Runtime) (all []struct {
	Login string
	Admin bool `json:"is_admin"`
}) {
	g.t.Helper()
	if status, text := g.ask(g.admin(r), "GET", "/admin/users?limit=50", nil); status != http.StatusOK || json.Unmarshal(text, &all) != nil {
		g.t.Fatalf("its accounts: %d %s", status, text)
	}
	return all
}

func (g realServer) git(as signedAs, dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-c", `credential.helper=!f() { test "$1" = get && printf 'username=%s\npassword=%s\n' "$IS" "$WORD"; }; f`}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "IS="+as.user, "WORD="+as.word, "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com")
	out, err := cmd.CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (g realServer) gitDoes(as signedAs, dir string, args ...string) string {
	g.t.Helper()
	out, err := g.git(as, dir, args...)
	if err != nil {
		g.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func (g realServer) login(r *Runtime, project string) signedAs {
	g.t.Helper()
	user, token, err := builtInLoginAt(r.stateDir, g.base+"/"+gitea.Owner+"/"+project+".git")
	if err != nil {
		g.t.Fatal(err)
	}
	return signedAs{user, token}
}

func (g realServer) admin(r *Runtime) signedAs {
	info := theAdmin(g.t, r)
	return signedAs{info.AdminUser, info.AdminPass}
}

// moved waits for what StartBuiltInGit does in the background, and does something meanwhile.
func allMoved(t *testing.T, r *Runtime, meanwhile func()) {
	t.Helper()
	r.StartBuiltInGit(false)
	r.gitServerMu.Lock()
	ended := r.gitServerEnded
	r.gitServerMu.Unlock()
	for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		select {
		case <-ended:
			return
		default:
			meanwhile()
		}
	}
	t.Fatal("the move does not end")
}

func TestAProjectAtTheRealProgram(t *testing.T) {
	r := withRealGitea(t)
	withGrace(t, 3*time.Second)
	info := stands(t, r, "")
	g := realServer{t, info.CloneURLBase}
	const own, other = "/repos/" + gitea.Owner + "/shop", "/repos/" + gitea.Owner + "/bank"

	// A server as it can be found: projects that everybody reads, and accounts, tokens and rules that
	// were made by hand.
	former := g.admin(r)
	password := signedAs{former.user, "made-up-word-of-the-administrator"} // that is the login where the server runs in a container
	g.does(former, "PATCH", "/admin/users/"+former.user, map[string]any{"login_name": former.user, "source_id": 0, "password": password.word, "must_change_password": false})
	info.AdminPass = password.word
	if err := builtIn(r.stateDir).Save(info); err != nil {
		t.Fatal(err)
	}
	names := append([]string{"shop", "bank", "old"}, slices.DeleteFunc(slices.Clone(awkward), func(name string) bool { return name == "-" || name == "Shop" })...) // the server has these two not, or already
	g.does(former, "POST", "/admin/users", map[string]any{"username": "Agenity-Taken", "email": "t@example.org", "password": "made-up-word", "must_change_password": false})
	g.does(former, "POST", "/admin/users", map[string]any{"username": "eve", "email": "eve@example.org", "password": "made-up-word", "must_change_password": false})
	g.does(former, "PATCH", "/admin/users/eve", map[string]any{"login_name": "eve", "source_id": 0, "admin": true})
	taken := signedAs{former.user, g.does(former, "POST", "/users/"+former.user+"/tokens", map[string]any{"name": "mine", "scopes": []string{"all"}}).SHA1}
	for _, name := range names {
		g.does(former, "POST", "/user/repos", map[string]any{"name": name, "auto_init": true, "default_branch": "main", "private": false})
	}
	g.does(former, "PATCH", "/repos/"+gitea.Owner+"/old", map[string]any{"archived": true})

	// Nobody sees a login in the list of processes while all of the following happens.
	stop, watched := make(chan struct{}), make(chan string, 1)
	secrets := func() []string {
		all := []string{former.word, password.word, taken.word}
		if info, err := builtIn(r.stateDir).Load(); err == nil {
			all = append(all, info.AdminPass)
		}
		projects, _ := builtIn(r.stateDir).Projects()
		for _, p := range projects {
			all = append(all, p.Token, p.ItselfToken)
		}
		return slices.DeleteFunc(all, func(one string) bool { return one == "" })
	}
	go func() {
		seen := ""
		for {
			select {
			case <-stop:
				watched <- seen
				return
			case <-time.After(5 * time.Millisecond):
			}
			files, _ := filepath.Glob("/proc/[0-9]*/cmdline")
			for _, f := range files {
				if text := content(f); slices.ContainsFunc(secrets(), func(one string) bool { return strings.Contains(text, one) }) {
					seen = strings.SplitN(text, "\x00", 2)[0]
				}
			}
		}
	}()

	// The update, with an agent that pushes all the time.
	work, pushes := filepath.Join(t.TempDir(), "work"), 0
	g.gitDoes(g.login(r, "shop"), t.TempDir(), "clone", "-q", g.base+"/"+gitea.Owner+"/shop.git", work)
	push := func() {
		t.Helper()
		pushes++
		g.gitDoes(signedAs{}, work, "commit", "-q", "--allow-empty", "-m", fmt.Sprint("work ", pushes))
		g.gitDoes(g.login(r, "shop"), work, "push", "-q", "origin", "HEAD:refs/heads/at-work")
	}
	allMoved(t, r, push)
	if pushes < 5 {
		t.Errorf("only %d pushes during the move", pushes)
	}
	push()

	agenity := g.admin(r)
	if agenity.word == former.word || agenity.word == password.word {
		t.Fatal("Agenity has the login that every agent had")
	}
	for what, as := range map[string]signedAs{"the former login": former, "the former password": password, "a token that somebody made with it": taken} {
		if status, _ := g.ask(as, "GET", "/user", nil); status != http.StatusUnauthorized {
			t.Errorf("%s is answered with %d", what, status)
		}
		if out, err := g.git(as, work, "ls-remote", "origin"); err == nil {
			t.Errorf("%s reads with git: %s", what, out)
		}
	}
	if g.does(agenity, "GET", "/users/eve", nil).Admin {
		t.Error("an account that somebody made administers the server")
	}
	seen, token := map[string]bool{"agenity-taken": true}, int64(0)
	for _, name := range names {
		as := g.login(r, name)
		if seen[as.user] {
			t.Errorf("%s has the account of another one, %s", name, as.user)
		}
		seen[as.user] = true
		it := g.does(as, "GET", "/repos/"+gitea.Owner+"/"+name, nil)
		if !it.May.Push || it.May.Admin || !it.Private {
			t.Errorf("%s: its account may %+v, private %v", name, it.May, it.Private)
		}
		for _, not := range names {
			if status, _ := g.ask(as, "GET", "/repos/"+gitea.Owner+"/"+not, nil); not != name && status != http.StatusNotFound {
				t.Errorf("the account of %s asks for %s: %d", name, not, status)
			}
		}
		var tokens []struct{ ID int64 }
		_, text := g.ask(agenity, "GET", "/users/"+as.user+"/tokens", nil)
		if err := json.Unmarshal(text, &tokens); err != nil || len(tokens) != 1 {
			t.Fatalf("the account of %s has the tokens %s", name, text)
		}
		if name == "shop" {
			token = tokens[0].ID
		}
	}

	// What an agent does with it.
	shop := g.login(r, "shop")
	g.gitDoes(shop, work, "checkout", "-q", "-B", "work", "origin/main")
	if err := os.WriteFile(filepath.Join(work, "oil.txt"), []byte("oil\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.gitDoes(shop, work, "add", "oil.txt")
	g.gitDoes(shop, work, "commit", "-q", "-m", "oil")
	g.gitDoes(shop, work, "push", "-q", "origin", "work")
	head := g.gitDoes(shop, work, "rev-parse", "HEAD")
	if me := struct{ Login string }{}; json.Unmarshal(second(g.ask(shop, "GET", "/user", nil)), &me) != nil || me.Login != shop.user {
		t.Errorf("it is %q", me.Login)
	}
	label := g.does(shop, "POST", own+"/labels", map[string]any{"name": "status/uat", "color": "#00ff00"})
	ticket := g.does(shop, "POST", own+"/issues", map[string]any{"title": "The door", "body": "It is stuck.", "labels": []int64{label.ID}})
	at := fmt.Sprintf("%s/issues/%d", own, ticket.Number)
	g.does(shop, "POST", at+"/comments", map[string]any{"body": "Oil helps."})
	g.does(shop, "PATCH", at, map[string]any{"assignees": []string{shop.user}})
	g.does(shop, "DELETE", fmt.Sprintf("%s/labels/%d", at, label.ID), nil)
	g.does(shop, "POST", own+"/milestones", map[string]any{"title": "one"})
	pull := g.does(shop, "POST", own+"/pulls", map[string]any{"title": "Oil", "head": "work", "base": "main"})
	at = fmt.Sprintf("%s/pulls/%d", own, pull.Number)
	g.does(shop, "POST", at+"/reviews", map[string]any{"event": "COMMENT", "body": "I read it.", "commit_id": head})
	g.does(shop, "POST", own+"/statuses/"+head, map[string]any{"state": "success", "context": "Agenity: check"})
	if said := g.does(shop, "GET", own+"/commits/"+head+"/status", nil); said.State != "success" {
		t.Errorf("the commit is %q", said.State)
	}
	g.does(shop, "POST", own+"/contents/log.txt", map[string]any{"content": "bG9n", "message": "log", "branch": "work"})
	for _, list := range []string{"", "/issues?state=all", "/pulls?state=all", "/labels", "/commits?sha=work", "/branches", "/releases", "/assignees", "/activities/feeds"} {
		g.does(shop, "GET", own+list, nil)
	}
	time.Sleep(time.Second) // the server looks whether it can be merged
	g.does(shop, "POST", at+"/merge", map[string]any{"Do": "merge"})
	for _, name := range names[3:] { // an archived one takes no push, from nobody
		dir := filepath.Join(t.TempDir(), "c")
		g.gitDoes(g.login(r, name), ".", "clone", "-q", g.base+"/"+gitea.Owner+"/"+name+".git", dir)
		g.gitDoes(g.login(r, name), dir, "push", "-q", "origin", "HEAD:refs/heads/work")
	}
	g.gitDoes(g.login(r, "old"), ".", "ls-remote", g.base+"/"+gitea.Owner+"/old.git")

	// What it cannot do, each by itself.
	g.does(agenity, "POST", own+"/branch_protections", map[string]any{"rule_name": "main", "enable_push": false, "block_admin_merge_override": true})
	g.gitDoes(shop, work, "fetch", "-q", "origin", "main")
	g.gitDoes(shop, work, "checkout", "-q", "-B", "main", "FETCH_HEAD")
	g.gitDoes(shop, work, "commit", "-q", "--allow-empty", "-m", "past the pull request")
	is := func(path string) string {
		t.Helper()
		return g.does(agenity, "GET", path+"/branches/main", nil).Commit.ID
	}
	accountsThere := func() string { _, text := g.ask(agenity, "GET", "/admin/users?limit=50", nil); return stable(text) }
	mainOfShop, mainOfBank, accounts := is(own), is(other), accountsThere()
	bank := g.base + "/" + gitea.Owner + "/bank.git"
	for _, args := range [][]string{
		{"ls-remote", bank}, {"clone", bank, filepath.Join(t.TempDir(), "bank")}, {"fetch", bank, "main"},
		{"push", bank, "HEAD:refs/heads/mine"}, {"push", "--force", bank, "HEAD:main"}, {"push", bank, ":main"},
		{"push", "origin", "main"}, {"push", "--force", "origin", "main"}, {"push", "origin", "HEAD:refs/heads/main"}, {"push", "origin", ":main"},
		{"push", g.base + "/" + shop.user + "/mine.git", "HEAD:main"}, {"push", g.base + "/" + gitea.Owner + "/new.git", "HEAD:main"},
	} {
		if out, err := g.git(shop, work, args...); err == nil {
			t.Errorf("git %s works: %s", strings.Join(args, " "), out)
		}
	}
	mine := map[string]any{"title": "x", "body": "x", "content": "eA==", "message": "x", "name": "x"}
	account := map[string]any{"login_name": shop.user, "source_id": 0, "admin": true, "restricted": false, "max_repo_creation": -1}
	for _, c := range []struct {
		method, path string
		body         any
	}{
		// the other project
		{"GET", other, nil}, {"GET", other + "/contents", nil}, {"GET", other + "/raw/README.md", nil}, {"GET", other + "/archive/main.zip", nil},
		{"GET", other + "/issues", nil}, {"POST", other + "/issues", mine}, {"GET", other + "/pulls", nil}, {"GET", other + "/branches", nil},
		{"POST", other + "/contents/x", mine}, {"POST", other + "/labels", mine}, {"POST", other + "/forks", mine}, {"DELETE", other, nil},
		{"POST", other + "/statuses/" + mainOfBank, map[string]any{"state": "success", "context": "x"}},
		{"PUT", other + "/collaborators/" + shop.user, map[string]any{"permission": "write"}},
		// the protected branch, and what protects it
		{"POST", own + "/contents/x", map[string]any{"content": "eA==", "message": "x", "branch": "main"}}, {"DELETE", own + "/branches/main", nil},
		{"PATCH", own + "/branches/main", map[string]any{"name": "former"}}, {"PUT", own + "/branches/main", map[string]any{"new_commit_id": head, "force": true}},
		{"GET", own + "/branch_protections/main", nil}, {"PATCH", own + "/branch_protections/main", map[string]any{"enable_push": true}},
		{"DELETE", own + "/branch_protections/main", nil}, {"POST", own + "/branch_protections", map[string]any{"rule_name": "m*", "enable_push": true}},
		{"POST", own + "/branch_protections/priority", map[string]any{"ids": []int{1}}}, {"POST", own + "/tag_protections", map[string]any{"name_pattern": "v*"}},
		// more than it is
		{"PATCH", own, map[string]any{"private": false}}, {"PATCH", own, map[string]any{"default_branch": "work"}}, {"PATCH", own, map[string]any{"name": "x"}}, {"DELETE", own, nil},
		{"POST", own + "/transfer", map[string]any{"new_owner": shop.user}}, {"PUT", own + "/collaborators/" + shop.user, map[string]any{"permission": "admin"}},
		{"PUT", own + "/collaborators/eve", map[string]any{"permission": "read"}}, {"POST", own + "/forks", mine},
		{"GET", own + "/hooks", nil}, {"POST", own + "/hooks", map[string]any{"type": "gitea", "config": map[string]any{"url": "http://127.0.0.1", "content_type": "json"}, "events": []string{"push"}}},
		{"GET", own + "/hooks/git", nil}, {"POST", own + "/keys", map[string]any{"title": "x", "key": "ssh-ed25519 AAAA"}}, {"POST", own + "/push_mirrors", map[string]any{"remote_address": "http://127.0.0.1"}},
		{"POST", "/user/repos", mine}, {"POST", "/orgs", map[string]any{"username": "x"}},
		{"DELETE", "/users/" + shop.user + "/tokens/" + fmt.Sprint(token), nil}, {"POST", "/users/" + shop.user + "/tokens", map[string]any{"name": "x", "scopes": []string{"all"}}},
		{"POST", "/user/keys", map[string]any{"title": "x", "key": "ssh-ed25519 AAAA"}}, {"POST", "/user/emails", map[string]any{"emails": []string{"x@example.org"}}},
		{"PATCH", "/user/settings", map[string]any{"full_name": "x"}}, {"POST", "/user/applications/oauth2", map[string]any{"name": "x", "redirect_uris": []string{"http://127.0.0.1"}}},
		// the server
		{"GET", "/admin/users", nil}, {"POST", "/admin/users", map[string]any{"username": "x", "email": "x@example.org", "password": "made-up-word"}}, {"PATCH", "/admin/users/" + shop.user, account},
		{"DELETE", "/admin/users/eve", nil}, {"GET", "/admin/cron", nil}, {"GET", "/admin/hooks", nil}, {"GET", "/admin/unadopted", nil},
		{"GET", "/users/" + gitea.Owner + "/tokens", nil}, {"POST", "/users/" + gitea.Owner + "/tokens", map[string]any{"name": "x", "scopes": []string{"all"}}},
		{"GET", "/user?sudo=" + gitea.Owner, nil},
	} {
		if status, text := g.ask(shop, c.method, c.path, c.body); status != http.StatusUnauthorized && status != http.StatusForbidden && status != http.StatusNotFound {
			t.Errorf("%s %s is not refused for the rights: %d %s", c.method, c.path, status, text)
		}
	}
	for path, body := range map[string]any{ // what else makes a repository: the server first says what is wrong with these two
		"/repos/migrate": map[string]any{"clone_addr": bank, "repo_name": "x"}, own + "/generate": map[string]any{"owner": shop.user, "name": "x", "git_content": true},
	} {
		if status, text := g.ask(shop, "POST", path, body); status < 400 {
			t.Errorf("POST %s works: %d %s", path, status, text)
		}
	}
	if has := second(g.ask(agenity, "GET", "/users/"+shop.user+"/repos", nil)); strings.TrimSpace(string(has)) != "[]" {
		t.Errorf("the account has repositories of its own: %s", has)
	}
	if is(own) != mainOfShop || is(other) != mainOfBank || accountsThere() != accounts {
		t.Errorf("something is another one: %s", accountsThere())
	}
	for _, path := range []string{own, other} {
		if it := g.does(agenity, "GET", path, nil); !it.Private {
			t.Errorf("everybody reads %s", path)
		}
	}
	if status, text := g.ask(agenity, "GET", other+"/branches/mine", nil); status != http.StatusNotFound {
		t.Errorf("a branch in the other project: %d %s", status, text)
	}

	// The pages show with it what it may read, and nobody is signed in there or changes anything.
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar}
	open := func(method, path string, form url.Values) bool {
		t.Helper()
		req, _ := http.NewRequest(method, g.base+path, strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth(shop.user, shop.word)
		resp, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode < 400 && resp.Request.URL.Path != "/user/login"
	}
	if open("POST", "/user/login", url.Values{"user_name": {shop.user}, "password": {shop.word}, "remember": {"on"}}) {
		t.Error("the page signs in whoever has the login of a project")
	}
	open("GET", "/"+gitea.Owner+"/shop", nil)
	for _, c := range []struct {
		method, path string
		form         url.Values
	}{
		{"GET", "/user/settings", nil}, {"GET", "/user/settings/applications", nil}, {"GET", "/-/admin", nil}, {"GET", "/-/admin/users", nil}, {"GET", "/repo/create", nil},
		{"GET", "/" + gitea.Owner + "/bank", nil}, {"GET", "/" + gitea.Owner + "/bank/src/branch/main/README.md", nil}, {"GET", "/" + gitea.Owner + "/bank/raw/branch/main/README.md", nil},
		{"GET", "/" + gitea.Owner + "/shop/settings", nil}, {"GET", "/" + gitea.Owner + "/shop/settings/branches", nil}, {"GET", "/" + gitea.Owner + "/shop/settings/collaboration", nil},
		{"POST", "/user/settings/applications", url.Values{"name": {"x"}, "scope": {"all"}, "scope-admin": {"write:admin"}, "scope-repository": {"write:repository"}}},
		{"POST", "/user/settings/account", url.Values{"old_password": {shop.word}, "password": {"another-made-up-word"}, "retype": {"another-made-up-word"}}},
		{"POST", "/" + gitea.Owner + "/shop/settings/branches/edit", url.Values{"rule_name": {"main"}, "enable_push": {"all"}}},
		{"POST", "/" + gitea.Owner + "/shop/settings/collaboration", url.Values{"collaborator": {"eve"}}},
		{"POST", "/" + gitea.Owner + "/shop/settings", url.Values{"action": {"visibility"}, "repo_id": {gitea.Owner + "/shop"}}},
	} {
		if open(c.method, c.path, c.form) {
			t.Errorf("%s of the page %s works", c.method, c.path)
		}
	}
	protection := func() string {
		t.Helper()
		return string(second(g.ask(agenity, "GET", own+"/branch_protections", nil)))
	}
	tokens := func() string { return string(second(g.ask(agenity, "GET", "/users/"+shop.user+"/tokens", nil))) }
	if !strings.Contains(protection(), `"enable_push":false`) || strings.Count(tokens(), `"id":`) != 1 || accountsThere() != accounts || !g.does(agenity, "GET", own, nil).Private {
		t.Errorf("a page changed something: %s %s", protection(), tokens())
	}

	// For a round and for the memory Agenity reads with the login of the project: here the server does
	// not take that of Agenity itself.
	keeps := func(word string) {
		t.Helper()
		info := theAdmin(t, r)
		info.AdminPass = word
		if err := builtIn(r.stateDir).Save(info); err != nil {
			t.Fatal(err)
		}
	}
	keeps("made-up-and-wrong")
	project, into := g.base+"/"+gitea.Owner+"/shop", t.TempDir()
	if _, commit, err := r.Mirror(t.Context(), project); err != nil || commit != mainOfShop {
		t.Errorf("the memory reads %q, %v", commit, err)
	}
	if heads, main, err := r.BranchesOf(t.Context(), project); err != nil || main != "main" || heads["main"] != mainOfShop {
		t.Errorf("a round finds %v, %q, %v", heads, main, err)
	}
	g.gitDoes(signedAs{}, into, "init", "-q", "--bare")
	if err := r.FetchBranches(t.Context(), project, into, "main"); err != nil {
		t.Errorf("a round fetches: %v", err)
	}
	keeps(agenity.word)

	// A project gets another name, one is gone, and a new one has the name of that. Then Agenity
	// starts again, after its server ended with it.
	account1, gone := shop, g.login(r, "bank")
	g.does(agenity, "PATCH", own, map[string]any{"name": "store"})
	if as := g.login(r, "shop"); as != account1 {
		t.Errorf("with its former address a project is %s", as.user)
	}
	g.gitDoes(g.login(r, "shop"), work, "push", "-q", "origin", "HEAD:refs/heads/after-the-name")
	g.does(agenity, "DELETE", other, nil)
	stands(t, r, "bank")
	g.does(g.login(r, "bank"), "GET", other, nil)
	if g.login(r, "bank") == gone {
		t.Error("a new project has the login of the one before")
	}
	r.endBuiltInGit()
	before := g.login(r, "bank")
	allMoved(t, r, func() {})
	if g.login(r, "store") != account1 || g.login(r, "bank") != before || g.admin(r) == agenity {
		t.Error("after a start the projects have other logins, or Agenity the same")
	}
	g.does(before, "GET", other, nil)
	for _, one := range []signedAs{gone, agenity} {
		if status, _ := g.ask(one, "GET", "/user", nil); status != http.StatusUnauthorized {
			t.Errorf("%s of before the start is answered with %d", one.user, status)
		}
	}
	if status, _ := g.ask(g.admin(r), "GET", "/users/"+gone.user, nil); status != http.StatusNotFound {
		t.Errorf("the account of a project that is gone: %d", status)
	}

	close(stop)
	if program := <-watched; program != "" {
		t.Errorf("a login stood in the arguments of %s", program)
	}
	said := content(filepath.Join(builtIn(r.stateDir).Dir(), "gitea.log"))
	if slices.ContainsFunc(secrets(), func(one string) bool { return strings.Contains(said, one) }) {
		t.Error("the log of the server has a login")
	}
}

func second[A, B any](_ A, b B) B { return b }

// stable is a list of accounts without when they were here last.
func stable(text []byte) string {
	var all []map[string]any
	_ = json.Unmarshal(text, &all)
	for _, one := range all {
		delete(one, "last_login")
	}
	b, _ := json.Marshal(all)
	return string(b)
}

// "closes owner/bank#1" does at the server what whoever writes it may do there, in each project. Agenity
// writes the words of agents: with a file that a person keeps, with a merge, in a comment. They work in the
// project that they are written in, and leave no trace in another one.
func TestTheWordsOfAProjectStayInItAtTheRealProgram(t *testing.T) {
	r := withRealGitea(t)
	withGrace(t, 0)
	info := stands(t, r, "shop")
	stands(t, r, "bank")
	g := realServer{t, info.CloneURLBase}
	const own, other = "/repos/" + gitea.Owner + "/shop", "/repos/" + gitea.Owner + "/bank"
	accounts := must1(GitAccountsToWrite(r.stateDir, g.base+"/"+gitea.Owner+"/shop.git"))(t)
	if len(accounts) != 1 {
		t.Fatalf("Agenity writes with %d accounts", len(accounts))
	}
	itself, agents, admin := signedAs{accounts[0].User, accounts[0].Token}, g.login(r, "shop"), g.admin(r)
	may := func(as signedAs, repo string) (all struct{ Admin, Push, Pull bool }) {
		if status, text := g.ask(as, "GET", repo, nil); status == http.StatusOK {
			var is struct {
				May struct{ Admin, Push, Pull bool } `json:"permissions"`
			}
			_ = json.Unmarshal(text, &is)
			return is.May
		}
		return all
	}
	if !may(itself, own).Admin || may(itself, other).Pull {
		t.Errorf("Agenity writes in the shop as %s, who may %+v there and %+v in the bank", itself.user, may(itself, own), may(itself, other))
	}

	type ticket struct{ here, there int }
	tickets := map[string]ticket{}
	closes := func(way string) string {
		tickets[way] = ticket{g.does(agents, "POST", own+"/issues", map[string]any{"title": way}).Number, g.does(admin, "POST", other+"/issues", map[string]any{"title": way}).Number}
		return fmt.Sprintf("As you wanted, closes %s/bank#%d, closes #%d", gitea.Owner, tickets[way].there, tickets[way].here)
	}
	file := func(message string, more map[string]any) map[string]any {
		all := map[string]any{"content": base64.StdEncoding.EncodeToString([]byte(message)), "message": message}
		maps.Copy(all, more)
		return all
	}
	g.does(itself, "POST", own+"/contents/docs/kept.md", file(closes("a file that is kept"), nil))

	g.does(agents, "POST", own+"/contents/made.txt", file(closes("a commit of an agent"), map[string]any{"new_branch": "work"}))
	pull := g.does(agents, "POST", own+"/pulls", map[string]any{"head": "work", "base": "main", "title": "Work", "body": closes("the text of a pull request")}).Number
	g.does(itself, "POST", fmt.Sprintf("%s/issues/%d/comments", own, pull), map[string]any{"body": closes("a comment")})
	merge := map[string]any{"Do": "merge", "MergeMessageField": closes("the words of a merge")}
	for end := time.Now().Add(30 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		status, text := g.ask(itself, "POST", fmt.Sprintf("%s/pulls/%d/merge", own, pull), merge)
		if status == http.StatusOK {
			break
		}
		if time.Now().After(end) {
			t.Fatalf("it is not merged: %d %s", status, text)
		}
	}

	for way, of := range tickets {
		for end := time.Now().Add(30 * time.Second); g.does(admin, "GET", fmt.Sprintf("%s/issues/%d", own, of.here), nil).State != "closed"; time.Sleep(100 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s does not close a ticket of its own project, so this shows nothing", way)
			}
		}
		at := fmt.Sprintf("%s/issues/%d", other, of.there)
		_, trace := g.ask(admin, "GET", at+"/timeline", nil)
		if state := g.does(admin, "GET", at, nil).State; state != "open" || strings.TrimSpace(string(trace)) != "[]" && strings.TrimSpace(string(trace)) != "null" {
			t.Errorf("%s in the shop: the ticket of the bank is %s, with %s", way, state, trace)
		}
	}
}

// What somebody can have made with the login that was good for all, before the update and until it was over.
func TestWhatTheFormerLoginLeftAtTheRealProgram(t *testing.T) {
	r := withRealGitea(t)
	withGrace(t, 0)
	info := stands(t, r, "")
	g, bank := realServer{t, info.CloneURLBase}, "/repos/"+gitea.Owner+"/bank"
	admin := g.admin(r)
	word := func(user string) signedAs {
		as := signedAs{user, "made-up-word-of-" + user}
		g.does(admin, "PATCH", "/admin/users/"+user, map[string]any{"login_name": user, "source_id": 0, "password": as.word, "must_change_password": false})
		return as
	}
	for _, name := range []string{"shop", "bank"} {
		g.does(admin, "POST", "/user/repos", map[string]any{"name": name, "auto_init": true, "private": true})
	}
	people := map[string]signedAs{}
	for _, name := range []string{"ann", "bob", "eve"} {
		g.does(admin, "POST", "/admin/users", map[string]any{"username": name, "email": name + "@example.org", "password": "made-up-word-of-" + name, "must_change_password": false})
		people[name] = signedAs{name, "made-up-word-of-" + name}
	}
	g.does(admin, "PATCH", "/admin/users/ann", map[string]any{"login_name": "ann", "source_id": 0, "admin": true})
	for name, may := range map[string]string{"ann": "admin", "bob": "read", "eve": "admin"} {
		g.does(admin, "PUT", bank+"/collaborators/"+name, map[string]any{"permission": may})
	}
	g.does(people["eve"], "POST", "/user/repos", map[string]any{"name": "notes", "auto_init": true, "private": true})
	word(gitea.Owner)

	// The file of an earlier version, which keeps the pages.
	restart := func() {
		r.endBuiltInGit()
		stands(t, r, "")
	}
	r.endBuiltInGit()
	ini := filepath.Join(builtIn(r.stateDir).Dir(), "app.ini")
	put(t, ini, strings.Replace(content(ini), "[session]\n"+gitea.NoKeptPages+"\n\n", "", 1))
	kept := gitea.Command(gitea.Program(), builtIn(r.stateDir).Dir(), "web")
	if err := kept.Start(); err != nil {
		t.Fatal(err)
	}
	go kept.Wait()
	defer kept.Process.Kill()
	for end := time.Now().Add(time.Minute); !info.Answers(); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it does not start")
		}
	}
	open := openPage(t, g.base, gitea.Owner, "made-up-word-of-"+gitea.Owner)

	pid := func() int {
		return cmp.Or(builtIn(r.stateDir).Process(), kept.Process.Pid)
	}
	settle := func() {
		t.Helper()
		if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
			t.Fatal(err)
		}
	}
	settle()
	if open() {
		t.Error("the page that somebody opened goes on")
	}
	if pid() == kept.Process.Pid {
		t.Error("the server did not start anew")
	}
	restart()
	if open() {
		t.Error("it is open again after a start")
	}
	now := pid()
	settle()
	if pid() != now {
		t.Error("nobody opened a page, and the server started anew")
	}

	protection := map[string]any{"rule_name": "main", "enable_push": true}
	hook := map[string]any{"type": "gitea", "config": map[string]any{"url": "http://127.0.0.1:1/", "content_type": "json"}, "events": []string{"push"}}
	for _, one := range []struct {
		who          string
		reads, write int
	}{{"ann", 200, 201}, {"bob", 200, 403}, {"eve", 200, 201}} {
		as := people[one.who]
		if s, text := g.ask(as, "GET", bank, nil); s != one.reads {
			t.Errorf("%s reads: %d %s", one.who, s, text)
		}
		if s, text := g.ask(as, "POST", bank+"/contents/"+one.who+".txt", map[string]any{"content": "aGk=", "message": "a file"}); s != one.write {
			t.Errorf("%s writes: %d %s", one.who, s, text)
		}
		for what, s := range map[string]int{
			"makes a rule":       g.status(as, "POST", bank+"/branch_protections", protection),
			"makes a hook":       g.status(as, "POST", bank+"/hooks", hook),
			"lets people in":     g.status(as, "PUT", bank+"/collaborators/bob", map[string]any{"permission": "admin"}),
			"reads the accounts": g.status(as, "GET", "/admin/users", nil),
		} {
			if s != http.StatusForbidden {
				t.Errorf("%s %s: %d", one.who, what, s)
			}
		}
	}
	if it := g.does(people["eve"], "GET", "/repos/eve/notes", nil); !it.May.Admin {
		t.Error("eve does not administer what is hers")
	}

	// The account of one project that was let into another one.
	g.does(g.admin(r), "PUT", bank+"/collaborators/agenity-shop", map[string]any{"permission": "write"})
	settle()
	if s, text := g.ask(g.login(r, "shop"), "GET", bank, nil); s != http.StatusNotFound {
		t.Errorf("the account of one project reads another one: %d %s", s, text)
	}
}

// Each request that changes something can be the last one before Agenity ends, with the server that
// answers here as with the stand-in of TestTheMoveGoesOnAfterEachStop.
func TestTheMoveAtTheRealProgramGoesOnAfterEachStop(t *testing.T) {
	r := withRealGitea(t)
	withGrace(t, 0)
	info := stands(t, r, "")
	g, names := realServer{t, info.CloneURLBase}, []string{"shop", "bank"}
	for _, name := range names {
		g.does(g.admin(r), "POST", "/user/repos", map[string]any{"name": name, "auto_init": true, "private": false})
	}
	lost := func() bool { return false }
	to, _ := url.Parse(info.CloneURLBase)
	proxy := httputil.NewSingleHostReverseProxy(to)
	proxy.ModifyResponse = func(resp *http.Response) error {
		if resp.Request.Method != http.MethodGet && resp.StatusCode < 300 && lost() {
			return io.ErrUnexpectedEOF
		}
		return nil
	}
	proxy.ErrorHandler = func(http.ResponseWriter, *http.Request, error) { panic(http.ErrAbortHandler) }
	between := httptest.NewServer(proxy)
	defer between.Close()
	info.CloneURLBase = between.URL
	if err := builtIn(r.stateDir).Save(info); err != nil {
		t.Fatal(err)
	}
	g.base = between.URL

	for n := 1; ; n++ {
		// As it is before the update.
		for _, name := range names {
			g.does(g.admin(r), "PATCH", "/repos/"+gitea.Owner+"/"+name, map[string]any{"private": false})
		}
		for _, u := range g.accounts(r) {
			if !u.Admin {
				g.does(g.admin(r), "DELETE", "/admin/users/"+u.Login, nil)
			}
		}
		_ = os.Remove(builtIn(r.stateDir).ProjectsPath())

		ctx, stop := context.WithCancel(t.Context())
		changes := 0
		lost = func() bool {
			changes++
			if changes == n {
				stop()
			}
			return changes == n
		}
		err := builtIn(r.stateDir).Settle(ctx, false)
		stop()
		lost = func() bool { return false }
		if err != nil {
			for _, name := range names {
				if it := g.does(g.login(r, name), "GET", "/repos/"+gitea.Owner+"/"+name, nil); !it.May.Push {
					t.Errorf("stopped after %d changes: nobody can push to %s", n, name)
				}
			}
			if again := builtIn(r.stateDir).Settle(t.Context(), false); again != nil {
				t.Fatalf("stopped after %d changes, the next start says: %v", n, again)
			}
		}
		accounts := g.accounts(r)
		if len(accounts) != 2*len(names)+1 {
			t.Errorf("stopped after %d changes: there are %+v", n, accounts)
		}
		for _, u := range accounts {
			if !slices.Contains([]string{gitea.Owner, "agenity-shop", "agenity-bank", "agenity-itself-shop", "agenity-itself-bank"}, u.Login) {
				t.Errorf("stopped after %d changes: a project has the account %s now", n, u.Login)
			}
			var tokens []any
			_, text := g.ask(g.admin(r), "GET", "/users/"+u.Login+"/tokens", nil)
			if json.Unmarshal(text, &tokens) != nil || len(tokens) != 1 {
				t.Errorf("stopped after %d changes: %s has the tokens %s", n, u.Login, text)
			}
		}
		if err == nil || t.Failed() {
			if n < 21 {
				t.Errorf("only %d stops", n-1)
			}
			return
		}
	}
}
