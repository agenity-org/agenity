package persistence

import "time"

// Access is what is given besides the rows of the projects (docs/adr/0076): all of it, or the part that changes.
type Access struct {
	Roles   []AccessRole
	Groups  []AccessGroup
	Members []AccessMember
	Grants  []AccessGrant
	SignIns []AccessSignIn
}

// AccessChange is a part of it that is written: Now in place of what has the same ID, Gone by its IDs alone. When it is the Whole, Now is
// in place of all that was there.
type AccessChange struct {
	Now, Gone Access
	Whole     bool
}

// AccessRole is a set of permissions that a person has made.
type AccessRole struct {
	ID, Name string
	Can      string // the names of the permissions, with a space between them
	By       string
	Since    time.Time
}

// Where a group comes from.
const (
	GroupHere   = "here"
	GroupSignIn = "sign-in"
)

// AccessGroup is a group of persons. Issuer is the connected sign-in service that has named it, and Sent the ID that it has there when the
// service has sent the group by itself.
type AccessGroup struct {
	ID, Name, Source, Issuer, Sent, By string
	Since                              time.Time
}

// AccessMember is a person in a group.
type AccessMember struct {
	Group, Person, By string
	Since             time.Time
}

// ByGroup is how a group is named in a grant, besides ByPerson and ByMail.
const ByGroup = "group"

// For what a grant is.
const (
	ScopeAll     = "all"
	ScopeProject = "project"
)

// AccessGrant gives a role to somebody for something. A zero Until has no end.
type AccessGrant struct {
	ID, Kind, Who, Role, Scope, What, By string
	Since, Until                         time.Time
}

// AccessSignIn is when the newest sign-in of a person was made that has said in which groups they are.
type AccessSignIn struct {
	Person string
	Made   time.Time
}
