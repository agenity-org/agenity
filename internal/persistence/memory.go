package persistence

import (
	"context"
	"time"
)

// MemoryRepository keeps the index of what a project knows (docs/adr/0036). internal/memory owns the
// shape of what stands in it and the rules of ranking.
//
// Whoever reads says in which sets of readers they are, and gets nothing of any other set. No sets
// means nothing. Nothing here reads by the project alone, but Sets, which says no text.
type MemoryRepository interface {
	// Sets are all sets of readers of a project.
	Sets(ctx context.Context, project string) ([]MemorySet, error)
	// Put writes sources with their passages and relations, each in place of what was there of it. All
	// of them or none.
	Put(ctx context.Context, project string, sources []MemorySource) error
	// Remove takes sources away with all that hangs on them. All of them or none.
	Remove(ctx context.Context, project string, addresses []string) error

	// Sources returns sources without passages and relations, the newest change first.
	Sources(ctx context.Context, sets []int64, q MemorySourceQuery) ([]MemorySource, error)
	// Counts says how many sources there are of each kind.
	Counts(ctx context.Context, sets []int64) (map[string]int, error)
	// Words says in how many passages each word stands. One that stands in none is not in the answer.
	Words(ctx context.Context, sets []int64, words []string) (map[string]int, error)
	// Find returns the passages, without their body, that have one word of every group, the newest first.
	Find(ctx context.Context, sets []int64, groups [][]string, limit int) ([]MemoryPassage, error)
	// Passages returns passages by their ID, or all of one source in their order.
	Passages(ctx context.Context, sets []int64, ids []int64, source int64) ([]MemoryPassage, error)
	// Reading is what was kept of a source with MemorySource.Reading, nil when nothing was.
	Reading(ctx context.Context, sets []int64, source int64) ([]byte, error)
	// Relations returns what these sources say, or what is said about these addresses.
	Relations(ctx context.Context, sets []int64, q MemoryRelationQuery) ([]MemoryRelation, error)

	// Origins says how far each place was read from which the sources of a project come.
	Origins(ctx context.Context, project string) ([]MemoryOrigin, error)
	SetOrigin(ctx context.Context, project string, o MemoryOrigin) error
}

// Everybody is the set of readers of what everybody sees who may read the project.
const Everybody = "*"

// MemorySet is a set of readers. Who is Everybody, or the IDs of persons in their order, with a space between.
type MemorySet struct {
	ID       int64
	Who      string
	Passages int // that it can see
	Size     int // the words in them
}

// MemorySource is a file, a commit, a ticket, a document.
type MemorySource struct {
	ID        int64
	Project   string // set by who reads
	Address   string // without a version
	Readers   string // as MemorySet.Who
	Kind      string
	Title     string
	Link      string
	Version   string
	Sum       string // of what was read
	Language  string
	Changed   time.Time // at its owner
	Learned   time.Time // when it was read
	Passages  []MemoryPassage
	Relations []MemoryRelation
	// Reading is all that was found in a file whose format takes long to read, as internal/memory packs it. Only Put takes it.
	Reading []byte
}

// MemoryPassage is a piece of a source with its place there.
type MemoryPassage struct {
	ID     int64
	Source int64
	Place  string
	Head   string
	Body   string
	Terms  string // its words as the search has them, with a space between
	Size   int    // how many
}

// MemoryRelation is a sentence of a source that points to something.
type MemoryRelation struct {
	ID          int64
	Source      int64 // that says it
	From        string
	Kind        string
	Place       string // in the source
	Quote       string
	Target      string // an address without a version, of something that need not be there
	TargetPlace string
	HoldsFrom   string // a day, "" when nobody says
	HoldsUntil  string
	MadeBy      string
	State       string
}

// MemorySourceQuery says which sources. What is empty does not count.
type MemorySourceQuery struct {
	IDs       []int64
	Addresses []string
	Kinds     []string
	Limit     int // 0 is all
}

// MemoryRelationQuery says which relations: those of these sources, or those that point to these addresses.
type MemoryRelationQuery struct {
	Of    []int64
	To    []string
	Kinds []string // none is all
	Limit int      // 0 is all
}

// MemoryOrigin is where sources come from: the repository, the tickets.
type MemoryOrigin struct {
	Origin  string
	Version string
	Learned time.Time
	Said    string // why it could not be read, "" when it could
}
