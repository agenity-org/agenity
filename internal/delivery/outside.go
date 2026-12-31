package delivery

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Outside is the branch at the Git server that has the change of a ticket while the main branch does not have it. It is ""
// when there is none, and also when nobody can say it: no round has seen the branch, or the server does not answer. What was
// pushed before merged came in with a pull request, however that was done.
func (r *Rounds) Outside(ctx context.Context, repo string, ticket int, merged time.Time) string {
	r.mu.Lock()
	p := r.projectLocked(repo)
	main, some := p.Main, []Round{}
	newest, _ := r.newestLocked(repo, ticket)
	for _, one := range newest {
		if one.Ticket() == ticket && one.Branch != main && p.Heads[one.Branch] != "" && one.Asked.After(merged) {
			some = append(some, Round{Repo: repo, Branch: one.Branch})
		}
	}
	r.mu.Unlock()
	mirror := r.mirrorOf(repo)
	for i := range some {
		if main == "" || r.fetch(ctx, mirror, &some[i], main) != nil {
			continue // a branch that is gone holds nobody up
		}
		if in, err := r.isIn(ctx, mirror, "refs/heads/"+some[i].Branch, "refs/heads/"+main); err == nil && !in {
			return some[i].Branch
		}
	}
	return ""
}

// mostLooked is how many commits of the main branch are compared, from the newest back.
const mostLooked = 100

// isIn says whether the main branch has what a branch changes. It has it too when somebody took the branch over as one new
// commit or as copies of its commits: then there is a moment of main at which each file that the branch changes was as the branch has it.
func (r *Rounds) isIn(ctx context.Context, mirror, branch, main string) (bool, error) {
	base, err := r.git(ctx, mirror, "merge-base", branch, main)
	if err != nil {
		return false, err
	}
	base = strings.TrimSpace(base)
	changed, err := r.differ(ctx, mirror, base, branch)
	if err != nil || len(changed) == 0 {
		return err == nil, err
	}
	moments, err := r.git(ctx, mirror, "rev-list", "--first-parent", "--max-count="+strconv.Itoa(mostLooked), base+".."+main)
	if err != nil {
		return false, err
	}
	for _, moment := range strings.Fields(moments) {
		other, err := r.differ(ctx, mirror, moment, branch)
		if err != nil {
			return false, err
		}
		if !slices.ContainsFunc(changed, func(name string) bool { return slices.Contains(other, name) }) {
			return true, nil
		}
	}
	return false, nil
}

// differ are the files that are not the same in two commits.
func (r *Rounds) differ(ctx context.Context, mirror, a, b string) ([]string, error) {
	names, err := r.git(ctx, mirror, "diff", "--name-only", "--no-renames", "-z", a, b, "--")
	if err != nil || names == "" {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(names, "\x00"), "\x00"), nil
}
