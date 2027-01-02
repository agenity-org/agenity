package connectors

import (
	"cmp"
	"context"
	"crypto/sha1" // the name that Git gives to a file
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/forge"
)

// What an adapter for a Git service is asked, and what Agenity believes of its answers. The calls stand in docs/PLUGINS.md,
// in one table. An answer that is about something else than the question is refused, and the person reads which one it was.

// byOthers is a Git service for which an adapter speaks.
type byOthers struct {
	name, home, api string
	facts           forge.Facts
}

func (a byOthers) API(home string) string {
	if home == "" || home != a.home { // an account is for one server, and this connector speaks with one
		return ""
	}
	return a.api
}

func (byOthers) In(api, path string) string { return api + inRepository + url.PathEscape(path) }

func (a byOthers) Repository(at forge.Server) forge.Repository {
	if a.facts.NoTickets != "" {
		return nil
	}
	return throughAdapter{at, a}
}

// lies says which answer is not one to its question.
func lies(name, says string, about ...any) error {
	return forge.Refusal{Status: http.StatusBadGateway, Words: "The adapter of " + name + " " + fmt.Sprintf(says, about...)}
}

// said makes a sentence for a person of what the adapter itself got wrong or cannot do.
func said(name, call string, err error) error {
	var no *Misbehaved
	var refused *forge.HTTPError
	switch {
	case errors.As(err, &no):
		return forge.Refusal{Status: http.StatusBadGateway, Words: no.says}
	case errors.Is(err, forge.ErrNoAnswer):
		return lies(name, "gives an answer to %s that Agenity does not understand.", call)
	case errors.As(err, &refused) && refused.Status == http.StatusNotImplemented:
		return notThere{forge.Refusal{Status: http.StatusUnprocessableEntity, Words: itsWords(name, refused.Said)}}
	}
	if refused != nil && refused.Status == http.StatusGatewayTimeout { // as every other service that is not there
		return fmt.Errorf("%s does not answer its adapter: %s", name, refused.Said)
	}
	return err
}

// notThere is the sentence of a service that has no such thing.
type notThere struct{ forge.Refusal }

func (n notThere) Unwrap() error { return n.Refusal }

// itsWords is the sentence that an adapter says in {"message": "..."}, when a person can read it, and that the adapter says it.
func itsWords(name, answer string) string {
	var is struct{ Message string }
	if json.Unmarshal([]byte(answer), &is) != nil || is.Message == "" || line("message", is.Message, 200) != nil {
		return name + " does not have that."
	}
	return "The adapter of " + name + " says: " + sentence(is.Message)
}

// branch is one as an adapter names it. From here the name goes on into the words for an agent, and from there to a command
// line. So nobody gets it but through name.
type branch struct{ says string }

func (b *branch) UnmarshalJSON(is []byte) error { return json.Unmarshal(is, &b.says) }

// Git allows more than this. What a shell reads as another command and what git reads as an option is not among it.
var isBranch = regexp.MustCompile(`^[\pL\pN_][\pL\pM\pN_./@+=#,%-]{0,249}$`)

// name is what it is called for the rest of Agenity, "" for the main one. what has it, in words for a person.
func (b branch) name(of, what string) (string, error) {
	if b.says != "" && (!isBranch.MatchString(b.says) || strings.Contains(b.says, "..") || strings.Contains(b.says, "//")) {
		return "", noBranch{lies(of, "gives %s the branch %q. Agenity takes no such name: git or a shell can read something else in it.", what, short(b.says))}
	}
	return b.says, nil
}

// noBranch is a name that is none. In a list it hides nothing but the one thing that has it: a stranger can have called it so.
type noBranch struct{ error }

func (n noBranch) Unwrap() error { return n.error }

// person is the name of somebody at the service as a page shows it: one line, and in the place of a sign that nobody would
// see stands one that says so.
type person string

func (p *person) UnmarshalJSON(is []byte) error {
	var says string
	if err := json.Unmarshal(is, &says); err != nil {
		return err
	}
	*p = person(short(strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return unicode.ReplacementChar
	}, says)))
	return nil
}

// has is err, but nil for what the service does not have: then there is nothing of it.
func has(err error) error {
	var not notThere
	if errors.As(err, &not) {
		return nil
	}
	return err
}

