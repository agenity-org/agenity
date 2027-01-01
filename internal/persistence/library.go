package persistence

import "context"

// LibraryRepository keeps what agents have made for people, with its versions (docs/adr/0068). Their files lie beside the
// database. internal/artifacts owns the shape of what stands in a body, and is the only one that writes here.
type LibraryRepository interface {
	// Artifacts returns those that the question picks out, the last changed first.
	Artifacts(ctx context.Context, q LibraryQuery) ([]LibraryRow, error)
	// Tally counts the same ones, without Limit and Before, by kind and program.
	Tally(ctx context.Context, q LibraryQuery) ([]LibraryCount, error)
	// Versions returns those of one artifact, the first one first.
	Versions(ctx context.Context, artifact string) ([]LibraryVersionRow, error)
	// Teams are the projects that have something in it which has not left.
	Teams(ctx context.Context) ([]string, error)
	// SameFiles returns the newest version in this project whose files have this sum, first of those that have not left. ok is false when there is none.
	SameFiles(ctx context.Context, team, sum string) (v LibraryVersionRow, ok bool, err error)
	// Yeses are what a person has said to what lay in no project, the newest first.
	Yeses(ctx context.Context, person string) ([]LibraryYesRow, error)
	// Change writes all of it in one step, or nothing.
	Change(ctx context.Context, c LibraryChange) error
}

// NoProject are the names under which something lies that is in no project: then it is the person's for whom it was made.
var NoProject = []string{"", "default"}

type LibraryRow struct {
	ID      string
	Team    string // what its project is called here
	Level   string // me, project or org
	Person  string // whose it is or who had it made, "" for the first person
	Waits   bool   // that person has not said yet where it shall stay, and nobody else sees it
	Wants   string // the level to which somebody wants it to go, "" for none
	Left    int64  // when it left the library, 0 while it is there. Its files go some days later
	Away    bool   // it was put away: a search still finds it
	Ticket  int
	Agent   string // the lasting ID of who made its last version
	Program string
	Kind    string
	Title   string
	Path    string // of its first file at the agent
	Changed int64  // in nanoseconds
	Bytes   int64  // of all its versions
	Body    []byte // JSON
}

type LibraryVersionRow struct {
	Artifact string
	N        int
	Sum      string // of its files and their names
	Body     []byte // JSON
}

// LibraryQuery picks artifacts. What is empty picks nothing out.
type LibraryQuery struct {
	ID      string
	Teams   []string // with None, no team at all picks nothing
	None    bool
	Level   string
	NotMine bool    // not what somebody has for themselves
	For     *string // who asks: what waits for somebody else is not among them. nil for Agenity itself
	Own     *string // of what is in no project, only what is this person's. nil for all of it
	Whose   *string // it is this person's, or somebody wants it to go up
	Wants   string
	Ticket  int
	Agent   string
	Program string
	Kind    string
	Title   string // it is in the title, in whichever case
	Exactly string // this is the title
	Path    string
	Waits   bool
	Left    bool  // those that have left, and else those that are there
	Any     bool  // both
	Here    bool  // not what was put away
	Before  int64 // changed before this
	Limit   int   // 0 for all
}

type LibraryCount struct {
	Kind, Program string
	Count         int
	Bytes         int64
}

// LibraryChange is what is written in one step. Each row takes the place of the one with its ID.
type LibraryChange struct {
	Artifacts []LibraryRow
	Versions  []LibraryVersionRow
	Forget    []LibraryVersionRow // by artifact and number; N 0 is all of that artifact
	Remove    []string            // artifacts, each with all its versions
	Yeses     []LibraryYesRow
	Undone    []string // yeses that were taken back
}

// LibraryYesRow is what a person has said to some things at once (docs/adr/0083).
type LibraryYesRow struct {
	ID     string
	Person string // "" for the first person
	At     int64  // in nanoseconds
	Body   []byte // JSON
}
