package ledger

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// A sprint is a stretch of the clock, and no work begins, stops or waits because of it (docs/adr/0035, 20 to 26).
// The log has its beginning with what is promised, and its end. All else is counted here, from how the tickets
// stood at these two moments. So its numbers are those of the burn-down at the same time.

// Flow is how a project wants it.
type Flow struct {
	Off   bool      `json:"off,omitempty"`
	Hours int       `json:"hours"`          // how long one lasts
	Zone  string    `json:"zone,omitempty"` // whose clock it is: that of the page on which it was chosen
	Since time.Time `json:"-"`
}

const (
	needOpen     = 8  // tickets, or there is nothing to choose from
	needSprints  = 3  // so many show what the next one can bring, and which length fits
	needTimed    = 20 // proven tickets of which it is known how long they took, before a length is named
	apartBy      = 2  // points: so much more or less may they be
	shownSprints = 60
)

// ByLimits is the Why of a FlowChosen that follows the limit of how long a sprint lasts (docs/adr/0080). One without it is from before
// that was a limit: a person has chosen it for the project.
const ByLimits = "limits"

// FlowSaid is how the sprints are by the log, and whether a person has said so before that was a limit.
func FlowSaid(events []Event) (f Flow, direct bool) {
	f, _ = noted(events)
	var last *Event
	for i := range events {
		if e := &events[i]; e.Kind == FlowChosen && (last == nil || !e.At.Before(last.At)) {
			last = e
		}
	}
	return f, last != nil && last.Data.Why != ByLimits
}

// Sprint is one of them. Its points are those of the board.
type Sprint struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
	Over  bool      `json:"over,omitempty"`
	Hours int       `json:"hours"`

	Goal     int   `json:"goal,omitempty"` // one of the promised tickets
	Promised []int `json:"promised,omitempty"`
	Promise  int   `json:"promise"` // their points when it began
	Kept     int   `json:"kept"`    // and of these, what is proven

	Added    []int `json:"added,omitempty"` // begun or proven in it, and nobody had promised it
	AddedFor int   `json:"added_points"`
	Back     []int `json:"back,omitempty"` // proven before, and it does not work
	BackFor  int   `json:"back_points"`

	New    int `json:"new"` // proven in it, by the colours of the lines
	Keep   int `json:"keep"`
	Repair int `json:"repair"`
	Learn  int `json:"learn"`
	Proven int `json:"proven"` // all four
	Net    int `json:"net"`    // without what came back: what it has brought
	Mends  int `json:"mends"`  // proven in it too, and no progress: what repairs our own work of the last days

	Held    string `json:"held,omitempty"`     // where its tickets lay the longest with nobody at work on them: Ready, InReview or Unproven
	HeldFor int    `json:"held_for,omitempty"` // seconds, all of them together

	Change   int  `json:"change,omitempty"`   // the ticket for the one thing that is done in another way from now on
	Reviewed bool `json:"reviewed,omitempty"` // whoever leads has said whether there is one
}

// Has says whether a ticket belongs to it: it is promised, or somebody has begun with it in between.
func (s *Sprint) Has(ticket int) bool {
	return s != nil && (slices.Contains(s.Promised, ticket) || slices.Contains(s.Added, ticket))
}

// Short says that there is something to learn from it.
func (s Sprint) Short() bool { return s.Over && (s.Kept < s.Promise || len(s.Back) > 0) }

func isZone(name string) bool {
	_, err := time.LoadLocation(name)
	return err == nil && name != "Local"
}

// Clock is whose clock it is, or this one while nobody has said that.
func (f Flow) Clock(or *time.Location) *time.Location {
	if in, err := time.LoadLocation(f.Zone); err == nil && f.Zone != "" {
		return in
	}
	return or
}

// next is the first hour after a time at which a sprint ends. An hour that the clock leaves out ends none.
func (f Flow) next(t time.Time) time.Time {
	for h := f.Hours; ; h += f.Hours {
		if at := time.Date(t.Year(), t.Month(), t.Day(), h, 0, 0, 0, t.Location()); at.After(t) && (at.Hour() == h%24 || f.Hours == 24) {
			return at
		}
	}
}

// ends is when one ends that begins at a time. A piece that is shorter than half of one belongs to the next.
func (f Flow) ends(from time.Time) time.Time {
	at := f.next(from)
	if 2*at.Sub(from) < time.Duration(f.Hours)*time.Hour {
		at = f.next(at)
	}
	return at
}