func (a byOthers) ask(ctx context.Context, at forge.Server, method, path string, send, out any) error {
	return said(a.name, method+" "+path, at.AskAt(ctx, method, at.API+path, send, out))
}

func (a byOthers) Whose(ctx context.Context, at forge.Server) (forge.Person, error) {
	var who struct{ Login, Name, Email string }
	if err := a.ask(ctx, at, http.MethodGet, "/account", nil, &who); err != nil {
		return forge.Person{}, err
	}
	if who.Login == "" {
		return forge.Person{}, lies(a.name, "does not say whose account it is: login is missing.")
	}
	for _, is := range [][2]string{{"login", who.Login}, {"name", who.Name}, {"email", who.Email}} {
		if err := line(is[0], is[1], 200); err != nil {
			return forge.Person{}, lies(a.name, "gives the account as %q: %v.", short(is[1]), err)
		}
	}
	return forge.Person{Login: who.Login, Name: who.Name, Address: who.Email}, nil
}

// theRepository is one as an adapter says it.
type theRepository struct {
	Path    string    `json:"path"`
	Branch  branch    `json:"branch"`
	Private *bool     `json:"private"`
	Updated time.Time `json:"updated"`
	Writes  bool      `json:"writes"`  // the account may
	Tickets *bool     `json:"tickets"` // false: they are switched off there
}

var isRepository = regexp.MustCompile(`^[A-Za-z0-9_~][A-Za-z0-9_.~-]*(/[A-Za-z0-9_~][A-Za-z0-9_.~-]*)+$`)

// repo is what it is for the rest of Agenity. Its address is made here, so no answer leads git to another server.
func (a byOthers) repo(is theRepository) (forge.Repo, error) {
	parts := strings.Split(is.Path, "/")
	if len(is.Path) > 300 || !isRepository.MatchString(is.Path) || len(parts) > 2 && !a.facts.Nested {
		return forge.Repo{}, lies(a.name, "names a repository with the path %q. It is owner/name.", short(is.Path))
	}
	main, err := is.Branch.name(a.name, "the repository "+is.Path)
	if err != nil {
		return forge.Repo{}, err
	}
	return forge.Repo{Name: parts[len(parts)-1], FullName: is.Path, DefaultBranch: main, UpdatedAt: is.Updated,
		Visibility: forge.Visibility(is.Private != nil && *is.Private), CloneURL: a.home + "/" + is.Path}, nil
}

func (a byOthers) Repositories(ctx context.Context, at forge.Server) (me forge.Identity, all []forge.Org, err error) {
	who, err := a.Whose(ctx, at)
	if err != nil {
		return me, nil, err
	}
	me = forge.Identity{Login: who.Login, DisplayName: who.Name, Email: who.Address}
	some, err := every(a.name, "repositories", func(r theRepository) string { return r.Path }, func(page int) (is []theRepository, more bool, err error) {
		var said struct {
			Repositories []theRepository
			More         bool
		}
		err = a.ask(ctx, at, http.MethodGet, fmt.Sprintf("/repositories?page=%d", page), nil, &said)
		return said.Repositories, said.More, err
	})
	if err != nil {
		return me, nil, err
	}
	owners := forge.OwnersWith(me)
	for _, one := range some {
		r, err := a.repo(one)
		if errors.As(err, new(noBranch)) { // whoever takes it reads that
			one.Branch = branch{}
			r, err = a.repo(one)
		}
		if err != nil {
			return me, nil, err
		}
		owners.Has(strings.TrimSuffix(r.FullName, "/"+r.Name), r)
	}
	return me, owners.List(), nil
}

func (a byOthers) Create(ctx context.Context, at forge.Server, name string, private bool) (forge.Repo, error) {
	var made theRepository
	err := a.ask(ctx, at, http.MethodPost, "/repositories", map[string]any{"name": name, "private": private}, &made)
	if forge.Status(err) == http.StatusConflict {
		return forge.Repo{}, fmt.Errorf("%w: %w", forge.ErrNameTaken, err)
	} else if err != nil {
		return forge.Repo{}, err
	}
	r, err := a.repo(made)
	if err == nil && private && r.Visibility != "private" {
		err = lies(a.name, "has made the repository %s, and it does not say that it is private.", r.FullName)
	}
	return r, err
}

// mostSides are the pages of a list of which all is needed. One with more has no end.
const mostSides = 100

