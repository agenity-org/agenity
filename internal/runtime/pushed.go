package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"
)

// What the rounds of a project (internal/delivery) need to know of the agents and of the Git
// servers. The Git server says that a branch has a new commit, but not which agent pushed it: all
// of them push with the account of the person. So the places of the agents are asked.

// ReposInWork are the repositories in which agents work now.
func (r *Runtime) ReposInWork() (all []string) {
	for _, one := range r.runningAgents() {
		if repo := r.repoNamed(one.Name); repo != "" && !slices.Contains(all, repo) {
			all = append(all, repo)
		}
	}
	slices.Sort(all)
	return all
}

func (r *Runtime) runningAgents() (all []*SessionInfo) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, info := range r.info {
		if !info.Exited && !unseen(info) {
			all = append(all, copyOf(info))
		}
	}
	slices.SortFunc(all, func(a, b *SessionInfo) int { return strings.Compare(a.Name, b.Name) })
	return all
}

func (r *Runtime) repoNamed(name string) string {
	is, known := r.Standing(name)
	if !known {
		return ""
	}
	return r.TicketRepo(is)
}

// pushedTime is how long the place of one agent has to say what it knows of a commit.
const pushedTime = 10 * time.Second

// WhoPushed is the agent that has pushed a commit as the newest one of a branch, and the text of a
// file as it is in that commit, "" where it has none. The name is "" when it was no agent of
// ours. The error says that a place gave no answer and no other one had pushed it.
func (r *Runtime) WhoPushed(ctx context.Context, repo, branch, commit, file string) (name, text string, err error) {
	best, helper := 0, false
	for _, one := range r.runningAgents() {
		is, known := r.Standing(one.Name)
		if !known {
			continue
		}
		if its, no := r.WhichRepo(is); its != repo {
			if no != nil && IsBuiltInGit(repo) {
				err = errors.Join(err, fmt.Errorf("%s: %w", one.Name, no))
			}
			continue
		}
		answer, asked := r.lookPushed(ctx, one, branch, commit, file)
		if asked != nil {
			if !errors.Is(asked, ErrNoPlace) {
				err = errors.Join(err, fmt.Errorf("%s: %w", one.Name, asked))
			}
			continue
		}
		// Copies of one clone share the note of what was pushed. Then the one that is on the
		// branch did it, and of several that stand there a helper goes before its lead.
		facts, sure := strings.Fields(string(answer["facts"].bytes)), 0
		for word, counts := range map[string]int{"pushed": 4, "on": 2, "newest": 1} {
			if slices.Contains(facts, word) {
				sure += counts
			}
		}
		if slices.Contains(facts, "fetched") && !slices.Contains(facts, "pushed") {
			continue // it came from the server, so somebody else has pushed it
		}
		if sure > best || sure == best && sure > 0 && is.Helper && !helper {
			best, helper, name, text = sure, is.Helper, one.Name, string(answer["file"].bytes)
		}
	}
	if best >= 3 { // it stands on that commit and that branch, or it is noted there. Else it only fetched it
		return name, text, nil
	}
	return "", "", err
}

func (r *Runtime) lookPushed(ctx context.Context, info *SessionInfo, branch, commit, file string) (map[string]frame, error) {
	out := &firstBytes{most: mostAnswer}
	if err := r.inItsPlace(ctx, info, "pushed", commit+"\n"+branch+"\n"+file+"\n", looks, pushedTime, out); err != nil {
		return nil, err
	}
	return readAnswer(out.kept)
}

// TicketsIn are the tickets of a repository that an agent was given.
func (r *Runtime) TicketsIn(name, repo string) (all []int) {
	is, _ := r.Standing(name)
	for _, t := range is.Tickets {
		if t.Repo == repo {
			all = append(all, t.Number)
		}
	}
	return all
}

