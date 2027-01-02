// Package hub is the form that several Git services share: a repository answers under /repos/owner/name, and its issues and
// pull requests are numbered together. Each service that speaks it says in its own folder (connectors/) what it does
// differently, and where its words are written down.
package hub

import (
	"bytes"
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// Repository is one at a server of this form. A service takes it into its own and writes anew what differs.
type Repository struct{ forge.Server }

// In is where a repository answers.
func In(api, path string) string { return api + "/repos/" + forge.InPath(path) }

// Creates makes a repository for the person of an account.
func Creates(ctx context.Context, at forge.Server, name string, private bool, send map[string]any) (forge.Repo, error) {
	var made struct {
		FullName string `json:"full_name"`
		CloneURL string `json:"clone_url"`
	}
	err := at.Makes(ctx, at.API+"/user/repos", send, &made)
	return forge.Repo{Name: name, FullName: made.FullName, CloneURL: made.CloneURL, DefaultBranch: "main", Visibility: forge.Visibility(private)}, err
}

// ─── what it says ────────────────────────────────────────────────

// Issue is one. It can be a pull request.
type Issue struct {
	Number      int             `json:"number"`
	Title       string          `json:"title"`
	Body        string          `json:"body"`
	State       string          `json:"state"`
	HTMLURL     string          `json:"html_url"`
	User        User            `json:"user"`
	Assignees   []User          `json:"assignees"`
	Labels      []Label         `json:"labels"`
	Comments    int             `json:"comments"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	ClosedAt    *time.Time      `json:"closed_at"`
	Reason      string          `json:"state_reason"` // not each of them says it
	PullRequest json.RawMessage `json:"pull_request"`
	Milestone   *Milestone      `json:"milestone"`
}

type User struct {
	Login string `json:"login"`
}

type Label struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type Comment struct {
	ID        int64     `json:"id"`
	Body      string    `json:"body"`
	User      User      `json:"user"`
	CreatedAt time.Time `json:"created_at"`
}

// IsIssue is false for a pull request. These servers list and number both together.
func (i Issue) IsIssue() bool {
	return len(i.PullRequest) == 0 || string(i.PullRequest) == "null"
}

// Ticket is what it says.
func (i Issue) Ticket() forge.Issue {
	to := forge.Issue{Number: i.Number, Title: i.Title, Text: i.Body, Closed: i.State == "closed", Labels: Labels(i.Labels),
		Author: i.User.Login, URL: i.HTMLURL, Comments: i.Comments, Created: i.CreatedAt, Updated: i.UpdatedAt}
	if to.Closed {
		to.Ended, to.Dropped, to.Why = i.ClosedAt, Dropped(i.Reason), i.Reason
	}
	for _, user := range i.Assignees {
		to.Assignees = append(to.Assignees, user.Login)
	}
	if i.Milestone != nil {
		epic := i.Milestone.Epic(i.HTMLURL)
		to.Epic = &epic
	}
	return to
}

// Tickets are the issues of a list, without its pull requests.
func Tickets(said []Issue) (found []forge.Issue) {
	for _, i := range said {
		if i.IsIssue() {
			found = append(found, i.Ticket())
		}
	}
	return found
}

// Dropped says whether this reason means that nobody wanted it any more.
func Dropped(why string) bool { return why == "not_planned" || why == "duplicate" }

// Labels are what a list of them says.
func Labels(said []Label) []forge.Label {
	labels := []forge.Label{}
	for _, l := range said {
		labels = append(labels, forge.Label{Name: l.Name, Color: l.Color, ID: l.ID})
	}
	return labels
}

// Milestone is one. Not each of them says its number and its address.
type Milestone struct {
	ID          int    `json:"id"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	HTMLURL     string `json:"html_url"`
}

// Epic is what it says. ticket is the address of one in the same repository, "" when nobody knows one.
func (m Milestone) Epic(ticket string) forge.Epic {
	e := forge.Epic{Number: cmp.Or(m.Number, m.ID), Name: m.Title, Text: m.Description, Closed: m.State == "closed", URL: m.HTMLURL}
	if e.URL == "" {
		e.URL = EpicPage(ticket, e.Number)
	}
	return e
}

// EpicPage is that of an epic in the repository in which a ticket has this address.
func EpicPage(ticket string, epic int) string {
	if repo, _, is := strings.Cut(ticket, "/issues/"); is {
		return fmt.Sprintf("%s/milestone/%d", repo, epic)
	}
	return ""
}

// Repo is the repository itself.
type Repo struct {
	FullName    string `json:"full_name"`
	HTMLURL     string `json:"html_url"`
	Owner       User   `json:"owner"`
	Branch      string `json:"default_branch"`
	Permissions struct {
		Push bool `json:"push"`
	} `json:"permissions"`
	Merge  *bool `json:"allow_merge_commit"`
	Merges *bool `json:"allow_merge_commits"` // in the other word
	Squash *bool `json:"allow_squash_merge"`
}

// Way is how the repository wants a pull request to be merged.
func (r Repo) Way() string {
	no := func(b *bool) bool { return b != nil && !*b }
	switch {
	case !no(r.Merge) && !no(r.Merges):
		return "merge"
	case !no(r.Squash):
		return "squash"
	}
	return "rebase"
}

// Pull is a pull request.
type Pull struct {
	Number    int        `json:"number"`
	HTMLURL   string     `json:"html_url"`
	State     string     `json:"state"`
	Merged    bool       `json:"merged"`
	User      User       `json:"user"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	MergedAt  *time.Time `json:"merged_at"`
	Mergeable *bool      `json:"mergeable"`     // null while the server looks
	Files     *int       `json:"changed_files"` // these three only where one alone is asked for
	Added     *int       `json:"additions"`
	Removed   *int       `json:"deletions"`
	Head      struct {
		SHA  string `json:"sha"`
		Ref  string `json:"ref"`
		User User   `json:"user"`
		Repo Repo   `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

// Is is what it says.
func (p Pull) Is() forge.Pull {
	is := forge.Pull{Number: p.Number, URL: p.HTMLURL, Commit: p.Head.SHA, Into: p.Base.Ref, Branch: p.Head.Ref, Author: p.User.Login, Open: p.State == "open", Merged: p.Merged || p.MergedAt != nil, Title: p.Title, Added: p.Added, Removed: p.Removed,
		Clash: p.Mergeable != nil && !*p.Mergeable && !strings.HasPrefix(strings.ToLower(p.Title), "wip")}
	if p.Files != nil {
		is.Files = strconv.Itoa(*p.Files)
	}
	return is
}

// ─── its tickets ─────────────────────────────────────────────────

// Page is one of a list of issues. all says how many there were, with the pull requests.
func (r Repository) Page(ctx context.Context, path string) (found []forge.Issue, all int, err error) {
	var said []Issue
	if err := r.Ask(ctx, http.MethodGet, path, nil, &said); err != nil {
		return nil, 0, err
	}
	return Tickets(said), len(said), nil
}

func (r Repository) Read(ctx context.Context, number int) (forge.Issue, error) {
	var said Issue
	if err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d", number), nil, &said); err != nil {
		return forge.Issue{}, err
	}
	if !said.IsIssue() {
		return forge.Issue{}, forge.NoTicket(number)
	}
	return said.Ticket(), nil
}

// CommentsAt are those of one answer.
func (r Repository) CommentsAt(ctx context.Context, path string) (comments []forge.Comment, err error) {
	var said []Comment
	err = r.Ask(ctx, http.MethodGet, path, nil, &said)
	for _, c := range said {
		comments = append(comments, forge.Comment{ID: c.ID, Author: c.User.Login, Created: c.CreatedAt, Text: c.Body})
	}
	return comments, err
}

func (r Repository) Create(ctx context.Context, title, text string) (forge.Issue, error) {
	var said Issue
	err := r.Ask(ctx, http.MethodPost, "/issues", map[string]any{"title": title, "body": text}, &said)
	return said.Ticket(), err
}

// Sends changes an issue.
func (r Repository) Sends(ctx context.Context, number int, send map[string]any) (forge.Issue, error) {
	var said Issue
	err := r.Ask(ctx, http.MethodPatch, fmt.Sprintf("/issues/%d", number), send, &said)
	return said.Ticket(), err
}

// Changed is what of a change they all write in the same way.
func Changed(to forge.Change) map[string]any {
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
				send["state_reason"] = "not_planned" // who does not know it takes no notice of it
			}
		}
	}
	if to.Assignee != nil && *to.Assignee != "" {
		send["assignees"] = []string{*to.Assignee}
	}
	if to.Epic != nil {
		send["milestone"] = *to.Epic
	}
	return send
}

