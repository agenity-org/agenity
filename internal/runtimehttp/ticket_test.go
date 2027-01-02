package runtimehttp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The sheet of a ticket goes by the name of a project that is here, for the page and for a phone.
// The connected account can read another repository too, and nobody gets there by naming it.
func TestATicketIsReadByTheNameOfItsProject(t *testing.T) {
	h := newAboveAll(t)
	git, other := boardtest.New(t, "github"), boardtest.New(t, "gitea")
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.begins("shop", "ann", "sell socks")
	if err := runtime.SaveGitProviders(h.rt.StateDir(), []*runtime.GitProvider{
		{ID: "1", Kind: "github", RepoURL: git.URL, Token: git.Token, CommitName: "Ada"}, {ID: "2", Kind: "gitea", RepoURL: other.URL, Token: other.Token, CommitName: "Ada"},
	}); err != nil {
		t.Fatal(err)
	}
	git.Add(boardtest.Issue{Title: "Socks", Text: "Proven when: somebody wears them", Labels: []string{"points/5"}})
	other.Add(boardtest.Issue{Title: "The plan of the bank", Text: "very secret"})
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	h.person.Phones = phonesOf(t, "")

	// The account can read both, so what follows proves that the way is shut and not the server.
	if table, err := h.person.Scribe.Table(t.Context(), other.Repo(), false); err != nil || len(table.Cards) != 1 {
		t.Fatalf("the other repository cannot be read at all: %+v %v", table, err)
	}
	// Somebody has shown a picture, and somebody else a page that says it is one.
	see := func(words string, picture []byte) string {
		t.Helper()
		n := git.Add(boardtest.Issue{Title: words, Text: "Proven when: it is warm", Labels: []string{"status/uat"}}).Number
		if _, err := h.person.Scribe.Prove(t.Context(), git.Repo(), board.Looked{Number: n, By: ledger.By{Agent: "eyes", ID: "eyes-1"}, Holder: ledger.By{Agent: "ann", ID: "ann-1"}, Passed: true, Seen: words, Picture: picture, Sign: func(s string) string { return s }}); err != nil {
			t.Fatal(err)
		}
		sheet, err := h.person.Scribe.Sheet(t.Context(), git.Repo(), n)
		if err != nil || len(sheet.Proofs) != 1 {
			t.Fatalf("the proof: %+v %v", sheet, err)
		}
		return fmt.Sprintf("%d/pictures/%s", n, url.PathEscape(sheet.Proofs[0].ID))
	}
	drawn := []byte("\x89PNG\r\n\x1a\n and what is in it")
	shown, page := see("I put the sock on my foot, walked through the snow with it, and it stayed warm.", drawn), see("I opened the shop, pressed the sock, and what I show here says that it is a picture.", []byte("<script>alert(1)</script>"))
	_, proof, _ := strings.Cut(shown, "/")
	named := url.QueryEscape(other.Repo())
	for who, door := range map[string]http.Handler{"the page": h.person.Handler(), "a phone": h.phone()} {
		gets := func(path string) *httptest.ResponseRecorder {
			rec, req := httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, path, nil)
			req.Header.Set("X-Agenity-Page", "1")
			door.ServeHTTP(rec, req)
			if strings.Contains(rec.Body.String(), "secret") || strings.Contains(rec.Body.String(), "bank") {
				t.Errorf("%s reads the other repository with %s: %s", who, path, rec.Body)
			}
			return rec
		}
		var sheet struct {
			board.Sheet
			Several bool
		}
		rec := gets("/api/v1/teams/shop/tickets/1")
		if err := json.Unmarshal(rec.Body.Bytes(), &sheet); err != nil || rec.Code != http.StatusOK || sheet.Card.Title != "Socks" || sheet.Proven != "somebody wears them" || sheet.Repo != git.Repo() || sheet.Several {
			t.Errorf("%s: %d %s", who, rec.Code, rec.Body)
		}
		if rec := gets("/api/v1/teams/shop/tickets/1?repo=" + named); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Socks") {
			t.Errorf("%s names another repository beside it: %d %s", who, rec.Code, rec.Body)
		}
		if rec := gets("/api/v1/teams/shop/tickets/1?agent=ann"); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Socks") {
			t.Errorf("%s says of which agent: %d %s", who, rec.Code, rec.Body)
		}
		rec = gets("/api/v1/teams/shop/tickets/" + shown)
		if is := rec.Header(); rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), drawn) || is.Get("Content-Type") != "image/png" || is.Get("X-Content-Type-Options") != "nosniff" || is.Get("Content-Security-Policy") != "default-src 'none'; sandbox" {
			t.Errorf("%s: the picture: %d %v %q", who, rec.Code, is, rec.Body)
		}
		for path, want := range map[string]int{
			"/api/v1/teams/shop/tickets/1?agent=nobody": http.StatusNotFound, "/api/v1/teams/nobody/tickets/1?agent=ann": http.StatusNotFound,
			"/api/v1/teams/nobody/tickets/1": http.StatusNotFound, "/api/v1/teams/" + url.PathEscape(other.Repo()) + "/tickets/1": http.StatusNotFound,
			"/api/v1/teams/shop/tickets/" + page: http.StatusNotFound, "/api/v1/teams/shop/tickets/1/" + proof: http.StatusNotFound,
			"/api/v1/teams/nobody/tickets/" + shown: http.StatusNotFound, "/api/v1/teams/shop/tickets/1/pictures/..%2Fchepherd.db": http.StatusBadRequest, "/api/v1/teams/shop/tickets/1/pictures/chepherd.db": http.StatusNotFound,
			"/api/v1/teams/shop/tickets/0": http.StatusBadRequest, "/api/v1/teams/shop/tickets/x": http.StatusBadRequest, "/api/v1/kanban/ticket?number=1&repo=" + named: http.StatusNotFound,
		} {
			if rec := gets(path); rec.Code != want {
				t.Errorf("%s asks %s: %d %s", who, path, rec.Code, rec.Body)
			}
		}
	}

	// Its checks are at work: the sheet has their round, and the step at which it is.
	h.person.Rounds = goingRounds{someRounds{t.TempDir()}, &checks.Shown{Rounds: []checks.Round{{ID: "r2", State: checks.Runs, Step: "safe", Tickets: []int{1}}, {ID: "r1", State: checks.Red, Tickets: []int{1}}}, Off: "No boxes."}}
	var goes struct {
		board.Sheet
		Round checks.Round
	}
	rec := httptest.NewRecorder()
	h.phone().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/teams/shop/tickets/1", nil))
	if err := json.Unmarshal(rec.Body.Bytes(), &goes); err != nil || goes.Round.ID != "r2" || goes.Card.Now[ledger.Safe] != "runs" || !slices.Contains(goes.Steps, ledger.Checked) || slices.Contains(goes.Steps, ledger.Tried) {
		t.Errorf("while its checks are at work: %d %s", rec.Code, rec.Body)
	}
}

