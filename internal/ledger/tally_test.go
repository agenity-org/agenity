package ledger

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// How many hours each ticket of the example took from its beginning to its last proof, counted by hand (the
// method, section 7): half of them within 25, 85 of 100 within 70.
func TestHowLongATicketTakes(t *testing.T) {
	s := Fold(repairShop(t), endOf("2027-01-19"))
	c := s.Course
	took := map[int]string{}
	for _, w := range c.Ways {
		if last := w.Steps[len(w.Steps)-1]; last.Place == Proven {
			took[w.Number] = fmt.Sprintf("%.1f", c.Moments[last.From].At.Sub(c.Moments[w.Begun].At).Hours())
		}
	}
	want := map[int]string{12: "1.0", 3: "2.5", 6: "5.0", 5: "24.5", 10: "24.7", 2: "25.0", 8: "25.8", 7: "48.0", 11: "50.2", 1: "70.3", 4: "95.0"}
	if !maps.Equal(took, want) {
		t.Errorf("it is %v, and not %v", took, want)
	}
	last := c.Moments[len(c.Moments)-1]
	if half, usual := fmt.Sprintf("%.1f", float64(last.Half)/3600), fmt.Sprintf("%.1f", float64(last.Usual)/3600); half != want[2] || usual != want[1] {
		t.Errorf("half within %s hours, and 85 of 100 within %s", half, usual)
	}
	// The sizes 5 (25.8, 50.2, 70.3 and 95 hours) and 2 (2.5, 24.7 and 48) have three or more, and 1 and 3 have two.
	if got, want := s.Took.Until(endOf("2027-01-19")), (map[string]int64{Within + "3600": 1, Within + "14400": 1, Within + "28800": 1, Within + "172800": 5, Within + "259200": 2, Within + "604800": 1,
		OfSize + "5": 4, OfSize + "3": 2, OfSize + "2": 3, OfSize + "1": 2, Middle + "5": 180_600, Middle + "2": 88_800, Handed + Limit: 1}); !maps.Equal(got, want) {
		t.Errorf("it took %v, and not %v", got, want)
	}
	if c.Begun < 0 || c.Moments[c.Begun].Event.Kind != WorkStarted || c.Moments[c.Begun].Scope != 26 {
		t.Errorf("the work began at the moment %d", c.Begun)
	}
	for i, m := range c.Moments { // nobody says what is usual after four
		if (m.Usual > 0) != (m.Done >= NeedDone) || m.Half > m.Usual {
			t.Errorf("moment %d: %+v", i, m.Lines)
		}
		// The fourth ticket comes back on the seventh day, and until its next proof it says nothing of how long one takes.
		then := Fold(repairShop(t), m.At).Course
		if half, usual := usually(then); then.Moments[len(then.Moments)-1].Half != half || then.Moments[len(then.Moments)-1].Usual != usual {
			t.Errorf("moment %d: usually %d and %d seconds, and it says %+v", i, half, usual, then.Moments[len(then.Moments)-1].Lines)
		}
	}
}

func TestWhenNobodySawTheWorkBegin(t *testing.T) {
	var events []Event
	for n := 1; n <= 8; n++ {
		events = append(events, event(fmt.Sprint("c", n), n, TicketCreated, noon, Data{}), event(fmt.Sprint("p", n), n, ProofPassed, noon.Add(time.Duration(n)*time.Hour), Data{How: Closed}))
	}
	// One comes back, and is proven again after an hour. That is not all that it took.
	events = append(events, event("r", 1, TicketReopened, noon.Add(20*time.Hour), Data{}), event("a", 1, ProofPassed, noon.Add(21*time.Hour), Data{}))
	c := Fold(events, noon.Add(30*time.Hour)).Course
	if last := c.Moments[len(c.Moments)-1]; last.Done != 8 || last.Usual != 0 || c.Begun != -1 || slices.ContainsFunc(c.Ways, func(w *Way) bool { return w.Begun != -1 }) {
		t.Errorf("%+v, begun %d", last.Lines, c.Begun)
	}
}

