package delivery

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// eyes stands in for the rules of a project and for the agents that can read.
type eyes struct {
	mu     sync.Mutex
	labels map[int]string // the label of a ticket that is in the list
	path   string         // the folder that is in the other one
	wrote  []string       // the log knows that they have worked at the ticket
	idle   []string       // in their order
	busy   bool           // there are others
	person bool           // by the rules a person reads
	over   bool           // the turn of the one that reads is over
	gone   bool           // it does not work any more
	alone  bool           // nobody leads
	full   bool           // nobody can be started
	looked int            // so often somebody wanted the files
	does   []string       // what they were let do
}

func (e *eyes) note(format string, all ...any) { e.does = append(e.does, fmt.Sprintf(format, all...)) }

func (e *eyes) Costly(_, _ string, tickets []int, files func() []string) string {
	e.mu.Lock()
	defer e.mu.Unlock()
	for _, n := range tickets {
		if label := e.labels[n]; label != "" {
			return "it has the label “" + label + "”"
		}
	}
	if e.path == "" {
		return ""
	}
	e.looked++
	for _, name := range files() {
		if strings.HasPrefix(name, e.path) {
			return "it changes " + name
		}
	}
	return ""
}

func (e *eyes) HasWritten(name, _ string, _ []int, pushed []Pushed) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return slices.Contains(e.wrote, name) || slices.ContainsFunc(pushed, func(p Pushed) bool { return p.Agent == name })
}

func (e *eyes) Lead(string) string {
	if e.alone {
		return ""
	}
	return "lead"
}

func (e *eyes) WhoReads(_, _, _ string, not func(string) bool) (string, bool, bool) {
	e.mu.Lock()
	idle := slices.Clone(e.idle)
	e.mu.Unlock()
	for _, one := range idle {
		if !not(one) {
			return one, false, false
		}
	}
	return "", e.busy, e.person
}

func (e *eyes) MayRead(name, _, _ string, _ int, _ time.Time) (may, started bool) {
	return name == "dora", name == "dora"
}

func (e *eyes) Reads(name, _ string, ticket int, _ string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.note("%s reads #%d", name, ticket)
	return true
}

func (e *eyes) HowReads(string, string, int) (works, over bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return !e.gone, e.over
}

func (e *eyes) EndsRead(name, _ string, ticket int, started bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if started {
		e.note("%s ends", name)
		return
	}
	e.note("%s is done with #%d", name, ticket)
}

func (e *eyes) Starts(_, agent string, ticket int, _ string) (string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.full {
		e.note("nobody can be started")
		return "", errors.New("the project has all its helpers")
	}
	e.note("nora is started for #%d of %s", ticket, agent)
	return "nora", nil
}

func (e *eyes) NobodyReads(_ string, is Reading, why string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.note("the person reads that nobody can read %s: %s", is.Branch, why)
}

func (e *eyes) AsksPerson(_ string, is Reading) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.note("the person is asked about %s", is.Branch)
}

func (e *eyes) TakesBack(_, branch, _ string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.note("the person is not asked any more about %s", branch)
}

func (e *eyes) did() string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return strings.Join(e.does, "; ")
}

func (e *eyes) is(do func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	do()
}

// readers is a bench with a main branch that was looked at. Nobody runs a round: checked says how one ends.
func readers(t *testing.T, e *eyes) *bench {
	b := newBench(t)
	b.desk, b.eyes = newDesk(), e
	b.agents.tickets = []int{12}
	r := b.open()
	r.look(t.Context(), b.repo)
	return b
}

// checked sees a push and ends its round.
func (b *bench) checked(commit, state string) Round {
	b.t.Helper()
	r := b.rounds
	r.look(b.t.Context(), b.repo)
	r.mu.Lock()
	at := slices.IndexFunc(r.kept.Rounds, func(one *Round) bool { return one.Commit == commit })
	if at < 0 || r.kept.Rounds[at].over() {
		r.mu.Unlock()
		b.t.Fatalf("the push %s has no round", short(commit))
	}
	one := r.kept.Rounds[at]
	one.Step, one.First = "check", "no"
	r.overLocked(one, state, "")
	r.mu.Unlock()
	r.tellAll(b.t.Context())
	r.readsGoOn(b.t.Context())
	return *one
}

