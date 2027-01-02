package board

import (
	"context"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// The person has the last word about where a ticket stands (docs/adr/0035): they put its card into
// another column of the board, or say in the ticket whether it works.

// Put is what came of it.
type Put struct {
	Judged
	Column string    // where the ticket lies now: it can be another one than was asked for
	Holder ledger.By // who has it
	Failed bool      // the person has seen that it does not work
}

// Puts puts a ticket into a column of the board (see ledger.Columns) for the person. said are their
// words, if they wrote any. Under Proven it is proven, with their word; what was in and comes back
// into work with words does not work yet.
func (s *Scribe) Puts(ctx context.Context, repo string, number int, to, said string) (Put, error) {
	if s == nil {
		return Put{}, noLog
	}
	if !slices.Contains(ledger.Columns, to) {
		return Put{}, missing("There is no column “%s”.", to)
	}
	ends, err := s.turn(ctx, repo, number)
	if err != nil {
		return Put{}, err
	}
	defer ends()
	at, err := s.sees(ctx, repo, number)
	if err != nil {
		return Put{}, err
	}
	b, issue, is := at.b, at.issue, at.is
	by, from := ledger.By{Person: true}, is.Column()
	put := Put{Judged: Judged{Issue: issue}, Column: from, Holder: s.holders(runtime.RepoAddress(repo))[number]}
	waits := []string{ledger.Wishes, ledger.Ready}
	switch {
	case to == from:
		return put, nil
	case slices.Contains(waits, from) && to == ledger.Ready:
		return put, conflict("Ticket #%d is a wish until it says when it is proven and how big it is. Then it is ready by itself.", number)
	case slices.Contains(waits, from) && to == ledger.Wishes:
		return put, conflict("Ticket #%d says when it is proven and how big it is, so it is ready. Set it aside if nobody is to begin with it.", number)
	}

	put.Failed = to == ledger.InWork && is.Built && strings.TrimSpace(said) != ""
	if to == ledger.Proven || put.Failed {
		put.Judged, err = s.proves(ctx, repo, at, Looked{Number: number, By: by, Holder: put.Holder, Passed: to == ledger.Proven, Seen: said, Sign: strings.TrimSpace})
	} else {
		err = s.puts(ctx, repo, b, issue, is, to, by)
	}
	if err != nil {
		return put, err
	}
	if issue, err = s.look(ctx, repo, b, number); err != nil {
		return put, b.explain(ctx, err, number, false)
	}
	if is, _, err = s.Standing(ctx, repo, issue); err != nil {
		return put, err
	}
	put.Issue, put.Column = issue, is.Column()
	return put, nil
}

// SetsAside puts a ticket aside for Agenity itself, because nobody decides how it goes on (docs/adr/0098). What is proven stays.
func (s *Scribe) SetsAside(ctx context.Context, repo string, number int) error {
	ends, err := s.turn(ctx, repo, number)
	if err != nil {
		return err
	}
	defer ends()
	at, err := s.sees(ctx, repo, number)
	if err != nil || slices.Contains([]string{ledger.Parked, ledger.Proven}, at.is.Column()) {
		return err
	}
	if err := s.puts(ctx, repo, at.b, at.issue, at.is, ledger.Parked, ledger.By{}); err != nil {
		return err
	}
	_, err = s.look(ctx, repo, at.b, number)
	return err
}

// Sizes are the cards that the person can give. What is bigger is several tickets.
var Sizes = []int{1, 2, 3, 5, 8}

// Sizes gives a ticket the size that the person says. Their word counts always: before the others have
// voted nobody asks them any more, and after that their cards stay beside it.
func (s *Scribe) Sizes(ctx context.Context, repo string, number, points int) error {
	if s == nil {
		return noLog
	}
	if !slices.Contains(Sizes, points) {
		return missing("The cards are 1, 2, 3, 5 and 8. What is bigger than that is several tickets.")
	}
	ends, err := s.turn(ctx, repo, number)
	if err != nil {
		return err
	}
	defer ends()
	at, err := s.sees(ctx, repo, number)
	if err != nil {
		return err
	}
	if at.is.Proven {
		return conflict("Ticket #%d is proven, and its points have been counted.", number)
	}
	by := ledger.By{Person: true}
	s.Did(repo, ledger.Event{Ticket: number, Kind: ledger.TicketSized, By: by, Data: ledger.Data{Points: points}})
	if err := at.b.Estimate(ctx, number, points); err != nil {
		return err
	}
	s.Look(ctx, repo, number)
	return s.Says(ctx, repo, ledger.Event{Ticket: number, Kind: ledger.TicketSized, By: by, Data: ledger.Data{Points: points, Was: at.issue.Points, How: ledger.Person}})
}

// puts does it at the Git server, and then says it in the log itself: the clock of a server can be
// behind ours, and of a merge that does not count any more it never tells.
func (s *Scribe) puts(ctx context.Context, repo string, b *Board, issue Issue, is ledger.Ticket, to string, by ledger.By) error {
	n := issue.Number
	var did []ledger.Event
	says := func(kind ledger.Kind, d ledger.Data) {
		did = append(did, ledger.Event{Ticket: n, By: by, Kind: kind, Data: d})
	}
	if no := false; issue.Closed { // what is not done any more is open
		s.Closes(repo, n, false, by)
		if err := b.Change(ctx, n, Change{Closed: &no}); err != nil {
			return err
		}
	}
	if issue.Closed || is.Proven {
		says(ledger.TicketReopened, ledger.Data{})
	}
	if is.Parked {
		s.Did(repo, ledger.Event{Ticket: n, Kind: ledger.TicketParked, By: by})
		says(ledger.TicketParked, ledger.Data{Back: true})
	}
	label := ""
	switch to {
	case ledger.InWork:
		label = Columns[1].Label
		says(ledger.WorkStarted, ledger.Data{})
	case ledger.Unproven:
		label = Done.Label
		says(ledger.WorkSubmitted, ledger.Data{How: ledger.Completed})
	case ledger.Parked:
		label = Columns[4].Label
		says(ledger.TicketParked, ledger.Data{})
	default:
		says(ledger.WorkLaidDown, ledger.Data{How: ledger.Back})
	}
	s.Moves(repo, n, label, by)
	if err := b.Move(ctx, n, label); err != nil {
		return err
	}
	return s.Says(ctx, repo, did...)
}
