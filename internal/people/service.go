package people

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Where a sign-in service is connected (docs/adr/0084), somebody has a session of Agenity's own after they have signed in there.
// It counts only as long as the service says so: each time until a moment, and then not before the service was asked again. Who
// they are is the issuer and the name that it never gives to anybody else, as with a gate in front. An address decides in one case:
// it brings somebody together with whom a person here has prepared for it, and only when the issuer says that it has checked it.

var (
	// ErrUnknown: the service knows them, and here only those come in whom somebody has added.
	ErrUnknown = errors.New("Nobody has added you to this Agenity yet. Ask the person who runs it to add you with the address that you sign in with.")
	// ErrOther: somebody is joined with a sign-in, and brings another one of the same service.
	ErrOther = errors.New("You sign in with another account of this service already. Sign out there, and try it again with that one.")
	// ErrService: whoever signs in with the service gets no link.
	ErrService = errors.New("They sign in with the connected sign-in service, so there is no link for them.")
)

// Goes is until when a session of the service counts, and what it is asked with then.
type Goes struct {
	Issuer  string    `json:"issuer"`
	Subject string    `json:"subject"`
	Key     string    `json:"key,omitempty"` // under which the refresh token is kept, "" when the service gives none
	Until   time.Time `json:"until"`
	Asked   time.Time `json:"asked"` // when the service has said so
}

// Serviced is a session of the service, whether it counts now or not.
type Serviced struct {
	ID, Person string
	Goes
}

// Door says who may come in by the service.
type Door struct {
	Anybody bool // whom the service signs in. Else only those who are known here
}

// MarshalJSON writes the sessions of a service apart from the others. A version before knows only the others: it would take one of
// the service for one that counts for months, whatever the service says.
func (k kept) MarshalJSON() ([]byte, error) {
	type plain kept
	is := plain(k)
	is.Sessions, is.Serviced = nil, nil
	for _, s := range k.Sessions {
		if s.Goes != nil {
			is.Serviced = append(is.Serviced, s)
		} else {
			is.Sessions = append(is.Sessions, s)
		}
	}
	return json.Marshal(is)
}

func (k *kept) UnmarshalJSON(b []byte) error {
	type plain kept
	is := plain{}
	if err := json.Unmarshal(b, &is); err != nil {
		return err
	}
	is.Serviced = slices.DeleteFunc(is.Serviced, func(s *session) bool { return s == nil || s.Goes == nil })
	is.Sessions, is.Serviced = append(is.Sessions, is.Serviced...), nil
	*k = kept(is)
	return nil
}

// Uses says which service signs people in here from now on, "" for none. What was opened with another one ends.
func (p *People) Uses(issuer string) (err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.uses = &issuer
	old := func(s *session) bool { return s.Goes != nil && s.Goes.Issuer != issuer }
	if slices.ContainsFunc(p.kept.Sessions, old) {
		defer func() { err = p.saveLocked() }()
		p.dropsLocked(old)
	}
	for _, one := range p.kept.People {
		p.endsWithoutWayLocked(one)
	}
	return nil
}

// endsWithoutWayLocked ends what somebody has open by a phone, when they have no way in any more.
func (p *People) endsWithoutWayLocked(one *Person) {
	if p.uses != nil && p.wayLocked(one) == NoWay {
		p.visitEndsLocked(one.ID)
	}
}

// Due are the sessions of somebody with which the service can be asked, and it is time to ask it about each of them.
func (p *People) Due(person string) (all []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if s.Person == person && s.Goes != nil && s.Goes.Key != "" {
			goes := *s.Goes
			goes.Asked = time.Now().Add(-24 * time.Hour).UTC()
			s.Goes, all = &goes, append(all, s.ID)
		}
	}
	return all
}

// PhonesWait says that the service has said no to somebody at a time. When it has said yes to none of their sessions since, their phones
// do not count until it does.
func (p *People) PhonesWait(person string, since time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(person)
	if one == nil || p.wayLocked(one) != ByService || one.Checked.After(since) {
		return nil
	}
	one.Checked, one.checked = time.Time{}, time.Time{}
	p.visitEndsLocked(one.ID)
	return p.saveLocked()
}

// Forgets hears the keys of the sessions that are gone. It may not ask anything here.
func (p *People) Forgets(forgets func(key string)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.forgets = forgets
}

