// Package gitserver is the place of a Git server that comes with Agenity and runs beside it, for whoever has none of their own. Each is
// a connector, and nobody asks for its name: docs/adr/0106-the-git-server-that-comes-along-is-a-connector-too.md. How a Git server answers
// is another thing, the same for all of its kind, and stands in internal/forge.
package gitserver

import (
	"context"
	"errors"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/forge"
)

// Server is one that Agenity starts itself. Its repositories belong to Agenity, which keeps the login of its administrator. What works in
// one of them for an agent has a login that is for that one alone.
type Server interface {
	// Kind is how it answers.
	Kind() forge.Kind
	// Here says whether it can run on this computer. alone: no agent of this Agenity runs in a container of this computer.
	Here(alone bool) bool
	// Admin is the login of Agenity itself, out of the folder of the server and without asking it. Its address is "" until somebody has
	// used the server.
	Admin() Admin
	// Runs starts it where it does not run, and comes back when it answers. Its error went through In.Went.
	Runs() error
	// Make makes a repository with its logins, and gives the address of a clone. One that is there already stays, and is not made.
	Make(name string) (address string, made bool, err error)
	// Login is what works in the repository at path, as owner/name in small letters: for its agents, and with itself the one with which
	// Agenity writes there, and that no agent gets. One that has none yet gets it now. A login can come with an error: then something
	// else of that repository is not as it shall be. ErrNone when there is no such repository.
	Login(path string, itself bool) (user, token string, err error)
	// Repositories are all that it has, as owner/name.
	Repositories(ctx context.Context) ([]string, error)
	// Ours says whether repositories of this owner were made by Agenity.
	Ours(owner string) bool
	// Settle sees to it that each repository has its logins and only Agenity that of the administrator. logins: only the first of the two.
	// Lacks when all is so but a few repositories.
	Settle(ctx context.Context, logins bool) error
	// Aside is where a repository lies that it does not serve any more, because something is in its folder that git does not make there.
	// "" when it serves it.
	Aside(path string) string
	// Before is what it had before this version of it started on that, and where a copy of it lies. "" without one.
	Before() (version, folder string)
	// Ends ends it with Agenity. What runs in a container of its own goes on.
	Ends()
	// Rests ends that too, because somebody has chosen another one or nobody. Its folder stays, and with it each repository.
	Rests() error
}

// Admin is the login of Agenity at the server.
type Admin struct{ Address, User, Password string }

// In is what a server gets from Agenity.
type In struct {
	State   string                   // the folder in which it makes one for itself
	Outside func(path string) string // a path as the computer has it, where Agenity runs in a container
	Network func() []string          // the arguments of `run` that lay a container into the network of the agents
	Begins  func()                   // it is started, or has ended and starts again, and does not answer yet
	Went    func(error) error        // how each start went, also one that it did by itself. It puts the error into words
}

// ErrStarts is a server that runs and has not answered yet, in words for the person.
var ErrStarts = errors.New("The built-in Git server is still starting. After an update this can take some minutes. Try again then.")

// ErrNone says that there is no such repository.
var ErrNone = errors.New("there is no such repository")

// Lacks are the repositories whose login could not be made or ended, each with why. All the others have what they shall have.
type Lacks struct{ Why error }

func (l Lacks) Error() string { return l.Why.Error() }

// servers are those that the image has.
var servers builtin.Tools[func(In) Server]

// Bring adds one. file is the connector.yaml of its connector. Each Agenity gets one of its own from begin.
func Bring(file []byte, begin func(In) Server) { servers.Register(file, begin) }

// Has says whether the image has the server of this connector.
func Has(connector string) bool { return servers.Has(connector) }

// Brought is a server with its connector.
type Brought struct {
	Server
	ID, Name string
}

// Begin are all that there are, for one Agenity.
func Begin(in In) (all []Brought) {
	for _, id := range servers.IDs() {
		begin, _ := servers.Of(id)
		all = append(all, Brought{begin(in), id, servers.Name(id)})
	}
	return all
}
