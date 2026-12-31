// Package poker is how a ticket gets its size (docs/adr/0035): two say it and do not see each other,
// and a third one joins them only when they are far apart. It has the rules and the words, and no
// network, no clock and no model. Who the seats are and when a hand is dealt stands in internal/board.
package poker

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
)

// The cards. Unknown is "?": it cannot be said. It is the highest one.
const (
	Cut     = 13 // so big that it is several tickets
	Unknown = 0
)

var deck = []int{1, 2, 3, 5, 8, Cut, Unknown}

// Cards are all of them as they are written.
var Cards = func() (all []string) {
	for _, c := range deck {
		all = append(all, Name(c))
	}
	return all
}()

// Name is a card as it is written.
func Name(card int) string {
	if card == Unknown {
		return "?"
	}
	return fmt.Sprint(card)
}

// CardOf reads a card.
func CardOf(name string) (card int, is bool) {
	i := slices.Index(Cards, strings.TrimSpace(name))
	if i < 0 {
		return 0, false
	}
	return deck[i], true
}

// Middle is the one in the middle, and of two there the higher one.
func Middle(cards []int) int {
	at := make([]int, 0, len(cards))
	for _, c := range cards {
		at = append(at, slices.Index(deck, c))
	}
	slices.Sort(at)
	return deck[at[len(at)/2]]
}

// Near says whether all are at most one step apart.
func Near(cards []int) bool {
	least, most := len(deck), 0
	for _, c := range cards {
		at := slices.Index(deck, c)
		least, most = min(least, at), max(most, at)
	}
	return most-least <= 1
}

// Question is what a seat looks at.
type Question string

const (
	Count   Question = "count"   // how much changes
	Compare Question = "compare" // which one is just smaller, which one just bigger
	Risk    Question = "risk"    // what can go wrong. It is asked only in a talk
)

// Ticket is one that is to get a size. Of a size that stands there already a seat hears nothing, see Blind.
type Ticket struct {
	Number      int
	Title, Type string
	Text        string
	Proven      string // when it is proven
	Files       []File // where the code is that has its words
	NotLooked   string // why nobody looked into the code
}

// File is one that has words of the ticket.
type File struct {
	Path  string
	Lines int // it has so many
}

// Settled is a ticket whose size is known: the measure for the others.
type Settled struct {
	Number         int
	Title, Type    string
	Points         int
	Files          string // that it changed, "" when nobody knows it
	Added, Removed int
}

// Vote is the card of one seat for one ticket.
type Vote struct {
	Ticket  int
	Card    int
	Because string
	Missing string // what somebody has to say before it can be sized
}

// Cast is a card that lies on the table.
type Cast struct {
	Vote
	Seat     string
	Question Question
	Round    int
}

// Outcome is what came out for a ticket.
type Outcome struct {
	Ticket Ticket
	Cast   []Cast // the first round before the second one, in the order of the seats
	Size   int    // 0: it goes back
	Voices int    // that counted in the end
	Asked  int    // so many were asked
}

// Missing is what those say who could not size it, each sentence once.
func (o Outcome) Missing() (all []string) {
	last := 0
	for _, c := range o.Cast {
		last = max(last, c.Round)
	}
	for _, c := range o.Cast {
		if m := c.Missing; c.Round == last && m != "" && !slices.Contains(all, m) {
			all = append(all, m)
		}
	}
	return all
}

// Hand is one hand: some tickets, and who says how big they are. Nobody but the daemon sees it.
type Hand struct {
	mu      sync.Mutex
	tickets []Ticket
	measure []Settled
	seats   []seat
	cast    []Cast
	round   int
	first   int   // so many sat there in the first round
	asked   []int // the tickets of this round
	over    bool
	changed chan struct{} // closed when somebody has voted
}

type seat struct {
	name     string
	question Question
}

// Deal begins a hand.
func Deal(tickets []Ticket, measure []Settled) *Hand {
	h := &Hand{measure: measure, round: 1, changed: make(chan struct{})}
	for _, t := range tickets {
		t = Blind(t)
		h.tickets, h.asked = append(h.tickets, t), append(h.asked, t.Number)
	}
	return h
}

// Sit gives somebody a seat.
func (h *Hand) Sit(name string, q Question) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.seats = append(h.seats, seat{name, q})
}

var errOver = errors.New("this is over, and nobody waits for your cards any more")

// Packet is what a seat gets to read. It says nothing about what others said, but in the second round:
// there it has the two reasons that are furthest apart. Who has read the tickets does not get them again.
func (h *Hand) Packet(name string) (string, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.waitsForLocked(name); err != nil {
		return "", err
	}
	return h.textLocked(name), nil
}

func (h *Hand) waitsForLocked(name string) error {
	switch {
	case h.over || !slices.ContainsFunc(h.seats, func(s seat) bool { return s.name == name }):
		return errOver
	case slices.ContainsFunc(h.cast, func(c Cast) bool { return c.Seat == name && c.Round == h.round }):
		return errors.New("your cards are taken")
	}
	return nil
}

