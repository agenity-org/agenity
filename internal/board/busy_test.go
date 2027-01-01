package board

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// In an hour in which many tickets were changed, whoever proves one does not wait for the history of all of them. Gitea is
// asked for that of one ticket after the other, so "It works" took half a minute.
func TestABusyHourHoldsUpNobody(t *testing.T) {
	h := boardtest.New(t, "gitea")
	now := time.Now().Add(-30 * time.Minute)
	var mu sync.Mutex
	h.Clock = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	const many = 120
	for n := range many {
		h.Add(boardtest.Issue{Title: fmt.Sprint("Bread ", n), Labels: []string{"points/3"}})
		h.Edit(n+1, func(i *boardtest.Issue) { i.Labels = append(i.Labels, "status/in-progress") })
	}
	s := scribe(t, h, nil)
	asks := func(what string, most int, do func() error) {
		t.Helper()
		before := h.Requests()
		if err := do(); err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		n := h.Requests() - before
		t.Logf("%s: %d requests", what, n)
		if n > most {
			t.Errorf("%s asks the server %d times", what, n)
		}
	}
	reads := func() error { return s.Read(t.Context(), h.Repo()) }
	works := func(number int) error {
		_, err := s.Prove(t.Context(), h.Repo(), Looked{Number: number, By: ledger.By{Person: true}, Passed: true, Sign: func(w string) string { return w }})
		return err
	}
	asks("the first time", 5*many, reads)
	asks("one proof", 20, func() error { return works(1) })

	// Some minutes go by. Until then each reading asks for each history once more, see settles, also the one that comes by
	// itself a moment after a proof: on a slow computer it falls into the next count.
	k := s.of(runtime.RepoAddress(h.Repo()))
	k.reading.Lock()
	for n, m := range k.marks {
		m.first = m.first.Add(-settles)
		k.marks[n] = m
	}
	k.reading.Unlock()

	// Many at once do not wait in a line for each other.
	asks("twenty proofs at the same time", 20*20, func() error {
		all := make(chan error, 20)
		for n := range 20 {
			go func() { all <- works(n + 2) }()
		}
		var first error
		for range 20 {
			if err := <-all; err != nil {
				first = err
			}
		}
		return first
	})

	// And nothing that happened is missed: neither right now, nor what is over at once and shows nothing of itself.
	mu.Lock()
	now = time.Now().Add(-10 * time.Minute)
	mu.Unlock()
	h.Edit(90, func(i *boardtest.Issue) { i.Labels = []string{"points/5", "status/in-progress"} })
	if err := reads(); err != nil {
		t.Fatal(err)
	}
	h.Edit(90, func(i *boardtest.Issue) { i.Labels = []string{"points/8", "status/in-progress"} })
	mu.Lock()
	now = now.Add(time.Second)
	mu.Unlock()
	h.Edit(90, func(i *boardtest.Issue) { i.Labels = []string{"points/5", "status/in-progress"} })
	if err := reads(); err != nil {
		t.Fatal(err)
	}
	events, err := s.log.Read(t.Context(), runtime.RepoAddress(h.Repo()), time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for _, e := range events {
		if e.Ticket == 90 && e.Kind == ledger.TicketSized && e.Data.Points > 0 {
			sizes = append(sizes, e.Data.Points)
		}
	}
	if fmt.Sprint(sizes) != "[3 5 8 5]" {
		t.Errorf("the sizes of the ticket were %v", sizes)
	}
}
