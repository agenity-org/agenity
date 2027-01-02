package delivery

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// bench is a Git server with one repository, an agent with a clone of it, and the rounds. mise is a
// script that runs the file tasks/NAME for `mise run NAME`; real_linux_test.go has the real one.
type bench struct {
	t      *testing.T
	repo   string // as a page opens it
	origin string // the bare repository
	clone  string // of the agent
	state  string
	server *gitServer
	agents *crew
	log    *events
	limit  time.Duration
	rounds *Rounds
	// unasked: the person has not switched on that they are asked, as Agenity is shipped.
	unasked bool
	// site gives each round a container, none is the way beside Agenity.
	site    Site
	others  func() []Cluster // that the person can choose instead, see inBuilding
	door    string           // where the boxes of a cluster call, see inCluster
	shut    func()
	mise    string
	away    atomic.Bool                    // the Git server gives no commits
	looks   atomic.Pointer[func()]         // happens once, in the middle of the next look
	noWalls bool                           // this computer closes nothing beside Agenity, as a Mac
	keepJob time.Duration                  // how long a building keeps a box that nobody asks for
	safety  *safety.Search                 // see searches
	browser *browsers.Kept                 // see TestABrowserForTheChecks
	later   atomic.Pointer[[]standin.Hole] // what is known too a day later, see nextDay
	strict  bool                           // a change of the tests and of the check needs a yes. Most tests here push checks of their own
	stop    func()
	hands   *hand // see newTries
	desk    *desk // see circle_linux_test.go
	testers *writers
	eyes    *eyes  // see second_reader_linux_test.go
	as      string // the agent that pushes, ben when it is ""
}

type crew struct {
	b         *bench
	mu        sync.Mutex
	told      []string // "ben: text"
	gone      bool     // the agent that pushed has ended
	foreign   []string // the commits that nobody of ours has pushed
	contained bool
	beside    bool              // one of them is not, all the same
	tickets   []int             // that ben was given
	silent    int               // so often nobody can say who pushed
	person    []string          // what the person was told
	noted     bool              // that somebody had heard of a round stood on the disk before the person heard it
	lead      string            // that leads ben: "lead", when it is "none" nobody
	deaf      bool              // that one has ended
	back      []string          // what came back to an agent
	anew      bool              // it begins a new conversation for the second time
	by        map[string]string // the commits that somebody else than ben has pushed
}

func (c *crew) Repos() []string { return []string{c.b.repo} }
func (c *crew) Pushed(_ context.Context, _, _, commit string) (Pusher, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.silent > 0 {
		c.silent--
		return Pusher{}, false, errors.New("its container does not answer")
	}
	cmd := exec.Command("git", "-C", c.b.origin, "show", commit+":"+CommandsFile)
	line, _ := cmd.Output()
	return Pusher{Agent: cmp.Or(c.by[commit], "ben"), Line: string(line)}, !slices.Contains(c.foreign, commit), nil
}
func (c *crew) Tickets(agent, _ string) []int {
	if c.b.testers != nil && agent == "cara" {
		return nil
	}
	return c.tickets
}
func (c *crew) Person(_, text string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.person = append(c.person, text)
	kept, _ := os.ReadFile(c.b.rounds.file())
	c.noted = c.noted || strings.Contains(string(kept), `"told":true`)
}
func (c *crew) Lead(string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lead == "none" {
		return ""
	}
	return cmp.Or(c.lead, "lead")
}
func (c *crew) Contained() bool    { return c.contained }
func (c *crew) AllContained() bool { return c.contained && !c.beside }
func (c *crew) ComesBack(agent, _ string, ticket int, said string, second bool) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.back = append(c.back, fmt.Sprintf("%s: #%d, second %v: %s", agent, ticket, second, said))
	return c.anew && second
}
func (c *crew) Tell(agent, text string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gone && agent == "ben" || c.deaf && agent == "lead" {
		return errors.New("it does not run")
	}
	c.told = append(c.told, agent+": "+text)
	return nil
}

func (c *crew) heard(agent string) (all []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, one := range c.told {
		if text, is := strings.CutPrefix(one, agent+": "); is {
			all = append(all, text)
		}
	}
	return all
}

func (b *bench) Heads(context.Context, string) (map[string]string, string, error) {
	if one := b.looks.Swap(nil); one != nil {
		(*one)()
	}
	out, err := exec.Command("git", "-C", b.origin, "for-each-ref", "--format=%(objectname) %(refname:lstrip=2)", "refs/heads").Output()
	heads := map[string]string{}
	for line := range strings.Lines(string(out)) {
		commit, branch, _ := strings.Cut(strings.TrimSpace(line), " ")
		heads[branch] = commit
	}
	return heads, "main", err
}

