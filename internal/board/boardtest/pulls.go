package boardtest

import (
	"crypto/sha1"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Pull is a pull request of the stand-in, on GitLab a merge request.
type Pull struct {
	Number       int
	Owner        string // of the fork
	Branch, Into string
	Title, Text  string
	Commit       string // the newest one
	Merged       string // the commit that was merged
	Closed       bool
	Comments     []string

	Opened, Ended time.Time // with a Clock

	Reviews  []Review
	Reviewed time.Time // the last time
	Looked   int       // so often somebody wanted to see them
}

// Review is what somebody has said about a pull request.
type Review struct {
	By, State, Text, Commit string
	Stranger                bool // who may not write there
	At                      time.Time
}

// Review says it, about the newest commit. State is as the server of this kind calls it.
func (h *Host) Review(number int, by, state, text string, stranger bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.pulls {
		if p.Number == number {
			p.Reviewed = time.Now()
			p.Reviews = append(p.Reviews, Review{by, state, text, p.Commit, stranger, p.Reviewed})
		}
	}
}

func (r Review) json() map[string]any {
	place := "COLLABORATOR"
	if r.Stranger {
		place = "NONE"
	}
	return map[string]any{"user": map[string]any{"login": r.By}, "state": r.State, "body": r.Text, "commit_id": r.Commit, "submitted_at": r.At.UTC().Format(time.RFC3339Nano), "author_association": place, "official": !r.Stranger}
}

// fork is a copy of the repository: its branches with the newest commit of each.
type fork map[string]string

// Push puts a new commit into a branch, of the fork that this person has, or of the repository
// for one who may write there. The pull request of the branch has it too.
func (h *Host) Push(owner, branch string) (commit string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.pushed++
	commit = fmt.Sprintf("%x", sha1.Sum(fmt.Append(nil, owner, branch, h.pushed)))
	h.has(owner, branch, commit)
	return commit
}

// Pushed is Push for a commit that is in a real repository.
func (h *Host) Pushed(owner, branch, commit string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.has(owner, branch, commit)
}

func (h *Host) has(owner, branch, commit string) {
	f := h.forks[owner]
	if owner == "ada" {
		if h.own == nil {
			h.own = fork{}
		}
		f = h.own
	}
	if f == nil {
		panic(owner + " has no fork to push to")
	}
	f[branch] = commit
	for _, p := range h.pulls {
		if p.Owner == owner && p.Branch == branch && p.Merged == "" {
			p.Commit = commit
		}
	}
}

// Offered is a pull request of ada for a ticket. Merged is how she left it.
func (h *Host) Offered(ticket int, merged bool) (number int) {
	branch := fmt.Sprintf("ticket-%d-work", ticket)
	commit := h.Push("ada", branch)
	h.mu.Lock()
	defer h.mu.Unlock()
	p := h.opened("ada", branch, "main", "The work", "It turns.", commit)
	if merged {
		h.merges(p)
	}
	return p.Number
}

// Merges merges it, as a person does on the page of the server.
func (h *Host) Merges(number int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.pulls {
		if p.Number == number {
			h.merges(p)
		}
	}
}

func (h *Host) merges(p *Pull) {
	p.Merged = p.Commit
	if h.Clock != nil {
		p.Ended = h.Clock()
	}
	if on := h.branches[p.Branch]; p.Owner == "ada" && on != nil && p.Into == "main" { // what somebody changed on main meanwhile is not looked at here
		for name, text := range on {
			h.put(name, text)
		}
		h.commits = slices.Clone(h.messages[p.Branch])
	}
}

// Closes ends a pull request without merging it.
func (h *Host) Closes(number int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.pulls {
		if p.Number == number {
			p.Closed = true
		}
	}
}

// Drops deletes a branch, as a person or the server does after a merge.
func (h *Host) Drops(branch string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.branches, branch)
	delete(h.messages, branch)
	delete(h.own, branch)
}

// Stranger is an open pull request out of the fork of somebody who may not write here.
func (h *Host) Stranger(owner, branch string) (number int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.opened(owner, branch, "main", "Something", "", strings.Repeat("0123", 10)).Number
}

// Pulls are all of them, the oldest first.
func (h *Host) Pulls() (all []Pull) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.pulls {
		all = append(all, *p)
	}
	return all
}

// SetInto points a pull request at another branch, as the one who opened it can at any time.
func (h *Host) SetInto(number int, into string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.pulls {
		if p.Number == number {
			p.Into = into
		}
	}
}

// SeePull returns what a pull request is now.
func (h *Host) SeePull(number int) Pull {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range h.pulls {
		if p.Number == number {
			return *p
		}
	}
	return Pull{}
}

// Forks is who has one.
func (h *Host) Forks() (owners []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for owner := range h.forks {
		owners = append(owners, owner)
	}
	slices.Sort(owners)
	return owners
}

