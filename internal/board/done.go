package board

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// mostLeft are the tickets that one sentence names.
const mostLeft = 6

// known are the tickets of a repository as they are known at this moment. The server is asked only when somebody did something there a moment
// ago: an agent hands in and ends its step in one breath.
func (s *Scribe) known(repo string) []Issue {
	k := s.of(runtime.RepoAddress(repo))
	s.mu.Lock()
	soon := !k.wished.IsZero()
	s.mu.Unlock()
	if soon {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = s.Read(ctx, repo) // it says so itself, and what was known counts
		cancel()
	}
	k.book.Lock()
	defer k.book.Unlock()
	issues := make([]Issue, 0, len(k.tickets))
	for _, i := range k.tickets {
		issues = append(issues, i)
	}
	return issues
}

// NotDone are the tickets of a repository that are to be done and not proven, by number and in words (docs/adr/0093, 8). only is one of them, 0 for
// all. still is that nothing goes on there any more: others are proven, and none of these is in work or handed in. What Agenity itself
// has put there does not count, and neither does what a person wishes and nobody has planned.
func (s *Scribe) NotDone(repo string, only int) (numbers []int, words string, still bool) {
	if s == nil || repo == "" {
		return nil, "", false
	}
	issues := s.known(repo)
	slices.SortFunc(issues, func(a, b Issue) int { return a.Number - b.Number })
	log := s.standing(repo)
	goesOn, proven := false, false
	var said []string
	for _, i := range issues {
		is := log.now(i)
		place := is.Place()
		proven = proven || place == ledger.Proven && !is.Own
		if only > 0 && i.Number != only || is.Own || place == ledger.Wishes && is.OfPerson() && !is.Named {
			continue
		}
		how := ""
		switch place {
		case ledger.Wishes, ledger.Ready:
			how = "has not begun"
		case ledger.InWork:
			how, goesOn = "is in work", true
		case ledger.InReview:
			how, goesOn = "is handed in and not in yet", true
		case ledger.Unproven:
			switch is.Asked {
			case "":
				how = "is in, and nobody has seen it work"
			case ledger.Person:
				how = "is in, and the person has not said yet that it works"
			default:
				how = fmt.Sprintf("is in, and %s has not said yet that it works", is.Asked)
			}
		default:
			continue
		}
		numbers = append(numbers, i.Number)
		said = append(said, fmt.Sprintf("ticket #%d “%s” %s", i.Number, i.Title, how))
	}
	if more := len(said) - mostLeft; more > 0 {
		said = append(said[:mostLeft], fmt.Sprintf("%d others are not proven either", more))
	}
	return numbers, strings.Join(said, "; "), proven && !goesOn && len(numbers) > 0
}