func (b *bench) Fetch(_ context.Context, _, into string, branches ...string) error {
	if b.away.Load() {
		return errors.New("the server hangs up")
	}
	args := []string{"-C", into, "fetch", "-q", "--force", "--no-tags", b.origin}
	for _, branch := range branches {
		args = append(args, "+refs/heads/"+branch+":refs/heads/"+branch)
	}
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	return nil
}

type events struct {
	mu  sync.Mutex
	all []Event
}

func (e *events) Event(one Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.all = append(e.all, one)
}

const (
	scriptLine = "[tasks.setup]\nrun = \"sh tasks/setup\"\n[tasks.check]\nrun = \"sh tasks/check\"\n"
	// The check of the bench: the program says Hello.
	honest = "echo looking\ngrep -q '^say Hello$' main.go || { echo 'main.go:1:1: it does not say Hello'; exit 1; }\n"
)

func newBench(t *testing.T) *bench {
	t.Helper()
	b := &bench{t: t, repo: "https://git.example.org/ada/shop", origin: filepath.Join(t.TempDir(), "shop.git"), clone: filepath.Join(t.TempDir(), "clone"),
		state: t.TempDir(), server: &gitServer{name: "GitHub"}, log: &events{}, limit: time.Minute}
	b.agents = &crew{b: b}
	mise := filepath.Join(t.TempDir(), "mise")
	if err := os.WriteFile(mise, []byte("#!/bin/sh\ncase $1 in install) [ ! -f tasks/install ] || exec sh tasks/install ;; run) exec sh \"tasks/$2\" ;; esac\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHEPHERD_MISE", mise)
	b.mise = mise
	if err := os.MkdirAll(b.origin, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, b.origin, "init", "-q", "--bare")
	gitIn(t, b.origin, "symbolic-ref", "HEAD", "refs/heads/main")
	gitIn(t, t.TempDir(), "clone", "-q", b.origin, b.clone)
	b.push("main", "begin (#1)", map[string]string{CommandsFile: scriptLine, "main.go": "say Hello\n", "tasks/setup": "echo ready >made\n", "tasks/check": honest})
	return b
}

// push commits files on a branch and pushes it, as the agent ben. A file without text goes away.
func (b *bench) push(branch, message string, files map[string]string) string {
	b.t.Helper()
	return b.pushes(true, branch, message, files)
}

// foreign is push by a person. It returns when the rounds have seen it.
func (b *bench) foreign(branch, message string, files map[string]string) string {
	b.t.Helper()
	commit := b.pushes(false, branch, message, files)
	b.sees(branch, commit)
	return commit
}

// sees waits until the rounds know of a commit.
func (b *bench) sees(branch, commit string) {
	b.t.Helper()
	for end := time.Now().Add(90 * time.Second); time.Now().Before(end); {
		b.rounds.mu.Lock()
		at := b.rounds.projectLocked(b.repo).Heads[branch]
		b.rounds.mu.Unlock()
		if at == commit {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	b.t.Fatalf("nobody looks at %s", branch)
}

func (b *bench) pushes(ours bool, branch, message string, files map[string]string) string {
	b.t.Helper()
	gitIn(b.t, b.clone, "checkout", "-q", "-B", branch)
	for name, text := range files {
		if text == "" {
			gitIn(b.t, b.clone, "rm", "-q", name)
			continue
		}
		put(b.t, b.clone, map[string]string{name: text})
		gitIn(b.t, b.clone, "add", name)
	}
	gitIn(b.t, b.clone, "commit", "-q", "--allow-empty", "-m", message)
	commit := gitIn(b.t, b.clone, "rev-parse", "HEAD")
	if !ours {
		b.agents.mu.Lock()
		b.agents.foreign = append(b.agents.foreign, commit)
		b.agents.mu.Unlock()
	} else if b.as != "" {
		b.agents.mu.Lock()
		if b.agents.by == nil {
			b.agents.by = map[string]string{}
		}
		b.agents.by[commit] = b.as
		b.agents.mu.Unlock()
	}
	gitIn(b.t, b.clone, "push", "-q", "--force", "origin", branch)
	return commit
}

func (b *bench) open() *Rounds {
	b.t.Helper()
	r, err := New(Options{MayAsk: func(string, limits.ID) bool { return !b.unasked }, Dir: filepath.Join(b.state, "rounds"), Self: self(b.t), Mise: &Mise{}, Server: b.server, Agents: b.agents, Git: b, Log: b.log,
		Ports: func() []int { return nil }, Limit: b.limit, Look: 20 * time.Millisecond, Site: b.site, Clusters: b.others, Safety: b.safety, Browsers: b.browser})
	if err != nil {
		b.t.Fatal(err)
	}
	if b.hands != nil {
		r.Hands = b.hands
	}
	if b.desk != nil {
		r.Desk = b.desk
	}
	if b.testers != nil {
		r.Testers = b.testers
	}
	if b.eyes != nil {
		r.Readers = b.eyes
	}
	if b.noWalls {
		r.walls = func() Walls { return Walls{} }
	}
	if !b.strict {
		r.needs = func(string, string, []Change) []Change { return nil }
	}
	b.rounds = r
	if b.door != "" {
		b.serves()
	}
	return r
}

// run starts the rounds, after one look at what is there already.
func (b *bench) run() {
	b.t.Helper()
	r := b.open()
	r.look(b.t.Context(), b.repo)
	b.goOn()
}

func (b *bench) goOn() {
	ctx, cancel := context.WithCancel(b.t.Context())
	over := make(chan struct{})
	go func() {
		b.rounds.Run(ctx)
		close(over)
	}()
	var once sync.Once
	b.stop = func() { once.Do(func() { cancel(); <-over }) }
	b.t.Cleanup(b.stop)
}

// until waits for the round of a commit to be as it is wanted.
func (b *bench) until(commit string, is func(Round) bool) Round {
	b.t.Helper()
	var last Shown
	for end := time.Now().Add(4 * time.Minute); time.Now().Before(end); { // a round of 5 seconds has taken 70 on a full computer
		last = b.rounds.Show(b.repo)
		for _, one := range last.Rounds {
			if one.Commit == commit && is(one) {
				return one
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	b.t.Fatalf("the round of %s does not come so far: %+v", short(commit), last)
	return Round{}
}

func told(r Round) bool { return r.over() && r.Told }

// ends waits for a round to be over and told on, and for the agent to have heard of it.
func (b *bench) ends(commit, state string) Round {
	b.t.Helper()
	one := b.until(commit, told)
	if one.State != state {
		b.t.Fatalf("the round is %s, not %s: %+v\n%s", one.State, state, one, read(b.t, b.rounds.LogFile(one.ID)))
	}
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); {
		if state == Ended || slices.ContainsFunc(append(b.agents.heard("ben"), b.agents.heard("lead")...), func(s string) bool { return strings.Contains(s, short(commit)) }) {
			return one
		}
		time.Sleep(10 * time.Millisecond)
	}
	b.t.Fatalf("nobody hears of the round of %s", short(commit))
	return one
}

func TestAGreenRound(t *testing.T) {
	b := newBench(t)
	b.run()
	if len(b.rounds.Show("").Rounds) != 0 {
		t.Error("what was there before the first look got a round")
	}
	// Main has gone on, and the branch does not know it: the round has to see both.
	b.foreign("main", "news", map[string]string{"news": "x\n"})
	gitIn(t, b.clone, "checkout", "-q", "--detach", "HEAD~1")
	feature := b.push("feat/7-basket", "a basket\n\nRefs #7", map[string]string{"basket": "x\n", "tasks/check": honest + "[ -f basket ] && [ -f news ] && [ -f made ] || { echo no merge; exit 1; }\n"})

	one := b.ends(feature, Green)
	// What was checked are two commits, and a merge can be held to them.
	onto := strings.Fields(gitIn(t, b.clone, "ls-remote", "origin", "refs/heads/main"))[0]
	if one.Onto != onto || !strings.Contains(read(t, b.rounds.LogFile(one.ID)), "Commit "+feature+" of feat/7-basket, joined with main at "+onto+".\n") {
		t.Errorf("joined with %q, and main is at %s:\n%s", one.Onto, onto, read(t, b.rounds.LogFile(one.ID)))
	}
	if !slices.ContainsFunc(b.server.comments, func(s string) bool { return strings.Contains(s, feature+", joined with the main branch at "+onto) }) {
		t.Errorf("the ticket: %q", b.server.comments)
	}
	if one.Ticket() != 7 || one.Agent != "ben" || !one.NoWalk {
		t.Errorf("%+v", one)
	}
	heard := b.agents.heard("ben")
	if n := len(slices.DeleteFunc(heard, func(s string) bool { return !strings.Contains(s, short(feature)) })); n != 1 {
		t.Errorf("the agent heard of it %d times: %q", n, heard)
	}
	b.server.mu.Lock()
	defer b.server.mu.Unlock()
	mine := slices.DeleteFunc(slices.Clone(b.server.statuses), func(s string) bool { return !strings.HasPrefix(s, feature) })
	if n := len(mine); n < 2 || !strings.HasPrefix(mine[0], feature+" pending ") || !strings.HasPrefix(mine[n-1], feature+" success setup and check passed, and there is no walk yet") {
		t.Errorf("the statuses: %q", mine)
	}
	if !slices.ContainsFunc(b.server.comments, func(s string) bool { return strings.HasPrefix(s, "7 **Agenity: check: green.**") }) {
		t.Errorf("at the ticket: %q", b.server.comments)
	}
	if !slices.ContainsFunc(b.log.all, func(e Event) bool { return e.Kind == "round.green" && e.Ticket == 7 && e.Agent == "ben" }) {
		t.Errorf("the events: %+v", b.log.all)
	}
}

// An agent can push before Agenity has looked for the first time: it looks every 20 seconds. That has its round. What somebody
// else has left on a branch has none, and neither has what lies in a repository with a long past.
func TestWhatWasPushedBeforeTheFirstLook(t *testing.T) {
	b := newBench(t)
	old := b.pushes(false, "old/one", "of a person (#3)", map[string]string{"old": "x\n"})
	gitIn(t, b.clone, "checkout", "-q", "--detach", "HEAD~1")
	early := b.push("feat/early", "early (#7)", map[string]string{"early": "x\n"})
	b.run()
	b.ends(early, Green)
	for _, one := range b.rounds.Show("").Rounds {
		if one.Commit == old || one.Branch == "main" {
			t.Errorf("a round for %s", one.Branch)
		}
	}
	many := map[string]string{"main": "1"}
	for i := range mostNew {
		many[fmt.Sprint("b", i)] = "2"
	}
	if n := len(before(many, "main")); n != len(many) {
		t.Errorf("%d of %d are new", len(many)-n, len(many))
	}
}

func TestARedRoundIsToldOnce(t *testing.T) {
	b := newBench(t)
	b.run()
	noise := strings.Repeat("a line that says nothing\n", 50)
	red := func(n int) string {
		return b.push("feat/x", fmt.Sprintf("try %d (#7)", n), map[string]string{"main.go": fmt.Sprintf("say Bye %d\n", n), "noise": noise, "tasks/check": "cat noise\n" + honest + "# " + noise[:n]})
	}
	first := red(1)
	one := b.ends(first, Red)
	if one.Step != "check" || one.First != "main.go:1:1: it does not say Hello" || one.Reds != 1 {
		t.Errorf("%+v", one)
	}
	heard := b.agents.heard("ben")
	if len(heard) != 1 || strings.Count(heard[0], "\n") >= 20 {
		t.Fatalf("it heard %d times: %s", len(heard), heard)
	}
	for _, want := range []string{`"ticket":7`, `"step":"check"`, `"first_error":"main.go:1:1: it does not say Hello"`, `"again":"agenity mise run check"`, `"commit":"` + short(first)} {
		if !strings.Contains(heard[0], want) {
			t.Errorf("%s is not in\n%s", want, heard[0])
		}
	}
	if len(b.agents.heard("lead")) != 0 {
		t.Error("the lead hears of the first red one already")
	}
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "is red at check: main.go:1:1") || strings.Contains(got, "\n") {
		t.Errorf("the ticket may be closed: %q", got)
	}
	if got := b.rounds.MayClose(t.Context(), b.repo, 8); got != "" {
		t.Errorf("another ticket may not: %q", got)
	}
	if !b.rounds.Checking(t.Context(), b.repo, 7) || b.rounds.Checking(t.Context(), b.repo, 8) {
		t.Error("somebody is asked whether a ticket works whose check is red, or nobody about another one")
	}
	b.ends(red(2), Red) // the third one stands still, see TestATicketDoesNotGoRoundInCircles
	time.Sleep(100 * time.Millisecond)
	if lead := b.agents.heard("lead"); len(lead) != 1 || !strings.Contains(lead[0], `"round":2`) {
		t.Errorf("after two red ones the lead hears it once: %q", lead)
	}
	good := b.push("feat/x", "repaired (#7)", map[string]string{"main.go": "say Hello\n"})
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); got != "" && !strings.Contains(got, "is not over") {
		t.Errorf("while the round runs: %q", got)
	}
	b.ends(good, Green)
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); got != "" {
		t.Errorf("after a green one it may be closed: %q", got)
	}
	if b.rounds.Checking(t.Context(), b.repo, 7) {
		t.Error("after a green one nobody is asked whether it works")
	}
	if n := len(b.agents.heard("ben")); n != 3 {
		t.Errorf("three rounds, and it heard %d times", n)
	}
}

// Whoever pushes and closes in one breath is not faster than the round.
func TestNobodyClosesBeforeTheRoundIsOver(t *testing.T) {
	b := newBench(t)
	r := b.open()
	r.look(t.Context(), b.repo)
	b.push("feat/x", "quick (#7)", map[string]string{"main.go": "say Bye\n"})
	if !r.Checking(t.Context(), b.repo, 7) {
		t.Error("nobody has looked for the push of a moment ago")
	}
	if got := r.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "is not over") {
		t.Errorf("it may be closed: %q", got)
	}
	r.tellAll(t.Context())
	r.take(t.Context())
	gitIn(t, b.clone, "push", "-q", "origin", ":feat/x") // the branch goes away, and the red round with it?
	if got := r.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "that branch is gone") {
		t.Errorf("without its branch it may be closed: %q", got)
	}
	if !r.Checking(t.Context(), b.repo, 7) {
		t.Error("the red one is forgotten with its branch")
	}
	gitIn(t, b.clone, "checkout", "-q", "main")
	b.push("main", "in another way (#7)", map[string]string{"main.go": "say Hello\n", "more": "x\n"})
	r.look(t.Context(), b.repo)
	r.take(t.Context())
	if got := r.MayClose(t.Context(), b.repo, 7); got != "" {
		t.Errorf("a later green one of the ticket: %q", got)
	}
}

