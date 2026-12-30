package runtimehttp

import (
	"cmp"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// alone is a ticket that is in work while nobody works on it: the board says "In work", and nothing happens.
type alone struct {
	Ticket int        `json:"ticket"`
	Who    string     `json:"who,omitempty"` // has it, by the name of now
	Why    string     `json:"why"`
	Halt   string     `json:"halt,omitempty"`  // Halted: the kind of runtime.Halt
	Since  *time.Time `json:"since,omitempty"` // Waits and Quiet
	Until  *time.Time `json:"until,omitempty"` // Rests and Again: it goes on by itself then
	Needs  bool       `json:"needs,omitempty"` // nothing goes on before the person does something
}

// Why nobody works on it.
const (
	waitsForYou = "waits"   // whoever has it has asked the person something about it
	nobodyHasIt = "nobody"  //
	isGone      = "gone"    // whoever had it is no agent any more
	isStopped   = "stopped" // or its program has ended, and nothing starts it but a person
	isPaused    = "paused"  // by the person
	isHalted    = "halted"  // its model does not answer
	isResting   = "rests"   // until its subscription is fresh again
	startsAgain = "again"   // it did not start, and Agenity tries again at a known time
	isQuiet     = "quiet"   // it runs and has done nothing for longer than aRest
)

// aRest is how long an agent can do nothing before anybody says so: between two steps it is still for minutes.
const aRest = 10 * time.Minute

// whyNot says why an agent does nothing now, with an empty Why while it works.
func whyNot(is *runtime.SessionInfo, known, inAStep bool, now time.Time) alone {
	switch {
	case inAStep:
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
	if is.Halt != nil && is.Halt.Kind == runtime.HaltLimit {
		return alone{Why: isResting, Until: is.Halt.Until}
	}
	if is.Halt != nil {
		return alone{Why: isHalted, Halt: is.Halt.Kind}
	}
	if is.Rests != nil {
		return alone{Why: isResting, Until: is.Rests}
	}
	if still := time.Duration(is.IdleSeconds * float64(time.Second)); still >= aRest {
		since := now.Add(-still).Truncate(time.Minute) // the same answer until something changes
		return alone{Why: isQuiet, Since: &since}
	}
	return alone{}
}

// leftAlone are the tickets that are in work while nobody works on them, by their numbers.
func leftAlone(is ledger.State, agents []string, whoHas func(*ledger.Way) string, doing func(agent string) alone, helpers func(agent string) []string, asks []foryou.Item) []alone {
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
			who, one = cmp.Or(asks[q].From, who), alone{Why: waitsForYou, Since: &asks[q].At}
		}
		byItself := one.Why == isResting || one.Why == startsAgain
		one.Ticket, one.Who, one.Needs = w.Number, who, one.Why == waitsForYou || one.Why == isHalted || !somebody && !byItself
		all = append(all, one)
	}
	return all
}

// leftAlone asks the agents of a project what they do now.
func (s *Server) leftAlone(repo string, agents []string, is ledger.State, now time.Time) []alone {
	runs, waits := s.rt.Agents()
	infos, busy := map[string]*runtime.SessionInfo{}, s.inAStep()
	for _, info := range slices.Concat(waits, runs) {
		infos[info.Name] = info
	}
	doing := func(agent string) alone {
		_, known := s.rt.Standing(agent)
		return whyNot(infos[agent], known, busy[agent], now)
	}
	holders := s.rt.TicketHolders(repo)
	whoHas := func(w *ledger.Way) string { return cmp.Or(holders[w.Number], s.whoHad(w, is.Course)) }
	asks := slices.DeleteFunc(s.waiting(foryou.Question, nil), func(q foryou.Item) bool { return q.Ticket == 0 || runtime.RepoAddress(q.Repo) != repo })
	return leftAlone(is, agents, whoHas, doing, s.rt.HelpersOf, asks)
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