// busy is any history with the pushes and the tokens of its agents.
func busy(seed uint64) []Event {
	events, r := anything(seed, 120), rand.New(rand.NewPCG(seed, 5))
	for i := range 120 {
		e := event(fmt.Sprint("x", i), r.IntN(13), []Kind{RoundGreen, RoundRed, TokensUsed, TokensUsed}[r.IntN(4)], noon.Add(time.Duration(r.IntN(10*24*60))*time.Minute), Data{})
		e.By = By{Agent: []string{"ada", "ben"}[r.IntN(2)], Model: []string{"one", "two", ""}[r.IntN(3)]}
		switch e.Kind {
		case RoundRed:
			e.Data.How = []string{"setup", "check"}[r.IntN(2)]
		case TokensUsed:
			e.Data = Data{Activity: activities[r.IntN(len(activities))], Calls: 3, In: int64(1000 + r.IntN(9000)), Cached: int64(r.IntN(1000)), Out: int64(r.IntN(500))}
		}
		if r.IntN(3) == 0 {
			e.Learned = e.At.Add(time.Duration(r.IntN(48)) * time.Hour)
		}
		events = append(events, e)
	}
	return events
}

// usually is what half and 85 of 100 of the proven tickets took, counted from where each stands at the end.
func usually(c Course) (half, usual int) {
	var took []int
	for _, w := range c.Ways {
		n := len(w.Steps) - 1
		if w.Steps[n].Place != Proven {
			continue
		}
		for n > 0 && w.Steps[n-1].Place == Proven { // its size changed after that
			n--
		}
		if w.Begun >= 0 {
			took = append(took, int(c.Moments[w.Steps[n].From].At.Sub(c.Moments[w.Begun].At).Seconds()))
		}
	}
	slices.Sort(took)
	if n := len(took); n >= NeedDone {
		return took[int(math.Ceil(float64(n)*0.5))-1], took[int(math.Ceil(float64(n)*0.85))-1]
	}
	return 0, 0
}

// tookThen is State.Took, counted from where each ticket stands at the end.
func tookThen(s State) map[string]int64 {
	all, sized := map[string]int64{}, map[int][]int{}
	for _, w := range s.Course.Ways {
		n := len(w.Steps) - 1
		if w.Steps[n].Place != Proven || w.Begun < 0 || w.Own {
			continue
		}
		for n > 0 && w.Steps[n-1].Place == Proven {
			n--
		}
		took := int(s.Course.Moments[w.Steps[n].From].At.Sub(s.Course.Moments[w.Begun].At).Seconds())
		hours, span := float64(took)/3600, "0"
		for _, up := range []float64{168, 72, 48, 24, 8, 4, 1} {
			if hours <= up {
				span = fmt.Sprint(int(up * 3600))
			}
		}
		all[Within+span]++
		if !w.Steps[n].Guessed {
			sized[w.Steps[n].Points] = append(sized[w.Steps[n].Points], took)
		}
	}
	for size, list := range sized {
		slices.Sort(list)
		all[fmt.Sprint(OfSize, size)] = int64(len(list))
		if len(list) >= 3 {
			all[fmt.Sprint(Middle, size)] = int64(list[int(math.Ceil(float64(len(list))/2))-1])
		}
	}
	for _, w := range s.Course.Ways {
		for i, m := range s.Course.Moments {
			if m.Event.Kind != WorkHandedOver || m.Event.Ticket != w.Number {
				continue
			}
			had, has := w.At(i-1).Who, w.At(i).Who
			begun := w.Begun >= 0 && w.Begun <= i
			if had != "" && has != "" && had != has && (!begun || m.At.Sub(s.Course.Moments[w.Begun].At) > 2*time.Minute) {
				all[Handed+m.Event.Data.Why]++
			}
		}
	}
	return all
}

// A lead that puts a ticket into work and gives it away has not worked at it, and nothing went over. An hour later it did.
func TestWhatIsGivenAwayAtOnceDoesNotGoOver(t *testing.T) {
	for after, want := range map[time.Duration]int64{time.Minute: 0, time.Hour: 1} {
		made, begun := event("1", 1, TicketCreated, noon, Data{}), event("2", 1, WorkStarted, noon.Add(time.Hour), Data{})
		begun.By.Agent = "ann"
		given := event("3", 1, WorkHandedOver, begun.At.Add(after), Data{To: "bob", Why: Given})
		if got := Fold([]Event{made, begun, given}, noon.Add(day)).Took.Until(noon.Add(day))[Handed+Given]; got != want {
			t.Errorf("given away after %s: it went over %d times", after, got)
		}
	}
}

