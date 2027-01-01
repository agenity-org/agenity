package ledger

import (
	"cmp"
	"slices"
)

// NeedOfUsual is how many proven tickets of one size say what is usual. With fewer nothing is said.
const NeedOfUsual = 5

// Who hears of a costly ticket (docs/adr/0070).
const (
	ToLead   = "lead"
	ToPerson = "person"
)

// Dear is who hears of a ticket that has used so many times what is usual.
type Dear struct {
	To    string
	Times int
}

// Costly is a ticket that has used far more than one of its size usually does in its project. Tokens are In and Out, of all
// activities.
type Costly struct {
	Number, Points int
	Who            string // the agent that has it, or had it last
	Used, Usual    int64
	Repairing      int64  // of Used: at what was handed in or closed before
	Again          int64  // of Used: what a program read again out of its cache
	Steps          []Dear // that nobody has noted yet
}

// Hears says whether they hear of it now.
func (c Costly) Hears(who string) bool {
	return slices.ContainsFunc(c.Steps, func(d Dear) bool { return d.To == who })
}

// whoHeard is who has heard what the log notes. An event from before who hears it could be changed has only how often.
func whoHeard(d *Data) string {
	return cmp.Or(d.To, map[int]string{3: ToLead, 5: ToPerson}[d.Times])
}

// CostlyOnes are those of these tickets that have come to such a step, and it is not noted. One that nobody has sized, that nobody
// asked for, or that is proven, put aside or gone is none of them. tickets are those of events, see Tickets. Whoever has heard of
// a ticket does not hear of it again, also when the number of times is another one now.
func CostlyOnes(events []Event, tickets map[int]Ticket, steps []Dear, of ...int) (all []Costly) {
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
		for _, step := range steps {
			if is.Usual > 0 && is.Used >= int64(step.Times)*is.Usual {
				is.Steps = append(is.Steps, step)
			}
		}
		if len(is.Steps) == 0 {
			continue
		}
		for i := range events {
			switch e := &events[i]; {
			case e.Kind == TicketCostly && e.Data.Nr == int64(n):
				is.Steps = slices.DeleteFunc(is.Steps, func(step Dear) bool { return step.To == whoHeard(&e.Data) })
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
