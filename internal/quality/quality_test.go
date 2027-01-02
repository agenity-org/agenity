package quality

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/agenity-org/agenity/connectors"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/safety"
)

var allKits = kits.All()

// ran is what a check has run.
func ran(run, red, skipped int, tools ...string) kits.Ran {
	return kits.Ran{Run: run, Red: red, Skipped: skipped, Tools: tools}
}

func TestWaysThroughAFunction(t *testing.T) {
	kitstest.Needs(t, "web", "go", "python")
	type function struct {
		name string
		ways int
	}
	for name, c := range map[string]struct {
		file, text string
		want       []function
	}{
		"Go": {"a.go", `package a
func (s *Shop) sell(n int) int {
	for i := range n {                    // 2
		if i > 1 && n > 2 || i == 7 {     // 5
			continue
		}
		switch { case i == 1: case i == 2: default: } // 7
	}
	func() { if n > 1 { return } }()      // 8
	select { case <-c: default: }         // 9
	return n
}
func none()
func one() { /* if for */ _ = "if a && b" }
`, []function{{"Shop.sell", 9}, {"one", 1}}},
		"Python": {"a.py", `
class Shop:
    def sell(self, n):  # if and or
        """if this
def not_one(): and that"""
        for i in range(n):
            if i > 1 and n > 2 \
                or i == 7:
                continue
            elif i: pass
            else: pass
        def inner():
            while True:
                pass
        call(
if_all_is(
), "or", [x for x in y if x])
        match n:
            case 1: pass
            case _: pass
        try: pass
        except (A, B): pass

async def later():
    return 'it\'s an if'
x = 1 if y else 2
`, []function{{"sell", 10}, {"inner", 2}, {"later", 1}}},
		"JavaScript": {"a.js", `
// if (a) for (;;)
function sell(n, { deep = {} }) {
	for (const i of n) if (i > 1 && n || i) continue; // 5
	while (n?.x ?? 1) { n = n ? 1 : .5 }  // 8
	const text = ` + "`if ${n && `${inner(function () { if (n) return })}`} && }`" + `; // 9
	switch (n) { case 1: break
		case 'x': { break }
		default: }                         // 11
	const re = /[/"'&&]\/ if (/.test(n) / 2;
	try { a.if(1); ({ if: 1, catch: 2 }) } catch { }  // 12
	return n.map((one) => one ? 1 : 2);   // 13
}
const go = async (x) => { if (x) return 1 };
class Shop extends Base {
	static async open(x) { return x || 1 }
	get size() { return 1 }
	handle = (e) => { e && this.open() }
}
export default { data() { return { a: 1 } } }
if (a) { b() }
`, []function{{"sell", 13}, {"text", 2}, {"go", 2}, {"open", 2}, {"size", 1}, {"handle", 2}, {"data", 1}}},
		"TypeScript and JSX": {"a.tsx", `
type Of<T> = T extends string ? 1 : 2;
export function Page({ a, b }: { a?: string; b: () => void }): Promise<{ x: number }> | null {
	const all = useMemo<string[]>(() => { return a ? [] : [] }, [a]);
	return (
		<div onClick={() => { if (a) b() }} title="x > 1 && y">
			Don't wait for it, or while it lasts: in case of rain.
			{a && <b>/{a}</b>}
			{all.map((one) => <i key={one}>{one}</i>)}
		</div>
	);
}
abstract class A { abstract x(a?: string): void; private y<T,>(a: T, b?: number): a is string { return !!a && !!b } }
`, []function{{"Page", 2}, {"all", 2}, {"", 2}, {"", 2}}},
		"Svelte": {"a.svelte", "<script lang=\"ts\">\n  function go(a: number) { return a > 1 ? 1 : 2 }\n</script>\n{#if a && b}<p>function no() { if (x) y }</p>{/if}\n", []function{{"go", 2}}},
		"Astro":  {"a.astro", "---\nconst go = (a) => { if (a) return }\n---\n<p>it's (</p>\n<script>function two() {}</script>\n", []function{{"go", 2}, {"two", 1}}},
	} {
		t.Run(name, func(t *testing.T) {
			all, known := allKits.Functions(c.file, []byte(c.text))
			var got []function
			for _, one := range all {
				got = append(got, function{one.Name, one.Ways})
			}
			if !known || !slices.Equal(got, c.want) {
				t.Errorf("got  %v\nwant %v", got, c.want)
			}
		})
	}
	if _, known := allKits.Functions("a.rs", nil); known {
		t.Error("nobody reads Rust here")
	}
	for _, half := range []string{"function a() { if (", "`${", "/", "}}}", "'", "(]", "a ? `${{`"} { // no text stops it
		allKits.Functions("a.js", []byte(half))
		allKits.Functions("a.py", []byte(half+"'''"))
	}
}