// Sprints are those of a project, the first one first, and how it wants them. is is what Show has counted of the same
// events. Of a long history it gives the last ones.
func Sprints(events []Event, is State, now time.Time) (Flow, []Sprint) {
	flow, all := noted(events)
	all = all[max(0, len(all)-shownSprints):]
	for i := range all {
		all[i].count(is.Course, now)
	}
	return flow, all
}

// Runs is the one that runs now, nil when none does.
func Runs(events []Event, is State, now time.Time) *Sprint {
	_, all := noted(events)
	if len(all) == 0 || all[len(all)-1].Over {
		return nil
	}
	s := all[len(all)-1]
	s.count(is.Course, now)
	return &s
}

// noted is what the log says of them, without what they brought.
func noted(events []Event) (Flow, []Sprint) {
	flow, all := Flow{Hours: limits.Reads(nil).Of("", limits.SprintHours)}, []Sprint(nil) // as shipped, or the log says it
	of := func(e *Event) *Sprint {
		if i := slices.IndexFunc(all, func(s Sprint) bool { return s.From.Equal(e.Data.Of) }); i >= 0 {
			return &all[i]
		}
		return &Sprint{} // of one that this log does not have
	}
	var its []*Event
	for i := range events {
		if slices.Contains([]Kind{FlowChosen, SprintOpened, SprintPromised, SprintClosed, SprintReviewed}, events[i].Kind) {
			its = append(its, &events[i])
		}
	}
	slices.SortFunc(its, func(a, b *Event) int { return cmp.Or(a.At.Compare(b.At), before(a, b)) })
	for _, e := range its {
		switch d := &e.Data; e.Kind {
		case FlowChosen:
			if flow.Off, flow.Since = d.Back, e.At; !d.Back { // or how it was before they were switched off stays
				flow.Hours, flow.Zone = d.Hours, d.Zone
			}
		case SprintOpened:
			all = append(all, Sprint{From: e.At, Until: d.Until, Hours: d.Hours, Promised: d.Tickets, Goal: d.Goal})
			flow.Zone = cmp.Or(flow.Zone, d.Zone)
		case SprintPromised:
			of(e).Promised, of(e).Goal = d.Tickets, d.Goal
		case SprintClosed:
			of(e).Until, of(e).Over = e.At, true
		case SprintReviewed:
			if of(e).Reviewed = true; len(d.Tickets) > 0 {
				of(e).Change = d.Tickets[0]
			}
		}
	}
	return flow, all
}

func begunIn(place string) bool { return place == InWork || place == InReview || place == Unproven }

func (s *Sprint) count(c Course, now time.Time) {
	end := s.Until
	if !s.Over {
		end = now
	}
	first, last := c.At(s.From), c.At(end)
	lay := map[string]time.Duration{}
	for _, w := range c.Ways {
		if w.Own {
			continue
		}
		was, is, promised := w.At(first), w.At(last), slices.Contains(s.Promised, w.Number)
		if is.Mends { // it was promised before anybody knew that
			if was.Place != Proven && is.Place == Proven {
				s.Mends += is.Points
			}
			is.Points, was.Points = 0, 0
		}
		if promised {
			s.Promise += was.Points
		}
		switch proven := is.Place == Proven; {
		case was.Place == Proven && !proven && is.Place != "":
			s.Back, s.BackFor = append(s.Back, w.Number), s.BackFor+was.Points
		case was.Place != Proven && proven:
			*map[string]*int{New: &s.New, Keep: &s.Keep, Repair: &s.Repair, Learn: &s.Learn}[Colour(w.Type)] += is.Points
			if promised {
				s.Kept += was.Points
			}
		}
		added := !promised && len(s.Promised) > 0 && was.Place != Proven && (is.Place == Proven || begunIn(is.Place) && !begunIn(was.Place))
		if added {
			s.Added, s.AddedFor = append(s.Added, w.Number), s.AddedFor+is.Points
		}
		if promised || added {
			w.lay(lay, c, s.From, end)
		}
	}
	s.Proven = s.New + s.Keep + s.Repair + s.Learn
	if s.Net = s.Proven - s.BackFor; !s.Over {
		return // it would be another one with each second
	}
	for _, place := range []string{Ready, InReview, Unproven} {
		if took := int(lay[place] / time.Second); took > s.HeldFor {
			s.Held, s.HeldFor = place, took
		}
	}
}

