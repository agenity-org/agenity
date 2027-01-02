package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/register"
)

// The method: work has a ticket, and at its end it is committed and sent. The briefing says so,
// and a model can forget it. So at the end of each step of an agent Agenity looks for itself, the
// same way for every program and without a model (docs/adr/0026). When something is missing, the
// agent hears it once. What is missing after that stands on the page of the project.
//
// Claude Code, Codex and OpenCode say when a step ends and wait for a word: they are kept in it
// (StepEnds). Of all others only the screen says it, when it is still, and they are told in their
// terminal (looksAtSteps). So is OpenCode when its own word does not come: it says nothing of a
// turn that was stopped or that failed.

// What can be missing.
const (
	LacksTicket = "ticket"
	LacksSent   = "sent"
	LacksSaved  = "saved" // the same where there is no place to send anything to
)

// method is what is known of the work of an agent from the end of one step to that of the next.
type method struct {
	At    time.Time `json:"at,omitzero"`     // what it did until then was looked at
	Told  []string  `json:"told,omitempty"`  // what it was told is missing, and nobody has told it anything since
	Lacks []string  `json:"lacks,omitempty"` // what was missing all the same
	Below bool      `json:"below,omitempty"` // one that it started did work for which there is no ticket

	Proofs []int `json:"proofs,omitempty"` // tickets of which it was told that nobody has seen them work
	Let    []int `json:"let,omitempty"`    // and those about which it has asked nobody, although a step was over that was its answer to what it was told
	Sizes  []int `json:"sizes,omitempty"`  // and those that nobody could size

	Reviews []int `json:"reviews,omitempty"` // sprints that it was asked about
}

// stepEnd is what can be read when an agent has ended its turn.
type stepEnd struct {
	Worked  bool // files or commits changed since the last look
	Commits bool // commits did
	Files   int  // that are in no commit
	Unsent  int  // commits
	Remote  bool // there is a place to send them to
	Copy    bool // the folder is a copy that belongs to another one (git worktree)
	Ticket  bool // one belongs to the work, or there can be none
}

// of is the same for one that leads or a helper: the commits of a helper in a copy of its lead's
// repository are there already, and the lead puts them together and sends them.
func (s stepEnd) of(leads bool) stepEnd {
	if s.Copy && !leads {
		s.Remote, s.Unsent = false, 0
	}
	return s
}

func (s stepEnd) lacks() (all []string) {
	if !s.Worked {
		return nil
	}
	if !s.Ticket {
		all = append(all, LacksTicket)
	}
	switch {
	case s.Files > 0 && !s.Remote:
		all = append(all, LacksSaved)
	case s.Files > 0 || s.Unsent > 0:
		all = append(all, LacksSent)
	}
	return all
}

// after is the state after a step that ended now, and what the agent is told. Its answer to
// that is no step of its own: until somebody else tells it something, it is told nothing more.
func (m method) after(s stepEnd, now time.Time) (method, []string) {
	lacks := s.lacks()
	if m.Told != nil {
		m.Lacks = slices.DeleteFunc(lacks, func(l string) bool { return !slices.Contains(m.Told, l) && !slices.Contains(m.Lacks, l) })
		m.At = now
		return m, nil
	}
	tell := slices.Clone(lacks)
	if s.Files == 0 && slices.Contains(m.Lacks, LacksSent) { // it was told to send and could not
		tell = slices.DeleteFunc(tell, func(l string) bool { return l == LacksSent })
	}
	if len(tell) > 0 {
		return method{At: now, Told: tell, Lacks: m.Lacks}, tell
	}
	return method{At: now, Lacks: lacks}, nil
}

