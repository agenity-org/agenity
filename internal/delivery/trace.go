package delivery

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/limits"
)

// Of a repair somebody wants to know whether it repairs what Agenity's own agents have built a few days before (docs/adr/0081).
// Nobody is asked that: when it has come to the main branch, git says who wrote the lines that it changes, and the log says
// for which ticket that was. Nothing of the lines or the files goes into the log, only the number of that ticket.
//
// Pattern: SZZ, without its guesses at commits that name no ticket.

// Work is what the log knows of the tickets of a project. *board.Scribe is one.
type Work interface {
	Worked(ctx context.Context, repo string) (board.Worked, error)
	// Traced notes that the repair of a ticket is in, and the ticket whose work it changes, 0 for none. The same once more is no news.
	Traced(ctx context.Context, repo string, ticket, causedBy int, commit string) error
	// Repeats is what was done again there, see shut.go.
	Repeats(ctx context.Context, repo string, now time.Time) (board.Repeats, error)
	// SetsAside puts a ticket aside at which nobody decides how it goes on, see circle.go.
	SetsAside(ctx context.Context, repo string, ticket int) error
}

const (
	mostTraced = 50               // commits at once; a main branch that has moved further is looked at from there on
	mostFiles  = 100              // of one repair. What changes more is no repair of some lines
	namesLater = 15 * time.Minute // so long the log can need to know of a pull request
)

var (
	hunk   = regexp.MustCompile(`(?m)^@@ -(\d+)(?:,(\d+))? \+\d+(?:,\d+)? @@`)
	blamed = regexp.MustCompile(`^([0-9a-f]{40,64}) \d+ (\d+)`)
	// nobodyWrites are files that a program writes, that come from others, or that name what comes from them. Each change of a
	// project writes into its list of changes.
	nobodyWrites = regexp.MustCompile(`(?i)(^|/)(node_modules|vendor|third_party|dist|build)/|\.(lock|sum|snap|svg|map|min\.js|min\.css)$|` +
		`(^|/)(package(-lock)?\.json|npm-shrinkwrap\.json|pnpm-lock\.yaml|go\.mod|cargo\.toml|pyproject\.toml|requirements[^/]*\.txt|pom\.xml|(changelog|changes|history|news)[^/]*)$`)
	prose = regexp.MustCompile(`(?i)\.(md|mdx|txt|rst|adoc)$`)
)

// aCommit is one of the main branch or of what was merged into it.
type aCommit struct {
	parents []string
	said    string
	at      time.Time
	tickets []int // it is most about the first one
	later   bool  // it names a number that the log does not know yet
}

// traces looks at what has come to the main branches since the last time. What was there when somebody looked first stays as it was
// counted.
func (r *Rounds) traces(ctx context.Context) {
	if r.Work == nil {
		return
	}
	for _, repo := range r.Agents.Repos() {
		if ctx.Err() != nil {
			return
		}
		key := "trace " + repo
		r.mu.Lock()
		p := r.projectLocked(repo)
		main, from, head, waits := p.Main, p.Traced, p.Heads[p.Main], time.Now().Before(r.waits[key])
		r.mu.Unlock()
		if head == "" || head == from || waits {
			continue
		}
		to, err := head, error(nil)
		if from != "" {
			to, err = r.trace(ctx, repo, main, from, head)
		}
		if err != nil && !errors.Is(err, errAskLater) && ctx.Err() == nil {
			fmt.Fprintf(os.Stderr, "delivery: nobody can say yet what the repairs in %s change: %v\n", repo, err)
		}
		r.mu.Lock()
		if err != nil {
			r.waits[key] = time.Now().Add(3 * r.Look)
		}
		if p := r.projectLocked(repo); p.Traced != to {
			p.Traced = to
			_ = r.keepLocked()
		}
		r.mu.Unlock()
	}
}

// trace notes for each repair between two commits of the main branch whose work it changes, and returns how far it has come.
func (r *Rounds) trace(ctx context.Context, repo, main, from, head string) (to string, err error) {
	ctx, end := context.WithTimeout(ctx, gitTakes)
	defer end()
	mirror := r.mirrorOf(repo)
	if !r.is(ctx, mirror, head) {
		if err := r.fetch(ctx, mirror, &Round{Repo: repo, Branch: main, Commit: head}, main); err != nil {
			return from, err
		}
	}
	if !r.is(ctx, mirror, head) || !r.is(ctx, mirror, from) { // somebody has written the branch anew
		return head, nil
	}
	news, err := r.git(ctx, mirror, "rev-list", "--first-parent", "-n", strconv.Itoa(mostTraced), from+".."+head)
	if err != nil {
		return from, err
	}
	known, err := r.Work.Worked(ctx, repo)
	if err != nil {
		return from, err
	}
	made, err := r.madeFor(ctx, mirror, repo, head, time.Now().AddDate(0, 0, -2*r.Limits.Of(repo, limits.AgainDays)), known)
	if err != nil {
		return from, err
	}
	to = from
	for _, commit := range slices.Backward(strings.Fields(news)) {
		if is := made[commit]; is != nil && len(is.parents) > 0 {
			if is.later && len(is.tickets) == 0 && time.Since(is.at) < namesLater {
				return to, errAskLater
			}
			for _, ticket := range is.tickets {
				if !known.Tickets[ticket] {
					continue
				}
				cause, err := r.causeOf(ctx, mirror, commit, ticket, made, r.Limits.Long(repo, limits.AgainDays))
				if err == nil {
					err = r.Work.Traced(ctx, repo, ticket, cause, commit)
				}
				if err != nil {
					return to, err
				}
			}
		}
		to = commit
	}
	return head, nil
}

