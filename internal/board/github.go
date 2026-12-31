package board

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"
)

// github is the issues of a repository on GitHub.
// https://docs.github.com/en/rest/issues
type github struct{ *server }

// hubIssue is an issue as GitHub and Gitea write it.
type hubIssue struct {
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	State       string          `json:"state"`
	HTMLURL     string          `json:"html_url"`
	User        hubUser         `json:"user"`
	Assignees   []hubUser       `json:"assignees"`
	Labels      []hubLabel      `json:"labels"`
	Comments    int             `json:"comments"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	ClosedAt    *time.Time      `json:"closed_at"`
	Reason      string          `json:"state_reason"` // at GitHub
	PullRequest json.RawMessage `json:"pull_request"`
	Milestone   *hubMilestone   `json:"milestone"`
}

type hubUser struct {
	Login string `json:"login"`
}

type hubLabel struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type hubComment struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	User      hubUser   `json:"user"`
	CreatedAt time.Time `json:"created_at"`
}

// isIssue is false for a pull request. These servers list and number both together.
func (i hubIssue) isIssue() bool {
	return len(i.PullRequest) == 0 || string(i.PullRequest) == "null"
}

func (i hubIssue) issue() Issue {
	labels := hubLabels(i.Labels)
	to := Issue{Number: i.Number, Title: i.Title, Text: i.Body, Column: columnOf(labels), Closed: i.State == "closed", Labels: labels,
		Author: i.User.Login, Assignees: []string{}, URL: link(i.HTMLURL), Comments: i.Comments, Created: i.CreatedAt, Updated: i.UpdatedAt,
		Type: typeIn(labels), Proven: ProvenWhen(i.Body), Needs: SaysNeeds(i.Body), Points: pointsOf(labels)}
	if to.Closed {
		to.Ended, to.Dropped, to.Why = i.ClosedAt, dropped(i.Reason), i.Reason
	}
	for _, user := range i.Assignees {
		to.Assignees = append(to.Assignees, user.Login)
	}
	if i.Milestone != nil {
		epic := i.Milestone.epic(i.HTMLURL)
		to.Epic = &epic
	}
	return to
}

func hubLabels(said []hubLabel) []Label {
	labels := []Label{}
	for _, l := range said {
		labels = append(labels, Label{l.Name, color(l.Color), l.ID})
	}
	return labels
}

func (g github) list(ctx context.Context, state string) ([]Issue, bool, error) {
	found, more, err := pages(100, func(page int) ([]Issue, int, error) {
		return g.page(ctx, fmt.Sprintf("/issues?state=%s&per_page=100&page=%d", state, page))
	})
	if err != nil {
		return found, more, err
	}
	for _, number := range justWritten(g.api) {
		now, err := g.read(ctx, number)
		if err != nil {
			continue // the list has what there is to say about it
		}
		found = slices.DeleteFunc(found, func(i Issue) bool { return i.Number == number })
		if state == "all" || now.Closed == (state == "closed") {
			found = append(found, now)
		}
	}
	slices.SortStableFunc(found, func(a, b Issue) int { return b.Number - a.Number })
	return found, more, nil
}

// GitHub shows an issue at once as it is, but its list shows for some seconds what was before
// (measured). So the issues that were written here a moment ago are read one by one: who
// writes a ticket and looks at the list finds it there.
var written = struct {
	sync.Mutex
	at map[string]map[int]time.Time // by repository and number
}{at: map[string]map[int]time.Time{}}

const (
	listBehind  = 30 * time.Second
	mostWritten = 20 // the newest that are read one by one
)

func wrote(repo string, number int) {
	written.Lock()
	defer written.Unlock()
	if written.at[repo] == nil {
		written.at[repo] = map[int]time.Time{}
	}
	maps.DeleteFunc(written.at[repo], old)
	written.at[repo][number] = time.Now()
}

func old(_ int, when time.Time) bool { return time.Since(when) > listBehind }

func justWritten(repo string) (numbers []int) {
	written.Lock()
	defer written.Unlock()
	at := written.at[repo]
	maps.DeleteFunc(at, old)
	numbers = slices.SortedFunc(maps.Keys(at), func(a, b int) int { return at[b].Compare(at[a]) })
	return numbers[:min(len(numbers), mostWritten)]
}

func (s *server) page(ctx context.Context, path string) (found []Issue, all int, err error) {
	var said []hubIssue
	if err := s.ask(ctx, http.MethodGet, path, nil, &said); err != nil {
		return nil, 0, err
	}
	for _, i := range said {
		if i.isIssue() {
			found = append(found, i.issue())
		}
	}
	return found, len(said), nil
}

func (g github) read(ctx context.Context, number int) (Issue, error) {
	var said hubIssue
	if err := g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d", number), nil, &said); err != nil {
		return Issue{}, err
	}
	if !said.isIssue() {
		return Issue{}, Refusal{http.StatusNotFound, fmt.Sprintf("#%d is a pull request in this repository and no issue.", number)}
	}
	return said.issue(), nil
}

func (g github) comments(ctx context.Context, of Issue) (comments []Comment, err error) {
	last := max(1, (of.Comments+99)/100) // the oldest come first
	for page := max(1, last-1); page <= last; page++ {
		some, err := g.commentsAt(ctx, fmt.Sprintf("/issues/%d/comments?per_page=100&page=%d", of.Number, page))
		if err != nil {
			return nil, err
		}
		comments = append(comments, some...)
	}
	return comments, nil
}

func (s *server) commentsAt(ctx context.Context, path string) (comments []Comment, err error) {
	var said []hubComment
	err = s.ask(ctx, http.MethodGet, path, nil, &said)
	for _, c := range said {
		comments = append(comments, Comment{c.ID, c.User.Login, c.CreatedAt, c.Body})
	}
	return comments, err
}

func (g github) create(ctx context.Context, title, text string) (Issue, error) {
	var said hubIssue
	err := g.ask(ctx, http.MethodPost, "/issues", map[string]any{"title": title, "body": text}, &said)
	if err == nil {
		wrote(g.api, said.Number)
	}
	return said.issue(), err
}

func (g github) change(ctx context.Context, number int, to Change) (Issue, error) {
	send := hubChange(to)
	if to.Assignee != nil && *to.Assignee == "" {
		send["assignees"] = []string{}
	}
	if to.Epic != nil && *to.Epic == 0 {
		send["milestone"] = nil
	}
	var said hubIssue
	err := g.ask(ctx, http.MethodPatch, fmt.Sprintf("/issues/%d", number), send, &said)
	if err == nil {
		wrote(g.api, number)
	}
	return said.issue(), err
}

func hubChange(to Change) map[string]any {
	send := map[string]any{}
	if to.Title != nil {
		send["title"] = *to.Title
	}
	if to.Text != nil {
		send["body"] = *to.Text
	}
	if to.Closed != nil {
		send["state"] = "open"
		if *to.Closed {
			send["state"] = "closed"
			if to.Dropped {
				send["state_reason"] = "not_planned" // a Gitea takes no notice of it
			}
		}
	}
	if to.Assignee != nil && *to.Assignee != "" {
		send["assignees"] = []string{*to.Assignee}
	}
	if to.Epic != nil {
		send["milestone"] = *to.Epic // a Gitea takes 0 for none
	}
	return send
}

func (g github) comment(ctx context.Context, number int, text string) (int64, error) {
	var said hubComment
	err := g.ask(ctx, http.MethodPost, fmt.Sprintf("/issues/%d/comments", number), map[string]any{"body": text}, &said)
	return said.ID, err
}

func (g github) move(ctx context.Context, number int, to Column) error {
	wrote(g.api, number) // also when it ends half way
	at := fmt.Sprintf("/issues/%d/labels", number)
	var said []hubLabel // those of the issue then
	var err error
	if to.Label == "" {
		err = g.ask(ctx, http.MethodGet, at+"?per_page=100", nil, &said)
	} else { // GitHub makes a label that is not there yet
		err = g.ask(ctx, http.MethodPost, at, map[string]any{"labels": []string{to.Label}}, &said)
	}
	for _, l := range others(hubLabels(said), to) {
		err = cmp.Or(err, unlessGone(g.ask(ctx, http.MethodDelete, at+"/"+url.PathEscape(l.Name), nil, nil)))
	}
	return err
}