// says is what the agent is told, on one line: it is typed into some. unproven are the tickets that
// LacksProof is about, unsized those of LacksSize, and review is what LacksReview asks.
func (s stepEnd) says(tell []string, unproven, unsized []int, review string) string {
	if len(tell) == 0 {
		return ""
	}
	said := []string{"This is Agenity, not the person. Your step is over, but something is missing."}
	if slices.Contains(tell, LacksTicket) {
		said = append(said, "No ticket belongs to the work that was done: make one with agenity.write_ticket, and move it to where it is: uat when it is done. When one fits already, do that with that one.")
	}
	if slices.Contains(tell, LacksProof) {
		said = append(said, saysUnproven(unproven))
	}
	if slices.Contains(tell, LacksSize) {
		said = append(said, saysUnsized(unsized))
	}
	if slices.Contains(tell, LacksReview) {
		said = append(said, review)
	}
	if slices.Contains(tell, LacksSent) || slices.Contains(tell, LacksSaved) {
		if s.Files > 0 {
			end := ", with the number of its ticket if there is one, and push."
			if !s.Remote {
				end = ", with the number of its ticket if there is one."
			}
			said = append(said, manyOf(s.Files, "file is", "files are")+" in no commit: commit what you changed"+end)
		} else {
			said = append(said, manyOf(s.Unsent, "commit is", "commits are")+" not sent: push.")
		}
	}
	return strings.Join(append(said, "Do that now, unless the person said otherwise, and end your turn. Write the person nothing about it."), " ")
}

func manyOf(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, more)
}

// isQuestion says whether an agent waits for the person after a message.
func isQuestion(body string) bool {
	body = strings.TrimRight(body, " \t\r\n*_`\"')»”")
	return strings.HasPrefix(body, "[question]") || strings.HasPrefix(body, "[stuck]") || strings.HasSuffix(body, "?") || strings.HasSuffix(body, "؟") || strings.HasSuffix(body, "？")
}

// Covers says whether a ticket of a repository belongs to work that began at a time. ours are the
// tickets that somebody has, and whether that is one of the agents who did the work.
type Covers func(ctx context.Context, repo string, since time.Time, ours map[int]bool) (bool, error)

// lookEach is how often the screens are looked at, and longestLook how long the end of a step
// may take: the hooks wait for 20 seconds (saidHook).
const (
	lookEach    = 3 * time.Second
	longestLook = 15 * time.Second
)

// stillFor is how long nothing moves on the screen of a program that has ended its step. While
// it works each of them shows that it does. Only tests change it.
var stillFor = 8 * time.Second

// HoldMethod looks at the end of each step until ctx ends.
func (r *Runtime) HoldMethod(ctx context.Context, covers Covers) {
	r.mu.Lock()
	r.covers = covers
	r.mu.Unlock()
	go func() {
		look := time.NewTicker(lookEach)
		defer look.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-look.C:
				r.followTurns()
				r.looksAtSteps(ctx)
			}
		}
	}()
}

// newStepLocked notes that an agent has read a message: what it does from now on is a new step.
// The caller holds mu.
func (r *Runtime) newStepLocked(d *desired) {
	if d.method != nil && d.method.Told != nil {
		now := *d.method
		now.Told = nil
		d.method = &now
	}
}

// StepEnds says what an agent has to do before its step is over, "" when that is nothing.
func (r *Runtime) StepEnds(ctx context.Context, by Caller) string {
	r.mu.Lock()
	d := r.desired[by.ID]
	r.mu.Unlock()
	if d == nil {
		return ""
	}
	r.mu.Lock()
	first := d.first
	if d.first = ""; first != "" { // before all else: the person waits for its words
		r.turnGoesOnLocked(d)
	}
	r.mu.Unlock()
	if first != "" {
		return first
	}
	waits := r.somebodyWorksBeside(d)
	r.mu.Lock()
	d.unlooked = waits
	r.mu.Unlock()
	if waits { // looksAtSteps does it, when the other one is still
		return ""
	}
	missing := r.endOf(ctx, d, func() bool { return true })
	if missing != "" {
		r.mu.Lock()
		r.turnGoesOnLocked(d)
		r.mu.Unlock()
	}
	return missing
}

