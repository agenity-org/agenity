package ledger

import (
	"cmp"
	"slices"
	"time"
)

// What has become of a project between two moments, the plan that it began with, and how far the end has moved away
// from it (docs/adr/0066). It is all looked up in the Course, so these numbers are those of the lines at the same time.

// Moved is what happened to the backlog between two moments. It adds up to the last point: what is left changed by
// Came - Out + Sized - Done.
type Moved struct {
	Done    int    `json:"done"`              // proven, without what came back
	Came    int    `json:"came"`              // of tickets that were not there
	Out     int    `json:"out"`               // of tickets that were dropped or set aside, or turned out to repair our own work
	Sized   int    `json:"sized"`             // more points for the same work, or fewer: another size, or a ticket that was cut
	Left    int    `json:"left"`              // how much more is left
	Tickets int    `json:"tickets"`           // that many came
	Kinds   []Came `json:"kinds,omitempty"`   // and which, the most points first
	Dropped int    `json:"dropped,omitempty"` // so many tickets are Out
}

// Came is what has come in of one kind.
type Came struct {
	Kind    string `json:"kind"` // one of Signs
	Points  int    `json:"points"`
	Tickets int    `json:"tickets"`
}

// stood is what a ticket was for the lines at a moment, nothing while it was in none of them.
func (w *Way) stood(moment int) (points int, proven, there bool) {
	is := w.At(moment)
	if is.Place == "" || is.Place == Parked || is.Mends || w.apart >= 0 && moment >= w.apart {
		return 0, false, false
	}
	return is.Points, is.Place == Proven, true
}

// proven says whether somebody has seen it work at a moment, also when it repairs our own work and is in no line for that.
func (w *Way) proven(moment int) bool {
	return w.At(moment).Place == Proven && (w.apart < 0 || moment < w.apart)
}

// Between is what happened from one time to another, as it was known at the second one.
func (c Course) Between(from, to time.Time) (m Moved) {
	first, last := c.At(from), c.At(to)
	if last < 0 {
		return m
	}
	parents := map[int]*Way{}
	for _, w := range c.Ways {
		for _, child := range w.into {
			parents[child] = w
		}
	}
	// cut says that a ticket is a piece of one that was there: then it is the same work, and nothing came in.
	cut := func(w *Way) bool {
		for range len(parents) {
			if w = parents[w.Number]; w == nil {
				return false
			}
			if _, _, there := w.stood(first); there {
				return true
			}
		}
		return false
	}
	kinds := map[string]*Came{}
	for _, w := range c.Ways {
		before, wasProven, was := w.stood(first)
		now, isProven, is := w.stood(last)
		if wasProven {
			m.Done -= before
		}
		if isProven {
			m.Done += now
		}
		switch {
		case was && is:
			m.Sized += now - before
		case is && cut(w):
			m.Sized += now
		case is:
			kind := SignOf(w.Type)
			if kinds[kind] == nil {
				kinds[kind] = &Came{Kind: kind}
			}
			kinds[kind].Points, kinds[kind].Tickets = kinds[kind].Points+now, kinds[kind].Tickets+1
			m.Came, m.Tickets = m.Came+now, m.Tickets+1
		case was && len(w.into) > 0:
			m.Sized -= before
		case was:
			m.Out, m.Dropped = m.Out+before, m.Dropped+1
		}
	}
	m.Left = m.Came - m.Out + m.Sized - m.Done
	for _, kind := range kinds {
		m.Kinds = append(m.Kinds, *kind)
	}
	mostFirst(m.Kinds)
	return m
}

func mostFirst(kinds []Came) {
	slices.SortFunc(kinds, func(a, b Came) int {
		return cmp.Or(b.Points-a.Points, slices.Index(Signs, a.Kind)-slices.Index(Signs, b.Kind))
	})
}

// Done is a ticket that was proven.
type Done struct {
	Ticket int       `json:"number"`
	Kind   string    `json:"kind"` // one of Signs
	Points int       `json:"points"`
	By     string    `json:"by,omitempty"` // the agent that did it, "" for a person or when nobody knows
	At     time.Time `json:"at"`
}

