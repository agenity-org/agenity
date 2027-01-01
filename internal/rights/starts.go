package rights

import (
	"maps"
	"slices"
	"time"

	"github.com/google/uuid"
)

// What somebody is given before they have come, and what will come of it.

// Awaits tells the book whom to ask whether somebody was noted and has not come in yet. They can be given something, and have nothing of
// it until they are here, see KnowsPeople. Without it nobody is awaited.
func (b *Book) Awaits(awaited func(person string) bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.awaited = awaited
}

// gone says whether somebody can be given nothing: they are not here, and nobody waits for them.
func (b *Book) gone(person string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.awayLocked(person) && (b.awaited == nil || !b.awaited(person))
}

// Starts gives somebody all that they begin with, in one step or not at all: these roles, and a place in these groups. Each of them is
// asked for as if it was given alone. person is for the groups, Nobody for an address, which can be in none.
func (b *Book) Starts(person string, give []Grant, groups []string, by string, projects []string, may ...If) ([]Grant, error) {
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return nil, err
	}
	next, rows := b.access.clone(), map[string][]Who{}
	for i := range give {
		is := &give[i]
		role, err := b.fits(is, projects)
		if err != nil {
			return nil, err
		}
		if is.Kind == ToPerson && is.Who == by {
			return nil, ErrSelf
		}
		if err := b.mayGive(by, role.Can, *is, projects); err != nil {
			return nil, err
		}
		is.ID, is.By, is.Since = "a-"+uuid.NewString(), by, time.Now().UTC()
		if err := b.places(next, rows, is); err != nil {
			return nil, err
		}
	}
	for _, id := range groups {
		is, there := next.groups[id]
		switch {
		case !there:
			return nil, ErrNoGroup
		case is.Source != GroupHere:
			return nil, ErrFromSignIn
		}
		if err := b.joins(&is, []string{person}, by); err != nil {
			return nil, err
		}
		if err := b.mayPutInto(id, by, projects); err != nil {
			return nil, err
		}
		next.groups[id] = is
	}
	return give, b.gives(next, rows, by, given, false)
}

// mayPutInto says why somebody may not put another one into a group, or nil: that gives them all that the group has.
func (b *Book) mayPutInto(group, by string, projects []string) error {
	for _, one := range b.toGroup(group) {
		role, _ := b.RoleOf(one.Role)
		if err := b.mayGive(by, role.Can, one, projects); err != nil {
			return err
		}
	}
	return nil
}

// toGroup are the grants of a group. The caller has b.change or b.mu.
func (b *Book) toGroup(id string) (all []Grant) {
	for _, one := range b.access.grants {
		if one.Kind == ToGroup && one.Who == id {
			all = append(all, one)
		}
	}
	return all
}

// AsThem lets then do what makes somebody of whom something is kept here one who uses this Agenity: a way in for who has not come yet, which
// whoever holds it can go, the use of it, or that they are let in again. So whoever it goes back to must be able to give all that they have
// been given by now, the names of former projects too. The first person is free of that, as of every way in. Nothing is given to them
// meanwhile: then takes no lock of this book.
func (b *Book) AsThem(person, by string, projects []string, then func() error, may ...If) error {
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return err
	}
	if by != "" {
		for _, one := range b.Grants(slices.Concat(projects, b.former(projects))) {
			if one.Kind != ToPerson || one.Who != person {
				continue
			}
			role, _ := b.RoleOf(one.Role)
			if err := b.mayGive(by, role.Can, one, projects); err != nil {
				return err
			}
		}
		for id, one := range b.access.groups {
			if !one.has(person) {
				continue
			}
			if err := b.mayPutInto(id, by, projects); err != nil {
				return err
			}
		}
	}
	return then()
}

// Forgets takes all from an address whose owner has not come.
func (b *Book) Forgets(mail, by string, may ...If) (was []Grant, err error) {
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return nil, err
	}
	mail = Address(mail)
	b.mu.Lock()
	in := maps.Clone(b.in)
	b.mu.Unlock()
	next, rows := b.access.clone(), map[string][]Who{}
	for project, all := range in {
		if i := at(all, "", mail); i >= 0 {
			was, rows[project] = append(was, ofRow(project, all[i])), without(all, "", mail)
		}
	}
	for id, one := range next.grants {
		if one.Kind == ToMail && one.Who == mail {
			was = append(was, one)
			delete(next.grants, id)
		}
	}
	if mail == "" || len(was) == 0 {
		return nil, ErrAway
	}
	return was, b.gives(next, rows, by, taken, true)
}

// Comes is what a person, a group or an address has by all that is given to them: in the installation, and in each of these projects where
// they have something. Of somebody who is blocked or has not come yet it is what they have as soon as they are here. No check asks it.
func (b *Book) Comes(kind, who string, projects []string) (here Can, in map[string]Can) {
	b.mu.Lock()
	defer b.mu.Unlock()
	now, in := time.Now(), map[string]Can{}
	reach := b.access.reach[who]
	switch kind {
	case ToMail:
		reach = b.access.waiting[who]
	case ToGroup:
		reach = nil
		for _, one := range b.toGroup(who) {
			if is, known := b.access.reachOf(one); known {
				reach = append(reach, is)
			}
		}
	case ToPerson:
		if who == "" {
			here = Givable & InInstallation
		}
	}
	for _, one := range reach {
		if one.all && one.lasts(now) {
			here |= one.can & InInstallation
		}
	}
	for _, project := range projects {
		row := Can(0)
		for _, one := range b.rowsLocked(project) {
			if is, whose := one.kind(); is == kind && whose == who {
				row = one.May.Can()
			}
		}
		if can := b.givenLocked(project, row, reach, now); can != 0 {
			in[project] = can
		}
	}
	return here, in
}