// turnGoesOnLocked: it goes on with what it is told, in the same turn. The caller holds mu.
func (r *Runtime) turnGoesOnLocked(d *desired) {
	d.promise.Over = time.Time{}
	r.turnLocked(d, true)
}

// looksAtSteps looks for the programs that do not say when a step ends, and after each step that had to wait
// for another one in the same folder.
func (r *Runtime) looksAtSteps(ctx context.Context) {
	type one struct {
		d        *desired
		sess     *session.Session
		printed  int64
		over     time.Time
		unlooked bool
	}
	var still []one
	r.mu.Lock()
	for _, d := range r.desired {
		id := r.byName[d.spec.Name]
		sess, act := r.sessions[id], r.activity[id]
		if sess == nil || act == nil || act.over != nil && !d.unlooked || d.looked { // who is spoken with says itself when a step is over
			continue
		}
		if printed, _, _, idle := act.snapshot(); printed != d.seen && idle >= stillFor.Seconds() {
			still = append(still, one{d, sess, printed, d.over, d.unlooked && d.work.Turn.IsZero()})
		}
	}
	r.mu.Unlock()
	for _, o := range still {
		// Nobody has told it anything yet, or its program has said since that the step is over, or a
		// person has pressed another key since: they have stopped it, or are about to write.
		enter, wrote := o.sess.LastEnter(), o.sess.LastOperatorWrite()
		waited := o.unlooked && !enter.After(o.over) && !wrote.After(o.over)
		if !waited && (enter.IsZero() || o.over.After(enter) || wrote.After(enter) || r.saysWhenItEnds(o.d)) || r.somebodyWorksBeside(o.d) {
			continue
		}
		r.mu.Lock()
		o.d.looked = true
		r.mu.Unlock()
		go func() {
			same := true
			stays := func() bool { // else the step is not over
				r.mu.Lock()
				defer r.mu.Unlock()
				same = false
				if act := r.activity[r.byName[o.d.spec.Name]]; act != nil {
					printed, _, _, _ := act.snapshot()
					same = printed == o.printed
				}
				return same
			}
			missing := r.endOf(ctx, o.d, stays)
			r.mu.Lock()
			o.d.looked, o.d.seen, o.d.unlooked = false, o.printed, o.d.unlooked && !same
			r.mu.Unlock()
			if missing != "" {
				r.sayTo(o.d, missing)
			}
		}()
	}
}

// saysWhenItEnds is whether the program of an agent calls Agenity at the end of each step also
// when the turn was stopped or has failed, or is none that a word can be said to.
func (r *Runtime) saysWhenItEnds(d *desired) bool {
	r.mu.Lock()
	id := d.spec.AgentSlug
	r.mu.Unlock()
	p, _ := register.Current().Program(id)
	return len(p.Speaks) == 0 || register.Adapter(id) == register.Codex || register.IsClaude(id) && r.claudeCallsTools()
}

// watchedLocked is whether the end of a step of d is looked at. The caller holds mu.
func (r *Runtime) watchedLocked(d *desired) bool {
	is, _ := r.standingLocked(d.spec.Name)
	switch {
	case d.spec.itself, d.spec.trial != "", is.Team == "", is.Role == RoleShepherd:
	case d.stopped, r.pausedLocked(d), d.state != stateRuns, d.halt != nil, d.rests != nil, r.spentLocked(d) != nil, r.usedUpLocked(d) != nil:
	case d.shift != nil, d.led != "", d.took != nil && r.desired[d.took.From] != nil:
	case d.plan != nil && d.plan.State == PlanWaits: // the next step will do
	default:
		return true
	}
	return false
}

