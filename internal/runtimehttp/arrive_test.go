package runtimehttp

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/arrive"
	"github.com/agenity-org/agenity/internal/arrive/arrivetest"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/runtime"
)

// sorting is a subscription on whose chairs the stand-in sits. full is one without room.
type sorting struct {
	*arrivetest.Sorter
	full bool
}

func (s *sorting) Of(string, time.Time) []runtime.Seat {
	if s.full {
		return nil
	}
	return make([]runtime.Seat, 1)
}
func (s *sorting) SitDown(runtime.Seat, string) (board.Sitter, error) { return s.Sorter, nil }

// aMove is a project that runs already, of Ada, and Grace has an account here too.
type aMove struct {
	*twoPeople
	git    *boardtest.Host
	sorter *sorting
	id     string
}

type anArrival struct {
	ID      string
	Error   string
	Arrival *struct {
		State  string
		Things []arrive.Thing
		Asks   []arrive.Ask
		Files  []arrive.File
		Left   []arrive.LeftOut
		Loose  []arrive.Place
		First  []string
		Became arrive.Became
		Sorted any
	}
	Public *bool
	Work   *struct {
		What, Why string
		Done, Of  int
	}
	Here []struct {
		Program string
		Files   []string
	}
}

func moves(t *testing.T, kind string) *aMove {
	t.Helper()
	h := &aMove{twoPeople: theTwo(t, "link"), git: aGitServer(t, kind), sorter: &sorting{Sorter: &arrivetest.Sorter{}}}
	h.connects(h.git)
	h.person.Sorters = h.sorter
	return h
}

// aGitServer has the repository of the project, with rules and one ticket.
func aGitServer(t *testing.T, kind string) *boardtest.Host {
	git := boardtest.New(t, kind)
	git.Put("AGENTS.md", arrivetest.RepositoryRules)
	git.Add(boardtest.Issue{Title: "Show the delivery date on the page of an order"})
	git.Changes()
	return git
}

func (h *aMove) address() string { return "address=" + h.git.Repo() }

// together puts projects of Ada to work in the repository, and lets Grace order work in each.
func (h *aMove) together(teams ...string) {
	h.t.Helper()
	folder := filepath.Join(h.repos, "a")
	h.twoPeople.household.git(folder, "init", "-q")
	h.twoPeople.household.git(folder, "remote", "add", "origin", h.git.Repo()+".git")
	for _, team := range teams {
		answer(h.t, h.person, h.ada(), "POST", "/api/v1/teams", `{"name":"`+team+`"}`, 201, nil)
		h.employs("", "lead-"+team, team, "tech-lead")
		h.lets(team, "orders")
	}
}

func (h *aMove) lets(team, may string) {
	h.t.Helper()
	answer(h.t, h.person, h.ada(), "POST", "/api/v1/teams/"+team+"/people", `{"who":"`+h.graceID+`","may":"`+may+`"}`, 200, nil)
}

func (h *aMove) asksFor(token, method, path string) (code int, says string) {
	h.t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader("{}"))
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("X-Agenity-Page", "1")
	w := httptest.NewRecorder()
	h.person.Handler().ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

func (h *aMove) brings(token string, raws []arrive.Raw, code int, more ...string) (got anArrival) {
	h.t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	var about []map[string]any
	for _, r := range raws {
		f, _ := form.CreateFormFile("files", path.Base(r.Name))
		_, _ = f.Write(r.Content)
		about = append(about, map[string]any{"name": r.Name, "changed": r.Changed, "everywhere": r.Everywhere})
	}
	b, _ := json.Marshal(about)
	_ = form.WriteField("about", string(b))
	for _, one := range more {
		_ = form.WriteField("here", one)
	}
	form.Close()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/arrivals?"+h.address(), &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Header.Set("Authorization", "Bearer "+token)
	r.Header.Set("X-Agenity-Page", "1")
	w := httptest.NewRecorder()
	h.person.Handler().ServeHTTP(w, r)
	if w.Code != code {
		h.t.Fatalf("bringing it: %d %s", w.Code, w.Body)
	}
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	h.id = got.ID
	return got
}

func (h *aMove) now(token string) (got anArrival) {
	h.t.Helper()
	answer(h.t, h.person, token, "GET", "/api/v1/arrivals?here=1&"+h.address(), "", 200, &got)
	return got
}