// lay adds how long the ticket was where between two times.
func (w *Way) lay(where map[string]time.Duration, c Course, from, to time.Time) {
	for i, s := range w.Steps {
		at, ends := c.Moments[s.From].At, to
		if i+1 < len(w.Steps) {
			ends = c.Moments[w.Steps[i+1].From].At
		}
		if at.Before(from) {
			at = from
		}
		if ends.After(to) {
			ends = to
		}
		if s.Place == Wishes {
			s.Place = Ready // for the sprint both are not begun
		}
		if ends.After(at) {
			where[s.Place] += ends.Sub(at)
		}
	}
}

// Due is what the log does not say yet of its sprints at a time: that one is over, and that one has begun. The same log
// gives the same, also when nobody has asked for hours. or is whose clock it is while the log names none, and share how much of 100
// points that the last ones have brought the next one promises: the rest is for what comes in.
func Due(events []Event, is State, now time.Time, or *time.Location, share int) (due []Event) {
	if len(events) == 0 || is.Opened.IsZero() {
		return nil
	}
	flow, all := noted(events)
	in := flow.Clock(or)
	says := func(kind Kind, at time.Time, d Data) {
		project := events[0].Project
		due = append(due, Event{ID: ServerID(project, kind, at.Unix()), Project: project, Kind: kind, At: at, Data: d, From: Own})
	}
	var from time.Time
	if len(all) > 0 {
		last := &all[len(all)-1]
		if !last.Over {
			if flow.Off && flow.Since.After(last.From) && flow.Since.Before(last.Until) {
				last.Until = flow.Since
			}
			if last.Until.After(now) {
				return nil
			}
			last.Over = true
			says(SprintClosed, last.Until, Data{Of: last.From})
		}
		// The next one follows it without a gap, when somebody worked at that moment and it would run now.
		if from = last.Until.In(in); flow.Since.After(last.Until) || !flow.ends(from).After(now) || !runs(is.Course, from) {
			from = time.Time{}
		}
	}
	if flow.Off {
		return due
	}
	if from.IsZero() {
		if from = now.In(in); !runs(is.Course, from) || len(all) > 0 && !from.After(all[len(all)-1].Until) {
			return due
		}
	}
	until := flow.ends(from)
	d := Data{Until: until, Hours: flow.Hours, Zone: in.String()}
	if !isZone(d.Zone) { // the clock of this computer, and another one can read the log
		d.Zone = ""
	}
	d.Tickets, d.Goal = promise(is.Course, from, all, until.Sub(from), share, nil)
	says(SprintOpened, from, d)
	return due
}

// runs says whether there is enough to do at a time, and somebody at work.
func runs(c Course, at time.Time) bool {
	open, works, place := 0, false, c.At(at)
	for _, w := range c.Ways {
		if is := w.At(place).Place; !w.Own && is != "" && is != Parked && is != Proven {
			open++
			works = works || is == InWork
		}
	}
	return open >= needOpen && works
}

// promise is what one promises that lasts so long: what is begun first, then what is ready, as much of it as the last ones let
// us expect. Its goal is the biggest of them. only leaves out all others, nil leaves out none.
func promise(c Course, from time.Time, all []Sprint, long time.Duration, share int, only func(w *Way, place string) bool) (tickets []int, goal int) {
	if len(all) == 0 {
		return nil, 0
	}
	brought, hours := 0, 0.0
	for _, s := range slices.Clone(all[max(0, len(all)-needSprints):]) {
		s.count(c, from)
		brought, hours = brought+s.Net, hours+s.Until.Sub(s.From).Hours()
	}
	most := float64(brought) / hours * long.Hours() * float64(share) / 100
	if brought <= 0 {
		return nil, 0
	}
	type one struct{ number, points, order int }
	var can []one
	for place, i := c.At(from), 0; i < len(c.Ways); i++ {
		w := c.Ways[i]
		is := w.At(place)
		if order := slices.Index([]string{Unproven, InReview, InWork, Ready}, is.Place); order >= 0 && !w.Own && (only == nil || only(w, is.Place)) {
			can = append(can, one{w.Number, is.Points, order})
		}
	}
	slices.SortStableFunc(can, func(a, b one) int { return cmp.Compare(a.order, b.order) })
	biggest := 0
	for _, t := range can {
		if float64(t.points) > most {
			continue // a smaller one may fit
		}
		tickets, most = append(tickets, t.number), most-float64(t.points)
		if t.points > biggest {
			goal, biggest = t.number, t.points
		}
	}
	if len(tickets) == 0 && len(can) > 0 {
		return []int{can[0].number}, can[0].number
	}
	return tickets, goal
}

