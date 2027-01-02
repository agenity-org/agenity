package board

import (
	"cmp"
	"context"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Card is a ticket on the board. Where it lies and what it counts says the log.
type Card struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	URL       string    `json:"url,omitempty"`
	Column    string    `json:"column"` // see ledger.Columns
	Type      string    `json:"type,omitempty"`
	Kind      string    `json:"kind"`           // one of ledger.Signs
	Epic      int       `json:"epic,omitempty"` // its number
	When      string    `json:"when"`           // it comes, one of ledger.Comes
	Rank      int       `json:"rank,omitempty"` // which one it is of all that are open
	Points    int       `json:"points"`
	Guessed   bool      `json:"guessed,omitempty"`   // nobody has said how big it is
	Dealt     bool      `json:"dealt,omitempty"`     // agents have said how big it is, no person ever has, and nobody has begun it
	Named     bool      `json:"named,omitempty"`     // its text says when it is proven
	Own       bool      `json:"own,omitempty"`       // Agenity itself has put it there, and its points are not those of the project
	Handed    bool      `json:"handed,omitempty"`    // whoever built it says that it is done
	Asked     string    `json:"asked,omitempty"`     // who is to look whether it works, see ledger.Ticket
	WaitsFor  string    `json:"waits_for,omitempty"` // of several people whom it waits for, when that is not who reads this. The log knows no names
	Back      int       `json:"back,omitempty"`      // how often it came back
	Closed    bool      `json:"closed,omitempty"`
	Free      bool      `json:"free,omitempty"`
	Labels    []Label   `json:"labels,omitempty"` // without those that stand in the fields above
	Assignees []string  `json:"assignees,omitempty"`
	Comments  int       `json:"comments,omitempty"`
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`
	Agent     string    `json:"agent,omitempty"`  // who has it
	Sprint    bool      `json:"sprint,omitempty"` // that runs now: it has promised the ticket, or somebody has begun with it in between
	Passed    []string  `json:"passed,omitempty"` // the steps that it has behind it, while it is on its way: see ledger.Passed

	Elsewhere []Elsewhere       `json:"elsewhere,omitempty"` // the projects for which it waits
	Held      *Held             `json:"held,omitempty"`
	Now       map[string]string `json:"now,omitempty"` // what goes on for it at this moment: the step of its way, and how it is
}

// Held is why nothing is checked for a ticket now (docs/adr/0070): so many red rounds in a row, until somebody says how it goes on. Before its
// code there is its test (docs/adr/0072). Before anybody begins with it, it can wait for the place that it is about (docs/adr/0081).
type Held struct {
	Reds   int    `json:"reds"`
	By     string `json:"by,omitempty"`      // the agent that says it, "" for the person
	Test   string `json:"test,omitempty"`    // the agent that writes its test now
	NoTest bool   `json:"no_test,omitempty"` // it is built without one
	Place  string `json:"place,omitempty"`   // nothing new begins at this file or folder
	Anew   int    `json:"anew,omitempty"`    // before this ticket is proven, which builds it anew
}

// Table is the board of a project.
type Table struct {
	Repo    string       `json:"repo"`
	Server  string       `json:"server"`
	AsOf    time.Time    `json:"as_of,omitzero"`  // when its Git server showed the tickets last
	Said    string       `json:"error,omitempty"` // why it did not since then
	Columns []ledger.Sum `json:"columns"`
	Cards   []Card       `json:"cards"`    // the newest first
	Left    int          `json:"left_out"` // so many proven ones are not among them

	Epics   []EpicSum    `json:"epics"`
	NoEpic  ledger.Whole `json:"no_epic"` // of the tickets that are in none
	Backlog ledger.Whole `json:"backlog"` // of all tickets, also of those that are left out

	Sprint   *ledger.Sprint `json:"sprint,omitempty"`         // that runs now
	InSprint []ledger.Sum   `json:"sprint_columns,omitempty"` // the columns of the tickets that it has
	Next     time.Time      `json:"next,omitzero"`            // when the one after it begins
	Steps    []string       `json:"steps"`                    // that a ticket of this project can go through, in their order
}

var noLog = Refusal{Status: http.StatusConflict, Words: "This Agenity keeps no log, so it has no board."}

// MostProven is how many proven cards a page gets, unless it asks for all of them.
const MostProven = 100

// Table is the board as it is known at this moment, see Known. Its sums are those of the charts.
func (s *Scribe) Table(ctx context.Context, repo string, all bool) (Table, error) {
	if s == nil {
		return Table{}, noLog
	}
	b, err := Open(s.stateDir, repo)
	if err != nil {
		return Table{}, err
	}
	is, err := s.Known(ctx, repo, true, time.Now())
	switch {
	case err != nil:
		return Table{}, err
	case is.AsOf.IsZero() && is.Said != "":
		return Table{}, Refusal{Status: http.StatusUnprocessableEntity, Words: is.Said}
	}
	t := Table{Repo: runtime.RepoAddress(repo), Server: b.Server, AsOf: is.AsOf, Said: is.Said, Cards: []Card{}}
	known, holders := s.standing(repo), s.holders(runtime.RepoAddress(repo))
	tickets := make([]ledger.Ticket, 0, len(is.Issues))
	for _, i := range is.Issues {
		if ticket := known.now(i); ticket.Column() != "" {
			tickets = append(tickets, ticket)
			t.Cards = append(t.Cards, i.card(ticket, holders[i.Number].Agent))
		}
	}
	t.Columns = ledger.Sums(tickets)
	if err := s.inOrder(ctx, repo, &t, tickets); err != nil {
		return t, err
	}
	if !all {
		t.Cards, t.Left = fewer(t.Cards)
	}
	return t, nil
}

// inOrder says when each ticket comes and what they come to, all together and for each epic.
func (s *Scribe) inOrder(ctx context.Context, repo string, t *Table, tickets []ledger.Ticket) error {
	now := time.Now()
	events, is, err := s.history(ctx, repo, now)
	if err != nil {
		return err
	}
	t.Sprint = ledger.Runs(events, is, now)
	turns, next := ledger.Turns(events, is, now, t.Sprint, s.Limits.Of(repo, limits.SprintPromise), tickets)
	t.Next, t.Steps = next, ledger.Steps(events)
	passed, dealt := ledger.Passed(events, tickets, now), ledger.Dealt(events)
	epics, first := make(map[int]int, len(t.Cards)), map[int]int{}
	for i := range t.Cards {
		c := &t.Cards[i]
		turn := turns[c.Number]
		c.When, c.Rank, epics[c.Number], c.Passed = turn.When, turn.Rank, c.Epic, passed[c.Number]
		c.Dealt = !c.Guessed && dealt[c.Number] == c.Points && (c.Column == ledger.Wishes || c.Column == ledger.Ready)
		c.Sprint = t.Sprint.Has(c.Number)
		if c.Rank > 0 && (first[c.Epic] == 0 || c.Rank < first[c.Epic]) {
			first[c.Epic] = c.Rank
		}
	}
	if t.Sprint != nil {
		t.InSprint = ledger.Sums(slices.DeleteFunc(slices.Clone(tickets), func(is ledger.Ticket) bool { return !t.Sprint.Has(is.Number) }))
	}
	k := s.of(runtime.RepoAddress(repo))
	k.book.Lock()
	known := k.itsEpics()
	k.book.Unlock()
	whole, sums := ledger.Backlog(tickets, turns, func(n int) int { return epics[n] })
	t.Backlog, t.Epics, t.NoEpic = whole, summed(known, sums, first), ledger.NoTickets()
	if alone, there := sums[0]; there {
		t.NoEpic = alone
	}
	return nil
}

// fewer leaves out the proven cards that nobody has touched for the longest time.
func fewer(cards []Card) (some []Card, left int) {
	var proven []Card
	for _, c := range cards {
		if c.Column == ledger.Proven {
			proven = append(proven, c)
		}
	}
	if left = len(proven) - MostProven; left <= 0 {
		return cards, 0
	}
	slices.SortStableFunc(proven, func(a, b Card) int { return b.Updated.Compare(a.Updated) })
	old := map[int]bool{}
	for _, c := range proven[MostProven:] {
		old[c.Number] = true
	}
	return slices.DeleteFunc(cards, func(c Card) bool { return old[c.Number] }), left
}

func (i Issue) card(is ledger.Ticket, agent string) Card {
	size, guessed := is.Size()
	c := Card{Number: i.Number, Title: i.Title, URL: i.URL, Column: is.Column(), Type: is.Type, Kind: ledger.SignOf(is.Type), Epic: i.epic(), Points: size, Guessed: guessed, Named: is.Named, Own: is.Own,
		Handed: is.Handed, Asked: is.Looks(), Back: is.Back, Closed: i.Closed, Free: has(i.Labels, free),
		Assignees: i.Assignees, Comments: i.Comments, Created: i.Created, Updated: i.Updated, Agent: agent}
	for _, l := range i.Labels {
		if columnOf([]Label{l}) == Columns[0].ID && typeOf(l.Name) == "" && !saysPoints.MatchString(l.Name) && !strings.EqualFold(l.Name, Free) {
			c.Labels = append(c.Labels, l)
		}
	}
	return c
}

// standing is what the log says of all tickets.
type standing struct {
	events  []ledger.Event
	tickets map[int]ledger.Ticket
	last    map[int]time.Time // when the server did something to a ticket itself
}

// standing goes on when there is more in the log than the last time.
func (s *Scribe) standing(repo string) *standing {
	k, now := s.of(runtime.RepoAddress(repo)), time.Now()
	k.book.Lock()
	defer k.book.Unlock()
	if k.stood != nil && len(k.stood.events) == len(k.events) {
		return k.stood
	}
	is, had := &standing{events: k.events, tickets: k.fold(now).Tickets, last: map[int]time.Time{}}, 0
	if k.stood != nil {
		is.last, had = maps.Clone(k.stood.last), len(k.stood.events)
	}
	for _, e := range is.events[had:] {
		if e.From != ledger.Own && e.Data.Pull == 0 {
			is.last[e.Ticket] = later(is.last[e.Ticket], e.At)
		}
	}
	k.stood = is
	return is
}

// now is a ticket as the log has it, and with what the server says since then: that comes into the
// log a moment later, see settles.
func (s *standing) now(i Issue) ledger.Ticket {
	is := s.tickets[i.Number]
	if !is.Come {
		is = is.After(ledger.Event{Ticket: i.Number, At: i.Created, Kind: ledger.TicketCreated, By: ledger.By{Person: true}})
		is.Number = i.Number
	} else if s.last[i.Number].After(i.Updated) {
		return is // the list is older than the log
	}
	return is.After(i.differs(is)...)
}

// Look takes one ticket from the server at once, after somebody has changed it here.
func (s *Scribe) Look(ctx context.Context, repo string, number int) {
	if s == nil {
		return
	}
	if b, err := Open(s.stateDir, repo); err == nil {
		_, _ = s.look(ctx, repo, b, number) // else the next reading has it
	}
}

func (s *Scribe) look(ctx context.Context, repo string, b *Board, number int) (Issue, error) {
	issue, err := b.read(ctx, number)
	if err != nil {
		return issue, err
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	k.book.Lock()
	known := !k.asOf.IsZero()
	if known {
		shown := issue
		shown.Text = ""
		k.tickets[number], k.looked[number] = shown, time.Now()
	}
	k.book.Unlock()
	if known {
		s.tells(project)
	}
	return issue, nil
}

// Standing is a ticket as it is now, and all events of its project.
func (s *Scribe) Standing(ctx context.Context, repo string, of Issue) (ledger.Ticket, []ledger.Event, error) {
	project := runtime.RepoAddress(repo)
	if _, err := s.events(ctx, project, s.of(project)); err != nil {
		return ledger.Ticket{}, nil, err
	}
	is := s.standing(project)
	return is.now(of), is.events, nil
}

// Says writes events of our own about one ticket into the log. They stand after all that the log
// has of the ticket: the clock of a server can be before ours.
func (s *Scribe) Says(ctx context.Context, repo string, events ...ledger.Event) error {
	err := s.says(ctx, runtime.RepoAddress(repo), events)
	if err == nil && len(events) > 0 {
		s.tells(runtime.RepoAddress(repo))
	}
	return err
}

func (s *Scribe) says(ctx context.Context, project string, events []ledger.Event) error {
	k := s.of(project)
	k.adds.Lock()
	defer k.adds.Unlock()
	log, err := s.events(ctx, project, k)
	if err != nil {
		return err
	}
	at := time.Now()
	for _, e := range log {
		if len(events) > 0 && e.Ticket == events[0].Ticket && !e.At.Before(at) {
			at = e.At.Add(time.Millisecond)
		}
	}
	for i := range events {
		e := &events[i]
		e.ID, e.Project, e.From, e.At = cmp.Or(e.ID, ledger.NewID()), project, ledger.Own, at
		at = at.Add(time.Millisecond)
	}
	return s.log.Append(ctx, events...)
}
