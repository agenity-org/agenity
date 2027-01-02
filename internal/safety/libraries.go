package safety

import (
	"bytes"
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Libraries in lock files, whoever says what is known of them.

// kinds says for the name of a lock file which kind of library stands in it, as https://ossf.github.io/osv-schema calls them.
var kinds = map[string]string{
	"go.mod":            "Go",
	"package-lock.json": "npm", "npm-shrinkwrap.json": "npm", "pnpm-lock.yaml": "npm", "yarn.lock": "npm", "bun.lock": "npm",
	"uv.lock": "PyPI", "poetry.lock": "PyPI", "Pipfile.lock": "PyPI", "pdm.lock": "PyPI", "requirements.txt": "PyPI",
	"Cargo.lock": "crates.io", "composer.lock": "Packagist", "Gemfile.lock": "RubyGems", "gradle.lockfile": "Maven", "packages.lock.json": "NuGet",
	"mix.lock": "Hex", "pubspec.lock": "Pub",
}

var blanksOfPython = regexp.MustCompile(`[-_.]+`)

// KeyOf is a library as the index has it. Some kinds do not care about large and small letters; for the others one record too many does
// no harm, because whoever reads it compares again.
func KeyOf(kind, name string) string {
	name = strings.ToLower(name)
	if kind == "PyPI" {
		name = blanksOfPython.ReplaceAllString(name, "-")
	}
	return name
}

var numbers = regexp.MustCompile(`\d+|[A-Za-z]+`)

// OlderThan compares two versions number by number. It chooses the one that a person reads; whether a version has a fault the tool says.
func OlderThan(a, b string) bool {
	as, bs := numbers.FindAllString(strings.TrimPrefix(a, "v"), -1), numbers.FindAllString(strings.TrimPrefix(b, "v"), -1)
	for i := range max(len(as), len(bs)) {
		x, y := "0", "0"
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		n, no := strconv.Atoi(x)
		m, nor := strconv.Atoi(y)
		switch {
		case no == nil && nor == nil && n != m:
			return n < m
		case no != nil && nor == nil: // "rc" stands before a number
			return true
		case no == nil && nor != nil:
			return false
		case no != nil && x != y:
			return x < y
		}
	}
	return false
}

// counted says whether a library in a lock file is looked at. The standard library of Go is not one of the file: which one builds the program
// stands in the lock file of the tools. only are those of which the version is pinned, nil for all.
func counted(name, kind string, only map[string]bool) bool {
	return !(kind == "Go" && (name == "stdlib" || name == "toolchain")) && (only == nil || only[KeyOf(kind, name)])
}

var aPin = regexp.MustCompile(`(?m)^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*===?\s*[^\s;#,]+\s*(?:$|[;#\\]|--hash)`)

// pinned are the libraries of a requirements file whose version stands there. "requests>=2.0" says nothing about which one is taken.
func pinned(l *lock) map[string]bool {
	if l.called != "requirements.txt" {
		return nil
	}
	some := map[string]bool{}
	for _, m := range aPin.FindAllSubmatch(l.text, -1) {
		some[KeyOf("PyPI", string(m[1]))] = true
	}
	return some
}

// lineOf is where a library stands in its lock file, 0 when nobody finds it.
func (l *lock) lineOf(f fault) int {
	wants, first := KeyOf(l.kind, f.Name), 0
	n := 0
	for line := range bytes.Lines(l.text) {
		n++
		text := KeyOf(l.kind, string(line))
		at := strings.Index(text, wants)
		if at < 0 || !apart(text, at, len(wants)) {
			continue
		}
		if strings.Contains(text, KeyOf(l.kind, f.Version)) {
			return n
		}
		first = cmp.Or(first, n)
	}
	return first
}

// apart says that a word is a whole one: "react" does not stand in "react-dom".
func apart(text string, at, length int) bool {
	part := func(c byte) bool {
		return c == '-' || c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z'
	}
	return (at == 0 || !part(text[at-1])) && (at+length >= len(text) || !part(text[at+length]))
}

// Kinds are all kinds of libraries that can stand in a lock file.
func Kinds() []string { return slices.Compact(slices.Sorted(maps.Values(kinds))) }
