// Package gitlab is how a GitLab answers, for Agenity. https://docs.gitlab.com/api/. What is a fact about it stands in
// connector.yaml beside this file.
package gitlab

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

//go:embed connector.yaml
var file []byte

func init() { forge.Register(file, service{}) }

type service struct{}

func (service) API(home string) string                      { return home + "/api/v4" }
func (service) In(api, path string) string                  { return api + "/projects/" + url.PathEscape(path) }
func (service) Repository(at forge.Server) forge.Repository { return repository{at} }

type user struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	PublicEmail string `json:"public_email"`
	CommitEmail string `json:"commit_email"`
	Avatar      string `json:"avatar_url"`
}

// Whose gives the address for commits that the person has chosen there, or the one that GitLab gives to people who do not
// want to publish theirs.
func (service) Whose(ctx context.Context, at forge.Server) (forge.Person, error) {
	var who user
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user", nil, &who); err != nil {
		return forge.Person{}, err
	}
	if who.Username == "" {
		return forge.Person{}, forge.ErrNoUser
	}
	is := forge.Person{Login: who.Username, Name: who.Name}
	api, err := url.Parse(at.API)
	if err != nil || who.ID == 0 {
		return is, nil
	}
	is.Address = fmt.Sprintf("%d-%s@users.noreply.%s", who.ID, who.Username, api.Hostname())
	// Without a choice of the person it is their private address.
	if e := who.CommitEmail; e != "" && (strings.Contains(strings.ToLower(e), "noreply") || e == who.PublicEmail || who.Email != "" && e != who.Email) {
		is.Address = e
	}
	return is, nil
}

// Repositories has the groups of the person too.
func (service) Repositories(ctx context.Context, at forge.Server) (me forge.Identity, all []forge.Org, err error) {
	var who user
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/user", nil, &who); err != nil {
		return me, nil, err
	}
	me = forge.Identity{Login: who.Username, DisplayName: who.Name, Email: who.Email, AvatarURL: who.Avatar}
	var groups []struct {
		Path   string `json:"path"`
		Avatar string `json:"avatar_url"`
	}
	if err := at.AskAt(ctx, http.MethodGet, at.API+"/groups?membership=true&per_page=100", nil, &groups); err != nil {
		return me, nil, err
	}
	owners := forge.OwnersWith(me)
	for _, g := range groups {
		owners.Add(g.Path, g.Avatar)
	}
	for page := 1; ; page++ {
		var some []struct {
			Path       string    `json:"path"`
			FullPath   string    `json:"path_with_namespace"`
			Branch     string    `json:"default_branch"`
			Visibility string    `json:"visibility"`
			HTTP       string    `json:"http_url_to_repo"`
			Updated    time.Time `json:"last_activity_at"`
			Namespace  struct {
				Path string `json:"path"`
			} `json:"namespace"`
		}
		if err := at.AskAt(ctx, http.MethodGet, fmt.Sprintf("%s/projects?membership=true&per_page=100&page=%d", at.API, page), nil, &some); err != nil {
			return me, nil, err
		}
		for _, p := range some {
			owners.Has(p.Namespace.Path, forge.Repo{Name: p.Path, FullName: p.FullPath, DefaultBranch: p.Branch, Visibility: p.Visibility, CloneURL: at.CloneAt(p.HTTP, p.FullPath), UpdatedAt: p.Updated})
		}
		if len(some) < 100 {
			return me, owners.List(), nil
		}
	}
}

func (service) Create(ctx context.Context, at forge.Server, name string, private bool) (forge.Repo, error) {
	var made struct {
		Path string `json:"path_with_namespace"`
		HTTP string `json:"http_url_to_repo"`
	}
	visibility := forge.Visibility(private)
	err := at.Makes(ctx, at.API+"/projects", map[string]any{"name": name, "path": name, "visibility": visibility, "initialize_with_readme": true}, &made)
	return forge.Repo{Name: name, FullName: made.Path, CloneURL: at.CloneAt(made.HTTP, made.Path), DefaultBranch: "main", Visibility: visibility}, err
}

