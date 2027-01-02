// Package steps are the things that need a key: a release, a version on a server, a look into the log of a live system. An
// agent asks for one by its name and gets what it prints; it never holds the key. docs/adr/0059.
//
// A person has accepted what a step is. Here is who may ask for it, who says yes and for what that counts, that one at a
// time runs at each place, and what is known of a run. Where it runs is behind Boxes (internal/delivery).
package steps

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Step is one of them, of one project.
type Step struct {
	Repo string `json:"repo"` // the project
	Name string `json:"name"`
	Does string `json:"does"` // one sentence

	Program  Program   `json:"program"`
	Values   []Value   `json:"values,omitempty"`   // whoever asks chooses them
	Settings []Setting `json:"settings,omitempty"` // the person has fixed them
	Keys     []Key     `json:"keys,omitempty"`
	Tools    []string  `json:"tools,omitempty"` // programs that connectors bring, see Tool
	// ToolSums are of those among them that did not come with Agenity, as they were when a person accepted the step.
	ToolSums map[string]string `json:"tool_sums,omitempty"`
	Hosts    []string          `json:"hosts,omitempty"` // that the box reaches, with a port when it is not 443
	Work     *Work             `json:"work,omitempty"`
	At       string            `json:"at,omitempty"` // the ID of a cluster that calls home, "" for the place that is Agenity's own
	Place    string            `json:"place"`        // what it changes. One at a time runs there
	Minutes  int               `json:"minutes"`

	Undoes string `json:"undoes,omitempty"` // the name of the step whose work it takes back
	Back   string `json:"back,omitempty"`   // how one gets back, where no step does it

	Never    bool       `json:"never,omitempty"`  // no agent may ask for it
	Starts   string     `json:"starts,omitempty"` // which agents may, see ByRules
	Each     bool       `json:"each,omitempty"`   // whoever has accepted it wants to be asked before each run of this one, see asks
	Standing []Standing `json:"standing,omitempty"`

	Accepted *Accepted `json:"accepted,omitempty"`
	Proposed *Proposed `json:"proposed,omitempty"` // by an agent. Nobody has accepted it, and it runs nothing
}

// Which agents may ask for a step, in Step.Starts. ByPerson is Never, as a person says it on the page.
const (
	ByRules  = ""      // whoever puts things live in the project, see docs/adr/0075
	ByLead   = "lead"  // whoever leads
	ByEvery  = "every" // every agent of the project
	ByPerson = "person"
)

// StartsNow is which of the four it is.
func (s Step) StartsNow() string {
	if s.Never {
		return ByPerson
	}
	return s.Starts
}

// Program is what runs, for bash.
type Program struct {
	Text string `json:"text"`
	// File is where in the repository it stood at Commit, "" for one that is kept here alone.
	File   string `json:"file,omitempty"`
	Commit string `json:"commit,omitempty"`
}

// Value is one that whoever asks chooses.
type Value struct {
	Name  string   `json:"name"`
	About string   `json:"about,omitempty"`
	Kind  string   `json:"kind"`
	Of    []string `json:"of,omitempty"` // of List
	Least int      `json:"least,omitempty"`
	Most  int      `json:"most,omitempty"`
}

// The kinds of Value. There is none for free text.
const (
	List    = "list"
	Version = "version"
	Number  = "number"
	Commit  = "commit" // the newest one of main whose checks are green. Agenity puts it in
)

// Setting is a value that the person has fixed.
type Setting struct {
	Name  string `json:"name"`
	About string `json:"about,omitempty"`
	Text  string `json:"text"`
}

// Key is what the program gets and nobody sees.
type Key struct {
	Name  string `json:"name"`
	About string `json:"about,omitempty"`
	File  bool   `json:"file,omitempty"` // the variable is the name of a file with it
	From  Source `json:"from"`
}

// Source is where a key comes from.
type Source struct {
	Kind string `json:"kind"`
	ID   string `json:"id,omitempty"`
}

// The kinds of Source.
const (
	FromVault   = "vault"
	FromMounted = "mounted" // a file that the installation brings
	FromGit     = "git"     // the login that Agenity has at the Git server of the project
)

// Work is what the step needs of the project, from the newest commit of main, and only when its checks are green.
type Work struct {
	Make  string   `json:"make,omitempty"` // a command of the project that makes the files, in a box without any key
	Files []string `json:"files"`          // files and folders of the project
}

