// Package board is the issues of a repository as the tickets of a board. It is the
// same for each Git service (internal/forge): a person moves the cards on the page, and
// the agents read and write the same tickets with their tools.
package board

import (
	"cmp"
	"context"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// Column is one of the board. A label at the issue says in which one it is.
type Column struct {
	ID    string
	Label string // "" is where an issue without any of the labels lies
	color string // for a server where the label has to be made first
}

// Columns are those of the labels, from the left. Where a card stands on the page follows from all
// that has happened to the ticket, see ledger.Ticket.Place.
var Columns = []Column{
	{ID: "backlog"},
	{"in-progress", "status/in-progress", "0072f5"},
	{"uat", "status/uat", "f5a623"},
	{"completed", "status/completed", "5cd57f"},
	{"parked", "status/parked", "888888"},
}

// Done is the column of what is finished.
var Done = Columns[3]

// As the contract with a Git service has them (docs/adr/0087).
type (
	Label   = forge.Label
	Comment = forge.Comment
	Change  = forge.Change
)

// Issue is one of a repository.
type Issue struct {
	Number    int       `json:"number"`
	Title     string    `json:"title"`
	Text      string    `json:"text,omitempty"`
	Column    string    `json:"column"` // the ID
	Closed    bool      `json:"closed"`
	Labels    []Label   `json:"labels"`
	Author    string    `json:"author"`
	Assignees []string  `json:"assignees"`
	URL       string    `json:"url"`
	Comments  int       `json:"comments"` // how many
	Created   time.Time `json:"created"`
	Updated   time.Time `json:"updated"`

	Type    string     `json:"type,omitempty"`        // see ledger.Types
	Proven  string     `json:"proven_when,omitempty"` // as its text says it
	Needs   bool       `json:"-"`                     // its text says what it needs, see SaysNeeds
	Points  int        `json:"points,omitempty"`      // 0 when nobody has estimated it
	Ended   *time.Time `json:"closed_at,omitempty"`   // when it was closed
	Dropped bool       `json:"dropped,omitempty"`     // closed, but not because it was done
	Why     string     `json:"-"`                     // it was closed, in the word of the server
	Epic    *Epic      `json:"epic,omitempty"`        // that it belongs to, nil for none
}

// issueOf is an issue as the board has it. What a server says is looked at here, before a person sees it.
func issueOf(said forge.Issue) Issue {
	labels := make([]Label, len(said.Labels))
	for n, l := range said.Labels {
		l.Color = color(l.Color)
		labels[n] = l
	}
	i := Issue{Number: said.Number, Title: said.Title, Text: said.Text, Column: columnOf(labels), Closed: said.Closed, Labels: labels,
		Author: said.Author, Assignees: append([]string{}, said.Assignees...), URL: link(said.URL), Comments: said.Comments, Created: said.Created, Updated: said.Updated,
		Type: typeIn(labels), Proven: ProvenWhen(said.Text), Needs: SaysNeeds(said.Text), Points: pointsOf(labels), Ended: said.Ended, Dropped: said.Dropped, Why: said.Why}
	if said.Epic != nil {
		epic := epicOf(*said.Epic)
		i.Epic = &epic
	}
	return i
}

func issuesOf(said []forge.Issue) (found []Issue) {
	for _, i := range said {
		found = append(found, issueOf(i))
	}
	return found
}

// Board is the board of one repository. Each error of it is a Refusal.
type Board struct {
	Server string // as a person calls it: "Forge", "Forge at git.example.org"

	at  *server
	git forge.Repository
}

// Shown is the column in which a person sees the issue. Closed means done, and only that
// (docs/adr/0015): so the Board counts what the page of the project counts. What an agent calls
// done and nobody has closed still waits for the one who looks at it.
func (i Issue) Shown() string {
	switch {
	case i.Closed:
		return Done.ID
	case i.Column == Done.ID:
		return Columns[2].ID
	}
	return i.Column
}

func (b *Board) list(ctx context.Context, state string) ([]Issue, bool, error) {
	found, more, err := b.git.List(ctx, state)
	return issuesOf(found), more, err
}

func (b *Board) read(ctx context.Context, number int) (Issue, error) {
	said, err := b.git.Read(ctx, number)
	return issueOf(said), err
}

// List returns the issues that are "open", "closed" or both ("all"), the newest first.
// more says that there are others than these.
func (b *Board) List(ctx context.Context, state string) (found []Issue, more bool, err error) {
	switch state {
	case "":
		state = "open"
	case "open", "closed":
	case "all":
		found, more, err = b.both(ctx)
		return found, more, b.explain(ctx, err, 0, false)
	default:
		return nil, false, Refusal{Status: http.StatusBadRequest, Words: "The issues are “open”, “closed” or “all”."}
	}
	found, more, err = b.list(ctx, state)
	return found, more, b.explain(ctx, err, 0, false)
}

// both lists what is open and what is closed, each for itself: so no old open issue is missing
// where many newer ones are closed.
func (b *Board) both(ctx context.Context) ([]Issue, bool, error) {
	var closed []Issue
	var older bool
	var no error
	var under sync.WaitGroup
	under.Go(func() { closed, older, no = b.list(ctx, "closed") })
	open, more, err := b.list(ctx, "open")
	under.Wait()
	if err = cmp.Or(err, no); err != nil {
		return nil, false, err
	}
	is := map[int]bool{}
	for _, i := range closed {
		is[i.Number] = true
	}
	open = slices.DeleteFunc(open, func(i Issue) bool { return is[i.Number] }) // closed at this moment
	all := append(open, closed...)
	slices.SortFunc(all, func(a, b Issue) int { return b.Number - a.Number })
	return all, more || older, nil
}

// Read returns an issue.
func (b *Board) Read(ctx context.Context, number int) (Issue, error) {
	issue, err := b.read(ctx, number)
	return issue, b.explain(ctx, err, number, false)
}

// Comments returns the newest comments of an issue, the oldest of them first.
func (b *Board) Comments(ctx context.Context, of Issue) ([]Comment, error) {
	comments, err := b.git.Comments(ctx, of.Number, of.Comments)
	return comments, b.explain(ctx, err, of.Number, false)
}

// Create makes an issue in the first column.
func (b *Board) Create(ctx context.Context, title, text string) (Issue, error) {
	said, err := b.git.Create(ctx, title, text)
	return issueOf(said), b.explain(ctx, err, 0, true)
}

// Change makes something different at an issue.
func (b *Board) Change(ctx context.Context, number int, to Change) error {
	said, err := b.git.Change(ctx, number, to)
	issue := issueOf(said)
	if to.Assignee != nil && (status(err) == http.StatusUnprocessableEntity || err == nil && !strings.EqualFold(strings.Join(issue.Assignees, " "), *to.Assignee)) {
		err = b.at.there().Nobody(*to.Assignee)
	}
	if to.Epic != nil && err == nil && issue.epic() != *to.Epic {
		err = b.at.there().MayNot()
	}
	return b.explain(ctx, err, number, true)
}

// Comment writes a comment at an issue, and returns its number.
func (b *Board) Comment(ctx context.Context, number int, text string) (int64, error) {
	id, err := b.git.Comment(ctx, number, text)
	return id, b.explain(ctx, err, number, true)
}

// Move puts an issue into the column with this label, "" for the first one.
func (b *Board) Move(ctx context.Context, number int, label string) error {
	at := slices.IndexFunc(Columns, func(c Column) bool { return strings.EqualFold(c.Label, label) })
	if at < 0 {
		return Refusal{Status: http.StatusBadRequest, Words: "The Board has no such column."}
	}
	to := Columns[at]
	leaves := func(l Label) bool { // the labels of the columns that it leaves
		return !strings.EqualFold(l.Name, to.Label) && columnOf([]Label{l}) != Columns[0].ID
	}
	return b.explain(ctx, b.git.Relabel(ctx, number, Label{Name: to.Label, Color: to.color}, leaves), number, true)
}

// has says whether one of the labels is that of the column.
func has(labels []Label, c Column) bool {
	return slices.ContainsFunc(labels, func(l Label) bool { return strings.EqualFold(l.Name, c.Label) })
}

// columnOf is where an issue with these labels lies.
func columnOf(labels []Label) string {
	for _, c := range Columns[1:] {
		if has(labels, c) {
			return c.ID
		}
	}
	return Columns[0].ID
}

var sixDigits = regexp.MustCompile(`^#?([0-9a-fA-F]{6})$`)

// color is that of a label without the sign before it, "" for what is none: the page
// writes it into a style.
func color(said string) string {
	if digits := sixDigits.FindStringSubmatch(said); digits != nil {
		return digits[1]
	}
	return ""
}

// link is an address that the page may open.
func link(address string) string {
	if strings.HasPrefix(address, "https://") || strings.HasPrefix(address, "http://") {
		return address
	}
	return ""
}
