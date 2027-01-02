package languagepython

import (
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/kits"
)

// What the programs of Python write: errors, numbers, findings and the lines that ran.

var signs = []kits.Sign{
	// pytest
	{Is: regexp.MustCompile(`^((?:FAILED|ERROR) \S+\.py\S*(?: - .+)?)$`)},
	// ruff: F401 ..., and below it --> a.py:3:5
	{Is: regexp.MustCompile(`^([A-Z]+\d+ .+|invalid-syntax: .+)$`), Next: regexp.MustCompile(`^\s*--> (\S+:\d+:\d+)`), Within: 2,
		Put: func(is, next []string) string { return next[1] + ": " + is[1] }},
	{Is: regexp.MustCompile(`^Would reformat: (.+)$`), Put: func(is, _ []string) string { return is[1] + ": not in the form of ruff" }},
}

var unitPart = regexp.MustCompile(`(failures|errors|skipped)=(\d+)`)

const unittest = "unittest"

var summaries = []kits.Summary{
	{Tool: "pytest", Line: regexp.MustCompile(`^(?:=+ )?(\d+ (?:passed|failed|skipped|errors?|xfailed|xpassed|deselected|warnings?)\b.*) in [\d.]+s\b.*$`)},
	{Tool: unittest, Line: regexp.MustCompile(`^Ran (\d+) tests? in [\d.]+s$`), Reads: func(found []string, r *kits.Ran) bool {
		n, _ := strconv.Atoi(found[1])
		r.Run += n
		return true
	}},
	{Tool: unittest, Line: regexp.MustCompile(`^(OK|FAILED)(?: \((.*)\))?$`), Reads: func(found []string, r *kits.Ran) bool {
		if !slices.Contains(r.Tools, unittest) { // another program says it too
			return false
		}
		for _, part := range unitPart.FindAllStringSubmatch(found[2], -1) {
			n, _ := strconv.Atoi(part[2])
			if part[1] == "skipped" {
				r.Skipped, r.Run = r.Skipped+n, max(0, r.Run-n)
			} else {
				r.Red += n
			}
		}
		return true
	}},
}

var linters = []kits.Linter{
	{Tool: "ruff", Files: regexp.MustCompile(`(^|/)\.?ruff\.toml$`), Called: regexp.MustCompile(`\bruff check\b`), Last: regexp.MustCompile(`^Found (\d+) errors?(?:\.$| \()`), Near: true},
	{Tool: "flake8", Files: regexp.MustCompile(`(^|/)\.flake8$`), Called: regexp.MustCompile(`\bflake8\b`), Last: regexp.MustCompile(`^\S+\.py:\d+:\d+: ([A-Z]+\d+) `)},
}

func covered(text []byte, ran kits.LineRan) {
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

var pythonDef = regexp.MustCompile(`^(?:async\s+)?def\s+(\w+)`)

var pythonWays = regexp.MustCompile(`\b(if|elif|for|while|except|and|or)\b`)

var pythonCase = regexp.MustCompile(`^case\s+[^_=\s].*:`)

// ofPython has the functions of a Python file. A def in another one counts by itself.
func ofPython(text string) (all []kits.Function) {
	type open struct{ deep, at int }
	var in []open
	depth := 0 // of brackets: a line in them begins no statement
	for l := range strings.Lines(withoutText(text)) {
		says := strings.TrimSpace(l)
		if says == "" {
			continue
		}
		if depth == 0 {
			deep := len(l) - len(strings.TrimLeft(l, " \t"))
			for len(in) > 0 && in[len(in)-1].deep >= deep {
				in = in[:len(in)-1]
			}
			if def := pythonDef.FindStringSubmatch(says); def != nil {
				all = append(all, kits.Function{Name: def[1], Ways: 1})
				in = append(in, open{deep, len(all) - 1})
			}
		}
		if len(in) > 0 {
			one := &all[in[len(in)-1].at]
			one.Ways += len(pythonWays.FindAllString(says, -1))
			if depth == 0 && pythonCase.MatchString(says) {
				one.Ways++
			}
		}
		depth = max(0, depth+strings.Count(says, "(")+strings.Count(says, "[")+strings.Count(says, "{")-strings.Count(says, ")")-strings.Count(says, "]")-strings.Count(says, "}"))
	}
	return all
}

// withoutText takes the comments and strings out of a Python file, and joins the lines that a string or a slash holds together.
func withoutText(text string) string {
	var out strings.Builder
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == '#':
			for i < len(text) && text[i] != '\n' {
				i++
			}
		case c == '"' || c == '\'':
			end := text[i : i+1]
			if long := strings.Repeat(end, 3); strings.HasPrefix(text[i:], long) {
				end = long
			}
			for i += len(end); i < len(text); i++ {
				if strings.HasPrefix(text[i:], end) {
					i += len(end)
					break
				}
				slash := text[i] == '\\' && i+1 < len(text)
				if slash {
					i++
				}
				if text[i] == '\n' && len(end) == 1 && !slash { // it has no end
					break
				}
			}
			out.WriteByte('.')
		case strings.HasPrefix(text[i:], "\\\n"):
			i += 2
		default:
			out.WriteByte(c)
			i++
		}
	}
	return out.String()
}