// Standing is a yes from now on, within limits. It counts for the step as it was then.
type Standing struct {
	Sum     string            `json:"sum"`
	Person  string            `json:"person"`
	Since   Moment            `json:"since"`
	Choices map[string]string `json:"choices,omitempty"` // that it is about: "onto test"
	ADay    int               `json:"a_day"`
	From    int               `json:"from"` // hours of the day; the same for all of it
	To      int               `json:"to"`
	Zone    string            `json:"zone,omitempty"`
}

// Accepted is by whom and when.
type Accepted struct {
	Person string `json:"person"`
	At     Moment `json:"at"`
}

// Proposed is the same of an agent.
type Proposed struct {
	Agent string `json:"agent"`
	Why   string `json:"why,omitempty"`
	At    Moment `json:"at"`
}

// Sum is of all that decides what happens. What was allowed for one sum is not for another one.
func (s Step) Sum() string {
	s.Never, s.Starts, s.Each, s.Standing, s.Accepted, s.Proposed = false, "", false, nil, nil, nil
	s.Program.Commit = "" // the same text is the same program
	text, _ := json.Marshal(s)
	sum := sha256.Sum256(text)
	return hex.EncodeToString(sum[:])
}

const (
	mostProgram = 64 << 10
	mostMinutes = 120
	mostOf      = 40 // values, settings, keys, hosts, and what a list has
)