// Finished are the tickets that were not proven at one time and are at another, the last one first. Their points are not
// always Moved.Done: something can have come back. One that repairs our own work has none.
func (c Course) Finished(from, to time.Time) (all []Done) {
	was, is := c.At(from), c.At(to)
	for _, w := range c.Ways {
		if points, _, _ := w.stood(is); w.proven(is) && !w.proven(was) {
			by, at := w.provenAt(is)
			all = append(all, Done{Ticket: w.Number, Kind: SignOf(w.Type), Points: points, By: by, At: c.Moments[at].At})
		}
	}
	slices.SortFunc(all, func(a, b Done) int { return cmp.Or(b.At.Compare(a.At), b.Ticket-a.Ticket) })
	return all
}

// provenAt is who had a ticket that is proven at a moment, and since which one it is.
func (w *Way) provenAt(is int) (by string, at int) {
	by = w.At(is).Who
	for i, s := range slices.Backward(w.Steps) {
		if s.From <= is && (i == 0 || w.Steps[i-1].Place != Proven) {
			return by, s.From
		}
	}
	return by, is
}

// FirstPlan is the backlog as it was at the end of the first day on which more than half of its tickets had a size. What
// comes in later is no part of it. It does not change any more: the log is never written anew, so whoever reads
// it again finds the same.
type FirstPlan struct {
	Is      string    `json:"is"`          // Stands, or why there is none yet
	At      time.Time `json:"at,omitzero"` // the midnight with which it stands. Today: the next one
	Scope   int       `json:"scope,omitempty"`
	Left    int       `json:"left,omitempty"`
	Tickets int       `json:"tickets"`
	Sized   int       `json:"sized"` // so many of them had a size
	Need    int       `json:"need,omitempty"`
}

// What a first plan is.
const (
	Stands  = "stands"
	Today   = "today"   // most tickets have a size, and the day is not over
	Unsized = "unsized" // too few tickets have a size
	Few     = "few"     // there are fewer than NeedTickets
)

// NeedTickets are in a backlog before anybody calls it a plan. A project often begins with one or two tickets, and all others
// would be "came in later".
const NeedTickets = 5

// FirstPlan looks for it until a time. The place on the clock of that time says where a day ends.
func (c Course) FirstPlan(now time.Time) FirstPlan {
	last := c.At(now)
	if last < 0 {
		return FirstPlan{Is: Few, Need: NeedTickets}
	}
	tickets, sized := make([]int, last+1), make([]int, last+1) // how many more there are from a moment on
	for _, w := range c.Ways {
		there, size := 0, 0
		is := func(m int) {
			if m > last {
				return
			}
			nowThere, nowSize := 0, 0
			if _, _, in := w.stood(m); in {
				if nowThere = 1; !w.At(m).Guessed {
					nowSize = 1
				}
			}
			tickets[m], sized[m] = tickets[m]+nowThere-there, sized[m]+nowSize-size
			there, size = nowThere, nowSize
		}
		apart := w.apart
		for _, s := range w.Steps {
			if apart >= 0 && apart < s.From {
				is(apart)
				apart = -1
			}
			is(s.From)
		}
		if apart >= 0 {
			is(apart)
		}
	}
	p := FirstPlan{}
	for m := range last + 1 {
		p.Tickets, p.Sized = p.Tickets+tickets[m], p.Sized+sized[m]
		ends := midnight(c.Moments[m].At.In(now.Location()).Add(-1)) // what happens with the stroke of midnight still belongs to the day
		if m < last && !c.Moments[m+1].At.After(ends) {
			continue
		}
		p.Is, p.Need = Unsized, 0
		switch {
		case p.Tickets < NeedTickets:
			p.Is, p.Need = Few, NeedTickets
		case 2*p.Sized > p.Tickets && ends.After(now):
			p.Is, p.At = Today, ends
		case 2*p.Sized > p.Tickets:
			p.Is, p.At = Stands, ends
			p.Scope, p.Left = c.Moments[m].Scope, c.Moments[m].Left
			return p
		}
	}
	return p
}

// midnight is when the day of a time ends.
func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day()+1, 0, 0, 0, 0, t.Location())
}

// FirstDate is the first date that could be said from a time on, looked for once in 24 hours, and when that was. When there
// is none it says where to look on the next time.
func (c Course) FirstDate(from, now time.Time) (w When, at time.Time) {
	drawn := map[[2]int]int{}
	for at = from; !at.After(now) && at.Sub(from) < lookFor; at = at.Add(24 * time.Hour) {
		if w = c.when(at, drawn); !w.Likely.IsZero() {
			return w, at
		}
	}
	return When{}, at
}

const lookFor = 30 * 24 * time.Hour // at once: each takes some milliseconds in a long project