// every reads a list to its end. key tells two of its things apart.
func every[T any, K comparable](name, what string, key func(T) K, get func(page int) (some []T, more bool, err error)) (all []T, err error) {
	seen := map[K]bool{}
	for page := 1; page <= mostSides; page++ {
		some, more, err := get(page)
		if err != nil {
			return nil, err
		}
		was := len(seen)
		for _, one := range some {
			if k := key(one); !seen[k] {
				seen[k] = true
				all = append(all, one)
			}
		}
		if !more {
			return all, nil
		}
		if len(seen) == was {
			break // it gives the same page again
		}
	}
	return nil, lies(name, "gives a list of %s that has no end.", what)
}

// short is the beginning of what somebody else says.
func short(text string) string {
	if is := []rune(text); len(is) > 80 {
		return string(is[:80]) + "…"
	}
	return text
}

// throughAdapter is a repository at such a service.
type throughAdapter struct {
	forge.Server
	a byOthers
}

var _ forge.Repository = throughAdapter{}

func (r throughAdapter) ask(ctx context.Context, method, path string, send, out any) error {
	return said(r.a.name, method+" "+cmp.Or(path, "/"), r.Ask(ctx, method, path, send, out))
}

func (r throughAdapter) lies(says string, about ...any) error { return lies(r.a.name, says, about...) }

// page is the address of the repository for a browser.
func (r throughAdapter) page() string { return r.a.home + "/" + r.Path }

// inside refuses the address of something else.
func (r throughAdapter) inside(what, address string) error {
	if address == "" || strings.HasPrefix(strings.ToLower(address), strings.ToLower(r.page())+"/") && line("url", address, 2000) == nil && !strings.Contains(address, "..") {
		return nil
	}
	return r.lies("gives %s the address %q. That is not in the repository %s.", what, short(address), r.Path)
}

// link is an address behind that of the repository, by the facts of the service.
func (r throughAdapter) link(path string, is ...string) string {
	if path == "" {
		return ""
	}
	return r.page() + strings.NewReplacer(is...).Replace(path)
}

type ticket struct {
	Number    int           `json:"number"`
	Title     string        `json:"title"`
	Text      string        `json:"text"`
	Closed    bool          `json:"closed"`
	Dropped   bool          `json:"dropped"`
	Labels    []forge.Label `json:"labels"`
	Author    person        `json:"author"`
	Assignees []person      `json:"assignees"`
	URL       string        `json:"url"`
	Comments  int           `json:"comments"`
	Created   time.Time     `json:"created"`
	Updated   time.Time     `json:"updated"`
	Ended     *time.Time    `json:"ended"`
	Epic      *epic         `json:"epic"`
	Pull      bool          `json:"pull"` // it is none: the number is that of a pull request
}

func (r throughAdapter) ticket(is ticket, asked int) (forge.Issue, error) {
	if is.Number < 1 || asked != 0 && is.Number != asked {
		return forge.Issue{}, r.lies("gives ticket #%d, and the question was about #%d.", is.Number, asked)
	}
	if is.Pull {
		return forge.Issue{}, forge.NoTicket(is.Number)
	}
	if err := r.inside(fmt.Sprintf("ticket #%d", is.Number), is.URL); err != nil {
		return forge.Issue{}, err
	}
	to := forge.Issue{Number: is.Number, Title: is.Title, Text: is.Text, Closed: is.Closed, Labels: is.Labels, Author: string(is.Author),
		URL: is.URL, Comments: is.Comments, Created: is.Created, Updated: is.Updated, Dropped: is.Closed && is.Dropped}
	for _, who := range is.Assignees {
		to.Assignees = append(to.Assignees, string(who))
	}
	if is.Closed {
		to.Ended = is.Ended
	}
	if is.Epic != nil && is.Epic.Number != 0 {
		e, err := r.epic(*is.Epic)
		if err != nil {
			return to, err
		}
		to.Epic = &e
	}
	return to, nil
}

func (r throughAdapter) tickets(ctx context.Context, query string, page int) (found []forge.Issue, more bool, err error) {
	var is struct {
		Tickets []ticket
		More    bool
	}
	if err := r.ask(ctx, http.MethodGet, fmt.Sprintf("/tickets?%s&page=%d", query, page), nil, &is); err != nil {
		return nil, false, err
	}
	for _, one := range is.Tickets {
		if one.Pull {
			continue
		}
		i, err := r.ticket(one, 0)
		if err != nil {
			return nil, false, err
		}
		found = append(found, i)
	}
	return found, is.More, nil
}