// here is a repository of a test.
type here struct {
	t   *testing.T
	dir string
}

func (h here) git(args ...string) string {
	h.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", h.dir, "-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		h.t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func (h here) commit(files map[string]string) string {
	h.t.Helper()
	for name, text := range files {
		at := filepath.Join(h.dir, name)
		if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
			h.t.Fatal(err)
		}
	}
	h.git("add", ".")
	h.git("commit", "-q", "-m", "x")
	return h.git("rev-parse", "HEAD")
}

func repoAt(dir string) safety.Repo {
	return safety.Repo{Git: func(ctx context.Context, in io.Reader, out io.Writer, args ...string) error {
		cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
		var said bytes.Buffer
		cmd.Stdin, cmd.Stdout, cmd.Stderr = in, out, &said
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("%w: %s", err, said.String())
		}
		return nil
	}}
}

func block(name string, n int) (text string) {
	for i := range n {
		text += fmt.Sprintf("  %s(%d);\n\n", name, i)
	}
	return text
}

func TestWhatAChangeBrings(t *testing.T) {
	kitstest.Needs(t, "web", "go", "python")
	h := here{t, t.TempDir()}
	h.git("init", "-q", "-b", "main")
	long := "func big(a int) {\n" + strings.Repeat("	if a > 1 { a++ }\n", 15) + "}\n"
	base := h.commit(map[string]string{
		"a.go": "package a\n\n" + long, "b.go": "package a\n\nfunc small() {}\n",
		"one.js": "// A licence of three lines\nimport a from 'a';\n" + block("say", 12), "moved.py": "def a():\n    pass\n", "gone.js": block("gone", 12),
		"a.test.js": block("say", 12), "vendor/x.js": block("say", 12), "made.js": "// @generated by a program\n" + block("say", 12), "README.md": strings.Repeat("text\n", 100),
	})
	h.git("mv", "moved.py", "is there now.py")
	h.git("rm", "-q", "gone.js")
	tree := h.commit(map[string]string{
		"b.go":   "package a\n\n" + strings.ReplaceAll(long, "big", "alsoBig") + "func small() {}\n",
		"a.go":   "package a\n\n// it is longer now, and was too long before\n" + strings.ReplaceAll(long, "a++ }\n}", "a++ }\n	if a > 7 { a-- }\n}"),
		"two.js": "+++ b/one.js\n@@ -1 +1 @@\n" + block("say", 12) + "last()\n",
	})
	repo := repoAt(h.dir)
	added, err := AddedIn(t.Context(), repo, base, tree)
	if err != nil {
		t.Fatal(err)
	}
	if want := (Added{"b.go": {{3, 19}}, "a.go": {{3, 3}, {20, 20}}, "two.js": {{1, 27}}}); !reflect.DeepEqual(added, want) {
		t.Errorf("the lines of the change: %v and not %v", added, want)
	}
	got, err := Count(t.Context(), allKits, repo, base, tree, added)
	if err != nil {
		t.Fatal(err)
	}
	// a.go and b.go have 15 alike lines of the kind "if", and one.js and two.js have 12.
	want := Source{Lines: got.Lines, Functions: 4, Complex: 2, Most: 17, NewComplex: 1, Counted: got.Counted, Doubled: 54, NewDoubled: 27}
	if got != want {
		t.Errorf("counted\n%+v and not\n%+v", got, want)
	}
	if old, err := Count(t.Context(), allKits, repo, "", base, nil); err != nil || old.NewComplex+old.NewDoubled != 0 || old.Complex != 1 || old.Doubled != 0 {
		t.Errorf("before it: %+v, %v", old, err)
	}
}