// rests waits until nothing works on it any more.
func (h *aMove) rests(token string) (got anArrival) {
	h.t.Helper()
	eventually(h.t, "it is done", func() bool { got = h.now(token); return got.Work == nil || got.Work.Why != "" })
	return got
}

func (h *aMove) says(token string, what map[string]any, code int) (got anArrival) {
	h.t.Helper()
	b, _ := json.Marshal(what)
	answer(h.t, h.person, token, "PATCH", "/api/v1/arrivals/"+h.id, string(b), code, &got)
	return got
}

func (h *aMove) begins(token string, code int) {
	h.t.Helper()
	answer(h.t, h.person, token, "POST", "/api/v1/arrivals/"+h.id+"/begin", "{}", code, nil)
}

func (a anArrival) with(t *testing.T, words string) arrive.Thing {
	t.Helper()
	if a.Arrival != nil {
		for _, one := range a.Arrival.Things {
			if strings.Contains(one.Text, words) {
				return one
			}
		}
	}
	t.Fatalf("nothing has the words %q", words)
	return arrive.Thing{}
}

// rulesOf are those that this person has for all their projects.
func (h *aMove) rulesOf(person string) (all []string) {
	h.t.Helper()
	things, err := h.rt.Own().All(person)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, one := range things {
		if one.Kind == own.Said && one.Project == "" {
			all = append(all, one.Text)
		}
	}
	slices.Sort(all)
	return all
}

func TestAProjectThatRunsMovesIn(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		t.Run(kind, func(t *testing.T) {
			h := moves(t, kind)
			if got := h.now(h.ada()); got.Arrival != nil {
				t.Fatal("there is something already")
			}
			first := h.brings(h.ada(), arrivetest.Notes(), 200)
			if first.Arrival.State != arrive.Reads || first.Work == nil {
				t.Errorf("at first: %+v, %+v", first.Arrival.State, first.Work)
			}
			got := h.rests(h.ada())
			if got.Work != nil || got.Arrival.State != arrive.Look {
				t.Fatalf("it is not ready: %+v", got.Work)
			}
			if is := got.with(t, "delivery date"); is.Ticket != 1 || is.Take {
				t.Errorf("what has a ticket: %+v", is)
			}
			if len(got.Arrival.Asks) != 2 || got.Arrival.Sorted != nil || len(got.Arrival.First) == 0 || got.Arrival.Files[0].Text != "" {
				t.Errorf("the page gets %d questions, %v, %v", len(got.Arrival.Asks), got.Arrival.Sorted, got.Arrival.First)
			}
			if did := h.git.Changes(); len(did) != 0 {
				t.Fatalf("before the yes the repository changes: %q", did)
			}
			if h.person.broughtFor("", runtime.RepoAddress(h.git.Repo())) != "" {
				t.Error("the lead hears of it before the yes")
			}
			var source struct{ Name, Text string }
			for i, f := range got.Arrival.Files {
				if f.Name == "memory/lessons.md" {
					answer(t, h.person, h.ada(), "GET", fmt.Sprintf("/api/v1/arrivals/%s/files/%d", h.id, i), "", 200, &source)
				}
			}
			if !strings.Contains(source.Text, "rounding fault") || strings.Contains(source.Text, arrivetest.Password) {
				t.Errorf("its source: %q", source)
			}

			// She takes one out, corrects one, answers one question, and begins.
			h.says(h.ada(), map[string]any{"thing": got.with(t, "slow on the first").ID, "take": false}, 200)
			h.says(h.ada(), map[string]any{"thing": got.with(t, "late by more than 3").ID, "text": "Send a mail when an order is late by more than 4 days"}, 200)
			h.says(h.ada(), map[string]any{"ask": got.Arrival.Asks[0].ID, "says": "b"}, 200)
			h.says(h.ada(), map[string]any{"thing": "nothing", "take": true}, 404)
			h.begins(h.ada(), 200)
			got = h.rests(h.ada())
			if got.Work != nil || got.Arrival.State != arrive.Begun {
				t.Fatalf("it has not begun: %+v", got.Work)
			}
			if want := []string{"Show the delivery date on the page of an order", "Finish the totals in the export of orders", "Send a mail when an order is late by more than 4 days", "The invoice number waits for the answer of the tax office", checks.LineTitle}; !slices.Equal(h.git.Titles(), want) {
				t.Errorf("the tickets: %q", h.git.Titles())
			}
			if text := h.git.See(3).Text; !strings.Contains(text, "late by more than 4 days") || strings.Contains(text, "sheet.md") {
				t.Errorf("a ticket says where it stood in her notes, or not what: %q", text)
			}
			last := 5
			if h.git.See(5).Pull {
				last = 6
			}
			if text := h.git.See(last).Text; !strings.Contains(text, "no line of the product code changes") {
				t.Errorf("the ticket about the checks: %q", text)
			}
			if main := h.git.Files(); len(main) != 1 || main["AGENTS.md"] != arrivetest.RepositoryRules {
				t.Errorf("the main branch changes without a pull request: %q", main)
			}
			kept := h.git.On(got.Arrival.Became.Branch)[arrive.TextFile]
			for words, is := range map[string]bool{"340 ms": true, "rounding fault of 11 December": true, "slow on the first": false, "Answer in short": false, "push everything": false, arrivetest.Password: false} {
				if strings.Contains(kept, words) != is {
					t.Errorf("in the pull request: %q is there: %v\n%s", words, !is, kept)
				}
			}
			if rules := h.git.On(got.Arrival.Became.Branch)["AGENTS.md"]; !strings.HasPrefix(rules, arrivetest.RepositoryRules) || !strings.Contains(rules, "Tests use testify") || strings.Contains(rules, "short sentences") || got.Arrival.Became.Pull == 0 {
				t.Errorf("the rules, in pull request %d:\n%s", got.Arrival.Became.Pull, rules)
			}
			if hers := h.rulesOf(""); !slices.Equal(hers, []string{"Answer in short sentences.", "Ask before you add a dependency.", "In all my projects commit messages are written in English."}) {
				t.Errorf("her own rules: %q", hers)
			}
			page := h.person.broughtFor("", runtime.RepoAddress(h.git.Repo()))
			if !strings.Contains(page, "the totals are missing") || !strings.Contains(page, "340 ms") {
				t.Errorf("the lead begins with %q", page)
			}

			// Once more, and nothing is there twice.
			h.git.Changes()
			tickets := len(h.git.Titles())
			asked := len(h.sorter.Texts())
			h.brings(h.ada(), arrivetest.Notes(), 200)
			h.rests(h.ada())
			h.begins(h.ada(), 200)
			h.rests(h.ada())
			if did := h.git.Changes(); len(did) != 0 || len(h.git.Titles()) != tickets {
				t.Errorf("a second time makes %q", did)
			}
			if again := len(h.sorter.Texts()); again != asked {
				t.Errorf("the same notes are sent again: %d questions more", again-asked)
			}
		})
	}
}

