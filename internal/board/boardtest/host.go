// Package boardtest is a stand-in for the issues of GitHub, GitLab and Gitea, for tests.
// It answers in the form that the description of each server gives; the address of the
// page stands beside each part.
package boardtest

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

// Issue is one of the stand-in, in no server's form.
type Issue struct {
	Number      int
	Title, Text string
	Closed      bool
	Pull        bool // a pull request; a GitLab numbers them apart and has none here
	Labels      []string
	Assignees   []string
	Comments    []string
	Reason      string // why GitHub says that it was closed, "completed" when it is empty
	Milestone   int    // its place among those of the host, from 1, 0 for none

	Created, Updated, Ended time.Time   // with a Clock
	said                    []time.Time // when each comment came
	lost                    bool
}

// Host is a server with one private repository, ada/app.
type Host struct {
	URL  string
	Kind string // github, gitlab, gitea
	As   string // the kind that it is connected as, "" for Kind: with a connector it can be one of its own

	// Set these before the first request.
	Token   string // that sees the repository
	Reads   string // one that sees it and changes nothing
	Private bool   // a request without a token sees nothing
	Off     bool   // the issues are switched off
	Largest int    // how many a page has at most
	// Guests have a token of their own each. They see the repository, and may make a fork and
	// a pull request, and change nothing else.
	Guests map[string]string // the name by the token
	Stuck  bool              // no pull request can be merged
	Clash  bool              // nor can any: both sides have changed the same lines
	Slow   int               // so many times a Gitea wants more time before it merges
	Clock  func() time.Time  // see history.go
	Bare   bool              // the repository has no commit yet
	// Silent leaves out in silence the milestone of an issue, as each server does for an account that may not set it.
	Silent bool
	// Before hears of each request before it is answered. What it waits for holds up that one and no other.
	Before func(r *http.Request)
	// Guarded is a main branch that takes a change only through a pull request, see files.go.
	Guarded bool
	// Breaks says how a request ends: 0 as always, 502 for one that never came to the server, and Lost for one that was done, and
	// its answer did not come back.
	Breaks func(r *http.Request) int

	Code atomic.Pointer[http.Handler] // answers git, when a test has a repository to read

	held   atomic.Value // see Hold
	lists  atomic.Value // see HoldLists
	mu     sync.Mutex
	issues []*Issue
	before []*Issue // what a list shows, when it stands
	labels []string // of the repository; the number of one is its place and 101
	stones []*Milestone
	asked  []string // method, path and body of each change
	came   int      // requests of any kind
	down   int      // the status of all answers
	pulls  []*Pull
	forks  map[string]fork // by the name of the owner
	own    fork            // the branches of the repository itself
	pushed int             // commits

	files    map[string]string            // of the main branch
	branches map[string]map[string]string // of the others, by their name
	commits  []string                     // the messages of what was written through the API
	messages map[string][]string          // the same of the other branches

	happened []happening
	hides    int // the histories do not have what came from this one on, see Hides
}

// People are those who work in the repository.
var People = []string{"ada", "grace"}

// New starts a stand-in. It ends with the test. Where Agenity does not have such a server, the test is left out.
func New(t testing.TB, kind string) *Host {
	t.Helper()
	forgetest.Needs(t, forge.Kind(kind))
	h := &Host{Kind: kind, Token: "a-token-that-writes", Reads: "a-token-that-reads", Private: true, Largest: map[string]int{"gitea": 50}[kind]}
	if h.Largest == 0 {
		h.Largest = 100
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	h.URL = srv.URL
	return h
}

// Is is the kind of its accounts.
func (h *Host) Is() forge.Kind { return forge.Kind(cmp.Or(h.As, h.Kind)) }

// Repo is the address of the repository.
func (h *Host) Repo() string { return h.URL + "/ada/app" }

// Add puts an issue into the repository.
func (h *Host) Add(i Issue) *Issue {
	h.mu.Lock()
	defer h.mu.Unlock()
	defer h.remember(h.snapshot())
	i.Number = len(h.issues) + 1
	h.issues = append(h.issues, &i)
	for _, l := range i.Labels {
		h.label(l)
	}
	return &i
}

// Label puts a label into the repository.
func (h *Host) Label(name string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.label(name)
}

// See returns what an issue is now.
func (h *Host) See(number int) (seen Issue) {
	h.mu.Lock()
	defer h.mu.Unlock()
	defer func() { seen.Labels, seen.Comments = slices.Clone(seen.Labels), slices.Clone(seen.Comments) }()
	return *h.issues[number-1]
}

// Titles are those of all tickets, the oldest first. A pull request is none.
func (h *Host) Titles() (all []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, i := range h.issues {
		if !i.Pull {
			all = append(all, i.Title)
		}
	}
	return all
}

// Changes returns the changes that were asked for since the last time.
func (h *Host) Changes() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	asked := h.asked
	h.asked = nil
	return asked
}

