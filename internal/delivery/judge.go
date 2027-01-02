package delivery

import (
	"encoding/json"
	"go/ast"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/safety"
)

// Kind is what a change does to the judge of the change (docs/adr/0049).
type Kind string

const (
	Removed     Kind = "removed" // a test is gone
	SwitchedOff Kind = "off"     // a test does not run any more
	Decides     Kind = "decides" // a part of what decides whether the check says yes
	NeverRed    Kind = "never"   // a test that nobody has seen red
	Unnoticed   Kind = "blind"   // no new test is red without the change
	Unread      Kind = "unread"  // a file of tests that is too large to be read
	Rewritten   Kind = "written" // a test that was written before the code, by somebody else
)

// Change is one thing in a push that needs the yes of somebody who has not written it.
type Change struct {
	Kind Kind   `json:"kind"`
	File string `json:"file"`
	What string `json:"what,omitempty"` // the test, or the part of the file; "" for the whole file
	// Print is the same for the same change, on another branch too, and another one for any other content.
	// A yes is for a print.
	Print string `json:"print"`
}

// decides is one kind of file that decides whether the check says yes. This is the one list of them:
// whoever needs to know which files these are asks it.
type decides struct {
	files *regexp.Regexp
	// parts are what in it decides, by their names. nil: all of it.
	parts func(text string, does work) map[string]string
	newly newly
}

// newly says whether a file counts that was not there before.
type newly int

const (
	never   newly = iota
	inPlace       // it can take the place of another one. In a folder that is new too there was nothing to judge
	always
)

// scripts are those that the check may call.
var scripts = regexp.MustCompile(`\.(sh|bash|zsh|py|[cm]?[jt]s|rb|pl|go)$|(^|/)[^./]+$`)

// pipeline is what runs at the Git server. A new workflow judges nothing that one of these judges already.
var pipeline = decides{nil, nil, never}

var decide = []decides{
	// The commands, and what mise reads beside them.
	{regexp.MustCompile(`^mise\.toml$`), miseParts, always},
	{regexp.MustCompile(`(^|/)(\.?mise(\.[\w-]+)*\.toml|\.?mise/.+|\.config/mise(\.toml|/.+)|mise-tasks/.+|\.mise-tasks/.+|\.tool-versions)$`), nil, always},
	// Web: the runners of tests, the lint, the types.
	{regexp.MustCompile(`(^|/)package\.json$`), packageParts, never},
	{regexp.MustCompile(`(^|/)((vitest|jest|playwright|cypress|karma|eslint|prettier|\.prettierrc|stylelint)\.config\.\w+|vitest\.workspace\.\w+|\.(eslintrc|prettierrc|mocharc|stylelintrc)(\.\w+)*|\.(eslint|prettier)ignore|biome\.jsonc?|tsconfig[\w.-]*\.json|\.npmrc)$`), nil, inPlace},
	{regexp.MustCompile(`(^|/)vite\.config\.\w+$`), whereItTests, inPlace},
	// Python.
	{regexp.MustCompile(`(^|/)pyproject\.toml$`), pythonParts, inPlace},
	{regexp.MustCompile(`(^|/)(pytest\.ini|\.pytest\.ini|tox\.ini|setup\.cfg|\.?ruff\.toml|\.?mypy\.ini|\.flake8|\.pylintrc|\.coveragerc|noxfile\.py)$`), nil, inPlace},
	{regexp.MustCompile(`(^|/)(conftest|sitecustomize|usercustomize)\.py$`), hookParts, inPlace},
	// Go. What the function TestMain does decides about each test of its package.
	{regexp.MustCompile(`(^|/)\.golangci\.\w+$`), nil, inPlace},
	{regexp.MustCompile(`_test\.go$`), mainParts, inPlace},
	// What the check calls: a runner with commands of its own, and scripts.
	{regexp.MustCompile(`(^|/)(GNUmakefile|[Mm]akefile|\.?[Jj]ustfile|Taskfile\.ya?ml)$`), whereItIsCalled, inPlace},
	{regexp.MustCompile(`(^|/)walks/`), nil, never},
	{scripts, whereItIsNamed, inPlace},
	// What the checks of the code do not say any more.
	{regexp.MustCompile(`^` + regexp.QuoteMeta(safety.AsideFile) + `$`), nil, inPlace},
}

// work is what the check does, as far as the files say it.
type work struct {
	name   string   // of the file that is looked at
	begins []string // the commands that the main branch has. What a project does not have yet judges nothing
	// says is all that these come to, on the main branch and after the change together: who takes a
	// script out of the check has changed the check.
	says    string
	folders map[string]bool // that the main branch has
}

