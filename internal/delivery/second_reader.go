package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// What a mistake would make expensive is read a second time, by somebody who has not written it (docs/adr/0085). The project says which changes
// that are. Such a reading begins when the checks of a push are green, and it holds for one commit: nobody merges that one before it has
// passed. How far it is stands with the project, and each step of it is one look at that state, as with the test of a ticket.

const (
	stepRead = "second reader"

	mostShown = 40_000  // characters of a change, in one answer
	mostRead  = 4 << 20 // bytes of it that anybody looks at
)

// How a reading stands, see Reading.State.
const (
	ReadWaits    = "waits"    // for somebody who reads
	ReadsNow     = "reads"    //
	ReadPassed   = "passed"   //
	ReadReturned = "returned" // given back
)

// Kinds of events.
const (
	reviewPassed   = "review.passed"
	reviewReturned = "review.returned"
)

// Reader is who reads: an agent, or a person.
type Reader struct {
	Name, ID string
	Person   bool
}

// Point is one thing that is wrong.
type Point struct {
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	What string `json:"what"`
}

func (p Point) String() string {
	switch {
	case p.File == "":
		return p.What
	case p.Line == 0:
		return p.File + ": " + p.What
	}
	return fmt.Sprintf("%s:%d: %s", p.File, p.Line, p.What)
}

// Readers are those that can read a change a second time, and what the rules of a project say about it.
type Readers interface {
	// Costly says why the change on a branch is read a second time, "" where nothing in the two lists of the project names it. files is asked
	// for only where a list names some.
	Costly(repo, agent string, tickets []int, files func() []string) string
	// HasWritten says whether an agent has worked at one of these tickets, or is one of those that have pushed.
	HasWritten(name, repo string, tickets []int, pushed []Pushed) bool
	// Lead is who hears that nobody is there, for work of this agent: whoever leads it, or its project.
	Lead(agent string) string
	// WhoReads is an agent that does this by the rules and has nothing to do now, "" for none. agent is the one that has pushed, and first the
	// one that is asked before the others. busy: there are others, which work at something. person: by the rules a person does it.
	WhoReads(repo, agent, first string, not func(name string) bool) (name string, busy, person bool)
	// MayRead says of an agent that nobody has asked whether it can come and read, as its lead wanted it. started: after since, so it is there
	// for nothing else.
	MayRead(name, repo, agent string, ticket int, since time.Time) (may, started bool)
	// Reads lets one read in a conversation of its own, or tells it how in the one that it has. It is false when it cannot.
	Reads(name, repo string, ticket int, how string) bool
	// HowReads says whether it is still at that, or comes to it, and whether its turn is over.
	HowReads(name, repo string, ticket int) (works, over bool)
	// EndsRead lets it go on with its own work. One that was started for this ends.
	EndsRead(name, repo string, ticket int, started bool)
	// Starts starts one for this and lets it read, where the person is not asked (docs/adr/0098). err is why nobody can be started.
	Starts(repo, agent string, ticket int, how string) (name string, err error)
	// AsksPerson lays it before the person, and TakesBack says why nobody has to answer any more. NobodyReads tells them that it waits, and why.
	AsksPerson(repo string, is Reading)
	TakesBack(repo, branch, why string)
	NobodyReads(repo string, is Reading, why string)
}

// Reading is how far the second look at a ticket is, for its page.
type Reading struct {
	Ticket int       `json:"ticket,omitempty"`
	Branch string    `json:"branch"`
	Commit string    `json:"commit"`
	Agent  string    `json:"agent"` // that pushed it
	Why    string    `json:"why"`   // it is read, after "because"
	State  string    `json:"state"`
	By     string    `json:"by,omitempty"`     // reads it now
	Person bool      `json:"person,omitempty"` // it lies before the person
	Who    string    `json:"who,omitempty"`    // has said it
	Points []Point   `json:"points,omitempty"` // that are wrong
	At     time.Time `json:"at,omitzero"`      // somebody has said it
}

// Need is the word of a person on whether a ticket is read a second time.
type Need struct {
	Yes bool      `json:"yes"`
	By  string    `json:"by"`
	At  time.Time `json:"at"`
}

// reading is what is known of a branch whose change is read.
type reading struct {
	Tickets []int     `json:"tickets,omitempty"`
	Agent   string    `json:"agent"` // that pushed last
	AgentID string    `json:"agent_id,omitempty"`
	Why     string    `json:"why"`
	Commit  string    `json:"commit"` // is to be read
	Since   time.Time `json:"since"`

	By      string    `json:"by,omitempty"` // reads it
	Started time.Time `json:"started,omitzero"`
	Helper  bool      `json:"helper,omitempty"` // By was started for this after the lead was asked to, at Started
	Begun   time.Time `json:"begun,omitzero"`   // By was asked
	Told    string    `json:"told,omitempty"`   // the commit of which By has heard
	Seen    string    `json:"seen,omitempty"`   // the commit that By was given
	Idle    time.Time `json:"idle,omitzero"`    // since when the turn of By is over
	Warned  bool      `json:"warned,omitempty"`
	Asked   []string  `json:"asked,omitempty"`  // and have said nothing, or could not
	Person  bool      `json:"person,omitempty"` // it lies before the person
	Vain    time.Time `json:"vain,omitzero"`    // nobody was there, and Agenity could start nobody then

	Read   string    `json:"read,omitempty"` // the commit of the last answer
	Passed bool      `json:"passed,omitempty"`
	Who    string    `json:"who,omitempty"`
	Points []Point   `json:"points,omitempty"`
	At     time.Time `json:"at,omitzero"`
}