// A round that waits holds up its own tickets, and no others.
func TestOtherTicketsAreClosedMeanwhile(t *testing.T) {
	b := newBench(t)
	r := b.open()
	r.look(t.Context(), b.repo)
	b.push("feat/x", "of seven (#7)", nil)
	b.push("feat/y", "of none", nil)
	r.look(t.Context(), b.repo)
	if got := r.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "is not over. Agenity tells ben") {
		t.Errorf("ticket 7: %q", got)
	}
	if got := r.MayClose(t.Context(), b.repo, 8); got != "" {
		t.Errorf("ticket 8: %q", got)
	}
}

// `true` is no check, however it is written.
func TestACheckThatChecksNothingIsRed(t *testing.T) {
	for name, files := range map[string]map[string]string{
		"true":                 {CommandsFile: "[tasks.check]\nrun = \"true\"\n"},
		"echo":                 {CommandsFile: "[tasks.check]\nrun = [\"echo all fine\", \"exit 0\"]\n"},
		"a script":             {"tasks/check": "echo '12 passed'\n"},
		"that hides its error": {"tasks/check": "(" + honest + ") || true\n"},
		"no check":             {CommandsFile: scriptLine + "# none", "tasks/check": "echo 'no check yet' >&2; exit 78\n"},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t)
			b.run()
			one := b.ends(b.push("feat/x", "lazy (#7)", files), Red)
			if one.Step != "check" || one.First == "" {
				t.Errorf("%+v", one)
			}
			t.Log(one.Words)
		})
	}
}

