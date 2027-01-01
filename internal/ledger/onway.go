package ledger

import (
	"slices"
	"time"
)

// Fresh is how long a proven ticket still counts among those that are on their way: who looks sees it arrive.
const Fresh = 24 * time.Hour

// Passed says of each ticket that is on its way which steps after the begin it has behind it, see WayOut: Checked or Failing,
// Safe, Unsafe or Unseen, Tried or TryFailed, Read, Merged, Proven and RolledOut, in the order in which they happened. What was
// before it came back the last time does not count any more.
//
// On its way is what is in work or waits for its proof; what was proven within Fresh before now; and where a project
// releases, what was merged after its last release. The log is gone through a few times, however many tickets there are.
func Passed(events []Event, tickets []Ticket, now time.Time) map[int][]string {
	its, all := map[int][]Event{}, []int{}
	proven := map[int]*since{}
	for i := range tickets {
		switch n, place := tickets[i].Number, tickets[i].Place(); {
		case begunIn(place):
			its[n] = []Event{}
			all = append(all, n)
		case place == Proven:
			proven[n] = &since{}
		}
	}
	for _, n := range notYetOut(events, proven, now) {
		its[n] = []Event{}
		all = append(all, n)
	}
	if len(all) == 0 {
		return nil
	}
	commits := map[string]bool{}
	for i := range events {
		e := &events[i]
		of := []int{e.Ticket}
		switch e.Kind {
		case ProofsBegan:
			of = all
		case DeployDone, DeployRestored:
			of = e.Data.Tickets
		}
		for _, n := range of {
			if log, there := its[n]; there {
				if its[n] = append(log, *e); e.Data.Commit != "" {
					commits[e.Data.Commit] = true
				}
			}
		}
	}
	found := looks(events, commits)
	passed := make(map[int][]string, len(all))
	for n, log := range its {
		if steps := Behind(wayWith(log, n, found)); steps != nil {
			passed[n] = steps
		}
	}
	return passed
}

// Behind is what a way says of its steps since the ticket came back the last time: of each step only the last word.
func Behind(way []Mark) []string {
	var steps []string
	for _, m := range way {
		switch m.Step {
		case Returned:
			steps = nil
			continue
		case Checked, Failing, Unsafe: // the last round counts, with all that it says
			steps = without(steps, Checked, Failing, Safe, Unsafe, Unseen)
		case Tried, TryFailed:
			steps = without(steps, Tried, TryFailed)
		case TakenBack:
			steps = without(steps, RolledOut)
			continue
		case Safe, Unseen, Read, Merged, Proven, RolledOut:
			if slices.Contains(steps, m.Step) {
				continue
			}
		default:
			continue
		}
		steps = append(steps, m.Step)
	}
	return steps
}

func without(steps []string, some ...string) []string {
	return slices.DeleteFunc(steps, func(s string) bool { return slices.Contains(some, s) })
}

// since is when a ticket was merged and when it was proven, each the last time.
type since struct{ merged, proven time.Time }

// notYetOut are those of the proven tickets that are still on their way, see Passed.
func notYetOut(events []Event, proven map[int]*since, now time.Time) (all []int) {
	var released time.Time
	for i := range events {
		switch e := &events[i]; e.Kind {
		case DeployDone:
			if e.At.After(released) {
				released = e.At
			}
		case WorkBuilt:
			if t := proven[e.Ticket]; t != nil && e.At.After(t.merged) {
				t.merged = e.At
			}
		case ProofPassed:
			if t := proven[e.Ticket]; t != nil && e.At.After(t.proven) {
				t.proven = e.At
			}
		}
	}
	for n, t := range proven {
		if now.Sub(t.proven) < Fresh || !released.IsZero() && t.merged.After(released) {
			all = append(all, n)
		}
	}
	return all
}

// looksFor are the measures that say whether a commit is safe (docs/adr/0046).
var looksFor = []string{Secrets, KnownFaults, InsecureCode}

// Looked is what was found of it in the commit of the last round of a ticket, each that somebody has looked for once.
func Looked(events []Event, ticket int) (found []Measure) {
	var last *Event
	for i := range events {
		if e := &events[i]; e.Ticket == ticket && (e.Kind == RoundGreen || e.Kind == RoundRed) && (last == nil || !e.At.Before(last.At)) {
			last = e
		}
	}
	if last == nil || last.Data.Commit == "" {
		return nil
	}
	for _, name := range looksFor {
		for i := range slices.Backward(events) {
			if m := events[i].Data.Measure; events[i].Kind == Measured && m != nil && !m.Main && m.Commit == last.Data.Commit && m.Name == name {
				found = append(found, *m)
				break
			}
		}
	}
	return found
}

// looks says of these commits Safe when each of the three was looked for that the project has, and Unseen when one of them
// could not be. Of a commit in which nobody has looked for anything it says nothing.
func looks(events []Event, of map[string]bool) map[string]string {
	if len(of) == 0 {
		return nil
	}
	whys := map[string]map[string]string{}
	for i := range events {
		m := events[i].Data.Measure
		if events[i].Kind != Measured || m == nil || m.Main || !of[m.Commit] || !slices.Contains(looksFor, m.Name) {
			continue
		}
		if whys[m.Commit] == nil {
			whys[m.Commit] = map[string]string{}
		}
		whys[m.Commit][m.Name] = m.Why // the last time counts
	}
	says := make(map[string]string, len(whys))
	for commit, why := range whys {
		looked, open := false, false
		for _, name := range looksFor {
			switch is, there := why[name]; {
			case there && is == "":
				looked = true
			case is == WhyNothing:
			case !there, is == WhyNotRun:
				open = true
			default: // it was tried
				looked, open = true, true
			}
		}
		if looked {
			if says[commit] = Safe; open {
				says[commit] = Unseen
			}
		}
	}
	return says
}
