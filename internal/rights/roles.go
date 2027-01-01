package rights

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Role is a named set of permissions that somebody can be given: one of the three that are built in, which nobody changes, or one
// that a person has made.
type Role struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Can     Can       `json:"can"`
	BuiltIn bool      `json:"built_in,omitempty"`
	By      string    `json:"-"`
	Since   time.Time `json:"since,omitzero"`
}

func (r Role) says() string {
	if r.ID == "" {
		return ""
	}
	return r.Name + ": " + r.Can.String()
}

var builtInNames = map[Set]string{Looks: "Viewer", Orders: "Builder", Owns: "Owner"}

func builtIn(set Set) Role {
	return Role{ID: string(set), Name: builtInNames[set], Can: set.Can(), BuiltIn: true}
}

const (
	mostRoles = 100
	mostName  = 60
)

var (
	// ErrNoRole is for a role that there is not.
	ErrNoRole = errors.New("There is no such role (any more).")
	// ErrBuiltIn is for a role that comes with Agenity.
	ErrBuiltIn = errors.New("This role comes with Agenity and stays as it is. Make a copy of it and change that.")
)

// NeedsToo says what a set of permissions lacks that one of them makes no sense without: whoever orders work reads what comes of it.
func NeedsToo(can Can) (lacks Can) {
	for one, too := range needsToo {
		if can.Has(one) {
			lacks |= too &^ can
		}
	}
	return lacks
}

// Permission is one that a role can have, for the page.
type Permission struct {
	ID    string `json:"id"`
	Here  bool   `json:"here,omitempty"` // it is about the installation, and counts only when the role is given for everything
	Needs Can    `json:"needs,omitempty"`
}

// Permissions are all that a role can have.
func Permissions() (all []Permission) {
	for i, name := range names {
		if one := Can(1 << i); Givable.Has(one) {
			all = append(all, Permission{name, InInstallation.Has(one), needsToo[one]})
		}
	}
	return all
}

// Roles are all that there are, the built-in ones first.
func (b *Book) Roles() []Role {
	b.mu.Lock()
	defer b.mu.Unlock()
	own := slices.SortedFunc(maps.Values(b.access.roles), func(a, c Role) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(c.Name)), strings.Compare(a.ID, c.ID))
	})
	return append([]Role{builtIn(Owns), builtIn(Orders), builtIn(Looks)}, own...)
}

// RoleOf is the role with this ID.
func (b *Book) RoleOf(id string) (Role, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.access.role(id)
}

// aName is how the name of a role or a group is written down.
func aName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	switch {
	case name == "":
		return "", errors.New("It needs a name.")
	case len([]rune(name)) > mostName:
		return "", fmt.Errorf("This name is too long. It can have %d letters.", mostName)
	case strings.ContainsFunc(name, func(r rune) bool { return r < ' ' || r == 0x7f }):
		return "", errors.New("This name has something in it that is no letter.")
	}
	return name, nil
}

// roleFits says why a role cannot be like this.
func (b *Book) roleFits(id, name string, can Can) error {
	if can == 0 {
		return errors.New("A role needs at least one right.")
	}
	if !Givable.Has(can) {
		return errors.New("A role cannot have this right.")
	}
	if lacks := NeedsToo(can); lacks != 0 {
		return fmt.Errorf("It needs %s too.", strings.Join(lacks.Names(), ", "))
	}
	for _, one := range b.Roles() {
		if one.ID != id && strings.EqualFold(one.Name, name) {
			return fmt.Errorf("There is a role with the name %s already.", one.Name)
		}
	}
	return nil
}

// MakeRole makes a role. It gives nobody anything, so it can have what its maker does not have: whoever gives it is asked then.
func (b *Book) MakeRole(name string, can Can, by string, may ...If) (Role, error) {
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return Role{}, err
	}
	name, err := aName(name)
	if err != nil {
		return Role{}, err
	}
	if err := b.roleFits("", name, can); err != nil {
		return Role{}, err
	}
	if len(b.access.roles) >= mostRoles {
		return Role{}, fmt.Errorf("There are %d roles already. Remove one that nobody has.", mostRoles)
	}
	is := Role{ID: "r-" + uuid.NewString(), Name: name, Can: can, By: by, Since: time.Now().UTC()}
	now := b.access.clone()
	now.roles[is.ID] = is
	return is, b.gives(now, nil, by, given, false)
}

// ChangeRole gives a role another name, or other rights, or both. They hold at once for all who have it. A right that comes in
// is given to each of them, so whoever ticks it has it themselves, there and for as long: see mayGive.
func (b *Book) ChangeRole(id string, name *string, can *Can, by string, projects []string, may ...If) (was Role, err error) {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return was, err
	}
	was, known := b.RoleOf(id)
	switch {
	case !known:
		return was, ErrNoRole
	case was.BuiltIn:
		return was, ErrBuiltIn
	}
	is := was
	if name != nil {
		if is.Name, err = aName(*name); err != nil {
			return was, err
		}
	}
	if can != nil {
		is.Can = *can
	}
	if err := b.roleFits(id, is.Name, is.Can); err != nil {
		return was, err
	}
	now := b.access.clone()
	now.roles[id] = is
	if more := is.Can &^ was.Can; more != 0 {
		for _, one := range now.grants {
			if one.Role != id {
				continue
			}
			if b.toSelf(one, by) {
				return was, ErrSelf
			}
			if err := b.mayGive(by, more, one, projects); err != nil {
				return was, err
			}
		}
	}
	now.counts()
	lost = less(b.access, now)
	return was, b.gives(now, nil, by, given, len(lost) > 0)
}

// having are the grants of a role.
func (b *Book) having(role string) (all []Grant) {
	for _, one := range b.access.grants {
		if one.Role == role {
			all = append(all, one)
		}
	}
	return all
}

// ErrStillHas is for a role that somebody has, when nobody has said which one they get.
var ErrStillHas = errors.New("Somebody still has this role. Choose which one they get in its place.")

// EndRole removes a role. Whoever has it gets another one in its place, in the same step.
func (b *Book) EndRole(id, instead, by string, projects []string, may ...If) (was Role, err error) {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return was, err
	}
	was, known := b.RoleOf(id)
	switch {
	case !known:
		return was, ErrNoRole
	case was.BuiltIn:
		return was, ErrBuiltIn
	}
	now, rows := b.access.clone(), map[string][]Who{}
	if all := b.having(id); len(all) > 0 {
		next, known := b.RoleOf(instead)
		if !known || instead == id {
			return was, ErrStillHas
		}
		for _, one := range all {
			if more := next.Can &^ was.Can; more != 0 {
				if b.toSelf(one, by) {
					return was, ErrSelf
				}
				if err := b.mayGive(by, more, one, projects); err != nil {
					return was, err
				}
			}
			delete(now.grants, one.ID)
			one.Role = instead
			if err := b.places(now, rows, &one); err != nil && !errors.Is(err, ErrHas) {
				return was, err
			}
		}
	}
	delete(now.roles, id)
	now.counts()
	lost = less(b.access, now)
	return was, b.gives(now, rows, by, taken, len(lost) > 0)
}
