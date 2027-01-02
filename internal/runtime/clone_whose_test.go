package runtime

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	gitea "github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

func origin(address string) string { return "[remote \"origin\"]\n\turl = " + address + "\n" }

// mayPush says to which of these projects an agent has the login, and why it has none.
func mayPush(t *testing.T, r *Runtime, h *giteatest.Host, who Caller, names ...string) (to []string, why string) {
	t.Helper()
	user, token, err := r.GitLoginFor(who, h.URL)
	if err != nil {
		return nil, err.Error()
	}
	for _, name := range names {
		if h.May(user, token, its(name)) == "write" {
			to = append(to, name)
		}
	}
	return to, ""
}

// forgets is a restart as far as it matters here: what was looked up in vain is looked up again.
func forgets(r *Runtime) {
	r.unfound.Clear()
	r.claimed.Clear()
}

// Two projects whose names make one name for a folder. The one that is there keeps its folder and its
// login, whoever opened it first, and the other one never gets into it.
func TestAFolderIsOfOneProject(t *testing.T) {
	for _, c := range []struct {
		name  string
		noted string // the project that the list has for the folder, "" for none
		first string // the project that has the folder in the end, "" when nobody knows
	}{
		{name: "since 0.18.0 the list has it", noted: "my-app", first: "my-app"},
		{name: "nobody noted it"},
		{name: "a version before opened the other one in it", noted: "my.app"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, state := bareRuntime(t)
			h := builtInFromBefore(t, r, "my-app", "my.app")
			address := func(name string) string { return h.URL + "/" + its(name) + ".git" }
			dir := WorkspaceDir(state, "embedded-my-app")
			ada, _ := inAProject(t, r, "ada", "embedded-my-app", origin(address("my-app")))
			if c.noted != "" {
				r.useProject(dir, address(c.noted))
			}
			forgets(r)
			keeps := func(when string) {
				t.Helper()
				to, why := mayPush(t, r, h, ada, "my-app", "my.app")
				if strings.Join(to, " ") != c.first {
					t.Errorf("%s the agent in the folder pushes to %q, want %q", when, to, c.first)
				}
				if c.first == "" && !strings.Contains(why, "opens the project once more") {
					t.Errorf("%s it hears %q", when, why)
				}
			}
			keeps("before")
			folders := map[string]string{}
			for _, name := range []string{"my.app", "my-app"} {
				own := must1(r.RepositoryDir(dir, address(name)))(t)
				if (own == dir) != (name == c.first) {
					t.Errorf("%s is opened in %s", name, filepath.Base(own))
				}
				folders[own] = name
				if own != dir {
					put(t, filepath.Join(own, ".git", "config"), origin(address(name))) // as the clone makes it
				}
				if err := r.CloneRepository("", own, address(name), "", "", true); err != nil {
					t.Fatal(err)
				}
				if again := must1(r.RepositoryDir(dir, address(name)))(t); again != own {
					t.Errorf("opened again %s is in %s", name, filepath.Base(again))
				}
				if name != c.first { // whoever comes here without RepositoryDir
					if err := r.CloneRepository("", dir, address(name), "", "", true); err == nil {
						t.Errorf("%s is opened in the folder of another project", name)
					}
				}
				keeps("when a person has opened " + name)
			}
			if len(folders) != 2 {
				t.Errorf("the folders are %v", folders)
			}
			n := 0
			for own, name := range folders {
				if own == dir {
					continue
				}
				n++
				bob, _ := inAProject(t, r, fmt.Sprint("bob-", n), filepath.Base(own), origin(address(name)))
				if to, why := mayPush(t, r, h, bob, "my-app", "my.app"); len(to) != 1 || to[0] != name {
					t.Errorf("in its own folder %s pushes to %q, %s", name, to, why)
				}
			}
		})
	}
}

