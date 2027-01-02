// Package gitapp is what Agenity needs of a Git service at which a person connects an account with a few clicks and without a
// key (docs/adr/0053, 0087): Agenity has an App of its own there, and it gives a login for one repository, for an hour at
// most. The package knows no service. Whether one does this, its own code in connectors/ says.
package gitapp

import (
	"context"
	"errors"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// Service is what such a service does in its own way.
type Service interface {
	// Agenitys is what Agenity itself does at a repository, and so all that an App is made with.
	Agenitys() Rights
	// Agents is what an agent gets of it, also the files that the server runs by itself where workflows is true.
	Agents(workflows bool) Rights
	// User is the name that git sends with a login.
	User() string
	// Commits is the address for the commits of a person who publishes none.
	Commits(a App) string

	// Server is the address of a server out of what a person typed, that of the service itself for "".
	Server(typed string) (string, error)
	// Form is what the browser of the person posts to the service to make an App: where to, and the text of the field
	// "manifest". organization is "" for the person themselves. back is where the service sends the browser with the code,
	// seen where it goes after each choice of repositories.
	Form(server, organization, back, seen string) (action, manifest string, err error)
	// Make changes the code that came back with the browser into the App. A code is good once.
	Make(ctx context.Context, server, code string) (App, error)
	// Install is the page on which a person installs the App and chooses the repositories, Settings the one with the App
	// itself, Permissions the one with its rights, and New the one that makes a repository for its owner.
	Install(a App) string
	Settings(a App) string
	Permissions(a App) string
	New(a App) string
	// Rules is the page on which a person makes a rule for the branches of the repository at this page, and NoRules says
	// where no such rule is to be had for a private one, "" when nothing stands in the way.
	Rules(page string) string
	NoRules(a App) string
	// Tokens is the page on which a person ends a token of their own.
	Tokens(a App) string

	// Look asks what there is of the App now.
	Look(ctx context.Context, a App) (Seen, error)
	// Login gets one for a single repository with these rights and no others.
	Login(ctx context.Context, a App, installation, repository int64, rights Rights) (Login, error)
	// End makes a token worthless before its time. Ended says whether the service does not take it any more.
	End(ctx context.Context, a App, token string)
	Ended(ctx context.Context, a App, token string) bool
	// Off is how far the clock of the service is before that of this computer. Below half a minute it is nothing.
	Off(a App) time.Duration
}

// At is what a kind of service does with Apps, false when it has none.
func At(kind forge.Kind) (Service, bool) {
	its, _ := forge.Of(kind)
	if has, can := its.Service.(interface{ Apps() Service }); can {
		return has.Apps(), true
	}
	return none{}, false
}

// Of is that of a service of which an App is there already. When the service was taken away, nothing is known of the App.
func Of(kind forge.Kind) Service { s, _ := At(kind); return s }

// Usual is the first service that has Apps, "" when there is none.
func Usual() forge.Kind {
	for _, its := range forge.All() {
		if _, can := At(its.Kind); can {
			return its.Kind
		}
	}
	return ""
}

// Rights are the names that the service has for what somebody may do, with read or write.
type Rights map[string]string

var level = map[string]int{"read": 1, "write": 2, "admin": 3}

// Lacks are the names of those rights in want that r has not, or only to read.
func (r Rights) Lacks(want Rights) (names []string) {
	for name, how := range want {
		if level[r[name]] < level[how] {
			names = append(names, name)
		}
	}
	return names
}

// Within are those of r that have too, each no higher than there.
func (r Rights) Within(have Rights) Rights {
	both := Rights{}
	for name, how := range r {
		if level[have[name]] < level[how] {
			how = have[name]
		}
		if how != "" {
			both[name] = how
		}
	}
	return both
}

// App is one of the person or of their organization.
type App struct {
	Kind         forge.Kind
	Server       string // https://forge.example
	ID           int64
	Slug         string // its name in addresses, and as the author of what it writes
	Page         string // where it is installed from
	Owner        string // the account that it belongs to
	OwnerID      int64
	Organization bool   // that account is one of an organization
	Key          string // the private key; it goes into no text and no answer
}

// Why says what stands in the way.
type Why string

const (
	Gone       Why = "gone"       // the service does not know the App any more, or not its key
	Away       Why = "away"       // the App is not installed there
	Suspended  Why = "suspended"  // somebody has switched the installation off
	NotReached Why = "repository" // the repository is not among those that the App may see
	Waits      Why = "waits"      // it has fewer rights than it is asked for
	Limit      Why = "limit"      // the service answers no more questions until a time
	Silent     Why = "silent"     // no answer
	Clock      Why = "clock"      // the clock of this computer is so wrong that no certificate holds
	Strange    Why = "strange"    // an answer that Agenity does not know
)

// Trouble is what the service refuses, or that it says nothing.
type Trouble struct {
	Why   Why
	Until time.Time // for Limit
	Err   error     // for the log; no key, no token and no code is in it
}

func (t *Trouble) Error() string { return string(t.Why) + ": " + t.Err.Error() }
func (t *Trouble) Unwrap() error { return t.Err }

// WhyNot finds the trouble in an error, "" when it is none.
func WhyNot(err error) Why {
	var t *Trouble
	if errors.As(err, &t) {
		return t.Why
	}
	return ""
}

// Repository is one that the App may see.
type Repository struct {
	ID      int64     `json:"id"`
	Name    string    `json:"name"`
	Path    string    `json:"full_name"` // owner/name
	Address string    `json:"clone_url"`
	Branch  string    `json:"default_branch"`
	Private bool      `json:"private"`
	Updated time.Time `json:"updated_at"`
}

// Installation is an account of the service that has the App.
type Installation struct {
	ID           int64        `json:"id"`
	Account      string       `json:"account"`
	All          bool         `json:"all,omitzero"` // all its repositories, also those to come
	Page         string       `json:"page"`         // where the person changes that
	Rights       Rights       `json:"rights"`
	Suspended    bool         `json:"suspended,omitzero"`
	Repositories []Repository `json:"repositories"`
}

// Seen is what the service says about an App.
type Seen struct {
	Rights        Rights // that the App asks for
	Installations []Installation
}

// Login is for one repository, until its end.
type Login struct {
	Token string
	Ends  time.Time // by the clock of this computer
}

// none stands for a service that is not here any more.
type none struct{}

var errNone = &Trouble{Why: Gone, Err: errors.New("the Git service of this App is not here any more")}

func (none) Agenitys() Rights   { return nil }
func (none) Agents(bool) Rights { return nil }
func (none) User() string       { return "" }
func (none) Commits(App) string { return "" }
func (none) Server(string) (string, error) {
	return "", errors.New("No Git service here can be connected so.")
}
func (none) Form(_, _, _, _ string) (string, string, error)                  { return "", "", errNone }
func (none) Make(context.Context, string, string) (App, error)               { return App{}, errNone }
func (none) Install(App) string                                              { return "" }
func (none) Settings(App) string                                             { return "" }
func (none) Permissions(App) string                                          { return "" }
func (none) New(App) string                                                  { return "" }
func (none) Rules(string) string                                             { return "" }
func (none) NoRules(App) string                                              { return "" }
func (none) Tokens(App) string                                               { return "" }
func (none) Look(context.Context, App) (Seen, error)                         { return Seen{}, errNone }
func (none) Login(context.Context, App, int64, int64, Rights) (Login, error) { return Login{}, errNone }
func (none) End(context.Context, App, string)                                {}
func (none) Ended(context.Context, App, string) bool                         { return false }
func (none) Off(App) time.Duration                                           { return 0 }
