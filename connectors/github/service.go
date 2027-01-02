// Package github is how GitHub answers, for Agenity. What is a fact about it stands in connector.yaml beside this file.
package github

import (
	"cmp"
	"context"
	_ "embed"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/connectors/github/app"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/forge/gitapp"
	"github.com/agenity-org/agenity/internal/forge/hub"
)

//go:embed connector.yaml
var file []byte

func init() { forge.Register(file, service{}) }

type service struct{}

// Apps: a person connects an account there without a key of their own (docs/adr/0053).
func (service) Apps() gitapp.Service { return app.Service{} }

// API is that of github.com, of a server that a company runs itself, or of one that GitHub runs for a company.
func (service) API(home string) string {
	switch {
	case strings.HasSuffix(home, "://github.com"):
		return "https://api.github.com"
	case strings.HasSuffix(home, ".ghe.com"): // GitHub runs it for one company
		return strings.Replace(home, "://", "://api.", 1)
	}
	return home + "/api/v3"
}

func (service) In(api, path string) string { return hub.In(api, path) }

func (service) Repository(at forge.Server) forge.Repository {
	return repository{hub.Repository{Server: at}}
}

type user struct {
	ID     int64  `json:"id"`
	Login  string `json:"login"`
	Name   string `json:"name"`
	Email  string `json:"email"`
	Avatar string `json:"avatar_url"`
}

// Whose gives the address for commits that GitHub gives to people who do not want to publish theirs.
func (service) Whose(ctx context.Context, at forge.Server) (forge.Person, error) {
	var who user
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user", nil, &who); err != nil {
		return forge.Person{}, err
	}
	is := forge.Person{Login: who.Login, Name: who.Name}
	if api, err := url.Parse(at.API); err == nil && who.ID != 0 {
		is.Address = fmt.Sprintf("%d+%s@users.noreply.%s", who.ID, who.Login, strings.TrimPrefix(api.Hostname(), "api."))
	}
	return is, nil
}

// Repositories are those of the person, and those of others in which they work.
func (service) Repositories(ctx context.Context, at forge.Server) (me forge.Identity, all []forge.Org, err error) {
	var who user
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user", nil, &who); err != nil {
		return me, nil, err
	}
	me = forge.Identity{Login: who.Login, DisplayName: who.Name, Email: who.Email, AvatarURL: who.Avatar}
	var orgs []user
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user/orgs?per_page=100", nil, &orgs); err != nil {
		return me, nil, err
	}
	owners := forge.OwnersWith(me)
	for _, o := range orgs {
		owners.Add(o.Login, o.Avatar)
	}
	type repo struct {
		Name     string    `json:"name"`
		FullName string    `json:"full_name"`
		Branch   string    `json:"default_branch"`
		Private  bool      `json:"private"`
		CloneURL string    `json:"clone_url"`
		Updated  time.Time `json:"updated_at"`
		Owner    user      `json:"owner"`
	}
	for page := 1; ; page++ {
		var some []repo
		if err := at.AskAt(ctx, http.MethodGet, fmt.Sprintf("%s/user/repos?per_page=100&page=%d&affiliation=owner,collaborator,organization_member", at.API, page), nil, &some); err != nil {
			return me, nil, err
		}
		for _, r := range some {
			owners.Has(r.Owner.Login, forge.Repo{Name: r.Name, FullName: r.FullName, DefaultBranch: r.Branch, Visibility: forge.Visibility(r.Private), CloneURL: r.CloneURL, UpdatedAt: r.Updated})
		}
		if len(some) < 100 {
			return me, owners.List(), nil
		}
	}
}

func (service) Create(ctx context.Context, at forge.Server, name string, private bool) (forge.Repo, error) {
	return hub.Creates(ctx, at, name, private, map[string]any{"name": name, "private": private, "auto_init": true})
}

// repository is one. https://docs.github.com/en/rest/issues, .../pulls, .../repos
type repository struct{ hub.Repository }

var (
	_ forge.Repository = repository{}
	_ forge.Reviewed   = repository{}
	_ forge.Late       = repository{}
)

// ─── its tickets ─────────────────────────────────────────────────

