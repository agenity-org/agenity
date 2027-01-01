package board

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/poker"
	"github.com/agenity-org/agenity/internal/runtime"
)

// earlier is a log that learned everything some time ago.
type earlier struct{ ledger.Log }

func (l earlier) Append(ctx context.Context, events ...ledger.Event) error {
	events = slices.Clone(events)
	for i := range events {
		events[i].Learned = time.Now().Add(-10 * time.Minute)
	}
	return l.Log.Append(ctx, events...)
}

// busy is a project in which so many tickets were handed in during the last hour, each with a pull request that was
// merged. The log has them.
func busy(t *testing.T, h *boardtest.Host, many int) scribed {
	t.Helper()
	now := time.Now().Add(-50 * time.Minute)
	h.Clock = func() time.Time { return now }
	s := scribe(t, h, nil)
	s.Scribe.log = earlier{s.log}
	s.read()
	step := 40 * time.Minute / time.Duration(2*many)
	for range many {
		h.Add(boardtest.Issue{Title: "The door opens", Text: "**Proven when:** a person walks through", Labels: []string{"type/story", "points/3", "status/completed"}})
		now = now.Add(step)
	}
	for n := range many {
		h.Offered(n+1, true)
		now = now.Add(step)
	}
	h.Clock = func() time.Time { return time.Now().Add(2 * time.Second) } // a server counts in seconds
	s.read()
	s.Scribe.log = s.log
	return s
}

// while keeps every reading of the whole project away until it is over. What has to wait for one does not end then.
func (s scribed) while(what string, do func()) {
	s.t.Helper()
	k := s.of(s.h.Repo())
	k.reading.Lock()
	defer k.reading.Unlock()
	over := make(chan struct{})
	go func() {
		defer close(over)
		do()
	}()
	select {
	case <-over:
	case <-time.After(time.Minute):
		s.t.Fatalf("%s: it waits for the whole project", what)
	}
}

// settled is as if the histories had been read long ago for the last time.
func (s scribed) settled() {
	k := s.of(s.h.Repo())
	k.reading.Lock()
	defer k.reading.Unlock()
	for n, m := range k.marks {
		m.first, m.read = m.first.Add(-2*settles), m.read.Add(-2*settles)
		k.marks[n] = m
	}
}

const walked = "I pressed the handle on the first page, the door turned and I stood in the next room."

func (s scribed) provesIt(number int) error {
	_, err := s.Prove(s.t.Context(), s.h.Repo(), Looked{Number: number, By: ledger.By{Agent: "eyes"}, Holder: ledger.By{Agent: "hand"}, Passed: true, Seen: walked, Link: "https://example.org", Sign: strings.TrimSpace})
	return err
}

func (s scribed) putsIt(number int, to, said string) error {
	put, err := s.Puts(s.t.Context(), s.h.Repo(), number, to, said)
	if err == nil && put.Column != to {
		err = fmt.Errorf("it lies in %q", put.Column)
	}
	return err
}

// kinds is what the log says of one ticket, from a moment on.
func (s scribed) kinds(number int, kind ledger.Kind) (all []ledger.Event) {
	for _, e := range s.all() {
		if e.Ticket == number && e.Kind == kind {
			all = append(all, e)
		}
	}
	return all
}

