package languageweb

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// What the programs of a page write: errors, numbers, findings and the lines that ran.

var signs = []kits.Sign{
	// tsc: src/a.ts(3,5): error TS2322: ...
	{Is: regexp.MustCompile(`^(\S.*\(\d+,\d+\): error TS\d+: .+)$`)},
	// astro check, svelte-check: src/a.astro:3:5 - error ts(2322): ...
	{Is: regexp.MustCompile(`^(\S+:\d+:\d+ - [Ee]rror\b.*)$`)},
	// eslint: the file, and below it 3:5  error  ...
	{Is: regexp.MustCompile(`^((?:/|\./|\w)\S*\.\w+)$`), Next: regexp.MustCompile(`^\s+(\d+:\d+)\s+error\s+(.+)$`), Within: 30,
		Put: func(is, next []string) string { return is[1] + ":" + next[1] + ": " + next[2] }},
	// prettier
	{Is: regexp.MustCompile(`^\[error\] (\S+: \w*Error: .+)$`)},
	{Is: regexp.MustCompile(`^\[warn\] (\S+\.\w+)$`), Put: func(is, _ []string) string { return is[1] + ": not in the form of prettier" }},
	// vitest: FAIL  src/a.test.ts > greets, and below it AssertionError: ...
	{Is: regexp.MustCompile(`^\s*FAIL\s+(\S+\.\w+.*)$`), Next: regexp.MustCompile(`^(\w*Error: .+)$`), Within: 6,
		Put: func(is, next []string) string { return strings.TrimSpace(is[1]) + ": " + next[1] }},
	// Playwright: 1) [chromium] › walks/a.spec.ts:3:5 › opens, and below it Error: ...
	{Is: regexp.MustCompile(`^\s+\d+\) (.*\.\w+:\d+:\d+ › .*?)[ ─]*$`), Next: regexp.MustCompile(`^\s+(\w*Error: .+)$`), Within: 8, Put: both},
	// Playwright without its own tests: browserType.launch: ...
	{Is: regexp.MustCompile(`^((?:browserType|browser|browserContext|page|frame|locator|elementHandle|worker)\.\w+: .+)$`)},
	// node, a program that ends before it has begun: the place, the line of the code, and below it SyntaxError: ...
	{Is: regexp.MustCompile(`^(?:file://)?(?:/\S*/at-\w+/tree/)?(\S+\.[cm]?[jt]sx?:\d+)$`), Next: regexp.MustCompile(`^(\w*Error\b.*: .+)$`), Within: 5, Put: both},
	// node --test: ✖ greets (1.2ms), and below it AssertionError [ERR_ASSERTION]: ...
	{Is: regexp.MustCompile(`^\s*✖ (.+) \(\d[\d.]*ms\)$`), Next: regexp.MustCompile(`^\s+(\w*Error\b.*: .+|\w*Error\b.*:)$`), Within: 1, Put: both},
	// npm: the line after the code says more
	{Is: regexp.MustCompile(`^npm (?:error|ERR!) code (\S+)$`), Next: regexp.MustCompile(`^npm (?:error|ERR!) (\S.*\s.*)$`), Within: 3,
		Put: func(is, next []string) string { return "npm: " + is[1] + ": " + next[1] }},
}

func both(is, next []string) string { return is[1] + ": " + next[1] }

var summaries = []kits.Summary{
	{Tool: "vitest", Line: regexp.MustCompile(`^\s*Tests  (\d+ .*)\(\d+\)$`)},
	{Tool: "jest", Line: regexp.MustCompile(`^Tests: +(\d+ .*, )?\d+ total$`)},
	{Tool: "playwright", Line: regexp.MustCompile(`^  (\d+ (?:passed|failed|flaky|skipped|did not run|interrupted))(?: \([\d.]+m?s\))?$`)},
	{Tool: "mocha", Line: regexp.MustCompile(`^  (\d+ (?:passing|failing|pending))(?: \(\d+m?s\))?$`)},
	{Tool: "node", Line: regexp.MustCompile(`^(?:#|ℹ) ((?:pass|fail|skipped|todo) \d+)$`), Reads: func(found []string, r *kits.Ran) bool {
		word, n, _ := strings.Cut(found[1], " ")
		count, _ := strconv.Atoi(n)
		r.Add(word, count)
		return true
	}},
}

var linters = []kits.Linter{
	{Tool: "eslint", Files: regexp.MustCompile(`(^|/)(\.eslintrc(\.\w+)?|eslint\.config\.\w+)$`), Called: regexp.MustCompile(`\beslint\b`), Last: regexp.MustCompile(`^✖ (\d+) problems? \(`)},
	{Tool: "oxlint", Files: regexp.MustCompile(`(^|/)\.oxlintrc\.json$`), Called: regexp.MustCompile(`\boxlint\b`), Last: regexp.MustCompile(`^Found (\d+) warnings? and (\d+) errors?\.$`)},
	{Tool: "biome", Files: regexp.MustCompile(`(^|/)biome\.jsonc?$`), Called: regexp.MustCompile(`\bbiome (?:check|lint|ci)\b`), Last: regexp.MustCompile(`^Found (\d+) (?:errors?|warnings?)\.$`), Near: true},
}

func istanbul(text []byte, ran kits.LineRan) {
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
