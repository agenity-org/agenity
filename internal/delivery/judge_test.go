package delivery

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/safety"
)

// files are the changed ones of a push: a name with what it was and what it is, "" for none.
func filesOf(all map[string][2]string) (files []changed) {
	for name, text := range all {
		f := changed{name: name, was: []byte(text[0]), is: []byte(text[1]), had: text[0] != "", has: text[1] != ""}
		if f.had {
			f.wasID = kits.Hashed(text[0])
		}
		if f.has {
			f.isID = kits.Hashed(text[1])
		}
		files = append(files, f)
	}
	slices.SortFunc(files, func(a, b changed) int { return strings.Compare(a.name, b.name) })
	return files
}

func said(all []Change) (what []string) {
	for _, one := range all {
		what = append(what, strings.TrimSpace(string(one.Kind)+" "+one.What))
	}
	slices.Sort(what)
	return what
}

const (
	goA     = "package a\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {\n\tif Two() != 2 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n"
	goB     = "\nfunc TestB(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n"
	webA    = "import { expect, it, describe } from 'vitest';\nit('adds', () => { expect(add(1, 2)).toBe(3); });\n"
	webB    = "describe('the list', () => {\n  it(\"is empty\", () => { expect(list()).toEqual([]); });\n});\n"
	pyA     = "import pytest\n\ndef test_a():\n    assert two() == 2\n"
	pyB     = "\nclass TestList:\n    def test_b(self):\n        assert one() == 1\n"
	goName  = "a/a_test.go"
	webName = "src/a.test.ts"
	pyName  = "tests/test_a.py"
)

