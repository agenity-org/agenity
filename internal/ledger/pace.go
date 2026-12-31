package ledger

import (
	"maps"
	"slices"
	"strings"
	"time"
)

// How fast a project goes and what that costs (docs/adr/0066).

// Velocity is what the last stretches of a project brought: its sprints, or its days where it has none.
type Velocity struct {
	Hours int     `json:"hours"` // how long one of them lasts
	Days  bool    `json:"days,omitempty"`
	Last  []int   `json:"last"` // what each of them brought, the last one last
	Mean  float64 `json:"mean"`
	Trend string  `json:"trend,omitempty"` // Faster, Slower or Steady, "" while there are too few
	Needs float64 `json:"needs,omitempty"` // so much one of them has to bring until the plan ends, 0 when no plan has an end that is to come
}

// How the last few of them were beside all that are looked at.
const (
	Faster = "faster"
	Slower = "slower"
	Steady = "steady"
)

const (
	velocityOf = 12 // so many are looked at
	trendOf    = 3  // and so many of them say how it goes now
	trendBy    = 10 // of 100 more or less
)

// VelocityOf is that of a project. A sprint that runs still is not among them.
func VelocityOf(c Course, flow Flow, all []Sprint, now time.Time, plan Line) (v Velocity) {
	is := c.At(now)
	if v.Last = []int{}; is < 0 {
		return v
	}
	if v.Hours = flow.Hours; flow.Off || flow.Hours == 0 {
		v.Hours, v.Days = 24, true
		for end := midnight(now).AddDate(0, 0, -1); len(v.Last) < velocityOf && end.After(c.Moments[0].At); end = end.AddDate(0, 0, -1) {
			v.Last = append(v.Last, c.proven(end)-c.proven(end.AddDate(0, 0, -1)))
		}
		slices.Reverse(v.Last)
	} else {
		for _, s := range all {
			if s.Over {
				v.Last = append(v.Last, s.Net)
			}
		}
		v.Last = v.Last[max(0, len(v.Last)-velocityOf):]
	}
	mean := func(of []int) float64 {
		sum := 0
		for _, n := range of {
			sum += n
		}
		return float64(sum) / float64(max(1, len(of)))
	}
	v.Mean = mean(v.Last)
	if len(v.Last) > trendOf {
		v.Trend = Steady
		switch few := mean(v.Last[len(v.Last)-trendOf:]); {
		case few*100 > v.Mean*(100+trendBy):
			v.Trend = Faster
		case few*100 < v.Mean*(100-trendBy):
			v.Trend = Slower
		}
	}
	if left := c.Moments[is].Left; left > 0 && plan.Ends.After(now) {
		v.Needs = float64(left) / max(1, plan.Ends.Sub(now).Hours()/float64(v.Hours))
	}
	return v
}

func (c Course) proven(t time.Time) int {
	if i := c.At(t); i >= 0 {
		return c.Moments[i].Proven
	}
	return 0
}

// Running is the sprint that runs, beside what an even pace would have brought until now.
type Running struct {
	From   time.Time `json:"from"`
	Until  time.Time `json:"until"`
	Goal   int       `json:"goal,omitempty"`
	Proven int       `json:"proven"`
	Of     int       `json:"of"`    // what it promised
	Even   int       `json:"even"`  // of these
	Steps  []LeftAt  `json:"steps"` // what was left of it: when it began, and each time when that changed
}

// LeftAt is how much was left from a time on.
type LeftAt struct {
	At   time.Time `json:"at"`
	Left int       `json:"left"`
}

// RunningOf is nil when none runs or the running one promised nothing.
func RunningOf(c Course, all []Sprint, now time.Time) *Running {
	if len(all) == 0 || all[len(all)-1].Over || all[len(all)-1].Promise == 0 {
		return nil
	}
	s := all[len(all)-1]
	gone := min(1, max(0, now.Sub(s.From).Seconds()/max(1, s.Until.Sub(s.From).Seconds())))
	return &Running{From: s.From, Until: s.Until, Goal: s.Goal, Proven: s.Kept, Of: s.Promise, Even: int(gone*float64(s.Promise) + 0.5), Steps: c.leftOf(s, now)}
}