// repository is a project there.
type repository struct{ forge.Server }

var _ forge.Repository = repository{}

// ─── its tickets ─────────────────────────────────────────────────
// https://docs.gitlab.com/api/issues/, https://docs.gitlab.com/api/notes/

type issue struct {
	IID         int        `json:"iid"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	State       string     `json:"state"`
	WebURL      string     `json:"web_url"`
	Author      user       `json:"author"`
	Assignees   []user     `json:"assignees"`
	Labels      []label    `json:"labels"`
	Notes       int        `json:"user_notes_count"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	ClosedAt    *time.Time `json:"closed_at"`

	Milestone *milestone `json:"milestone"`
}

// label is only a name, but in a list that was asked for with the colours.
type label struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

func (l *label) UnmarshalJSON(b []byte) error {
	if len(b) > 0 && b[0] == '"' {
		return json.Unmarshal(b, &l.Name)
	}
	type plain label
	return json.Unmarshal(b, (*plain)(l))
}

func (i issue) ticket() forge.Issue {
	to := forge.Issue{Number: i.IID, Title: i.Title, Text: i.Description, Closed: i.State == "closed", Author: i.Author.Username,
		URL: i.WebURL, Comments: i.Notes, Created: i.CreatedAt, Updated: i.UpdatedAt}
	for _, l := range i.Labels {
		to.Labels = append(to.Labels, forge.Label{Name: l.Name, Color: l.Color})
	}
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

func tickets(said []issue) (found []forge.Issue) {
	for _, i := range said {
		found = append(found, i.ticket())
	}
	return found
}

func (r repository) List(ctx context.Context, state string) ([]forge.Issue, bool, error) {
	if state == "open" {
		state = "opened"
	}
	return forge.Pages(100, func(page int) ([]forge.Issue, int, error) {
		var said []issue
		err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues?state=%s&with_labels_details=true&per_page=100&page=%d", state, page), nil, &said)
		return tickets(said), len(said), err
	})
}

func (r repository) Read(ctx context.Context, number int) (forge.Issue, error) {
	var said issue
	err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d", number), nil, &said)
	return said.ticket(), err
}

func (r repository) Comments(ctx context.Context, number, _ int) (comments []forge.Comment, err error) {
	for page := 1; page <= forge.MostComments/100; page++ { // the newest first
		var said []struct {
			ID        int64     `json:"id"`
			Body      string    `json:"body"`
			Author    user      `json:"author"`
			CreatedAt time.Time `json:"created_at"`
			System    bool      `json:"system"` // GitLab writes there that somebody gave a label
		}
		if err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d/notes?sort=desc&order_by=created_at&activity_filter=only_comments&per_page=100&page=%d", number, page), nil, &said); err != nil {
			return nil, err
		}
		for _, note := range said {
			if !note.System {
				comments = append(comments, forge.Comment{ID: note.ID, Author: note.Author.Username, Created: note.CreatedAt, Text: note.Body})
			}
		}
		if len(said) < 100 {
			break
		}
	}
	slices.Reverse(comments)
	return comments, nil
}

func (r repository) Create(ctx context.Context, title, text string) (forge.Issue, error) {
	var said issue
	err := r.Ask(ctx, http.MethodPost, "/issues", map[string]any{"title": title, "description": noCommand(text)}, &said)
	return said.ticket(), err
}

func (r repository) Change(ctx context.Context, number int, to forge.Change) (forge.Issue, error) {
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
			var found []user
			// https://docs.gitlab.com/api/users/
			if err := r.AskAt(ctx, http.MethodGet, r.API+"/users?username="+url.QueryEscape(*to.Assignee), nil, &found); err != nil {
				return forge.Issue{}, err
			}
			if len(found) == 0 {
				return forge.Issue{}, r.Nobody(*to.Assignee)
			}
			id = found[0].ID
		}
		send["assignee_ids"] = []int64{id}
	}
	if to.Epic != nil {
		send["milestone_id"] = *to.Epic // 0 for none
	}
	return r.put(ctx, number, send)
}