// login is whose token it is.
func (h *Host) login(token string) (name string, known bool) {
	if token == h.Token || token == h.Reads || token == "" {
		return "ada", true
	}
	name, known = h.Guests[token]
	return name, known
}

func (h *Host) repoOf(owner string, mayPush bool) map[string]any {
	address := h.URL + "/" + owner + "/app"
	if h.Kind == "gitlab" {
		level := 20
		if mayPush {
			level = 40
		}
		return map[string]any{"id": h.labID(owner), "web_url": address, "default_branch": "main", "issues_enabled": !h.Off, "visibility": map[bool]string{true: "private", false: "public"}[h.Private],
			"permissions": map[string]any{"project_access": map[string]any{"access_level": level}, "group_access": nil}}
	}
	return map[string]any{"id": 1, "name": "app", "full_name": owner + "/app", "private": h.Private, "html_url": address, "owner": map[string]any{"login": owner},
		"default_branch": "main", "has_issues": !h.Off, "permissions": map[string]any{"push": mayPush}}
}

// labID is the number of a project on the GitLab. That of the repository is 1.
func (h *Host) labID(owner string) int {
	if owner == "ada" {
		return 1
	}
	return 100 + int(owner[0])
}

func (h *Host) pullJSON(p *Pull) map[string]any {
	state := "open"
	if h.Kind == "gitlab" {
		state = "opened"
	}
	if p.Closed || p.Merged != "" {
		state = "closed"
	}
	opened, merged := when(p.Opened, "2026-12-01T10:00:00Z"), any(nil)
	updated := opened
	if !p.Reviewed.IsZero() {
		updated = p.Reviewed.UTC().Format(time.RFC3339Nano)
	}
	if p.Merged != "" {
		updated = when(p.Ended, closedAt)
		merged = updated
	}
	if h.Kind == "gitlab" {
		if p.Merged != "" {
			state = "merged"
		}
		return map[string]any{"title": p.Title, "description": p.Text, "created_at": opened, "updated_at": updated, "merged_at": merged, "iid": p.Number, "web_url": fmt.Sprintf("%s/-/merge_requests/%d", h.Repo(), p.Number), "state": state, "sha": p.Commit,
			"changes_count": "4", "source_branch": p.Branch, "target_branch": p.Into, "author": map[string]any{"username": p.Owner}, "source_project_id": h.labID(p.Owner), "has_conflicts": h.Clash}
	}
	head := map[string]any{"sha": p.Commit, "ref": p.Branch, "label": p.Owner + ":" + p.Branch, "repo": h.repoOf(p.Owner, false)}
	if h.Kind == "github" {
		head["user"] = map[string]any{"login": p.Owner}
	}
	return map[string]any{"title": p.Title, "body": p.Text, "created_at": opened, "updated_at": updated, "merged_at": merged, "number": p.Number, "html_url": fmt.Sprintf("%s/pull/%d", h.Repo(), p.Number), "state": state, "merged": p.Merged != "", "changed_files": 4, "additions": 30, "deletions": 10,
		"user": map[string]any{"login": p.Owner}, "head": head, "base": map[string]any{"ref": p.Into}, "mergeable": !h.Clash}
}

var pullPath = regexp.MustCompile(`^/(?:pulls|merge_requests)(?:/(\d+))?(/merge|/notes|/reviews)?$`)