func (r repository) List(ctx context.Context, state string) ([]forge.Issue, bool, error) {
	found, more, err := forge.Pages(100, func(page int) ([]forge.Issue, int, error) {
		return r.Page(ctx, fmt.Sprintf("/issues?state=%s&per_page=100&page=%d", state, page))
	})
	if err != nil {
		return found, more, err
	}
	for _, number := range r.Written() {
		now, err := r.Read(ctx, number)
		if err != nil {
			continue // the list has what there is to say about it
		}
		found = slices.DeleteFunc(found, func(i forge.Issue) bool { return i.Number == number })
		if state == "all" || now.Closed == (state == "closed") {
			found = append(found, now)
		}
	}
	slices.SortStableFunc(found, func(a, b forge.Issue) int { return b.Number - a.Number })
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

func (r repository) wrote(number int) {
	written.Lock()
	defer written.Unlock()
	if written.at[r.Repo] == nil {
		written.at[r.Repo] = map[int]time.Time{}
	}
	maps.DeleteFunc(written.at[r.Repo], old)
	written.at[r.Repo][number] = time.Now()
}

func old(_ int, when time.Time) bool { return time.Since(when) > listBehind }

func (r repository) Written() []int {
	written.Lock()
	defer written.Unlock()
	at := written.at[r.Repo]
	maps.DeleteFunc(at, old)
	numbers := slices.SortedFunc(maps.Keys(at), func(a, b int) int { return at[b].Compare(at[a]) })
	return numbers[:min(len(numbers), mostWritten)]
}

func (r repository) Comments(ctx context.Context, number, many int) (comments []forge.Comment, err error) {
	last := max(1, (many+99)/100) // the oldest come first
	for page := max(1, last-1); page <= last; page++ {
		some, err := r.CommentsAt(ctx, fmt.Sprintf("/issues/%d/comments?per_page=100&page=%d", number, page))
		if err != nil {
			return nil, err
		}
		comments = append(comments, some...)
	}
	return comments, nil
}

func (r repository) Create(ctx context.Context, title, text string) (forge.Issue, error) {
	made, err := r.Repository.Create(ctx, title, text)
	if err == nil {
		r.wrote(made.Number)
	}
	return made, err
}

func (r repository) Change(ctx context.Context, number int, to forge.Change) (forge.Issue, error) {
	send := hub.Changed(to)
	if to.Assignee != nil && *to.Assignee == "" {
		send["assignees"] = []string{}
	}
	if to.Epic != nil && *to.Epic == 0 {
		send["milestone"] = nil
	}
	is, err := r.Sends(ctx, number, send)
	if err == nil {
		r.wrote(number)
	}
	return is, err
}

func labelsOf(number int) string { return fmt.Sprintf("/issues/%d/labels", number) }

// Relabel: GitHub makes a label that is not there yet.
func (r repository) Relabel(ctx context.Context, number int, gets forge.Label, loses func(forge.Label) bool) error {
	r.wrote(number)      // also when it ends half way
	var said []hub.Label // those of the issue then
	var err error
	if gets.Name == "" {
		err = r.Ask(ctx, http.MethodGet, labelsOf(number)+"?per_page=100", nil, &said)
	} else {
		err = r.Ask(ctx, http.MethodPost, labelsOf(number), map[string]any{"labels": []string{gets.Name}}, &said)
	}
	for _, l := range hub.Labels(said) {
		if loses(l) {
			err = cmp.Or(err, r.Unlabel(ctx, number, l))
		}
	}
	return err
}

func (r repository) Label(ctx context.Context, number int, l forge.Label) error {
	r.wrote(number)
	return r.Ask(ctx, http.MethodPost, labelsOf(number), map[string]any{"labels": []string{l.Name}}, nil)
}

func (r repository) Unlabel(ctx context.Context, number int, l forge.Label) error {
	return forge.UnlessGone(r.Ask(ctx, http.MethodDelete, labelsOf(number)+"/"+url.PathEscape(l.Name), nil, nil))
}

func (r repository) Epics(ctx context.Context) (all []forge.Epic, err error) {
	said, err := r.EpicsAt(ctx, 100, "/milestones?state=all&per_page=100&page=%d")
	for _, m := range said {
		all = append(all, m.Epic(""))
	}
	return all, err
}

// ─── what it remembers ───────────────────────────────────────────

func (r repository) Changed(ctx context.Context, since time.Time) ([]forge.Issue, error) {
	said, err := forge.Every(100, func(page int) (some []hub.Issue, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues?state=all&sort=created&direction=asc&per_page=100&page=%d%s", page, forge.After("since", since)), nil, &some)
	}, nil)
	return hub.Tickets(said), err
}

// event is one of a repository. https://docs.github.com/en/rest/issues/events
type event struct {
	ID        int64     `json:"id"`
	Event     string    `json:"event"`
	CreatedAt time.Time `json:"created_at"`
	Label     hub.Label `json:"label"`
	Reason    string    `json:"state_reason"`
	Issue     hub.Issue `json:"issue"`
}

// of is what it says of a ticket. Its words are those of forge.
func (e event) of(ticket int) forge.Event {
	return forge.Event{ID: e.ID, Ticket: ticket, At: e.CreatedAt, What: e.Event, Label: e.Label.Name, Why: e.Reason, Dropped: hub.Dropped(e.Reason)}
}

func (r repository) Happened(ctx context.Context, _ []int, since time.Time) (events []forge.Event, err error) {
	said, err := forge.Every(100, func(page int) (some []event, err error) { // the newest first
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues/events?per_page=100&page=%d", page), nil, &some)
	}, func(some []event) bool { return some[len(some)-1].CreatedAt.Before(since) })
	for _, e := range said {
		if e.Issue.IsIssue() {
			e.Reason = cmp.Or(e.Reason, e.Issue.Ticket().Why) // the event itself does not always say it
			events = append(events, e.of(e.Issue.Number))
		}
	}
	return events, err
}

func (r repository) About(ctx context.Context, ticket int, since time.Time) (events []forge.Event, err error) {
	said, err := forge.Every(100, func(page int) (some []event, err error) { // the oldest first
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d/events?per_page=100&page=%d", ticket, page), nil, &some)
	}, nil)
	for _, e := range said {
		if !e.CreatedAt.Before(since) {
			events = append(events, e.of(ticket))
		}
	}
	return events, err
}

func (r repository) Works(ctx context.Context, since time.Time) ([]forge.Work, error) {
	return r.WorksAt(ctx, 100, "sort=updated&direction=desc&per_page=100", since)
}

// ─── its pull requests ───────────────────────────────────────────

func (r repository) Fork(ctx context.Context) (forge.Fork, error) {
	var its, mine hub.Repo
	if err := r.Mine(ctx, &its); err != nil {
		return forge.Fork{}, err
	}
	if its.Permissions.Push {
		return forge.Fork{Repo: its.HTMLURL, Branch: its.Branch, Own: true, Owner: its.Owner.Login}, nil
	}
	// The one that is there already comes back.
	// https://docs.github.com/en/rest/repos/forks
	err := r.Ask(ctx, http.MethodPost, "/forks", map[string]any{}, &mine)
	return forge.Fork{Repo: mine.HTMLURL, Branch: its.Branch, Owner: mine.Owner.Login}, err
}

func (r repository) Merge(ctx context.Context, number int, commit string) error {
	var its hub.Repo
	if err := r.Mine(ctx, &its); err != nil {
		return err
	}
	return r.Ask(ctx, http.MethodPut, fmt.Sprintf("/pulls/%d/merge", number), map[string]any{"sha": commit, "merge_method": its.Way()}, nil)
}

// https://docs.github.com/en/rest/pulls/reviews
func (r repository) Reviews(ctx context.Context, number int) ([]forge.Review, error) {
	return r.ReviewsAt(ctx, number, 100, "per_page=100", func(v hub.Review) bool {
		return slices.Contains([]string{"OWNER", "MEMBER", "COLLABORATOR"}, v.Place)
	})
}

// ─── its branches and files ──────────────────────────────────────

// newest is the newest commit of a branch. https://docs.github.com/en/rest/git/refs
func (r repository) newest(ctx context.Context, branch string) (string, error) {
	var is struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	err := r.Ask(ctx, http.MethodGet, "/git/ref/heads/"+forge.InPath(branch), nil, &is)
	return is.Object.SHA, err
}

func (r repository) Branch(ctx context.Context, name string) error {
	var its hub.Repo
	if err := r.Mine(ctx, &its); err != nil {
		return err
	}
	if _, err := r.newest(ctx, name); err == nil {
		return nil
	}
	commit, err := r.newest(ctx, its.Branch)
	if err != nil {
		return err
	}
	return r.Ask(ctx, http.MethodPost, "/git/refs", map[string]any{"ref": "refs/heads/" + name, "sha": commit}, &struct{}{})
}

func (r repository) HasBranch(ctx context.Context, name string) (bool, error) {
	_, err := r.newest(ctx, name)
	return err == nil, forge.UnlessGone(err)
}

// https://docs.github.com/en/rest/git/trees: all of it comes at once, or as much as it gives.
func (r repository) Tree(ctx context.Context, _ int) ([]forge.File, bool, error) {
	var its hub.Repo
	if err := r.Mine(ctx, &its); err != nil {
		return nil, false, err
	}
	commit, err := r.newest(ctx, its.Branch)
	if err != nil {
		return nil, false, forge.UnlessEmpty(err)
	}
	some, _, err := r.TreeAt(ctx, commit+"?recursive=1")
	return some, false, err
}

// https://docs.github.com/en/rest/repos/contents
func (r repository) Write(ctx context.Context, f forge.File, content []byte, message string) (string, error) {
	return r.Puts(ctx, http.MethodPut, f, content, message)
}
