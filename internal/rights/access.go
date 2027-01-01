package rights

import (
	"context"
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
)

// access is all that is given besides the rows of the projects (docs/adr/0076): roles that persons have made, groups, and who has
// which role for what until when. A change makes a new one and leaves the old one as it is, so whoever has read from it can go on.
type access struct {
	roles   map[string]Role
	groups  map[string]Group
	grants  map[string]Grant
	signIns map[string]time.Time // by person, see persistence.AccessSignIn

	reach   map[string][]reach // what the grants give, by person: made from the others
	waiting map[string][]reach // and by the address of somebody who has not come yet
}

// reach is one grant as it counts for one person.
type reach struct {
	grant   string
	group   string // the group through which they have it
	role    string
	can     Can
	all     bool   // everything
	project string // or this project
	until   time.Time
}

// far is a time after all ends: what somebody has then, they have without an end.
var far = time.Date(9000, 1, 1, 0, 0, 0, 0, time.UTC)

func (r reach) lasts(at time.Time) bool { return r.until.IsZero() || at.Before(r.until) }

// unwritten is what holds here while the database may not have it, after a write that failed: whether such a one went through is not
// known. What is written next then carries all that holds, so nothing that the database has is left from before.
type unwritten struct {
	projects map[string]bool             // whose rows
	changes  []persistence.ProjectChange // that hold and stand in no history yet
	looks    map[string]time.Time        // by their ID, looks that have ended before their time, and when
}

func (g access) clone() access {
	return access{roles: maps.Clone(g.roles), groups: maps.Clone(g.groups), grants: maps.Clone(g.grants), signIns: maps.Clone(g.signIns)}
}

// withoutProject is a copy without what is given in one project.
func (g access) withoutProject(name string) access {
	is := g.clone()
	maps.DeleteFunc(is.grants, func(_ string, one Grant) bool { return one.Scope == ForProject && one.Project == name })
	return is
}

// hasSuch says whether somebody has the same role for the same already, for at least as long.
func (g access) hasSuch(is Grant) bool {
	for _, one := range g.grants {
		if one.Kind == is.Kind && one.Who == is.Who && one.Role == is.Role && one.Scope == is.Scope && one.Project == is.Project &&
			(one.Until.IsZero() || !is.Until.IsZero() && !one.Until.Before(is.Until)) {
			return true
		}
	}
	return false
}

// renamed is a copy in which one person has all that another one had.
func (g access) renamed(was, now string) access {
	is := g.clone()
	for id, one := range g.grants {
		if one.By == was {
			one.By = now
			is.grants[id] = one
		}
		if one.Kind != ToPerson || one.Who != was {
			continue
		}
		delete(is.grants, id)
		if one.Who = now; !is.hasSuch(one) {
			is.grants[id] = one
		}
	}
	for id, one := range g.groups {
		if i := one.at(was); i >= 0 {
			one.Members = slices.Clone(one.Members)
			if one.Members[i].Person = now; g.groups[id].has(now) {
				one.Members = slices.Delete(one.Members, i, i+1)
			}
			is.groups[id] = one
		}
	}
	if made, there := is.signIns[was]; there {
		delete(is.signIns, was)
		if made.After(is.signIns[now]) {
			is.signIns[now] = made
		}
	}
	return is
}

// counts makes reach and waiting from the rest. What somebody has given to a group does not count for themselves when they are in it:
// nobody gives themselves something, whatever comes first.
func (g *access) counts() {
	g.reach, g.waiting = map[string][]reach{}, map[string][]reach{}
	for _, id := range slices.Sorted(maps.Keys(g.grants)) {
		is := g.grants[id]
		one, known := g.reachOf(is)
		if !known {
			continue
		}
		switch is.Kind {
		case ToPerson:
			g.reach[is.Who] = append(g.reach[is.Who], one)
		case ToMail:
			g.waiting[is.Who] = append(g.waiting[is.Who], one)
		case ToGroup:
			for _, m := range g.groups[is.Who].Members {
				if m.Person != is.By {
					g.reach[m.Person] = append(g.reach[m.Person], one)
				}
			}
		}
	}
}

