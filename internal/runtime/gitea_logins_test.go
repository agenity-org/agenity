package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/gitserver"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The password that the administrator had in an earlier version, and with it every agent.
const formerPassword = "leakme-former"

// builtInFromBefore is the built-in Git server as an earlier version left it: its projects, which
// everybody with an account can read, and one login for all.
func builtInFromBefore(t *testing.T, r *Runtime, names ...string) *giteatest.Host {
	t.Helper()
	withGrace(t, 0)
	h := giteatest.New(t, gitea.AdminUser, formerPassword)
	for _, name := range names {
		h.Make(gitea.AdminUser+"/"+name, false)
	}
	put(t, filepath.Join(builtIn(r.stateDir).Dir(), "credentials.json"), fmt.Sprintf(`{"clone_url_base":%q,"admin_user":%q,"admin_pass":%q}`, h.URL, gitea.AdminUser, formerPassword))
	return h
}

func withGrace(t *testing.T, d time.Duration) {
	t.Helper()
	was := gitea.Grace
	gitea.Grace = d
	t.Cleanup(func() { gitea.Grace = was })
}

func its(name string) string { return gitea.AdminUser + "/" + name }

func itsLogin(t *testing.T, r *Runtime, h *giteatest.Host, name string) (user, token string) {
	t.Helper()
	user, token, err := builtInLoginAt(r.stateDir, h.URL+"/"+its(name)+".git")
	if err != nil {
		t.Fatal(err)
	}
	return user, token
}

// itselfLogin is the one with which Agenity writes there.
func itselfLogin(t *testing.T, r *Runtime, h *giteatest.Host, name string) (user, token string) {
	t.Helper()
	accounts := must1(GitAccountsToWrite(r.stateDir, h.URL+"/"+its(name)+".git"))(t)
	if len(accounts) != 1 {
		t.Fatalf("Agenity writes in %s with %d accounts", name, len(accounts))
	}
	return accounts[0].User, accounts[0].Token
}

func theAdmin(t *testing.T, r *Runtime) *gitea.Login {
	t.Helper()
	return must1(builtIn(r.stateDir).Load())(t)
}

// settled checks what has to be after each move, however it came about.
func settled(t *testing.T, r *Runtime, h *giteatest.Host, names ...string) {
	t.Helper()
	accounts := h.Accounts()
	ours := slices.Collect(maps.Keys(accounts))
	ours = slices.DeleteFunc(ours, func(name string) bool { return !strings.HasPrefix(name, "agenity-") })
	if len(ours) != 2*len(names) {
		t.Errorf("there are the accounts %q for %q", ours, names)
	}
	for _, name := range names {
		if !h.Private(its(name)) {
			t.Errorf("everybody with an account reads %s", name)
		}
		for own, login := range map[string]func(*testing.T, *Runtime, *giteatest.Host, string) (string, string){"write": itsLogin, "admin": itselfLogin} {
			user, token := login(t, r, h, name)
			for _, other := range names {
				if may, want := h.May(user, token, its(other)), map[bool]string{true: own}[other == name]; may != want {
					t.Errorf("%s of %s may %q in %s, want %q", user, name, may, other, want)
				}
			}
			a := accounts[user]
			if a.Set["restricted"] != true || a.Set["max_repo_creation"] != 0.0 || a.Set["allow_create_organization"] != false || a.Admin {
				t.Errorf("%s may more than its project: %v", user, a.Set)
			}
			if len(a.Tokens) != 1 || !slices.Equal(a.Tokens[0].Scopes, gitea.May) {
				t.Errorf("%s has the tokens %+v", user, a.Tokens)
			}
		}
	}
	admin := theAdmin(t, r)
	if h.May(admin.AdminUser, admin.AdminPass, its(names[0])) != "admin" {
		t.Error("Agenity has no login that works")
	}
	if n := len(accounts[gitea.AdminUser].Tokens); n != 1 {
		t.Errorf("the administrator has %d tokens", n)
	}
	if h.May(gitea.AdminUser, formerPassword, its(names[0])) != "" {
		t.Error("the login that every agent had goes on")
	}
}

// After the update each project has a login that is for nothing else, and the one that every agent
// had is over.
func TestEachProjectGetsALoginOfItsOwn(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	taken := h.Give(gitea.AdminUser, "all") // what an agent made with the login that it had
	h.Join(giteatest.Account{Name: "eve", Email: "eve@example.org", Password: "x", Admin: true, Set: map[string]any{}})
	if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if a, there := h.Accounts()["eve"]; !there || a.Admin {
		t.Errorf("an account that somebody made by hand: there %v, administrator %v", there, a.Admin)
	}
	if h.May(gitea.AdminUser, taken, its("shop")) != "" {
		t.Error("a token of the administrator from before goes on")
	}
	settled(t, r, h, "shop", "blog")
	file := builtIn(r.stateDir).ProjectsPath()
	if mode := must1(os.Stat(file))(t).Mode().Perm(); mode != 0o600 {
		t.Errorf("others can read %s: %v", filepath.Base(file), mode)
	}
	shop, token := itsLogin(t, r, h, "shop")
	itself, word := itselfLogin(t, r, h, "shop")
	if shop != "agenity-shop" || itself != "agenity-itself-shop" {
		t.Errorf("the tickets of its agents are from %q, those of Agenity from %q", shop, itself)
	}

	// The next start of Agenity changes nothing for the agents, and again its own login.
	admin := theAdmin(t, r).AdminPass
	h.Lose(func(int) bool { return false })
	if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if user, now := itsLogin(t, r, h, "shop"); user != shop || now != token {
		t.Error("the project has another login after a start")
	}
	if user, now := itselfLogin(t, r, h, "shop"); user != itself || now != word {
		t.Error("Agenity has another login in the project after a start")
	}
	if now := theAdmin(t, r).AdminPass; now == admin || h.May(gitea.AdminUser, admin, its("shop")) != "" {
		t.Error("the login of the administrator from the last start goes on")
	}
	for _, change := range h.Changes() {
		if strings.Contains(change, "/tokens") && !strings.Contains(change, gitea.AdminUser) {
			t.Errorf("for a login that is right: %s", change)
		}
	}
}

