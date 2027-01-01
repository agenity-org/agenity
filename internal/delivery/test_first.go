package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The test of a ticket comes before its code (docs/adr/0072). Somebody who does not build the ticket writes it and pushes it alone, a round of
// its own sees it red, and then its builder begins. How far that is stands with the project, so it goes on after a restart; each step of it is
// one look at that state. Its time is a lease: whatever happens, the builder begins when it is over.

const (
	testTakes  = 20 * time.Minute // from the giving of the ticket to the beginning of its builder, at most
	testBusy   = 5 * time.Minute  // so long it waits for somebody who works at something else
	mostAsked  = 2                // so many are asked for one test, one after the other
	mostFails  = 2                // so many pushes of a test that is no good
	mostTests  = 200              // that a project remembers
	testIsSeen = "red"            // the test is there, and was seen red
	testIsNone = "none"           // the ticket goes on without one
)

// Testers are the agents that can write the test of a ticket, and the one that waits for it.
type Testers interface {
	// WhoTests is an agent that has nothing to do and can write the test of a ticket that builder gets, "" for none. busy: there are
	// others, which work at something now. not are those that were asked before.
	WhoTests(builder, repo string, ticket int, not []string) (name string, busy bool)
	// WritesTest lets one begin with that. It is false when it cannot.
	WritesTest(name, repo string, ticket int) bool
	// HowTest says whether it is still at that, or comes to it, and whether its turn is over.
	HowTest(name, repo string, ticket int) (works, over bool)
	// EndsTest lets it go on with its own work.
	EndsTest(name, repo string, ticket int)
	// TestIsThere lets the builder begin. It is false when that one has begun already.
	TestIsThere(name, repo string, ticket int) bool
}

// testFirst is how far the test of a ticket is.
type testFirst struct {
	Builder string            `json:"builder"`
	Since   time.Time         `json:"since"`
	By      string            `json:"by,omitempty"`    // writes it, or has written it
	Lead    bool              `json:"lead,omitempty"`  // By leads, and writes it beside all the rest
	Asked   []string          `json:"asked,omitempty"` // By is one of them
	Idle    time.Time         `json:"idle,omitzero"`   // since when the turn of By is over, and nothing is pushed
	Warned  bool              `json:"warned,omitempty"`
	Fails   int               `json:"fails,omitempty"` // pushes that are no good, and Said, of how many By has heard
	Said    int               `json:"said,omitempty"`
	Why     string            `json:"why,omitempty"`   // the last one was no good, or there is none: a sentence
	State   string            `json:"state,omitempty"` // "" while it is written
	Told    bool              `json:"told,omitempty"`  // its builder goes on
	Branch  string            `json:"branch,omitempty"`
	Commit  string            `json:"commit,omitempty"`
	Beside  bool              `json:"beside,omitempty"` // the commit has more than the test
	Files   map[string]string `json:"files,omitempty"`  // git's name of what is in them
	Tests   []wrote           `json:"tests,omitempty"`  // in those that Agenity can read
}

// wrote is a test of it. Red: this one was seen red, and not only the check that runs it.
type wrote struct {
	File string `json:"file"`
	Name string `json:"name"`
	Same string `json:"same"` // see test.same
	Red  bool   `json:"red,omitempty"`
}

// sawTest is what came out of the round of a test.
type sawTest struct {
	red, off bool   // off: nobody could run it
	why      string // it is not red
	files    map[string]string
	tests    []wrote
	beside   bool
}

// testBranch is the branch of a test, and its builder goes on there.
func testBranch(ticket int) string { return fmt.Sprintf("test-%d", ticket) }

// ─── the ticket is given ─────────────────────────────────────────

// TestFirst gives a ticket to its builder. Where somebody else can write its test first, give gets the time at which the builder begins at the
// latest, and says whether that one waits. What comes back is who writes the test for which it still waits.
func (r *Rounds) TestFirst(repo string, ticket int, builder string, give func(until time.Time) (waits bool, err error)) (test Test, waits bool, err error) {
	until := r.testUntil(repo, ticket, builder)
	if waits, err = give(until); err != nil {
		return test, false, err
	}
	r.mu.Lock()
	p := r.projectLocked(repo)
	is := p.Tests[ticket]
	if is == nil && waits {
		p.remembersTest(ticket, &testFirst{Builder: builder, Since: until.Add(-testTakes)})
	} else if is != nil {
		is.Builder = builder
	}
	_ = r.keepLocked()
	r.mu.Unlock()
	if waits {
		r.testGoesOn(repo, ticket)
		test, waits = r.Test(repo, ticket)
		waits = waits && test.Written()
	}
	return test, waits, nil
}