// The board of a project goes by its name: the same table as the page has, to those alone who may see the project, and no
// address in the question leads to another repository (docs/adr/0089).
func TestTheBoardGoesByTheNameOfItsProject(t *testing.T) {
	h := theTwo(t, "link")
	h.apart = true
	h.can.Store(true)
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	git, other := boardtest.New(t, "github"), boardtest.New(t, "gitea")
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	if err := runtime.SaveGitProviders(h.rt.StateDir(), []*runtime.GitProvider{{ID: "1", Kind: "github", RepoURL: git.URL, Token: git.Token}, {ID: "2", Kind: "gitea", RepoURL: other.URL, Token: other.Token}}); err != nil {
		t.Fatal(err)
	}
	h.starts("", "shop", "ann", map[string]any{"roles": []string{"tech-lead"}, "goal": "Sell socks"})
	h.starts(h.graceID, "bakery", "cat", map[string]any{"roles": []string{"tech-lead"}, "goal": "Bake rolls", "cwd": filepath.Join(h.repos, "b")})
	git.Add(boardtest.Issue{Title: "Socks", Text: "Proven when: somebody wears them", Labels: []string{"points/5"}})
	other.Add(boardtest.Issue{Title: "The secret of the bank"})
	phone := func(person, path string, code int) string {
		t.Helper()
		w, r := httptest.NewRecorder(), httptest.NewRequest("GET", "/api/v1"+path, nil)
		h.person.whatAPhoneAsks().ServeHTTP(w, r.WithContext(h.person.inNameOf(r.Context(), person)))
		if w.Code != code || strings.Contains(w.Body.String(), "bank") {
			t.Errorf("%s: %d %.300s, and not %d", path, w.Code, w.Body, code)
		}
		return w.Body.String()
	}
	titles := func(text string) (all []string) {
		t.Helper()
		var table board.Table
		if err := json.Unmarshal([]byte(text), &table); err != nil || table.Repo != git.Repo() || table.Backlog.Tickets != len(table.Cards) {
			t.Fatalf("%v: %.300s", err, text)
		}
		for _, c := range table.Cards {
			all = append(all, fmt.Sprint(c.Number, c.Title, c.Points, c.Column, c.When))
		}
		return all
	}
	its := titles(answer(t, h.person, h.ada(), "GET", "/api/v1/kanban?repo="+url.QueryEscape(git.Repo()), "", 200, nil).Body.String())
	if len(its) != 1 || !strings.Contains(its[0], "Socks") {
		t.Fatalf("the page has %q", its)
	}
	for _, path := range []string{"/teams/shop/board", "/teams/shop/board?all=1", "/teams/shop/board?repo=" + url.QueryEscape(other.Repo())} {
		if is := titles(phone("", path, 200)); !slices.Equal(is, its) {
			t.Errorf("%s: a phone has %q, and the page %q", path, is, its)
		}
		if is := titles(answer(t, h.person, h.ada(), "GET", "/api/v1"+path, "", 200, nil).Body.String()); !slices.Equal(is, its) {
			t.Errorf("%s: the page has %q by the name, and %q by the address", path, is, its)
		}
	}
	// Who is not in the project hears what they hear of one that never was, also with its address.
	never := strings.ReplaceAll(phone(h.graceID, "/teams/never/board", 404), "never", "shop")
	for _, path := range []string{"/teams/shop/board", "/teams/shop/board?repo=" + url.QueryEscape(git.Repo())} {
		if is := phone(h.graceID, path, 404); is != never {
			t.Errorf("%s: Grace hears %s, and of one that never was %s", path, is, never)
		}
		answer(t, h.person, h.grace(), "GET", "/api/v1"+path, "", 404, nil)
	}
	if is := phone(h.graceID, "/teams/bakery/board", 200); !strings.Contains(is, `"repo":""`) {
		t.Errorf("a project without a repository: %s", is)
	}
}

