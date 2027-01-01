package board

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sync/errgroup"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/ledger"
)

// What a Git server remembers of its tickets, as events of the log. GitHub and Gitea have a
// dated list of who gave which label, closed and opened. Of GitLab only the present state is
// read, so what is different from the log becomes an event that says so: Data.Estimated.

// history is what each kind of Git server does in its own way. A zero since asks for all.
type history interface {
	changed(ctx context.Context, since time.Time) ([]Issue, error)
	// happened is what was done to these tickets. A server that has one list for all of them can also tell of others.
	happened(ctx context.Context, to []Issue, since time.Time) ([]ledger.Event, error)
	// about is happened for one ticket, in a number of requests that others have no part in. It can be asked
	// before the ticket itself is known: that one says why it was closed.
	about(ctx context.Context, number int, since time.Time) (func(Issue) []ledger.Event, error)
	works(ctx context.Context, since time.Time) ([]work, error)
}

var _, _, _ history = github{}, gitlab{}, gitea{}

// work is a pull request with its times.
type work struct {
	number              int
	title, text, branch string
	opened, updated     time.Time
	merged              *time.Time
	author              string
}

const typeLabel = "type/"

// typeOf is the type that a label names, "" when it names none.
func typeOf(label string) string {
	if name, is := strings.CutPrefix(strings.ToLower(label), typeLabel); is && ledger.Colour(name) != "" {
		return name
	}
	return ""
}

func typeIn(labels []Label) string {
	for _, l := range labels {
		if name := typeOf(l.Name); name != "" {
			return name
		}
	}
	return ""
}

// labelled is what it means that a ticket got a label, or lost it. The kind is "" when it means nothing.
func labelled(label string, lost bool) (ledger.Kind, ledger.Data) {
	if points := pointsOf([]Label{{Name: label}}); points > 0 {
		if lost {
			return ledger.TicketSized, ledger.Data{Was: points}
		}
		return ledger.TicketSized, ledger.Data{Points: points}
	}
	if name := typeOf(label); name != "" {
		if lost {
			return ledger.TicketTyped, ledger.Data{WasType: name}
		}
		return ledger.TicketTyped, ledger.Data{Type: name}
	}
	column := columnOf([]Label{{Name: label}})
	switch lies := lying(column); {
	case column == Columns[4].ID:
		return ledger.TicketParked, ledger.Data{Back: lost}
	case lies == "":
	case lost:
		return ledger.WorkLaidDown, ledger.Data{How: lies}
	case lies == ledger.InWork:
		return ledger.WorkStarted, ledger.Data{}
	default: // whoever built it says that it is done
		return ledger.WorkSubmitted, ledger.Data{How: lies}
	}
	return "", ledger.Data{}
}

// lying is how the log names the column with this ID, "" for one without work.
func lying(column string) string {
	switch column {
	case Columns[1].ID:
		return ledger.InWork
	case Columns[2].ID:
		return ledger.Uat
	case Columns[3].ID:
		return ledger.Completed
	}
	return ""
}

// closed is what it means that a ticket was closed. Why is that of GitHub.
func closed(why string) (ledger.Kind, ledger.Data) {
	if dropped(why) {
		return ledger.TicketDropped, ledger.Data{Why: why}
	}
	return ledger.ProofPassed, ledger.Data{How: ledger.Closed}
}

func dropped(why string) bool { return why == "not_planned" || why == "duplicate" }

// differs is what the server says of a ticket now and the log does not know. Nobody says when it
// happened: at the latest when the ticket was changed, and for one that is new here since it was made.
func (i Issue) differs(is ledger.Ticket) (events []ledger.Event) {
	begin := i.Updated
	if !is.Come {
		begin = i.Created
	}
	add := func(at time.Time, k ledger.Kind, d ledger.Data) {
		d.Estimated = true
		events = append(events, ledger.Event{Ticket: i.Number, At: at, Kind: k, Data: d})
	}
	if i.Points != is.Label {
		add(begin, ledger.TicketSized, ledger.Data{Points: i.Points, Was: is.Label})
	}
	if i.Type != is.Type {
		add(begin, ledger.TicketTyped, ledger.Data{Type: i.Type, WasType: is.Type})
	}
	if (i.Proven != "") != is.Named {
		add(begin, ledger.TicketReady, ledger.Data{Back: is.Named})
		events[len(events)-1].Data.Estimated = false // it is as near as anybody needs it
	}
	if i.Needs != is.Needs {
		add(begin, ledger.TicketNeeds, ledger.Data{Back: is.Needs})
		events[len(events)-1].Data.Estimated = false
	}
	ended := i.Updated
	if i.Ended != nil {
		ended = *i.Ended
	}
	switch {
	case i.Closed && !is.Shut:
		kind, d := closed(i.Why)
		add(ended, kind, d)
		return events
	case i.Closed:
		return events
	case is.Shut:
		add(i.Updated, ledger.TicketReopened, ledger.Data{})
	}
	if parked := i.Column == Columns[4].ID; parked != is.Parked {
		add(i.Updated, ledger.TicketParked, ledger.Data{Back: !parked})
	}
	switch lies := lying(i.Column); {
	case lies == is.Lies:
	case lies == "":
		add(i.Updated, ledger.WorkLaidDown, ledger.Data{How: is.Lies})
	case lies == ledger.InWork:
		add(i.Updated, ledger.WorkStarted, ledger.Data{})
	default:
		add(i.Updated, ledger.WorkSubmitted, ledger.Data{How: lies})
	}
	return events
}