// LeadOf is the lead of the work of an agent, "" when nobody leads it. For a lead it is itself.
func (r *Runtime) LeadOf(name string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.wantedLocked(name)
	if d == nil {
		return ""
	}
	if is, _ := r.standingLocked(name); is.Leads() {
		return name
	}
	for _, id := range d.above() {
		if up := r.desired[id]; up != nil {
			if is, _ := r.standingLocked(up.spec.Name); is.Leads() {
				return up.spec.Name
			}
		}
	}
	return ""
}

// SomeAreContained says that code can come here which must not read what Agenity can: agents run in containers of their own, here or elsewhere,
// or somebody who is a stranger now has given work in a project (rights.StrangerIn). Others can run beside Agenity.
func (r *Runtime) SomeAreContained() bool {
	if !r.sharedHome() || r.apart() {
		return true
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if book := r.rights.Load(); book != nil {
		for project := range r.teams {
			if book.StrangerIn(project) {
				return true
			}
		}
	}
	return len(r.far.runs) > 0
}

// BranchesOf are the branches of a repository at its Git server with their newest commits, and the
// name of the main one, "" when it has no commit yet.
func (r *Runtime) BranchesOf(ctx context.Context, repo string) (heads map[string]string, main string, err error) {
	var out firstBytes
	address := strings.TrimSuffix(repo, "/") + ".git"
	err = r.withAccount(address, func(user, password string) error {
		out = firstBytes{most: 8 << 20}
		return r.gitTo(ctx, &out, address, user, password, "", gitReply, "ls-remote", "--symref", "--", address, "HEAD", "refs/heads/*")
	})
	if err != nil {
		return nil, "", err
	}
	heads = map[string]string{}
	for line := range strings.Lines(string(out.kept)) {
		what, ref, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if branch, is := strings.CutPrefix(ref, "refs/heads/"); is {
			heads[branch] = what
		} else if of, is := strings.CutPrefix(what, "ref: refs/heads/"); is && ref == "HEAD" {
			main = of
		}
	}
	return heads, main, nil
}

// FetchBranches brings branches of a repository into a bare one that belongs to Agenity alone.
func (r *Runtime) FetchBranches(ctx context.Context, repo, into string, branches ...string) error {
	address := strings.TrimSuffix(repo, "/") + ".git"
	return r.withAccount(address, func(user, password string) error {
		args := []string{"-C", into, "-c", "core.hooksPath=/dev/null", "fetch", "--quiet", "--force", "--no-tags", "--no-recurse-submodules", "--no-auto-maintenance", "--no-write-fetch-head", "--", address}
		for _, b := range branches {
			args = append(args, "+refs/heads/"+b+":refs/heads/"+b)
		}
		return r.gitTo(ctx, io.Discard, address, user, password, into, fetchLimit, args...)
	})
}

// FetchTags brings all tags of a repository into a bare one that belongs to Agenity alone.
func (r *Runtime) FetchTags(ctx context.Context, repo, into string) error {
	address := strings.TrimSuffix(repo, "/") + ".git"
	return r.withAccount(address, func(user, password string) error {
		return r.gitTo(ctx, io.Discard, address, user, password, into, fetchLimit, "-C", into, "-c", "core.hooksPath=/dev/null", "fetch", "--quiet", "--force", "--no-recurse-submodules", "--no-auto-maintenance", "--no-write-fetch-head", "--", address, "+refs/tags/*:refs/tags/*")
	})
}

// withAccount is how the daemon itself reads a repository, for the rounds and for the memory: with the
// accounts that GitAccounts has for it, so at the built-in Git server with the login of that project and
// with no other one. do gets that account and hands it to nobody.
func (r *Runtime) withAccount(address string, do func(user, password string) error) error {
	accounts, err := GitAccounts(r.stateDir, address)
	if err != nil {
		return err
	}
	_, err = r.whoMay(accounts, address, do)
	return err
}

// gitTo is gitFrom with the output of git, and with an end from outside.
func (r *Runtime) gitTo(ctx context.Context, out io.Writer, address, user, password, grows string, limit time.Duration, args ...string) error {
	g := gitWith(address, user, password, grows, limit, args...).withoutTheirs(r.forOthers(address, ""))
	g.ctx, g.out = ctx, out
	return g.at(address, password)
}
