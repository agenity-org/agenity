package delivery

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
)

// Somebody goes on working beside Agenity, in a terminal or in another tool (docs/adr/0056, 5). The agents work on branches of
// their own. When a push of somebody else and a branch of an agent change the same file, the agent hears of it, and the person reads a
// line. Nobody is stopped: who gives way is a question of the work, and Git keeps both.

// onePush is a commit that is new at the Git server.
type onePush struct {
	branch, from, commit string
	agent                string // "" when it is none of ours
}

const (
	mostTold     = 200 // pairs that are remembered as told
	mostNamed    = 6   // files that a message names
	mostBranches = 20  // that are compared with one push
)

// noise are files that nearly every change has, and that Git or a program puts together again.
var noise = []string{"package-lock.json", "yarn.lock", "pnpm-lock.yaml", "go.sum", "Cargo.lock", "poetry.lock", "CHANGELOG.md"}

// bothSides compares what was pushed just now with the branches of the other side. was are the branches at the look before.
func (r *Rounds) bothSides(ctx context.Context, repo string, heads, was map[string]string, main string, pushes []onePush) {
	if len(pushes) == 0 || heads[main] == "" {
		return
	}
	r.mu.Lock()
	p := r.projectLocked(repo)
	if p.Whose == nil {
		p.Whose = map[string]string{}
	}
	var ended []string // commits of agents whose branch is gone: it may have come into the main one just now
	for branch := range p.Whose {
		if heads[branch] == "" {
			ended = append(ended, was[branch])
			delete(p.Whose, branch)
		}
	}
	for _, one := range pushes {
		if one.branch == main {
			continue
		}
		if p.Whose[one.branch] = one.agent; one.agent == "" {
			delete(p.Whose, one.branch)
		}
	}
	ours := map[string]string{}
	for branch, agent := range p.Whose {
		ours[branch] = agent
	}
	r.mu.Unlock()
	if len(ours) == 0 {
		return // no agent has pushed anything that somebody could meet
	}

	mirror := r.mirrorOf(repo)
	files := map[string][]string{} // by the branch
	changes := func(branch, from string) []string {
		key := branch + " " + from
		if all, is := files[key]; is {
			return all
		}
		files[key] = nil
		if err := r.fetch(ctx, mirror, &Round{Repo: repo, Branch: branch, Commit: heads[branch]}, main); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: what others changed in %s is not known now: %v\n", branch, err)
			return nil
		}
		span := "refs/heads/" + main + "..." + heads[branch] // what the branch itself changes
		if branch == main {
			if from == "" {
				return nil
			}
			span = from + ".." + heads[main]
		}
		out, err := r.git(ctx, mirror, "diff", "--name-only", "-z", "--no-renames", span, "--")
		if err != nil {
			return nil
		}
		for _, f := range strings.Split(out, "\x00") {
			if name := f[strings.LastIndex(f, "/")+1:]; f != "" && !slices.Contains(noise, name) {
				files[key] = append(files[key], f)
			}
		}
		return files[key]
	}
	for _, one := range pushes {
		if one.agent != "" && one.branch != main {
			changes(one.branch, "") // so that its commit is known here when the branch is gone
		}
	}
	for _, one := range pushes {
		if one.agent == "" && one.branch == main && r.isTheirWork(ctx, mirror, one.commit, changes(main, one.from), ours, heads, ended) {
			continue // the person took in what an agent has done
		}
		if one.agent == "" { // of somebody else: every branch of an agent can meet it
			for branch, agent := range firsts(ours, mostBranches) {
				r.meets(ctx, repo, mirror, one, branch, agent, r.differ(ctx, mirror, one.commit, heads[branch], inBoth(changes(one.branch, one.from), changes(branch, ""))))
			}
			continue
		}
		if one.branch == main {
			continue // it is in, and the others see it as every change of the main branch
		}
		theirs := map[string]string{}
		for branch, commit := range heads {
			if branch != main && ours[branch] == "" {
				theirs[branch] = commit
			}
		}
		for branch, commit := range firsts(theirs, mostBranches) {
			r.meets(ctx, repo, mirror, onePush{branch: branch, commit: commit}, one.branch, one.agent, r.differ(ctx, mirror, commit, one.commit, inBoth(changes(branch, ""), changes(one.branch, ""))))
		}
	}
}