// The log says of a person only that it was one (docs/adr/0032). With several of them the page may not say "you" to
// each about what one of them has seen, also not when that one has left.
func TestATicketSaysThatSeveralPeopleAreHere(t *testing.T) {
	h := theTwo(t, "link")
	git := boardtest.New(t, "github")
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.asked("ann", "shop", "tech-lead")
	if err := runtime.SaveGitProviders(h.rt.StateDir(), []*runtime.GitProvider{{ID: "1", Kind: "github", RepoURL: git.URL, Token: git.Token, CommitName: "Ada"}}); err != nil {
		t.Fatal(err)
	}
	git.Add(boardtest.Issue{Title: "Socks", Text: "Proven when: somebody wears them", Labels: []string{"points/5", "status/uat"}})
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	answer(t, h.person, h.grace(), "POST", "/api/v1/kanban/move", `{"repo":"`+git.Repo()+`","number":1,"to":"proven","said":"I wear them."}`, 200, nil)
	sees := func(when, token string) {
		t.Helper()
		var is struct {
			Several bool
			Proofs  []board.Proof
		}
		answer(t, h.person, token, "GET", "/api/v1/teams/shop/tickets/1", "", 200, &is)
		if !is.Several || len(is.Proofs) != 1 || !is.Proofs[0].By.Person {
			t.Errorf("%s: %+v", when, is)
		}
	}
	sees("Ada reads what Grace has seen", h.ada())
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, "", 200, nil)
	sees("Grace has left", h.ada())
}
