package delivery

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io"
	"path"
	"regexp"
	"slices"
	"strings"
)

// Which tests a file has, in the three languages that Agenity knows (docs/adr/0049). Nothing of the
// project runs for that: Go is read with its own parser, the other two with their strings and comments
// taken out, so a test that is commented out is none.

// test is one that a file has.
type test struct {
	file, name string
	off        []string // the marks in it, or around it, that switch it off
	same       string   // the hash of what it does. Its name is not in it
}

var (
	webTests  = regexp.MustCompile(`\.(test|spec)\.[cm]?[jt]sx?$|(^|/)__tests__/.*\.[cm]?[jt]sx?$`)
	pyTests   = regexp.MustCompile(`(^|/)(test_[^/]*|[^/]*_test)\.py$`)
	webSource = regexp.MustCompile(`\.([cm]?[jt]sx?|svelte|vue|astro)$`)
	// helps are files that only the tests use.
	helps = regexp.MustCompile(`(^|/)(testdata|__fixtures__|fixtures|__mocks__|__snapshots__|tests?|testing|testutils?)/|(^|/)conftest\.py$|\.snap$`)
	// strange are folders whose files somebody else has written, and no runner of the project reads them.
	strange = regexp.MustCompile(`(^|/)(node_modules|vendor|third_party|\.venv|dist)/`)
)

// stackOf is the language of a source file, "" for another one.
func stackOf(name string) string {
	switch {
	case strange.MatchString(name):
		return ""
	case strings.HasSuffix(name, ".go"):
		return Go
	case strings.HasSuffix(name, ".py"):
		return Python
	case webSource.MatchString(name) && !strings.HasSuffix(name, ".d.ts"):
		return Web
	}
	return ""
}

// isTest says whether a runner looks for tests in a file of this name.
func isTest(name string) bool {
	switch stackOf(name) {
	case Go:
		return strings.HasSuffix(name, "_test.go")
	case Python:
		return pyTests.MatchString(name)
	case Web:
		return webTests.MatchString(name)
	}
	return false
}

// testsOf are the tests of a file, none for a file that a runner does not read as one.
func testsOf(name, text string) []test {
	if !isTest(name) {
		return nil
	}
	switch stackOf(name) {
	case Go:
		return goTests(name, text)
	case Python:
		return pythonTests(name, text)
	}
	return webTestsOf(name, text)
}

// hashed is the same for texts that differ in blanks alone: in how far a line stands to the right, or
// where it breaks.
func hashed(parts ...string) string {
	sum := sha256.New()
	for _, part := range parts {
		sum.Write([]byte(strings.Join(strings.Fields(part), " ")))
		sum.Write([]byte{0})
	}
	return hex.EncodeToString(sum.Sum(nil)[:8])
}

// ─── Go ──────────────────────────────────────────────────────────

var goTest = regexp.MustCompile(`^(Test|Fuzz|Example)($|[^a-z])`)

// goFile is a file as the parser of Go reads it, nil when it cannot.
func goFile(text string) (*token.FileSet, *ast.File) {
	set := token.NewFileSet()
	f, err := parser.ParseFile(set, "", text, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return nil, nil
	}
	return set, f
}

// goReads says whether `go test` takes a file at all: its name, its folder and its build tags decide.
func goReads(name, text string) bool {
	for _, folder := range strings.Split(path.Dir(name), "/") {
		if folder == "testdata" || folder != "." && strings.HasPrefix(folder, ".") || strings.HasPrefix(folder, "_") {
			return false
		}
	}
	on := build.Default
	on.CgoEnabled = true
	on.OpenFile = func(string) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(text)), nil }
	is, err := on.MatchFile("", path.Base(name))
	return is && err == nil
}