// ─── GitHub ──────────────────────────────────────────────────────

const mostRead = 100 // pages of one list

// every reads the pages of a list until its end, or until enough of it says so. size is as for pages.
func every[T any](size int, get func(page int) ([]T, error), enough func([]T) bool) (list []T, err error) {
	for page, before := 1, size; page <= mostRead; page++ {
		some, err := get(page)
		if err != nil {
			return nil, err
		}
		list = append(list, some...)
		if len(some) == 0 || len(some) < before || enough != nil && enough(some) {
			break
		}
		before = len(some)
	}
	return list, nil
}

// after is the part of a query that asks for what is newer, "" for all.
func after(name string, since time.Time) string {
	if since.IsZero() {
		return ""
	}
	return "&" + name + "=" + url.QueryEscape(since.UTC().Format(time.RFC3339))
}

func issuesOf(said []hubIssue) (found []Issue) {
	for _, i := range said {
		if i.isIssue() {
			found = append(found, i.issue())
		}
	}
	return found
}

func (g github) changed(ctx context.Context, since time.Time) ([]Issue, error) {
	said, err := every(100, func(page int) (some []hubIssue, err error) {
		return some, g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues?state=all&sort=created&direction=asc&per_page=100&page=%d%s", page, after("since", since)), nil, &some)
	}, nil)
	return issuesOf(said), err
}

// hubEvent is one of a repository. https://docs.github.com/en/rest/issues/events
type hubEvent struct {
	ID        int64     `json:"id"`
	Event     string    `json:"event"`
	CreatedAt time.Time `json:"created_at"`
	Label     hubLabel  `json:"label"`
	Reason    string    `json:"state_reason"`
	Issue     hubIssue  `json:"issue"`
}

func (g github) happened(ctx context.Context, _ []Issue, since time.Time) (events []ledger.Event, err error) {
	said, err := every(100, func(page int) (some []hubEvent, err error) { // the newest first
		return some, g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues/events?per_page=100&page=%d", page), nil, &some)
	}, func(some []hubEvent) bool { return some[len(some)-1].CreatedAt.Before(since) })
	for _, e := range said {
		if e.Issue.isIssue() {
			events = append(events, e.of(e.Issue.issue())...)
		}
	}
	return events, err
}

func (g github) about(ctx context.Context, number int, since time.Time) (func(Issue) []ledger.Event, error) {
	said, err := every(100, func(page int) (some []hubEvent, err error) { // the oldest first
		return some, g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d/events?per_page=100&page=%d", number, page), nil, &some)
	}, nil)
	return func(i Issue) (events []ledger.Event) {
		for _, e := range said {
			if !e.CreatedAt.Before(since) {
				events = append(events, e.of(i)...)
			}
		}
		return events
	}, err
}

// of is what it means for the ticket to which it happened, nothing when it means nothing.
func (e hubEvent) of(i Issue) []ledger.Event {
	kind, d := ledger.Kind(""), ledger.Data{}
	switch e.Event {
	case "labeled", "unlabeled":
		kind, d = labelled(e.Label.Name, e.Event == "unlabeled")
	case "closed":
		kind, d = closed(cmp.Or(e.Reason, i.Why)) // the event itself does not always say it
	case "reopened":
		kind = ledger.TicketReopened
	}
	if d.Nr = e.ID; kind == "" {
		return nil
	}
	return []ledger.Event{{Ticket: i.Number, At: e.CreatedAt, Kind: kind, Data: d}}
}

func (p hubPull) work() work {
	return work{p.Number, p.Title, p.Body, p.Head.Ref, p.CreatedAt, p.UpdatedAt, p.MergedAt, p.User.Login}
}

func (s *server) hubWorks(ctx context.Context, size int, query string, since time.Time) (all []work, err error) {
	said, err := every(size, func(page int) (some []hubPull, err error) {
		return some, s.ask(ctx, http.MethodGet, fmt.Sprintf("/pulls?state=all&%s&page=%d", query, page), nil, &some)
	}, func(some []hubPull) bool { return some[len(some)-1].UpdatedAt.Before(since) })
	for _, p := range said {
		all = append(all, p.work())
	}
	return all, err
}

func (g github) works(ctx context.Context, since time.Time) ([]work, error) {
	return g.hubWorks(ctx, 100, "sort=updated&direction=desc&per_page=100", since)
}

// ─── Gitea ───────────────────────────────────────────────────────

func (g gitea) changed(ctx context.Context, since time.Time) ([]Issue, error) {
	said, err := every(0, func(page int) (some []hubIssue, err error) {
		return some, g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues?type=issues&state=all&limit=50&page=%d%s", page, after("since", since)), nil, &some)
	}, nil)
	return issuesOf(said), err
}

