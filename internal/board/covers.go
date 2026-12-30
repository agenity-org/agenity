package board

import (
	"context"
	"slices"
	"time"
)

// Covers says whether a ticket of a repository belongs to work that began at a time: one that was
// made or closed since then, one that an agent of that work has, or one in work that nobody has.
// ours are the tickets that agents have, true for those who did the work.
func Covers(stateDir string) func(ctx context.Context, repo string, since time.Time, ours map[int]bool) (bool, error) {
	return func(ctx context.Context, repo string, since time.Time, ours map[int]bool) (bool, error) {
		b, err := Open(stateDir, repo)
		if err != nil {
			return false, err
		}
		all, _, err := b.List(ctx, "all")
		return slices.ContainsFunc(all, func(i Issue) bool { return i.covers(since, ours) }), err
	}
}

func (i Issue) covers(since time.Time, ours map[int]bool) bool {
	if !i.Created.Before(since) || i.Ended != nil && !i.Ended.Before(since) {
		return true
	}
	mine, taken := ours[i.Number]
	inWork := i.Shown() == Columns[1].ID || i.Shown() == Columns[2].ID
	return !i.Closed && (mine || inWork && !taken && len(i.Assignees) == 0)
}
