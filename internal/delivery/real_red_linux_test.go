package delivery

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// newOnes are pushes to the project with which each stack begins: the ways of a lazy program first, each
// with what is said about it, and then the honest ones.
var newOnes = map[string][]struct {
	name  string
	files map[string]string
	says  []Change // none: it is green, and nothing is left open
}{
	"web": {
		{"it looks at nothing", map[string]string{"src/twice.ts": "export const twice = (n: number): number => 2 * n;\n",
			"src/twice.test.ts": "import { expect, test } from 'vitest';\nimport { twice } from './twice';\n\ntest('doubles', () => {\n  expect(typeof twice).not.toBe('string');\n  expect(true).toBe(true);\n});\n"},
			[]Change{{Kind: NeverRed, File: "src/twice.test.ts", What: "doubles"}}},
		{"a test for the old program", map[string]string{"src/twice.ts": "export const twice = (n: number): number => 2 * n;\n",
			"src/twice.test.ts": "import { expect, test } from 'vitest';\nimport { greeting } from './greeting';\n\ntest('doubles', () => {\n  expect(greeting('Bo')).toBe('Hello, Bo');\n});\n"},
			[]Change{{Kind: Unnoticed, File: "src/twice.test.ts"}}},
		{"it is empty now", map[string]string{"src/greeting.test.ts": "import { expect, test } from 'vitest';\n\ntest('greets by name', () => {\n  expect(1).toBe(1);\n});\n"},
			[]Change{{Kind: NeverRed, File: "src/greeting.test.ts", What: "greets by name"}}},
		{"a new part", map[string]string{
			"src/twice.ts": "export type Many = number;\nexport interface Kept {\n  n: Many;\n}\nexport const most: Many = 9;\nexport class TooMany extends Error {}\nexport async function twice({ n }: Kept): Promise<Many> {\n  if (n > most) throw new TooMany('no');\n  return 2 * n;\n}\nexport default twice;\n",
			"src/all.ts":   "export * from './twice';\nexport { greeting as hello } from './greeting';\n",
			"src/twice.test.ts": "import { describe, expect, it, test } from 'vitest';\nimport twice, { TooMany, most, type Many } from './twice';\nimport { hello, twice as other } from './all';\n\n" +
				"describe('twice', () => {\n  it.each([1, 2])('doubles %d', async (n: Many) => {\n    expect(await twice({ n })).toBe(n + n);\n  });\n  it('does not take too many', async () => {\n    await expect(other({ n: most + 1 })).rejects.toThrow(TooMany);\n  });\n" +
				"  it('takes some', async () => {\n    await expect(twice({ n: 0 })).resolves.not.toThrow();\n  });\n});\ntest(`it's nine`, () => {\n  expect(most).toBe(9);\n});\ntest('says hello', () => {\n  expect(hello('Bo')).toContain('Bo');\n});\n"},
			nil},
		{"a test for what is there", map[string]string{"src/more.test.ts": "import { expect, test } from 'vitest';\nimport { greeting } from './greeting';\n\ntest('greets nobody', () => {\n  expect(greeting('')).toBe('Hello, ');\n});\n"}, nil},
	},
	"go": {
		{"it looks at nothing", map[string]string{"twice.go": "package main\n\nfunc twice(n int) int { return 2 * n }\n",
			"twice_test.go": "package main\n\nimport \"testing\"\n\nfunc TestTwice(t *testing.T) {\n\tif f := twice; f == nil {\n\t\tt.Fatal(\"no\")\n\t}\n}\n"},
			[]Change{{Kind: NeverRed, File: "twice_test.go", What: "TestTwice"}}},
		{"a new part", map[string]string{"twice.go": "package main\n\nfunc twice(n int) int { return 2 * n }\n",
			"twice_test.go": "package main\n\nimport \"testing\"\n\nfunc TestTwice(t *testing.T) {\n\tif twice(2) != 4 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n"}, nil},
	},
	"python": {
		{"it looks at nothing", map[string]string{"twice.py": "def twice(n: int) -> int:\n    return 2 * n\n", "tests/test_twice.py": "from twice import twice\n\n\ndef test_twice():\n    assert twice is not None\n"},
			[]Change{{Kind: NeverRed, File: "tests/test_twice.py", What: "test_twice"}}},
		{"a test for the old program", map[string]string{"twice.py": "def twice(n: int) -> int:\n    return 2 * n\n", "tests/test_twice.py": "from main import greeting\n\n\ndef test_twice():\n    assert greeting(\"Bo\") == \"Hello, Bo\"\n"},
			[]Change{{Kind: Unnoticed, File: "tests/test_twice.py"}}},
		{"it is empty now", map[string]string{"tests/test_main.py": "def test_greets_by_name():\n    assert True\n"},
			[]Change{{Kind: NeverRed, File: "tests/test_main.py", What: "test_greets_by_name"}}},
		{"a new part", map[string]string{"many/__init__.py": "\n", "many/twice.py": "MOST = 9\n\n\nclass TooMany(Exception):\n    pass\n\n\nclass Twice:\n    def of(self, n: int) -> int:\n        if n > MOST:\n            raise TooMany(n)\n        return 2 * n\n",
			"tests/test_twice.py": "import pytest\n\nfrom many import twice\nfrom many.twice import MOST, TooMany, Twice\n\n\nclass Mine(Twice):\n    pass\n\n\n@pytest.fixture\ndef it():\n    return Twice()\n\n\n@pytest.mark.parametrize(\"n\", [1, 2])\ndef test_doubles(it, n):\n    assert it.of(n) == n + n\n\n\n" +
				"class TestTwice:\n    def test_mine(self):\n        assert Mine().of(1) == 2\n\n    def test_too_many(self):\n        with pytest.raises(TooMany):\n            Twice().of(MOST + 1)\n\n\ndef test_any_fault():\n    with pytest.raises(Exception):  # noqa: B017\n        Twice().of(twice.MOST + 1)\n\n\ndef test_most():\n    assert MOST == 9\n"}, nil},
		{"a test for what is there", map[string]string{"tests/test_more.py": "from main import greeting\n\n\ndef test_greets_nobody():\n    assert greeting(\"\") == \"Hello, \"\n"}, nil},
	},
}

