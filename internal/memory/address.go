package memory

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// Address is where something stands: a source, one version of it, a place in it (docs/adr/0036). It is
// written as kind:name@version#place. Without a version it is the source as it is now.
type Address struct {
	Kind    string
	Name    string
	Version string
	Place   string
}

// The kinds of names. What a source is for a person (a decision, a lesson) is another thing, see the
// kinds in read.go.
const (
	File   = "file"
	Commit = "commit"
	Ticket = "ticket"
	Change = "change" // a pull request
	// Message is one between a person and an agent. It is theirs, so the memory of the project knows
	// only that it was there: what an agent showed in it is kept in the repository.
	Message = "message"
	// Own is one of the things that a person has for themselves (docs/adr/0042). No project has any.
	Own = "own"
	// Name and Term are in cite.go, Document is in document.go.
)

// The signs with a meaning in an address, and those that would end it in a text.
var written = strings.NewReplacer("%", "%25", "@", "%40", "#", "%23", " ", "%20", "\n", "%0A", "\t", "%09")

func (a Address) String() string {
	s := a.Kind + ":" + written.Replace(a.Name)
	if a.Version != "" {
		s += "@" + written.Replace(a.Version)
	}
	if a.Place != "" {
		s += "#" + written.Replace(a.Place)
	}
	return s
}

// Now is the address without version and place: that to which relations point.
func (a Address) Now() string { return Address{Kind: a.Kind, Name: a.Name}.String() }

// ParseAddress reads one. It takes what a person or an agent writes: "#57" is a ticket too.
func ParseAddress(s string) (Address, error) {
	s = strings.TrimSpace(s)
	if n, is := strings.CutPrefix(s, "#"); is && number(n) {
		return Address{Kind: Ticket, Name: n}, nil
	}
	kind, rest, _ := strings.Cut(s, ":")
	var a Address
	a.Kind = kind
	rest, a.Place, _ = strings.Cut(rest, "#")
	a.Name, a.Version, _ = strings.Cut(rest, "@")
	for _, part := range []*string{&a.Name, &a.Version, &a.Place} {
		*part = unwritten(*part)
	}
	switch a.Kind {
	case File, Document, Commit, Message, Own, Name, Term:
	case Ticket, Change:
		if !number(a.Name) {
			a.Name = ""
		}
	default:
		a.Name = ""
	}
	if a.Name == "" || strings.ContainsFunc(a.Name+a.Version+a.Place, unicode.IsControl) {
		return Address{}, fmt.Errorf("%q is no address. One looks like file:docs/plan.md#L3-L9, commit:1a2b3c4d5e6f, ticket:57 or change:12", s)
	}
	return a, nil
}

// unwritten is the opposite of written. A sign that is none stays as it is.
func unwritten(s string) string {
	if !strings.Contains(s, "%") {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+3], 16, 8); err == nil {
				b.WriteByte(byte(n))
				i += 2
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func number(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n > 0
}

// lines is the place of some lines, as Git servers write it.
func lines(from, to int) string {
	if from == to {
		return fmt.Sprintf("L%d", from)
	}
	return fmt.Sprintf("L%d-L%d", from, to)
}

// linesOf reads such a place, 0 and 0 for none.
func linesOf(place string) (from, to int) {
	a, b, two := strings.Cut(place, "-")
	from, _ = strconv.Atoi(strings.TrimPrefix(a, "L"))
	if to = from; two {
		to, _ = strconv.Atoi(strings.TrimPrefix(b, "L"))
	}
	if from < 1 || to < from {
		return 0, 0
	}
	return from, to
}
