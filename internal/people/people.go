// Package people is who uses this Agenity, and how each of them is known (docs/adr/0029).
//
// A person is an ID that Agenity has made up once. Behind it stands the way in: the sign-in of a
// company, by its issuer and the name that the issuer never gives to anybody else, or a session in
// a browser that came in by a link. A name and an address are shown, and never decide who it is.
//
// The first person is the one whose Agenity it was before there were others. All that says of
// nobody whose it is belongs to them.
//
// All of it lies in one file that no version before knows. So a version before neither lets the
// others in nor forgets whose a phone or a subscription is.
package people

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	file       = "people.json"
	linkLasts  = 24 * time.Hour
	unused     = 90 * 24 * time.Hour // a browser that did not come for so long has to come in anew
	noted      = time.Hour           // how exact "last seen" is after a restart
	mostLinks  = 20                  // that wait at the same time
	mostPeople = 500
	longest    = 60 // letters of a name
)

// What somebody can own. It stands in the file as it is here.
const (
	Phone        = "phone"
	Subscription = "subscription"
)

var (
	// ErrLink: a link that was used, has ended or was never made.
	ErrLink = errors.New("This link does not work any more. A link works once, and for one day. Ask for a new one.")
	// ErrOut: somebody whom the first person has taken out.
	ErrOut = errors.New("You were taken out of this Agenity. The person who runs it can let you in again.")
	// ErrNobody: there is no such person (any more).
	ErrNobody = errors.New("There is no such person here.")
	// ErrFirst: the first person cannot be taken out, for nobody could let them in again.
	ErrFirst = errors.New("This Agenity belongs to this person. They cannot be taken out.")
	// ErrName: somebody else has it.
	ErrName = errors.New("Somebody here has this name already. Take another one, so that everybody can tell you apart.")
	// ErrMany: more than anybody needs.
	ErrMany = fmt.Errorf("%d links wait already. Take one back that nobody needs.", mostLinks)
)

// Person is somebody who uses this Agenity.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`
	Mail string `json:"mail,omitempty"`
	// Issuer and Subject are who it is at the sign-in of a company, "" on the list of a PC.
	Issuer  string    `json:"issuer,omitempty"`
	Subject string    `json:"subject,omitempty"`
	Since   time.Time `json:"since,omitzero"`
	Seen    time.Time `json:"seen,omitzero"`
	Out     time.Time `json:"out,omitzero"` // since when they may not come in any more

	noted time.Time // Seen in the file
}

// SignIn is what the sign-in of a company says of somebody. Its signature was checked.
type SignIn struct {
	Issuer, Subject string
	Name, Mail      string
	MailIsTheirs    bool // the issuer has checked that
}

// Visit is a person who asks for something, and until when that holds.
type Visit struct {
	Person  string
	Session string          // "" when it is no session of the list
	Over    context.Context // it ends when they are taken out or sign out
}

// Link is one that waits for somebody.
type Link struct {
	ID    string    `json:"id"`
	For   string    `json:"for,omitempty"` // for one more browser of a person who is here already
	Until time.Time `json:"until"`
}

type link struct {
	Link
	Sum string `json:"sum"`
}

type session struct {
	ID     string    `json:"id"`
	Sum    string    `json:"sum"`
	Person string    `json:"person"`
	Since  time.Time `json:"since"`
	Seen   time.Time `json:"seen"`

	noted time.Time
	over  context.Context
	end   context.CancelFunc
}

// People are all of them.
type People struct {
	dir   string
	names string // who the first person is at the sign-in of the company, "" when nobody said it

	mu   sync.Mutex
	kept struct {
		First string `json:"first"`
		// Found is when somebody became the first person only because they were the first who
		// signed in. They are told until they have read it.
		Found    time.Time                    `json:"found,omitzero"`
		People   []*Person                    `json:"people"`
		Sessions []*session                   `json:"sessions,omitempty"`
		Links    []*link                      `json:"links,omitempty"`
		Owns     map[string]map[string]string `json:"owns,omitempty"` // what → which one → whose
	}
	visits map[string]visit // by the ID of the person
}

