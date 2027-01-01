package rights

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
)

// Where a group comes from.
const (
	GroupHere   = persistence.GroupHere   // persons keep it here
	GroupSignIn = persistence.GroupSignIn // the sign-in says who is in it, and nobody changes that here
)

// Group is several persons who are given something together.
type Group struct {
	ID      string    `json:"id"`
	Name    string    `json:"name"`
	Source  string    `json:"source"`
	By      string    `json:"-"`
	Since   time.Time `json:"since"`
	Members []Member  `json:"members"`
}

// Member is a person in a group.
type Member struct {
	Person string    `json:"person"`
	By     string    `json:"-"`
	Since  time.Time `json:"since"`
}

func (g Group) at(person string) int {
	return slices.IndexFunc(g.Members, func(one Member) bool { return one.Person == person })
}

func (g Group) has(person string) bool { return g.at(person) >= 0 }

const (
	mostGroups   = 500 // of those kept here, and of those from the sign-in
	mostOfSignIn = 100 // groups of one person that the sign-in names
	mostLetters  = 200 // of the name of such a group
)

var (
	// ErrNoGroup is for a group that there is not.
	ErrNoGroup = errors.New("There is no such group (any more).")
	// ErrFromSignIn is for a group that nobody changes here.
	ErrFromSignIn = errors.New("Your sign-in says who is in this group and what it is called. Change it there. Here you say which role it has.")
)

// Groups are all that there are, by their name.
func (b *Book) Groups() []Group {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.SortedFunc(maps.Values(b.access.groups), func(a, c Group) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(c.Name)), strings.Compare(a.ID, c.ID))
	})
}

// GroupOf is the group with this ID.
func (b *Book) GroupOf(id string) (Group, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	is, there := b.access.groups[id]
	return is, there
}

// joins puts persons into a group as far as they are not in it.
func (b *Book) joins(is *Group, persons []string, by string) error {
	is.Members = slices.Clone(is.Members)
	for _, person := range persons {
		if person == Nobody || b.gone(person) {
			return ErrAway
		}
		if !is.has(person) {
			is.Members = append(is.Members, Member{person, by, time.Now().UTC()})
		}
	}
	return nil
}

// groupFits completes the name of a group that is kept here, and says why it cannot have it.
func (b *Book) groupFits(is *Group) (err error) {
	if is.Name, err = aName(is.Name); err != nil {
		return err
	}
	for _, one := range b.access.groups {
		if one.ID != is.ID && strings.EqualFold(one.Name, is.Name) {
			return fmt.Errorf("There is a group with the name %s already.", one.Name)
		}
	}
	return nil
}

// MakeGroup makes a group. It has no role yet, so nobody in it gets anything by this.
func (b *Book) MakeGroup(name string, members []string, by string, may ...If) (Group, error) {
	b.change.Lock()
	defer b.change.Unlock()
	is := Group{ID: "g-" + uuid.NewString(), Name: name, Source: GroupHere, By: by, Since: time.Now().UTC()}
	if err := asked(may); err != nil {
		return is, err
	}
	if err := b.groupFits(&is); err != nil {
		return is, err
	}
	if err := b.joins(&is, members, by); err != nil {
		return is, err
	}
	if b.access.manyGroups(GroupHere) {
		return is, fmt.Errorf("There are %d groups already. Remove one that nobody needs.", mostGroups)
	}
	now := b.access.clone()
	now.groups[is.ID] = is
	return is, b.gives(now, nil, by, given, false)
}

func (g access) manyGroups(source string) bool {
	many := 0
	for _, one := range g.groups {
		if one.Source == source {
			many++
		}
	}
	return many >= mostGroups
}

