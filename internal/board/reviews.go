package board

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"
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

// hubReview is one of a pull request, in the two forms that say for which commit it is (server.reviews).
type hubReview struct {
	User      hubUser   `json:"user"`
	State     string    `json:"state"`
	Body      string    `json:"body"`
	Commit    string    `json:"commit_id"`
	At        time.Time `json:"submitted_at"`
	Place     string    `json:"author_association"` // what its author is in the repository, in one of the forms
	Official  bool      `json:"official"`           // by the rule of the branch it counts, in the other
	Dismissed bool      `json:"dismissed"`          // there too. The first form has a state for it
}

// passed says whether it is a yes. says: it is a yes or a no, and not only a remark.
func (v hubReview) passed() (is, says bool) {
	switch v.State {
	case "APPROVED":
		return true, true
	case "CHANGES_REQUESTED", "REQUEST_CHANGES", "DISMISSED":
		return false, true
	}
	return false, false
}

// Review is the word of persons about exactly this commit of a pull request, and there is false when nobody has said one. That of its author does
// not count, nor that of a login that agents work with, nor that of somebody who may not write there. Of each person the last one counts, and as
// long as one of them wants something changed it has not passed. Where a server does not say for which commit somebody has agreed, there is none.
func (b *Board) Review(ctx context.Context, number int, author, commit string) (is Review, there bool, err error) {
	size, many, counts := b.at.reviews()
	if counts == nil {
		return is, false, nil
	}
	all, err := every(size, func(page int) (some []hubReview, err error) {
		return some, b.at.ask(ctx, http.MethodGet, fmt.Sprintf("/pulls/%d/reviews?%s&page=%d", number, many, page), nil, &some)
	}, nil)
	if err != nil {
		return is, false, b.explainPull(err, "see the reviews there")
	}
	last := map[string]hubReview{}
	for _, v := range all { // the oldest first
		who := strings.ToLower(v.User.Login)
		if _, says := v.passed(); !says || v.Commit != commit || who == "" || strings.EqualFold(who, author) || b.ofAgents(who) || !counts(v) {
			continue
		}
		last[who] = v
	}
	for _, v := range last {
		passed, _ := v.passed()
		if v.Dismissed || v.State == "DISMISSED" || there && (passed && !is.Passed || passed == is.Passed && !v.At.After(is.At)) {
			continue
		}
		is, there = Review{v.User.Login, passed, strings.TrimSpace(v.Body), v.At}, true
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
		if w.merged != nil || k.reviewed[w.number].Equal(w.updated) {
			continue
		}
		commit := s.ReadsAgain(project, w.branch)
		if commit == "" {
			continue
		}
		is, there, err := b.Review(ctx, w.number, w.author, commit)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ledger: the reviews of pull request #%d of %s could not be read: %v\n", w.number, project, err)
			continue
		}
		if k.reviewed == nil {
			k.reviewed = map[int]time.Time{}
		}
		if k.reviewed[w.number] = w.updated; there {
			s.Reviewed(project, w.branch, commit, is)
		}
	}
}