func (r Repository) Comment(ctx context.Context, number int, text string) (int64, error) {
	var said Comment
	err := r.Ask(ctx, http.MethodPost, fmt.Sprintf("/issues/%d/comments", number), map[string]any{"body": text}, &said)
	return said.ID, err
}

func (r Repository) TicketsOff(ctx context.Context) (bool, error) {
	var is struct {
		Has *bool `json:"has_issues"`
	}
	err := r.Ask(ctx, http.MethodGet, "", nil, &is)
	return is.Has != nil && !*is.Has, err
}

// EpicsAt are the milestones of a list. size is as for forge.Every, and path has a place for the page.
func (r Repository) EpicsAt(ctx context.Context, size int, path string) ([]Milestone, error) {
	return forge.Every(size, func(page int) (some []Milestone, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf(path, page), nil, &some)
	}, nil)
}

func (r Repository) WriteEpic(ctx context.Context, number int, to forge.EpicChange) (forge.Epic, error) {
	var said Milestone
	how, path := http.MethodPost, "/milestones"
	if number != 0 {
		how, path = http.MethodPatch, fmt.Sprintf("/milestones/%d", number)
	}
	send := map[string]any{}
	if to.Name != nil {
		send["title"] = *to.Name
	}
	if to.Text != nil {
		send["description"] = *to.Text
	}
	if to.Closed != nil {
		send["state"] = "open"
		if *to.Closed {
			send["state"] = "closed"
		}
	}
	err := r.Ask(ctx, how, path, send, &said)
	return said.Epic(""), err
}

