package kits

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Ran is how many tests a check has run, as its own programs say it.
type Ran struct {
	Run, Red, Skipped int
	Tools             []string
}

// Add counts tests by the word that a program has for how they ended.
func (r *Ran) Add(word string, n int) {
	switch word {
	case "pass", "passed", "passing", "flaky", "xfailed", "xpassed", "test", "tests":
		r.Run += n
	case "fail", "failed", "failing", "error", "errors":
		r.Run, r.Red = r.Run+n, r.Red+n
	case "failure", "failures": // they are in the number of tests already
		r.Red += n
	case "skip", "skipped", "pending", "ignored", "todo":
		r.Skipped += n
	}
}

var number = regexp.MustCompile(`(\d+) ([a-z]+)`)

// Counts adds all that a line says like "3 passed, 1 failed".
func (r *Ran) Counts(says string) {
	for _, part := range number.FindAllStringSubmatch(says, -1) {
		n, _ := strconv.Atoi(part[1])
		r.Add(part[2], n)
	}
}

// Summary is a line with which a program says how many tests it ran.
type Summary struct {
	Tool string
	Line *regexp.Regexp
	// Reads adds what the line says. false: it is not one of its lines after all. nil: numbers and words, as Counts reads them.
	Reads func(found []string, r *Ran) bool
}

// Linter is a program that looks at code.
type Linter struct {
	Tool   string
	Files  *regexp.Regexp // its settings, by which one knows that a project has it
	Called *regexp.Regexp // how a command calls it
	Last   *regexp.Regexp // its line with a number of findings, or one line for each
	Near   bool           // others say it with the same words, so it counts only while this one runs
}

// Report is a file in which a test program writes which lines it ran, below the folder of a package.
type Report struct {
	Name, Tool string
	Read       func(text []byte, ran LineRan)
}

// LineRan takes some lines of a file that a test has run, or has not.
type LineRan func(file string, from, to int, did bool)

// Function is one of a source file, with the ways through it: one, and one more for each if, loop, case, catch, "and" and "or".
type Function struct {
	Name string
	Ways int
}

// These two forms belong to nobody, and programs of many languages write them.
var (
	before = []Report{{"coverage/lcov.info", "lcov", Lcov}, {"lcov.info", "lcov", Lcov}}
	after  = []Report{{"coverage.xml", "cobertura", Cobertura}, {"coverage/cobertura-coverage.xml", "cobertura", Cobertura}}
)

// Reports are the files in which somebody looks for the lines that ran, in this order.
func (s Set) Reports() (all []Report) {
	add := func(some []Report) {
		for _, one := range some {
			if !slices.ContainsFunc(all, func(had Report) bool { return had.Name == one.Name }) {
				all = append(all, one)
			}
		}
	}
	add(before)
	for _, one := range s.Kits {
		add(one.Reports)
	}
	add(after)
	return all
}

// IsPackage says whether the folder with a file of this name has a package.
func (s Set) IsPackage(base string) bool {
	return slices.ContainsFunc(s.Kits, func(one *Kit) bool { return slices.Contains(one.Packages, base) })
}

// IsLinter says whether a file has the settings of a linter.
func (s Set) IsLinter(name string) bool {
	return slices.ContainsFunc(s.Linters(), func(one Linter) bool { return matches(one.Files, name) })
}

func (s Set) Linters() (all []Linter) {
	for _, one := range s.Kits {
		all = append(all, one.Linters...)
	}
	return all
}

func (s Set) Summaries() (all []Summary) {
	for _, one := range s.Kits {
		all = append(all, one.Summaries...)
	}
	return all
}

// Functions are those of a file. known is false for a language that nobody here can read.
func (s Set) Functions(name string, text []byte) (all []Function, known bool) {
	for _, one := range s.Kits {
		if reads := one.Functions[ending(name)]; reads != nil {
			return reads(text), true
		}
	}
	return nil, false
}

func ending(name string) string {
	if at := strings.LastIndexByte(name, '.'); at > strings.LastIndexByte(name, '/') {
		return name[at:]
	}
	return ""
}

// Lcov reads a report of lcov.
func Lcov(text []byte, ran LineRan) {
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

// Cobertura reads a report in the XML of Cobertura.
func Cobertura(text []byte, ran LineRan) {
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
