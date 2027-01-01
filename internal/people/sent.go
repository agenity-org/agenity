package people

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/scim"
)

// A sign-in service can say by itself who is there: it sends them, or it has a list of them (docs/adr/0084). They stand here before they
// have signed in, as somebody who has not come yet, so that they can be given something. What the service says decides who can come in by
// it and never what somebody may do here. The first person is never changed, blocked or taken out by it.

var (
	// ErrTaken: two at the service have the same name for signing in, or the same ID.
	ErrTaken = errors.New("Somebody else of this service has this name to sign in with, or this ID, already.")
	// ErrOff: who is off at the service is let in there, not here.
	ErrOff = errors.New("The sign-in service says that they are not active there. Let them in again there.")
)

// off is an ErrOut that the service has said.
type off struct{}

func (*off) Is(err error) bool { return err == ErrOut }

func (*off) Error() string {
	return "The sign-in service says that you are not active there any more. Ask whoever runs it."
}

func (o *Person) sentBy(at string) bool { return o.Sent != nil && at != "" && o.Sent.Issuer == at }

// mostSent are at most so many whom the service has sent and who have not come in yet.
const mostSent = 2000

// Sent is what the service has said of somebody by itself.
type Sent struct {
	Issuer string    `json:"issuer"`
	As     scim.User `json:"as"`
	Said   time.Time `json:"said"`
}

// Heard is what follows from it.
type Heard struct {
	Person  Person
	New     bool // nobody here knew them
	Changed bool // it is another name, address or state than before
	Gone    bool // they were here until now, and are not any more
	Back    bool // the service has let them in again
}

func (p *People) usesNow() string {
	if p.uses == nil {
		return ""
	}
	return *p.uses
}

// hereLocked is how many people there are without those whom the service has sent and who have not come in yet.
func (p *People) hereLocked() (n int) {
	for _, one := range p.kept.People {
		if !one.Awaited || one.Sent == nil {
			n++
		}
	}
	return n
}

// SentAs is somebody whom the service in use has sent, by their ID here.
func (p *People) SentAs(id string) (Person, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(id)
	if one == nil || !one.sentBy(p.usesNow()) {
		return Person{}, false
	}
	return one.asNow(), true
}

// AllSent are all of them, by when they came.
func (p *People) AllSent() (all []Person) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, one := range p.kept.People {
		if one.sentBy(p.usesNow()) {
			all = append(all, one.asNow())
		}
	}
	return all
}

// Sends takes over what the service says of somebody: of whoever has this ID here, or without one of somebody whom it has not sent before.
// Who that is decides the ID that they have there, or an address that the service has checked when they signed in.
func (p *People) Sends(id string, as scim.User) (Heard, error) {
	return p.sends(func(at string, now time.Time) (Heard, error) {
		if id == "" {
			return p.takesLocked(at, nil, as, now)
		}
		one := p.byIDLocked(id)
		if one == nil || !one.sentBy(at) {
			return Heard{}, ErrNobody
		}
		return p.takesLocked(at, one, as, now)
	})
}

// SendsNoMore takes over that somebody is not at the service any more.
func (p *People) SendsNoMore(id string) (Heard, error) {
	return p.sends(func(at string, now time.Time) (Heard, error) {
		one := p.byIDLocked(id)
		if one == nil || !one.sentBy(at) {
			return Heard{}, ErrNobody
		}
		return p.leavesLocked(one, now), nil
	})
}

// SendsAll takes over the whole list of the service, where External is the ID of each. Who was on it and is not any more has left. Somebody
// who cannot be taken over is left out, and the error says it; what has happened to the others stands beside it.
func (p *People) SendsAll(list []scim.User) (all []Heard, err error) {
	_, saved := p.sends(func(at string, now time.Time) (is Heard, _ error) {
		for _, one := range slices.Clone(p.kept.People) {
			if one.sentBy(at) && !slices.ContainsFunc(list, func(as scim.User) bool { return as.External != "" && as.External == one.Sent.As.External }) {
				all, is.Changed, is.Gone = append(all, p.leavesLocked(one, now)), true, true
			}
		}
		for _, as := range list {
			var was *Person
			if i := slices.IndexFunc(p.kept.People, func(o *Person) bool { return o.sentBy(at) && o.Sent.As.External == as.External }); i >= 0 {
				was = p.kept.People[i]
			}
			one, no := p.takesLocked(at, was, as, now)
			if no != nil {
				err = errors.Join(err, fmt.Errorf("%s: %w", as.UserName, no))
				continue
			}
			all, is.Changed, is.Gone = append(all, one), is.Changed || one.Changed, is.Gone || one.Gone
		}
		return is, nil
	})
	return all, errors.Join(saved, err)
}

