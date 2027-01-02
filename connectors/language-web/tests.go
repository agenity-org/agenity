package languageweb

import (
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// Which tests a file has. Nothing of the project runs for that: its strings and comments are taken out, so a test that is commented out is none.

var webCall = regexp.MustCompile("(^|[^\\w$.])(describe|suite|context|it|test|specify|fit|fdescribe|xit|xtest|xspecify|xdescribe|xcontext)((?:\\s*\\.\\s*\\w+)*)\\s*([(`])")

var webMore = regexp.MustCompile("^((?:\\s*\\.\\s*\\w+)*)\\s*([(`])")

var webSkip = regexp.MustCompile(`\.\s*(skip|fixme)\s*\(`)

const (
	webTakes = " each for skipIf runIf " // they are called first, and give the function that makes the test
	webOff   = " skip todo fails failing fixme skipIf runIf "
	webNone  = " beforeEach afterEach beforeAll afterAll before after use step extend slow setTimeout info scoped override expect "
)

func testsOf(name, text string) (all []kits.Test) {
	masked := mask(text)
	type group struct{ from, to int }
	type found struct {
		kits.Test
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
			start := kits.Closes(masked, open)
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
		its := group{from, kits.Closes(masked, open)}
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
		one := found{kits.Test{File: name, Name: called, Same: kits.Hashed(text[rest:its.to])}, its}
		for range webSkip.FindAllString(masked[rest:its.to], -1) {
			one.Off = append(one.Off, "skip()")
		}
		tests = append(tests, one)
	}
	within := func(in []group, one group) bool {
		return slices.ContainsFunc(in, func(g group) bool { return g.from <= one.from && one.to <= g.to })
	}
	for _, one := range tests {
		if within(off, one.group) {
			one.Off = append(one.Off, "skip")
		}
		if len(only) > 0 && !within(only, one.group) {
			one.Off = append(one.Off, "only another one of its file runs")
		}
		all = append(all, one.Test)
	}
	return all
}

// beforePattern is what stands before a regular expression, and never before a division.
var beforePattern = regexp.MustCompile(`(^|=>|[(,=:\[!&|?{};+\-*%~^]|\b(return|typeof|case|in|of|delete|void|throw|new|else|do|await|yield))\s*$`)

var pattern = regexp.MustCompile(`^/(?:[^/\\\[\n]|\\.|\[(?:[^\]\\\n]|\\.)*\])+/[a-z]*`)

// mask is a text of TypeScript or JavaScript without what its strings, patterns and comments say.
func mask(text string) string {
	m := kits.Masker{In: text, Out: []byte(text)}
	var open []int // the brackets that are open in each ${ } of a template
	template := func(i int) int {
		for from := i; i < len(text); i++ {
			switch {
			case text[i] == '\\':
				i++
			case text[i] == '`':
				m.To(from, i)
				return i + 1
			case strings.HasPrefix(text[i:], "${"):
				m.To(from, i+2)
				open = append(open, 0)
				return i + 2
			}
		}
		return m.To(i, len(text))
	}
	for i := 0; i < len(text); {
		in := len(open) - 1
		switch c := text[i]; {
		case strings.HasPrefix(text[i:], "//"):
			i = m.To(i, m.Line(i))
		case strings.HasPrefix(text[i:], "/*"):
			i = m.To(i, m.After(i+2, "*/"))
		case c == '\'' || c == '"':
			i = m.Quoted(i, string(c))
		case c == '`':
			i = template(i + 1)
		case c == '/':
			if p := pattern.FindString(text[i:]); p != "" && beforePattern.Match(m.Out[max(0, i-200):i]) {
				i = m.To(i, i+len(p))
			} else {
				i++
			}
		case c == '}' && in >= 0 && open[in] == 0:
			m.Out[i], open = ' ', open[:in]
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
	return string(m.Out)
}