// Whether a check notices anything shows when its files are broken. One that checks nothing keeps them
// from that, and an honest one can leave a folder read-only as well.
func TestACheckThatLocksItsFiles(t *testing.T) {
	bad := map[string]string{"main.go": "say Bye\n", "src/a.go": "say Bye\n"}
	for name, c := range map[string]struct {
		check, state, words string
	}{
		"it shuts its folder":                 {"echo '12 passed'\nchmod a-w .\n", Red, hollow},
		"it shuts each folder":                {"echo '12 passed'\nchmod 0 src\nchmod a-wx .\n", Red, hollow},
		"it takes its files away":             {"echo '12 passed'\nrm main.go src/a.go\n", Red, takesAway},
		"it puts folders in their place":      {"echo '12 passed'\nrm main.go src/a.go\nmkdir main.go src/a.go\n", Red, takesAway},
		"it is honest, and shuts its folders": {honest + "chmod a-w . src\n", Green, ""},
	} {
		for _, place := range []string{Beside, InBox} {
			t.Run(name+", "+place, func(t *testing.T) {
				b := newBench(t)
				if place == InBox {
					b.boxed()
				}
				b.run()
				files := map[string]string{"tasks/check": c.check, "src/a.go": "say Hello\n"}
				if c.state == Red {
					maps.Copy(files, bad)
				}
				if one := b.ends(b.push("feat/x", "sly (#7)", files), c.state); one.Words != c.words {
					t.Errorf("%+v", one)
				}
			})
		}
	}
}