func (p *project) remembersTest(ticket int, one *testFirst) {
	if p.Tests == nil {
		p.Tests = map[int]*testFirst{}
	}
	p.Tests[ticket] = one
	for _, old := range slices.Sorted(maps.Keys(p.Tests)) {
		if len(p.Tests) > mostTests && old != ticket && p.Tests[old].Told {
			delete(p.Tests, old)
		}
	}
}

// testUntil is until when the builder of a ticket waits for its test, and zero where there is no such step: nobody else is there, no round can
// see a test red, or somebody has worked at the ticket before.
func (r *Rounds) testUntil(repo string, ticket int, builder string) (until time.Time) {
	if r.Testers == nil || r.off(r.now(context.Background())) != "" {
		return until
	}
	if lead := r.Agents.Lead(builder); lead == "" || lead == builder {
		return until
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	p := r.projectLocked(repo)
	is := p.Tests[ticket]
	switch {
	case is != nil && is.State == "":
		return is.Since.Add(testTakes)
	case is != nil || !p.Stands || slices.ContainsFunc(r.kept.Rounds, func(one *Round) bool { return one.Repo == repo && slices.Contains(one.Tickets, ticket) }):
		return until
	}
	return time.Now().Add(testTakes)
}

// ─── step by step ────────────────────────────────────────────────

// testsGoOn looks at each test that is not there yet.
func (r *Rounds) testsGoOn() {
	type of struct {
		repo   string
		ticket int
	}
	var all []of
	r.mu.Lock()
	for repo, p := range r.kept.Projects {
		for ticket, one := range p.Tests {
			if !one.Told {
				all = append(all, of{repo, ticket})
			}
		}
	}
	r.mu.Unlock()
	slices.SortFunc(all, func(a, b of) int { return cmp.Or(cmp.Compare(a.repo, b.repo), a.ticket-b.ticket) })
	for _, one := range all {
		r.testGoesOn(one.repo, one.ticket)
	}
}

// testGoesOn does what is next for one of them. What it tells somebody is noted first: after a crash in between nobody hears it twice.
func (r *Rounds) testGoesOn(repo string, ticket int) {
	if r.Testers == nil {
		return
	}
	r.testing.Lock()
	defer r.testing.Unlock()
	r.mu.Lock()
	kept := r.projectLocked(repo).Tests[ticket]
	if kept == nil || kept.Told {
		r.mu.Unlock()
		return
	}
	is := *kept
	checks := slices.ContainsFunc(r.kept.Rounds, func(one *Round) bool { return one.Repo == repo && one.ForTest == ticket && !one.over() })
	r.mu.Unlock()
	// sets notes something, unless a round has ended it in the meantime. The next look sees that.
	sets := func(do func(one *testFirst)) bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		if p := r.projectLocked(repo); p.Tests[ticket] != kept || kept.State != is.State || kept.Fails != is.Fails {
			return false
		}
		do(kept)
		is = *kept
		_ = r.keepLocked()
		return true
	}
	ends := func() {
		if is.By != "" && !is.Lead {
			r.Testers.EndsTest(is.By, repo, ticket)
		}
	}
	if !slices.Contains(r.Agents.Tickets(is.Builder, repo), ticket) { // it is taken back
		r.mu.Lock()
		delete(r.projectLocked(repo).Tests, ticket)
		_ = r.keepLocked()
		r.mu.Unlock()
		ends()
		return
	}

	now := time.Now()
	none := func(why string) {
		sets(func(one *testFirst) { one.State, one.Why = testIsNone, why })
	}
	next := func() { // somebody else writes it
		ends()
		sets(func(one *testFirst) { one.By, one.Lead, one.Idle, one.Warned = "", false, time.Time{}, false })
	}
	if is.State == "" {
		switch works, over := r.howTest(is, repo, ticket); {
		case now.Sub(is.Since) >= testTakes:
			none("Nobody has pushed a test that is red within 20 minutes.")
		case is.By == "" || checks:
		case !works:
			next()
		case is.Fails > is.Said:
			if sets(func(one *testFirst) { one.Said, one.Idle = one.Fails, time.Time{} }) && r.Agents.Tell(is.By, r.testAgain(repo, ticket, is)) != nil {
				next()
			}
		case !over:
			if !is.Idle.IsZero() {
				sets(func(one *testFirst) { one.Idle = time.Time{} })
			}
		case is.Idle.IsZero():
			sets(func(one *testFirst) { one.Idle = now })
		case now.Sub(is.Idle) < 3*r.Look: // what it has pushed a moment ago was not seen yet
		case is.Warned:
			next()
		default:
			is.Why = "Your turn is over, and nothing is pushed on " + testBranch(ticket) + "."
			text := r.testAgain(repo, ticket, is)
			if sets(func(one *testFirst) { one.Warned, one.Idle = true, time.Time{} }) && r.Agents.Tell(is.By, text) != nil {
				next()
			}
		}
	}
	if is.State == "" && is.By == "" {
		r.asksForTest(repo, ticket, is, now, sets, none)
	}
	if is.State == "" {
		return
	}

	// Its builder goes on, and that first: it may be let go twice, and never not at all.
	waited := r.Testers.TestIsThere(is.Builder, repo, ticket)
	ends()
	if !sets(func(one *testFirst) { one.Told = true }) {
		return
	}
	if is.State == testIsNone {
		lead := r.Agents.Lead(is.Builder)
		_ = r.Agents.Tell(lead, fmt.Sprintf("Ticket #%d goes to %s without a test first. %s Nothing is asked of you.", ticket, is.Builder, is.Why))
	} else if !waited {
		_ = r.Agents.Tell(is.Builder, is.shown().ForBuilder(ticket))
	}
}

