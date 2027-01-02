// Package kits is the port for how a project is built and tested. What is true for one language alone, or for one program that runs commands,
// stands in a folder in connectors/, whose code registers itself here. Whoever runs the checks of a project or counts something in it asks the
// set of a project, and names none of them. See docs/adr/0103-how-a-project-is-built-and-tested-comes-from-connectors.md.
//
// Each part of a kit is optional. What is not there is not done: no test is found in the files of a language that nobody knows, its programs are
// fetched from nowhere, and the commands of the project run as before.
package kits

import (
	"cmp"
	"io/fs"
	"regexp"
	"slices"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Starts is the part whose kit runs the commands of a project. All other parts are languages, and runners with commands of their own.
const Starts = "commands"

// Built are the kits that are part of the image.
var Built builtin.Tools[*Kit]

// Kit is what a connector knows of one language, of a runner, or of the program that runs the commands.
type Kit struct {
	Part string // what it is for, in one word: go, web. A project is asked for in this word
	Says string // what one builds with it, when the word alone does not say it
	Rank int    // whose turn comes first, where several could be meant

	// Starts is there for the program that runs the commands of a project, and nothing else is then.
	Starts *Launcher

	// Projects are files at the top of a repository. Where one of them is, it is built with this.
	Projects []string
	// Packages are the files that the folder of a package has. What its tests write lies below it.
	Packages []string

	Endings  []string // of its sources, when hardly anybody else counts such a file as a program
	IsSource func(name string) bool
	IsTest   func(name string) bool
	OfTests  *regexp.Regexp // files that only its tests use
	OfTools  *regexp.Regexp // sources that belong to its tools, and not to the program
	More     *regexp.Regexp // files with tests that nobody runs one by one, as IsTest

	// Files has in start/ the smallest beginning of a project, and in locks/ what a launcher writes into its lock file, by the name of that file.
	Files    fs.FS
	Tools    []Tool
	Commands func(p Place) map[string]Command // the usual ones, for what is there. The project can have its own
	Runner   *Runner

	Hosts    []string                     // from which its tools and libraries come
	Keeps    func(folder string) []string // the variables with which its programs keep there what they fetched, and fetch nothing beside
	Locks    []string                     // the files that name its libraries, beside those that end with .lock
	RunsWith *regexp.Regexp               // files without which its tests do not run as they do

	Decides []Decides
	Reaches []Reach

	Tests  func(name, text string) []Test
	Unread func(name, text string) bool // no parser reads it, so its check is red by itself
	Shows  func(test string) bool       // it only shows how something is used, and need not fail

	Breaks func(p Program) []Broken
	Needs  *regexp.Regexp                                            // further files that Breaks and Single look into
	News   func(was, is string) map[string]bool                      // names that a change brings and that Breaks does not break
	Spares func(p Program, news map[string]bool) func(one Test) bool // a test that Breaks does not reach, so green says nothing of it
	Single *Single

	Signs []Sign

	Summaries []Summary
	Linters   []Linter
	Reports   []Report
	Results   []Result
	Functions map[string]func(text []byte) []Function // by the ending of a file

	Own *Own // what it was made of, when no code of the image is for it
}

// Place is a repository in a folder, as a kit sees it.
type Place interface {
	Has(name string) bool
	Read(name string) string // "" for what is not there
}

// Tool is a program that the commands need.
type Tool struct {
	Name, Version string
	Named         []string // files in which a project says its own version of it
}

// Command is one of those of a project. Name, Does and Lacks the project itself says.
type Command struct {
	Name    string
	Does    string
	Needs   string // the command that comes first
	Run     []string
	Sources []string // it is skipped while these are older than Outputs
	Outputs []string
	Lacks   string // what it says in place of its work
}

// Runner is a file with commands that a project can have already.
type Runner struct {
	Word  string                              // with which a command calls it. When the check does, its file decides what is checked
	Call  string                              // what stands before the name of a command
	Files []string                            // the first that is there
	Named func(text string) map[string]string // its commands, each with what it says, "" when nobody read that
	Not   []string                            // commands that it never has, whatever something in it is called
	Tool  *Tool                               // that comes along when the project uses it
}

// Work is what the check of a project does, as far as the files say it.
type Work struct {
	Name   string   // of the file that is looked at
	Begins []string // the commands that the main branch has. What a project does not have yet judges nothing
	// Says is all that these come to, on the main branch and after the change together: who takes a script out of the check has changed the check.
	Says    string
	Folders map[string]bool // that the main branch has
}

// Decides is one kind of file that decides whether the check says yes.
type Decides struct {
	Files *regexp.Regexp
	// Parts are what in it decides, by their names. nil: all of it.
	Parts func(text string, does Work) map[string]string
	Newly Newly
}

// Newly says whether a file counts that was not there before.
type Newly int

const (
	Never   Newly = iota
	InPlace       // it can take the place of another one. In a folder that is new too there was nothing to judge
	Always
)

// Reach is a file out of which the check calls more, by its name without the folder.
type Reach struct {
	Files *regexp.Regexp
	Of    func(text, says string) string // what comes to says. nil: all of it
	Again bool                           // more of it can be called later
}

// Test is one that a file has.
type Test struct {
	File, Name string
	Off        []string // the marks in it, or around it, that switch it off
	Same       string   // the hash of what it does. Its name is not in it
}

// Program is the text of each file that somebody needs to break it or to run a few of its tests.
type Program struct {
	Texts   map[string]string
	Tests   map[string]bool // files with new tests
	Product func(name string) bool
}

// BrokenWords stand in each fault that a kit puts into a program.
const BrokenWords = "broken by Agenity on purpose"

// Broken is one way to break a program: these files are other ones, and the tests get this variable.
type Broken struct {
	Files map[string]string
	Env   string
}

// Single runs some tests by their names.
type Single struct {
	// From says whether its runner is called in this folder.
	From func(p Program, dir string) bool
	// Call is nil where nobody can run them.
	Call func(a Asked) []string
	Read func(a Asked, said string) Heard
	// Why is the first thing that a red one says, "" when it is not there. nil: Signs find it.
	Why func(said string) string
}

// Asked are tests that run from one folder.
type Asked struct {
	Program
	Dir     string
	Ones    []Test
	Seconds int
	Check   func() string // all that the check of the project comes to
	Broken  []string      // the files that Breaks gives
}

// Colour of a test in one run.
type Colour int

const (
	NobodyKnows Colour = iota // it did not run, was skipped, or nobody can read what its runner says
	Green
	Red
)

// Heard is what a runner said, by the place of a test among those that were asked for.
type Heard struct {
	Colours map[int]Colour
	Spared  []int // green, and the program that is broken was not what they looked at
	Ended   bool  // a fault has ended all of it before some had their turn
}

// Tells notes a colour. Of several tests with one name, one that is red says that they notice something.
func (h *Heard) Tells(a Asked, is Colour, whose func(one Test) bool) {
	if h.Colours == nil {
		h.Colours = map[int]Colour{}
	}
	for i, one := range a.Ones {
		if whose(one) {
			h.Colours[i] = max(h.Colours[i], is)
		}
	}
}

// Sign is one way to write an error. With Next, the line after it that matches says more.
type Sign struct {
	Is, Next *regexp.Regexp
	Within   int                            // so many lines after it
	Put      func(is, next []string) string // of what both have in brackets. nil: the first of Is
}

// Set are the kits of one project.
type Set struct {
	Kits   []*Kit // by their rank
	Starts *Launcher

	decides []Decides
	signs   []Sign
}

// All has every kit of the image. It is what a project gets for which nobody has chosen.
func All() Set {
	var all []*Kit
	for _, id := range Built.IDs() {
		one, _ := Built.Of(id)
		all = append(all, one)
	}
	return Of(all...)
}

// Of is the set of these. Of two for one part the first counts.
func Of(all ...*Kit) (s Set) {
	has := map[string]bool{}
	for _, one := range append(slices.Clone(all), system) {
		switch {
		case has[one.Part]:
		case one.Starts != nil:
			s.Starts = one.Starts
		default:
			s.Kits = append(s.Kits, one)
		}
		has[one.Part] = true
	}
	slices.SortStableFunc(s.Kits, func(a, b *Kit) int { return cmp.Or(a.Rank-b.Rank, cmp.Compare(a.Part, b.Part)) })
	s.decides, s.signs = s.allDecides(), s.allSigns()
	return s
}

// For is the kit of a part, nil when there is none.
func (s Set) For(part string) *Kit {
	for _, one := range s.Kits {
		if one.Part == part {
			return one
		}
	}
	return nil
}

// Known are the languages with which a project can begin.
func (s Set) Known() (all []*Kit) {
	for _, one := range s.Kits {
		if len(one.Projects) > 0 {
			all = append(all, one)
		}
	}
	return all
}

// strange are folders whose files somebody else has written, and no runner of the project reads them.
var strange = regexp.MustCompile(`(^|/)(node_modules|vendor|third_party|\.venv|dist)/`)

// Strange says whether a file lies in one of them.
func Strange(name string) bool { return strange.MatchString(name) }

// Source is the kit whose language a source file is written in, nil when nobody knows it.
func (s Set) Source(name string) *Kit {
	if Strange(name) {
		return nil
	}
	for _, one := range s.Kits {
		if one.IsSource != nil && one.IsSource(name) {
			return one
		}
	}
	return nil
}

// Counts says whether the lines of a file with this ending are lines of a program, by what the kits say.
func (s Set) Counts(ending string) bool {
	return slices.ContainsFunc(s.Kits, func(one *Kit) bool { return slices.Contains(one.Endings, ending) })
}

// Why is what a red test that ran alone has said, "" when no kit finds it.
func (s Set) Why(said string) string {
	for _, one := range s.Kits {
		if one.Single != nil && one.Single.Why != nil {
			if why := one.Single.Why(said); why != "" {
				return why
			}
		}
	}
	return ""
}

// Language is the part of Source, "" for none.
func (s Set) Language(name string) string {
	if its := s.Source(name); its != nil {
		return its.Part
	}
	return ""
}

// IsTest says whether a runner looks for tests in a file of this name.
func (s Set) IsTest(name string) bool {
	its := s.Source(name)
	return its != nil && its.IsTest != nil && its.IsTest(name)
}

// Tests are those of a file, none for a file that a runner does not read as one.
func (s Set) Tests(name, text string) []Test {
	if its := s.Source(name); its != nil && its.Tests != nil && s.IsTest(name) {
		return its.Tests(name, text)
	}
	return nil
}

// ofTests are folders whose files only tests use, in any language.
var ofTests = regexp.MustCompile(`(^|/)(testdata|__fixtures__|fixtures|__mocks__|__snapshots__|tests?|testing|testutils?)/`)

// Helps says whether only the tests use a file.
func (s Set) Helps(name string) bool {
	return ofTests.MatchString(name) || slices.ContainsFunc(s.Kits, func(one *Kit) bool { return matches(one.OfTests, name) })
}

// OfTools says whether a source belongs to the tools of a project.
func (s Set) OfTools(name string) bool {
	return slices.ContainsFunc(s.Kits, func(one *Kit) bool { return matches(one.OfTools, name) })
}

// HasTests says whether a file has tests, also those that nobody runs one by one.
func (s Set) HasTests(name string) bool {
	return s.IsTest(name) || slices.ContainsFunc(s.Kits, func(one *Kit) bool { return matches(one.More, name) })
}

// RunsWith says whether tests run with a file, besides those that decide: what is installed goes by it.
func (s Set) RunsWith(name string) bool {
	return s.Starts != nil && name == s.Starts.Lock || slices.ContainsFunc(s.Kits, func(one *Kit) bool { return matches(one.RunsWith, name) })
}

// Needs says whether a kit looks into a file to break a program or to run a few of its tests.
func (s Set) Needs(name string) bool {
	return slices.ContainsFunc(s.Kits, func(one *Kit) bool { return matches(one.Needs, name) })
}

func matches(like *regexp.Regexp, name string) bool { return like != nil && like.MatchString(name) }

// Decides are the files of the kits that decide, in the order in which somebody asks for them.
func (s Set) Decides() []Decides { return s.decides }

func (s Set) allDecides() (all []Decides) {
	if s.Starts != nil {
		all = append(all, s.Starts.Decides...)
	}
	for _, one := range s.Kits {
		all = append(all, one.Decides...)
	}
	for _, one := range s.Kits {
		if one.Runner != nil && one.Runner.Word != "" {
			all = append(all, one.Runner.decides())
		}
	}
	return all
}

// Runners are the files with commands that a project can have already, the one that says most about its work first.
func (s Set) Runners() (all []*Runner) {
	for _, one := range s.Kits {
		if one.Runner != nil {
			all = append(all, one.Runner)
		}
	}
	return all
}

// Hosts are those from which a check fetches.
func (s Set) Hosts() (all []string) {
	if s.Starts != nil {
		all = append(all, s.Starts.Hosts...)
	}
	for _, one := range s.Kits {
		for _, host := range one.Hosts {
			if !slices.Contains(all, host) {
				all = append(all, host)
			}
		}
	}
	return all
}

// Keeps are the variables of a round that the kits bring.
func (s Set) Keeps(folder string) (all []string) {
	for _, one := range s.Kits {
		if one.Keeps != nil {
			all = append(all, one.Keeps(folder)...)
		}
	}
	return all
}

var aLock = regexp.MustCompile(`\.lock$`)

// IsLock says whether a file names what is fetched for a project, by its name without the folder.
func (s Set) IsLock(name string) bool {
	return aLock.MatchString(name) || s.Starts != nil && (name == s.Starts.File || name == s.Starts.Lock) ||
		slices.ContainsFunc(s.Kits, func(one *Kit) bool { return slices.Contains(one.Locks, name) })
}

// Signs are all ways to write an error, those of the kits first.
func (s Set) Signs() []Sign { return s.signs }

func (s Set) allSigns() (all []Sign) {
	for _, one := range s.Kits {
		all = append(all, one.Signs...)
	}
	return append(all, signs...)
}

// signs are forms that belong to nobody.
var signs = []Sign{
	// TAP: not ok 3 - greets, and below it error: '...'
	{Is: regexp.MustCompile(`^\s*not ok \d+ (?:- )?(.+)$`), Next: regexp.MustCompile(`^\s+(?:error|message): (?:["']?([^|>"'].*?)["']?|[|>]-?)$`), Within: 8,
		Put: func(is, next []string) string { return trimmed(is[1]+": "+next[1], ": ") }},
	// Very many programs: src/a.x:3: error: ...
	{Is: regexp.MustCompile(`^(\w\S*\.\w+:\d+(?::\d+)?: (?:fatal )?error: .+)$`)},
}
