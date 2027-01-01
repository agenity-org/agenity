package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

func saveAccount(t *testing.T, s *Server, kind, address, token string) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"kind": kind, "repo_url": address, "token": token})
	return call(t, s, http.MethodPost, "/api/v1/git-providers", string(body))
}

func said(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var answer struct{ Error string }
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Errorf("not JSON: %s", rec.Body)
	}
	return answer.Error
}

var allServers = map[string]string{"github": "GitHub", "gitlab": "GitLab", "gitea": "Gitea"}

// aBoard is a server with the board of a repository, whose clock is ahead: it counts in seconds.
func aBoard(t *testing.T, kind string) (*Server, *boardtest.Host) {
	t.Helper()
	s, _, state := bareServer(t)
	t.Setenv("GITHUB_TOKEN", "")
	h := boardtest.New(t, kind)
	h.Token, h.Clock = leak, func() time.Time { return time.Now().Add(2 * time.Second) }
	s.Scribe = board.NewScribe(state, someLog(t), func(string) map[int]ledger.By { return nil })
	return s, h
}

func tableOf(t *testing.T, s *Server, h *boardtest.Host) (table board.Table, rec *httptest.ResponseRecorder) {
	t.Helper()
	rec = call(t, s, http.MethodGet, "/api/v1/kanban?repo="+url.QueryEscape(h.Repo()+".git"), "")
	if err := json.Unmarshal(rec.Body.Bytes(), &table); err != nil {
		t.Fatal(err)
	}
	return table, rec
}

// lies is where each card is, by its number, and what the columns count.
func lies(table board.Table) (cards, sums string) {
	var at, all []string
	for _, c := range slices.Backward(table.Cards) {
		at = append(at, fmt.Sprint(c.Number, " ", c.Column))
	}
	for _, c := range table.Columns {
		if c.Tickets > 0 {
			sum := fmt.Sprintf("%s %d of %d", c.ID, c.Points, c.Tickets)
			if c.Unsized > 0 { // and nobody reads a number for those
				sum += fmt.Sprintf(" -%d", c.Unsized)
			}
			all = append(all, sum)
		}
	}
	return strings.Join(at, ", "), strings.Join(all, ", ")
}

// itStands holds the ticket 1 after red rounds.
type itStands struct {
	someRounds
	went *[]string
}

func (i itStands) Stands(string) map[int]board.Held {
	return map[int]board.Held{1: {Reds: 3, By: "lead"}}
}

// What waits for a place says so on its card, until somebody lets it begin.
func TestATicketWaitsForItsPlaceOnlyBeforeItBegins(t *testing.T) {
	s := &Server{Rounds: itWaits{}}
	for column, waits := range map[string]bool{ledger.Wishes: true, ledger.Ready: true, ledger.InWork: false, ledger.Proven: false, ledger.Parked: false} {
		card := &board.Card{Column: column}
		card.Number = 1
		s.standsStill("https://git.example.org/ada/shop", card)
		if (card.Held != nil) != waits {
			t.Errorf("under %s: %+v", column, card.Held)
		}
	}
}

type itWaits struct{ someRounds }

func (itWaits) Shut(repo string) []checks.Shut {
	if repo != runtime.RepoAddress(repo) { // the delivery knows each project by this one
		return nil
	}
	return []checks.Shut{{Place: "internal/door", Anew: 9, Share: 48, By: []int{2, 3}}}
}

func (itWaits) Stands(string) map[int]board.Held {
	return map[int]board.Held{1: {Place: "internal/door", Anew: 9}}
}

func (i itStands) GoesOn(_ context.Context, repo, of, by string, person bool, why, to string) error {
	*i.went = append(*i.went, fmt.Sprint(of, " ", by, " ", person, " ", why, to))
	return nil
}

// A ticket that stands still says so on its card, and where the person puts it is their word: it goes on, but not where they put
// it aside.
func TestAMoveOfThePersonLetsATicketGoOn(t *testing.T) {
	s, h := aBoard(t, "github")
	h.Add(boardtest.Issue{Title: "Seats", Labels: []string{"status/in-progress"}})
	if rec := saveAccount(t, s, "github", h.URL, leak); rec.Code >= 300 {
		t.Fatal(rec.Body)
	}
	if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
		t.Fatal(err)
	}
	var went []string
	s.Rounds = itStands{someRounds{t.TempDir()}, &went}
	if got, _ := tableOf(t, s, h); len(got.Cards) != 1 || got.Cards[0].Held == nil || *got.Cards[0].Held != (board.Held{Reds: 3, By: "lead"}) {
		t.Errorf("its card: %+v", got.Cards)
	}
	for _, to := range []string{ledger.Parked, ledger.InWork} {
		if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", fmt.Sprintf(`{"repo":%q,"number":1,"to":%q}`, h.Repo(), to)); rec.Code != http.StatusOK {
			t.Fatalf("to %s: %d %s", to, rec.Code, rec.Body)
		}
		if got, _ := tableOf(t, s, h); to == ledger.Parked && got.Cards[0].Held != nil {
			t.Error("nobody waits for what is put aside")
		}
	}
	if want := []string{"1 the person true I have moved it on the Board."}; !slices.Equal(went, want) {
		t.Errorf("%q", went)
	}
}

