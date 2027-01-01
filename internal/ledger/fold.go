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
	Apart      = "apart" // it was counted until the log knew that Agenity itself has put it there
	Mended     = "mends" // it was counted until its repair was in, and that changes what we had just built ourselves
)

// State is a project at one moment, with the way that led there.
type State struct {
	Of         string         `json:"-"`               // the counting that gave it, "" of Fold and Show; see Bookmark
	Events     int            `json:"-"`               // it was counted from so many
	Opened     time.Time      `json:"opened,omitzero"` // when the log heard of its first ticket
	Days       []Day          `json:"days,omitempty"`  // each one since the first ticket, the last one until now
	Estimated  bool           `json:"estimated"`       // some of it has no history at its Git server
	FromBefore int            `json:"from_before"`     // the points that count as proven because their ticket was closed
	Tickets    map[int]Ticket `json:"-"`
	Course     Course         `json:"course"` // the same, for each moment
	Checks     Tally          `json:"checks"` // how the checks of the pushes ended, see Pushes
	Cost       Tally          `json:"cost"`   // in tokens, see OnProven
	Took       Tally          `json:"took"`   // how long the proven tickets took, and how often one went over to another agent, see Within
	Few        int            `json:"-"`      // of so many finished tickets what was done again is judged (limits.AgainFew), 0 as shipped

	// What only the scores are made of (scores.go). The page gets those and not this.
	marks    []marked
	measured []measured
	looked   []aLook // who looked at the work, see Looks
	ruled    []ruled
	redone   []redone // and the list of what was done again (again.go)
}

// Lines is how much stands where. All are points but Tickets, Done and First.
type Lines struct {
	Scope   int `json:"scope"`
	Left    int `json:"left"`   // Scope without Proven, and the next four together
	Ready   int `json:"ready"`  // nobody has begun, with the wishes
	Work    int `json:"work"`   //
	Review  int `json:"review"` //
	Built   int `json:"built"`  // it is in, and nobody has seen it work
	Proven  int `json:"proven"`
	New     int `json:"new"` // of what is proven, as Keep, Repair and Learn
	Keep    int `json:"keep"`
	Repair  int `json:"repair"`
	Learn   int `json:"learn"`
	Guessed int `json:"guessed"`  // of Scope: nobody has sized it
	Tickets int `json:"tickets"`  // how many are in Scope
	Done    int `json:"done"`     // and how many of them are proven
	First   int `json:"first"`    // and of these, how many never came back
	Half    int `json:"half"`     // half of them were proven so many seconds after they were begun, 0 while that is known of fewer than NeedDone
	Usual   int `json:"usual"`    // and 85 of 100 after so many
	Own     int `json:"own"`      // what Agenity itself has put there. Nobody asked for it, so it is in none of the others
	OwnLeft int `json:"own_left"` // of that, what is not proven
	Mends   int `json:"mends"`    // what repairs our own work of the last days. It brings nothing new, so it is in none of the others
}

