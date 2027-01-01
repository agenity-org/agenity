package persistence

import "context"

// InboxRepository keeps what waits for each person and what was done for them (docs/adr/0065). internal/foryou owns
// the shape of what stands in a body, holds all of it in memory, and is the only one that writes here.
type InboxRepository interface {
	// Items are all of them, the oldest first.
	Items(ctx context.Context) ([]InboxItemRow, error)
	// Notes are all that is known about messages, agents and people besides the items, the oldest first.
	Notes(ctx context.Context) ([]InboxNoteRow, error)
	// Change writes all of it in one step, or nothing.
	Change(ctx context.Context, c InboxChange) error
}

type InboxItemRow struct {
	ID      string
	Person  string // "" is the first person
	Project string
	Kind    string
	At      int64  // when it came before the person last, in nanoseconds
	Ended   int64  // 0 while it waits
	Body    []byte // JSON
}

// InboxNoteRow is one thing that is no item, such as which message another one answers. What and ID name it.
type InboxNoteRow struct {
	What, ID string
	At       int64  // in nanoseconds
	Body     []byte // JSON
}

// InboxChange is what is written in one step. Each row takes the place of the one with its name.
type InboxChange struct {
	Items       []InboxItemRow
	Notes       []InboxNoteRow
	RemoveItems []string       // IDs
	RemoveNotes []InboxNoteRow // of which only What and ID are read
}