// madeFor are the commits behind one of the main branch that are not older than that, each with the tickets for which it was made: those
// that it names, or those of what it was merged with.
func (r *Rounds) madeFor(ctx context.Context, mirror, repo, head string, since time.Time, known board.Worked) (map[string]*aCommit, error) {
	log, err := r.git(ctx, mirror, "log", "-n", "5000", "--since="+since.Format(time.RFC3339), "--format=%H%x00%P%x00%ct%x00%B%x00", head)
	if err != nil {
		return nil, err
	}
	made := map[string]*aCommit{}
	for f := range slices.Chunk(strings.Split(log, "\x00"), 4) {
		if len(f) == 4 {
			at, _ := strconv.ParseInt(f[2], 10, 64)
			made[strings.TrimSpace(f[0])] = &aCommit{parents: strings.Fields(f[1]), said: f[3], at: time.Unix(at, 0)}
		}
	}
	checked := map[string][]int{} // what a round knows of it: the ticket of its agent, or the one in the name of the branch
	r.mu.Lock()
	for _, one := range r.kept.Rounds {
		if one.Repo == repo {
			checked[one.Commit] = one.Tickets
		}
	}
	r.mu.Unlock()
	var chain []string
	seen := map[string]bool{}
	for at := head; made[at] != nil && !seen[at]; {
		chain = append(chain, at)
		if seen[at] = true; len(made[at].parents) == 0 {
			break
		}
		at = made[at].parents[0]
	}
	for _, top := range slices.Backward(chain) {
		group := []string{top}
		for i := 0; i < len(group); i++ {
			parents := made[group[i]].parents
			if i == 0 {
				parents = parents[min(1, len(parents)):]
			}
			for _, one := range parents {
				if made[one] != nil && !seen[one] {
					seen[one] = true
					group = append(group, one)
				}
			}
		}
		var all []int
		for _, one := range group {
			c := made[one]
			c.tickets, c.later = known.Named(c.said)
			all = append(append(all, c.tickets...), checked[one]...)
		}
		all = slices.DeleteFunc(all, func(n int) bool { _, is := known.Tickets[n]; return !is })
		for _, one := range group {
			if c := made[one]; one == top || len(c.tickets) == 0 {
				c.tickets = once(append(slices.Clone(c.tickets), all...))
			}
		}
	}
	return made, nil
}

func once(all []int) (each []int) {
	for _, n := range all {
		if !slices.Contains(each, n) {
			each = append(each, n)
		}
	}
	return each
}

// causeOf is the ticket that had written most of the lines which a repair changes, in the days before it, 0 for none. Lines
// between two that the same ticket has written are in its work too. What is older than old has no cause.
func (r *Rounds) causeOf(ctx context.Context, mirror, commit string, ticket int, made map[string]*aCommit, old time.Duration) (int, error) {
	parent := made[commit].parents[0]
	names, err := r.git(ctx, mirror, "diff", "-M", "-w", "--diff-filter=MD", "--name-only", "-z", parent, commit, "--")
	if err != nil {
		return 0, err
	}
	since := made[commit].at.Add(-old)
	lines, files := map[int]int{}, 0
	for name := range strings.SplitSeq(strings.TrimSuffix(names, "\x00"), "\x00") {
		if name == "" || nobodyWrites.MatchString(name) {
			continue
		}
		if files++; files > mostFiles {
			return 0, nil
		}
		changed, err := r.git(ctx, mirror, "diff", "-w", "-U0", "--no-color", "--no-ext-diff", parent, commit, "--", ":(literal)"+name)
		if err != nil {
			return 0, err
		}
		ask := []string{"blame", "--porcelain", "-w", "--since=" + since.Format(time.RFC3339)}
		type part struct{ first, many int }
		var parts []part
		for _, h := range hunk.FindAllStringSubmatch(changed, -1) {
			is := part{many: 1}
			is.first, _ = strconv.Atoi(h[1])
			if h[2] != "" {
				is.many, _ = strconv.Atoi(h[2])
			}
			if is.many == 0 && (is.first == 0 || prose.MatchString(name)) { // in a text something new beside something new is no repair
				continue
			}
			parts = append(parts, is)
			ask = append(ask, "-L", strconv.Itoa(is.first)+",+"+strconv.Itoa(max(is.many, 2)))
		}
		if len(parts) == 0 {
			continue
		}
		if len(parts) > 200 {
			ask = ask[:4] // the whole file
		}
		said, err := r.git(ctx, mirror, append(ask, parent, "--", name)...)
		if err != nil {
			return 0, err
		}
		by := map[int]int{} // the ticket of a line
		for line := range strings.Lines(said) {
			if is := blamed.FindStringSubmatch(line); is != nil {
				if c := made[is[1]]; c != nil && len(c.tickets) > 0 && !c.at.Before(since) {
					n, _ := strconv.Atoi(is[2])
					by[n] = c.tickets[0]
				} else if n, _ := strconv.Atoi(is[2]); n > 0 {
					by[n] = 0
				}
			}
		}
		for _, is := range parts {
			if is.many == 0 {
				after, there := by[is.first+1]
				if before := by[is.first]; !there || after == before {
					lines[before]++
				}
				continue
			}
			for n := range is.many {
				lines[by[is.first+n]]++
			}
		}
	}
	delete(lines, 0)
	delete(lines, ticket)
	cause := 0
	for _, n := range slices.Sorted(maps.Keys(lines)) {
		if lines[n] > lines[cause] {
			cause = n
		}
	}
	return cause, nil
}