func (p *People) forgetsLocked(s *session) {
	if s.Goes != nil && s.Goes.Key != "" && p.forgets != nil {
		p.forgets(s.Goes.Key)
	}
}

// signsInLocked says whether somebody comes in by the service that is connected, also when it has sent them and they have not come yet.
func (p *People) signsInLocked(one *Person) bool {
	return one.Subject != "" && p.uses != nil && *p.uses == one.Issuer || one.Subject == "" && one.sentBy(p.usesNow())
}

// Way is how somebody comes in here.
type Way int

const (
	NoWay     Way = iota // they came by a service that is not the one of now, and have nothing else
	OwnWay               // by the link that they were given, or as the first person
	ByService            // by the service that is connected, and by nothing else
)

// ComesBy is how somebody comes in, by their ID. "" is the first person.
func (p *People) ComesBy(id string) Way {
	p.mu.Lock()
	defer p.mu.Unlock()
	if one := p.byIDLocked(cmp.Or(id, p.kept.First)); one != nil {
		return p.wayLocked(one)
	}
	return NoWay
}

func (p *People) wayLocked(one *Person) Way {
	switch {
	case one.ID == p.kept.First:
		return OwnWay
	case p.signsInLocked(one):
		return ByService
	case one.Subject == "" || slices.ContainsFunc(p.kept.Sessions, func(s *session) bool {
		return s.Goes == nil && s.Person == one.ID && time.Since(s.Seen) <= p.unused()
	}):
		return OwnWay
	}
	return NoWay
}

// SignsIn says whether somebody comes in by the service that is connected, by their ID.
func (p *People) SignsIn(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(id, p.kept.First))
	return one != nil && p.signsInLocked(one)
}

// hears takes over what the issuer says of somebody, and says whether that is something new.
func (o *Person) hears(is SignIn, now time.Time) (changed bool) {
	name, mail := clean(is.Name), strings.TrimSpace(is.Mail)
	if is.Made.IsZero() || is.Made.After(now) {
		is.Made = now
	}
	o.Checked = now
	if !is.Made.Before(o.MailAt) { // a page that was open before still brings what was so then
		was := *o
		o.Name, o.Mail, o.MailChecked, o.MailAt, o.Called = name, mail, is.MailIsTheirs, is.Made, is.Called
		o.fills()
		changed = o.Name != was.Name || o.Mail != was.Mail || o.MailChecked != was.MailChecked || o.Called != was.Called
	}
	return changed
}

func (p *People) atLocked(is SignIn) int {
	return slices.IndexFunc(p.kept.People, func(o *Person) bool { return o.Issuer == is.Issuer && o.Subject == is.Subject })
}

// full says whether nobody else can come in.
func (p *People) fullLocked() error {
	if p.hereLocked() >= mostPeople {
		return fmt.Errorf("There are %d people here, and there can be no more.", mostPeople)
	}
	return nil
}

// Comes is who has signed in with the service: somebody who is known by it, or whom it has sent, or whom a person here has prepared for the
// address that the issuer has checked, or somebody new when the door is open. Whoever is out here does not become somebody new. Nobody
// becomes the first person by coming.
func (p *People) Comes(is SignIn, door Door) (person string, err error) {
	person, err = p.comes(is, door)
	p.tell()
	return person, err
}

func (p *People) comes(is SignIn, door Door) (person string, err error) {
	if is.Issuer == "" || is.Subject == "" {
		return "", ErrNobody
	}
	now := time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.uses == nil || *p.uses != is.Issuer {
		return "", ErrNobody
	}
	if i := p.atLocked(is); i >= 0 {
		one := p.kept.People[i]
		p.sentAnewLocked(one, is)
		if one.outAt(now) {
			return "", one.whyOut()
		}
		one.hears(is, now)
		one.Seen, one.noted, one.checked = now, now, now
		return one.ID, p.saveLocked()
	}
	before, news := p.copyLocked(), len(p.news)
	one, also := p.sentForLocked(is), p.preparedLocked(is)
	if also == nil { // or somebody here has added them again since
		if err := p.stillOutLocked(is, now); err != nil {
			return "", err
		}
	}
	if one == nil {
		one, also = also, nil
	}
	if one == nil && !door.Anybody {
		return "", ErrUnknown
	}
	if one != nil && one.sentBy(is.Issuer) {
		if err := one.whySentOut(now); err != nil {
			return "", err
		}
	}
	if err := p.fullLocked(); err != nil && (one == nil || one.Sent != nil) {
		return "", err
	}
	if one == nil {
		one = &Person{ID: newID(), Since: now, Open: true}
		p.kept.People = append(p.kept.People, one)
	}
	if also != nil { // somebody here has prepared them too, and the service says that the address is theirs
		p.oneLocked(also, one)
	}
	one.Issuer, one.Subject, one.Out, one.Awaited, one.Since = is.Issuer, is.Subject, time.Time{}, false, now
	one.hears(is, now)
	one.Seen, one.noted, one.checked = now, now, now
	p.kept.Links = slices.DeleteFunc(slices.Clone(p.kept.Links), func(l *link) bool { return l.For == one.ID }) // whoever has one is not them
	if err := p.saveLocked(); err != nil {
		p.news = p.news[:news]
		p.goesBackLocked(before)
		return "", err
	}
	return one.ID, nil
}