// teaEntry is one of the timeline of an issue: a comment, or something that was done to it.
// Of a label the text says "1" when the issue got it, and nothing when it lost it.
type teaEntry struct {
	ID        int64     `json:"id"`
	Type      string    `json:"type"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
	Label     *hubLabel `json:"label"`
}

// happened asks for each ticket by itself, because it has no list for all of them.
func (g gitea) happened(ctx context.Context, to []Issue, since time.Time) ([]ledger.Event, error) {
	found := make([][]ledger.Event, len(to))
	all, ctx := errgroup.WithContext(ctx)
	all.SetLimit(sideBySide)
	for n, i := range to {
		all.Go(func() error {
			if ctx.Err() != nil {
				return ctx.Err() // another one was refused
			}
			tells, err := g.about(ctx, i.Number, since)
			found[n] = tells(i)
			return err
		})
	}
	err := all.Wait()
	return slices.Concat(found...), err
}

func (g gitea) about(ctx context.Context, number int, since time.Time) (func(Issue) []ledger.Event, error) {
	said, err := every(0, func(page int) (some []teaEntry, err error) {
		return some, g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues/%d/timeline?limit=50&page=%d%s", number, page, after("since", since)), nil, &some)
	}, nil)
	return func(i Issue) (events []ledger.Event) {
		for _, e := range said {
			kind, d := ledger.Kind(""), ledger.Data{}
			switch {
			case e.Type == "label" && e.Label != nil:
				kind, d = labelled(e.Label.Name, e.Body != "1")
			case e.Type == "close":
				kind, d = closed("")
			case e.Type == "reopen":
				kind = ledger.TicketReopened
			}
			if d.Nr = e.ID; kind != "" {
				events = append(events, ledger.Event{Ticket: i.Number, At: e.CreatedAt, Kind: kind, Data: d})
			}
		}
		return events
	}, err
}

func (g gitea) works(ctx context.Context, since time.Time) ([]work, error) {
	all, err := g.hubWorks(ctx, 0, "sort=recentupdate&limit=50", since)
	return all, unlessGone(err) // it says 404 for a project that has no commit yet
}

// ─── GitLab ──────────────────────────────────────────────────────

func (g gitlab) changed(ctx context.Context, since time.Time) (found []Issue, err error) {
	said, err := every(100, func(page int) (some []labIssue, err error) {
		return some, g.ask(ctx, http.MethodGet, fmt.Sprintf("/issues?state=all&order_by=created_at&sort=asc&per_page=100&page=%d%s", page, after("updated_after", since)), nil, &some)
	}, nil)
	for _, i := range said {
		found = append(found, i.issue())
	}
	return found, err
}

func (g gitlab) happened(context.Context, []Issue, time.Time) ([]ledger.Event, error) {
	return nil, nil
}

func (g gitlab) about(context.Context, int, time.Time) (func(Issue) []ledger.Event, error) {
	return func(Issue) []ledger.Event { return nil }, nil
}

func (g gitlab) works(ctx context.Context, since time.Time) (all []work, err error) {
	said, err := every(100, func(page int) (some []labPull, err error) {
		return some, g.ask(ctx, http.MethodGet, fmt.Sprintf("/merge_requests?state=all&order_by=updated_at&sort=desc&per_page=100&page=%d%s", page, after("updated_after", since)), nil, &some)
	}, nil)
	for _, p := range said {
		all = append(all, work{p.IID, p.Title, p.Description, p.Branch, p.CreatedAt, p.UpdatedAt, p.MergedAt, p.Author.Username})
	}
	return all, err
}

// dated says whether the server remembers when a ticket got a label.
func (s *server) dated() bool { return s.kind != discovery.KindGitLab }

// ─── which tickets a pull request is for ─────────────────────────

var (
	isFor    = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?|refs?|for|tickets?|issues?)\b:?((?:(?:\s*,|\s+and)?\s*#\d+)+)`)
	aNumber  = regexp.MustCompile(`#(\d+)\b`)
	inBranch = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:tickets?|issues?)[-_/]?(\d+)(?:$|\D)|^(\d+)-`)
)

// tickets are those that a pull request names: in its title, after a word like "closes" in its
// text, and in the name of its branch ("ticket-7", "7-the-door-opens").
func (w work) tickets() (numbers []int) {
	add := func(said string) {
		if n, err := strconv.Atoi(said); err == nil && n > 0 && !slices.Contains(numbers, n) {
			numbers = append(numbers, n)
		}
	}
	named := []string{w.title}
	for _, part := range isFor.FindAllStringSubmatch(w.text, -1) {
		named = append(named, part[1])
	}
	for _, text := range named {
		for _, n := range aNumber.FindAllStringSubmatch(text, -1) {
			add(n[1])
		}
	}
	for _, n := range inBranch.FindAllStringSubmatch(w.branch, -1) {
		add(cmp.Or(n[1], n[2]))
	}
	return numbers
}
