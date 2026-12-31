package delivery

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

// The way for an honest change of the judge (docs/adr/0049): whoever pushed says why, and somebody who has
// not written it says yes or no. Who that can be decides whoever calls this.

// Ask is the question whether the changes of a round may stay.
type Ask struct {
	By  string    `json:"by"`              // the agent that asks
	ID  string    `json:"by_id,omitempty"` // its lasting ID
	Of  string    `json:"of,omitempty"`    // who is asked, "" for the person
	Why string    `json:"why"`
	At  time.Time `json:"at"`
	No  string    `json:"no,omitempty"` // who has said no, and why
}

func (a Ask) of() string {
	if a.Of == "" {
		return "the person"
	}
	return a.Of
}

// Yes is one of somebody who has not written the change. It is for what the change does and for its
// branch, and it goes with that to the main branch.
type Yes struct {
	Print  string `json:"print"`
	Branch string `json:"branch"`
	By     string `json:"by"`
}

// notAllowed are the changes that nobody has said yes to, for a branch.
func (r *Rounds) notAllowed(repo, branch string, all []Change) (needs []Change) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.projectLocked(repo)
	for _, one := range all {
		if !slices.ContainsFunc(p.Allowed, func(yes Yes) bool { return yes.Print == one.Print && (yes.Branch == branch || branch == p.Main) }) {
			needs = append(needs, one)
		}
	}
	return needs
}

// usedLocked forgets each yes that has done its work: what it was for is on the main branch now, or its branch is gone.
func (p *project) usedLocked(all []Change, heads map[string]string) {
	p.Allowed = slices.DeleteFunc(p.Allowed, func(yes Yes) bool {
		return heads != nil && heads[yes.Branch] == "" || slices.ContainsFunc(all, func(its Change) bool { return its.Print == yes.Print })
	})
}

// Pushed is an agent that has pushed a branch, with its lasting ID.
type Pushed struct{ Agent, ID string }

