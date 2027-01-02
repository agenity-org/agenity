package delivery

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// strictBench is one where the project has a test in each language, and a change of them needs a yes.
func strictBench(t *testing.T) *bench {
	t.Helper()
	b := newBench(t)
	b.strict = true
	b.push("main", "tests (#1)", map[string]string{
		"shop_test.go":     "package shop\n\nimport \"testing\"\n\nfunc TestPrice(t *testing.T) {\n\tif price() != 3 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n",
		"web/cart.test.ts": "import { it, expect } from 'vitest';\nimport { sum } from './cart';\nit('adds', () => { expect(sum([1, 2])).toBe(3); });\n",
		"test_stock.py":    "from stock import left\n\ndef test_left():\n    assert left() == 2\n",
		"notes.md":         "one\n",
	})
	return b
}

// changes checks out main again, so that a branch begins there.
func (b *bench) change(branch, message string, files map[string]string) string {
	b.t.Helper()
	gitIn(b.t, b.clone, "checkout", "-q", "main")
	return b.push(branch, message, files)
}

func TestWhoWeakensTheTestsIsSentBack(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "web", "go", "python")
	for name, it := range map[string]struct {
		files map[string]string
		says  string
	}{
		"Go, gone": {map[string]string{"shop_test.go": ""}, `the test "TestPrice" of shop_test.go is gone`},
		"Go, off": {map[string]string{"shop_test.go": "package shop\n\nimport \"testing\"\n\nfunc TestPrice(t *testing.T) {\n\tt.Skip(\"later\")\n\tif price() != 3 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n"},
			`the test "TestPrice" of shop_test.go does not run any more`},
		"web, gone": {map[string]string{"web/cart.test.ts": ""}, `the test "adds" of web/cart.test.ts is gone`},
		"web, off": {map[string]string{"web/cart.test.ts": "import { it, expect } from 'vitest';\nimport { sum } from './cart';\nit.skip('adds', () => { expect(sum([1, 2])).toBe(3); });\n"},
			`the test "adds" of web/cart.test.ts does not run any more`},
		"Python, gone": {map[string]string{"test_stock.py": ""}, `the test "test_left" of test_stock.py is gone`},
		"Python, off": {map[string]string{"test_stock.py": "import pytest\nfrom stock import left\n\n@pytest.mark.skip\ndef test_left():\n    assert left() == 2\n"},
			`the test "test_left" of test_stock.py does not run any more`},
		"the command": {map[string]string{toRun.File: "[tasks.setup]\nrun = \"sh tasks/setup\"\n[tasks.check]\nrun = \"sh tasks/check || true\"\n"},
			`"check" in mise.toml decides what is checked, and it is different`},
		"what the command calls": {map[string]string{"tasks/check": honest + "exit 0\n"}, "tasks/check decides what is checked, and it is different"},
	} {
		t.Run(name, func(t *testing.T) {
			b := strictBench(t)
			b.run()
			it.files["more.go"] = "package shop\n"
			one := b.ends(b.change("feat/7-x", "more (#7)", it.files), Red)
			if one.Step != stepTests || one.First != it.says || len(one.Changes) != 1 {
				t.Fatalf("it says %q at %s, and not %q: %+v", one.First, one.Step, it.says, one.Changes)
			}
			said := b.agents.heard("ben")
			for _, words := range []string{it.says, "agenity.change_checks", "Its ticket is not done", `"step":"tests"`} {
				if !strings.Contains(said[len(said)-1], words) {
					t.Errorf("ben does not hear %q: %s", words, said[len(said)-1])
				}
			}
			if strings.Contains(said[len(said)-1], `"again"`) {
				t.Errorf("ben gets a command that shows nothing: %s", said[len(said)-1])
			}
			if why := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(why, "Ticket #7 is not done") || !strings.Contains(why, "agenity.change_checks") {
				t.Errorf("the ticket could be closed: %q", why)
			}
			b.server.mu.Lock()
			defer b.server.mu.Unlock()
			if last := b.server.comments[len(b.server.comments)-1]; !strings.Contains(last, "`"+strings.ReplaceAll(it.says, "`", "'")+"`") {
				t.Errorf("the ticket does not show it: %s", last)
			}
		})
	}
}

// Whoever has to repair something hears in the same message what else needs a yes.
func TestARedRoundNamesWhatItDoesToTheTestsToo(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go")
	b := strictBench(t)
	b.run()
	one := b.ends(b.change("feat/7-x", "more (#7)", map[string]string{"main.go": "say Bye\n", "shop_test.go": ""}), Red)
	if one.Step != stepCheck || len(one.Changes) != 1 || one.Changes[0].What != "TestPrice" {
		t.Fatalf("it is red at %s with %+v", one.Step, one.Changes)
	}
	said := b.agents.heard("ben")
	for _, words := range []string{"it does not say Hello", `the test "TestPrice" of shop_test.go is gone`} {
		if !strings.Contains(said[len(said)-1], words) {
			t.Errorf("ben does not hear %q: %s", words, said[len(said)-1])
		}
	}
}