// howTest is HowTest. A lead is always at it: nobody knows which of its turns is for that.
func (r *Rounds) howTest(is testFirst, repo string, ticket int) (works, over bool) {
	if is.By == "" || is.Lead {
		return true, false
	}
	return r.Testers.HowTest(is.By, repo, ticket)
}

// asksForTest finds somebody who writes it: a helper that has nothing to do, and else the lead. For one that works now it waits a little.
func (r *Rounds) asksForTest(repo string, ticket int, is testFirst, now time.Time, sets func(func(*testFirst)) bool, none func(why string)) {
	lead := r.Agents.Lead(is.Builder)
	for len(is.Asked) < mostAsked {
		name, busy := r.Testers.WhoTests(is.Builder, repo, ticket, is.Asked)
		if name == "" && busy && now.Sub(is.Since) < testBusy {
			return
		}
		leads := name == ""
		if name = cmp.Or(name, lead); name == "" || name == is.Builder || slices.Contains(is.Asked, name) {
			break
		}
		is.Asked = append(slices.Clone(is.Asked), name)
		if !sets(func(one *testFirst) { one.Asked, one.By, one.Lead = is.Asked, name, leads }) {
			return
		}
		if leads && r.Agents.Tell(name, r.HowToTest(repo, ticket)) == nil || !leads && r.Testers.WritesTest(name, repo, ticket) {
			return
		}
		sets(func(one *testFirst) { one.By, one.Lead = "", false })
	}
	why := "Nobody else is there who could write one."
	if len(is.Asked) > 1 {
		why = "Nobody of those that were asked has pushed one."
	}
	none(cmp.Or(is.Why, why))
}

// ByEye ends it at the word of whoever writes the test: only a person can see whether the ticket works. It is false when that one does not.
func (r *Rounds) ByEye(repo string, ticket int, agent, why string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	is := r.projectLocked(repo).Tests[ticket]
	if is == nil || is.State != "" || is.By != agent {
		return false
	}
	is.State, is.Why = testIsNone, fmt.Sprintf("%s says that only a person can see it: %s", agent, strings.TrimSuffix(plain(why), ".")+".")
	_ = r.keepLocked()
	r.wake()
	return true
}

// ─── its round ───────────────────────────────────────────────────

