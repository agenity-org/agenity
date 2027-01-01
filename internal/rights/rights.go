// Package rights knows who may do what in a project (docs/adr/0062).
//
// A project is known by its name, as in the runtime, and a person by their ID, "" for the first one. The book is asked
// before every call that names a project, so it answers from memory. Each change goes to the database first; what is
// taken away holds at once, also when it cannot be written down.
package rights

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
)

// Nobody is the ID of no person, as in the runtime.
const Nobody = "-"

// Who is one of the people of a project.
type Who struct {
	Person string    `json:"person"`         // "" is the first person
	Mail   string    `json:"mail,omitempty"` // of somebody who has not come yet
	May    Set       `json:"may"`
	By     string    `json:"by"` // who let them in, Nobody for whoever has begun it
	Since  time.Time `json:"since"`

	// Can is all that they have been given there, and Also what of it does not come from May: see People.
	Can  Can    `json:"can"`
	Also []Also `json:"also,omitempty"`
}

// Also is a role that somebody has in a project in another way than by being let into it with a built-in set.
type Also struct {
	Role  string    `json:"role"`
	Group string    `json:"group,omitempty"` // the name of the group through which they have it
	All   bool      `json:"all,omitempty"`   // it is for everything
	Until time.Time `json:"until,omitzero"`
}

func (w Who) kind() (kind, who string) {
	if w.Mail != "" {
		return persistence.ByMail, w.Mail
	}
	return persistence.ByPerson, w.Person
}

// Change is what somebody may in a project from a time on, and before it. Each change of the book is one, written down with it.
type Change struct {
	Person string    `json:"person"` // whom it is about
	Mail   string    `json:"mail,omitempty"`
	Group  string    `json:"group,omitempty"` // the name of a group, when it is about one
	Was    Set       `json:"was"`             // or the name of a role, with its end
	Now    Set       `json:"now"`
	By     string    `json:"by"`
	Why    string    `json:"why"` // one of the words below
	At     time.Time `json:"at"`
}

// Why the book has changed.
const (
	begun     = "begun"      // the project is new
	before    = "before"     // from a version without a book
	given     = "given"      // somebody has let them in, or changed what they may
	taken     = "taken"      // somebody has taken them out, or they left
	cameIn    = "came"       // the address they were asked in with is theirs
	ended     = "ended"      // the project is gone
	isAnother = "is another" // one person goes on under the ID of another one
	over      = "over"       // its time is up
	signedIn  = "signed in"  // their sign-in says in which groups they are
	sentIt    = "sent"       // the sign-in service has said so by itself
	turned    = "turned"     // it is another sign-in service than before
	left      = "left"       // somebody has taken them out of this Agenity
)

// Look is a look into a project by somebody who is not in it.
type Look struct {
	Person string    `json:"person"`
	Why    string    `json:"why"`
	At     time.Time `json:"at"`
	Until  time.Time `json:"until"`

	id string
}

var (
	// ErrTaken says no more than the caller may know: whose the name is, and whether the project is still there, is not theirs.
	ErrTaken = errors.New("This name cannot be used here. Choose another one.")
	// ErrLast keeps a project from being nobody's.
	ErrLast = errors.New("A project needs an owner. Make somebody else the owner first.")
	// ErrNotIn is for somebody who is not in the project.
	ErrNotIn = errors.New("They are not in this project (any more).")
	// ErrIn is for whoever wants to look into a project that they are in.
	ErrIn = errors.New("You are in this project.")
	// ErrNoLook is for whoever may not look into projects that they are not in.
	ErrNoLook = errors.New("You may not look into a project that you are not in.")
	// ErrNotKept says that what was taken away is away, and would be back after a restart that comes before it is written down.
	ErrNotKept = errors.New("This holds, but it cannot be written down now. Agenity tries it again every minute. If Agenity starts again before that, it holds no more.")
)

