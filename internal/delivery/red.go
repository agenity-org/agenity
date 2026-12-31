package delivery

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Has anybody seen the new tests of a push red (docs/adr/0049, 4)? They run without the change, and then
// with a program that is broken on purpose. One that says yes even then notices nothing.

// newTest is a new test, or one that is different.
type newTest struct {
	test
	stack string
	isNew bool // the main branch has none of its name
	// spared: a green one is no sign here, because nothing breaks what it looks at. Nobody has seen it red
	// then, and nobody says that it cannot be.
	spared bool
}

// newTests are the tests that changed files have and the main branch does not have like this. One that has
// only moved, or has another name, is none.
func newTests(files []changed) (all []newTest) {
	had, named := map[string]int{}, map[string]bool{}
	key := func(one test) string { return stackOf(one.file) + " " + one.same }
	for _, f := range files {
		for _, one := range testsOf(f.name, string(f.was)) {
			had[key(one)]++
			named[stackOf(f.name)+" "+one.name] = true
		}
	}
	var left []newTest
	for _, f := range files {
		if !f.has || f.link || f.large {
			continue
		}
		before := testsOf(f.name, string(f.was))
		for _, one := range testsOf(f.name, string(f.is)) {
			if had[key(one)] > 0 && slices.ContainsFunc(before, func(old test) bool { return old.name == one.name && old.same == one.same }) {
				had[key(one)]--
				continue
			}
			left = append(left, newTest{test: one, stack: stackOf(f.name), isNew: !named[stackOf(f.name)+" "+one.name]})
		}
	}
	for _, one := range left {
		switch {
		case had[key(one.test)] > 0:
			had[key(one.test)]--
		case len(one.off) > 0: // it does not run at all, and whoever switched it off is asked for that
		case one.stack == Go && strings.HasPrefix(one.name, "Example"): // some only show how it is used
		default:
			all = append(all, one)
		}
	}
	return all
}

// breaking is one way to break a program: these files are different, and the tests get this in their
// surroundings.
type breaking struct {
	files []laid
	env   string
}

// proof is what a round needs for that. It is read before anything of the change runs.
type proof struct {
	all     []*newTest
	before  []laid          // what the change did, but for the tests and what runs them, as the main branch has it
	changed map[string]bool // the languages of the program in which it did something
	after   []laid          // the files of before and of broken as the change has them
	broken  map[string][]breaking
	texts   map[string]string // the sources and the settings of the runners, after the change
	calls   []string          // how this project calls pytest
	modules map[string]bool   // the names of the modules in Python that are broken
}

// runsWith are the files that the tests run with, besides those that decide: what is installed goes by them.
var runsWith = regexp.MustCompile(`(^|/)(package(-lock)?\.json|npm-shrinkwrap\.json|pnpm-(lock|workspace)\.yaml|yarn\.lock|bun\.lockb?|go\.(mod|sum|work|work\.sum)|uv\.lock|poetry\.lock|Pipfile(\.lock)?|` +
	`requirements[\w.-]*\.(txt|in)|setup\.py|mise\.lock)$|\.config\.\w+$`)

// ofRunner says whether a file belongs to the tests and to what runs them, and not to the program.
func ofRunner(name string) bool {
	rule := ruleOf(name)
	return isTest(name) || helps.MatchString(name) || runsWith.MatchString(name) || rule != nil && rule.files != scripts
}

