package board

import (
	"maps"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
)

func TestTheTicketOfSomeWork(t *testing.T) {
	since := time.Date(2026, 12, 31, 9, 0, 0, 0, time.UTC)
	old, now := since.Add(-time.Hour), since.Add(time.Minute)
	for what, c := range map[string]struct {
		is   Issue
		ours map[int]bool
		want bool
	}{
		"made since then":                 {Issue{Number: 1, Created: now, Column: "backlog"}, nil, true},
		"closed since then":               {Issue{Number: 1, Created: old, Closed: true, Ended: &now, Column: "completed"}, nil, true},
		"closed before":                   {Issue{Number: 1, Created: old, Closed: true, Ended: &old, Column: "completed"}, nil, false},
		"waits":                           {Issue{Number: 1, Created: old, Column: "backlog"}, nil, false},
		"in work":                         {Issue{Number: 1, Created: old, Column: "in-progress"}, nil, true},
		"in review":                       {Issue{Number: 1, Created: old, Column: "uat"}, nil, true},
		"in work, and a person has it":    {Issue{Number: 1, Created: old, Column: "in-progress", Assignees: []string{"ada"}}, nil, false},
		"in work, and another team at it": {Issue{Number: 1, Created: old, Column: "in-progress"}, map[int]bool{1: false}, false},
		"a helper has it":                 {Issue{Number: 1, Created: old, Column: "backlog", Assignees: []string{"ada"}}, map[int]bool{1: true}, true},
		"a helper had it":                 {Issue{Number: 1, Created: old, Closed: true, Ended: &old}, map[int]bool{1: true}, false},
	} {
		if got := c.is.covers(since, c.ours); got != c.want {
			t.Errorf("%s: %v", what, got)
		}
	}
}

func TestTheTicketsAreReadAtTheServer(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		h := boardtest.New(t, kind)
		state := connected(t, runtime.GitProvider{Kind: runtime.GitProviderKind(kind), RepoURL: h.URL, Token: h.Token, CommitName: "Ada"})
		covers, since := Covers(state), time.Now()
		if is, err := covers(t.Context(), h.Repo(), since, nil); is || err != nil {
			t.Errorf("%s: without a ticket: %v, %v", kind, is, err)
		}
		h.Add(boardtest.Issue{Title: "The page", Labels: []string{"status/in-progress"}})
		if is, err := covers(t.Context(), h.Repo(), since, nil); !is || err != nil {
			t.Errorf("%s: with one in work: %v, %v", kind, is, err)
		}
		h.Off = true
		if is, err := covers(t.Context(), h.Repo(), since, nil); is || err == nil {
			t.Errorf("%s: without issues: %v, %v", kind, is, err)
		}
	}
}

// Whoever has to go on with the work of a repository gets its tickets as they stand: what is
// closed or set aside is not to be done.
func TestTheTicketsAsTheyStand(t *testing.T) {
	for _, kind := range []string{"github", "gitlab", "gitea"} {
		h := boardtest.New(t, kind)
		state := connected(t, runtime.GitProvider{Kind: runtime.GitProviderKind(kind), RepoURL: h.URL, Token: h.Token, CommitName: "Ada"})
		h.Add(boardtest.Issue{Title: "In work", Labels: []string{"status/in-progress"}})
		h.Add(boardtest.Issue{Title: "Set aside", Labels: []string{"status/parked"}})
		h.Add(boardtest.Issue{Title: "Done", Closed: true})
		got, err := Now(state)(t.Context(), h.Repo())
		open := map[string]bool{}
		for _, i := range got {
			open[i.Title] = i.Open && i.Number > 0
			if i.Closed.IsZero() == (i.Title == "Done") {
				t.Errorf("%s: %q was closed at %v", kind, i.Title, i.Closed)
			}
		}
		if err != nil || !maps.Equal(open, map[string]bool{"In work": true, "Set aside": false, "Done": false}) {
			t.Errorf("%s: %+v, %v", kind, got, err)
		}
		h.Off = true
		if got, err := Now(state)(t.Context(), h.Repo()); len(got) != 0 || err == nil {
			t.Errorf("%s: without issues: %v, %v", kind, got, err)
		}
	}
}