// Requests is how many came.
func (h *Host) Requests() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.came
}

// Labels are those that the repository has.
func (h *Host) Labels() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.labels)
}

// Fail gives this status to every request, 0 for the usual answers again.
func (h *Host) Fail(status int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.down = status
}

// Hold keeps each answer back until a channel is closed, nil for not any more.
func (h *Host) Hold(until <-chan struct{}) { h.held.Store(until) }

var ofAll = regexp.MustCompile(`/app/issues(/events)?$`)

// HoldLists keeps back what tells of all tickets of the project, until goesOn is called: only who reads all of it asks
// for that. Whoever waits for it longer than anybody should fails the test.
func (h *Host) HoldLists(t testing.TB) (goesOn func()) {
	until := make(chan struct{})
	opens := sync.OnceFunc(func() {
		h.lists.Store((<-chan struct{})(nil))
		close(until)
	})
	h.lists.Store((<-chan struct{})(until))
	late := time.AfterFunc(20*time.Second, func() {
		t.Error("somebody waits until the whole project was read")
		opens()
	})
	return func() {
		late.Stop()
		opens()
	}
}

func (h *Host) label(name string) int {
	at := slices.IndexFunc(h.labels, func(l string) bool { return strings.EqualFold(l, name) })
	if at < 0 {
		h.labels = append(h.labels, name)
		at = len(h.labels) - 1
	}
	return at + 101
}

// The words of a refusal: https://docs.github.com/en/rest/using-the-rest-api/troubleshooting-the-rest-api,
// https://docs.gitlab.com/api/rest/troubleshooting/, https://docs.gitea.com/development/oauth2-provider
var refusals = map[string]map[int]string{
	"github": {401: `{"message":"Bad credentials"}`, 403: `{"message":"Resource not accessible by personal access token"}`, 404: `{"message":"Not Found"}`, 410: `{"message":"Issues are disabled for this repo"}`},
	"gitlab": {401: `{"message":"401 Unauthorized"}`, 403: `{"error":"insufficient_scope","error_description":"The request requires higher privileges than provided by the access token.","scope":"api"}`, 404: `{"message":"404 Not found"}`},
	"gitea":  {401: `{"message":"user does not exist [uid: 0, name: ]"}`, 403: `{"message":"token does not have at least one of required scope(s): [write:issue]"}`, 404: `{"message":"The target couldn't be found."}`},
}

type answer struct {
	w    http.ResponseWriter
	kind string
}

func (a answer) no(status int) {
	a.w.WriteHeader(status)
	_, _ = io.WriteString(a.w, refusals[a.kind][status])
}

func (a answer) say(status int, what any) {
	a.w.Header().Set("Content-Type", "application/json")
	a.w.WriteHeader(status)
	if status != http.StatusNoContent {
		_ = json.NewEncoder(a.w).Encode(what)
	}
}

var (
	base = map[string]string{"github": "/api/v3/repos/ada/app", "gitlab": "/api/v4/projects/ada%2Fapp", "gitea": "/api/v1/repos/ada/app"}
	user = map[string]string{"github": "/api/v3/user", "gitlab": "/api/v4/user", "gitea": "/api/v1/user"}
	path = regexp.MustCompile(`^(?:/issues(?:/(\d+))?)?(/labels|/comments|/notes|/assignees)?(?:/([^/]+))?$`)
)

// Lost is an answer that does not come back.
const Lost = -1

