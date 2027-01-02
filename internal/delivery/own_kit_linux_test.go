package delivery

import (
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/ledger"
)

// A language that nobody knew, as a person describes it in the file of a connector: internal/connectors makes the same of connector.yaml.
var lake = kits.Own{
	Part: "lake", Says: "Lake", Projects: []string{"lake.toml"}, Endings: []string{".lk"}, Tests: []string{"*_test.lk"}, Hosts: []string{"fish.example.org"},
	Commands: map[string]kits.OwnCommand{"setup": {Run: []string{"lake fetch"}}, "check": {Run: []string{"lake test"}, Needs: "setup"}},
	Reports:  []kits.OwnReport{{File: "out/junit.xml", Form: kits.FormJUnit, Tool: "lure"}, {File: "out/lines.info", Form: kits.FormLcov, Tool: "lure"}},
}

// The check of a project in it: it leaves its reports, and its words say less than they do.
const (
	lakeCheck = "mkdir -p out\ncp said/junit.xml out/junit.xml\ncp said/lines.info out/lines.info\necho 'error: the pond is dry'\ngrep -q water pond.lk\n"
	lakeWell  = `<testsuite><testcase classname="Pond" name="has water"/><testcase classname="Pond" name="has fish"><skipped/></testcase></testsuite>`
	lakeDry   = `<testsuite><testcase classname="Pond" name="has water" file="pond_test.lk" line="4"><failure message="0 is not more than 3"/></testcase></testsuite>`
	lakeLines = "SF:pond.lk\nDA:1,1\nDA:2,0\nend_of_record\n"
)

// Nobody has written a line of code for it, and a round counts what its check has written. Where it is off, the same check runs and says the
// same, and nobody knows its reports.
func TestARoundInALanguageThatNobodyKnew(t *testing.T) {
	for _, place := range []string{Beside, InBox} {
		for _, on := range []bool{true, false} {
			t.Run(place+map[bool]string{true: ", on", false: ", off"}[on], func(t *testing.T) {
				b := newBench(t)
				b.searches()
				if on {
					with := kits.Of(append([]*kits.Kit{lake.Kit(nil), {Part: kits.Starts, Starts: toRun}}, allKits.Kits...)...)
					b.kits = func(string) kits.Set { return with }
				}
				if place == InBox {
					engine := b.boxed()
					defer func() { b.nothingLeft(engine) }()
				}
				b.pushes(false, "main", "a pond", map[string]string{"main.go": "", "lake.toml": "name = pond\n", "pond.lk": "water\nfish\n", "pond_test.lk": "has water\nhas fish\n",
					"said/junit.xml": lakeWell, "said/lines.info": lakeLines, "tasks/check": lakeCheck})
				b.run()

				commit := b.push("feat/7-fish", "fish (#7)", map[string]string{"pond.lk": "water\nmore fish\n"})
				b.ends(commit, Green)
				got := b.measures(commit)
				tests, lines := got[ledger.Tests], got[ledger.Coverage]
				switch {
				case on && (tests.State != ledger.Got || tests.Value != 1 || tests.Parts[ledger.Skipped] != 1 || tests.Tool != "lure"):
					t.Errorf("its tests: %+v", tests)
				case on && (lines.State != ledger.Got || lines.Value != 1 || lines.Of != 2 || lines.Tool != "lure"):
					t.Errorf("its lines: %+v", lines)
				case !on && (tests.Why != ledger.WhyNoTests || lines.Why != ledger.WhyNoCoverage):
					t.Errorf("somebody knows it all the same: %+v, %+v", tests, lines)
				}

				want := "error: the pond is dry"
				if on {
					want = "pond_test.lk:4: Pond has water: 0 is not more than 3"
				}
				red := b.ends(b.push("feat/8-dry", "dry (#8)", map[string]string{"pond.lk": "fish\n", "said/junit.xml": lakeDry}), Red)
				if red.First != want {
					t.Errorf("the first error: %q, want %q", red.First, want)
				}
			})
		}
	}
}

// The program that runs the commands is a connector too. With another one the commands stand in its file, and what stands in that of the image
// counts for nothing.
func TestAnotherProgramRunsTheCommands(t *testing.T) {
	for _, place := range []string{Beside, InBox} {
		t.Run(place, func(t *testing.T) {
			b := newBench(t)
			b.searches()
			with := kits.Of(append([]*kits.Kit{{Part: kits.Starts, Starts: kitstest.Launcher}}, allKits.Kits...)...)
			b.kits = func(string) kits.Set { return with }
			if place == InBox {
				engine := b.boxed()
				defer func() { b.nothingLeft(engine) }()
			}
			b.pushes(false, "main", "lay runs it", map[string]string{kitstest.Launcher.File: scriptLine})
			b.run()

			b.ends(b.push("feat/7-news", "news (#7)", map[string]string{"news": "x\n"}), Green)
			if red := b.ends(b.push("feat/8-bye", "bye (#8)", map[string]string{"main.go": "say Bye\n"}), Red); red.First != "main.go:1:1: it does not say Hello" {
				t.Errorf("the first error: %q", red.First)
			}
			commit := b.push("feat/9-away", "away (#9)", map[string]string{kitstest.Launcher.File: "[tasks.setup]\nrun = \"sh tasks/setup\"\n"})
			if one := b.ends(commit, Red); one.Step != stepCheck {
				t.Errorf("without its check it stops at %q: %q", one.Step, one.First)
			}
		})
	}
}

// What a check may fetch from belongs to the languages that are on, so one that is off opens nothing.
func TestTheHostsOfALanguage(t *testing.T) {
	if got := kits.Of(lake.Kit(nil)).Hosts(); !slices.Equal(got, []string{"fish.example.org"}) {
		t.Errorf("on: %q", got)
	}
	if got := kits.Of().Hosts(); len(got) > 0 {
		t.Errorf("off: %q", got)
	}
}
