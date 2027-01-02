package board

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// What a person says about a change at the Git server itself is the word of its second reader too (docs/adr/0085). It is asked for when a pull
// request has changed whose branch is read a second time, and when somebody wants to merge that one: never in the round of each minute.

// Review is what somebody has said at the Git server about one commit: it can go in, or something has to be changed first.
type Review struct {
	By     string
	Passed bool
	Said   string
	At     time.Time
}

// Review is the word of persons about exactly this commit of a pull request, and there is false when nobody has said one. That of its author does
// not count, nor that of a login that agents work with, nor that of somebody who may not write there. Of each person the last one counts, and as
// long as one of them wants something changed it has not passed. Where a server does not say for which commit somebody has agreed, there is none.
func (b *Board) Review(ctx context.Context, number int, author, commit string) (is Review, there bool, err error) {
	at, says := b.git.(forge.Reviewed)
	if !says {
		return is, false, nil
	}
	all, err := at.Reviews(ctx, number)
	if err != nil {
		return is, false, b.explainPull(err, "see the reviews there")
	}
	last := map[string]forge.Review{}
	for _, v := range all { // the oldest first
		who := strings.ToLower(v.By)
		if !v.Says || v.Commit != commit || who == "" || strings.EqualFold(who, author) || b.ofAgents(who) || !v.Counts {
			continue
		}
		last[who] = v
	}
	for _, v := range last {
		if v.Over || there && (v.Passed && !is.Passed || v.Passed == is.Passed && !v.At.After(is.At)) {
			continue
		}
		is, there = Review{v.By, v.Passed, strings.TrimSpace(v.Text), v.At}, true
	}
	return is, there, nil
}

// ofAgents says whether agents can work with this login of the server.
func (b *Board) ofAgents(login string) bool {
	return slices.ContainsFunc(slices.Concat(b.at.keys, b.at.writes), func(k key) bool {
		return k != b.at.judge && (strings.EqualFold(k.user, login) || strings.EqualFold(k.login, login))
	})
}

// reviews looks at those pull requests whose change is read a second time, each once after it was changed. Whoever calls it holds k.reading.
func (s *Scribe) reviews(ctx context.Context, b *Board, project string, k *kept, works []work) {
	if s.ReadsAgain == nil {
		return
	}
	for _, w := range works {
		if w.Merged != nil || k.reviewed[w.Number].Equal(w.Updated) {
			continue
		}
		commit := s.ReadsAgain(project, w.Branch)
		if commit == "" {
			continue
		}
		is, there, err := b.Review(ctx, w.Number, w.Author, commit)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ledger: the reviews of pull request #%d of %s could not be read: %v\n", w.Number, project, err)
			continue
		}
		if k.reviewed == nil {
			k.reviewed = map[int]time.Time{}
		}
		if k.reviewed[w.Number] = w.Updated; there {
			s.Reviewed(project, w.Branch, commit, is)
		}
	}
}
