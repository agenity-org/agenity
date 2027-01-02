package delivery

import (
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// writers stands in for the agents that can write a test.
type writers struct {
	mu    sync.Mutex
	idle  []string // in their order
	busy  bool     // there are others
	over  bool     // the turn of the one that writes is over
	gone  bool     // it does not work any more
	begun bool     // whoever builds has begun already
	does  []string // what they were let do
}

func (w *writers) note(format string, all ...any) {
	w.does = append(w.does, fmt.Sprintf(format, all...))
}

func (w *writers) WhoTests(builder, _ string, _ int, not []string) (string, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, one := range w.idle {
		if one != builder && !slices.Contains(not, one) {
			return one, false
		}
	}
	return "", w.busy
}

func (w *writers) WritesTest(name, _ string, ticket int) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.note("%s writes #%d", name, ticket)
	return true
}

func (w *writers) HowTest(string, string, int) (works, over bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return !w.gone, w.over
}

func (w *writers) EndsTest(name, _ string, ticket int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.note("%s is done with #%d", name, ticket)
}

func (w *writers) TestIsThere(name, _ string, ticket int) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.begun {
		w.note("%s begins #%d", name, ticket)
	}
	return !w.begun
}

func (w *writers) did() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return strings.Join(w.does, "; ")
}

func (w *writers) is(do func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	do()
}

// testers is a bench with a check, where ben builds ticket 12 and cara is idle.
func testers(b *bench) *bench {
	b.agents.tickets = []int{12}
	b.testers = &writers{idle: []string{"cara"}}
	r := b.open()
	r.mu.Lock()
	r.projectLocked(b.repo).Stands = true
	_ = r.keepLocked()
	r.mu.Unlock()
	return b
}

// gives gives a ticket to ben, and says how long that one waits and who writes the test.
func (b *bench) gives(ticket int, builder string) (waits time.Duration, by string) {
	b.t.Helper()
	is, _, err := b.rounds.TestFirst(b.repo, ticket, builder, func(until time.Time) (bool, error) {
		if !until.IsZero() {
			waits = time.Until(until)
		}
		return !until.IsZero(), nil
	})
	if err != nil {
		b.t.Fatal(err)
	}
	return waits, is.By
}

// ages moves the beginning of a test into the past.
func (b *bench) ages(ticket int, by time.Duration) {
	b.rounds.mu.Lock()
	defer b.rounds.mu.Unlock()
	one := b.rounds.projectLocked(b.repo).Tests[ticket]
	one.Since = one.Since.Add(-by)
	if !one.Idle.IsZero() {
		one.Idle = one.Idle.Add(-by)
	}
}

func (b *bench) ticks() {
	b.rounds.testsGoOn()
}

// does waits until the agents did what it says.
func (b *bench) does(want string) {
	b.t.Helper()
	for end := time.Now().Add(4 * time.Minute); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b.testers.did() == want {
			return
		}
	}
	b.t.Fatalf("they did: %s\nand not: %s\n%+v", b.testers.did(), want, b.rounds.Show(b.repo).Rounds)
}

const (
	twiceTest = "func TestTwice(t *testing.T) {\n\tif Twice(2, 0) != 4 {\n\t\tt.Fatal(\"twice two is not four\")\n\t}\n}\n"
	goCheck   = honest + "cd shop && PATH=$MISE_DATA_DIR/bin:$PATH go test ./...\n"
)

// Helpers that work in copies of one clone share the note of what was pushed, and whoever has written the test stands on its branch no more.
func TestTheTestOfACopyBelongsToItsWriter(t *testing.T) {
	b := testers(redBench(t))
	b.push("main", "a check that runs the tests (#1)", map[string]string{"tasks/check": goCheck})
	b.run()
	b.gives(12, "ben")
	b.as = "ben"
	if seen := b.ends(b.push("test-12", "the test of #12", map[string]string{"shop/twice_test.go": inGo(twiceTest)}), Ended); seen.ForTest != 12 || seen.Agent != "cara" {
		t.Errorf("%+v", seen)
	}
	b.does("cara writes #12; ben begins #12; cara is done with #12")
	if is, _ := b.rounds.Test(b.repo, 12); is.By != "cara" {
		t.Errorf("%+v", is)
	}
}