// Book is who is in which project.
type Book struct {
	// Before says whether something of a project of this name is left from a version that had no book. That is the first
	// person's, and so is the name. It is set before anybody asks.
	Before func(project string) bool
	repo   persistence.ProjectPeopleRepository
	// Limits says how long a look lasts. It is set before anybody asks too.
	Limits limits.Reads

	// change is held by whoever changes something, from the question whether they may to after mu. Whoever calls Again gives it
	// back first: a check can wait for a lock whose holder changes something too.
	change sync.Mutex

	mu      sync.Mutex
	in      map[string][]Who
	looks   map[string][]Look // those that are not over
	waiting map[string]int    // how many projects wait for an address
	access  access
	issuer  string // the sign-in service whose groups count, see Turns
	open    map[*open]struct{}
	isHere  func(person string) bool // see KnowsPeople
	awaited func(person string) bool // see Awaits
	lost    func(person string)      // see Tells

	byOpenDoor func(person string) bool // see Strangers, as the next one
	beside     func() bool

	// These belong to whoever has change.
	clock     *time.Timer // for the next end, see nextEnd
	unwritten *unwritten  // nil while the database has all that holds
	again     *time.Timer // for the next time that it is tried, see misses
}

type open struct {
	still func() bool
	end   context.CancelFunc
}

// Open reads the book. With an error nobody may serve: without the rows all projects would be the first person's.
func Open(ctx context.Context, repo persistence.ProjectPeopleRepository) (*Book, error) {
	b := &Book{repo: repo, in: map[string][]Who{}, looks: map[string][]Look{}, open: map[*open]struct{}{}}
	rows, err := repo.All(ctx)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		may, known := Named(row.May)
		if !known || row.Kind != persistence.ByPerson && row.Kind != persistence.ByMail {
			return nil, fmt.Errorf("%q for a %s in the project %q is not known. A later version of Agenity may have written it", row.May, row.Kind, row.Project)
		}
		one := Who{May: may, By: row.By, Since: row.Since}
		if one.Person = row.Who; row.Kind == persistence.ByMail {
			one.Person, one.Mail = "", row.Who
		}
		b.in[row.Project] = append(b.in[row.Project], one)
	}
	looks, err := repo.Looks(ctx, "", time.Now())
	if err != nil {
		return nil, err
	}
	for _, l := range looks {
		b.looks[l.Project] = append(b.looks[l.Project], Look{l.Person, l.Why, l.At, l.Until, l.ID})
		b.over(l.Until)
	}
	all, err := repo.Access(ctx)
	if err != nil {
		return nil, err
	}
	if b.access, err = readAccess(all); err != nil {
		return nil, err
	}
	b.countLocked()
	b.change.Lock()
	defer b.change.Unlock()
	b.nextEnd() // what was over while Agenity did not run ends now
	return b, nil
}

// KnowsPeople tells the book whom to ask whether a person uses this Agenity now: whoever does not has no right, and counts as
// no owner. isHere takes no lock whose holder asks the book. Without it all are here.
func (b *Book) KnowsPeople(isHere func(person string) bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.isHere = isHere
}

// Tells lets lost hear of everybody who may have less than before, after that holds and without a lock: also when an end has come.
func (b *Book) Tells(lost func(person string)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lost = lost
}

func (b *Book) countLocked() {
	b.waiting = map[string]int{}
	for _, all := range b.in {
		for _, one := range all {
			if one.Mail != "" {
				b.waiting[one.Mail]++
			}
		}
	}
}

// Of is what a person may do in a project. One that nobody has written down is the first person's. A look counts as long as they may
// open one.
func (b *Book) Of(project, person string) Can {
	b.mu.Lock()
	defer b.mu.Unlock()
	can := b.canLocked(project, person, time.Now())
	if can.Has(Reading) || len(b.looks[project]) == 0 || !b.hereLocked(person, time.Now()).Has(OpenProject) {
		return can
	}
	for _, l := range b.looks[project] {
		if l.Person == person && time.Now().Before(l.Until) {
			return can | Reading
		}
	}
	return can
}

// In is the same without a look that is open: what somebody was given there.
func (b *Book) In(project, person string) Can {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.canLocked(project, person, time.Now())
}

// Set is the built-in set with which somebody was let into it, for the page and for whoever changes it. They can have more in
// another way, so a check asks In or Of.
func (b *Book) Set(project, person string) Set {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.setLocked(project, person)
}

func (b *Book) setLocked(project, person string) Set {
	all, known := b.in[project]
	if !known {
		if person == "" {
			return Owns
		}
		return None
	}
	for _, one := range all {
		if one.Person == person && one.Mail == "" {
			return one.May
		}
	}
	return None
}

// rows are those who were let into a project with a built-in set.
func (b *Book) rows(project string) []Who {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.rowsLocked(project)
}

func (b *Book) rowsLocked(project string) []Who {
	if all, known := b.in[project]; known {
		return slices.Clone(all)
	}
	return []Who{{May: Owns, By: Nobody}}
}