// answerPull answers what is about forks and pull requests, and says whether it did.
// https://docs.github.com/en/rest/repos/forks, https://docs.github.com/en/rest/pulls/pulls,
// https://docs.gitlab.com/api/project_forks/, https://docs.gitlab.com/api/merge_requests/,
// https://gitea.com/swagger.v1.json
func (h *Host) answerPull(a answer, r *http.Request, who, rest string, writes bool, sent map[string]any) bool {
	post := r.Method == http.MethodPost
	text := func(name string) string { s, _ := sent[name].(string); return s }
	switch {
	case rest == "":
		if r.Method != http.MethodGet {
			return false
		}
		a.say(200, h.repoOf("ada", writes))
		return true
	case rest == "/forks" && !post:
		all := []any{}
		for owner := range h.forks {
			if h.Kind != "gitlab" || r.URL.Query().Get("owned") != "true" || owner == who {
				all = append(all, h.repoOf(owner, owner == who))
			}
		}
		a.say(200, page(a.w, r, map[string]string{"gitea": "limit"}[h.Kind], h.Largest, all))
		return true
	case (rest == "/forks" && h.Kind != "gitlab" || rest == "/fork" && h.Kind == "gitlab") && post:
		if h.forks[who] != nil && h.Kind != "github" { // GitHub gives the one that is there
			a.w.WriteHeader(http.StatusConflict)
			_, _ = a.w.Write([]byte(`{"message":"repository is already forked by user"}`))
			return true
		}
		if h.forks == nil {
			h.forks = map[string]fork{}
		}
		if h.forks[who] == nil {
			h.forks[who] = fork{}
		}
		a.say(202, h.repoOf(who, true))
		return true
	}
	m := pullPath.FindStringSubmatch(rest)
	if m == nil || strings.HasPrefix(rest, "/pulls") == (h.Kind == "gitlab") {
		return false
	}
	if m[1] == "" {
		if !post {
			if h.Bare && h.Kind == "gitea" { // the answer of 28.5.0
				a.say(404, map[string]any{"message": "not found", "url": h.URL + "/api/swagger"})
				return true
			}
			all := []any{}
			for _, p := range slices.Backward(h.pulls) {
				is := h.pullJSON(p)
				if h.Kind == "gitlab" && !since(r, "updated_after", is["updated_at"].(string)) { // the others do not know it
					continue
				}
				if p.Merged == "" && !p.Closed || r.URL.Query().Get("state") == "all" {
					all = append(all, is)
				}
			}
			a.say(200, page(a.w, r, map[string]string{"gitea": "limit"}[h.Kind], h.Largest, all))
			return true
		}
		if h.Kind == "gitlab" { // one is opened at the fork
			return false
		}
		owner, branch, other := strings.Cut(text("head"), ":")
		if !other {
			owner, branch = "ada", text("head")
		}
		h.open(a, owner, branch, text("base"), text("title"), text("body"))
		return true
	}
	number, _ := strconv.Atoi(m[1])
	at := slices.IndexFunc(h.pulls, func(p *Pull) bool { return p.Number == number })
	if at < 0 {
		a.no(404)
		return true
	}
	p := h.pulls[at]
	switch {
	case m[2] == "" && r.Method == http.MethodGet:
		a.say(200, h.pullJSON(p))
	case m[2] == "/reviews" && !post && h.Kind != "gitlab":
		p.Looked++
		all := []any{}
		for _, one := range p.Reviews {
			all = append(all, one.json())
		}
		a.say(200, page(a.w, r, map[string]string{"gitea": "limit"}[h.Kind], h.Largest, all))
	case m[2] == "/notes" && post:
		p.Comments = append(p.Comments, text("body"))
		a.say(201, map[string]any{"id": 1})
	case m[2] == "/merge" && post == (h.Kind == "gitea"):
		commit := text("sha")
		if h.Kind == "gitea" {
			commit = text("head_commit_id")
		}
		switch {
		case !writes:
			a.no(403)
		case h.Kind == "gitea" && (h.Slow > 0 || h.Clash): // 1.21.11 does it after a push, and says the same of a clash
			h.Slow--
			a.w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = a.w.Write([]byte(`{"message":"Please try again later"}`))
		case p.Merged != "" || p.Closed || h.Stuck || h.Clash:
			a.w.WriteHeader(http.StatusMethodNotAllowed)
			_, _ = a.w.Write([]byte(`{"message":"Pull Request is not mergeable"}`))
		case commit != p.Commit: // all three compare it when it is given
			a.w.WriteHeader(http.StatusConflict)
			_, _ = a.w.Write([]byte(`{"message":"Head branch was modified. Review and try the merge again."}`))
		default:
			h.merges(p)
			a.say(200, h.pullJSON(p))
		}
	default:
		a.no(404)
	}
	return true
}

// open makes a pull request.
func (h *Host) open(a answer, owner, branch, into, title, body string) {
	from := h.forks[owner]
	if owner == "ada" {
		from = h.own
	}
	commit := from[branch]
	if commit == "" {
		a.w.WriteHeader(map[string]int{"github": 422, "gitlab": 400, "gitea": 404}[h.Kind])
		_, _ = a.w.Write([]byte(`{"message":"Validation Failed","errors":[{"field":"head","code":"invalid"}]}`))
		return
	}
	for _, p := range h.pulls {
		if p.Owner == owner && p.Branch == branch && p.Merged == "" && !p.Closed {
			a.w.WriteHeader(map[string]int{"github": 422, "gitlab": 409, "gitea": 409}[h.Kind])
			_, _ = a.w.Write([]byte(`{"message":"A pull request already exists for ` + owner + ":" + branch + `."}`))
			return
		}
	}
	a.say(201, h.pullJSON(h.opened(owner, branch, into, title, body, commit)))
}

func (h *Host) opened(owner, branch, into, title, body, commit string) *Pull {
	p := &Pull{Owner: owner, Branch: branch, Into: into, Title: title, Text: body, Commit: commit}
	if h.Clock != nil {
		p.Opened = h.Clock()
	}
	if h.Kind == "gitlab" {
		p.Number = len(h.pulls) + 1
	} else { // they number issues and pull requests together
		p.Number = len(h.issues) + 1
		h.issues = append(h.issues, &Issue{Number: p.Number, Title: title, Text: body, Pull: true})
	}
	h.pulls = append(h.pulls, p)
	return p
}