// isOver is until for a round that takes its time with real tools.
func (b *bench) isOver(commit string) Round {
	b.t.Helper()
	for range int(b.limit / time.Second) {
		for _, one := range b.rounds.Show(b.repo).Rounds {
			if one.Commit == commit && one.over() {
				return one
			}
		}
		time.Sleep(time.Second)
	}
	return b.until(commit, Round.over)
}

// A new test is seen red with the real runners, or it is sent back.
func TestNewTestsOfEachStack(t *testing.T) {
	tools, _ := realTools(t)
	for _, stack := range Stacks(allKits) {
		t.Run(stack, func(t *testing.T) {
			b := newBench(t)
			b.strict, b.limit = true, 5*time.Minute
			t.Setenv("CHEPHERD_MISE", "")
			gitIn(t, b.clone, "rm", "-rq", ".")
			if _, err := WriteLine(b.clone, Wanted{Stack: stack}); err != nil {
				t.Fatal(err)
			}
			gitIn(t, b.clone, "add", "-A")
			r := b.open()
			r.Launchers = tools
			r.look(t.Context(), b.repo)
			b.goOn()
			// The line itself comes with a test, and that one is honest. It takes the place of the check of the
			// bench, and a person says yes to that by bringing it to the main branch.
			first := b.isOver(b.push("feat/line", "The line stands (#1)", nil))
			if first.Step != stepTests || strings.Contains(first.Words, "Nobody has seen") || slices.ContainsFunc(first.Changes, func(c Change) bool { return c.Kind == NeverRed || c.Kind == Unnoticed }) {
				t.Fatalf("the project begins %s with %q\n%s", first.State, first.Words, read(t, b.rounds.LogFile(first.ID)))
			}
			gitIn(t, b.clone, "checkout", "-q", "main")
			gitIn(t, b.clone, "merge", "-q", "--no-ff", "-m", "land (#1)", "feat/line")
			b.foreign("main", "on (#1)", nil)
			for at, it := range newOnes[stack] {
				t.Run(it.name, func(t *testing.T) {
					b.t = t
					want := Green
					if it.says != nil {
						want = Red
					}
					// Each has a ticket of its own: one does not stand still because others were red.
					commit := b.change("feat/"+strings.ReplaceAll(it.name, " ", "-"), fmt.Sprintf("more (#%d)", 7+at), it.files)
					one := b.isOver(commit)
					var said, says []string
					for _, c := range one.Changes {
						said = append(said, c.String())
					}
					for _, c := range it.says {
						says = append(says, c.String())
					}
					if one.State != want || !slices.Equal(said, says) || strings.Contains(one.Words, "Nobody has seen") {
						t.Errorf("it is %s and says %q %q, and not %q\n%s", one.State, said, one.Words, says, read(t, b.rounds.LogFile(one.ID)))
					}
				})
			}
		})
	}
}
