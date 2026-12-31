package board

import (
	"cmp"
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// A change that somebody can look at before it counts (docs/adr/0056): files on a branch of their own, and a pull
// request for it. The main branch stays as it is.

// proposes is what each kind of Git server does in its own way.
type proposes interface {
	// text is a file as it is on a branch, "" for the main one. There is none when is is false.
	text(ctx context.Context, path, branch string) (content []byte, id string, is bool, err error)
	// branches makes one from the newest state of the main branch. One that is there already stays.
	branches(ctx context.Context, name string) error
	// lays puts a file there. id is that of the one that it takes the place of, "" for a new one.
	lays(ctx context.Context, branch, path, id string, content []byte, message string) error
	// there says whether there is a branch of this name.
	there(ctx context.Context, branch string) (bool, error)
	// messages are those of the newest commits of a branch, "" for the main one, and none where there is no such branch.
	messages(ctx context.Context, branch string) ([]string, error)
	// open says whether people outside of the project can read the repository. What the server does not plainly call private is open.
	open(ctx context.Context) (bool, error)
	// ours are the pull requests whose branch lies in the repository itself, the newest first. Of branch "" they are all that are open,
	// else those of that branch in any state.
	ours(ctx context.Context, branch string, page int) (some []Pull, more bool, err error)
	// files are a page of what lies on the main branch, none where nothing lies there yet.
	files(ctx context.Context, page int) (some []laidThere, more bool, err error)
}

// laidThere is a file as all three of them list it, by the name that Git gives to its content.
type laidThere struct {
	Path string `json:"path"`
	Type string `json:"type"`
	SHA  string `json:"sha"`
	ID   string `json:"id"` // GitLab
}

var _, _, _ proposes = github{}, gitlab{}, gitea{}

// Text is a file of the repository as it is on a branch, "" for the main one. is says whether there is one.
func (b *Board) Text(ctx context.Context, path, branch string) (content string, is bool, err error) {
	text, _, is, err := b.issues.(proposes).text(ctx, path, branch)
	return string(text), is, b.explainPull(err, "read files there")
}

// IsOpen says whether people outside of the project can read the repository: it is public, or all who have an account at its server see it.
func (b *Board) IsOpen(ctx context.Context) (bool, error) {
	is, err := b.issues.(proposes).open(ctx)
	return is, b.explainPull(err, "see this repository")
}

const mostTrees = 100 // pages of files. A GitLab gives a hundred on each

// Where says where files lie on the main branch, by the names that Git gives to their contents. It goes through at most mostTrees pages: what lies
// behind them is not found.
func (b *Board) Where(ctx context.Context, sums []string) (map[string]string, error) {
	where := map[string]string{}
	for page := 1; page <= mostTrees && len(where) < len(sums); page++ {
		some, more, err := b.issues.(proposes).files(ctx, page)
		if err != nil {
			return nil, b.explainPull(err, "see the files there")
		}
		for _, f := range some {
			if sum := cmp.Or(f.SHA, f.ID); f.Type == "blob" && where[sum] == "" && slices.Contains(sums, sum) {
				where[sum] = f.Path
			}
		}
		if !more {
			break
		}
	}
	return where, nil
}

// HasBranch says whether there is a branch of this name.
func (b *Board) HasBranch(ctx context.Context, name string) (bool, error) {
	is, err := b.issues.(proposes).there(ctx, name)
	return is, b.explainPull(err, "see the branches there")
}

// Messages are those of the newest commits of a branch, "" for the main one.
func (b *Board) Messages(ctx context.Context, branch string) ([]string, error) {
	all, err := b.issues.(proposes).messages(ctx, branch)
	return all, b.explainPull(err, "read the commits there")
}

// PullOf is the newest pull request of a branch of the repository itself, open or not. is says whether there is one.
func (b *Board) PullOf(ctx context.Context, branch string) (p Pull, is bool, err error) {
	return b.newest(ctx, branch, func(p Pull) bool { return p.Branch == branch })
}

// OpenPull is the newest one that is open and whose branch in the repository itself begins so. One from a copy of somebody else is none,
// whatever they call it.
func (b *Board) OpenPull(ctx context.Context, begins string) (p Pull, is bool, err error) {
	return b.newest(ctx, "", func(p Pull) bool { return p.Open && strings.HasPrefix(p.Branch, begins) })
}

func (b *Board) newest(ctx context.Context, branch string, is func(Pull) bool) (Pull, bool, error) {
	for page := 1; page <= mostPages; page++ {
		some, more, err := b.issues.(proposes).ours(ctx, branch, page)
		if err != nil {
			return Pull{}, false, b.explainPull(err, "see the pull requests there")
		}
		if at := slices.IndexFunc(some, is); at >= 0 {
			return some[at], true, nil
		}
		if !more {
			break
		}
	}
	return Pull{}, false, nil
}

// Laid is a file for a pull request, with the message of its commit.
type Laid struct{ Path, Content, Message string }

// Propose lays files into a branch, which it makes when there is none, and opens a pull request for it. A second time it
// changes only what is different, and finds the same pull request.
func (b *Board) Propose(ctx context.Context, branch string, files []Laid, title, text string) (Pull, error) {
	on := b.issues.(proposes)
	if err := on.branches(ctx, branch); err != nil {
		return Pull{}, b.explainPull(err, "make a branch there")
	}
	for _, f := range files {
		was, id, is, err := on.text(ctx, f.Path, branch)
		if err == nil && (!is || string(was) != f.Content) {
			err = on.lays(ctx, branch, f.Path, id, []byte(f.Content), f.Message)
		}
		if err != nil {
			return Pull{}, b.explainPull(err, "write files there")
		}
	}
	from, err := b.pulls().fork(ctx)
	if err != nil {
		return Pull{}, b.explainPull(err, "open a pull request there")
	}
	if !from.Own {
		return Pull{}, Refusal{http.StatusForbidden, "The connected account may not make a branch in this repository."}
	}
	return b.Offer(ctx, from, branch, title, text)
}

// theirs is a file as all three of them give it.
type theirs struct {
	Content  string `json:"content"`
	Encoding string `json:"encoding"`
	SHA      string `json:"sha"`
	ID       string `json:"blob_id"`
}

func (f theirs) bytes() ([]byte, error) {
	if f.Encoding != "" && f.Encoding != "base64" {
		return nil, fmt.Errorf("the server gives the file as %q", f.Encoding) // GitHub does that from 1 MB on
	}
	return base64.StdEncoding.DecodeString(strings.ReplaceAll(f.Content, "\n", ""))
}

// ─── GitHub and Gitea ────────────────────────────────────────────

func (s *server) hubText(ctx context.Context, path, branch string) ([]byte, string, bool, error) {
	at := "/contents/" + inPath(path)
	if branch != "" {
		at += "?ref=" + url.QueryEscape(branch)
	}
	var is theirs
	if err := s.ask(ctx, http.MethodGet, at, nil, &is); err != nil {
		return nil, "", false, unlessGone(err)
	}
	text, err := is.bytes()
	return text, is.SHA, err == nil, err
}

func (g github) text(ctx context.Context, path, branch string) ([]byte, string, bool, error) {
	return g.hubText(ctx, path, branch)
}

// https://docs.github.com/en/rest/git/refs
func (g github) branches(ctx context.Context, name string) error {
	var its hubRepo
	if err := g.repo(ctx, &its); err != nil {
		return err
	}
	var newest struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if g.ask(ctx, http.MethodGet, "/git/ref/heads/"+inPath(name), nil, &newest) == nil {
		return nil
	}
	if err := g.ask(ctx, http.MethodGet, "/git/ref/heads/"+inPath(its.Branch), nil, &newest); err != nil {
		return err
	}
	return g.ask(ctx, http.MethodPost, "/git/refs", map[string]any{"ref": "refs/heads/" + name, "sha": newest.Object.SHA}, &struct{}{})
}

// https://docs.github.com/en/rest/git/trees: all of it comes at once, or as much as it gives.
func (g github) files(ctx context.Context, _ int) ([]laidThere, bool, error) {
	var its hubRepo
	if err := g.repo(ctx, &its); err != nil {
		return nil, false, err
	}
	var newest struct {
		Object struct {
			SHA string `json:"sha"`
		} `json:"object"`
	}
	if err := g.ask(ctx, http.MethodGet, "/git/ref/heads/"+inPath(its.Branch), nil, &newest); err != nil {
		return nil, false, unlessEmpty(err)
	}
	some, _, err := g.tree(ctx, newest.Object.SHA+"?recursive=1")
	return some, false, err
}

// https://gitea.com/swagger.v1.json
func (g gitea) files(ctx context.Context, page int) ([]laidThere, bool, error) {
	var its hubRepo
	if err := g.repo(ctx, &its); err != nil {
		return nil, false, err
	}
	var newest struct {
		Commit struct {
			ID string `json:"id"`
		} `json:"commit"`
	}
	if err := g.ask(ctx, http.MethodGet, "/branches/"+inPath(its.Branch), nil, &newest); err != nil {
		return nil, false, unlessEmpty(err)
	}
	return g.tree(ctx, fmt.Sprintf("%s?recursive=true&per_page=1000&page=%d", newest.Commit.ID, page))
}

func (s *server) tree(ctx context.Context, of string) ([]laidThere, bool, error) {
	var its struct {
		Tree []laidThere `json:"tree"`
		More bool        `json:"truncated"`
	}
	err := s.ask(ctx, http.MethodGet, "/git/trees/"+of, nil, &its)
	return its.Tree, its.More && len(its.Tree) > 0, unlessEmpty(err)
}

// unlessEmpty is nil for a repository in which nothing lies: some say 404 then, and GitHub says 409.
func unlessEmpty(err error) error {
	if status(err) == http.StatusConflict {
		return nil
	}
	return unlessGone(err)
}

func (s *server) hubLays(ctx context.Context, method, branch, path, id string, content []byte, message string) error {
	say := map[string]any{"message": message, "content": base64.StdEncoding.EncodeToString(content), "branch": branch}
	if id != "" {
		say["sha"] = id
	}
	return s.ask(ctx, method, "/contents/"+inPath(path), say, &struct{}{})
}

func (g github) lays(ctx context.Context, branch, path, id string, content []byte, message string) error {
	return g.hubLays(ctx, http.MethodPut, branch, path, id, content, message)
}

// https://gitea.com/swagger.v1.json: a new file is a POST there.
func (g gitea) lays(ctx context.Context, branch, path, id string, content []byte, message string) error {
	method := http.MethodPut
	if id == "" {
		method = http.MethodPost
	}
	return g.hubLays(ctx, method, branch, path, id, content, message)
}

func (s *server) isThere(ctx context.Context, path string) (bool, error) {
	err := s.ask(ctx, http.MethodGet, path, nil, &struct{}{})
	return err == nil, unlessGone(err)
}

func (g github) there(ctx context.Context, branch string) (bool, error) {
	return g.isThere(ctx, "/git/ref/heads/"+inPath(branch))
}

func (g gitea) there(ctx context.Context, branch string) (bool, error) {
	return g.isThere(ctx, "/branches/"+inPath(branch))
}

func (g gitlab) there(ctx context.Context, branch string) (bool, error) {
	return g.isThere(ctx, "/repository/branches/"+url.PathEscape(branch))
}

// Both have the same path. An empty repository answers 409 at GitHub.
// https://docs.github.com/en/rest/commits/commits, https://gitea.com/swagger.v1.json
func (g github) messages(ctx context.Context, branch string) ([]string, error) {
	at := "/commits?per_page=100&limit=50"
	if branch != "" {
		at += "&sha=" + url.QueryEscape(branch)
	}
	var some []struct {
		Commit struct {
			Message string `json:"message"`
		} `json:"commit"`
	}
	if err := g.ask(ctx, http.MethodGet, at, nil, &some); err != nil {
		if status(err) == http.StatusConflict {
			return nil, nil
		}
		return nil, unlessGone(err)
	}
	var all []string
	for _, c := range some {
		all = append(all, c.Commit.Message)
	}
	return all, nil
}

func (g github) open(ctx context.Context) (bool, error) {
	var its struct {
		Private    bool   `json:"private"`
		Visibility string `json:"visibility"` // GitHub
		Internal   bool   `json:"internal"`   // Gitea: all who have an account there see it
	}
	err := g.ask(ctx, http.MethodGet, "", nil, &its)
	return !its.Private || its.Internal || its.Visibility != "" && its.Visibility != "private", err
}

func (g github) ours(ctx context.Context, branch string, page int) (all []Pull, more bool, err error) {
	var its hubRepo
	if err := g.ask(ctx, http.MethodGet, "", nil, &its); err != nil {
		return nil, false, err
	}
	at := fmt.Sprintf("/pulls?state=open&per_page=100&limit=50&page=%d", page)
	if branch != "" { // a Gitea does not know "head", and gives all of them
		at = fmt.Sprintf("/pulls?state=all&head=%s&per_page=100&limit=50&page=%d", url.QueryEscape(its.Owner.Login+":"+branch), page)
	}
	var some []hubPull
	if err := g.ask(ctx, http.MethodGet, at, nil, &some); err != nil {
		return nil, false, unlessGone(err)
	}
	for _, p := range some {
		if its.FullName != "" && strings.EqualFold(p.Head.Repo.FullName, its.FullName) {
			all = append(all, p.pull())
		}
	}
	return all, len(some) > 0, nil
}

func (g gitea) branches(ctx context.Context, name string) error {
	var its hubRepo
	if err := g.repo(ctx, &its); err != nil {
		return err
	}
	err := g.ask(ctx, http.MethodPost, "/branches", map[string]any{"new_branch_name": name, "old_branch_name": its.Branch}, &struct{}{})
	if status(err) == http.StatusConflict {
		return nil // it is there
	}
	return err
}

// ─── GitLab ──────────────────────────────────────────────────────

func (g gitlab) text(ctx context.Context, path, branch string) ([]byte, string, bool, error) {
	if branch == "" {
		main, _, err := g.mainOf(ctx)
		if err != nil {
			return nil, "", false, err
		}
		branch = main
	}
	var is theirs
	if err := g.ask(ctx, http.MethodGet, "/repository/files/"+url.PathEscape(path)+"?ref="+url.QueryEscape(branch), nil, &is); err != nil {
		return nil, "", false, unlessGone(err)
	}
	text, err := is.bytes()
	return text, is.ID, err == nil, err
}

// https://docs.gitlab.com/api/repositories/
func (g gitlab) files(ctx context.Context, page int) (some []laidThere, more bool, err error) {
	err = g.ask(ctx, http.MethodGet, fmt.Sprintf("/repository/tree?recursive=true&per_page=100&page=%d", page), nil, &some)
	return some, len(some) > 0, unlessEmpty(err)
}

// https://docs.gitlab.com/api/branches/
func (g gitlab) branches(ctx context.Context, name string) error {
	main, _, err := g.mainOf(ctx)
	if err != nil {
		return err
	}
	err = g.ask(ctx, http.MethodPost, "/repository/branches", map[string]any{"branch": name, "ref": main}, &struct{}{})
	if status(err) == http.StatusBadRequest && g.ask(ctx, http.MethodGet, "/repository/branches/"+url.PathEscape(name), nil, &struct{}{}) == nil {
		return nil // it is there
	}
	return err
}

// https://docs.gitlab.com/api/commits/
func (g gitlab) messages(ctx context.Context, branch string) ([]string, error) {
	at := "/repository/commits?per_page=100"
	if branch != "" {
		at += "&ref_name=" + url.QueryEscape(branch)
	}
	var some []struct {
		Message string `json:"message"`
	}
	if err := g.ask(ctx, http.MethodGet, at, nil, &some); err != nil {
		return nil, unlessGone(err)
	}
	var all []string
	for _, c := range some {
		all = append(all, c.Message)
	}
	return all, nil
}

func (g gitlab) open(ctx context.Context) (bool, error) {
	var its struct {
		Visibility string `json:"visibility"`
	}
	err := g.ask(ctx, http.MethodGet, "", nil, &its)
	return its.Visibility != "private", err
}

func (g gitlab) ours(ctx context.Context, branch string, page int) (all []Pull, more bool, err error) {
	var its labRepo
	if err := g.ask(ctx, http.MethodGet, "", nil, &its); err != nil {
		return nil, false, err
	}
	at := fmt.Sprintf("/merge_requests?state=opened&per_page=100&page=%d", page)
	if branch != "" {
		at = fmt.Sprintf("/merge_requests?state=all&source_branch=%s&per_page=100&page=%d", url.QueryEscape(branch), page)
	}
	var some []labPull
	if err := g.ask(ctx, http.MethodGet, at, nil, &some); err != nil {
		return nil, false, unlessGone(err)
	}
	for _, p := range some {
		if p.From == its.ID {
			all = append(all, p.pull())
		}
	}
	return all, len(some) > 0, nil
}

func (g gitlab) lays(ctx context.Context, branch, path, id string, content []byte, message string) error {
	method := http.MethodPut
	if id == "" {
		method = http.MethodPost
	}
	return g.ask(ctx, method, "/repository/files/"+url.PathEscape(path), map[string]any{
		"branch": branch, "encoding": "base64", "content": base64.StdEncoding.EncodeToString(content), "commit_message": message,
	}, &struct{}{})
}
