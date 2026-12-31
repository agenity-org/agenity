package delivery

import (
	"regexp"
	"strings"
)

// The log of a check has hundreds of lines, and an agent needs one of them: the first error. Each
// program writes it in its own way. What nobody knows here gets the first line that speaks of an
// error, and else the last one.

var colours = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07]*\x07")

// miseSays is a line of mise itself.
var miseSays = regexp.MustCompile(`^(\[[^\]]+\] (\$ |ERROR task failed|sources up-to-date)|Finished in |mise (WARN|by) )`)

// sign is one way to write an error. With next, the line after it that matches says more.
type sign struct {
	is, next *regexp.Regexp
	within   int                            // so many lines after it
	put      func(is, next []string) string // of what both have in brackets
}

func first1(is, _ []string) string { return is[1] }

var signs = []sign{
	// tsc: src/a.ts(3,5): error TS2322: ...
	{is: regexp.MustCompile(`^(\S.*\(\d+,\d+\): error TS\d+: .+)$`), put: first1},
	// astro check, svelte-check: src/a.astro:3:5 - error ts(2322): ...
	{is: regexp.MustCompile(`^(\S+:\d+:\d+ - [Ee]rror\b.*)$`), put: first1},
	// eslint: the file, and below it 3:5  error  ...
	{is: regexp.MustCompile(`^((?:/|\./|\w)\S*\.\w+)$`), next: regexp.MustCompile(`^\s+(\d+:\d+)\s+error\s+(.+)$`), within: 30,
		put: func(is, next []string) string { return is[1] + ":" + next[1] + ": " + next[2] }},
	// prettier
	{is: regexp.MustCompile(`^\[error\] (\S+: \w*Error: .+)$`), put: first1},
	{is: regexp.MustCompile(`^\[warn\] (\S+\.\w+)$`), put: func(is, _ []string) string { return is[1] + ": not in the form of prettier" }},
	// vitest: FAIL  src/a.test.ts > greets, and below it AssertionError: ...
	{is: regexp.MustCompile(`^\s*FAIL\s+(\S+\.\w+.*)$`), next: regexp.MustCompile(`^(\w*Error: .+)$`), within: 6,
		put: func(is, next []string) string { return strings.TrimSpace(is[1]) + ": " + next[1] }},
	// Playwright: 1) [chromium] › walks/a.spec.ts:3:5 › opens, and below it Error: ...
	{is: regexp.MustCompile(`^\s+\d+\) (.*\.\w+:\d+:\d+ › .*?)[ ─]*$`), next: regexp.MustCompile(`^\s+(\w*Error: .+)$`), within: 8,
		put: func(is, next []string) string { return is[1] + ": " + next[1] }},
	// Playwright without its own tests: browserType.launch: ...
	{is: regexp.MustCompile(`^((?:browserType|browser|browserContext|page|frame|locator|elementHandle|worker)\.\w+: .+)$`), put: first1},
	// node, a program that ends before it has begun: the place, the line of the code, and below it SyntaxError: ...
	{is: regexp.MustCompile(`^(?:file://)?(?:/\S*/at-\w+/tree/)?(\S+\.[cm]?[jt]sx?:\d+)$`), next: regexp.MustCompile(`^(\w*Error\b.*: .+)$`), within: 5,
		put: func(is, next []string) string { return is[1] + ": " + next[1] }},
	// node --test: ✖ greets (1.2ms), and below it AssertionError [ERR_ASSERTION]: ...
	{is: regexp.MustCompile(`^\s*✖ (.+) \(\d[\d.]*ms\)$`), next: regexp.MustCompile(`^\s+(\w*Error\b.*: .+|\w*Error\b.*:)$`), within: 1,
		put: func(is, next []string) string { return is[1] + ": " + next[1] }},
	// TAP: not ok 3 - greets, and below it error: '...'
	{is: regexp.MustCompile(`^\s*not ok \d+ (?:- )?(.+)$`), next: regexp.MustCompile(`^\s+(?:error|message): (?:["']?([^|>"'].*?)["']?|[|>]-?)$`), within: 8,
		put: func(is, next []string) string { return strings.TrimSuffix(is[1]+": "+next[1], ": ") }},
	// gofmt, as the command of Agenity writes it
	{is: regexp.MustCompile(`^(\S+\.go: not in the form of gofmt)$`), put: first1},
	// go test: --- FAIL: TestA (0.00s), and below it a_test.go:3: ...
	{is: regexp.MustCompile(`^\s*--- FAIL: (\S+)`), next: regexp.MustCompile(`^\s+(\w\S*_test\.go:\d+: .+)$`), within: 40,
		put: func(is, next []string) string { return is[1] + ": " + next[1] }},
	{is: regexp.MustCompile(`^(panic: .+)$`), put: first1},
	// go build, go vet: ./a.go:3:5: ...
	{is: regexp.MustCompile(`^(?:vet: )?((?:\./)?\w\S*\.go:\d+(?::\d+)?: .+)$`), put: first1},
	// pytest
	{is: regexp.MustCompile(`^((?:FAILED|ERROR) \S+\.py\S*(?: - .+)?)$`), put: first1},
	// ruff: F401 ..., and below it --> a.py:3:5
	{is: regexp.MustCompile(`^([A-Z]+\d+ .+|invalid-syntax: .+)$`), next: regexp.MustCompile(`^\s*--> (\S+:\d+:\d+)`), within: 2,
		put: func(is, next []string) string { return next[1] + ": " + is[1] }},
	{is: regexp.MustCompile(`^Would reformat: (.+)$`), put: func(is, _ []string) string { return is[1] + ": not in the form of ruff" }},
	// mypy and many others: a.py:3: error: ...
	{is: regexp.MustCompile(`^(\w\S*\.\w+:\d+(?::\d+)?: (?:fatal )?error: .+)$`), put: first1},
	// cargo
	{is: regexp.MustCompile(`^(error\[E\d+\]: .+)$`), next: regexp.MustCompile(`^\s+--> (\S+:\d+:\d+)`), within: 3,
		put: func(is, next []string) string { return next[1] + ": " + is[1] }},
	// npm: the line after the code says more
	{is: regexp.MustCompile(`^npm (?:error|ERR!) code (\S+)$`), next: regexp.MustCompile(`^npm (?:error|ERR!) (\S.*\s.*)$`), within: 3,
		put: func(is, next []string) string { return "npm: " + is[1] + ": " + next[1] }},
}