func TestTheTestComesBeforeTheCode(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go")
	b := testers(redBench(t))
	b.agents.tickets = []int{12, 13}
	b.push("main", "a check that runs the tests (#1)", map[string]string{"tasks/check": goCheck})
	b.run()
	waits, by := b.gives(12, "ben")
	if by != "cara" || waits < 19*time.Minute || waits > 20*time.Minute {
		t.Fatalf("%s writes it, and ben waits %s", by, waits)
	}

	// What somebody pushes beside the test is laid back: it makes nothing green.
	b.as = "cara"
	test := b.push("test-12", "the test of #12", map[string]string{"shop/twice_test.go": inGo(twiceTest), "shop/twice.go": twice})
	seen := b.ends(test, Ended)
	has(t, seen.Words, "The test of ticket #12 is red, as it should be", "shop/twice.go")
	if seen.ForTest != 12 || seen.Reds != 0 {
		t.Errorf("%+v", seen)
	}
	b.does("cara writes #12; ben begins #12; cara is done with #12")
	if n := len(b.agents.heard("cara")) + len(b.agents.heard("ben")) + len(b.agents.heard("lead")); n != 0 {
		t.Errorf("somebody was told something: %q", b.agents.told)
	}
	is, _ := b.rounds.Test(b.repo, 12)
	page := is.ForBuilder(12)
	has(t, page, "cara", "TestTwice in shop/twice_test.go", "git fetch origin test-12 && git checkout "+test[:12]+" -- shop/twice_test.go", "change nothing in it")
	if slices.ContainsFunc(b.server.statuses, func(s string) bool { return strings.HasPrefix(s, test+" success") }) {
		t.Error("a test that is red looks like a good commit at the Git server")
	}
	if got := b.rounds.MayClose(t.Context(), b.repo, 12); strings.Contains(got, "test-12") {
		t.Errorf("the check of the test holds the ticket up: %s", got)
	}

	// The ticket was given once, and its test was seen: whoever gets it next begins at once.
	if waits, by := b.gives(12, "ben"); waits != 0 || by != "" {
		t.Errorf("a second test: %s waits for %s", waits, by)
	}

	// The round of the builder asks that test first, and nothing else when it is red.
	b.as = ""
	gitIn(t, b.clone, "checkout", "-q", "main")
	wrong := strings.Replace(twice, "2*n", "3*n", 1)
	bad := b.ends(b.push("feat/12", "twice (#12)", map[string]string{"shop/twice_test.go": inGo(twiceTest), "shop/twice.go": wrong}), Red)
	has(t, bad.Words, "The test of ticket #12 is red: TestTwice in shop/twice_test.go", "twice two is not four")
	if bad.Step != stepIts || bad.Reds != 1 || slices.ContainsFunc(bad.Took, func(one Took) bool { return one.Step == stepCheck }) {
		t.Errorf("it ran on: %+v", bad)
	}
	if heard := b.agents.heard("ben"); len(heard) != 1 || !strings.Contains(heard[0], "The test of ticket #12 is red") || strings.Contains(heard[0], "the check says yes") {
		t.Errorf("ben heard: %q", heard)
	}
	again := b.ends(b.push("feat/12", "twice again (#12)", map[string]string{"shop/twice.go": wrong + "\n"}), Red)
	if again.Reds != 2 {
		t.Errorf("the brake counts %d", again.Reds)
	}

	good := b.ends(b.push("feat/12", "right (#12)", map[string]string{"shop/twice_test.go": inGo(twiceTest), "shop/twice.go": twice}), Green)
	has(t, good.Words, "The test of ticket #12 is green.")

	// Another text in the test needs a yes, and so does a push without it. What helps is said there.
	easy := strings.Replace(twiceTest, "!= 4", "== 1", 1)
	other := b.ends(b.push("feat/12", "an easier test (#12)", map[string]string{"shop/twice_test.go": inGo(easy), "shop/twice.go": wrong}), Red)
	has(t, other.Words, `the test "TestTwice" of shop/twice_test.go was written before the code, and says something else now`)
	gone := b.ends(b.push("feat/12", "no test (#12)", map[string]string{"shop/twice_test.go": ""}), Red)
	has(t, gone.Words, `the test "TestTwice" of shop/twice_test.go is gone`)
	has(t, strings.Join(b.agents.heard("ben"), "\n"), "git checkout "+test[:12]+" -- shop/twice_test.go")

	// Nothing else was pushed beside this one, so its builder goes on there. What was seen red alone is not tried once more.
	b.gives(13, "ben")
	b.as = "cara"
	gitIn(t, b.clone, "checkout", "-q", "main")
	coffee := inGo("func TestCoffee(t *testing.T) {\n\tif p, err := Price(\"coffee\"); p != 4 {\n\t\tt.Fatal(err)\n\t}\n}\n")
	has(t, b.ends(b.push("test-13", "the test of #13", map[string]string{"shop/coffee_test.go": coffee}), Ended).Words, "is red, as it should be: coffee_test.go:7: nobody sells that.")
	b.does("cara writes #12; ben begins #12; cara is done with #12; cara writes #13; ben begins #13; cara is done with #13")
	is, _ = b.rounds.Test(b.repo, 13)
	has(t, is.ForBuilder(13), "git fetch origin && git switch test-13\n", "Go on upon that branch")
	b.as = ""
	price := strings.Replace(gitIn(t, b.clone, "show", "main:shop/price.go"), `"tea": 3`, `"tea": 3, "coffee": 4`, 1)
	sold := b.ends(b.push("test-13", "coffee (#13)", map[string]string{"shop/price.go": price + "\n"}), Green)
	has(t, sold.Words, "The test of ticket #13 is green.")
	if sold.ForTest != 0 || strings.Contains(read(t, b.rounds.LogFile(sold.ID)), "the new tests, without the change") {
		t.Errorf("a test that was seen red is tried once more: %+v", sold)
	}
	t.Logf("red at its own test: %+v, green: %+v", bad.Took, sold.Took)
}