// Agenity can be stopped after each request, also when the server has done it and nobody heard so.
// An agent that asks then can work, Agenity still gets in, and the next start goes on to the end.
func TestTheMoveGoesOnAfterEachStop(t *testing.T) {
	names := []string{"shop", "blog"}
	stops := 0
	for n := 1; ; n++ {
		r, _ := bareRuntime(t)
		h := builtInFromBefore(t, r, names...)
		h.Give(gitea.AdminUser, "all")
		ctx, stop := context.WithCancel(t.Context())
		h.Lose(func(at int) bool {
			if at == n {
				stop()
			}
			return at == n
		})
		err := builtIn(r.stateDir).Settle(ctx, false)
		stop()
		if err == nil {
			if stops = n - 1; stops != len(h.Changes()) {
				t.Errorf("%d stops for the changes %q", stops, h.Changes())
			}
			break
		}
		at := h.Changes()[n-1]
		h.Lose(nil)
		made := slices.DeleteFunc(must1(builtIn(r.stateDir).Projects())(t), func(p gitea.Project) bool { return p.Token == "" })
		if len(made) < len(names) && h.May(gitea.AdminUser, formerPassword, its("shop")) == "" {
			t.Errorf("stopped after %s: a project has no login, and the former one is over", at)
		}
		for _, name := range names {
			user, token := itsLogin(t, r, h, name)
			if h.May(user, token, its(name)) != "write" {
				t.Errorf("stopped after %s: nobody can push to %s", at, name)
			}
			if user != "agenity-"+name {
				t.Errorf("stopped after %s: what the agents of %s wrote is from somebody else than %s", at, name, user)
			}
			if user, token := itselfLogin(t, r, h, name); user != "agenity-itself-"+name || h.May(user, token, its(name)) != "admin" {
				t.Errorf("stopped after %s: Agenity cannot write in %s, as %s", at, name, user)
			}
		}
		if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
			t.Errorf("stopped after %s, the next start says: %v", at, err)
			continue
		}
		settled(t, r, h, names...)
		if t.Failed() {
			t.Fatalf("after a stop behind %s", at)
		}
	}
	if stops < 21 { // for each project nine changes, and three for the administrator
		t.Errorf("only %d stops were tried", stops)
	}
}

// Agents ask for their login and work with it at each moment of the move.
func TestNoAgentWaitsForTheMove(t *testing.T) {
	r, _ := bareRuntime(t)
	names := []string{"shop", "blog", "news"}
	h := builtInFromBefore(t, r, names...)
	withGrace(t, 200*time.Millisecond)
	done := make(chan error)
	go func() { done <- builtIn(r.stateDir).Settle(t.Context(), false) }()
	for asked := 0; ; asked++ {
		select {
		case err := <-done:
			if err != nil || asked == 0 {
				t.Fatalf("%v, after %d questions", err, asked)
			}
			settled(t, r, h, names...)
			return
		default:
		}
		name := names[asked%len(names)]
		if user, token := itsLogin(t, r, h, name); h.May(user, token, its(name)) != "write" {
			t.Fatalf("nobody can push to %s", name)
		}
	}
}

func TestALoginEndsWithItsProject(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	settle := func() {
		t.Helper()
		if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
			t.Fatal(err)
		}
	}
	settle()
	user, token := itsLogin(t, r, h, "shop")
	itself, word := itselfLogin(t, r, h, "shop")

	// With another name it is the same project.
	h.Rename(its("shop"), "store")
	settle()
	if u, w := itsLogin(t, r, h, "store"); u != user || w != token {
		t.Error("a project with another name has another login")
	}
	if u, w := itselfLogin(t, r, h, "store"); u != itself || w != word {
		t.Error("Agenity has another login in a project with another name")
	}

	// It is gone, and another one gets its name before Agenity has started again.
	h.Rename(its("store"), "")
	h.Make(its("store"), true)
	now := must1(builtIn(r.stateDir).MakeLogin(t.Context(), its("store")))(t)
	if now.User == user || now.Token == token || h.May(now.User, now.Token, its("store")) != "write" {
		t.Errorf("the new project has the login of %s", now.User)
	}
	if u, w := itsLogin(t, r, h, "store"); u != now.User || w != now.Token {
		t.Error("its agents get another one")
	}
	if h.May(user, token, its("store")) != "" || h.May(itself, word, its("store")) != "" {
		t.Error("a login of the project that is gone works in the new one")
	}
	settle()
	for _, one := range []string{user, itself} {
		if _, there := h.Accounts()[one]; there {
			t.Errorf("%s of a project that is gone stays", one)
		}
	}
	settled(t, r, h, "store", "blog")

	// The list is lost: nobody knows the tokens, so the accounts are made anew.
	if err := os.Remove(builtIn(r.stateDir).ProjectsPath()); err != nil {
		t.Fatal(err)
	}
	settle()
	settled(t, r, h, "store", "blog")

	_, _, err := builtInLoginAt(r.stateDir, h.URL+"/"+its("nowhere")+".git")
	if no := refusalOf(err); no == nil || !strings.Contains(no.Words, "has no project "+its("nowhere")+" any more") {
		t.Errorf("of a project that is not there it says %v", err)
	}
	h.Lose(func(int) bool { return true })
	h.Make(its("late"), true)
	_, _, err = builtInLoginAt(r.stateDir, h.URL+"/"+its("late")+".git")
	if no := refusalOf(err); no == nil || no.Words != "The built-in Git server gives no login for "+its("late")+" now. "+trouble.Later {
		t.Errorf("when the server breaks off it says %v", err)
	}
}