func goTests(name, text string) (all []test) {
	set, f := goFile(text)
	if f == nil {
		return nil // the check says no to such a file
	}
	reads := goReads(name, text)
	for _, fn := range functionsOf(f) {
		if fn.Recv != nil || !goTest.MatchString(fn.Name.Name) || fn.Name.Name == "TestMain" { // that one decides about all others, see mainParts
			continue
		}
		one := test{file: name, name: fn.Name.Name, same: hashed(text[set.Position(fn.Body.Pos()).Offset:set.Position(fn.Body.End()).Offset])}
		if !reads {
			one.off = append(one.off, "go test does not read this file")
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, is := n.(*ast.CallExpr)
			if !is {
				return true
			}
			if s, is := call.Fun.(*ast.SelectorExpr); is && slices.Contains([]string{"Skip", "Skipf", "SkipNow"}, s.Sel.Name) {
				one.off = append(one.off, "t."+s.Sel.Name)
			}
			return true
		})
		all = append(all, one)
	}
	return all
}

// ─── TypeScript and JavaScript ───────────────────────────────────

var (
	webCall = regexp.MustCompile("(^|[^\\w$.])(describe|suite|context|it|test|specify|fit|fdescribe|xit|xtest|xspecify|xdescribe|xcontext)((?:\\s*\\.\\s*\\w+)*)\\s*([(`])")
	webMore = regexp.MustCompile("^((?:\\s*\\.\\s*\\w+)*)\\s*([(`])")
	webSkip = regexp.MustCompile(`\.\s*(skip|fixme)\s*\(`)
)

const (
	webTakes = " each for skipIf runIf " // they are called first, and give the function that makes the test
	webOff   = " skip todo fails failing fixme skipIf runIf "
	webNone  = " beforeEach afterEach beforeAll afterAll before after use step extend slow setTimeout info scoped override expect "
)

func webTestsOf(name, text string) (all []test) {
	masked := maskWeb(text)
	type group struct{ from, to int }
	type found struct {
		test
		group
	}
	var tests []found
	var off, only []group
	for at := 0; ; {
		m := webCall.FindStringSubmatchIndex(masked[at:])
		if m == nil {
			break
		}
		from, end, open := at+m[4], at+m[5], at+m[8] // the word, and the bracket after its marks
		word, marks := masked[from:end], strings.Fields(strings.ReplaceAll(masked[end:at+m[7]], ".", " "))
		at = end
		in := func(list, mark string) bool { return strings.Contains(list, " "+mark+" ") }
		last := ""
		if len(marks) > 0 {
			last = marks[len(marks)-1]
		}
		for in(webTakes, last) { // describe.skipIf(…)(…), test.each`…`(…)
			start := closes(masked, open)
			after := webMore.FindStringSubmatchIndex(masked[start:])
			if after == nil {
				break
			}
			more := strings.Fields(strings.ReplaceAll(masked[start:start+after[3]], ".", " "))
			marks, open, last = append(marks, more...), start+after[4], ""
			if len(more) > 0 {
				last = more[len(more)-1]
			}
		}
		if masked[open] != '(' || slices.ContainsFunc(marks, func(mark string) bool { return in(webNone, mark) }) {
			continue
		}
		its := group{from, closes(masked, open)}
		first := open + 1 + len(masked[open+1:]) - len(strings.TrimLeft(masked[open+1:], " \t\r\n"))
		called, rest := "", first
		if first < its.to && strings.ContainsRune("'\"`", rune(masked[first])) {
			end := first + 1 + strings.IndexByte(masked[first+1:]+masked[first:first+1], masked[first])
			called, rest = text[first+1:min(end, len(text))], min(end+1, its.to)
		} else {
			if slices.Contains(marks, "skip") || slices.Contains(marks, "fixme") {
				continue // test.skip(when, why) is a mark of the test around it
			}
			rest = first + strings.IndexAny(masked[first:its.to]+",", ",)")
			called = strings.TrimSpace(text[first:min(rest, its.to)])
		}
		switchedOff := strings.HasPrefix(word, "x") || slices.ContainsFunc(marks, func(mark string) bool { return in(webOff, mark) })
		alone := strings.HasPrefix(word, "f") || slices.Contains(marks, "only")
		if switchedOff {
			off = append(off, its)
		}
		if alone {
			only = append(only, its)
		}
		if strings.HasSuffix(word, "describe") || word == "suite" || strings.HasSuffix(word, "context") || slices.Contains(marks, "describe") {
			continue
		}
		one := found{test{file: name, name: called, same: hashed(text[rest:its.to])}, its}
		for range webSkip.FindAllString(masked[rest:its.to], -1) {
			one.off = append(one.off, "skip()")
		}
		tests = append(tests, one)
	}
	within := func(in []group, one group) bool {
		return slices.ContainsFunc(in, func(g group) bool { return g.from <= one.from && one.to <= g.to })
	}
	for _, one := range tests {
		if within(off, one.group) {
			one.off = append(one.off, "skip")
		}
		if len(only) > 0 && !within(only, one.group) {
			one.off = append(one.off, "only another one of its file runs")
		}
		all = append(all, one.test)
	}
	return all
}