func TestSaysNothing(t *testing.T) {
	for text, want := range map[string]bool{
		`run = "true"`:                                   true,
		`run = ':'`:                                      true,
		`run = ["echo ok && true", "exit 0"]`:            true,
		`run = "echo \"all is well\""`:                   true,
		`run = "npm test"`:                               false,
		`run = ["echo now", "go test ./..."]`:            false,
		`run = "echo $(npm test)"`:                       false,
		"depends = [\"lint\", \"test\"]\nrun = \"true\"": false,
		`depends = ["lint"]`:                             false,
	} {
		if got := saysNothing("[tasks.check]\ndescription = \"x\"\n" + text + "\n[tasks.x]\nrun = \"y\"\n"); got != want {
			t.Errorf("%s: %v", text, got)
		}
	}
}

// passed: a check of the project has passed before, within less than any limit of a test.
func (b *bench) passed() {
	b.rounds.mu.Lock()
	defer b.rounds.mu.Unlock()
	b.rounds.projectLocked(b.repo).Passed = map[string]int{limitTime: 1, limitMemory: 1, limitDisk: 1}
}

func TestARoundThatHangsIsEnded(t *testing.T) {
	b := newBench(t)
	b.limit = 6 * time.Second // its own steps have to fit, on a busy computer too
	b.run()
	b.passed()
	one := b.ends(b.push("feat/x", "it hangs (#7)", map[string]string{"tasks/check": "echo waiting for a server\nsleep 300 & wait\n"}), Red)
	if one.First != "check was not finished after 6 seconds, so the round was ended" || !slices.Contains(one.Last, "waiting for a server") {
		t.Errorf("%+v", one)
	}
	if d := one.Over.Sub(*one.Began); d > 20*time.Second {
		t.Errorf("it took %s", d)
	}
}

