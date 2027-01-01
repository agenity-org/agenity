package ledger

import (
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// uses notes so many thousand tokens of an agent for a ticket.
func (l *tale) uses(agent string, ticket int, what string, days float64, thousand int64) {
	l.t.Helper()
	l.add(ticket, TokensUsed, days, Data{Activity: what, Calls: 1, In: thousand * 900, Out: thousand * 100})
	l.events[len(l.events)-1].By = By{Agent: agent, Model: "model-" + agent}
}

// comes is a ticket of a size that somebody begins.
func (l *tale) comes(ticket, points int, kind string, days float64) {
	l.t.Helper()
	l.add(ticket, TicketCreated, days, Data{Cause: Plan, Type: kind})
	l.add(ticket, TicketSized, days, Data{Points: points})
	l.add(ticket, WorkStarted, days, Data{})
}

// said is what went into what, in thousands: the first time, checking, and again; of that repairs.
func (o Once) said() string {
	share, known := o.Share()
	if !known {
		return "nothing"
	}
	return fmt.Sprintf("%d+%d+%d (%d) of %d tickets: %d", o.First/1000, o.Checks/1000, o.Again/1000, o.Repairs/1000, o.Tickets, share)
}

func (a Anew) said() string {
	text := fmt.Sprintf("#%d %dx %d", a.Ticket, a.Times, a.Tokens/1000)
	if a.Mends > 0 {
		text += fmt.Sprintf(" mends #%d with %d", a.Mends, a.Used/1000)
	}
	if a.Price > 0 {
		text += fmt.Sprintf(" price %d %v", a.Price/1000, a.Repairs)
	}
	return text
}

func at(days float64) time.Time { return noon.Add(time.Duration(days * 24 * float64(time.Hour))) }

// expects compares what a project says at a time, and the list behind it, with what was counted by hand.
func (l *tale) expects(days float64, want string, list ...string) State {
	l.t.Helper()
	s := Fold(l.events, at(days))
	if got := s.OnceUntil(at(days)).said(); got != want {
		l.t.Errorf("after %g days:\n got %s\nwant %s", days, got, want)
	}
	var is []string
	for _, a := range s.DoneAgain(time.Time{}, at(days)) {
		is = append(is, a.said())
	}
	if !slices.Equal(is, list) {
		l.t.Errorf("after %g days the list is\n got %q\nwant %q", days, is, list)
	}
	for _, wrong := range addsUp(s) {
		l.t.Error(wrong)
	}
	if lately, since := s.OnceLately(at(days)); days < 7 && lately != s.OnceUntil(at(days)) || lately.All() == 0 != since.IsZero() {
		l.t.Errorf("after %g days the last days are %s since %s", days, lately.said(), since)
	}
	return s
}

// What counts as done again at one ticket: from a red round to the next green one, and from when it came back to the next green
// round or its proof, whoever works at it. Looking at it is neither.
func TestWhatIsDoneAgainAtATicket(t *testing.T) {
	l := &tale{t: t}
	l.add(1, TicketCreated, 0, Data{})
	l.expects(0.5, "nothing")
	l.comes(1, 5, "story", 1)
	l.uses("ada", 1, Build, 1.1, 40)
	l.expects(1.15, "40+0+0 (0) of 0 tickets: 100") // it has its number before anything is finished
	l.add(1, RoundRed, 1.2, Data{How: "check"})
	l.uses("ada", 1, Build, 1.3, 7) // it is done again, whatever the agent was told that it does
	l.add(1, RoundRed, 1.4, Data{How: "check"})
	l.uses("ben", 1, Build, 1.5, 3) // another agent goes on with it: it is the same work
	l.uses("eli", 1, Review, 1.55, 10)
	l.expects(1.58, "40+10+10 (0) of 0 tickets: 83", "#1 3x 10")
	l.add(1, RoundGreen, 1.6, Data{})
	l.uses("ben", 1, Rework, 1.7, 5) // the round is green, and it is not handed in yet
	l.add(1, WorkSubmitted, 1.8, Data{})
	l.uses("eli", 1, Review, 1.9, 10)
	l.add(1, ReviewReturned, 2, Data{})
	l.uses("ben", 1, Rework, 2.1, 15)
	l.add(1, RoundGreen, 2.2, Data{})
	l.add(1, WorkBuilt, 2.3, Data{})
	l.uses("lea", 1, Proving, 2.4, 5)
	l.add(1, ProofPassed, 2.5, Data{How: Seen})
	l.uses("ben", 1, Build, 2.6, 5)
	l.expects(2.7, "50+25+25 (0) of 1 tickets: 75", "#1 4x 25")
	// Somebody opens it again, and the proof that failed says the same once more.
	l.add(1, ProofFailed, 3, Data{Back: true})
	l.add(1, TicketReopened, 3, Data{})
	l.uses("ada", 1, Rework, 3.1, 20)
	l.add(1, ProofPassed, 3.2, Data{How: Person})
	l.uses("lea", 0, Planning, 3.3, 30)
	l.uses("lea", 0, Review, 3.3, 5)
	l.expects(4, "80+30+45 (0) of 1 tickets: 71", "#1 5x 45")
}

// What is learned late does not turn the work of a ticket back.
func TestALateRoundTurnsNothing(t *testing.T) {
	l := &tale{t: t}
	l.comes(1, 2, "story", 0)
	l.add(1, RoundRed, 1, Data{How: "check"})
	l.add(1, RoundGreen, 2, Data{})
	l.events[len(l.events)-2].Learned = at(3) // the red one is told after the green one
	l.uses("ada", 1, Build, 4, 10)
	l.expects(5, "10+0+0 (0) of 0 tickets: 100", "#1 2x 0")
	// A ticket that nobody had handed in and that was dropped is no work that came back.
	l.comes(2, 2, "story", 5)
	l.add(2, TicketDropped, 5.1, Data{})
	l.add(2, TicketReopened, 5.2, Data{})
	l.uses("ada", 2, Build, 5.3, 10)
	l.expects(6, "20+0+0 (0) of 0 tickets: 100", "#1 2x 0")
}

// A bug whose repair changes what another ticket had just built is the price of that one, with all that it has used. One that
// has nothing to do with our own work is work as any other, and so is one of which nobody knows that.
func TestTheRepairsOfOurOwnWork(t *testing.T) {
	l := &tale{t: t}
	l.comes(1, 5, "story", 0)
	l.uses("ada", 1, Build, 0.1, 100)
	l.add(1, ProofPassed, 0.2, Data{How: Seen})
	l.comes(2, 2, "bug", 1)
	l.uses("ben", 2, Build, 1.1, 20)
	l.add(2, RoundRed, 1.2, Data{How: "check"})
	l.uses("ben", 2, Build, 1.3, 10)
	l.uses("eli", 2, Review, 1.4, 5)
	l.add(2, RoundGreen, 1.5, Data{})
	l.expects(1.55, "120+5+10 (0) of 1 tickets: 93", "#2 2x 10")
	l.add(2, WorkBuilt, 1.6, Data{})
	l.add(2, WorkTraced, 1.6, Data{CausedBy: 1})
	l.uses("lea", 2, Proving, 1.7, 5)
	l.add(2, ProofPassed, 1.8, Data{How: Seen})
	s := l.expects(2, "100+0+40 (40) of 2 tickets: 71", "#1 1x 0 price 40 [2]", "#2 2x 0 mends #1 with 40")
	if a, b, c := s.AnewOf(1, at(2)), s.AnewOf(2, at(2)), s.AnewOf(3, at(2)); a.said() != "#1 1x 0 price 40 [2]" || b.said() != "#2 2x 0 mends #1 with 40" || c.said() != "#3 1x 0" {
		t.Errorf("the tickets say %s, %s and %s", a.said(), b.said(), c.said())
	}
	if is := s.Days[len(s.Days)-1].Lines; is.Scope != 5 || is.Proven != 5 || is.New != 5 || is.Repair != 0 || is.Mends != 2 || is.Done != 1 || is.Tickets != 1 {
		t.Errorf("five points were built, and it says %+v", is)
	}
	if got := s.Cost.Until(at(2)); got[OnProven] != 140_000 || got[Points] != 5 || got[ByModel] != 40_000 || got[PointsByModel+"model-ben"] != 0 {
		t.Errorf("the costs are %v", got)
	}

	// A repair of the repair is the price of the repair, and not once more that of the first ticket.
	l.comes(3, 1, "bug", 2)
	l.uses("ada", 3, Build, 2.1, 8)
	l.add(3, WorkBuilt, 2.2, Data{})
	l.add(3, WorkTraced, 2.2, Data{CausedBy: 2})
	l.add(3, ProofPassed, 2.3, Data{How: Checks})
	l.expects(3, "100+0+48 (48) of 3 tickets: 68", "#1 1x 0 price 40 [2]", "#2 2x 0 mends #1 with 40 price 8 [3]", "#3 1x 0 mends #2 with 8")

	// Of this one Agenity has looked, and it is not ours; of the next one nobody has looked.
	l.comes(4, 3, "bug", 3)
	l.uses("ada", 4, Build, 3.1, 50)
	l.add(4, WorkBuilt, 3.2, Data{})
	l.add(4, WorkTraced, 3.2, Data{})
	l.add(4, ProofPassed, 3.3, Data{How: Seen})
	l.comes(5, 1, "bug", 3.4)
	l.uses("ada", 5, Build, 3.5, 2)
	l.add(5, ProofPassed, 3.6, Data{How: Seen})
	s = l.expects(4, "152+0+48 (48) of 5 tickets: 76", "#1 1x 0 price 40 [2]", "#2 2x 0 mends #1 with 40 price 8 [3]", "#3 1x 0 mends #2 with 8")
	if is := s.Days[len(s.Days)-1].Lines; is.Proven != 9 || is.Repair != 4 || is.Mends != 3 {
		t.Errorf("the repairs of what others have built are progress: %+v", is)
	}
}

// Five points fail and come back as 5.8: in the sprint, the velocity, the promise and the course they stay five.
func TestARepairBringsNoPoints(t *testing.T) {
	l := &tale{t: t}
	sprint := func(from float64, tickets ...int) {
		if from > 0 {
			l.add(0, SprintClosed, from, Data{Of: at(from - 1)})
		}
		l.add(0, SprintOpened, from, Data{Until: at(from + 1), Hours: 24, Tickets: tickets})
	}
	for n, points := range []int{5, 2, 3, 1} {
		l.add(n+1, TicketCreated, 0, Data{Cause: Plan, Type: []string{"story", "bug", "story", "bug"}[n]})
		l.add(n+1, TicketSized, 0, Data{Points: points})
		l.add(n+1, TicketReady, 0, Data{})
	}
	does := func(ticket int, days float64, mends int) {
		l.add(ticket, WorkStarted, days, Data{})
		l.uses("ada", ticket, Build, days+0.15, 10)
		l.add(ticket, WorkBuilt, days+0.2, Data{})
		if mends >= 0 {
			l.add(ticket, WorkTraced, days+0.2, Data{CausedBy: mends})
		}
		l.add(ticket, ProofPassed, days+0.3, Data{How: Seen})
	}
	l.add(0, FlowChosen, 0, Data{Hours: 24})
	sprint(0, 1)
	does(1, 0.1, -1)
	does(4, 0.5, -1) // a repair of before this was known
	sprint(1, 2, 3)
	does(2, 1.1, 1)

	s := Fold(l.events, at(1.9))
	flow, all := Sprints(l.events, s, at(1.9))
	if is := all[1]; is.Promise != 3 || is.Kept != 0 || is.Proven != 0 || is.Repair != 0 || is.Mends != 2 {
		t.Errorf("the sprint that runs is %+v", is)
	}
	if left := s.Course.leftOf(all[1], at(1.9)); len(left) != 1 || left[0].Left != 3 {
		t.Errorf("what is left of its promise is %+v", left)
	}
	does(3, 1.9, -1) // it ends in the next one
	sprint(2)
	sprint(3)
	sprint(4)
	s = Fold(l.events, at(4.5))
	flow, all = Sprints(l.events, s, at(4.5))
	if v := VelocityOf(s.Course, flow, all, at(4.5), Line{}); !slices.Equal(v.Last, []int{6, 0, 3, 0}) {
		t.Errorf("the velocity is %v", v.Last)
	}
	if line := s.Days[len(s.Days)-1].Lines; line.Proven != 9 || line.Mends != 2 {
		t.Errorf("the course has %+v", line)
	}
	once := OnceOf(s, flow, all, at(4.5))
	var said []string
	for _, one := range once {
		said = append(said, one.said())
	}
	if want := []string{"20+0+0 (0) of 2 tickets: 100", "0+0+10 (10) of 1 tickets: 0", "10+0+0 (0) of 1 tickets: 100", "nothing", "nothing"}; !slices.Equal(said, want) {
		t.Errorf("the sprints say %q, and not %q", said, want)
	}

	// The old repair turns out to be one of our own work after its sprint is over: that one stays as it was drawn.
	before := all[0]
	l.add(4, WorkTraced, 4.2, Data{CausedBy: 1})
	s = Fold(l.events, at(4.5))
	_, all = Sprints(l.events, s, at(4.5))
	if !reflect.DeepEqual(all[0], before) {
		t.Errorf("the first sprint was %+v, and is now %+v", before, all[0])
	}
	if line := s.Days[len(s.Days)-1].Lines; line.Proven != 8 || line.Mends != 3 {
		t.Errorf("and the course has %+v", line)
	}
	if last := Fold(l.events, at(4.3)).Days[4].Moves; !reflect.DeepEqual(last, []Move{{Ticket: 4, Cause: Mended, Scope: -1, Proven: -1}}) {
		t.Errorf("and the day says %+v", last)
	}
}

// A project without sprints has the same for its days, and each of them ends at midnight.
func TestTheDaysOfAProjectWithoutSprints(t *testing.T) {
	l := &tale{t: t}
	l.comes(1, 1, "story", 0)
	l.uses("ada", 1, Build, 0.1, 10)
	l.add(1, RoundRed, 0.2, Data{How: "check"})
	l.uses("ada", 1, Build, 1.1, 10)
	s := Fold(l.events, at(2))
	var said []string
	for _, one := range OnceOf(s, Flow{Off: true}, nil, at(2)) {
		said = append(said, fmt.Sprint(one.From.Format("02 15:04 "), one.said()))
	}
	if want := []string{"10 00:00 10+0+0 (0) of 0 tickets: 100", "11 00:00 0+0+10 (0) of 0 tickets: 0", "12 00:00 nothing"}; !slices.Equal(said, want) {
		t.Errorf("the days say %q", said)
	}
	if got := OnceOf(State{}, Flow{}, nil, at(2)); got == nil || len(got) != 0 {
		t.Errorf("a project without a ticket says %v", got)
	}
}

// Whatever happens, in whatever order it is learned: no token is lost or counted twice, the list adds up to the number, and what
// stood there at a time stays what it was.
func TestWorkDoneAgainAddsUp(t *testing.T) {
	for seed := range uint64(40) {
		events := busy(seed)
		whole := Fold(events, at(14))
		for _, days := range []float64{2, 5, 9, 14} {
			then := Fold(events, at(days))
			if then.Opened.IsZero() {
				continue
			}
			is := then.OnceUntil(at(days))
			if was := whole.costAt([]time.Time{at(days)})[0].once(&costs{}); was.All() != is.All() || was.Again != is.Again || was.Checks != is.Checks {
				t.Errorf("seed %d, %g days: it was %+v, and is now %+v", seed, days, is, was)
			}
			var used, cost int64
			for _, e := range once(events) {
				if e.Kind == TokensUsed && !e.Learned.After(at(days)) {
					used += spent(&e.Data)
				}
			}
			for _, a := range then.DoneAgain(time.Time{}, at(days)) {
				cost += a.Cost()
				if a.Tokens < 0 || a.Price < 0 || a.Used < 0 || a.Times < 1 {
					t.Errorf("seed %d, %g days: %+v", seed, days, a)
				}
			}
			if is.All() != used || cost != is.Again {
				t.Errorf("seed %d, %g days: %d tokens, and it says %+v; the list has %d", seed, days, used, is, cost)
			}
		}
	}
}

// The corner of the scores says the same as the sprint and the ticket, from the first ticket on, and of how few it is made.
func TestTheScoreOfWorkDoneAgain(t *testing.T) {
	l := &tale{t: t}
	l.add(0, ScoresRuled, 0, Data{Version: onceRules})
	l.comes(1, 5, "story", 0)
	scores := func(days float64) Scores { return Fold(l.events, at(days)).Scores(at(days)) }
	expects := func(days float64, want string, few bool) Axis {
		t.Helper()
		is := scores(days).Now
		says(t, is, "once", want)
		if last := is[len(is)-1]; last.Axis != "once" || last.few() != few {
			t.Errorf("after %g days the last corner is %+v", days, last)
		}
		return is[len(is)-1]
	}
	expects(0.1, "- once.again | again - no_tokens | red - no_tokens | repairs - no_tokens | read - unread | tickets 0 (0/5)", false)
	l.uses("ada", 1, Build, 0.2, 60)
	expects(0.3, "100 | again 100 (0/60000) | red 100 (0/60000) | repairs 100 (0/60000) | read - unread | tickets 0 (0/5)", true)
	l.add(1, RoundRed, 0.4, Data{How: "check"})
	l.uses("ada", 1, Build, 0.5, 30)
	l.add(1, FilesRead, 0.5, Data{Tries: 8, Times: 2})
	l.uses("eli", 1, Review, 0.6, 10)
	l.add(1, WorkBuilt, 0.7, Data{})
	l.add(1, ProofPassed, 0.8, Data{How: Seen})
	is := expects(1, "70 | again 70 (30000/100000) | red 70 (30000/100000) | repairs 100 (0/100000) | read 75 (2/8) | tickets 20 (1/5)", true)
	if is.Low != onceRed || !slices.Equal(is.Parts[0].Tickets, []int{1}) || is.Parts[1].Many != 1 || is.Parts[2].Many != 0 || is.Parts[0].Doing != nil {
		t.Errorf("behind it is %+v", is)
	}

	// The dearest one is first. What the repair took is behind the ticket that it repairs.
	for n := 2; n <= 5; n++ {
		l.comes(n, 1, map[bool]string{true: "bug", false: "story"}[n == 2], 1+float64(n)/10)
		l.uses("ben", n, Build, 1.1+float64(n)/10, 50)
		l.add(n, WorkBuilt, 1.2+float64(n)/10, Data{})
		if n == 2 {
			l.add(n, WorkTraced, 1.2+float64(n)/10, Data{CausedBy: 1})
		}
		l.add(n, ProofPassed, 1.2+float64(n)/10, Data{How: Seen})
	}
	l.comes(6, 1, "story", 2)
	l.add(6, RoundRed, 2, Data{How: "check"})
	l.uses("ben", 6, Build, 2.1, 100)
	is = expects(2.5, "55 | again 55 (180000/400000) | red 68 (130000/400000) | repairs 88 (50000/400000) | read 75 (2/8) | tickets 100 (5/5)", false)
	if is.Low != onceRed || !slices.Equal(is.Parts[0].Tickets, []int{6, 1}) || !slices.Equal(is.Parts[1].Tickets, []int{6, 1}) || !slices.Equal(is.Parts[2].Tickets, []int{1}) || !slices.Equal(is.Parts[0].Doing, []int{6}) {
		t.Errorf("behind it is %+v", is)
	}

	// It looks at the last days. While the project rests it is that of all its days.
	l.comes(7, 1, "story", 9)
	l.uses("ben", 7, Build, 9.2, 10)
	expects(9.5, "100 | again 100 (0/10000) | red 100 (0/10000) | repairs 100 (0/10000) | read - unread | tickets 0 (0/5)", true)
	expects(30, "56 | again 56 (180000/410000) | red 68 (130000/410000) | repairs 88 (50000/410000) | read 75 (2/8) | tickets 100 (5/5)", false)
}

// Nobody hears that the number fell while it is made of a few tickets.
func TestAFewTicketsHaveNotFallen(t *testing.T) {
	for _, many := range []int{4, 6} {
		l := &tale{t: t}
		l.add(0, ScoresRuled, 0, Data{Version: onceRules})
		for n := 1; n <= many; n++ {
			l.comes(n, 1, "story", 0)
			l.uses("ada", n, Build, 0.1, 10)
			l.add(n, ProofPassed, 0.2, Data{How: Seen})
		}
		l.comes(7, 1, "story", 2)
		l.add(7, RoundRed, 2, Data{How: "check"})
		l.uses("ada", 7, Build, 2.1, 40)
		if is := Fold(l.events, at(3)).Scores(at(3)); (is.Fell != nil && is.Fell.Axis == "once") != (many >= limits.Get(limits.AgainFew).Shipped) {
			t.Errorf("with %d finished tickets %+v fell", many, is.Fell)
		}
	}
}