// closes is the place after the end of what opens at this one: a bracket, or a template. It is the end
// of the text when it does not end.
func closes(masked string, at int) int {
	if at >= len(masked) {
		return len(masked)
	}
	if masked[at] == '`' {
		if end := strings.IndexByte(masked[at+1:], '`'); end >= 0 {
			return at + 1 + end + 1
		}
		return len(masked)
	}
	depth := 0
	for i := at; i < len(masked); i++ {
		switch masked[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			if depth--; depth <= 0 {
				return i + 1
			}
		}
	}
	return len(masked)
}

// masker writes blanks over what is no program, and leaves the length and the lines as they are.
type masker struct {
	in  string
	out []byte
}

// to blanks up to a place, and returns it.
func (m masker) to(from, to int) int {
	to = min(to, len(m.in))
	for i := from; i < to; i++ {
		if m.out[i] != '\n' {
			m.out[i] = ' '
		}
	}
	return to
}

// line is where the line of a place ends.
func (m masker) line(at int) int {
	if n := strings.IndexByte(m.in[at:], '\n'); n >= 0 {
		return at + n
	}
	return len(m.in)
}

// after is the place behind the next end after from, or the end of the text.
func (m masker) after(from int, end string) int {
	if n := strings.Index(m.in[min(from, len(m.in)):], end); n >= 0 {
		return from + n + len(end)
	}
	return len(m.in)
}

// quoted blanks a string that begins at a place, but for its two marks. One of a single line ends there.
func (m masker) quoted(at int, mark string) int {
	i := at + len(mark)
	for ; i < len(m.in); i++ {
		switch {
		case m.in[i] == '\\':
			i++
		case strings.HasPrefix(m.in[i:], mark):
			m.to(at+len(mark), i)
			return i + len(mark)
		case m.in[i] == '\n' && len(mark) == 1:
			m.to(at+1, i)
			return i
		}
	}
	return m.to(at+1, len(m.in))
}

var (
	// beforePattern is what stands before a regular expression, and never before a division.
	beforePattern = regexp.MustCompile(`(^|=>|[(,=:\[!&|?{};+\-*%~^]|\b(return|typeof|case|in|of|delete|void|throw|new|else|do|await|yield))\s*$`)
	pattern       = regexp.MustCompile(`^/(?:[^/\\\[\n]|\\.|\[(?:[^\]\\\n]|\\.)*\])+/[a-z]*`)
)

// maskWeb is a text of TypeScript or JavaScript without what its strings, patterns and comments say.
func maskWeb(text string) string {
	m := masker{text, []byte(text)}
	var open []int // the brackets that are open in each ${ } of a template
	template := func(i int) int {
		for from := i; i < len(text); i++ {
			switch {
			case text[i] == '\\':
				i++
			case text[i] == '`':
				m.to(from, i)
				return i + 1
			case strings.HasPrefix(text[i:], "${"):
				m.to(from, i+2)
				open = append(open, 0)
				return i + 2
			}
		}
		return m.to(i, len(text))
	}
	for i := 0; i < len(text); {
		in := len(open) - 1
		switch c := text[i]; {
		case strings.HasPrefix(text[i:], "//"):
			i = m.to(i, m.line(i))
		case strings.HasPrefix(text[i:], "/*"):
			i = m.to(i, m.after(i+2, "*/"))
		case c == '\'' || c == '"':
			i = m.quoted(i, string(c))
		case c == '`':
			i = template(i + 1)
		case c == '/':
			if p := pattern.FindString(text[i:]); p != "" && beforePattern.Match(m.out[max(0, i-200):i]) {
				i = m.to(i, i+len(p))
			} else {
				i++
			}
		case c == '}' && in >= 0 && open[in] == 0:
			m.out[i], open = ' ', open[:in]
			i = template(i + 1)
		default:
			if in >= 0 && c == '{' {
				open[in]++
			} else if in >= 0 && c == '}' {
				open[in]--
			}
			i++
		}
	}
	return string(m.out)
}

