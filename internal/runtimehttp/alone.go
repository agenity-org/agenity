package runtimehttp

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// alone is a ticket that is in work while nobody works on it: the board says "In work", and nothing happens.
type alone struct {
	Ticket int        `json:"ticket,omitempty"`
	Who    string     `json:"who,omitempty"` // has it, by the name of now
	Why    string     `json:"why"`
	For    string     `json:"for,omitempty"`   // Waits: whom it has asked, when that is somebody else than who reads this
	Halt   string     `json:"halt,omitempty"`  // Halted: the kind of runtime.Halt. Rests: runtime.HaltDay, or "" for its subscription
	Of     string     `json:"of,omitempty"`    // runtime.HaltDay and HaltMoney: whose money is used up, as there
	Most   float64    `json:"most,omitempty"`  // and how much that was
	Since  *time.Time `json:"since,omitempty"` // Waits and Quiet
	Until  *time.Time `json:"until,omitempty"` // Rests and Again: it goes on by itself then
	Needs  bool       `json:"needs,omitempty"` // nothing goes on before whoever reads this does something
}

// Why nobody works on it.
const (
	waitsForYou = "waits"   // whoever has it has asked a person something about it, see For
	nobodyHasIt = "nobody"  //
	isGone      = "gone"    // whoever had it is no agent any more
	isStopped   = "stopped" // or its program has ended, and nothing starts it but a person
	isPaused    = "paused"  // by the person
	isHalted    = "halted"  // its model does not answer before a person does something
	isResting   = "rests"   // until its subscription is fresh again, or the next day of a source of models begins
	startsAgain = "again"   // it did not start, and Agenity tries again at a known time
	isQuiet     = "quiet"   // it runs and has done nothing for longer than rest
)

// rest is how long an agent of a project can do nothing before anybody says so: between two steps it is still for minutes.
func (s *Server) rest(project string) time.Duration {
	return limits.Reads(s.rt.Limit).Long(project, limits.QuietAgent)
}

// rests is whether an agent cannot go on now, whatever somebody tells it.
func (a alone) rests() bool { return a.Why == isResting || a.Why == isHalted }

// inWords is why it rests, for Agenity itself, which says it to the person in its own words. when writes a time.
func (a alone) inWords(when func(time.Time) string) string {
	says := map[string]string{
		"":                 "its subscription is used up",
		runtime.HaltDay:    "all that " + a.Of + " may cost in a day is used up",
		runtime.HaltMoney:  fmt.Sprintf("the $%.2f for %s and its helpers are used up, and the person can give more on the page", a.Most, a.Of),
		runtime.HaltSignIn: "its sign-in has ended, and it goes on after a new one",
		runtime.HaltModel:  "its account does not have its model",
		runtime.HaltPlan:   "its subscription is refused",
	}[a.Halt]
	if a.Until != nil {
		says += ". It goes on by itself then: " + when(*a.Until)
	}
	return "cannot go on now: " + says
}

// whyNot says why an agent does nothing now, with an empty Why while it works, and until it was still for as long as rest. One whose model
// is refused does not work, whatever its screen does: it prints the refusal.
func whyNot(is *runtime.SessionInfo, known, inAStep bool, rest time.Duration, now time.Time) alone {
	if is != nil && whichSignIn(is) != "" { // also before it runs, and where it runs elsewhere
		return alone{Why: isHalted, Halt: whichSignIn(is)}
	}
	switch {
	case inAStep && (is == nil || is.Halt == nil):
		return alone{}
	case is == nil && known:
		return alone{Why: isStopped}
	case is == nil:
		return alone{Why: isGone}
	}
	if back := is.ComingBack; back != nil {
		switch {
		case back.State == "queued" || back.State == "starting":
			return alone{}
		case back.State == "waiting":
			return alone{Why: startsAgain, Until: back.NextTry}
		}
		return alone{Why: isStopped}
	}
	if is.Exited {
		return alone{Why: isStopped}
	}
	if is.Paused {
		return alone{Why: isPaused}
	}
	if is.Continues != nil { // with another model, and that one takes calls
		return alone{}
	}
	if h := is.Halt; h != nil {
		switch h.Kind {
		case runtime.HaltLimit:
			return alone{Why: isResting, Until: h.Until}
		case runtime.HaltDay:
			return alone{Why: isResting, Halt: h.Kind, Of: h.Of, Most: h.Most, Until: h.Until}
		}
		return alone{Why: isHalted, Halt: h.Kind, Of: h.Of, Most: h.Most}
	}
	if is.Rests != nil {
		return alone{Why: isResting, Until: is.Rests}
	}
	if still := time.Duration(is.IdleSeconds * float64(time.Second)); still >= rest {
		since := now.Add(-still).Truncate(time.Minute) // the same answer until something changes
		return alone{Why: isQuiet, Since: &since}
	}
	return alone{}
}