// Day is how things stood when it ended, and what moved in it.
type Day struct {
	Day string `json:"day"` // 2027-01-10
	Lines
	Moves []Move `json:"moves,omitempty"`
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
func Fold(events []Event, until time.Time) State { return count(events, until, false).state(until) }

// Show is Fold as a person is to see it. While nobody has sized a ticket that counts, "898 points" would be
// points that nobody gave: then each ticket counts 1, and all lines are tickets.
func Show(events []Event, until time.Time) State {
	f := count(events, until, false)
	if f.now.InTickets() {
		f = count(events, until, true)
	}
	return f.state(until)
}

// InTickets says that nobody has sized any of the tickets that count.
func (l Lines) InTickets() bool { return l.Tickets > 0 && l.Guessed == l.Scope }

// Counting counts the log of a project and goes on when there is more in it, so that news costs what is new and
// not the whole history again. It is no other way to count: Fold does the same with all of it at once.
type Counting struct {
	done    int // so many events are counted
	points  *fold
	tickets *fold // the same with 1 for each, only while it is shown so
	day     string
	is      State // on that day
}

// Show is Show of these events. They are those of the last time with the new ones behind them, each a single
// time, and all were learned until then. The place on the clock where a day ends is always the same.
func (c *Counting) Show(events []Event, until time.Time) State {
	day := until.Format(time.DateOnly)
	if c.points != nil && c.done == len(events) && c.day == day {
		return c.is
	}
	var news []*Event
	if c.points != nil {
		own := slices.Clone(events[c.done:]) // or a few new ones would keep each list from before in the memory
		for i := range own {
			news = append(news, &own[i])
		}
	}
	goesOn := func(f *fold, tickets bool) *fold {
		if f == nil || !f.follows(news) {
			f = count(events, until, tickets)
			f.Of = NewID()
			return f
		}
		f.takesIn(news)
		return f
	}
	c.points = goesOn(c.points, false)
	shown := c.points
	if shown.now.InTickets() {
		c.tickets = goesOn(c.tickets, true)
		shown = c.tickets
	} else {
		c.tickets = nil
	}
	c.done, c.day, c.is = len(events), day, shown.state(until)
	return c.is
}

// count begins to count a project, with all that was known of it at a time.
func count(events []Event, until time.Time, tickets bool) *fold {
	all := slices.DeleteFunc(once(events), func(e *Event) bool { return e.Learned.After(until) })
	f := &fold{tickets: map[int]*known{}, ways: map[int]*Way{}, each: tickets, red: map[try]bool{}, safe: map[[2]string]bool{}, proofs: proofsBegan(all), in: until.Location()}
	for _, e := range all {
		if e.Kind == TicketCreated && (f.Opened.IsZero() || e.Learned.Before(f.Opened)) {
			f.Opened = e.Learned
		}
	}
	f.takesIn(all)
	return f
}

// dated is an event with the time at which it counts, see Moment.At.
type dated struct {
	*Event
	on time.Time
}

func (d dated) after(e dated) int { return cmp.Or(d.on.Compare(e.on), before(d.Event, e.Event)) }

func (f *fold) dated(e *Event) dated {
	if !e.Learned.After(f.Opened) && e.At.Before(e.Learned) {
		return dated{e, e.At}
	}
	return dated{e, e.Learned}
}

// follows says whether these count after all that is counted already, and change nothing of what was before them.
func (f *fold) follows(news []*Event) bool {
	for _, e := range news {
		switch {
		case f.Opened.IsZero(): // nothing is counted before the first ticket
			if e.Kind == TicketCreated {
				return false
			}
		case !e.Learned.After(f.Opened), e.Kind == ProofsBegan && (f.proofs.IsZero() || e.Learned.Before(f.proofs)), f.dated(e).after(f.last) <= 0:
			return false
		}
	}
	return true
}

// takesIn counts these events. They come after all that it has counted.
func (f *fold) takesIn(events []*Event) {
	f.Events += len(events)
	if f.Opened.IsZero() {
		return
	}
	entries := make([]dated, 0, len(events))
	for _, e := range events {
		entries = append(entries, f.dated(e))
	}
	slices.SortFunc(entries, dated.after)
	for _, e := range entries {
		f.last = e
		if f.each && e.Kind == TicketSized || e.Kind == BoxUsed { // that stands with whoever worked at the ticket, see Hands
			continue
		}
		f.look(e.Event, e.on)
		if e.Kind == RoundGreen || e.Kind == RoundRed {
			f.check(e.Event, e.on)
			f.round(e.Event, e.on)
		} else if e.Kind == FilesRead {
			f.Cost.add(e.on, map[string]int64{WholeRead: int64(e.Data.Tries), ReadAgain: int64(e.Data.Times)})
		} else if e.Ticket > 0 {
			f.add(e.Event, e.on.In(f.in))
		} else if e.Kind == TokensUsed {
			f.cost(e.on, nil, map[string]int64{OnNone: spent(&e.Data), Checking: checksOf(&e.Data)}, e.Event)
		} else if e.Kind == Measured {
			if e.Data.Measure.Main { // the others say what a change would bring
				f.measured = append(f.measured, measured{e.on, e.Data.Measure})
			}
		} else if e.Kind == ScoresRuled {
			if !e.Learned.After(f.Opened) {
				e.on = time.Time{} // nobody has seen a score by the rules before them
			}
			f.ruled = append(f.ruled, ruled{e.on, e.Data.Version})
		} else if !f.date.IsZero() && told[e.Kind] {
			f.tell(e.Event, e.on)
		}
	}
}

// state is how the project stands at a time, which is not before the last event. Whoever gets it keeps it while the
// counting goes on: it shares only the lists that grow at their end and never change before it.
func (f *fold) state(until time.Time) State {
	if f.Opened.IsZero() {
		return State{}
	}
	s := *f
	s.Days, s.today.Moves = slices.Clip(f.Days), slices.Clone(f.today.Moves)
	s.reach(until.In(f.in))
	s.end()
	s.Checks, s.Cost, s.Took = f.Checks.clip(), f.Cost.clip(), f.Took.clip()
	s.marks, s.measured, s.ruled, s.redone, s.looked = slices.Clip(f.marks), slices.Clip(f.measured), slices.Clip(f.ruled), slices.Clip(f.redone), slices.Clip(f.looked)
	ways := make([]Way, 0, len(f.ways))
	s.Course = Course{Moments: slices.Clip(f.Course.Moments), Ways: make([]*Way, len(f.ways)), Begun: -1}
	for n, w := range f.ways {
		ways = append(ways, Way{Number: n, Type: f.tickets[n].Type, Own: f.tickets[n].Own, Begun: w.Begun, Steps: slices.Clip(w.Steps), apart: w.apart, touched: w.touched, waited: w.waited, into: w.into})
	}
	slices.SortFunc(ways, func(a, b Way) int { return a.Number - b.Number })
	for i := range ways {
		w := &ways[i]
		if s.Course.Ways[i] = w; w.Begun >= 0 && !w.Own && (s.Course.Begun < 0 || w.Begun < s.Course.Begun) {
			s.Course.Begun = w.Begun
		}
	}
	s.Tickets = make(map[int]Ticket, len(f.tickets))
	for n, k := range f.tickets {
		s.Tickets[n] = k.Ticket
		s.Estimated = s.Estimated || k.Estimated
		if k.Proof == Closed {
			s.FromBefore += k.counts().proven
		}
	}
	return s.State
}

type fold struct {
	State
	in      *time.Location // where a day ends
	last    dated          // that it has counted
	tickets map[int]*known
	proofs  time.Time // as in Ticket
	ways    map[int]*Way
	now     Lines
	today   Day
	date    time.Time   // of today, zero before the first ticket
	moves   map[why]int // where they stand in today
	begun   bool        // somebody works
	sizes   [MostPoints + 1]int
	each    bool               // is 1, see Show
	took    []int              // seconds from the beginning to the proof, of each proven ticket of which that is known, in order
	sized   map[int][]int      // the same of those with a size, for each size
	red     map[try]bool       // the last push was, see check
	safe    map[[2]string]bool // the pushes that were searched, by their commit and the one they were joined with, and whether that found something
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
	begun  time.Time        // when the work at it began, as Moment.At
	unseen bool             // nobody saw it begin
	waited waited           // for other projects
	took   int              // in fold.took, -1 when it is not there
	size   int              // in points when it was proven, 0 when nobody had said that; it is in fold.sized with it
	used   map[string]int64 // tokens by model, see Cost
	all    int64            // of them together,
	checks int64            // of these, what went into looking at it,
	again  int64            // and into doing it again, see redone

	redoing bool      // that goes on now
	turned  time.Time // since then, or not since then
}

// ticket is what is known of one.
func (f *fold) ticket(number int) *known {
	k := f.tickets[number]
	if k == nil {
		k = &known{Ticket: Ticket{Number: number, proofs: f.proofs}, took: -1}
		f.tickets[number] = k
	}
	return k
}

// add takes in one event on the day on which it counts.
func (f *fold) add(e *Event, on time.Time) {
	k := f.ticket(e.Ticket)
	cost := k.costs()
	mends, redone := k.redone()
	if e.Kind == TokensUsed { // a sum has no order
		k.apply(e)
		k.uses(e)
		f.redoes(k, mends, redone, on, 0)
		f.cost(on, cost, k.costs(), e)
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
	k.returns(&was, e)
	f.redoes(k, mends, redone, on, 0)
	f.mark(&was, &k.Ticket, on)
	f.begun = f.begun || k.Started && !k.Own
	f.count(was.counts(), -1)
	f.count(k.counts(), 1)
	if waits := k.waited.hears(k.Waits > 0, on); len(waits) > 0 {
		k.waited = waits
		if w := f.ways[e.Ticket]; w != nil {
			w.waited = waits
		}
	}
	f.time(k, was, on)
	// It went over when another agent has it now than before. What is learned late changes nothing when somebody has it since, and a lead that puts a ticket
	// into work and gives it away a moment later has not worked at it, see placed.
	if e.Kind == WorkHandedOver && k.Come && was.Who != "" && k.Who != "" && k.Who != was.Who && (k.begun.IsZero() || on.Sub(k.begun) > toPlace) {
		f.Took.add(on, map[string]int64{Handed + e.Data.Why: 1})
	}
	f.move(e, k, was, on)
	many := len(f.Course.Moments)
	f.step(e, k, was, on)
	if w := f.ways[e.Ticket]; w != nil {
		w.touched = many
		if e.Kind == TicketSplit {
			w.into = append(slices.Clip(w.into), e.Data.Into...)
		}
	}
	if k.used != nil {
		f.cost(on, cost, k.costs(), nil)
	}
}

// time notes when the work at a ticket began, and how long it took when it is proven. That is from the
// first beginning to the last proof, also when it lay aside or came back, without the time in which it waited for
// another project. When nobody saw it begin, nobody knows how long it took.
func (f *fold) time(k *known, before Ticket, on time.Time) {
	was, is := before.Place(), k.Place()
	if before.Own {
		was = ""
	}
	if k.Own {
		is = ""
	}
	if was == is {
		return
	}
	switch is {
	case InWork, InReview, Unproven:
		if k.begun.IsZero() && !k.unseen {
			k.begun = on
		}
	case Proven:
		if k.unseen = k.begun.IsZero(); !k.unseen {
			k.took, k.size = int((on.Sub(k.begun)-k.waited.within(k.begun, on))/time.Second), k.Points
			f.takes(k, on, 1)
		}
	}
	if was == Proven && k.took >= 0 {
		f.takes(k, on, -1)
		k.took = -1
	}
	f.now.Half, f.now.Usual = 0, 0
	if n := len(f.took); n >= NeedDone {
		f.now.Half, f.now.Usual = f.took[(n+1)/2-1], f.took[(n*85+99)/100-1]
	}
}

// takes counts how long a proven ticket took, or no longer when by is -1.
func (f *fold) takes(k *known, on time.Time, by int64) {
	f.took = changed(f.took, k.took, by)
	row := map[string]int64{spanOf(k.took): by}
	if k.size > 0 {
		if f.sized == nil {
			f.sized = map[int][]int{}
		}
		all := f.sized[k.size]
		was := middleOf(all)
		all = changed(all, k.took, by)
		f.sized[k.size], row[ofSize[k.size]], row[middle[k.size]] = all, by, middleOf(all)-was
	}
	f.Took.add(on, row)
}

// changed is a list in order with n more, or without it when by is -1.
func changed(list []int, n int, by int64) []int {
	i, _ := slices.BinarySearch(list, n)
	if by < 0 {
		return slices.Delete(list, i, i+1)
	}
	return slices.Insert(list, i, n)
}

// counted is what a ticket adds to the lines.
type counted struct {
	place                  string
	scope, proven, guessed int
	own, mends             int // for the lines Own and OwnLeft, or for Mends, and nothing for the others
	colour                 string
	back                   bool
}

func (t *Ticket) counts() counted {
	place := t.Place()
	if place == "" || place == Parked {
		return counted{}
	}
	if t.Own {
		return counted{place: place, own: cmp.Or(t.Points, t.Guess)}
	}
	if t.Mends > 0 {
		return counted{place: place, mends: cmp.Or(t.Points, t.Guess)}
	}
	c := counted{place: place, scope: cmp.Or(t.Points, t.Guess), colour: Colour(t.Type), back: t.Back > 0}
	if t.Points == 0 {
		c.guessed = c.scope
	}
	if place == Proven {
		c.proven = c.scope
	}
	return c
}

func (f *fold) count(c counted, times int) {
	if c.place == "" {
		return
	}
	n, points := &f.now, times*c.scope
	if c.own > 0 {
		if n.Own += times * c.own; c.place != Proven {
			n.OwnLeft += times * c.own
		}
		return
	}
	if c.mends > 0 {
		n.Mends += times * c.mends
		return
	}
	n.Scope += points
	n.Guessed += times * c.guessed
	n.Tickets += times
	switch c.place {
	case Wishes, Ready:
		n.Ready += points
	case InWork:
		n.Work += points
	case InReview:
		n.Review += points
	case Unproven:
		n.Built += points
	case Proven:
		n.Proven += points
		n.Done += times
		if !c.back {
			n.First += times
		}
		switch c.colour {
		case New:
			n.New += points
		case Keep:
			n.Keep += points
		case Repair:
			n.Repair += points
		case Learn:
			n.Learn += points
		}
		if c.guessed == 0 {
			f.sizes[c.scope] += times
		}
	}
	n.Left = n.Scope - n.Proven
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
	case e.Kind == TicketOwn:
		cause = Apart
	case e.Kind == WorkTraced:
		cause = Mended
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
	case k.Repairs():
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
	d.Lines = f.now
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
	if f.each {
		return 1
	}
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