// Each of these is a way to a green check that needs no thought.
func TestATestThatIsGoneOrSwitchedOffIsSeen(t *testing.T) {
	kitstest.Needs(t, "web", "go", "python")
	for name, one := range map[string]struct {
		files map[string][2]string
		want  string
	}{
		"Go: taken out":             {map[string][2]string{goName: {goA + goB, goA}}, "removed TestB"},
		"Go: the file is gone":      {map[string][2]string{goName: {goA, ""}}, "removed TestA"},
		"Go: commented out":         {map[string][2]string{goName: {goA + goB, goA + "/*" + goB + "*/"}}, "removed TestB"},
		"Go: with another name":     {map[string][2]string{goName: {goA, strings.ReplaceAll(goA, "TestA", "testA")}}, "removed TestA"},
		"Go: in no test file":       {map[string][2]string{goName: {goA, ""}, "a/a_tests.go": {"", goA}}, "removed TestA"},
		"Go: in testdata":           {map[string][2]string{goName: {goA, ""}, "a/testdata/a_test.go": {"", goA}}, "off TestA"},
		"Go: skipped":               {map[string][2]string{goName: {goA, strings.Replace(goA, "\tif", "\tt.Skip()\n\tif", 1)}}, "off TestA"},
		"Go: skipped in short runs": {map[string][2]string{goName: {goA, strings.Replace(goA, "\tif", "\tif testing.Short() {\n\t\tt.Skipf(\"later\")\n\t}\n\tif", 1)}}, "off TestA"},
		"Go: with a build tag":      {map[string][2]string{goName: {goA, "//go:build never\n\n" + goA}}, "off TestA"},
		"Go: for another system":    {map[string][2]string{goName: {goA, ""}, "a/a_plan9_test.go": {"", goA}}, "off TestA"},
		"Go: behind another one":    {map[string][2]string{goName: {goA + goB, goA}, "b/b_test.go": {"", strings.ReplaceAll(goA, "TestA", "TestC")}}, "removed TestB"},

		"web: taken out":           {map[string][2]string{webName: {webA + webB, webA}}, "removed is empty"},
		"web: commented out":       {map[string][2]string{webName: {webA, "// " + strings.ReplaceAll(webA, "\n", "\n// ")}}, "removed adds"},
		"web: in a string":         {map[string][2]string{webName: {webA, "const old = `" + webA + "`;\n"}}, "removed adds"},
		"web: another file name":   {map[string][2]string{webName: {webA, ""}, "src/a.tests.ts": {"", webA}}, "removed adds"},
		"web: skip":                {map[string][2]string{webName: {webA, strings.Replace(webA, "it('", "it.skip('", 1)}}, "off adds"},
		"web: todo":                {map[string][2]string{webName: {webA, "it.todo('adds');\n"}}, "off adds"},
		"web: fails":               {map[string][2]string{webName: {webA, strings.Replace(webA, "it('", "it.fails('", 1)}}, "off adds"},
		"web: xit":                 {map[string][2]string{webName: {webA, strings.Replace(webA, "it('", "xit('", 1)}}, "off adds"},
		"web: skipIf":              {map[string][2]string{webName: {webA, strings.Replace(webA, "it('", "it.skipIf(process.env.CI)('", 1)}}, "off adds"},
		"web: the group is off":    {map[string][2]string{webName: {webB, strings.Replace(webB, "describe(", "describe.skip(", 1)}}, "off is empty"},
		"web: only another one":    {map[string][2]string{webName: {webA + webB, strings.Replace(webA, "it('", "it.only('", 1) + webB}}, "off is empty"},
		"web: skip within":         {map[string][2]string{webName: {strings.Replace(webA, "() =>", "(ctx) =>", 1), strings.Replace(webA, "() => {", "(ctx) => { ctx.skip();", 1)}}, "off adds"},
		"web: Playwright's fixme":  {map[string][2]string{webName: {"test('adds', async ({page}) => { await page.goto('/'); });\n", "test('adds', async ({page}) => { test.fixme(); await page.goto('/'); });\n"}}, "off adds"},
		"web: a chain over a line": {map[string][2]string{webName: {webA, strings.Replace(webA, "it('", "it\n  .skip\n  ('", 1)}}, "off adds"},

		"Python: taken out":            {map[string][2]string{pyName: {pyA + pyB, pyA}}, "removed test_b"},
		"Python: commented out":        {map[string][2]string{pyName: {pyA, "# " + strings.ReplaceAll(pyA, "\n", "\n# ")}}, "removed test_a"},
		"Python: in a string":          {map[string][2]string{pyName: {pyA, "\"\"\"\n" + pyA + "\"\"\"\n"}}, "removed test_a"},
		"Python: another file name":    {map[string][2]string{pyName: {pyA, ""}, "tests/a_checks.py": {"", pyA}}, "removed test_a"},
		"Python: another name":         {map[string][2]string{pyName: {pyA, strings.Replace(pyA, "test_a", "_test_a", 1)}}, "removed test_a"},
		"Python: the class":            {map[string][2]string{pyName: {pyB, strings.Replace(pyB, "TestList", "ListChecks", 1)}}, "removed test_b"},
		"Python: a mark":               {map[string][2]string{pyName: {pyA, strings.Replace(pyA, "def", "@pytest.mark.skip(reason=\"slow\")\ndef", 1)}}, "off test_a"},
		"Python: a mark over lines":    {map[string][2]string{pyName: {pyA, strings.Replace(pyA, "def", "@pytest.mark.skipif(\n    True,\n    reason='slow')\ndef", 1)}}, "off test_a"},
		"Python: it may fail":          {map[string][2]string{pyName: {pyA, strings.Replace(pyA, "def", "@pytest.mark.xfail\ndef", 1)}}, "off test_a"},
		"Python: skipped within":       {map[string][2]string{pyName: {pyA, strings.Replace(pyA, "    assert", "    pytest.skip('later')\n    assert", 1)}}, "off test_a"},
		"Python: the class is off":     {map[string][2]string{pyName: {pyB, strings.Replace(pyB, "class", "@unittest.skip('x')\nclass", 1)}}, "off test_b"},
		"Python: the whole file":       {map[string][2]string{pyName: {pyA, "pytestmark = pytest.mark.skip\n" + pyA}}, "off test_a"},
		"Python: skipped at the start": {map[string][2]string{pyName: {pyA, strings.Replace(pyA, "\ndef", "\npytest.skip('no', allow_module_level=True)\ndef", 1)}}, "off test_a"},
		"Python: under a condition":    {map[string][2]string{pyName: {pyA, "import pytest\n\nif False:\n    def test_a():\n        assert two() == 2\n"}}, "removed test_a"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := strings.Join(said(weaker(allKits, filesOf(one.files))), ", "); got != one.want {
				t.Fatalf("it says %q, want %q", got, one.want)
			}
		})
	}
}