// reachOf is a grant as it counts for each who has it.
func (g access) reachOf(is Grant) (one reach, known bool) {
	role, known := g.role(is.Role)
	one = reach{grant: is.ID, role: is.Role, can: role.Can, all: is.Scope == ForAll, project: is.Project, until: is.Until}
	if is.Kind == ToGroup {
		one.group = is.Who
	}
	return one, known
}

func (g access) role(id string) (Role, bool) {
	if set, known := Named(id); known {
		return builtIn(set), true
	}
	is, known := g.roles[id]
	return is, known
}

// readAccess reads it from the database. What is not known is refused, as in Open.
func readAccess(all persistence.Access) (access, error) {
	g := access{roles: map[string]Role{}, groups: map[string]Group{}, grants: map[string]Grant{}, signIns: map[string]time.Time{}}
	later := func(what, is string) error {
		return fmt.Errorf("%s %q is not known. A later version of Agenity may have written it", what, is)
	}
	for _, one := range all.Roles {
		can, known := canOf(strings.Fields(one.Can))
		if !known {
			return g, later("a permission of the role", one.Can)
		}
		g.roles[one.ID] = Role{ID: one.ID, Name: one.Name, Can: can, By: one.By, Since: one.Since}
	}
	for _, one := range all.Groups {
		if one.Source != GroupHere && one.Source != GroupSignIn {
			return g, later("the kind of a group", one.Source)
		}
		g.groups[one.ID] = Group{ID: one.ID, Name: one.Name, Source: one.Source, Issuer: one.Issuer, Sent: one.Sent, By: one.By, Since: one.Since}
	}
	for _, one := range all.Members {
		is, there := g.groups[one.Group]
		if !there {
			return g, later("the group of a member", one.Group)
		}
		is.Members = append(is.Members, Member{one.Person, one.By, one.Since})
		g.groups[one.Group] = is
	}
	for _, one := range all.Grants {
		is := Grant{ID: one.ID, Kind: one.Kind, Who: one.Who, Role: one.Role, Scope: one.Scope, Project: one.What, By: one.By, Since: one.Since, Until: one.Until}
		if _, known := g.role(is.Role); !known {
			return g, later("the role", is.Role)
		}
		if is.Kind != ToPerson && is.Kind != ToMail && is.Kind != ToGroup || is.Scope != ForAll && is.Scope != ForProject {
			return g, later("a right of a kind", is.Kind+" "+is.Scope)
		}
		g.grants[is.ID] = is
	}
	for _, one := range all.SignIns {
		g.signIns[one.Person] = one.Made
	}
	g.counts()
	return g, nil
}

// written is what the database has to write to come from was to now.
func written(was, now access) (is persistence.AccessChange) {
	for id, one := range now.roles {
		if old, there := was.roles[id]; !there || old != one {
			is.Now.Roles = append(is.Now.Roles, persistence.AccessRole{ID: id, Name: one.Name, Can: one.Can.String(), By: one.By, Since: one.Since})
		}
	}
	for id := range was.roles {
		if _, there := now.roles[id]; !there {
			is.Gone.Roles = append(is.Gone.Roles, persistence.AccessRole{ID: id})
		}
	}
	for id, one := range now.groups {
		old, there := was.groups[id]
		if !there || old.Name != one.Name || old.Sent != one.Sent {
			is.Now.Groups = append(is.Now.Groups, persistence.AccessGroup{ID: id, Name: one.Name, Source: one.Source, Issuer: one.Issuer, Sent: one.Sent, By: one.By, Since: one.Since})
		}
		for _, m := range one.Members {
			if !old.has(m.Person) {
				is.Now.Members = append(is.Now.Members, persistence.AccessMember{Group: id, Person: m.Person, By: m.By, Since: m.Since})
			}
		}
	}
	for id, one := range was.groups {
		now, there := now.groups[id]
		if !there {
			is.Gone.Groups = append(is.Gone.Groups, persistence.AccessGroup{ID: id})
		}
		for _, m := range one.Members {
			if !now.has(m.Person) {
				is.Gone.Members = append(is.Gone.Members, persistence.AccessMember{Group: id, Person: m.Person})
			}
		}
	}
	for id, one := range now.grants {
		if old, there := was.grants[id]; !there || old != one {
			is.Now.Grants = append(is.Now.Grants, persistence.AccessGrant{ID: id, Kind: one.Kind, Who: one.Who, Role: one.Role, Scope: one.Scope, What: one.Project, By: one.By, Since: one.Since, Until: one.Until})
		}
	}
	for id := range was.grants {
		if _, there := now.grants[id]; !there {
			is.Gone.Grants = append(is.Gone.Grants, persistence.AccessGrant{ID: id})
		}
	}
	for person, made := range now.signIns {
		if old, there := was.signIns[person]; !there || !old.Equal(made) {
			is.Now.SignIns = append(is.Now.SignIns, persistence.AccessSignIn{Person: person, Made: made})
		}
	}
	for person := range was.signIns {
		if _, there := now.signIns[person]; !there {
			is.Gone.SignIns = append(is.Gone.SignIns, persistence.AccessSignIn{Person: person})
		}
	}
	return is
}