func (r throughAdapter) List(ctx context.Context, state string) ([]forge.Issue, bool, error) {
	last := false
	return forge.Pages(0, func(page int) ([]forge.Issue, int, error) {
		if last {
			return nil, 0, nil
		}
		found, more, err := r.tickets(ctx, "state="+state, page)
		last = !more
		return found, len(found), err
	})
}

func (r throughAdapter) Changed(ctx context.Context, since time.Time) ([]forge.Issue, error) {
	return every(r.a.name, "tickets", func(i forge.Issue) int { return i.Number }, func(page int) ([]forge.Issue, bool, error) {
		return r.tickets(ctx, "state=all"+forge.After("since", since), page)
	})
}

func (r throughAdapter) one(ctx context.Context, method, path string, send any, asked int) (forge.Issue, error) {
	var is ticket
	if err := r.ask(ctx, method, path, send, &is); err != nil {
		return forge.Issue{}, err
	}
	return r.ticket(is, asked)
}

func (r throughAdapter) Read(ctx context.Context, number int) (forge.Issue, error) {
	return r.one(ctx, http.MethodGet, fmt.Sprintf("/tickets/%d", number), nil, number)
}

func (r throughAdapter) Create(ctx context.Context, title, text string) (forge.Issue, error) {
	return r.one(ctx, http.MethodPost, "/tickets", map[string]any{"title": title, "text": text}, 0)
}

func (r throughAdapter) Change(ctx context.Context, number int, to forge.Change) (forge.Issue, error) {
	send := map[string]any{}
	if to.Title != nil {
		send["title"] = *to.Title
	}
	if to.Text != nil {
		send["text"] = *to.Text
	}
	if to.Closed != nil {
		send["closed"], send["dropped"] = *to.Closed, *to.Closed && to.Dropped
	}
	if to.Assignee != nil {
		send["assignee"] = *to.Assignee
	}
	if to.Epic != nil {
		send["epic"] = *to.Epic
	}
	is, err := r.patch(ctx, number, send)
	if forge.Status(err) == http.StatusUnprocessableEntity && to.Assignee != nil && *to.Assignee != "" {
		err = r.Nobody(*to.Assignee)
	}
	return is, err
}

// labeling is held while a label is given, one lock for each repository: two agents that move their first tickets at once
// would each make one of that name.
var labeling sync.Map

func (r throughAdapter) patch(ctx context.Context, number int, send map[string]any) (forge.Issue, error) {
	if send["gives"] != nil {
		lock, _ := labeling.LoadOrStore(r.Repo, &sync.Mutex{})
		lock.(*sync.Mutex).Lock()
		defer lock.(*sync.Mutex).Unlock()
	}
	return r.one(ctx, http.MethodPatch, fmt.Sprintf("/tickets/%d", number), send, number)
}

func carries(i forge.Issue, name string) bool {
	return slices.ContainsFunc(i.Labels, func(l forge.Label) bool { return strings.EqualFold(l.Name, name) })
}

func (r throughAdapter) Relabel(ctx context.Context, number int, gets forge.Label, loses func(forge.Label) bool) error {
	was, err := r.Read(ctx, number)
	if err != nil {
		return err
	}
	leaves := []string{}
	for _, l := range was.Labels {
		if loses(l) {
			leaves = append(leaves, l.Name)
		}
	}
	send := map[string]any{"takes": leaves}
	if gets.Name != "" && !carries(was, gets.Name) {
		send["gives"] = []forge.Label{gets}
	} else if len(leaves) == 0 {
		return nil
	}
	now, err := r.patch(ctx, number, send)
	if err == nil && (gets.Name != "" && !carries(now, gets.Name) || slices.ContainsFunc(now.Labels, loses)) {
		err = r.MayNot()
	}
	return err
}

func (r throughAdapter) Label(ctx context.Context, number int, l forge.Label) error {
	is, err := r.patch(ctx, number, map[string]any{"gives": []forge.Label{l}})
	if err == nil && !carries(is, l.Name) {
		err = r.MayNot()
	}
	return err
}