// ruleOf is the one of the list for a file, nil for one that decides nothing.
func ruleOf(name string) *decides {
	if strange.MatchString(name) {
		return nil
	}
	for _, its := range forge.All() {
		if its.Workflow != nil && its.Workflow.Reads != nil && its.Workflow.Reads.MatchString(name) {
			return &pipeline
		}
	}
	for i := range decide {
		if decide[i].files.MatchString(name) {
			return &decide[i]
		}
	}
	return nil
}

// judged names what a change does to the files that decide.
func judged(files []changed, its work) (all []Change) {
	add := func(file, what, was, is string) {
		all = append(all, Change{Kind: Decides, File: file, What: what, Print: hashed(string(Decides), file, what, was, is)})
	}
	for _, f := range files {
		if f.name == safety.AsideFile { // a line less hides nothing
			before := strings.Split(string(f.was), "\n")
			for line := range strings.Lines(string(f.is)) {
				line = strings.TrimSpace(line)
				if line != "" && !strings.HasPrefix(line, "#") && !slices.ContainsFunc(before, func(old string) bool { return strings.TrimSpace(old) == line }) {
					add(f.name, line, "", line)
				}
			}
			continue
		}
		rule := ruleOf(f.name)
		if rule == nil || !f.had && (rule.newly == never || rule.newly == inPlace && !its.folders[path.Dir(f.name)]) {
			continue
		}
		its.name = f.name
		parts := func(text []byte, id string, link bool) map[string]string {
			switch {
			case id == "":
				return nil
			case f.large:
				return map[string]string{"": id}
			case rule.parts == nil || link:
				return map[string]string{"": string(text)}
			}
			return rule.parts(string(text), its)
		}
		was, is := parts(f.was, f.wasID, false), parts(f.is, f.isID, f.link)
		for _, part := range slices.Sorted(maps.Keys(joined(was, is))) {
			old, had := was[part]
			now, has := is[part]
			if had == has && (old == now || hashed(old) == hashed(now) && !blanks.MatchString(f.name)) {
				continue
			}
			add(f.name, part, old, now)
		}
	}
	return all
}

// blanks is for the files in which it matters how far a line stands to the right.
var blanks = regexp.MustCompile(`\.(py|ya?ml)$|(^|/)[^/.]*$`)

func joined(a, b map[string]string) map[string]string {
	both := maps.Clone(a)
	if both == nil {
		both = map[string]string{}
	}
	maps.Copy(both, b)
	return both
}

// none is a command that only says that there is none yet, see lacking.
var none = regexp.MustCompile(`^\s*(description\s*=[^\n]*\n)?\s*run\s*=\s*"echo '[^'\n]*' >&2; exit ` + strconv.Itoa(None) + `"\s*$`)

// begin are the commands of a round that the text of a mise.toml has. All that they reach decides with them.
func begin(text string) (all []string) {
	its := sections(text)
	for _, name := range []string{"setup", "check", "walk"} {
		if hasTask(text, name) && !none.MatchString(its["tasks."+name]) {
			all = append(all, name)
		}
	}
	return all
}

// ─── mise.toml ───────────────────────────────────────────────────

var tomlHead = regexp.MustCompile(`^\s*(\[\[?)\s*([^\[\]]+?)\s*\]\]?\s*(#.*)?$`)

// sections cuts a TOML into its tables, by their names as they stand there without quotes and blanks.
// What stands before the first one is "". Lines that are only a comment are left out. Nobody reads
// what it means: a table that is written in another way counts as another one.
func sections(text string) map[string]string {
	all := map[string]string{}
	at, long := "", "" // the mark of a string of several lines that is open
	for line := range strings.Lines(strings.ReplaceAll(text, "\r\n", "\n")) {
		if long == "" {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "#") {
				continue
			}
			if head := tomlHead.FindStringSubmatch(line); head != nil && !strings.Contains(line, "=") {
				at = strings.Join(strings.FieldsFunc(head[2], func(c rune) bool { return strings.ContainsRune(" \t\"'", c) }), "")
				if head[1] == "[[" {
					at = "[" + at + "]"
				}
				all[at] += "" // it is there, also when nothing stands in it
				continue
			}
		}
		for rest := line; ; {
			if long == "" {
				a, b := strings.Index(rest, `"""`), strings.Index(rest, "'''")
				switch {
				case a >= 0 && (b < 0 || a < b):
					long, rest = `"""`, rest[a+3:]
				case b >= 0:
					long, rest = "'''", rest[b+3:]
				}
				if long == "" {
					break
				}
			}
			end := strings.Index(rest, long)
			if end < 0 {
				break
			}
			long, rest = "", rest[end+3:]
		}
		all[at] += line
	}
	return all
}

