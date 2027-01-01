package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
)

// Free is the label of a ticket that somebody else may take: a member of the project, with
// agents of their own.
const Free = "free-to-take"

var free = Column{Label: Free, color: "7a5cff"}

// Pull is a pull request; GitLab calls it a merge request.
type Pull struct {
	Number int    `json:"number"`
	URL    string `json:"url"`
	Commit string `json:"commit"` // its newest one
	Into   string `json:"into"`   // the branch
	Branch string `json:"-"`      // from which it comes
	Author string `json:"author"`
	Open   bool   `json:"open"`
	Merged bool   `json:"merged"`
	Title  string `json:"title"`
	Clash  bool   `json:"-"` // the server says that it cannot be merged as it is: both sides have changed the same lines. A Gitea says so too while it looks

	Files   string `json:"files,omitempty"` // how many it changes, "" when the server does not say it; a GitLab says "1000+"
	Added   *int   `json:"added,omitempty"` // lines
	Removed *int   `json:"removed,omitempty"`
}

// Fork is where somebody works who may not write to the repository.
type Fork struct {
	Repo   string // its address, to push to
	Branch string // of the repository, into which the work goes
	Own    bool   // it is the repository itself: the account may write there

	owner string // GitHub, Gitea
	id    int64  // GitLab
}

// pulls is what each kind of Git server does in its own way.
type pulls interface {
	// free gives an issue the label Free, or takes it away.
	free(ctx context.Context, number int, is bool) error
	fork(ctx context.Context) (Fork, error)
	// offer opens a pull request, or returns the one that is open for this branch already.
	offer(ctx context.Context, from Fork, branch, title, text string) (Pull, error)
	pull(ctx context.Context, number int) (Pull, error)
	// merge does it only when the pull request still ends with this commit.
	merge(ctx context.Context, number int, commit string) error
	remark(ctx context.Context, number int, text string) error
}

var _, _, _ pulls = github{}, gitlab{}, gitea{}

func (b *Board) pulls() pulls { return b.issues.(pulls) }

// Free says that others may take the issue, or that they may not any more.
func (b *Board) Free(ctx context.Context, number int, is bool) error {
	return b.explain(ctx, b.pulls().free(ctx, number, is), number, true)
}

// Fork is where the connected account can push its work, made when there is none.
func (b *Board) Fork(ctx context.Context) (Fork, error) {
	f, err := b.pulls().fork(ctx)
	return f, b.explainPull(err, "make a copy (fork) of this repository")
}

// Offer opens a pull request with a branch of the fork. A second time it returns the same one.
func (b *Board) Offer(ctx context.Context, from Fork, branch, title, text string) (Pull, error) {
	p, err := b.pulls().offer(ctx, from, branch, title, text)
	if s := status(err); slices.Contains([]int{http.StatusUnprocessableEntity, http.StatusBadRequest, http.StatusNotFound}, s) {
		fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
		return p, Refusal{http.StatusUnprocessableEntity, fmt.Sprintf("%s did not open a pull request for the branch “%s”. Is it pushed to %s, and does it have a commit that the project has not?", b.at.name, branch, from.Repo)}
	}
	return p, b.explainPull(err, "open a pull request there")
}

// Pull reads a pull request.
func (b *Board) Pull(ctx context.Context, number int) (Pull, error) {
	p, err := b.pulls().pull(ctx, number)
	if status(err) == http.StatusNotFound {
		return p, Refusal{http.StatusNotFound, fmt.Sprintf("There is no pull request #%d in this repository.", number)}
	}
	return p, b.explainPull(err, "see the pull requests there")
}

// Merge takes the work of a pull request over, as it was at this commit. A pull request that
// has another one by now is refused, and at the built-in Git server one that is not good.
func (b *Board) Merge(ctx context.Context, number int, commit string) error {
	at := b
	if no := b.noJudge(); no != "" {
		return Refusal{http.StatusUnprocessableEntity, no}
	} else if judge := b.judge(); judge != nil {
		if err := judge.good(ctx, number, commit); err != nil {
			return err
		}
		at = judge
	}
	err := at.pulls().merge(ctx, number, commit)
	for n := 0; n < 15 && notYet(err); n++ { // after that it has looked, and a Gitea says the same of a clash
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
			err = at.pulls().merge(ctx, number, commit)
		}
	}
	switch status(err) {
	case http.StatusConflict, http.StatusMethodNotAllowed, http.StatusUnprocessableEntity, http.StatusNotAcceptable:
		if is, no := b.pulls().pull(ctx, number); no == nil && is.Clash && is.Open && is.Commit == commit {
			return Refusal{http.StatusConflict, clash(is)}
		}
	}
	switch status(err) {
	case http.StatusConflict:
		return Refusal{http.StatusConflict, fmt.Sprintf("Pull request #%d has other commits by now, or it does not fit to the newest state of the project. Look at it again.", number)}
	case http.StatusMethodNotAllowed, http.StatusUnprocessableEntity, http.StatusNotAcceptable:
		fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
		return Refusal{http.StatusConflict, fmt.Sprintf("%s does not merge pull request #%d now: it does not fit to the newest state of the project, or a check or a review is still missing.", b.at.name, number)}
	}
	return b.explainPull(err, "merge there")
}