// The tests of the page show the draft as the daemon says it: web/tests/bring.json is written by this test.
func TestThePageIsTestedWithTheRealDraft(t *testing.T) {
	h := moves(t, "github")
	h.brings(h.ada(), arrivetest.Notes(), 200)
	h.rests(h.ada())
	var got struct{ Arrival map[string]any }
	answer(t, h.person, h.ada(), "GET", "/api/v1/arrivals?"+h.address(), "", 200, &got)
	got.Arrival["repo"], got.Arrival["at"], got.Arrival["id"] = "https://git.example.org/example/one", "2026-01-01T10:00:00Z", "brought-1"
	b, err := json.MarshalIndent(got.Arrival, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if is, _ := os.ReadFile("../../web/tests/bring.json"); strings.TrimSpace(string(is)) != string(b) {
		t.Errorf("web/tests/bring.json is another one. It is to be:\nBEGIN\n%s\nEND", b)
	}
}

// The notes are of whoever brings them, and the repository is of those who are in its projects: nobody else learns what it is, reads
// its rules or its tickets, or has something written there. Where nobody works yet the account that reaches it is the first person's.
func TestSomebodyBringsOnlyWhereTheyOrderWork(t *testing.T) {
	h := moves(t, "github")
	h.git.Private = true
	never, asked := h.git.Repo()+"-that-never-was", 0
	h.git.Before = func(*http.Request) { asked++ }
	refused := func(when string) {
		t.Helper()
		for _, call := range [][2]string{{"GET", "?"}, {"POST", "?"}, {"GET", "/along?"}} {
			_, real := h.asksFor(h.grace(), call[0], "/api/v1/arrivals"+call[1]+h.address())
			code, none := h.asksFor(h.grace(), call[0], "/api/v1/arrivals"+call[1]+"address="+never)
			if code != http.StatusNotFound || real != none || !strings.Contains(none, "Begin one there first") {
				t.Errorf("%s, %s: %d %q, and %q for one that never was", when, call, code, real, none)
			}
		}
	}
	refused("nobody works there")
	if asked > 0 {
		t.Errorf("the Git server was asked %d times", asked)
	}
	h.git.Before = nil
	h.together("shop")
	h.brought(h.grace(), "mine.md", "- [ ] Print the bill of the month\n")
	id := h.id
	h.lets("shop", "looks") // from now on she looks
	for _, does := range []string{"sort", "begin"} {
		if code, says := h.asksFor(h.grace(), "POST", "/api/v1/arrivals/"+id+"/"+does); code != http.StatusForbidden {
			t.Errorf("%s: %d %s", does, code, says)
		}
	}
	if code, _ := h.asksFor(h.grace(), "GET", "/api/v1/arrivals/along?"+h.address()); code != http.StatusOK {
		t.Errorf("whoever looks at the tickets does not get them: %d", code)
	}
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/teams/shop/people?who="+h.graceID, "", 200, nil)
	refused("she is out of the project")
	if code, says := h.asksFor(h.grace(), "POST", "/api/v1/arrivals/"+id+"/begin"); code != http.StatusNotFound {
		t.Errorf("she has something written there: %d %s", code, says)
	}
	if titles := h.git.Titles(); slices.Contains(titles, "Print the bill of the month") {
		t.Errorf("the tickets are %q", titles)
	}
	if code, says := h.asksFor(h.grace(), "DELETE", "/api/v1/arrivals/"+id); code != http.StatusOK { // it stays hers
		t.Errorf("she cannot take her own notes away: %d %s", code, says)
	}
}

func TestWhatIsBroughtIsForOnePerson(t *testing.T) {
	h := moves(t, "github")
	h.together("shop")
	h.brings(h.ada(), arrivetest.Notes(), 200)
	h.rests(h.ada())
	if got := h.now(h.grace()); got.Arrival != nil {
		t.Error("Grace sees the draft of Ada")
	}
	h.says(h.grace(), map[string]any{"thing": "x", "take": true}, 404)
	h.begins(h.grace(), 404)
	answer(t, h.person, h.grace(), "GET", "/api/v1/arrivals/"+h.id+"/files/0", "", 404, nil)
	one := h.now(h.ada()).with(t, "late by more than")
	h.says(h.ada(), map[string]any{"thing": one.ID, "text": "Send a mail, password: " + arrivetest.Password}, 422) // Grace would read it in the ticket
	if now := h.now(h.ada()).with(t, "late by more than"); now.Text != one.Text {
		t.Errorf("it says %q now", now.Text)
	}
	h.begins(h.ada(), 200)
	h.rests(h.ada())
	if page := h.person.broughtFor(h.graceID, runtime.RepoAddress(h.git.Repo())); page != "" {
		t.Error("the lead of Grace gets the page of Ada")
	}
	if hers := h.rulesOf(h.graceID); len(hers) > 0 {
		t.Errorf("the rules of Ada count for Grace: %q", hers)
	}
	if lines := h.everywhere(); strings.Contains(lines, "short sentences") || strings.Contains(lines, "written in English") {
		t.Error("a rule for all projects of Ada lies in the repository")
	}
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/arrivals/"+h.id, "", 200, nil)
	if got := h.now(h.ada()); got.Arrival != nil {
		t.Error("it is still there")
	}
}

// The Git server fails in the middle. The page says so, and the second yes makes only what is missing.
func TestABeginningThatBreaksOffGoesOn(t *testing.T) {
	h := moves(t, "github")
	h.brings(h.ada(), arrivetest.Notes(), 200)
	h.rests(h.ada())
	made := 0
	h.git.Before = func(r *http.Request) {
		if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/issues") {
			if made++; made == 3 {
				h.git.Fail(http.StatusBadGateway)
			}
		}
	}
	h.begins(h.ada(), 200)
	got := h.rests(h.ada())
	if got.Work == nil || got.Work.Why == "" || got.Arrival.State == arrive.Begun {
		t.Fatalf("nobody hears of the fault: %+v", got.Work)
	}
	h.git.Before = nil
	h.git.Fail(0)
	h.begins(h.ada(), 200)
	if got = h.rests(h.ada()); got.Work != nil || got.Arrival.State != arrive.Begun {
		t.Fatalf("it does not go on: %+v", got.Work)
	}
	titles := h.git.Titles()
	if slices.Sort(titles); len(slices.Compact(slices.Clone(titles))) != len(titles) || len(titles) < 5 {
		t.Errorf("the tickets: %q", titles)
	}
}

