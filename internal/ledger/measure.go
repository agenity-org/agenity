package ledger

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
)

// Measure is one number about the quality or the security of one commit, counted by a program after a
// round of checks and never told by an agent (docs/adr/0046). It is the Data of an event of the kind Measured.
//
// All numbers are counts, so nothing is rounded here: a share is Value/Of, and findings for each 1,000 lines are
// Value*1000/Of. What was not measured has no Value; it is a gap and not a zero.
type Measure struct {
	Commit string `json:"commit"`
	// Onto is the commit of the main branch with which Commit was joined when it was measured.
	Onto string `json:"onto,omitempty"`
	// Main says that Commit is one of the main branch. The course of a project is made of these alone; the others say what a
	// change would bring.
	Main bool   `json:"main,omitempty"`
	Name string `json:"name"` // one of Measures

	State string  `json:"state"`         // Got, NotGot or NotRead
	Why   string  `json:"why,omitempty"` // one of Whys, unless State is Got
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"` // of Value and Of, see Measures
	Of    float64 `json:"of,omitempty"`   // of so many, 0 where there is no such number
	// Parts are what Value is made of, and what else belongs to it, see Measures. One that is not there is not known.
	Parts map[string]float64 `json:"parts,omitempty"`

	Tool        string `json:"tool,omitempty"` // the program that counted
	ToolVersion string `json:"tool_version,omitempty"`
	// Rules are those by which it counted: a version, or the day of the data for what is known of libraries ("2026-12-31").
	// Values of two Rules are not the same measure: the course marks the day on which they changed.
	Rules string `json:"rules,omitempty"`
}

// The states of a Measure.
const (
	Got     = "measured"
	NotGot  = "not_measured" // there is nothing here to measure, or nobody can
	NotRead = "failed"       // it was tried, and did not come to its end
)

// The names of the measures.
const (
	KnownFaults  = "security.known"
	Secrets      = "security.secrets"
	InsecureCode = "security.code"
	Tests        = "quality.tests"
	Coverage     = "quality.coverage"
	Complex      = "quality.complex"
	Doubled      = "quality.doubled"
	Lint         = "quality.lint"
)

// The parts of the measures. The severities add up to Value.
const (
	Critical = "critical"
	High     = "high"
	Medium   = "medium"
	Low      = "low"
	Unrated  = "unrated" // whoever found it does not say how bad it is

	Repairable = "repairable" // so many of them have a repair
	SetAside   = "set_aside"  // so many more are set aside by a line in the repository. They are not in Value
	News       = "new"        // so many of them came with this change
	InHistory  = "history"    // so many of them stand only in older commits
	RedTests   = "red"
	Skipped    = "skipped"
	NewCovered = "new_covered" // of the lines of this change,
	NewLines   = "new_lines"   // which are so many
	LimitWas   = "limit"       // from how much on a function counts as complex
	Most       = "most"        // the most complex one has so much
)

// Meaning is what a measure counts.
type Meaning struct {
	Unit  string   // of Value
	Of    string   // of Of, "" for none
	Parts []string // that it can have
}

// Measures are all of them.
var Measures = map[string]Meaning{
	// Pairs of a library in one version and a vulnerability that is known of it.
	KnownFaults: {"vulnerabilities", "libraries", []string{Critical, High, Medium, Low, Unrated, Repairable, SetAside, News}},
	// In the files, and with InHistory in the commits before them.
	Secrets: {"secrets", "", []string{SetAside, News, InHistory}},
	// Findings of the rules for insecure code.
	InsecureCode: {"findings", "files", []string{Critical, High, Medium, Low, Unrated, SetAside, News}},
	// Tests that ran, the red ones among them. Skipped ones did not run and are not in Value.
	Tests: {"tests", "", []string{RedTests, Skipped}},
	// Lines that a test has run, of all that can run.
	Coverage: {"lines", "lines", []string{NewCovered, NewLines}},
	// Functions that are more complex than the limit, of all.
	Complex: {"functions", "functions", []string{LimitWas, Most, News}},
	// Lines that stand somewhere else too, of all.
	Doubled: {"lines", "lines", []string{News}},
	// Findings of the linter of the project, of so many lines of code.
	Lint: {"findings", "lines", []string{News}},
}