// Line is the end of a plan: when it is done, and how far a likely end is usually away from what happens.
type Line struct {
	Ends   time.Time
	Spread time.Duration
}

// leastSpread is that of a project which has gone like a clock. Nobody plans anew for a few hours.
const leastSpread = 24 * time.Hour

// LineOf is that of a date.
func LineOf(w When) Line {
	if w.Likely.IsZero() {
		return Line{}
	}
	return Line{w.Likely, max(leastSpread, w.Safe.Sub(w.Likely))}
}

// OfFirst is that of a first plan with so many points left: the date, but of its work alone, at the same pace. What came in
// between the plan and the first day on which a date could be said is no part of it.
func (c Course) OfFirst(plan time.Time, left int, w When, at time.Time) Line {
	l, is := LineOf(w), c.At(at)
	if l.Ends.IsZero() || is < 0 || c.Moments[is].Left == 0 {
		return l
	}
	alone := max(0, left-(c.Moments[is].Proven-c.proven(plan)))
	l.Ends = at.Add(time.Duration(float64(w.Likely.Sub(at)) * float64(alone) / float64(c.Moments[is].Left))).Truncate(time.Second)
	return l
}

// Leaves says whether a likely end is so far away from that of a plan that the plan does not hold: further than the
// usual spread, of the plan or of the date, whichever is more.
func (l Line) Leaves(w When) bool {
	if l.Ends.IsZero() || w.Likely.IsZero() {
		return false
	}
	return w.Likely.Sub(l.Ends).Abs() > max(l.Spread, LineOf(w).Spread)
}

// Fits says whether it is near that of the plan: not further than half of what it takes to leave it.
func (l Line) Fits(w When) bool {
	return !l.Ends.IsZero() && !w.Likely.IsZero() && 2*w.Likely.Sub(l.Ends).Abs() <= max(l.Spread, LineOf(w).Spread)
}

// How a project ends, beside the words of When.No.
const (
	ADate   = "date"
	AllDone = "done"
	NoWork  = "none"  // there is nothing yet
	Grows   = "grows" // at least as much comes in as is done, so there is no end at this pace
)

// End is what a person reads about it.
type End struct {
	Is     string    `json:"is"`
	Likely time.Time `json:"likely,omitzero"` // when nothing more comes in. It is not there when it Grows
	Safe   time.Time `json:"safe,omitzero"`
	Plan   int       `json:"plan,omitempty"` // which one it is held against, 0 while none has an end
	Days   int       `json:"days,omitempty"` // so many days after that plan, before it when less than 0
	Leaves bool      `json:"leaves,omitempty"`
	Pace   *Pace     `json:"pace,omitempty"`
}

// Pace is what the backlog did lately.
type Pace struct {
	Hours int `json:"hours"` // it was looked at for so long
	Moved
}

// lately is how long it is looked at, as in When, and leastLately the least of it.
const (
	lately      = drawFrom * time.Hour
	leastLately = 24 * time.Hour
)

// PaceOf looks at the last days after the first plan: what comes in before is the plan. It is nil while that is too short.
func (c Course) PaceOf(first, now time.Time) *Pace {
	if first.IsZero() || now.Sub(first) < leastLately {
		return nil
	}
	from := now.Add(-lately)
	if from.Before(first) {
		from = first
	}
	return &Pace{Hours: int(now.Sub(from).Hours()), Moved: c.Between(from, now)}
}

// EndOf is what can be said of the end of a project. w is what When says of it, first is when its first plan stood, zero
// while there is none, and plan the one that holds, with its number.
func (c Course) EndOf(now time.Time, w When, first time.Time, plan Line, nr int) (e End) {
	is := c.At(now)
	switch {
	case is < 0 || c.Moments[is].Scope == 0:
		return End{Is: NoWork}
	case c.Moments[is].Left == 0:
		return End{Is: AllDone}
	}
	e.Pace = c.PaceOf(first, now)
	switch {
	case w.No == Early, w.No == Quiet:
		e.Is = w.No
	case e.Pace != nil && e.Pace.Left >= 0:
		e.Is = Grows
	case w.No != "":
		e.Is = w.No
	default:
		e.Is, e.Likely, e.Safe = ADate, w.Likely, w.Safe
		if !plan.Ends.IsZero() {
			e.Plan, e.Days, e.Leaves = nr, int(w.Likely.Sub(plan.Ends).Round(24*time.Hour)/(24*time.Hour)), plan.Leaves(w)
		}
	}
	return e
}