// leftAlone are the tickets that are in work while nobody works on them, by their numbers. other names whom a question is
// for, when that is not who reads this.
func leftAlone(is ledger.State, agents []string, whoHas func(*ledger.Way) string, doing func(agent string) alone, helpers func(agent string) []string, asks []foryou.Item, other func(foryou.Item) string) []alone {
	all := []alone{}
	works := func(agent string) bool { return doing(agent).Why == "" }
	somebody := slices.ContainsFunc(agents, works)
	for _, w := range is.Course.Ways {
		if t := is.Tickets[w.Number]; t.Place() != ledger.InWork {
			continue
		}
		who, one := whoHas(w), alone{Why: nobodyHasIt}
		if who != "" {
			one = doing(who)
		}
		if one.Why == "" || one.Why == isQuiet && slices.ContainsFunc(helpers(who), works) { // or it waits for them
			continue
		}
		if q := slices.IndexFunc(asks, func(q foryou.Item) bool { return q.Ticket == w.Number }); q >= 0 {
			who, one = cmp.Or(asks[q].From, who), alone{Why: waitsForYou, For: other(asks[q]), Since: &asks[q].At}
		}
		without := one.Why == isResting || one.Why == startsAgain || one.For != "" // whoever reads this has nothing to do
		one.Ticket, one.Who, one.Needs = w.Number, who, !without && (one.Why == waitsForYou || one.Why == isHalted || !somebody)
		all = append(all, one)
	}
	return all
}

// doing asks all agents what they do now, once. It answers for each by its name, see whyNot.
func (s *Server) doing(now time.Time) func(agent string) alone {
	runs, waits := s.rt.Agents()
	infos, busy := map[string]*runtime.SessionInfo{}, s.stepsAmong(runs)
	for _, info := range slices.Concat(waits, runs) {
		infos[info.Name] = info
	}
	return func(agent string) alone {
		standing, known := s.rt.Standing(agent)
		return whyNot(infos[agent], known, busy[agent], s.rest(standing.Team), now)
	}
}

// leftAlone looks at what the agents of a project do now. A question belongs to one person (docs/adr/0029): the others
// read whom the ticket waits for, and nothing of what was asked.
func (s *Server) leftAlone(ctx context.Context, repo string, agents []string, is ledger.State, doing func(string) alone) []alone {
	holders := s.rt.TicketHolders(repo)
	whoHas := func(w *ledger.Way) string { return cmp.Or(holders[w.Number], s.whoHad(w, is.Course)) }
	var mine, theirs []foryou.Item
	for _, q := range s.rt.ForYou().Asking() {
		switch {
		case q.Ticket == 0 || runtime.RepoAddress(q.Repo) != repo:
		case s.isFor(ctx, q):
			mine = append(mine, s.asItIsNow(q))
		default:
			theirs = append(theirs, s.asItIsNow(q))
		}
	}
	other := func(q foryou.Item) string { return s.notMeThen(ctx, q.Person, q.At) }
	return leftAlone(is, agents, whoHas, doing, s.rt.HelpersOf, slices.Concat(mine, theirs), other)
}

// whoHad is who the log names for a ticket, by the name of now.
func (s *Server) whoHad(w *ledger.Way, c ledger.Course) string {
	name := w.Steps[len(w.Steps)-1].Who
	for _, step := range slices.Backward(w.Steps) {
		if by := c.Moments[step.From].Event.By; by.Agent == name && by.ID != "" {
			return cmp.Or(s.rt.NameNow(by.ID), name)
		}
	}
	return name
}
