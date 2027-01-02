package asks

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
)

// ─── who has to hear of it next ──────────────────────────────────

// Lead is who leads a project at this moment, for whoever wants to tell it something.
type Lead struct {
	ID   string // the lasting one, "" when nobody leads there
	Name string
	Can  bool   // it runs and can go on
	Idle bool   // no turn of it is under way
	Why  string // it cannot, in words
}

// Hears says whether it can be told something now.
func (l Lead) Hears() bool { return l.ID != "" && l.Can && l.Idle }

// Step is what happens next about an ask.
type Step int

const (
	Nothing   Step = iota
	TellsLead      // the one who leads the asked project hears it
	TellsAgain
	TellsLate   // it took it, and the time that it gave is over
	SaysSilent  // the one who asked hears that nothing comes
	GoesWithout // the one who asked waits no longer. The ask stays, and when something comes after all it hears that
)

// Next is the next step about an ask that is open. up is since when this program runs: before that nobody could do anything. How long
// whoever is asked can do nothing about it before the next one hears that, and when something is due that was taken without a time, are
// two limits.
//
// The lead that is asked hears it twice, then the one who asked hears that nothing came, and at last, once, that it goes on without it
// (docs/adr/0098). What was taken is left alone until its time. A new lead has heard nothing yet.
func (a Ask) Next(lead Lead, up, now time.Time, reads limits.Reads) Step {
	if !a.Open() || a.With != "" {
		return Nothing
	}
	due := a.At
	if a.State == Taken {
		if due = a.Till; due.IsZero() {
			due = a.Took.Add(reads.Long("", limits.AskTaken))
		}
	}
	knows := a.TookBy == lead.ID && a.State == Taken
	last, times := time.Time{}, 0
	for _, t := range a.Told {
		knows = knows || t.By == lead.ID
		if !t.At.Before(due) {
			last, times = t.At, times+1
		}
	}
	quiet := now.Sub(latest(due, last, up)) // so long nothing has come of it
	again := reads.Long("", limits.AskAgain)
	silent := 2 * again
	if times > 1 {
		silent = again
	}
	switch {
	case !knows && lead.Hears():
		return TellsLead
	case now.Before(due):
		return Nothing
	case times == 0 && lead.Hears():
		return TellsLate
	case times == 1 && lead.Hears() && quiet >= again:
		return TellsAgain
	case a.Without.IsZero() && (now.Sub(latest(a.Silent, up)) >= again && !a.Silent.IsZero() || quiet >= silent+2*again):
		return GoesWithout // also when the one who asked could hear nothing itself
	case a.Silent.IsZero() && quiet >= silent:
		return SaysSilent
	}
	return Nothing
}

func latest(all ...time.Time) time.Time { return slices.MaxFunc(all, time.Time.Compare) }

// ─── who waits for whom ──────────────────────────────────────────

// Circles are the projects that wait for each other: each circle is the asks along it, every one to the project that has asked
// the next one, and the longest open one where there are several between two. Only an ask for which a ticket waits holds
// something up.
func Circles(all []Ask) [][]Ask {
	to := map[string]map[string]Ask{}
	var names []string
	for _, a := range all {
		if !a.Waits() || a.From == a.To {
			continue
		}
		if to[a.From] == nil {
			to[a.From] = map[string]Ask{}
			names = append(names, a.From)
		}
		if was, is := to[a.From][a.To]; !is || a.At.Before(was.At) {
			to[a.From][a.To] = a
		}
	}
	slices.Sort(names)
	var circles [][]Ask
	in := map[string]bool{} // of a circle that is found: it is said once
	for _, start := range names {
		if in[start] {
			continue
		}
		if circle := back(to, start); circle != nil {
			circles = append(circles, circle)
			for _, a := range circle {
				in[a.From] = true
			}
		}
	}
	return circles
}

// back is the shortest way from a project back to itself, nil when there is none.
func back(to map[string]map[string]Ask, start string) []Ask {
	came, next := map[string]Ask{}, []string{start}
	for len(next) > 0 {
		at := next[0]
		next = next[1:]
		var ways []Ask
		for _, a := range to[at] {
			ways = append(ways, a)
		}
		slices.SortFunc(ways, func(a, b Ask) int { return strings.Compare(a.To, b.To) })
		for _, a := range ways {
			if _, was := came[a.To]; was {
				continue
			}
			came[a.To] = a
			if a.To == start {
				way := []Ask{a}
				for way[0].From != start {
					way = append([]Ask{came[way[0].From]}, way...)
				}
				return way
			}
			next = append(next, a.To)
		}
	}
	return nil
}

// CircleOf is the circle in which this ask stands, nil when there is none.
func CircleOf(all []Ask, id string) []Ask {
	for _, circle := range Circles(all) {
		if slices.ContainsFunc(circle, func(a Ask) bool { return a.ID == id }) {
			return circle
		}
	}
	return nil
}

// ─── who has what somebody needs ─────────────────────────────────

// Who finds the project that is meant: by its name, or by what it offers. More than one says that nobody can tell which.
func Who(word string, projects []string, offers map[string]Offer) (all []string) {
	plain := func(s string) string {
		return strings.Map(func(c rune) rune {
			if unicode.IsLetter(c) || unicode.IsNumber(c) {
				return unicode.ToLower(c)
			}
			return -1
		}, s)
	}
	for _, p := range projects {
		if plain(p) == plain(word) && plain(word) != "" {
			return []string{p}
		}
	}
	best, need := 0, strings.Fields(foryou.Meaning(word))
	for _, p := range projects {
		has, n := strings.Fields(foryou.Meaning(p+" "+offers[p].Text)), 0
		for _, w := range need {
			if slices.ContainsFunc(has, func(h string) bool { return alike(w, h) }) {
				n++
			}
		}
		switch {
		case n == 0 || n < best:
		case n > best:
			best, all = n, []string{p}
		default:
			all = append(all, p)
		}
	}
	return all
}

// alike says whether two words are forms of one, as "release" and "released" are. Short ones have to be the same.
func alike(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	return a == b || len(a) >= 5 && strings.HasPrefix(b, a)
}
