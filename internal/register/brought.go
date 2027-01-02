package register

import (
	"errors"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/fit"
)

// Entries are those that no file of the register has: the services that connectors give (internal/connectors).
type Entries struct {
	Providers []Provider
	Places    []Place
	Git       []Git
	Voices    []Voice
	// Connectors are who gives them, by their id.
	Connectors map[string]Brief
	Problems   []string // what was left out, and why
	// Names are the words for how the ID of a model begins, see NameOf. Those for the models of one source alone stand under
	// the source, a "/" and the same.
	Names map[string]string
	Fits  []fit.Entry
}

// Brief is what the rest of Agenity says about a connector without knowing it.
type Brief struct {
	Name   string
	Faults []Fault
	// TryVoice: its door answers also while nobody behind it can do the work, so only a word tells.
	TryVoice bool
}

// Fault is a sentence of a provider for an answer that is no good one.
type Fault struct {
	Status int    // of HTTP
	Code   string // in the answer
	Words  string // a piece of the answer
	Means  string // what an agent does then
	Says   string
	Link   string // where it is solved
	Again  bool   // nothing has begun, and the same call can come again
}

// What an answer of a maker of models can mean for an agent, beside what each maker says with a status of HTTP.
const (
	MeansLimit  = "limit"   // it waits, or goes on with another model
	MeansSignIn = "sign-in" // somebody has to renew its key or its sign-in
)

// is says whether an answer is this one. small is its text in small letters, codes are all that stand in it.
func (f Fault) is(status int, small string, codes ...string) bool {
	return f.Status != 0 && f.Status == status || f.Code != "" && slices.Contains(codes, f.Code) ||
		f.Words != "" && strings.Contains(small, strings.ToLower(f.Words))
}

// mostRead is how much of an answer is searched for the words of its maker. They are about what is wrong, and stand at its beginning.
const mostRead = 64 << 10

// Says is the sentence of the provider for an answer, "" when it has none.
func (b Brief) Says(status int, code string) string {
	for _, f := range b.Faults {
		if f.is(status, "", code) {
			return f.Says
		}
	}
	return ""
}

// Means is what an answer that is no good one means in the words of this maker, "" when it says nothing of it.
func (p Provider) Means(status int, text string, codes ...string) string {
	if len(p.Faults) == 0 {
		return ""
	}
	small := strings.ToLower(text[:min(len(text), mostRead)])
	for _, f := range p.Faults {
		if f.Means != "" && f.is(status, small, codes...) {
			return f.Means
		}
	}
	return ""
}

// Check says what is wrong with them.
func (e Entries) Check() (err error) {
	for _, p := range e.Providers {
		err = errors.Join(err, p.check())
	}
	for _, p := range e.Places {
		err = errors.Join(err, p.check())
	}
	for _, g := range e.Git {
		err = errors.Join(err, g.check())
	}
	for _, v := range e.Voices {
		err = errors.Join(err, v.check())
	}
	return err
}

// Check says what is wrong with a place.
func (p Place) Check() error { return p.check() }

var plugged func() (Entries, string)

// Plug names who has the entries of the connectors. It answers with them and with a word that changes when they do, and
// asks nothing of this package.
func Plug(source func() (Entries, string)) {
	mu.Lock()
	defer mu.Unlock()
	plugged, current = source, nil
}

// Connector finds a connector by its id.
func (s *Set) Connector(id string) (Brief, bool) {
	b, is := s.Connectors[id]
	return b, is
}
