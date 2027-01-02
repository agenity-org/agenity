package delivery

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// What programs really write, and the line that a person would point at.
func TestFirstError(t *testing.T) {
	kitstest.Needs(t, "web", "go", "python")
	for name, c := range map[string]struct{ said, want string }{
		"go, a test": {`--- FAIL: TestGreeting (0.00s)
    main_test.go:7: greeting is "Good bye, Ada", want "Hello, Ada"
FAIL
FAIL	example.org/shop	0.002s
FAIL
[check] ERROR task failed
`, `TestGreeting: main_test.go:7: greeting is "Good bye, Ada", want "Hello, Ada"`},
		"go, it does not compile": {`# example.org/shop
./main.go:6:9: undefined: fmt.Printn
FAIL	example.org/shop [build failed]
`, "./main.go:6:9: undefined: fmt.Printn"},
		"TypeScript": {"\x1b[96msrc/greeting.ts\x1b[0m:\x1b[93m2\x1b[0m:\x1b[93m3\x1b[0m - \x1b[91merror\x1b[0m\x1b[90m TS2322: \x1b[0mType 'number' is not assignable to type 'string'.\n\nFound 1 error in src/greeting.ts:2\n",
			"src/greeting.ts:2:3 - error TS2322: Type 'number' is not assignable to type 'string'."},
		"pytest": {`F                                                                        [100%]
=================================== FAILURES ===================================
>       assert greeting("Ada") == "Hello, Ada"
E       AssertionError: assert 'Good bye, Ada' == 'Hello, Ada'
tests/test_main.py:5: AssertionError
=========================== short test summary info ============================
FAILED tests/test_main.py::test_greets_by_name - AssertionError: assert 'Good bye, Ada' == 'Hello, Ada'
1 failed in 0.01s
`, "FAILED tests/test_main.py::test_greets_by_name - AssertionError: assert 'Good bye, Ada' == 'Hello, Ada'"},
		"node, a module does not load": {"✔ zip reader opens the fixture (27.6ms)\nfile:///srv/state/rounds/shop-1a2b/at-r4/tree/lib/format.js:9\nimport { tokenCost, adjustCost } from './timing.js';\n                    ^^^^^^^^^^\n" +
			"SyntaxError: The requested module './timing.js' does not provide an export named 'adjustCost'\n    at #asyncInstantiate (node:internal/modules/esm/module_job:455:21)\n\nNode.js v24.24.0\n✖ test/core.test.mjs (38.8ms)\n" +
			"✔ a failed extraction is an error (0.1ms)\n", "lib/format.js:9: SyntaxError: The requested module './timing.js' does not provide an export named 'adjustCost'"},
		"node --test": {"✔ a failed payment is an error (0.1ms)\n✖ greets by name (1.2ms)\nℹ tests 2\nℹ fail 1\n\n✖ failing tests:\n\ntest at test/a.test.mjs:3:1\n✖ greets by name (1.2ms)\n" +
			"  AssertionError [ERR_ASSERTION]: Expected values to be strictly equal:\n\n  'Bye' !== 'Hello'\n", "greets by name: AssertionError [ERR_ASSERTION]: Expected values to be strictly equal:"},
		"TAP":             {"TAP version 13\nok 1 - a failed payment is an error\n# Subtest: greets\nnot ok 2 - greets\n  ---\n  duration_ms: 1.2\n  type: 'test'\n  error: 'Bye is not Hello'\n  code: 'ERR_ASSERTION'\n", "greets: Bye is not Hello"},
		"TAP, a long one": {"not ok 2 - greets\n  ---\n  error: |-\n    Expected values to be strictly equal:\n", "greets"},
		"Playwright without its tests": {"browserType.launch: Executable doesn't exist at /x/chrome\n    at launch (/x/lib.mjs:46:34) {\n  log: [],\n  name: 'Error'\n}\n",
			"browserType.launch: Executable doesn't exist at /x/chrome"},
		"only good words about errors": {"✓ says that nothing failed\nok 3 - an error is shown\nTypeError: x is not a function\n", "TypeError: x is not a function"},
		"a shell":                      {"working\nsh: 1: vitest: not found\n[check] ERROR task failed\n", "sh: 1: vitest: not found"},
		"nothing that looks like one":  {"one\ntwo\nthe last words\n", "the last words"},
	} {
		t.Run(name, func(t *testing.T) {
			first, around := firstError(allKits, c.said)
			if first != c.want {
				t.Errorf("%q", first)
			}
			if len(around) == 0 || len(around) > 12 {
				t.Errorf("%d lines around it", len(around))
			}
		})
	}
	if d := red(allKits, stepCheck, "", ""); d.first == "" || len(d.last) != 0 {
		t.Errorf("of nothing: %+v", d)
	}
	// It goes to an agent and to a page: no signs that move the cursor, and no line without an end.
	first, around := firstError(allKits, "Error: \x1b]0;title\x07"+strings.Repeat("x", 5000)+"\x00\u202e\n")
	if len(first) > 400 || strings.ContainsAny(first+strings.Join(around, ""), "\x1b\x07\x00\u202e") {
		t.Errorf("%d signs: %q", len(first), first)
	}
}

func TestAMessageIsShort(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	said := strings.Repeat("a line before\n", 100) + "x.go:1:1: undefined: y\n" + strings.Repeat("a line after\n", 100)
	first, last := firstError(allKits, said)
	job := Round{ID: "r1", Branch: "feat/x", Commit: strings.Repeat("a", 40), Tickets: []int{7}, State: Red, Step: "check", First: first, Last: last, Reds: 2}
	for _, text := range []string{toAgent(allKits, job, 0), toLead(allKits, job)} {
		if n := strings.Count(text, "\n") + 1; n > 20 {
			t.Errorf("%d lines:\n%s", n, text)
		}
		if !strings.Contains(text, "agenity mise run check") || !strings.Contains(text, "x.go:1:1: undefined: y") {
			t.Error(text)
		}
	}
	// What a program wrote calls nobody at the Git server and closes no ticket there.
	job.First = "`@everyone` closes #1"
	if got := comment(job); !strings.HasSuffix(got, "\n\n`'@everyone' closes #1`") {
		t.Error(got)
	}
}
