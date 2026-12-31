package board

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// An epic is what several tickets are together, and it is a milestone of the Git server (docs/adr/0067): the one thing of
// that kind that GitHub, every GitLab and Gitea have. So whoever looks there sees it with its progress, also without
// Agenity, and nobody has to bring two lists together. A ticket is in one of them or in none, and an epic is in no other.

// Epic is one.
type Epic struct {
	Number int    `json:"number"` // by which the server puts a ticket into it
	Name   string `json:"name"`
	Text   string `json:"text,omitempty"`
	URL    string `json:"url,omitempty"`
	Closed bool   `json:"closed,omitempty"` // at the server. That it is done says ledger.Whole
}

// EpicChange is what is to be different at one. What is nil stays.
type EpicChange struct {
	Name, Text *string
	Closed     *bool
}

const (
	mostName     = 120 // characters
	mostEpicText = 10_000
)

func (i Issue) epic() int {
	if i.Epic == nil {
		return 0
	}
	return i.Epic.Number
}

// ─── at the servers ──────────────────────────────────────────────

// hubMilestone is as GitHub and Gitea write it. https://docs.github.com/en/rest/issues/milestones,
// https://gitea.com/swagger.v1.json. A Gitea has no number and no address in it.
type hubMilestone struct {
	ID          int    `json:"id"`
	Number      int    `json:"number"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	HTMLURL     string `json:"html_url"`
}

func (m hubMilestone) epic(issue string) Epic {
	e := Epic{Number: cmp.Or(m.Number, m.ID), Name: m.Title, Text: m.Description, Closed: m.State == "closed", URL: link(m.HTMLURL)}
	if e.URL == "" {
		e.URL = giteaPage(issue, e.Number)
	}
	return e
}

// giteaPage is that of an epic in the repository in which an issue has this address.
func giteaPage(issue string, epic int) string {
	if repo, _, is := strings.Cut(link(issue), "/issues/"); is {
		return fmt.Sprintf("%s/milestone/%d", repo, epic)
	}
	return ""
}

// epicChange is what GitHub and Gitea are sent.
func (to EpicChange) hub() map[string]any {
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
	return send
}

func (g github) epics(ctx context.Context) ([]Epic, error) {
	return g.hubEpics(ctx, 100, "/milestones?state=all&per_page=100&page=%d")
}

func (g gitea) epics(ctx context.Context) ([]Epic, error) {
	return g.hubEpics(ctx, 0, "/milestones?state=all&limit=50&page=%d")
}

func (s *server) hubEpics(ctx context.Context, size int, path string) (all []Epic, err error) {
	said, err := every(size, func(page int) (some []hubMilestone, err error) {
		return some, s.ask(ctx, http.MethodGet, fmt.Sprintf(path, page), nil, &some)
	}, nil)
	for _, m := range said {
		all = append(all, m.epic(""))
	}
	return all, err
}

func (g github) epic(ctx context.Context, number int, to EpicChange) (Epic, error) {
	var said hubMilestone
	how, path := http.MethodPost, "/milestones"
	if number != 0 {
		how, path = http.MethodPatch, fmt.Sprintf("/milestones/%d", number)
	}
	err := g.ask(ctx, how, path, to.hub(), &said)
	return said.epic(""), err
}

// labMilestone is one of a GitLab. The number of an issue is that of the project, but a milestone is given by the one that
// it has at the server. https://docs.gitlab.com/api/milestones/
type labMilestone struct {
	ID          int    `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
	State       string `json:"state"`
	WebURL      string `json:"web_url"`
}

func (m labMilestone) epic() Epic {
	return Epic{Number: m.ID, Name: m.Title, Text: m.Description, Closed: m.State == "closed", URL: link(m.WebURL)}
}

func (g gitlab) epics(ctx context.Context) (all []Epic, err error) {
	said, err := every(100, func(page int) (some []labMilestone, err error) {
		return some, g.ask(ctx, http.MethodGet, fmt.Sprintf("/milestones?per_page=100&page=%d", page), nil, &some)
	}, nil)
	for _, m := range said {
		all = append(all, m.epic())
	}
	return all, err
}

