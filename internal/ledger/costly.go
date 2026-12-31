package ledger

import (
	"slices"
)

// So many times what is usual a ticket uses before somebody hears it (docs/adr/0070), and so many proven tickets of one size
// say what is usual. With fewer nothing is said.
const (
	TimesLead   = 3
	TimesPerson = 5
	NeedOfUsual = 5
)

// Costly is a ticket that has used far more than one of its size usually does in its project. Tokens are In and Out, of all
// activities.
type Costly struct {
	Number, Points int
	Who            string // the agent that has it, or had it last
	Used, Usual    int64
	Repairing      int64 // of Used: at what was handed in or closed before
	Again          int64 // of Used: what a program read again out of its cache
	Steps          []int // that nobody has noted yet: TimesLead, TimesPerson
}

// CostlyOnes are those of these tickets that have come to such a step, and it is not noted. One that nobody has sized, that nobody
// asked for, or that is proven, put aside or gone is none of them. tickets are those of events, see Tickets.
func CostlyOnes(events []Event, tickets map[int]Ticket, of ...int) (all []Costly) {
	usual := map[int]int64{}
	for _, n := range of {
		t := tickets[n]
		if place := t.Place(); t.Points < 1 || t.Own || t.Tokens == nil || place == "" || place == Parked || place == Proven {
			continue
		}
		if _, known := usual[t.Points]; !known {
			usual[t.Points] = usualOf(tickets, t.Points)
		}
		is := Costly{Number: n, Points: t.Points, Who: t.Who, Used: t.Tokens.In + t.Tokens.Out, Usual: usual[t.Points], Again: t.Tokens.Cached}
		for _, step := range []int{TimesLead, TimesPerson} {
			if is.Usual > 0 && is.Used >= int64(step)*is.Usual {
				is.Steps = append(is.Steps, step)
			}
		}
		if len(is.Steps) == 0 {
			continue
		}
		for i := range events {
			switch e := &events[i]; {
			case e.Kind == TicketCostly && e.Data.Nr == int64(n):
				is.Steps = slices.DeleteFunc(is.Steps, func(step int) bool { return step == e.Data.Times })
			case e.Kind == TokensUsed && e.Ticket == n && e.Data.Activity == Rework:
				is.Repairing += spent(&e.Data)
			}
		}
		if len(is.Steps) > 0 {
			all = append(all, is)
		}
	}
	return all
}

// usualOf is what the middle one of the proven tickets of a size has used, 0 while there are too few of them.
func usualOf(tickets map[int]Ticket, points int) int64 {
	var used []int64
	for _, t := range tickets {
		if t.Points == points && t.Place() == Proven && !t.Own && t.Tokens != nil && t.Tokens.In+t.Tokens.Out > 0 {
			used = append(used, t.Tokens.In+t.Tokens.Out)
		}
	}
	if len(used) < NeedOfUsual {
		return 0
	}
	slices.Sort(used)
	return used[(len(used)+1)/2-1]
}