func (r repository) put(ctx context.Context, number int, send map[string]any) (forge.Issue, error) {
	var said issue
	err := r.Ask(ctx, http.MethodPut, fmt.Sprintf("/issues/%d", number), send, &said)
	return said.ticket(), err
}

func (r repository) Comment(ctx context.Context, number int, text string) (int64, error) {
	var said struct {
		ID int64 `json:"id"`
	}
	err := r.Ask(ctx, http.MethodPost, fmt.Sprintf("/issues/%d/notes", number), map[string]any{"body": noCommand(text)}, &said)
	return said.ID, err
}

// Relabel gives the new label and takes the old ones away in one request, so an issue is
// never in between. GitLab makes a label that is not there yet, and leaves out in
// silence what the account may not do.
func (r repository) Relabel(ctx context.Context, number int, gets forge.Label, loses func(forge.Label) bool) error {
	was, err := r.Read(ctx, number)
	if err != nil {
		return err
	}
	var leaves []string
	for _, l := range was.Labels {
		if loses(l) {
			leaves = append(leaves, l.Name)
		}
	}
	is := func(i forge.Issue) bool { return gets.Name == "" || has(i, gets.Name) }
	if is(was) && len(leaves) == 0 {
		return nil // it wants something to do
	}
	now, err := r.put(ctx, number, map[string]any{"add_labels": gets.Name, "remove_labels": strings.Join(leaves, ",")})
	if err == nil && (!is(now) || slices.ContainsFunc(now.Labels, loses)) {
		err = r.MayNot()
	}
	return err
}

func has(i forge.Issue, name string) bool {
	return slices.ContainsFunc(i.Labels, func(l forge.Label) bool { return strings.EqualFold(l.Name, name) })
}

func (r repository) Label(ctx context.Context, number int, l forge.Label) error {
	is, err := r.put(ctx, number, map[string]any{"add_labels": l.Name})
	if err == nil && !has(is, l.Name) {
		err = r.MayNot()
	}
	return err
}

func (r repository) Unlabel(ctx context.Context, number int, l forge.Label) error {
	is, err := r.put(ctx, number, map[string]any{"remove_labels": l.Name})
	if err == nil && has(is, l.Name) {
		err = r.MayNot()
	}
	return err
}

func (r repository) TicketsOff(ctx context.Context) (bool, error) {
	var is struct {
		Enabled *bool  `json:"issues_enabled"`
		Access  string `json:"issues_access_level"`
	}
	err := r.Ask(ctx, http.MethodGet, "", nil, &is)
	return is.Enabled != nil && !*is.Enabled || is.Access == "disabled", err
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

// milestone is one. The number of an issue is that of the project, but a milestone is given by the one that
// it has at the server. https://docs.gitlab.com/api/milestones/
type milestone struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	WebURL      string `json:"web_url"`
}

func (m milestone) epic() forge.Epic {
	return forge.Epic{Number: m.ID, Name: m.Title, Text: m.Description, Closed: m.State == "closed", URL: m.WebURL}
}

func (r repository) Epics(ctx context.Context) (all []forge.Epic, err error) {
	said, err := forge.Every(100, func(page int) (some []milestone, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/milestones?per_page=100&page=%d", page), nil, &some)
	}, nil)
	for _, m := range said {
		all = append(all, m.epic())
	}
	return all, err
}

func (r repository) WriteEpic(ctx context.Context, number int, to forge.EpicChange) (forge.Epic, error) {
	send := map[string]any{}
	if to.Name != nil {
		send["title"] = *to.Name
	}
	if to.Text != nil {
		send["description"] = *to.Text
	}
	if to.Closed != nil {
		send["state_event"] = "activate"
		if *to.Closed {
			send["state_event"] = "close"
		}
	}
	var said milestone
	how, path := http.MethodPost, "/milestones"
	if number != 0 {
		how, path = http.MethodPut, fmt.Sprintf("/milestones/%d", number)
	}
	err := r.Ask(ctx, how, path, send, &said)
	return said.epic(), err
}

