package quality

import (
	"bufio"
	"bytes"
	"encoding/json"
	"encoding/xml"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/safety"
)

// Tests are those that the check of a project has run, as its own programs say it.
type Tests struct {
	Run, Red, Skipped int
	Tools             []string
}

// Lint is what the linters of a project have found.
type Lint struct {
	Findings int
	Tools    []string
}

var (
	colours = regexp.MustCompile("\x1b\\[[0-9;?]*[A-Za-z]")
	ofTask  = regexp.MustCompile(`^(\[[\w:.@/-]+\] |[\w@/.-]+:[A-Za-z][\w:-]*: )`) // mise, turbo and nx put the name of the command before
	number  = regexp.MustCompile(`(\d+) ([a-z]+)`)
)

// summary is how a program says at its end how many tests it ran.
type summary struct {
	tool string
	line *regexp.Regexp
}

var summaries = []summary{
	{"vitest", regexp.MustCompile(`^\s*Tests  (\d+ .*)\(\d+\)$`)},
	{"jest", regexp.MustCompile(`^Tests: +(\d+ .*, )?\d+ total$`)},
	{"pytest", regexp.MustCompile(`^(?:=+ )?(\d+ (?:passed|failed|skipped|errors?|xfailed|xpassed|deselected|warnings?)\b.*) in [\d.]+s\b.*$`)},
	{"cargo", regexp.MustCompile(`^test result: \w+\. (.*)$`)},
	{"playwright", regexp.MustCompile(`^  (\d+ (?:passed|failed|flaky|skipped|did not run|interrupted))(?: \([\d.]+m?s\))?$`)},
	{"mocha", regexp.MustCompile(`^  (\d+ (?:passing|failing|pending))(?: \(\d+m?s\))?$`)},
	{"gotestsum", regexp.MustCompile(`^DONE (?:\d+ runs, )?(\d+ tests?.*) in [\d.]+s$`)},
	{"node", regexp.MustCompile(`^(?:#|ℹ) ((?:pass|fail|skipped|todo) \d+)$`)},
}