func (b *bench) readOn() { b.rounds.readsGoOn(b.t.Context()) }

// person is a push of somebody who is no agent.
func (b *bench) person(branch, message string, files map[string]string) {
	b.t.Helper()
	b.pushes(false, branch, message, files)
	b.rounds.look(b.t.Context(), b.repo)
}

// status is the last one at a commit.
func (b *bench) status(commit string) string {
	b.server.mu.Lock()
	defer b.server.mu.Unlock()
	for _, one := range slices.Backward(b.server.statuses) {
		if text, is := strings.CutPrefix(one, commit+" "); is {
			return text
		}
	}
	return ""
}

func (b *bench) logged(kind string) (all []Event) {
	b.log.mu.Lock()
	defer b.log.mu.Unlock()
	for _, one := range b.log.all {
		if one.Kind == kind {
			all = append(all, one)
		}
	}
	return all
}

// reads gives an agent what it has to read.
func (b *bench) reads(name string) string {
	b.t.Helper()
	text, _, err := b.rounds.ToRead(b.t.Context(), b.repo, 12, "", Reader{Name: name}, "")
	if err != nil {
		return err.Error()
	}
	return text
}

func (b *bench) says(name string, points ...Point) string {
	b.t.Helper()
	text, err := b.rounds.HasRead(b.t.Context(), b.repo, 12, "", Reader{Name: name}, "", len(points) == 0, points)
	if err != nil {
		return err.Error()
	}
	return text
}

var wrongThere = Point{File: "auth/login.go", Line: 2, What: "It lets everybody in."}

// Most tickets need none: then nothing is otherwise than without all this.
func TestATicketThatNeedsNoSecondReader(t *testing.T) {
	for name, e := range map[string]*eyes{
		"nobody can":             nil,
		"both lists are empty":   {idle: []string{"cara"}},
		"no list names it":       {idle: []string{"cara"}, labels: map[int]string{7: "security"}, path: "auth/"},
		"a person has said so":   {idle: []string{"cara"}, labels: map[int]string{12: "security"}},
		"only the main branch":   {idle: []string{"cara"}, path: "basket"},
		"what was merged before": {idle: []string{"cara"}, labels: map[int]string{12: "security"}},
	} {
		t.Run(name, func(t *testing.T) {
			b := readers(t, e)
			branch := "feat/x"
			switch name {
			case "a person has said so":
				no := false
				if err := b.rounds.NeedsReader(t.Context(), b.repo, 12, "ada", &no); err != nil {
					t.Fatal(err)
				}
			case "only the main branch":
				branch = "main"
			}
			files := map[string]string{"basket": "x\n"}
			if name == "what was merged before" {
				files = nil // the branch has nothing that main has not
			}
			commit := b.push(branch, "a basket (#12)", files)
			b.checked(commit, Green)
			b.readOn()
			if got := b.status(commit); !strings.HasPrefix(got, "success ") {
				t.Errorf("the commit says %q", got)
			}
			if got := b.agents.heard("ben"); len(got) != 1 || strings.Contains(got[0], "second") {
				t.Errorf("ben hears %q", got)
			}
			if got := b.rounds.MayMerge(t.Context(), b.repo, branch, commit); got != "" {
				t.Errorf("the merge waits: %s", got)
			}
			if got := b.rounds.MayClose(t.Context(), b.repo, 12); got != "" {
				t.Errorf("the ticket waits: %s", got)
			}
			if len(b.server.comments) != 1 || len(b.server.statuses) != 2 || len(b.agents.told) != 1 || len(b.log.all) != 1 {
				t.Errorf("there is more than without a second reader: %q, %q, %q, %+v", b.server.comments, b.server.statuses, b.agents.told, b.log.all)
			}
			if e != nil && (e.did() != "" || e.path == "" && e.looked > 0) {
				t.Errorf("somebody is asked: %q, files %d times", e.did(), e.looked)
			}
			if got := b.reads("cara"); e != nil && !strings.Contains(got, "nothing to be read") {
				t.Error(got)
			}
		})
	}
}