// changesOf are the same changes for whoever reads later who changed what: whom it is about, in which project, from what, to what.
func changesOf(was, now access, by, why string) (all []persistence.ProjectChange) {
	at := time.Now().UTC()
	change := func(project, kind, who, from, to string) {
		if from != to {
			all = append(all, persistence.ProjectChange{ID: uuid.NewString(), Project: project, Kind: kind, Who: who, Was: from, Now: to, By: by, Why: why, At: at})
		}
	}
	each := func(ids ...[]string) []string {
		return slices.Compact(slices.Sorted(slices.Values(slices.Concat(ids...))))
	}
	for _, id := range each(slices.Collect(maps.Keys(was.roles)), slices.Collect(maps.Keys(now.roles))) {
		change("", "role", id, was.roles[id].says(), now.roles[id].says())
	}
	for _, id := range each(slices.Collect(maps.Keys(was.groups)), slices.Collect(maps.Keys(now.groups))) {
		old, is := was.groups[id], now.groups[id]
		change("", "group", id, old.Name, is.Name)
		for _, m := range is.Members {
			if !old.has(m.Person) {
				change("", ToPerson, m.Person, "", "in the group "+is.Name)
			}
		}
		for _, m := range old.Members {
			if !is.has(m.Person) {
				change("", ToPerson, m.Person, "in the group "+old.Name, "")
			}
		}
	}
	for _, id := range each(slices.Collect(maps.Keys(was.grants)), slices.Collect(maps.Keys(now.grants))) {
		old, had := was.grants[id]
		is, has := now.grants[id]
		switch {
		case had && has && old.Project == is.Project:
			change(is.Project, is.Kind, is.Who, was.saysGrant(old), now.saysGrant(is))
		default:
			if had {
				change(old.Project, old.Kind, old.Who, was.saysGrant(old), "")
			}
			if has {
				change(is.Project, is.Kind, is.Who, "", now.saysGrant(is))
			}
		}
	}
	return all
}

func (g access) saysGrant(is Grant) string {
	role, _ := g.role(is.Role)
	if is.Until.IsZero() {
		return role.Name
	}
	return role.Name + " until " + is.Until.UTC().Format("2006-01-02 15:04")
}

// ─── what somebody may ───────────────────────────────────────────

// canLocked is what a person has in a project at a time by all that is given, without a look that they have opened. A right for
// everything counts only in a project that is written down: a name that is none gives nobody anything. A stranger only reads where agents run
// beside Agenity, whatever they have: what one can change there, a text or a role, is what an agent goes by.
func (b *Book) canLocked(project, person string, at time.Time) Can {
	if person == Nobody || b.awayLocked(person) {
		return 0
	}
	can := b.givenLocked(project, b.setLocked(project, person).Can(), b.access.reach[person], at)
	if can&^Reading != 0 && b.startsNothingLocked(person, at) {
		can &= Reading
	}
	return can
}