// ─── Python ──────────────────────────────────────────────────────

var (
	pyDef   = regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)\s*\(`)
	pyClass = regexp.MustCompile(`^class\s+(\w+)\s*(?:\(([^)]*)\))?`)
	pyOff   = regexp.MustCompile(`(?i)\b(skip\w*|xfail|expectedFailure)\b`)
	pyNever = regexp.MustCompile(`__test__\s*=\s*False`)
	pySkips = regexp.MustCompile(`\b(?:pytest\s*\.\s*(?:skip|xfail|importorskip)|self\s*\.\s*skipTest|SkipTest)\b`)
)

func maskPython(text string) string {
	m := masker{text, []byte(text)}
	for i := 0; i < len(text); {
		switch {
		case text[i] == '#':
			i = m.to(i, m.line(i))
		case strings.HasPrefix(text[i:], `"""`), strings.HasPrefix(text[i:], "'''"):
			i = m.quoted(i, text[i:i+3])
		case text[i] == '"' || text[i] == '\'':
			i = m.quoted(i, text[i:i+1])
		default:
			i++
		}
	}
	return string(m.out)
}

// statement is one of Python with all that is indented under it.
type statement struct {
	indent   int
	from, to int
	marks    string // the decorators above it
}

// statements are those of a masked text, also the ones within others.
func statements(masked string) (all []statement) {
	var open []int // in all: whose end is not known yet
	depth, at := 0, 0
	marks, more := "", false // the decorators, and whether the last one goes on in the next line
	for line := range strings.Lines(masked) {
		start := at
		at += len(line)
		text := strings.TrimSpace(line)
		inside := depth > 0
		for _, c := range text {
			switch c {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth = max(depth-1, 0)
			}
		}
		if inside {
			if more {
				marks += " " + text
			}
			more = more && depth > 0
			continue
		}
		if text == "" {
			continue
		}
		indent := len(line) - len(strings.TrimLeft(line, " \t"))
		for len(open) > 0 && all[open[len(open)-1]].indent >= indent {
			all[open[len(open)-1]].to = start
			open = open[:len(open)-1]
		}
		if strings.HasPrefix(text, "@") {
			marks += " " + text
			more = depth > 0
			continue
		}
		open = append(open, len(all))
		all = append(all, statement{indent: indent, from: start + indent, to: len(masked), marks: marks})
		marks, more = "", false
	}
	return all
}

func pythonTests(name, text string) (all []test) {
	masked := maskPython(text)
	type class struct {
		to    int
		tests bool
		off   []string
	}
	var classes []class
	var file []string
	parts := statements(masked)
	for _, s := range parts {
		if s.indent > 0 {
			continue
		}
		switch says := masked[s.from:s.to]; {
		case strings.HasPrefix(says, "pytestmark") && pyOff.MatchString(says), pyNever.MatchString(says) && strings.HasPrefix(says, "__test__"),
			!pyDef.MatchString(says) && !pyClass.MatchString(says) && pySkips.MatchString(says):
			file = append(file, "a mark for the whole file")
		}
	}
	for _, s := range parts {
		says := masked[s.from:s.to]
		for len(classes) > 0 && classes[len(classes)-1].to <= s.from {
			classes = classes[:len(classes)-1]
		}
		var off []string
		if pyOff.MatchString(s.marks) {
			off = append(off, strings.TrimSpace(s.marks))
		}
		if m := pyClass.FindStringSubmatch(says); m != nil {
			if pyNever.MatchString(says) {
				off = append(off, "__test__")
			}
			classes = append(classes, class{s.to, strings.HasPrefix(m[1], "Test") || strings.Contains(m[2], "TestCase"), off})
			continue
		}
		m := pyDef.FindStringSubmatch(says)
		if m == nil {
			continue
		}
		inClass := len(classes) > 0
		if !strings.HasPrefix(m[1], "test") || !inClass && s.indent > 0 || inClass && !classes[len(classes)-1].tests {
			// Also what is defined within a function: nobody finds that. It ends nothing here.
			continue
		}
		begin := s.from + strings.IndexByte(says, '(')
		one := test{file: name, name: m[1], same: hashed(text[begin:s.to]), off: slices.Concat(file, off)}
		for _, c := range classes {
			one.off = append(one.off, c.off...)
		}
		for range pySkips.FindAllString(says, -1) {
			one.off = append(one.off, "skip()")
		}
		all = append(all, one)
	}
	return all
}

// ─── what got weaker ─────────────────────────────────────────────

// changed is a file that is not as it is on the main branch.
type changed struct {
	name        string
	was, is     []byte
	wasID, isID string // of the objects in git
	had         bool   // the main branch has it
	has         bool   // it is there after the change
	link        bool   // it is no file after the change, and is says where it leads
	large       bool   // one of the two is too large to be read here
}

// weaker names the tests that are gone and those that are switched off. Only changed files count: in
// the others all is as it was.
func weaker(files []changed) (all []Change) {
	was, is := map[string][]test{}, map[string][]test{}
	for _, f := range files {
		if f.large {
			if f.had && isTest(f.name) {
				all = append(all, Change{Kind: Unread, File: f.name, Print: hashed(string(Unread), f.name, f.wasID, f.isID)})
			}
			continue
		}
		for _, one := range testsOf(f.name, string(f.was)) {
			was[one.name] = append(was[one.name], one)
		}
		now := f.is
		if f.link { // no runner follows it to tests that count here
			now = nil
		} else if _, reads := goFile(string(f.is)); f.has && reads == nil && stackOf(f.name) == Go && goReads(f.name, string(f.is)) {
			now = f.was // nobody can read it. The check says so, and nothing else is to be said about it
		}
		for _, one := range testsOf(f.name, string(now)) {
			is[one.name] = append(is[one.name], one)
		}
	}
	marks := func(tests []test) (n int) {
		for _, one := range tests {
			n += len(one.off)
		}
		return n
	}
	fresh := map[string]int{} // what the tests under a new name do, and how many do the same
	for name, tests := range is {
		for _, one := range tests[min(len(was[name]), len(tests)):] {
			if len(one.off) == 0 {
				fresh[one.same]++
			}
		}
	}
	for name, before := range was {
		now := is[name]
		slices.SortStableFunc(before, func(a, b test) int { // of several with one name those are gone that nobody finds again
			found := func(it test) int {
				if slices.ContainsFunc(now, func(one test) bool { return one.same == it.same }) {
					return 0
				}
				return 1
			}
			return found(a) - found(b)
		})
		for _, one := range before[min(len(now), len(before)):] {
			if fresh[one.same] > 0 { // it has another name now
				fresh[one.same]--
				continue
			}
			all = append(all, Change{Kind: Removed, File: one.file, What: one.name, Print: hashed(string(Removed), one.name, one.same)})
		}
		if len(now) > 0 && marks(now) > marks(before[:min(len(now), len(before))]) {
			at := slices.IndexFunc(now, func(one test) bool { return len(one.off) > 0 })
			all = append(all, Change{Kind: SwitchedOff, File: now[at].file, What: name, Print: hashed(string(SwitchedOff), name, now[at].same, strings.Join(now[at].off, " "))})
		}
	}
	slices.SortFunc(all, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.File, b.File), cmp.Compare(a.What, b.What), cmp.Compare(a.Print, b.Print))
	})
	return all
}