func (g gitlab) epic(ctx context.Context, number int, to EpicChange) (Epic, error) {
	send := to.hub()
	if delete(send, "state"); to.Closed != nil {
		send["state_event"] = "activate"
		if *to.Closed {
			send["state_event"] = "close"
		}
	}
	var said labMilestone
	how, path := http.MethodPost, "/milestones"
	if number != 0 {
		how, path = http.MethodPut, fmt.Sprintf("/milestones/%d", number)
	}
	err := g.ask(ctx, how, path, send, &said)
	return said.epic(), err
}

// ─── for whoever writes ──────────────────────────────────────────

// Epics are those of the repository, also the closed ones, as the server gives them.
func (b *Board) Epics(ctx context.Context) ([]Epic, error) {
	all, err := b.epics(ctx)
	return all, b.explain(ctx, err, 0, false)
}

// EpicOf is the open one with this name, or else a closed one, whatever its big letters.
func EpicOf(all []Epic, name string) (Epic, bool) {
	name, found := inOneLine(name), []Epic{}
	for _, e := range all {
		if strings.EqualFold(inOneLine(e.Name), name) {
			found = append(found, e)
		}
	}
	if len(found) == 0 {
		return Epic{}, false
	}
	return found[max(0, slices.IndexFunc(found, func(e Epic) bool { return !e.Closed }))], true
}

// WriteEpic makes an epic when it has no number, and changes the one with that number otherwise. There are no two of one
// name: people and agents call them by it.
func (b *Board) WriteEpic(ctx context.Context, number int, to EpicChange) (Epic, error) {
	if to.Name != nil {
		name := inOneLine(*to.Name)
		if to.Name = &name; name == "" || len([]rune(name)) > mostName {
			return Epic{}, missing("The name of an epic has from 1 to %d characters.", mostName)
		}
	} else if number == 0 {
		return Epic{}, missing("A new epic needs a name.")
	}
	if to.Text != nil && len(*to.Text) > mostEpicText {
		return Epic{}, missing("The text of an epic has at most %d characters.", mostEpicText)
	}
	all, err := b.Epics(ctx)
	if err != nil {
		return Epic{}, err
	}
	if number != 0 && !slices.ContainsFunc(all, func(e Epic) bool { return e.Number == number }) {
		return Epic{}, Refusal{http.StatusNotFound, "This epic is not there any more."}
	}
	if to.Name != nil {
		if e, is := EpicOf(all, *to.Name); is && e.Number != number {
			return Epic{}, conflict("There is an epic “%s” already.", e.Name)
		}
	}
	e, err := b.epic(ctx, number, to)
	return e, b.explain(ctx, err, 0, true)
}

// ─── what is known of them ───────────────────────────────────────

type epicsRead struct {
	all []Epic
	err error
}

// epicsMeanwhile asks for them while the tickets are asked for.
func (b *Board) epicsMeanwhile(ctx context.Context) <-chan epicsRead {
	read := make(chan epicsRead, 1)
	go func() {
		all, err := b.epics(ctx)
		read <- epicsRead{all, err}
	}()
	return read
}

// showsEpics takes in what the server shows of them, and says whether something of it is new. Where it does not show them
// what was known stays, and what the tickets say is known in any case.
func (k *kept) showsEpics(read epicsRead) (news bool) {
	if read.err != nil {
		return false
	}
	k.book.Lock()
	defer k.book.Unlock()
	now := make(map[int]Epic, len(read.all))
	for _, e := range read.all {
		now[e.Number] = e
	}
	if maps.Equal(k.epics, now) {
		return false
	}
	k.epics = now
	return true
}

// itsEpics are all that are known, by their numbers: those of the list, and what a ticket shows that the list does not
// have, as that of a group at a GitLab. Whoever calls it holds book.
func (k *kept) itsEpics() map[int]Epic {
	all, page := make(map[int]Epic, len(k.epics)), ""
	maps.Copy(all, k.epics)
	for _, i := range k.tickets {
		page = cmp.Or(page, i.URL)
		if i.Epic == nil {
			continue
		}
		if e, there := all[i.Epic.Number]; !there {
			all[i.Epic.Number] = *i.Epic
		} else if e.URL == "" {
			e.URL = i.Epic.URL
			all[e.Number] = e
		}
	}
	for n, e := range all {
		if e.URL == "" { // nobody is in it yet, and only a Gitea does not say it
			e.URL = giteaPage(page, n)
			all[n] = e
		}
	}
	return all
}