func (h *Host) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.Before != nil {
		h.Before(r)
	}
	if h.Breaks != nil {
		switch how := h.Breaks(r); how {
		case 0:
		case Lost:
			h.serves(httptest.NewRecorder(), r)
			answer{w: w, kind: h.Kind}.no(http.StatusBadGateway)
			return
		default:
			answer{w: w, kind: h.Kind}.no(how)
			return
		}
	}
	h.serves(w, r)
}

func (h *Host) serves(w http.ResponseWriter, r *http.Request) {
	if code := h.Code.Load(); code != nil && (strings.HasSuffix(r.URL.Path, "/info/refs") || strings.HasSuffix(r.URL.Path, "/git-upload-pack")) {
		(*code).ServeHTTP(w, r)
		return
	}
	if until, holds := h.held.Load().(<-chan struct{}); holds && until != nil {
		<-until
	}
	if until, holds := h.lists.Load().(<-chan struct{}); holds && until != nil && r.Method == http.MethodGet && ofAll.MatchString(r.URL.Path) {
		<-until
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.came++
	body, _ := io.ReadAll(r.Body)
	a := answer{w: w, kind: h.Kind}
	if r.Method != http.MethodGet {
		defer h.remember(h.snapshot())
		h.asked = append(h.asked, strings.TrimSpace(r.Method+" "+strings.TrimPrefix(r.URL.EscapedPath(), base[h.Kind])+" "+string(body)))
	}
	if h.down != 0 {
		a.no(h.down)
		return
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), map[string]string{"gitea": "token "}[h.Kind])
	if h.Kind != "gitea" {
		token = strings.TrimPrefix(token, "Bearer ")
	}
	if basic, is := strings.CutPrefix(token, "Basic "); is && h.Kind == "gitea" { // a name and a password
		plain, _ := base64.StdEncoding.DecodeString(basic)
		_, token, _ = strings.Cut(string(plain), ":")
	}
	who, known := h.login(token)
	switch {
	case !known:
		a.no(401)
		return
	case r.URL.Path == user[h.Kind]:
		name := map[string]string{"ada": "Ada Lovelace"}[who]
		a.say(200, map[string]any{"id": 7, "login": who, "username": who, "name": name, "full_name": name})
		return
	case h.Kind == "gitea" && r.URL.Path == "/api/v1/user/repos": // the one that is here, also as the new one
		if its := h.repoOf("ada", true); r.Method == http.MethodPost {
			a.say(201, its)
		} else {
			a.say(200, []any{its})
		}
		return
	case h.Kind == "gitlab" && r.URL.Path == "/api/v4/users": // https://docs.gitlab.com/api/users/
		found := []any{}
		if i := slices.Index(People, r.URL.Query().Get("username")); i >= 0 {
			found = append(found, person("gitlab", People[i]))
		}
		a.say(200, found)
		return
	}
	var sent map[string]any
	_ = json.Unmarshal(body, &sent)
	if at := fmt.Sprintf("/api/v4/projects/%d/merge_requests", h.labID(who)); h.Kind == "gitlab" && r.Method == http.MethodPost && r.URL.Path == at {
		h.open(a, who, fmt.Sprint(sent["source_branch"]), fmt.Sprint(sent["target_branch"]), fmt.Sprint(sent["title"]), fmt.Sprint(sent["description"]))
		return
	}
	rest, there := strings.CutPrefix(r.URL.EscapedPath(), base[h.Kind])
	if !there || token == "" && (h.Private || r.Method != http.MethodGet) {
		a.no(404)
		return
	}
	if (token != h.Reads || r.Method == http.MethodGet) && h.answerPull(a, r, who, rest, token == h.Token, sent) {
		return
	}
	if r.Method != http.MethodGet && token != h.Token {
		a.no(403)
		return
	}
	if strings.HasPrefix(rest, "/statuses/") && r.Method == http.MethodPost { // a status at a commit, the same path at all three
		a.say(201, map[string]any{"id": 1})
		return
	}
	if h.answerFile(a, r, rest, sent) || !h.Off && h.answerMilestone(a, r, rest, sent) {
		return
	}
	if h.Off {
		a.no(map[string]int{"github": 410, "gitlab": 403, "gitea": 404}[h.Kind])
		return
	}
	m := path.FindStringSubmatch(rest)
	if m == nil {
		a.no(404)
		return
	}
	var issue *Issue
	if number, _ := strconv.Atoi(m[1]); number > 0 {
		if number > len(h.issues) {
			if h.Kind == "gitea" && m[2] == "/comments" && r.Method == http.MethodPost {
				a.no(500) // no description says so; 1.21.11 does it
			} else {
				a.no(404)
			}
			return
		}
		if issue = h.issues[number-1]; issue.lost {
			a.no(404)
			return
		}
	}
	last, _ := url.PathUnescape(m[3])
	switch {
	case h.Kind == "github" && issue == nil && last == "events":
		a.say(200, page(a.w, r, "per_page", 100, h.eventsOfAll()))
		return
	case h.Kind == "github" && issue != nil && last == "events":
		a.say(200, page(a.w, r, "per_page", 100, h.eventsOf(issue)))
		return
	case h.Kind == "gitea" && issue != nil && last == "timeline":
		a.say(200, page(a.w, r, "limit", h.Largest, h.timeline(r, issue)))
		return
	}
	switch h.Kind {
	case "github":
		h.github(a, r, issue, m[2], last, sent)
	case "gitlab":
		h.gitlab(a, r, issue, m[2], sent)
	case "gitea":
		h.gitea(a, r, issue, m[2], last, sent)
	}
}