// What the checks and the cost were at a moment is what was counted when that moment was now, and nothing gets lost.
func TestTheSumsAreAsTheyWereAndAddUp(t *testing.T) {
	end, sum := noon.Add(14*day), func(sums map[string]int64, of string) (all int64) {
		for name, n := range sums {
			if strings.HasPrefix(name, of) {
				all += n
			}
		}
		return all
	}
	for seed := range uint64(30) {
		events, r := busy(seed), rand.New(rand.NewPCG(seed, 6))
		whole := Fold(events, end)
		for n := range 12 {
			at := whole.Opened.Add(time.Duration(r.Int64N(int64(end.Sub(whole.Opened))))) // before that there is no project
			if n == 0 {
				at = end
			}
			then := Fold(events, at)
			cost, checks := whole.Cost.Until(at), whole.Checks.Until(at)
			clear := func(sums map[string]int64) map[string]int64 {
				maps.DeleteFunc(sums, func(_ string, n int64) bool { return n == 0 })
				return sums
			}
			if a, b := clear(maps.Clone(cost)), clear(then.Cost.Until(at)); !maps.Equal(a, b) {
				t.Fatalf("seed %d, %s: the cost is %v, and then it was %v", seed, at, a, b)
			}
			if a, b := clear(maps.Clone(checks)), clear(then.Checks.Until(at)); !maps.Equal(a, b) {
				t.Fatalf("seed %d, %s: the checks are %v, and then they were %v", seed, at, a, b)
			}
			if a, b := clear(whole.Took.Until(at)), clear(then.Took.Until(at)); !maps.Equal(a, b) || !maps.Equal(a, clear(tookThen(then))) {
				t.Fatalf("seed %d, %s: it took %v, then it was %v, and counted from the tickets %v", seed, at, a, b, tookThen(then))
			}
			var used, cached, pushes, points int64
			for _, e := range once(events) {
				if e.Learned.After(at) {
					continue
				}
				switch e.Kind {
				case TokensUsed:
					used, cached = used+e.Data.In+e.Data.Out, cached+e.Data.Cached
				case RoundGreen, RoundRed:
					pushes++
				}
			}
			for _, k := range then.Tickets {
				if k.Proven && k.Come && !k.Parked && k.Tokens != nil {
					points += int64(k.counts().scope)
				}
			}
			if got := cost[OnProven] + cost[OnOpen] + cost[OnDropped] + cost[OnNone]; got != used || sum(cost, ByActivity) != used || cost[FromCache] != cached {
				t.Errorf("seed %d, %s: %d tokens were used, and it says %d, by activity %d", seed, at, used, got, sum(cost, ByActivity))
			}
			if sum(cost, ByModel) != cost[OnProven] || sum(cost, PointsByModel) != cost[Points] || cost[Points] != points {
				t.Errorf("seed %d, %s: %d points and %v", seed, at, points, cost)
			}
			last := then.Course.Moments[len(then.Course.Moments)-1]
			if half, usual := usually(then.Course); last.Half != half || last.Usual != usual {
				t.Errorf("seed %d, %s: usually %d and %d seconds, and it says %d and %d", seed, at, half, usual, last.Half, last.Usual)
			}
			if checks[Pushes] != pushes || checks[Green]+sum(checks, Red) != pushes || checks[Right] > checks[Firsts] || checks[Firsts] > pushes {
				t.Errorf("seed %d, %s: %d pushes and %v", seed, at, pushes, checks)
			}
		}
	}
}

// A push after a red one is no first try, but one of another agent, for another ticket or after a green one is.
func TestWhatAFirstTryIs(t *testing.T) {
	events := []Event{event("c", 1, TicketCreated, noon, Data{}), event("d", 2, TicketCreated, noon, Data{})}
	push := func(agent string, ticket int, red string) {
		e := event(fmt.Sprint("p", len(events)), ticket, RoundGreen, noon.Add(time.Duration(len(events))*time.Hour), Data{How: red})
		if e.By.Agent = agent; red != "" {
			e.Kind = RoundRed
		}
		events = append(events, e)
	}
	push("ada", 1, "check") // first, red
	push("ada", 1, "check") // the second try
	push("ada", 1, "")      // the third
	push("ada", 1, "")      // first, green
	push("ada", 2, "")      // first, green
	push("ada", 1, "walk")  // first, red
	push("ben", 1, "")      // first, green: he did not break it
	push("ada", 0, "setup") // first, red, for no ticket
	push("ada", 0, "")      // the second try
	s := Fold(events, noon.Add(day))
	if got, want := s.Checks.Until(noon.Add(day)), (map[string]int64{Pushes: 9, Green: 5, Firsts: 6, Right: 3, Red + "check": 2, Red + "walk": 1, Red + "setup": 1}); !maps.Equal(got, want) {
		t.Errorf("it is %v, and not %v", got, want)
	}
	if n := len(s.Course.Moments); n != 2 { // nobody goes to a push
		t.Errorf("%d moments", n)
	}
}