// beside are the other agents that run in the folder of d. Nobody can say whose the files there
// are, so the first of them answers for all.
func (r *Runtime) beside(d *desired) (others []*desired) {
	r.mu.Lock()
	at, all := copyOf(r.info[r.byName[d.spec.Name]]), map[*desired]*SessionInfo{}
	for _, other := range r.desired {
		if info := r.info[r.byName[other.spec.Name]]; other != d && info != nil && !info.Exited {
			all[other] = copyOf(info)
		}
	}
	r.mu.Unlock()
	if at == nil {
		return nil
	}
	place := r.workplace(at)
	for other, info := range all {
		if place != "" && info.Where == at.Where && r.workplace(info) == place {
			others = append(others, other)
		}
	}
	return others
}

// somebodyWorksBeside is whether d has to wait, because another one still works in its folder.
func (r *Runtime) somebodyWorksBeside(d *desired) bool {
	others := r.beside(d)
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.ContainsFunc(others, func(o *desired) bool {
		act := r.activity[r.byName[o.spec.Name]]
		if act == nil {
			return false
		}
		_, lately, _, idle := act.snapshot()
		return lately > 0 && idle < stillFor.Seconds()
	})
}

// endOf looks at the step of d that has just ended, notes what it saw, and says what d has to be
// told. It notes nothing when stays is false at the end.
func (r *Runtime) endOf(ctx context.Context, d *desired, stays func() bool) string {
	ctx, cancel := context.WithTimeout(ctx, longestLook)
	defer cancel()
	others := r.beside(d)
	r.mu.Lock()
	name := d.spec.Name
	sess, info, m := r.sessions[r.byName[name]], copyOf(r.info[r.byName[name]]), method{}
	is, _ := r.standingLocked(name)
	covers, asked, above := r.covers, d.asked, d.above()
	if d.method != nil {
		m = *d.method
	}
	r.mu.Unlock()
	if covers == nil || info == nil || slices.ContainsFunc(others, func(o *desired) bool { return slices.Contains(above, o.id) }) {
		return ""
	}
	if sess != nil { // a person can also write into its terminal
		typed := sess.LastOperatorWrite()
		if typed.After(m.At) {
			m.Told = nil
		}
		if typed.After(asked) {
			r.mu.Lock()
			d.asked = time.Time{}
			r.mu.Unlock()
		}
	}
	r.mu.Lock()
	watched, asks := r.watchedLocked(d), !d.asked.IsZero()
	r.mu.Unlock()
	if !watched {
		return ""
	}

	since, now, leads := m.At, time.Now(), makesTickets(is)
	if since.IsZero() {
		since = info.CreatedAt
	}
	s, err := r.workSince(ctx, info, since)
	if err != nil {
		return ""
	}
	s = s.of(leads)
	if asks {
		return r.sendsWhileItAsks(d, m, s, stays)
	}
	r.mu.Lock()
	toProve, toSize, toReview := r.unproven, r.unsized, r.toReview
	r.mu.Unlock()
	var review string
	ended := func(repo string) (all []int) {
		if toReview != nil {
			all, review = toReview(repo)
		}
		return all
	}
	unproven, new := r.waitForLead(d, is, toProve, m.Proofs)
	unsized, unclear := r.waitForLead(d, is, toSize, m.Sizes)
	sprints, unlearned := r.waitForLead(d, is, ended, m.Reviews)
	if m.Told != nil {
		new, unclear, unlearned = nil, nil, nil
	}
	still := func(told, now []int) []int {
		return slices.DeleteFunc(slices.Clone(told), func(n int) bool { return !slices.Contains(now, n) })
	}
	proofs, sizes, reviews := still(m.Proofs, unproven), still(m.Sizes, unsized), still(m.Reviews, sprints) // what is over is news when it comes again
	let := still(m.Let, unproven)
	if m.Told != nil { // nobody says it to this one any more, so Agenity asks in its place (docs/adr/0057)
		let = unproven
	}
	switch {
	case m.Told != nil: // what it did not do is still missing
		s.Worked = true
	case !s.Worked && m.Below && leads: // its own files are as they were
		s.Worked, s.Files, s.Unsent = true, 0, 0
	case !s.Worked && len(new)+len(unclear)+len(unlearned) == 0 && len(proofs) == len(m.Proofs) && len(let) == len(m.Let) && len(sizes) == len(m.Sizes) && len(reviews) == len(m.Reviews):
		return ""
	}
	s.Ticket = r.hasTicket(ctx, d, is, since)

	if !stays() {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.desired[d.id] != d {
		return ""
	}
	c := changed{agents: []*desired{d}}
	if !s.Ticket && !leads { // it makes no tickets
		s.Ticket = true
		if up := r.whoMakesTicketsLocked(d); up != nil {
			below := method{}
			if up.method != nil {
				below = *up.method
			}
			below.Below = true
			up.method = &below
			c.agents = append(c.agents, up)
		}
	}
	next, tell := m.after(s, now)
	if !s.Worked { // it did no work of its own, so nothing else is different
		next = m
	}
	next.Let = let
	if next.Proofs = proofs; len(new) > 0 {
		tell = append(tell, LacksProof)
		next.Told, next.Proofs = tell, append(next.Proofs, new...)
	}
	if next.Sizes = sizes; len(unclear) > 0 {
		tell = append(tell, LacksSize)
		next.Told, next.Sizes = tell, append(next.Sizes, unclear...)
	}
	if next.Reviews = reviews; len(unlearned) > 0 {
		tell = append(tell, LacksReview)
		next.Told, next.Reviews = tell, append(next.Reviews, unlearned...)
	}
	d.method = &next
	for _, o := range others { // what lies there is not their work any more
		theirs := method{}
		if o.method != nil {
			theirs = *o.method
		}
		theirs.At = now
		o.method = &theirs
		c.agents = append(c.agents, o)
	}
	if err := r.changeLocked(c); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-method] %s: %v\n", name, err)
	}
	if len(tell) > 0 {
		fmt.Fprintf(os.Stderr, "[agenity-method] %s is told what is missing: %s\n", name, strings.Join(tell, ", "))
	}
	return s.says(tell, new, unclear, review)
}

