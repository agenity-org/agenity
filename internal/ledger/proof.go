package ledger

import (
	"cmp"
	"slices"
	"time"
)

// What proves a ticket, and who may not (docs/adr/0035).

// Rule is how a type of ticket is proven.
type Rule struct {
	Says  string        // what has to be true
	Shows bool          // something that others can look at: a picture, an address or what was printed
	Holds bool          // the name of the check that holds it from now on
	After time.Duration // so long it has to be in before
}

// RuleOf is that of a type. A ticket without a type is a story.
func RuleOf(kind string) Rule {
	switch kind {
	case "bug":
		return Rule{Says: "The case that failed works now where people use it, and a check holds it.", Shows: true, Holds: true}
	case "task":
		return Rule{Says: "What the ticket names is there and in use.", Shows: true}
	case "chore":
		return Rule{Says: "Everything still works one day after it is in.", After: 24 * time.Hour}
	case "spike":
		return Rule{Says: "The question is answered in writing, and somebody else has accepted the answer."}
	case "test":
		return Rule{Says: "It fails with a planted fault, and passes without it."}
	case "document":
		return Rule{Says: "Somebody who did not write it has done the thing with it."}
	case "review":
		return Rule{Says: "Each finding is a ticket, a repair or a stated reason."}
	case "pipeline":
		return Rule{Says: "The next real change has gone through it without a hand."}
	case "deployment":
		return Rule{Says: "Somebody has used what was installed, where it is installed.", Shows: true}
	case "incident":
		return Rule{Says: "It works again, and a check watches it.", Holds: true}
	case "debt":
		return Rule{Says: "The number that was named at the start has moved, and all checks are green."}
	}
	return Rule{Says: "Somebody has used it as the one it is made for, and it worked.", Shows: true}
}

// Types are all types of tickets, in the order in which a person reads them.
var Types = []string{"story", "bug", "task", "chore", "spike", "test", "document", "review", "pipeline", "deployment", "incident", "debt"}

// Builders are those who built a ticket, the first one first: who began it, handed it in, had it
// or used tokens to build it. Nobody of them proves it. A person who built it stands there too.
func Builders(events []Event, ticket int) (who []By) {
	all := once(events)
	slices.SortFunc(all, before)
	add := func(b By) {
		if b.Agent == "" && !b.Person {
			return
		}
		at := slices.IndexFunc(who, func(w By) bool {
			return w.Person == b.Person && (w.Agent == b.Agent && (w.ID == b.ID || w.ID == "" || b.ID == "") || w.ID != "" && w.ID == b.ID)
		})
		if at < 0 {
			who = append(who, b)
			return
		}
		who[at].ID, who[at].Model = cmp.Or(who[at].ID, b.ID), cmp.Or(who[at].Model, b.Model)
	}
	all = placed(all, ticket)
	for _, e := range all {
		switch e.Kind {
		case WorkStarted, WorkSubmitted:
			add(e.By)
		case WorkHandedOver:
			add(e.By)
			add(By{Agent: e.Data.To, ID: e.Data.ToID, Model: e.Data.ToModel})
		case TokensUsed:
			if e.Data.Activity == Build || e.Data.Activity == Rework {
				add(e.By)
			}
		}
	}
	return who
}

// toPlace is how long a ticket can be in work until it is with the one who builds it.
const toPlace = 2 * time.Minute

// placed are the events of a ticket, by their time, without the beginnings that were none: a lead puts
// a ticket into work, and gives it to somebody a moment later. That is no building.
func placed(all []*Event, ticket int) []*Event {
	all = slices.DeleteFunc(all, func(e *Event) bool { return e.Ticket != ticket })
	return slices.DeleteFunc(slices.Clone(all), func(e *Event) bool {
		if e.Kind != WorkStarted || e.By.Agent == "" {
			return false
		}
		for _, next := range all[slices.Index(all, e)+1:] {
			switch {
			case next.At.Sub(e.At) > toPlace:
				return false
			case next.Kind == WorkSubmitted: // in the same second as the server counts them, it can stand first
				return next.By.Agent != "" && next.By.Agent != e.By.Agent
			case next.Kind == WorkHandedOver && next.By.Agent == "": // nobody had it
				return next.Data.To != e.By.Agent
			case next.Kind == WorkStarted && next.By.Agent != "":
				return next.By.Agent != e.By.Agent
			}
		}
		return false
	})
}

// Built says whether one of them is this agent, whatever its name is now.
func Built(who []By, agent By) bool {
	return slices.ContainsFunc(who, func(w By) bool {
		return w.Agent != "" && w.Agent == agent.Agent || w.ID != "" && w.ID == agent.ID
	})
}