// givenLocked adds to what somebody has by the rows of a project what they have there in other ways.
func (b *Book) givenLocked(project string, can Can, reach []reach, at time.Time) Can {
	_, known := b.in[project]
	for _, one := range reach {
		if (one.all && known || !one.all && one.project == project) && one.lasts(at) {
			can |= one.can & InProject
		}
	}
	return can
}

// hereLocked is what a person has in the installation. The first person has all that can be given there, and a stranger nothing where agents run
// beside Agenity: whoever may change users could make one of their own there who counts as let in.
func (b *Book) hereLocked(person string, at time.Time) (can Can) {
	switch {
	case person == Nobody, b.awayLocked(person):
		return 0
	case person == "":
		return Givable & InInstallation
	}
	for _, one := range b.access.reach[person] {
		if one.all && one.lasts(at) {
			can |= one.can & InInstallation
		}
	}
	if can != 0 && b.startsNothingLocked(person, at) {
		return 0
	}
	return can
}

// Here is what a person may do in the whole installation.
func (b *Book) Here(person string) Can {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.hereLocked(person, time.Now())
}

// awayLocked says whether somebody does not use this Agenity now: they were taken out, or are blocked.
func (b *Book) awayLocked(person string) bool { return b.isHere != nil && !b.isHere(person) }

func (b *Book) away(person string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.awayLocked(person)
}

// hereNow are those among the owners of a project who use this Agenity.
func (b *Book) hereNow(all []Who) []Who {
	return slices.DeleteFunc(owners(all), func(one Who) bool { return b.away(one.Person) })
}

// Lacks says what somebody wanted to give and does not have themselves.
type Lacks struct {
	Can Can
	In  []string // the projects in which they lack it, none for the installation
}

func (e *Lacks) Error() string {
	return "You can only give what you have yourself, and for no longer than you have it."
}

