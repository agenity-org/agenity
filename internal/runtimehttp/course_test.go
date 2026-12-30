package runtimehttp

import (
	"bufio"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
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
	s.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.TicketHolders)
	got := asks("?zone=UTC")
	if len(got.Days) != 4 {
		t.Fatalf("the days: %+v", got)
	}
	if len(got.Cards) != 2 || got.Cards[0].Title != "Shoes" || got.Cards[0].Number != 2 || got.Cards[0].URL == "" || got.Server == "" {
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
