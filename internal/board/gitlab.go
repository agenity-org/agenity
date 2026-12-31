package board

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// gitlab is the issues of a project on a GitLab.
// https://docs.gitlab.com/api/issues/, https://docs.gitlab.com/api/notes/
type gitlab struct{ *server }

type labIssue struct {
	IID         int        `json:"iid"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	State       string     `json:"state"`
	WebURL      string     `json:"web_url"`
	Author      labUser    `json:"author"`
	Assignees   []labUser  `json:"assignees"`
	Labels      []labLabel `json:"labels"`
	Notes       int        `json:"user_notes_count"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ClosedAt    *time.Time `json:"closed_at"`

	Milestone *labMilestone `json:"milestone"`
}

type labUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

// labLabel is only a name, but in a list that was asked for with the colours.
type labLabel struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

func (l *labLabel) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &l.Name)
	}
	type plain labLabel
	return json.Unmarshal(b, (*plain)(l))
}

func (i labIssue) issue() Issue {
	labels := []Label{}
	for _, l := range i.Labels {
		labels = append(labels, Label{Name: l.Name, Color: color(l.Color)})
	}
	to := Issue{Number: i.IID, Title: i.Title, Text: i.Description, Column: columnOf(labels), Closed: i.State == "closed", Labels: labels,
		Author: i.Author.Username, Assignees: []string{}, URL: link(i.WebURL), Comments: i.Notes, Created: i.CreatedAt, Updated: i.UpdatedAt,
		Type: typeIn(labels), Proven: ProvenWhen(i.Description), Needs: SaysNeeds(i.Description), Points: pointsOf(labels)}
	if to.Closed {
		to.Ended = i.ClosedAt
	}
	for _, user := range i.Assignees {
		to.Assignees = append(to.Assignees, user.Username)
	}
	if i.Milestone != nil {
		epic := i.Milestone.epic()
		to.Epic = &epic
	}
	return to
}

func (g gitlab) list(ctx context.Context, state string) ([]Issue, bool, error) {
	if state == "open" {
		state = "opened"
	}
	return pages(100, func(page int) (found []Issue, all int, err error) {
		var said []labIssue
		err = g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues?state=%s&with_labels_details=true&per_page=100&page=%d", state, page), nil, &said)
		for _, i := range said {
			found = append(found, i.issue())
		}
		return found, len(said), err
	})
}

func (g gitlab) read(ctx context.Context, number int) (Issue, error) {
	var said labIssue
	err := g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d", number), nil, &said)
	return said.issue(), err
}

func (g gitlab) comments(ctx context.Context, of Issue) (comments []Comment, err error) {
	for page := 1; page <= mostComments/100; page++ { // the newest first
		var said []struct {
			ID        int64     `json:"id"`
			Body      string    `json:"body"`
			Author    labUser   `json:"author"`
			CreatedAt time.Time `json:"created_at"`
			System    bool      `json:"system"` // GitLab writes there that somebody gave a label
		}
		if err := g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d/notes?sort=desc&order_by=created_at&activity_filter=only_comments&per_page=100&page=%d", of.Number, page), nil, &said); err != nil {
			return nil, err
		}
		for _, note := range said {
			if !note.System {
				comments = append(comments, Comment{note.ID, note.Author.Username, note.CreatedAt, note.Body})
			}
		}
		if len(said) < 100 {
			break
		}
	}
	slices.Reverse(comments)
	return comments, nil
}

func (g gitlab) create(ctx context.Context, title, text string) (Issue, error) {
	var said labIssue
	err := g.ask(ctx, http.MethodPost, "/issues", map[string]any{"title": title, "description": noCommand(text)}, &said)
	return said.issue(), err
}

func (g gitlab) change(ctx context.Context, number int, to Change) (Issue, error) {
	send := map[string]any{}
	if to.Title != nil {
		send["title"] = *to.Title
	}
	if to.Text != nil {
		send["description"] = noCommand(*to.Text)
	}
	if to.Closed != nil {
		send["state_event"] = "reopen"
		if *to.Closed {
			send["state_event"] = "close"
		}
	}
	if to.Assignee != nil {
		id := int64(0) // for nobody
		if *to.Assignee != "" {
			var found []labUser
			// https://docs.gitlab.com/api/users/
			if err := g.askAt(ctx, http.MethodGet, g.root+"/users?username="+url.QueryEscape(*to.Assignee), nil, &found); err != nil {
				return Issue{}, err
			}
			if len(found) == 0 {
				return Issue{}, g.nobody(*to.Assignee)
			}
			id = found[0].ID
		}
		send["assignee_ids"] = []int64{id}
	}
	if to.Epic != nil {
		send["milestone_id"] = *to.Epic // 0 for none
	}
	return g.put(ctx, number, send)
}

func (g gitlab) put(ctx context.Context, number int, send map[string]any) (Issue, error) {
	var said labIssue
	err := g.ask(ctx, http.MethodPut, fmt.Sprintf("/issues/%d", number), send, &said)
	return said.issue(), err
}

func (g gitlab) comment(ctx context.Context, number int, text string) (int64, error) {
	var said struct {
		ID int64 `json:"id"`
	}
	err := g.ask(ctx, http.MethodPost, fmt.Sprintf("/issues/%d/notes", number), map[string]any{"body": noCommand(text)}, &said)
	return said.ID, err
}

// move gives the new label and takes the old ones away in one request, so an issue is
// never in between. GitLab makes a label that is not there yet, and leaves out in
// silence what the account may not do.
func (g gitlab) move(ctx context.Context, number int, to Column) error {
	was, err := g.read(ctx, number)
	if err != nil {
		return err
	}
	var leaves []string
	for _, l := range others(was.Labels, to) {
		leaves = append(leaves, l.Name)
	}
	if was.Column == to.ID && len(leaves) == 0 {
		return nil // it wants something to do
	}
	issue, err := g.put(ctx, number, map[string]any{"add_labels": to.Label, "remove_labels": strings.Join(leaves, ",")})
	if err == nil && issue.Column != to.ID {
		err = g.mayNot()
	}
	return err
}

var (
	command  = regexp.MustCompile(`(?m)^(\s*)/`)
	lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")
)

// noCommand takes from a text what GitLab would do: a line that begins with a stroke is a
// command there (/close, /move, /assign), and it would run with the rights of the
// person. A text for a ticket is to be read and nothing else. The sign before the
// stroke is not seen, but in a block of code.
// https://docs.gitlab.com/user/project/quick_actions/
func noCommand(text string) string {
	return command.ReplaceAllString(lineEnds.Replace(text), `$1\/`)
}