// People are all who have a right in a project or were asked into it, in whatever way, whoever has most first. Somebody who was
// taken out of this Agenity can be among them.
func (b *Book) People(project string) []Who {
	b.mu.Lock()
	defer b.mu.Unlock()
	all, now := b.rowsLocked(project), time.Now()
	for i := range all {
		all[i].Can = all[i].May.Can()
	}
	_, known := b.in[project]
	also := func(person, mail string, reach []reach) {
		for _, one := range reach {
			if one.all && !known || !one.all && one.project != project || !one.lasts(now) || one.can&InProject == 0 {
				continue
			}
			i := at(all, person, mail)
			if i < 0 {
				grant := b.access.grants[one.grant]
				i, all = len(all), append(all, Who{Person: person, Mail: mail, By: grant.By, Since: grant.Since})
			}
			role, _ := b.access.role(one.role)
			all[i].Can |= one.can & InProject
			all[i].Also = append(all[i].Also, Also{role.Name, b.access.groups[one.group].Name, one.all, one.until})
		}
	}
	for person, reach := range b.access.reach {
		also(person, "", reach)
	}
	for mail, reach := range b.access.waiting {
		also("", mail, reach)
	}
	slices.SortFunc(all, func(a, c Who) int {
		return cmp.Or(cmp.Compare(len(c.Can.Names()), len(a.Can.Names())), a.Since.Compare(c.Since), strings.Compare(a.Person+a.Mail, c.Person+c.Mail))
	})
	return all
}

// Owners are the IDs of those who own a project: they say who is in it.
func (b *Book) Owners(project string) (all []string) {
	for _, one := range owners(b.People(project)) {
		all = append(all, one.Person)
	}
	return all
}

// Several says whether more than one person is in a project, or was asked into it.
func (b *Book) Several(project string) bool { return len(b.People(project)) > 1 }

// Known says whether somebody has written down whose a project of this name is or was.
func (b *Book) Known(project string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, known := b.in[project]
	return known
}

// former are the names that the book knows and none of these projects has. Such a one belongs to the last owners of its project, and with it
// what was said there, see Free: so it is something that somebody has, like a project.
func (b *Book) former(projects []string) (names []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for name := range b.in {
		if !slices.Contains(projects, name) {
			names = append(names, name)
		}
	}
	return names
}

// Free says whether this person can give a project this name, when there is none that has it. One under which somebody else
// had a project is refused: what was said in that one is still written down under it.
func (b *Book) Free(project, person string) error {
	switch known := b.Known(project); {
	case person == Nobody, known && !b.Set(project, person).Can().Has(ChangePeople):
		return ErrTaken
	case b.away(person):
		return ErrAway
	case !known && person != "" && b.Before != nil && b.Before(project):
		return ErrTaken
	}
	return nil
}

// If says in the step in which a change is written down whether it may be made: nothing else changes the book between the answer
// and the change. An error is the answer to whoever asks, and nothing changes. It takes no lock whose holder changes the book.
type If func() error

func asked(all []If) error {
	for _, may := range all {
		if err := may(); err != nil {
			return err
		}
	}
	return nil
}

// Begins makes a new project the one of a person, and of nobody else, see Free. A stranger begins none where agents run beside Agenity.
func (b *Book) Begins(project, person string) error {
	b.change.Lock()
	defer b.change.Unlock()
	if b.StartsNothing(person) {
		return ErrNotLetIn
	}
	if err := b.Free(project, person); err != nil {
		return err
	}
	return b.gives(b.access.withoutProject(project), map[string][]Who{project: {{Person: person, May: Owns, By: Nobody, Since: time.Now().UTC()}}}, person, begun, false)
}

// FromBefore lets those go on who had work in a project when a version without a book ran: it is the first person's, and
// they order work there. One that is written down already stays as it is.
func (b *Book) FromBefore(all map[string][]string) error {
	b.change.Lock()
	defer b.change.Unlock()
	now := map[string][]Who{}
	for project, people := range all {
		if b.Known(project) {
			continue
		}
		at := time.Now().UTC()
		now[project] = []Who{{May: Owns, By: Nobody, Since: at}}
		for _, person := range people {
			if person != "" && person != Nobody {
				now[project] = append(now[project], Who{Person: person, May: Orders, By: Nobody, Since: at})
			}
		}
	}
	return b.put(now, Nobody, before)
}

func owns(one Who) bool { return one.Mail == "" && one.May.Can().Has(ChangePeople) }