// ─── what it remembers ───────────────────────────────────────────

func (r repository) Changed(ctx context.Context, since time.Time) ([]forge.Issue, error) {
	said, err := forge.Every(100, func(page int) (some []issue, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/issues?state=all&order_by=created_at&sort=asc&per_page=100&page=%d%s", page, forge.After("updated_after", since)), nil, &some)
	}, nil)
	return tickets(said), err
}

// Happened has nothing: of a GitLab only the present state is read.
func (r repository) Happened(context.Context, []int, time.Time) ([]forge.Event, error) {
	return nil, nil
}

func (r repository) About(context.Context, int, time.Time) ([]forge.Event, error) { return nil, nil }

func (r repository) Works(ctx context.Context, since time.Time) (all []forge.Work, err error) {
	said, err := forge.Every(100, func(page int) (some []pull, err error) {
		return some, r.Ask(ctx, http.MethodGet, fmt.Sprintf("/merge_requests?state=all&order_by=updated_at&sort=desc&per_page=100&page=%d%s", page, forge.After("updated_after", since)), nil, &some)
	}, nil)
	for _, p := range said {
		all = append(all, forge.Work{Number: p.IID, Title: p.Title, Text: p.Description, Branch: p.Branch, Opened: p.CreatedAt, Updated: p.UpdatedAt, Merged: p.MergedAt, Author: p.Author.Username})
	}
	return all, err
}

// ─── its merge requests ──────────────────────────────────────────

// project is one. https://docs.gitlab.com/api/projects/
type project struct {
	ID          int64  `json:"id"`
	WebURL      string `json:"web_url"`
	Branch      string `json:"default_branch"`
	Permissions struct {
		Project *access `json:"project_access"`
		Group   *access `json:"group_access"`
	} `json:"permissions"`
}

type access struct {
	Level int `json:"access_level"`
}

func (a *access) writes() bool { return a != nil && a.Level >= 30 } // a developer

func (r repository) Fork(ctx context.Context) (forge.Fork, error) {
	var its, mine project
	if err := r.Mine(ctx, &its); err != nil {
		return forge.Fork{}, err
	}
	if its.Permissions.Project.writes() || its.Permissions.Group.writes() {
		return forge.Fork{Repo: its.WebURL, Branch: its.Branch, Own: true, ID: its.ID}, nil
	}
	// https://docs.gitlab.com/api/project_forks/
	var some []project
	if err := r.Ask(ctx, http.MethodGet, "/forks?owned=true", nil, &some); err != nil {
		return forge.Fork{}, err
	}
	var err error
	if len(some) > 0 {
		mine = some[0]
	} else {
		err = r.Ask(ctx, http.MethodPost, "/fork", map[string]any{}, &mine)
	}
	return forge.Fork{Repo: mine.WebURL, Branch: its.Branch, ID: mine.ID}, err
}

// pull is a merge request. https://docs.gitlab.com/api/merge_requests/
type pull struct {
	IID         int        `json:"iid"`
	WebURL      string     `json:"web_url"`
	State       string     `json:"state"`
	SHA         string     `json:"sha"`
	Target      string     `json:"target_branch"`
	Author      user       `json:"author"`
	From        int64      `json:"source_project_id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Branch      string     `json:"source_branch"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	MergedAt    *time.Time `json:"merged_at"`
	Files       string     `json:"changes_count"`
	Clash       bool       `json:"has_conflicts"`
}

func (p pull) is() forge.Pull {
	return forge.Pull{Number: p.IID, URL: p.WebURL, Commit: p.SHA, Into: p.Target, Branch: p.Branch, Author: p.Author.Username, Open: p.State == "opened", Merged: p.State == "merged", Title: p.Title, Files: p.Files, Clash: p.Clash}
}

