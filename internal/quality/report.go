package quality

import (
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/safety"
)

// Lint is what the linters of a project have found.
type Lint struct {
	Findings int
	Tools    []string
}

var (
	colours = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")
	ofTask  = regexp.MustCompile(`^(\[[\w:.@/-]+\] |[\w@/.-]+:[A-Za-z][\w:-]*: )`) // many runners put the name of the command before
)

// linesIn are those of what a check has written, without colours and without what the runner puts before them.
func linesIn(said string, each func(line string)) {
	for line := range strings.Lines(colours.ReplaceAllString(said, "")) {
		line = strings.TrimRight(line, " \t\r\n")
		if name := ofTask.FindString(line); name != "" && !strings.HasPrefix(line, "Tests:") {
			line = line[len(name):]
		}
		each(line)
	}
}

// TestsIn reads how many tests ran. false when nobody can say it: "ok" for a whole package is no number.
func TestsIn(k kits.Set, said string) (t kits.Ran, known bool) {
	summaries := k.Summaries()
	linesIn(said, func(line string) {
		for _, s := range summaries {
			one := s.Line.FindStringSubmatch(line)
			if one == nil {
				continue
			}
			if s.Reads == nil {
				t.Counts(one[1])
			} else if !s.Reads(one, &t) {
				continue
			}
			if known = true; !slices.Contains(t.Tools, s.Tool) {
				t.Tools = append(t.Tools, s.Tool)
			}
			return
		}
	})
	return t, known
}

// aCommand is a line in which a runner says what it runs.
var aCommand = regexp.MustCompile(`^(?:\$|>|\+|\[[\w:.-]+\] \$) (.+)$`)

// LintIn reads what the linters have found. false when none of them is seen to have run to its end.
func LintIn(k kits.Set, said string, green bool) (l Lint, known bool) {
	linters, ran, found, at := k.Linters(), map[string]bool{}, map[string]int{}, ""
	for line := range strings.Lines(colours.ReplaceAllString(said, "")) {
		line = strings.TrimSpace(line)
		command := aCommand.FindStringSubmatch(line)
		if name := ofTask.FindString(line); name != "" {
			line = line[len(name):]
		}
		for _, one := range linters {
			if command != nil && one.Called.MatchString(command[1]) {
				ran[one.Tool], at = true, one.Tool
			}
		}
		if command != nil {
			continue
		}
		for _, one := range linters {
			parts := one.Last.FindStringSubmatch(line)
			if parts == nil || !ran[one.Tool] || one.Near && at != one.Tool {
				continue
			}
			for _, part := range parts[1:] {
				n, err := strconv.Atoi(part)
				if err != nil { // one line for each finding
					n = 1
				}
				found[one.Tool] += n
			}
		}
	}
	for _, one := range linters {
		if _, counted := found[one.Tool]; ran[one.Tool] && (counted || green) { // one that finds nothing says nothing
			l.Findings, l.Tools = l.Findings+found[one.Tool], append(l.Tools, one.Tool)
		}
	}
	return l, len(l.Tools) > 0
}

// ─── coverage ────────────────────────────────────────────────────

// Coverage is which lines a test has run: by the file as git names it, and by the line.
type Coverage struct {
	Lines map[string]map[int]bool
	Tools []string
}

// Add reads one of the reports that the kits know. dir is the folder that it belongs to, "" for the first one, and ours says which files the commit has.
func (c *Coverage) Add(k kits.Set, report, dir string, text []byte, ours func(name string) bool) {
	names := map[string]string{}
	name := func(said string) string { // a computer, a module and a folder can stand before it
		is, there := names[said]
		if !there {
			for rest := strings.ReplaceAll(said, `\`, "/"); rest != ""; {
				if at := path.Join(dir, rest); ours(at) && isCode(k, at) && !safety.IsTest(at) {
					is = at
					break
				}
				_, rest, _ = strings.Cut(rest, "/")
			}
			names[said] = is
		}
		return is
	}
	any := false
	ran := func(said string, from, to int, did bool) {
		at := name(said)
		if at == "" || from < 1 || to-from > 20000 {
			return
		}
		if any = true; c.Lines == nil {
			c.Lines = map[string]map[int]bool{}
		}
		if c.Lines[at] == nil {
			c.Lines[at] = map[int]bool{}
		}
		for line := from; line <= to; line++ {
			c.Lines[at][line] = c.Lines[at][line] || did
		}
	}
	all := k.Reports()
	its := slices.IndexFunc(all, func(one kits.Report) bool { return one.Name == report })
	if its < 0 {
		return
	}
	all[its].Read(text, ran)
	if tool := all[its].Tool; any && !slices.Contains(c.Tools, tool) {
		c.Tools = append(c.Tools, tool)
	}
}

// Sum counts them, and those that the change has brought.
func (c *Coverage) Sum(added Added) (ran, all, newRan, isNew int) {
	for file, lines := range c.Lines {
		for line, did := range lines {
			new := added.Has(file, line)
			all++
			if new {
				isNew++
			}
			if did {
				ran++
				if new {
					newRan++
				}
			}
		}
	}
	return ran, all, newRan, isNew
}
