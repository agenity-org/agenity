package ledger

import (
	"cmp"
	"slices"
	"time"
)

// Why the lines move, beside where a ticket comes from.
const (
	Sized      = "sized"       // it had no size when it came
	SizedAgain = "sized_again" //
	Dropped    = "dropped"
	Parked     = "parked" // or taken up again
	Proven     = "proven"
	Reopened   = "reopened"
)

// State is a project at one moment, with the way that led there.
type State struct {
	Opened     time.Time      `json:"opened,omitzero"` // when the log heard of its first ticket
	Days       []Day          `json:"days"`            // each one since the first ticket, the last one until now
	Estimated  bool           `json:"estimated"`       // some of it has no history at its Git server
	FromBefore int            `json:"from_before"`     // the points that count as proven because their ticket was closed
	Tickets    map[int]Ticket `json:"-"`
}

// Day is how things stood when it ended, and what moved in it.
type Day struct {
	Day     string `json:"day"` // 2027-01-10
	Scope   int    `json:"scope"`
	Left    int    `json:"left"`  // Scope without Proven
	Built   int    `json:"built"` // of what is left: merged, and nobody has seen it work
	Proven  int    `json:"proven"`
	New     int    `json:"new"` // of what is proven, as Keep, Repair and Learn
	Keep    int    `json:"keep"`
	Repair  int    `json:"repair"`
	Learn   int    `json:"learn"`
	Guessed int    `json:"guessed"` // of Scope: nobody has sized it
	Moves   []Move `json:"moves,omitempty"`
}

// Move is what one ticket did to the lines in a day, for one reason. The moves of a day add up
// to the change of each line.
type Move struct {
	Ticket   int    `json:"ticket"`
	Cause    string `json:"cause"`
	Scope    int    `json:"scope"`
	Proven   int    `json:"proven"`
	Happened string `json:"happened,omitempty"` // the day of it, when it was learned on a later one
}

// Fold counts a project as it was known at a time. All rules of counting stand in this package:
// what an event does to a ticket in apply, what a ticket counts in counts, and on which day in
// here. The reasons are in docs/adr/0032.
//
// A day shows what was known when it ended, so what is learned later moves the day on which it is
// learned and none before: the past stays as it was drawn. Only what the log learns when it opens
// stands on the day on which it happened, for nothing had been drawn by then. What is known now is
// always counted in the order in which it happened, so late news end in the same state as timely ones.
func Fold(events []Event, until time.Time) State {
	all := slices.DeleteFunc(once(events), func(e *Event) bool { return e.Learned.After(until) })
	f := fold{tickets: map[int]*known{}, proofs: proofsBegan(all)}
	for _, e := range all {
		if e.Kind == TicketCreated && (f.Opened.IsZero() || e.Learned.Before(f.Opened)) {
			f.Opened = e.Learned
		}
	}
	if f.Opened.IsZero() {
		return f.State
	}
	type dated struct {
		*Event
		on time.Time
	}
	entries := make([]dated, len(all))
	for i, e := range all {
		entries[i] = dated{e, e.Learned}
		if !e.Learned.After(f.Opened) && e.At.Before(e.Learned) {
			entries[i].on = e.At
		}
	}
	slices.SortFunc(entries, func(a, b dated) int { return cmp.Or(a.on.Compare(b.on), before(a.Event, b.Event)) })
	for _, e := range entries {
		if e.Ticket > 0 {
			f.add(e.Event, e.on.In(until.Location()))
		}
	}
	f.reach(until)
	f.end()
	f.State.Tickets = make(map[int]Ticket, len(f.tickets))
	for n, k := range f.tickets {
		f.State.Tickets[n] = k.Ticket
		f.Estimated = f.Estimated || k.Estimated
		if k.Proof == Closed {
			f.FromBefore += k.counts().proven
		}
	}
	return f.State
}

type fold struct {
	State
	tickets map[int]*known
	proofs  time.Time // as in Ticket
	today   Day
	date    time.Time   // of today, zero before the first ticket
	moves   map[why]int // where they stand in today
	begun   bool        // somebody works
	sizes   [MostPoints + 1]int
}

type why struct {
	ticket int
	cause  string
}

// known is a ticket with all that is known of it, in the order in which it happened.
type known struct {
	Ticket
	events []*Event
	came   time.Time // the day on which it came
	wish   bool
}

