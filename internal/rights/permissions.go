package rights

import (
	"encoding/json"
	"strings"
)

// Can is a permission, a verb on a kind of thing, or several of them. Somebody has them in a scope: in one project, or in the
// whole installation. Whoever checks asks for a permission, never for the set that somebody has or for who they are.
type Can uint32

const (
	// In a project.
	SeeProject     Can = 1 << iota // its tickets, its state and its people, and what happens there
	ReadHistory                    // what its agents say and do: conversations, terminals, what was said before
	CommentProject                 // writes into its talk, which gives no agent work
	OrderWork                      // gives work, which runs on what they have connected themselves
	ChangeProject                  // its name, its end, and what it shares with another Agenity
	ChangePeople                   // lets people in, and takes that away

	// In the installation.
	SeeMachine         // everything on this computer, whatever project it is of
	UseMachine         // names a folder or a file of this computer
	ChangeInstallation // what counts for all projects
	OpenProject        // looks into a project in which they are not, which its owners read
)

const (
	InProject      = SeeProject | ReadHistory | CommentProject | OrderWork | ChangeProject | ChangePeople
	InInstallation = SeeMachine | UseMachine | ChangeInstallation | OpenProject
	// Reading is what a look gives that somebody has opened.
	Reading = SeeProject | ReadHistory
)

// names are the permissions as the page reads them, in the order of the bits.
var names = []string{"project.see", "history.read", "project.comment", "work.order", "project.change", "people.change",
	"machine.see", "machine.use", "installation.change", "project.open"}

// Has says whether all that is needed is in it. To need nothing is a mistake, and nobody has it.
func (c Can) Has(needs Can) bool { return needs != 0 && c&needs == needs }

// Names are the words of what is in it.
func (c Can) Names() []string {
	all := []string{}
	for i, name := range names {
		if c.Has(1 << i) {
			all = append(all, name)
		}
	}
	return all
}

func (c Can) String() string { return strings.Join(c.Names(), " ") }

func (c Can) MarshalJSON() ([]byte, error) { return json.Marshal(c.Names()) }

// Set is a named set of permissions. The book gives somebody one in a project, and writes down its name.
type Set string

const (
	None   Set = ""
	Looks  Set = "looks"  // sees all of it, and comments
	Orders Set = "orders" // and gives work
	Owns   Set = "owns"   // and lets people in
)

// sets are those that are built in.
var sets = map[Set]Can{
	Looks:  SeeProject | ReadHistory | CommentProject,
	Orders: SeeProject | ReadHistory | CommentProject | OrderWork,
	Owns:   InProject,
}

// Can is what is in the set.
func (s Set) Can() Can { return sets[s] }

// Named is the set with this name, false when there is none.
func Named(name string) (Set, bool) {
	if _, known := sets[Set(name)]; !known {
		return None, false
	}
	return Set(name), true
}