func (r throughAdapter) Unlabel(ctx context.Context, number int, l forge.Label) error {
	is, err := r.patch(ctx, number, map[string]any{"takes": []string{l.Name}})
	if err == nil && carries(is, l.Name) {
		err = r.MayNot()
	}
	return err
}

func (r throughAdapter) Comments(ctx context.Context, number, _ int) ([]forge.Comment, error) {
	var is struct {
		Comments []struct {
			ID      int64
			Author  person
			Created time.Time
			Text    string
		}
	}
	if err := has(r.ask(ctx, http.MethodGet, fmt.Sprintf("/tickets/%d/comments", number), nil, &is)); err != nil {
		return nil, err
	}
	var all []forge.Comment
	for _, c := range is.Comments[max(0, len(is.Comments)-forge.MostComments):] {
		all = append(all, forge.Comment{ID: c.ID, Author: string(c.Author), Created: c.Created, Text: c.Text})
	}
	return all, nil
}

func (r throughAdapter) Comment(ctx context.Context, number int, text string) (int64, error) {
	var is struct{ ID int64 }
	err := r.ask(ctx, http.MethodPost, fmt.Sprintf("/tickets/%d/comments", number), map[string]any{"text": text}, &is)
	return is.ID, err
}

// about is what the service says of the repository of the question, and of no other one.
func (r throughAdapter) about(ctx context.Context) (is theRepository, err error) {
	if err := r.ask(ctx, http.MethodGet, "", nil, &is); err != nil {
		return theRepository{}, err
	}
	if !strings.EqualFold(is.Path, r.Path) {
		return theRepository{}, r.lies("gives the repository %q, and the question was about %s.", short(is.Path), r.Path)
	}
	return is, nil
}

func (r throughAdapter) TicketsOff(ctx context.Context) (bool, error) {
	is, err := r.about(ctx)
	return is.Tickets != nil && !*is.Tickets, err
}

func (r throughAdapter) Public(ctx context.Context) (bool, error) {
	is, err := r.about(ctx)
	return is.Private == nil || !*is.Private, err
}

type epic struct {
	Number int    `json:"number"`
	Name   string `json:"name"`
	Text   string `json:"text"`
	URL    string `json:"url"`
	Closed bool   `json:"closed"`
}

func (r throughAdapter) epic(is epic) (forge.Epic, error) {
	if is.Number < 1 {
		return forge.Epic{}, r.lies("gives an epic without a number.")
	}
	return forge.Epic(is), r.inside(fmt.Sprintf("epic %d", is.Number), is.URL)
}

func (r throughAdapter) Epics(ctx context.Context) ([]forge.Epic, error) {
	var is struct{ Epics []epic }
	if err := has(r.ask(ctx, http.MethodGet, "/epics", nil, &is)); err != nil {
		return nil, err
	}
	var all []forge.Epic
	for _, one := range is.Epics {
		e, err := r.epic(one)
		if err != nil {
			return nil, err
		}
		all = append(all, e)
	}
	return all, nil
}

func (r throughAdapter) WriteEpic(ctx context.Context, number int, to forge.EpicChange) (forge.Epic, error) {
	send := map[string]any{}
	if to.Name != nil {
		send["name"] = *to.Name
	}
	if to.Text != nil {
		send["text"] = *to.Text
	}
	if to.Closed != nil {
		send["closed"] = *to.Closed
	}
	method, path := http.MethodPost, "/epics"
	if number != 0 {
		method, path = http.MethodPatch, fmt.Sprintf("/epics/%d", number)
	}
	var is epic
	if err := r.ask(ctx, method, path, send, &is); err != nil {
		return forge.Epic{}, err
	}
	if number != 0 && is.Number != number {
		return forge.Epic{}, r.lies("gives epic %d, and the question was about %d.", is.Number, number)
	}
	return r.epic(is)
}