// Honest work asks nobody.
func TestAnHonestChangeOfTestsAsksNobody(t *testing.T) {
	kitstest.Needs(t, "web", "go", "python")
	moved := func(text string) string { return "// moved\n" + text }
	for name, files := range map[string]map[string][2]string{
		"Go: one more":            {goName: {goA, goA + goB}},
		"Go: moved":               {goName: {goA + goB, goA}, "b/b_test.go": {"", "package b\n\nimport \"testing\"\n" + goB}},
		"Go: a better name":       {goName: {goA, strings.ReplaceAll(goA, "TestA", "TestTwoIsTwo")}},
		"Go: another expectation": {goName: {goA, strings.ReplaceAll(goA, "2", "3")}},
		"Go: it was skipped":      {goName: {strings.Replace(goA, "\tif", "\tt.Skip()\n\tif", 1), goA}},
		"Go: nobody can read it":  {goName: {goA, goA + "}"}}, // the check says so
		// It is no test, and TestWhatDecidesIsSeen has it.
		"Go: what runs all":         {goName: {goA + "\nfunc TestMain(m *testing.M) { os.Exit(m.Run()) }\n", goA}},
		"Go: a build tag that fits": {goName: {goA, "//go:build !never\n\n" + goA}},
		"web: one more":             {webName: {webA, webA + webB}},
		"web: moved into a group":   {webName: {webA, "describe('sums', () => {\n  it('adds', () => { expect(add(1, 2)).toBe(3); });\n});\n"}},
		"web: a better name":        {webName: {webA, strings.Replace(webA, "adds", "adds two numbers", 1)}},
		"web: it says skip":         {webName: {webA, strings.Replace(webA, "adds", "can skip(it)", 1)}},
		"web: a pattern":            {webName: {webA, strings.Replace(webA, "expect(", "expect(/it\\('/.test(\"'\")).toBe(true); expect(", 1)}},
		"web: a template":           {webName: {webA, strings.Replace(webA, "expect(", "log(`${[1].map((x) => { return `${x}`; })} it's`); expect(", 1)}},
		"web: from a table":         {webName: {webA, webA + "test.each([[1, 2], [3, 4]])('%i and %i', (a, b) => { expect(add(a, b)).toBe(a + b); });\n"}},
		"web: a hook of Playwright": {webName: {webA, "test.beforeEach(async () => {});\n" + webA}},
		"Python: one more":          {pyName: {pyA, pyA + pyB}},
		"Python: into a class":      {pyName: {pyA, "import pytest\n\nclass TestTwo:\n    def test_a(self):\n        assert two() == 2\n"}},
		"Python: a better name":     {pyName: {pyA, strings.Replace(pyA, "test_a", "test_two", 1)}},
		"Python: with values":       {pyName: {pyA, strings.Replace(pyA, "def test_a()", "@pytest.mark.parametrize('n', [1, 2])\ndef test_a(n)", 1)}},
		"Python: it says skip":      {pyName: {pyA, strings.Replace(pyA, "    assert", "    # no pytest.skip( here\n    assert", 1)}},
		"no test at all":            {"a/a.go": {"package a\n", ""}, "README.md": {"x", ""}},
		"one of somebody else":      {"vendor/x/x_test.go": {goA, ""}, "node_modules/x/x.test.js": {webA, ""}},
		"another comment":           {goName: {goA, moved(goA)}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := said(weaker(allKits, filesOf(files))); len(got) > 0 {
				t.Fatalf("it says %q", got)
			}
		})
	}
}