// To act on one ticket takes as many requests in a large project as in a small one, and nobody waits for the others.
func TestWhatIsDoneToOneTicketAsksNothingOfTheOthers(t *testing.T) {
	acts := []struct {
		what string
		most int
		do   func(s scribed) error
	}{
		{"the person is asked", 6, func(s scribed) error {
			_, err := s.AsksForProof(s.t.Context(), s.h.Repo(), 1, ledger.By{Agent: "lead"}, ledger.By{Person: true}, ledger.By{Agent: "hand"}, "whether the red is that of your shop", strings.TrimSpace)
			return err
		}},
		{"it works", 9, func(s scribed) error { return s.putsIt(1, ledger.Proven, "") }},
		{"it does not work", 12, func(s scribed) error { return s.putsIt(2, ledger.InWork, "the handle came off") }},
		{"an agent proves it", 10, func(s scribed) error { return s.provesIt(3) }},
		{"it is set aside", 11, func(s scribed) error { return s.putsIt(4, ledger.Parked, "") }},
		{"and taken up again", 11, func(s scribed) error { return s.putsIt(4, ledger.InWork, "") }},
		{"the person says its size", 11, func(s scribed) error { return s.Sizes(s.t.Context(), s.h.Repo(), 5, 8) }},
	}
	each(t, func(t *testing.T, h *boardtest.Host) {
		small, large := busy(t, h, 6), busy(t, boardtest.New(t, h.Kind), 300)
		for _, act := range acts {
			var asked [2]int
			for i, s := range []scribed{small, large} {
				s.while(act.what, func() {
					before := s.h.Requests()
					if err := act.do(s); err != nil {
						t.Errorf("%s: %v", act.what, err)
					}
					asked[i] = s.h.Requests() - before
				})
			}
			t.Logf("%s: %d requests", act.what, asked[1])
			if asked[0] != asked[1] || asked[1] > act.most {
				t.Errorf("%s: %d requests with 6 tickets and %d with 300, and at most %d are enough", act.what, asked[0], asked[1], act.most)
			}
		}
	})
}

// What somebody did to a ticket a second ago, by another program or in the browser, counts in whatever is done to it now.
func TestWhatHappenedAMomentAgoCountsForThatTicket(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		clock := time.Now().Add(-20 * time.Minute)
		h.Clock = func() time.Time { return clock }
		const in = "status/completed"
		for range 9 {
			h.Add(boardtest.Issue{Title: "The door opens", Text: "**Proven when:** a person walks through", Labels: []string{"type/story", "points/3", in}})
		}
		work := func(number int) {
			h.Edit(number, func(i *boardtest.Issue) { i.Labels = []string{"type/story", "points/3", "status/in-progress"} })
		}
		work(2)
		work(3)
		work(4)
		clock = clock.Add(time.Minute)
		pull := h.Offered(3, false)
		s := scribe(t, h, nil)
		s.read()
		for _, number := range []int{5, 9} {
			if err := s.putsIt(number, ledger.Proven, ""); err != nil {
				t.Fatal(err)
			}
		}
		s.read()
		h.Clock = func() time.Time { return time.Now().Add(2 * time.Second) }

		s.while("what happened a moment ago", func() {
			work(1)
			refused(t, s.provesIt(1), http.StatusConflict, "is not handed in yet")

			refused(t, s.provesIt(2), http.StatusConflict, "is not handed in yet")
			h.Edit(2, func(i *boardtest.Issue) { i.Labels[2] = in })
			if err := s.provesIt(2); err != nil {
				t.Errorf("handed in a moment ago: %v", err)
			}

			refused(t, s.provesIt(3), http.StatusConflict, "is still open")
			h.Merges(pull)
			if err := s.provesIt(3); err != nil {
				t.Errorf("merged a moment ago: %v", err)
			}

			h.Edit(4, func(i *boardtest.Issue) { i.Closed = true })
			if err := s.provesIt(4); err != nil {
				t.Errorf("closed a moment ago: %v", err)
			}

			h.Edit(5, func(i *boardtest.Issue) { i.Closed = false }) // it was proven
			if err := s.putsIt(5, ledger.Proven, ""); err != nil || !h.See(5).Closed {
				t.Errorf("opened again a moment ago: %v, %+v", err, h.See(5))
			}

			h.Lose(6)
			refused(t, s.provesIt(6), http.StatusNotFound, "There is no issue #6")

			if h.Kind == "github" { // the others know no reason
				h.Edit(7, func(i *boardtest.Issue) { i.Closed, i.Reason = true, "not_planned" })
				refused(t, s.putsIt(7, ledger.Proven, ""), http.StatusConflict, "Nobody wants ticket #7 any more")
			}

			// Another Agenity on the same log, a moment ago.
			h.Edit(8, func(i *boardtest.Issue) { i.Closed = true })
			if err := s.Log().Append(t.Context(), ledger.Event{ID: ledger.NewID(), At: time.Now(), Project: h.Repo(), Ticket: 8, From: ledger.Own, Kind: ledger.ProofPassed, By: ledger.By{Agent: "eli"}, Data: ledger.Data{How: ledger.Seen}}); err != nil {
				t.Fatal(err)
			}
			refused(t, s.provesIt(8), http.StatusConflict, "is proven already")

			made := h.Add(boardtest.Issue{Title: "A bell", Text: "It rings", Labels: []string{"points/1"}})
			if err := s.putsIt(made.Number, ledger.Parked, ""); err != nil {
				t.Errorf("written a moment ago: %v", err)
			}

			// It looks as before, and only its history says that somebody took the proof back.
			h.Edit(9, func(i *boardtest.Issue) { i.Closed = false })
			h.Clock = func() time.Time { return time.Now().Add(4 * time.Second) }
			h.Edit(9, func(i *boardtest.Issue) { i.Closed = true })
			if err := s.provesIt(9); h.Kind != "gitlab" && err != nil {
				t.Errorf("opened again and closed a moment ago: %v", err)
			} else if h.Kind == "gitlab" { // which has no history here
				refused(t, err, http.StatusConflict, "is proven already")
			}
		})
		for number, many := range map[int]int{2: 1, 3: 1, 4: 1, 5: 2} {
			if all := s.kinds(number, ledger.ProofPassed); len(all) < many {
				t.Errorf("ticket #%d: %+v", number, all)
			}
		}

		// The reading of the project finds the same, writes it once, and nothing is left out of the log.
		s.read()
		same(t, "read again", s.read(), nil)
		s.isWritten()
	})
}

