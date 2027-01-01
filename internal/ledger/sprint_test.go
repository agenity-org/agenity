package ledger

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"
)

// looked is a project with a program that looks at its sprints.
type looked struct {
	t      *testing.T
	in     *time.Location
	events []Event
	counts Counting
}

func zone(t *testing.T, name string) *time.Location {
	t.Helper()
	in, err := time.LoadLocation(name)
	if err != nil {
		t.Fatal(err)
	}
	return in
}

// did is something that happens, and that the log knows at once.
func (w *looked) did(at time.Time, ticket int, kind Kind, d Data) {
	w.events = append(w.events, event(fmt.Sprintf("w%04d", len(w.events)), ticket, kind, at, d))
}

func (w *looked) looks(now time.Time) {
	w.t.Helper()
	is := State{}
	if slices.ContainsFunc(w.events, func(e Event) bool { return e.Learned.After(now) }) { // written down for later
		is = Show(w.events, now)
	} else {
		is = w.counts.Show(w.events, now)
	}
	for _, e := range Due(w.events, is, now, w.in, 80) {
		if err := Check(e); err != nil {
			w.t.Fatalf("%s: %v", now, err)
		}
		if e.At.After(now) {
			w.t.Fatalf("at %s it says that something was at %s", now, e.At)
		}
		e.Learned = now
		w.events = append(w.events, e)
	}
}

// until looks each minute.
func (w *looked) until(from, to time.Time) {
	w.t.Helper()
	for ; !from.After(to); from = from.Add(time.Minute) {
		w.looks(from)
	}
}

func (w *looked) sprints(now time.Time) []Sprint {
	_, all := Sprints(w.events, Show(w.events, now), now)
	return slices.DeleteFunc(all, func(s Sprint) bool { return !s.From.Before(now) })
}

// ready makes tickets that can be promised, each of so many points.
func (w *looked) ready(at time.Time, from, to, points int) {
	for n := from; n <= to; n++ {
		w.did(at, n, TicketCreated, Data{})
		w.did(at, n, TicketSized, Data{Points: points})
		w.did(at, n, TicketReady, Data{})
	}
}

// clocks says when each one ran, by the clock of the project.
func (w *looked) clocks(now time.Time) string {
	var all []string
	for _, s := range w.sprints(now) {
		all = append(all, s.From.In(w.in).Format("2 15:04")+"-"+s.Until.In(w.in).Format("15:04"))
	}
	return strings.Join(all, ", ")
}