func (r *Rounds) proves(ctx context.Context, tree string, c compared) (p proof, err error) {
	if len(c.tests) == 0 {
		return p, nil
	}
	ctx, cancel := context.WithTimeout(ctx, gitTakes)
	defer cancel()
	has := map[string]bool{}
	for i := range c.tests {
		p.all = append(p.all, &c.tests[i])
		has[c.tests[i].stack] = true
	}
	var ids, back []string
	for _, name := range slices.Sorted(maps.Keys(both(c.was, c.is))) {
		was, is := c.was[name], c.is[name]
		if was != is && !ofRunner(name) && was.mode != aStock && is.mode != aStock {
			back = append(back, name)
			ids = append(ids, was.id, is.id)
		} else if is.mode != aStock && (has[stackOf(name)] || runsWith.MatchString(name) || configText.MatchString(name) || ruleOf(name) != nil) {
			ids = append(ids, is.id)
		}
	}
	texts, err := r.texts(ctx, tree, slices.DeleteFunc(ids, func(id string) bool { return id == "" }))
	if err != nil {
		return p, err
	}
	p.texts, p.changed = map[string]string{}, map[string]bool{}
	unread := map[string]bool{} // the languages of which a part stays whole, because it is too large to be read here
	for name, e := range c.is {
		if text, is := texts[e.id]; is && e.mode != aLink {
			p.texts[name] = string(text)
		} else if !is && product(name) {
			unread[stackOf(name)] = true
		}
	}

	whole := true
	news := map[string]bool{}
	for _, name := range back {
		was, is := c.was[name], c.is[name]
		before, had := texts[was.id]
		after, has := texts[is.id]
		if had != (was.id != "") || has != (is.id != "") { // it is too large to be read here
			whole = whole && stackOf(name) == ""
			continue
		}
		p.before = append(p.before, laid{name, was.mode, before})
		p.after = append(p.after, laid{name, is.mode, after})
		if product(name) {
			p.changed[stackOf(name)] = true
		}
		if stackOf(name) == Go {
			maps.Copy(news, goNews(string(before), string(after)))
		}
	}
	if !whole {
		p.before, p.changed = nil, map[string]bool{}
	}

	tests, kept := map[string]bool{}, map[string]bool{}
	for _, f := range p.after {
		kept[f.Name] = true
	}
	packages := regexp.MustCompile(`"name"\s*:\s*"([^"\s]+)"`)
	var own []string // the names of the packages that this repository has itself
	for name, text := range p.texts {
		if m := packages.FindStringSubmatch(text); path.Base(name) == "package.json" && m != nil {
			own = append(own, m[1])
		}
	}
	for _, one := range p.all {
		tests[one.file] = true
		text := p.texts[one.file]
		switch one.stack {
		case Go:
			one.spared = goMentions(text, one.name, news)
		case Web: // it can get what somebody has built of one of them before
			one.spared = slices.ContainsFunc(own, func(name string) bool {
				return regexp.MustCompile(`['"]` + regexp.QuoteMeta(name) + `['"/]`).MatchString(text)
			})
		}
		one.spared = one.spared || unread[one.stack]
	}
	p.broken = map[string][]breaking{}
	adds := func(stack string, files map[string]string, env string) {
		one := breaking{env: env}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			is := c.is[name]
			one.files = append(one.files, laid{name, cmp.Or(is.mode, "100644"), []byte(files[name])})
			if !kept[name] {
				kept[name] = true
				p.after = append(p.after, laid{name, is.mode, texts[is.id]})
			}
		}
		if slices.ContainsFunc(one.files, func(f laid) bool { return product(f.Name) }) {
			p.broken[stack] = append(p.broken[stack], one)
		}
	}
	if has[Go] {
		files := breakGo(p.texts, tests)
		adds(Go, files, brokenAs+"="+loudly)
		adds(Go, files, brokenAs+"="+quietly)
	}
	if has[Python] {
		files := breakPython(p.texts)
		adds(Python, files, "")
		p.modules = map[string]bool{}
		for name := range files {
			for _, part := range strings.Split(strings.TrimSuffix(name, ".py"), "/") {
				p.modules[part] = true
			}
		}
		read := func(name string) []string { return []string{p.texts[name]} }
		p.calls = pytestOf(comesTo(begin(p.texts[CommandsFile]), slices.Sorted(maps.Keys(p.texts)), read), p.texts["uv.lock"] != "")
	}
	if has[Web] {
		adds(Web, breakWeb(p.texts, loudly), "")
		adds(Web, breakWeb(p.texts, quietly), "")
	}
	return p, nil
}

// colour of a test in one run.
type colour int

const (
	nobodyKnows colour = iota // it did not run, was skipped, or its runner is one that Agenity does not know
	isGreen
	isRed
)

type calling = func(ctx context.Context, step, title string, args ...string) (ending, string, error)