// Tokens go with their ticket.
func TestWhatAPointCosts(t *testing.T) {
	at := func(hours int) time.Time { return noon.Add(time.Duration(hours) * time.Hour) }
	uses := func(id string, ticket int, model, what string, hours int) Event {
		e := event(id, ticket, TokensUsed, at(hours), Data{Activity: what, Calls: 9, In: 9_000, Cached: 8_000, Out: 1_000})
		e.By = By{Agent: "ada", Model: model}
		return e
	}
	events := []Event{
		event("c1", 1, TicketCreated, noon, Data{}), event("s1", 1, TicketSized, noon, Data{Points: 5}),
		event("c2", 2, TicketCreated, noon, Data{}), event("s2", 2, TicketSized, noon, Data{Points: 3}),
		event("c3", 3, TicketCreated, noon, Data{}), event("s3", 3, TicketSized, noon, Data{Points: 2}),
		uses("t1", 1, "one", Build, 1), uses("t2", 1, "one", Rework, 2), uses("t3", 2, "one", Build, 3), uses("t4", 2, "two", Review, 4), uses("t5", 0, "one", Planning, 5),
		event("p1", 1, ProofPassed, at(6), Data{}), event("p2", 2, ProofPassed, at(7), Data{}), event("p3", 3, ProofPassed, at(8), Data{}), event("r1", 1, TicketReopened, at(9), Data{}),
	}
	s := Fold(events, at(20))
	for hours, want := range map[int]map[string]int64{
		5: {Checking: 10_000, OnOpen: 40_000, OnNone: 10_000, FromCache: 40_000, ByActivity + Build: 20_000, ByActivity + Rework: 10_000, ByActivity + Review: 10_000, ByActivity + Planning: 10_000},
		// The third ticket has no tokens, so nobody says what its points cost.
		8: {Checking: 10_000, OnProven: 40_000, Points: 8, OnNone: 10_000, FromCache: 40_000, ByModel + "one": 20_000, PointsByModel + "one": 5, ByModel: 20_000, PointsByModel: 3,
			ByActivity + Build: 20_000, ByActivity + Rework: 10_000, ByActivity + Review: 10_000, ByActivity + Planning: 10_000},
	} {
		got := s.Cost.Until(at(hours))
		maps.DeleteFunc(got, func(_ string, n int64) bool { return n == 0 })
		if !maps.Equal(got, want) {
			t.Errorf("after %d hours it is %v, and not %v", hours, got, want)
		}
	}
	if is := s.Cost.Until(at(20)); is[OnProven] != 20_000 || is[OnOpen] != 20_000 || is[Points] != 3 {
		t.Errorf("one came back, and it is %v", is)
	}
	// As the page reads it: seconds since the row before, then names by their place with what changed.
	text, err := json.Marshal(s.Cost)
	var as struct {
		Names []string
		Rows  [][]int64
	}
	if err != nil || json.Unmarshal(text, &as) != nil {
		t.Fatal(string(text), err)
	}
	read := map[string]int64{}
	from := int64(0)
	for _, row := range as.Rows {
		from += row[0]
		for i := 1; i < len(row); i += 2 {
			read[as.Names[row[i]]] += row[i+1]
		}
	}
	if !reflect.DeepEqual(read, s.Cost.Until(at(20))) || from != at(9).Unix() {
		t.Errorf("the page reads %v until %d, and it is %v", read, from, s.Cost.Until(at(20)))
	}
	if text, _ := json.Marshal(Tally{}); string(text) != `{"names":[],"rows":[]}` {
		t.Errorf("without any it says %s", text)
	}
}
