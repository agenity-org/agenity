package runtimehttp

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The page gets the project at each moment and on each day as it was: a ticket that was done
// yesterday is still left on the day before.
func TestTheDaysOfAProject(t *testing.T) {
	h := newAboveAll(t)
	s := h.person
	git := boardtest.New(t, "github")
	now := time.Now()
	at := now
	git.Clock = func() time.Time { return at }
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.begins("shop", "ann", "sell socks")
	if err := runtime.SaveGitProviders(h.rt.StateDir(), []*runtime.GitProvider{{ID: "1", Kind: "github", RepoURL: git.URL, Token: git.Token, CommitName: "Ada"}}); err != nil {
		t.Fatal(err)
	}
	at = now.Add(-72 * time.Hour)
	git.Add(boardtest.Issue{Title: "Socks", Labels: []string{"points/5", "type/feature"}})
	git.Add(boardtest.Issue{Title: "Shoes", Labels: []string{"points/3", "type/bug"}})
	at = now.Add(-24 * time.Hour)
	git.Edit(1, func(i *boardtest.Issue) { i.Closed = true })

	type answer struct {
		Repo, Server, Error string
		Cards               []card
		Days                []ledger.Day
		Course              struct {
			At    []int64
			Lines map[string][]int
			Ways  [][]int
		}
		Estimated  bool
		FromBefore int `json:"from_before"`
	}
	asks := func(zone string) (got answer) {
		t.Helper()
		rec := call(t, s, http.MethodGet, "/api/v1/teams/shop/course"+zone, "")
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Error != "" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return got
	}
	if got := asks(""); got.Days != nil || got.Repo == "" {
		t.Errorf("nobody keeps a log, and there are days: %+v", got)
	}
	s.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	got := asks("?zone=UTC")
	if len(got.Days) != 4 {
		t.Fatalf("the days: %+v", got)
	}
	if len(got.Cards) != 2 || got.Cards[1].Title != "Shoes" || got.Cards[1].Number != 2 || got.Cards[1].URL == "" || got.Server == "" {
		t.Errorf("what a person reads of them: %+v", got)
	}
	left := 0
	for _, by := range got.Course.Lines["left"] {
		left += by
	}
	if left != 3 || len(got.Course.Ways) != 2 || len(got.Course.At) < 3 {
		t.Errorf("each moment: %+v", got.Course)
	}
	// An older phone counts from the tickets, and gets them as before.
	var older struct {
		Tickets []struct {
			Points int
			Closed *time.Time `json:"closed_at"`
		}
	}
	rec := call(t, s, http.MethodGet, "/api/v1/teams/shop/progress", "")
	if err := json.Unmarshal(rec.Body.Bytes(), &older); err != nil || len(older.Tickets) != 2 || older.Tickets[0].Points != 3 || older.Tickets[1].Closed == nil {
		t.Errorf("%s", rec.Body)
	}
	for n, want := range []struct{ scope, left, new int }{{8, 8, 0}, {8, 8, 0}, {8, 3, 5}, {8, 3, 5}} {
		if d := got.Days[n]; d.Scope != want.scope || d.Left != want.left || d.New != want.new {
			t.Errorf("day %d: %+v, and not %+v", n+1, d, want)
		}
	}
	if moves := got.Days[2].Moves; len(moves) != 1 || moves[0] != (ledger.Move{Ticket: 1, Cause: ledger.Proven, Proven: 5}) || got.FromBefore != 5 || got.Estimated {
		t.Errorf("what moved: %+v, %+v", moves, got)
	}
	if last := got.Days[3].Day; last != now.UTC().Format(time.DateOnly) && last != time.Now().UTC().Format(time.DateOnly) {
		t.Errorf("the last day is %s", last)
	}

	// A day ends where the person is.
	east, err := time.LoadLocation("Pacific/Kiritimati") // 14 hours ahead
	if err != nil {
		t.Skip(err)
	}
	days := asks("?zone=Pacific/Kiritimati").Days
	if last := days[len(days)-1].Day; last != time.Now().In(east).Format(time.DateOnly) {
		t.Errorf("the last day there is %s", last)
	}
}

