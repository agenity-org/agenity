package rights

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
)

// To whom a role is given.
const (
	ToPerson = persistence.ByPerson // by their ID
	ToMail   = persistence.ByMail   // by the address of somebody who has not come yet
	ToGroup  = persistence.ByGroup  // by the ID of the group
)

// For what it is given. A label on projects would be a third one.
const (
	ForAll     = persistence.ScopeAll // every project, those that begin later too, and the installation
	ForProject = persistence.ScopeProject
)

// Grant is one role that somebody has for something.
type Grant struct {
	ID      string    `json:"id"`
	Kind    string    `json:"kind"`
	Who     string    `json:"who"`
	Role    string    `json:"role"`
	Scope   string    `json:"scope"`
	Project string    `json:"project,omitempty"`
	By      string    `json:"-"`
	Since   time.Time `json:"since"`
	Until   time.Time `json:"until,omitzero"` // from then on it does not count
}

// inRows says whether a grant is one of those that are a row of the project itself: a built-in set in one project for one
// person, without an end. Only such a row makes somebody an owner, so what ends or comes by a group never leaves a project without one.
func (g Grant) inRows() bool {
	_, set := Named(g.Role)
	return set && g.Scope == ForProject && g.Until.IsZero() && g.Kind != ToGroup
}

func (g Grant) asWho() Who {
	is := Who{Person: g.Who, May: Set(g.Role), By: g.By, Since: g.Since}
	if g.Kind == ToMail {
		is.Person, is.Mail = "", g.Who
	}
	return is
}

// ofRow is a row of a project as a grant. Its ID says nothing, and is the same as long as it is the same person and project.
func ofRow(project string, one Who) Grant {
	kind, who := one.kind()
	sum := sha256.Sum256([]byte(project + "\x00" + kind + "\x00" + who))
	return Grant{ID: "p-" + hex.EncodeToString(sum[:12]), Kind: kind, Who: who, Role: string(one.May), Scope: ForProject, Project: project, By: one.By, Since: one.Since}
}

const mostGrants = 5000

var (
	// ErrNoGrant is for a right that there is not.
	ErrNoGrant = errors.New("They do not have this right (any more).")
	// ErrHas is for a right that somebody has.
	ErrHas = errors.New("They have this there already. Change that one.")
	// ErrSelf keeps everybody from giving themselves something.
	ErrSelf = errors.New("Nobody gives themselves a right. Ask somebody else who may give it.")
	// ErrAway is for somebody who does not use this Agenity.
	ErrAway = errors.New("They do not use this Agenity (any more).")
)

// Grants are all that is given in these projects and for everything, the oldest first.
func (b *Book) Grants(projects []string) []Grant {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.grantsLocked(projects)
}

func (b *Book) grantsLocked(projects []string) (all []Grant) {
	for _, one := range b.access.grants {
		if one.Scope == ForAll || slices.Contains(projects, one.Project) {
			all = append(all, one)
		}
	}
	for _, project := range projects {
		rows, known := b.in[project]
		if !known {
			rows = []Who{{May: Owns, By: Nobody}}
		}
		for _, one := range rows {
			all = append(all, ofRow(project, one))
		}
	}
	slices.SortFunc(all, func(a, c Grant) int { return cmp.Or(a.Since.Compare(c.Since), strings.Compare(a.ID, c.ID)) })
	return all
}

// GrantOf is the one with this ID.
func (b *Book) GrantOf(id string, projects []string) (Grant, bool) {
	for _, one := range b.Grants(projects) {
		if one.ID == id {
			return one, true
		}
	}
	return Grant{}, false
}

// Gives gives a role to somebody for something, in place of an earlier one of theirs when instead is its ID. projects are those
// that there are. was is that earlier one.
func (b *Book) Gives(is Grant, instead string, projects []string, may ...If) (was, now Grant, err error) {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return was, is, err
	}
	if instead != "" {
		had, there := b.GrantOf(instead, projects)
		if !there {
			return was, is, ErrNoGrant
		}
		was, is.Kind, is.Who = had, had.Kind, had.Who
		if err := b.mayTake(is.By, was); err != nil {
			return was, is, err
		}
	}
	role, err := b.fits(&is, projects)
	if err != nil {
		return was, is, err
	}
	// What they have there already is not given to them, and whoever has given it stays the one who has.
	more, by, from := role.Can, is.By, is
	if instead != "" {
		from = was
	}
	if before, known := b.RoleOf(was.Role); instead != "" && known && was.Scope == is.Scope && was.Project == is.Project && (was.Until.IsZero() || !is.Until.IsZero() && !is.Until.After(was.Until)) {
		more &^= before.Can
	}
	if more == 0 {
		is.By = was.By
	} else if b.toSelf(from, by) {
		return was, is, ErrSelf
	} else if err := b.mayGive(by, more, is, projects); err != nil {
		return was, is, err
	}
	next, rows := b.access.clone(), map[string][]Who{}
	if instead != "" {
		b.takes(next, rows, was)
	}
	if is.ID, is.Since = was.ID, was.Since; instead == "" || was.inRows() {
		is.ID = "a-" + uuid.NewString()
	}
	if instead == "" {
		is.Since = time.Now().UTC()
	}
	if err := b.places(next, rows, &is); err != nil {
		return was, is, err
	}
	if err := b.stillOwned(rows); err != nil {
		return was, is, err
	}
	next.counts()
	if lost = less(b.access, next); len(rows) > 0 && is.Kind == ToPerson && instead != "" && !slices.Contains(lost, is.Who) {
		lost = append(lost, is.Who)
	}
	return was, is, b.gives(next, rows, by, given, len(lost) > 0)
}