// add takes in one event on the day on which it counts.
func (f *fold) add(e *Event, on time.Time) {
	k := f.tickets[e.Ticket]
	if k == nil {
		k = &known{Ticket: Ticket{Number: e.Ticket, proofs: f.proofs}}
		f.tickets[e.Ticket] = k
	}
	if e.Kind == TokensUsed { // a sum has no order
		k.apply(e)
		return
	}
	if e.Kind == TicketCreated || !f.date.IsZero() {
		f.reach(on)
	}
	was := k.Ticket
	if n := len(k.events); n == 0 || before(k.events[n-1], e) < 0 {
		k.events = append(k.events, e)
		k.apply(e)
	} else {
		i, _ := slices.BinarySearchFunc(k.events, e, before)
		k.events = slices.Insert(k.events, i, e)
		k.Ticket = Ticket{Number: was.Number, Guess: was.Guess, Tokens: was.Tokens, proofs: f.proofs}
		for _, each := range k.events {
			k.apply(each)
		}
	}
	if k.Come && !was.Come {
		k.came, k.wish, k.Guess = f.date, k.person && f.begun, f.middle()
	}
	f.begun = f.begun || k.Started
	f.count(was.counts(), -1)
	f.count(k.counts(), 1)
	f.move(e, k, was, on)
}

// counted is what a ticket adds to the lines.
type counted struct {
	scope, proven, built, guessed int
	colour                        string
}

func (t *Ticket) counts() counted {
	if !t.Come || t.Gone || t.Parked {
		return counted{}
	}
	c := counted{scope: cmp.Or(t.Points, t.Guess), colour: Colour(t.Type)}
	if t.Points == 0 {
		c.guessed = c.scope
	}
	switch {
	case t.Proven:
		c.proven = c.scope
	case t.Built:
		c.built = c.scope
	}
	return c
}

func (f *fold) count(c counted, times int) {
	d := &f.today
	d.Scope += times * c.scope
	d.Proven += times * c.proven
	d.Built += times * c.built
	d.Guessed += times * c.guessed
	switch c.colour {
	case New:
		d.New += times * c.proven
	case Keep:
		d.Keep += times * c.proven
	case Repair:
		d.Repair += times * c.proven
	case Learn:
		d.Learn += times * c.proven
	}
	if c.proven > 0 && c.guessed == 0 {
		f.sizes[c.proven] += times
	}
}

// move notes what an event did to the lines, and why. Without a cause it is where the ticket
// comes from: that is known when the day ends, because its type comes after it.
func (f *fold) move(e *Event, k *known, was Ticket, on time.Time) {
	a, b := was.counts(), k.counts()
	if a.scope == b.scope && a.proven == b.proven {
		return
	}
	cause := SizedAgain
	switch {
	case !was.Come, e.Kind == TicketSized && was.Points == 0 && k.came.Equal(f.date):
		cause = ""
	case e.Kind == TicketSized && was.Points == 0:
		cause = Sized
	case e.Kind == TicketDropped:
		cause = Dropped
	case e.Kind == TicketSplit:
		cause = Split
	case e.Kind == TicketReopened, e.Kind == ProofFailed:
		cause = Reopened
	case e.Kind == ProofPassed:
		cause = Proven
	case was.Parked != k.Parked:
		cause = Parked
	}
	i, there := f.moves[why{k.Number, cause}]
	if !there {
		m := Move{Ticket: k.Number, Cause: cause}
		if day := e.At.In(on.Location()).Format(time.DateOnly); day != f.today.Day {
			m.Happened = day
		}
		i = len(f.today.Moves)
		f.today.Moves = append(f.today.Moves, m)
		f.moves[why{k.Number, cause}] = i
	}
	f.today.Moves[i].Scope += b.scope - a.scope
	f.today.Moves[i].Proven += b.proven - a.proven
}

// comes is where a ticket comes from. Nobody has to say it: a fault was found, what a person
// writes after the work has begun is a wish, and all else is the plan.
func (k *known) comes() string {
	switch {
	case k.Cause != "":
		return k.Cause
	case k.Type == "bug", k.Type == "incident":
		return Found
	case k.wish:
		return Wish
	}
	return Plan
}

// reach ends each day before the one of a time.
func (f *fold) reach(t time.Time) {
	y, m, d := t.Date()
	date := time.Date(y, m, d, 0, 0, 0, 0, time.UTC) // a date and no moment: each has 24 hours
	if f.date.IsZero() {
		f.begin(date)
	}
	for f.date.Before(date) {
		f.end()
		f.begin(f.date.AddDate(0, 0, 1))
	}
}

func (f *fold) begin(date time.Time) {
	f.date, f.today.Day, f.today.Moves, f.moves = date, date.Format(time.DateOnly), nil, map[why]int{}
}

func (f *fold) end() {
	d := f.today
	d.Left = d.Scope - d.Proven
	d.Moves = slices.DeleteFunc(d.Moves, func(m Move) bool { return m.Scope == 0 && m.Proven == 0 })
	for i, m := range d.Moves {
		if m.Cause == "" {
			d.Moves[i].Cause = f.tickets[m.Ticket].comes()
		}
	}
	f.Days = append(f.Days, d)
}

// middle is how big a ticket counts that nobody has sized: as the middle one of those that are
// proven, the higher of two, and as 2 at the beginning.
func (f *fold) middle() int {
	all, seen := 0, 0
	for _, many := range f.sizes {
		all += many
	}
	for size, many := range f.sizes {
		if seen += many; 2*seen > all {
			return size
		}
	}
	return 2
}
