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
	// Steps are all relations of these sets without their text, in the order of their ID.
	Steps(ctx context.Context, sets []int64) ([]MemoryStep, error)
	// State is another number each time that a source of the project was put or removed. It says nothing of what changed.
	State(ctx context.Context, project string) (int64, error)

	// PutScans notes pages of files that are a picture. One without a reading waits, and takes the place of none that is there.
	PutScans(ctx context.Context, project string, pages []MemoryScan) error
	// Scans are the pages of the file with this sum. It is for who reads the files, never for who asks: it knows no readers.
	Scans(ctx context.Context, project, sum string) ([]MemoryScan, error)
	// ScansOf says of each file with such pages how many it has, and how many of them wait.
	ScansOf(ctx context.Context, project string) ([]MemoryScans, error)
	// DropScans forgets the pages of files that are no source of the project any more.
	DropScans(ctx context.Context, project string) error

	// PutLesson writes what an agent has learned, in place of what was there of it.
	PutLesson(ctx context.Context, project string, l MemoryLesson) error
	// Lessons are all of a project, the newest first, also those that nobody has confirmed: it is for who decides about them.
	Lessons(ctx context.Context, project string) ([]MemoryLesson, error)
	// PutLessonWord notes what somebody says about a lesson, or that they got it. The same once more changes only why and when.
	PutLessonWord(ctx context.Context, project string, w MemoryLessonWord) error
	// LessonWords are all of a project, the oldest first.
	LessonWords(ctx context.Context, project string) ([]MemoryLessonWord, error)

	// Origins says how far each place was read from which the sources of a project come.
	Origins(ctx context.Context, project string) ([]MemoryOrigin, error)
	SetOrigin(ctx context.Context, project string, o MemoryOrigin) error

	MemoryOutbox
}

// MemoryOutbox says what other stores do not have yet that are filled from the index (docs/adr/0061). Put and Remove write
// into it in the step in which they change the index, so nothing is forgotten when a store is away or Agenity ends. Each change
// comes at least once, and says only which source it was: what it is now, whoever fills the store reads from the index.
type MemoryOutbox interface {
	// Fill begins to note what changes for a store, with everything that there is now. When it is noted already and is filled in
	// the same way, it stays as it is, unless it has to be filled anew.
	Fill(ctx context.Context, home, made string, anew bool) (MemoryFilling, error)
	// Leave says for which projects the store is not used. All sources of a project that is one of them now, or is none any more, wait
	// then: whoever fills the store takes them out there, or brings them.
	// One of before that is not among them stays when stays says so, which can be nil. It returns all of them.
	Leave(ctx context.Context, home string, projects []string, stays func(project string) bool) ([]string, error)
	// Forget ends it.
	Forget(ctx context.Context, home string) error
	// Waiting gives the oldest changes that the store does not have, and how many there are in all. Whoever gets some is the only
	// one for a minute: another one gets none.
	Waiting(ctx context.Context, home, by string, limit int) (some []MemoryChange, all int, err error)
	// Lacks says how many sources of a project the store does not have as they are now.
	Lacks(ctx context.Context, home, project string) (int, error)
	// Took says that the store has these.
	Took(ctx context.Context, home, index string, changes []MemoryChange) error
}

// MemoryFilling is how far a store is filled.
type MemoryFilling struct {
	Index string // the name of the index in the store. It is another one each time that it is filled anew
	Old   string // the one before, when it is filled anew now
	Taken int64  // the newest change that the store has said it has
	Given int64  // the newest one that waits
}

// MemoryChange is a source that changed or went.
type MemoryChange struct {
	Nr      int64
	Project string
	Address string
}

// MemoryStep is a relation without its text.
type MemoryStep struct {
	ID     int64
	Source int64
	Kind   string
	Target string
	MadeBy string
}

// MemoryLesson is something that an agent has learned (docs/adr/0036, 12). When somebody else has confirmed it, its text is in
// the repository, and this only says where, and who it was.
type MemoryLesson struct {
	ID      string    `json:"id"`
	State   string    `json:"state"`
	Title   string    `json:"title"`
	Text    string    `json:"text"`
	RestsOn []string  `json:"rests_on"`          // addresses, as they were when it was written
	Strange bool      `json:"strange,omitempty"` // it rests only on what a stranger has written
	By      string    `json:"by"`                // the agent that has learned it
	Model   string    `json:"model,omitempty"`   // of that agent then
	Ticket  int       `json:"ticket,omitempty"`  // at which it was at work
	Made    time.Time `json:"made"`
	File    string    `json:"file,omitempty"`   // in the repository, once it is confirmed
	Judge   string    `json:"judge,omitempty"`  // who has confirmed it, refused it or taken it away
	Person  bool      `json:"person,omitempty"` // that was a person
	Judged  time.Time `json:"judged,omitzero"`
	Why     string    `json:"why,omitempty"`
}

// MemoryLessonWord is what one says about a lesson.
type MemoryLessonWord struct {
	Lesson string // its file
	Who    string // the name of an agent, "" for a person
	Word   string // given, helped, wrong or outdated
	Ticket int    // at which, 0 for none
	Why    string
	At     time.Time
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

// MemoryScan is a page of a file that is a picture. Reading is what stands on it, nil while it waits.
type MemoryScan struct {
	Sum     string // of the file
	Page    int
	Reading []byte
}

// MemoryScans says how far a file is read.
type MemoryScans struct {
	Sum            string
	Pages, Waiting int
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
	Page        int // of the place, 0 when the source has none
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
	IDs   []int64 // or exactly these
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