// clash is what whoever wants to merge reads when both sides have changed the same lines.
func clash(p Pull) string {
	return fmt.Sprintf("Pull request #%d cannot go in as it is: it and “%s” have changed the same lines. Asking again changes nothing. Whoever built it brings the newest state in and keeps what both wanted: on the branch “%s” git fetch, git merge origin/%s, solve it, run the tests, commit and push to the same branch. Then it can be merged.",
		p.Number, p.Into, p.Branch, p.Into)
}

// notYet says whether the server is still looking at what was pushed just now. A Gitea says so.
func notYet(err error) bool {
	var said *discovery.HTTPError
	return errors.As(err, &said) && said.Status == http.StatusMethodNotAllowed && strings.Contains(strings.ToLower(said.Said), "try again later")
}

// Remark writes a comment at a pull request.
func (b *Board) Remark(ctx context.Context, number int, text string) error {
	return b.explainPull(b.pulls().remark(ctx, number, text), "write there")
}

func (b *Board) explainPull(err error, do string) error {
	var refusal Refusal
	if err == nil || errors.As(err, &refusal) {
		return err
	}
	fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
	said := status(err)
	if said != http.StatusForbidden && said != http.StatusNotFound && (len(b.at.keys) > 0 || b.at.lacks != "") {
		return b.at.words(err, said, true)
	}
	if len(b.at.keys) == 0 {
		return Refusal{http.StatusUnprocessableEntity, cmp.Or(b.at.lacks, "For that, connect your account at "+b.at.name+" "+whereAccounts+".")}
	}
	account := "The connected account at " + b.at.name
	if name := b.at.keys[0].account; name != "" {
		account += " (" + name + ")"
	}
	return Refusal{http.StatusUnprocessableEntity, fmt.Sprintf("%s may not %s. Connect one that may, with a token for repositories and pull requests, %s.", account, do, whereAccounts)}
}

// hubRepo is a repository as GitHub and Gitea write it.
// https://docs.github.com/en/rest/repos/repos, https://gitea.com/swagger.v1.json
type hubRepo struct {
	FullName    string  `json:"full_name"`
	HTMLURL     string  `json:"html_url"`
	Owner       hubUser `json:"owner"`
	Branch      string  `json:"default_branch"`
	Permissions struct {
		Push bool `json:"push"`
	} `json:"permissions"`
	Merge  *bool `json:"allow_merge_commit"`  // GitHub
	Merges *bool `json:"allow_merge_commits"` // Gitea
	Squash *bool `json:"allow_squash_merge"`
}

// way is how the repository wants a pull request to be merged.
func (r hubRepo) way() string {
	no := func(b *bool) bool { return b != nil && !*b }
	switch {
	case !no(r.Merge) && !no(r.Merges):
		return "merge"
	case !no(r.Squash):
		return "squash"
	}
	return "rebase"
}