// sends makes a change that the service has said, and writes it down when it is one. Who is out is out, also when that cannot be written
// down: then there is an error, the service says it again, and it is written with the next word of it.
func (p *People) sends(change func(at string, now time.Time) (Heard, error)) (Heard, error) {
	now := time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	at := p.usesNow()
	if at == "" {
		return Heard{}, ErrNobody
	}
	before := p.copyLocked()
	is, err := change(at, now)
	if err != nil || !is.Changed && !p.unsaved {
		return is, err
	}
	err = p.saveLocked()
	if p.unsaved = err != nil && (is.Gone || p.unsaved); err != nil && !p.unsaved {
		p.goesBackLocked(before)
		return Heard{}, err
	}
	return is, err
}

// takesLocked is the one place where what the service says of somebody by itself becomes what is so here. one is nil for somebody new to it.
func (p *People) takesLocked(at string, one *Person, as scim.User, now time.Time) (is Heard, err error) {
	if slices.ContainsFunc(p.kept.People, func(o *Person) bool {
		return o != one && o.sentBy(at) && (strings.EqualFold(o.Sent.As.UserName, as.UserName) || as.External != "" && o.Sent.As.External == as.External)
	}) {
		return is, ErrTaken
	}
	if one == nil {
		one = p.sameLocked(at, as)
	}
	if one == nil {
		if len(p.kept.People)-p.hereLocked() >= mostSent {
			return is, fmt.Errorf("The sign-in service has sent %d people who have not come in yet, and there can be no more.", mostSent)
		}
		one, is.New = &Person{ID: newID(), Since: now, Out: now, Awaited: true, Open: true}, true
		p.kept.People = append(p.kept.People, one)
	}
	is.Changed = one.Sent == nil || one.Sent.Issuer != at || !one.Sent.As.Same(as)
	if !is.Changed {
		is.Person = one.asNow()
		return is, nil
	}
	one.Sent = &Sent{Issuer: at, As: as, Said: now}
	if one.Subject == "" && (one.Awaited || !one.outHere(now)) { // whoever is out stays known as who they were then, see TakeOut
		one.Name, one.Mail = "", ""
	}
	one.fills()
	was := one.outAt(now)
	switch {
	case one.ID == p.kept.First:
	case as.Off && one.Off.IsZero():
		one.Off = now
		p.endsLocked(one)
	case !as.Off: // and whom somebody here has taken out or blocked stays so
		one.Off = time.Time{}
	}
	is.Gone, is.Back = !was && one.outAt(now), was && !one.outAt(now)
	is.Person = one.asNow()
	return is, nil
}

// leavesLocked is for somebody whom the service does not know any more. Whom somebody here has taken out before they came stays noted: when
// the service sends them again they are still out.
func (p *People) leavesLocked(one *Person, now time.Time) (is Heard) {
	is.Changed = true
	if one.ID != p.kept.First {
		if one.Awaited { // they have never come in, so nobody has ever heard of them
			p.kept.People = slices.DeleteFunc(slices.Clone(p.kept.People), func(o *Person) bool { return o == one })
		}
		one.Off, is.Gone = now, true
		p.endsLocked(one)
	}
	one.Sent = nil
	is.Person = one.asNow()
	return is
}

// endsLocked ends all that somebody has open.
func (p *People) endsLocked(one *Person) {
	p.goesLocked(one.ID)
	p.dropsLocked(func(s *session) bool { return s.Person == one.ID })
}

// sameLocked is who is meant by somebody whom the service sends and who has signed in with it before: by the ID that they have there, or by
// the address that it has checked. Who has left there is not meant by an address: it may belong to somebody else since. Only for whom
// somebody here has taken out before they signed in there the address is enough, so that they do not come back as somebody new.
func (p *People) sameLocked(at string, as scim.User) *Person {
	for _, one := range p.kept.People {
		if one.Issuer == at && !one.sentBy(at) && as.External != "" && (one.Subject == as.External || one.Called == as.External) {
			return one
		}
	}
	for _, one := range p.kept.People {
		means := one.Subject != "" && one.Off.IsZero() && one.MailChecked || one.outAsSent() && !one.Out.IsZero()
		if one.Issuer == at && !one.sentBy(at) && means && one.Mail != "" && strings.EqualFold(one.Mail, as.Mail()) {
			return one
		}
	}
	return nil
}