type visit struct {
	over context.Context
	end  context.CancelFunc
}

// Open reads who is known. names is who the first person is at the sign-in of the company: the name
// that the issuer has for them, or their address when the issuer has checked it. A file that cannot be read is an error, and the caller must not serve: with an
// empty list the next one who signs in would be the first person.
func Open(dir, names string) (*People, error) {
	p := &People{dir: dir, names: strings.TrimSpace(names), visits: map[string]visit{}}
	b, err := os.ReadFile(filepath.Join(dir, file))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		one := &Person{ID: newID(), Since: time.Now().UTC()}
		p.kept.First, p.kept.People = one.ID, []*Person{one}
		return p, p.saveLocked()
	case err != nil:
		return nil, err
	}
	if err := json.Unmarshal(b, &p.kept); err != nil {
		return nil, fmt.Errorf("the list of the people (%s) cannot be read: %w", file, err)
	}
	if p.byIDLocked(p.kept.First) == nil {
		return nil, fmt.Errorf("the list of the people (%s) does not say who the first person is", file)
	}
	for _, one := range p.kept.People {
		one.noted = one.Seen
	}
	for _, s := range p.kept.Sessions {
		s.noted = s.Seen
	}
	return p, nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b) // never fails
	return "p-" + hex.EncodeToString(b)
}

// secret is something that only its owner knows. The file has its sum alone.
func secret() (text, sum string) {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	text = base64.RawURLEncoding.EncodeToString(b)
	return text, sumOf(text)
}

func sumOf(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

func (p *People) byIDLocked(id string) *Person {
	for _, one := range p.kept.People {
		if one.ID == id {
			return one
		}
	}
	return nil
}

// First is the ID of the first person.
func (p *People) First() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.kept.First
}

// NamesFirst says whether the installation names the first person, and somebody else is it already.
func (p *People) NamesFirst() (differs bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(p.kept.First)
	return p.names != "" && one.Subject != "" && one.Subject != p.names && !strings.EqualFold(one.Mail, p.names)
}

// Several says whether more than one person is here. One who was taken out does not count.
func (p *People) Several() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, one := range p.kept.People {
		if one.Out.IsZero() {
			n++
		}
	}
	return n > 1
}

// Get is one of them, also one who was taken out. No ID is the first person.
func (p *People) Get(id string) (Person, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(id, p.kept.First))
	if one == nil {
		return Person{}, false
	}
	return *one, true
}

// NameOf is how the others see a person. Two with the same name are told apart by their address, or
// else by their ID: whoever takes the name of somebody else is not taken for them.
func (p *People) NameOf(id string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(id, p.kept.First))
	switch {
	case one == nil:
		return "Somebody who is not here any more"
	case one.Name == "" && one.ID == p.kept.First:
		return "The first person"
	case one.Name == "":
		return cmp.Or(one.Mail, one.ID)
	}
	if p.takenLocked(one.Name, one.ID) {
		return one.Name + " (" + cmp.Or(one.Mail, one.ID) + ")"
	}
	return one.Name
}

func (p *People) takenLocked(name, but string) bool {
	return slices.ContainsFunc(p.kept.People, func(o *Person) bool { return o.ID != but && strings.EqualFold(o.Name, name) })
}

// List are all of them, the first person first, then by when they came.
func (p *People) List() []Person {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := make([]Person, 0, len(p.kept.People))
	for _, one := range p.kept.People {
		all = append(all, *one)
	}
	first := p.kept.First
	slices.SortStableFunc(all, func(a, b Person) int {
		if (a.ID == first) != (b.ID == first) {
			if a.ID == first {
				return -1
			}
			return 1
		}
		return a.Since.Compare(b.Since)
	})
	return all
}

// ─── the way in of a PC: a link, then a session ──────────────────

