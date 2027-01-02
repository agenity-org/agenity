package persistence

import (
	"context"
	"time"
)

// SourceRepository keeps which documents of other places a person has connected (docs/adr/0050): the connections, and what lies in
// the folders that they chose. No key to a source is in it, see internal/vault. What was read of a document is in MemoryRepository.
type SourceRepository interface {
	// Registration is as whom Agenity comes to a kind of source, "" when nobody has said it.
	Registration(ctx context.Context, kind string) (string, error)
	SetRegistration(ctx context.Context, kind, body string) error

	// Connections are all of them, the oldest first.
	Connections(ctx context.Context) ([]SourceConnection, error)
	// RemoveConnection takes one away with the items of these places.
	RemoveConnection(ctx context.Context, id string, places []string) error
	// Take writes a connection and what has changed in its places, in one step.
	Take(ctx context.Context, c SourceConnection, changes ...SourceChange) error

	// Items are all of a place, by their ID.
	Items(ctx context.Context, place string) ([]SourceItem, error)
	// Unread are files of a place that have to be read, by their ID, after one of them.
	Unread(ctx context.Context, place, after string, limit int) ([]SourceItem, error)
	// Learned notes with which fingerprint a file is in the memory now. "" says that it has to be read again.
	Learned(ctx context.Context, place, item, sum string) error
	// Holders are the places that have a file.
	Holders(ctx context.Context, drive, item string) ([]string, error)
	// Found are the files of a library with these IDs, once for each place that has one.
	Found(ctx context.Context, drive string, items ...string) ([]SourceItem, error)
	// Count says how many files a place has, and how many of them have to be read.
	Count(ctx context.Context, place string) (files, unread int, err error)
	// Wipe takes what was deleted out of the log that Agenity's own database has beside its file. The file has zeros there
	// already. A PostgreSQL does both at times of its own.
	Wipe(ctx context.Context) error
}

// SourceConnection is the sign-in of a person at a source. What only internal/sources reads is in Body.
type SourceConnection struct {
	ID    string
	Since time.Time
	Body  string
}

// SourceChange is what has changed in a place that a person chose.
type SourceChange struct {
	Place string
	All   bool // what was there before goes, but for Put
	Put   []SourceItem
	Gone  []string
}

// SourceItem is a file or a folder at a source.
type SourceItem struct {
	Drive   string
	ID      string
	Parent  string
	Name    string
	URL     string
	Sum     string // of its content at the source
	Learned string // the one that was read, "" for none
	Size    int64
	Changed time.Time
	Folder  bool
}