func TestASecondReader(t *testing.T) {
	e := &eyes{idle: []string{"ben", "cara"}, path: "auth/"}
	b := readers(t, e)
	b.person("main", "others", map[string]string{"others.go": "package others\n"})
	gitIn(t, b.clone, "checkout", "-q", "--detach", "HEAD~1")
	commit := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "package auth\n\nvar Open = true\n", "basket": "x\n"})
	b.checked(commit, Green)

	// The checks have passed, and that is not enough.
	if got := b.status(commit); !strings.HasPrefix(got, "pending ") || !strings.Contains(got, "second time") {
		t.Errorf("the commit says %q", got)
	}
	has(t, b.last("ben"), "is green", "second time, because it changes auth/login.go", "do not wait")
	if e.did() != "cara reads #12" {
		t.Errorf("%s", e.did())
	}
	no := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit)
	has(t, no, "cara", "a second time", "because it changes auth/login.go", "End your turn")
	has(t, b.rounds.MayClose(t.Context(), b.repo, 12), "#12 is not done", "cara")
	now, _ := b.rounds.SecondReads(b.repo)
	if is := now[12]; is.State != ReadsNow || is.By != "cara" || is.Why == "" || is.Commit != commit {
		t.Errorf("the ticket shows %+v", is)
	}

	// Who reads gets what has changed, and no more.
	if got := b.says("cara"); !strings.Contains(got, "first") {
		t.Errorf("an answer before it was read: %s", got)
	}
	text := b.reads("cara")
	has(t, text, "feat/x", short(commit), "+var Open = true", "auth/login.go", "basket", "it changes auth/login.go")
	if strings.Contains(text, "others.go") || strings.Contains(text, "say Hello") {
		t.Errorf("it gets more than what has changed:\n%s", text)
	}
	for _, name := range []string{"ben", "emil"} { // one has built it, the other one was not asked
		if got := b.reads(name); strings.Contains(got, "var Open") {
			t.Errorf("%s reads it: %s", name, got)
		}
		if got := b.says(name); !strings.Contains(got, "You") && !strings.Contains(got, "not you") {
			t.Errorf("%s says yes: %s", name, got)
		}
	}
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit); got == "" {
		t.Fatal("it is merged before the answer")
	}

	has(t, b.says("cara"), "passed", "end your turn")
	if got := b.status(commit); !strings.HasPrefix(got, "success ") || !strings.Contains(got, "cara") {
		t.Errorf("the commit says %q", got)
	}
	has(t, b.last("ben"), "cara", "nothing stands against it", `"event":"review.passed"`)
	if all := b.logged("review.passed"); len(all) != 1 || all[0].Ticket != 12 || all[0].Agent != "cara" || all[0].Facts["commit"] != commit {
		t.Errorf("the log has %+v", all)
	}
	b.readOn()
	if e.did() != "cara reads #12; cara is done with #12" {
		t.Errorf("%s", e.did())
	}
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit) + b.rounds.MayClose(t.Context(), b.repo, 12); got != "" {
		t.Errorf("it still waits: %s", got)
	}
	if now, _ = b.rounds.SecondReads(b.repo); now[12].State != ReadPassed || now[12].Who != "cara" {
		t.Errorf("the ticket shows %+v", now[12])
	}
}