func TestTestsThatRan(t *testing.T) {
	kitstest.Needs(t, "web", "go", "python", "rust")
	for name, c := range map[string]struct {
		said string
		want kits.Ran
	}{
		"vitest":                               {"[check] $ npx vitest run\n\x1b[2m Test Files \x1b[22m \x1b[1m\x1b[31m1 failed\x1b[39m\x1b[22m | 2 passed (3)\n\x1b[2m      Tests \x1b[22m \x1b[31m1 failed\x1b[39m | 11 passed | 2 skipped (14)\n", ran(12, 1, 2, "vitest")},
		"jest":                                 {"[check] Test Suites: 1 passed, 1 total\n[check] Tests:       1 failed, 2 skipped, 11 passed, 14 total\n", ran(12, 1, 2, "jest")},
		"pytest":                               {"....F [100%]\n=========================== short test summary info ===\n1 failed, 4 passed, 1 skipped, 2 warnings in 0.12s\n", ran(5, 1, 1, "pytest")},
		"pytest with a frame, and two of them": {"==== 3 passed in 0.12s ====\n==== 1 error in 61.02s (0:01:01) ====\n", ran(4, 1, 0, "pytest")},
		"unittest":                             {"Ran 5 tests in 0.001s\n\nFAILED (failures=1, errors=1, skipped=2)\n", ran(3, 2, 2, "unittest")},
		"node":                                 {"# tests 7\n# suites 0\n# pass 5\n# fail 1\n# cancelled 0\n# skipped 1\n# todo 0\n", ran(6, 1, 1, "node")},
		"playwright":                           {"Running 5 tests using 1 worker\n  1 failed\n    a.spec.ts:3:1 › x\n  1 flaky\n  3 passed (3.2s)\n", ran(5, 1, 0, "playwright")},
		"cargo":                                {"test result: ok. 5 passed; 0 failed; 1 ignored; 0 measured; 0 filtered out; finished in 0.00s\n", ran(5, 0, 1, "cargo")},
		"mocha":                                {"  5 passing (12ms)\n  1 failing\n", ran(6, 1, 0, "mocha")},
		"go -v":                                {"=== RUN   TestA\n    a_test.go:3: --- PASS: no\n--- FAIL: TestA (0.00s)\n    --- PASS: TestA/one (0.00s)\n--- SKIP: TestB (0.00s)\n", ran(2, 1, 1, "go")},
		"go -json":                             {`{"Time":"x","Action":"pass","Package":"a","Test":"TestA","Elapsed":0}` + "\n" + `{"Action":"pass","Package":"a","Elapsed":0}` + "\n", ran(1, 0, 0, "go")},
		"gotestsum":                            {"DONE 10 tests, 2 skipped, 1 failure in 0.1s\n", ran(8, 1, 2, "gotestsum")},
		"two programs":                         {"      Tests  2 passed (2)\n3 passed in 0.01s\n", ran(5, 0, 0, "vitest", "pytest")},
	} {
		got, known := TestsIn(allKits, c.said)
		if !known || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v %+v, and not %+v", name, known, got, c.want)
		}
	}
	for _, said := range []string{"ok  	example.org/a	0.01s\n", "all is well, 7 tests\n", ""} {
		if got, known := TestsIn(allKits, said); known {
			t.Errorf("%q says %+v", said, got)
		}
	}
}

func TestWhatALinterFound(t *testing.T) {
	kitstest.Needs(t, "web", "go", "python", "rust")
	for name, c := range map[string]struct {
		said  string
		green bool
		n     int
		tools string
	}{
		"eslint red":            {"[check] $ npx --no -- eslint .\n[check] ✖ 12 problems (3 errors, 9 warnings)\n", false, 12, "eslint"},
		"eslint says nothing":   {"> shop@1.0.0 lint\n> eslint .\n\n", true, 0, "eslint"},
		"ruff, and tsc before":  {"[check] $ npx tsc --noEmit\nFound 9 errors.\n[check] $ uv run ruff check .\nFound 3 errors.\n[*] 1 fixable\n", false, 3, "ruff"},
		"go vet":                {"[check] $ go vet ./...\n# a\n./a.go:3:2: x declared and not used\n./b.go:3:2: y\n", false, 2, "go-vet"},
		"two of them":           {"$ golangci-lint run\n2 issues:\n$ oxlint\nFound 3 warnings and 2 errors.\n", false, 7, "oxlint+golangci-lint"},
		"clippy":                {"[check] $ cargo clippy\nwarning: `a` (lib) generated 3 warnings\n", true, 3, "clippy"},
		"red, and nobody knows": {"[check] $ npx eslint .\nOops! Something went wrong! :(\n", false, 0, ""},
		"none":                  {"[check] $ npx vitest run\neslint is a program\n✖ 12 problems (\n", true, 0, ""},
	} {
		got, known := LintIn(allKits, c.said, c.green)
		if known != (c.tools != "") || got.Findings != c.n || strings.Join(got.Tools, "+") != c.tools {
			t.Errorf("%s: %v %+v", name, known, got)
		}
	}
}