// ─── its pull requests ───────────────────────────────────────────

// Offer is the same for all of them.
func (r Repository) Offer(ctx context.Context, from forge.Fork, branch, title, text string) (forge.Pull, error) {
	head := from.Owner + ":" + branch
	if from.Own {
		head = branch
	}
	var made Pull
	err := r.Ask(ctx, http.MethodPost, "/pulls", map[string]any{"title": title, "body": text, "head": head, "base": from.Branch}, &made)
	if s := forge.Status(err); s == http.StatusUnprocessableEntity || s == http.StatusConflict { // maybe it is open already
		for page := 1; page <= forge.MostPages; page++ {
			var some []Pull
			if r.Ask(ctx, http.MethodGet, fmt.Sprintf("/pulls?state=open&head=%s&per_page=100&limit=50&page=%d", url.QueryEscape(from.Owner+":"+branch), page), nil, &some) != nil || len(some) == 0 {
				break
			}
			for _, p := range some {
				if p.Head.Ref == branch && strings.EqualFold(cmp.Or(p.Head.User.Login, p.Head.Repo.Owner.Login), from.Owner) {
					return p.Is(), nil
				}
			}
		}
	}
	return made.Is(), err
}

func (r Repository) Pull(ctx context.Context, number int) (forge.Pull, error) {
	var said Pull
	err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/pulls/%d", number), nil, &said)
	return said.Is(), err
}

func (r Repository) Remark(ctx context.Context, number int, text string) error {
	_, err := r.Comment(ctx, number, text) // it numbers both together
	return err
}

func (r Repository) Own(ctx context.Context, branch string, page int) (all []forge.Pull, more bool, err error) {
	var its Repo
	if err := r.Ask(ctx, http.MethodGet, "", nil, &its); err != nil {
		return nil, false, err
	}
	at := fmt.Sprintf("/pulls?state=open&per_page=100&limit=50&page=%d", page)
	if branch != "" { // one of them does not know "head", and gives all of them
		at = fmt.Sprintf("/pulls?state=all&head=%s&per_page=100&limit=50&page=%d", url.QueryEscape(its.Owner.Login+":"+branch), page)
	}
	var some []Pull
	if err := r.Ask(ctx, http.MethodGet, at, nil, &some); err != nil {
		return nil, false, forge.UnlessGone(err)
	}
	for _, p := range some {
		if its.FullName != "" && strings.EqualFold(p.Head.Repo.FullName, its.FullName) {
			all = append(all, p.Is())
		}
	}
	return all, len(some) > 0, nil
}

// WorksAt are the pull requests of a list, the one that was changed last first.
func (r Repository) WorksAt(ctx context.Context, size int, query string, since time.Time) (all []forge.Work, err error) {
	said, err := forge.Every(size, func(page int) (some []Pull, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/pulls?state=all&%s&page=%d", query, page), nil, &some)
	}, func(some []Pull) bool { return some[len(some)-1].UpdatedAt.Before(since) })
	for _, p := range said {
		all = append(all, forge.Work{Number: p.Number, Title: p.Title, Text: p.Body, Branch: p.Head.Ref, Opened: p.CreatedAt, Updated: p.UpdatedAt, Merged: p.MergedAt, Author: p.User.Login})
	}
	return all, err
}

// Review is one of a pull request. It says for which commit it is.
type Review struct {
	User      User      `json:"user"`
	State     string    `json:"state"`
	Body      string    `json:"body"`
	Commit    string    `json:"commit_id"`
	At        time.Time `json:"submitted_at"`
	Place     string    `json:"author_association"` // what its author is in the repository, in one of the forms
	Official  bool      `json:"official"`           // by the rule of the branch it counts, in the other
	Dismissed bool      `json:"dismissed"`          // there too. The first form has a state for it
}