const mostWords = 300 // characters

// Vote takes the cards of a seat: one for each ticket of this round, all at once.
func (h *Hand) Vote(name string, votes []Vote) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := h.waitsForLocked(name); err != nil {
		return err
	}
	var cast []Cast
	question := h.seats[slices.IndexFunc(h.seats, func(s seat) bool { return s.name == name })].question
	for _, v := range votes {
		v.Because, v.Missing = strings.Join(strings.Fields(v.Because), " "), strings.Join(strings.Fields(v.Missing), " ")
		switch {
		case !slices.Contains(h.asked, v.Ticket):
			return fmt.Errorf("nobody asked about a ticket %d. These are asked: %s", v.Ticket, numbers(h.asked))
		case slices.ContainsFunc(cast, func(c Cast) bool { return c.Ticket == v.Ticket }):
			return fmt.Errorf("ticket %d has two cards. Give each one", v.Ticket)
		case !slices.Contains(deck, v.Card):
			return fmt.Errorf("there is no card %d. The cards are %s", v.Card, strings.Join(Cards, " "))
		case v.Because == "":
			return fmt.Errorf("say in one sentence why, for ticket %d too (\"because\")", v.Ticket)
		}
		v.Because, v.Missing = short(v.Because, mostWords), short(v.Missing, mostWords)
		if (v.Card == Unknown || v.Card == Cut) && v.Missing == "" { // to ask once more costs more than it says
			v.Missing = v.Because
		}
		cast = append(cast, Cast{v, name, question, h.round})
	}
	if len(cast) < len(h.asked) {
		var left []int
		for _, n := range h.asked {
			if !slices.ContainsFunc(cast, func(c Cast) bool { return c.Ticket == n }) {
				left = append(left, n)
			}
		}
		return fmt.Errorf("a card is missing for %s", numbers(left))
	}
	h.cast = append(h.cast, cast...)
	close(h.changed)
	h.changed = make(chan struct{})
	return nil
}

// In says whether all have voted in this round. More is closed when that can have changed.
func (h *Hand) In() (all bool, more <-chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	voted := map[string]bool{}
	for _, c := range h.cast {
		if c.Round == h.round {
			voted[c.Seat] = true
		}
	}
	return len(voted) == len(h.seats), h.changed
}

// Missing are the seats that have not voted in this round.
func (h *Hand) Missing() (names []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, s := range h.seats {
		if !slices.ContainsFunc(h.cast, func(c Cast) bool { return c.Seat == s.name && c.Round == h.round }) {
			names = append(names, s.name)
		}
	}
	return names
}

func (h *Hand) onLocked(ticket, round int) (cards []int) {
	for _, c := range h.cast {
		if c.Ticket == ticket && c.Round == round {
			cards = append(cards, c.Card)
		}
	}
	return cards
}

// Talk begins the second round for the tickets where the cards are far apart, and says whether there
// are any. From then on all have to vote again.
func (h *Hand) Talk() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.over || h.round > 1 {
		return false
	}
	apart := []int{}
	for _, n := range h.asked {
		if cards := h.onLocked(n, h.round); len(cards) > 1 && !Near(cards) {
			apart = append(apart, n)
		}
	}
	if len(apart) == 0 {
		return false
	}
	h.asked, h.round, h.first = apart, 2, len(h.seats)
	return true
}

// Reveal ends the hand. A ticket for which nobody has a card is not among what came out.
func (h *Hand) Reveal() (all []Outcome) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.over = true
	if h.round == 1 {
		h.first = len(h.seats)
	}
	for _, t := range h.tickets {
		o := Outcome{Ticket: t}
		for _, c := range h.cast {
			if c.Ticket == t.Number {
				o.Cast = append(o.Cast, c)
			}
		}
		slices.SortStableFunc(o.Cast, func(a, b Cast) int { return cmp.Or(a.Round-b.Round, h.placeLocked(a.Seat)-h.placeLocked(b.Seat)) })
		cards := h.onLocked(t.Number, 2)
		o.Asked = len(h.seats)
		if len(cards) == 0 { // there was no talk, or nobody came to it
			cards, o.Asked = h.onLocked(t.Number, 1), h.first
		}
		if len(cards) == 0 {
			continue
		}
		o.Voices = len(cards)
		if o.Size = Middle(cards); o.Size == Cut {
			o.Size = 0
		}
		all = append(all, o)
	}
	return all
}

func (h *Hand) placeLocked(name string) int {
	return slices.IndexFunc(h.seats, func(s seat) bool { return s.name == name })
}

func numbers(all []int) string {
	var words []string
	for _, n := range all {
		words = append(words, fmt.Sprint(n))
	}
	return strings.Join(words, ", ")
}
