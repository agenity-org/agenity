// Package gitea is how a Gitea or a Forgejo answers, for Agenity. Much of it is as in internal/forge/hub, but a label has a
// number, and a page has as many issues as the server likes. https://gitea.com/swagger.v1.json,
// https://codeberg.org/swagger.v1.json. What is a fact about it stands in connector.yaml beside this file.
package gitea

import (
	"cmp"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/agenity-org/agenity/connectors/gitea/server"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/forge/hub"
	"github.com/agenity-org/agenity/internal/gitserver"
)

//go:embed connector.yaml
var file []byte

func init() {
	forge.Register(file, service{})
	gitserver.Bring(file, func(in gitserver.In) gitserver.Server { return server.New(in) })
}

type service struct{}

func (service) API(home string) string     { return home + "/api/v1" }
func (service) In(api, path string) string { return hub.In(api, path) }

func (service) Repository(at forge.Server) forge.Repository {
	return repository{hub.Repository{Server: at}}
}

// Whose gives the address that the server gives to people who do not want to publish theirs. Asked by the person, it tells
// their private address; asked by anybody, the one that others may see.
func (service) Whose(ctx context.Context, at forge.Server) (forge.Person, error) {
	var who struct {
		Login    string `json:"login"`
		FullName string `json:"full_name"`
	}
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user", nil, &who); err != nil {
		return forge.Person{}, err
	}
	if who.Login == "" {
		return forge.Person{}, forge.ErrNoUser
	}
	is := forge.Person{Login: who.Login, Name: who.FullName}
	if api, err := url.Parse(at.API); err == nil {
		is.Address = who.Login + "@noreply." + api.Hostname()
	}
	var seen struct{ Email string }
	_ = at.Anybody.AskAt(ctx, http.MethodGet, at.API+"/users/"+url.PathEscape(who.Login), nil, &seen)
	if strings.Contains(strings.ToLower(seen.Email), "noreply") {
		is.Address = seen.Email
	}
	return is, nil
}

// Repositories has the organizations of the person, not all of the server. A token that may not read them still lists their
// repositories.
func (service) Repositories(ctx context.Context, at forge.Server) (me forge.Identity, all []forge.Org, err error) {
	var who struct {
		ID       int64  `json:"id"`
		Login    string `json:"login"`
		FullName string `json:"full_name"`
		Email    string `json:"email"`
		Avatar   string `json:"avatar_url"`
	}
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user", nil, &who); err != nil {
		return me, nil, err
	}
	me = forge.Identity{Login: who.Login, DisplayName: who.FullName, Email: who.Email, AvatarURL: who.Avatar}
	var orgs []struct {
		Name   string `json:"username"`
		Avatar string `json:"avatar_url"`
	}
	var refused *forge.HTTPError
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user/orgs", nil, &orgs); err != nil && !errors.As(err, &refused) {
		return me, nil, err
	}
	owners := forge.OwnersWith(me)
	for _, o := range orgs {
		owners.Add(o.Name, o.Avatar)
	}
	for page := 1; ; page++ {
		var said struct {
			Data []struct {
				Name     string    `json:"name"`
				FullName string    `json:"full_name"`
				Branch   string    `json:"default_branch"`
				Private  bool      `json:"private"`
				CloneURL string    `json:"clone_url"`
				Updated  time.Time `json:"updated_at"`
				Owner    hub.User  `json:"owner"`
			} `json:"data"`
		}
		if err := at.AskAt(ctx, http.MethodGet, fmt.Sprintf("%s/repos/search?uid=%d&limit=50&page=%d", at.API, who.ID, page), nil, &said); err != nil {
			return me, nil, err
		}
		for _, r := range said.Data {
			owners.Has(r.Owner.Login, forge.Repo{Name: r.Name, FullName: r.FullName, DefaultBranch: r.Branch, Visibility: forge.Visibility(r.Private),
				CloneURL: at.CloneAt(r.CloneURL, r.FullName), UpdatedAt: r.Updated})
		}
		if len(said.Data) < 50 {
			return me, owners.List(), nil
		}
	}
}

func (service) Create(ctx context.Context, at forge.Server, name string, private bool) (forge.Repo, error) {
	made, err := hub.Creates(ctx, at, name, private, map[string]any{"name": name, "private": private, "auto_init": true, "default_branch": "main"})
	made.CloneURL = at.CloneAt(made.CloneURL, made.FullName)
	return made, err
}

type repository struct{ hub.Repository }

var (
	_ forge.Repository = repository{}
	_ forge.Reviewed   = repository{}
	_ forge.Keeper     = repository{}
	_ forge.EpicPages  = repository{}
)