// ReviewsAt are those of a pull request, the oldest first. size is as for forge.Every, and counts says whether the word of
// its author counts there.
func (r Repository) ReviewsAt(ctx context.Context, number, size int, many string, counts func(Review) bool) (all []forge.Review, err error) {
	said, err := forge.Every(size, func(page int) (some []Review, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/pulls/%d/reviews?%s&page=%d", number, many, page), nil, &some)
	}, nil)
	for _, v := range said {
		is := forge.Review{By: v.User.Login, Over: v.Dismissed || v.State == "DISMISSED", Counts: counts(v), Commit: v.Commit, Text: v.Body, At: v.At}
		switch v.State {
		case "APPROVED":
			is.Says, is.Passed = true, true
		case "CHANGES_REQUESTED", "REQUEST_CHANGES", "DISMISSED":
			is.Says = true
		}
		all = append(all, is)
	}
	return all, err
}

// ─── its files ───────────────────────────────────────────────────

func (r Repository) Text(ctx context.Context, path, branch string) ([]byte, string, bool, error) {
	at := "/contents/" + forge.InPath(path)
	if branch != "" {
		at += "?ref=" + url.QueryEscape(branch)
	}
	var is struct {
		forge.Content
		SHA string `json:"sha"`
	}
	if err := r.Ask(ctx, http.MethodGet, at, nil, &is); err != nil {
		return nil, "", false, forge.UnlessGone(err)
	}
	text, err := is.Bytes()
	return text, is.SHA, err == nil, err
}

func (r Repository) Lies(ctx context.Context, path string) (id, link string, err error) {
	var said json.RawMessage
	if err := r.Ask(ctx, http.MethodGet, "/contents/"+forge.InPath(path), nil, &said); err != nil {
		return "", "", forge.UnlessGone(err)
	}
	if bytes.HasPrefix(bytes.TrimSpace(said), []byte("[")) {
		return forge.Folder, "", nil
	}
	var is struct {
		SHA  string `json:"sha"`
		HTML string `json:"html_url"`
	}
	err = json.Unmarshal(said, &is)
	return cmp.Or(is.SHA, forge.Folder), is.HTML, err
}

// Puts writes a file with this method: one that is there already is always a PUT.
func (r Repository) Puts(ctx context.Context, method string, f forge.File, content []byte, message string) (string, error) {
	say := map[string]any{"message": message, "content": base64.StdEncoding.EncodeToString(content)}
	if f.Branch != "" {
		say["branch"] = f.Branch
	}
	if f.ID != "" {
		say["sha"] = f.ID
	}
	var made struct {
		Content struct {
			HTML string `json:"html_url"`
		} `json:"content"`
	}
	err := r.Ask(ctx, method, "/contents/"+forge.InPath(f.Path), say, &made)
	return made.Content.HTML, err
}

func (r Repository) Remove(ctx context.Context, f forge.File, message string) error {
	return r.Ask(ctx, http.MethodDelete, "/contents/"+forge.InPath(f.Path), map[string]any{"message": message, "sha": f.ID}, nil)
}

// TreeAt is what lies at a commit.
func (r Repository) TreeAt(ctx context.Context, of string) (some []forge.File, more bool, err error) {
	var its struct {
		Tree []struct{ Path, Type, SHA string } `json:"tree"`
		More bool                               `json:"truncated"`
	}
	err = r.Ask(ctx, http.MethodGet, "/git/trees/"+of, nil, &its)
	for _, f := range its.Tree {
		if f.Type == "blob" {
			some = append(some, forge.File{Path: f.Path, ID: f.SHA})
		}
	}
	return some, its.More && len(its.Tree) > 0, forge.UnlessEmpty(err)
}

// Messages has the same path for all of them. An empty repository answers 409 at one of them.
func (r Repository) Messages(ctx context.Context, branch string) ([]string, error) {
	at := "/commits?per_page=100&limit=50"
	if branch != "" {
		at += "&sha=" + url.QueryEscape(branch)
	}
	var some []struct {
		Commit struct {
			Message string `json:"message"`
		} `json:"commit"`
	}
	if err := r.Ask(ctx, http.MethodGet, at, nil, &some); err != nil {
		return nil, forge.UnlessEmpty(err)
	}
	var all []string
	for _, c := range some {
		all = append(all, c.Commit.Message)
	}
	return all, nil
}

func (r Repository) Public(ctx context.Context) (bool, error) {
	var its struct {
		Private    bool   `json:"private"`
		Visibility string `json:"visibility"`
		Internal   bool   `json:"internal"` // all who have an account there see it
	}
	err := r.Ask(ctx, http.MethodGet, "", nil, &its)
	return !its.Private || its.Internal || its.Visibility != "" && its.Visibility != "private", err
}

func (r Repository) Mark(ctx context.Context, commit string, m forge.Mark) error {
	return r.Ask(ctx, http.MethodPost, "/statuses/"+commit, map[string]any{"state": m.State, "context": m.Name, "description": m.Words}, nil)
}
