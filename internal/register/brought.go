package register

import "errors"

// Entries are those that no file of the register has: the services that connectors give (internal/connectors).
type Entries struct {
	Providers []Provider
	Places    []Place
	Git       []Git
	Voices    []Voice
	// Connectors are who gives them, by their id.
	Connectors map[string]Brief
	Problems   []string // what was left out, and why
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
	Code   string // of a place
	Says   string
	Link   string // where it is solved
	Again  bool   // nothing has begun, and the same call can come again
}

// Says is the sentence of the provider for an answer, "" when it has none.
func (b Brief) Says(status int, code string) string {
	for _, f := range b.Faults {
		if f.Status != 0 && f.Status == status || f.Code != "" && f.Code == code {
			return f.Says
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
