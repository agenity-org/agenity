package ledger

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// Of 100 tokens, how many went into work that was done for the first time (docs/adr/0081). It is counted from what happened: a
// red round, a ticket that came back, and a repair of lines that another ticket had changed a few days before. No agent says it.

// The names in State.Cost of what the tokens were used for. What is in none of them went into work that was done for the first time.
const (
	Checking  = "go.checks"  // looking at work: a second reader, and the proof
	DoneAgain = "go.again"   // for a ticket between its red round, or its coming back, and the next green round or its proof
	Mending   = "go.repairs" // all of a ticket that repairs what another one has just built
	WholeRead = "read.whole" // so often an agent read a file whole. Nobody knows the tokens of one, so these two are times and no tokens
	ReadAgain = "read.again" // and so often it had done that limits.AgainReads times before, for the same ticket
)

// checksOf are the tokens of an event that went into looking at work.
func checksOf(d *Data) int64 {
	if d.Activity == Review || d.Activity == Proving {
		return spent(d)
	}
	return 0
}

// redone is what one event changed of the tokens that went into doing something again at a ticket.
type redone struct {
	on     time.Time
	ticket int
	mends  int // the ticket whose work it repairs, 0 when its own work was done again
	tokens int64
	red    int // 1 for a red round
}

// redone is how many tokens of it count as done again, and which ticket it repairs with them.
func (k *known) redone() (mends int, tokens int64) {
	if k.Mends > 0 {
		return k.Mends, k.all
	}
	return 0, k.again
}

// redoes notes what an event changed of that.
func (f *fold) redoes(k *known, mends int, tokens int64, on time.Time, red int) {
	switch of, is := k.redone(); {
	case of != mends:
		f.redone = append(f.redone, redone{on, k.Number, mends, -tokens, red}, redone{on, k.Number, of, is, 0})
	case is != tokens || red > 0:
		f.redone = append(f.redone, redone{on, k.Number, of, is - tokens, red})
	}
}

// round notes at a ticket how the checks of a push for it ended. It moves no line and is no moment.
func (f *fold) round(e *Event, on time.Time) {
	if e.Ticket == 0 {
		return
	}
	k := f.ticket(e.Ticket)
	if k.turns(e, e.Kind == RoundRed); e.Kind == RoundRed {
		mends, tokens := k.redone()
		f.redoes(k, mends, tokens, on, 1)
	}
}

// turns notes whether the work at a ticket is done again from here on. What is learned late changes nothing when something has
// happened since.
func (k *known) turns(e *Event, again bool) {
	if !e.At.Before(k.turned) {
		k.turned, k.redoing = e.At, again
	}
}

// returns says what an event means for that: the ticket is proven, or it came back.
func (k *known) returns(was *Ticket, e *Event) {
	switch {
	case k.Proven:
		k.turns(e, false)
	case k.Back > was.Back, e.Kind == TicketReopened && was.Again && !k.Gone:
		k.turns(e, true)
	}
}

// Once is what the tokens of a stretch of time went into.
type Once struct {
	First   int64 `json:"first"`   // work that was done for the first time
	Checks  int64 `json:"checks"`  // looking at it
	Again   int64 `json:"again"`   // work that was done again,
	Repairs int64 `json:"repairs"` // and of that, what went into repairs of our own work
	Tickets int   `json:"tickets"` // so many tickets were finished in it
	Read    int64 `json:"read"`    // so often an agent read a file whole, 0 when nobody has told that
	Reread  int64 `json:"reread"`  // and so often too often, see ReadAgain
}

// All are all tokens of it.
func (o Once) All() int64 { return o.First + o.Checks + o.Again }

// Share is how many of 100 tokens were not done again, and whether there is anything of which to say that.
func (o Once) Share() (of100 int, known bool) {
	all := o.All()
	if all == 0 {
		return 0, false
	}
	return int((100*(all-o.Again) + all/2) / all), true
}

// Plus is both together.
func (o Once) Plus(more Once) Once {
	return Once{o.First + more.First, o.Checks + more.Checks, o.Again + more.Again, o.Repairs + more.Repairs, o.Tickets + more.Tickets, o.Read + more.Read, o.Reread + more.Reread}
}