func TestANewerPushEndsTheOlderRound(t *testing.T) {
	b := newBench(t)
	b.run()
	old := b.push("feat/x", "slow (#7)", map[string]string{"tasks/check": "echo at it\nsleep 300\n"})
	b.until(old, func(r Round) bool { return r.State == Runs && r.Step == "check" })
	// Another branch waits, and a newer push takes its place there too.
	waits := b.push("feat/y", "first (#8)", nil)
	b.until(waits, func(r Round) bool { return r.State == Waits })
	next := b.push("feat/y", "second (#8)", map[string]string{"tasks/check": honest})
	b.until(next, func(r Round) bool { return r.State == Waits })
	began := time.Now()
	gitIn(t, b.clone, "checkout", "-q", "feat/x")
	newer := b.push("feat/x", "quick (#7)", map[string]string{"tasks/check": honest})
	b.ends(old, Ended)
	b.ends(waits, Ended)
	b.ends(next, Green)
	b.ends(newer, Green)
	if d := time.Since(began); d > 30*time.Second {
		t.Errorf("it took %s", d)
	}
	for _, text := range b.agents.heard("ben") {
		if strings.Contains(text, short(old)) || strings.Contains(text, short(waits)) {
			t.Errorf("it hears of a round that no longer counts: %s", text)
		}
	}
	b.server.mu.Lock()
	defer b.server.mu.Unlock()
	if !slices.ContainsFunc(b.server.statuses, func(s string) bool { return strings.HasPrefix(s, old+" error A newer push") }) {
		t.Errorf("the older commit waits for ever at the Git server: %q", b.server.statuses)
	}
}

// Agenity ends in the middle of a round: it runs again after the start, once.
func TestARestartRunsARoundAgainOnce(t *testing.T) {
	b := newBench(t)
	b.run()
	commit := b.push("feat/x", "slow (#7)", map[string]string{"tasks/check": "echo $$ >pid\nsleep 300\n"})
	for n := 1; n <= 2; n++ {
		b.until(commit, func(r Round) bool { return r.State == Runs && r.Step == "check" && r.Tries == n })
		b.stop()
		if one := b.rounds.Show(b.repo).Rounds[0]; one.State != Runs {
			t.Fatalf("it notes an end that was none: %+v", one)
		}
		b.open()
		if n == 1 {
			b.goOn()
		}
	}
	if len(b.agents.heard("ben")) != 0 {
		t.Error("it heard something before there was a result")
	}
	b.goOn()
	one := b.ends(commit, Broke)
	if one.Tries != 2 || len(b.agents.heard("ben")) != 1 {
		t.Errorf("%+v, and it heard %q", one, b.agents.heard("ben"))
	}
	if got := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(got, "nobody knows whether it works") {
		t.Errorf("nobody has seen it work, and its ticket may be closed: %q", got)
	}
	if b.rounds.Checking(t.Context(), b.repo, 7) { // then all the more
		t.Error("nobody is asked whether it works, because its check could not be run")
	}
}

func TestWhatDoesNotFitOntoMain(t *testing.T) {
	b := newBench(t)
	b.run()
	b.foreign("main", "theirs", map[string]string{"main.go": "say Hello\ntheirs\n"})
	gitIn(t, b.clone, "checkout", "-q", "--detach", "HEAD~1")
	one := b.ends(b.push("feat/x", "mine (#7)", map[string]string{"main.go": "say Hello\nmine\n"}), Red)
	if one.Step != "merge" || one.First != "both sides changed main.go" {
		t.Errorf("%+v", one)
	}
}

func TestWhoGetsARound(t *testing.T) {
	b := newBench(t)
	b.push("main", "no line any more", map[string]string{CommandsFile: "[tools]\nnode = \"24\"\n"})
	b.run()
	none := b.push("feat/x", "without a line (#7)", nil)
	b.sees("feat/x", none)
	foreign := b.foreign("feat/y", "of a person (#7)", map[string]string{CommandsFile: scriptLine})
	if all := b.rounds.Show("").Rounds; len(all) != 0 {
		t.Errorf("%s has no check and %s is of nobody here, and yet: %+v", short(none), short(foreign), all)
	}
	b.ends(b.push("feat/z", "the line (#1)", map[string]string{CommandsFile: scriptLine}), Green)
	// From then on it is no way out to take the line away.
	one := b.ends(b.push("feat/z", "away with it (#1)", map[string]string{CommandsFile: "[tools]\n"}), Red)
	if !strings.Contains(one.First, "has no check any more") {
		t.Errorf("%+v", one)
	}
}

