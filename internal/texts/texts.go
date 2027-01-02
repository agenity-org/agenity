// Package texts are the texts that steer the work: what every agent reads, a lead, whoever builds a ticket, and Agenity itself
// (docs/adr/0080). The shipped ones stand in the folder shipped, whole, as a person sees them under Rules. What persons have changed
// keeps internal/rules. The texts of the roles are not here, they belong to the roles.
//
// A text has marks such as {number} in it. What stands there is only known when somebody reads it, or it is a limit: {red-checks}.
package texts

import (
	"embed"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/limits"
)

// ID names a text.
type ID string

// All of them.
const (
	Everybody ID = "everybody"
	Lead      ID = "lead"
	LeadAsks  ID = "lead-asks"
	Builder   ID = "builder"
	Tester    ID = "tester"
	Prover    ID = "prover"
	Reader    ID = "reader"
	Judge     ID = "judge"
	Again     ID = "again"
	Shut      ID = "shut"
	Connector ID = "connector"
	Place     ID = "place"
	Itself    ID = "itself"
	Project   ID = "project"
)

// Mark is a place in a text that is filled in when somebody reads it.
type Mark struct {
	Name string `json:"name"`
	Is   string `json:"is"`             // what stands there then
	Must bool   `json:"must,omitempty"` // without it the text is of no use
}

// Text is one of them.
type Text struct {
	ID    ID
	Name  string
	Who   string // who reads it, and when
	Most  int    // how many letters there is room for
	Marks []Mark
	Adds  string // what Agenity itself puts beside it, "" for nothing
	All   bool   // one for all projects
	Only  bool   // a project has one, and there is none for all
}

//go:embed shipped
var shipped embed.FS

// Shipped is the text as Agenity brings it, "" for one that only a person writes.
func (id ID) Shipped() string {
	text, err := shipped.ReadFile("shipped/" + string(id) + ".md")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(text))
}

const (
	usually   = 8000
	ofATicket = 3000 // what somebody reads on top of a ticket
)

var number = Mark{Name: "number", Is: "the number of the ticket", Must: true}

// Register are all of them, in the order of the page.
var Register = []Text{
	{ID: Everybody, Name: "For everybody", Who: "Every agent, first of all", Most: usually, Marks: []Mark{
		{Name: "merging", Is: "who brings work into the main branch, as “Who does what” says"},
		{Name: "releasing", Is: "who does what needs a key, as “Who does what” says"},
		{Name: "asking", Is: "how a lead asks another project, and nothing for all others"},
		{Name: "deciding", Is: "what an agent asks the person and what it decides, as “You are asked” under Limits says"},
	}, Adds: "Above it each one reads its name, its roles with their texts and who else is there, below it how a message reaches it. An agent on a small free model reads this text only when it is changed here."},
	{ID: Project, Name: "For one project", Who: "Every agent of this project, after the text for everybody", Most: usually, Only: true,
		Adds: "As long as nothing stands here, Agenity writes there who is in the project and how they reach each other."},
	{ID: Lead, Name: "For a lead", Who: "A lead that begins at once, when it starts", Most: 12000, Marks: []Mark{
		{Name: "goal", Is: "what the person wants, in their words", Must: true},
		{Name: "merging", Is: "who brings work into the main branch, as “Who does what” says"},
	}},
	{ID: LeadAsks, Name: "For a lead who asks first", Who: "A lead that asks you before bigger work, when it starts. Under Limits you choose which of the two holds", Most: 12000, Marks: []Mark{
		{Name: "goal", Is: "what the person wants, in their words", Must: true},
		{Name: "merging", Is: "who brings work into the main branch, as “Who does what” says"},
	}},
	{ID: Builder, Name: "For a builder", Who: "Whoever builds a ticket, with its first page", Most: ofATicket, Marks: []Mark{
		number, {Name: "proven", Is: "what has to be seen before the ticket counts as done"},
	}, Adds: "Above it stands the title of the ticket, below it what the ticket says and what fits it."},
	{ID: Tester, Name: "For a tester", Who: "Whoever writes the test of a ticket before it is built", Most: ofATicket, Marks: []Mark{
		number, {Name: "branch", Is: "where the test goes", Must: true}, {Name: "from", Is: "from where it begins", Must: true},
	}},
	{ID: Prover, Name: "For who tries a finished ticket", Who: "Whoever looks whether a finished ticket works", Most: ofATicket, Marks: []Mark{
		number, {Name: "title", Is: "what the ticket is called"}, {Name: "proven", Is: "what has to be seen before the ticket counts as done", Must: true},
		{Name: "needs", Is: "what a ticket of this kind needs"},
	}},
	{ID: Reader, Name: "For a second reader", Who: "Whoever reads a change a second time before it is merged. Under “Who does what” you choose which changes that are", Most: ofATicket, Marks: []Mark{
		{Name: "change", Is: "which change it is"}, {Name: "call", Is: "how it gets the change, and how it answers", Must: true},
	}},
	{ID: Judge, Name: "For who judges a changed check", Who: "Whoever says yes or no when somebody changes the tests", Most: ofATicket, Marks: []Mark{
		{Name: "who", Is: "who asks"}, {Name: "agent", Is: "whose change it is"}, {Name: "branch", Is: "where it lies", Must: true},
		{Name: "changes", Is: "what changes", Must: true}, {Name: "why", Is: "why, in the words of whoever changed it"},
	}},
	{ID: Again, Name: "When much work is done again", Who: "The lead, once in a sprint", Most: ofATicket, Marks: []Mark{
		{Name: "share", Is: "how many of 100 tokens that took", Must: true}, {Name: "where", Is: "the places or the tickets where it took the most", Must: true},
	}},
	{ID: Shut, Name: "When nothing new begins at a place", Who: "The lead, when Agenity holds back new tickets there", Most: ofATicket, Marks: []Mark{
		{Name: "place", Is: "the folder or the file", Must: true}, {Name: "share", Is: "how many of 100 tokens there went into work that was done again"},
		{Name: "tickets", Is: "at which tickets"}, {Name: "anew", Is: "the number of the ticket that builds the place anew", Must: true},
	}},
	{ID: Connector, Name: "For who writes a connector", Who: "Agenity itself, when you ask it for a connector of your own. You read it before you send it", Most: ofATicket, All: true, Marks: []Mark{
		{Name: "what", Is: "what it is to connect, in your words", Must: true},
	}},
	{ID: Place, Name: "About the place", Who: "Every agent, with what it can reach from here", Most: 6000, All: true,
		Adds: "Beside it stands which services and tools there are, and what this installation says about itself."},
	{ID: Itself, Name: "For Agenity itself", Who: "The one you speak with above all projects", Most: 12000, All: true,
		Adds: "Below it stand the last messages between you and it."},
}