func TestWithoutRoomTheNotesWait(t *testing.T) {
	h := moves(t, "github")
	h.sorter.full = true
	h.brings(h.ada(), arrivetest.Notes(), 200)
	got := h.rests(h.ada())
	if got.Work == nil || !strings.Contains(got.Work.Why, "No subscription has room") {
		t.Fatalf("the page says %+v", got.Work)
	}
	h.begins(h.ada(), 409)
	h.sorter.full = false
	answer(t, h.person, h.ada(), "POST", "/api/v1/arrivals/"+h.id+"/sort", "{}", 200, nil)
	if got = h.rests(h.ada()); got.Work != nil || got.Arrival.State != arrive.Look {
		t.Errorf("it does not go on: %+v", got.Work)
	}
	if none := h.brings(h.ada(), []arrive.Raw{{Name: "a.png", Content: []byte("\x89PNG\x00")}}, 422); none.Error == "" {
		t.Error("nothing to read, and nobody says so")
	}
}

// Files of the programs on this computer are shown by their names to the first person, and taken only when she says so.
func TestWhatLiesOnThisComputer(t *testing.T) {
	h := moves(t, "github")
	h.together("shop")
	shop := filepath.Join(h.repos, "b")
	h.twoPeople.household.git(shop, "init", "-q")
	h.twoPeople.household.git(shop, "remote", "add", "origin", h.git.Repo()+".git")
	of := func(folder string) string { return strings.NewReplacer("/", "-", ".", "-").Replace(folder) }
	line := func(folder string) string {
		b, _ := json.Marshal(map[string]any{"type": "user", "cwd": folder, "message": map[string]any{"content": "hello"}})
		return string(b) + "\n"
	}
	h.write(filepath.Join(h.home0(), ".claude/projects", of(shop), "one.jsonl"), line(shop))
	h.write(filepath.Join(h.home0(), ".claude/projects", of(shop), "memory/tills.md"), "- Refused: two tills on one table, they lost 3 orders\n")
	h.write(filepath.Join(h.home0(), ".claude/projects", of(filepath.Join(h.repos, "never")), "memory/x.md"), "- of another project\n")
	got := h.now(h.ada())
	if len(got.Here) != 1 || !strings.Contains(fmt.Sprint(got.Here[0].Files), "tills.md") || strings.Contains(fmt.Sprint(got.Here), "x.md") {
		t.Fatalf("found here: %+v", got.Here)
	}
	if theirs := h.now(h.grace()); len(theirs.Here) != 0 {
		t.Error("Grace hears what lies on the computer of Ada")
	}
	h.brings(h.ada(), arrivetest.Notes()[2:3], 200)
	if got = h.rests(h.ada()); slices.ContainsFunc(got.Arrival.Things, func(t arrive.Thing) bool { return strings.Contains(t.Text, "two tills") }) {
		t.Error("it is taken without a word of her")
	}
	h.brings(h.ada(), nil, 200, got.Here[0].Program)
	if is := h.rests(h.ada()).with(t, "two tills"); is.Kind != arrive.Refused {
		t.Errorf("%+v", is)
	}
}