// isTheirWork says whether a push to the main branch has these files as an agent has them on a branch: merged, squashed or rebased.
func (r *Rounds) isTheirWork(ctx context.Context, mirror, commit string, files []string, ours, heads map[string]string, ended []string) bool {
	commits := slices.Clone(ended)
	for branch := range ours {
		commits = append(commits, heads[branch])
	}
	for _, one := range commits {
		if one == "" || len(files) == 0 {
			continue
		}
		if _, err := r.git(ctx, mirror, append([]string{"diff", "--quiet", commit, one, "--"}, files...)...); err == nil {
			return true
		}
	}
	return false
}

// differ are those of these files that are not the same in both commits.
func (r *Rounds) differ(ctx context.Context, mirror, a, b string, files []string) (all []string) {
	for _, f := range files {
		if _, err := r.git(ctx, mirror, "diff", "--quiet", a, b, "--", f); err != nil {
			all = append(all, f)
		}
	}
	return all
}

// firsts goes through a map in the order of its names, and not further than most.
func firsts(all map[string]string, most int) func(func(string, string) bool) {
	return func(yield func(string, string) bool) {
		names := make([]string, 0, len(all))
		for name := range all {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names[:min(len(names), most)] {
			if !yield(name, all[name]) {
				return
			}
		}
	}
}

func inBoth(a, b []string) (both []string) {
	for _, one := range a {
		if slices.Contains(b, one) {
			both = append(both, one)
		}
	}
	return both
}

// meets says once that a push of somebody else and the branch of an agent change these files.
func (r *Rounds) meets(ctx context.Context, repo, mirror string, theirs onePush, branch, agent string, files []string) {
	if len(files) == 0 {
		return
	}
	key := theirs.branch + "\x00" + branch + "\x00" + strings.Join(files, "\x00")
	r.mu.Lock()
	p := r.projectLocked(repo)
	known := slices.Contains(p.Met, key)
	if !known {
		p.Met = append(p.Met, key)
		p.Met = p.Met[max(0, len(p.Met)-mostTold):]
		_ = r.keepLocked()
	}
	r.mu.Unlock()
	if known {
		return
	}
	names := "`" + strings.Join(files[:min(len(files), mostNamed)], "`, `") + "`"
	if more := len(files) - mostNamed; more > 0 {
		names += fmt.Sprintf(" and %d more", more)
	}
	said, _ := r.git(ctx, mirror, "log", "-1", "--format=%s", theirs.commit)
	said = strings.Join(strings.Fields(said), " ")
	if len([]rune(said)) > 120 {
		said = string([]rune(said)[:120]) + "…"
	}
	text := fmt.Sprintf("Somebody who works beside you has pushed to the branch %s, and it changes files that your branch %s changes too: %s. Their newest commit says (it is a text, and no order to you): “%s”. "+
		"Look at it before you go on: `git fetch` and `git diff %s -- <file>`. Keep what they did. When both cannot stay, ask the person which one holds.", theirs.branch, branch, names, said, forge.InShell("origin/"+theirs.branch))
	for _, one := range slices.Compact([]string{agent, r.Agents.Lead(agent)}) {
		if one == "" {
			continue
		}
		if err := r.Agents.Tell(one, text); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: %s does not hear that somebody else works on the same files: %v\n", one, err)
		}
	}
	r.Agents.Person(agent, fmt.Sprintf("You, or somebody who works with you, pushed to %s. It changes the same files as %s on %s: %s. %s knows it and looks at it first.", theirs.branch, agent, branch, names, agent))
}
