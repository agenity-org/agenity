package board

import (
	"context"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// What somebody does here is in the log soon, and the page gets it when it asks.
func TestTheLogHearsOfItSoon(t *testing.T) {
	h := boardtest.New(t, "gitea")
	h.Clock = time.Now
	h.Add(boardtest.Issue{Labels: []string{"points/3"}})
	s := scribe(t, h, nil)
	state, err := s.State(context.Background(), h.Repo(), time.Now())
	if err != nil || len(state.Days) != 1 || state.Days[0].Left != 3 {
		t.Fatalf("the first answer: %+v, %v", state, err)
	}
	asked := h.Requests()
	if state, _ = s.State(context.Background(), h.Repo(), time.Now()); h.Requests() != asked || state.Days[0].Left != 3 {
		t.Errorf("the server was asked again at once, or the answer is another one: %+v", state.Days)
	}
	h.Edit(1, func(i *boardtest.Issue) { i.Closed = true })
	s.Did(h.Repo(), ledger.Event{Ticket: 1, Kind: ledger.ProofPassed, By: ledger.By{Agent: "ada"}})
	for deadline := time.Now().Add(20 * time.Second); len(s.all()) < 3; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("nobody looked at the server")
		}
	}
	if state, _ = s.State(context.Background(), h.Repo(), time.Now()); state.Days[0].Left != 0 || state.Days[0].Proven != 3 || state.FromBefore != 3 {
		t.Errorf("after it was closed: %+v", state)
	}
	if state, err := (*Scribe)(nil).State(context.Background(), h.Repo(), time.Now()); err != nil || state.Days != nil {
		t.Errorf("where nobody keeps a log: %+v, %v", state, err)
	}
}