// Judged is the newest check of a branch that needs a yes, and who has pushed there. Without a branch it is the
// newest one of that agent. The error is a sentence.
func (r *Rounds) Judged(ctx context.Context, repo, branch, agent string) (one Round, who []Pushed, err error) {
	r.look(ctx, repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	var newest *Round
	for _, it := range slices.Backward(r.kept.Rounds) {
		if it.Repo == repo && it.State != Ended && (it.Branch == branch || branch == "" && it.Agent == agent && len(it.Changes) > 0) {
			newest = it
			break
		}
	}
	switch {
	case newest == nil && branch == "":
		return one, nil, errors.New("No check of what you pushed waits for a yes. If you mean what somebody else has pushed, say its branch.")
	case newest == nil:
		return one, nil, fmt.Errorf("There is no check of %s.", branch)
	case !newest.over():
		return one, nil, fmt.Errorf("The check of %s is not over yet. Agenity tells %s what came out.", newest.Branch, newest.Agent)
	case len(newest.Changes) == 0 || r.projectLocked(repo).Heads[newest.Branch] != newest.Commit:
		return one, nil, fmt.Errorf("Nothing of %s waits for a yes: as it is now, it changes nothing that says whether the work is good, or somebody has said yes to that already.", newest.Branch)
	}
	for _, it := range r.kept.Rounds {
		if by := (Pushed{it.Agent, it.AgentID}); it.Repo == repo && it.Branch == newest.Branch && !slices.Contains(who, by) {
			who = append(who, by)
		}
	}
	return *newest, who, nil
}

// Asks notes who was asked, and tells an agent that it is.
func (r *Rounds) Asks(id string, a Ask) error {
	r.mu.Lock()
	at := slices.IndexFunc(r.kept.Rounds, func(one *Round) bool { return one.ID == id })
	if at < 0 {
		r.mu.Unlock()
		return ErrNoRound
	}
	a.At = time.Now()
	r.kept.Rounds[at].Ask = &a
	err := r.keepLocked()
	job := *r.kept.Rounds[at]
	r.mu.Unlock()
	if err != nil {
		return errors.New("The question could not be written to the disk, so nobody was asked.")
	}
	if a.Of == "" {
		return nil
	}
	m := message{Event: "checks.asked", Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch}
	return r.Agents.Tell(a.Of, fmt.Sprintf("%s asks you for a yes or a no. What %s pushed on %s changes what says whether the work is good:\n%s\nWhy: %s\nYou have not written it, so your word counts. Look at the change (git fetch, then git diff origin/HEAD...origin/%s). Say yes only when the project is checked as well as before, or when what was checked is gone for good. "+
		"Then call agenity.change_checks with branch %q, yes (true or false) and said (one sentence why).\n%s", a.By, job.Agent, job.Branch, Listed(job.Changes), plain(a.Why), job.Branch, job.Branch, m))
}

// askedLocked is the question that waits already and that is about all changes of this round too.
func (r *Rounds) askedLocked(one *Round) *Ask {
	if len(one.Changes) == 0 {
		return nil
	}
	for _, old := range slices.Backward(r.kept.Rounds) {
		if old == one || old.Repo != one.Repo || old.Branch != one.Branch || old.State == Ended {
			continue
		}
		if old.Ask == nil || old.Ask.No != "" || slices.ContainsFunc(one.Changes, func(its Change) bool {
			return !slices.ContainsFunc(old.Changes, func(was Change) bool { return was.Print == its.Print })
		}) {
			return nil
		}
		ask := *old.Ask
		return &ask
	}
	return nil
}

// Open says whether a check still waits for the answer to its question. It does not when more was changed since, and
// somebody was asked about all of that.
func (r *Rounds) Open(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	at := slices.IndexFunc(r.kept.Rounds, func(one *Round) bool { return one.ID == id })
	if at < 0 {
		return false
	}
	one := r.kept.Rounds[at]
	return one.Ask != nil && one.Ask.No == "" && len(r.stillLocked(one)) > 0 && !slices.ContainsFunc(r.kept.Rounds[at+1:], func(later *Round) bool {
		return later.Repo == one.Repo && later.Branch == one.Branch && later.Ask != nil && !later.Ask.At.Equal(one.Ask.At)
	})
}

// stillLocked is what of the changes of a round its branch still has, and nobody has said yes to.
func (r *Rounds) stillLocked(one *Round) (still []Change) {
	newest := one
	for _, it := range r.kept.Rounds {
		if it.Repo == one.Repo && it.Branch == one.Branch && it.State != Ended {
			newest = it
		}
	}
	p := r.projectLocked(one.Repo)
	if p.Heads[one.Branch] == "" {
		return nil
	}
	for _, its := range one.Changes {
		if newest.over() && !slices.ContainsFunc(newest.Changes, func(c Change) bool { return c.Print == its.Print }) {
			continue
		}
		if !slices.ContainsFunc(p.Allowed, func(yes Yes) bool { return yes.Print == its.Print && yes.Branch == one.Branch }) {
			still = append(still, its)
		}
	}
	return still
}

// Says is the answer to what a round has changed, of somebody who has not written it. by is their name for others. After a
// yes the newest commit of that branch is checked again by itself. The error is a sentence.
func (r *Rounds) Says(id, by string, yes bool, words string) error {
	r.mu.Lock()
	at := slices.IndexFunc(r.kept.Rounds, func(one *Round) bool { return one.ID == id })
	if at < 0 {
		r.mu.Unlock()
		return ErrNoRound
	}
	one := r.kept.Rounds[at]
	if len(r.stillLocked(one)) == 0 {
		r.mu.Unlock()
		return errors.New("Nobody needs an answer to that any more: it was changed since, or somebody else has said yes.")
	}
	p := r.projectLocked(one.Repo)
	asked := one.Ask
	if !yes {
		no := Ask{By: one.Agent, ID: one.AgentID}
		if asked != nil {
			no = *asked
		}
		no.No = strings.TrimSpace(by + ": " + plain(words))
		one.Ask = &no
	} else {
		for _, its := range one.Changes {
			p.Allowed = append(p.Allowed, Yes{Print: its.Print, Branch: one.Branch, By: by})
		}
	}
	err := r.keepLocked()
	job, again, stands := *one, false, false
	if yes {
		for _, it := range slices.Backward(r.kept.Rounds) {
			if it.Repo == one.Repo && it.Branch == one.Branch && it.State != Ended {
				again, stands = it.over() && r.onceMoreLocked(it) == nil, r.standsLocked(it) != nil
				break
			}
		}
	}
	r.mu.Unlock()
	if err != nil {
		return errors.New("The answer could not be written to the disk, so it does not count. Say it again.")
	}
	if stands { // whoever decides about the ticket has decided with that too, see circle.go
		person := by == thePerson
		again = (person || by == r.Agents.Lead(job.Agent)) && r.GoesOn(context.Background(), job.Repo, job.of(), by, person, "The change of the checks is allowed.", "") == nil && again
	}

	what, kind := "no", "checks.refused"
	next := "Put it back as it was and push again, or ask once more with agenity.change_checks and say what is different now."
	if yes {
		what, kind, next = "yes", "checks.allowed", "Its next check counts with that."
		if again {
			next = "The same commit is checked again now, by itself: push nothing for it. You hear what came out."
		}
	}
	said := ""
	if words = plain(words); words != "" {
		said = " They say: " + words
	}
	text := fmt.Sprintf("%s says %s to what the push on %s changes about the checks.%s %s\n%s", capital(by), what, job.Branch, said, next, message{Event: kind, Ticket: job.Ticket(), Commit: short(job.Commit), Branch: job.Branch})
	hears := []string{job.Agent}
	if asked != nil && asked.By != job.Agent {
		hears = append(hears, asked.By)
	}
	for _, to := range hears {
		if err := r.Agents.Tell(to, text); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: %s does not hear the answer about its checks: %v\n", to, err)
		}
	}
	note := fmt.Sprintf("**Agenity: the checks change, and %s says %s.** `%s` at %s:\n\n%s", code(by), what, code(job.Branch), job.Commit, listedAsCode(job.Changes))
	if asked != nil {
		note += "\n\nWhy, says " + code(asked.By) + ": `" + code(plain(asked.Why)) + "`"
	}
	if words != "" {
		note += "\n\nThe answer: `" + code(words) + "`"
	}
	r.Log.Event(Event{Kind: kind, Repo: job.Repo, Ticket: job.Ticket(), Agent: job.Agent, Words: fmt.Sprintf("%s says %s to a change of the checks on %s", capital(by), what, job.Branch), Facts: map[string]any{"round": job.ID, "branch": job.Branch, "commit": job.Commit, "changes": len(job.Changes)}})
	if ticket := job.Ticket(); ticket > 0 {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := r.Server.Comment(ctx, job.Repo, ticket, note); err != nil {
			fmt.Fprintf(os.Stderr, "delivery: who allowed a change of the checks does not stand at ticket #%d: %v\n", ticket, err)
		}
	}
	return nil
}