// sendsWhileItAsks is what d is told while its question to the person has no answer: only that what
// it has committed is to be sent. The person is asked whether that works, so it has to be where they
// and the Library find it. All else waits for the step after the answer, so nothing of this one
// counts as seen.
func (r *Runtime) sendsWhileItAsks(d *desired, m method, s stepEnd, stays func() bool) string {
	if s.Unsent == 0 || slices.Contains(m.Lacks, LacksSent) || !stays() {
		return ""
	}
	next, said := m, ""
	switch {
	case m.Told == nil:
		next.Told = []string{LacksSent}
		said = stepEnd{Unsent: s.Unsent, Remote: true}.says(next.Told, nil, nil, "")
	case slices.Contains(m.Told, LacksSent): // it could not
		next.Lacks = append(slices.Clone(m.Lacks), LacksSent)
	default:
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.desired[d.id] != d {
		return ""
	}
	d.method = &next
	if err := r.saveLocked(d); err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-method] %s: %v\n", d.spec.Name, err)
	}
	return said
}

// makesTickets is whether an agent may make tickets, as the tool for them sees it (mayWrite).
func makesTickets(is Standing) bool {
	return is.Leads() || is.Answers("scrum-master", "product-owner")
}

// whoMakesTicketsLocked is the next one above d that may make a ticket. The caller holds mu.
func (r *Runtime) whoMakesTicketsLocked(d *desired) *desired {
	for _, id := range d.above() {
		if up := r.desired[id]; up != nil {
			if is, _ := r.standingLocked(up.spec.Name); makesTickets(is) {
				return up
			}
		}
	}
	return nil
}

