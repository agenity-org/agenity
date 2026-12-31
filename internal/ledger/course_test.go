package ledger

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"runtime"
	"slices"
	"testing"
	"time"
)

// Where the points of the example stood when each day ended, counted by hand (the method, section 7):
// proven, waits for proof, in review, in work, to do.
var placesOfTheShop = []string{
	"0/0/0/0/26", "2/3/0/5/16", "5/5/0/5/13", "10/5/0/0/13", "15/3/0/7/5",
	"20/5/0/0/10", "25/0/0/2/6", "21/7/0/5/1", "29/0/5/0/0", "34/0/0/0/0",
}

func TestWhereThePointsStoodEachEvening(t *testing.T) {
	s := Fold(repairShop(t), endOf("2027-01-19"))
	for n, want := range placesOfTheShop {
		evening := endOf(s.Days[n].Day)
		m := s.Course.Moments[s.Course.At(evening)]
		if got := fmt.Sprintf("%d/%d/%d/%d/%d", m.Proven, m.Built, m.Review, m.Work, m.Ready); got != want {
			t.Errorf("on the evening of %s it is %s, and not %s", s.Days[n].Day, got, want)
		}
	}
	last := s.Course.Moments[len(s.Course.Moments)-1]
	if last.Done != 11 || last.Tickets != 11 || last.First != 8 { // 8 of 11 right the first time
		t.Errorf("at the end %d of %d are proven, %d of them at once", last.Done, last.Tickets, last.First)
	}
}

// missteps compares what a course says of a moment with what was counted when that moment was now.
// A person who goes back has to see what stood there then.
func missteps(events []Event, look func(Course, time.Time) (Lines, map[int]Step), end time.Time) (wrong []string) {
	whole := Fold(events, end)
	r := rand.New(rand.NewPCG(11, 4))
	begin := whole.Opened
	for range 200 {
		at := begin.Add(time.Duration(r.Int64N(int64(end.Sub(begin)))))
		then := Fold(events, at)
		lines, tickets := look(whole.Course, at)
		if last := then.Days[len(then.Days)-1].Lines; lines != last {
			wrong = append(wrong, fmt.Sprintf("%s: %+v, and then it was %+v", at, lines, last))
		}
		there := map[int]Step{}
		for n, ticket := range then.Tickets {
			if ticket.Come {
				there[n] = ticket.stands()
			}
		}
		if !reflect.DeepEqual(tickets, there) {
			wrong = append(wrong, fmt.Sprintf("%s: the tickets stood somewhere else", at))
		}
	}
	return wrong
}

func looksUp(c Course, at time.Time) (Lines, map[int]Step) {
	i := c.At(at)
	tickets := map[int]Step{}
	for _, w := range c.Ways {
		if s := w.At(i); len(w.Steps) > 0 && w.Steps[0].From <= i {
			s.From = 0
			tickets[w.Number] = s
		}
	}
	return c.Moments[i].Lines, tickets
}

func TestEachMomentIsAsItWas(t *testing.T) {
	cases := map[string][]Event{"the example": repairShop(t)}
	for seed := range uint64(20) {
		cases[fmt.Sprint("anything ", seed)] = anything(seed, 150)
	}
	for name, events := range cases {
		end := slices.MaxFunc(events, func(a, b Event) int { return a.Learned.Compare(b.Learned) }).Learned.Add(time.Hour)
		if wrong := missteps(events, looksUp, end); len(wrong) > 0 {
			t.Errorf("%s: %d of 200 moments, the first: %s", name, len(wrong), wrong[0])
		}
	}
	// Whoever does it the easy way is found out.
	for how, look := range map[string]func(Course, time.Time) (Lines, map[int]Step){
		"every moment is as today": func(c Course, _ time.Time) (Lines, map[int]Step) {
			return looksUp(c, c.Moments[len(c.Moments)-1].At)
		},
		"the lines go back and the tickets stay": func(c Course, at time.Time) (Lines, map[int]Step) {
			_, tickets := looksUp(c, c.Moments[len(c.Moments)-1].At)
			lines, _ := looksUp(c, at)
			return lines, tickets
		},
		"it goes to the evening of the day": func(c Course, at time.Time) (Lines, map[int]Step) {
			return looksUp(c, endOf(at.Format(time.DateOnly)))
		},
	} {
		if wrong := missteps(repairShop(t), look, endOf("2027-01-19")); len(wrong) < 20 {
			t.Errorf("%s, and only %d of 200 moments tell", how, len(wrong))
		}
	}
}