// once is what was used between two sums. That a ticket repairs our own work is known when its repair is in, and then all of its
// tokens count so, also those of a stretch before this one: no part is ever less than nothing for that.
func (c *costs) once(before *costs) Once {
	o := Once{Checks: max(0, c.checks-before.checks), Repairs: max(0, c.repairs-before.repairs), Read: c.read - before.read, Reread: c.reread - before.reread}
	o.Again = max(0, c.again-before.again+c.repairs-before.repairs)
	o.Repairs = min(o.Repairs, o.Again)
	o.First = max(0, c.all()-before.all()-o.Checks-o.Again)
	return o
}

// finished is how many tickets were proven between two moments, by their places, and are so at the second. One that repairs our
// own work is among them: it is finished too.
func (c *Course) finished(first, last int) (many int) {
	for _, w := range c.Ways {
		if (w.apart < 0 || w.apart > last) && w.At(last).Place == Proven && w.At(first).Place != Proven {
			many++
		}
	}
	return many
}

// Stretch is a sprint, or a day where a project has none or had none yet, with what its tokens went into.
type Stretch struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
	Over  bool      `json:"over,omitempty"`
	Once
}

// OnceOf are the last stretches of a project as VelocityOf looks at them, and behind them the one that runs now.
func OnceOf(is State, flow Flow, all []Sprint, now time.Time) []Stretch {
	last := []Stretch{}
	if len(is.Course.Moments) == 0 {
		return last
	}
	if flow.Off || flow.Hours == 0 || len(all) == 0 {
		for end := now; len(last) <= velocityOf && end.After(is.Course.Moments[0].At); end = last[len(last)-1].From {
			last = append(last, Stretch{From: midnight(end.Add(-1)).AddDate(0, 0, -1), Until: end, Over: end.Before(now)})
		}
		slices.Reverse(last)
	} else {
		for _, s := range all[max(0, len(all)-velocityOf-1):] {
			last = append(last, Stretch{From: s.From, Until: s.Until, Over: s.Over})
		}
	}
	var asks []time.Time
	for i := range last {
		asks = append(asks, last[i].From, last[i].ends(now))
	}
	slices.SortFunc(asks, time.Time.Compare)
	sums := is.costAt(asks)
	at := func(t time.Time) *costs {
		i, _ := slices.BinarySearchFunc(asks, t, time.Time.Compare)
		return &sums[i]
	}
	for i := range last {
		s := &last[i]
		s.Once = at(s.ends(now)).once(at(s.From))
		s.Tickets = is.Course.finished(is.Course.At(s.From), is.Course.At(s.ends(now)))
	}
	return last
}

func (s *Stretch) ends(now time.Time) time.Time {
	if s.Over {
		return s.Until
	}
	return now
}

// OnceUntil is what all tokens of a project went into.
func (s State) OnceUntil(now time.Time) Once {
	all := s.costAt([]time.Time{now})[0].once(&costs{})
	all.Tickets = s.Course.finished(-1, s.Course.At(now))
	return all
}

// OnceLately is the same of the last days at which the scores look, and since when that is: the sum of it is the score. Where
// nothing was used in them it is that of all days, and since is zero: so a project has its number from its first ticket on, and
// also while it rests.
func (s State) OnceLately(now time.Time) (is Once, since time.Time) {
	since = now.Add(-time.Duration(s.rulesAt(now).Days) * oneDay)
	sums := s.costAt([]time.Time{since, now})
	return s.lately(&sums[0], &sums[1], since, s.Course.At(now))
}

// few is of how many finished tickets that is judged.
func (s *State) few() int { return cmp.Or(s.Few, limits.Get(limits.AgainFew).Shipped) }

func (s *State) lately(before, until *costs, since time.Time, moment int) (Once, time.Time) {
	is := until.once(before)
	if is.All() == 0 {
		since, is = time.Time{}, until.once(&costs{})
	}
	is.Tickets = s.Course.finished(s.Course.At(since), moment)
	return is, since
}