// A pipeline is proven by the merge of another ticket. That counts too when it was a moment ago and nobody has read the
// project since, and whoever proves any other ticket does not wait for that.
func TestAPipelineIsProvenByAMergeOfAMomentAgo(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		clock := time.Now().Add(-20 * time.Minute)
		h.Clock = func() time.Time { return clock }
		for _, kind := range []string{"type/pipeline", "type/story"} {
			h.Add(boardtest.Issue{Title: "It goes through", Text: "**Proven when:** the next change needs no hand", Labels: []string{kind, "points/3", "status/completed"}})
		}
		h.Add(boardtest.Issue{Title: "The next change", Labels: []string{"type/story", "points/3", "status/in-progress"}})
		clock = clock.Add(time.Minute)
		pull := h.Offered(3, false)
		s := scribe(t, h, nil)
		s.read()
		refused(t, s.provesIt(1), http.StatusConflict, "No other change was merged since then")
		h.Clock = func() time.Time { return time.Now().Add(2 * time.Second) }
		h.Merges(pull)
		s.while("a story", func() {
			if err := s.provesIt(2); err != nil {
				t.Error(err)
			}
		})
		if err := s.provesIt(1); err != nil {
			t.Errorf("another one was merged a moment ago: %v", err)
		}
		s.isWritten()
	})
}

// isWritten fails when something that counts here does not stand in the log, or twice.
func (s scribed) isWritten() {
	s.t.Helper()
	k := s.of(s.h.Repo())
	if _, err := s.events(s.t.Context(), s.h.Repo(), k); err != nil {
		s.t.Fatal(err)
	}
	k.book.Lock()
	defer k.book.Unlock()
	here, there := map[string]int{}, map[string]int{}
	for _, e := range k.events {
		here[e.ID]++
	}
	for _, e := range s.all() {
		there[e.ID]++
	}
	for id, n := range here {
		if n != 1 || there[id] != 1 {
			s.t.Errorf("an event stands here %d times and in the log %d times: %s", n, there[id], id)
		}
	}
	if len(here) != len(there) || len(k.alone) != 0 {
		s.t.Errorf("%d events here, %d in the log, and %d are to be written", len(here), len(there), len(k.alone))
	}
}