// ByOpenDoor says whether somebody is here only because a sign-in service knows them, see Person.Open. Where there is such a service, it
// is so of somebody who is not known too.
func (p *People) ByOpenDoor(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(id, p.kept.First))
	if one == nil {
		return p.uses != nil
	}
	return one.Open && one.ID != p.kept.First
}

// goesBackLocked takes back a change that cannot be written down. What is open stays known, so that it can still be ended.
func (p *People) goesBackLocked(before kept) {
	for _, s := range before.Sessions {
		if i := slices.IndexFunc(p.kept.Sessions, func(o *session) bool { return o.ID == s.ID }); i >= 0 {
			s.over, s.end, s.noted = p.kept.Sessions[i].over, p.kept.Sessions[i].end, p.kept.Sessions[i].noted
		}
	}
	p.kept = before
}

// whySentOut is why somebody whom the service has sent does not come in the first time: they are off there, or somebody here has taken them
// out before they came.
func (o *Person) whySentOut(now time.Time) error {
	if !o.Off.IsZero() || !o.Awaited && o.outAt(now) {
		return o.whyOut()
	}
	return nil
}

// oneLocked makes two persons one: what other has is of one from now on.
func (p *People) oneLocked(other, one *Person) {
	p.kept.People = slices.DeleteFunc(slices.Clone(p.kept.People), func(o *Person) bool { return o == other })
	p.movesLocked(other.ID, one.ID)
	if p.kept.Now == nil {
		p.kept.Now = map[string]string{}
	}
	p.kept.Now[other.ID] = one.ID
	if one.Sent == nil {
		one.Sent = other.Sent
	}
	one.Open = one.Open && other.Open
	p.news = append(p.news, Change{Was: other.ID, Now: one.ID, Text: fmt.Sprintf("%s was here twice, and is one person now.", cmp.Or(one.Name, one.Mail, other.Name, one.ID))})
}

// preparedLocked is whom a person here has noted with this address and who has not come in yet, the one who was noted first.
func (p *People) preparedLocked(is SignIn) (has *Person) {
	mail := strings.TrimSpace(is.Mail)
	if !is.MailIsTheirs || mail == "" {
		return nil
	}
	for _, one := range p.kept.People {
		if one.Awaited && one.Subject == "" && !one.sentBy(is.Issuer) && strings.EqualFold(strings.TrimSpace(one.Mail), mail) && (has == nil || one.Since.Before(has.Since)) {
			has = one
		}
	}
	return has
}

// Says takes over what the service says anew about somebody whose sign-in goes on.
func (p *People) Says(person string, is SignIn) error {
	now := time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(person)
	switch {
	case one == nil || one.Issuer != is.Issuer || one.Subject != is.Subject:
		return ErrNobody
	case one.outAt(now):
		return one.whyOut()
	case one.hears(is, now) || now.Sub(one.checked) > noted:
		one.checked = now
		return p.saveLocked()
	}
	return nil
}

// Joins says that somebody who is here is the same as whoever signs in so at the service: they have shown both. When that one is here
// too, the two are one from now on, with all that either has. From then on they come in by the service, and by no link; the first
// person goes on by theirs too.
func (p *People) Joins(person string, is SignIn) error {
	err := p.joins(person, is)
	p.tell()
	return err
}

