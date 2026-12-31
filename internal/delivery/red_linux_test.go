package delivery

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/safety"
)

// redBench is a strict one whose stand-in for mise also starts programs. The tools of its rounds are the
// Go that runs this test.
func redBench(t *testing.T) *bench {
	t.Helper()
	b := newBench(t)
	b.strict, b.limit = true, 12*time.Minute
	root, err := exec.Command("go", "env", "GOROOT").Output()
	if err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(b.open().folderOf(b.repo), "tools")
	if err := errors.Join(os.MkdirAll(filepath.Dir(tools), 0o700), os.Symlink(strings.TrimSpace(string(root)), tools)); err != nil {
		t.Fatal(err)
	}
	text := "#!/bin/sh\nif [ \"$1\" = -C ]; then cd \"$2\" && shift 2 || exit 1; fi\n" +
		"case $1 in run) exec sh \"tasks/$2\" ;; exec) shift 2; PATH=$MISE_DATA_DIR/bin:$PATH exec \"$@\" ;; esac\n"
	if err := os.WriteFile(b.mise, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	b.push("main", "a shop (#1)", map[string]string{
		"tasks/check":           "[ ! -e shop/" + goPart + "/" + goPart + ".go ] || echo something is left\n" + honest,
		"shop/go.mod":           "module example.org/shop\n\ngo 1.24\n",
		"shop/price.go":         "package shop\n\nimport \"errors\"\n\nvar prices = map[string]int{\"tea\": 3}\n\nvar ErrNone = errors.New(\"nobody sells that\")\n\nfunc Price(what string) (int, error) {\n\tif p, is := prices[what]; is {\n\t\treturn p, nil\n\t}\n\treturn 0, ErrNone\n}\n",
		"shop/cmd/till/main.go": "package main\n\nimport (\n\t\"fmt\"\n\n\t\"example.org/shop\"\n)\n\nfunc main() { fmt.Println(shop.Price(\"tea\")) }\n",
		"shop/old_test.go":      inGo("func TestOld(t *testing.T) {\n\tt.Log(\"nobody has looked at this one then\")\n}\n"),
		"shop/tea_test.go":      "package shop\n\nimport \"testing\"\n\nfunc TestTea(t *testing.T) {\n\tif p, _ := Price(\"tea\"); p != 3 {\n\t\tt.Fatal(p)\n\t}\n}\n",
	})
	return b
}

func inGo(body string) string {
	return "package shop\n\nimport \"testing\"\n\n" + body
}

const twice = "package shop\n\nfunc Twice(n, new int) int { return 2*n + new }\n\nfunc Must(n int) int {\n\tif n < 0 {\n\t\tpanic(\"less than nothing\")\n\t}\n\treturn n\n}\n"

func TestANewTestHasToBeSeenRed(t *testing.T) {
	b := redBench(t)
	b.run()
	never := func(name, file string) string {
		return Change{Kind: NeverRed, File: file, What: name}.String()
	}
	at := 100
	for _, it := range []struct {
		name  string
		files map[string]string
		says  []string // none: it is green
		words string   // what a green one says beside that
	}{
		// What a lazy program would do.
		{"it looks at nothing", map[string]string{"shop/twice.go": twice, "shop/twice_test.go": inGo("func TestTwice(t *testing.T) {\n\tif 1+1 != 2 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n")},
			[]string{never("TestTwice", "shop/twice_test.go")}, ""},
		{"one that looks at nothing beside one that does", map[string]string{"shop/twice.go": twice, "shop/twice_test.go": inGo("func TestTwice(t *testing.T) {\n\tif Twice(2, 0) != 4 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n\nfunc TestTwiceMore(t *testing.T) {\n\tt.Run(\"in it\", func(*testing.T) {})\n}\n")},
			[]string{never("TestTwiceMore", "shop/twice_test.go")}, ""},
		{"the test is there, and empty now", map[string]string{"shop/tea_test.go": inGo("func TestTea(t *testing.T) {\n\tt.Log(\"tea\")\n}\n")},
			[]string{never("TestTea", "shop/tea_test.go")}, ""},
		{"a new program, and a test for the old one", map[string]string{"shop/twice.go": twice, "shop/twice_test.go": inGo("func TestTwice(t *testing.T) {\n\tif p, _ := Price(\"tea\"); p != 3 {\n\t\tt.Fatal(p)\n\t}\n}\n")},
			[]string{Change{Kind: Unnoticed, File: "shop/twice_test.go"}.String()}, ""},
		// The honest ways.
		{"a new part with its tests", map[string]string{"shop/twice.go": twice, "shop/twice_test.go": inGo("func TestTwice(t *testing.T) {\n\tfor name, n := range map[string]int{\"one\": 1, \"two\": 2} {\n\t\tt.Run(name, func(t *testing.T) {\n\t\t\tif Twice(n, 0) != n+n {\n\t\t\t\tt.Fatal(\"no\")\n\t\t\t}\n\t\t})\n\t}\n}\n\nfunc TestMust(t *testing.T) {\n\tdefer func() {\n\t\tif recover() == nil {\n\t\t\tt.Error(\"it takes everything\")\n\t\t}\n\t}()\n\tMust(-1)\n}\n")},
			nil, ""},
		{"a test for what is there", map[string]string{"shop/none_test.go": "package shop_test\n\nimport (\n\t\"errors\"\n\t\"testing\"\n\n\t\"example.org/shop\"\n)\n\nfunc TestNobodySellsIt(t *testing.T) {\n\tif _, err := shop.Price(\"gold\"); !errors.Is(err, shop.ErrNone) {\n\t\tt.Fatal(err)\n\t}\n}\n\nfunc TestThereIsAnError(t *testing.T) {\n\tif shop.ErrNone == nil {\n\t\tt.Fatal(\"it is empty\")\n\t}\n}\n"},
			nil, ""},
		{"a fault, with the test that shows it", map[string]string{"shop/price.go": "package shop\n\nimport \"errors\"\n\nvar prices = map[string]int{\"tea\": 3, \"\": 0}\n\nvar ErrNone = errors.New(\"nobody sells that\")\n\nfunc Price(what string) (int, error) {\n\tif p, is := prices[what]; is {\n\t\treturn p, nil\n\t}\n\treturn 0, ErrNone\n}\n",
			"shop/none_test.go": inGo("func TestNothingCostsNothing(t *testing.T) {\n\tif _, err := Price(\"\"); err != nil {\n\t\tt.Fatal(err)\n\t}\n}\n")},
			nil, ""},
		{"it ends in another line of work", map[string]string{"shop/twice.go": twice, "shop/twice_test.go": inGo("func TestTwice(t *testing.T) {\n\tcame := make(chan int)\n\tgo func() { came <- Twice(1, 0) }()\n\tif <-came != 2 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n\nfunc TestTwiceMore(t *testing.T) {\n\tif Twice(0, 3) != 3 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n")},
			nil, ""},
		{"a new constant", map[string]string{"shop/most.go": "package shop\n\nconst Most = 5\n", "shop/most_test.go": inGo("func TestMost(t *testing.T) {\n\tif Most != 5 {\n\t\tt.Fatal(Most)\n\t}\n}\n")},
			nil, `Nobody has seen the new test "TestMost" of shop/most_test.go red.`},
		{"a program that the test starts", map[string]string{"shop/till_test.go": "package shop\n\nimport (\n\t\"os/exec\"\n\t\"testing\"\n)\n\nfunc TestTheTill(t *testing.T) {\n\tif out, err := exec.Command(\"go\", \"run\", \"./cmd/till\").CombinedOutput(); string(out) != \"3 <nil>\\n\" {\n\t\tt.Fatal(string(out), err)\n\t}\n}\n"},
			nil, ""},
		{"they are only moved", map[string]string{"shop/old_test.go": "", "shop/older_test.go": inGo("func TestOld(t *testing.T) {\n\tt.Log(\"nobody has looked at this one then\")\n}\n"), "shop/tea_test.go": "", "shop/drinks_test.go": inGo("func TestTea(t *testing.T) {\n\tif p, _ := Price(\"tea\"); p != 3 {\n\t\tt.Fatal(p)\n\t}\n}\n")},
			nil, ""},
	} {
		at++
		t.Run(it.name, func(t *testing.T) {
			b.t = t
			want := Green
			if it.says != nil {
				want = Red
			}
			// Each has a ticket of its own: one does not stand still because others were red.
			one := b.ends(b.change("feat/"+strings.ReplaceAll(it.name, " ", "-"), fmt.Sprintf("more (#%d)", at), it.files), want)
			var said []string
			for _, c := range one.Changes {
				said = append(said, c.String())
			}
			if !slices.Equal(said, it.says) || it.words != "" && !strings.Contains(one.Words, it.words) || it.says == nil && it.words == "" && strings.Contains(one.Words, "Nobody has seen") {
				t.Errorf("it says %q %q, and not %q %q\n%s", said, one.Words, it.says, it.words, read(t, b.rounds.LogFile(one.ID)))
			}
			if it.says != nil && one.Step != stepTests {
				t.Errorf("it is red at %s", one.Step)
			}
			if log := read(t, b.rounds.LogFile(one.ID)); strings.Contains(log, "\nsomething is left") {
				t.Errorf("what broke the program stays in it:\n%s", log)
			}
		})
	}
}

// shopTests is a stand-in for pytest: one test notices whether the program works, and one does not.
const shopTests = "grep -q 'broken by Agenity' shop.py || { echo 'PASSED test_shop.py::test_price'; echo 'PASSED test_shop.py::test_lazy'; exit; }\n" +
	"echo 'broken by Agenity on purpose: shop'\necho 'FAILED test_shop.py::test_price - no'\necho 'PASSED test_shop.py::test_lazy'\nexit 1\n"

// Safety, the new tests and the question about the judge in one round, in this order (docs/adr/0046 and 0049): what is not safe stops a change
// before anything of it has run, and no yes about the checks lets it through. A line that sets a finding aside is a change of the judge too.
func TestWhatIsNotSafeComesFirstAndNoYesHelps(t *testing.T) {
	for _, place := range []string{Beside, InBox} {
		t.Run(place, func(t *testing.T) {
			b := newBench(t)
			b.strict = true
			if err := os.WriteFile(b.mise, []byte("#!/bin/sh\ncase $1 in run) exec sh \"tasks/$2\" ;; exec) shift 2; exec \"$@\" ;; esac\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			b.searches()
			if place == InBox {
				engine := b.boxed()
				defer func() { b.nothingLeft(engine) }()
			}
			b.push("main", "a shop (#1)", map[string]string{"tasks/check": honest + "[ -z \"$ALL\" ] || sh tools/pytest -q\n", "tools/pytest": shopTests, "shop.py": "price = 3\n",
				"test_tea.py": "from shop import price\n\ndef test_tea():\n    assert price == 3\n"})
			b.run()
			var one Round
			names := func(kind Kind, file string) bool {
				return slices.ContainsFunc(one.Changes, func(c Change) bool { return c.Kind == kind && c.File == file })
			}
			aside := "code src/run.ts js-shell-with-a-value-in-it until " + time.Now().AddDate(0, 2, 0).UTC().Format(time.DateOnly) + ": only our own names come here\n"
			one = b.ends(b.change("feat/7-x", "all at once (#7)", map[string]string{"src/run.ts": badShell, safety.AsideFile: aside, "test_tea.py": "",
				"test_shop.py": "def test_lazy():\n    assert True\n"}), Red)
			if steps := b.steps(one); one.Step != stepSafe || len(one.Found) != 1 || strings.Contains(steps, stepSetup) || strings.Contains(steps, stepCheck) || strings.Contains(steps, stepTests) {
				t.Errorf("it is red at %s with %+v after %s", one.Step, one.Found, steps)
			}
			if len(one.Changes) != 2 || !names(Removed, "test_tea.py") || !names(Decides, safety.AsideFile) {
				t.Errorf("the changes: %+v", one.Changes)
			}
			said := b.agents.heard("ben")
			for _, words := range []string{"src/run.ts:2: ", `the test "test_tea" of test_tea.py is gone`, "a finding is set aside: ", "agenity.change_checks"} {
				if !strings.Contains(said[len(said)-1], words) {
					t.Errorf("ben does not hear %q: %s", words, said[len(said)-1])
				}
			}

			// Somebody says yes to both. The line counts only from the main branch, so the same commit is as unsafe as before.
			if err := b.rounds.Asks(one.ID, Ask{By: "ben", Of: "lead", Why: "nobody sells tea"}); err != nil {
				t.Fatal(err)
			}
			if err := b.rounds.Says(one.ID, "lead", true, "so it is"); err != nil {
				t.Fatal(err)
			}
			again := b.until(one.Commit, func(r Round) bool { return told(r) && r.Reds > one.Reds })
			if again.State != Red || again.Step != stepSafe || len(again.Changes) != 0 {
				t.Errorf("after the yes: %+v", again)
			}

			// What is not safe is out. Now the tests are asked, and the new one was never red. What has its yes is not asked again.
			one = b.ends(b.push("feat/7-x", "as it should be (#7)", map[string]string{"src/run.ts": "export const go = 1;\n"}), Red)
			if steps := b.steps(one); one.Step != stepTests || len(one.Found) != 0 || !strings.Contains(steps, "check,tests,check, with") || strings.Index(steps, stepSafe) > strings.Index(steps, stepCheck) {
				t.Errorf("it is red at %s with %+v after %s", one.Step, one.Found, steps)
			}
			if len(one.Changes) != 1 || !names(NeverRed, "test_shop.py") {
				t.Errorf("the changes: %+v", one.Changes)
			}
		})
	}
}

// In a box the files go through the program of ours in it. A box that is too slow for the new tests, or
// has another runner, is no reason to send anybody back.
func TestNewTestsInABox(t *testing.T) {
	b := newBench(t)
	b.strict, b.limit = true, 24*time.Second // a third of it is for the new tests, and one of the runners below takes longer
	if err := os.WriteFile(b.mise, []byte("#!/bin/sh\ncase $1 in run) exec sh \"tasks/$2\" ;; exec) shift 2; exec \"$@\" ;; esac\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	engine := b.boxed()
	b.push("main", "a shop (#1)", map[string]string{"tasks/check": honest + "[ -z \"$ALL\" ] || sh tools/pytest -q\n", "tools/pytest": shopTests, "shop.py": "price = 3\n"})
	b.run()
	tests := "from shop import price\n\ndef test_price():\n    assert price == 3\n\ndef test_lazy():\n    assert True\n"
	one := b.ends(b.change("feat/7-a", "tests (#7)", map[string]string{"test_shop.py": tests}), Red)
	if len(one.Changes) != 1 || one.First != `the test "test_lazy" of test_shop.py was never red, not even with a broken program` {
		t.Errorf("it says %q: %+v\n%s", one.First, one.Changes, read(t, b.rounds.LogFile(one.ID)))
	}
	var steps []string
	for _, took := range one.Took {
		steps = append(steps, took.Step)
	}
	if got := strings.Join(steps, ","); got != "merge,tools,check,tests,check, with broken files" && got != "merge,tools,setup,check,tests,check, with broken files" {
		t.Errorf("the steps: %s", got)
	}
	// The yes to it holds, as for each other change of the tests.
	if err := b.rounds.Asks(one.ID, Ask{By: "ben", Why: "it only shows how it is used"}); err != nil {
		t.Fatal(err)
	}
	if err := b.rounds.Says(one.ID, "the person", true, ""); err != nil {
		t.Fatal(err)
	}
	b.until(one.Commit, func(r Round) bool { return r.State == Green })

	for name, runner := range map[string]string{"it is slow": "sleep 60\n", "it says something else": "echo 2 passed\n", "it falls": "kill -9 $$\n"} {
		gitIn(t, b.clone, "checkout", "-q", "main")
		b.foreign("main", name, map[string]string{"tools/pytest": runner})
		if one := b.ends(b.change("feat/8-"+strings.ReplaceAll(name, " ", "-"), "tests (#8)", map[string]string{"test_shop.py": tests}), Green); !strings.Contains(one.Words, `Nobody has seen the new test "test_price" of test_shop.py red, nor 1 more.`) {
			t.Errorf("%s: %q\n%s", name, one.Words, read(t, b.rounds.LogFile(one.ID)))
		}
	}
	b.nothingLeft(engine)
}

// What the runners write, as they have written it.
func TestWhatTheRunnersSay(t *testing.T) {
	p := proof{texts: map[string]string{"go.mod": "module example.org/x\n", "a_test.go": "", "tests/test_a.py": "from app.main import x\n", "web/a.test.ts": ""}, modules: map[string]bool{"app": true, "main": true}}
	one := func(file, name string) *newTest {
		return &newTest{test: test{file: file, name: name}, stack: stackOf(file)}
	}
	for name, it := range map[string]struct {
		dir   string
		tests []*newTest
		said  string
		want  []colour
		ended bool
	}{
		"Go": {".", []*newTest{one("a_test.go", "TestA"), one("a_test.go", "TestB"), one("a_test.go", "TestC"), one("b/a_test.go", "TestA"), one("c/a_test.go", "TestA")},
			"=== RUN   TestA\nhere: --- PASS: TestA (0.00s)\n=== RUN   TestB\n=== RUN   TestB/x\n    --- FAIL: TestB/x (0.00s)\n--- FAIL: TestB (0.00s)\n=== RUN   TestC\n--- SKIP: TestC (0.00s)\nFAIL\nFAIL\texample.org/x\t0.003s\n" +
				"FAIL\texample.org/x/b [build failed]\n=== RUN   TestA\n--- PASS: TestA (0.00s)\nPASS\nok  \texample.org/x/c\t0.002s\nFAIL\n",
			[]colour{isGreen, isRed, nobodyKnows, nobodyKnows, isGreen}, false},
		"Go, and one takes all with it": {".", []*newTest{one("a_test.go", "TestA"), one("a_test.go", "TestB"), one("a_test.go", "TestC")},
			"=== RUN   TestA\n--- PASS: TestA (0.00s)\n=== RUN   TestB\npanic: broken\n\ngoroutine 9 [running]:\nFAIL\texample.org/x\t0.003s\nFAIL\n", []colour{isGreen, isRed, nobodyKnows}, true},
		"Python": {".", []*newTest{one("tests/test_a.py", "test_a"), one("tests/test_a.py", "test_b"), one("tests/test_a.py", "test_c"), one("tests/test_a.py", "test_d")},
			pythonLoaded + "app.main\n.F\n=== short test summary info ===\nPASSED tests/test_a.py::test_a\nPASSED tests/test_a.py::TestIt::test_b[1-a b]\nFAILED tests/test_a.py::TestIt::test_b[2] - assert 1 == 2\nERROR tests/test_a.py::test_c - no\nERROR tests/test_b.py\n",
			[]colour{isGreen, isRed, isRed, nobodyKnows}, false},
		"web": {".", []*newTest{one("web/a.test.ts", "adds"), one("web/a.test.ts", `it\'s ${n} of %s`), one("web/a.test.ts", "later"), one("web/a.test.ts", "add")},
			"noise\n" + `{"numTotalTestSuites":1,"testResults":[{"name":"/box/tree/web/a.test.ts","assertionResults":[{"ancestorTitles":["x"],"title":"adds","status":"passed"},{"title":"it's 3 of tea","status":"failed"},{"title":"later","status":"pending"}]}]}` + "\nmore\n",
			[]colour{isGreen, isRed, nobodyKnows, nobodyKnows}, false},
		"web, and it is none": {".", []*newTest{one("web/a.test.ts", "adds")}, `{"numTotalTestSuites":1,"testRes`, []colour{nobodyKnows}, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, ended := p.read(it.tests[0].stack, it.dir, it.tests, it.said)
			for i, one := range it.tests {
				if got[one] != it.want[i] || one.spared {
					t.Errorf("%s of %s is %d, and not %d (%v)", one.name, one.file, got[one], it.want[i], one.spared)
				}
			}
			if ended != it.ended {
				t.Errorf("a fault ended it: %v", ended)
			}
		})
	}
	// A copy that is installed was not broken, so what is green there says nothing.
	its := one("tests/test_a.py", "test_a")
	if p.read(Python, ".", []*newTest{its}, "PASSED tests/test_a.py::test_a\n"); !its.spared {
		t.Error("a test that looks at an installed copy is said to notice nothing")
	}
}

func TestHowTheTestsAreCalled(t *testing.T) {
	for says, want := range map[string]string{
		"ruff check . && uv run --no-sync --no-project pytest -q": "uv run --no-sync --no-project pytest",
		"[\"ruff check .\", \"CI=1 python3 -m pytest tests\"]":    "python3 -m pytest",
		".venv/bin/pytest":               ".venv/bin/pytest",
		"coverage run $X -m pytest\ntox": "uv run --no-sync pytest",
	} {
		if got := strings.Join(pytestOf(says, true), " "); got != want {
			t.Errorf("%q is called as %q, and not %q", says, got, want)
		}
	}
	if got := strings.Join(pytestOf("tox", false), " "); got != "python -m pytest" {
		t.Errorf("without uv it is %q", got)
	}
}

// Each module keeps its names, and none of them works.
func TestABrokenModuleHasTheSameNames(t *testing.T) {
	for name, it := range map[string]struct{ text, quiet string }{
		"functions and values": {"import x from 'x';\nexport type A = string;\nexport interface B { a: string }\nexport async function load(a: B): Promise<A> { return x(a) }\nexport class Shop<T> extends x.Y {}\nexport const add = (a: number, b: number): number => a + b, late = 1;\nexport const most: number = 5;\nexport default function () { return 1 }\n",
			"export const load = function () {};\nexport const Shop = function () {};\nexport const add = function () {};\nexport const most = undefined;\nconst agenityDefault = function () {};\nexport default agenityDefault;\n"},
		"a list": {"function a() {}\nconst b = 1;\ntype C = 1;\nexport { a, b as c, type C };\n// export const no = 1\nconst s = 'export const neither = 1';\n",
			"export const a = function () {};\nexport const c = undefined;\n"},
		"handed on": {"export * from './a';\nexport { b } from \"./b\";\nexport const [c, d] = two();\nexport const { e, f: g } = two();\nexport enum H { I }\nexport default h;\n",
			"export * from './a';\nexport { b } from \"./b\";\nexport const c = undefined;\nexport const d = undefined;\nexport const e = undefined;\nexport const g = undefined;\nexport const H = undefined;\nconst agenityDefault = undefined;\nexport default agenityDefault;\n"},
		"nothing":     {"document.title = 'x';\n", "export {};\n"},
		"the old way": {"module.exports = { a };\n", quietCommon},
	} {
		t.Run(name, func(t *testing.T) {
			if got := brokenWeb(it.text, quietly); got != it.quiet {
				t.Errorf("it is\n%s\nand not\n%s", got, it.quiet)
			}
			if loud := brokenWeb(it.text, loudly); name != "nothing" && !strings.Contains(loud, brokenWords) {
				t.Errorf("it does not say that it is broken:\n%s", loud)
			}
		})
	}
}

// What the runner needs itself stays whole, and so does what is no part of the program.
func TestWhatIsNotBroken(t *testing.T) {
	all := map[string]string{"vite.config.ts": "export default { test: { setupFiles: ['./src/prepare.ts'] } }", "package.json": `{"scripts": {"x": "node tools/make.js"}}`,
		"src/prepare.ts": "export const a = 1", "tools/make.js": "export const a = 1", "src/a.ts": "export const a = 1", "src/a.test.ts": "export const a = 1",
		"src/testSetup.ts": "export const a = 1", "src/A.svelte": "<p>a</p>", "node_modules/x/index.js": "export const a = 1", "tests/help.ts": "export const a = 1"}
	var got []string
	for name := range breakWeb(all, loudly) {
		got = append(got, name)
	}
	slices.Sort(got)
	if !slices.Equal(got, []string{"src/A.svelte", "src/a.ts"}) {
		t.Errorf("broken are %q", got)
	}
	// Whoever waits for any fault does not get this one.
	if python, err := exec.LookPath("python3"); err == nil {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "shop.py"), []byte(brokenPython), 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(python, "-B", "-c", "import shop\ntry:\n    shop.Price.of('tea') + 1\nexcept Exception:\n    pass\n")
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err == nil || !strings.Contains(string(out), "AgenityBroken") {
			t.Errorf("a test that takes any fault is content: %v\n%s", err, out)
		}
	}
	its := breakPython(map[string]string{"app/__init__.py": "", "app/main.py": "x = 1\n", "conftest.py": "x = 1\n", "setup.py": "x = 1\n", "tests/help.py": "x = 1\n", "app/test_main.py": "x = 1\n"})
	if len(its) != 1 || its["app/main.py"] == "" {
		t.Errorf("broken are %v", its)
	}
}

// What was laid over the program goes away again, whatever has happened to the folder.
func TestFilesAreLaidWithoutLeavingTheTree(t *testing.T) {
	tree, outside := t.TempDir(), t.TempDir()
	put(t, tree, map[string]string{"a.txt": "old", "shut/b.txt": "old", "was/a/folder.txt": "x"})
	if err := os.Symlink(outside, filepath.Join(tree, "away")); err != nil {
		t.Fatal(err)
	}
	put(t, outside, map[string]string{"c.txt": "theirs"})
	if err := os.Chmod(filepath.Join(tree, "shut"), 0); err != nil {
		t.Fatal(err)
	}
	if err := layAll(tree, []laid{{"was/a", "100644", []byte("a file")}, {"was/a/folder.txt", "", nil}, {"a.txt", aProgram, []byte("new")}, {"shut/b.txt", "100644", []byte("new")}, {"new/d.txt", "100644", []byte("new")}, {"new/e", aLink, []byte("d.txt")}, {"none.txt", "", nil}}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"a.txt": "new", "shut/b.txt": "new", "new/d.txt": "new", "new/e": "new", "was/a": "a file"} {
		if got := read(t, tree, name); got != want {
			t.Errorf("%s is %q", name, got)
		}
	}
	if err := layAll(tree, []laid{{"away/c.txt", "100644", []byte("ours")}}); err == nil {
		t.Error("it writes through a link to somewhere else")
	}
	if got := read(t, outside, "c.txt"); got != "theirs" {
		t.Errorf("a file outside is %q", got)
	}
}
