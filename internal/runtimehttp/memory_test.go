package runtimehttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The page asks the library of one project. What another one has is not there, and a project without
// a repository says so.
func TestTheLibraryOfAProject(t *testing.T) {
	s, _, _ := bareServer(t)
	const shop, bank = "https://git.example.org/ada/shop", "https://git.example.org/bob/bank"
	dirs := map[string]string{}
	for _, p := range []struct{ team, address, title, text string }{
		{"shop", shop, "0001: The till is green", "Because of the awning, see #7."},
		{"bank", bank, "0001: The vault opens at nine", "The codeword is heliotrope."},
		{"none", "", "", ""},
	} {
		dir := t.TempDir()
		gitIn(t, dir, "init", "-q")
		if p.address != "" {
			gitIn(t, dir, "remote", "add", "origin", p.address)
			writeFile(t, filepath.Join(dir, "docs", "adr", "0001-first.md"), "# "+p.title+"\n\n"+p.text+"\n")
			gitIn(t, dir, "add", "docs")
			gitIn(t, dir, "commit", "-q", "-m", "docs: a decision")
			dirs[p.address] = dir
		}
		if _, _, err := s.rt.Spawn(runtime.SpawnSpec{Name: "lead of " + p.team, AgentSlug: "sovereign-shell", Team: p.team, Role: "tech-lead", Cwd: dir, ByPerson: true}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = s.rt.Stop("lead of " + p.team) })
	}
	get := func(team, path string, want int, into any) string {
		t.Helper()
		rec := call(t, s, http.MethodGet, "/api/v1/teams/"+team+"/memory"+path, "")
		if rec.Code != want {
			t.Fatalf("%s %s: %d %s", team, path, rec.Code, rec.Body)
		}
		if into != nil {
			if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
				t.Fatal(err)
			}
		}
		return rec.Body.String()
	}

	var is struct {
		Repo string
		memory.Library
	}
	if get("shop", "", http.StatusOK, &is); is.Repo != "" || len(is.Sources) != 0 {
		t.Errorf("nobody reads the projects, and there is a library: %+v", is)
	}
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "memory.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s.Memory = memory.New(memory.Options{Store: store.Memory(), Mirror: func(_ context.Context, project string) (string, string, error) {
		return dirs[project], gitIn(t, dirs[project], "rev-parse", "HEAD"), nil
	}})
	for project := range dirs {
		if err := s.Memory.Read(t.Context(), project); err != nil {
			t.Fatal(err)
		}
	}

	get("shop", "", http.StatusOK, &is)
	if is.Repo != shop || len(is.Newest) != 1 || is.Newest[0].Title != "0001: The till is green" || is.Center != is.Newest[0].ID || is.Sources[0].Count["decision"] != 1 {
		t.Errorf("the library of the shop: %+v", is)
	}
	var found memory.Answer
	get("shop", "/search?q="+url.QueryEscape("Why is the till green?"), http.StatusOK, &found)
	if len(found.Results) == 0 || found.Results[0].ID != is.Center[:len(is.Center)]+"#L1-L3" || len(found.Results[0].Parts) < 2 {
		t.Fatalf("an answer with its marks: %+v", found)
	}
	id := url.QueryEscape(found.Results[0].ID)
	if said := get("shop", "/open?id="+id, http.StatusOK, nil); !strings.Contains(said, "awning") {
		t.Errorf("the place itself: %s", said)
	}
	if said := get("shop", "/related?id="+id, http.StatusOK, nil); !strings.Contains(said, `"ticket:7"`) {
		t.Errorf("what it speaks of: %s", said)
	}

	// The bank's lead has the same path in its own project, and the shop's words are nowhere there.
	hidden := get("shop", "/search?q=heliotrope", http.StatusOK, nil)
	if hidden != get("shop", "/search?q=heliotrope", http.StatusOK, nil) || strings.Contains(hidden, "codeword") || strings.Contains(hidden, "vault") {
		t.Errorf("the shop sees the bank: %s", hidden)
	}
	if said := get("bank", "/open?id="+id, http.StatusNotFound, nil); strings.Contains(said, "till") || said != get("bank", "/open?id=file:docs/adr/0099-none.md", http.StatusNotFound, nil) {
		t.Errorf("what is not there and what is hidden have two answers: %s", said)
	}

	is.Repo = "x"
	if get("none", "", http.StatusOK, &is); is.Repo != "" {
		t.Errorf("a project without a repository has a library: %+v", is)
	}
	get("none", "/search?q=till", http.StatusNotFound, nil)
	get("nobody", "/search?q=till", http.StatusNotFound, nil)
	get("shop", "/what", http.StatusNotFound, nil)
	if rec := call(t, s, http.MethodPost, "/api/v1/teams/shop/memory/search?q=till", ""); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("a POST: %d", rec.Code)
	}

	// A phone reads the same, by the name of a project that is here, and nothing by the address of a repository.
	s.Phones = phonesOf(t, "")
	h := s.ForPhones()
	phone := func(method, path string) (int, string) {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(method, "/api/v1/teams/"+path, nil))
		return rec.Code, rec.Body.String()
	}
	for _, path := range []string{"", "/search?q=" + url.QueryEscape("Why is the till green?"), "/open?id=" + id, "/related?id=" + id} {
		if code, said := phone("GET", "shop/memory"+path); code != http.StatusOK || said != get("shop", path, http.StatusOK, nil) {
			t.Errorf("a phone asks for %q: %d %s", path, code, said)
		}
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			if code, _ := phone(method, "shop/memory"+path); code != http.StatusMethodNotAllowed && code != http.StatusNotFound {
				t.Errorf("a phone changes something: %s %q: %d", method, path, code)
			}
		}
	}
	for _, path := range []string{
		url.PathEscape(bank) + "/memory", url.PathEscape(bank) + "/memory/search?q=heliotrope", url.PathEscape(bank) + "/memory/open?id=" + id, "nobody/memory/search?q=heliotrope",
		"shop/memory/search?q=heliotrope", "shop/memory/search?q=heliotrope&project=" + url.QueryEscape(bank) + "&repo=" + url.QueryEscape(bank) + "&about=" + url.QueryEscape(bank),
		"shop/memory/open?id=" + url.QueryEscape(bank+"/docs/adr/0001-first.md"), "shop/memory/open?id=" + url.QueryEscape("file:"+bank+"/docs/adr/0001-first.md"), "shop/memory/open?id=" + url.QueryEscape("file:../../../etc/passwd"),
		"shop/memory/related?id=" + url.QueryEscape(bank), "shop%2F..%2Fbank/memory/search?q=heliotrope", "shop/memory/other",
	} {
		if code, said := phone("GET", path); strings.Contains(said, "codeword") || strings.Contains(said, "vault") || strings.Contains(said, "root:") || code == http.StatusOK && !strings.Contains(said, `"results":[]`) && !strings.Contains(said, `"sources":[]`) {
			t.Errorf("a phone gets past its project: %s: %d %s", path, code, said)
		}
	}
}
