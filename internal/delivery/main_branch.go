package delivery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"
)

// A Git server keeps a change that no check has passed out of the main branch only where somebody has made a rule for it, and
// not everybody can: some servers have none for a private repository on their free plan. Whoever may push may also merge there, an agent
// too. So Agenity looks at what has come to the main branch, and says once to the person what no green check has passed: who, what,
// and the way back. It takes nothing back by itself. docs/adr/0053, "Who wrote it".

// arrived is what has come to the main branch and has not been judged yet.
type arrived struct {
	From   string `json:"from"` // the newest commit before it
	Commit string `json:"commit"`
	Agent  string `json:"agent,omitempty"` // that pushed it, as far as Agenity knows
}

// mostGood is how many green ones a project remembers, by git's name of all their files together.
const mostGood = 50

// passes notes that the check was green for these files.
func (p *project) passes(files string) {
	if files == "" {
		return
	}
	p.Passes = append(slices.DeleteFunc(p.Passes, func(f string) bool { return f == files }), files)
	p.Passes = p.Passes[max(0, len(p.Passes)-mostGood):]
}

// arrives notes that the main branch has another commit. A project in which no check was ever green has none to miss.
func (p *project) arrives(commit, agent string) {
	was := p.Heads[p.Main]
	if !p.Seen || !p.Stands || was == "" || commit == "" || commit == was {
		return
	}
	if p.Arrived == nil {
		p.Arrived = &arrived{From: was}
	}
	p.Arrived.Commit, p.Arrived.Agent = commit, agent
}

// tellMain judges what has come to the main branches.
func (r *Rounds) tellMain(ctx context.Context) {
	for _, repo := range r.Agents.Repos() {
		if ctx.Err() != nil {
			return
		}
		key := "main " + repo
		r.mu.Lock()
		p := *r.projectLocked(repo)
		p.Passes = slices.Clone(p.Passes)
		one, waits := p.Arrived, time.Now().Before(r.waits[key])
		if one != nil {
			its := *one
			one = &its
			// Its own check is still to come, or runs. That one has the last word.
			waits = waits || slices.ContainsFunc(r.kept.Rounds, func(it *Round) bool {
				return it.Repo == repo && it.Commit == one.Commit && (!it.over() || !it.Told || it.Next != nil)
			})
		}
		r.mu.Unlock()
		if one == nil || waits {
			continue
		}
		open, err := r.unpassed(ctx, repo, p, *one)
		if err != nil {
			fmt.Fprintf(os.Stderr, "delivery: nobody can say yet whether a check has passed %s: %v\n", short(one.Commit), err)
			r.mu.Lock()
			r.waits[key] = time.Now().Add(5 * r.Look)
			r.mu.Unlock()
			continue
		}
		if len(open) > 0 {
			words, help := aboutMain(p.Main, open)
			r.person(r.agentOf(repo, one.Agent), words, help)
		}
		r.mu.Lock()
		if now := r.projectLocked(repo); now.Arrived != nil && now.Arrived.Commit == one.Commit {
			now.Arrived = nil
			_ = r.keepLocked()
		} else if now.Arrived != nil { // more has come meanwhile
			now.Arrived.From = one.Commit
		}
		r.mu.Unlock()
	}
}

// agentOf is an agent whose team works on a repository: the one that pushed, or else the one of its last round.
func (r *Rounds) agentOf(repo, pushed string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, one := range slices.Backward(r.kept.Rounds) {
		if pushed == "" && one.Repo == repo {
			pushed = one.Agent
		}
	}
	return pushed
}

// onMain is a commit of the main branch.
type onMain struct {
	commit, who, what string
	merge             bool
}

// unpassed are those that have come and that no green check has passed, the newest first. The check of a commit itself has the last
// word. Where it has none, a check has passed it when it was green for exactly these files, because a squashed change is another
// commit, or for what it merges, when the merge brings nothing of its own.
func (r *Rounds) unpassed(ctx context.Context, repo string, p project, one arrived) (open []onMain, err error) {
	mirror := r.mirrorOf(repo)
	if !r.is(ctx, mirror, one.Commit) {
		if err := r.fetch(ctx, mirror, &Round{Repo: repo, Branch: p.Main, Commit: one.Commit}, p.Main); err != nil {
			return nil, err
		}
		if !r.is(ctx, mirror, one.Commit) {
			return nil, nil // it is gone from there already
		}
	}
	since := []string{"-1", one.Commit}
	if r.is(ctx, mirror, one.From) {
		since = []string{"-50", one.From + ".." + one.Commit}
	}
	log, err := r.git(ctx, mirror, append([]string{"log", "--first-parent", "--format=%H%x00%T%x00%P%x00%an%x00%s"}, since...)...)
	if err != nil {
		return nil, err
	}
	said := map[string]string{} // by the last check of each commit
	r.mu.Lock()
	for _, it := range r.kept.Rounds {
		if it.Repo == repo && (it.State == Green || it.State == Red) {
			said[it.Commit] = it.State
		}
	}
	r.mu.Unlock()
	for line := range strings.Lines(log) {
		f := strings.SplitN(strings.TrimSpace(line), "\x00", 5)
		if len(f) < 5 {
			continue
		}
		parents := strings.Fields(f[2])
		if said[f[0]] == Green || said[f[0]] == "" && slices.Contains(p.Passes, f[1]) {
			break // these files have passed, with all that lies below
		}
		if said[f[0]] == "" && len(parents) == 2 && said[parents[1]] == Green {
			plain, err := r.onlyMerges(ctx, mirror, f[1], parents)
			if err != nil {
				return nil, err
			}
			if plain {
				continue
			}
		}
		open = append(open, onMain{f[0], f[3], f[4], len(parents) > 1})
	}
	return open, nil
}

// onlyMerges says whether the files of a merge are those that git makes of its two parents by itself. Of a conflict somebody made
// them, and so they are new.
func (r *Rounds) onlyMerges(ctx context.Context, mirror, files string, parents []string) (bool, error) {
	made, err := r.git(ctx, mirror, "merge-tree", "--write-tree", parents[0], parents[1])
	if no := (*exec.ExitError)(nil); errors.As(err, &no) && (no.ExitCode() == 1 || no.ExitCode() == 129) { // 129: git before 2.38 cannot tell
		return false, nil
	}
	return strings.TrimSpace(made) == files, err
}

func aboutMain(branch string, open []onMain) (words, help string) {
	first := open[0]
	what := first.what
	if long := []rune(what); len(long) > 80 {
		what = string(long[:79]) + "…"
	}
	words = fmt.Sprintf("On the branch %s stands a change that no green check of Agenity has passed: “%s” by %s (%s).", branch, what, first.who, short(first.commit))
	if n := len(open) - 1; n == 1 {
		words += " And one more before it."
	} else if n > 1 {
		words += fmt.Sprintf(" And %d more before it.", n)
	}
	back := "git revert " + short(first.commit)
	if first.merge {
		back = "git revert -m 1 " + short(first.commit)
	}
	return words, fmt.Sprintf("If it should not be there, tell your team to take it back, or do it yourself: %s. A rule at your Git server keeps such a change out, where your plan there has rules.", back)
}