// EpicName is what a person chooses an epic by.
type EpicName struct {
	Number int    `json:"number"`
	Name   string `json:"name"`
}

// openEpics are those that a ticket can be put into, by their names.
func (k *kept) openEpics() []EpicName {
	k.book.Lock()
	defer k.book.Unlock()
	open := []EpicName{}
	for _, e := range k.itsEpics() {
		if !e.Closed {
			open = append(open, EpicName{e.Number, e.Name})
		}
	}
	slices.SortFunc(open, func(a, b EpicName) int { return cmp.Or(strings.Compare(a.Name, b.Name), a.Number-b.Number) })
	return open
}

// EpicSum is an epic with what its tickets come to.
type EpicSum struct {
	Epic
	ledger.Whole
	Done bool `json:"done,omitempty"` // each of its tickets is proven
}

// summed puts them in the order in which their tickets come. What has none comes after them, and what is done or closed at the end.
func summed(epics map[int]Epic, sums map[int]ledger.Whole, first map[int]int) []EpicSum {
	all := make([]EpicSum, 0, len(epics))
	for n, e := range epics {
		sum, there := sums[n]
		if !there {
			sum = ledger.NoTickets()
		}
		all = append(all, EpicSum{e, sum, sum.Done()})
	}
	late := func(e EpicSum) int {
		switch {
		case first[e.Number] > 0:
			return 0
		case !e.Done && !e.Closed:
			return 1
		}
		return 2
	}
	slices.SortFunc(all, func(a, b EpicSum) int {
		return cmp.Or(late(a)-late(b), first[a.Number]-first[b.Number], b.Number-a.Number)
	})
	return all
}

// ─── what the person does ────────────────────────────────────────

// IntoEpic puts a ticket into an epic for the person, or out of its one with 0.
func (s *Scribe) IntoEpic(ctx context.Context, repo string, number, epic int) error {
	if s == nil {
		return noLog
	}
	ends, err := s.turn(ctx, repo, number)
	if err != nil {
		return err
	}
	defer ends()
	b, err := Open(s.stateDir, repo)
	if err != nil {
		return err
	}
	if epic != 0 {
		all, err := b.Epics(ctx)
		if err != nil {
			return err
		}
		if !slices.ContainsFunc(all, func(e Epic) bool { return e.Number == epic }) {
			return Refusal{http.StatusNotFound, "This epic is not there any more."}
		}
	}
	if err := b.Change(ctx, number, Change{Epic: &epic}); err != nil {
		return err
	}
	s.Look(ctx, repo, number)
	s.Soon(repo) // it can be done now
	return nil
}

// WritesEpic is Board.WriteEpic for the person, and it is known here at once.
func (s *Scribe) WritesEpic(ctx context.Context, repo string, number int, to EpicChange) (Epic, error) {
	if s == nil {
		return Epic{}, noLog
	}
	b, err := Open(s.stateDir, repo)
	if err != nil {
		return Epic{}, err
	}
	e, err := b.WriteEpic(ctx, number, to)
	if err != nil {
		return e, err
	}
	s.KnowsEpic(repo, e)
	return e, nil
}