// leaves is one that was started to read, and has answered.
type leaves struct {
	Name   string    `json:"name"`
	Ticket int       `json:"ticket,omitempty"`
	At     time.Time `json:"at"`
}

func (is reading) open() bool { return is.Read != is.Commit }

func (is reading) givenBack() bool { return is.Read != "" && !is.Passed }

func (is reading) ticket() int { return Round{Tickets: is.Tickets}.Ticket() }

// called is what somebody reads, in a sentence.
func (is reading) called(branch string) string {
	if n := is.ticket(); n > 0 {
		return fmt.Sprintf("ticket #%d", n)
	}
	return branch
}

func (is reading) shown(branch string) Reading {
	one := Reading{Ticket: is.ticket(), Branch: branch, Commit: is.Commit, Agent: is.Agent, Why: is.Why, State: ReadWaits, By: is.By, Person: is.Person, Who: is.Who, Points: is.Points, At: is.At}
	switch {
	case !is.open() && is.Passed:
		one.State = ReadPassed
	case !is.open():
		one.State = ReadReturned
	case is.By != "":
		one.State = ReadsNow
	}
	return one
}

// ─── which changes ───────────────────────────────────────────────

// emptyTree is git's name of no files at all.
const emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// leftAt is where a commit has left the main branch.
func (r *Rounds) leftAt(ctx context.Context, mirror, main, commit string) (string, error) {
	base, err := r.git(ctx, mirror, "merge-base", "refs/heads/"+main, commit)
	if no := (*exec.ExitError)(nil); errors.As(err, &no) && no.ExitCode() == 1 { // they have nothing in common
		return emptyTree, nil
	}
	return strings.TrimSpace(base), err
}