// One day of a project, by hand: what is promised, kept, added and comes back.
func TestWhatASprintBrings(t *testing.T) {
	w := &looked{t: t, in: zone(t, "Asia/Muscat")}
	at := func(clock string) time.Time {
		hour, err := time.ParseInLocation("2006-01-02 15:04", "2027-01-11 "+clock, w.in)
		if err != nil {
			t.Fatal(err)
		}
		return hour
	}
	w.ready(at("08:00"), 1, 7, 3)
	w.ready(at("08:00"), 15, 15, 5) // that of Agenity itself counts nowhere
	w.did(at("08:00"), 15, TicketOwn, Data{})
	w.did(at("08:20"), 15, WorkStarted, Data{})
	w.did(at("08:30"), 1, WorkStarted, Data{})
	w.until(at("08:00"), at("09:00"))
	if got := w.clocks(at("09:00")); got != "" {
		t.Errorf("with seven tickets there is one: %s", got)
	}
	w.ready(at("09:00"), 8, 14, 3)
	w.did(at("09:00"), 14, TicketTyped, Data{Type: "bug"})
	w.did(at("09:00"), 20, TicketCreated, Data{}) // a wish
	w.until(at("09:01"), at("10:00"))
	if got := w.clocks(at("10:00")); got != "11 09:01-12:00" {
		t.Errorf("the work begins at nine: %s", got)
	}
	w.did(at("10:30"), 1, ProofPassed, Data{How: Seen})
	w.did(at("11:00"), 2, WorkStarted, Data{})
	w.did(at("11:30"), 2, ProofPassed, Data{How: Seen})
	w.did(at("11:40"), 3, WorkStarted, Data{})
	w.until(at("10:01"), at("12:01"))
	// 6 points in 3 hours less a minute: 2.01 an hour, so four fifths of 8.04 for four hours. That are two tickets, what is in work first.
	all := w.sprints(at("12:01"))
	if len(all) != 2 || all[0].Promised != nil || all[0].New != 6 || !all[0].Over || all[0].Added != nil || all[0].Short() {
		t.Fatalf("the first one promises nothing, and brings 6 points: %+v", all)
	}
	if s := all[1]; fmt.Sprint(s.Promised) != "[3 4]" || s.Goal != 3 || s.Promise != 6 || s.Kept != 0 || s.Over {
		t.Errorf("the second one: %+v", s)
	}
	for why, choice := range map[string][]int{"are 9 points": {4, 5, 6}, "one of the promised": {}, "#2 is not open": {2, 5}, "does not say when it is proven": {5, 20}, "no ticket #99": {5, 99}} {
		if _, err := Promises(w.events, Show(w.events, at("12:05")), at("12:05"), 15*time.Minute, choice, slices.Max(append(choice, 0))); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%v can be promised: %v, and not %q", choice, err, why)
		}
	}
	chosen, err := Promises(w.events, Show(w.events, at("12:05")), at("12:05"), 15*time.Minute, []int{14, 3, 3}, 14)
	if err != nil || Check(chosen) != nil {
		t.Fatal(err, Check(chosen))
	}
	chosen.Learned = chosen.At
	w.events = append(w.events, chosen)
	if _, err = Promises(w.events, Show(w.events, at("12:20")), at("12:20"), 15*time.Minute, []int{4, 5}, 4); err == nil || !strings.Contains(err.Error(), "first 15 minutes") {
		t.Errorf("after twenty minutes: %v", err)
	}
	w.did(at("13:00"), 5, WorkStarted, Data{}) // nobody has promised that
	w.did(at("13:10"), 1, TicketReopened, Data{})
	w.did(at("13:20"), 14, WorkStarted, Data{})
	w.did(at("14:20"), 14, ProofPassed, Data{How: Seen})
	w.did(at("14:30"), 15, ProofPassed, Data{How: Seen})
	w.did(at("15:00"), 3, WorkSubmitted, Data{Pull: 1})
	w.until(at("12:06"), at("16:00"))
	s := w.sprints(at("16:00"))[1]
	want := Sprint{From: s.From, Until: s.Until, Over: true, Hours: 4, Goal: 14, Promised: []int{3, 14}, Promise: 6, Kept: 3, Added: []int{5}, AddedFor: 3, Back: []int{1}, BackFor: 3, Repair: 3, Proven: 3, Held: Ready, HeldFor: 80*60 + 60*60}
	if !reflect.DeepEqual(s, want) || !s.Short() || !s.Until.Equal(at("16:00")) {
		t.Errorf("the second one was\n%+v, and not\n%+v", s, want)
	}
	for i, change := range []int{99, 0, 20, 5} { // nothing, and then there is something after all
		now := at("16:05").Add(time.Duration(i) * time.Second)
		e, err := Reviews(w.events, Show(w.events, now), now, change)
		if (err == nil) != (i == 1 || i == 2) {
			t.Fatalf("a review that names #%d: %v", change, err)
		}
		if err != nil {
			continue
		}
		e.Learned = now
		w.events = append(w.events, e)
		if s = w.sprints(now.Add(time.Second))[1]; s.Change != change || !s.Reviewed {
			t.Errorf("what is done in another way: %+v", s)
		}
	}
	// What comes later belongs to the next one, and this one keeps what it had.
	w.did(at("16:30"), 14, TicketReopened, Data{})
	w.did(at("16:40"), 3, ProofPassed, Data{How: Seen})
	if s = w.sprints(at("17:00"))[1]; s.Kept != 3 || s.Repair != 3 {
		t.Errorf("it changes when it is over: %+v", s)
	}
}

// A sprint costs the lines nothing: the same history with sprints and without has the same days, the same steps and the same end.
func TestASprintMovesNoLine(t *testing.T) {
	in := zone(t, "Europe/Berlin")
	for seed := range uint64(12) {
		w := &looked{t: t, in: in}
		w.plays(seed, nil)
		now := noon.Add(4 * day)
		if e, err := Reviews(w.events, Show(w.events, now), now, 0); err != nil {
			t.Fatal(err)
		} else {
			e.Learned, e.Data.Tickets = now, []int{7}
			w.events = append(w.events, e)
		}
		without := slices.DeleteFunc(slices.Clone(w.events), func(e Event) bool { return strings.HasPrefix(string(e.Kind), "sprint.") })
		if len(without) == len(w.events) {
			t.Fatalf("seed %d: there are no sprints", seed)
		}
		with, not := Show(w.events, now), Show(without, now)
		if !reflect.DeepEqual(with.Days, not.Days) || !reflect.DeepEqual(with.Tickets, not.Tickets) || !reflect.DeepEqual(with.Course.When(now), not.Course.When(now)) {
			t.Errorf("seed %d: with sprints it is another project", seed)
		}
	}
}