// One project whose login cannot be made is named, and who works in it hears why. The former login,
// which was good for all projects, ends all the same, and the others have theirs. When it can be made it
// is, and the administrator does not get another login each time that somebody tries.
func TestTheFormerLoginEndsAlsoWhenOneHasNone(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	h.Refuse(func(method, path string) bool { return strings.Contains(path, "/repos/"+its("shop")+"/collaborators/") })
	err := builtIn(r.stateDir).Settle(t.Context(), false)
	if err == nil || !strings.Contains(err.Error(), its("shop")+" has no login of its own yet") || strings.Contains(err.Error(), its("blog")) || strings.Contains(err.Error(), "leakme") {
		t.Errorf("it says %v", err)
	}
	if h.May(gitea.AdminUser, formerPassword, its("blog")) != "" || theAdmin(t, r).AdminPass == formerPassword {
		t.Error("the former login goes on")
	}
	if user, token := itsLogin(t, r, h, "blog"); h.May(user, token, its("blog")) != "write" {
		t.Error("the other project has none")
	}
	_, _, err = builtInLoginAt(r.stateDir, h.URL+"/"+its("shop")+".git")
	if no := refusalOf(err); no == nil || !strings.HasPrefix(no.Words, "The built-in Git server gives no login for "+its("shop")+" now. ") {
		t.Errorf("who works in the one without a login hears %v", err)
	}

	now := theAdmin(t, r).AdminPass
	if err := builtIn(r.stateDir).Settle(t.Context(), true); !errors.As(err, new(gitserver.Lacks)) || theAdmin(t, r).AdminPass != now {
		t.Errorf("tried again it says %v", err)
	}
	h.Refuse(nil)
	if err := builtIn(r.stateDir).Settle(t.Context(), true); err != nil {
		t.Errorf("when the server takes it, it says %v", err)
	}
	settled(t, r, h, "shop", "blog")
}

// The agents of a project do not wait for the login of Agenity itself, also when they are the first who ask.
// Agenity writes with no other one in its place.
func TestAgentsWorkWithoutTheLoginOfAgenity(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	h.Refuse(func(method, path string) bool { return strings.HasSuffix(path, "/collaborators/agenity-itself-shop") })
	if user, token := itsLogin(t, r, h, "shop"); h.May(user, token, its("shop")) != "write" {
		t.Error("the agents have none")
	}
	if err := builtIn(r.stateDir).Settle(t.Context(), false); !errors.As(err, new(gitserver.Lacks)) || !strings.Contains(err.Error(), its("shop")) || strings.Contains(err.Error(), its("blog")) {
		t.Errorf("it says %v", err)
	}
	accounts, err := GitAccountsToWrite(r.stateDir, h.URL+"/"+its("shop"))
	if no := refusalOf(err); no == nil || len(accounts) != 0 || !strings.HasPrefix(no.Words, "The built-in Git server gives no login for "+its("shop")+" now. ") {
		t.Errorf("Agenity writes with %+v, %v", accounts, err)
	}
	h.Refuse(nil)
	itselfLogin(t, r, h, "shop") // made for the first who asks
	settled(t, r, h, "shop", "blog")
}