// ─── its tickets ─────────────────────────────────────────────────

func (r repository) List(ctx context.Context, state string) ([]forge.Issue, bool, error) {
	return forge.Pages(0, func(page int) ([]forge.Issue, int, error) {
		return r.Page(ctx, fmt.Sprintf("/issues?type=issues&state=%s&limit=50&page=%d", state, page))
	})
}

func (r repository) Comments(ctx context.Context, number, _ int) ([]forge.Comment, error) {
	all, err := r.CommentsAt(ctx, fmt.Sprintf("/issues/%d/comments", number))
	return all[max(0, len(all)-forge.MostComments):], err
}

func (r repository) Change(ctx context.Context, number int, to forge.Change) (forge.Issue, error) {
	send := hub.Changed(to) // it takes the epic 0 for none
	switch {
	case to.Assignee == nil:
	case *to.Assignee == "":
		send["assignee"] = "" // it takes an empty list for none given
	default: // of a name that it does not know it says 500 and no more
		var may []hub.User
		if err := r.Ask(ctx, http.MethodGet, "/assignees", nil, &may); err != nil {
			return forge.Issue{}, err
		}
		if !slices.ContainsFunc(may, func(u hub.User) bool { return strings.EqualFold(u.Login, *to.Assignee) }) {
			return forge.Issue{}, r.Nobody(*to.Assignee)
		}
	}
	return r.Sends(ctx, number, send)
}

func labelsOf(number int) string { return fmt.Sprintf("/issues/%d/labels", number) }

func (r repository) Relabel(ctx context.Context, number int, gets forge.Label, loses func(forge.Label) bool) error {
	var said []hub.Label // those of the issue then
	var err error
	if gets.Name == "" {
		err = r.Ask(ctx, http.MethodGet, labelsOf(number), nil, &said)
	} else {
		err = r.gives(ctx, number, gets, &said)
	}
	for _, l := range hub.Labels(said) {
		if loses(l) {
			err = cmp.Or(err, r.Unlabel(ctx, number, l))
		}
	}
	return err
}

func (r repository) gives(ctx context.Context, number int, l forge.Label, out any) error {
	id, err := r.labelOf(ctx, l)
	if err != nil {
		return err
	}
	return r.Ask(ctx, http.MethodPost, labelsOf(number), map[string]any{"labels": []int64{id}}, out)
}

func (r repository) Label(ctx context.Context, number int, l forge.Label) error {
	return r.gives(ctx, number, l, nil)
}