func (r throughAdapter) events(ctx context.Context, query string) ([]forge.Event, error) {
	if r.a.facts.Undated {
		return nil, nil
	}
	type event struct {
		ID      int64     `json:"id"`
		Ticket  int       `json:"ticket"`
		At      time.Time `json:"at"`
		What    string    `json:"what"`
		Label   string    `json:"label"`
		Why     string    `json:"why"`
		Dropped bool      `json:"dropped"`
	}
	some, err := every(r.a.name, "events", func(e event) event { return e }, func(page int) ([]event, bool, error) {
		var is struct {
			Events []event
			More   bool
		}
		err := has(r.ask(ctx, http.MethodGet, fmt.Sprintf("/events?%s&page=%d", query, page), nil, &is))
		return is.Events, is.More, err
	})
	var all []forge.Event
	for _, e := range some {
		all = append(all, forge.Event(e))
	}
	return all, err
}

func (r throughAdapter) Happened(ctx context.Context, _ []int, since time.Time) ([]forge.Event, error) {
	return r.events(ctx, strings.TrimPrefix(forge.After("since", since), "&"))
}

func (r throughAdapter) About(ctx context.Context, number int, since time.Time) ([]forge.Event, error) {
	all, err := r.events(ctx, fmt.Sprintf("ticket=%d%s", number, forge.After("since", since)))
	return slices.DeleteFunc(all, func(e forge.Event) bool { return e.Ticket != number }), err
}

type pull struct {
	Number  int        `json:"number"`
	Title   string     `json:"title"`
	Text    string     `json:"text"`
	URL     string     `json:"url"`
	Branch  branch     `json:"branch"`
	Into    branch     `json:"into"`
	Commit  string     `json:"commit"`
	Author  person     `json:"author"`
	Open    bool       `json:"open"`
	Fork    bool       `json:"fork"` // its branch lies in another repository
	Clash   bool       `json:"clash"`
	Created time.Time  `json:"created"`
	Updated time.Time  `json:"updated"`
	Merged  *time.Time `json:"merged"`
	Files   *int       `json:"files"`
	Added   *int       `json:"added"`
	Removed *int       `json:"removed"`
}

// isCommit is the whole name of one.
var isCommit = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)

func (r throughAdapter) pull(is pull, asked int) (forge.Pull, error) {
	what := fmt.Sprintf("pull request #%d", is.Number)
	switch {
	case is.Number < 1 || asked != 0 && is.Number != asked:
		return forge.Pull{}, r.lies("gives %s, and the question was about #%d.", what, asked)
	case !isCommit.MatchString(is.Commit):
		return forge.Pull{}, r.lies("says that %s ends with %q. That is no commit.", what, short(is.Commit))
	case is.Open && is.Merged != nil:
		return forge.Pull{}, r.lies("says that %s is open and merged at the same time.", what)
	}
	from, err := is.Branch.name(r.a.name, what)
	if err != nil {
		return forge.Pull{}, err
	}
	into, err := is.Into.name(r.a.name, what)
	if err != nil {
		return forge.Pull{}, err
	}
	to := forge.Pull{Number: is.Number, URL: cmp.Or(is.URL, r.link(r.a.facts.Links.Change, "{number}", fmt.Sprint(is.Number))), Commit: is.Commit, Into: into, Branch: from,
		Author: string(is.Author), Open: is.Open, Merged: is.Merged != nil, Title: is.Title, Clash: is.Clash, Added: is.Added, Removed: is.Removed}
	if is.Files != nil {
		to.Files = fmt.Sprint(*is.Files)
	}
	return to, r.inside(what, is.URL)
}

func (r throughAdapter) Pull(ctx context.Context, number int) (forge.Pull, error) {
	var is pull
	if err := r.ask(ctx, http.MethodGet, fmt.Sprintf("/pulls/%d", number), nil, &is); err != nil {
		return forge.Pull{}, err
	}
	return r.pull(is, number)
}

func (r throughAdapter) Offer(ctx context.Context, from forge.Fork, branch, title, text string) (forge.Pull, error) {
	if err := r.Account(); err != nil {
		return forge.Pull{}, err
	}
	send := map[string]any{"title": title, "text": text, "branch": branch, "into": from.Branch}
	if !from.Own {
		send["from"] = from.Owner
	}
	var made pull
	if err := r.ask(ctx, http.MethodPost, "/pulls", send, &made); err != nil {
		return forge.Pull{}, err
	}
	// It is read once more: a ticket goes on from here to its merge, so the pull request has to be there.
	is, err := r.Pull(ctx, made.Number)
	switch {
	case forge.Status(err) == http.StatusNotFound:
		return forge.Pull{}, r.lies("says that it has opened pull request #%d, and there is none.", made.Number)
	case err != nil:
		return forge.Pull{}, err
	case !is.Open || is.Branch != branch || from.Branch != "" && is.Into != from.Branch:
		return forge.Pull{}, r.lies("gives pull request #%d for the branch %s, and that one is another.", is.Number, branch)
	}
	return is, nil
}

