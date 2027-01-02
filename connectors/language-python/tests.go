package languagepython

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// Which tests a file has, and what in the settings decides about them. Nothing of the project runs for that: its strings and comments are taken out.

var pyDef = regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)\s*\(`)

var pyClass = regexp.MustCompile(`^class\s+(\w+)\s*(?:\(([^)]*)\))?`)

var pyOff = regexp.MustCompile(`(?i)\b(skip\w*|xfail|expectedFailure)\b`)

var pyNever = regexp.MustCompile(`__test__\s*=\s*False`)

var pySkips = regexp.MustCompile(`\b(?:pytest\s*\.\s*(?:skip|xfail|importorskip)|self\s*\.\s*skipTest|SkipTest)\b`)

func mask(text string) string {
	m := kits.Masker{In: text, Out: []byte(text)}
	for i := 0; i < len(text); {
		switch {
		case text[i] == '#':
			i = m.To(i, m.Line(i))
		case strings.HasPrefix(text[i:], `"""`), strings.HasPrefix(text[i:], "'''"):
			i = m.Quoted(i, text[i:i+3])
		case text[i] == '"' || text[i] == '\'':
			i = m.Quoted(i, text[i:i+1])
		default:
			i++
		}
	}
	return string(m.Out)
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

func testsOf(name, text string) (all []kits.Test) {
	masked := mask(text)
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
		one := kits.Test{File: name, Name: m[1], Same: kits.Hashed(text[begin:s.to]), Off: slices.Concat(file, off)}
		for _, c := range classes {
			one.Off = append(one.Off, c.off...)
		}
		for range pySkips.FindAllString(says, -1) {
			one.Off = append(one.Off, "skip()")
		}
		all = append(all, one)
	}
	return all
}

// builds are the tables of pyproject.toml under [tool] that say how the project is packed, and judge nothing.
var builds = regexp.MustCompile(`^\[?tool\.(uv|hatch|setuptools|poetry|pdm|flit|maturin|briefcase)(\.|\]|$)`)

func settingParts(text string, _ kits.Work) map[string]string {
	parts := map[string]string{}
	for table, body := range kits.Sections(text) {
		if strings.HasPrefix(strings.TrimPrefix(table, "["), "tool") && !builds.MatchString(table) {
			parts[table] = body
		}
	}
	return parts
}

var pyHook = regexp.MustCompile(`^(async\s+)?def\s+pytest_|\bcollect_ignore|\bpytest_plugins\b|\bautouse\s*=\s*True|\bpytestmark\b|\b(sys|os)\s*\.\s*_?exit\b|\bpytest\s*\.\s*(exit|skip)\b|\bskip`)

// hookParts are the parts of a conftest.py with which it reaches into each test. A new fixture is none.
func hookParts(text string, does kits.Work) map[string]string {
	if path.Base(does.Name) != "conftest.py" {
		return map[string]string{"": text}
	}
	parts, masked := map[string]string{}, mask(text)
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