// ─── in words ────────────────────────────────────────────────────

// What the person chooses from when they are asked.
const (
	MayStay    = "Yes, it may stay"
	MayNotStay = "No, put it back"
)

// QuestionOf is the question to the person, and below it what it is about.
func QuestionOf(one Round) string {
	return fmt.Sprintf("May %s change how its work is checked?\n\nWhat it pushed on `%s` is held back until somebody who has not written it says yes to this:\n%s", code(one.Agent), code(one.Branch), listedAsCode(one.Changes))
}

// Verdict reads the answer to that, and what they say about it. Other words are for whoever asked, and allow nothing.
func Verdict(answer string) (is, yes bool, said string) {
	answer = strings.TrimSpace(answer)
	for _, one := range []string{MayStay, MayNotStay} {
		if len(answer) >= len(one) && strings.EqualFold(answer[:len(one)], one) {
			if rest := answer[len(one):]; strings.Trim(rest, " .!") == "" || strings.ContainsAny(rest[:1], ".:,;\n") {
				return true, one == MayStay, strings.TrimLeft(rest, " .:,;!\n")
			}
		}
	}
	word := strings.ToLower(strings.TrimRight(answer, " .!"))
	return word == "yes" || word == "no", word == "yes", ""
}

const mostListed = 12

func list(all []Change, open, close string) string {
	var lines []string
	for i, one := range all {
		if i == mostListed && len(all) > mostListed+1 {
			lines = append(lines, fmt.Sprintf("- and %d more", len(all)-i))
			break
		}
		lines = append(lines, "- "+open+one.String()+close)
	}
	return strings.Join(lines, "\n")
}

// Listed are the changes for an agent, one in a line.
func Listed(all []Change) string { return list(all, "", "") }

// listedAsCode are they for a ticket: a name in there calls nobody, see comment.
func listedAsCode(all []Change) string {
	return strings.ReplaceAll(list(slices.Clone(all), "\x00", "\x00"), "\x00", "`")
}

// plain is what somebody wrote, in one line.
func plain(s string) string { return cutAt(visible(strings.Join(strings.Fields(s), " ")), 1000) }
