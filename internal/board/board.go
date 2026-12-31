// Package board is the issues of a repository as the tickets of a board. It is the
// same for GitHub, GitLab and Gitea: a person moves the cards on the page, and the
// agents read and write the same tickets with their tools.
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

// Label is one of an issue.
type Label struct {
	Name  string `json:"name"`
	Color string `json:"color,omitempty"` // six digits without a sign before them

	id int64 // at a Gitea
}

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
	Why     string     `json:"-"`                     // it was closed, as GitHub says it
	Epic    *Epic      `json:"epic,omitempty"`        // that it belongs to, nil for none
}

// Comment is one at an issue.
type Comment struct {
	ID      int64     `json:"id"`
	Author  string    `json:"author"`
	Created time.Time `json:"created"`
	Text    string    `json:"text"`
}

// Change is what is to be different at an issue. What is nil stays.
type Change struct {
	Title, Text *string
	Closed      *bool
	Dropped     bool    // with Closed: nobody wants it any more. Only GitHub keeps that
	Assignee    *string // the name at the Git server, "" for nobody
	Epic        *int    // its number, 0 for none
}

// issues is what each kind of Git server does in its own way.
type issues interface {
	// list has the newest issues first. more says that there are others.
	list(ctx context.Context, state string) (found []Issue, more bool, err error)
	read(ctx context.Context, number int) (Issue, error)
	// comments has the newest ones of an issue, the oldest of them first.
	comments(ctx context.Context, of Issue) ([]Comment, error)
	create(ctx context.Context, title, text string) (Issue, error)
	// change returns what the issue is then: a server leaves out in silence what
	// the account may not change.
	change(ctx context.Context, number int, to Change) (Issue, error)
	comment(ctx context.Context, number int, text string) (id int64, err error)
	// move gives an issue the new label first and takes the old one away then. So a
	// refusal leaves the issue where it was.
	move(ctx context.Context, number int, to Column) error
	// label gives an issue a label, and unlabel takes one away.
	label(ctx context.Context, number int, l Label) error
	unlabel(ctx context.Context, number int, l Label) error
	// epics are those of the repository, also the closed ones. epic makes one that has no number, and changes another one.
	epics(ctx context.Context) ([]Epic, error)
	epic(ctx context.Context, number int, to EpicChange) (Epic, error)
}

// Board is the board of one repository. Each error of it is a Refusal.
type Board struct {
	Server string // as a person calls it: "GitHub", "Gitea at git.example.org"

	at *server
	issues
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
		return nil, false, Refusal{http.StatusBadRequest, "The issues are “open”, “closed” or “all”."}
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
	comments, err := b.comments(ctx, of)
	return comments, b.explain(ctx, err, of.Number, false)
}

// Create makes an issue in the first column.
func (b *Board) Create(ctx context.Context, title, text string) (Issue, error) {
	issue, err := b.create(ctx, title, text)
	return issue, b.explain(ctx, err, 0, true)
}

// Change makes something different at an issue.
func (b *Board) Change(ctx context.Context, number int, to Change) error {
	issue, err := b.change(ctx, number, to)
	if to.Assignee != nil && (status(err) == http.StatusUnprocessableEntity || err == nil && !strings.EqualFold(strings.Join(issue.Assignees, " "), *to.Assignee)) {
		err = b.at.nobody(*to.Assignee)
	}
	if to.Epic != nil && err == nil && issue.epic() != *to.Epic {
		err = b.at.mayNot()
	}
	return b.explain(ctx, err, number, true)
}

// Comment writes a comment at an issue, and returns its number.
func (b *Board) Comment(ctx context.Context, number int, text string) (int64, error) {
	id, err := b.comment(ctx, number, text)
	return id, b.explain(ctx, err, number, true)
}

// Move puts an issue into the column with this label, "" for the first one.
func (b *Board) Move(ctx context.Context, number int, label string) error {
	at := slices.IndexFunc(Columns, func(c Column) bool { return strings.EqualFold(c.Label, label) })
	if at < 0 {
		return Refusal{http.StatusBadRequest, "The Board has no such column."}
	}
	return b.explain(ctx, b.move(ctx, number, Columns[at]), number, true)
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

// others are the labels of the columns that the issue leaves.
func others(labels []Label, to Column) (leaves []Label) {
	for _, l := range labels {
		if !strings.EqualFold(l.Name, to.Label) && columnOf([]Label{l}) != Columns[0].ID {
			leaves = append(leaves, l)
		}
	}
	return leaves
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

const (
	mostIssues   = 500 // of a list
	mostPages    = 12  // of a list; the Gitea of a careful person gives 50 issues at once
	mostComments = 200
)

// pages reads one page of a list after the other. A page with fewer than size is the
// last one. size is 0 where the server may give fewer than it was asked for: there it is
// one with fewer than the page before. get also says how many there were on the page.
func pages(size int, get func(page int) (found []Issue, all int, err error)) (list []Issue, more bool, err error) {
	seen := map[int]bool{}
	for page, before := 1, size; page <= mostPages; page++ {
		found, all, err := get(page)
		if err != nil {
			return nil, false, err
		}
		for _, issue := range found {
			if !seen[issue.Number] { // a new one can have pushed it to the next page
				seen[issue.Number] = true
				list = append(list, issue)
			}
		}
		if len(list) > mostIssues {
			return list[:mostIssues], true, nil
		}
		if all == 0 || all < before {
			return list, false, nil
		}
		before = all
	}
	return list, true, nil
}