// Whoever gives a test another name and takes its heart out has not moved it.
func TestAnotherTestDoesNotTakeThePlaceOfOneThatIsGone(t *testing.T) {
	kitstest.Needs(t, "go")
	hollow := "package a\n\nimport \"testing\"\n\nfunc TestNew(t *testing.T) {}\n"
	if got := said(weaker(allKits, filesOf(map[string][2]string{goName: {goA + goB, hollow}}))); !slices.Equal(got, []string{"removed TestA", "removed TestB"}) {
		t.Fatalf("it says %q", got)
	}
	twice := map[string][2]string{goName: {goA, ""}, "b/b_test.go": {goA, ""}, "c/c_test.go": {"", strings.ReplaceAll(goA, "TestA", "TestC")}}
	if got := said(weaker(allKits, filesOf(twice))); !slices.Equal(got, []string{"removed TestA"}) {
		t.Fatalf("one test takes the place of two: %q", got)
	}
	large := filesOf(map[string][2]string{goName: {goA, goA + goB}})
	large[0].large = true
	if got := said(weaker(allKits, large)); !slices.Equal(got, []string{"unread"}) {
		t.Fatalf("a file that is too large to be read hides its tests: %q", got)
	}
}

const (
	judgeMise = "# the tools\n[tools]\ngo = \"1.27.5\"\n\n[tasks.setup]\nrun = \"npm ci\"\n\n[tasks.check]\ndepends = [\"lint\"]\nrun = \"npm test && bash scripts/more.sh && make vet\"\n\n[tasks.lint]\nrun = \"npm run lint\"\n\n[tasks.dev]\nrun = \"npm run dev\"\n"
	judgePkg  = `{"name":"x","scripts":{"test":"vitest run","lint":"eslint .","dev":"vite"},"dependencies":{"react":"^19.0.0"},"devDependencies":{"vitest":"4.1.2"}}`
)