// What is read of one ticket says nothing about how far the others were read. After hours without a reading the others
// are read from where they were left, also when Agenity ended a moment after somebody had acted.
func TestOneTicketDoesNotStandForTheOthers(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		for _, ends := range []bool{false, true} {
			h := boardtest.New(t, h.Kind)
			now := time.Now().Add(-9 * time.Hour)
			h.Clock = func() time.Time { return now }
			for range 2 {
				h.Add(boardtest.Issue{Title: "The door opens", Labels: []string{"status/in-progress"}})
			}
			s := scribe(t, h, nil)
			s.read()

			now = time.Now().Add(-4 * time.Hour) // nobody reads
			h.Edit(2, func(i *boardtest.Issue) { i.Closed = true })
			now = time.Now()
			h.Edit(1, func(i *boardtest.Issue) { i.Labels = []string{"status/completed"} })
			now = now.Add(2 * time.Second)
			s.while("after some hours", func() {
				if err := s.putsIt(1, ledger.Proven, ""); err != nil {
					t.Error(err)
				}
			})
			if ends {
				s.Scribe = NewScribe(s.stateDir, s.log, s.holders)
			}
			s.read()
			if all := s.kinds(2, ledger.ProofPassed); len(all) != 1 {
				t.Errorf("Agenity ends: %v, and that the other one was closed hours ago stands in the log %d times", ends, len(all))
			}
			if is := ledger.Tickets(s.all())[1]; !is.Proven || is.Proof != ledger.Person || !is.Built {
				t.Errorf("Agenity ends: %v, and the ticket is %+v", ends, is)
			}
			s.read()
			s.isWritten()
		}
	})
}

// The history of a ticket is asked where it can have something new, and nowhere else.
func TestAHistoryIsAskedWhenItCanSaySomethingNew(t *testing.T) {
	h := boardtest.New(t, "gitea") // the only one that has to be asked for each ticket
	var asked, now, most atomic.Int32
	h.Before = func(r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/timeline") || r.URL.Query().Get("page") != "1" { // the last page is an empty one
			return
		}
		asked.Add(1)
		for at := now.Add(1); at > most.Load(); {
			most.Store(at)
		}
		time.Sleep(2 * time.Millisecond)
		now.Add(-1)
	}
	clock := time.Now().Add(-20 * time.Minute)
	h.Clock = func() time.Time { return clock }
	for range 40 {
		h.Add(boardtest.Issue{Labels: []string{"points/3"}})
	}
	s := scribe(t, h, nil)
	reads := func(when string, want int32, found ...string) {
		t.Helper()
		asked.Store(0)
		var got []string
		for _, line := range s.read() {
			n, rest, _ := strings.Cut(line, " ")
			got = append(got, n+rest[len("02 15:04"):])
		}
		if asked.Load() != want {
			t.Errorf("%s: %d histories were asked, and not %d", when, asked.Load(), want)
		}
		if found != nil || len(got) < 40 {
			same(t, when, got, found)
		}
	}
	reads("the first time", 40)
	if n := most.Load(); n < 2 || n > 4 {
		t.Errorf("%d at the same time, and it can be 2 to 4", n)
	}
	reads("a moment later, when a history can still be behind", 40)
	s.settled()
	reads("the last time", 40)
	reads("from then on", 0)

	parks := func(number int) {
		h.Edit(number, func(i *boardtest.Issue) { i.Labels = append(i.Labels, "status/parked") })
	}
	clock = clock.Add(time.Minute)
	parks(1)
	reads("one was changed", 1, "#1 ticket.parked")
	s.settled()
	reads("the last time for that one", 1)
	h.Edit(1, func(i *boardtest.Issue) { i.Labels = []string{"points/3"} }) // and the clock of the server stands still
	reads("it shows something else, and the same time as before", 1, "#1 ticket.parked back")
	s.settled()
	reads("the last time for that one again", 1)
	clock = clock.Add(-10 * time.Minute) // somebody has put the clock of the server right
	parks(2)
	reads("one was changed, and the clock goes back", 1, "#2 ticket.parked")
	parks(5)
	clock = clock.Add(time.Second)
	h.Edit(5, func(i *boardtest.Issue) { i.Labels = []string{"points/3"} })
	reads("another one was changed twice, so it looks as before", 2, "#5 ticket.parked", "#5 ticket.parked back")
	s.settled()
	reads("the last time for these two", 2)

	clock = time.Now()
	h.Hides(true)
	parks(3)
	reads("one was changed, and its history does not say it yet", 1)
	h.Hides(false)
	reads("and then it does", 1, "#3 ticket.parked")
	h.Hides(true)
	parks(4)
	reads("another one", 2)
	s.settled()
	h.Hides(false)
	reads("and nobody has read it for a long time", 2, "#4 ticket.parked")
	reads("from then on nothing again", 0)

	s.of(h.Repo()).whole = time.Time{} // some hours later
	reads("all are looked at again", 40)
}