// It is packed for who can read that, and not sent again to who has it.
func TestALongAnswerIsPacked(t *testing.T) {
	long := map[string]string{"words": strings.Repeat("the same again ", 1000)}
	asks := func(headers ...string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for i := 0; i < len(headers); i += 2 {
			r.Header.Set(headers[i], headers[i+1])
		}
		rec := httptest.NewRecorder()
		writePacked(rec, r, long)
		return rec
	}
	plain := asks()
	if plain.Header().Get("Content-Encoding") != "" || plain.Body.Len() < 15_000 {
		t.Errorf("a phone on its line cannot unpack it: %v", plain.Header())
	}
	packed := asks("Accept-Encoding", "gzip, deflate, br")
	if packed.Header().Get("Content-Encoding") != "gzip" || packed.Body.Len() > 1000 {
		t.Errorf("%d bytes, %v", packed.Body.Len(), packed.Header())
	}
	z, err := gzip.NewReader(packed.Body)
	if err != nil {
		t.Fatal(err)
	}
	if text, err := io.ReadAll(z); err != nil || string(text) != plain.Body.String() {
		t.Errorf("it is another text: %v", err)
	}
	is := plain.Header().Get("ETag")
	for _, has := range []string{is, "W/" + is} {
		if again := asks("If-None-Match", has); again.Code != http.StatusNotModified || again.Body.Len() != 0 {
			t.Errorf("%s: %d, %d bytes", has, again.Code, again.Body.Len())
		}
	}
	long["words"] += "."
	if other := asks("If-None-Match", is); other.Code != http.StatusOK {
		t.Errorf("another text, and %d", other.Code)
	}
}