// reached are the tasks that a round comes to from these: a task that another one names runs with it.
func reached(all map[string]string, begins []string) map[string]bool {
	is := map[string]bool{}
	next := slices.Clone(begins)
	for len(next) > 0 {
		name := next[0]
		next = next[1:]
		if is[name] {
			continue
		}
		is[name] = true
		body := all["tasks."+name] + all["tasks"] + all[""] // a task can stand in one line there too
		for table := range all {
			other, task := strings.CutPrefix(table, "tasks.")
			if task && !is[other] && (strings.Contains(body, "*") || word(other).MatchString(body)) {
				next = append(next, other)
			}
		}
	}
	return is
}

var (
	plainTool = regexp.MustCompile(`^\s*"?[\w-]+"?\s*=\s*"[\w.+-]+"\s*(#.*)?$`)
	taskAlias = regexp.MustCompile(`(?m)^\s*alias(es)?\s*=`) // it can be the name of another task
)

// miseParts are the parts of the commands that decide: all but the tasks that no round comes to, and
// tools of a plain version. A newer Go is no other judge, and one out of a folder of the project is.
func miseParts(text string, does work) map[string]string {
	all := sections(text)
	in := reached(all, does.begins)
	parts := map[string]string{}
	for table, body := range all {
		name, task := strings.CutPrefix(table, "tasks.")
		of, _, _ := strings.Cut(name, ".") // tasks.build.env is a part of build
		switch {
		case table == "tools":
			var left []string
			for line := range strings.Lines(body) {
				if !plainTool.MatchString(strings.TrimRight(line, "\n")) {
					left = append(left, line)
				}
			}
			if body = strings.Join(left, ""); body == "" {
				continue
			}
		case task && !in[name] && !in[of] && !taskAlias.MatchString(body), table == "tasks" && body == "":
			continue
		case task:
			table = name
		}
		parts[table] = body
	}
	return parts
}

// ─── the others ──────────────────────────────────────────────────

func word(name string) *regexp.Regexp {
	return regexp.MustCompile(`(^|[^\w:.-])` + regexp.QuoteMeta(name) + `($|[^\w:.-])`)
}

// plainVersion is one that a registry has, or the project itself. All else names a folder, a server or another package.
var plainVersion = regexp.MustCompile(`^workspace:|^[\s\dxX*.^~<>=|v-]*(-[\w.]+)?(\+[\w.]+)?[\s\dxX*.^~<>=|v-]*$|^(latest|next)$`)

func packageParts(text string, does work) map[string]string {
	var all map[string]json.RawMessage
	if json.Unmarshal([]byte(text), &all) != nil {
		return map[string]string{"": text}
	}
	parts := map[string]string{}
	var scripts map[string]string
	_ = json.Unmarshal(all["scripts"], &scripts)
	in, next := map[string]bool{}, []string{"prepare", "install", "preinstall", "postinstall"}
	for name := range scripts {
		if word(name).MatchString(does.says) {
			next = append(next, name)
		}
	}
	for len(next) > 0 {
		name := next[0]
		next = next[1:]
		says, is := scripts[name]
		if in[name] || !is {
			continue
		}
		in[name], parts["scripts."+name] = true, says
		next = append(next, "pre"+name, "post"+name)
		for other := range scripts {
			if word(other).MatchString(says) {
				next = append(next, other)
			}
		}
	}
	for _, name := range []string{"jest", "vitest", "mocha", "ava", "eslintConfig", "eslintIgnore", "prettier", "stylelint", "overrides", "resolutions", "pnpm", "imports"} {
		if says := all[name]; len(says) > 0 {
			parts[name] = string(says)
		}
	}
	for _, of := range []string{"dependencies", "devDependencies", "optionalDependencies"} {
		var needs map[string]string
		_ = json.Unmarshal(all[of], &needs)
		for name, version := range needs {
			if !plainVersion.MatchString(version) {
				parts[of+"."+name] = version
			}
		}
	}
	return parts
}

// builds are the tables of pyproject.toml under [tool] that say how the project is packed, and judge nothing.
var builds = regexp.MustCompile(`^\[?tool\.(uv|hatch|setuptools|poetry|pdm|flit|maturin|briefcase)(\.|\]|$)`)

func pythonParts(text string, _ work) map[string]string {
	parts := map[string]string{}
	for table, body := range sections(text) {
		if strings.HasPrefix(strings.TrimPrefix(table, "["), "tool") && !builds.MatchString(table) {
			parts[table] = body
		}
	}
	return parts
}

var pyHook = regexp.MustCompile(`^(async\s+)?def\s+pytest_|\bcollect_ignore|\bpytest_plugins\b|\bautouse\s*=\s*True|\bpytestmark\b|\b(sys|os)\s*\.\s*_?exit\b|\bpytest\s*\.\s*(exit|skip)\b|\bskip`)