func person(kind, name string) map[string]any {
	if name == "" {
		return map[string]any{}
	}
	id := slices.Index(People, name) + 1
	if kind == "gitlab" {
		return map[string]any{"id": id, "username": name}
	}
	return map[string]any{"id": id, "login": name}
}

// page is a part of a list, as the query asks for it.
func page[T any](w http.ResponseWriter, r *http.Request, size string, largest int, all []T) []T {
	n, _ := strconv.Atoi(r.URL.Query().Get("page"))
	per, _ := strconv.Atoi(r.URL.Query().Get(size))
	if per <= 0 || per > largest {
		per = largest
	}
	from := min(max(n-1, 0)*per, len(all))
	if from+per < len(all) { // RFC 8288, as each of them says it
		next := *r.URL
		is := next.Query()
		is.Set("page", strconv.Itoa(max(n, 1)+1))
		next.RawQuery = is.Encode()
		w.Header().Set("Link", "<"+next.String()+`>; rel="next"`)
	}
	return all[from:min(from+per, len(all))]
}

// ListStands lets the lists show from now on what there is now, as the one of GitHub does for a while.
func (h *Host) ListStands() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.before = []*Issue{}
	for _, i := range h.issues {
		copied := *i
		copied.Labels, copied.Assignees = slices.Clone(i.Labels), slices.Clone(i.Assignees)
		h.before = append(h.before, &copied)
	}
}

// list has the newest issues first, as all three do.
func (h *Host) list(r *http.Request, open string, pulls bool) (found []*Issue) {
	state := r.URL.Query().Get("state")
	issues := h.issues
	if h.before != nil {
		issues = h.before
	}
	for _, i := range slices.Backward(issues) {
		if (state == "all" || i.Closed == (state != open)) && (pulls || !i.Pull) && !i.lost &&
			since(r, map[string]string{"gitlab": "updated_after"}[h.Kind], i.updated()) && since(r, "since", i.updated()) {
			found = append(found, i)
		}
	}
	if q := r.URL.Query(); q.Get("direction") == "asc" || h.Kind == "gitlab" && q.Get("sort") == "asc" {
		slices.Reverse(found)
	}
	return found
}

const closedAt = "2026-12-03T10:00:00Z"

// hub is an issue as GitHub and Gitea write it.
func (h *Host) hub(i *Issue) map[string]any {
	to := map[string]any{"number": i.Number, "title": i.Title, "body": i.Text, "state": "open", "html_url": fmt.Sprintf("%s/issues/%d", h.Repo(), i.Number),
		"user": person(h.Kind, "grace"), "labels": h.hubLabels(i.Labels), "comments": len(i.Comments), "created_at": i.created(), "updated_at": i.updated()}
	to["closed_at"] = nil
	if i.Closed {
		to["state"], to["closed_at"] = "closed", when(i.Ended, closedAt)
		if h.Kind == "github" {
			to["state_reason"] = cmp.Or(i.Reason, "completed")
		}
	}
	var assignees []any // Gitea writes null for none
	if h.Kind == "github" {
		assignees = []any{}
	}
	for _, name := range i.Assignees {
		assignees = append(assignees, person(h.Kind, name))
	}
	to["assignees"], to["milestone"] = assignees, h.stoneOf(i)
	if i.Pull {
		to["pull_request"] = map[string]any{"html_url": "x"}
	} else if h.Kind == "gitea" {
		to["pull_request"] = nil
	}
	return to
}

