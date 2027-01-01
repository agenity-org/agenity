package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/steps"
)

// releases writes into the log what has gone out, and with which tickets (docs/adr/0082): a step with a key that is done, or a
// tag in the repository.
type releases struct {
	scribe *board.Scribe
	rounds interface {
		Named(ctx context.Context, repo, from, to string) ledger.Named
	}
}

// writesReleases is called once, before the rounds run.
func writesReleases(scribe *board.Scribe, rounds *delivery.Rounds) *releases {
	if rounds == nil {
		return nil
	}
	l := &releases{scribe, rounds}
	rounds.OnTag(l.tag)
	return l
}

// tag is heard under the lock of a look, so it is over soon: it reads what is here already.
func (l *releases) tag(ctx context.Context, repo string, t delivery.Tag) {
	l.out(ctx, repo, ledger.Release{How: ledger.ByTag, Run: t.Name, Commit: t.Commit, At: t.At})
}

// ran hears of a step that is done, with all runs of its project. What brings no commit outside and is for no ticket releases nothing.
func (l *releases) ran(r steps.Run, all []steps.Run) {
	if l == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if r.Undoes != "" {
		if undone := lastDone(all, r); undone != "" {
			if err := l.scribe.TakenBack(ctx, r.Repo, r.ID, undone); err != nil {
				fmt.Fprintf(os.Stderr, "[steps] that %s has undone %s does not stand in the log: %v\n", r.ID, undone, err)
			}
		}
		return
	}
	if r.Commit == "" && r.Ticket == 0 {
		return
	}
	is := ledger.Release{How: ledger.ByStep, Run: r.ID, Commit: r.Commit, Ticket: r.Ticket}
	if r.Over != nil {
		is.At = r.Over.Wall
	}
	l.out(ctx, r.Repo, is)
}

// lastDone is the run that this one has undone: the last one of that step that came to its end before it.
func lastDone(all []steps.Run, by steps.Run) (id string) {
	var at time.Time
	for _, one := range all {
		if one.Step == by.Undoes && one.State == steps.Done && one.Over != nil && one.Over.Wall.After(at) && (by.Began == nil || one.Over.Wall.Before(by.Began.Wall)) {
			id, at = one.ID, one.Over.Wall
		}
	}
	return id
}

func (l *releases) out(ctx context.Context, repo string, r ledger.Release) {
	err := l.scribe.Released(ctx, repo, r, func(from string) ledger.Named {
		if r.Commit == "" {
			return ledger.Named{}
		}
		return l.rounds.Named(ctx, repo, from, r.Commit)
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "[steps] that %s went out does not stand in the log: %v\n", r.Run, err)
	}
}