// Mark is when a ticket has reached a part of its way, and by whom.
type Mark struct {
	Step string    `json:"step"`
	At   time.Time `json:"at"`
	By   By        `json:"by"`
	How  string    `json:"how,omitempty"`
}

// The steps of a way that are no place of their own.
const (
	Checked   = "checked"       // its checks are green
	Failing   = "checks_failed" // How: the one that failed
	Read      = "read"          // somebody else has read the change
	Merged    = "merged"
	RolledOut = "rolled_out"
	Returned  = "returned" // it did not hold, and went back into work
)

// Marks are what happened to a ticket, the oldest first: each step at the time of it, and each time
// again when it came back. What nobody has seen happen is not there.
func Marks(events []Event, ticket int) (way []Mark) {
	all := slices.DeleteFunc(once(events), func(e *Event) bool {
		return e.Ticket != ticket && e.Kind != ProofsBegan && !(e.Kind == DeployDone && slices.Contains(e.Data.Tickets, ticket))
	})
	slices.SortFunc(all, before)
	t := Ticket{Number: ticket, proofs: proofsBegan(all)}
	stood := ""
	add := func(step string, e *Event, how string) {
		if n := len(way); n > 0 && way[n-1].Step == step {
			return
		}
		way = append(way, Mark{step, e.At, e.By, how})
	}
	for _, e := range all {
		was := t
		t.apply(e)
		if t.Come && !was.Come {
			add(Wishes, e, t.Cause)
		}
		now := t.Place()
		switch {
		case e.Kind == DeployDone:
			add(RolledOut, e, "")
			continue
		case e.Kind == ReviewPassed:
			add(Read, e, "")
			continue
		case e.Kind == RoundGreen:
			add(Checked, e, "")
			continue
		case e.Kind == RoundRed:
			add(Failing, e, e.Data.How)
			continue
		case t.Back > was.Back:
			add(Returned, e, string(e.Kind))
			stood = now
			continue
		case e.Kind == WorkBuilt && t.merged:
			if n := len(way); n > 0 && way[n-1].Step == Unproven && way[n-1].At.Equal(e.At) { // the merge has closed it
				way = slices.Insert(way, n-1, Mark{Merged, e.At, e.By, ""})
				break
			}
			add(Merged, e, "")
		}
		if now != stood && t.Come {
			if stood = now; now != Wishes && now != "" {
				add(now, e, e.Data.How)
			}
		}
	}
	return way
}

// Steps are the parts of the way of a ticket in this project, in their order. Between the work and its
// proof stands what the log has of any of its tickets: where nobody runs checks, nobody waits for them.
func Steps(events []Event) []string {
	between, has := []string{Checked, Read, Merged, RolledOut}, map[string]bool{}
	for _, e := range events {
		switch e.Kind {
		case RoundGreen, RoundRed:
			has[Checked] = true
		case ReviewPassed, ReviewReturned:
			has[Read] = true
		case WorkSubmitted, WorkBuilt:
			has[Merged] = has[Merged] || e.Data.Pull > 0
		case DeployDone:
			has[RolledOut] = true
		}
	}
	return slices.Concat([]string{Wishes, Ready, InWork}, slices.DeleteFunc(between, func(s string) bool { return !has[s] }), []string{Proven})
}

// Sum is a column of the board: how many tickets stand there, and how many points they have. What
// nobody has sized has none that a person reads there. The charts count it, and say that it is a guess.
type Sum struct {
	ID      string `json:"id"`
	Tickets int    `json:"tickets"`
	Points  int    `json:"points"`
	Unsized int    `json:"unsized,omitempty"` // of the tickets
	Guessed int    `json:"-"`                 // the points that those have in the charts
}

// Columns are those of the board, from the left. What is handed in is still in work there.
var Columns = []string{Wishes, Ready, InWork, Unproven, Proven, Parked}

// Column is the one in which a ticket lies, "" when it is on no board.
func (t *Ticket) Column() string {
	if place := t.Place(); place != InReview {
		return place
	}
	return InWork
}

// Size is how many points a ticket counts, and whether nobody has said so.
func (t Ticket) Size() (points int, guessed bool) { return cmp.Or(t.Points, t.Guess, 2), t.Points == 0 }

// Sums adds up the columns.
func Sums(tickets []Ticket) []Sum {
	sums := make([]Sum, len(Columns))
	for i, id := range Columns {
		sums[i].ID = id
	}
	for _, t := range tickets {
		if at := slices.Index(Columns, t.Column()); at >= 0 {
			sums[at].Tickets++
			if t.Own { // it lies there, and counts apart
				continue
			}
			if size, guessed := t.Size(); guessed {
				sums[at].Unsized++
				sums[at].Guessed += size
			} else {
				sums[at].Points += size
			}
		}
	}
	return sums
}