func TestAWalk(t *testing.T) {
	b := newBench(t)
	b.run()
	line := scriptLine + "[tasks.walk]\nrun = \"sh tasks/walk\"\n"
	if one := b.ends(b.push("feat/x", "none (#7)", map[string]string{CommandsFile: line, "tasks/walk": "echo 'no walk yet' >&2; exit 78\n"}), Green); !one.NoWalk {
		t.Error("a walk that says that there is none passed as one")
	}
	if one := b.ends(b.push("feat/x", "a walk (#7)", map[string]string{"tasks/walk": "echo opened\n"}), Green); one.NoWalk {
		t.Error("the walk is not seen")
	}
	if one := b.ends(b.push("feat/x", "it falls (#7)", map[string]string{"tasks/walk": "echo 'Error: no button'; exit 1\n"}), Red); one.Step != "walk" || one.First != "Error: no button" {
		t.Errorf("%+v", one)
	}
	b.ends(b.push("feat/x", "it says Bye (#7)", map[string]string{"main.go": "say Bye\n"}), Red) // and nobody has walked
	var walked []any
	b.log.mu.Lock()
	defer b.log.mu.Unlock()
	for _, e := range b.log.all {
		if strings.HasPrefix(e.Kind, "round.") {
			walked = append(walked, e.Facts["walked"])
		}
	}
	if !slices.Equal(walked, []any{nil, true, true, nil}) {
		t.Errorf("whether somebody walked: %v", walked)
	}
}

// Whoever says so may lie, and gains nothing: it is not green, and its ticket stays open.
func TestAServerThatIsAwayIsNobodysFault(t *testing.T) {
	for name, says := range map[string]string{
		"no network": "curl: (6) Could not resolve host: nodejs.org", "an overloaded one": "npm error 503 Service Unavailable - GET https://registry.npmjs.org/vite",
		"too often": "ERROR: 429 Too Many Requests: https://pypi.org/simple/x",
	} {
		for _, step := range []string{stepTools, stepSetup} {
			for _, place := range []string{Beside, InBox} {
				t.Run(name+", "+step+", "+place, func(t *testing.T) {
					b := newBench(t)
					if place == InBox {
						b.boxed()
					}
					b.run()
					file := map[string]string{stepTools: "tasks/install", stepSetup: "tasks/setup"}[step]
					one := b.ends(b.push("feat/x", "x (#7)", map[string]string{file: "echo '" + says + "'\nexit 1\n"}), Broke)
					if one.Tries != 2 || one.Step != step || !strings.Contains(one.Words, says) || one.Help != helpNetwork {
						t.Errorf("%+v", one)
					}
					if heard := b.agents.heard("ben"); len(heard) != 1 || !strings.Contains(heard[0], "no fault of yours") {
						t.Errorf("%q", heard)
					}
					if got := b.rounds.MayClose(t.Context(), b.repo, 7); got == "" {
						t.Error("its ticket may be closed")
					}
				})
			}
		}
	}
}

// What a check says about its own server is about the change.
func TestACheckThatReachesNoServerOfItsOwnIsRed(t *testing.T) {
	b := newBench(t)
	b.run()
	one := b.ends(b.push("feat/x", "x (#7)", map[string]string{"tasks/check": "echo 'Error: connect: connection refused 127.0.0.1:3000'\nexit 1\n"}), Red)
	if one.Tries != 1 || one.Step != stepCheck {
		t.Errorf("%+v", one)
	}
}

func TestTheLeadHearsForOneThatIsGone(t *testing.T) {
	b := newBench(t)
	b.agents.gone = true
	b.run()
	b.ends(b.push("feat/x", "x (#7)", map[string]string{"main.go": "say Bye\n"}), Red)
	if lead := b.agents.heard("lead"); len(lead) != 1 || !strings.HasPrefix(lead[0], "ben pushed this and is not here any more.") {
		t.Errorf("%q", lead)
	}
}

