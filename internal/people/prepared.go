package people

import (
	"cmp"
	"context"
	"errors"
	"strings"
	"time"
)

// Somebody can be noted before they come in, so that they find what was given to them (docs/adr/0076). Until they have used the link that
// was made for them they are nobody here.

var (
	// ErrAwaited is for what makes no sense before somebody has come in.
	ErrAwaited = errors.New("They have not come in yet, so there is nothing to block. Remove them instead.")
	// ErrCompany is for what a sign-in service says, the one of a gate or the one that is connected.
	ErrCompany = errors.New("The name and the address come from the sign-in service, and are changed there.")
)

// Directory is where the users of a company are kept. Nothing stands behind it yet: who signs in is known by their sign-in alone. A connector
// that can list them, or make one there, is one of these, and nothing else here has to know which service it is.
type Directory interface {
	// Find are at most so many whose name or address has this text in it, all of them for none.
	Find(ctx context.Context, text string, most int) ([]SignIn, error)
	// Create makes somebody there, who then signs in with this address.
	Create(ctx context.Context, name, mail string) (SignIn, error)
}

// IsAddress says whether a text can be the address of somebody.
func IsAddress(mail string) bool {
	before, after, _ := strings.Cut(mail, "@")
	return before != "" && after != "" && len(mail) <= 254 && !strings.ContainsAny(mail, " \t\r\n<>,;\"")
}

// described are a name and an address as somebody writes them for a person, "" for the address that they have not.
func (p *People) describedLocked(one *Person, name, mail *string) (Person, error) {
	is := *one
	if name != nil {
		if is.Name = clean(*name); is.Name == "" {
			return is, errors.New("A name needs at least one letter.")
		}
		if p.takenLocked(is.Name, one.ID) {
			return is, ErrName
		}
	}
	if mail != nil {
		if is.Mail = strings.TrimSpace(*mail); is.Mail != "" && !IsAddress(is.Mail) {
			return is, errors.New("This is no address.")
		}
		if is.Mail != one.Mail { // nobody has checked that this one is theirs
			is.MailChecked, is.MailAt = false, time.Time{}
		}
	}
	return is, nil
}

// Prepare notes somebody who will come in by a link of their own. They stand in the list as somebody who is out, also for a version before
// this one, and have no right until they use the link.
func (p *People) Prepare(name, mail string) (Person, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	one, err := p.describedLocked(&Person{ID: newID(), Since: now, Out: now, Awaited: true}, &name, &mail)
	switch {
	case err != nil:
		return Person{}, err
	case p.fullLocked() != nil:
		return Person{}, p.fullLocked()
	}
	before := p.kept.People
	p.kept.People = append(before[:len(before):len(before)], &one)
	if err := p.saveLocked(); err != nil {
		p.kept.People = before
		return Person{}, err
	}
	return one, nil
}

// Awaits says whether somebody was noted and has not come in yet.
func (p *People) Awaits(id string) bool {
	one, known := p.Get(id)
	return known && one.Awaited
}

// Describe gives somebody another name or address who comes in by a link. Neither decides who it is.
func (p *People) Describe(id string, name, mail *string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(id, p.kept.First))
	switch {
	case one == nil:
		return ErrNobody
	case one.Subject != "" && p.uses == nil || p.signsInLocked(one):
		return ErrCompany
	}
	is, err := p.describedLocked(one, name, mail)
	if err != nil {
		return err
	}
	before := *one
	*one = is
	if err := p.saveLocked(); err != nil {
		*one = before
		return err
	}
	return nil
}

// Alone says whether nobody but the first person has ever been here, so that there is nobody from whom something is kept.
func (p *People) Alone() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, one := range p.kept.People {
		if one.ID != p.kept.First && !one.Awaited {
			return false
		}
	}
	return true
}