// The small line of a project goes through the same moments as the big one, and ends where one looks.
func TestTheSmallLineIsTheBigOne(t *testing.T) {
	for seed := range uint64(20) {
		c := Fold(anything(seed, 80), noon.Add(14*day)).Course
		first := c.Moments[0].At
		for _, end := range []time.Time{first.Add(time.Minute), first.Add(5 * day), noon.Add(14 * day)} {
			got := c.LeftUntil(end, 40)
			if len(got) != 40 || got[0] != c.Moments[c.At(first)].Left || got[39] != c.Moments[c.At(end)].Left {
				t.Fatalf("seed %d, until %s: %v", seed, end, got)
			}
			for i, n := range got {
				near := end.Sub(first) * time.Duration(i) / 39 // to the nanosecond, so the moment before it is right too
				if a, b := c.Moments[c.At(first.Add(near))].Left, c.Moments[max(0, c.At(first.Add(near-time.Microsecond)))].Left; n != a && n != b {
					t.Fatalf("seed %d, until %s: %d were left at step %d, and it says %d", seed, end, a, i, n)
				}
			}
		}
		if before := c.LeftUntil(first, 40); before != nil {
			t.Errorf("before there was anything: %v", before)
		}
	}
	if none := (Course{}).LeftUntil(noon, 40); none != nil {
		t.Errorf("a project without tickets: %v", none)
	}
}

// A day is what its last moment says, and what moved in it is what moved in its moments.
func TestTheMomentsOfADayAreThatDay(t *testing.T) {
	for seed := range uint64(20) {
		s := Fold(anything(seed, 150), noon.Add(15*day))
		for _, d := range s.Days {
			i := s.Course.At(endOf(d.Day))
			if got := s.Course.Moments[i].Lines; got != d.Lines {
				t.Errorf("seed %d, %s: %+v, and its last moment has %+v", seed, d.Day, d.Lines, got)
			}
		}
		for i, m := range s.Course.Moments {
			if m.Scope != m.Ready+m.Work+m.Review+m.Built+m.Proven || m.Left != m.Scope-m.Proven || m.Done > m.Tickets || m.First > m.Done {
				t.Errorf("seed %d, moment %d does not add up: %+v", seed, i, m.Lines)
			}
		}
	}
}

// What was learned late counts from then on, and the moment says when it happened.
func TestAMomentSaysWhenItHappened(t *testing.T) {
	late := event("3", 1, ProofPassed, noon.Add(time.Hour), Data{})
	late.Learned = noon.Add(30 * time.Hour)
	c := Fold([]Event{event("1", 1, TicketCreated, noon, Data{}), event("2", 1, TicketSized, noon, Data{Points: 5}), late}, noon.Add(3*day)).Course
	if i := c.At(noon.Add(29 * time.Hour)); c.Moments[i].Proven != 0 {
		t.Error("nobody knew it then")
	}
	m := c.Moments[c.At(noon.Add(30*time.Hour))]
	if m.Proven != 5 || !m.Event.At.Equal(noon.Add(time.Hour)) {
		t.Errorf("%+v", m)
	}
	var w written
	text, err := json.Marshal(c)
	if err == nil {
		err = json.Unmarshal(text, &w)
	}
	if err != nil || !slices.Equal(w.Late, []int64{2, 29 * 3600}) {
		t.Errorf("%v %s", err, text)
	}
	if c.At(noon.Add(-time.Second)) != -1 {
		t.Error("there is something before the first moment")
	}
}

// Of a limit, a sprint or a roll-out there is a moment too, and one that changes nothing has none.
func TestWhatIsToldWithoutATicket(t *testing.T) {
	made := []Event{event("1", 1, TicketCreated, noon, Data{}), event("2", 1, TicketTyped, noon.Add(time.Minute), Data{Type: "task"})}
	limit := event("3", 0, LimitReached, noon.Add(time.Hour), Data{})
	tokens := event("4", 1, TokensUsed, noon.Add(2*time.Hour), Data{Activity: Build, Out: 5})
	free := event("5", 0, TokensUsed, noon.Add(3*time.Hour), Data{Activity: Planning, Out: 5})
	round := event("6", 0, RoundRed, noon.Add(4*time.Hour), Data{How: "check"}) // each push has one, and they have a list of their own
	green := event("7", 1, RoundGreen, noon.Add(5*time.Hour), Data{})
	c := Fold(append(made, limit, tokens, free, round, green), noon.Add(day)).Course
	if len(c.Moments) != 2 || c.Moments[1].Event.Kind != LimitReached || c.Moments[1].Scope != 2 || c.Ways[0].Type != "task" {
		t.Errorf("%d moments: %+v", len(c.Moments), c.Moments)
	}
}

