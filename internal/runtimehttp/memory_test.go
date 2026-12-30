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
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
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

	// Somebody wants to know it now: the server is asked again, and the answer has what there is then.
	was := gitIn(t, dirs[shop], "rev-parse", "HEAD")
	gitIn(t, dirs[shop], "commit", "-q", "--allow-empty", "-m", "The blinds are green too")
	if get("shop", "", http.StatusOK, &is); len(is.Sources) == 0 || is.Sources[0].Version != was {
		t.Fatalf("it was read by itself: %+v", is)
	}
	rec := call(t, s, http.MethodPost, "/api/v1/teams/shop/memory/read", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &is); err != nil || rec.Code != http.StatusOK || is.Sources[0].Version != gitIn(t, dirs[shop], "rev-parse", "HEAD") {
		t.Errorf("asked again: %d %s", rec.Code, rec.Body)
	}
	get("shop", "/read", http.StatusMethodNotAllowed, nil)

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
	for _, method := range []string{"GET", "POST"} {
		if code, _ := phone(method, "shop/memory/read"); code != http.StatusNotFound && code != http.StatusMethodNotAllowed {
			t.Errorf("a phone has the server asked: %s %d", method, code)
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

// What an agent has shown and the person has kept for the project is found in the library, and leads
// back to the message: for the person, and for nobody else.
func TestWhatIsKeptLeadsBackToItsMessage(t *testing.T) {
	h, git, _ := aShop(t)
	in := filepath.Join(h.repos, "a")
	h.looksInto(in)
	h.lays(map[string]string{filepath.Join(in, "order.html"): "<title>Order page</title><h1>Order</h1><p>Simit with sesame costs two.</p>"})
	h.tells("ann", "look", "The **page** for narrow telephones.", "ticket=2", "files=order.html")
	h.tells("ann", "look", "A secret of the person.")
	waits := h.rt.ForYou().Waiting(foryou.Look)
	kept, other := waits[0].ID, waits[1].ID
	h.keeps(kept, "project", http.StatusOK)

	// The copy of the repository, as the daemon has it: the Git server is a stand-in.
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q")
	for name, text := range git.Files() {
		writeFile(t, filepath.Join(dir, name), text)
		gitIn(t, dir, "add", name)
	}
	message := git.Commits()[0]
	if !strings.Contains(message, "\n\nann has shown this, and the person has kept it for the project: “The **page** for narrow telephones.”\n") {
		t.Errorf("the commit says: %s", message)
	}
	gitIn(t, dir, "commit", "-q", "-m", message)
	read := make(chan string, 4)
	h.person.Memory = memory.New(memory.Options{Store: h.store.Memory(), Mirror: func(_ context.Context, project string) (string, string, error) {
		read <- project
		return dir, gitIn(t, dir, "rev-parse", "HEAD"), nil
	}})
	project := runtime.RepoAddress(git.Repo())
	if err := h.person.Memory.Read(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	<-read

	open := func(way http.Handler, id string, code int) (got struct {
		ID, Kind, Title, Text, Chat string
		Shown                       *memory.Shows
	}) {
		t.Helper()
		rec := h.ask(way.ServeHTTP, http.MethodGet, "/api/v1/teams/shop/memory/open?id="+url.QueryEscape(id), nil)
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != code {
			t.Errorf("%s: %d %s, want %d", id, rec.Code, rec.Body, code)
		}
		return got
	}
	page := http.NewServeMux()
	page.HandleFunc("GET /api/v1/teams/{name}/memory/open", h.person.teamByName)
	for name, way := range map[string]http.Handler{"page": page, "phone": h.person.ForPhones()} {
		is := open(way, "file:docs/kept/order.html", http.StatusOK)
		if !strings.Contains(is.Text, "Simit with sesame") || is.Chat != "ann" || is.Shown == nil || is.Shown.Message != "message:"+kept {
			t.Errorf("the file on the %s: %+v", name, is)
		}
		if is := open(way, "message:"+kept, http.StatusOK); is.Kind != "message" || is.Title != "ann" || is.Chat != "ann" || is.Text != "The **page** for narrow telephones." {
			t.Errorf("the message on the %s: %+v", name, is)
		}
		open(way, "message:"+other, http.StatusNotFound) // it is not kept
		open(way, "message:0190a5c2-7d11-7cc0-8000-aabbccddeeff", http.StatusNotFound)
	}
	h.keeps(other, "me", http.StatusOK)
	open(page, "message:"+other, http.StatusNotFound) // it is the person's own, and nothing of the project
	if _, err := h.person.opensSource(t.Context(), memory.Reader{Project: "https://git.example.org/bob/bank"}, "message:"+kept); err == nil {
		t.Error("another project opens the message")
	}
	if _, err := h.person.Memory.Open(t.Context(), memory.Reader{Project: project}, "message:"+kept); err == nil {
		t.Error("an agent opens the message of the person")
	}

	// The next thing that is kept is read at once, and not only after some minutes.
	ctx, end := context.WithCancel(t.Context())
	defer end()
	go h.person.Memory.Follow(ctx, func() []string { return []string{project} })
	<-read
	h.tells("ann", "look", "A cake.")
	h.keeps(h.rt.ForYou().Waiting(foryou.Look)[0].ID, "project", http.StatusOK)
	select {
	case <-read:
	case <-time.After(20 * time.Second):
		t.Error("what was kept is not read")
	}
}