// An open page hears that there is news, and does not have to ask again and again.
func TestAnOpenPageHearsOfNews(t *testing.T) {
	s, _, _ := bareServer(t)
	s.Scribe = board.NewScribe(t.TempDir(), someLog(t), nil)
	at := httptest.NewServer(s.Handler())
	defer at.Close()
	r, err := http.NewRequest(http.MethodGet, at.URL+"/api/v1/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	answer, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = answer.Body.Close() }()
	heard := make(chan struct{})
	go func() {
		for lines := bufio.NewScanner(answer.Body); lines.Scan(); {
			if lines.Text() == "event: course" {
				close(heard)
				return
			}
		}
	}()
	e := ledger.Event{ID: "1", At: time.Now(), Project: "https://git.example.org/ada/app", From: ledger.Own, Kind: ledger.LimitReached}
	for deadline := time.After(10 * time.Second); ; {
		if err := s.Scribe.Log().Append(t.Context(), e); err != nil {
			t.Fatal(err)
		}
		select {
		case <-heard:
			return
		case <-deadline:
			t.Fatal("nobody told the page")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// An open page asks after each news. It gets what is new since the last time, and all of it when what it has is not true any more.
func TestAPageGetsWhatIsNew(t *testing.T) {
	h, git, _ := aShop(t)
	h.person.steps = func() map[string]bool { return map[string]bool{"ann": true, "bob": true} }
	type answer struct {
		Mark, After string
		Cards       []card
		Alone       []alone
		Models      map[string]string
		Days        []ledger.Day
		Course      struct {
			At   []int64
			Ways [][]int
		}
		Scores *struct {
			Now   []ledger.Axis
			Days  []json.RawMessage
			Rules []ledger.Rules
		}
		tag  string
		size int
	}
	asks := func(since, tag string) (got answer) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/v1/teams/shop/course?zone=UTC&since="+url.QueryEscape(since), nil)
		r.Header.Set("If-None-Match", tag)
		rec := httptest.NewRecorder()
		h.person.Handler().ServeHTTP(rec, r)
		got.tag, got.size = rec.Header().Get("ETag"), rec.Body.Len()
		if rec.Code == http.StatusNotModified && got.size == 0 {
			got.After = "the same"
		} else if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Mark == "" {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return got
	}
	happens := func(ticket int, kind ledger.Kind, by ledger.By, d ledger.Data) {
		t.Helper()
		e := ledger.Event{ID: ledger.NewID(), Project: runtime.RepoAddress(git.Repo()), Ticket: ticket, Kind: kind, By: by, At: time.Now(), From: ledger.Own, Data: d}
		if err := h.person.Scribe.Log().Append(t.Context(), e); err != nil {
			t.Fatal(err)
		}
	}
	reads := func() {
		t.Helper()
		if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
			t.Fatal(err)
		}
	}
	asks("", "")
	reads()
	all := asks("", "")
	if all.After != "" || len(all.Cards) != 3 || len(all.Course.Ways) != 3 || len(all.Days) != 4 {
		t.Fatalf("all of it: %+v", all)
	}
	if s := all.Scores; s == nil || len(s.Now) != 7 || len(s.Days) != 3 || len(s.Rules) != 1 || s.Now[0].Score == nil {
		t.Fatalf("and all scores: %+v", s)
	}
	if again := asks(all.Mark, all.tag); again.After != "the same" {
		t.Errorf("nothing is new: %+v", again)
	}
	if again := asks(all.Mark, ""); again.After != all.Mark || again.Mark != all.Mark || again.tag != all.tag || len(again.Course.At) != 0 || len(again.Course.Ways) != 0 || len(again.Cards) != 0 || again.Scores != nil {
		t.Errorf("nothing is new, for a page whose proxy takes the tag away: %+v", again)
	}

	happens(3, ledger.WorkStarted, ledger.By{Agent: "eve"}, ledger.Data{})
	begun := asks(all.Mark, all.tag)
	if begun.After != all.Mark || begun.Mark == all.Mark || len(begun.Course.At) != 1 || len(begun.Course.Ways) != 1 || begun.Course.Ways[0][0] != 3 || len(begun.Cards) != 0 || len(begun.Days) != 1 || len(begun.Alone) != 1 || begun.size > 4<<10 {
		t.Errorf("one has begun, in %d bytes: %+v", begun.size, begun)
	}
	if s := begun.Scores; s == nil || len(s.Now) != 7 || len(s.Days) != 0 || s.Rules != nil || !slices.Equal(s.Now[0].Parts[0].Doing, []int{3}) {
		t.Errorf("the scores of now are other ones, and those of the days before are there: %+v", s)
	}
	if whole := asks("", begun.tag); whole.After != "the same" {
		t.Errorf("whoever has it in parts has all of it: %+v", whole)
	}
	// What moves no line is news too.
	happens(3, ledger.TokensUsed, ledger.By{Agent: "eve", Model: "claude-opus-5-5"}, ledger.Data{Activity: ledger.Build, Out: 5})
	happens(3, ledger.ProofPassed, ledger.By{Person: true}, ledger.Data{How: "seen"})
	if cost := asks(begun.Mark, begun.tag); cost.After != begun.Mark || cost.Models["claude-opus-5-5"] != runtime.ShownModel("claude-opus-5-5") {
		t.Errorf("tokens were used: %+v", cost)
	}
	git.Add(boardtest.Issue{Title: "Bread", Labels: []string{"points/2"}})
	reads()
	more := asks(begun.Mark, begun.tag)
	if more.After != begun.Mark || len(more.Cards) != 1 || more.Cards[0].Title != "Bread" {
		t.Errorf("a new ticket: %+v", more)
	}

	git.Edit(2, func(i *boardtest.Issue) { i.Title = "Page for orders" })
	reads()
	if other := asks(more.Mark, more.tag); other.After != "" || len(other.Cards) != 4 || other.Cards[1].Title != "Page for orders" || len(other.Days) != 4 {
		t.Errorf("a ticket has another title: %+v", other)
	}
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), h.person.Scribe.Log(), h.rt.Holding)
	if after := asks(more.Mark, more.tag); after.After != "" || len(after.Days) != 4 || after.Scores == nil || len(after.Scores.Days) != 3 {
		t.Errorf("Agenity has begun again: %+v", after)
	}
	for _, none := range []string{"x", "_", "______", "a_-1_b_c_d_e_1", "a_9_b_c_d_e_1", "a_1_b_c_d_e_f", strings.Split(more.Mark, "_")[0] + "_9_x_y_z_d_1", strings.Split(more.Mark, "_")[0] + "_-1_x_y_z_d_1"} {
		if got := asks(none, ""); got.After != "" || len(got.Days) != 4 {
			t.Errorf("%q is no mark: %+v", none, got)
		}
	}
}