// toSelf says whether more of this would be more for whoever gives it. What they have given to a group themselves does not count for them,
// see counts. The caller has b.change.
func (b *Book) toSelf(is Grant, by string) bool {
	return is.Kind == ToPerson && is.Who == by || is.Kind == ToGroup && is.By != by && b.access.groups[is.Who].has(by)
}

// TakesBack takes a role from somebody.
func (b *Book) TakesBack(id, by string, projects []string, may ...If) (was Grant, err error) {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return was, err
	}
	was, there := b.GrantOf(id, projects)
	if !there {
		return was, ErrNoGrant
	}
	if err := b.mayTake(by, was); err != nil {
		return was, err
	}
	next, rows := b.access.clone(), map[string][]Who{}
	b.takes(next, rows, was)
	if err := b.stillOwned(rows); err != nil {
		return was, err
	}
	next.counts()
	if lost = less(b.access, next); len(rows) > 0 && was.Kind == ToPerson && !slices.Contains(lost, was.Who) {
		lost = append(lost, was.Who)
	}
	return was, b.gives(next, rows, by, taken, true)
}

// fits completes what somebody wants to give, and says why it cannot be given.
func (b *Book) fits(is *Grant, projects []string) (Role, error) {
	role, known := b.RoleOf(is.Role)
	if !known {
		return role, ErrNoRole
	}
	switch is.Scope {
	case ForAll:
		is.Project = ""
	case ForProject:
		if !slices.Contains(projects, is.Project) {
			return role, errors.New("There is no such project.")
		}
		if role.Can&InProject == 0 {
			return role, fmt.Errorf("The role %s is about the whole Agenity and not about a project. Give it for everything.", role.Name)
		}
	default:
		return role, errors.New("Say for what this is: for everything, or for a project.")
	}
	switch is.Kind {
	case ToPerson:
		if is.Who == Nobody || b.gone(is.Who) {
			return role, ErrAway
		}
	case ToMail:
		if is.Who = Address(is.Who); !strings.Contains(is.Who, "@") {
			return role, errors.New("This is no address.")
		}
	case ToGroup:
		if _, there := b.access.groups[is.Who]; !there {
			return role, ErrNoGroup
		}
	default:
		return role, errors.New("Say who gets this: a user or a group.")
	}
	if is.Until = is.Until.UTC().Truncate(time.Second); is.Until.Unix() <= 0 {
		is.Until = time.Time{}
	} else if !time.Now().Before(is.Until) {
		return role, errors.New("This end is in the past.")
	}
	return role, nil
}

// mayTake says why somebody may not take this away, or nil. It takes the right to say who is in it, and for their own nothing.
func (b *Book) mayTake(by string, is Grant) error {
	if is.Kind == ToPerson && is.Who == by {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if is.Scope == ForProject {
		if b.canLocked(is.Project, by, time.Now()).Has(ChangePeople) {
			return nil
		}
		return &Lacks{ChangePeople, []string{is.Project}}
	}
	if b.hereLocked(by, time.Now()).Has(ChangeUsers) {
		return nil
	}
	return &Lacks{Can: ChangeUsers}
}

// rowsNow are the rows of a project as a step that is being made has them.
func (b *Book) rowsNow(rows map[string][]Who, project string) []Who {
	if all, there := rows[project]; there {
		return all
	}
	return b.rows(project)
}

func (b *Book) takes(next access, rows map[string][]Who, is Grant) {
	if !is.inRows() {
		delete(next.grants, is.ID)
		return
	}
	who := is.asWho()
	rows[is.Project] = without(b.rowsNow(rows, is.Project), who.Person, who.Mail)
}

// places puts a grant where it belongs: into the rows of its project, or to the others.
func (b *Book) places(next access, rows map[string][]Who, is *Grant) error {
	if is.inRows() {
		who := is.asWho()
		all := b.rowsNow(rows, is.Project)
		if i := at(all, who.Person, who.Mail); i >= 0 {
			if all[i].May.Can().Has(who.May.Can()) {
				return ErrHas
			}
			who.Since = all[i].Since
		}
		rows[is.Project] = append(without(all, who.Person, who.Mail), who)
		*is = ofRow(is.Project, who)
		return nil
	}
	for _, one := range next.grants {
		if one.ID != is.ID && one.Kind == is.Kind && one.Who == is.Who && one.Role == is.Role && one.Scope == is.Scope && one.Project == is.Project {
			return ErrHas
		}
	}
	if len(next.grants) >= mostGrants {
		return fmt.Errorf("There are %d rights already, and no more can be given.", mostGrants)
	}
	next.grants[is.ID] = *is
	return nil
}

// stillOwned keeps a project from losing its last owner who uses this Agenity.
func (b *Book) stillOwned(rows map[string][]Who) error {
	for project, now := range rows {
		if len(b.hereNow(now)) == 0 && (len(b.hereNow(b.rows(project))) > 0 || len(owners(now)) == 0) {
			return ErrLast
		}
	}
	return nil
}