// Whys are the reasons why there is no value, one word each: the page has the sentences (web/src/words).
const (
	WhyNothing    = "nothing_here"     // the project has nothing of the kind: no library, no code in a language that is known
	WhyNoTests    = "no_tests"         // it has no program that runs tests
	WhyNoLinter   = "no_linter"        // the project has none
	WhyNoCoverage = "no_coverage"      // its test program does not say which lines it ran, or was not asked in a way that Agenity knows
	WhyNoReport   = "no_report"        // the check ran the tests in its own way, so nobody could count
	WhyNotRun     = "not_run"          // the round ended before
	WhyNoProgram  = "no_program"       // the program could not be fetched, or there is none for this computer
	WhyNoTool     = "no_tool"          // nobody is chosen to look for it
	WhyNoData     = "no_data"          // nobody has ever got the data on vulnerabilities
	WhyOldData    = "old_data"         // they are too old to say that all is well
	WhyTime       = "took_too_long"    // and was ended
	WhyMemory     = "too_little_space" // memory or disk
	WhyBroke      = "broke"            // the program ended with a fault, or nobody can read what it wrote
)

// Whys are all of them, with the state to which each belongs.
var Whys = map[string]string{
	WhyNothing: NotGot, WhyNoTests: NotGot, WhyNoLinter: NotGot, WhyNoCoverage: NotGot, WhyNoReport: NotGot, WhyNotRun: NotGot, WhyNoTool: NotGot, WhyNoData: NotGot, WhyOldData: NotGot,
	WhyNoProgram: NotRead, WhyTime: NotRead, WhyMemory: NotRead, WhyBroke: NotRead,
}

var (
	aCommit = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	aName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+_-]{0,59}$`) // of a program, a version or a set of rules
)

// Share is Value of Of, false where nobody knows it.
func (m Measure) Share() (float64, bool) {
	if m.State != Got || m.Of <= 0 {
		return 0, false
	}
	return m.Value / m.Of, true
}

// Event is what the log gets of it. The same measurement has the same ID, so it stands there once, however
// often somebody tells it.
func (m Measure) Event(project string) Event {
	text, _ := json.Marshal(m) // the keys of a map stand in order
	return Event{ID: fmt.Sprintf("m-%x", sha256.Sum256(append([]byte(project+"\x00"), text...)))[:34], Project: project, Kind: Measured, Data: Data{Measure: &m}}
}

// checkMeasure says why the log does not take it.
func checkMeasure(e Event) error {
	m := e.Data.Measure
	if m == nil {
		return errors.New("an event of the kind \"measured\" says what was measured")
	}
	means, known := Measures[m.Name]
	switch {
	case e.Ticket != 0:
		return errors.New("a measurement is one of a commit, and of no ticket")
	case !known:
		return fmt.Errorf("nobody measures %q. There are %s", m.Name, strings.Join(slices.Sorted(maps.Keys(Measures)), ", "))
	case !aCommit.MatchString(m.Commit), m.Onto != "" && !aCommit.MatchString(m.Onto):
		return errors.New("a measurement names its commit in full")
	case m.State == Got && m.Why != "", m.State != Got && (m.State == "" || Whys[m.Why] != m.State):
		return fmt.Errorf("a measurement is %s, or says why it is %s or %s, and not %q with the reason %q", Got, NotGot, NotRead, m.State, m.Why)
	case m.State != Got && (m.Value != 0 || m.Of != 0 || len(m.Parts) > 0):
		return errors.New("what was not measured has no value")
	case m.State == Got && (!aName.MatchString(m.Tool) || m.Unit != means.Unit):
		return fmt.Errorf("%s is counted in %s, and says which program did it", m.Name, means.Unit)
	case m.Tool != "" && !aName.MatchString(m.Tool), m.ToolVersion != "" && !aName.MatchString(m.ToolVersion), m.Rules != "" && !aName.MatchString(m.Rules):
		return errors.New("a program, its version and its rules are one word each")
	case !isCount(m.Value), !isCount(m.Of), means.Of == "" && m.Of != 0, means.Of == means.Unit && m.Value > m.Of:
		return fmt.Errorf("%v of %v is no count", m.Value, m.Of)
	}
	for part, n := range m.Parts {
		if !slices.Contains(means.Parts, part) || !isCount(n) {
			return fmt.Errorf("%s has no part %q of %v", m.Name, part, n)
		}
	}
	return nil
}

func isCount(n float64) bool { return n >= 0 && n == math.Trunc(n) && n < 1<<53 }