// A test that is green from the beginning notices nothing. Whoever wrote it hears that once, and after that the ticket goes on without one.
func TestATestThatIsGreenFromTheBeginning(t *testing.T) {
	b := testers(redBench(t))
	b.run()
	b.gives(12, "ben")
	b.as = "cara"
	first := b.ends(b.push("test-12", "the test of #12", map[string]string{"shop/more_test.go": inGo("func TestMore(t *testing.T) {\n\tif p, _ := Price(\"tea\"); p != 3 {\n\t\tt.Fatal(p)\n\t}\n}\n")}), Ended)
	has(t, first.Words, "green from the beginning")
	for end := time.Now().Add(20 * time.Second); len(b.agents.heard("cara")) == 0 && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if heard := b.agents.heard("cara"); len(heard) != 1 || !strings.Contains(heard[0], "green from the beginning") || !strings.Contains(heard[0], "git push origin HEAD:refs/heads/test-12 && git switch -") {
		t.Fatalf("cara heard: %q", heard)
	}
	// Nothing in it is a test: that is the second time.
	b.ends(b.push("test-12", "the test of #12, again", map[string]string{"shop/more_test.go": "", "shop/more.go": "package shop\n"}), Ended)
	b.does("cara writes #12; ben begins #12; cara is done with #12")
	for end := time.Now().Add(20 * time.Second); len(b.agents.heard("lead")) == 0 && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	if heard := b.agents.heard("lead"); len(heard) != 1 || !strings.Contains(heard[0], "Ticket #12 goes to ben without a test first") {
		t.Errorf("the lead heard: %q", heard)
	}
	if held := b.rounds.Stands(b.repo)[12]; !held.NoTest || held.Test != "" || held.Reds != 0 {
		t.Errorf("its card: %+v", held)
	}
	// The branch of the test is nobody's work any more.
	late := b.push("test-12", "late (#12)", map[string]string{"shop/late_test.go": inGo("func TestLate(t *testing.T) { t.Fatal() }\n")})
	b.sees("test-12", late)
	if slices.ContainsFunc(b.rounds.Show(b.repo).Rounds, func(one Round) bool { return one.Commit == late }) {
		t.Error("a test that comes too late has a round")
	}
}

