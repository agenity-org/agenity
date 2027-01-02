package languageweb

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
)

// What its runner writes, as it has written it.
func TestWhatTheRunnerSays(t *testing.T) {
	var ones []kits.Test
	for _, name := range []string{"adds", `it\'s ${n} of %s`, "later", "add"} {
		ones = append(ones, kits.Test{File: "web/a.test.ts", Name: name})
	}
	for said, want := range map[string][]kits.Colour{
		"noise\n" + `{"numTotalTestSuites":1,"testResults":[{"name":"/box/tree/web/a.test.ts","assertionResults":[{"ancestorTitles":["x"],"title":"adds","status":"passed"},{"title":"it's 3 of tea","status":"failed"},{"title":"later","status":"pending"}]}]}` + "\nmore\n": {kits.Green, kits.Red, kits.NobodyKnows, kits.NobodyKnows},
		`{"numTotalTestSuites":1,"testRes`: {kits.NobodyKnows, kits.NobodyKnows, kits.NobodyKnows, kits.NobodyKnows},
	} {
		heard := read(kits.Asked{Dir: ".", Ones: ones}, said)
		for i := range ones {
			if heard.Colours[i] != want[i] || len(heard.Spared) > 0 || heard.Ended {
				t.Errorf("%s is %d, and not %d (%+v)", ones[i].Name, heard.Colours[i], want[i], heard)
			}
		}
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
			if got := brokenModule(it.text, quietly); got != it.quiet {
				t.Errorf("it is\n%s\nand not\n%s", got, it.quiet)
			}
			if loud := brokenModule(it.text, loudly); name != "nothing" && !strings.Contains(loud, kits.BrokenWords) {
				t.Errorf("it does not say that it is broken:\n%s", loud)
			}
		})
	}
}