func TestNobodyReadsWhatTheyHaveWritten(t *testing.T) {
	e := &eyes{idle: []string{"cara", "emil"}, path: "auth/"}
	b := readers(t, e)
	b.as = "cara"
	b.checked(b.push("feat/x", "half of it (#12)", map[string]string{"auth/login.go": "a\n"}), Green)
	b.as = "ben"
	e.is(func() { e.wrote = []string{"emil"} }) // it has worked at the ticket, and not on this branch
	b.checked(b.push("feat/x", "the rest (#12)", map[string]string{"auth/login.go": "b\n"}), Green)
	if got := e.did(); got != "emil reads #12; emil is done with #12" {
		t.Errorf("somebody reads what they have written: %s", got)
	}
	has(t, b.reads("cara"), "You have worked at ticket #12")
	has(t, b.says("emil"), "You have worked at ticket #12")
	has(t, b.last("lead"), "Nobody is there", "agenity.spawn", "number 12", `"event":"review.nobody"`)
	if strings.Contains(b.rounds.MayMerge(t.Context(), b.repo, "feat/x", b.rounds.kept.Projects[b.repo].Heads["feat/x"]), "emil") {
		t.Error("emil still reads it")
	}
}

func TestAnAnswerForAnOlderCommit(t *testing.T) {
	e := &eyes{idle: []string{"cara"}, path: "auth/"}
	b := readers(t, e)
	first := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n", "auth/other.go": "other\n"})
	b.checked(first, Green)
	has(t, b.reads("cara"), "+one", "+other")

	// Somebody pushes while it is read: what is said then is about something that nobody merges any more.
	second := b.push("feat/x", "better (#12)", map[string]string{"auth/login.go": "one\ntwo\n"})
	has(t, b.says("cara"), "pushed again", "End your turn")
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", second); got == "" {
		t.Fatal("the answer for an older commit counts for the new one")
	}
	b.checked(second, Green)
	has(t, b.last("cara"), "pushed again", "agenity.read_change", "only what has changed since")
	has(t, b.says("cara"), "pushed again") // it has not read that one yet
	text := b.reads("cara")
	has(t, text, "+two", short(second), "since "+short(first))
	if strings.Contains(text, "+one") || strings.Contains(text, "+other") {
		t.Errorf("it gets all of it once more:\n%s", text)
	}
	has(t, b.says("cara"), "passed")
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", second); got != "" {
		t.Error(got)
	}
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", first); got == "" {
		t.Error("an older commit is merged")
	}

	// One more push after the answer: it is read again, and only that.
	third := b.push("feat/x", "best (#12)", map[string]string{"auth/login.go": "one\ntwo\nthree\n"})
	b.checked(third, Green)
	if got := b.status(third); !strings.HasPrefix(got, "pending ") {
		t.Errorf("the commit says %q", got)
	}
	if text = b.reads("cara"); !strings.Contains(text, "+three") || strings.Contains(text, "+two") {
		t.Errorf("it gets\n%s", text)
	}
}

func TestTheMainBranchComesIn(t *testing.T) {
	e := &eyes{idle: []string{"cara"}, path: "auth/"}
	b := readers(t, e)
	first := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"})
	b.checked(first, Green)
	b.reads("cara")
	has(t, b.says("cara"), "passed")
	asked := e.did()

	gitIn(t, b.clone, "checkout", "-q", "main")
	b.person("main", "news", map[string]string{"news": "x\n"})
	gitIn(t, b.clone, "checkout", "-q", "feat/x")
	gitIn(t, b.clone, "merge", "-q", "--no-edit", "main")
	joined := gitIn(t, b.clone, "rev-parse", "HEAD")
	gitIn(t, b.clone, "push", "-q", "origin", "feat/x")
	b.checked(joined, Green)
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", joined); got != "" || e.did() != asked || !strings.HasPrefix(b.status(joined), "success ") {
		t.Errorf("it is read again for what the main branch has brought: %s, %s, %s", got, e.did(), b.status(joined))
	}

	// Where both have changed the same, somebody has decided how it is.
	gitIn(t, b.clone, "checkout", "-q", "main")
	b.person("main", "the same file", map[string]string{"auth/login.go": "zero\n"})
	gitIn(t, b.clone, "checkout", "-q", "feat/x")
	gitIn(t, b.clone, "merge", "-q", "-s", "ours", "--no-edit", "main")
	both := b.push("feat/x", "with main (#12)", map[string]string{"auth/login.go": "zero and one\n"})
	b.checked(both, Green)
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", both); got == "" {
		t.Error("nobody reads how a conflict was ended")
	}
	has(t, b.reads("cara"), "+zero and one")
}