// Two that act on one ticket at the same time, and some that read the project beside them: it is proven once.
func TestTwoTapsAreOneProof(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		s := busy(t, h, 12)
		h.Before = func(r *http.Request) { time.Sleep(3 * time.Millisecond) } // so that they meet
		var all sync.WaitGroup
		var proven, too atomic.Int32
		for range 2 {
			all.Go(func() {
				if err := s.putsIt(1, ledger.Proven, ""); err != nil {
					t.Error(err)
				}
			})
			all.Go(func() {
				if err := s.provesIt(2); err == nil {
					proven.Add(1)
				} else if strings.Contains(err.Error(), "is proven already") {
					too.Add(1)
				} else {
					t.Error(err)
				}
			})
			all.Go(func() {
				if err := s.Read(t.Context(), h.Repo()); err != nil {
					t.Error(err)
				}
			})
		}
		for n := range 6 {
			all.Go(func() {
				if err := s.putsIt(3+n, ledger.InWork, "the handle came off"); err != nil {
					t.Error(err)
				}
			})
		}
		all.Wait()
		if proven.Load() != 1 || too.Load() != 1 {
			t.Errorf("of two agents %d have proven it, and %d hear that it is proven", proven.Load(), too.Load())
		}
		s.read()
		for number := range 2 {
			ours := slices.DeleteFunc(s.kinds(number+1, ledger.ProofPassed), func(e ledger.Event) bool { return e.From != ledger.Own })
			if len(ours) != 1 {
				t.Errorf("ticket #%d is proven %d times", number+1, len(ours))
			}
		}
		for n := range 6 {
			if is := ledger.Tickets(s.all())[3+n]; is.Column() != ledger.InWork {
				t.Errorf("ticket #%d lies in %q: %+v", 3+n, is.Column(), is)
			}
		}
		s.isWritten()
	})
}

// Whoever does not get to a ticket in their time hears why.
func TestSomebodyElseIsAtTheTicket(t *testing.T) {
	h := boardtest.New(t, "gitea")
	s := busy(t, h, 1)
	ends, err := s.turn(t.Context(), h.Repo()+".git", 1)
	if err != nil {
		t.Fatal(err)
	}
	ctx, no := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer no()
	_, err = s.Puts(ctx, h.Repo(), 1, ledger.Proven, "")
	refused(t, err, http.StatusConflict, "Somebody else is at ticket #1 at this moment. Try again.")
	ends()
	if err := s.putsIt(1, ledger.Proven, ""); err != nil {
		t.Error(err)
	}
}

// What a reading only concludes holds for the log as it was. The project is read, and meanwhile somebody sets the ticket aside
// that an agent has got: that agent got it once, and before that.
func TestWhatWasConcludedMeanwhileIsNotConcludedAgain(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Clock = func() time.Time { return time.Now().Add(-20 * time.Minute) }
		h.Add(boardtest.Issue{Labels: []string{"points/3", "status/in-progress"}})
		has := map[int]string{}
		s := scribe(t, h, has)
		s.read()
		has[1] = "hand"
		reached, goesOn, once := make(chan struct{}), make(chan struct{}), sync.Once{}
		h.Before = func(r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/issues") {
				once.Do(func() { close(reached) })
				<-goesOn
			}
		}
		h.ListStands()
		over := make(chan error, 1)
		go func() { over <- s.Read(t.Context(), h.Repo()) }()
		<-reached
		if err := s.putsIt(1, ledger.Parked, ""); err != nil {
			t.Error(err)
		}
		close(goesOn)
		if err := <-over; err != nil {
			t.Error(err)
		}
		if all := s.kinds(1, ledger.WorkHandedOver); len(all) != 1 || all[0].Data.To != "hand" {
			t.Errorf("who got it: %+v", all)
		}
		if is := ledger.Tickets(s.all())[1]; is.Column() != ledger.Parked {
			t.Errorf("it lies in %q", is.Column())
		}
		s.isWritten()
	})
}

