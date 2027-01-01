package persistence

import (
	"context"
	"time"
)

// ProjectPeopleRepository keeps who may do what in a project (docs/adr/0062). internal/rights owns the rules.
type ProjectPeopleRepository interface {
	// All are the rows of all projects.
	All(ctx context.Context) ([]ProjectPerson, error)
	// Access is all that is given besides these rows (docs/adr/0076).
	Access(ctx context.Context) (Access, error)
	// Put writes who is in these projects, each in place of all that was there of it, what is given besides that, and what has
	// changed with it. All or nothing. A change that is written down already stays as it is.
	Put(ctx context.Context, projects map[string][]ProjectPerson, changes []ProjectChange, given ...AccessChange) error
	// Changes are the last ones in a project, the newest first.
	Changes(ctx context.Context, project string, most int) ([]ProjectChange, error)
	// Rename gives all that is written down for one name to another one. The old name keeps its owners.
	Rename(ctx context.Context, was, now string) error
	// Look writes down that somebody looks into a project that they are not in.
	Look(ctx context.Context, is ProjectLook) error
	// LooksEnd writes down that looks were over at a time already.
	LooksEnd(ctx context.Context, ids []string, at time.Time) error
	// Looks are those that are over after a time, the newest first, of one project or of all for "".
	Looks(ctx context.Context, project string, after time.Time) ([]ProjectLook, error)
}

// How somebody is named in a project.
const (
	ByPerson = "person" // by their ID, "" is the first person
	ByMail   = "mail"   // by the address of somebody who has not come yet
)

// ProjectPerson is one of the people of a project.
type ProjectPerson struct {
	Project   string
	Kind, Who string
	May       string // the name of a set of permissions, see internal/rights
	By        string // the ID of who let them in, "-" for nobody
	Since     time.Time
}

// ProjectChange is a change of what somebody may in a project, "" for nothing. Of the whole installation it is when Project is
// "": then Was and Now are words for a reader, and Kind can also be the one of a role or a group.
type ProjectChange struct {
	ID, Project, Kind, Who, Was, Now, By, Why string
	At                                        time.Time
}

// ProjectLook is one look into a project by somebody who is not in it.
type ProjectLook struct {
	ID, Project, Person, Why string
	At, Until                time.Time
}