var (
	goTest   = regexp.MustCompile(`^\s*--- (PASS|FAIL|SKIP): \S+ \([\d.]+s\)$`)
	goEvent  = regexp.MustCompile(`^\{.*"Action":"(pass|fail|skip)".*"Test":"`)
	unittest = regexp.MustCompile(`^Ran (\d+) tests? in [\d.]+s$`)
	unitEnd  = regexp.MustCompile(`^(OK|FAILED)(?: \((.*)\))?$`)
	unitPart = regexp.MustCompile(`(failures|errors|skipped)=(\d+)`)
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
func TestsIn(said string) (t Tests, known bool) {
	uses := func(tool string) {
		if known = true; !slices.Contains(t.Tools, tool) {
			t.Tools = append(t.Tools, tool)
		}
	}
	linesIn(said, func(line string) {
		if one := goTest.FindStringSubmatch(line); one != nil {
			uses("go")
			t.add(strings.ToLower(one[1]), 1)
			return
		} else if one := goEvent.FindStringSubmatch(line); one != nil {
			uses("go")
			t.add(one[1], 1)
			return
		} else if one := unittest.FindStringSubmatch(line); one != nil {
			uses("unittest")
			n, _ := strconv.Atoi(one[1])
			t.Run += n
			return
		} else if one := unitEnd.FindStringSubmatch(line); one != nil && slices.Contains(t.Tools, "unittest") {
			for _, part := range unitPart.FindAllStringSubmatch(one[2], -1) {
				n, _ := strconv.Atoi(part[2])
				if part[1] == "skipped" {
					t.Skipped, t.Run = t.Skipped+n, max(0, t.Run-n)
				} else {
					t.Red += n
				}
			}
			return
		}
		for _, s := range summaries {
			one := s.line.FindStringSubmatch(line)
			if one == nil {
				continue
			}
			uses(s.tool)
			if s.tool == "node" {
				word, n, _ := strings.Cut(one[1], " ")
				count, _ := strconv.Atoi(n)
				t.add(word, count)
				return
			}
			for _, part := range number.FindAllStringSubmatch(one[1], -1) {
				n, _ := strconv.Atoi(part[1])
				t.add(part[2], n)
				if s.tool == "gotestsum" && part[2] == "skipped" { // they are in its number
					t.Run = max(0, t.Run-n)
				}
			}
			return
		}
	})
	return t, known
}

func (t *Tests) add(word string, n int) {
	switch word {
	case "pass", "passed", "passing", "flaky", "xfailed", "xpassed", "test", "tests":
		t.Run += n
	case "fail", "failed", "failing", "error", "errors":
		t.Run, t.Red = t.Run+n, t.Red+n
	case "failure", "failures": // gotestsum has them in its number of tests
		t.Red += n
	case "skip", "skipped", "pending", "ignored", "todo":
		t.Skipped += n
	}
}

// linters are programs that look at code, by how a command calls them. last is their line with a number, where they write one.
var linters = []struct {
	tool   string
	called *regexp.Regexp
	last   *regexp.Regexp
}{
	{"eslint", regexp.MustCompile(`\beslint\b`), regexp.MustCompile(`^✖ (\d+) problems? \(`)},
	{"oxlint", regexp.MustCompile(`\boxlint\b`), regexp.MustCompile(`^Found (\d+) warnings? and (\d+) errors?\.$`)},
	{"biome", regexp.MustCompile(`\bbiome (?:check|lint|ci)\b`), regexp.MustCompile(`^Found (\d+) (?:errors?|warnings?)\.$`)},
	{"ruff", regexp.MustCompile(`\bruff check\b`), regexp.MustCompile(`^Found (\d+) errors?(?:\.$| \()`)},
	{"flake8", regexp.MustCompile(`\bflake8\b`), regexp.MustCompile(`^\S+\.py:\d+:\d+: ([A-Z]+\d+) `)},
	{"golangci-lint", regexp.MustCompile(`\bgolangci-lint run\b`), regexp.MustCompile(`^(\d+) issues[:.]$`)},
	{"go-vet", regexp.MustCompile(`\bgo vet\b`), regexp.MustCompile(`^(?:vet: )?\S+\.go:\d+:\d+: (\D)`)},
	{"clippy", regexp.MustCompile(`\bcargo clippy\b`), regexp.MustCompile(`generated (\d+) warnings?\b`)},
}

// aCommand is a line in which a runner says what it runs.
var aCommand = regexp.MustCompile(`^(?:\$|>|\+|\[[\w:.-]+\] \$) (.+)$`)

// LintIn reads what the linters have found. false when none of them is seen to have run to its end.
func LintIn(said string, green bool) (l Lint, known bool) {
	ran, found, at := map[string]bool{}, map[string]int{}, ""
	for line := range strings.Lines(colours.ReplaceAllString(said, "")) {
		line = strings.TrimSpace(line)
		command := aCommand.FindStringSubmatch(line)
		if name := ofTask.FindString(line); name != "" {
			line = line[len(name):]
		}
		for _, one := range linters {
			if command != nil && one.called.MatchString(command[1]) {
				ran[one.tool], at = true, one.tool
			}
		}
		if command != nil {
			continue
		}
		for _, one := range linters {
			parts := one.last.FindStringSubmatch(line)
			if parts == nil || !ran[one.tool] || (one.tool == "biome" || one.tool == "ruff" || one.tool == "go-vet") && at != one.tool { // others say it with the same words
				continue
			}
			for _, part := range parts[1:] {
				n, err := strconv.Atoi(part)
				if err != nil { // one line for each finding
					n = 1
				}
				found[one.tool] += n
			}
		}
	}
	for _, one := range linters {
		if _, counted := found[one.tool]; ran[one.tool] && (counted || green) { // one that finds nothing says nothing
			l.Findings, l.Tools = l.Findings+found[one.tool], append(l.Tools, one.tool)
		}
	}
	return l, len(l.Tools) > 0
}

// ─── coverage ────────────────────────────────────────────────────

// Reports are the files in which the usual test programs write which lines they ran, below the folder of a package.
var Reports = []string{"coverage/lcov.info", "lcov.info", "coverage/coverage-final.json", "out/coverage.out", "coverage.out", "cover.out", "coverage.xml", "coverage/cobertura-coverage.xml", "coverage.json"}

// Manifests are the files that a folder with a package has.
var Manifests = []string{"package.json", "go.mod", "pyproject.toml", "setup.py", "requirements.txt", "Cargo.toml"}

// Coverage is which lines a test has run: by the file as git names it, and by the line.
type Coverage struct {
	Lines map[string]map[int]bool
	Tools []string
}

// Add reads one of Reports. dir is the folder that it belongs to, "" for the first one, and ours says which files the commit has.
func (c *Coverage) Add(report, dir string, text []byte, ours func(name string) bool) {
	names := map[string]string{}
	name := func(said string) string { // a computer, a module and a folder can stand before it
		is, there := names[said]
		if !there {
			for rest := strings.ReplaceAll(said, `\`, "/"); rest != ""; {
				if at := path.Join(dir, rest); ours(at) && isCode(at) && !safety.IsTest(at) {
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
	tool := ""
	switch base := path.Base(report); {
	case strings.HasSuffix(base, ".info"):
		tool = "lcov"
		readLcov(text, ran)
	case base == "coverage-final.json":
		tool = "istanbul"
		readIstanbul(text, ran)
	case strings.HasSuffix(base, ".out"):
		tool = "go"
		readGo(text, ran)
	case strings.HasSuffix(base, ".xml"):
		tool = "cobertura"
		readCobertura(text, ran)
	case base == "coverage.json":
		tool = "coverage.py"
		readPython(text, ran)
	}
	if any && !slices.Contains(c.Tools, tool) {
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

type lineRan func(file string, from, to int, did bool)

func readLcov(text []byte, ran lineRan) {
	file := ""
	for l := range bytes.Lines(text) {
		says := string(bytes.TrimSpace(l))
		if name, is := strings.CutPrefix(says, "SF:"); is {
			file = name
		} else if data, is := strings.CutPrefix(says, "DA:"); is {
			line, times, _ := strings.Cut(data, ",")
			times, _, _ = strings.Cut(times, ",")
			n, err := strconv.Atoi(line)
			if err == nil {
				ran(file, n, n, strings.Trim(times, "0-") != "")
			}
		}
	}
}

func readIstanbul(text []byte, ran lineRan) {
	var all map[string]struct {
		Path       string `json:"path"`
		Statements map[string]struct {
			Start struct{ Line int } `json:"start"`
		} `json:"statementMap"`
		Times map[string]float64 `json:"s"`
	}
	if json.Unmarshal(text, &all) != nil {
		return
	}
	for file, one := range all {
		if one.Path != "" {
			file = one.Path
		}
		for id, statement := range one.Statements {
			ran(file, statement.Start.Line, statement.Start.Line, one.Times[id] > 0)
		}
	}
}

var goBlock = regexp.MustCompile(`^(.+):(\d+)\.\d+,(\d+)\.\d+ \d+ (\d+)$`)

func readGo(text []byte, ran lineRan) {
	for lines := bufio.NewScanner(bytes.NewReader(text)); lines.Scan(); {
		if one := goBlock.FindStringSubmatch(lines.Text()); one != nil {
			from, _ := strconv.Atoi(one[2])
			to, _ := strconv.Atoi(one[3])
			ran(one[1], from, to, one[4] != "0")
		}
	}
}

func readCobertura(text []byte, ran lineRan) {
	var all struct {
		Classes []struct {
			File  string `xml:"filename,attr"`
			Lines []struct {
				Number int `xml:"number,attr"`
				Hits   int `xml:"hits,attr"`
			} `xml:"lines>line"`
		} `xml:"packages>package>classes>class"`
	}
	if xml.Unmarshal(text, &all) != nil {
		return
	}
	for _, class := range all.Classes {
		for _, line := range class.Lines {
			ran(class.File, line.Number, line.Number, line.Hits > 0)
		}
	}
}

func readPython(text []byte, ran lineRan) {
	var all struct {
		Files map[string]struct {
			Did    []int `json:"executed_lines"`
			Missed []int `json:"missing_lines"`
		} `json:"files"`
	}
	if json.Unmarshal(text, &all) != nil {
		return
	}
	for file, one := range all.Files {
		for _, line := range one.Did {
			ran(file, line, line, true)
		}
		for _, line := range one.Missed {
			ran(file, line, line, false)
		}
	}
}
