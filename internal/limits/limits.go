// Package limits is the register of the numbers that steer the work (docs/adr/0080): what each of them is called on the page, what
// Agenity ships, how far a person can go, and what it means when somebody lets it loose. Nobody else in the program has such a number
// of its own: who needs one asks here, at the moment at which it counts. What is no such number stands in technical.tsv, and a test
// is red for a number with a name that stands nowhere.
//
// It knows nothing of the rest of Agenity, so every package can read it. What a person has set comes over Reads (internal/rules).
package limits

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// ID is how the program, the rules that were set and the files in Git know a limit. It stays as it is.
type ID string

// Area is where it stands on the page.
type Area string

// The areas, in their order.
const (
	Asked   Area = "You are asked" // what waits for a person, and "no" is shipped (docs/adr/0098)
	Quality Area = "Quality"
	Tokens  Area = "Tokens"
	Work    Area = "Work"
	Time    Area = "Time"
)

// Areas are all of them.
var Areas = []Area{Asked, Quality, Tokens, Work, Time}

// Way is in which direction a limit gets loose.
type Way int

// A limit that is loose neither way is only another one.
const (
	Neither Way = 0
	More    Way = 1
	Less    Way = -1
)

// Limit is one of them.
type Limit struct {
	ID      ID
	Area    Area
	Name    string // the sentence before the number
	Unit    string // and after it
	Least   int
	Most    int
	Shipped int
	Looser  Way
	Means   string // what it means for the person when it is let loose, for who does that
	All     bool   // one for all projects: where it counts there is no project, or there are several
	Brought bool   // the installation brings its value, and without one there is no such limit
	Choices []Choice
}

// Choice is one of the few values that a limit can have.
type Choice struct {
	Value int    `json:"value"`
	Name  string `json:"name"`
}

// Loosens says whether a change lets it loose.
func (l Limit) Loosens(from, to int) bool { return (to-from)*int(l.Looser) > 0 }

// Can says whether it can have this value.
func (l Limit) Can(value int) bool {
	if len(l.Choices) > 0 {
		return slices.ContainsFunc(l.Choices, func(c Choice) bool { return c.Value == value })
	}
	return value >= l.Least && value <= l.Most
}

// Says is a value of it in words, with its unit.
func (l Limit) Says(value int) string {
	for _, c := range l.Choices {
		if c.Value == value {
			return c.Name
		}
	}
	unit := l.Unit
	switch {
	case unit == "$":
		return "$" + strconv.Itoa(value)
	case value == 1 && !strings.Contains(unit, " "):
		unit = strings.TrimSuffix(unit, "s")
	}
	return strconv.Itoa(value) + " " + unit
}

// Get is the limit with an ID of this package.
func Get(id ID) Limit {
	l, _ := Of(id)
	return l
}

// Of is the limit with an ID, false when there is none.
func Of(id ID) (Limit, bool) {
	i := slices.IndexFunc(Register, func(l Limit) bool { return l.ID == id })
	if i < 0 {
		return Limit{}, false
	}
	return Register[i], true
}

// Reads is how the program asks for a limit as it holds at this moment: in a project, "" for what belongs to none. What a project is
// called is up to who gives it. A nil one knows only what is shipped.
type Reads func(project string, id ID) int

// Of is the value of a limit now.
func (r Reads) Of(project string, id ID) int {
	if r == nil {
		l, _ := Of(id)
		return l.Shipped
	}
	return r(project, id)
}

// Is says whether a limit that is a yes or a no is a yes.
func (r Reads) Is(project string, id ID) bool { return r.Of(project, id) != 0 }

// Long is the value of a limit that is a time.
func (r Reads) Long(project string, id ID) time.Duration {
	l, _ := Of(id)
	return time.Duration(r.Of(project, id)) * l.each()
}

// Says is the value of a limit in words.
func (r Reads) Says(project string, id ID) string {
	l, _ := Of(id)
	return l.Says(r.Of(project, id))
}

// Short is that value as it stands in a text that says its unit itself: the number, or what was chosen.
func (r Reads) Short(project string, id ID) string {
	l, value := Get(id), r.Of(project, id)
	if len(l.Choices) > 0 {
		return l.Says(value)
	}
	return strconv.Itoa(value)
}

// In is the same for who knows its project already.
func (r Reads) In(project string) func(ID) int {
	return func(id ID) int { return r.Of(project, id) }
}

// each is one of its unit.
func (l Limit) each() time.Duration {
	switch l.Unit {
	case "minutes":
		return time.Minute
	case "hours":
		return time.Hour
	case "days":
		return 24 * time.Hour
	}
	return 0
}