// mayGive says why somebody may not give these permissions for this, or nil: nobody gives a right that they do not have
// themselves, for no longer than they have it, and it takes the right to say who is in it. For everything they have it in every
// project that there is.
func (b *Book) mayGive(by string, what Can, give Grant, projects []string) error {
	at := far
	if !give.Until.IsZero() {
		at = give.Until.Add(-time.Nanosecond)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if give.Scope == ForProject {
		if lacks := (what&InProject | ChangePeople) &^ b.canLocked(give.Project, by, at); lacks != 0 {
			return &Lacks{lacks, []string{give.Project}}
		}
		return nil
	}
	if lacks := (what&InInstallation | ChangeUsers) &^ b.hereLocked(by, at); lacks != 0 {
		return &Lacks{Can: lacks}
	}
	is := &Lacks{}
	for _, project := range projects {
		if lacks := what & InProject &^ b.canLocked(project, by, at); lacks != 0 {
			is.Can, is.In = is.Can|lacks, append(is.In, project)
		}
	}
	if is.Can != 0 {
		return is
	}
	return nil
}

// MayGive is the same for a caller who changes the rows of a project, see If: these permissions there, without an end.
func (b *Book) MayGive(by string, what Can, project string) error {
	return b.mayGive(by, what, Grant{Scope: ForProject, Project: project}, nil)
}

// ─── how it changes ──────────────────────────────────────────────

// gives writes down what is given from now on, with the rows of projects that change with it, and then it holds. What takes
// something away holds in any case, and the caller calls after. The caller has b.change.
func (b *Book) gives(now access, projects map[string][]Who, by, why string, atOnce bool) error {
	now.forgets()
	now.counts()
	rows, changes := b.rowsOf(projects, by, why)
	changes = append(changes, changesOf(b.access, now, by, why)...)
	err := b.writes(now, rows, changes)
	if err != nil && !atOnce {
		b.misses(maps.Keys(projects), nil)
		return err
	}
	if err != nil {
		b.misses(maps.Keys(projects), changes)
	}
	b.mu.Lock()
	b.access = now
	b.holdsLocked(projects)
	b.mu.Unlock()
	b.nextEnd()
	return isKept(err)
}

// writes brings the database from what holds to now, with these rows, and with all that it may have missed before. The caller has b.change.
func (b *Book) writes(now access, rows map[string][]persistence.ProjectPerson, changes []persistence.ProjectChange) error {
	was, missed := b.access, b.unwritten
	if missed != nil {
		was, changes = access{}, slices.Concat(missed.changes, changes)
		b.mu.Lock()
		for project := range missed.projects {
			if _, there := rows[project]; !there {
				rows[project] = asRows(project, b.in[project])
			}
		}
		b.mu.Unlock()
	}
	is := written(was, now)
	is.Whole = missed != nil
	if err := b.repo.Put(context.Background(), rows, changes, is); err != nil || missed == nil {
		return err
	}
	b.unwritten = nil
	for id, at := range missed.looks {
		if b.repo.LooksEnd(context.Background(), []string{id}, at) != nil {
			b.misses(nil, nil)
			b.unwritten.looks[id] = at
		}
	}
	return nil
}

// againIn is how long it takes until what could not be written down is tried once more.
const againIn = time.Minute

// misses notes that a write has failed: the rows of these projects may not be in the database, and these changes do hold. The caller
// has b.change.
func (b *Book) misses(projects iter.Seq[string], changes []persistence.ProjectChange) {
	if b.unwritten == nil {
		b.unwritten = &unwritten{map[string]bool{}, nil, map[string]time.Time{}}
	}
	if projects != nil {
		for project := range projects {
			b.unwritten.projects[project] = true
		}
	}
	b.unwritten.changes = append(b.unwritten.changes, changes...)
	if b.again != nil {
		b.again.Stop()
	}
	b.again = time.AfterFunc(againIn, func() {
		b.change.Lock()
		defer b.change.Unlock()
		_ = b.catchesUp()
	})
}

// catchesUp writes down what could not be written down before. The caller has b.change.
func (b *Book) catchesUp() error {
	if b.unwritten == nil {
		return nil
	}
	err := b.writes(b.access, map[string][]persistence.ProjectPerson{}, nil)
	if err != nil {
		b.misses(nil, nil)
	}
	return err
}

// after is for whoever takes something away from persons, without a lock: what they have open ends, and whoever listens hears it.
func (b *Book) after(people []string) {
	if len(people) == 0 {
		return
	}
	b.Again()
	b.mu.Lock()
	lost := b.lost
	b.mu.Unlock()
	if lost == nil {
		return
	}
	for _, person := range people {
		lost(person)
	}
}

// less are those who have something in was that they do not have in now, or not as long.
func less(was, now access) (all []string) {
	for person, had := range was.reach {
		has := now.reach[person]
		if slices.ContainsFunc(had, func(old reach) bool {
			return !slices.ContainsFunc(has, func(is reach) bool {
				return is.can.Has(old.can) && is.all == old.all && is.project == old.project && (is.until.IsZero() || !old.until.IsZero() && !is.until.Before(old.until))
			})
		}) {
			all = append(all, person)
		}
	}
	slices.Sort(all)
	return all
}

// nextEnd sets the clock to the next time at which something ends by itself. The caller has b.change.
func (b *Book) nextEnd() {
	var next time.Time
	for _, one := range b.access.grants {
		if !one.Until.IsZero() && (next.IsZero() || one.Until.Before(next)) {
			next = one.Until
		}
	}
	if b.clock != nil {
		b.clock.Stop()
		b.clock = nil
	}
	if !next.IsZero() {
		b.clock = time.AfterFunc(max(0, time.Until(next)), b.end)
	}
}

// end takes away what is over. From its minute on it did not count any more: this ends what is open, and writes it down.
func (b *Book) end() {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	now := b.access.clone()
	for id, one := range now.grants {
		if !one.Until.IsZero() && !time.Now().Before(one.Until) {
			delete(now.grants, id)
		}
	}
	now.counts()
	lost = less(b.access, now)
	_ = b.gives(now, nil, Nobody, over, true) // it is over in any case, also after a restart
}