// hookParts are the parts of a conftest.py with which it reaches into each test. A new fixture is none.
func hookParts(text string, does work) map[string]string {
	if path.Base(does.name) != "conftest.py" {
		return map[string]string{"": text}
	}
	parts, masked := map[string]string{}, maskPython(text)
	for _, s := range statements(masked) {
		says := masked[s.from:s.to]
		if s.indent > 0 || !pyHook.MatchString(s.marks) && !pyHook.MatchString(says) {
			continue
		}
		name := strings.TrimSpace(strings.SplitN(says, "\n", 2)[0])
		if m := pyDef.FindStringSubmatch(says); m != nil {
			name = m[1]
		}
		parts[name] += s.marks + "\n" + text[s.from:s.to]
	}
	return parts
}

// functionsOf are those of a file of Go that have a body.
func functionsOf(f *ast.File) (all []*ast.FuncDecl) {
	for _, d := range f.Decls {
		if fn, is := d.(*ast.FuncDecl); is && fn.Body != nil {
			all = append(all, fn)
		}
	}
	return all
}

func mainParts(text string, _ work) map[string]string {
	set, f := goFile(text)
	if f == nil {
		return nil
	}
	for _, fn := range functionsOf(f) {
		if fn.Recv == nil && fn.Name.Name == "TestMain" {
			return map[string]string{"TestMain": text[set.Position(fn.Pos()).Offset:set.Position(fn.End()).Offset]}
		}
	}
	return nil
}

var ofTests = regexp.MustCompile(`\btest\b`)

func whereItTests(text string, _ work) map[string]string {
	if !ofTests.MatchString(maskWeb(text)) {
		return nil
	}
	return map[string]string{"": text}
}

var runners = map[string]string{"GNUmakefile": "make", "makefile": "make", "Makefile": "make", "justfile": "just", "Justfile": "just", ".justfile": "just", ".Justfile": "just", "Taskfile.yml": "task", "Taskfile.yaml": "task"}

func whereItIsCalled(text string, does work) map[string]string {
	if !word(runners[path.Base(does.name)]).MatchString(does.says) {
		return nil
	}
	return map[string]string{"": text}
}

var (
	shell = regexp.MustCompile(`\.(sh|bash|zsh)$|(^|/)[^./]+$`)
	ofUse = regexp.MustCompile(`(?i)(^|/)(scripts?|tasks|tools|ci|hack|bin)/|(^|/)[^/]*(check|test|lint|walk|verify|setup)[^/]*$`)
)

// whereItIsNamed is for a script that the check calls by its name. The program itself can stand there
// too, in a command that starts it: that is what is judged, and no judge.
func whereItIsNamed(text string, does work) map[string]string {
	if !namedIn(does.says, does.name) {
		return nil
	}
	return map[string]string{"": text}
}

// namedIn says whether commands name a script of the check.
func namedIn(says, name string) bool {
	if !shell.MatchString(name) && !ofUse.MatchString(name) || isTest(name) {
		return false
	}
	if !strings.Contains(name, "/") && word("./"+name).MatchString(says) {
		return true
	}
	says = strings.ReplaceAll(says, "./", "")
	for more := true; more && strings.ContainsAny(name, "/."); _, name, more = strings.Cut(name, "/") { // also as it is called from a folder on the way
		if word(name).MatchString(says) {
			return true
		}
	}
	return false
}

// comesTo is all that the commands of a round call: what mise.toml says of them, the scripts of the
// project that these name, and what those name in their turn. read has a file as the main branch has it
// and as it is after the change.
func comesTo(begins, names []string, read func(name string) []string) (says string) {
	for _, text := range read(CommandsFile) {
		for _, body := range miseParts(text, work{begins: begins}) {
			says += body + "\n"
		}
	}
	known := map[string]bool{}
	for more := true; more && len(known) < 200; {
		more = false
		for _, name := range names {
			if known[name] || strange.MatchString(name) {
				continue
			}
			base, its := path.Base(name), func(text string) string { return text }
			switch {
			case base == "package.json":
				its = func(text string) (scripts string) {
					for part, says := range packageParts(text, work{says: says}) {
						if strings.HasPrefix(part, "scripts.") {
							scripts += says + "\n"
						}
					}
					return scripts
				}
			case setsUp.MatchString(base):
			case runners[base] != "" && word(runners[base]).MatchString(says):
			case runners[base] == "" && namedIn(says, name):
			default:
				continue
			}
			known[name] = base != "package.json" // more of its scripts can be named later
			for _, text := range read(name) {
				if add := its(text); add != "" && !strings.Contains(says, add) {
					says, more = says+add+"\n", true
				}
			}
		}
	}
	return says
}

// setsUp are settings that can name a file which runs before each test.
var setsUp = regexp.MustCompile(`^(vitest|vite|jest|playwright)\.config\.\w+$`)
