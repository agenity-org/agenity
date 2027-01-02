package board

import (
	"context"
	"errors"
	"net/http"

	"github.com/agenity-org/agenity/internal/forge"
)

// StatusName is what the status of a round is called at a commit. Another one of the same name
// takes the place of the one before.
const StatusName = "Agenity: check"

// Rounds is what the rounds of a project need of its Git server (delivery.Server).
type Rounds struct{ StateDir string }

func (r Rounds) Name(repo string) (string, error) {
	b, err := Open(r.StateDir, repo)
	if err != nil {
		return "", err
	}
	return b.Server, nil
}

func (r Rounds) Untouched(ctx context.Context, repo string) (bool, error) {
	b, err := Open(r.StateDir, repo)
	if err != nil {
		return false, err
	}
	found, _, err := b.List(ctx, "all")
	return err == nil && len(found) == 0, err
}

func (r Rounds) Ticket(ctx context.Context, repo, title, text, kind string, points int) (int, error) {
	b, err := Open(r.StateDir, repo)
	if err != nil {
		return 0, err
	}
	made, err := b.Create(ctx, title, text)
	if err != nil {
		return 0, err
	}
	if kind != "" {
		err = b.Type(ctx, made.Number, kind)
	}
	return made.Number, errors.Join(err, b.Estimate(ctx, made.Number, points))
}

func (r Rounds) Comment(ctx context.Context, repo string, ticket int, text string) error {
	b, err := Open(r.StateDir, repo)
	if err != nil {
		return err
	}
	_, err = b.Comment(ctx, ticket, text)
	return err
}

// Say puts a status at a commit: "pending", "success", "failure" or "error" (nobody can say).
func (r Rounds) Say(ctx context.Context, repo, commit, state, sentence string) error {
	b, err := Open(r.StateDir, repo)
	if err != nil {
		return err
	}
	if judge := b.judge(); judge != nil { // with that login alone: another one counts for nothing
		b = judge
	}
	if words, most := []rune(sentence), b.at.facts.MostWords(); len(words) > most {
		sentence = string(words[:most-1]) + "…"
	}
	err = b.git.Mark(ctx, commit, forge.Mark{State: state, Name: StatusName, Words: sentence})
	if s := status(err); b.at.lacks == "" && !b.at.short() && (s == http.StatusForbidden || s == http.StatusNotFound || s == http.StatusUnauthorized) {
		return Refusal{Status: http.StatusUnprocessableEntity, Words: "The connected account at " + b.Server + " may not put a status at a commit, so the result stands only in Agenity. Connect one that may write to the repository, " + whereAccounts + "."}
	}
	return b.explain(ctx, err, 0, true)
}