// Neither does an account that cannot be ended now, or one that goes on administering the server. The error
// names each.
func TestTheFormerLoginEndsAlsoWhenAnAccountStays(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	h.Rename(its("blog"), "")
	h.Join(giteatest.Account{Name: "agenity-lost", Email: "agenity-lost" + gitea.Mail, Password: "x", Set: map[string]any{}})
	h.Refuse(func(method, path string) bool {
		return method == http.MethodDelete && strings.HasPrefix(path, "/admin/users/")
	})
	was := theAdmin(t, r).AdminPass
	err := builtIn(r.stateDir).Settle(t.Context(), false)
	if err == nil || !strings.Contains(err.Error(), "the account agenity-blog: ") || !strings.Contains(err.Error(), "the account agenity-itself-blog: ") || !strings.Contains(err.Error(), "the account agenity-lost: ") {
		t.Errorf("it says %v", err)
	}
	if h.May(gitea.AdminUser, was, its("shop")) != "" || theAdmin(t, r).AdminPass == was {
		t.Error("the login from before goes on")
	}

	for _, name := range []string{"ann", "eve"} {
		h.Join(giteatest.Account{Name: name, Email: name + "@example.org", Password: "x", Admin: true, Set: map[string]any{}})
	}
	h.Refuse(func(method, path string) bool { return method == http.MethodPatch && path == "/admin/users/ann" })
	if err := builtIn(r.stateDir).Settle(t.Context(), false); err == nil || !strings.Contains(err.Error(), "the account ann still administers") {
		t.Errorf("it says %v", err)
	}
	if h.Accounts()["eve"].Admin {
		t.Error("because of ann, eve administers the server too")
	}
	h.Refuse(nil)
	if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil || h.Accounts()["ann"].Admin {
		t.Errorf("when the server takes it, it says %v", err)
	}
	settled(t, r, h, "shop")
}

// Whoever has an account of their own goes on reading and writing where they were let in, and changes no
// rule of a project. The account of one project has nothing to do in another one.
func TestOnlyAgenityAdministersAProject(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	for _, name := range []string{"ann", "bob", "eve", "kim"} {
		h.Join(giteatest.Account{Name: name, Email: name + "@example.org", Password: "x", Admin: name == "ann" || name == "kim", Set: map[string]any{}})
	}
	h.Let("ann", its("shop"), "admin") // she administers the server too
	h.Let("kim", its("shop"), "read")  // and so does he: that hides what he was let into
	h.Let("bob", its("shop"), "read")
	h.Let("eve", its("blog"), "admin")
	h.Make("eve/notes", false)
	if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	for _, one := range [][3]string{
		{"kim", its("shop"), "read"}, {"kim", its("blog"), ""},
		{"ann", its("shop"), "write"}, {"bob", its("shop"), "read"}, {"eve", its("blog"), "write"},
		{"ann", its("blog"), ""}, {"bob", its("blog"), ""}, {"eve", its("shop"), ""}, {"eve", "eve/notes", "admin"},
	} {
		if may := h.May(one[0], "x", one[1]); may != one[2] {
			t.Errorf("%s may %q in %s, want %q", one[0], may, one[1], one[2])
		}
	}
	h.Let("agenity-blog", its("shop"), "write")
	h.Let("agenity-itself-blog", its("shop"), "admin")
	if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	for _, login := range []func(*testing.T, *Runtime, *giteatest.Host, string) (string, string){itsLogin, itselfLogin} {
		if user, token := login(t, r, h, "blog"); h.May(user, token, its("shop")) != "" || h.May(user, token, its("blog")) == "" {
			t.Errorf("%s of one project works in another one, or not in its own", user)
		}
	}
}

// openPage opens the pages of a server in a browser, and says whether they are still those of an administrator.
func openPage(t *testing.T, base, user, word string) (open func() bool) {
	t.Helper()
	browser := &http.Client{Jar: must1(cookiejar.New(nil))(t)}
	open = func() bool {
		resp, err := browser.Get(base + "/-/admin")
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode == http.StatusOK && resp.Request.URL.Path == "/-/admin"
	}
	resp, err := browser.PostForm(base+"/user/login", url.Values{"user_name": {user}, "password": {word}, "remember": {"on"}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if !open() {
		t.Fatalf("nobody can sign in as %s: %d", user, resp.StatusCode)
	}
	return open
}

// A page that somebody opened with the former login ends with it. When nobody opened one, no server starts
// anew for that, and the agents wait for nothing.
func TestAnOpenPageEndsWithTheFormerLogin(t *testing.T) {
	starts := func(dir string) (n int) {
		for call := range strings.Lines(content(filepath.Join(dir, "calls"))) {
			if call == "web\n" {
				n++
			}
		}
		return n
	}
	check := func(t *testing.T, r *Runtime, base, user, word string, anew func() int) {
		t.Helper()
		withGrace(t, 0)
		was := anew()
		settle := func() {
			t.Helper()
			if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
				t.Fatal(err)
			}
		}
		open := openPage(t, base, user, word)
		settle()
		if open() {
			t.Error("the page goes on")
		}
		if n := anew() - was; n != 1 {
			t.Errorf("the server started anew %d times", n)
		}
		settle()
		if n := anew() - was; n != 1 {
			t.Errorf("the next time it started anew again: %d", n)
		}
	}
	t.Run("nobody opened one", func(t *testing.T) {
		r := withStandInGitea(t)
		withGrace(t, 0)
		stands(t, r, "shop")
		if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil || starts(builtIn(r.stateDir).Dir()) != 1 {
			t.Errorf("the server started %d times: %v", starts(builtIn(r.stateDir).Dir()), err)
		}
	})
	t.Run("the program", func(t *testing.T) {
		r := withStandInGitea(t)
		info := stands(t, r, "shop")
		check(t, r, info.CloneURLBase, gitea.Owner, standInToken, func() int { return starts(builtIn(r.stateDir).Dir()) })
	})
	t.Run("a program that was left", func(t *testing.T) {
		r := withStandInGitea(t)
		dir := builtIn(r.stateDir).Dir()
		info := stands(t, r, "shop")
		r.endBuiltInGit()
		left := gitea.Command(gitea.Program(), dir, "web")
		if err := left.Start(); err != nil {
			t.Fatal(err)
		}
		ended := make(chan error, 1)
		go func() { ended <- left.Wait() }()
		defer left.Process.Kill()
		for end := time.Now().Add(20 * time.Second); !info.Answers(); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("it does not start")
			}
		}
		check(t, r, info.CloneURLBase, gitea.Owner, standInToken, func() int { return starts(dir) })
		select {
		case <-ended:
		case <-time.After(5 * time.Second):
			t.Error("the one that was left goes on")
		}
	})
	t.Run("the container", func(t *testing.T) {
		r, podman, _ := withOldGitea(t)
		info := stands(t, r, "shop")
		check(t, r, info.CloneURLBase, gitea.AdminUser, "markerStored", func() int {
			return strings.Count(content(filepath.Join(podman, "calls")), " restart ")
		})
	})
}

