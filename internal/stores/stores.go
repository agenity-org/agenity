// Package stores is the port of what stands beside Agenity's own database and helps the memory of a project: a store that finds what means
// nearly the same, a model that says what a text means, and a store with a copy of the relations (docs/adr/0061). Which tool does it is
// chosen, and nobody here knows one: those of the image register themselves from their folders in connectors/, and one of somebody else
// speaks JSON, see internal/connectors and docs/adr/0100-who-searches-by-meaning-is-a-choice.md.
package stores

import (
	"context"
	"slices"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Home is a store that is filled from the index by an outbox (persistence.MemoryOutbox), and can be deleted. It hears of a change at
// least once, so to take the same twice makes no difference.
type Home interface {
	Name() string // as a person knows it
	Made() string // how it keeps what it is given. When that is another way than before it is filled anew
	// Begin makes room for an index when there is none yet, and says up to which change it has everything.
	Begin(ctx context.Context, index string) (upTo int64, err error)
	// Take keeps these sources in place of what was there of them, forgets those that are gone, and notes upTo. All of it or nothing.
	Take(ctx context.Context, index string, upTo int64, put, gone []Held) error
	// Drop forgets a whole index. It can be called again when it did not end.
	Drop(ctx context.Context, index string) error
}

// Held is what such a store gets of a source: one for the relations gets Says, one for the meaning gets Means. None gets a
// sentence of it.
type Held struct {
	Project string
	Address string // as memory.Walk has it
	Source  int64
	Set     int64  // of its readers
	Kind    string // for the relations as it is in the graph
	Says    []Says
	Means   []Means
}

// Says is one of its relations. When it says the same several times, it is the first.
type Says struct {
	ID     int64
	Kind   string
	Target string
	Sort   string
}

// Called is the kind of a relation to a name that the source has itself.
const Called = "called"

// Means are the numbers of a passage.
type Means struct {
	Passage int64
	Like    []float32
}

// Seen is what a reader may have: the sources of these sets of readers, and May of others. Never one of Not.
type Seen struct {
	Sets []int64
	May  []int64
	Not  []int64
}

// Uses says whether a source is none of Not.
func (s Seen) Uses(source int64) bool { return !slices.Contains(s.Not, source) }

// Near is a question to a store for the meaning.
type Near struct {
	Index   string // under which it keeps what it was given
	Project string
	Like    []float32
	Kinds   []string // of sources
	Seen    Seen
	Limit   int
}

// Nearest is a passage, and how near it is: 1 is the same.
type Nearest struct {
	Source, Passage int64
	How             float64
}

// Meanings finds the passages that are the nearest, the best first. It looks at all that Seen has and leaves none out to be
// faster, so what this reader may not have changes nothing in the answer.
type Meanings interface {
	Near(ctx context.Context, q Near) ([]Nearest, error)
}

// MeaningHome keeps the numbers of the passages. An index that it does not have is an error there.
type MeaningHome interface {
	Home
	Meanings
}

// Model says what texts mean, each as a row of numbers with the length 1. Two that mean nearly the same have nearly the same ones.
type Model interface {
	// Name has its version: the numbers of two models cannot be compared. When it is another one than before, all is read again.
	Name(ctx context.Context) (string, error)
	Of(ctx context.Context, texts []string) ([][]float32, error) // nil for a text that says nothing
}

// Each of these can have a Close() error, which is called when it is not used any more.

// With is what a tool of the image begins with.
type With struct {
	Name    string                   // of it, as a person reads it
	Address string                   // of its connector.yaml, with what was typed
	Values  map[string]string        // what was typed into the other fields there, or what the installation says
	Secret  func() (string, error)   // that of its connector.yaml, asked again for each connection. "" when there is none
	Folder  string                   // where a tool keeps files of its own
	From    func(file string) string // where the release of this Agenity has a file
}

// Opens makes a tool ready. It calls nobody yet: what it needs can come later than Agenity.
type Opens[T any] func(With) (T, error)

// The tools that are part of the image.
var (
	BuiltMeanings  builtin.Tools[Opens[MeaningHome]]
	BuiltModels    builtin.Tools[Opens[Model]]
	BuiltRelations builtin.Tools[Opens[Home]]
)

// Now is who does these jobs now.
type Now struct {
	Meaning   Chosen[MeaningHome]
	Model     Chosen[Model]
	Relations Chosen[Home]
	// For these projects nobody keeps what means nearly the same, or the relations.
	WithoutMeaning, WithoutRelations Without
}

// Without are projects that go without one of these jobs, by the address of their repository. Projects with the same repository have the
// same texts, so all of them go without when one does.
type Without struct {
	Projects []string
	// Unknown is that nobody can tell the repository of one of them now, because it has no agent. Whoever went without until now goes on
	// without then, unless another project works there, which is one of Others.
	Unknown bool
	Others  []string
}

// Is says whether it is the same as another one.
func (w Without) Is(o Without) bool {
	return w.Unknown == o.Unknown && slices.Equal(w.Projects, o.Projects) && slices.Equal(w.Others, o.Others)
}

// Stays says whether a project that went without until now goes on without.
func (w Without) Stays(project string) bool {
	return slices.Contains(w.Projects, project) || w.Unknown && !slices.Contains(w.Others, project)
}

// Chosen is who does one of these jobs now.
type Chosen[T any] struct {
	By     string // the connector, "" when nobody does it
	Name   string // of it
	Stands string // another text when it has to be opened anew
	Open   func() (T, error)
}