func owners(all []Who) []Who {
	return slices.DeleteFunc(slices.Clone(all), func(one Who) bool { return !owns(one) })
}

// Ends takes everybody out of a project that somebody has deleted, but its owners. The name stays theirs, see Free, and who
// looks into this one does not look into the next one of that name. The caller may hold what a check of While waits for.
func (b *Book) Ends(project, by string) error {
	b.change.Lock()
	defer b.change.Unlock()
	defer func() { go b.Again() }()
	return errors.Join(b.looksEnd(func(at string, _ Look) bool { return at == project }),
		b.gives(b.access.withoutProject(project), map[string][]Who{project: owners(b.rows(project))}, by, ended, true))
}

// Renamed gives a project another name, with all who are in it, or changes nothing. The old name stays with its owners, as
// that of one that is gone. The caller may hold what a check of While waits for.
func (b *Book) Renamed(was, now string) error {
	if was == now {
		return nil
	}
	b.change.Lock()
	defer b.change.Unlock()
	if err := b.catchesUp(); err != nil { // Rename works on the rows that the database has
		return err
	}
	if err := b.repo.Rename(context.Background(), was, now); err != nil {
		b.misses(slices.Values([]string{was, now}), nil)
		return err
	}
	b.mu.Lock()
	delete(b.in, now)
	if all, known := b.in[was]; known {
		b.in[now], b.in[was] = all, owners(all)
	}
	next := b.access.withoutProject(now)
	for id, one := range next.grants {
		if one.Scope == ForProject && one.Project == was {
			one.Project = now
			next.grants[id] = one
		}
	}
	next.counts()
	b.access = next
	b.looks[now] = b.looks[was]
	delete(b.looks, was)
	b.countLocked()
	b.mu.Unlock()
	go b.Again()
	return nil
}

// Let gives somebody a right in a project, in place of the one that they have.
func (b *Book) Let(project string, who Who, may ...If) error {
	who.Mail = Address(who.Mail)
	if who.May.Can() == 0 || who.Person == Nobody || who.Mail != "" && who.Person != "" {
		return errors.New("This is no right that somebody can have in a project.")
	}
	less := false
	defer func() {
		if less {
			b.Again()
		}
	}()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return err
	}
	if who.Mail == "" && b.away(who.Person) {
		return ErrAway
	}
	was := b.rows(project)
	all := without(was, who.Person, who.Mail)
	if err := b.stillOwned(map[string][]Who{project: append(all, who)}); err != nil {
		return err
	}
	who.Since = time.Now().UTC()
	if at := at(was, who.Person, who.Mail); at >= 0 {
		who.Since = was[at].Since
		if !who.May.Can().Has(was[at].May.Can()) { // what is taken away is away in any case
			less = true
			return b.putAtOnce(map[string][]Who{project: append(all, who)}, who.By, given)
		}
	}
	return b.put(map[string][]Who{project: append(all, who)}, who.By, given)
}

// LetGo takes somebody out of a project, or takes back that they were asked in. What they have open there ends.
func (b *Book) LetGo(project, person, mail, by string, may ...If) error {
	gone := false
	defer func() {
		if gone {
			b.Again()
		}
	}()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return err
	}
	mail = Address(mail)
	was := b.rows(project)
	if at(was, person, mail) < 0 {
		return ErrNotIn
	}
	all := without(was, person, mail)
	if err := b.stillOwned(map[string][]Who{project: all}); err != nil {
		return err
	}
	gone = true
	return b.putAtOnce(map[string][]Who{project: all}, by, taken)
}

// Look notes that somebody who is not in a project looks into it, and lets them do it for a while. Without a note there is
// no look.
func (b *Book) Look(project, person, why string) (Look, error) {
	now := time.Now().UTC()
	l := Look{person, why, now, now.Add(b.Limits.Long("", limits.LookLasts)), uuid.NewString()}
	b.change.Lock()
	defer b.change.Unlock()
	if b.In(project, person).Has(Reading) {
		return Look{}, ErrIn
	}
	if !b.Here(person).Has(OpenProject) {
		return Look{}, ErrNoLook
	}
	if err := b.repo.Look(context.Background(), persistence.ProjectLook{ID: l.id, Project: project, Person: person, Why: why, At: l.At, Until: l.Until}); err != nil {
		return Look{}, err
	}
	b.mu.Lock()
	b.looks[project] = append(slices.DeleteFunc(slices.Clone(b.looks[project]), func(l Look) bool { return !now.Before(l.Until) }), l)
	b.mu.Unlock()
	b.over(l.Until)
	return l, nil
}