// Invite makes a link that lets one browser in, once: that of somebody new, or with whom one more of
// a person who is here. It ends after a day.
func (p *People) Invite(whom string) (code string, l Link, err error) {
	code, sum := secret()
	l = Link{ID: newID(), For: whom, Until: time.Now().Add(linkLasts).UTC()}
	p.mu.Lock()
	defer p.mu.Unlock()
	if one := p.byIDLocked(whom); whom != "" && (one == nil || !one.Out.IsZero()) {
		return "", Link{}, ErrNobody
	}
	p.tidyLocked()
	if len(p.kept.Links) >= mostLinks {
		return "", Link{}, ErrMany
	}
	before := p.kept.Links
	p.kept.Links = append(slices.Clone(before), &link{l, sum})
	if err := p.saveLocked(); err != nil {
		p.kept.Links = before
		return "", Link{}, err
	}
	return code, l, nil
}

// Links are those that wait.
func (p *People) Links() []Link {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := []Link{}
	for _, l := range p.kept.Links {
		if time.Now().Before(l.Until) {
			all = append(all, l.Link)
		}
	}
	return all
}

// TakeBack makes a link worthless that nobody has used. It says whether there was one.
func (p *People) TakeBack(id string) (bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := len(p.kept.Links)
	p.kept.Links = slices.DeleteFunc(slices.Clone(p.kept.Links), func(l *link) bool { return l.ID == id })
	if len(p.kept.Links) == n {
		return false, nil
	}
	return true, p.saveLocked()
}

// ComeIn uses a link up, and returns the secret of the new session. The link is gone from the file
// before anybody gets that, so of two who use it at the same moment one comes in.
func (p *People) ComeIn(code, name string) (token, person string, err error) {
	sum := sumOf(code)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tidyLocked()
	at := slices.IndexFunc(p.kept.Links, func(l *link) bool { return l.Sum == sum })
	if at < 0 {
		return "", "", ErrLink
	}
	before, now := p.kept, time.Now().UTC()
	person = p.kept.Links[at].For
	if person == "" {
		if name = clean(name); name == "" {
			return "", "", errors.New("What is your name? The others see it.")
		}
		if p.takenLocked(name, "") {
			return "", "", ErrName
		}
		if len(p.kept.People) >= mostPeople {
			return "", "", fmt.Errorf("There are %d people here, and there can be no more.", mostPeople)
		}
		one := &Person{ID: newID(), Name: name, Since: now, Seen: now, noted: now}
		person, p.kept.People = one.ID, append(slices.Clone(p.kept.People), one)
	}
	token, mine := secret()
	p.kept.Links = slices.Delete(slices.Clone(p.kept.Links), at, at+1)
	p.kept.Sessions = append(slices.Clone(p.kept.Sessions), &session{ID: newID(), Sum: mine, Person: person, Since: now, Seen: now, noted: now})
	if err := p.saveLocked(); err != nil {
		p.kept = before
		return "", "", err
	}
	return token, person, nil
}

// tidyLocked forgets the links that have ended, and the sessions that nobody has used for long.
func (p *People) tidyLocked() {
	now := time.Now()
	p.kept.Links = slices.DeleteFunc(slices.Clone(p.kept.Links), func(l *link) bool { return !now.Before(l.Until) })
	p.kept.Sessions = slices.DeleteFunc(slices.Clone(p.kept.Sessions), func(s *session) bool { return now.Sub(s.Seen) > unused })
}

// BySession is who has a session.
func (p *People) BySession(token string) (Visit, bool) {
	sum, now := sumOf(token), time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if s.Sum != sum || now.Sub(s.Seen) > unused {
			continue
		}
		one := p.byIDLocked(s.Person)
		if one == nil || !one.Out.IsZero() {
			return Visit{}, false
		}
		s.Seen = now
		if now.Sub(s.noted) > noted {
			s.noted = now
			p.seenLocked(one, now)
			_ = p.saveLocked() // it is only a time
		}
		p.seenLocked(one, now)
		if s.over == nil {
			s.over, s.end = context.WithCancel(p.visitLocked(one.ID).over)
		}
		return Visit{Person: one.ID, Session: s.ID, Over: s.over}, true
	}
	return Visit{}, false
}

func (p *People) seenLocked(one *Person, now time.Time) {
	if one.Seen = now; now.Sub(one.noted) > noted {
		one.noted = now
		_ = p.saveLocked()
	}
}