func (r repository) Unlabel(ctx context.Context, number int, l forge.Label) error {
	if l.ID == 0 {
		id, err := r.numberOf(ctx, l.Name)
		if err != nil || id == 0 {
			return err
		}
		l.ID = id
	}
	return forge.UnlessGone(r.Ask(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", labelsOf(number), l.ID), nil, nil))
}

// making is held while a label is looked for and made, one lock for each repository.
// Two agents that move their first tickets at once would each make one of that name.
var making sync.Map

// labelOf finds the number of a label in the repository, and makes the label when it is not there.
func (r repository) labelOf(ctx context.Context, l forge.Label) (int64, error) {
	lock, _ := making.LoadOrStore(r.Repo, &sync.Mutex{})
	lock.(*sync.Mutex).Lock()
	defer lock.(*sync.Mutex).Unlock()
	if id, err := r.numberOf(ctx, l.Name); err != nil || id != 0 {
		return id, err
	}
	var made hub.Label
	err := r.Ask(ctx, http.MethodPost, "/labels", map[string]any{"name": l.Name, "color": "#" + l.Color}, &made)
	return made.ID, err
}

// numberOf is 0 when the repository has no such label.
func (r repository) numberOf(ctx context.Context, label string) (int64, error) {
	for page, before := 1, 0; page <= forge.MostPages; page++ {
		var some []hub.Label
		if err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/labels?limit=50&page=%d", page), nil, &some); err != nil {
			return 0, err
		}
		if i := slices.IndexFunc(some, func(l hub.Label) bool { return strings.EqualFold(l.Name, label) }); i >= 0 {
			return some[i].ID, nil
		}
		if len(some) == 0 || len(some) < before {
			break
		}
		before = len(some)
	}
	return 0, nil
}

// Epics have no number and no address there.
func (r repository) Epics(ctx context.Context) (all []forge.Epic, err error) {
	said, err := r.EpicsAt(ctx, 0, "/milestones?state=all&limit=50&page=%d")
	for _, m := range said {
		all = append(all, m.Epic(""))
	}
	return all, err
}

func (repository) EpicPage(ticket string, epic int) string { return hub.EpicPage(ticket, epic) }

// ─── what it remembers ───────────────────────────────────────────

func (r repository) Changed(ctx context.Context, since time.Time) ([]forge.Issue, error) {
	said, err := forge.Every(0, func(page int) (some []hub.Issue, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues?type=issues&state=all&limit=50&page=%d%s", page, forge.After("since", since)), nil, &some)
	}, nil)
	return hub.Tickets(said), err
}

const sideBySide = 4

// Happened asks for each ticket by itself, because it has no list for all of them.
func (r repository) Happened(ctx context.Context, tickets []int, since time.Time) ([]forge.Event, error) {
	found := make([][]forge.Event, len(tickets))
	all, ctx := errgroup.WithContext(ctx)
	all.SetLimit(sideBySide)
	for n, ticket := range tickets {
		all.Go(func() error {
			if ctx.Err() != nil {
				return ctx.Err() // another one was refused
			}
			tells, err := r.About(ctx, ticket, since)
			found[n] = tells
			return err
		})
	}
	err := all.Wait()
	return slices.Concat(found...), err
}

// entry is one of the timeline of an issue: a comment, or something that was done to it.
// Of a label the text says "1" when the issue got it, and nothing when it lost it.
type entry struct {
	ID        int64      `json:"id"`
	Type      string     `json:"type"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	Label     *hub.Label `json:"label"`
}

func (r repository) About(ctx context.Context, ticket int, since time.Time) (events []forge.Event, err error) {
	said, err := forge.Every(0, func(page int) (some []entry, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d/timeline?limit=50&page=%d%s", ticket, page, forge.After("since", since)), nil, &some)
	}, nil)
	for _, e := range said {
		is := forge.Event{ID: e.ID, Ticket: ticket, At: e.CreatedAt}
		switch {
		case e.Type == "label" && e.Label != nil:
			if is.What, is.Label = forge.Labeled, e.Label.Name; e.Body != "1" {
				is.What = forge.Unlabeled
			}
		case e.Type == "close":
			is.What = forge.Closed
		case e.Type == "reopen":
			is.What = forge.Reopened
		default:
			continue
		}
		events = append(events, is)
	}
	return events, err
}

func (r repository) Works(ctx context.Context, since time.Time) ([]forge.Work, error) {
	all, err := r.WorksAt(ctx, 0, "sort=recentupdate&limit=50", since)
	return all, forge.UnlessGone(err) // it says 404 for a project that has no commit yet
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
	err := r.Ask(ctx, http.MethodPost, "/forks", map[string]any{}, &mine)
	if forge.Status(err) == http.StatusConflict { // there is one
		var me hub.User
		if err := r.AskAt(ctx, http.MethodGet, r.API+"/user", nil, &me); err != nil {
			return forge.Fork{}, err
		}
		for page := 1; page <= forge.MostPages; page++ {
			var some []hub.Repo
			if err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/forks?limit=50&page=%d", page), nil, &some); err != nil {
				return forge.Fork{}, err
			}
			if at := slices.IndexFunc(some, func(f hub.Repo) bool { return strings.EqualFold(f.Owner.Login, me.Login) }); at >= 0 {
				mine, err = some[at], nil
				break
			}
			if len(some) == 0 {
				break
			}
		}
	}
	return forge.Fork{Repo: mine.HTMLURL, Branch: its.Branch, Owner: mine.Owner.Login}, err
}

func (r repository) Merge(ctx context.Context, number int, commit string) error {
	var its hub.Repo
	if err := r.Mine(ctx, &its); err != nil {
		return err
	}
	return r.Ask(ctx, http.MethodPost, fmt.Sprintf("/pulls/%d/merge", number), map[string]any{"Do": its.Way(), "head_commit_id": commit}, nil)
}

// A review there says whether it counts by the rule of the branch (PullReview).
func (r repository) Reviews(ctx context.Context, number int) ([]forge.Review, error) {
	return r.ReviewsAt(ctx, number, 0, "limit=50", func(v hub.Review) bool { return v.Official })
}

// ─── its branches and files ──────────────────────────────────────

func branchAt(name string) string { return "/branches/" + forge.InPath(name) }

func (r repository) Branch(ctx context.Context, name string) error {
	var its hub.Repo
	if err := r.Mine(ctx, &its); err != nil {
		return err
	}
	err := r.Ask(ctx, http.MethodPost, "/branches", map[string]any{"new_branch_name": name, "old_branch_name": its.Branch}, &struct{}{})
	if forge.Status(err) == http.StatusConflict {
		return nil // it is there
	}
	return err
}

func (r repository) HasBranch(ctx context.Context, name string) (bool, error) {
	return r.There(ctx, branchAt(name))
}

func (r repository) Tree(ctx context.Context, page int) ([]forge.File, bool, error) {
	var its hub.Repo
	if err := r.Mine(ctx, &its); err != nil {
		return nil, false, err
	}
	var newest struct {
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	if err := r.Ask(ctx, http.MethodGet, branchAt(its.Branch), nil, &newest); err != nil {
		return nil, false, forge.UnlessEmpty(err)
	}
	return r.TreeAt(ctx, fmt.Sprintf("%s?recursive=true&per_page=1000&page=%d", newest.Commit.ID, page))
}

// A new file is a POST there.
func (r repository) Write(ctx context.Context, f forge.File, content []byte, message string) (string, error) {
	method := http.MethodPut
	if f.ID == "" {
		method = http.MethodPost
	}
	return r.Puts(ctx, method, f, content, message)
}

// ─── the rule of its main branch ─────────────────────────────────

// rule is that of a branch, as far as it is needed here (BranchProtection).
type rule struct {
	Whitelist bool     `json:"enable_merge_whitelist"`
	Mergers   []string `json:"merge_whitelist_usernames"`
	Checks    bool     `json:"enable_status_check"`
	Contexts  []string `json:"status_check_contexts"`
}

func (r repository) Keep(ctx context.Context, branch, login, status string, others []string) error {
	var its struct {
		Closed bool   `json:"protected"`
		By     string `json:"effective_branch_protection_name"`
	}
	err := r.Ask(ctx, http.MethodGet, "/branches/"+url.PathEscape(branch), nil, &its)
	if forge.Status(err) == http.StatusNotFound { // nothing was pushed there yet
		return nil
	} else if err != nil {
		return err
	}
	if !its.Closed {
		if status == "" {
			return nil
		}
		// Pushing to it stays as it is: agents of today do that where nobody has closed it.
		return r.Ask(ctx, http.MethodPost, "/branch_protections", map[string]any{"rule_name": branch, "enable_push": true,
			"enable_merge_whitelist": true, "merge_whitelist_usernames": []string{login}, "enable_status_check": true, "status_check_contexts": []string{status}}, nil)
	}
	var is rule
	at := "/branch_protections/" + url.PathEscape(cmp.Or(its.By, branch))
	if err := r.Ask(ctx, http.MethodGet, at, nil, &is); err != nil {
		return err
	}
	lacks := map[string]any{}
	mergers := slices.DeleteFunc(slices.Clone(is.Mergers), func(name string) bool {
		return !is.Whitelist || slices.ContainsFunc(others, func(other string) bool { return strings.EqualFold(other, name) })
	})
	if !slices.ContainsFunc(mergers, func(name string) bool { return strings.EqualFold(name, login) }) {
		mergers = append(mergers, login)
	}
	if !is.Whitelist || !slices.Equal(mergers, is.Mergers) {
		lacks["enable_merge_whitelist"], lacks["merge_whitelist_usernames"] = true, mergers
	}
	if status != "" && !(is.Checks && slices.Contains(is.Contexts, status)) {
		if !is.Checks {
			is.Contexts = nil
		}
		lacks["enable_status_check"], lacks["status_check_contexts"] = true, append(is.Contexts, status)
	}
	if len(lacks) == 0 {
		return nil
	}
	return r.Ask(ctx, http.MethodPatch, at, lacks, nil)
}

func (r repository) Keeps(ctx context.Context, status string) (bool, error) {
	var its hub.Repo
	if err := r.Ask(ctx, http.MethodGet, "", nil, &its); err != nil {
		return false, err
	}
	var main rule
	if err := r.Ask(ctx, http.MethodGet, "/branches/"+url.PathEscape(its.Branch), nil, &main); err != nil {
		return false, forge.UnlessGone(err) // there is none yet
	}
	return main.Checks && slices.Contains(main.Contexts, status), nil
}

func (r repository) Marks(ctx context.Context, commit string) (all []forge.Mark, err error) {
	for page := 1; page <= forge.MostPages; page++ {
		var some []struct {
			ID      int64    `json:"id"`
			State   string   `json:"status"`
			Name    string   `json:"context"`
			Words   string   `json:"description"`
			Creator hub.User `json:"creator"`
		}
		if err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/commits/%s/statuses?limit=50&page=%d", commit, page), nil, &some); err != nil {
			return all, forge.UnlessGone(err)
		}
		if len(some) == 0 {
			break
		}
		for _, m := range some {
			all = append(all, forge.Mark{ID: m.ID, State: m.State, Name: m.Name, Words: m.Words, By: m.Creator.Login})
		}
	}
	return all, nil
}