// The board shows and moves the tickets with the account that the person has connected. The answer
// has one form, whatever the server is.
func TestTheBoardAsksWithTheConnectedAccount(t *testing.T) {
	for kind, name := range allServers {
		t.Run(kind, func(t *testing.T) {
			s, h := aBoard(t, kind)
			h.Add(boardtest.Issue{Title: "The door does not open", Text: "Proven when: it opens", Labels: []string{"status/in-progress", "type/bug", "points/5", "front"}})

			// Without an account the person reads what to connect.
			_, rec := tableOf(t, s, h)
			if words := said(t, rec); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(words, "connect your account at 127.0.0.1:") {
				t.Errorf("without an account: %d %s", rec.Code, words)
			}
			if rec := saveAccount(t, s, kind, h.URL, leak); rec.Code >= 300 {
				t.Fatalf("the account: %d %s", rec.Code, rec.Body)
			}
			if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil { // else it is asked in a while
				t.Fatal(err)
			}

			got, rec := tableOf(t, s, h)
			if rec.Code != http.StatusOK || len(got.Cards) != 1 || !strings.HasPrefix(got.Server, name+" at 127.0.0.1:") || got.AsOf.IsZero() {
				t.Fatalf("the board: %d %s", rec.Code, rec.Body)
			}
			if c := got.Cards[0]; c.Title != "The door does not open" || c.Column != ledger.InWork || c.Type != "bug" || c.Points != 5 || !c.Named || len(c.Labels) != 1 || c.Labels[0].Name != "front" {
				t.Errorf("a card: %+v", c)
			}
			if strings.Contains(rec.Body.String(), "it opens") {
				t.Error("the board has the text of a ticket, which can be long")
			}

			// A page that was opened before the update names a label.
			move := `{"repo":"` + h.Repo() + `","issue_number":1,"status_label":"status/parked","remove_labels":["status/uat"]}`
			if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", move); rec.Code != http.StatusOK || !slices.Contains(h.See(1).Labels, "status/parked") {
				t.Errorf("a move: %d %s, %q", rec.Code, rec.Body, h.See(1).Labels)
			}
			back := `{"repo":"` + h.Repo() + `","issue_number":1,"status_label":null}`
			if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", back); rec.Code != http.StatusOK || !slices.Equal(h.See(1).Labels, []string{"type/bug", "points/5", "front"}) {
				t.Errorf("back: %d %s, %q", rec.Code, rec.Body, h.See(1).Labels)
			}

			// The page never gets a 401, at which it asks a person to sign in to Agenity again, nor
			// the server's own words. What the board knew before stays on it.
			h.Fail(http.StatusUnauthorized)
			rec = call(t, s, http.MethodPost, "/api/v1/kanban/move", move)
			if words := said(t, rec); rec.Code != http.StatusUnprocessableEntity || !strings.HasPrefix(words, name+" at ") || !strings.Contains(words, "does not accept the stored token any more") {
				t.Errorf("a token that has ended: %d %s", rec.Code, words)
			}
			if got, rec := tableOf(t, s, h); rec.Code != http.StatusOK || len(got.Cards) != 1 || !strings.Contains(got.Said, "does not accept the stored token any more") {
				t.Errorf("the board then: %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// The person has the last word about where a ticket stands, and the board adds up its columns.
func TestThePersonPutsATicketWhereItBelongs(t *testing.T) {
	for kind := range allServers {
		t.Run(kind, func(t *testing.T) {
			s, h := aBoard(t, kind)
			if rec := saveAccount(t, s, kind, h.URL, leak); rec.Code >= 300 {
				t.Fatalf("the account: %d %s", rec.Code, rec.Body)
			}
			if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil { // so proofs have begun
				t.Fatal(err)
			}
			good := "Proven when: it opens"
			h.Add(boardtest.Issue{Title: "closed, and nobody has seen it", Closed: true, Text: good, Labels: []string{"points/8"}})
			h.Add(boardtest.Issue{Title: "called done", Labels: []string{"status/completed", "points/3"}})
			h.Add(boardtest.Issue{Title: "at work", Labels: []string{"status/in-progress", "points/5"}})
			h.Add(boardtest.Issue{Title: "ready", Text: good, Labels: []string{"points/1"}})
			h.Add(boardtest.Issue{Title: "a wish"})
			read := func() {
				t.Helper()
				if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
					t.Fatal(err)
				}
			}
			read()
			shows := func(when, want, sums string) {
				t.Helper()
				for _, how := range []string{"at once", "after the next reading"} {
					table, _ := tableOf(t, s, h)
					if cards, all := lies(table); cards != want || all != sums {
						t.Errorf("%s, %s, the board shows\n%s; %s\nand not\n%s; %s", when, how, cards, all, want, sums)
					}
					read()
				}
			}
			shows("at first", "1 built, 2 built, 3 work, 4 ready, 5 wishes", "wishes 0 of 1 -1, ready 1 of 1, work 5 of 1, built 11 of 2")

			put := func(number int, to, words, lies string, closed bool) {
				t.Helper()
				body, _ := json.Marshal(map[string]any{"repo": h.Repo(), "number": number, "to": to, "said": words})
				rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", string(body))
				if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"column":"`+lies+`"`) || h.See(number).Closed != closed {
					t.Errorf("#%d to %s: %d %s, closed %v", number, to, rec.Code, rec.Body, h.See(number).Closed)
				}
			}
			put(1, ledger.Proven, "", ledger.Proven, true)
			put(2, ledger.Proven, "I walked through.", ledger.Proven, true)
			put(3, ledger.Unproven, "", ledger.Unproven, false)
			put(5, ledger.InWork, "", ledger.InWork, false)
			shows("after some moves", "1 proven, 2 proven, 3 built, 4 ready, 5 work", "ready 1 of 1, work 0 of 1 -1, built 5 of 1, proven 11 of 2")
			if one, two := h.See(1).Comments, h.See(2).Comments; len(one) != 0 || !slices.Equal(two, []string{"**Proven.** I walked through."}) {
				t.Errorf("the comments: %q, %q", one, two)
			}

			put(1, ledger.InWork, "It does not open.", ledger.InWork, false)
			put(2, ledger.Ready, "", ledger.Wishes, false) // it does not say when it is proven
			put(3, ledger.InWork, "", ledger.InWork, false)
			put(4, ledger.Parked, "", ledger.Parked, false)
			put(5, ledger.Wishes, "", ledger.Wishes, false)
			shows("after they went back", "1 work, 2 wishes, 3 work, 4 parked, 5 wishes", "wishes 3 of 2 -1, work 13 of 2, parked 1 of 1")
			if c := h.See(1).Comments; !slices.Equal(c, []string{"**It does not work yet.** It does not open."}) {
				t.Errorf("the comments: %q", c)
			}
			put(4, ledger.Unproven, "", ledger.Unproven, false)
			put(1, ledger.Wishes, "", ledger.Ready, false)
			shows("at last", "1 ready, 2 wishes, 3 work, 4 built, 5 wishes", "wishes 3 of 2 -1, ready 8 of 1, work 5 of 1, built 1 of 1")

			for to, words := range map[string]string{ledger.Ready: "is a wish until it says when it is proven", "done": "There is no column", "review": "There is no column"} {
				body, _ := json.Marshal(map[string]any{"repo": h.Repo(), "number": 5, "to": to})
				if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", string(body)); rec.Code < 400 || rec.Code == http.StatusUnauthorized || !strings.Contains(said(t, rec), words) {
					t.Errorf("#5 to %s: %d %s", to, rec.Code, rec.Body)
				}
			}
		})
	}
}

// The person says how big a ticket is, on every Git server, and their word stands in its sheet.
func TestThePersonSaysHowBigATicketIs(t *testing.T) {
	for kind := range allServers {
		t.Run(kind, func(t *testing.T) {
			s, h := aBoard(t, kind)
			if rec := saveAccount(t, s, kind, h.URL, leak); rec.Code >= 300 {
				t.Fatalf("the account: %d %s", rec.Code, rec.Body)
			}
			if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil { // so proofs have begun
				t.Fatal(err)
			}
			h.Add(boardtest.Issue{Title: "The door", Text: "Proven when: it opens", Labels: []string{"front"}})
			if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
				t.Fatal(err)
			}
			says := func(points int) (int, string) {
				t.Helper()
				rec := call(t, s, http.MethodPost, "/api/v1/kanban/size", fmt.Sprintf(`{"repo":%q,"number":1,"points":%d}`, h.Repo(), points))
				return rec.Code, rec.Body.String()
			}
			for _, no := range []int{0, 4, 13, 100} {
				if code, words := says(no); code != http.StatusUnprocessableEntity || !strings.Contains(words, "The cards are 1, 2, 3, 5 and 8.") {
					t.Errorf("%d points: %d %s", no, code, words)
				}
			}
			for _, points := range []int{5, 2} {
				if code, words := says(points); code != http.StatusOK {
					t.Errorf("%d points: %d %s", points, code, words)
				}
				labels := h.See(1).Labels
				if slices.Sort(labels); !slices.Equal(labels, []string{"front", fmt.Sprintf("points/%d", points)}) {
					t.Errorf("after %d points it has the labels %q", points, labels)
				}
				if table, _ := tableOf(t, s, h); len(table.Cards) != 1 || table.Cards[0].Points != points || table.Cards[0].Column != ledger.Ready {
					t.Errorf("after %d points the board has %+v", points, table.Cards)
				}
				if is, err := s.Scribe.Sheet(t.Context(), h.Repo(), 1); err != nil || !is.Yours || is.Card.Points != points {
					t.Errorf("after %d points the sheet has %+v, %v, %v", points, is.Card, is.Yours, err)
				}
			}
			h.Fail(http.StatusUnauthorized)
			if code, words := says(3); code != http.StatusUnprocessableEntity || !strings.Contains(words, "does not accept the stored token any more") {
				t.Errorf("a token that has ended: %d %s", code, words)
			}
		})
	}
	if code := call(t, &Server{}, http.MethodGet, "/api/v1/kanban/size", "").Code; code == http.StatusOK {
		t.Error("to read is to change it")
	}
}

// What came in by a merge has no label that could tell that the person took it back.
func TestAMergedTicketGoesBack(t *testing.T) {
	s, h := aBoard(t, "github")
	if rec := saveAccount(t, s, "github", h.URL, leak); rec.Code >= 300 {
		t.Fatalf("the account: %d %s", rec.Code, rec.Body)
	}
	h.Add(boardtest.Issue{Title: "a door", Text: "Proven when: it opens", Labels: []string{"points/3", "status/in-progress"}})
	b, err := board.Open(s.rt.StateDir(), h.Repo())
	if err != nil {
		t.Fatal(err)
	}
	h.Push("ada", "ticket-1-door")
	where, err := b.Fork(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	pull, err := b.Offer(t.Context(), where, "ticket-1-door", "Oil", "Refs #1.")
	if err == nil {
		err = b.Merge(t.Context(), pull.Number, pull.Commit)
	}
	if err == nil {
		err = s.Scribe.Read(t.Context(), h.Repo())
	}
	if err != nil {
		t.Fatal(err)
	}
	for _, to := range []string{ledger.Unproven, ledger.InWork, ledger.Unproven, ledger.Ready} {
		if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", fmt.Sprintf(`{"repo":%q,"number":1,"to":%q}`, h.Repo(), to)); rec.Code != http.StatusOK {
			t.Fatalf("to %s: %d %s", to, rec.Code, rec.Body)
		}
		for range 2 {
			table, _ := tableOf(t, s, h)
			if cards, _ := lies(table); cards != "1 "+to {
				t.Errorf("put to %s it is shown in %s", to, cards)
			}
			if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// The clock of a Git server can be behind ours, or ahead. What the person did last counts all the same.
func TestTheBoardWithAnotherClock(t *testing.T) {
	for kind := range allServers {
		for _, off := range []time.Duration{-3 * time.Minute, 3 * time.Minute} {
			t.Run(fmt.Sprint(kind, off), func(t *testing.T) {
				s, h := aBoard(t, kind)
				h.Clock = func() time.Time { return time.Now().Add(off) }
				if rec := saveAccount(t, s, kind, h.URL, leak); rec.Code >= 300 {
					t.Fatalf("the account: %d %s", rec.Code, rec.Body)
				}
				h.Add(boardtest.Issue{Title: "a door", Text: "Proven when: it opens", Labels: []string{"points/3"}})
				if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
					t.Fatal(err)
				}
				for i, to := range []string{ledger.InWork, ledger.Unproven, ledger.Proven, ledger.Ready, ledger.Proven, ledger.Unproven, ledger.InWork, ledger.Proven, ledger.Parked, ledger.Unproven, ledger.Ready} {
					if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", fmt.Sprintf(`{"repo":%q,"number":1,"to":%q}`, h.Repo(), to)); rec.Code != http.StatusOK {
						t.Fatalf("%d. to %s: %d %s", i+1, to, rec.Code, rec.Body)
					}
					for _, how := range []string{"at once", "after a reading", "after another one"} {
						table, _ := tableOf(t, s, h)
						if cards, _ := lies(table); cards != "1 "+to {
							t.Errorf("%d. put to %s it is shown in %s, %s", i+1, to, cards, how)
						}
						if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
							t.Fatal(err)
						}
					}
					known, err := s.Scribe.Known(t.Context(), h.Repo(), false, time.Now())
					if err != nil {
						t.Fatal(err)
					}
					// The charts count the log alone. That a ticket says when it is proven comes there a moment later.
					if is := known.Tickets[1]; is.Place() != to && (to != ledger.Ready || is.Place() != ledger.Wishes) {
						t.Errorf("%d. put to %s the log has it in %s", i+1, to, is.Place())
					}
				}
			})
		}
	}
}