func TestWhatIsKnownGoesOutAsFiles(t *testing.T) {
	h := moves(t, "github")
	h.together("shop")
	h.brings(h.ada(), arrivetest.Notes(), 200)
	h.rests(h.ada())
	h.begins(h.ada(), 200)
	h.rests(h.ada())
	w := answer(t, h.person, h.ada(), "GET", "/api/v1/arrivals/along?"+h.address(), "", 200, nil)
	z, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	for _, f := range z.File {
		in, _ := f.Open()
		b, _ := io.ReadAll(in)
		all += string(b)
	}
	for _, words := range []string{"340 ms", "tabs in Go files", "tax office", "Answer in short sentences"} {
		if !strings.Contains(all, words) {
			t.Errorf("%q does not go out", words)
		}
	}
	theirs := answer(t, h.person, h.grace(), "GET", "/api/v1/arrivals/along?"+h.address(), "", 200, nil)
	z, _ = zip.NewReader(bytes.NewReader(theirs.Body.Bytes()), int64(theirs.Body.Len()))
	for _, f := range z.File {
		in, _ := f.Open()
		b, _ := io.ReadAll(in)
		if strings.Contains(string(b), "Answer in short sentences") {
			t.Errorf("Grace gets the rules of Ada in %s", f.Name)
		}
	}
}