// looksEnd ends looks before they are over. The caller has b.change, and calls Again.
func (b *Book) looksEnd(which func(project string, l Look) bool) error {
	var ids []string
	b.mu.Lock()
	for project, all := range b.looks {
		b.looks[project] = slices.DeleteFunc(slices.Clone(all), func(l Look) bool {
			ends := which(project, l)
			if ends {
				ids = append(ids, l.id)
			}
			return ends
		})
	}
	b.mu.Unlock()
	if len(ids) == 0 {
		return nil
	}
	at := time.Now().UTC()
	err := b.repo.LooksEnd(context.Background(), ids, at)
	if err != nil {
		b.misses(nil, nil)
		for _, id := range ids {
			b.unwritten.looks[id] = at
		}
	}
	return isKept(err)
}

// Looked are all looks into a project, the newest first.
func (b *Book) Looked(project string) ([]Look, error) {
	rows, err := b.repo.Looks(context.Background(), project, time.Time{})
	all := make([]Look, len(rows))
	for i, l := range rows {
		all[i] = Look{l.Person, l.Why, l.At, l.Until, l.ID}
	}
	return all, err
}

// Changes are the last ones in a project, the newest first.
func (b *Book) Changes(project string) ([]Change, error) {
	rows, err := b.repo.Changes(context.Background(), project, 200)
	all := make([]Change, len(rows))
	for i, c := range rows {
		all[i] = Change{Person: c.Who, Was: Set(c.Was), Now: Set(c.Now), By: c.By, Why: c.Why, At: c.At}
		switch c.Kind {
		case persistence.ByMail:
			all[i].Person, all[i].Mail = Nobody, c.Who
		case persistence.ByGroup:
			b.mu.Lock()
			all[i].Person, all[i].Group = Nobody, cmp.Or(b.access.groups[c.Who].Name, "a group that is gone")
			b.mu.Unlock()
		}
	}
	return all, err
}

func (b *Book) over(until time.Time) { time.AfterFunc(time.Until(until)+time.Millisecond, b.Again) }

// Came gives somebody the projects into which their address was asked. The sign-in has checked that it is theirs. What they have given to
// that address themselves ends here: nobody gives themselves something.
func (b *Book) Came(person, mail string) (into []string, err error) {
	if mail = Address(mail); mail == "" {
		return nil, nil
	}
	b.mu.Lock()
	waits := b.waiting[mail] > 0 || len(b.access.waiting[mail]) > 0
	b.mu.Unlock()
	if !waits {
		return nil, nil
	}
	b.change.Lock()
	defer b.change.Unlock()
	now := map[string][]Who{}
	b.mu.Lock()
	for project, all := range b.in {
		i := at(all, "", mail)
		if i < 0 {
			continue
		}
		is := all[i]
		is.Person, is.Mail = person, ""
		rest := without(all, "", mail)
		if j := at(rest, person, ""); is.By == person || j >= 0 && rest[j].May.Can().Has(is.May.Can()) {
			now[project] = rest
			continue
		}
		now[project] = append(without(rest, person, ""), is)
		into = append(into, project)
	}
	b.mu.Unlock()
	next := b.access.clone()
	for id, one := range next.grants {
		if one.Kind != ToMail || one.Who != mail {
			continue
		}
		delete(next.grants, id)
		if one.Kind, one.Who = ToPerson, person; one.By != person && !next.hasSuch(one) {
			next.grants[id] = one
			if one.Scope == ForProject && !slices.Contains(into, one.Project) {
				into = append(into, one.Project)
			}
		}
	}
	slices.Sort(into)
	return into, b.gives(next, now, person, cameIn, false)
}

