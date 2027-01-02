package board

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
)

// At the built-in Git server the account of a project may write, and with that it may put a status of any
// name at a commit, and merge. So the main branch takes a pull request from Agenity alone there, and before
// that Agenity looks who wrote "Agenity: check" (docs/adr/0049). At a server that belongs to somebody else
// none of this happens.

// judge is the repository as Agenity itself sees it, with a login that no agent has. It is nil at a server
// that Agenity does not run.
func (b *Board) judge() *Board {
	if b.at.judge.token == "" {
		return nil
	}
	s := *b.at
	if s.writes = []key{s.judge}; len(s.keys) > 0 { // else lacks says why this project has no login now
		s.keys = s.writes
	}
	return s.board()
}

// noJudge says why Agenity itself can do nothing at the built-in Git server now, "" when it can, and at another server.
func (b *Board) noJudge() string {
	if b.at.ours && b.at.judge.token == "" {
		return b.at.lacks
	}
	return ""
}

// Merges says whether Agenity merges here for agents, though maybe not at this moment.
func (b *Board) Merges() bool { return b.at.ours }

// Guard gives the main branch of a repository the rule that keeps agents from merging what is not good:
// only Agenity merges, and, where a round was green once, only what "Agenity: check" has found good. A rule
// that is there stays, and gets what it lacks of that. Nothing of it is taken away but an account that
// agents have. It does nothing at a server that Agenity does not run.
func (r Rounds) Guard(ctx context.Context, repo, main string, green bool) error {
	b, err := Open(r.StateDir, repo)
	if err != nil || main == "" {
		return err
	}
	if no := b.noJudge(); no != "" { // it is tried again
		return Refusal{Status: http.StatusUnprocessableEntity, Words: no}
	}
	theirs := b.at.keys
	if b = b.judge(); b == nil {
		return nil
	}
	keeps, can := b.git.(forge.Keeper)
	if !can {
		return nil
	}
	others, status := make([]string, len(theirs)), ""
	for n, k := range theirs {
		others[n] = k.user
	}
	if green {
		status = StatusName
	}
	return keeps.Keep(ctx, main, b.at.judge.user, status, others)
}

// good says why a commit may not go into the main branch, nil when it may: where that asks for
// "Agenity: check", the newest one that Agenity itself has written has to be green. What somebody else has
// written there under this name counts for nothing, whether it says yes or no, and Agenity says its own
// word again after it. It looks at the main branch whatever a pull request goes into: who opened that can
// point it at another branch at any time. b is a judge.
func (b *Board) good(ctx context.Context, number int, commit string) error {
	its, can := b.git.(forge.Keeper)
	if !can {
		return nil
	}
	if only, err := its.Keeps(ctx, StatusName); err != nil || !only {
		return b.explainPull(err, "merge there")
	}
	marks, err := its.Marks(ctx, commit)
	if err != nil {
		return b.explainPull(err, "see the checks there")
	}
	var newest, own forge.Mark
	for _, one := range marks {
		if one.Name != StatusName {
			continue
		}
		if one.ID > newest.ID {
			newest = one
		}
		if one.ID > own.ID && strings.EqualFold(one.By, b.at.judge.user) {
			own = one
		}
	}
	if own.ID != 0 && own.ID != newest.ID {
		if err := b.git.Mark(ctx, commit, forge.Mark{State: own.State, Name: StatusName, Words: own.Words}); err != nil {
			return b.explainPull(err, "say there again what came out of the check")
		}
	}
	about := fmt.Sprintf("Agenity does not merge pull request #%d now: ", number)
	switch own.State {
	case "success":
		return nil
	case "":
		about += fmt.Sprintf("it has not checked its newest commit %.8s. Each push of an agent is checked by itself; when none is under way, push once more, an empty commit is enough.", commit)
		if newest.ID != 0 {
			about += fmt.Sprintf(" What %s has written there as “%s” counts for nothing.", newest.By, StatusName)
		}
	case "pending":
		about += "its check is not over yet. Whoever pushed it hears how it ends. Ask again after that."
	case "failure":
		about += "its check is red. " + own.Words
	default:
		about += "nobody knows yet whether it is good. " + own.Words
	}
	return Refusal{Status: http.StatusConflict, Words: strings.TrimSpace(about)}
}