// What goes to the page for a year of work, and how long that takes. Of 50,000 events with 500 tickets
// each one moves something here, which is worse than anything real: there most are of tokens.
func TestHowBigACourseIs(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 9))
	kinds := []Kind{TicketSized, WorkStarted, WorkSubmitted, ReviewReturned, WorkStarted, WorkSubmitted, WorkBuilt, ProofPassed, TicketReopened, WorkHandedOver}
	var events []Event
	for i := range 50_000 {
		e := event(fmt.Sprintf("%032x", r.Uint64()), 1+r.IntN(500), kinds[r.IntN(len(kinds))], noon.Add(time.Duration(i*630)*time.Second), Data{})
		if i < 500 {
			e.Ticket, e.Kind = i+1, TicketCreated
		}
		if e.By.Agent = fmt.Sprint("developer-", r.IntN(12)); e.Kind == TicketSized {
			e.Data.Points, e.Data.Why = 1+r.IntN(8), Asked
		}
		if e.Kind == WorkHandedOver {
			e.Data.To = fmt.Sprint("developer-", r.IntN(12))
		}
		events = append(events, e)
	}
	end := events[len(events)-1].At.Add(time.Hour)
	var s State
	var text []byte
	folded := works(func() { s = Fold(events, end) })
	wrote := works(func() {
		var err error
		if text, err = json.Marshal(s.Course); err != nil {
			t.Fatal(err)
		}
	})
	var small bytes.Buffer
	z, _ := gzip.NewWriterLevel(&small, gzip.BestSpeed)
	_, _ = z.Write(text)
	_ = z.Close()
	t.Logf("%d moments, folded with %s, written with %s, %d kB, packed %d kB", len(s.Course.Moments), folded, wrote, len(text)>>10, small.Len()>>10)
	if len(s.Course.Moments) < 35_000 || small.Len() > 700<<10 {
		t.Error("that is too much for a page that is to stand at once")
	}
	folded.within(t, "to fold", len(events), 80<<20, time.Second/2)
	for i := range shownSprints + 10 { // and as many sprints as a page shows
		from := noon.Add(time.Duration(i) * 4 * time.Hour)
		o := event(fmt.Sprint("o", i), 0, SprintOpened, from, Data{Until: from.Add(4 * time.Hour), Hours: 4, Tickets: []int{1, 2, 3, 4, 5}, Goal: 1})
		events = append(events, o, event(fmt.Sprint("c", i), 0, SprintClosed, o.Data.Until, Data{Of: from}))
	}
	var all []Sprint
	counted := works(func() { _, all = Sprints(events, s, end) })
	t.Logf("%d sprints, counted with %s", len(all), counted)
	counted.within(t, "to count the sprints", 20_000, 20<<20, 50*time.Millisecond)
	wrote.within(t, "to write", 10_000, 60<<20, time.Second/2)
}

// work is what a piece of the program needed. The time says something only where nobody else uses the machine and
// nobody watches each access to the memory, but how much it asks the memory for is the same everywhere.
type work struct {
	allocs, bytes int
	time          time.Duration
}

func works(do func()) work {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	began := time.Now()
	do()
	took := time.Since(began)
	runtime.ReadMemStats(&after)
	return work{int(after.Mallocs - before.Mallocs), int(after.TotalAlloc - before.TotalAlloc), took}
}

func (w work) String() string {
	return fmt.Sprintf("%d allocations of %d MB in %s", w.allocs, w.bytes>>20, w.time)
}

func (w work) within(t *testing.T, what string, allocs, bytes int, took time.Duration) {
	t.Helper()
	if w.allocs > allocs || w.bytes > bytes || !watched && w.time > took {
		t.Errorf("%s: %s. That is more than %d allocations of %d MB, or %s", what, w, allocs, bytes>>20, took)
	}
}