func (h *Host) hubLabels(names []string) []any {
	labels := []any{}
	for _, l := range names {
		labels = append(labels, map[string]any{"id": h.label(l), "name": l, "color": "00aabb"})
	}
	return labels
}

func (h *Host) hubChange(i *Issue, sent map[string]any) {
	if s, is := sent["title"].(string); is {
		i.Title = s
	}
	if s, is := sent["body"].(string); is {
		i.Text = s
	}
	if s, is := sent["state"].(string); is {
		i.Closed, i.Reason = s == "closed", ""
		if why, is := sent["state_reason"].(string); is && h.Kind == "github" && i.Closed {
			i.Reason = why
		}
	}
	h.puts(i, sent, "milestone")
}

func comments(kind string, i *Issue) (all []any) {
	all = []any{}
	for n, text := range i.Comments {
		var at time.Time
		if n < len(i.said) {
			at = i.said[n]
		}
		all = append(all, map[string]any{"id": n + 1, "body": text, "created_at": when(at, "2026-12-01T10:00:00Z"), "system": false,
			"user": person(kind, "grace"), "author": person(kind, "grace")})
	}
	return all
}

// with adds a label to an issue, unless it has it.
func (i *Issue) with(label string) {
	if !slices.ContainsFunc(i.Labels, func(l string) bool { return strings.EqualFold(l, label) }) {
		i.Labels = append(i.Labels, label)
	}
}

func texts(list any) (all []string) {
	some, _ := list.([]any)
	for _, one := range some {
		all = append(all, fmt.Sprint(one))
	}
	return all
}

// github: https://docs.github.com/en/rest/issues/issues, https://docs.github.com/en/rest/issues/labels,
// https://docs.github.com/en/rest/issues/comments
func (h *Host) github(a answer, r *http.Request, i *Issue, part, last string, sent map[string]any) {
	switch {
	case i == nil && part == "" && r.Method == http.MethodGet: // "GitHub's REST API considers every pull request an issue"
		all := []any{}
		for _, i := range page(a.w, r, "per_page", 100, h.list(r, "open", true)) {
			all = append(all, h.hub(i))
		}
		a.say(200, all)
	case i == nil && part == "" && r.Method == http.MethodPost:
		i := &Issue{Number: len(h.issues) + 1}
		h.issues = append(h.issues, i)
		h.hubChange(i, sent)
		a.say(201, h.hub(i))
	case i == nil:
		a.no(404)
	case part == "" && r.Method == http.MethodGet:
		a.say(200, h.hub(i))
	case part == "" && r.Method == http.MethodPatch:
		h.hubChange(i, sent)
		if names, is := sent["assignees"]; is { // one who may not is "silently dropped"
			i.Assignees = slices.DeleteFunc(texts(names), func(n string) bool { return !slices.Contains(People, n) })
		}
		a.say(200, h.hub(i))
	case part == "/comments" && r.Method == http.MethodGet: // "ordered by ascending ID"
		a.say(200, page(a.w, r, "per_page", 100, comments("github", i)))
	case part == "/comments" && r.Method == http.MethodPost:
		i.Comments = append(i.Comments, fmt.Sprint(sent["body"]))
		if at := slices.IndexFunc(h.pulls, func(p *Pull) bool { return p.Number == i.Number }); at >= 0 {
			h.pulls[at].Comments = i.Comments
		}
		a.say(201, map[string]any{"id": len(i.Comments)})
	case part == "/labels" && r.Method == http.MethodGet:
		a.say(200, h.hubLabels(i.Labels))
	case part == "/labels" && r.Method == http.MethodPost: // one that is not in the repository is made
		for _, l := range texts(sent["labels"]) {
			i.with(h.labels[h.label(l)-101])
		}
		a.say(200, h.hubLabels(i.Labels))
	case part == "/labels" && r.Method == http.MethodDelete: // 404 "if the label does not exist"
		at := slices.IndexFunc(i.Labels, func(l string) bool { return strings.EqualFold(l, last) })
		if at < 0 {
			a.no(404)
			return
		}
		i.Labels = slices.Delete(i.Labels, at, at+1)
		a.say(200, h.hubLabels(i.Labels))
	default:
		a.no(404)
	}
}