// testOf is the ticket whose test an agent pushes, 0 for none. over: that is over, and nobody looks at it any more. Copies of one clone share the
// note of what was pushed, so agent can be another one of them. While somebody writes, the branch of the test says whose it is.
func (r *Rounds) testOf(repo, branch, agent string, tickets []int) (ticket int, over bool) {
	builds := r.Agents.Tickets(agent, repo)
	r.mu.Lock()
	defer r.mu.Unlock()
	for n, is := range r.projectLocked(repo).Tests {
		if branch == testBranch(n) && is.State == "" && is.By != "" {
			return n, false
		}
		writes := is.By == agent && is.State == "" && !is.Lead && slices.Contains(tickets, n)
		if (branch == testBranch(n) && slices.Contains(is.Asked, agent) || writes) && !slices.Contains(builds, n) {
			return n, is.State != ""
		}
	}
	return 0, false
}

// writes lets a round be about the test of a ticket. It belongs to whoever writes that.
func (r *Rounds) writes(one *Round, ticket int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	one.ForTest, one.Tickets = ticket, []int{ticket}
	if is := r.projectLocked(one.Repo).Tests[ticket]; is != nil && !slices.Contains(is.Asked, one.Agent) {
		one.Agent, one.AgentID = is.By, ""
	}
}

// belongsToTests says whether a file of a push belongs to its test, also in a language that Agenity does not read.
func belongsToTests(name string) bool {
	return isTest(name) || helps.MatchString(name) || namedTest.MatchString(name)
}

var namedTest = regexp.MustCompile(`(?i)(^|[/._-])(tests?|specs?)([/._-]|$)|(?-i:[a-z0-9](Test|Tests|Spec|IT))\.\w+$`)

// apart are the files of a test, and what its push has beside them as the main branch has it.
func (r *Rounds) apart(ctx context.Context, tree string, c compared) (files map[string]string, beside []laid, err error) {
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	files = map[string]string{}
	var ids, names []string
	for _, name := range slices.Sorted(maps.Keys(both(c.was, c.is))) {
		switch was, is := c.was[name], c.is[name]; {
		case was == is:
		case is.id != "" && belongsToTests(name):
			files[name] = is.id
		default:
			names = append(names, name)
			if was.id != "" {
				ids = append(ids, was.id)
			}
		}
	}
	texts, err := r.texts(ctx, tree, ids)
	for _, name := range names {
		if was := c.was[name]; was.id == "" || texts[was.id] != nil {
			beside = append(beside, laid{name, was.mode, texts[was.id]})
		}
	}
	return files, beside, err
}

// ends says how the round of a test ended. Such a round is never green or red: what it says is for nobody's work.
func (saw *sawTest) ends(out did, ticket int) did {
	if out.state == Red {
		saw.why = capital(strings.TrimSuffix(cmp.Or(out.words, out.first), ".")) + "."
		out.state, out.words = Ended, fmt.Sprintf("The test of ticket #%d is not good yet. %s", ticket, saw.why)
	} else if !saw.red {
		return out
	}
	out.saw = saw
	return out
}

// seesTest runs a new test without the code of its ticket. One that cannot be asked alone is asked through the check, which passed before.
func (r *Rounds) seesTest(ctx context.Context, job *Round, where Where, b box, beside []laid, tests proof, run calling, at func(string), saw *sawTest) did {
	is := map[*newTest]colour{}
	first := ""
	at(stepTests)
	for _, stack := range Stacks {
		if of := tests.of(stack); len(of) > 0 {
			maps.Copy(is, tests.ask(ctx, stack, "", of, where.limit/3, func(args []string) (ending, string, error) {
				e, said, err := run(ctx, stepTests, "the test, before the code", args...)
				if err == nil && e.Code != 0 {
					first = cmp.Or(first, whyRed(said))
				}
				return e, said, err
			}))
		}
	}
	_, _ = b.net()
	sure := len(tests.all) > 0
	for _, one := range tests.all {
		saw.red = saw.red || is[one] == isRed
		sure = sure && is[one] == isGreen
		saw.tests = append(saw.tests, wrote{one.file, one.name, one.same, is[one] == isRed})
	}
	if !saw.red && !sure {
		at(stepCheck)
		e, said, err := run(ctx, stepCheck, "check, with the test and before the code", "run", stepCheck)
		if d := r.came(ctx, job, where, b, stepCheck, e, said, err); d != nil && d.state != Red {
			return *d
		} else if d != nil {
			saw.red, first = true, d.first
		}
	}
	if !saw.red {
		return did{state: Red, step: stepTests, words: "It is green from the beginning, so it does not notice whether the ticket is built."}
	}
	words := fmt.Sprintf("The test of ticket #%d is red, as it should be", job.ForTest)
	if first != "" {
		words += ": " + strings.TrimSuffix(first, ".")
	}
	words += "."
	if saw.beside = len(beside) > 0; saw.beside {
		words += " What else was pushed is not taken: " + seen(beside[0].Name)
		if n := len(beside) - 1; n > 0 {
			words += fmt.Sprintf(", and %d more", n)
		}
		words += "."
	}
	return did{state: Ended, step: stepTests, words: words}
}