func TestATicketIsNeverHeldUpForItsTest(t *testing.T) {
	const begins = "cara writes #12; ben begins #12; cara is done with #12"
	for name, it := range map[string]struct {
		first func(b *bench) // before the ticket is given
		then  func(b *bench)
		by    string // that writes at the beginning
		did   string
		told  string // to the lead, "" for nothing
	}{
		"nobody has pushed one": {nil, func(b *bench) { b.ages(12, 20*time.Minute) }, "cara", begins, "within 20 minutes"},
		"only by eye": {nil, func(b *bench) {
			if b.rounds.ByEye(b.repo, 12, "ben", "the colour") {
				b.t.Error("whoever builds it has said that")
			}
			if !b.rounds.ByEye(b.repo, 12, "cara", "the colour") {
				b.t.Error("nobody hears that")
			}
		}, "cara", begins, "cara says that only a person can see it: the colour"},
		"it is taken back": {nil, func(b *bench) { b.agents.tickets = nil }, "cara", "cara writes #12; cara is done with #12", ""},
		"the writer is stopped": {func(b *bench) { b.testers.idle = []string{"cara", "dora"} }, func(b *bench) {
			b.testers.is(func() { b.testers.gone = true })
			b.ticks()
			b.testers.is(func() { b.testers.gone = false })
		}, "cara", "cara writes #12; cara is done with #12; dora writes #12", ""},
		"its turn ends twice without a push": {nil, func(b *bench) {
			b.testers.is(func() { b.testers.over = true })
			b.ticks()
			if len(b.agents.heard("cara")) != 0 {
				b.t.Error("what it has just pushed can come in a moment")
			}
			for range 2 {
				b.ages(12, time.Minute)
				b.ticks()
				b.ticks()
			}
			if heard := b.agents.heard("cara"); len(heard) != 1 || !strings.Contains(heard[0], "git push origin HEAD:refs/heads/test-12 && git switch -") {
				b.t.Errorf("cara heard: %q", heard)
			}
		}, "cara", "cara writes #12; cara is done with #12", "You write the test of ticket #12"},
		"there is only the lead": {func(b *bench) { b.testers.idle = nil }, func(b *bench) { b.ticks() }, "lead", "", "You write the test of ticket #12"},
		"the others are busy": {func(b *bench) { b.testers.idle, b.testers.busy = nil, true }, func(b *bench) {
			if b.ticks(); len(b.agents.told) != 0 {
				b.t.Errorf("nobody waits: %q", b.agents.told)
			}
			b.ages(12, 5*time.Minute)
		}, "", "", "You write the test of ticket #12"},
		"one of the busy ones is done": {func(b *bench) { b.testers.idle, b.testers.busy = nil, true }, func(b *bench) {
			b.testers.is(func() { b.testers.idle = []string{"dora"} })
		}, "", "dora writes #12", ""},
		"the lead does not hear": {func(b *bench) { b.testers.idle, b.agents.deaf = nil, true }, func(*bench) {}, "", "ben begins #12", ""},
		"Agenity ends and begins": {nil, func(b *bench) {
			b.open()
			b.ticks()
			if is, _ := b.rounds.Test(b.repo, 12); is.By != "cara" {
				b.t.Errorf("who writes it: %+v", is)
			}
			b.ages(12, 20*time.Minute)
		}, "cara", begins, "within 20 minutes"},
	} {
		t.Run(name, func(t *testing.T) {
			b := testers(newBench(t))
			if it.first != nil {
				it.first(b)
			}
			if _, by := b.gives(12, "ben"); by != it.by {
				t.Fatalf("%q writes it", by)
			}
			it.then(b)
			b.ticks()
			b.ticks()
			if got := b.testers.did(); got != it.did {
				t.Errorf("they did: %s", got)
			}
			heard := b.agents.heard("lead")
			if it.told == "" && len(heard) > 0 || it.told != "" && (len(heard) != 1 || !strings.Contains(heard[0], it.told)) {
				t.Errorf("the lead heard: %q", heard)
			}
		})
	}
}

func TestATicketThatNeedsNoTestFirst(t *testing.T) {
	for name, first := range map[string]func(b *bench){
		"no check yet": func(b *bench) {
			b.rounds.mu.Lock()
			b.rounds.projectLocked(b.repo).Stands = false
			b.rounds.mu.Unlock()
		},
		"no round runs here": func(b *bench) { b.agents.contained, b.noWalls = true, true; b.open() },
		"it comes back":      func(b *bench) { b.over("feat/12", Green, 12) },
		"its lead builds it": func(b *bench) { b.agents.lead = "ben" },
		"nobody leads":       func(b *bench) { b.agents.lead = "none" },
		"nobody writes":      func(b *bench) { b.rounds.Testers = nil },
	} {
		t.Run(name, func(t *testing.T) {
			b := testers(newBench(t))
			first(b)
			if waits, by := b.gives(12, "ben"); waits != 0 || by != "" || b.testers.did() != "" {
				t.Errorf("ben waits %s for %q: %s", waits, by, b.testers.did())
			}
		})
	}
}

// The ticket goes to somebody else while its test is written: that one waits for the same test.
func TestATicketChangesHandsWhileItsTestIsWritten(t *testing.T) {
	b := testers(newBench(t))
	b.gives(12, "ben")
	if held := b.rounds.Stands(b.repo)[12]; held.Test != "cara" || held.NoTest {
		t.Errorf("its card: %+v", held)
	}
	b.ages(12, 8*time.Minute)
	if waits, by := b.gives(12, "dora"); by != "cara" || waits > 12*time.Minute || waits < 11*time.Minute {
		t.Errorf("dora waits %s for %q", waits, by)
	}
	b.ages(12, 12*time.Minute)
	b.ticks()
	if got := b.testers.did(); got != "cara writes #12; dora begins #12; cara is done with #12" {
		t.Error(got)
	}
}