func (p *People) visitLocked(id string) visit {
	v, is := p.visits[id]
	if !is {
		v.over, v.end = context.WithCancel(context.Background())
		p.visits[id] = v
	}
	return v
}

// Visit is one of somebody who is known in another way, by the sign-in token or a phone. No ID is the first person.
func (p *People) Visit(id string) (Visit, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(id, p.kept.First))
	if one == nil {
		return Visit{}, ErrNobody
	}
	if !one.Out.IsZero() {
		return Visit{}, ErrOut
	}
	p.seenLocked(one, time.Now().UTC())
	return Visit{Person: one.ID, Over: p.visitLocked(one.ID).over}, nil
}

// SignOut ends one session. What it has open ends with it.
func (p *People) SignOut(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.endLocked(func(s *session) bool { return s.ID == id })
}

func (p *People) endLocked(which func(*session) bool) error {
	p.kept.Sessions = slices.DeleteFunc(slices.Clone(p.kept.Sessions), func(s *session) bool {
		if !which(s) {
			return false
		}
		if s.end != nil {
			s.end()
		}
		return true
	})
	return p.saveLocked()
}

// ─── the way in of a company ─────────────────────────────────────

// BySignIn is who signs in there, somebody new when nobody of the list is it. The first person is who the
// installation names; when it names nobody, the first one who comes.
func (p *People) BySignIn(is SignIn) (Visit, error) {
	if is.Issuer == "" || is.Subject == "" {
		return Visit{}, ErrNobody
	}
	name, mail, now := clean(is.Name), strings.TrimSpace(is.Mail), time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	at := slices.IndexFunc(p.kept.People, func(o *Person) bool { return o.Issuer == is.Issuer && o.Subject == is.Subject })
	if at >= 0 {
		one := p.kept.People[at]
		if !one.Out.IsZero() {
			return Visit{}, ErrOut
		}
		if one.Name != name || one.Mail != mail {
			one.Name, one.Mail = name, mail
			_ = p.saveLocked() // the next sign-in says it again
		}
		p.seenLocked(one, now)
		return Visit{Person: one.ID, Over: p.visitLocked(one.ID).over}, nil
	}
	before := p.kept
	first := p.byIDLocked(p.kept.First)
	one := &Person{ID: newID(), Since: now}
	named := p.names != "" && (is.Subject == p.names || is.MailIsTheirs && strings.EqualFold(mail, p.names))
	if first.Subject == "" && (named || p.names == "") {
		copied := *first
		one = &copied
		if !named {
			p.kept.Found = now
		}
	}
	one.Issuer, one.Subject, one.Name, one.Mail, one.Seen, one.noted = is.Issuer, is.Subject, name, mail, now, now
	p.kept.People = slices.DeleteFunc(slices.Clone(p.kept.People), func(o *Person) bool { return o.ID == one.ID })
	if len(p.kept.People) >= mostPeople {
		p.kept = before
		return Visit{}, fmt.Errorf("There are %d people here, and there can be no more.", mostPeople)
	}
	p.kept.People = append(p.kept.People, one)
	if err := p.saveLocked(); err != nil { // else somebody else could be the first person after a restart
		p.kept = before
		return Visit{}, err
	}
	return Visit{Person: one.ID, Over: p.visitLocked(one.ID).over}, nil
}

// Found says whether this person has to hear that all from before belongs to them now, because they were the
// first who signed in.
func (p *People) Found(id string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return id == p.kept.First && !p.kept.Found.IsZero()
}

// HasReadIt notes that they know.
func (p *People) HasReadIt() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	before := p.kept.Found
	p.kept.Found = time.Time{}
	err := p.saveLocked()
	if err != nil {
		p.kept.Found = before
	}
	return err
}

// ─── who stays ───────────────────────────────────────────────────