// neverCame says that they are known here only because a sign-in service has sent them once.
func (o *Person) neverCame() bool {
	return o.Subject == "" && o.Seen.IsZero() && (o.Sent != nil || o.Issuer != "")
}

// outAsNow notes who somebody is at the service that has sent them, when somebody here takes them out or blocks them before they have signed in
// there, also when they came by a link. They are out as that, whatever the service calls them afterwards.
func (o *Person) outAsNow() {
	if o.Sent == nil || o.Subject != "" {
		return
	}
	o.Issuer, o.Called = o.Sent.Issuer, o.Sent.As.External
	if mail := o.Sent.As.Mail(); IsAddress(mail) { // and not the one that they have given themselves here
		o.Mail, o.MailChecked = mail, false
	}
}

// outAsSent says that this was noted.
func (o *Person) outAsSent() bool { return o.Subject == "" && o.Issuer != "" }

// stillOutLocked is why somebody does not come in as somebody new: somebody here has taken out or blocked whoever had the address that is
// checked for them now, also when another service has checked it, or whom this service has sent before they signed in there. It can be another
// person with the address of somebody before: then whoever runs this Agenity lets them in.
func (p *People) stillOutLocked(is SignIn, now time.Time) error {
	mail := strings.TrimSpace(is.Mail)
	for _, one := range p.kept.People {
		byMail := is.MailIsTheirs && mail != "" && (one.MailChecked || one.outAsSent()) && strings.EqualFold(one.Mail, mail)
		byID := one.outAsSent() && one.Issuer == is.Issuer && one.Called != "" && (one.Called == is.Subject || one.Called == is.Called)
		if !one.Awaited && one.outHere(now) && (byMail || byID) {
			so := *one
			so.Off = time.Time{} // it is not the service that says it
			return so.whyOut()
		}
	}
	return nil
}

// sentAnewLocked is for somebody who had left the service, whom it has sent again since, and who signs in as the same as before: what was
// sent is about them then.
func (p *People) sentAnewLocked(one *Person, is SignIn) {
	if one.Off.IsZero() || one.Sent != nil {
		return
	}
	if anew := p.sentForLocked(is); anew != nil && anew.Awaited && anew.Off.IsZero() {
		p.oneLocked(anew, one)
		one.Off = time.Time{}
	}
}

// sentForLocked is whom the service has sent and who signs in for the first time: by the ID that they have there, or by the address when the
// issuer says now that it is theirs.
func (p *People) sentForLocked(is SignIn) *Person {
	for _, one := range p.kept.People {
		if one.Subject == "" && one.sentBy(is.Issuer) && one.Sent.As.External != "" && (one.Sent.As.External == is.Subject || one.Sent.As.External == is.Called) {
			return one
		}
	}
	mail := strings.TrimSpace(is.Mail)
	for _, one := range p.kept.People {
		if one.Subject == "" && one.sentBy(is.Issuer) && is.MailIsTheirs && mail != "" && strings.EqualFold(one.Sent.As.Mail(), mail) {
			return one
		}
	}
	return nil
}

// fills takes what the service has said by itself for what the sign-in leaves open.
func (o *Person) fills() {
	if o.Sent == nil {
		return
	}
	if o.Name == "" {
		o.Name = clean(o.Sent.As.Called())
	}
	if mail := o.Sent.As.Mail(); o.Mail == "" && IsAddress(mail) {
		o.Mail, o.MailChecked = mail, false
	}
}

// NoneSent forgets what the service has said by itself, when it does not do that any more. Who is off there is blocked here from then on,
// until somebody here lets them in. Who has not come in yet stays, and comes in as before.
func (p *People) NoneSent() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	before, some := p.copyLocked(), false
	for _, one := range p.kept.People {
		if one.Sent != nil && one.Subject != "" {
			if some = true; !one.Off.IsZero() {
				*one = one.asNow()
			}
			one.Sent, one.Off = nil, time.Time{}
		}
	}
	if !some {
		return nil
	}
	if err := p.saveLocked(); err != nil {
		p.goesBackLocked(before)
		return err
	}
	return nil
}