// A server that does not name its projects, or ends in the middle, is no project without a login: nothing is over then.
func TestTheFormerLoginGoesOnWhenTheServerDoesNotAnswer(t *testing.T) {
	for name, refused := range map[string]func(method, path string) bool{
		"it does not name its projects": func(_, path string) bool { return strings.HasPrefix(path, "/repos/search") },
		"it does not name its accounts": func(method, path string) bool { return method == http.MethodGet && path == "/admin/users" },
		"it changes nothing":            func(method, _ string) bool { return method != http.MethodGet },
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := bareRuntime(t)
			h := builtInFromBefore(t, r, "shop", "blog")
			h.Refuse(refused)
			if err := builtIn(r.stateDir).Settle(t.Context(), false); err == nil {
				t.Error("it says that all is well")
			}
			if h.May(gitea.AdminUser, formerPassword, its("shop")) != "admin" || theAdmin(t, r).AdminPass != formerPassword {
				t.Error("the former login is over")
			}
		})
	}
}

// awkward are names that a repository can have and an account cannot, or that somebody has already.
var awkward = []string{"Shop", "itself-shop", "shop.net", "shop-net", "a--b", "_x_", "-", "agenity", strings.Repeat("long-", 19) + "name", strings.Repeat("long-", 19) + "nome", "taken"}

func TestTheNamesOfTheAccounts(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, awkward...)
	h.Join(giteatest.Account{Name: "Agenity-Taken", Password: "x", Set: map[string]any{}})
	if err := builtIn(r.stateDir).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{"agenity-taken": true}
	for _, name := range awkward {
		user, token := itsLogin(t, r, h, name)
		if seen[user] || h.May(user, token, its(name)) != "write" {
			t.Errorf("%s has the account %s", name, user)
		}
		seen[user] = true
		itself, token := itselfLogin(t, r, h, name)
		if seen[itself] || h.May(itself, token, its(name)) != "admin" {
			t.Errorf("Agenity has the account %s in %s", itself, name)
		}
		seen[itself] = true
	}
	if user, _ := itsLogin(t, r, h, "shop.net"); user == "agenity-shop-net" { // the project shop-net would be meant
		t.Errorf("shop.net has the account %s", user)
	}
}

// The version before finds its login where it was, as it was, and works with it. What it wrote
// into the clones and what its agents had is over when this version comes back.
func TestTheWayBackToTheVersionBefore(t *testing.T) {
	r, state := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop")
	address := h.URL + "/" + its("shop") + ".git"
	of := `!f() { test "$1" = get && test -n "$AGENITY_GIT_BUILTIN" && printf 'username=%s\npassword=%s\n' "${AGENITY_GIT_BUILTIN%%:*}" "${AGENITY_GIT_BUILTIN#*:}"; }; f`
	before := fmt.Sprintf("[remote \"origin\"]\n\turl = %s\n[credential %q]\n\thelper =\n\thelper = %q\n", address, h.URL, of)
	dir := oldClone(t, state, "embedded-shop", before)
	config := filepath.Join(dir, ".git", "config")
	asks := func() {
		t.Helper()
		if err := CleanState(state); err != nil {
			t.Fatal(err)
		}
		text := got(t, config)
		if last := text[strings.LastIndex(text, "[credential "):]; !strings.Contains(last, "AGENITY_GIT_ASK_BUILTIN") || strings.Contains(last, "test -n") {
			t.Errorf("git does not ask Agenity: %s", text)
		}
	}
	asks()
	if err := builtIn(state).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}

	var old struct {
		CloneURLBase string `json:"clone_url_base"`
		AdminUser    string `json:"admin_user"`
		AdminPass    string `json:"admin_pass"`
	}
	if err := json.Unmarshal([]byte(got(t, filepath.Join(builtIn(state).Dir(), "credentials.json"))), &old); err != nil {
		t.Fatal(err)
	}
	if old.CloneURLBase != h.URL || h.May(old.AdminUser, old.AdminPass, its("shop")) != "admin" {
		t.Errorf("it finds %q at %s", old.AdminUser, old.CloneURLBase)
	}
	put(t, config, got(t, config)+before[strings.Index(before, "[credential"):]) // as it writes it again
	asks()
	if err := builtIn(state).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	if h.May(old.AdminUser, old.AdminPass, its("shop")) != "" {
		t.Error("the login that its agents had goes on")
	}
}

