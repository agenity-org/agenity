package rights

import (
	"errors"
	"maps"
	"slices"
	"time"
)

// Who does more than read where agents run on the computer of Agenity itself (docs/adr/0084, 12).
//
// An agent without a container of its own is the same user as Agenity, and whoever gives it work can read what Agenity can. So where agents run
// like that, work is for those whom somebody here has let in: added, or given a link, or given a role, to them or to a group of theirs. Whoever
// is here only because a sign-in service knows them is a stranger until then. They read what they were given to read, and change nothing, wherever
// an agent would run: a text that an agent goes by, a right, a user is as good as an order (canLocked, hereLocked). What strangers give each
// other lets nobody in.

// ErrNotLetIn is for a stranger who wants to give work there.
var ErrNotLetIn = errors.New("Agents run on the computer of Agenity itself here. So you can begin or change something as soon as somebody here has given you a role. Ask the person whose Agenity this is.")

// Strangers tells the book whom to ask whether somebody is here only because a sign-in service knows them, and whether agents run on the
// computer of Agenity itself. Neither takes a lock whose holder asks the book. Without it nobody is a stranger.
func (b *Book) Strangers(byOpenDoor func(person string) bool, beside func() bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.byOpenDoor, b.beside = byOpenDoor, beside
}

// Stranger says whether nobody here has let this person in.
func (b *Book) Stranger(person string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.strangerLocked(person, time.Now())
}

// StartsNothing says whether this person gives no work here, and changes nothing: nobody has let them in, and agents run beside Agenity.
func (b *Book) StartsNothing(person string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.startsNothingLocked(person, time.Now())
}

// StrangerIn says whether somebody who is a stranger now has given work in a project, or would if they were let in. They give none. It is for
// what their agents have pushed, or push while they go on, which is checked later too: see Runtime.SomeAreContained. Nothing else asks it.
func (b *Book) StrangerIn(project string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	now, all := time.Now(), slices.Collect(maps.Keys(b.access.reach))
	for _, one := range b.rowsLocked(project) {
		if one.Mail == "" {
			all = append(all, one.Person)
		}
	}
	return slices.ContainsFunc(all, func(person string) bool {
		can := b.givenLocked(project, b.setLocked(project, person).Can(), b.access.reach[person], now)
		return can.Has(OrderWork) && b.strangerLocked(person, now)
	})
}

func (b *Book) startsNothingLocked(person string, at time.Time) bool {
	return b.beside != nil && b.beside() && b.strangerLocked(person, at)
}

func (b *Book) strangerLocked(person string, at time.Time) bool {
	return b.byOpenDoor != nil && !b.letInLocked(person, at, map[string]bool{})
}

// letInLocked says whether somebody here has let a person in who is let in themselves. asked are those who have been asked about already.
func (b *Book) letInLocked(person string, now time.Time, asked map[string]bool) bool {
	switch {
	case person == Nobody || asked[person]:
		return false
	case person == "" || !b.byOpenDoor(person):
		return true
	}
	asked[person] = true
	for _, one := range b.access.reach[person] {
		if one.lasts(now) && b.letInLocked(b.access.grants[one.grant].By, now, asked) {
			return true
		}
	}
	for _, rows := range b.in {
		if i := at(rows, person, ""); i >= 0 && b.letInLocked(rows[i].By, now, asked) {
			return true
		}
	}
	return false
}