var speaks = regexp.MustCompile(`(?i)\b(\w*error|fatal|panic|\w*exception|not found|cannot|failed)\b`)

// passes is a line about what went well, whatever the name of the test speaks of, and one that says an error's name once more.
var passes = regexp.MustCompile(`^\s*(✔|✓|√|ok \d+\b|ok\s|PASS\b|--- PASS|\[?name'?: ')`)

const (
	mostOfAnError = 300 // characters
	mostLast      = 10  // lines
)

// firstError finds the first error in what a command has written, and the lines around it.
func firstError(text string) (first string, around []string) {
	var lines []string
	for line := range strings.Lines(colours.ReplaceAllString(text, "")) {
		line = strings.TrimRight(line, " \t\r\n")
		line = line[strings.LastIndex(line, "\r")+1:] // a counter that writes over itself
		if line != "" && !miseSays.MatchString(line) {
			lines = append(lines, seen(line))
		}
	}
	at := -1
	for i := range lines {
		if first = readSigns(lines, i); first != "" {
			at = i
			break
		}
	}
	for i := 0; at < 0 && i < len(lines); i++ {
		if speaks.MatchString(lines[i]) && !passes.MatchString(lines[i]) {
			first, at = strings.TrimSpace(lines[i]), i
		}
	}
	if at < 0 && len(lines) > 0 {
		at = len(lines) - 1
		first = strings.TrimSpace(lines[at])
	}
	if at >= 0 {
		from := max(0, min(at-1, len(lines)-mostLast))
		around = lines[from:min(from+mostLast, len(lines))]
	}
	return cutAt(first, mostOfAnError), around
}

func readSigns(lines []string, i int) string {
	for _, s := range signs {
		is := s.is.FindStringSubmatch(lines[i])
		if is == nil {
			continue
		}
		if s.next == nil {
			return s.put(is, nil)
		}
		for _, line := range lines[i+1 : min(i+1+s.within, len(lines))] {
			if next := s.next.FindStringSubmatch(line); next != nil {
				return s.put(is, next)
			}
		}
	}
	return ""
}

// seen is a line that cannot do anything where it is shown: no sign of it moves the cursor, or
// turns the direction of the text. It is cut when it is very long.
func seen(line string) string { return cutAt(visible(line), mostOfAnError) }

// visible is a line without what nobody sees or what turns its order around.
func visible(line string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c == '\t':
			return ' '
		case c < ' ', c >= 0x7f && c < 0xa0, c >= 0x202a && c <= 0x202e, c >= 0x2066 && c <= 0x2069, c == 0x200e, c == 0x200f, c == 0x61c:
			return -1
		}
		return c
	}, line)
}

func cutAt(s string, most int) string {
	if runes := []rune(s); len(runes) > most {
		return string(runes[:most-1]) + "…"
	}
	return s
}