// ChangeGroup gives a group another name, puts persons in and takes others out. Whoever is put in gets all that the group has, so
// whoever does it must be able to give each of these, as if they gave it to that person, see mayGive. Nobody puts themselves into a group
// that has something from somebody else.
func (b *Book) ChangeGroup(id string, name *string, in, out []string, by string, projects []string, may ...If) (was, is Group, err error) {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return was, is, err
	}
	was, there := b.GroupOf(id)
	switch {
	case !there:
		return was, was, ErrNoGroup
	case was.Source != GroupHere:
		return was, was, ErrFromSignIn
	}
	if is = was; name != nil {
		is.Name = *name
		if err := b.groupFits(&is); err != nil {
			return was, was, err
		}
	}
	if err := b.joins(&is, in, by); err != nil {
		return was, was, err
	}
	if len(is.Members) > len(was.Members) {
		if err := b.mayPutInto(id, by, projects); err != nil {
			return was, was, err
		}
		if !was.has(by) && is.has(by) && slices.ContainsFunc(b.toGroup(id), func(one Grant) bool { return one.By != by }) {
			return was, was, ErrSelf
		}
	}
	is.Members = slices.DeleteFunc(is.Members, func(one Member) bool { return slices.Contains(out, one.Person) })
	now := b.access.clone()
	now.groups[id] = is
	now.counts()
	lost = less(b.access, now)
	return was, is, b.gives(now, nil, by, given, len(lost) > 0)
}

// EndGroup removes a group with all that it has. Who was in it keeps what they have otherwise.
func (b *Book) EndGroup(id, by string, may ...If) (was Group, err error) {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return was, err
	}
	was, there := b.GroupOf(id)
	switch {
	case !there:
		return was, ErrNoGroup
	case was.Source != GroupHere:
		return was, ErrFromSignIn
	}
	now := b.access.clone()
	delete(now.groups, id)
	maps.DeleteFunc(now.grants, func(_ string, one Grant) bool { return one.Kind == ToGroup && one.Who == id })
	now.counts()
	lost = less(b.access, now)
	return was, b.gives(now, nil, by, taken, len(lost) > 0)
}

// SignedIn takes over in which groups somebody is, as their sign-in has said it at a time. Only a checked sign-in may be handed in
// here. What an earlier one said counts no more: whoever still shows that one changes nothing, so the time of the newest is written
// down also when it has changed nothing. One that says nothing about groups puts them in none. Who does not use this Agenity is put
// into none. changed says whether they are in other groups now than before.
//
// It holds also when it cannot be written down: the next sign-in says it again.
func (b *Book) SignedIn(person string, names []string, made time.Time) (changed bool, err error) {
	if person == Nobody || b.heard(person, made) {
		return false, nil
	}
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	if b.heard(person, made) || b.away(person) {
		return false, nil
	}
	names = namesOfSignIn(names)
	now, at := b.access.clone(), time.Now().UTC()
	for id, one := range now.groups {
		if one.Source != GroupSignIn {
			continue
		}
		i, named := one.at(person), slices.Index(names, one.Name)
		if named >= 0 {
			names = slices.Delete(names, named, named+1)
		}
		switch {
		case i < 0 && named >= 0:
			one.Members = append(slices.Clone(one.Members), Member{person, Nobody, at})
		case i >= 0 && named < 0:
			one.Members = slices.Delete(slices.Clone(one.Members), i, i+1)
		default:
			continue
		}
		now.groups[id], changed = one, true
	}
	for _, name := range names { // those that nobody was in before
		if now.manyGroups(GroupSignIn) {
			break
		}
		id := "g-" + uuid.NewString()
		now.groups[id], changed = Group{ID: id, Name: name, Source: GroupSignIn, By: Nobody, Since: at, Members: []Member{{person, Nobody, at}}}, true
	}
	now.signIns[person] = made.UTC()
	now.counts()
	lost = less(b.access, now)
	return changed, b.gives(now, nil, Nobody, signedIn, true)
}

// heard says whether a sign-in of then says nothing new.
func (b *Book) heard(person string, made time.Time) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !made.After(b.access.signIns[person])
}

// namesOfSignIn are the groups that a sign-in names, as far as they can be names. They are compared letter for letter.
func namesOfSignIn(all []string) (names []string) {
	for _, name := range all {
		if strings.TrimSpace(name) == "" || len([]rune(name)) > mostLetters || strings.ContainsFunc(name, unicode.IsControl) || slices.Contains(names, name) {
			continue
		}
		if names = append(names, name); len(names) == mostOfSignIn {
			break
		}
	}
	return names
}

// forgets takes out the groups of the sign-in that nobody is in and that have no role: nobody can remove them by hand.
func (g access) forgets() {
	has := map[string]bool{}
	for _, one := range g.grants {
		if one.Kind == ToGroup {
			has[one.Who] = true
		}
	}
	maps.DeleteFunc(g.groups, func(id string, one Group) bool { return one.Source == GroupSignIn && len(one.Members) == 0 && !has[id] })
}
