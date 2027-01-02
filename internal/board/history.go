package board

import (
	"cmp"
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/ledger"
)

// What a Git server remembers of its tickets, as events of the log. Most have a dated list of
// who gave which label, closed and opened. Of one that has none only the present state is read,
// so what is different from the log becomes an event that says so: Data.Estimated.

// work is a pull request with its times.
type work = forge.Work

// changed are the tickets that were changed since then, all of them when it is zero.
func (b *Board) changed(ctx context.Context, since time.Time) ([]Issue, error) {
	said, err := b.git.Changed(ctx, since)
	return issuesOf(said), err
}

// happened is what was done to these tickets. A server that has one list for all of them can also tell of others.
func (b *Board) happened(ctx context.Context, to []Issue, since time.Time) (events []ledger.Event, err error) {
	numbers, is := make([]int, len(to)), make(map[int]Issue, len(to))
	for n, i := range to {
		numbers[n], is[i.Number] = i.Number, i
	}
	said, err := b.git.Happened(ctx, numbers, since)
	for _, e := range said {
		events = append(events, means(e, is[e.Ticket])...)
	}
	return events, err
}

// about is happened for one ticket, in a number of requests that others have no part in. It can be asked
// before the ticket itself is known: that one says why it was closed.
func (b *Board) about(ctx context.Context, number int, since time.Time) (func(Issue) []ledger.Event, error) {
	said, err := b.git.About(ctx, number, since)
	return func(i Issue) (events []ledger.Event) {
		for _, e := range said {
			events = append(events, means(e, i)...)
		}
		return events
	}, err
}

// means is what an event of the server is for the ticket to which it happened, nothing when it means nothing.
func means(e forge.Event, i Issue) []ledger.Event {
	kind, d := ledger.Kind(""), ledger.Data{}
	switch e.What {
	case forge.Labeled, forge.Unlabeled:
		kind, d = labelled(e.Label, e.What == forge.Unlabeled)
	case forge.Closed:
		if e.Why == "" && !e.Dropped { // the event itself does not always say it
			e.Why, e.Dropped = i.Why, i.Dropped
		}
		kind, d = closed(e.Why, e.Dropped)
	case forge.Reopened:
		kind = ledger.TicketReopened
	}
	if d.Nr = e.ID; kind == "" {
		return nil
	}
	return []ledger.Event{{Ticket: e.Ticket, At: e.At, Kind: kind, Data: d}}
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

// closed is what it means that a ticket was closed. Why is the word of the server.
func closed(why string, dropped bool) (ledger.Kind, ledger.Data) {
	if dropped {
		return ledger.TicketDropped, ledger.Data{Why: why}
	}
	return ledger.ProofPassed, ledger.Data{How: ledger.Closed}
}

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
		kind, d := closed(i.Why, i.Dropped)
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

// ─── which tickets a pull request is for ─────────────────────────

var (
	isFor    = regexp.MustCompile(`(?i)\b(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?|refs?|for|tickets?|issues?)\b:?((?:(?:\s*,|\s+and)?\s*#\d+)+)`)
	aNumber  = regexp.MustCompile(`#(\d+)\b`)
	inBranch = regexp.MustCompile(`(?i)(?:^|[^a-z])(?:tickets?|issues?)[-_/]?(\d+)(?:$|\D)|^(\d+)-`)
)

// ticketsOf are those that a pull request names: in its title, after a word like "closes" in its
// text, and in the name of its branch ("ticket-7", "7-the-door-opens").
func ticketsOf(w work) (numbers []int) {
	add := func(said string) {
		if n, err := strconv.Atoi(said); err == nil && n > 0 && !slices.Contains(numbers, n) {
			numbers = append(numbers, n)
		}
	}
	named := []string{w.Title}
	for _, part := range isFor.FindAllStringSubmatch(w.Text, -1) {
		named = append(named, part[1])
	}
	for _, text := range named {
		for _, n := range aNumber.FindAllStringSubmatch(text, -1) {
			add(n[1])
		}
	}
	for _, n := range inBranch.FindAllStringSubmatch(w.Branch, -1) {
		add(cmp.Or(n[1], n[2]))
	}
	return numbers
}