var (
	aStep     = regexp.MustCompile(`^[a-z][a-z0-9-]{1,39}$`)
	aVariable = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,39}$`)
	// aChoice can hold a blank and no sign that a shell on the other side would take for its own. It begins with a letter or
	// a digit, so that no program takes it for an option.
	aChoice  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9 ._/@:+=,-]{0,198}[A-Za-z0-9._/@:+=,-])?$`)
	aVersion = regexp.MustCompile(`^v?[0-9]{1,9}(\.[0-9]{1,9}){1,3}(-[0-9A-Za-z]([0-9A-Za-z.-]{0,40}[0-9A-Za-z])?)?$`)
	aCommit  = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)
	aFile    = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./@+-]{0,199}$`)
	aHost    = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)
	aCommand = regexp.MustCompile(`^[a-z][a-z0-9:_-]{0,60}$`)
)

// ours are variables that decide how a program or bash itself runs, or that Agenity sets.
var ours = regexp.MustCompile(`^(?:PATH|HOME|IFS|ENV|SHELL|SHELLOPTS|BASH.*|LD_.*|TMPDIR|USER|LOGNAME|PS4|PROMPT_COMMAND|CDPATH|GLOBIGNORE|WORK|STEP|RUN|.*_PROXY|LANG|LC_.*|TZ|CI|TERM|GIT_.*|SSL_.*|CURL_.*)$`)

// IsOurs says whether a variable is one of these, so that nobody else sets it for a program.
func IsOurs(variable string) bool { return ours.MatchString(variable) }

// Check says in a sentence why a step cannot be one, nil when it can. A proposal may still lack where its keys come from.
func (s Step) Check() error {
	switch {
	case s.Repo == "":
		return errors.New("a step belongs to a project with a repository")
	case !aStep.MatchString(s.Name):
		return fmt.Errorf("a step has a short name of small letters, digits and dashes, such as publish-release, and not %.60q", s.Name)
	case strings.TrimSpace(s.Does) == "" || len(s.Does) > 300 || !isLine(s.Does):
		return errors.New("say in one sentence what the step does, in at most 300 signs that everybody can see")
	case strings.TrimSpace(s.Program.Text) == "":
		return errors.New("the step has no program")
	case len(s.Program.Text) > mostProgram || strings.ContainsRune(s.Program.Text, 0):
		return fmt.Errorf("a program has at most %d KB of text. A person has to read all of it", mostProgram>>10)
	case s.Program.File != "" && !isFile(s.Program.File):
		return fmt.Errorf("%.80q is no file of the repository", s.Program.File)
	case s.Place == "" || len(s.Place) > 200 || !isLine(s.Place):
		return errors.New("say what the step changes, such as the name of a server, in one line of signs that everybody can see: one at a time runs there")
	case s.Minutes < 1 || s.Minutes > mostMinutes:
		return fmt.Errorf("a step takes from 1 to %d minutes at most", mostMinutes)
	case s.Undoes == s.Name:
		return errors.New("a step cannot undo itself")
	case s.Undoes != "" && !aStep.MatchString(s.Undoes):
		return fmt.Errorf("%.60q is no name of a step", s.Undoes)
	case len(s.Back) > 300 || !isLine(s.Back):
		return errors.New("say in one sentence how one gets back, in signs that everybody can see")
	case max(len(s.Values), len(s.Settings), len(s.Keys), len(s.Hosts)) > mostOf:
		return fmt.Errorf("a step has at most %d values, settings, keys and hosts each", mostOf)
	}
	if err := isSeen(s.Program.Text); err != nil {
		return err
	}
	names := map[string]bool{}
	name := func(what, name, about string) error {
		switch {
		case !aVariable.MatchString(name) || ours.MatchString(name):
			return fmt.Errorf("%s of a step reaches the program as a variable with a name such as APP_VERSION, and %.60q cannot be one", what, name)
		case names[name]:
			return fmt.Errorf("%s is there twice", name)
		case len(about) > 300 || !isLine(about):
			return fmt.Errorf("say in one line what %s is, in signs that everybody can see", name)
		}
		names[name] = true
		return nil
	}
	for _, v := range s.Values {
		if err := cmp.Or(name("a value", v.Name, v.About), v.check()); err != nil {
			return err
		}
	}
	for _, t := range s.Settings {
		if err := name("a setting", t.Name, t.About); err != nil {
			return err
		}
		if len(t.Text) > 2000 || !isLine(t.Text) {
			return fmt.Errorf("the setting %s is one line of at most 2000 signs that everybody can see", t.Name)
		}
	}
	for _, k := range s.Keys {
		if err := name("a key", k.Name, k.About); err != nil {
			return err
		}
		if !slices.Contains([]string{FromVault, FromMounted, FromGit}, k.From.Kind) || k.From.Kind != FromGit && k.From.ID == "" {
			return fmt.Errorf("say where the key %s comes from", k.Name)
		}
	}
	for _, tool := range s.Tools {
		if !aStep.MatchString(tool) {
			return fmt.Errorf("%.60q is no name of a program that a connector brings", tool)
		}
	}
	for _, host := range s.Hosts {
		if err := isHost(host); err != nil {
			return err
		}
	}
	return s.Work.check()
}

func (v Value) check() error {
	switch v.Kind {
	case Version, Commit:
	case Number:
		if v.Least > v.Most || v.Least < 0 {
			return fmt.Errorf("%s goes from a number to a bigger one", v.Name)
		}
	case List:
		if len(v.Of) == 0 || len(v.Of) > mostOf {
			return fmt.Errorf("%s has from 1 to %d values to choose from", v.Name, mostOf)
		}
		for _, one := range v.Of {
			if !aChoice.MatchString(one) {
				return fmt.Errorf("%.60q cannot be a value of %s: it begins with a letter or a digit, and has only letters, digits, blanks and . _ / @ : + = , -", one, v.Name)
			}
		}
	default:
		return fmt.Errorf("%s is a list, a version, a number or the commit, and not %.40q: a step takes no free text", v.Name, v.Kind)
	}
	return nil
}

func (w *Work) check() error {
	switch {
	case w == nil:
		return nil
	case len(w.Files) == 0 || len(w.Files) > mostOf:
		return errors.New("say which files of the project the step needs")
	case w.Make != "" && !aCommand.MatchString(w.Make):
		return fmt.Errorf("%.60q is no command of the project, such as build", w.Make)
	}
	for _, file := range w.Files {
		if !isFile(file) {
			return fmt.Errorf("%.80q is no file or folder of the project", file)
		}
	}
	return nil
}

// isFile is a name below the folder of the project, and nothing in .git.
func isFile(name string) bool {
	parts := strings.Split(name, "/")
	return aFile.MatchString(name) && !slices.ContainsFunc(parts, func(p string) bool { return p == ".." || p == "." || p == "" || strings.EqualFold(p, ".git") })
}

// isSeen: that a person has read the program is what protects the key. So nothing is in it that a page does not show, or
// shows somewhere else than it is.
func isSeen(program string) error {
	if !utf8.ValidString(program) {
		return errors.New("the program is no text in UTF-8, and a person has to read all of it")
	}
	line := 1
	for _, c := range program {
		if c == '\n' {
			line++
		} else if c != '\t' && unseen(c) {
			return fmt.Errorf("line %d of the program has a sign that nobody sees (%U), and a person has to read all of it. Take it out", line, c)
		}
	}
	return nil
}

// unseen is a sign that a page does not show, or that puts others somewhere else than they are.
func unseen(c rune) bool {
	return unicode.IsControl(c) || unicode.In(c, unicode.Cf, unicode.Zl, unicode.Zp, unicode.Other_Default_Ignorable_Code_Point)
}

// isLine says the same of one line beside the program: a person says yes to what they have read there.
func isLine(text string) bool { return utf8.ValidString(text) && !strings.ContainsFunc(text, unseen) }

func isHost(name string) error {
	host, port, err := net.SplitHostPort(name)
	if err != nil {
		host, port = name, "443"
	}
	n, err := strconv.Atoi(port)
	if err != nil || n < 1 || n > 65535 || port[0] == '+' || len(host) > 253 || !aHost.MatchString(host) {
		return fmt.Errorf("%.80q is no name of a host. Write it like api.example.org, or server.example.org:22", name)
	}
	return nil
}

// takes is what of these values reaches the program, with those that need no choice. An error says in a sentence what
// can be chosen: an agent reads it and asks again.
func (s Step) takes(asked map[string]string) (map[string]string, error) {
	all := map[string]string{}
	for _, v := range s.Values {
		is, given := asked[v.Name]
		if !given { // models forget how a name is written
			for name, value := range asked {
				if strings.EqualFold(name, v.Name) {
					is, given = value, true
				}
			}
		}
		switch {
		case v.Kind == Commit:
			if given && !aCommit.MatchString(is) {
				return nil, fmt.Errorf("leave %s out: Agenity takes the newest commit of the main branch whose checks are green", v.Name)
			}
			continue
		case !given && v.Kind == List && len(v.Of) == 1:
			is = v.Of[0]
		case !given:
			return nil, fmt.Errorf("the step %s needs %s: %s", s.Name, v.Name, v.Offers())
		case !v.has(is):
			return nil, fmt.Errorf("%.60q cannot be %s: %s", is, v.Name, v.Offers())
		}
		all[v.Name] = is
	}
	for name := range asked {
		if !slices.ContainsFunc(s.Values, func(v Value) bool { return strings.EqualFold(v.Name, name) }) {
			return nil, fmt.Errorf("the step %s has no value %.60q. It has: %s", s.Name, name, s.chooses())
		}
	}
	return all, nil
}

func (v Value) has(is string) bool {
	switch v.Kind {
	case List:
		return slices.Contains(v.Of, is)
	case Version:
		return aVersion.MatchString(is)
	case Number:
		n, err := strconv.Atoi(is)
		return err == nil && strconv.Itoa(n) == is && n >= v.Least && n <= v.Most
	}
	return false
}

func (v Value) Offers() string {
	switch v.Kind {
	case List:
		return "one of " + strings.Join(v.Of, " | ")
	case Version:
		return "a version such as 1.4.2"
	case Number:
		return fmt.Sprintf("a number from %d to %d", v.Least, v.Most)
	}
	return "Agenity puts it in"
}

// chooses are the values in one line, for an agent.
func (s Step) chooses() string {
	var all []string
	for _, v := range s.Values {
		if v.Kind != Commit {
			all = append(all, v.Name+" ("+v.Offers()+")")
		}
	}
	if len(all) == 0 {
		return "none"
	}
	return strings.Join(all, ", ")
}

// chosen are the values of a run that were chosen from a list, and with numbers those too. Between two runs of a step a
// version and the commit are others each time.
func (s Step) chosen(r Run, numbers bool) map[string]string {
	all := map[string]string{}
	for _, v := range s.Values {
		if v.Kind == List && len(v.Of) > 1 || v.Kind == Number && numbers {
			all[v.Name] = r.Values[v.Name]
		}
	}
	return all
}

// needsMain says whether it is about a commit of the main branch.
func (s Step) needsMain() bool {
	return s.Work != nil || slices.ContainsFunc(s.Values, func(v Value) bool { return v.Kind == Commit })
}