// Rename is for a person who came in by a link, or who has the sign-in token. The sign-in of a company says the
// name itself.
func (p *People) Rename(id, name string) error {
	if name = clean(name); name == "" {
		return errors.New("A name needs at least one letter.")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(id, p.kept.First))
	switch {
	case one == nil:
		return ErrNobody
	case one.Subject != "":
		return errors.New("Your name comes from the sign-in of your company.")
	case p.takenLocked(name, one.ID):
		return ErrName
	}
	before := one.Name
	one.Name = name
	if err := p.saveLocked(); err != nil {
		one.Name = before
		return err
	}
	return nil
}

// TakeOut lets somebody in no more, from this moment on: their sessions, their links and all that they have
// open end. Their name stays for what they have said. An error says that it cannot be written down, and that
// they are out only until Agenity ends.
func (p *People) TakeOut(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(id)
	switch {
	case one == nil || !one.Out.IsZero():
		return ErrNobody
	case one.ID == p.kept.First:
		return ErrFirst
	}
	one.Out = time.Now().UTC()
	p.kept.Links = slices.DeleteFunc(slices.Clone(p.kept.Links), func(l *link) bool { return l.For == id })
	if v, is := p.visits[id]; is {
		v.end()
		delete(p.visits, id)
	}
	return p.endLocked(func(s *session) bool { return s.Person == id })
}

// LetBack lets somebody in again who signs in with the company.
func (p *People) LetBack(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(id)
	if one == nil || one.Out.IsZero() {
		return ErrNobody
	}
	before := one.Out
	one.Out = time.Time{}
	if err := p.saveLocked(); err != nil {
		one.Out = before
		return err
	}
	return nil
}

// ─── whose is it ─────────────────────────────────────────────────

// Own notes whose a phone or a subscription is.
func (p *People) Own(what, which, person string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	person = cmp.Or(person, p.kept.First)
	if p.byIDLocked(person) == nil {
		return ErrNobody
	}
	if p.kept.Owns == nil {
		p.kept.Owns = map[string]map[string]string{}
	}
	if p.kept.Owns[what] == nil {
		p.kept.Owns[what] = map[string]string{}
	}
	before, had := p.kept.Owns[what][which]
	if had && before == person {
		return nil
	}
	p.kept.Owns[what][which] = person
	if err := p.saveLocked(); err != nil {
		if p.kept.Owns[what][which] = before; !had {
			delete(p.kept.Owns[what], which)
		}
		return err
	}
	return nil
}

// OwnerOf is whose it is: the first person's when nobody has said it.
func (p *People) OwnerOf(what, which string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return cmp.Or(p.kept.Owns[what][which], p.kept.First)
}

// Disown forgets whose it was, because it is gone.
func (p *People) Disown(what, which string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if _, had := p.kept.Owns[what][which]; had {
		delete(p.kept.Owns[what], which)
		_ = p.saveLocked() // a line about something that is gone does no harm
	}
}

// Of are the things of one kind that were noted as those of a person.
func (p *People) Of(what, person string) (all []string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for which, whose := range p.kept.Owns[what] {
		if whose == person {
			all = append(all, which)
		}
	}
	slices.Sort(all)
	return all
}

// clean makes one line of a name.
func clean(name string) string {
	name = strings.Join(strings.Fields(strings.ToValidUTF8(strings.Map(shown, name), "")), " ")
	if letters := []rune(name); len(letters) > longest {
		name = strings.TrimSpace(string(letters[:longest]))
	}
	return name
}

// shown leaves out what nobody sees in a name: with it, two that differ would look alike.
func shown(c rune) rune {
	switch {
	case c == '\u00ad', c == '\u034f', c == '\ufeff', c == '\u2060', c == '\u180e',
		c >= '\u200b' && c <= '\u200f', c >= '\u202a' && c <= '\u202e', c >= '\u2066' && c <= '\u2069':
		return -1
	}
	return c
}

// saveLocked writes the file beside its place first. It has reached the disk before it takes the place: a
// file that is cut off would keep Agenity from starting.
func (p *People) saveLocked() error {
	b, err := json.MarshalIndent(p.kept, "", " ")
	if err != nil {
		return err
	}
	path := filepath.Join(p.dir, file)
	f, err := os.OpenFile(path+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if closed := f.Close(); err == nil {
		err = closed
	}
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	return err
}
