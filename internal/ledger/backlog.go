package ledger

import (
	"cmp"
	"slices"
	"time"
)

// The backlog is every ticket of a project in the order in which it comes, and an epic is a part of it (docs/adr/0067).
// Which ticket is in which epic says the Git server. How many there are, how big they are and how far they have come is
// counted here, and in no other place: a page looks it up.

// When a ticket comes. What is set aside is Parked, and it is in none of the others.
const (
	ComesNow   = "now"     // the sprint that runs has it, or somebody has begun with it
	ComesNext  = "next"    // the next sprint would take it, as far as the last ones let us expect; without sprints: it is ready
	ComesLater = "later"   // it has points
	NoSize     = "unsized" // nobody has said how big it is
	IsProven   = "done"
)

// Comes are these in their order.
var Comes = []string{ComesNow, ComesNext, ComesLater, NoSize, IsProven, Parked}

// Turn is when a ticket comes, and which one it is of all that are open. What is proven or set aside has no Rank.
type Turn struct {
	When string
	Rank int
}

// Turns are those of the tickets of a project, by their numbers. runs is the sprint that runs now, see Runs. begins is when
// the next one does, zero where none will. share is as for Due.
func Turns(events []Event, is State, now time.Time, runs *Sprint, share int, tickets []Ticket) (turns map[int]Turn, begins time.Time) {
	flow, all := noted(events)
	waits := map[int]bool{} // for another project
	for _, t := range tickets {
		waits[t.Number] = t.Waits > 0
	}
	var next []int
	if runs != nil {
		if !flow.Off {
			begins = runs.Until
			lasts := flow.ends(begins.In(flow.Clock(now.Location()))).Sub(begins)
			next, _ = promise(is.Course, now, all[:len(all)-1], lasts, share, func(w *Way, place string) bool { return place == Ready && !runs.Has(w.Number) && !waits[w.Number] })
		}
	}
	turns = make(map[int]Turn, len(tickets))
	type one struct{ number, order, within int }
	open := make([]one, 0, len(tickets))
	for i := range tickets {
		t := &tickets[i]
		place, when, within := t.Place(), ComesLater, 0
		switch {
		case place == "":
			continue
		case place == Proven, place == Parked:
			turns[t.Number] = Turn{When: map[string]string{Proven: IsProven, Parked: Parked}[place]}
			continue
		case begunIn(place), runs.Has(t.Number):
			when, within = ComesNow, slices.Index([]string{InWork, InReview, Unproven, Ready}, place)
			if runs != nil && runs.Goal == t.Number {
				within = -1
			}
		case t.Points == 0:
			when = NoSize
		case runs == nil && place == Ready && t.Waits <= 0, slices.Contains(next, t.Number):
			when = ComesNext
		case place != Ready || t.Waits > 0: // something is missing before somebody can begin
			within = 1
		}
		turns[t.Number] = Turn{When: when}
		open = append(open, one{t.Number, slices.Index(Comes, when), within})
	}
	slices.SortFunc(open, func(a, b one) int {
		return cmp.Or(a.order-b.order, a.within-b.within, a.number-b.number)
	})
	for i, o := range open {
		turns[o.number] = Turn{When: turns[o.number].When, Rank: i + 1}
	}
	return turns, begins
}

// Piece is so many tickets of a backlog, and their points as the charts count them: with what is only guessed.
type Piece struct {
	ID      string `json:"id"` // one of Comes
	Tickets int    `json:"tickets"`
	Points  int    `json:"points"`
}

// Share is how many of all are open.
type Share struct {
	Open int `json:"open"`
	All  int `json:"all"`
}

// Whole is the backlog of a project, or of one of its epics. What is set aside is in Parts and in no sum, and what Agenity
// itself has put there is in none of it, as in the charts.
type Whole struct {
	Tickets int              `json:"tickets"`
	Points  int              `json:"points"`
	Parts   []Piece          `json:"parts"` // each of Comes
	Kinds   map[string]Share `json:"kinds"` // by the Signs that there are
}

func whole() *Whole {
	w := &Whole{Parts: make([]Piece, len(Comes)), Kinds: map[string]Share{}}
	for i, id := range Comes {
		w.Parts[i].ID = id
	}
	return w
}

func (w *Whole) takes(t Ticket, when string) {
	if t.Own { // it lies there, and counts apart, as in the charts
		return
	}
	size, _ := t.Size()
	if t.Mends > 0 { // it has to be done, and brings nothing new
		size = 0
	}
	part := &w.Parts[slices.Index(Comes, when)]
	part.Tickets, part.Points = part.Tickets+1, part.Points+size
	if when == Parked {
		return
	}
	w.Tickets, w.Points = w.Tickets+1, w.Points+size
	kind := w.Kinds[SignOf(t.Type)]
	if kind.All++; when != IsProven {
		kind.Open++
	}
	w.Kinds[SignOf(t.Type)] = kind
}

// Done says whether each of its tickets is proven. One that is set aside is not.
func (w Whole) Done() bool {
	return w.Tickets > 0 && w.part(IsProven).Tickets == w.Tickets && w.part(Parked).Tickets == 0
}

func (w Whole) part(id string) (none Piece) {
	if i := slices.IndexFunc(w.Parts, func(p Piece) bool { return p.ID == id }); i >= 0 {
		return w.Parts[i]
	}
	return none
}

// Backlog counts all of these tickets, and those of each epic by its number: under 0 those that are in none. epic says in which one a ticket is.
func Backlog(tickets []Ticket, turns map[int]Turn, epic func(ticket int) int) (all Whole, epics map[int]Whole) {
	sum, by := whole(), map[int]*Whole{}
	for _, t := range tickets {
		turn, there := turns[t.Number]
		if !there {
			continue
		}
		sum.takes(t, turn.When)
		e := epic(t.Number)
		if by[e] == nil {
			by[e] = whole()
		}
		by[e].takes(t, turn.When)
	}
	epics = make(map[int]Whole, len(by))
	for e, w := range by {
		epics[e] = *w
	}
	return *sum, epics
}

// NoTickets is an epic that has none yet.
func NoTickets() Whole { return *whole() }