// Becomes gives all that one ID has to another one, see people.Change. A look is no part of that: it was open to whoever this
// Agenity belonged to. The caller may hold what a check of While waits for.
func (b *Book) Becomes(was, now string) error {
	if was == now {
		return nil
	}
	b.change.Lock()
	defer b.change.Unlock()
	changed := map[string][]Who{}
	b.mu.Lock()
	for project, all := range b.in {
		if slices.ContainsFunc(all, func(one Who) bool { return one.By == was }) { // who has given something stays the one who has
			all = slices.Clone(all)
			for i := range all {
				if all[i].By == was {
					all[i].By = now
				}
			}
			changed[project] = all
		}
		i := at(all, was, "")
		if i < 0 {
			continue
		}
		is := all[i]
		is.Person = now
		rest := without(all, was, "")
		if j := at(rest, now, ""); j >= 0 {
			if rest[j].May.Can().Has(is.May.Can()) {
				is.May = rest[j].May
			}
			rest = without(rest, now, "")
		}
		changed[project] = append(rest, is)
	}
	b.mu.Unlock()
	defer func() { go b.Again() }()
	return errors.Join(b.looksEnd(func(_ string, l Look) bool { return l.Person == was }), b.gives(b.access.renamed(was, now), changed, now, isAnother, true))
}

// Address is how an address is compared.
func Address(mail string) string { return strings.ToLower(strings.TrimSpace(mail)) }

func at(all []Who, person, mail string) int {
	return slices.IndexFunc(all, func(one Who) bool { return one.Person == person && one.Mail == mail })
}

func without(all []Who, person, mail string) []Who {
	return slices.DeleteFunc(slices.Clone(all), func(one Who) bool { return one.Person == person && one.Mail == mail })
}

// put writes projects down, with who has changed them and why, and then they hold. The caller has b.change.
func (b *Book) put(projects map[string][]Who, by, why string) error {
	if len(projects) == 0 {
		return nil
	}
	return b.gives(b.access.clone(), projects, by, why, false)
}

// putAtOnce is put for what takes something away: it holds in any case. The caller calls Again.
func (b *Book) putAtOnce(projects map[string][]Who, by, why string) error {
	if len(projects) == 0 {
		return nil
	}
	return b.gives(b.access.clone(), projects, by, why, true)
}

func isKept(err error) error {
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rights] %v\n", err)
		return ErrNotKept
	}
	return nil
}

// rowsOf are these projects as the database has them, and what changes with that.
func (b *Book) rowsOf(projects map[string][]Who, by, why string) (rows map[string][]persistence.ProjectPerson, changes []persistence.ProjectChange) {
	rows, at := map[string][]persistence.ProjectPerson{}, time.Now().UTC()
	for project, all := range projects {
		b.mu.Lock()
		before := b.in[project]
		b.mu.Unlock()
		rows[project] = asRows(project, all)
		change := func(one Who, was, now Set) {
			if was != now {
				kind, who := one.kind()
				changes = append(changes, persistence.ProjectChange{ID: uuid.NewString(), Project: project, Kind: kind, Who: who, Was: string(was), Now: string(now), By: by, Why: why, At: at})
			}
		}
		for _, one := range all {
			change(one, setOf(before, one), one.May)
		}
		for _, one := range before {
			if setOf(all, one) == None {
				change(one, one.May, None)
			}
		}
	}
	return rows, changes
}

func asRows(project string, all []Who) []persistence.ProjectPerson {
	rows := make([]persistence.ProjectPerson, len(all))
	for i, one := range all {
		kind, who := one.kind()
		rows[i] = persistence.ProjectPerson{Project: project, Kind: kind, Who: who, May: string(one.May), By: one.By, Since: one.Since}
	}
	return rows
}

// setOf is what the person or the address of one has in a project with these people.
func setOf(all []Who, one Who) Set {
	if i := at(all, one.Person, one.Mail); i >= 0 {
		return all[i].May
	}
	return None
}

func (b *Book) holdsLocked(projects map[string][]Who) {
	for project, all := range projects {
		b.in[project] = all
	}
	b.countLocked()
}

// While ends the context it returns as soon as still says no. It is asked now, and after every change of who is in what.
func (b *Book) While(ctx context.Context, still func() bool) (_ context.Context, stop func()) {
	ctx, end := context.WithCancel(ctx)
	one := &open{still, end}
	b.mu.Lock()
	b.open[one] = struct{}{}
	b.mu.Unlock()
	if !still() { // it changed since the caller has asked
		end()
	}
	return ctx, func() {
		b.mu.Lock()
		delete(b.open, one)
		b.mu.Unlock()
		end()
	}
}

// Again ends what nobody may have open any more. Whoever moves an agent to another project calls it too, and holds no lock
// that still needs.
func (b *Book) Again() {
	b.mu.Lock()
	all := make([]*open, 0, len(b.open))
	for one := range b.open {
		all = append(all, one)
	}
	b.mu.Unlock()
	for _, one := range all {
		if !one.still() {
			one.end()
		}
	}
}