// Poker and the sprints write into the same log, and a vote leaves a label at the server. Whoever acts on one ticket sees all
// of it at once, and each thing stands in the log a single time: also when the project is read after it, or when Agenity ends
// before.
func TestPokerAndSprintsStandInTheLogOnce(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		for _, ends := range []bool{false, true} {
			h := boardtest.New(t, h.Kind)
			var steps atomic.Int64 // its clock is an hour behind ours
			h.Clock = func() time.Time {
				return time.Now().Add(-time.Hour + time.Duration(steps.Add(1))*time.Second)
			}
			for range 10 {
				h.Add(boardtest.Issue{Title: "The door opens", Text: "It has a handle.\n\nProven when: a person walks through", Labels: []string{"type/story"}})
			}
			s := scribe(t, h, nil)
			s.read()
			h.Edit(1, func(i *boardtest.Issue) { i.Labels = append(i.Labels, "status/in-progress") })
			s.read()
			looks := func() {
				t.Helper()
				if err := s.sprint(t.Context(), h.Repo(), time.Now().UTC()); err != nil {
					t.Fatal(err)
				}
			}
			looks()
			seats := &chairs{free: []runtime.Seat{claude, gpt}, uses: ledger.Tokens{Calls: 1, In: 1001, Cached: 500, Out: 21}, says: func(_ poker.Question, _ int, text string) string {
				return cards(text, "1:5 2:5 3:5 4:5 5:5 6:5 7:5 8:5 9:5 10:5", "One file")
			}}
			d := NewDealer(s.Scribe, nil, seats)
			d.time = dealTimes{first: 5 * time.Second, talk: 5 * time.Second, again: time.Hour}
			if err := d.Look(t.Context(), h.Repo()); err != nil {
				t.Fatal(err)
			}

			stands := func(when string) {
				t.Helper()
				k := s.of(h.Repo())
				events, err := s.events(t.Context(), h.Repo(), k)
				if err != nil {
					t.Fatal(err)
				}
				many, by := map[string]int{}, map[string]int{}
				for _, e := range events {
					if e.Kind == ledger.TokensUsed {
						by[e.By.Model]++
						continue
					}
					many[strings.TrimSpace(fmt.Sprintf("#%d %s %d %s", e.Ticket, e.Kind, e.Data.Points, e.Data.How))]++
				}
				for _, what := range []string{"#0 sprint.opened 0", "#2 ticket.voted 5", "#2 ticket.sized 5", "#2 proof.passed 0 person", "#3 ticket.voted 5", "#3 ticket.sized 5", "#3 ticket.sized 8 person"} {
					if ends && h.Kind == "gitlab" && what == "#3 ticket.sized 5" && many[what] == 0 {
						continue // it tells no sizes of before, and another one stood there when Agenity began again
					}
					if many[what] != 1 {
						t.Errorf("%s (Agenity ends: %v): %q stands there %d times, in\n%v", when, ends, what, many[what], many)
					}
				}
				if len(by) != 2 || by["Opus"] != 10 || by["GPT"] != 10 {
					t.Errorf("%s: the tokens of the poker: %v", when, by)
				}
				is, err := s.SprintsOf(t.Context(), h.Repo(), time.Now().UTC())
				if err != nil || len(is.All) != 1 || is.All[0].Proven != 5 || is.All[0].New != 5 {
					t.Errorf("%s: the sprints are %+v, %v", when, is.All, err)
				}
				for number, points := range map[int]int{2: 5, 3: 8} {
					if is := ledger.Tickets(events)[number]; is.Points != points {
						t.Errorf("%s: ticket #%d has %d points", when, number, is.Points)
					}
				}
			}
			s.while("after the poker", func() {
				if err := s.putsIt(2, ledger.Proven, ""); err != nil {
					t.Error(err)
				}
				if err := s.Sizes(t.Context(), h.Repo(), 3, 8); err != nil {
					t.Error(err)
				}
				looks()
				stands("while nobody has read the project")
			})
			if ends {
				s.Scribe = NewScribe(s.stateDir, s.log, s.holders)
			}
			for _, when := range []string{"when it was read", "when it was read again"} {
				s.read()
				looks()
				if err := NewDealer(s.Scribe, nil, seats).Look(t.Context(), h.Repo()); err != nil || seats.ended != 2 {
					t.Errorf("%s they are asked again: %d, %v", when, seats.ended, err)
				}
				stands(when)
				s.isWritten()
			}
		}
	})
}