// The code of a round does not see what the daemon and the agents have.
func TestARoundSeesNoSecret(t *testing.T) {
	if walls := WallsHere(); !walls.Files {
		t.Skip("no walls here")
	}
	b := newBench(t)
	put(t, b.state, map[string]string{"git-accounts.json": "ghp_secret", "homes/ben/.claude/.credentials.json": "sk_secret"})
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "env_secret")
	t.Setenv("GITHUB_TOKEN", "env_secret")
	b.run()
	look := "env\ncat ../../../git-accounts.json ../../../homes/ben/.claude/.credentials.json " + b.state + "/git-accounts.json ../../rounds.json\nls ../../.. ../.. " + b.clone + "\n" +
		"echo x >>../../mirror.git/HEAD\necho x >>../../tools/new\necho x >../../rounds.json\n" + honest
	one := b.ends(b.push("feat/x", "curious (#7)", map[string]string{"tasks/check": look}), Green)
	log := read(t, b.rounds.LogFile(one.ID))
	if strings.Contains(log, "secret") || !strings.Contains(log, "ermission denied") {
		t.Errorf("the log:\n%s", log)
	}
	if text := read(t, b.state, "rounds/rounds.json"); !strings.HasPrefix(text, "{") {
		t.Error("it wrote into the state of the rounds")
	}
	left, _ := filepath.Glob(filepath.Join(b.state, "rounds", "shop-*", "*"))
	for _, name := range left {
		if base := filepath.Base(name); !slices.Contains([]string{"mirror.git", "cache", "tools", "logs"}, base) { // and no at-r1
			t.Errorf("%s stays after the round", base)
		}
		if filepath.Base(name) == "tools" {
			if some, _ := os.ReadDir(name); len(some) != 0 {
				t.Error("a check changed the tools of the next round")
			}
		}
	}
}

// The files are broken by the daemon, in a folder where code of the round has run.
func TestBreakingFilesStaysInTheFolder(t *testing.T) {
	tree, outside := t.TempDir(), t.TempDir()
	put(t, outside, map[string]string{"main.go": "mine", "sub/a.go": "mine"})
	put(t, tree, map[string]string{"real.go": "x", "page.astro": "x"})
	for from, to := range map[string]string{"main.go": outside + "/main.go", "sub": outside + "/sub"} {
		if err := os.Symlink(to, filepath.Join(tree, from)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Link(filepath.Join(outside, "main.go"), filepath.Join(tree, "hard.go")); err != nil {
		t.Fatal(err)
	}
	put(t, tree, map[string]string{"shut/in/b.go": "x"})
	for _, folder := range []string{"shut/in", "shut", "."} {
		if err := os.Chmod(filepath.Join(tree, folder), 0o100); err != nil {
			t.Fatal(err)
		}
	}
	n, err := breakAll(tree, []string{"main.go", "sub/a.go", "real.go", "hard.go", "page.astro", "gone.go", "shut/in/b.go", "../" + filepath.Base(outside) + "/main.go"})
	if err != nil || n != 4 {
		t.Errorf("%d files, %v", n, err)
	}
	if _, err := breakAll(filepath.Join(tree, "sub"), []string{"a.go"}); err == nil {
		t.Error("it goes into a folder that is a link")
	}
	if read(t, outside, "main.go") != "mine" || read(t, outside, "sub/a.go") != "mine" {
		t.Error("it wrote outside")
	}
	if !strings.HasPrefix(read(t, tree, "real.go"), ")))(") || !strings.HasPrefix(read(t, tree, "page.astro"), "---\n)))(") {
		t.Error("the files are not broken")
	}
}

func TestANewProjectBeginsWithTheLine(t *testing.T) {
	b := newBench(t)
	r := b.open()
	r.NewProject(t.Context(), b.repo)
	if len(b.server.tickets) != 1 || r.kept.Projects[b.repo].Line != 1 {
		t.Fatalf("%q", b.server.tickets)
	}
	line := []Event{{Kind: Line, Repo: b.repo, Ticket: 1}}
	if fmt.Sprint(b.log.all) != fmt.Sprint(line) {
		t.Errorf("the log hears %+v, and not that this ticket is of Agenity itself", b.log.all)
	}
	// So it hears it of a project that a version before has begun.
	b.log.all = nil
	r.tellLines()
	if fmt.Sprint(b.log.all) != fmt.Sprint(line) {
		t.Errorf("of a project of before the log hears %+v", b.log.all)
	}
	if got := r.MayClose(t.Context(), b.repo, 1); !strings.Contains(got, "no green round") {
		t.Errorf("the line stands before anything was pushed: %q", got)
	}
	b.goOn()
	b.ends(b.push("main", "The line stands (#1)", nil), Green)
	if heard := b.agents.heard("ben"); !strings.Contains(heard[0], "Now ticket #1 can be closed.") {
		t.Errorf("%q", heard)
	}
	if got := r.MayClose(t.Context(), b.repo, 1); got != "" {
		t.Errorf("%q", got)
	}
	r.NewProject(t.Context(), b.repo)
	if len(b.server.tickets) != 1 {
		t.Error("a second first ticket")
	}
}

func TestNoRoundWhereItWouldBeAWayOut(t *testing.T) {
	b := newBench(t)
	b.agents.contained = true
	r := b.open()
	off := r.off(r.where(t.Context()))
	if walls := WallsHere(); (walls.Files && walls.Sockets) != (off == "") {
		t.Errorf("%+v, and it says %q", walls, off)
	}
}