// hasTicket is whether a ticket belongs to the work of d since a time. It is true also where
// there can be none, and where nobody can say it now.
func (r *Runtime) hasTicket(ctx context.Context, d *desired, is Standing, since time.Time) bool {
	repo := r.TicketRepo(is)
	if repo == "" {
		return true
	}
	top := func(d *desired) string { return append([]string{d.id}, d.above()...)[len(d.above())] }
	r.mu.Lock()
	covers, ours := r.covers, map[int]bool{}
	for _, other := range r.desired {
		for _, t := range other.tickets {
			if t.Repo == repo {
				ours[t.Number] = top(other) == top(d)
			}
		}
	}
	r.mu.Unlock()
	covered, err := covers(ctx, repo, since, ours)
	return covered || err != nil
}

// Undone is what is still missing of the work of some agents after they were told. A person or
// another agent may have done it since, so it looks again.
func (r *Runtime) Undone(ctx context.Context, names []string) []string {
	ctx, cancel := context.WithTimeout(ctx, longestLook)
	defer cancel()
	missing := map[string]bool{}
	for _, name := range names {
		r.mu.Lock()
		d, info := r.wantedLocked(name), copyOf(r.info[r.byName[name]])
		is, _ := r.standingLocked(name)
		if d == nil || d.method == nil || len(d.method.Lacks) == 0 || r.covers == nil {
			r.mu.Unlock()
			continue
		}
		m := *d.method
		r.mu.Unlock()
		lacks := m.Lacks
		if info != nil {
			if s, err := r.workSince(ctx, info, m.At); err == nil {
				s = s.of(makesTickets(is))
				s.Worked = true
				s.Ticket = !slices.Contains(lacks, LacksTicket) || r.hasTicket(ctx, d, is, m.At)
				lacks = slices.DeleteFunc(s.lacks(), func(l string) bool { return !slices.Contains(m.Lacks, l) })
			}
		}
		for _, l := range lacks {
			missing[l] = true
		}
	}
	return slices.DeleteFunc([]string{LacksTicket, LacksSent, LacksSaved}, func(l string) bool { return !missing[l] })
}

// ownMove are the moves of a branch that are work, as git notes them: what was only fetched is
// not. The number before it is the time.
var ownMove = regexp.MustCompile(`> (\d+) [-+]\d{4}\t(?:commit|cherry-pick|revert|am|merge)\b(.*)`)

var errNoRepository = errors.New("the folder of the agent has no repository")

// workSince reads what was done in the folder of an agent since a time. It has whole seconds
// there, and the one in which the last look was made is over.
func (r *Runtime) workSince(ctx context.Context, info *SessionInfo, since time.Time) (stepEnd, error) {
	from := since.Truncate(time.Second)
	if from.Before(since) {
		from = from.Add(time.Second)
	}
	answer, err := r.look(ctx, info, "work", from.UTC().Format("200601021504.05"))
	if err != nil {
		return stepEnd{}, err
	}
	c, _, err := readChanges(answer)
	if err != nil {
		return stepEnd{}, err
	}
	if !c.Repository {
		return stepEnd{}, errNoRepository
	}
	s := stepEnd{Remote: c.Remote}
	if !c.NotNoted && !c.NotCounted { // else they may be sent
		s.Unsent = c.Unsent
	}
	for line := range strings.Lines(string(answer["facts"].bytes)) {
		word, value, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch n, _ := strconv.Atoi(value); word {
		case "left":
			s.Files = max(n, 0)
		case "touched":
			s.Worked = n > 0
		case "copy":
			s.Copy = true
		}
	}
	for _, move := range ownMove.FindAllStringSubmatch(string(answer["moves"].bytes), -1) {
		at, _ := strconv.ParseInt(move[1], 10, 64)
		theirs := strings.Contains(move[0], "\tmerge origin/") || strings.Contains(move[0], "\tmerge FETCH_HEAD")
		s.Commits = s.Commits || at >= from.Unix() && !theirs
	}
	s.Worked = s.Worked || s.Commits
	return s, nil
}
