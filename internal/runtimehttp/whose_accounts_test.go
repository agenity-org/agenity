package runtimehttp

import (
	"encoding/json"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

func (h *twoPeople) gitAccounts(token string) (ids []string) {
	h.t.Helper()
	var all struct{ Providers []struct{ ID string } }
	answer(h.t, h.person, token, "GET", "/api/v1/git-providers", "", 200, &all)
	for _, one := range all.Providers {
		ids = append(ids, one.ID)
	}
	return ids
}

// An account at a Git server is there for whoever connected it, on each way to it.
func TestAGitAccountIsThereForWhoeverConnectedIt(t *testing.T) {
	h := ownProjects(t, "link")
	git := newPeopleHost(t, map[string]string{"word-a": "ada", "word-g": "grace"})
	connects := func(token, word string) string {
		t.Helper()
		var is struct{ ID string }
		answer(t, h.person, token, "POST", "/api/v1/git-providers", `{"kind":"gitea","repo_url":"`+git.url+`","token":"`+word+`"}`, 0, &is)
		if is.ID == "" {
			t.Fatal("it is not connected")
		}
		return is.ID
	}
	ada, grace := connects(h.ada(), "word-a"), connects(h.grace(), "word-g")
	same(t, "Ada's accounts", h.gitAccounts(h.ada()), ada)
	same(t, "Grace's accounts", h.gitAccounts(h.grace()), grace)
	for who, others := range map[string]string{h.ada(): grace, h.grace(): ada} {
		at := "?token-id=" + url.QueryEscape(others)
		if says := answer(t, h.person, who, "GET", "/api/v1/setup", "", 200, nil).Body.String(); strings.Contains(says, others+`"`) {
			t.Errorf("the page for a new project names the account of somebody else: %s", says)
		}
		answer(t, h.person, who, "GET", "/api/v1/discovery/"+at, "", 404, nil)
		answer(t, h.person, who, "POST", "/api/v1/discovery/refresh"+at, "", 404, nil)
		answer(t, h.person, who, "DELETE", "/api/v1/git-providers/?id="+url.QueryEscape(others), "", 200, nil) // as for one that is not there
	}
	same(t, "Ada's accounts are still there", h.gitAccounts(h.ada()), ada)
	same(t, "Grace's accounts are still there", h.gitAccounts(h.grace()), grace)
	answer(t, h.person, h.grace(), "POST", "/api/v1/git-providers", `{"kind":"embedded"}`, 403, nil)

	starts := func(token, name, team, account string, code int) string {
		t.Helper()
		b, _ := json.Marshal(map[string]any{"name": name, "agent": "sovereign-shell", "team": team, "roles": []string{"backend-developer"}, "provider_id": account, "clone_url": git.url + "/ada/demo.git"})
		return answer(t, h.person, token, "POST", "/api/v1/sessions", string(b), code, nil).Body.String()
	}
	theirs, none := starts(h.grace(), "eel", "bakery", ada, 0), starts(h.grace(), "eel", "bakery", "gitea:nobody", 0)
	if theirs != none || !strings.Contains(theirs, "is not connected any more") {
		t.Errorf("Grace starts one with Ada's account: %s, and with one that is not there: %s", theirs, none)
	}
	starts(h.ada(), "owl", "shop", ada, 201)

	// Who orders work in the project goes on with the account that it has.
	h.lets("shop", h.graceID, rights.Orders)
	starts(h.grace(), "eel", "shop", ada, 201)
}

// What is at the built-in Git server, or at an account of the installation, is not told to those who are not in the project.
func TestTheListOfRepositoriesNamesNoneOfOthers(t *testing.T) {
	h := theTwo(t, "company")
	h.apart = true
	h.can.Store(true)
	const at = "https://git.example.org/o/"
	for folder, name := range map[string]string{"a": "shop", "b": "bakery"} {
		gitIn(t, filepath.Join(h.repos, folder), "init", "-q")
		gitIn(t, filepath.Join(h.repos, folder), "config", "remote.origin.url", at+name+".git")
	}
	h.starts("", "shop", "ann", map[string]any{"roles": []string{"tech-lead"}})
	h.starts(h.graceID, "bakery", "cat", map[string]any{"roles": []string{"tech-lead"}, "cwd": filepath.Join(h.repos, "b")})
	all := discovery.DiscoveryResult{Orgs: []discovery.Org{{}}}
	for _, name := range []string{"shop", "bakery", "free"} {
		all.Orgs[0].Repos = append(all.Orgs[0].Repos, discovery.Repo{Name: name, CloneURL: at + name + ".git"})
	}
	for _, one := range []struct {
		what, account string
		ada, grace    []string
	}{
		{"the built-in server", string(runtime.GitProviderEmbedded), []string{"shop", "free"}, []string{"bakery"}},
		{"an account of the installation", "installation:company", []string{"shop", "free"}, []string{"bakery", "free"}},
		{"an account of one's own", "gitea:" + at, []string{"shop", "bakery", "free"}, []string{"shop", "bakery", "free"}},
	} {
		for person, want := range map[string][]string{"": one.ada, h.graceID: one.grace} {
			got := h.person.withoutOthers(h.person.inNameOf(t.Context(), person), one.account, all)
			var names []string
			for _, repo := range got.Orgs[0].Repos {
				names = append(names, repo.Name)
			}
			if !slices.Equal(names, want) {
				t.Errorf("%s, for %q: %q, want %q", one.what, person, names, want)
			}
		}
	}
	if n := len(all.Orgs[0].Repos); n != 3 {
		t.Errorf("what is kept for the next one has %d repositories now", n)
	}
	h.lets("shop", h.graceID, rights.Looks)
	got := h.person.withoutOthers(h.person.inNameOf(t.Context(), h.graceID), string(runtime.GitProviderEmbedded), all)
	if n := len(got.Orgs[0].Repos); n != 2 {
		t.Errorf("Grace, who is let into the shop, sees %+v", got.Orgs[0].Repos)
	}
}