// seenRed runs them. words are for those that nobody has seen red, and of which nobody knows why.
func (p proof) seenRed(ctx context.Context, b box, limit time.Duration, run calling) (found []Change, words string) {
	outer := ctx
	ctx, end := context.WithTimeout(ctx, limit/3)
	defer end()
	saw := map[*newTest][]colour{} // without the change, and in each way in which the program was broken
	look := func(stack, title string, lays []laid, env string, tests []*newTest) error {
		over := map[string]bool{}
		for _, f := range lays {
			over[f.Name] = true
		}
		rest := slices.DeleteFunc(slices.Clone(p.after), func(f laid) bool { return over[f.Name] })
		if err := b.lays(ctx, append(rest, lays...)); err != nil {
			return err
		}
		is := p.ask(ctx, stack, env, tests, limit/3, func(args []string) (ending, string, error) { return run(ctx, stepTests, title, args...) })
		for _, one := range tests {
			saw[one] = append(saw[one], is[one])
		}
		return nil
	}
	var err error
	for _, stack := range Stacks {
		var tests []*newTest
		for _, one := range p.all {
			if one.stack == stack {
				tests = append(tests, one)
			}
		}
		if len(tests) == 0 || err != nil {
			continue
		}
		var none, never []Change
		all, notGreen := len(tests), func(one *newTest) bool { return len(saw[one]) == 0 || saw[one][len(saw[one])-1] != isGreen }
		if len(p.before) > 0 {
			err = look(stack, "the new tests, without the change", p.before, "", tests)
			if p.changed[stack] && slices.ContainsFunc(tests, func(one *newTest) bool { return one.isNew }) && !slices.ContainsFunc(tests, notGreen) {
				none = append(none, unnoticed(tests))
			}
			tests = slices.DeleteFunc(tests, func(one *newTest) bool { return slices.Contains(saw[one], isRed) })
		}
		for _, way := range p.broken[stack] {
			if len(tests) == 0 || err != nil {
				break
			}
			err = look(stack, "the new tests, with a program that is broken on purpose", way.files, way.env, tests)
			tests = slices.DeleteFunc(tests, notGreen)
		}
		if len(p.broken[stack]) > 0 && err == nil {
			for _, one := range tests {
				if !one.spared {
					never = append(never, Change{Kind: NeverRed, File: one.file, What: one.name, Print: hashed(string(NeverRed), one.name, one.same)})
				}
			}
		}
		if len(never) == all { // the same is not said in two ways
			none = nil
		}
		found = slices.Concat(found, none, never)
	}
	if no := b.lays(outer, p.after); err == nil {
		err = no
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "delivery: the new tests could not all be tried: %v\n", err)
	}
	var open []*newTest
	for _, one := range p.all {
		if !slices.Contains(saw[one], isRed) && !slices.ContainsFunc(found, func(c Change) bool { return c.Kind == NeverRed && c.File == one.file && c.What == one.name }) {
			open = append(open, one)
		}
	}
	if len(open) > 0 {
		words = fmt.Sprintf("Nobody has seen the new test %q of %s red", cutAt(seen(open[0].name), 80), seen(open[0].file))
		if n := len(open) - 1; n > 0 {
			words += fmt.Sprintf(", nor %d more", n)
		}
		words += "."
	}
	return found, words
}

func unnoticed(tests []*newTest) Change {
	parts := []string{string(Unnoticed)}
	for _, one := range tests {
		parts = append(parts, one.name+" "+one.same)
	}
	slices.Sort(parts[1:])
	return Change{Kind: Unnoticed, File: tests[0].file, Print: hashed(parts...)}
}

// ─── the runners ─────────────────────────────────────────────────

// folderOf is the folder from which the runner of a file is called: the nearest one above it that has a
// file like this.
func (p proof) folderOf(name string, like func(name string) bool) string {
	for dir := path.Dir(name); ; dir = path.Dir(dir) {
		if like(dir) || dir == "." {
			return dir
		}
	}
}

func (p proof) folder(one *newTest) string {
	any := func(names ...string) func(string) bool {
		return func(dir string) bool {
			return slices.ContainsFunc(names, func(name string) bool { _, is := p.texts[path.Join(dir, name)]; return is })
		}
	}
	switch one.stack {
	case Go:
		return p.folderOf(one.file, any("go.mod"))
	case Python:
		return p.folderOf(one.file, any("pyproject.toml", "requirements.txt", "pytest.ini", "setup.py", "setup.cfg", "tox.ini"))
	}
	return p.folderOf(one.file, func(dir string) bool { return webRunner.MatchString(p.texts[path.Join(dir, "package.json")]) })
}

var webRunner = regexp.MustCompile(`"(vitest|jest)"\s*:`)

