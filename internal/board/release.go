package board

import (
	"cmp"
	"context"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Released writes into the log that a commit has gone out, and with which tickets (docs/adr/0082). named are the numbers that the
// commits name which came since another one, "" for all that there are. It can be told again, and it also stands there when
// no ticket went with it: the next one begins behind it.
func (s *Scribe) Released(ctx context.Context, repo string, r ledger.Release, named func(from string) ledger.Named) error {
	if s == nil {
		return nil
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	k.adds.Lock()
	defer k.adds.Unlock()
	log, err := s.events(ctx, project, k)
	if err != nil {
		return err
	}
	if now := time.Now(); r.At.IsZero() || r.At.After(now) {
		r.At = now
	}
	e := r.Event(project, nil)
	last, there := r.Before(log)
	if k.knows(e.ID) || r.How == ledger.ByTag && there && !r.At.After(last.At) { // whoever puts a tag on an old commit releases nothing
		return nil
	}
	e.Data.Tickets = r.GoesOut(log, s.standing(project).tickets, named(last.Data.Commit))
	return s.Log().Append(ctx, e)
}

// TakenBack writes into the log that a run of a step has undone another one, whose tickets are not out any more.
func (s *Scribe) TakenBack(ctx context.Context, repo, run, undone string) error {
	if s == nil {
		return nil
	}
	project := runtime.RepoAddress(repo)
	k := s.of(project)
	k.adds.Lock()
	defer k.adds.Unlock()
	log, err := s.events(ctx, project, k)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(log, func(e ledger.Event) bool {
		return e.Kind == ledger.DeployDone && e.Data.How == ledger.ByStep && cmp.Or(e.Data.Run, "-") == undone
	})
	id := ledger.ServerID(project, ledger.DeployRestored, run)
	if at < 0 || k.knows(id) {
		return nil
	}
	return s.Log().Append(ctx, ledger.Event{ID: id, Project: project, At: time.Now(), Kind: ledger.DeployRestored, From: ledger.Own, Data: ledger.Data{Run: run, Tickets: log[at].Data.Tickets}})
}

// knows says whether an event stands in the log, as it was read last.
func (k *kept) knows(id string) bool {
	k.book.Lock()
	defer k.book.Unlock()
	return k.has[id]
}