// Whoever wants the project read while it is being read waits for the next time, and that one is for all of them. When the
// server refuses, each of them hears it.
func TestThoseWhoComeMeanwhileShareTheNextReading(t *testing.T) {
	const many = 20
	each(t, func(t *testing.T, h *boardtest.Host) {
		h.Add(boardtest.Issue{Title: "The door opens"})
		s := scribe(t, h, nil)
		s.read()
		for _, no := range []int{0, http.StatusUnauthorized} {
			var lists atomic.Int32
			reached, goesOn := make(chan struct{}), make(chan struct{})
			h.Before = func(r *http.Request) {
				if !strings.HasSuffix(r.URL.Path, "/issues") {
					return
				}
				if lists.Add(1) == 1 {
					close(reached)
					<-goesOn
				}
			}
			first, over := make(chan error, 1), make(chan error, many)
			go func() { first <- s.Read(t.Context(), h.Repo()) }()
			<-reached
			made := h.Add(boardtest.Issue{Title: "A bell"})
			for range many {
				go func() { over <- s.Read(t.Context(), h.Repo()) }()
			}
			time.Sleep(200 * time.Millisecond) // until they wait
			h.Fail(no)
			close(goesOn)
			<-first
			for range many {
				if err := <-over; (err != nil) != (no != 0) {
					t.Errorf("the server answers with %d, and one of them hears %v", no, err)
				}
			}
			h.Fail(0)
			if no != 0 {
				continue
			}
			if n := lists.Load(); n > many/2 {
				t.Errorf("%d waited, and the project was read %d times", many, n)
			}
			if len(s.kinds(made.Number, ledger.TicketCreated)) != 1 {
				t.Error("what happened before they came is not there")
			}
		}
	})
}

// When the server does not let somebody act, the Board says at once that it does not answer, as after each reading, and
// not for longer than that is so. That a ticket is not there says nothing about the server.
func TestTheBoardSaysThatTheServerRefuses(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		s := busy(t, h, 2)
		says := func(when, want string) {
			t.Helper()
			table, err := s.Table(t.Context(), h.Repo(), false)
			if err != nil || len(table.Cards) != 2 || !strings.Contains(table.Said, want) || want == "" && table.Said != "" {
				t.Errorf("%s: %v, %d cards, %q", when, err, len(table.Cards), table.Said)
			}
		}
		refused(t, s.provesIt(7), http.StatusNotFound, "There is no issue #7")
		says("no such ticket", "")
		gone, stop := context.WithCancel(t.Context())
		stop()
		if _, err := s.Puts(gone, h.Repo(), 1, ledger.Proven, ""); err == nil {
			t.Error("nobody waits for it any more, and it was done")
		}
		if err := s.Read(gone, h.Repo()); err == nil {
			t.Error("nobody waits for it any more, and it was read")
		}
		says("whoever asked has gone", "")
		h.Fail(http.StatusUnauthorized)
		refused(t, s.putsIt(1, ledger.Proven, ""), http.StatusUnprocessableEntity, "does not accept the stored token any more")
		says("at once", "does not accept the stored token any more")
		h.Fail(0)
		for until := time.Now().Add(20 * time.Second); s.said() != "" && time.Now().Before(until); {
			time.Sleep(50 * time.Millisecond)
		}
		says("when it answers again", "")
	})
}

func (s scribed) said() string {
	k := s.of(s.h.Repo())
	k.book.Lock()
	defer k.book.Unlock()
	return k.said
}