// Neither exists yet, and both are opened at one moment: whoever asks first gets the folder.
func TestTwoProjectsAreOpenedAtOneMoment(t *testing.T) {
	r, state := bareRuntime(t)
	h := builtInFromBefore(t, r, "my-app", "my.app")
	dir := WorkspaceDir(state, "embedded-my-app")
	one, two := h.URL+"/"+its("my-app")+".git", h.URL+"/"+its("my.app")+".git"
	for range 2 {
		if first, second := must1(r.RepositoryDir(dir, one))(t), must1(r.RepositoryDir(dir, two))(t); first != dir || second == dir {
			t.Errorf("their folders are %s and %s", filepath.Base(first), filepath.Base(second))
		}
	}
	// The folder of a second account is called as another repository could be.
	app, ofAda := "https://git.example.org/o/app", "https://git.example.org/o/app-ada"
	r.useProject(WorkspaceDir(state, ofAda), ofAda)
	if own := must1(r.RepositoryDir(WorkspaceDir(state, app)+"-ada", app))(t); own == WorkspaceDir(state, ofAda) {
		t.Errorf("the clone of app for ada is the one of app-ada")
	}
}

// Until 0.18.0 nobody noted of which repository a clone is. Agenity finds it with what it knows itself,
// and what an agent writes into its clone gives it nothing, not at once and not later.
func TestAnOldCloneIsOfTheProjectThatItsFolderNames(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "Blog", "shop-net", "shop.net", "news", "site")
	h.Make("eve/shop", true)
	names := []string{"shop", "blog", "shop-net", "shop.net", "news", "site"}
	n := 0
	in := func(clone, address string) (Caller, func(address string)) {
		n++
		who, dir := inAProject(t, r, fmt.Sprint("ada-", n), clone, origin(address))
		return who, func(address string) { put(t, filepath.Join(dir, ".git", "config"), origin(address)); forgets(r) }
	}
	may := func(who Caller, want ...string) {
		t.Helper()
		if to, why := mayPush(t, r, h, who, names...); strings.Join(to, " ") != strings.Join(want, " ") {
			t.Errorf("%s pushes to %q, want %q (%s)", who.Name, to, want, why)
		}
	}
	at := func(name string) string { return h.URL + "/" + its(name) + ".git" }

	shop, says := in("embedded-shop", at("shop"))
	may(shop, "shop")
	says(at("blog"))
	may(shop, "shop")
	h.Make(gitea.Owner+"/shop", true) // that one fits the folder too, and comes too late
	forgets(r)
	may(shop, "shop")

	blog, _ := in("embedded-blog", at("Blog")) // the name as somebody typed it
	may(blog, "blog")
	whole, _ := in(SanitizeID(at("news")), at("news"))
	may(whole, "news")

	// Two projects fit, and nobody believes the agent which of them it is.
	net, says := in("embedded-shop-net", at("shop-net"))
	may(net)
	says(at("shop.net"))
	may(net)

	// It says that it is of another one than the folder is called after.
	site, says := in("embedded-site", at("news"))
	may(site)
	says(at("site"))
	may(site, "site")

	// None fits: a repository that Agenity did not make is not called by its name alone.
	h.Make("eve/old", true)
	old, _ := in("embedded-old", h.URL+"/eve/old")
	if to, why := mayPush(t, r, h, old, names...); to != nil || !strings.Contains(why, "no login") {
		t.Errorf("%s pushes to %q: %s", old.Name, to, why)
	}

	// The server does not answer: that is no answer about the clone, and is not kept as one.
	h.Refuse(func(_, path string) bool { return strings.HasPrefix(path, "/repos/search") })
	r2, _ := bareRuntime(t)
	put(t, filepath.Join(builtIn(r2.stateDir).Dir(), "credentials.json"), got(t, filepath.Join(builtIn(r.stateDir).Dir(), "credentials.json")))
	late, dir := inAProject(t, r2, "late", "embedded-blog", origin(at("blog")))
	if to, why := mayPush(t, r2, h, late, names...); to != nil || !strings.Contains(why, "does not answer") {
		t.Errorf("while the server does not answer it pushes to %q: %s", to, why)
	}
	if own, err := r2.RepositoryDir(dir, at("blog")); err == nil {
		t.Errorf("while the server does not answer the project is opened in %s", own)
	}
	h.Refuse(nil)
	forgets(r2)
	if to, why := mayPush(t, r2, h, late, names...); len(to) != 1 {
		t.Errorf("it pushes to %q: %s", to, why)
	}
}