func (p *People) joins(person string, is SignIn) error {
	if is.Issuer == "" || is.Subject == "" {
		return ErrNobody
	}
	now := time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(person, p.kept.First))
	switch {
	case one == nil || one.Awaited:
		return ErrNobody
	case one.outAt(now):
		return one.whyOut()
	case one.Issuer == is.Issuer && one.Subject != "" && one.Subject != is.Subject && one.ID != p.kept.First: // they can always come in, and choose
		return ErrOther
	}
	before, was, news := p.copyLocked(), "", len(p.news)
	var other *Person
	if i := p.atLocked(is); i >= 0 {
		if other = p.kept.People[i]; other != one && other.outAt(now) { // whoever was taken out does not come back by another name
			return other.whyOut()
		}
	} else if other = p.sentForLocked(is); other != nil && other != one {
		if err := other.whySentOut(now); err != nil {
			return err
		}
	}
	if other != nil && other != one {
		if other.ID == p.kept.First {
			one, other = other, one
		}
		was = other.ID
		p.oneLocked(other, one)
	}
	one.Issuer, one.Subject = is.Issuer, is.Subject
	one.hears(is, now)
	one.Seen, one.noted, one.checked = now, now, now
	if err := p.saveLocked(); err != nil {
		p.news = p.news[:news]
		p.goesBackLocked(before)
		return err
	}
	if v, is := p.visits[was]; is { // what they have open began as the other one
		v.end()
		delete(p.visits, was)
	}
	first := one.ID == p.kept.First
	if !first {
		p.kept.Links = slices.DeleteFunc(slices.Clone(p.kept.Links), func(l *link) bool { return l.For == one.ID })
	}
	return p.endLocked(func(s *session) bool {
		return s.Person == one.ID && (s.Goes == nil && !first || s.Goes != nil && (s.Goes.Issuer != is.Issuer || s.Goes.Subject != is.Subject))
	})
}

// Begins makes a session for somebody who has signed in with the service. what is the browser.
func (p *People) Begins(person, what string, goes Goes) (token string, err error) {
	now := time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(person)
	switch {
	case one == nil || !p.signsInLocked(one) || one.Issuer != goes.Issuer || one.Subject != goes.Subject:
		return "", ErrNobody
	case one.outAt(now):
		return "", one.whyOut()
	}
	p.tidyLocked()
	token, sum := secret()
	before := p.kept.Sessions
	p.kept.Sessions = append(slices.Clone(before), &session{ID: newID(), Sum: sum, Person: one.ID, Since: now, Seen: now, What: what, noted: now, Goes: &goes})
	if err := p.saveLocked(); err != nil {
		p.kept.Sessions = before
		return "", err
	}
	return token, nil
}

// Serviced is the session of the service that somebody shows, also when its time is over.
func (p *People) Serviced(token string) (Serviced, bool) {
	sum := sumOf(token)
	return p.serviced(func(s *session) bool { return s.Sum == sum })
}

// ServicedBy is the same by its ID.
func (p *People) ServicedBy(id string) (Serviced, bool) {
	return p.serviced(func(s *session) bool { return s.ID == id })
}

func (p *People) serviced(which func(*session) bool) (Serviced, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if s.Goes != nil && which(s) {
			return Serviced{s.ID, s.Person, *s.Goes}, true
		}
	}
	return Serviced{}, false
}

// Keys are those of all sessions of the service.
func (p *People) Keys() (all []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if s.Goes != nil && s.Goes.Key != "" {
			all = append(all, s.Goes.Key)
		}
	}
	return all
}

// GoesOn notes that the service was asked and has said yes. It is false when the session has ended meanwhile.
func (p *People) GoesOn(id string, until time.Time) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if s.ID != id || s.Goes == nil {
			continue
		}
		goes, now := *s.Goes, time.Now().UTC()
		goes.Until, goes.Asked = until, now
		s.Goes = &goes
		if one := p.byIDLocked(s.Person); one != nil && one.Issuer == goes.Issuer && one.Subject == goes.Subject {
			one.Checked, one.checked = now, now
		}
		_ = p.saveLocked() // after a restart the service is asked again
		return true
	}
	return false
}

// lapses ends what somebody has open when the time has come until when the service has said that they are signed in, and nobody has
// asked it again.
func (p *People) lapses(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if s.ID != id || s.Goes == nil || s.end == nil {
			continue
		}
		if left := time.Until(s.Goes.Until); left > 0 {
			time.AfterFunc(left, func() { p.lapses(id) })
			return
		}
		if s.Goes.Key == "" { // there is nothing to ask with
			_ = p.endLocked(func(o *session) bool { return o == s })
			return
		}
		s.end()
		s.over, s.end = nil, nil
		return
	}
}