type hubPull struct {
	Number    int        `json:"number"`
	HTMLURL   string     `json:"html_url"`
	State     string     `json:"state"`
	Merged    bool       `json:"merged"`
	User      hubUser    `json:"user"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	MergedAt  *time.Time `json:"merged_at"`
	Mergeable *bool      `json:"mergeable"`     // null while a GitHub looks
	Files     *int       `json:"changed_files"` // these three only where one alone is asked for
	Added     *int       `json:"additions"`
	Removed   *int       `json:"deletions"`
	Head      struct {
		SHA  string  `json:"sha"`
		Ref  string  `json:"ref"`
		User hubUser `json:"user"`
		Repo hubRepo `json:"repo"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

func (p hubPull) pull() Pull {
	is := Pull{Number: p.Number, URL: link(p.HTMLURL), Commit: p.Head.SHA, Into: p.Base.Ref, Branch: p.Head.Ref, Author: p.User.Login, Open: p.State == "open", Merged: p.Merged || p.MergedAt != nil, Title: p.Title, Added: p.Added, Removed: p.Removed,
		Clash: p.Mergeable != nil && !*p.Mergeable && !strings.HasPrefix(strings.ToLower(p.Title), "wip")}
	if p.Files != nil {
		is.Files = strconv.Itoa(*p.Files)
	}
	return is
}

func (g github) free(ctx context.Context, number int, is bool) error {
	at := fmt.Sprintf("/issues/%d/labels", number)
	if is {
		return g.ask(ctx, http.MethodPost, at, map[string]any{"labels": []string{Free}}, nil)
	}
	return unlessGone(g.ask(ctx, http.MethodDelete, at+"/"+Free, nil, nil))
}

func (g gitea) free(ctx context.Context, number int, is bool) error {
	at := fmt.Sprintf("/issues/%d/labels", number)
	id, err := g.labelOf(ctx, free)
	if err != nil {
		return err
	}
	if is {
		return g.ask(ctx, http.MethodPost, at, map[string]any{"labels": []int64{id}}, nil)
	}
	return unlessGone(g.ask(ctx, http.MethodDelete, fmt.Sprintf("%s/%d", at, id), nil, nil))
}

func (g gitlab) free(ctx context.Context, number int, is bool) error {
	send := map[string]any{"remove_labels": Free}
	if is {
		send = map[string]any{"add_labels": Free}
	}
	issue, err := g.put(ctx, number, send)
	if err == nil && has(issue.Labels, free) != is {
		err = g.mayNot()
	}
	return err
}

// repo is the repository, as an account sees it. Only that one can say what it may do there.
func (s *server) repo(ctx context.Context, out any) error {
	if len(s.keys) == 0 {
		return Refusal{http.StatusUnprocessableEntity, cmp.Or(s.lacks, "To work on a ticket of this project, connect your account at "+s.name+" "+whereAccounts+".")}
	}
	return s.ask(ctx, http.MethodGet, "", nil, out)
}

func (g github) fork(ctx context.Context) (Fork, error) {
	var its, mine hubRepo
	if err := g.repo(ctx, &its); err != nil {
		return Fork{}, err
	}
	if its.Permissions.Push {
		return Fork{Repo: link(its.HTMLURL), Branch: its.Branch, Own: true, owner: its.Owner.Login}, nil
	}
	// The one that is there already comes back.
	// https://docs.github.com/en/rest/repos/forks
	err := g.ask(ctx, http.MethodPost, "/forks", map[string]any{}, &mine)
	return Fork{Repo: link(mine.HTMLURL), Branch: its.Branch, owner: mine.Owner.Login}, err
}

func (g gitea) fork(ctx context.Context) (Fork, error) {
	var its, mine hubRepo
	if err := g.repo(ctx, &its); err != nil {
		return Fork{}, err
	}
	if its.Permissions.Push {
		return Fork{Repo: link(its.HTMLURL), Branch: its.Branch, Own: true, owner: its.Owner.Login}, nil
	}
	err := g.ask(ctx, http.MethodPost, "/forks", map[string]any{}, &mine)
	if status(err) == http.StatusConflict { // there is one
		var me hubUser
		if err := g.askAt(ctx, http.MethodGet, g.root+"/user", nil, &me); err != nil {
			return Fork{}, err
		}
		for page := 1; page <= mostPages; page++ {
			var some []hubRepo
			if err := g.ask(ctx, http.MethodGet, fmt.Sprintf("/forks?limit=50&page=%d", page), nil, &some); err != nil {
				return Fork{}, err
			}
			if at := slices.IndexFunc(some, func(r hubRepo) bool { return strings.EqualFold(r.Owner.Login, me.Login) }); at >= 0 {
				mine, err = some[at], nil
				break
			}
			if len(some) == 0 {
				break
			}
		}
	}
	return Fork{Repo: link(mine.HTMLURL), Branch: its.Branch, owner: mine.Owner.Login}, err
}

// offer is the same on GitHub and Gitea. https://docs.github.com/en/rest/pulls/pulls
func (g github) offer(ctx context.Context, from Fork, branch, title, text string) (Pull, error) {
	head := from.owner + ":" + branch
	if from.Own {
		head = branch
	}
	var made hubPull
	err := g.ask(ctx, http.MethodPost, "/pulls", map[string]any{"title": title, "body": text, "head": head, "base": from.Branch}, &made)
	if s := status(err); s == http.StatusUnprocessableEntity || s == http.StatusConflict { // maybe it is open already
		for page := 1; page <= mostPages; page++ {
			var some []hubPull
			if g.ask(ctx, http.MethodGet, fmt.Sprintf("/pulls?state=open&head=%s&per_page=100&limit=50&page=%d", url.QueryEscape(from.owner+":"+branch), page), nil, &some) != nil || len(some) == 0 {
				break
			}
			for _, p := range some {
				if p.Head.Ref == branch && strings.EqualFold(cmp.Or(p.Head.User.Login, p.Head.Repo.Owner.Login), from.owner) {
					return p.pull(), nil
				}
			}
		}
	}
	return made.pull(), err
}

func (g github) pull(ctx context.Context, number int) (Pull, error) {
	var said hubPull
	err := g.ask(ctx, http.MethodGet, fmt.Sprintf("/pulls/%d", number), nil, &said)
	return said.pull(), err
}

func (g github) merge(ctx context.Context, number int, commit string) error {
	var its hubRepo
	if err := g.repo(ctx, &its); err != nil {
		return err
	}
	return g.ask(ctx, http.MethodPut, fmt.Sprintf("/pulls/%d/merge", number), map[string]any{"sha": commit, "merge_method": its.way()}, nil)
}

func (g gitea) merge(ctx context.Context, number int, commit string) error {
	var its hubRepo
	if err := g.repo(ctx, &its); err != nil {
		return err
	}
	return g.ask(ctx, http.MethodPost, fmt.Sprintf("/pulls/%d/merge", number), map[string]any{"Do": its.way(), "head_commit_id": commit}, nil)
}

func (g github) remark(ctx context.Context, number int, text string) error {
	_, err := g.comment(ctx, number, text) // it numbers both together
	return err
}

// labRepo is a project on GitLab. https://docs.gitlab.com/api/projects/
type labRepo struct {
	ID          int64  `json:"id"`
	WebURL      string `json:"web_url"`
	Branch      string `json:"default_branch"`
	Permissions struct {
		Project *labAccess `json:"project_access"`
		Group   *labAccess `json:"group_access"`
	} `json:"permissions"`
}

type labAccess struct {
	Level int `json:"access_level"`
}

func (a *labAccess) writes() bool { return a != nil && a.Level >= 30 } // a developer

func (g gitlab) fork(ctx context.Context) (Fork, error) {
	var its, mine labRepo
	if err := g.repo(ctx, &its); err != nil {
		return Fork{}, err
	}
	if its.Permissions.Project.writes() || its.Permissions.Group.writes() {
		return Fork{Repo: link(its.WebURL), Branch: its.Branch, Own: true, id: its.ID}, nil
	}
	// https://docs.gitlab.com/api/project_forks/
	var some []labRepo
	if err := g.ask(ctx, http.MethodGet, "/forks?owned=true", nil, &some); err != nil {
		return Fork{}, err
	}
	var err error
	if len(some) > 0 {
		mine = some[0]
	} else {
		err = g.ask(ctx, http.MethodPost, "/fork", map[string]any{}, &mine)
	}
	return Fork{Repo: link(mine.WebURL), Branch: its.Branch, id: mine.ID}, err
}

// labPull is a merge request. https://docs.gitlab.com/api/merge_requests/
type labPull struct {
	IID         int        `json:"iid"`
	WebURL      string     `json:"web_url"`
	State       string     `json:"state"`
	SHA         string     `json:"sha"`
	Target      string     `json:"target_branch"`
	Author      labUser    `json:"author"`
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

func (p labPull) pull() Pull {
	return Pull{Number: p.IID, URL: link(p.WebURL), Commit: p.SHA, Into: p.Target, Branch: p.Branch, Author: p.Author.Username, Open: p.State == "opened", Merged: p.State == "merged", Title: p.Title, Files: p.Files, Clash: p.Clash}
}

func (g gitlab) offer(ctx context.Context, from Fork, branch, title, text string) (Pull, error) {
	var its labRepo
	if err := g.repo(ctx, &its); err != nil {
		return Pull{}, err
	}
	var made labPull
	err := g.askAt(ctx, http.MethodPost, fmt.Sprintf("%s/projects/%d/merge_requests", g.root, from.id), map[string]any{
		"title": title, "description": noCommand(text), "source_branch": branch, "target_branch": from.Branch, "target_project_id": its.ID}, &made)
	if status(err) == http.StatusConflict { // it is open already
		var some []labPull
		if e := g.ask(ctx, http.MethodGet, "/merge_requests?state=opened&per_page=100&source_branch="+url.QueryEscape(branch), nil, &some); e != nil {
			return Pull{}, e
		}
		if at := slices.IndexFunc(some, func(p labPull) bool { return p.From == from.id }); at >= 0 {
			return some[at].pull(), nil
		}
	}
	return made.pull(), err
}

func (g gitlab) pull(ctx context.Context, number int) (Pull, error) {
	var said labPull
	err := g.ask(ctx, http.MethodGet, fmt.Sprintf("/merge_requests/%d", number), nil, &said)
	return said.pull(), err
}

func (g gitlab) merge(ctx context.Context, number int, commit string) error {
	return g.ask(ctx, http.MethodPut, fmt.Sprintf("/merge_requests/%d/merge", number), map[string]any{"sha": commit}, nil)
}

func (g gitlab) remark(ctx context.Context, number int, text string) error {
	return g.ask(ctx, http.MethodPost, fmt.Sprintf("/merge_requests/%d/notes", number), map[string]any{"body": noCommand(text)}, nil)
}
