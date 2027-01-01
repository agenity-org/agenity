package persistence

import (
	"context"
	"time"
)

// HistoryRepository keeps what agents did, and who did what (docs/adr/0069). internal/history owns the shape of what
// stands in a body, and is the only one that writes here.
type HistoryRepository interface {
	// KeepPast writes what is known of an agent. The row takes the place of the one with its ID, and so do its steps, unless
	// they are nil: then those that are there stay.
	KeepPast(ctx context.Context, row PastRow) error
	// Past returns one with its steps, nil when there is none.
	Past(ctx context.Context, id string) (*PastRow, error)
	// FindPast returns those that a query picks, without their steps, the one that ended last first. Those at work come by
	// their beginning.
	FindPast(ctx context.Context, q PastQuery) ([]PastRow, error)
	// PeopleOfPast are the IDs of those who ordered the finished agents of these projects, nil for all.
	PeopleOfPast(ctx context.Context, teams []string) ([]string, error)
	// PlacesOfPast are the projects in which agents have worked, each with its repository, and those of which the records
	// say something, with none.
	PlacesOfPast(ctx context.Context) ([]PlaceOfPast, error)
	// HistorySize is how much is kept here: agents, the bytes of their packed steps, and acts of the records.
	HistorySize(ctx context.Context) (agents, steps, acts int64, err error)
	// AddActs adds to the records. What stands there stays.
	AddActs(ctx context.Context, rows ...ActRow) error
	// Acts returns the records that a query picks, the newest first.
	Acts(ctx context.Context, q ActQuery) ([]ActRow, error)
	// Logged returns the events of the ledger that a query picks, by when they happened, the newest first.
	Logged(ctx context.Context, q LoggedQuery) ([]LedgerRow, error)
	// TeamIsCalled gives everything of a project its new name.
	TeamIsCalled(ctx context.Context, was, now string) error
}

type PlaceOfPast struct{ Team, Project string }

type PastRow struct {
	ID           string
	Project      string // the address of its repository
	Team         string
	Person       string // who ordered it, "" for the first person
	Kind         string
	Began, Ended time.Time // Ended is zero while it works
	Words        string    // by which it is found, in small letters
	Body, Mark   []byte    // JSON
	Steps        []byte    // packed
}

// Moment is a place in a list by time: behind what happened then and has this ID. Zero is the beginning of the list.
type Moment struct {
	At time.Time
	ID string
}

// PastQuery picks agents. What is empty picks nothing out.
type PastQuery struct {
	Teams        []string // nil for all. An empty list, that is not nil, has none
	Person       *string
	Kinds        []string
	Working      bool     // those at work, else those that are over
	Words        []string // all of them stand in it, in small letters
	Since, Until time.Time
	Before       Moment
	Limit        int
}

type ActRow struct {
	ID      string
	At      time.Time
	Project string
	Team    string
	Kind    string
	Who     string
	Words   string
	Body    []byte // JSON
}

// ActQuery picks records, as PastQuery does.
type ActQuery struct {
	Teams        []string
	Own          string // beside the ones of Teams also those in no project of whoever this is
	Who          string
	WhoBegins    string // or everybody whose Who begins so
	Itself       bool   // or nobody: Agenity itself
	Kinds        []string
	Words        []string
	Since, Until time.Time
	Before       Moment
	Limit        int
}

// LoggedQuery picks events of the ledger.
type LoggedQuery struct {
	Projects     []string // the addresses
	Kinds        []string // at least one
	Agent        string   // its name
	AnyAgent     bool     // done by an agent, whichever
	Person       bool     // done by a person
	Words        []LoggedWord
	Since, Until time.Time
	Before       Moment
	Limit        int
}

// LoggedWord is a word that somebody looks for. An event has it in what stands there, or it is of a kind or of a ticket that
// is called so.
type LoggedWord struct {
	Word    string
	Kinds   []string
	Tickets []int
}
