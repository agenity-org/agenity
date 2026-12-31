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
	Was    Set       `json:"was"`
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
)

// Look is a look into a project by somebody who is not in it.
type Look struct {
	Person string    `json:"person"`
	Why    string    `json:"why"`
	At     time.Time `json:"at"`
	Until  time.Time `json:"until"`

	id string
}

// Lasts is how long such a look is open.
const Lasts = time.Hour

var (
	// ErrTaken says no more than the caller may know: whose the name is, and whether the project is still there, is not theirs.
	ErrTaken = errors.New("This name cannot be used here. Choose another one.")
	// ErrLast keeps a project from being nobody's.
	ErrLast = errors.New("A project needs an owner. Make somebody else the owner first.")
	// ErrNotIn is for somebody who is not in the project.
	ErrNotIn = errors.New("They are not in this project (any more).")
	// ErrIn is for whoever wants to look into a project that they are in.
	ErrIn = errors.New("You are in this project.")
	// ErrNotKept says that what was taken away is away, and would be back after a restart.
	ErrNotKept = errors.New("This holds, but only until Agenity starts again, because it cannot be written down now.")
)

// Book is who is in which project.
type Book struct {
	// Before says whether something of a project of this name is left from a version that had no book. That is the first
	// person's, and so is the name. It is set before anybody asks.
	Before func(project string) bool

	repo persistence.ProjectPeopleRepository

	// change is held by whoever changes something, from the question whether they may to after mu. Whoever calls Again gives it
	// back first: a check can wait for a lock whose holder changes something too.
	change sync.Mutex

	mu      sync.Mutex
	in      map[string][]Who
	looks   map[string][]Look // those that are not over
	waiting map[string]int    // how many projects wait for an address
	open    map[*open]struct{}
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
	b.countLocked()
	return b, nil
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

// Of is what a person may do in a project. One that nobody has written down is the first person's.
func (b *Book) Of(project, person string) Can {
	b.mu.Lock()
	defer b.mu.Unlock()
	if may := b.setLocked(project, person); may != None || person == Nobody {
		return may.Can()
	}
	for _, l := range b.looks[project] {
		if l.Person == person && time.Now().Before(l.Until) {
			return Reading
		}
	}
	return 0
}

// In is the same without a look that is open: what somebody has in it for good.
func (b *Book) In(project, person string) Can { return b.Set(project, person).Can() }

// Set is the name of that, for the page and for whoever changes it. A check asks In or Of.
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

// People are all who are in a project or were asked into it, the owners first.
func (b *Book) People(project string) []Who {
	b.mu.Lock()
	defer b.mu.Unlock()
	all, known := b.in[project]
	if !known {
		return []Who{{May: Owns, By: Nobody}}
	}
	return slices.SortedStableFunc(slices.Values(all), func(a, c Who) int {
		return cmp.Or(cmp.Compare(len(c.May.Can().Names()), len(a.May.Can().Names())), a.Since.Compare(c.Since))
	})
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

// Free says whether this person can give a project this name, when there is none that has it. One under which somebody else
// had a project is refused: what was said in that one is still written down under it.
func (b *Book) Free(project, person string) error {
	switch known := b.Known(project); {
	case person == Nobody, known && !b.In(project, person).Has(ChangePeople):
		return ErrTaken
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

// Begins makes a new project the one of a person, and of nobody else, see Free.
func (b *Book) Begins(project, person string) error {
	b.change.Lock()
	defer b.change.Unlock()
	if err := b.Free(project, person); err != nil {
		return err
	}
	return b.put(map[string][]Who{project: {{Person: person, May: Owns, By: Nobody, Since: time.Now().UTC()}}}, person, begun)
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
		b.putAtOnce(map[string][]Who{project: owners(b.People(project))}, by, ended))
}

// Renamed gives a project another name, with all who are in it, or changes nothing. The old name stays with its owners, as
// that of one that is gone. The caller may hold what a check of While waits for.
func (b *Book) Renamed(was, now string) error {
	if was == now {
		return nil
	}
	b.change.Lock()
	defer b.change.Unlock()
	if err := b.repo.Rename(context.Background(), was, now); err != nil {
		return err
	}
	b.mu.Lock()
	delete(b.in, now)
	if all, known := b.in[was]; known {
		b.in[now], b.in[was] = all, owners(all)
	}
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
	was := b.People(project)
	all := without(was, who.Person, who.Mail)
	if !who.May.Can().Has(ChangePeople) && !slices.ContainsFunc(all, owns) {
		return ErrLast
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
	was := b.People(project)
	if at(was, person, mail) < 0 {
		return ErrNotIn
	}
	all := without(was, person, mail)
	if !slices.ContainsFunc(all, owns) {
		return ErrLast
	}
	gone = true
	return b.putAtOnce(map[string][]Who{project: all}, by, taken)
}

// Look notes that somebody who is not in a project looks into it, and lets them do it for a while. Without a note there is
// no look.
func (b *Book) Look(project, person, why string) (Look, error) {
	now := time.Now().UTC()
	l := Look{person, why, now, now.Add(Lasts), uuid.NewString()}
	b.change.Lock()
	defer b.change.Unlock()
	if b.Set(project, person) != None {
		return Look{}, ErrIn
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
	return isKept(b.repo.LooksEnd(context.Background(), ids, time.Now().UTC()))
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
		if c.Kind == persistence.ByMail {
			all[i].Person, all[i].Mail = Nobody, c.Who
		}
	}
	return all, err
}

func (b *Book) over(until time.Time) { time.AfterFunc(time.Until(until)+time.Millisecond, b.Again) }

// Came gives somebody the projects into which their address was asked. The sign-in has checked that it is theirs.
func (b *Book) Came(person, mail string) (into []string, err error) {
	if mail = Address(mail); mail == "" {
		return nil, nil
	}
	b.mu.Lock()
	waits := b.waiting[mail] > 0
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
		if j := at(rest, person, ""); j >= 0 && rest[j].May.Can().Has(is.May.Can()) {
			now[project] = rest
			continue
		}
		now[project] = append(without(rest, person, ""), is)
		into = append(into, project)
	}
	b.mu.Unlock()
	slices.Sort(into)
	return into, b.put(now, person, cameIn)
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
	return errors.Join(b.looksEnd(func(_ string, l Look) bool { return l.Person == was }), b.putAtOnce(changed, now, isAnother))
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
	if err := b.write(projects, by, why); err != nil {
		return err
	}
	b.holds(projects)
	return nil
}

// putAtOnce is put for what takes something away: it holds in any case. The caller calls Again.
func (b *Book) putAtOnce(projects map[string][]Who, by, why string) error {
	if len(projects) == 0 {
		return nil
	}
	err := b.write(projects, by, why)
	b.holds(projects)
	return isKept(err)
}

func isKept(err error) error {
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rights] %v\n", err)
		return ErrNotKept
	}
	return nil
}

func (b *Book) write(projects map[string][]Who, by, why string) error {
	rows, changes, at := map[string][]persistence.ProjectPerson{}, []persistence.ProjectChange{}, time.Now().UTC()
	for project, all := range projects {
		b.mu.Lock()
		before := b.in[project]
		b.mu.Unlock()
		rows[project] = make([]persistence.ProjectPerson, len(all))
		change := func(one Who, was, now Set) {
			if was != now {
				kind, who := one.kind()
				changes = append(changes, persistence.ProjectChange{ID: uuid.NewString(), Project: project, Kind: kind, Who: who, Was: string(was), Now: string(now), By: by, Why: why, At: at})
			}
		}
		for i, one := range all {
			kind, who := one.kind()
			rows[project][i] = persistence.ProjectPerson{Project: project, Kind: kind, Who: who, May: string(one.May), By: one.By, Since: one.Since}
			change(one, setOf(before, one), one.May)
		}
		for _, one := range before {
			if setOf(all, one) == None {
				change(one, one.May, None)
			}
		}
	}
	return b.repo.Put(context.Background(), rows, changes)
}

// setOf is what the person or the address of one has in a project with these people.
func setOf(all []Who, one Who) Set {
	if i := at(all, one.Person, one.Mail); i >= 0 {
		return all[i].May
	}
	return None
}

func (b *Book) holds(projects map[string][]Who) {
	b.mu.Lock()
	defer b.mu.Unlock()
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
