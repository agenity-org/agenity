package ledger

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"time"
)

// What the log has of poker (docs/adr/0035): who said how big a ticket is. Why they said it stands in the
// comment that the event names.

// Card is what one of them said.
type Card struct {
	Question string `json:"question"`        // what it looked at: count, compare or risk
	Model    string `json:"model,omitempty"` // as a person knows it
	Card     string `json:"card"`            // "?" when it cannot be said
	Round    int    `json:"round"`           // the second one only where they were far apart
}

var (
	pokerCards     = []string{"1", "2", "3", "5", "8", "13", "?"}
	pokerQuestions = []string{"count", "compare", "risk"}
)

func checkCards(d Data) error {
	if len(d.Cards) == 0 {
		return errors.New("nobody has voted, and the event says so")
	}
	for _, c := range d.Cards {
		if !slices.Contains(pokerCards, c.Card) || !slices.Contains(pokerQuestions, c.Question) || c.Round < 1 || c.Round > 2 {
			return fmt.Errorf("there is no card %q for the question %q in round %d", c.Card, c.Question, c.Round)
		}
	}
	return nil
}

// Votes is the last vote about each ticket.
func Votes(events []Event) map[int]Event {
	last := map[int]Event{}
	for i := range events {
		if e := &events[i]; e.Kind == TicketVoted {
			if was, is := last[e.Ticket]; !is || before(&was, e) < 0 {
				last[e.Ticket] = *e
			}
		}
	}
	return last
}

// Dealt are the tickets with the size that agents have said, as long as no person has ever said one.
func Dealt(events []Event) map[int]int {
	sizes := map[int]int{}
	for n, v := range Votes(events) {
		sizes[n] = v.Data.Points
	}
	for i := range events {
		if e := &events[i]; e.Kind == TicketSized && e.Data.How == Person {
			delete(sizes, e.Ticket)
		}
	}
	return sizes
}

// PersonSaid is the size that the person has given a ticket, 0 when another one was given since then. It
// goes by the order in which we came to know it: the server tells each size once more, by its own clock and
// without whose word it was.
func PersonSaid(events []Event, ticket int) (points int) {
	var all []*Event
	for i := range events {
		if e := &events[i]; e.Ticket == ticket && e.Kind == TicketSized {
			all = append(all, e)
		}
	}
	slices.SortStableFunc(all, func(a, b *Event) int { return a.Learned.Compare(b.Learned) })
	is := 0
	for _, e := range all {
		d := &e.Data
		if d.Points == 0 && d.Was != 0 && d.Was != is { // the label before it goes
			continue
		}
		switch {
		case d.How == Person:
			points = d.Points
		case d.Points != is:
			points = 0
		}
		is = d.Points
	}
	return points
}

// PokerUses is what poker has used since a time, and what all of the work has used, in tokens.
func PokerUses(events []Event, since time.Time) (poker, all int64) {
	for i := range events {
		if e := &events[i]; e.Kind == TokensUsed && !e.At.Before(since) {
			n := e.Data.In + e.Data.Out
			if all += n; e.Data.Activity == Poker {
				poker += n
			}
		}
	}
	return poker, all
}

// WasLike says what a proven ticket was like in the end: of the sizes that are proven here, the one whose
// tickets used about as many tokens to build. ok is false when that cannot be said yet: it needs three
// other proven tickets of two sizes, and the tokens of this one.
func WasLike(events []Event, tickets map[int]Ticket, number int) (points int, ok bool) {
	built := map[int]int64{}
	for i := range events {
		if e := &events[i]; e.Kind == TokensUsed && (e.Data.Activity == Build || e.Data.Activity == Rework) {
			built[e.Ticket] += e.Data.In + e.Data.Out
		}
	}
	mine := built[number]
	if t := tickets[number]; !t.Proven || mine == 0 {
		return 0, false
	}
	sizes, others := map[int][]int64{}, 0
	for n, t := range tickets {
		if n != number && t.Proven && t.Points > 0 && built[n] > 0 {
			sizes[t.Points] = append(sizes[t.Points], built[n])
			others++
		}
	}
	if others < 3 || len(sizes) < 2 {
		return 0, false
	}
	far := func(size int) float64 { // how many times more or less
		all := sizes[size]
		slices.Sort(all)
		usual := float64(all[len(all)/2])
		return max(usual/float64(mine), float64(mine)/usual)
	}
	return slices.MinFunc(slices.Collect(maps.Keys(sizes)), func(a, b int) int { return cmp.Or(cmp.Compare(far(a), far(b)), cmp.Compare(a, b)) }), true
}