func TestLinesThatATestHasRun(t *testing.T) {
	kitstest.Needs(t, "web", "go", "python")
	ours := func(name string) bool {
		return slices.Contains([]string{"src/a.ts", "web/src/a.ts", "internal/a.go", "app/a.py", "src/a.test.ts"}, name)
	}
	added := Added{"src/a.ts": {{2, 3}}, "web/src/a.ts": {{2, 3}}, "internal/a.go": {{2, 3}}, "app/a.py": {{2, 3}}}
	for name, c := range map[string]struct {
		report, dir, text string
		tool              string
	}{
		"lcov":          {"coverage/lcov.info", "web", "TN:\nSF:src/a.ts\nDA:1,1\nDA:2,0\nDA:3,7\nDA:4,0\nend_of_record\nSF:src/a.test.ts\nDA:1,1\nSF:node_modules/x/a.ts\nDA:9,1\n", "lcov"},
		"with a folder": {"lcov.info", "", "SF:/box/tree/src/a.ts\nDA:1,1,abc\nDA:2,0\nDA:3,7\nDA:4,00\n", "lcov"},
		"istanbul":      {"coverage/coverage-final.json", "", `{"/box/tree/src/a.ts":{"path":"/box/tree/src/a.ts","statementMap":{"0":{"start":{"line":1,"column":0}},"1":{"start":{"line":2}},"2":{"start":{"line":3}},"3":{"start":{"line":3}},"4":{"start":{"line":4}}},"s":{"0":1,"1":0,"2":4,"3":0,"4":0}}}`, "istanbul"},
		"go":            {"coverage.out", "", "mode: set\nexample.org/shop/internal/a.go:1.2,1.9 1 1\nexample.org/shop/internal/a.go:2.2,2.9 3 0\nexample.org/shop/internal/a.go:3.1,4.2 1 0\nexample.org/shop/internal/a.go:3.2,3.9 1 5\n", "go"},
		"cobertura":     {"coverage.xml", "", `<?xml version="1.0"?><coverage><sources><source>/x</source></sources><packages><package><classes><class filename="app/a.py"><methods/><lines><line number="1" hits="1"/><line number="2" hits="0"/><line number="3" hits="2"/><line number="4" hits="0"/></lines></class></classes></package></packages></coverage>`, "cobertura"},
		"coverage.py":   {"coverage.json", "", `{"files":{"app/a.py":{"executed_lines":[1,3],"missing_lines":[2,4]}}}`, "coverage.py"},
	} {
		var all Coverage
		all.Add(allKits, c.report, c.dir, []byte(c.text), ours)
		did, of, newRan, isNew := all.Sum(added)
		if did != 2 || of != 4 || newRan != 1 || isNew != 2 || !slices.Equal(all.Tools, []string{c.tool}) {
			t.Errorf("%s: %d of %d, new %d of %d, by %v", name, did, of, newRan, isNew, all.Tools)
		}
	}
	var none Coverage
	none.Add(allKits, "coverage.json", "", []byte(`{"files":`), ours)
	none.Add(allKits, "coverage/lcov.info", "", []byte("SF:elsewhere.ts\nDA:1,1\n"), ours)
	if did, of, _, _ := none.Sum(nil); did+of+len(none.Tools) != 0 {
		t.Errorf("what belongs to no file counts: %+v", none)
	}
}

// How long it takes for a real project: AGENITY_TEST_SAFE_REPO names its folder.
func TestOnARealProject(t *testing.T) {
	dir := os.Getenv("AGENITY_TEST_SAFE_REPO")
	if dir == "" {
		t.Skip("AGENITY_TEST_SAFE_REPO names no repository")
	}
	base := here{t, dir}.git("rev-parse", "HEAD~20")
	began := time.Now()
	added, err := AddedIn(t.Context(), repoAt(dir), base, "HEAD")
	if err != nil {
		t.Fatal(err)
	}
	one := time.Since(began)
	got, err := Count(t.Context(), allKits, repoAt(dir), base, "HEAD", added)
	t.Logf("%d files changed, read in %s; counted in %s: %+v, %v", len(added), one, time.Since(began)-one, got, err)
}