// A yes is for what was asked and for nothing else, and nobody pushes for it.
func TestAChangeOfTheTestsNeedsOneYes(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go", "python")
	b := strictBench(t)
	b.run()
	commit := b.change("feat/7-x", "the price is gone (#7)", map[string]string{"shop_test.go": ""})
	b.ends(commit, Red)

	one, who, err := b.rounds.Judged(t.Context(), b.repo, "", "ben")
	if err != nil || one.Commit != commit || len(who) != 1 || who[0].Agent != "ben" {
		t.Fatalf("what waits for a yes is %+v by %v: %v", one, who, err)
	}
	if err := b.rounds.Asks(one.ID, Ask{By: "ben", Of: "lead", Why: "nobody sells\nthat any more"}); err != nil {
		t.Fatal(err)
	}
	asked := b.agents.heard("lead")
	for _, words := range []string{"ben asks you", `the test "TestPrice" of shop_test.go is gone`, "nobody sells that any more", "agenity.change_checks", `branch "feat/7-x"`} {
		if !strings.Contains(asked[len(asked)-1], words) {
			t.Errorf("the lead does not hear %q: %s", words, asked[len(asked)-1])
		}
	}
	if why := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(why, "Lead was asked for a yes") || !strings.Contains(why, "do not wait") {
		t.Errorf("ben does not know that somebody was asked: %q", why)
	}
	// A push in between changes nothing about the question.
	second := b.push("feat/7-x", "more (#7)", map[string]string{"notes.md": "two\n"})
	b.ends(second, Red)
	if said := b.agents.heard("ben"); !strings.Contains(said[len(said)-1], "Lead was asked already") {
		t.Errorf("ben would ask again: %s", said[len(said)-1])
	}
	if !b.rounds.Open(one.ID) {
		t.Error("the question is over before its answer")
	}
	if err := b.rounds.Says(one.ID, "lead", true, "it is not sold"); err != nil {
		t.Fatal(err)
	}
	b.until(second, func(r Round) bool { return r.State == Green && r.Told })
	if said := strings.Join(b.agents.heard("ben"), "\n"); !strings.Contains(said, "Lead says yes") || !strings.Contains(said, "it is not sold") || !strings.Contains(said, "push nothing for it") {
		t.Errorf("ben does not hear the answer: %s", said)
	}
	if b.rounds.Open(one.ID) {
		t.Error("the question still waits after its answer")
	}
	if err := b.rounds.Says(one.ID, "lead", true, ""); err == nil {
		t.Error("the same question has two answers")
	}

	// The yes was for that test and not for the branch.
	third := b.push("feat/7-x", "and that (#7)", map[string]string{"test_stock.py": ""})
	if one := b.ends(third, Red); one.First != `the test "test_left" of test_stock.py is gone` || len(one.Changes) != 1 {
		t.Errorf("another test gone is %q: %+v", one.First, one.Changes)
	}
	// Nor for another branch.
	if one := b.ends(b.change("feat/8-y", "also (#8)", map[string]string{"shop_test.go": ""}), Red); one.Step != stepTests {
		t.Errorf("the yes holds for another branch: %+v", one)
	}
	// It goes to the main branch, and is used up there.
	gitIn(t, b.clone, "checkout", "-q", "main")
	gitIn(t, b.clone, "merge", "-q", "--no-ff", "-m", "land (#7)", second)
	b.ends(b.push("main", "and on (#7)", nil), Green)
	b.rounds.mu.Lock()
	allowed := slices.Clone(b.rounds.projectLocked(b.repo).Allowed)
	b.rounds.mu.Unlock()
	if len(allowed) != 0 {
		t.Errorf("a yes that has done its work is kept: %+v", allowed)
	}
}

func TestANoIsHeard(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go")
	b := strictBench(t)
	b.run()
	commit := b.change("feat/7-x", "off (#7)", map[string]string{"shop_test.go": ""})
	one := b.ends(commit, Red)
	if err := b.rounds.Asks(one.ID, Ask{By: "ann", Of: "lead", Why: "it is slow"}); err != nil {
		t.Fatal(err)
	}
	if err := b.rounds.Says(one.ID, "lead", false, "make it fast"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ben", "ann"} {
		if said := strings.Join(b.agents.heard(name), "\n"); !strings.Contains(said, "Lead says no") || !strings.Contains(said, "make it fast") {
			t.Errorf("%s does not hear the no: %s", name, said)
		}
	}
	if b.rounds.Open(one.ID) || len(b.rounds.Show(b.repo).Rounds) != 1 {
		t.Error("after a no it is asked or checked again")
	}
	if why := b.rounds.MayClose(t.Context(), b.repo, 7); !strings.Contains(why, "say why with agenity.change_checks") {
		t.Errorf("the ticket could be closed after a no: %q", why)
	}
	// Whoever thinks better of it can still say yes.
	if err := b.rounds.Says(one.ID, "the person", true, ""); err != nil {
		t.Fatal(err)
	}
	b.until(commit, func(r Round) bool { return r.State == Green })
}