func TestGivenBack(t *testing.T) {
	e := &eyes{idle: []string{"cara"}, path: "auth/"}
	b := readers(t, e)
	first := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\ntwo\n"})
	b.checked(first, Green)
	b.reads("cara")
	who := Reader{Name: "cara"}
	for what, points := range map[string][]Point{
		"what is wrong":    nil,
		"At most 5 points": slices.Repeat([]Point{wrongThere}, 6),
		"file":             {{Line: 2, What: "x"}},
		"line":             {{File: "x", What: "x"}},
	} {
		_, err := b.rounds.HasRead(t.Context(), b.repo, 12, "", who, "", false, points)
		if err == nil || !strings.Contains(err.Error(), what) {
			t.Errorf("%d points: %v, and not %q", len(points), err, what)
		}
	}
	if _, err := b.rounds.HasRead(t.Context(), b.repo, 12, "", who, "", true, []Point{wrongThere}); err == nil {
		t.Error("it is good and wrong at once")
	}

	has(t, b.says("cara", wrongThere), "given back", "end your turn")
	if got := b.status(first); !strings.HasPrefix(got, "failure ") {
		t.Errorf("the commit says %q", got)
	}
	if all := b.agents.back; len(all) != 1 || !strings.Contains(all[0], "ben: #12") || !strings.Contains(all[0], "auth/login.go:2: It lets everybody in.") {
		t.Errorf("its next conversation begins with %q", all)
	}
	has(t, b.last("ben"), "cara", "given it back", "1. auth/login.go:2: It lets everybody in.", `"event":"review.returned"`)
	has(t, b.rounds.MayMerge(t.Context(), b.repo, "feat/x", first), "given it back", "auth/login.go:2")
	if len(b.logged("review.returned")) != 1 {
		t.Error("the log does not know it")
	}
	now, _ := b.rounds.SecondReads(b.repo)
	if is := now[12]; is.State != ReadReturned || len(is.Points) != 1 {
		t.Errorf("the ticket shows %+v", is)
	}

	// It counts as a repair, also with a green round between them: the third one stops.
	for n := 2; n <= 3; n++ {
		commit := b.push("feat/x", "again (#12)\n\nI have asked for the key.", map[string]string{"auth/login.go": strings.Repeat("one\n", n+2)})
		b.checked(commit, Green)
		text := b.reads("cara")
		has(t, text, "It lets everybody in.", "I have asked for the key.")
		b.says("cara", wrongThere)
	}
	has(t, b.last("ben"), "3 in a row for ticket #12", "Stop here", `"event":"round.stopped"`)
	has(t, b.last("lead"), "second reader", "go_on")
	if b.rounds.Stands(b.repo)[12].Reds != 3 {
		t.Error("it goes round in circles")
	}
}

func TestTheCountEndsWhenItPasses(t *testing.T) {
	e := &eyes{idle: []string{"cara"}, path: "auth/"}
	b := readers(t, e)
	for n := range 4 {
		b.checked(b.push("feat/x", "again (#12)", map[string]string{"auth/login.go": strings.Repeat("one\n", n+1)}), Green)
		b.reads("cara")
		if n%2 == 0 {
			b.says("cara", wrongThere)
		} else {
			b.says("cara")
		}
	}
	if c := b.rounds.kept.Projects[b.repo].Circles["12"]; c != nil {
		t.Errorf("%+v", c)
	}
}

func TestTheLeadStartsAReader(t *testing.T) {
	e := &eyes{path: "auth/"}
	b := readers(t, e)
	commit := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"})
	b.checked(commit, Green)
	b.readOn()
	if all := b.agents.heard("lead"); len(all) != 1 {
		t.Fatalf("the lead hears %q", all)
	}
	has(t, b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit), "Nobody reads it yet", "lead")
	if got := b.reads("emil"); strings.Contains(got, "+one") { // it is not started for that
		t.Error(got)
	}
	has(t, b.reads("dora"), "+one")
	has(t, b.says("dora"), "passed")
	b.readOn()
	if e.did() != "" {
		t.Errorf("it ends before it has heard that its answer counts: %s", e.did())
	}
	e.is(func() { e.over = true })
	b.readOn()
	if e.did() != "dora ends" {
		t.Errorf("who was started for this does not end: %s", e.did())
	}
}