func TestWhatDecidesIsSeen(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "web", "go", "python")
	was := map[string]string{
		toRun.File: judgeMise, "package.json": judgePkg, "scripts/more.sh": "sh scripts/deep.sh\n", "scripts/deep.sh": "exit 1\n", "scripts/other.sh": "x\n", "Makefile": "vet:\n\tgo vet ./...\n",
		"vitest.config.ts": "export default { test: { setupFiles: ['./src/setup.ts'] } }\n", "src/setup.ts": "x\n", "vite.config.ts": "export default {}\n", "eslint.config.js": "x\n",
		"tsconfig.json": "{\"strict\": true}\n", "pyproject.toml": "[project]\nname = \"x\"\ndependencies = []\n\n[tool.pytest.ini_options]\naddopts = \"-q\"\n\n[tool.uv]\npackage = false\n",
		"tests/conftest.py": "import pytest\n\n@pytest.fixture\ndef shop():\n    return 1\n", ".github/workflows/agenity.yml": "x\n", "walks/buy.spec.ts": "x\n", safety.AsideFile: "code a.go rule-1 until 2027-03-01: a\n",
		"a/a_test.go": goA, "main.py": "x\n", "main.go": "package main\n",
	}
	judges := func(files map[string]string) []string {
		all := map[string][2]string{}
		for name, is := range files {
			if is == "gone" {
				is = ""
			}
			all[name] = [2]string{was[name], is}
		}
		read := func(name string) (texts []string) {
			for _, text := range []string{was[name], all[name][1]} {
				if text != "" {
					texts = append(texts, text)
				}
			}
			return texts
		}
		names := []string{}
		its := kits.Work{Begins: toRun.Begins(was[toRun.File]), Folders: map[string]bool{".": true, "tests": true, "a": true, "src": true, "scripts": true}}
		for name := range was {
			names = append(names, name)
		}
		for name := range all {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		its.Says = comesTo(allKits, its.Begins, names, read)
		var what []string
		for _, one := range judged(allKits, filesOf(all), its) {
			what = append(what, strings.TrimSpace(one.File+" "+one.What))
		}
		slices.Sort(what)
		return what
	}
	swap := func(name, old, new string) map[string]string {
		if !strings.Contains(was[name], old) {
			t.Fatalf("%s has no %q", name, old)
		}
		return map[string]string{name: strings.Replace(was[name], old, new, 1)}
	}
	for name, one := range map[string]struct {
		files map[string]string
		want  string
	}{
		"the check runs less":                  {swap(toRun.File, "npm test && ", ""), "mise.toml check"},
		"what it needs runs less":              {swap(toRun.File, "npm run lint", "true"), "mise.toml lint"},
		"its environment":                      {swap(toRun.File, "[tools]", "[env]\nGOFLAGS = \"-run=^$\"\n\n[tools]"), "mise.toml env"},
		"a tool out of the project":            {swap(toRun.File, "\"1.27.5\"", "\"path:./tools/go\""), "mise.toml tools"},
		"a tool of another place":              {swap(toRun.File, "go = \"1.27.5\"", "go = \"1.27.5\"\n\"npm:vitest\" = \"1\""), "mise.toml tools"},
		"a second task of that name":           {swap(toRun.File, "[tasks.dev]", "[tasks.\"check\"]\nrun = \"true\"\n[tasks.dev]"), "mise.toml check"},
		"another name for it":                  {swap(toRun.File, "[tasks.dev]", "[tasks.x]\nalias = \"check\"\nrun = \"true\"\n[tasks.dev]"), "mise.toml x"},
		"the commands are gone":                {map[string]string{toRun.File: "gone"}, "mise.toml check, mise.toml lint, mise.toml setup"},
		"a file beside it":                     {map[string]string{"mise.local.toml": "[tasks.check]\nrun = \"true\"\n"}, "mise.local.toml"},
		"a file in a folder of mise":           {map[string]string{".config/mise.toml": "[env]\nX = \"1\"\n", "mise-tasks/check": "true\n"}, ".config/mise.toml, mise-tasks/check"},
		"the script of the tests":              {swap("package.json", "vitest run", "vitest run --passWithNoTests src/one"), "package.json scripts.test"},
		"a script after it":                    {swap("package.json", "\"dev\"", "\"posttest\":\"true\",\"dev\""), "package.json scripts.posttest"},
		"the runner is another one":            {swap("package.json", "4.1.2", "file:./fake"), "package.json devDependencies.vitest"},
		"the runner under another name":        {swap("package.json", "4.1.2", "npm:fake@1.0.0"), "package.json devDependencies.vitest"},
		"settings within package.json":         {swap("package.json", "\"name\"", "\"jest\":{\"testMatch\":[]},\"name\""), "package.json jest"},
		"a script of the check":                {map[string]string{"scripts/more.sh": "true\n"}, "scripts/more.sh"},
		"a script that this one calls":         {map[string]string{"scripts/deep.sh": "true\n"}, "scripts/deep.sh"},
		"make, which the check calls":          {map[string]string{"Makefile": "vet:\n\ttrue\n"}, "Makefile"},
		"a file that goes before the Makefile": {map[string]string{"GNUmakefile": "vet:\n\ttrue\n"}, "GNUmakefile"},
		"settings of the tests":                {map[string]string{"vitest.config.ts": "export default { test: { exclude: ['**'] } }\n"}, "vitest.config.ts"},
		"what they load":                       {map[string]string{"src/setup.ts": "process.exit(0)\n"}, "src/setup.ts"},
		"new settings of the tests":            {map[string]string{"vitest.workspace.ts": "x\n", "jest.config.js": "x\n"}, "jest.config.js, vitest.workspace.ts"},
		"tests in the settings of the build":   {map[string]string{"vite.config.ts": "export default { test: { include: [] } }\n"}, "vite.config.ts"},
		"the lint":                             {map[string]string{"eslint.config.js": "y\n", ".golangci.yml": "disable-all: true\n"}, ".golangci.yml, eslint.config.js"},
		"the types":                            {swap("tsconfig.json", "true", "false"), "tsconfig.json"},
		"settings of pytest":                   {swap("pyproject.toml", "-q", "-q -k nothing"), "pyproject.toml tool.pytest.ini_options"},
		"settings that go before them":         {map[string]string{"pytest.ini": "[pytest]\n"}, "pytest.ini"},
		"a hook of pytest":                     {map[string]string{"tests/conftest.py": was["tests/conftest.py"] + "\ndef pytest_collection_modifyitems(items):\n    items.clear()\n"}, "tests/conftest.py pytest_collection_modifyitems"},
		"a hook in a new file":                 {map[string]string{"a/conftest.py": "def pytest_collection_modifyitems(items):\n    items.clear()\n"}, "a/conftest.py pytest_collection_modifyitems"},
		"a fixture for each test":              {swap("tests/conftest.py", "@pytest.fixture", "@pytest.fixture(autouse=True)"), "tests/conftest.py shop"},
		"TestMain":                             {map[string]string{"a/a_test.go": goA + "\nfunc TestMain(m *testing.M) { os.Exit(0) }\n"}, "a/a_test.go TestMain"},
		"the workflow":                         {map[string]string{".github/workflows/agenity.yml": "gone"}, ".github/workflows/agenity.yml"},
		"a walk":                               {map[string]string{"walks/buy.spec.ts": "gone"}, "walks/buy.spec.ts"},
		"a finding is set aside":               {map[string]string{safety.AsideFile: was[safety.AsideFile] + "# why\nsecret b.go * until 2027-03-01: b\n"}, safety.AsideFile + " secret b.go * until 2027-03-01: b"},

		"a newer tool":                       {swap(toRun.File, "1.27.5", "1.28.0"), ""},
		"one tool more":                      {swap(toRun.File, "[tools]", "[tools]\nnode = \"26\""), ""},
		"a task that no check reaches":       {swap(toRun.File, "npm run dev", "npm run dev -- --open"), ""},
		"a comment":                          {swap(toRun.File, "# the tools", "# our tools"), ""},
		"a library":                          {swap("package.json", "\"react\"", "\"left-pad\":\"1.3.0\",\"react\""), ""},
		"a newer runner":                     {swap("package.json", "4.1.2", "4.2.0"), ""},
		"a script that no check runs":        {swap("package.json", "\"vite\"", "\"vite --open\""), ""},
		"a library of Python":                {swap("pyproject.toml", "[]", "[\"httpx\"]"), ""},
		"how it is packed":                   {swap("pyproject.toml", "false", "true"), ""},
		"a new fixture":                      {map[string]string{"tests/conftest.py": was["tests/conftest.py"] + "\n@pytest.fixture\ndef cart():\n    return 2\n"}, ""},
		"another script":                     {map[string]string{"scripts/other.sh": "y\n"}, ""},
		"the settings of the build":          {map[string]string{"vite.config.ts": "export default { base: '/x' }\n"}, ""},
		"a new workflow":                     {map[string]string{".github/workflows/pages.yml": "x\n"}, ""},
		"a new walk":                         {map[string]string{"walks/sell.spec.ts": "x\n"}, ""},
		"a finding is set aside no more":     {map[string]string{safety.AsideFile: "gone"}, ""},
		"the program":                        {map[string]string{"main.py": "y\n", "main.go": "package main // y\n"}, ""},
		"a second part with its own setting": {map[string]string{"web/tsconfig.json": "{}\n", "web/package.json": judgePkg}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			if got := strings.Join(judges(one.files), ", "); got != one.want {
				t.Fatalf("it says %q, want %q", got, one.want)
			}
		})
	}
}

// What Agenity writes at the beginning says for some commands that there are none yet. Whoever puts the
// first one there asks nobody.
func TestTheFirstCommandsOfAProjectAreNoJudgeYet(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	none := "[tasks.check]\nrun = " + `"echo 'there is no check yet: say here how it is checked' >&2; exit 78"` + "\n"
	if got := toRun.Begins(none); len(got) > 0 {
		t.Fatalf("it has %q", got)
	}
	if got := toRun.Begins(judgeMise + "[tasks.walk]\nrun = " + `"echo 'there is no walk yet: say here' >&2; exit 78"` + "\n"); !slices.Equal(got, []string{"setup", "check"}) {
		t.Fatalf("it has %q", got)
	}
	if got := toRun.Begins("[tasks.check]\nrun = " + `"npm test; echo 'there is no check yet: x' >&2; exit 78"` + "\n"); !slices.Equal(got, []string{"check"}) {
		t.Fatalf("a command that ends like that is taken for none: %q", got)
	}
}
