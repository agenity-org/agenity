// Package sources has what persons have connected from elsewhere, for the Library of a project (docs/adr/0050).
//
// keeper.go has the connections of the persons, round.go follows what changes there, rights.go asks whether a person may open a document
// now. What they ask of a place of documents is in port, which every such place speaks, and nothing here knows one of them.
package sources

import "github.com/agenity-org/agenity/internal/sources/port"

// The words of the port, for all who work with the connections.
type (
	Kind         = port.Kind
	Source       = port.Source
	Services     = port.Services
	Service      = port.Service
	Abilities    = port.Abilities
	Registration = port.Registration
	Ask          = port.Ask
	Grant        = port.Grant
	Account      = port.Account
	Code         = port.Code
	Drive        = port.Drive
	Folder       = port.Folder
	Ref          = port.Ref
	Item         = port.Item
	Changes      = port.Changes
	Trouble      = port.Trouble
)

const (
	Given      = port.Given
	Top        = port.Top
	Unknown    = port.Unknown
	AtOnce     = port.AtOnce
	SignedOut  = port.SignedOut
	Admin      = port.Admin
	Refused    = port.Refused
	Busy       = port.Busy
	Silent     = port.Silent
	Vanished   = port.Vanished
	Many       = port.Many
	Registered = port.Registered
	TooMany    = port.TooMany
	Resting    = port.Resting
	Off        = port.Off
	NoAccount  = port.NoAccount
)

var (
	ErrNotYet = port.ErrNotYet
	ErrLate   = port.ErrLate
	ErrLarge  = port.ErrLarge
)

// StateOf is the state that an error stands for.
func StateOf(err error) string { return port.StateOf(err) }