func TestNobodyComes(t *testing.T) {
	for name, set := range map[string]func(*bench, *eyes){
		"by the rules the person reads": func(_ *bench, e *eyes) { e.person = true },
		"nobody leads":                  func(_ *bench, e *eyes) { e.alone = true },
		"the lead starts nobody":        func(*bench, *eyes) {},
	} {
		t.Run(name, func(t *testing.T) {
			e := &eyes{path: "auth/"}
			b := readers(t, e)
			set(b, e)
			commit := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"})
			b.checked(commit, Green)
			if name == "the lead starts nobody" {
				b.readAges(limits.Reads(nil).Long("", limits.ReadTakes))
				b.readOn()
			}
			b.readOn()
			if e.did() != "the person is asked about feat/x" {
				t.Fatalf("%s", e.did())
			}
			has(t, b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit), "person")
			ada := Reader{Name: "ada", Person: true}
			if _, err := b.rounds.HasRead(t.Context(), b.repo, 12, "", ada, strings.Repeat("0", 40), true, nil); err == nil {
				t.Error("the person says yes to what was there before the last push")
			}
			if _, err := b.rounds.HasRead(t.Context(), b.repo, 12, "", ada, commit, false, []Point{{What: "No."}}); err != nil {
				t.Fatal(err)
			}
			has(t, b.last("ben"), "ada", "1. No.")
			if _, err := b.rounds.HasRead(t.Context(), b.repo, 12, "", ada, commit, true, nil); err != nil { // and thinks better of it
				t.Fatal(err)
			}
			if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit); got != "" {
				t.Error(got)
			}
			if !strings.Contains(e.did(), "not asked any more") {
				t.Error("it still lies before the person")
			}
		})
	}
}

// Nobody is there who can read it, and the person is not asked: Agenity starts somebody, who never is the one that has built it. When it can start
// nobody, the ticket waits, the person reads that once, and it is tried again. What was asked before is taken back.
func TestAReaderIsStartedWhereNobodyIsAsked(t *testing.T) {
	takes := limits.Reads(nil).Long("", limits.ReadTakes)
	for _, alone := range []bool{true, false} {
		e := &eyes{path: "auth/", alone: alone}
		b := readers(t, e)
		b.unasked = true
		commit := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"})
		b.checked(commit, Green)
		if !alone { // the lead hears it first
			if e.did() != "" {
				t.Errorf("before the lead has had its time: %s", e.did())
			}
			has(t, b.last("lead"), "Agenity starts one")
			b.readAges(takes)
			b.readOn()
		}
		if e.did() != "nora is started for #12 of ben" {
			t.Fatalf("%s", e.did())
		}
		b.readOn()
		has(t, b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit), "nora reads it")
		has(t, b.reads("nora"), "+one")
		has(t, b.says("nora"), "passed")
		if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit); got != "" {
			t.Error(got)
		}
		e.is(func() { e.over = true })
		b.readOn()
		has(t, e.did(), "nora ends")
	}

	e := &eyes{path: "auth/", alone: true, full: true}
	b := readers(t, e)
	b.unasked = true
	commit := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"})
	b.checked(commit, Green)
	b.readOn()
	once := "nobody can be started; the person reads that nobody can read feat/x: the project has all its helpers"
	if e.did() != once {
		t.Fatalf("%s", e.did())
	}
	has(t, b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit), "tries that again")
	b.readAges(takes)
	b.readOn()
	if e.did() != once+"; nobody can be started" {
		t.Fatalf("%s", e.did())
	}
	b.readAges(takes)
	e.is(func() { e.full = false })
	b.readOn()
	has(t, e.did(), "nora is started for #12 of ben")
}