// An agent gets the login of the repository that a person opened, whatever it writes into the
// settings of its clone, and no other word of the administrator's.
func TestWhoGetsTheLoginOfAProjectAtTheBuiltInServer(t *testing.T) {
	r, state := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	remote := func(name string) string {
		return "[remote \"origin\"]\n\turl = " + h.URL + "/" + its(name) + ".git\n"
	}
	ada, shop := inAProject(t, r, "ada", "embedded-shop", remote("shop")) // from before 0.18.0, nobody noted its address
	bob, blog := inAProject(t, r, "bob", "embedded-blog", remote("blog"))
	eve, elsewhere := inAProject(t, r, "eve", "far", "[remote \"origin\"]\n\turl = https://git.example.org/o/r.git\n")
	r.useProject(blog, h.URL+"/"+its("blog")+".git")
	gets := func(who Caller, want string) {
		t.Helper()
		user, token, err := r.GitLoginFor(who, h.URL)
		switch {
		case want == "" && (err == nil || user+token != ""):
			t.Errorf("%s gets the login of %q", who.Name, user)
		case want != "" && (err != nil || h.May(user, token, its(want)) != "write"):
			t.Errorf("%s gets the login of %q, %v", who.Name, user, err)
		}
	}
	gets(ada, "shop")
	gets(bob, "blog")
	gets(eve, "")

	// They write the address of the other project there, in each way.
	put(t, filepath.Join(shop, ".git", "config"), strings.Replace(got(t, filepath.Join(shop, ".git", "config")), its("shop"), its("blog"), 1))
	put(t, filepath.Join(blog, ".git", "config"), strings.Replace(got(t, filepath.Join(blog, ".git", "config")), its("blog"), its("shop"), 1))
	put(t, filepath.Join(elsewhere, ".git", "config"), got(t, filepath.Join(elsewhere, ".git", "config"))+strings.Replace(remote("shop"), "origin", "x", 1))
	for _, dir := range []string{shop, blog, elsewhere} {
		r.prepareWorkspace(dir)
	}
	gets(ada, "shop") // Agenity noted at her start what it is of
	gets(bob, "blog") // a person opened it with that address
	gets(eve, "")

	// The daemon does not do it for them either: tickets, and an agent on another computer.
	for dir, address := range map[string]string{shop: its("blog"), blog: its("shop")} {
		if its, err := r.itsRepository(dir, h.URL+"/"+address); its || err != nil {
			t.Errorf("in %s an agent can name %s as its own, %v", filepath.Base(dir), address, err)
		}
	}
	for who, not := range map[Caller]string{ada: its("blog"), bob: its("shop")} {
		if repo := r.TicketRepo(Standing{id: who.ID}); strings.Contains(repo, not) {
			t.Errorf("%s writes tickets in %s", who.Name, not)
		}
	}

	// What the daemon asks there, for whom ever, it asks with the login of the project. Only what it
	// writes itself goes with its own, which is for this project too, and that to no other server.
	accounts := must1(GitAccounts(state, h.URL+"/"+its("shop")))(t)
	if len(accounts) != 1 || h.May(accounts[0].User, accounts[0].Token, its("shop")) != "write" {
		t.Errorf("it asks as %+v", accounts)
	}
	accounts = must1(GitAccountsToWrite(state, h.URL+"/"+its("shop")))(t)
	if len(accounts) != 1 || h.May(accounts[0].User, accounts[0].Token, its("shop")) != "admin" || h.May(accounts[0].User, accounts[0].Token, its("blog")) != "" {
		t.Errorf("it writes as %+v", accounts)
	}
	for _, address := range []string{"https://git.example.org/o/r", "", "/home/ada/" + its("shop")} {
		for what, of := range map[string]func(string, string) ([]*GitProvider, error){"asks": GitAccounts, "writes": GitAccountsToWrite} {
			if accounts := must1(of(state, address))(t); len(accounts) != 0 {
				t.Errorf("it %s at %q as %+v", what, address, accounts)
			}
		}
	}
}