// plays lets a project go on for four days, with somebody who looks each five minutes but not while they are away. While
// nobody looks nothing happens either: the agents work under the same program.
func (w *looked) plays(seed uint64, away func(time.Time) bool) {
	r := rand.New(rand.NewPCG(seed, 3))
	w.ready(noon, 1, 40, 3)
	stands := map[int]Kind{}
	for at := noon; at.Before(noon.Add(4 * day)); at = at.Add(5 * time.Minute) {
		n, does := 1+r.IntN(40), r.IntN(3) == 0
		if away != nil && away(at) {
			continue
		}
		if night := at.Hour() >= 22; does && !night {
			next := map[Kind]Kind{"": WorkStarted, WorkStarted: ProofPassed, ProofPassed: TicketReopened, TicketReopened: ProofPassed}[stands[n]]
			if next != TicketReopened || r.IntN(6) == 0 {
				w.did(at.Add(-time.Second), n, next, Data{})
				stands[n] = next
			}
		}
		w.looks(at)
	}
}

// The program is away when a sprint ends, for an hour or for a night. What the log says afterwards of the sprints that it was there
// for is what it says when nobody was away, and in the hours in which it was away all the time there was none.
func TestASprintEndsWhileNobodyLooks(t *testing.T) {
	in := zone(t, "Asia/Muscat") // noon is 16:00 there, an end of a sprint
	away := func(from, to time.Duration) func(time.Time) bool {
		return func(at time.Time) bool { return !at.Before(noon.Add(from)) && at.Before(noon.Add(to)) }
	}
	// An hour around the end at 20:00. The one that keeps looking has the same work, for nothing happens in that hour.
	for seed := range uint64(8) {
		gone := away(3*time.Hour+30*time.Minute, 4*time.Hour+30*time.Minute)
		one, other := &looked{t: t, in: in}, &looked{t: t, in: in}
		one.plays(seed, gone)
		looked := noon
		for _, e := range one.events { // the same history, with a look each minute
			if strings.HasPrefix(string(e.Kind), "sprint.") || e.At.After(noon.Add(day)) {
				continue
			}
			for ; looked.Before(e.Learned); looked = looked.Add(time.Minute) {
				other.looks(looked)
			}
			other.events = append(other.events, e)
		}
		other.until(looked, noon.Add(day))
		if a, b := one.clocks(noon.Add(day)), other.clocks(noon.Add(day)); !strings.Contains(a, "10 20:00-00:00") || a != b {
			t.Errorf("seed %d: away for an hour it is %s, and else %s", seed, a, b)
		}
		a, b := one.sprints(noon.Add(day)), other.sprints(noon.Add(day))
		if len(a) != len(b) {
			continue
		}
		for i := range a {
			a[i].From, a[i].Until, b[i].From, b[i].Until = b[i].From.UTC(), b[i].Until.UTC(), b[i].From.UTC(), b[i].Until.UTC()
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("seed %d: away for an hour %+v and else %+v", seed, a, b)
		}
	}
	w := &looked{t: t, in: in}
	w.plays(1, away(3*time.Hour, 14*time.Hour))
	if got := w.clocks(noon.Add(day)); !strings.HasPrefix(got, "10 16:10-20:00, 11 06:00-08:00, 11 08:00-12:00") {
		t.Errorf("away for a night: %s", got)
	}
}