func (r repository) Offer(ctx context.Context, from forge.Fork, branch, title, text string) (forge.Pull, error) {
	var its project
	if err := r.Mine(ctx, &its); err != nil {
		return forge.Pull{}, err
	}
	var made pull
	err := r.AskAt(ctx, http.MethodPost, fmt.Sprintf("%s/projects/%d/merge_requests", r.API, from.ID), map[string]any{
		"title": title, "description": noCommand(text), "source_branch": branch, "target_branch": from.Branch, "target_project_id": its.ID}, &made)
	if forge.Status(err) == http.StatusConflict { // it is open already
		var some []pull
		if e := r.Ask(ctx, http.MethodGet, "/merge_requests?state=opened&per_page=100&source_branch="+url.QueryEscape(branch), nil, &some); e != nil {
			return forge.Pull{}, e
		}
		if at := slices.IndexFunc(some, func(p pull) bool { return p.From == from.ID }); at >= 0 {
			return some[at].is(), nil
		}
	}
	return made.is(), err
}

func (r repository) Pull(ctx context.Context, number int) (forge.Pull, error) {
	var said pull
	err := r.Ask(ctx, http.MethodGet, fmt.Sprintf("/merge_requests/%d", number), nil, &said)
	return said.is(), err
}

func (r repository) Merge(ctx context.Context, number int, commit string) error {
	return r.Ask(ctx, http.MethodPut, fmt.Sprintf("/merge_requests/%d/merge", number), map[string]any{"sha": commit}, nil)
}

func (r repository) Remark(ctx context.Context, number int, text string) error {
	return r.Ask(ctx, http.MethodPost, fmt.Sprintf("/merge_requests/%d/notes", number), map[string]any{"body": noCommand(text)}, nil)
}

func (r repository) Own(ctx context.Context, branch string, page int) (all []forge.Pull, more bool, err error) {
	var its project
	if err := r.Ask(ctx, http.MethodGet, "", nil, &its); err != nil {
		return nil, false, err
	}
	at := fmt.Sprintf("/merge_requests?state=opened&per_page=100&page=%d", page)
	if branch != "" {
		at = fmt.Sprintf("/merge_requests?state=all&source_branch=%s&per_page=100&page=%d", url.QueryEscape(branch), page)
	}
	var some []pull
	if err := r.Ask(ctx, http.MethodGet, at, nil, &some); err != nil {
		return nil, false, forge.UnlessGone(err)
	}
	for _, p := range some {
		if p.From == its.ID {
			all = append(all, p.is())
		}
	}
	return all, len(some) > 0, nil
}

// ─── its branches and files ──────────────────────────────────────

func (r repository) mainOf(ctx context.Context) (branch, web string, err error) {
	var its project
	err = r.Ask(ctx, http.MethodGet, "", nil, &its)
	return cmp.Or(its.Branch, "main"), its.WebURL, err
}

func branchAt(name string) string { return "/repository/branches/" + url.PathEscape(name) }

// https://docs.gitlab.com/api/branches/
func (r repository) Branch(ctx context.Context, name string) error {
	main, _, err := r.mainOf(ctx)
	if err != nil {
		return err
	}
	err = r.Ask(ctx, http.MethodPost, "/repository/branches", map[string]any{"branch": name, "ref": main}, &struct{}{})
	if forge.Status(err) == http.StatusBadRequest && r.Ask(ctx, http.MethodGet, branchAt(name), nil, &struct{}{}) == nil {
		return nil // it is there
	}
	return err
}

func (r repository) HasBranch(ctx context.Context, name string) (bool, error) {
	return r.There(ctx, branchAt(name))
}

// https://docs.gitlab.com/api/commits/
func (r repository) Messages(ctx context.Context, branch string) ([]string, error) {
	at := "/repository/commits?per_page=100"
	if branch != "" {
		at += "&ref_name=" + url.QueryEscape(branch)
	}
	var some []struct {
		Message string `json:"message"`
	}
	if err := r.Ask(ctx, http.MethodGet, at, nil, &some); err != nil {
		return nil, forge.UnlessGone(err)
	}
	var all []string
	for _, c := range some {
		all = append(all, c.Message)
	}
	return all, nil
}

