package ledger

import (
	"slices"
	"sort"
	"time"
)

// Who looks at the work before it counts as done, how often, and how often that found something (docs/adr/0081). It is counted
// from what each of them writes anyway: a round of checks, a search for what is not safe, a second reader, and a proof.

// Who looks.
const (
	ByTests    = "tests"
	ByBrowser  = "browser" // the running program is used as its user does, see Walked
	BySecurity = "security"
	ByReader   = "reader" // somebody who did not build it reads it
	ByProof    = "proof"
)

// lookers are all of them as a page shows them, with what an agent uses its tokens for when it is one of them.
var lookers = []struct{ who, activity string }{{ByTests, ""}, {ByBrowser, ""}, {BySecurity, ""}, {ByReader, Review}, {ByProof, Proving}}

// beforeTests are the steps of a round before its tests. One that is red there has run none.
var beforeTests = []string{"merge", "safe", "tools", "setup"}

// aLook is that one of them looked at the work.
type aLook struct {
	on    time.Time
	who   string
	times int64 // 0 when it was counted before, and only now found something
	found int64 // 1 when it did. One look counts once, however much it found
	agent int64 // 1 for an agent: a program and a person use no tokens
}

// look notes who looked at the work in an event, and whether that found something.
func (f *fold) look(e *Event, on time.Time) {
	is := func(yes bool) int64 {
		if yes {
			return 1
		}
		return 0
	}
	switch e.Kind {
	case RoundGreen, RoundRed:
		if !slices.Contains(beforeTests, e.Data.How) {
			f.looked = append(f.looked, aLook{on, ByTests, 1, is(e.Kind == RoundRed && e.Data.How != "walk"), 0})
		}
		if e.Data.Why == Walked {
			f.looked = append(f.looked, aLook{on, ByBrowser, 1, is(e.Data.How == "walk"), 0})
		}
	case Measured: // a search writes up to three of them for one push, and a look at the main branch is none at a change
		m := e.Data.Measure
		if m.Main || m.State != Got || m.Name != KnownFaults && m.Name != Secrets && m.Name != InsecureCode {
			return
		}
		push, finds := [2]string{m.Commit, m.Onto}, m.Parts[News] > 0
		if found, known := f.safe[push]; !known || finds && !found {
			f.looked = append(f.looked, aLook{on, BySecurity, is(!known), is(finds), 0})
			f.safe[push] = finds
		}
	case ReviewPassed, ReviewReturned:
		f.looked = append(f.looked, aLook{on, ByReader, 1, is(e.Kind == ReviewReturned), is(e.By.Agent != "")})
	case ProofPassed, ProofFailed:
		if e.Kind == ProofFailed || e.Data.How != Closed { // at a closed one nobody has looked
			f.looked = append(f.looked, aLook{on, ByProof, 1, is(e.Kind == ProofFailed), is(e.By.Agent != "" && e.Data.How != Checks)})
		}
	}
}

// Looks is how often one of them looked at the work in a stretch of time.
type Looks struct {
	Who   string `json:"who"`
	Times int64  `json:"times"`
	Found int64  `json:"found"`          // so many of them found something
	Each  int64  `json:"each,omitempty"` // tokens for one look of an agent, 0 where nobody knows them or a program looks

	agents, tokens int64
}

func (l Looks) forOne() Looks {
	if l.Each = 0; l.agents > 0 {
		l.Each = l.tokens / l.agents
	}
	return l
}

// LooksLately is that of the last days, at which the scores look too, and how many days these are. Who has not looked is not there.
func (s State) LooksLately(now time.Time) (all []Looks, days int) {
	days = s.rulesAt(now).Days
	since := now.Add(-time.Duration(days) * oneDay)
	cost := s.Cost.between(since, now)
	for _, l := range lookers {
		one := Looks{Who: l.who}
		if l.activity != "" {
			one.tokens = cost[ByActivity+l.activity]
		}
		all = append(all, one)
	}
	first := sort.Search(len(s.looked), func(i int) bool { return s.looked[i].on.After(since) })
	for _, look := range s.looked[first:] {
		if look.on.After(now) {
			break
		}
		one := &all[slices.IndexFunc(all, func(l Looks) bool { return l.Who == look.who })]
		one.Times, one.Found, one.agents = one.Times+look.times, one.Found+look.found, one.agents+look.agent
	}
	return LooksTogether(all), days
}

// LooksTogether is that of several projects.
func LooksTogether(each ...[]Looks) []Looks {
	all := []Looks{}
	for _, l := range lookers {
		sum := Looks{Who: l.who}
		for _, one := range slices.Concat(each...) {
			if one.Who == l.who {
				sum.Times, sum.Found, sum.agents, sum.tokens = sum.Times+one.Times, sum.Found+one.Found, sum.agents+one.agents, sum.tokens+one.tokens
			}
		}
		if sum.Times > 0 {
			all = append(all, sum.forOne())
		}
	}
	return all
}