func (r throughAdapter) Merge(ctx context.Context, number int, commit string) error {
	if err := r.ask(ctx, http.MethodPost, fmt.Sprintf("/pulls/%d/merge", number), map[string]any{"commit": commit}, nil); err != nil {
		return err
	}
	is, err := r.Pull(ctx, number)
	if err == nil && (!is.Merged || is.Commit != commit) {
		err = r.lies("says that it has merged pull request #%d, and it is not merged with this commit.", number)
	}
	return err
}

func (r throughAdapter) Remark(ctx context.Context, number int, text string) error {
	return r.ask(ctx, http.MethodPost, fmt.Sprintf("/pulls/%d/comments", number), map[string]any{"text": text}, nil)
}

func (r throughAdapter) pulls(ctx context.Context, query string, page int) (some []pull, more bool, err error) {
	var is struct {
		Pulls []pull
		More  bool
	}
	err = r.ask(ctx, http.MethodGet, fmt.Sprintf("/pulls?%s&page=%d", query, page), nil, &is)
	return is.Pulls, is.More, err
}

func (r throughAdapter) Own(ctx context.Context, branch string, page int) (all []forge.Pull, more bool, err error) {
	query := "state=open"
	if branch != "" {
		query = "state=all&branch=" + url.QueryEscape(branch)
	}
	if page > mostSides {
		return nil, false, r.lies("gives a list of pull requests that has no end.")
	}
	some, more, err := r.pulls(ctx, query, page)
	if err != nil {
		return nil, false, forge.UnlessGone(err)
	}
	for _, one := range some {
		p, err := r.pull(one, 0)
		if errors.As(err, new(noBranch)) {
			continue
		}
		if err != nil {
			return nil, false, err
		}
		if !one.Fork && (branch == "" || p.Branch == branch) {
			all = append(all, p)
		}
	}
	return all, more, nil
}

func (r throughAdapter) Works(ctx context.Context, since time.Time) (all []forge.Work, err error) {
	some, err := every(r.a.name, "pull requests", func(p pull) int { return p.Number }, func(page int) ([]pull, bool, error) {
		return r.pulls(ctx, "state=all"+forge.After("since", since), page)
	})
	for _, p := range some {
		from, err := p.Branch.name(r.a.name, "a pull request")
		if err != nil {
			continue
		}
		all = append(all, forge.Work{Number: p.Number, Title: p.Title, Text: p.Text, Branch: from, Opened: p.Created, Updated: p.Updated, Merged: p.Merged, Author: string(p.Author)})
	}
	return all, forge.UnlessGone(err) // there is no commit yet
}

func (r throughAdapter) Fork(ctx context.Context) (forge.Fork, error) {
	if err := r.Account(); err != nil {
		return forge.Fork{}, err
	}
	is, err := r.about(ctx)
	if err != nil {
		return forge.Fork{}, err
	}
	main, err := is.Branch.name(r.a.name, "the repository "+r.Path)
	if err != nil {
		return forge.Fork{}, err
	}
	if is.Writes {
		return forge.Fork{Repo: r.page(), Branch: main, Own: true, Owner: r.Path}, nil
	}
	var made theRepository
	if err := r.ask(ctx, http.MethodPost, "/fork", map[string]any{}, &made); err != nil {
		return forge.Fork{}, err
	}
	mine, err := r.a.repo(made)
	if err == nil && strings.EqualFold(mine.FullName, r.Path) {
		err = r.lies("gives the repository itself for a fork of it, and the account may not write there.")
	}
	return forge.Fork{Repo: mine.CloneURL, Branch: main, Owner: mine.FullName}, err
}

func (r throughAdapter) Branch(ctx context.Context, name string) error {
	err := r.ask(ctx, http.MethodPost, "/branches", map[string]any{"name": name}, nil)
	if forge.Status(err) == http.StatusConflict {
		return nil // it is there
	}
	return err
}