// https://docs.gitlab.com/api/repository_files/
func fileAt(path string) string { return "/repository/files/" + url.PathEscape(path) }

func (r repository) Lies(ctx context.Context, path string) (id, link string, err error) {
	branch, web, err := r.mainOf(ctx)
	if err != nil {
		return "", "", err
	}
	var is struct {
		ID string `json:"blob_id"`
	}
	if err := r.Ask(ctx, http.MethodGet, fileAt(path)+"?ref="+url.QueryEscape(branch), nil, &is); err != nil {
		return "", "", forge.UnlessGone(err)
	}
	return cmp.Or(is.ID, forge.Folder), pageOf(web, branch, path), nil
}

func pageOf(web, branch, path string) string {
	if web == "" {
		return ""
	}
	return web + "/-/blob/" + forge.InPath(branch) + "/" + forge.InPath(path)
}

func (r repository) Text(ctx context.Context, path, branch string) ([]byte, string, bool, error) {
	if branch == "" {
		main, _, err := r.mainOf(ctx)
		if err != nil {
			return nil, "", false, err
		}
		branch = main
	}
	var is struct {
		forge.Content
		ID string `json:"blob_id"`
	}
	if err := r.Ask(ctx, http.MethodGet, fileAt(path)+"?ref="+url.QueryEscape(branch), nil, &is); err != nil {
		return nil, "", false, forge.UnlessGone(err)
	}
	text, err := is.Bytes()
	return text, is.ID, err == nil, err
}

func (r repository) Write(ctx context.Context, f forge.File, content []byte, message string) (link string, err error) {
	if f.Branch == "" {
		main, web, err := r.mainOf(ctx)
		if err != nil {
			return "", err
		}
		f.Branch, link = main, pageOf(web, main, f.Path)
	}
	method := http.MethodPut
	if f.ID == "" {
		method = http.MethodPost
	}
	return link, r.Ask(ctx, method, fileAt(f.Path), map[string]any{
		"branch": f.Branch, "encoding": "base64", "content": base64.StdEncoding.EncodeToString(content), "commit_message": message,
	}, &struct{}{})
}

func (r repository) Remove(ctx context.Context, f forge.File, message string) error {
	main, _, err := r.mainOf(ctx)
	if err != nil {
		return err
	}
	return r.Ask(ctx, http.MethodDelete, fileAt(f.Path), map[string]any{"branch": main, "commit_message": message}, nil)
}

// https://docs.gitlab.com/api/repositories/
func (r repository) Tree(ctx context.Context, page int) (files []forge.File, more bool, err error) {
	var some []struct{ Path, Type, ID string }
	err = r.Ask(ctx, http.MethodGet, fmt.Sprintf("/repository/tree?recursive=true&per_page=100&page=%d", page), nil, &some)
	for _, f := range some {
		if f.Type == "blob" {
			files = append(files, forge.File{Path: f.Path, ID: f.ID})
		}
	}
	return files, len(some) > 0, forge.UnlessEmpty(err)
}

func (r repository) Public(ctx context.Context) (bool, error) {
	var its struct {
		Visibility string `json:"visibility"`
	}
	err := r.Ask(ctx, http.MethodGet, "", nil, &its)
	return its.Visibility != "private", err
}

// Mark: a status is that of a job there, and has other words.
// https://docs.gitlab.com/api/commits/#set-commit-pipeline-status
func (r repository) Mark(ctx context.Context, commit string, m forge.Mark) error {
	state := cmp.Or(map[string]string{"failure": "failed", "error": "canceled"}[m.State], m.State)
	return r.Ask(ctx, http.MethodPost, "/statuses/"+commit, map[string]any{"state": state, "name": m.Name, "description": m.Words}, nil)
}
