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

// On the board a person moves the tickets, also those that an agent has. What they put under Proven
// is proven by them and closed, and what they take from there is open again.
func TestTheLogKnowsWhoMovedATicketOnTheBoard(t *testing.T) {
	s, _, state := bareServer(t)
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	h.Add(boardtest.Issue{Title: "The door does not open"})
	if rec := saveAccount(t, s, "gitea", h.URL, h.Token); rec.Code >= 300 {
		t.Fatalf("the account: %d %s", rec.Code, rec.Body)
	}
	log := someLog(t)
	s.Scribe = board.NewScribe(state, log, func(string) map[int]ledger.By { return map[int]ledger.By{1: {Agent: "ada"}} })
	for _, to := range []string{ledger.InWork, ledger.Proven, ledger.InWork} {
		if rec := call(t, s, http.MethodPost, "/api/v1/kanban/move", fmt.Sprintf(`{"repo":%q,"number":1,"to":%q}`, h.Repo(), to)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"column":"`+to+`"`) {
			t.Fatalf("to %s: %d %s", to, rec.Code, rec.Body)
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
		if e.Ticket > 0 && e.Kind != ledger.WorkLaidDown {
			got = append(got, fmt.Sprintf("%s by %q, a person: %v %s", e.Kind, e.By.Agent, e.By.Person, e.Data.How))
		}
	}
	slices.Sort(got)
	got = slices.Compact(got) // what is done here says Agenity and says the server
	want := []string{`proof.passed by "", a person: true closed`, `proof.passed by "", a person: true person`, `ticket.created by "", a person: true `,
		`ticket.reopened by "", a person: true `, `work.handed_over by "", a person: false `, `work.started by "", a person: true `} // ada has it, so she works at it
	if !slices.Equal(got, want) {
		t.Errorf("the log has\n%s\nand not\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
