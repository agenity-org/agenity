package runtimehttp

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Beside what the tickets are now, the page gets each day as it was: a ticket that was done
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
		Tickets []struct{ Points int }
		Error   string
		Series  *ledger.State
	}
	asks := func(zone string) (got answer) {
		t.Helper()
		rec := call(t, s, http.MethodGet, "/api/v1/teams/shop/progress"+zone, "")
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Error != "" || len(got.Tickets) != 2 {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		return got
	}
	if got := asks(""); got.Series != nil {
		t.Errorf("nobody keeps a log, and there are days: %+v", got.Series)
	}
	s.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.TicketHolders)
	got := asks("?zone=UTC").Series
	if got == nil || len(got.Days) != 4 {
		t.Fatalf("the days: %+v", got)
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
	days := asks("?zone=Pacific/Kiritimati").Series.Days
	if last := days[len(days)-1].Day; last != time.Now().In(east).Format(time.DateOnly) {
		t.Errorf("the last day there is %s", last)
	}
}