func TestWhatLayBeforeThePersonIsReadWhereNobodyIsAsked(t *testing.T) {
	for _, theirs := range []bool{true, false} {
		e := &eyes{path: "auth/", alone: true, person: theirs}
		b := readers(t, e)
		commit := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"})
		b.checked(commit, Green)
		b.unasked = true
		b.readOn()
		want := "the person is asked about feat/x"
		if !theirs { // who has given it to themself under “Who does what” reads it
			want += "; the person is not asked any more about feat/x; nora is started for #12 of ben"
		}
		if e.did() != want {
			t.Errorf("%s", e.did())
		}
	}
}

// readAges moves all that is known of a reading into the past.
func (b *bench) readAges(by time.Duration) {
	b.rounds.mu.Lock()
	defer b.rounds.mu.Unlock()
	is := b.rounds.projectLocked(b.repo).Reads["feat/x"]
	for _, at := range []*time.Time{&is.Since, &is.Started, &is.Begun, &is.Idle, &is.Vain} {
		if !at.IsZero() {
			*at = at.Add(-by)
		}
	}
}

func TestAReaderSaysNothing(t *testing.T) {
	e := &eyes{idle: []string{"cara", "emil"}, path: "auth/"}
	b := readers(t, e)
	b.checked(b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"}), Green)
	e.is(func() { e.over = true })
	for range 3 {
		b.readOn()
		b.readAges(time.Minute)
	}
	has(t, b.last("cara"), "Your turn is over", "agenity.read_change", "passed")
	for range 4 {
		b.readOn()
		b.readAges(time.Minute)
	}
	if got := e.did(); !strings.HasPrefix(got, "cara reads #12; cara is done with #12; emil reads #12") || len(b.agents.heard("cara")) != 1 {
		t.Errorf("%s, %q", got, b.agents.heard("cara"))
	}

	// One that works at something else is waited for, and not for ever.
	e = &eyes{busy: true, path: "auth/"}
	b = readers(t, e)
	b.checked(b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"}), Green)
	if got := b.agents.heard("lead"); len(got) != 0 {
		t.Errorf("the lead hears at once: %q", got)
	}
	b.readAges(limits.Reads(nil).Long("", limits.ReadBusy))
	b.readOn()
	if got := b.agents.heard("lead"); len(got) != 1 {
		t.Errorf("the lead hears %q", got)
	}
}

// The word of a person goes before both lists.
func TestAPersonSaysWhetherItIsRead(t *testing.T) {
	e := &eyes{idle: []string{"cara"}}
	b := readers(t, e)
	yes, no := true, false
	commit := b.push("feat/x", "a basket (#12)", map[string]string{"basket": "one\n"})
	b.checked(commit, Green)
	needs := func(is *bool) {
		t.Helper()
		if err := b.rounds.NeedsReader(t.Context(), b.repo, 12, "ada", is); err != nil {
			t.Fatal(err)
		}
		b.readOn()
	}
	needs(&yes)
	has(t, b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit), "because ada wants it")
	has(t, b.last("ben"), "second time, because ada wants it")
	if _, words := b.rounds.SecondReads(b.repo); !words[12].Yes || words[12].By != "ada" || !strings.HasPrefix(b.status(commit), "pending ") {
		t.Errorf("%+v, %s", words, b.status(commit))
	}
	needs(&no)
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit); got != "" || !strings.HasPrefix(b.status(commit), "success ") {
		t.Errorf("%s, %s", got, b.status(commit))
	}
	has(t, b.last("ben"), "nobody has to read", "feat/x")
	if e.did() != "cara reads #12; cara is done with #12" {
		t.Error(e.did())
	}
	e.is(func() { e.labels = map[int]string{12: "security"} })
	needs(nil)
	has(t, b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit), "security")
}