// quick is a line that GitLab runs as a command and takes out of the text.
// https://docs.gitlab.com/user/project/quick_actions/
var quick = regexp.MustCompile(`(?m)^/(close)[ \t]*$\n?`)

func (i *Issue) run(text string) string {
	if text = strings.ReplaceAll(text, "\r", ""); quick.MatchString(text) {
		i.Closed = true
	}
	return quick.ReplaceAllString(text, "")
}

// gitlab: https://docs.gitlab.com/api/issues/, https://docs.gitlab.com/api/notes/
func (h *Host) gitlab(a answer, r *http.Request, i *Issue, part string, sent map[string]any) {
	write := func(i *Issue) map[string]any {
		to := map[string]any{"id": 9000 + i.Number, "iid": i.Number, "title": i.Title, "description": i.Text, "state": "opened", "web_url": fmt.Sprintf("%s/-/issues/%d", h.Repo(), i.Number),
			"author": person("gitlab", "grace"), "user_notes_count": len(i.Comments), "created_at": i.created(), "updated_at": i.updated()}
		to["closed_at"] = nil
		if i.Closed {
			to["state"], to["closed_at"] = "closed", when(i.Ended, closedAt)
		}
		labels, assignees := []any{}, []any{}
		for _, l := range i.Labels {
			if r.URL.Query().Get("with_labels_details") == "true" {
				labels = append(labels, map[string]any{"id": h.label(l), "name": l, "color": "#00AABB", "text_color": "#FFFFFF"})
			} else {
				labels = append(labels, l)
			}
		}
		for _, name := range i.Assignees {
			assignees = append(assignees, person("gitlab", name))
		}
		to["labels"], to["assignees"], to["milestone"] = labels, assignees, h.stoneOf(i)
		return to
	}
	switch {
	case i == nil && part == "" && r.Method == http.MethodGet:
		all := []any{}
		for _, i := range page(a.w, r, "per_page", 100, h.list(r, "opened", false)) {
			all = append(all, write(i))
		}
		a.say(200, all)
	case i == nil && part == "" && r.Method == http.MethodPost:
		i := &Issue{Number: len(h.issues) + 1, Title: fmt.Sprint(sent["title"])}
		h.issues = append(h.issues, i)
		i.Text = i.run(fmt.Sprint(sent["description"]))
		a.say(201, write(i))
	case i == nil:
		a.no(404)
	case part == "" && r.Method == http.MethodGet:
		a.say(200, write(i))
	case part == "" && r.Method == http.MethodPut:
		if s, is := sent["title"].(string); is {
			i.Title = s
		}
		if s, is := sent["description"].(string); is {
			i.Text = i.run(s)
		}
		switch sent["state_event"] {
		case "close":
			i.Closed = true
		case "reopen":
			i.Closed = false
		}
		if ids, is := sent["assignee_ids"].([]any); is { // "Set to 0 ... to unassign all assignees"
			i.Assignees = nil
			for _, id := range ids {
				if n, _ := id.(float64); n > 0 && int(n) <= len(People) {
					i.Assignees = append(i.Assignees, People[int(n)-1])
				}
			}
		}
		h.puts(i, sent, "milestone_id")
		add, _ := sent["add_labels"].(string)
		for l := range strings.SplitSeq(add, ",") { // "If a label does not already exist, this creates a new project label"
			if l != "" {
				i.with(h.labels[h.label(l)-101])
			}
		}
		remove, _ := sent["remove_labels"].(string)
		i.Labels = slices.DeleteFunc(i.Labels, func(l string) bool { return slices.Contains(strings.Split(remove, ","), l) })
		a.say(200, write(i))
	case part == "/notes" && r.Method == http.MethodGet: // with what GitLab itself writes there
		all := comments("gitlab", i)
		all = append(all, map[string]any{"id": 999, "body": "added ~5 label", "system": true, "created_at": "2026-12-03T10:00:00Z", "author": person("gitlab", "ada")})
		if r.URL.Query().Get("sort") == "desc" {
			slices.Reverse(all)
		}
		a.say(200, page(a.w, r, "per_page", 100, all))
	case part == "/notes" && r.Method == http.MethodPost:
		if text := i.run(fmt.Sprint(sent["body"])); text != "" {
			i.Comments = append(i.Comments, text)
		}
		a.say(201, map[string]any{"id": len(i.Comments)})
	default:
		a.no(404)
	}
}

