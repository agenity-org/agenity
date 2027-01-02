package ledger

import (
	"cmp"
	_ "embed"
	"encoding/json"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

// Scores say how good a project is, on seven axes from 0 to 100 (docs/adr/0047, docs/adr/0081). They are made of what the log
// holds, by the fixed rules in scores.json, and there is no number over all of them. What is not measured is a gap with its
// reason, never a zero and never a guess.
//
// Those of a day that is over are made of what was known when it ended, by the rules of that day. So they never change.
type Scores struct {
	Now     []Axis      `json:"now"`
	Days    []ScoredDay `json:"days"`            // the last ones that are over
	Rules   []Rules     `json:"rules,omitempty"` // by which they were made. The last ones hold now
	Changes []Change    `json:"changes,omitempty"`
	Fell    *Fell       `json:"fell,omitempty"`
}

// Rules are one version of how the scores are made. A new version is a new entry in scores.json, and the old ones stay there
// for the days that they made.
type Rules struct {
	Version int        `json:"version"`
	Days    int        `json:"days"`   // Pace, Tokens and Once look at so many of the last days, the first two in a young project at the last quarter of its time,
	Before  int        `json:"before"` // and compare that with so many days before
	Old     int        `json:"old"`    // a ticket is old that is open for more days
	Fell    FellRule   `json:"fell"`
	Axes    []AxisRule `json:"axes"`
}

// FellRule says when an axis fell: by so much or more within so many days.
type FellRule struct {
	By     int `json:"by"`
	Within int `json:"within"`
}

// AxisRule makes an axis of its parts: their mean by weight, of those that are measured.
type AxisRule struct {
	Axis   string     `json:"axis"`
	Enough int        `json:"enough"`         // so many of 100 of the weight have to be measured, or it is a gap
	Hold   int        `json:"hold,omitempty"` // it is never higher while a part holds it, also when another one is not measured
	Parts  []PartRule `json:"parts"`
}

// PartRule makes the score of a part of a number: 0 where it is Zero, 100 where it is Full, and straight in between. The
// number is Per times N of Of; with Each it is what the findings take away together.
type PartRule struct {
	Part   string             `json:"part"`
	Weight int                `json:"weight"`
	Zero   float64            `json:"zero"`
	Full   float64            `json:"full"`
	Per    float64            `json:"per,omitempty"` // 100 without it
	Each   map[string]float64 `json:"each,omitempty"`
	Holds  string             `json:"holds,omitempty"` // one of these holds the axis at Hold
	Least  int                `json:"least,omitempty"` // of fewer nothing is said
}

// Axis is one of the seven.
type Axis struct {
	Axis  string `json:"axis"`
	Score *int   `json:"score,omitempty"`
	Held  string `json:"held,omitempty"` // the part that holds it down
	Low   string `json:"low,omitempty"`  // the part that takes the most away from it, by its weight
	Gap   string `json:"gap,omitempty"`  // without a score: the part that is missed the most
	Parts []Part `json:"parts"`
}

// Part is one of the numbers of which an axis is made. Without a score it is a gap, and Why says why.
type Part struct {
	Part  string             `json:"part"`
	Score *int               `json:"score,omitempty"`
	N     float64            `json:"n"`             // what was counted,
	Of    float64            `json:"of"`            // and of how many. For Pace and Tokens: what is usual here
	By    map[string]float64 `json:"by,omitempty"`  // N by how bad they are, or AFind, with the other parts of the Measure
	Why   string             `json:"why,omitempty"` // one of Whys, or of those below
	Need  int                `json:"need,omitempty"`
	Have  int                `json:"have,omitempty"`
	At    time.Time          `json:"at,omitzero"`    // when it was measured,
	Tool  string             `json:"tool,omitempty"` // and with what
	Data  string             `json:"data,omitempty"` // and by which rules, see Measure.Rules

	Tickets []int `json:"tickets,omitempty"` // that are behind it, at most mostBehind
	Many    int   `json:"many,omitempty"`    // and so many there are
	Doing   []int `json:"doing,omitempty"`   // and of all of them, those that are in work
}

// Why a part has no score, beside Whys.
const (
	WhyNoneOpen = "none_open" // no ticket is open
	WhyAllDone  = "all_done"  // nothing is left to do
	WhyUnsaid   = "unsaid"    // no ticket has ever said what it needs
	WhyFew      = "few"       // there have to be Need of them, and there are Have
	WhyYoung    = "young"     // the work has to go on for Need days, and has for Have
	WhyNoUsual  = "no_usual"  // too little was proven before to say what is usual
	WhyIdle     = "idle"      // nothing was proven in the last days
	WhyTooFar   = "too_far"   // the end is further away than anybody can foretell
	WhyNoTokens = "no_tokens" // nobody has told of any
	WhyNoCache  = "no_cache"  // nobody has told what was read again
	WhyNotYet   = "not_yet"   // no round has measured it
	WhyUnread   = "unread"    // no program has told which files it read
)

// AFind is what a finding is called that has no severity.
const AFind = "found"

// ScoredDay is how a day ended.
type ScoredDay struct {
	Day   string
	Rules int
	Axes  []Axis
}

// Change is a day from which on a part is counted by other rules, or all of them when it names none.
type Change struct {
	Day  string `json:"day"`
	Part string `json:"part,omitempty"`
}

// Fell is the axis that a person hears of without asking: it stands much lower than a week ago. There is one at most.
type Fell struct {
	Axis string `json:"axis"`
	From int    `json:"from"`
	To   int    `json:"to"`
	Days int    `json:"days"`
	Part string `json:"part"` // that pulled it down the most
}

const (
	scoredDays = 8 * 7
	mostBehind = 30
	needUsual  = 2 * 24 * time.Hour // so long there has to be before the last days, to say what is usual
	oneDay     = 24 * time.Hour
	weakSpot   = "security" // the type of a ticket for a weak spot in a library
	security   = "security" // the axis that a person hears of first
)

// The parts of the axis that says how many of 100 tokens went into work that was not done again (docs/adr/0081). The first one is
// the score. Those after it have no weight: they say what it is made of.
const (
	onceAgain   = "once.again"
	onceRed     = "once.red"     // after a red round, or when a ticket came back
	onceRepairs = "once.repairs" // repairs of our own work
	onceRead    = "once.read"    // files that an agent read again. Nobody knows the tokens of that
	onceTickets = "once.tickets" // so many were finished in that time, and so many it takes until the number says something
)

//go:embed scores.json
var scoreRules []byte

// allRules are all versions, the first one first.
var allRules = func() (all []Rules) {
	if err := json.Unmarshal(scoreRules, &all); err != nil {
		panic("scores.json: " + err.Error())
	}
	return all
}()

// NewRules is the version of the rules for the scores that this Agenity makes and the log does not know yet, 0 when there is
// nothing to say. The first ones hold without that.
func NewRules(log []Event) int {
	known := allRules[0].Version
	for i := range log {
		if log[i].Kind == ScoresRuled {
			known = max(known, log[i].Data.Version)
		}
	}
	if last := allRules[len(allRules)-1].Version; last > known {
		return last
	}
	return 0
}

// rulesAt are those that held at a time. Of a version that this Agenity does not know it takes the newest before.
func (s *State) rulesAt(t time.Time) *Rules {
	version := 0
	for _, r := range s.ruled {
		if !r.on.After(t) {
			version = max(version, r.version)
		}
	}
	is := &allRules[0]
	for i := range allRules {
		if allRules[i].Version <= version {
			is = &allRules[i]
		}
	}
	return is
}

// Judge makes the scores of one project again and again, and keeps those of the days that are over.
type Judge struct {
	of    string // State.Of
	few   int
	days  map[string]ScoredDay
	draws map[[2]int]int // see Course.when
}

// Scores are those of a project at a time that is not before its last event.
func (s State) Scores(now time.Time) Scores { return new(Judge).Scores(s, now) }

// Scores is State.Scores.
func (j *Judge) Scores(s State, now time.Time) Scores {
	if len(s.Course.Moments) == 0 {
		return Scores{}
	}
	if j.days == nil || s.Of == "" || s.Of != j.of || s.Few != j.few { // it is counted anew
		j.of, j.few, j.days, j.draws = s.Of, s.Few, map[string]ScoredDay{}, map[[2]int]int{}
	}
	var over []string
	var ends []time.Time
	for _, d := range s.Days[max(0, len(s.Days)-scoredDays-1):] {
		date, err := time.ParseInLocation(time.DateOnly, d.Day, now.Location())
		if end := date.AddDate(0, 0, 1).Add(-time.Nanosecond); err == nil && end.Before(now) {
			over, ends = append(over, d.Day), append(ends, end)
		}
	}
	over, ends = over[max(0, len(over)-scoredDays):], ends[max(0, len(ends)-scoredDays):]
	var asks []time.Time
	for i, day := range over {
		if _, there := j.days[day]; !there {
			asks = append(asks, ends[i])
		}
	}
	made := s.scored(append(asks, now), j.draws)
	is, rules := Scores{Now: made[len(made)-1], Days: []ScoredDay{}}, s.rulesAt(now)
	for i, end := range asks {
		day := end.Format(time.DateOnly)
		j.days[day] = ScoredDay{day, s.rulesAt(end).Version, made[i]}
	}
	for _, day := range over {
		is.Days = append(is.Days, j.days[day])
	}
	maps.DeleteFunc(j.days, func(day string, _ ScoredDay) bool { return !slices.Contains(over, day) })
	is.Changes = s.changes(over, ends, now)
	for i := range allRules {
		if v := allRules[i].Version; v == rules.Version || slices.ContainsFunc(is.Days, func(d ScoredDay) bool { return d.Rules == v }) {
			is.Rules = append(is.Rules, allRules[i])
		}
	}
	is.Fell = is.fell(rules)
	return is
}

// scored are the axes at these times, the earliest first. The last one is now: it alone gets the tickets behind each number.
func (s *State) scored(times []time.Time, draws map[[2]int]int) (all [][]Axis) {
	c, of := &s.Course, make([]*scoring, 0, len(times))
	begun := len(c.Moments)
	for _, w := range c.Ways {
		if w.Begun >= 0 && (w.apart < 0 || w.apart > w.Begun) {
			begun = min(begun, w.Begun)
		}
	}
	var asks []time.Time
	for _, t := range times {
		r, from := s.rulesAt(t), c.Moments[0].At
		if begun <= c.At(t) {
			from = c.Moments[begun].At
		}
		a := &scoring{s: s, rules: r, t: t, i: c.At(t), life: t.Sub(from)}
		a.last = min(max(a.life/4, oneDay), time.Duration(r.Days)*oneDay)
		a.before = min(a.life-a.last, time.Duration(r.Before)*oneDay)
		asks = append(asks, t.Add(-a.last-max(0, a.before)), t.Add(-a.last), a.week(), t)
		of = append(of, a)
	}
	slices.SortFunc(asks, time.Time.Compare)
	asks = slices.CompactFunc(asks, time.Time.Equal)
	cost, marked := s.costAt(asks), s.marksAt(asks)
	at := func(t time.Time) int {
		i, _ := slices.BinarySearchFunc(asks, t, time.Time.Compare)
		return i
	}
	measures := map[string][]measured{}
	for _, m := range s.measured {
		measures[m.Name] = append(measures[m.Name], m)
	}
	for n, a := range of {
		a.cost = [3]costs{cost[at(a.t.Add(-a.last-max(0, a.before)))], cost[at(a.t.Add(-a.last))], cost[at(a.t)]}
		a.onceBefore, a.marks, a.measures, a.draws = cost[at(a.week())], marked[at(a.t)], measures, draws
		if n == len(of)-1 {
			a.tickets = make([]Ticket, 0, len(s.Tickets))
			for _, number := range slices.Sorted(maps.Keys(s.Tickets)) {
				a.tickets = append(a.tickets, s.Tickets[number])
			}
		}
		a.goes()
		var axes []Axis
		for i := range a.rules.Axes {
			axes = append(axes, a.axis(&a.rules.Axes[i]))
		}
		all = append(all, axes)
	}
	return all
}

// costs are the sums of State.Cost of which the scores are made.
type costs struct {
	proven, points, dropped, open, none, cached int64
	checks, again, repairs, read, reread        int64 // see Once
}

func (c *costs) all() int64 { return c.proven + c.dropped + c.open + c.none }

// costAt are they at several times in one go, the earliest first.
func (s *State) costAt(times []time.Time) (all []costs) {
	var sum costs
	names := map[string]*int64{OnProven: &sum.proven, Points: &sum.points, OnDropped: &sum.dropped, OnOpen: &sum.open, OnNone: &sum.none, FromCache: &sum.cached,
		Checking: &sum.checks, DoneAgain: &sum.again, Mending: &sum.repairs, WholeRead: &sum.read, ReadAgain: &sum.reread}
	row := 0
	for _, t := range times {
		for ; row < len(s.Cost.At) && !s.Cost.At[row].After(t); row++ {
			for name, n := range s.Cost.By[row] {
				if to := names[name]; to != nil {
					*to += n
				}
			}
		}
		all = append(all, sum)
	}
	return all
}

// scoring is a project at one of the times at which it is scored.
type scoring struct {
	s        *State
	rules    *Rules
	t        time.Time
	i        int           // the moment that counts then
	tickets  []Ticket      // all of them, only when it is now: nobody asks for those behind an old number
	life     time.Duration // since the work began
	last     time.Duration // so long are the last days, for Pace and Tokens,
	before   time.Duration // and so long are those before that they are compared with
	cost     [3]costs      // before both, before the last days, and then
	marks    marks
	measures map[string][]measured
	draws    map[[2]int]int

	young          int   // so many open tickets are not old
	old            []int // and these are
	took, tookThen []took

	onceBefore costs // before week
	once       *Once // what the tokens since then went into, and the tickets of which something was done again
	anew       []Anew
}

// week is when the last Rules.Days days began, also where the project is younger.
func (a *scoring) week() time.Time { return a.t.Add(-time.Duration(a.rules.Days) * oneDay) }

// twice fills once and anew.
func (a *scoring) twice() {
	is, since := a.s.lately(&a.onceBefore, &a.cost[2], a.week(), a.i)
	if a.once = &is; a.tickets != nil {
		a.anew = a.s.Dearest(since, a.t)
	}
}

// took is how long a ticket took that was proven at a time.
type took struct {
	ticket, seconds int
	at              time.Time
}

// goes looks at the way of each ticket until then.
func (a *scoring) goes() {
	c := &a.s.Course
	since, begins := a.t.Add(-a.last), a.t.Add(-a.last-a.before)
	for _, w := range c.Ways {
		n := sort.Search(len(w.Steps), func(i int) bool { return w.Steps[i].From > a.i }) - 1
		if n < 0 || w.apart >= 0 && w.apart <= a.i {
			continue
		}
		switch w.Steps[n].Place {
		case "", Parked:
		case Proven:
			for n > 0 && w.Steps[n-1].Place == Proven {
				n--
			}
			at := c.Moments[w.Steps[n].From].At
			one := took{ticket: w.Number, at: at, seconds: -1}
			if w.Begun >= 0 && w.Begun <= w.Steps[n].From {
				begun := c.Moments[w.Begun].At
				one.seconds = int((at.Sub(begun) - w.waited.within(begun, at)) / time.Second)
			}
			if at.After(since) {
				a.took = append(a.took, one)
			} else if at.After(begins) {
				a.tookThen = append(a.tookThen, one)
			}
		default:
			if a.t.Sub(c.Moments[w.Steps[0].From].At) > time.Duration(a.rules.Old)*oneDay {
				a.old = append(a.old, w.Number)
			} else {
				a.young++
			}
		}
	}
}

// axis makes one of its parts.
func (a *scoring) axis(r *AxisRule) Axis {
	is := Axis{Axis: r.Axis}
	all, got, sum, missed, lost := 0, 0, 0, 0, 0
	for i := range r.Parts {
		p, rule := Part{Part: r.Parts[i].Part}, &r.Parts[i]
		a.count(&p, rule)
		if p.Why == "" {
			score := rule.score(&p)
			p.Score = &score
			got, sum = got+rule.Weight, sum+rule.Weight*score
			if takes := rule.Weight * (100 - score); takes > lost {
				is.Low, lost = p.Part, takes
			}
			if rule.Holds != "" && p.By[rule.Holds] > 0 && is.Held == "" {
				is.Held = p.Part
			}
		} else if p.Why != WhyNothing && rule.Weight > missed {
			is.Gap, missed = p.Part, rule.Weight
		}
		if p.Why != WhyNothing { // where there is nothing of a kind, nothing of that kind can be wrong
			all += rule.Weight
		}
		is.Parts = append(is.Parts, p)
	}
	if got == 0 || is.Held == "" && got*100 < r.Enough*all {
		is.Gap, is.Low = cmp.Or(is.Gap, r.Parts[0].Part), ""
		return is
	}
	score := int(math.Round(float64(sum) / float64(got)))
	if is.Held != "" {
		score, is.Low = min(score, r.Hold), is.Held
	}
	if is.Low == onceAgain { // it says which of the two it was
		if is.Low = onceRed; 2*a.once.Repairs > a.once.Again {
			is.Low = onceRepairs
		}
	}
	is.Score, is.Gap = &score, ""
	return is
}

func (r *PartRule) score(p *Part) int {
	is := 0.0
	if r.Each != nil {
		for how, takes := range r.Each {
			is += takes * p.By[how]
		}
	} else if p.Of > 0 {
		is = cmp.Or(r.Per, 100) * p.N / p.Of
	}
	return int(math.Round(100 * min(1, max(0, (is-r.Zero)/(r.Full-r.Zero)))))
}

// count is what a part is made of, or why there is nothing to count.
func (a *scoring) count(p *Part, r *PartRule) {
	s, lines := a.s, Lines{}
	if a.i >= 0 {
		lines = s.Course.Moments[a.i].Lines
	}
	mark, first, then, now := func(of int) float64 { return float64(a.marks[of]) }, &a.cost[0], &a.cost[1], &a.cost[2]
	share := func(n, of float64, none string, behind func(*Ticket) bool) {
		p.N, p.Of = n, of
		switch {
		case of == 0 && none != "":
			p.Why = none
		case int(of) < r.Least:
			p.Why, p.Need, p.Have = WhyFew, r.Least, int(of)
		}
		a.behind(p, behind)
	}
	usual := func(is, was float64) {
		days := func(d time.Duration) float64 { return d.Hours() / 24 }
		if p.Part == "pace.points" {
			is, was = is/days(a.last), was/days(a.before)
		}
		p.N, p.Of = math.Round(100*max(0, is))/100, math.Round(100*was)/100
		if p.Of <= 0 {
			p.Why = WhyNoUsual
		}
	}
	switch p.Part {
	case "plan.proof":
		share(mark(sayProof), mark(areOpen), WhyNoneOpen, func(t *Ticket) bool { return isOpen(t) && !t.Named })
	case "plan.size":
		share(mark(haveSize), mark(areOpen), WhyNoneOpen, func(t *Ticket) bool { return isOpen(t) && t.Points == 0 })
	case "plan.needs":
		if share(mark(sayNeeds), mark(areOpen), WhyNoneOpen, func(t *Ticket) bool { return isOpen(t) && !t.Needs }); p.Why == "" && mark(everSaid) == 0 {
			p.Why, p.Tickets, p.Many, p.Doing = WhyUnsaid, nil, 0, nil
		}
	case "plan.age":
		share(float64(a.young), float64(a.young+len(a.old)), WhyNoneOpen, func(t *Ticket) bool { return slices.Contains(a.old, t.Number) })
	case "plan.dates":
		w := s.Course.when(a.t, a.draws)
		switch {
		case lines.Left == 0:
			p.Why = WhyAllDone
		case w.No == Quiet:
			p.Why = WhyIdle
		case w.No == Uneven && w.Of == 0:
			p.Why = WhyTooFar
		case w.No == Early || w.No == Untested:
			p.Why, p.Need, p.Have = WhyFew, NeedTried, w.Of
		default:
			share(float64(w.Held), float64(w.Of), "", nil)
		}

	case "pace.points", "pace.time", "tokens.point":
		if a.life < a.last+needUsual {
			p.Why, p.Need, p.Have = WhyYoung, int((oneDay+needUsual)/oneDay), int(max(0, a.life)/oneDay)
			if p.Part == "tokens.point" && now.all() == 0 {
				p.Why, p.Need, p.Have = WhyNoTokens, 0, 0
			}
			return
		}
		switch p.Part {
		case "pace.points":
			before, begin := s.Course.lines(a.t.Add(-a.last)), s.Course.lines(a.t.Add(-a.last-a.before))
			usual(float64(lines.Proven-before.Proven), float64(before.Proven-begin.Proven))
			if before.Done-begin.Done < r.Least {
				p.Why = WhyNoUsual
			}
			if lines.Left == 0 {
				p.Why = WhyAllDone
			}
			a.lists(p, a.took, func(x, y took) int { return y.at.Compare(x.at) })
			p.Doing = a.working(func(*Ticket) bool { return true })
		case "pace.time":
			last, before := secondsOf(a.took), secondsOf(a.tookThen)
			usual(float64(middleOne(last)), float64(middleOne(before)))
			if len(before) < r.Least {
				p.Why = WhyNoUsual
			} else if len(last) < r.Least {
				p.Why, p.Need, p.Have = WhyFew, r.Least, len(last)
			}
			a.lists(p, slices.DeleteFunc(slices.Clone(a.took), func(t took) bool { return t.seconds < 0 }), func(x, y took) int { return y.seconds - x.seconds })
		case "tokens.point":
			spent, points, was, pointsWas := now.proven-then.proven, now.points-then.points, then.proven-first.proven, then.points-first.points
			switch {
			case now.all() == 0:
				p.Why = WhyNoTokens
			case points <= 0 || spent <= 0:
				p.Why = WhyIdle
			case pointsWas <= 0 || was <= 0:
				p.Why = WhyNoUsual
			default:
				p.N, p.Of = math.Round(float64(spent)/float64(points)), math.Round(float64(was)/float64(pointsWas))
			}
			each := func(t took) float64 {
				if k := s.Tickets[t.ticket]; k.Tokens != nil {
					return float64(k.Tokens.In+k.Tokens.Out) / float64(max(1, k.counts().scope))
				}
				return -1
			}
			a.lists(p, slices.DeleteFunc(slices.Clone(a.took), func(t took) bool { return each(t) < 0 }), func(x, y took) int { return cmp.Compare(each(y), each(x)) })
		}
	case "tokens.lost":
		share(float64(now.dropped), float64(now.all()-now.none), WhyNoTokens, func(t *Ticket) bool { return t.Gone && !t.Own && t.Tokens != nil })
	case "tokens.again":
		if share(float64(now.cached), float64(now.all()), WhyNoTokens, nil); p.Why == "" && p.N == 0 {
			p.Why = WhyNoCache
		}

	case onceAgain, onceRed, onceRepairs, onceRead, onceTickets:
		if a.once == nil {
			a.twice()
		}
		o := a.once
		dearest := func(tokens func(Anew) int64) {
			for _, one := range a.anew {
				if tokens(one) <= 0 {
					continue
				}
				if p.Many++; p.Many <= mostBehind {
					p.Tickets = append(p.Tickets, one.Ticket)
				}
			}
			p.Doing = a.working(func(t *Ticket) bool {
				return slices.ContainsFunc(a.anew, func(one Anew) bool { return one.Ticket == t.Number && tokens(one) > 0 })
			})
		}
		switch p.Part {
		case onceAgain:
			share(float64(o.Again), float64(o.All()), WhyNoTokens, nil)
			dearest(Anew.Cost)
		case onceRed:
			share(float64(o.Again-o.Repairs), float64(o.All()), WhyNoTokens, nil)
			dearest(func(one Anew) int64 { return one.Tokens })
		case onceRepairs:
			share(float64(o.Repairs), float64(o.All()), WhyNoTokens, nil)
			dearest(func(one Anew) int64 { return one.Price })
		case onceRead:
			share(float64(o.Reread), float64(o.Read), WhyUnread, nil)
		case onceTickets:
			share(float64(o.Tickets), float64(a.s.few()), "", nil)
		}

	case "proof.first":
		share(float64(lines.First), float64(lines.Done), "", func(t *Ticket) bool { return t.Place() == Proven && !t.Own && t.Back > 0 })
	case "proof.back":
		share(mark(cameBack), mark(wereOnce), "", func(t *Ticket) bool { return t.marks()[cameBack] > 0 })
	case "proof.walks":
		share(mark(walked)-mark(inVain), mark(walked), "", func(t *Ticket) bool { return t.marks()[inVain] > 0 })

	default:
		a.measure(p)
	}
}

func isOpen(t *Ticket) bool { return t.marks()[areOpen] > 0 }

// measure takes what is known last of the main branch. A check that has not run says nothing new: often no round had the very same
// files, and then the number before it stays, with its own day.
func (a *scoring) measure(p *Part) {
	all := a.measures[p.Part]
	n := sort.Search(len(all), func(i int) bool { return all[i].on.After(a.t) }) - 1
	if n < 0 {
		p.Why = WhyNotYet
		return
	}
	for i := n; i >= 0; i-- {
		if all[i].Why != WhyNotRun {
			n = i
			break
		}
	}
	m := all[n]
	p.At, p.Tool, p.Data, p.Why = m.on, m.Tool, m.Rules, m.Why
	if m.State != Got {
		return
	}
	p.N, p.Of = m.Value, m.Of
	bad := []string{Critical, High, Medium, Low, Unrated}
	switch p.Part {
	case KnownFaults, InsecureCode:
		p.By = map[string]float64{}
		for name, n := range m.Parts {
			p.By[name] = n
		}
		rest := m.Value
		for _, how := range bad {
			rest -= m.Parts[how]
		}
		if rest > 0 { // nobody says how bad these are
			p.By[Unrated] += rest
		}
	case Secrets:
		p.By = map[string]float64{AFind: m.Value}
		for _, name := range []string{InHistory, SetAside} {
			if n, there := m.Parts[name]; there {
				p.By[name] = n
			}
		}
	default:
		if m.Of == 0 {
			p.Why = WhyNothing
		}
	}
	if p.Part == KnownFaults {
		a.behind(p, func(t *Ticket) bool { return t.Type == weakSpot && isOpen(t) })
	}
}

// behind notes the tickets that are behind a number, by their numbers.
func (a *scoring) behind(p *Part, is func(*Ticket) bool) {
	if is == nil {
		return
	}
	for i := range a.tickets {
		if t := &a.tickets[i]; is(t) {
			if p.Many++; p.Many <= mostBehind {
				p.Tickets = append(p.Tickets, t.Number)
			}
		}
	}
	p.Doing = a.working(is)
}

// lists is behind for those that were proven in the last days, in an order.
func (a *scoring) lists(p *Part, of []took, first func(x, y took) int) {
	if a.tickets == nil {
		return
	}
	all := slices.Clone(of)
	slices.SortFunc(all, func(x, y took) int { return cmp.Or(first(x, y), x.ticket-y.ticket) })
	p.Many = len(all)
	for _, t := range all[:min(len(all), mostBehind)] {
		p.Tickets = append(p.Tickets, t.ticket)
	}
}

// working are those of these tickets that somebody works at.
func (a *scoring) working(is func(*Ticket) bool) (all []int) {
	for i := range a.tickets {
		t := &a.tickets[i]
		if place := t.Place(); !t.Own && (place == InWork || place == InReview) && is(t) && len(all) < mostBehind {
			all = append(all, t.Number)
		}
	}
	return all
}

// lines is how the project stood at a time.
func (c *Course) lines(t time.Time) Lines {
	if i := c.At(t); i >= 0 {
		return c.Moments[i].Lines
	}
	return Lines{}
}

func secondsOf(all []took) (list []int) {
	for _, t := range all {
		if t.seconds >= 0 {
			list = append(list, t.seconds)
		}
	}
	slices.Sort(list)
	return list
}

func middleOne(list []int) int {
	if len(list) == 0 {
		return 0
	}
	return list[(len(list)+1)/2-1]
}

// changes are the days from which on something is counted by other rules, so that nobody takes that for a change of the project.
// What is known of libraries is new each day, and is no other way to count.
func (s *State) changes(days []string, ends []time.Time, now time.Time) (all []Change) {
	dayOf := func(t time.Time) string {
		if t.After(now) || len(ends) > 0 && !t.After(ends[0]) {
			return ""
		}
		return t.In(now.Location()).Format(time.DateOnly)
	}
	last := map[string]measured{}
	for _, m := range s.measured {
		if m.State != Got {
			continue
		}
		was, there := last[m.Name]
		last[m.Name] = m
		if there && (!sameTools(was.Tool, m.Tool) || was.Rules != m.Rules && m.Name != KnownFaults) {
			if day := dayOf(m.on); day != "" {
				all = append(all, Change{day, m.Name})
			}
		}
	}
	for i, r := range s.ruled {
		if day := dayOf(r.on); day != "" && !r.on.IsZero() && (i == 0 || s.ruled[i-1].version != r.version) {
			all = append(all, Change{Day: day})
		}
	}
	slices.SortStableFunc(all, func(a, b Change) int { return cmp.Compare(a.Day, b.Day) })
	return slices.Compact(all)
}

// sameTools says whether two measurements were made by the same ones, in whatever order they stand there.
func sameTools(a, b string) bool {
	of := func(tools string) []string { return slices.Sorted(strings.SplitSeq(tools, "+")) }
	return a == b || slices.Equal(of(a), of(b))
}

// fell is the axis that stands much lower than a week ago, or than on the first day after that on which it was known. It is
// compared only when it was made of the same parts by the same rules: else it is another number and nothing has fallen. That
// of the security comes first, then the one that fell the most.
func (is *Scores) fell(r *Rules) (worst *Fell) {
	for i := range is.Now {
		now := &is.Now[i]
		if now.Score == nil || now.few() {
			continue
		}
		for back := min(r.Fell.Within, len(is.Days)); back > 0; back-- {
			d := &is.Days[len(is.Days)-back]
			if d.Rules != r.Version || d.Axes[i].Score == nil || d.Axes[i].few() || !alike(&d.Axes[i], now) || slices.ContainsFunc(is.Changes, func(c Change) bool { return c.Day > d.Day && now.has(c.Part) }) {
				continue
			}
			f := &Fell{now.Axis, *d.Axes[i].Score, *now.Score, back, now.Held}
			if f.From-f.To >= r.Fell.By && (worst == nil || worst.Axis != security && (f.Axis == security || f.From-f.To > worst.From-worst.To)) {
				pulled := 0
				for p := range now.Parts {
					if was, score := d.Axes[i].Parts[p].Score, now.Parts[p].Score; now.Held == "" && was != nil {
						if by := (*was - *score) * r.Axes[i].Parts[p].Weight; by > pulled {
							f.Part, pulled = now.Parts[p].Part, by
						}
					}
				}
				worst = f
			}
			break
		}
	}
	return worst
}

// alike says that the same parts of both are measured.
func alike(a, b *Axis) bool {
	return slices.EqualFunc(a.Parts, b.Parts, func(x, y Part) bool { return x.Part == y.Part && (x.Score == nil) == (y.Score == nil) })
}

// few says that an axis is made of too few finished tickets to judge a project by it. Its number stands there and says of how
// many it is, has no colour, and nobody hears that it fell.
func (a *Axis) few() bool { return a.Of() != nil }

// Of is of how many finished tickets an axis is made when these are too few, and nil else.
func (a *Axis) Of() *int {
	for i := range a.Parts {
		if p := &a.Parts[i]; p.Part == onceTickets && a.Score != nil && p.N < p.Of {
			many := int(p.N)
			return &many
		}
	}
	return nil
}

// has says whether a part, or "" for any, is one of it.
func (a *Axis) has(part string) bool {
	return part == "" || slices.ContainsFunc(a.Parts, func(p Part) bool { return p.Part == part })
}

// MarshalJSON writes a day for web/src/lib/scores.js: the day, the version of its rules, the score of each axis, null for a gap,
// and for each part in their order its score with N and Of, or why there is none.
func (d ScoredDay) MarshalJSON() ([]byte, error) {
	axes, parts := []*int{}, []any{}
	for _, a := range d.Axes {
		axes = append(axes, a.Score)
		for _, p := range a.Parts {
			if p.Score == nil {
				parts = append(parts, p.Why)
			} else {
				parts = append(parts, [3]float64{float64(*p.Score), p.N, p.Of})
			}
		}
	}
	return json.Marshal([]any{d.Day, d.Rules, axes, parts})
}

// Last are the last day that is over and the version of the newest rules: whoever has these has all before them too.
func (is Scores) Last() (day string, version int) {
	if n := len(is.Days); n > 0 {
		day = is.Days[n-1].Day
	}
	if n := len(is.Rules); n > 0 {
		version = is.Rules[n-1].Version
	}
	return day, version
}

// After are the scores for somebody who has all until this day and the rules of this version.
func (is Scores) After(day string, version int) Scores {
	i := slices.IndexFunc(is.Days, func(d ScoredDay) bool { return d.Day > day })
	if i < 0 {
		i = len(is.Days)
	}
	is.Days = is.Days[i:]
	if _, last := is.Last(); last == version {
		is.Rules = nil
	}
	return is
}