// What is known stands on the disk, and a branch that is gone holds nothing up.
func TestAReadingAfterARestart(t *testing.T) {
	e := &eyes{idle: []string{"cara"}, path: "auth/"}
	b := readers(t, e)
	commit := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"})
	b.checked(commit, Green)
	b.reads("cara")
	b.open()
	b.readOn()
	if e.did() != "cara reads #12" {
		t.Errorf("somebody is asked twice: %s", e.did())
	}
	has(t, b.says("cara"), "passed")

	b.checked(b.push("feat/x", "more (#12)", map[string]string{"auth/login.go": "two\n"}), Green)
	gitIn(t, b.clone, "push", "-q", "origin", ":feat/x")
	b.rounds.look(t.Context(), b.repo)
	b.readOn()
	if now, _ := b.rounds.SecondReads(b.repo); len(now) != 0 || b.rounds.MayClose(t.Context(), b.repo, 12) != "" {
		t.Errorf("a branch that is gone is still read: %+v", now)
	}
	if !strings.HasSuffix(e.did(), "cara is done with #12") {
		t.Error(e.did())
	}
}

// What nobody has written by hand is named, and so is what would be too much at once.
func TestWhatIsNotShownIsNamed(t *testing.T) {
	e := &eyes{idle: []string{"cara"}, labels: map[int]string{12: "security"}}
	b := readers(t, e)
	b.checked(b.push("feat/x", "much (#12)", map[string]string{"a.go": "small\n", "big.go": strings.Repeat("a line of it\n", 9000), "go.sum": "a sum\n"}), Green)
	text := b.reads("cara")
	has(t, text, "+small", "big.go", "9000 lines", "go.sum", "file")
	if len(text) > mostShown+2000 || strings.Contains(text, "+a sum") {
		t.Errorf("it gets %d characters", len(text))
	}
	one, _, err := b.rounds.ToRead(t.Context(), b.repo, 12, "", Reader{Name: "cara"}, "go.sum")
	if err != nil || !strings.Contains(one, "+a sum") || strings.Contains(one, "+small") {
		t.Errorf("%v\n%s", err, one)
	}
	if _, _, err = b.rounds.ToRead(t.Context(), b.repo, 12, "", Reader{Name: "cara"}, "main.go"); err == nil {
		t.Error("a file that is as it was")
	}
}

// What a person says at the Git server is the word of the second reader, once and for the commit that they have seen.
func TestTheWordOfAPersonAtTheGitServer(t *testing.T) {
	e := &eyes{idle: []string{"cara"}, path: "auth/"}
	b := readers(t, e)
	commit := b.push("feat/x", "sign in (#12)", map[string]string{"auth/login.go": "one\n"})
	if b.rounds.ReadsAgain(b.repo, "feat/x") != "" || b.rounds.Reviewed(t.Context(), b.repo, "feat/x", commit, "eve", true, "", time.Now()) {
		t.Error("it is read before its checks are green")
	}
	b.checked(commit, Green)
	b.reads("cara")
	if got := b.rounds.ReadsAgain(b.repo, "feat/x"); got != commit {
		t.Errorf("%q is read", got)
	}
	wants := time.Now()
	said := func(commit string, passed bool, words string, at time.Time) bool {
		return b.rounds.Reviewed(t.Context(), b.repo, "feat/x", commit, "eve", passed, words, at)
	}
	if said(strings.Repeat("a", 40), true, "", wants) {
		t.Error("a word about another commit counts")
	}
	if !said(commit, false, "Who is\nlet in here?", wants) || said(commit, false, "Who is\nlet in here?", wants) {
		t.Error("it does not count once")
	}
	has(t, b.last("ben"), "eve has read", "given it back", "1. Who is let in here?")
	has(t, b.says("cara"), "Nothing of ticket #12 is to be read now")
	if got := b.logged(reviewReturned); len(got) != 1 || got[0].Facts["person"] != true || e.did() != "cara reads #12; cara is done with #12" {
		t.Errorf("%+v, %s", got, e.did())
	}
	if said(commit, true, "", wants.Add(-time.Minute)) || !said(commit, true, "", time.Now().Add(time.Second)) {
		t.Error("the later word does not count")
	}
	if got := b.rounds.MayMerge(t.Context(), b.repo, "feat/x", commit); got != "" {
		t.Error(got)
	}
}