// Anew is a ticket of which something was done again.
type Anew struct {
	Ticket  int   `json:"ticket"`
	Times   int   `json:"times"`             // for the so manieth time it is done: 1, and one more for each red round and each time when it came back
	Tokens  int64 `json:"tokens"`            // that went into doing its own work again
	Mends   int   `json:"mends,omitempty"`   // the ticket whose work it repairs,
	Used    int64 `json:"used,omitempty"`    // and all that it has used for that
	Price   int64 `json:"price,omitempty"`   // what the repairs of its work have used
	Repairs []int `json:"repairs,omitempty"` // and which tickets these are
}

// Cost is what was done again because of it. So each token counts at one ticket, and that of a repair at the one that it repairs.
func (a Anew) Cost() int64 { return a.Tokens + a.Price }

// DoneAgain are the tickets of which something was done again after a time and until another one, the dearest first. Together
// their Cost is Once.Again. How often one was begun is said of the whole ticket.
func (s State) DoneAgain(from, until time.Time) (all []Anew) {
	by, reds := map[int]*Anew{}, map[int]int{}
	of := func(ticket int) *Anew {
		if by[ticket] == nil {
			by[ticket] = &Anew{Ticket: ticket, Mends: s.Tickets[ticket].Mends}
		}
		return by[ticket]
	}
	for _, r := range s.redone {
		if r.on.After(until) {
			break
		}
		reds[r.ticket] += r.red
		if !r.on.After(from) {
			continue
		}
		a := of(r.ticket)
		if r.mends == 0 {
			a.Tokens += r.tokens
			continue
		}
		a.Used += r.tokens
		cause := of(r.mends)
		if cause.Price += r.tokens; !slices.Contains(cause.Repairs, r.ticket) {
			cause.Repairs = append(cause.Repairs, r.ticket)
		}
	}
	if from.IsZero() {
		for n, t := range s.Tickets {
			if t.Back > 0 {
				of(n)
			}
		}
	}
	for _, n := range slices.Sorted(maps.Keys(by)) {
		a := by[n]
		a.Times = 1 + reds[n] + s.Tickets[n].Back
		all = append(all, *a)
	}
	slices.SortStableFunc(all, func(a, b Anew) int { return cmp.Compare(b.Cost(), a.Cost()) })
	return all
}

// Dearest are those of DoneAgain that have cost something.
func (s State) Dearest(from, until time.Time) []Anew {
	return slices.DeleteFunc(s.DoneAgain(from, until), func(a Anew) bool { return a.Cost() <= 0 })
}

// AnewOf is that of one ticket, from its beginning on. Of one that was done once it says that it is the first time.
func (s State) AnewOf(ticket int, now time.Time) Anew {
	all := s.DoneAgain(time.Time{}, now)
	if i := slices.IndexFunc(all, func(a Anew) bool { return a.Ticket == ticket }); i >= 0 {
		return all[i]
	}
	return Anew{Ticket: ticket, Times: 1, Mends: s.Tickets[ticket].Mends}
}

// UsedAt is what a ticket has used, and what of that went into something that was done again.
type UsedAt struct{ All, Again int64 }

// UsedSince is that of each ticket after a time. The events are those that are counted here.
func (s State) UsedSince(events []Event, from time.Time) map[int]UsedAt {
	used := map[int]UsedAt{}
	for i := range events {
		if e := &events[i]; e.Kind == TokensUsed && e.Ticket > 0 && e.Learned.After(from) {
			is := used[e.Ticket]
			is.All += spent(&e.Data)
			used[e.Ticket] = is
		}
	}
	for _, r := range s.redone {
		if r.on.After(from) {
			is := used[r.ticket]
			is.Again += r.tokens
			used[r.ticket] = is
		}
	}
	for n, is := range used { // a repair is known as one when it is in, and then also what it used before this time counts
		is.Again = min(max(0, is.Again), is.All)
		used[n] = is
	}
	return used
}

// onceRules is the first version of the rules for the scores that knows of work that is done again.
const onceRules = 2

// OnceSince is from when on the repairs of our own work count as done again and bring no points, as its log says it. Before
// that they counted as any other ticket, and that stays. It is zero while no log says it, and for a project that has never
// counted in another way.
func (s State) OnceSince() time.Time {
	for _, r := range s.ruled {
		if r.version >= onceRules {
			return r.on
		}
	}
	return time.Time{}
}