// ask runs tests, and says of each what came out. When a fault in one of them has ended the whole program,
// those that did not come to their turn run again, as long as there is time and there are fewer each time.
func (p proof) ask(ctx context.Context, stack, env string, tests []*newTest, limit time.Duration, run func(args []string) (ending, string, error)) map[*newTest]colour {
	is, in := map[*newTest]colour{}, map[string][]*newTest{}
	for _, one := range tests {
		dir := p.folder(one)
		in[dir] = append(in[dir], one)
	}
	for _, dir := range slices.Sorted(maps.Keys(in)) {
		left := in[dir]
		for len(left) > 0 {
			args := p.command(stack, dir, left, limit)
			if args == nil {
				break
			}
			if env != "" {
				args = append([]string{"env", env}, args...)
			}
			args = append([]string{"exec", "--"}, args...)
			if dir != "." {
				args = append([]string{"-C", dir}, args...)
			}
			e, said, err := run(args)
			if err != nil || e.Limit != "" || ctx.Err() != nil {
				return is
			}
			got, ended := p.read(stack, dir, left, said)
			maps.Copy(is, got)
			left = slices.DeleteFunc(slices.Clone(left), func(one *newTest) bool { _, has := got[one]; return has })
			if !ended || len(got) == 0 {
				break
			}
		}
	}
	return is
}

// within is a file as its folder names it.
func within(dir, name string) string {
	if dir == "." {
		return name
	}
	return strings.TrimPrefix(name, dir+"/")
}

func (p proof) command(stack, dir string, tests []*newTest, limit time.Duration) (args []string) {
	var files, folders, names []string
	for _, one := range tests {
		file := within(dir, one.file)
		files, folders, names = append(files, file), append(folders, "./"+path.Dir(file)), append(names, regexp.QuoteMeta(one.name))
	}
	for _, all := range []*[]string{&files, &folders, &names} {
		slices.Sort(*all)
		*all = slices.Compact(*all)
	}
	switch stack {
	case Go:
		if _, module := moduleOf(p.texts, tests[0].file); module == "" {
			return nil
		}
		return append([]string{"go", "test", "-v", "-vet=off", "-count=1", fmt.Sprintf("-timeout=%ds", max(int(limit.Seconds())*3/4, 10)), "-run", "^(" + strings.Join(names, "|") + ")$"}, folders...)
	case Python:
		// It writes to where it is read, so a module can say that it was loaded.
		return slices.Concat(p.calls, []string{"-q", "-s", "-rA", "--tb=line", "--color=no", "--maxfail=0", "--continue-on-collection-errors"}, files)
	}
	m := webRunner.FindStringSubmatch(p.texts[path.Join(dir, "package.json")])
	switch {
	case m == nil:
		return nil
	case regexp.MustCompile(`"vitest"\s*:`).MatchString(p.texts[path.Join(dir, "package.json")]):
		return append([]string{"npx", "--no", "--", "vitest", "run", "--reporter=json", "--bail=0"}, files...)
	}
	return append([]string{"npx", "--no", "--", "jest", "--json", "--bail=0", "--coverage=false", "--runTestsByPath"}, files...)
}

// calledSo is a word of a command that needs no shell.
var calledSo = regexp.MustCompile(`^[\w./@:+=-]+$`)

// pytestOf is how the check calls pytest, up to its name: `uv run --no-sync pytest`, `python -m pytest`.
func pytestOf(says string, locked bool) []string {
	for _, one := range regexp.MustCompile("[\"'\\n;&|()\\[\\]`]+").Split(says, -1) {
		words := strings.Fields(one)
		at := slices.IndexFunc(words, func(word string) bool { return path.Base(word) == "pytest" || path.Base(word) == "py.test" })
		for at > 0 && strings.Contains(words[0], "=") { // a variable, which stays with the check
			words, at = words[1:], at-1
		}
		if at < 0 || slices.ContainsFunc(words[:at+1], func(word string) bool { return !calledSo.MatchString(word) }) {
			continue
		}
		return words[:at+1]
	}
	if locked {
		return []string{"uv", "run", "--no-sync", "pytest"}
	}
	return []string{"python", "-m", "pytest"}
}