// Promises is the event that the one that runs promises these tickets instead, with this goal, or why it cannot. For so long after it
// has begun whoever leads can choose.
func Promises(events []Event, is State, now time.Time, toChoose time.Duration, tickets []int, goal int) (Event, error) {
	_, all := Sprints(events, is, now)
	if len(all) == 0 || all[len(all)-1].Over {
		return Event{}, errors.New("no sprint runs now")
	}
	s := all[len(all)-1]
	switch {
	case len(s.Promised) == 0:
		return Event{}, errors.New("this sprint promises nothing: it shows what one brings here")
	case now.Sub(s.From) > toChoose:
		return Event{}, fmt.Errorf("this sprint runs since %s, and what it promises can be chosen in its first %d minutes", s.From.Format("15:04"), int(toChoose.Minutes()))
	case !slices.Contains(tickets, goal):
		return Event{}, errors.New("the goal is one of the promised tickets")
	}
	sum, place := 0, is.Course.At(now)
	tickets = slices.Compact(slices.Sorted(slices.Values(tickets)))
	for _, n := range tickets {
		i := slices.IndexFunc(is.Course.Ways, func(w *Way) bool { return w.Number == n && !w.Own })
		if i < 0 {
			return Event{}, fmt.Errorf("there is no ticket #%d of this project", n)
		}
		switch t := is.Course.Ways[i].At(place); t.Place {
		case "", Parked, Proven:
			return Event{}, fmt.Errorf("#%d is not open, so nobody can promise it", n)
		case Wishes:
			return Event{}, fmt.Errorf("#%d does not say when it is proven, so nobody can promise it", n)
		default:
			sum += t.Points
		}
	}
	if sum < s.Promise-apartBy || sum > s.Promise+apartBy {
		return Event{}, fmt.Errorf("these are %d points, and the last sprints let us expect %d. Choose others of about that much", sum, s.Promise)
	}
	return Event{ID: NewID(), Project: events[0].Project, Kind: SprintPromised, At: now, Data: Data{Of: s.From, Tickets: tickets, Goal: goal}, From: Own}, nil
}

// Reviews is the event that whoever leads has looked back at the last one that is over, or why they cannot. change is the
// ticket for the one thing that is done in another way from now on, 0 when that is nothing.
func Reviews(events []Event, is State, now time.Time, change int) (Event, error) {
	_, all := noted(events)
	i := len(all) - 1
	if i >= 0 && !all[i].Over {
		i--
	}
	if i < 0 {
		return Event{}, errors.New("no sprint is over yet")
	}
	d := Data{Of: all[i].From}
	if all[i].Change != 0 {
		return Event{}, fmt.Errorf("this sprint has its change already: #%d. One at a time, or nobody sees what it did", all[i].Change)
	}
	if t := is.Tickets[change]; change != 0 {
		if !t.Come || t.Parked || t.Proven {
			return Event{}, fmt.Errorf("#%d is no open ticket of this project: make one for the change first", change)
		}
		d.Tickets = []int{change}
	}
	return Event{ID: NewID(), Project: events[0].Project, Kind: SprintReviewed, At: now, Data: d, From: Own}, nil
}

// Fits is the length that fits what was measured here: the shortest one in which 85 of 100 tickets come from their beginning
// to their proof, so that it can keep what it promises. 0 while too little is known.
func Fits(is State, sprints int, now time.Time) int {
	timed, usual := int64(0), 0
	for name, n := range is.Took.Until(now) {
		if len(name) > len(Within) && name[:len(Within)] == Within {
			timed += n
		}
	}
	if at := is.Course.At(now); at >= 0 {
		usual = is.Course.Moments[at].Usual
	}
	if sprints < needSprints || timed < needTimed || usual == 0 {
		return 0
	}
	for _, hours := range limits.SprintLengths {
		if usual <= hours*3600 {
			return hours
		}
	}
	return limits.SprintLengths[len(limits.SprintLengths)-1]
}