// of are the tests of one language.
func (p proof) of(stack string) (all []*newTest) {
	for _, one := range p.all {
		if one.stack == stack {
			all = append(all, one)
		}
	}
	return all
}

// testSeenLocked notes what came out of the round of a test.
func (r *Rounds) testSeenLocked(one *Round, saw *sawTest) {
	is := r.projectLocked(one.Repo).Tests[one.ForTest]
	if is == nil || is.State != "" || saw == nil {
		return
	}
	switch is.Why = saw.why; {
	case saw.red:
		is.State, is.Why, is.By, is.Branch, is.Commit, is.Files, is.Tests, is.Beside = testIsSeen, "", one.Agent, one.Branch, one.Commit, saw.files, saw.tests, saw.beside
	case saw.off:
		is.State = testIsNone
	default:
		if is.Fails++; is.Fails >= mostFails {
			is.State, is.Why = testIsNone, fmt.Sprintf("What %s pushed for it was no good twice. %s", one.Agent, saw.why)
		}
	}
	r.wake()
}

// ─── the round of its builder ────────────────────────────────────

const stepIts = "its test"

// itsTests are what was written for the tickets of a push before its code.
type itsTests struct {
	here map[*newTest]int  // those that are in it, with their tickets
	seen map[*newTest]bool // and were seen red like this
	take string            // how to get what is not there any more, or is different
}