// gitea is as version 1.21 answers, the oldest one that Agenity works with: a label is given
// by its number alone. The one that Agenity starts itself takes that too.
// https://gitea.com/swagger.v1.json, https://codeberg.org/swagger.v1.json
func (h *Host) gitea(a answer, r *http.Request, i *Issue, part, last string, sent map[string]any) {
	switch {
	case i == nil && part == "/assignees" && r.Method == http.MethodGet: // "Return all users that have write access and can be assigned to issues"
		all := []any{}
		for _, name := range People {
			all = append(all, person("gitea", name))
		}
		a.say(200, all)
	case i == nil && part == "/labels" && r.Method == http.MethodGet:
		a.say(200, page(a.w, r, "limit", h.Largest, h.hubLabels(h.labels)))
	case i == nil && part == "/labels" && r.Method == http.MethodPost: // it makes a second one of the same name
		name, _ := sent["name"].(string)
		if color, _ := sent["color"].(string); name == "" || color == "" {
			a.no(422)
			return
		}
		h.labels = append(h.labels, name)
		a.say(201, map[string]any{"id": len(h.labels) + 100, "name": name, "color": "00aabb"})
	case i == nil && part == "" && r.Method == http.MethodGet:
		all := []any{}
		for _, i := range page(a.w, r, "limit", h.Largest, h.list(r, "open", r.URL.Query().Get("type") != "issues")) {
			all = append(all, h.hub(i))
		}
		a.say(200, all)
	case i == nil && part == "" && r.Method == http.MethodPost:
		i := &Issue{Number: len(h.issues) + 1}
		h.issues = append(h.issues, i)
		h.hubChange(i, sent)
		a.say(201, h.hub(i))
	case i == nil:
		a.no(404)
	case part == "" && r.Method == http.MethodGet:
		a.say(200, h.hub(i))
	case part == "" && r.Method == http.MethodPatch:
		one, given := sent["assignee"].(string)
		names := texts(sent["assignees"])
		if one != "" {
			names = append(names, one)
		}
		if slices.ContainsFunc(names, func(n string) bool { return !slices.Contains(People, n) }) {
			a.no(500) // no description says so; 1.21.11 and 28.5.0 do it
			return
		}
		h.hubChange(i, sent)
		if given || len(names) > 0 { // an empty list alone counts as none given
			i.Assignees = names
		}
		a.say(201, h.hub(i))
	case part == "/comments" && r.Method == http.MethodGet: // all of them, it knows no pages here
		a.say(200, comments("gitea", i))
	case part == "/comments" && r.Method == http.MethodPost:
		i.Comments = append(i.Comments, fmt.Sprint(sent["body"]))
		if at := slices.IndexFunc(h.pulls, func(p *Pull) bool { return p.Number == i.Number }); at >= 0 {
			h.pulls[at].Comments = i.Comments
		}
		a.say(201, map[string]any{"id": len(i.Comments)})
	case part == "/labels" && r.Method == http.MethodGet:
		a.say(200, h.hubLabels(i.Labels))
	case part == "/labels" && r.Method == http.MethodPost:
		numbers, _ := sent["labels"].([]any)
		for _, n := range numbers {
			id, is := n.(float64)
			if !is {
				a.no(422)
				return
			}
			if at := int(id) - 101; at >= 0 && at < len(h.labels) {
				i.with(h.labels[at])
			}
		}
		a.say(200, h.hubLabels(i.Labels))
	case part == "/labels" && r.Method == http.MethodDelete:
		id, err := strconv.Atoi(last)
		if err != nil || id-101 < 0 || id-101 >= len(h.labels) {
			a.no(422)
			return
		}
		i.Labels = slices.DeleteFunc(i.Labels, func(l string) bool { return strings.EqualFold(l, h.labels[id-101]) })
		a.say(204, nil)
	default:
		a.no(404)
	}
}