// A list that was asked for before somebody acted, and comes after it, does not put the card back.
func TestAnOlderListPutsNoCardBack(t *testing.T) {
	each(t, func(t *testing.T, h *boardtest.Host) {
		s := busy(t, h, 6)
		h.Edit(3, func(i *boardtest.Issue) { i.Labels = []string{"points/3", "status/parked"} })
		s.read()
		reached, goesOn, once := make(chan struct{}), make(chan struct{}), sync.Once{}
		h.Before = func(r *http.Request) {
			if last := r.URL.Path[strings.LastIndex(r.URL.Path, "/")+1:]; last == "issues" {
				once.Do(func() { close(reached) })
				<-goesOn
			}
		}
		h.ListStands()
		over := make(chan error, 1)
		go func() { over <- s.Read(t.Context(), h.Repo()) }()
		<-reached
		if err := s.putsIt(1, ledger.Proven, ""); err != nil {
			t.Error(err)
		}
		if err := s.putsIt(2, ledger.InWork, ""); err != nil {
			t.Error(err)
		}
		h.Edit(3, func(i *boardtest.Issue) { i.Labels = []string{"points/3", "status/in-progress"} }) // by another program
		s.Look(t.Context(), h.Repo(), 3)
		shows := func(when string) {
			t.Helper()
			table, err := s.Table(t.Context(), h.Repo(), false)
			if got := at(table.Cards); err != nil || got != "1 proven, 2 work, 3 work, 4 built, 5 built, 6 built" {
				t.Errorf("%s the board shows %q, %v", when, got, err)
			}
		}
		shows("while the list is on its way")
		close(goesOn)
		if err := <-over; err != nil {
			t.Error(err)
		}
		shows("after the older list came")
	})
}

// Somebody who does one thing after another does not keep the reading of the project away.
func TestTheProjectIsReadAlsoWhileSomebodyGoesOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := NewScribe(t.TempDir(), nil, nil) // nobody has an account, so each reading ends at once
		const repo = "https://git.example.org/ada/app"
		var last time.Time
		reads := 0
		for range 60 {
			s.Soon(repo)
			time.Sleep(time.Second)
			synctest.Wait()
			s.mu.Lock()
			asked := s.repos[runtime.RepoAddress(repo)].asked
			s.mu.Unlock()
			if !asked.Equal(last) {
				last, reads = asked, reads+1
			}
		}
		if reads < 3 || reads > 6 {
			t.Errorf("in a minute with one act each second the project was read %d times", reads)
		}
		time.Sleep(time.Minute)
	})
}

// A Gitea that runs, see scripts/board-real-gitea.sh, and the person signed in with the password, as it is with the
// built-in one: each request takes it some milliseconds to look whether it is right.
func TestOneTicketIsQuickAtARealGitea(t *testing.T) {
	address := os.Getenv("AGENITY_TEST_GITEA")
	if address == "" {
		t.Skip("AGENITY_TEST_GITEA names no Gitea")
	}
	state := connected(t, runtime.GitProvider{Kind: runtime.GitProviderGitea, RepoURL: address, User: "ada", Token: os.Getenv("AGENITY_TEST_GITEA_PASSWORD")})
	repo, ctx := address+"/ada/quick", t.Context()
	b, err := Open(state, repo)
	if err != nil {
		t.Fatal(err)
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s := NewScribe(state, newLog(t), func(string) map[int]ledger.By { return nil })
	do(s.Read(ctx, repo))
	const many = 60
	for range many {
		i, err := b.Create(ctx, "The door", "**Proven when:** a person walks through")
		do(err)
		do(b.Move(ctx, i.Number, Done.Label))
	}
	do(s.Read(ctx, repo))
	var took []time.Duration
	for n := range 5 {
		began := time.Now()
		put, err := s.Puts(ctx, repo, n+1, ledger.Proven, "")
		took = append(took, time.Since(began))
		if do(err); put.Column != ledger.Proven {
			t.Errorf("ticket #%d lies in %q", n+1, put.Column)
		}
	}
	slices.Sort(took)
	t.Logf("with %d tickets “It works” took %v", many, took)
	if took[2] > time.Second { // a machine can have a bad moment
		t.Errorf("with %d tickets “It works” takes %v", many, took[2])
	}

	// Each label moves the time of the ticket, on which it depends whether its history is asked.
	k := s.of(runtime.RepoAddress(repo))
	do(s.Read(ctx, repo))
	k.reading.Lock()
	for n, m := range k.marks {
		m.read = m.first.Add(settles)
		k.marks[n] = m
	}
	k.reading.Unlock()
	time.Sleep(1100 * time.Millisecond) // the server counts in seconds
	do(b.at.ask(ctx, http.MethodDelete, fmt.Sprintf("/issues/%d/labels", many), nil, nil))
	do(s.Read(ctx, repo))
	is, _, err := s.Standing(ctx, repo, Issue{Number: many})
	if do(err); is.Built || is.Handed {
		t.Errorf("a label was taken away, and nobody has read it: %+v", is)
	}
}