// A repository at the built-in server is an agent's own only in the clone that Agenity made of it. Any
// other address there is none for it, whoever wrote it: no tickets, no memory, no login, and no agent on
// another computer that works on it.
// An agent has the login of the folder that it works in. So it is started in none of another project.
func TestNoAgentIsStartedInTheCloneOfAnotherProject(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	shop, blog := h.URL+"/"+its("shop"), h.URL+"/"+its("blog")
	remote := func(address string) string { return "[remote \"origin\"]\n\turl = " + address + "\n" }
	ada, hers := inAProject(t, r, "ada", "embedded-shop", remote(shop))
	r.useProject(hers, shop+".git")
	_, blogs := inAProject(t, r, "bob", "embedded-blog", remote(blog))
	r.useProject(blogs, blog+".git")
	eve, elsewhere := inAProject(t, r, "eve", "elsewhere", remote("https://git.example.org/o/r"))
	r.useProject(elsewhere, "https://git.example.org/o/r")
	second := filepath.Join(filepath.Dir(hers), "second")
	put(t, filepath.Join(second, ".git", "config"), remote(shop))
	r.useProject(second, shop)
	n := 0
	start := func(by Caller, dir string) error {
		n++
		name := fmt.Sprintf("kid-%d", n)
		_, _, err := r.SpawnFor(by, SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Role: RoleWorker, Cwd: dir, AgentArgs: []string{"-c", "sleep 60"}})
		if err == nil {
			t.Cleanup(func() { _ = r.Stop(name) })
		}
		return err
	}
	for _, by := range []Caller{ada, eve} {
		for _, dir := range []string{blogs, filepath.Join(blogs, ".git"), filepath.Join(hers, "..", "embedded-blog")} {
			if err := start(by, dir); err == nil || !strings.Contains(err.Error(), "another project works there") {
				t.Errorf("%s starts one in %s: %v", by.Name, dir, err)
			}
		}
	}
	if err := start(eve, hers); err == nil {
		t.Error("whoever works in a project of another server starts one in this one")
	}
	put(t, filepath.Join(hers, ".git", "config"), remote(blog)) // it says that it is the other one
	if err := start(ada, blogs); err == nil {
		t.Error("what an agent writes into its own clone opens another one")
	}
	for _, dir := range []string{"", hers, second, elsewhere} {
		if err := start(ada, dir); err != nil {
			t.Errorf("in %q: %v", dir, err)
		}
	}
	r.mu.Lock() // as a person makes one
	r.desired[eve.ID].spec.Role, must1(r.agentLocked("eve"))(t).Role = RoleShepherd, RoleShepherd
	r.mu.Unlock()
	if err := start(eve, blogs); err != nil {
		t.Errorf("a shepherd is for all projects: %v", err)
	}
}

func TestAnAddressAtTheBuiltInServerIsNotYetARepository(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "blog")
	h.Make("eve/old", true)
	shop, blog := h.URL+"/"+its("shop"), h.URL+"/"+its("blog")
	remote := func(address string) string { return "[remote \"origin\"]\n\turl = " + address + "\n" }
	has := func(who Caller, repo string) {
		t.Helper()
		if got := r.TicketRepo(Standing{id: who.ID}); got != repo {
			t.Errorf("%s has the tickets and the memory of %q, want %q", who.Name, got, repo)
		}
		if got, _, _, _ := r.farRepositoryFor(who.Name); strings.TrimSuffix(got, ".git") != repo {
			t.Errorf("what %s starts elsewhere works on %q, want %q", who.Name, got, repo)
		}
	}
	names := func(who Caller, dir, address string) {
		t.Helper()
		put(t, filepath.Join(dir, ".git", "config"), remote(address))
		r.repoURLCacheMu.Lock() // it is read anew, as after a restart
		clear(r.repoURLCache)
		r.repoURLCacheMu.Unlock()
		r.mu.Lock()
		defer r.mu.Unlock()
		must1(r.agentLocked(who.Name))(t).RepoURL = ""
	}
	noted := func(who Caller, address string) { // as an earlier version did
		r.mu.Lock()
		r.desired[who.ID].repo = &address
		r.mu.Unlock()
	}

	ada, clone := inAProject(t, r, "ada", "embedded-shop", remote(shop))
	r.useProject(clone, shop+".git")
	has(ada, shop)
	for _, address := range []string{
		blog, blog + ".git", h.URL + "//" + its("blog"), h.URL + "/" + gitea.AdminUser + "/shop/../blog", h.URL + "/" + gitea.AdminUser + "/%62log",
		h.URL + "/" + gitea.AdminUser + "/blog/x", h.URL + "/?/" + its("blog"), h.URL + "/", h.URL,
	} {
		names(ada, clone, address)
		if got := r.TicketRepo(Standing{id: ada.ID}); got != shop {
			t.Errorf("with %s in its clone it has the tickets of %q", address, got)
		}
		if got, _, none, err := r.farRepositoryFor("ada"); got != "" || !none || err != nil {
			t.Errorf("with %s in its clone it starts one elsewhere that works on %q", address, got)
		}
	}
	noted(ada, blog)
	if got := r.TicketRepo(Standing{id: ada.ID}); got != "" {
		t.Errorf("a note of an earlier version gives it %q", got)
	}
	names(ada, clone, shop)
	has(ada, shop)

	// The name of the folder alone, and another owner.
	old, dir := inAProject(t, r, "old", "embedded-old", remote(h.URL+"/eve/old"))
	has(old, "")
	if user, _, err := r.GitLoginFor(old, h.URL); err == nil {
		t.Errorf("it gets the login of %q", user)
	}
	names(old, dir, "https://git.example.org/o/r")
	noted(old, "https://git.example.org/o/r")
	has(old, "https://git.example.org/o/r")

	// A folder that Agenity did not clone.
	own := t.TempDir()
	put(t, filepath.Join(own, ".git", "config"), remote(blog))
	info, _, err := r.Spawn(SpawnSpec{Name: "bob", AgentSlug: "sovereign-shell", Cwd: own, AgentArgs: []string{"-c", "sleep 60"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("bob") })
	bob := Caller{Name: "bob", ID: info.AgentID}
	has(bob, "")
	noted(bob, blog)
	has(bob, "")
	names(bob, own, "https://git.example.org/o/r")
	noted(bob, "https://git.example.org/o/r")
	has(bob, "https://git.example.org/o/r")
}