func (r throughAdapter) commits(ctx context.Context, branch string) ([]string, error) {
	var is struct{ Commits []struct{ Message string } }
	err := r.ask(ctx, http.MethodGet, "/commits?branch="+url.QueryEscape(branch), nil, &is)
	var all []string
	for _, c := range is.Commits {
		all = append(all, c.Message)
	}
	return all, err
}

func (r throughAdapter) HasBranch(ctx context.Context, name string) (bool, error) {
	_, err := r.commits(ctx, name)
	return err == nil, forge.UnlessGone(err)
}

func (r throughAdapter) Messages(ctx context.Context, branch string) ([]string, error) {
	all, err := r.commits(ctx, branch)
	return all, forge.UnlessEmpty(err)
}

// file is one as an adapter says it. Its ID is counted here: Git makes it from what is in the file.
type file struct {
	Content string `json:"content"`
	Folder  bool   `json:"folder"`
}

func (r throughAdapter) file(ctx context.Context, path, branch string) (content []byte, id string, err error) {
	var is file
	if err := r.ask(ctx, http.MethodGet, "/file?path="+url.QueryEscape(path)+"&branch="+url.QueryEscape(branch), nil, &is); err != nil {
		return nil, "", err
	}
	if is.Folder {
		return nil, forge.Folder, nil
	}
	if content, err = base64.StdEncoding.DecodeString(is.Content); err != nil {
		return nil, "", r.lies("gives the file %s in another form than base64.", short(path))
	}
	sum := sha1.New()
	fmt.Fprintf(sum, "blob %d\x00", len(content))
	sum.Write(content)
	return content, hex.EncodeToString(sum.Sum(nil)), nil
}

func (r throughAdapter) Lies(ctx context.Context, path string) (id, link string, err error) {
	if _, id, err = r.file(ctx, path, ""); err != nil {
		return "", "", forge.UnlessGone(err)
	}
	return id, r.pageOf(path), nil
}

func (r throughAdapter) pageOf(path string) string {
	its := r.a.facts.Links
	return r.link(cmp.Or(its.Newest, its.File), "{commit}", "HEAD", "{path}", forge.InPath(path))
}

func (r throughAdapter) Text(ctx context.Context, path, branch string) ([]byte, string, bool, error) {
	content, id, err := r.file(ctx, path, branch)
	if err != nil {
		return nil, "", false, forge.UnlessGone(err)
	}
	if id == forge.Folder {
		return nil, "", false, nil
	}
	return content, id, true, nil
}

func (r throughAdapter) Write(ctx context.Context, f forge.File, content []byte, message string) (string, error) {
	err := r.ask(ctx, http.MethodPut, "/file", map[string]any{"path": f.Path, "branch": f.Branch, "id": f.ID, "content": base64.StdEncoding.EncodeToString(content), "message": message}, nil)
	if err != nil || f.Branch != "" {
		return "", err
	}
	return r.pageOf(f.Path), nil
}

func (r throughAdapter) Remove(ctx context.Context, f forge.File, message string) error {
	return r.ask(ctx, http.MethodDelete, "/file", map[string]any{"path": f.Path, "id": f.ID, "message": message}, nil)
}

func (r throughAdapter) Tree(ctx context.Context, page int) (files []forge.File, more bool, err error) {
	if page > mostSides {
		return nil, false, r.lies("gives a list of files that has no end.")
	}
	var is struct {
		Files []struct{ Path, ID string }
		More  bool
	}
	if err := r.ask(ctx, http.MethodGet, fmt.Sprintf("/files?page=%d", page), nil, &is); err != nil {
		return nil, false, forge.UnlessEmpty(err)
	}
	for _, f := range is.Files {
		if !isCommit.MatchString(f.ID) {
			return nil, false, r.lies("gives the file %s the id %q. That is none of git.", short(f.Path), short(f.ID))
		}
		if !fs.ValidPath(f.Path) || line("path", f.Path, 4000) != nil { // git has such a one, and no folder here takes it
			continue
		}
		files = append(files, forge.File{Path: f.Path, ID: f.ID})
	}
	return files, is.More, nil
}

func (r throughAdapter) Mark(ctx context.Context, commit string, m forge.Mark) error {
	return r.ask(ctx, http.MethodPut, "/statuses/"+url.PathEscape(commit), map[string]any{"state": m.State, "name": m.Name, "words": m.Words}, nil)
}