// Of is the text with an ID, false when there is none.
func Of(id ID) (Text, bool) {
	i := slices.IndexFunc(Register, func(t Text) bool { return t.ID == id })
	if i < 0 {
		return Text{}, false
	}
	return Register[i], true
}

// Lacks says why a person cannot have a text like this, "" when they can. An empty one is allowed where Agenity brings none.
func (t Text) Lacks(text string) string {
	letters := utf8.RuneCountInString(text)
	switch {
	case letters > t.Most:
		return fmt.Sprintf("This text has %d letters, and there is room for %d.", letters, t.Most)
	case text == "" && t.ID.Shipped() != "":
		return "An empty text says nothing. Write one, or go back to the text as shipped."
	}
	for _, m := range t.Marks {
		if m.Must && !strings.Contains(text, "{"+m.Name+"}") {
			return fmt.Sprintf("This text needs {%s} somewhere: %s. Without that, whoever reads it cannot begin.", m.Name, m.Is)
		}
	}
	return ""
}

var (
	marked = regexp.MustCompile(`\{[a-z-]+\}`)
	alone  = regexp.MustCompile(`^(?:- )?\{([a-z-]+)\}$`)
)

// Fill puts in what stands at the marks: what is known only now, and the limits. What goes in is not looked at again, and what is no mark
// stays. A line with nothing but a mark goes when there is nothing for it.
func Fill(text string, is map[string]string, short func(limits.ID) string) string {
	var lines []string
	for line := range strings.SplitSeq(text, "\n") {
		if m := alone.FindStringSubmatch(line); m != nil {
			if value, known := is[m[1]]; known && value == "" {
				if n := len(lines); n > 0 && lines[n-1] == "" && !strings.HasPrefix(line, "- ") {
					lines = lines[:n-1] // and not two empty ones
				}
				continue
			}
		}
		lines = append(lines, marked.ReplaceAllStringFunc(line, func(at string) string {
			name := strings.Trim(at, "{}")
			if value, known := is[name]; known {
				return value
			}
			if _, known := limits.Of(limits.ID(name)); known {
				return short(limits.ID(name))
			}
			return at
		}))
	}
	return strings.Join(lines, "\n")
}

// Limits are those that a text names, in its order.
func Limits(text string) (all []limits.Limit) {
	for _, at := range marked.FindAllString(text, -1) {
		if l, is := limits.Of(limits.ID(strings.Trim(at, "{}"))); is && !slices.ContainsFunc(all, func(one limits.Limit) bool { return one.ID == l.ID }) {
			all = append(all, l)
		}
	}
	return all
}

// Says are the texts as somebody reads them: as they hold at a project, or at the repository of one, and filled. A nil one gives those that
// are shipped, with the limits that are.
type Says func(at string, id ID, is map[string]string) string

// Of is one of them.
func (s Says) Of(at string, id ID, is map[string]string) string {
	if s == nil {
		return Fill(id.Shipped(), is, func(id limits.ID) string { return limits.Reads(nil).Short("", id) })
	}
	return s(at, id, is)
}