// What the daemon hands to an agent, writes into its clone and says about it has no login in it.
func TestNoLoginLiesWithAnAgent(t *testing.T) {
	r, state := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop")
	was := os.Stderr
	said := must1(os.Create(filepath.Join(t.TempDir(), "said")))(t)
	os.Stderr = said
	defer func() { os.Stderr = was }()
	address := h.URL + "/" + its("shop") + ".git"
	dir := oldClone(t, state, "embedded-shop", "[remote \"origin\"]\n\turl = "+strings.Replace(address, "://", "://"+gitea.AdminUser+":"+formerPassword+"@", 1)+"\n")
	r.prepareWorkspace(dir)
	if err := builtIn(state).Settle(t.Context(), false); err != nil {
		t.Fatal(err)
	}
	env := r.prepareWorkspace(dir)
	os.Stderr = was
	if len(env) != 1 || env[0] != "AGENITY_GIT_ASK_BUILTIN="+r.agentsProgram() {
		t.Errorf("its environment has %q", env)
	}
	_, token := itsLogin(t, r, h, "shop")
	secrets := []string{formerPassword, theAdmin(t, r).AdminPass, token}
	look := func(where, text string) {
		t.Helper()
		for i, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Errorf("login %d stands in %s", i, where)
			}
		}
	}
	look("the environment", strings.Join(env, "\n"))
	look("the log", content(said.Name()))
	for _, folder := range []string{dir, filepath.Join(state, "agents"), filepath.Join(state, "sessions")} {
		_ = filepath.WalkDir(folder, func(path string, d os.DirEntry, err error) error {
			if err == nil && d.Type().IsRegular() {
				look(path, content(path))
			}
			return nil
		})
	}
	for _, path := range []string{"clone-servers.json", "projects.json", "git-providers.json"} {
		look(path, content(filepath.Join(state, path)))
	}
}

// The settings of the program: an account that may make no repository makes no fork either, and no page
// outlives the server.
func TestTheSettingsOfAnEarlierVersion(t *testing.T) {
	r := withStandInGitea(t)
	dir := filepath.Join(r.stateDir, "built-in-git")
	whole := fmt.Sprintf(gitea.Settings, dir, 23999)
	before := whole + "\n[oauth2]\nJWT_SECRET = made-up\n"
	for _, setting := range []string{gitea.NoFreeForks + "\n", "[session]\n" + gitea.NoKeptPages + "\n\n"} {
		if n := strings.Count(whole, setting); n != 1 {
			t.Fatalf("a new file has %q %d times", setting, n)
		}
		before = strings.Replace(before, setting, "", 1)
	}
	for what, ini := range map[string]string{
		"without it":                         before,
		"with another value":                 strings.Replace(before, "[repository]\n", "[repository]\nALLOW_FORK_WITHOUT_MAXIMUM_LIMIT=true\n", 1) + "[session]\nPROVIDER=file=true\n[cache]\nPROVIDER = other\n",
		"without its part":                   "[server]\nHTTP_PORT = 23999\n",
		"with the same name in another part": "[server]\nHTTP_PORT = 23999\n[session]\nCOOKIE_NAME = made-up\n[cache]\nPROVIDER = other\n",
	} {
		put(t, filepath.Join(dir, "app.ini"), ini)
		for range 2 {
			if address, err := gitea.Address(dir); err != nil || address != "http://127.0.0.1:23999" {
				t.Fatalf("%s: %s, %v", what, address, err)
			}
		}
		now := got(t, filepath.Join(dir, "app.ini"))
		for part, setting := range map[string]string{"repository": gitea.NoFreeForks, "session": gitea.NoKeptPages} {
			_, its, _ := strings.Cut(now, "["+part+"]\n")
			its, _, _ = strings.Cut(its, "\n[")
			if strings.Count(now, setting) != 1 || !strings.Contains(its, setting) {
				t.Errorf("%s, %s: %s", what, setting, now)
			}
		}
		if strings.Contains(now, "=true") || strings.Contains(ini, "[cache]") && !strings.Contains(now, "[cache]\nPROVIDER = other") || strings.Contains(ini, "JWT") != strings.Contains(now, "JWT_SECRET = made-up") {
			t.Errorf("%s: %s", what, now)
		}
		if len(bytes.Split([]byte(now), []byte("\n"))) < len(strings.Split(ini, "\n")) {
			t.Errorf("%s: lines are gone: %s", what, now)
		}
	}
}

// What goes on in the background ends with Agenity, and starts nothing after it.
func TestTheMoveEndsWithAgenity(t *testing.T) {
	r := withStandInGitea(t)
	withGrace(t, time.Minute)
	dir := filepath.Join(r.stateDir, "built-in-git")
	put(t, filepath.Join(dir, "app.ini"), fmt.Sprintf(gitea.Settings, dir, portForLater()))
	stands(t, r, "")
	r.StartBuiltInGit(false)
	r.StartBuiltInGit(false) // one at a time
	began := time.Now()
	r.endBuiltInGit()
	if d := time.Since(began); d > 15*time.Second {
		t.Errorf("Agenity waits %s for it", d)
	}
	info := theAdmin(t, r)
	time.Sleep(300 * time.Millisecond)
	if info.Answers() {
		t.Error("the server came up again after the end")
	}
	if resp, err := http.Get(info.CloneURLBase); err == nil {
		resp.Body.Close()
		t.Error("something answers there")
	}
}