// Each ends at the hours that stand on the clock of the project, also on the days on which that clock changes.
func TestWhenASprintEnds(t *testing.T) {
	for _, c := range []struct {
		zone, from string
		hours      int
		want       string
	}{
		{"Asia/Muscat", "2027-01-10 09:20", 4, "12:00 16:00 20:00 00:00 04:00"},
		{"Asia/Muscat", "2027-01-10 10:30", 4, "16:00 20:00 00:00 04:00 08:00"}, // else the first one had an hour and a half
		{"Asia/Kolkata", "2027-01-10 09:20", 2, "12:00 14:00 16:00 18:00 20:00"},
		{"Europe/Berlin", "2027-03-27 20:00", 4, "00:00 04:00 08:00 12:00 16:00"},
		{"Europe/Berlin", "2027-03-28 00:00", 2, "04:00 06:00 08:00 10:00 12:00"}, // there is no two o'clock
		{"Europe/Berlin", "2027-10-31 00:00", 2, "02:00 04:00 06:00 08:00 10:00"},
		{"Europe/Berlin", "2027-03-27 09:00", 24, "00:00 00:00 00:00 00:00 00:00"},
	} {
		in := zone(t, c.zone)
		at, err := time.ParseInLocation("2006-01-02 15:04", c.from, in)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for range 5 {
			next := Flow{Hours: c.hours}.ends(at)
			if long := next.Sub(at); 2*long < time.Duration(c.hours)*time.Hour || long > time.Duration(3*c.hours)*time.Hour/2+time.Hour {
				t.Errorf("%s, %s: one from %s to %s", c.zone, c.from, at, next)
			}
			got, at = append(got, next.Format("15:04")), next
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s, from %s each %d hours: %v, and not %s", c.zone, c.from, c.hours, got, c.want)
		}
	}
}

// The person switches them off and on again, and chooses another length.
func TestThePersonWantsItInAnotherWay(t *testing.T) {
	w := &looked{t: t, in: time.UTC}
	w.ready(noon, 1, 20, 3)
	w.did(noon, 1, WorkStarted, Data{})
	w.until(noon, noon.Add(time.Hour))
	w.did(noon.Add(time.Hour), 0, FlowChosen, Data{Back: true})
	w.until(noon.Add(time.Hour), noon.Add(6*time.Hour))
	if got := w.clocks(noon.Add(6 * time.Hour)); got != "10 12:00-13:00" {
		t.Errorf("they are off after an hour: %s", got)
	}
	w.did(noon.Add(6*time.Hour), 0, FlowChosen, Data{Hours: 2, Zone: "Asia/Muscat"}) // 22:00 there
	w.until(noon.Add(6*time.Hour), noon.Add(9*time.Hour))
	w.in = zone(t, "Asia/Muscat")
	if got := w.clocks(noon.Add(9 * time.Hour)); got != "10 16:00-17:00, 10 22:00-00:00, 11 00:00-02:00" {
		t.Errorf("and on again, by another clock: %s", got)
	}
	w.did(noon.Add(9*time.Hour), 0, FlowChosen, Data{Hours: 24, Zone: "Asia/Muscat"})
	w.until(noon.Add(9*time.Hour), noon.Add(11*time.Hour))
	if got := w.clocks(noon.Add(11 * time.Hour)); !strings.HasSuffix(got, "11 00:00-02:00, 11 02:00-00:00") {
		t.Errorf("a day long: %s", got)
	}
	for why, d := range map[string]Data{"not 3": {Hours: 3}, "time zone": {Hours: 4, Zone: "Asia/Atlantis"}} {
		if err := Check(event("x", 0, FlowChosen, noon, d)); err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("%+v can be chosen: %v", d, err)
		}
	}
}

// The length that fits is the shortest one in which most tickets come through, and nobody names one from a handful.
func TestWhichLengthFits(t *testing.T) {
	for took, want := range map[time.Duration]int{time.Hour: 2, 3 * time.Hour: 4, 5 * time.Hour: 24, 40 * time.Hour: 24} {
		var events []Event
		for n := 1; n <= 20; n++ {
			at := noon.Add(time.Duration(n) * time.Minute)
			events = append(events, event(fmt.Sprint("c", n), n, TicketCreated, noon, Data{}), event(fmt.Sprint("s", n), n, WorkStarted, at, Data{}), event(fmt.Sprint("p", n), n, ProofPassed, at.Add(took), Data{How: Seen}))
		}
		now := noon.Add(10 * day)
		if got := Fits(Show(events, now), 3, now); got != want {
			t.Errorf("they take %s, and %d hours fit", took, got)
		}
		if a, b := Fits(Show(events, now), 2, now), Fits(Show(events[:57], now), 9, now); a != 0 || b != 0 {
			t.Errorf("after two sprints %d hours fit, and with 19 tickets %d", a, b)
		}
	}
}