// Another user has the folder, or an agent closed it: Agenity cannot read the settings. Its own list and
// its look at the server say all that is needed, so the agents there can push as before.
func TestTheLoginOfACloneThatCannotBeRead(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read everything")
	}
	open := func(t *testing.T, r *Runtime, dir, address string) {
		if err := r.CloneRepository("", dir, address, "", "", true); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		before, after func(t *testing.T, r *Runtime, dir, address string)
		others        []string
		want          string
	}{
		"opened, then closed":                        {before: open, want: "demo"},
		"closed, then opened":                        {after: open, want: "demo"},
		"closed, and nobody noted it":                {want: "demo"},
		"closed, and two projects fit":               {others: []string{"de.mo", "de-mo"}, want: ""},
		"noted, and nobody noted who it signs in as": {want: "demo", after: func(_ *testing.T, r *Runtime, dir, address string) { r.useProject(dir, address) }},
	} {
		t.Run(name, func(t *testing.T) {
			r, _ := bareRuntime(t)
			h := builtInFromBefore(t, r, append(c.others, "demo", "bank")...)
			project := "demo"
			if c.others != nil {
				project = "de-mo"
			}
			dir, address := filepath.Join(r.stateDir, "workspaces", "embedded-"+project), h.URL+"/"+its(project)+".git"
			config := filepath.Join(dir, ".git", "config")
			put(t, config, origin(address))
			if c.before != nil {
				c.before(t, r, dir, address)
			}
			if err := os.Chmod(config, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(config, 0o600) })
			if c.after != nil {
				c.after(t, r, dir, address)
			}
			info, _, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "sovereign-shell", Cwd: dir, AgentArgs: []string{"-c", "sleep 60"}})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = r.Stop("ada") })
			ada := Caller{Name: "ada", ID: info.AgentID}
			if to, why := mayPush(t, r, h, ada, append(c.others, "demo", "bank")...); strings.Join(to, " ") != c.want {
				t.Errorf("its agent pushes to %q, want %q (%s)", to, c.want, why)
			}
			if _, _, err := r.GitLoginFor(ada, "https://git.example.org"); err == nil {
				t.Error("it gets a login for another server")
			}
		})
	}
}

// An agent starts others in the folder that it works in, also where nobody knows of which project that is,
// and in no folder that could be another project's.
func TestWhereAnAgentStartsOthersInAnOldClone(t *testing.T) {
	r, _ := bareRuntime(t)
	h := builtInFromBefore(t, r, "shop", "shop-net", "shop.net")
	ada, _ := inAProject(t, r, "ada", "embedded-shop", origin(h.URL+"/"+its("shop")))
	bob, unknown := inAProject(t, r, "bob", "embedded-shop-net", origin(h.URL+"/"+its("shop-net")))
	start := func(by Caller, name string) error {
		_, _, err := r.SpawnFor(by, SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Role: RoleWorker, Cwd: unknown, AgentArgs: []string{"-c", "sleep 60"}})
		if err == nil {
			t.Cleanup(func() { _ = r.Stop(name) })
		}
		return err
	}
	if err := start(ada, "kid-1"); err == nil {
		t.Error("an agent of shop starts one in a folder of another project")
	}
	if err := start(bob, "kid-2"); err != nil {
		t.Errorf("in its own folder: %v", err)
	}
	h.Refuse(func(method, path string) bool { return method == http.MethodGet })
	forgets(r)
	if err := start(ada, "kid-3"); err == nil {
		t.Error("it starts one there while the server does not answer")
	}
}