// read takes what a runner says of these tests. ended: a fault has ended all of it before some had their turn.
func (p proof) read(stack, dir string, tests []*newTest, said string) (got map[*newTest]colour, ended bool) {
	got = map[*newTest]colour{}
	// Of several with one name, one that is red says that they notice something.
	tells := func(is colour, whose func(one *newTest) bool) {
		for _, one := range tests {
			if whose(one) {
				got[one] = max(got[one], is)
			}
		}
	}
	switch stack {
	case Go:
		_, module := moduleOf(p.texts, tests[0].file)
		return got, readGo(said, func(folder, name string, is colour) {
			tells(is, func(one *newTest) bool {
				return one.name == name && path.Join(module, path.Dir(within(dir, one.file))) == folder
			})
		})
	case Python:
		loaded := map[string]bool{}
		for line := range strings.Lines(said) {
			if _, name, is := strings.Cut(strings.TrimSpace(line), pythonLoaded); is {
				for _, part := range strings.Split(name, ".") {
					loaded[part] = true
				}
			}
		}
		broken := len(loaded) > 0
		for _, m := range pySaid.FindAllStringSubmatch(said, -1) {
			is := map[string]colour{"PASSED": isGreen, "XPASS": isGreen, "FAILED": isRed, "ERROR": isRed}[m[1]]
			name, _, _ := strings.Cut(m[3], "[")
			name = name[strings.LastIndex(name, ":")+1:]
			tells(is, func(one *newTest) bool { return one.name == name && strings.HasSuffix("/"+one.file, "/"+m[2]) })
		}
		for one, is := range got { // it looks at a module that is installed, and not at the one that lies here
			for _, m := range pyImport.FindAllStringSubmatch(p.texts[one.file], -1) {
				if name, _, _ := strings.Cut(m[1]+m[2], "."); is == isGreen && p.modules[name] && !broken {
					one.spared = true
				}
			}
		}
		return got, false
	}
	at := webSaid.FindStringIndex(said)
	if at == nil {
		return got, false
	}
	var all struct {
		TestResults []struct {
			Name             string
			AssertionResults []struct{ Title, Status string }
		}
	}
	if json.NewDecoder(strings.NewReader(said[at[0]:])).Decode(&all) != nil {
		return got, false
	}
	for _, file := range all.TestResults {
		for _, its := range file.AssertionResults {
			is := map[string]colour{"passed": isGreen, "failed": isRed}[its.Status]
			tells(is, func(one *newTest) bool {
				return strings.HasSuffix("/"+file.Name, "/"+one.file) && titled(one.name).MatchString(its.Title)
			})
		}
	}
	return got, false
}

var (
	goSaid   = regexp.MustCompile(`(?:^=== RUN\s+(\S+)$|--- (PASS|FAIL|SKIP): (\S+) \([\d.]+s\)|^(ok  |FAIL)\t(\S+)(.*))`)
	pySaid   = regexp.MustCompile(`(?m)^(PASSED|FAILED|ERROR|XPASS) (\S+?\.py)::(\S+)`)
	pyImport = regexp.MustCompile(`(?m)^\s*(?:from\s+([\w.]+)\s+import|import\s+([\w.]+))`)
	webSaid  = regexp.MustCompile(`\{"num\w+":`)
	fillsIn  = regexp.MustCompile(`\$\{[^}]*\}|%[a-zA-Z#%$]|\$[\w.]+`)
)

// titled is how the title of a test in a source file looks when it runs.
func titled(name string) *regexp.Regexp {
	name = strings.NewReplacer(`\'`, `'`, `\"`, `"`, "\\`", "`").Replace(name)
	like, at := "^", 0
	for _, m := range fillsIn.FindAllStringIndex(name, -1) {
		like += regexp.QuoteMeta(name[at:m[0]]) + "(?s:.*)"
		at = m[1]
	}
	return regexp.MustCompile(like + regexp.QuoteMeta(name[at:]) + "$")
}

// readGo tells of each test how it ended. One that began and did not end was in the middle of its work
// when a fault or its time ended the program of its package.
func readGo(said string, tell func(folder, name string, is colour)) (ended bool) {
	is, open := map[string]colour{}, map[string]bool{}
	for line := range strings.Lines(said) {
		m := goSaid.FindStringSubmatch(strings.TrimRight(line, "\r\n"))
		switch {
		case m == nil:
		case m[1] != "":
			if !strings.Contains(m[1], "/") {
				open[m[1]] = true
			}
		case m[2] != "":
			if !strings.Contains(m[3], "/") {
				is[m[3]] = map[string]colour{"PASS": isGreen, "FAIL": isRed}[m[2]]
				delete(open, m[3])
			}
		default:
			if m[4] == "FAIL" && !strings.Contains(m[6], "[") { // else it was not even built
				ended = ended || strings.Contains(said, "\npanic: ") || strings.Contains(said, "\nfatal error: ") || len(open) > 0
				for name := range open {
					is[name] = isRed
				}
			}
			for name, one := range is {
				tell(m[5], name, one)
			}
			is, open = map[string]colour{}, map[string]bool{}
		}
	}
	return ended
}