// KnowsEpic takes in one that was written here a moment ago.
func (s *Scribe) KnowsEpic(repo string, e Epic) {
	if s == nil {
		return
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	k.book.Lock()
	if k.epics = maps.Clone(k.epics); k.epics == nil {
		k.epics = map[int]Epic{}
	}
	k.epics[e.Number] = e
	k.book.Unlock()
	s.tells(project)
}

// Wish is a ticket that the person makes.
type Wish struct {
	Title, Text string
	Kind        string // one of ledger.Signs, "" for a story
	Epic        int    // 0 for none
}

// typeFor is the type that a person means with one of ledger.Signs.
var typeFor = map[string]string{"": "", "story": "", "bug": "bug", "test": "test", "text": "document", "research": "spike"}

// Wants makes a ticket for the person, and answers its number. When it is there and something else about it did not work
// the error says both.
func (s *Scribe) Wants(ctx context.Context, repo string, w Wish) (int, error) {
	if s == nil {
		return 0, noLog
	}
	kind, known := typeFor[w.Kind]
	switch w.Title = inOneLine(w.Title); {
	case w.Title == "":
		return 0, missing("A ticket needs a title.")
	case len([]rune(w.Title)) > 250:
		return 0, missing("The title of a ticket has at most 250 characters. The rest belongs into its text.")
	case !known:
		return 0, missing("A ticket is one of %s.", strings.Join(ledger.Signs, ", "))
	}
	b, err := Open(s.stateDir, repo)
	if err != nil {
		return 0, err
	}
	issue, err := b.Create(ctx, w.Title, strings.TrimSpace(w.Text))
	if err != nil {
		return 0, err
	}
	n := issue.Number
	if kind != "" {
		s.Did(repo, ledger.Event{Ticket: n, Kind: ledger.TicketTyped, By: ledger.By{Person: true}, Data: ledger.Data{Type: kind}})
		err = b.Type(ctx, n, kind)
	}
	if w.Epic != 0 {
		err = cmp.Or(err, b.Change(ctx, n, Change{Epic: &w.Epic}))
	}
	s.Look(ctx, repo, n)
	s.Soon(repo)
	if refusal := (Refusal{}); errors.As(err, &refusal) {
		return n, Refusal{refusal.Status, fmt.Sprintf("Ticket #%d is there, but not all of it: %s", n, refusal.Words)}
	}
	return n, err
}

// ─── when one is done ────────────────────────────────────────────

const isNews = 24 * time.Hour // so long after its last ticket was proven it is still worth a word that an epic is done

// OnEpicDone says who hears it, once, when all tickets of an epic are proven. There is one, and it must not wait for anybody.
func (s *Scribe) OnEpicDone(hears func(project string, epic Epic, tickets int)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.done = hears
}

// epicsDone writes down which epics are done that were not before. One that gets more tickets is done once more when these
// are proven too, and not because one of the old ones came back meanwhile.
func (s *Scribe) epicsDone(ctx context.Context, project string, k *kept, now time.Time) (news bool, err error) {
	if _, err := s.events(ctx, project, k); err != nil {
		return false, err
	}
	is := s.standing(project)
	k.book.Lock()
	epics, its := k.itsEpics(), map[int][]int{}
	open := map[int]bool{}
	for n, i := range k.tickets {
		if e := i.epic(); e != 0 {
			if t := is.now(i); t.Column() == ledger.Proven {
				its[e] = append(its[e], n)
			} else if t.Column() != "" {
				open[e] = true
			}
		}
	}
	k.book.Unlock()
	known, proven := map[int][]int{}, map[int]time.Time{}
	for _, e := range is.events {
		switch e.Kind {
		case ledger.EpicDone:
			known[int(e.Data.Nr)] = append(known[int(e.Data.Nr)], e.Data.Tickets...)
		case ledger.ProofPassed:
			proven[e.Ticket] = later(proven[e.Ticket], e.At)
		}
	}
	for n, tickets := range its {
		isNew := func(t int) bool { return !slices.Contains(known[n], t) }
		if open[n] || !slices.ContainsFunc(tickets, isNew) {
			continue
		}
		slices.Sort(tickets)
		at := time.Time{}
		for _, t := range tickets {
			at = later(at, proven[t])
		}
		if at.IsZero() || at.After(now) {
			at = now
		}
		e := ledger.Event{ID: ledger.ServerID(project, "epic", n, "done", tickets), At: at, Project: project, Kind: ledger.EpicDone, From: ledger.Own,
			Data: ledger.Data{Nr: int64(n), Tickets: tickets}}
		if err := s.log.Append(ctx, e); err != nil {
			return news, err
		}
		news = true
		s.mu.Lock()
		hears := s.done
		s.mu.Unlock()
		if hears != nil && now.Sub(at) < isNews {
			hears(project, epics[n], len(tickets))
		}
	}
	return news, nil
}