// leftOf follows the promise of a sprint. Each ticket counts what it did when the sprint began, as in Sprint.Kept.
func (c Course) leftOf(s Sprint, now time.Time) []LeftAt {
	first, last := c.At(s.From), c.At(now)
	by := map[int]int{}
	for _, w := range c.Ways {
		was := w.At(first)
		if w.Own || was.Place == Proven || !slices.Contains(s.Promised, w.Number) {
			continue
		}
		proven := false
		for _, step := range w.Steps {
			if step.From <= first || step.From > last || (step.Place == Proven) == proven {
				continue
			}
			if proven = !proven; proven {
				by[step.From] -= was.Points
			} else {
				by[step.From] += was.Points
			}
		}
	}
	all, left := []LeftAt{{s.From, s.Promise}}, s.Promise
	for _, moment := range slices.Sorted(maps.Keys(by)) {
		left += by[moment]
		all = append(all, LeftAt{c.Moments[moment].At, left})
	}
	return all
}

// Took is how long tickets of one kind took from when somebody took them to their proof.
type Took struct {
	Kind    string `json:"kind"`    // one of Signs
	Tickets int    `json:"tickets"` // so many of them are proven, and somebody saw them begin
	Half    int    `json:"half"`    // half of them took no more than so many seconds, 0 while there are fewer than NeedOfSize
	all     []int
}

// TookOf says it for each kind that there is, until a time. Time in which one waited for another project is not in it, as in
// Lines.Usual.
func (c Course) TookOf(until time.Time) (all []Took) {
	is, by := c.At(until), map[string][]int{}
	for _, w := range c.Ways {
		if _, proven, _ := w.stood(is); !proven || w.Begun < 0 || w.Begun > is {
			continue
		}
		_, at := w.provenAt(is)
		from, to := c.Moments[w.Begun].At, c.Moments[at].At
		by[SignOf(w.Type)] = append(by[SignOf(w.Type)], int((to.Sub(from)-w.waited.within(from, to))/time.Second))
	}
	return tookBy(by)
}

func tookBy(by map[string][]int) (all []Took) {
	for _, kind := range Signs {
		if took := by[kind]; len(took) > 0 {
			slices.Sort(took)
			all = append(all, Took{Kind: kind, Tickets: len(took), Half: int(middleOf(took)), all: took})
		}
	}
	return all
}

// TookTogether is that of several projects.
func TookTogether(of ...[]Took) []Took {
	by := map[string][]int{}
	for _, one := range of {
		for _, t := range one {
			by[t.Kind] = append(by[t.Kind], t.all...)
		}
	}
	return tookBy(by)
}

// OnAccount is the name in State.Cost of what was used on one subscription; behind it stands its ID in Agenity. What
// was used before that was noted has none.
const OnAccount = "sub."

// Price is what a point costs.
type Price struct {
	Tokens int64 `json:"tokens"`        // of the proven tickets of which the tokens are known
	Points int   `json:"points"`        // and what they are worth. The others are not known, and never 0
	Used   int64 `json:"used"`          // all that the project has used
	One    int64 `json:"one,omitempty"` // what one point took, 0 while nobody knows
	// On says how much of it each subscription gave, by its ID. What is missing to Used was not noted.
	On map[string]int64 `json:"-"`
}

// PriceOf is that of a project until a time.
func PriceOf(cost Tally, until time.Time) Price {
	sums := cost.Until(until)
	p := Price{Tokens: sums[OnProven], Points: int(sums[Points]), On: map[string]int64{}}
	for name, n := range sums {
		switch id, on := strings.CutPrefix(name, OnAccount); {
		case on:
			p.On[id] = n
		case name == OnProven, name == OnOpen, name == OnDropped, name == OnNone:
			p.Used += n
		}
	}
	return p.ForOne()
}

// ForOne is it with what one point took.
func (p Price) ForOne() Price {
	if p.One = 0; p.Points > 0 {
		p.One = p.Tokens / int64(p.Points)
	}
	return p
}
