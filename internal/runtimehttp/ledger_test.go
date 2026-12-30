package runtimehttp

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
)

func someLog(t *testing.T) ledger.Log {
	t.Helper()
	store, err := sqlite.NewStore(context.Background(), filepath.Join(t.TempDir(), "log.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	return ledger.Open(store.Ledger())
}

// On the Board a person moves the tickets, also those that an agent has. Under Done one is handed in
// and closed.
func TestTheLogKnowsWhoMovedATicketOnTheBoard(t *testing.T) {
	s, _, state := bareServer(t)
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	h.Add(boardtest.Issue{Title: "The door does not open"})
	if rec := saveAccount(t, s, "gitea", h.URL, h.Token); rec.Code >= 300 {
		t.Fatalf("the account: %d %s", rec.Code, rec.Body)
	}
	log := someLog(t)
	s.Scribe = board.NewScribe(state, log, func(string) map[int]string { return map[int]string{1: "ada"} })
	for _, label := range []string{board.Columns[1].Label, board.Done.Label, board.Columns[1].Label} {
		if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", fmt.Sprintf(`{"repo":%q,"issue_number":1,"status_label":%q}`, h.Repo(), label)); rec.Code != http.StatusOK {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
	}
	if err := s.Scribe.Read(t.Context(), h.Repo()); err != nil {
		t.Fatal(err)
	}
	events, err := log.Read(t.Context(), h.Repo(), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		got = append(got, fmt.Sprintf("%s by %q, a person: %v", e.Kind, e.By.Agent, e.By.Person))
	}
	slices.Sort(got)
	want := []string{`proof.passed by "", a person: true`, `ticket.created by "", a person: true`, `ticket.reopened by "", a person: true`,
		`work.started by "", a person: true`, `work.started by "", a person: true`, `work.submitted by "", a person: true`}
	if !slices.Equal(got, want) {
		t.Errorf("the log has\n%s\nand not\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
