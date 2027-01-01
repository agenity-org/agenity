package rights

import (
	"encoding/json"
	"errors"
	"slices"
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
	ChangeUsers        // who uses this Agenity: users, groups, roles, and what is given for everything
)

const (
	InProject      = SeeProject | ReadHistory | CommentProject | OrderWork | ChangeProject | ChangePeople
	InInstallation = SeeMachine | UseMachine | ChangeInstallation | OpenProject | ChangeUsers
	// Reading is what a look gives that somebody has opened.
	Reading = SeeProject | ReadHistory
	// Givable is what a role can have. What is on the machine is of all projects, so nobody gets that while several people use
	// this Agenity.
	Givable = (InProject | InInstallation) &^ SeeMachine
)

// needsToo is what one permission makes no sense without.
var needsToo = map[Can]Can{
	ReadHistory:    SeeProject,
	CommentProject: SeeProject | ReadHistory,
	OrderWork:      SeeProject | ReadHistory | CommentProject,
	ChangeProject:  SeeProject,
	ChangePeople:   SeeProject,
}

// names are the permissions as the page reads them, in the order of the bits.
var names = []string{"project.see", "history.read", "project.comment", "work.order", "project.change", "people.change",
	"machine.see", "machine.use", "installation.change", "project.open", "users.change"}

// canOf is what these names mean together, false when one of them is not known.
func canOf(all []string) (can Can, known bool) {
	for _, name := range all {
		i := slices.Index(names, name)
		if i < 0 {
			return 0, false
		}
		can |= 1 << i
	}
	return can, true
}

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

func (c *Can) UnmarshalJSON(b []byte) error {
	var all []string
	if err := json.Unmarshal(b, &all); err != nil {
		return err
	}
	can, known := canOf(all)
	if !known {
		return errors.New("one of these rights is not known")
	}
	*c = can
	return nil
}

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