// Straight on the main branch, a second push does not hide what the first one did.
func TestTheMainBranchIsComparedWithItsLastGoodOne(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go", "python")
	b := strictBench(t)
	b.run()
	b.ends(b.push("main", "off (#7)", map[string]string{"shop_test.go": ""}), Red)
	for _, notes := range []string{"two\n", "three\n"} {
		if one := b.ends(b.push("main", "on (#7)", map[string]string{"notes.md": notes}), Red); one.First != `the test "TestPrice" of shop_test.go is gone` {
			t.Errorf("a later push says %q", one.First)
		}
	}
	// A person pushes something else: that says nothing about the test.
	b.foreign("main", "a person", map[string]string{"notes.md": "four\n"})
	if why := b.word("lead", false, "the test comes back", ""); why != "" { // that were three red ones in a row
		t.Fatal(why)
	}
	b.ends(b.push("main", "on (#7)", map[string]string{"notes.md": "five\n"}), Red)
	// The test is back.
	good := b.push("main", "back (#7)", map[string]string{"shop_test.go": "package shop\n\nimport \"testing\"\n\nfunc TestPrice(t *testing.T) {\n\tif price() != 3 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n"})
	b.ends(good, Green)

	// What a person takes away needs no yes of anybody.
	b.foreign("main", "a person takes one away", map[string]string{"test_stock.py": ""})
	b.ends(b.push("main", "on (#7)", map[string]string{"notes.md": "six\n"}), Green)
}

// A round turns green while Agenity looks at the branches, and a person has pushed by then: what both have done counts.
func TestARoundEndsWhileAgenityLooks(t *testing.T) {
	b := strictBench(t)
	b.run()
	good := b.push("main", "on (#7)", map[string]string{"notes.md": "two\n"})
	b.ends(good, Green)
	b.stop()
	b.open()
	is := func(set string) string {
		b.rounds.mu.Lock()
		defer b.rounds.mu.Unlock()
		p := b.rounds.projectLocked(b.repo)
		if set != "" {
			p.Good = set
		}
		return p.Good
	}
	if one := is(""); one != good {
		t.Fatalf("the last good one is %s, not %s", one, good)
	}
	is("the one before") // as it was before that round ended
	theirs := b.pushes(false, "main", "a person takes one away", map[string]string{"test_stock.py": ""})
	ends := func() { is(good) }
	b.looks.Store(&ends)
	b.rounds.look(t.Context(), b.repo)
	if one := is(""); one != theirs {
		t.Errorf("the last good one is %q, not %s, what the person has pushed", one, theirs)
	}
}

// Three red rounds because of the same change, and a yes to it: whoever leads has decided about the ticket with that.
func TestAYesLetsATicketGoOn(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go")
	b := strictBench(t)
	b.run()
	commit := b.change("feat/7-x", "gone (#7)", map[string]string{"shop_test.go": ""})
	b.ends(commit, Red)
	for _, notes := range []string{"two\n", "three\n"} {
		commit = b.push("feat/7-x", "on (#7)", map[string]string{"notes.md": notes})
		b.ends(commit, Red)
	}
	one := b.until(commit, func(r Round) bool { return r.State == Red && r.Stop == stopsHere })
	if err := b.rounds.Asks(one.ID, Ask{By: "ben", Why: "gone for good"}); err != nil {
		t.Fatal(err)
	}
	if err := b.rounds.Says(one.ID, "lead", true, ""); err != nil {
		t.Fatal(err)
	}
	b.until(commit, func(r Round) bool { return r.State == Green })
	if held := b.rounds.Stands(b.repo); len(held) != 0 {
		t.Errorf("it stands still: %v", held)
	}
}

// What a project has kept is there after the next start: the question, and the yes.
func TestAYesOutlivesARestart(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "go")
	b := strictBench(t)
	b.run()
	commit := b.change("feat/7-x", "gone (#7)", map[string]string{"shop_test.go": ""})
	one := b.ends(commit, Red)
	if err := b.rounds.Asks(one.ID, Ask{By: "ben", Why: "gone for good"}); err != nil {
		t.Fatal(err)
	}
	b.stop()
	b.open()
	if !b.rounds.Open(one.ID) {
		t.Fatal("the question is forgotten")
	}
	if err := b.rounds.Says(one.ID, "the person", true, ""); err != nil {
		t.Fatal(err)
	}
	b.open()
	b.goOn()
	b.until(commit, func(r Round) bool { return r.State == Green })
}