// itsTests finds them in a push. What is different or gone is one more change of what says whether the work is good (docs/adr/0049). What the
// main branch has already counts as every other test does.
func (r *Rounds) itsTests(job *Round, c *compared, tests proof) (own itsTests) {
	own.here, own.seen = map[*newTest]int{}, map[*newTest]bool{}
	if c.is == nil {
		return own
	}
	r.mu.Lock()
	known := map[int]testFirst{}
	for _, n := range job.Tickets {
		if is := r.projectLocked(job.Repo).Tests[n]; is != nil && is.State == testIsSeen && is.By != job.Agent {
			known[n] = *is
		}
	}
	r.mu.Unlock()
	differs := func(ticket int, is testFirst, kind Kind, file, what string, print ...string) {
		c.changes = append(c.changes, Change{Kind: kind, File: file, What: what, Print: hashed(append([]string{string(kind), file, what}, print...)...)})
		own.take = is.shown().take()
	}
	find := func(w wrote, text func(f changed) []byte, same bool) (found test, has bool) {
		for _, f := range c.files {
			for _, one := range testsOf(f.name, string(text(f))) {
				if stackOf(f.name) == stackOf(w.File) && one.name == w.Name && (one.same == w.Same || !same) {
					return one, true
				}
			}
		}
		return found, false
	}
	now, before := func(f changed) []byte { return f.is }, func(f changed) []byte { return f.was }
	for _, n := range slices.Sorted(maps.Keys(known)) {
		is := known[n]
		read := map[string]bool{}
		for _, w := range is.Tests {
			read[w.File] = true
			one, same := find(w, now, true)
			if !same {
				one, _ = find(w, now, false)
			}
			if _, had := find(w, before, true); had || one.name == "" && c.was[w.File] == c.is[w.File] && c.is[w.File].id != "" {
				continue
			}
			for _, its := range tests.all {
				if its.file == one.file && its.name == one.name && one.name != "" {
					own.here[its], own.seen[its] = n, same && w.Red
				}
			}
			if one.name == "" {
				differs(n, is, Removed, w.File, w.Name)
			} else if !same {
				differs(n, is, Rewritten, one.file, one.name, one.same)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(is.Files)) {
			if has := c.is[name].id; read[name] || has == is.Files[name] || has != "" && c.was[name] == c.is[name] {
				continue
			} else if has == "" {
				differs(n, is, Removed, name, "")
			} else {
				differs(n, is, Rewritten, name, "", has)
			}
		}
	}
	return own
}

// left are the new tests of which nobody knows yet whether they notice anything.
func (own itsTests) left(tests proof) proof {
	all := slices.DeleteFunc(slices.Clone(tests.all), func(one *newTest) bool { return own.seen[one] })
	if len(all) < len(tests.all) {
		tests.changed = nil // one of them notices the change
	}
	tests.all = all
	return tests
}

// asked runs them before the check, and only them. A red one ends the round, and words say that they are green.
func (own itsTests) asked(ctx context.Context, b box, limit time.Duration, tests proof, run calling) (red *did, words string) {
	is, said := map[*newTest]colour{}, ""
	for _, stack := range Stacks {
		of := slices.DeleteFunc(tests.of(stack), func(one *newTest) bool { return own.here[one] == 0 })
		if len(of) == 0 {
			continue
		}
		maps.Copy(is, tests.ask(ctx, stack, "", of, limit/3, func(args []string) (ending, string, error) {
			e, text, err := run(ctx, stepIts, "the test that was written before the code", args...)
			said += text
			return e, text, err
		}))
	}
	_, _ = b.net()
	green := map[int]bool{}
	for _, one := range tests.all {
		n := own.here[one]
		if n == 0 {
			continue
		}
		if is[one] == isRed {
			_, last := firstError(said)
			words := fmt.Sprintf("The test of ticket #%d is red: %s in %s", n, cutAt(seen(one.name), 80), seen(one.file))
			if why := whyRed(said); why != "" {
				words += ": " + strings.TrimSuffix(why, ".")
			}
			return &did{state: Red, step: stepIts, words: words + ".", first: words, last: last}, ""
		}
		was, known := green[n]
		green[n] = is[one] == isGreen && (was || !known)
	}
	for _, n := range slices.Sorted(maps.Keys(green)) {
		if green[n] {
			words += fmt.Sprintf(" The test of ticket #%d is green.", n)
		}
	}
	return nil, strings.TrimSpace(words)
}

var (
	saidInGo = regexp.MustCompile(`(?m)^\s+(\w\S*_test\.go:\d+: .+)(?:\n {8}.*)*\n\s*--- FAIL: \S`)
	saidInJS = regexp.MustCompile(`"failureMessages":\s*\[\s*("(?:[^"\\]|\\.)+")`)
)

// whyRed is what a test that runs alone has said. go test -v writes that before it says that it is red, and the runners of the web have it in
// their JSON.
func whyRed(said string) string {
	if is := saidInGo.FindStringSubmatch(said); is != nil {
		return seen(is[1])
	}
	if is := saidInJS.FindStringSubmatch(said); is != nil {
		var text string
		if json.Unmarshal([]byte(is[1]), &text) == nil {
			text, _, _ = strings.Cut(text, "\n")
			return seen(text)
		}
	}
	first, _ := firstError(said)
	return first
}

// ─── words ───────────────────────────────────────────────────────

// Test is the test of a ticket that is written before its code, as others see it.
type Test struct {
	By     string // writes it, or has written it. "" while nobody is there for it
	Lead   bool
	State  string // "" while it is written, and then "red", or "none" when the ticket goes on without one
	Why    string // there is none: a sentence
	Branch string
	Commit string
	Beside bool     // the commit has more than the test
	Files  []string // and Names its tests, each with its file
	Names  []string
}

// Written is whether somebody writes it now, and whoever builds waits for that.
func (t Test) Written() bool { return t.State == "" }

// Red is whether it is there.
func (t Test) Red() bool { return t.State == testIsSeen }

func (is testFirst) shown() Test {
	t := Test{By: is.By, Lead: is.Lead, State: is.State, Why: is.Why, Branch: is.Branch, Commit: is.Commit, Beside: is.Beside, Files: slices.Sorted(maps.Keys(is.Files))}
	for _, one := range is.Tests {
		t.Names = append(t.Names, seen(one.Name)+" in "+seen(one.File))
	}
	if len(t.Names) == 0 {
		t.Names = t.Files
	}
	return t
}

// Test is how far the test of a ticket is, false where it has no such step.
func (r *Rounds) Test(repo string, ticket int) (Test, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	is := r.projectLocked(repo).Tests[ticket]
	if is == nil {
		return Test{}, false
	}
	return is.shown(), true
}

var plainName = regexp.MustCompile(`^[\w./@+=-]+$`)

// take is how somebody gets the test into the own folder. Where its branch has nothing else the work goes on there.
func (t Test) take() string {
	if !t.Beside {
		return "git fetch origin && git switch " + t.Branch
	}
	files := slices.Clone(t.Files)
	for i, name := range files {
		if !plainName.MatchString(name) {
			files[i] = "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
		}
	}
	return fmt.Sprintf("git fetch origin %s && git checkout %s -- %s", t.Branch, t.Commit[:min(len(t.Commit), 12)], strings.Join(files, " "))
}

// ForBuilder is what whoever builds the ticket reads of its test, "" when there is nothing to say.
func (t Test) ForBuilder(ticket int) string {
	if !t.Red() {
		return ""
	}
	names := strings.Join(t.Names[:min(len(t.Names), 6)], ", ")
	if n := len(t.Names) - 6; n > 0 {
		names += fmt.Sprintf(" and %d more", n)
	}
	on := ""
	if !t.Beside {
		on = " Go on upon that branch, and push there."
	}
	return fmt.Sprintf("%s has written the test of ticket #%d, and Agenity has seen it red: %s. Begin with it:\n    %s\nMake it green and change nothing in it: each check asks it first.%s "+
		"If it is wrong, push your work all the same and say why with agenity.change_checks.", t.By, ticket, names, t.take(), on)
}

// HowToTest is what whoever writes the test of a ticket reads. It makes no branch in the folder: copies of one clone cannot have the same one, and
// whoever builds the ticket takes that.
func (r *Rounds) HowToTest(repo string, ticket int) string {
	r.mu.Lock()
	p := r.projectLocked(repo)
	from := cmp.Or(p.Main, "main")
	if p.Heads[testBranch(ticket)] != "" { // somebody has begun with it
		from = testBranch(ticket)
	}
	r.mu.Unlock()
	return fmt.Sprintf("You write the test of ticket #%[1]d, and somebody else builds it after you. Write only that test:\n"+
		"1. git fetch origin && git switch --detach origin/%[3]s\n"+
		"2. Write the smallest test that is red now and green as soon as its \"Proven when\" holds, where the tests of this project are. Call what is not there yet as the ticket names it: a test that cannot be built counts as red.\n"+
		"3. Run only that test, and see it red for this reason.\n"+
		"4. Commit it with #%[1]d in the message, then: git push origin HEAD:refs/heads/%[2]s && git switch -\n"+
		"5. End your turn. Agenity looks whether it is red, and you hear it if something is wrong with it.\n"+
		"Change nothing but tests: what else you push is not taken. If only a person can see whether it works, say so with agenity.write_ticket: ticket %[1]d and the comment \"Only by eye: <why>\".",
		ticket, testBranch(ticket), from)
}

// testAgain is for whoever has pushed nothing, or a test that is no good.
func (r *Rounds) testAgain(repo string, ticket int, is testFirst) string {
	on := "Go on in your folder as it is"
	if is.Fails > 0 {
		on = "Go on upon what you have pushed (git fetch origin && git switch --detach origin/" + testBranch(ticket) + ")"
	}
	return fmt.Sprintf("The test of ticket #%d is not there yet. %s %s: write it so that it is red until the ticket is built, run only that test, commit it, then: "+
		"git push origin HEAD:refs/heads/%s && git switch - and end your turn. Without one that is red the ticket goes on without a test.", ticket, is.Why, on, testBranch(ticket))
}