// whyRead says why a commit is read a second time, "" when it is not. The word of a person goes before both lists.
func (r *Rounds) whyRead(ctx context.Context, job Round) (string, error) {
	r.mu.Lock()
	p := r.projectLocked(job.Repo)
	main, why := p.Main, ""
	said := slices.IndexFunc(job.Tickets, func(n int) bool { return p.Needs[n] != nil })
	if said >= 0 {
		if is := p.Needs[job.Tickets[said]]; is.Yes {
			why = is.By + " wants it"
		}
	}
	r.mu.Unlock()
	if job.Branch == main || said >= 0 && why == "" {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	var names []string
	var fault error
	asked := false
	files := func() []string {
		if !asked {
			asked = true
			mirror := r.mirrorOf(job.Repo)
			if _, err := r.git(ctx, mirror, "cat-file", "-e", job.Commit+"^{commit}"); err != nil { // no round has brought it
				if fault = r.fetch(ctx, mirror, &job, main); fault != nil {
					return nil
				}
			}
			base := ""
			if base, fault = r.leftAt(ctx, mirror, main, job.Commit); fault == nil {
				names, fault = r.unlike(ctx, mirror, base, job.Commit)
			}
		}
		return names
	}
	if why == "" {
		why = r.Readers.Costly(job.Repo, job.Agent, job.Tickets, files)
	}
	if why != "" && len(files()) == 0 { // the main branch has all of it
		why = ""
	}
	return why, fault
}

// opensRead begins the reading of a commit whose checks are green. It is nil when nobody has to read it, and else how it stands: what was said
// about the commit before holds also for this one when nothing has come to it but what the main branch has brought.
func (r *Rounds) opensRead(ctx context.Context, job Round) (*reading, error) {
	if r.Readers == nil || job.ForStep || job.ForTest > 0 {
		return nil, nil
	}
	r.reading.Lock()
	defer r.reading.Unlock()
	why, err := r.whyRead(ctx, job)
	if err != nil {
		return nil, err
	}
	r.mu.Lock()
	p := r.projectLocked(job.Repo)
	main := p.Main
	is := reading{}
	if kept := p.Reads[job.Branch]; kept != nil {
		is = *kept
	}
	r.mu.Unlock()
	if why == "" {
		if is.Commit != "" {
			r.dropsRead(job.Repo, job.Branch, "Nobody has to read it a second time any more.")
		}
		return nil, nil
	}
	if is.Why = why; is.Commit != job.Commit {
		if is.Read != "" && r.addsNothing(ctx, job.Repo, main, is.Read, job.Commit, is.Passed) {
			is.Read = job.Commit
		}
		if is.Seen != "" && r.addsNothing(ctx, job.Repo, main, is.Seen, job.Commit, true) {
			is.Seen, is.Told = job.Commit, job.Commit
		}
		is.Commit, is.Since = job.Commit, time.Now()
		is.Asked, is.Person, is.Started, is.Vain = nil, false, time.Time{}, time.Time{}
		is.Agent, is.AgentID = job.Agent, job.AgentID
		if len(job.Tickets) > 0 {
			is.Tickets = job.Tickets
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if p.Reads == nil {
		p.Reads = map[string]*reading{}
	}
	p.Reads[job.Branch] = &is
	_ = r.keepLocked()
	r.tellsLocked(job.Repo)
	one := is
	return &one, nil
}

// dropsRead ends a reading that nobody needs any more. The caller holds reading.
func (r *Rounds) dropsRead(repo, branch, why string) {
	r.mu.Lock()
	p := r.projectLocked(repo)
	is := p.Reads[branch]
	delete(p.Reads, branch)
	if is != nil && is.givenBack() {
		p.goodLocked(Round{Branch: branch, Tickets: is.Tickets})
	}
	_ = r.keepLocked()
	r.tellsLocked(repo)
	r.mu.Unlock()
	if is == nil {
		return
	}
	if is.By != "" {
		r.Readers.EndsRead(is.By, repo, is.ticket(), is.Helper)
	}
	if is.Person {
		r.Readers.TakesBack(repo, branch, why)
	}
}

// ─── who reads ───────────────────────────────────────────────────

// readsGoOn looks at each reading that is not over.
func (r *Rounds) readsGoOn(ctx context.Context) {
	if r.Readers == nil {
		return
	}
	type of struct{ repo, branch string }
	var all []of
	left := map[string][]leaves{}
	r.mu.Lock()
	for repo, p := range r.kept.Projects {
		for branch, is := range p.Reads {
			if is.open() || p.Heads[branch] == "" {
				all = append(all, of{repo, branch})
			}
		}
		if len(p.Leave) > 0 {
			left[repo] = slices.Clone(p.Leave)
		}
	}
	r.mu.Unlock()
	slices.SortFunc(all, func(a, b of) int { return cmp.Or(cmp.Compare(a.repo, b.repo), cmp.Compare(a.branch, b.branch)) })
	for _, one := range all {
		if ctx.Err() == nil {
			r.readGoesOn(one.repo, one.branch)
		}
	}
	for repo, all := range left {
		for _, one := range all {
			if works, over := r.Readers.HowReads(one.Name, repo, one.Ticket); works && !over && time.Since(one.At) < r.Limits.Long(repo, limits.ReadBusy) {
				continue // it still hears that its answer counts
			}
			r.mu.Lock()
			p := r.projectLocked(repo)
			p.Leave = slices.DeleteFunc(slices.Clone(p.Leave), func(l leaves) bool { return l.Name == one.Name })
			_ = r.keepLocked()
			r.mu.Unlock()
			r.Readers.EndsRead(one.Name, repo, one.Ticket, true)
		}
	}
}

// readGoesOn does what is next for one of them. What it tells somebody is noted first: after a crash in between nobody hears it twice.
func (r *Rounds) readGoesOn(repo, branch string) {
	r.reading.Lock()
	defer r.reading.Unlock()
	r.mu.Lock()
	p := r.projectLocked(repo)
	kept := p.Reads[branch]
	if kept == nil {
		r.mu.Unlock()
		return
	}
	is, head := *kept, p.Heads[branch]
	pushed := r.pushedLocked(repo, branch)
	r.mu.Unlock()
	if head == "" {
		r.dropsRead(repo, branch, "Its branch is gone.")
		return
	}
	sets := func(do func(one *reading)) {
		r.mu.Lock()
		defer r.mu.Unlock()
		do(kept)
		is = *kept
		_ = r.keepLocked()
		r.tellsLocked(repo)
	}
	if is.Person && is.open() && !r.may(repo, limits.ReadersAsk) {
		if _, _, person := r.Readers.WhoReads(repo, is.Agent, is.Who, func(string) bool { return true }); !person { // it lies there from before
			sets(func(one *reading) { one.Person = false })
			r.Readers.TakesBack(repo, branch, "You are not asked this any more: an agent reads it.")
		}
	}
	if !is.open() || head != is.Commit || is.Person { // a newer push is checked first
		return
	}
	now, ticket, takes := time.Now(), is.ticket(), r.Limits.Long(repo, limits.ReadTakes) // so long one reads, and so long a lead has to start one
	lead := r.Readers.Lead(is.Agent)
	wrote := func(name string) bool {
		return name == is.Agent || r.Readers.HasWritten(name, repo, is.Tickets, pushed)
	}
	next := func() { // somebody else reads it
		r.Readers.EndsRead(is.By, repo, ticket, is.Helper)
		sets(func(one *reading) { one.leaves() })
	}
	if is.By != "" {
		works, over := true, false
		if ticket > 0 && is.By != lead {
			works, over = r.Readers.HowReads(is.By, repo, ticket)
		}
		switch {
		case !works || wrote(is.By) || now.Sub(is.Begun) >= takes:
			next()
		case is.Told != is.Commit: // somebody has pushed while it was reading
			if sets(func(one *reading) { one.Told, one.Idle, one.Warned = one.Commit, time.Time{}, false }); r.Agents.Tell(is.By, is.again(branch)) != nil {
				next()
			}
		case !over:
			if !is.Idle.IsZero() {
				sets(func(one *reading) { one.Idle = time.Time{} })
			}
		case is.Idle.IsZero():
			sets(func(one *reading) { one.Idle = now })
		case now.Sub(is.Idle) < 3*r.Look: // its answer can be on its way
		case is.Warned:
			next()
		default:
			sets(func(one *reading) { one.Warned, one.Idle = true, time.Time{} })
			if r.Agents.Tell(is.By, fmt.Sprintf("Your turn is over, and nobody knows what you say about %s. Call agenity.read_change%s and passed true, or passed false and what is wrong. Until then it is not merged.", is.called(branch), is.with(branch))) != nil {
				next()
			}
		}
	}
	for is.By == "" && is.Started.IsZero() {
		name, busy, person := r.Readers.WhoReads(repo, is.Agent, is.Who, func(name string) bool { return slices.Contains(is.Asked, name) || wrote(name) })
		if name == "" && busy && now.Sub(is.Since) < r.Limits.Long(repo, limits.ReadBusy) {
			return
		}
		if name == "" {
			if !person && lead != "" && is.Vain.IsZero() {
				if sets(func(one *reading) { one.Started = now }); r.Agents.Tell(lead, is.toStart(branch, r.Limits.Says(repo, limits.ReadTakes), r.may(repo, limits.ReadersAsk))) == nil {
					return
				}
			}
			r.asksToRead(repo, branch, is, person, sets)
			return
		}
		sets(func(one *reading) { one.By, one.Begun, one.Told = name, now, one.Commit })
		if ticket > 0 && r.Readers.Reads(name, repo, ticket, r.howToRead(repo, is, branch)) || ticket == 0 && r.Agents.Tell(name, r.howToRead(repo, is, branch)) == nil {
			return
		}
		sets(func(one *reading) { one.leaves() })
	}
	if is.By == "" && now.Sub(is.Started) >= takes { // the lead has started nobody
		r.asksToRead(repo, branch, is, false, sets)
	}
}

// leaves lets the next one come.
func (is *reading) leaves() {
	is.Asked = append(slices.Clone(is.Asked), is.By)
	is.By, is.Helper, is.Begun, is.Told, is.Seen, is.Idle, is.Warned = "", false, time.Time{}, "", "", time.Time{}, false
}

// asksToRead lays it before the person where they want that, or where it is theirs by the rules. Else Agenity starts somebody, and when it cannot,
// the change waits for the next agent that can read it, and the person hears why.
func (r *Rounds) asksToRead(repo, branch string, is reading, theirs bool, sets func(func(*reading))) {
	now := time.Now()
	if theirs || r.may(repo, limits.ReadersAsk) {
		sets(func(one *reading) { one.Person = true })
		is.Person = true
		r.Readers.AsksPerson(repo, is.shown(branch))
		return
	}
	if !is.Vain.IsZero() && now.Sub(is.Vain) < r.Limits.Long(repo, limits.ReadTakes) {
		return
	}
	name, err := r.Readers.Starts(repo, is.Agent, is.ticket(), r.howToRead(repo, is, branch))
	if err != nil {
		if sets(func(one *reading) { one.Started, one.Vain = time.Time{}, now }); is.Vain.IsZero() {
			r.Readers.NobodyReads(repo, is.shown(branch), err.Error())
		}
		return
	}
	sets(func(one *reading) {
		one.By, one.Helper, one.Begun, one.Told, one.Started, one.Vain = name, true, now, one.Commit, now, time.Time{}
	})
}

// pushedLocked are those that have pushed a branch, and who has written the test of its tickets.
func (r *Rounds) pushedLocked(repo, branch string) (who []Pushed) {
	for _, one := range r.kept.Rounds {
		if by := (Pushed{one.Agent, one.AgentID}); one.Repo == repo && one.Branch == branch && by.Agent != "" && !slices.Contains(who, by) {
			who = append(who, by)
		}
	}
	return who
}

// ─── one reads ───────────────────────────────────────────────────

// findsRead is the branch of a ticket that is read, first one that nobody has answered yet. no is why there is none.
func (r *Rounds) findsRead(repo string, ticket int, branch string) (string, reading, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.projectLocked(repo)
	at := ""
	for _, name := range slices.Sorted(maps.Keys(p.Reads)) {
		is := p.Reads[name]
		if (ticket > 0 && slices.Contains(is.Tickets, ticket) || ticket == 0 && name == branch) && (at == "" || is.open() && !p.Reads[at].open()) {
			at = name
		}
	}
	if at == "" {
		what := branch
		if ticket > 0 {
			what = fmt.Sprintf("ticket #%d", ticket)
		}
		return "", reading{}, fmt.Errorf("There is nothing to be read a second time for %s.", cmp.Or(what, "that"))
	}
	return at, *p.Reads[at], nil
}

// comesToRead says whether somebody may read, and lets one come that its lead has started. The caller holds reading.
func (r *Rounds) comesToRead(repo, branch string, is *reading, who Reader) error {
	if who.Person {
		return nil
	}
	r.mu.Lock()
	head, pushed := r.projectLocked(repo).Heads[branch], r.pushedLocked(repo, branch)
	r.mu.Unlock()
	switch {
	case who.Name == is.Agent || r.Readers.HasWritten(who.Name, repo, is.Tickets, pushed):
		return fmt.Errorf("You have worked at %s yourself, so somebody else reads it.", is.called(branch))
	case !is.open():
		return fmt.Errorf("Nothing of %s is to be read now: %s", is.called(branch), is.said())
	case is.By == "" && !is.Person && !is.Started.IsZero():
		may, started := r.Readers.MayRead(who.Name, repo, is.Agent, is.ticket(), is.Started)
		if !may {
			break
		}
		r.mu.Lock()
		if kept := r.projectLocked(repo).Reads[branch]; kept != nil {
			kept.By, kept.Helper, kept.Begun, kept.Told = who.Name, started, time.Now(), kept.Commit
			*is = *kept
			_ = r.keepLocked()
			r.tellsLocked(repo)
		}
		r.mu.Unlock()
	}
	if is.By != who.Name {
		return fmt.Errorf("You were not asked to read %s. %s", is.called(branch), is.whoSays(r.Readers.Lead(is.Agent)))
	}
	if head != is.Commit {
		return fmt.Errorf("%s has pushed again on %s, and that is checked first. End your turn: you are told when you can read it, and you get only what has changed since.", cmp.Or(is.Agent, "Somebody"), branch)
	}
	return nil
}

// ToRead is what has changed and was not read yet, for the one who reads it. file is one file of it, and "" for all. first: this one has
// not read anything of it before.
func (r *Rounds) ToRead(ctx context.Context, repo string, ticket int, branch string, who Reader, file string) (text string, first bool, err error) {
	if r.Readers == nil {
		return "", false, errors.New("There is nothing to be read a second time.")
	}
	if r.off(r.now(ctx)) == "" {
		r.look(ctx, repo) // somebody can have pushed a moment ago
	}
	r.reading.Lock()
	defer r.reading.Unlock()
	branch, is, err := r.findsRead(repo, ticket, branch)
	if err == nil {
		err = r.comesToRead(repo, branch, &is, who)
	}
	if err != nil {
		return "", false, err
	}
	r.mu.Lock()
	main := r.projectLocked(repo).Main
	r.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	mirror, since := r.mirrorOf(repo), is.Read
	if is.Seen != "" && is.Seen != is.Commit { // who reads it knows more of it than the last one who has answered
		since = is.Seen
	}
	from, err := r.readFrom(ctx, mirror, main, since, is.Commit)
	if err != nil {
		return "", false, fmt.Errorf("The change cannot be read now: %w", err)
	}
	all, err := r.changedBetween(ctx, mirror, from, is.Commit)
	if err != nil {
		return "", false, fmt.Errorf("The change cannot be read now: %w", err)
	}
	if file != "" {
		at := slices.IndexFunc(all, func(one fileChange) bool { return one.name == file })
		if at < 0 {
			return "", false, fmt.Errorf("%s is as it was: nobody has changed it there.", file)
		}
		return cutShown(all[at].text, file), false, nil
	}
	said := ""
	if is.Read != "" && since != is.Commit {
		said, _ = r.git(ctx, mirror, "log", "--no-merges", "--format=%B", "-n", "5", is.Commit, "^"+since, "^refs/heads/"+main)
	}
	if !who.Person {
		r.mu.Lock()
		if kept := r.projectLocked(repo).Reads[branch]; kept != nil && kept.Commit == is.Commit {
			kept.Seen = is.Commit
			_ = r.keepLocked()
		}
		r.mu.Unlock()
	}
	return is.toRead(branch, since, strings.TrimSpace(said), all, r.Limits.Of(repo, limits.ReadPoints)), is.Seen == "", nil
}

// readFrom is what a commit is compared with. That is where it has left the main branch, and after an earlier reading what git makes by
// itself of the commit that was read and of all that has come from the main branch since: then nobody reads again what others have written. Where
// that does not fit together, the files of the conflict are in it as git leaves them, so how somebody has ended it is read.
func (r *Rounds) readFrom(ctx context.Context, mirror, main, read, commit string) (string, error) {
	base, err := r.leftAt(ctx, mirror, main, commit)
	if err != nil || read == "" || base == emptyTree {
		return base, err
	}
	made, err := r.git(ctx, mirror, "merge-tree", "--write-tree", read, base)
	if no := (*exec.ExitError)(nil); err != nil && !(errors.As(err, &no) && no.ExitCode() == 1) { // git before 2.38 cannot tell
		return base, nil
	}
	tree, _, _ := strings.Cut(made, "\n")
	return tree, nil
}

// addsNothing says whether a commit has nothing that was not in the one that was read, but what the main branch has brought. What was given back
// can also be answered with words alone, in a commit that changes nothing: that one is new.
func (r *Rounds) addsNothing(ctx context.Context, repo, main, read, commit string, passed bool) bool {
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	mirror := r.mirrorOf(repo)
	from, err := r.readFrom(ctx, mirror, main, read, commit)
	if err != nil {
		return false
	}
	names, err := r.unlike(ctx, mirror, from, commit)
	if err != nil || len(names) > 0 {
		return false
	}
	if passed {
		return true
	}
	said, err := r.git(ctx, mirror, "rev-list", "--no-merges", "--max-count=1", commit, "^"+read, "^refs/heads/"+main)
	return err == nil && strings.TrimSpace(said) == ""
}

// HasRead takes what somebody says about a change. An agent says it about what it was given, and a person about commit. What comes back is for
// whoever has said it, and the error is a sentence too.
func (r *Rounds) HasRead(ctx context.Context, repo string, ticket int, branch string, who Reader, commit string, passed bool, points []Point) (string, error) {
	if r.Readers == nil {
		return "", errors.New("There is nothing to be read a second time.")
	}
	points, err := tidyPoints(passed, points, who.Person, r.Limits.Of(repo, limits.ReadPoints))
	if err != nil {
		return "", err
	}
	if r.off(r.now(ctx)) == "" {
		r.look(ctx, repo)
	}
	r.reading.Lock()
	branch, is, err := r.findsRead(repo, ticket, branch)
	if err == nil {
		err = r.comesToRead(repo, branch, &is, who)
	}
	switch {
	case err != nil:
	case who.Person && commit != is.Commit:
		err = fmt.Errorf("Somebody has pushed on %s since you have opened this. Look at it once more.", branch)
	case !who.Person && is.Seen == "":
		err = fmt.Errorf("Read it first: call agenity.read_change%s and nothing else.", is.with(branch))
	case !who.Person && is.Seen != is.Commit:
		err = errors.New(is.again(branch))
	}
	if err != nil {
		r.reading.Unlock()
		return "", err
	}
	was := is
	job := Round{Repo: repo, Branch: branch, Commit: is.Commit, Agent: is.Agent, AgentID: is.AgentID, Tickets: is.Tickets, State: Green, Step: stepRead}
	r.mu.Lock()
	p := r.projectLocked(repo)
	kept := p.Reads[branch]
	before := *kept
	kept.leaves()
	kept.Asked, kept.Person, kept.Started = nil, false, time.Time{}
	kept.Read, kept.Passed, kept.Who, kept.Points, kept.At = kept.Commit, passed, who.Name, points, time.Now()
	if was.By != "" && was.Helper {
		p.Leave = append(p.Leave, leaves{Name: was.By, Ticket: is.ticket(), At: kept.At})
	}
	if passed {
		p.goodLocked(job)
	} else {
		job.State, job.First = Red, points[0].String()
		r.countsLocked(&job, kept.At)
	}
	is = *kept
	if r.keepLocked() != nil {
		*kept = before
		r.mu.Unlock()
		r.reading.Unlock()
		return "", errors.New("This could not be written to the disk, so it does not count. Say it again.")
	}
	r.tellsLocked(repo)
	r.mu.Unlock()
	if was.By != "" && !was.Helper {
		r.Readers.EndsRead(was.By, repo, is.ticket(), false)
	}
	if was.Person {
		r.Readers.TakesBack(repo, branch, who.Name+" has read it.")
	}
	r.reading.Unlock()
	r.wake()
	r.tellRead(ctx, job, is, who)
	hears := cmp.Or(is.Agent, "Whoever built it")
	if passed {
		return fmt.Sprintf("It is noted for %s: passed. %s hears it. You are done with it, so end your turn.", short(is.Commit), hears), nil
	}
	return fmt.Sprintf("It is noted for %s: given back. %s hears what is wrong and repairs it, and what comes then is read again. You are done with it, so end your turn.", short(is.Commit), hears), nil
}

func tidyPoints(passed bool, points []Point, person bool, most int) ([]Point, error) {
	switch {
	case passed && len(points) > 0:
		return nil, errors.New("It has passed, or something is wrong: not both. What does not have to be repaired before it is merged goes into a ticket of its own.")
	case !passed && len(points) == 0:
		return nil, errors.New("Say what is wrong, else nobody can repair it.")
	case len(points) > most:
		return nil, fmt.Errorf("At most %d points. Say those that must be repaired before it is merged.", most)
	}
	points = slices.Clone(points)
	for i := range points {
		one := &points[i]
		one.File, one.What = plain(one.File), cutAt(plain(one.What), 400)
		if one.What == "" {
			return nil, errors.New("Say in one sentence what is wrong at each point.")
		}
		if !person && (one.File == "" || one.Line < 1) {
			return nil, errors.New("Each point names its file and its line, so that nobody has to look for it.")
		}
	}
	return points, nil
}

// tellRead lets everybody know what was said: the commit, the log, the ticket and who has built it.
func (r *Rounds) tellRead(ctx context.Context, job Round, is reading, who Reader) {
	kind, state := reviewPassed, "success"
	if !is.Passed {
		kind, state = reviewReturned, "failure"
	}
	r.say(ctx, job, state, "The checks passed. "+is.said())
	facts := map[string]any{"branch": job.Branch, "commit": job.Commit, "points": len(is.Points), "person": who.Person}
	for _, ticket := range is.Tickets {
		r.Log.Event(Event{Kind: kind, Repo: job.Repo, Ticket: ticket, Agent: who.Name, Words: is.said(), Facts: facts})
	}
	if len(is.Tickets) == 0 {
		r.Log.Event(Event{Kind: kind, Repo: job.Repo, Agent: who.Name, Words: is.said(), Facts: facts})
	}
	if n := is.ticket(); n > 0 {
		r.comments(ctx, job.Repo, n, is.comment(job))
	}
	if job.Agent == "" {
		return
	}
	if job.Stop != "" {
		r.asksPerson()
		r.tellStop(job)
		return
	}
	said := is.toBuilder(job)
	if !is.Passed && job.Ticket() > 0 && r.Agents.ComesBack(job.Agent, job.Repo, job.Ticket(), said, job.Reds == 2) {
		return // it reads it on its page
	}
	lead, err := r.Readers.Lead(job.Agent), r.Agents.Tell(job.Agent, said)
	if err != nil && lead != "" && lead != job.Agent {
		err = r.Agents.Tell(lead, job.Agent+" pushed this and is not here any more.\n"+said)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: nobody hears what the second reader says about %s: %v\n", short(job.Commit), err)
	}
}

// ─── the merge, and the word of a person ─────────────────────────

// MayMerge says in one line why a commit is not merged yet: somebody has to read it a second time. It is "" when nothing of that speaks against
// it. Nobody at the Git server is asked for a change that needs no reader.
func (r *Rounds) MayMerge(ctx context.Context, repo, branch, commit string) string {
	if r.Readers == nil {
		return ""
	}
	r.mu.Lock()
	known := r.projectLocked(repo).Main != ""
	r.mu.Unlock()
	if !known { // nobody has looked at it yet
		r.look(ctx, repo)
	}
	job := Round{Repo: repo, Branch: branch, Commit: commit, State: Green}
	r.mu.Lock()
	for _, one := range slices.Backward(r.kept.Rounds) {
		if one.Repo == repo && one.Branch == branch && one.State != Ended {
			job.Agent, job.AgentID, job.Tickets = one.Agent, one.AgentID, one.Tickets
			if one.Commit == commit {
				job.State = one.State
			}
			break
		}
	}
	r.mu.Unlock()
	if job.Agent == "" {
		if n := inBranch.FindStringSubmatch(branch); n != nil {
			n, _ := strconv.Atoi(n[1])
			job.Tickets = []int{n}
		}
	}
	why, err := r.whyRead(ctx, job)
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: nobody can say whether %s has to be read a second time: %v\n", short(commit), err)
		return fmt.Sprintf("Nobody can say now whether what %s changes has to be read a second time, because its files could not be looked at. Try it again in a minute.", branch)
	}
	if why == "" {
		return ""
	}
	if r.off(r.now(ctx)) == "" {
		r.look(ctx, repo)
	}
	r.mu.Lock()
	head := r.projectLocked(repo).Heads[branch]
	r.mu.Unlock()
	if head != "" && head != commit {
		return fmt.Sprintf("Somebody has pushed on %s again, and that is read a second time first, because %s.", branch, why)
	}
	if job.State != Green {
		return fmt.Sprintf("What %s changes is read a second time before it is merged, because %s, and that begins when its checks are green. End your turn and do not wait.", branch, why)
	}
	is, err := r.opensRead(ctx, job)
	if err != nil {
		return fmt.Sprintf("What %s changes is read a second time before it is merged, because %s, and that cannot begin now: %v", branch, why, err)
	} else if is == nil {
		return ""
	}
	if is.open() {
		r.readGoesOn(repo, branch) // now it can say who reads it
		_, now, err := r.findsRead(repo, is.ticket(), branch)
		if err == nil {
			is = &now
		}
		return fmt.Sprintf("This is read a second time before it is merged, because %s. %s %s hears what comes out. End your turn and do not wait.", is.Why, is.whoSays(r.Readers.Lead(is.Agent)), cmp.Or(is.Agent, "Whoever built it"))
	}
	if is.Passed {
		return ""
	}
	return fmt.Sprintf("%s Repair it and push again: then it is read once more, and after that it can be merged.", is.said())
}

// ReadsAgain is the commit of a branch that is read a second time, "" for none.
func (r *Rounds) ReadsAgain(repo, branch string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if p := r.kept.Projects[repo]; p != nil && p.Reads[branch] != nil {
		return p.Reads[branch].Commit
	}
	return ""
}

// Reviewed takes what somebody has said about a commit at the Git server as the word of a person. It is false when that changes nothing: another
// commit is read by now, or there is an answer that came later.
func (r *Rounds) Reviewed(ctx context.Context, repo, branch, commit, by string, passed bool, said string, at time.Time) bool {
	r.mu.Lock()
	counts := false
	if p := r.kept.Projects[repo]; p != nil && p.Reads[branch] != nil {
		is := p.Reads[branch]
		counts = is.Commit == commit && (is.open() || at.After(is.At) && (is.Passed != passed || is.Who != by))
	}
	r.mu.Unlock()
	if !counts {
		return false
	}
	var points []Point
	if !passed {
		points = []Point{{What: cmp.Or(strings.Join(strings.Fields(said), " "), "What has to be changed stands at the pull request.")}}
	}
	_, err := r.HasRead(ctx, repo, 0, branch, Reader{Name: by, Person: true}, commit, passed, points)
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: what %s has said at the Git server about %s does not count: %v\n", by, short(commit), err)
	}
	return err == nil
}

// holdsUpLocked says why a ticket is not done: one of its branches is read a second time, or was given back. lead leads who has built it.
func (r *Rounds) holdsUpLocked(repo string, ticket int) (branch string, is *reading) {
	p := r.projectLocked(repo)
	for _, name := range slices.Sorted(maps.Keys(p.Reads)) {
		if one := p.Reads[name]; p.Heads[name] != "" && slices.Contains(one.Tickets, ticket) && (one.open() || !one.Passed) {
			return name, one
		}
	}
	return "", nil
}

// SecondReads are the readings of the tickets of a repository, and what persons have said about whether they are read.
func (r *Rounds) SecondReads(repo string) (now map[int]Reading, words map[int]Need) {
	now, words = map[int]Reading{}, map[int]Need{}
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.kept.Projects[repo]
	if p == nil {
		return now, words
	}
	for _, branch := range slices.Sorted(maps.Keys(p.Reads)) {
		is := p.Reads[branch]
		for _, n := range is.Tickets {
			if old, there := now[n]; !there || old.State == ReadPassed { // one that holds it up goes first
				now[n] = is.shown(branch)
			}
		}
	}
	for n, is := range p.Needs {
		words[n] = *is
	}
	return now, words
}

// NeedsReader is the word of a person on whether a ticket is read a second time. Nil takes it back, and then the two lists say it.
func (r *Rounds) NeedsReader(ctx context.Context, repo string, ticket int, by string, need *bool) error {
	r.mu.Lock()
	p := r.projectLocked(repo)
	was := p.Needs
	p.Needs = maps.Clone(was)
	if need == nil {
		delete(p.Needs, ticket)
	} else {
		if p.Needs == nil {
			p.Needs = map[int]*Need{}
		}
		p.Needs[ticket] = &Need{Yes: *need, By: by, At: time.Now()}
	}
	if r.keepLocked() != nil {
		p.Needs = was
		r.mu.Unlock()
		return errors.New("This could not be written to the disk, so it does not count. Say it again.")
	}
	var all []Round
	newest, _ := r.newestLocked(repo, ticket)
	for _, one := range newest {
		if one.State == Green && one.Told && p.Heads[one.Branch] == one.Commit {
			all = append(all, *one)
		}
	}
	r.tellsLocked(repo)
	r.mu.Unlock()
	if r.Readers == nil {
		return nil
	}
	for _, job := range all {
		r.mu.Lock()
		before := p.Reads[job.Branch]
		r.mu.Unlock()
		is, err := r.opensRead(ctx, job)
		switch {
		case err != nil:
			return fmt.Errorf("It is noted. What %s changes cannot be looked at now, so it is asked again when somebody merges it.", job.Branch)
		case is != nil && before == nil:
			r.say(ctx, job, is.status(), "The checks passed. "+is.said())
			if job.Agent != "" {
				_ = r.Agents.Tell(job.Agent, fmt.Sprintf("What you pushed on %s (%s) is read a second time, because %s. You hear what comes out, so do not wait for it, and do not merge it before.", job.Branch, short(job.Commit), is.Why))
			}
		case is == nil && before != nil:
			r.say(ctx, job, "success", sentence(job))
			if (before.open() || !before.Passed) && job.Agent != "" {
				_ = r.Agents.Tell(job.Agent, fmt.Sprintf("%s has said that nobody has to read %s (%s) a second time. Its checks are green, so go on with it.", by, job.Branch, short(job.Commit)))
			}
		}
	}
	r.wake()
	return nil
}
