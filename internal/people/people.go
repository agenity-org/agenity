// Package people is who uses this Agenity, and how each of them is known (docs/adr/0029).
//
// A person is an ID that Agenity has made up once. Behind it stands the way in: the sign-in of a
// company, by its issuer and the name that the issuer never gives to anybody else, or a session in
// a browser that came in by a link. A name and an address are shown, and never decide who it is.
//
// The first person is the one whose Agenity it was before there were others. All that says of
// nobody whose it is belongs to them.
//
// All of it lies in one file that no version before knows. So a version before lets no browser of the
// others in, and forgets nothing. But it knows one person: there every phone speaks as the owner.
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

	"github.com/agenity-org/agenity/internal/limits"
)

const (
	file = "people.json"

	noted      = time.Hour // how exact "last seen" is after a restart
	mostLinks  = 20        // that wait at the same time
	mostPeople = 500
	longest    = 60 // letters of a name
)

// What somebody can own. It stands in the file as it is here.
const (
	Phone        = "phone"
	Subscription = "subscription"
	Source       = "source"     // a sign-in where their documents lie (docs/adr/0050)
	Automation   = "automation" // it runs on what is theirs (docs/adr/0060)
	Step         = "step"       // one that they have accepted and say yes to (docs/adr/0059)
)

var (
	// ErrLink: a link that was used, has ended or was never made.
	ErrLink = errors.New("This link does not work any more. A link works once, and for one day. Ask for a new one.")
	// ErrOut: somebody whom the first person has taken out.
	ErrOut = errors.New("You were taken out of this Agenity. The person who runs it can let you in again.")
	// ErrBefore: a block that would be over already.
	ErrBefore = errors.New("This end is in the past.")
	// ErrNobody: there is no such person (any more).
	ErrNobody = errors.New("There is no such person here.")
	// ErrFirst: the first person cannot be taken out, for nobody could let them in again.
	ErrFirst = errors.New("This Agenity belongs to this person. They cannot be taken out.")
	// ErrName: somebody else has it.
	ErrName = errors.New("Somebody here has this name already. Take another one, so that everybody can tell you apart.")
	// ErrNoFirst: there is something from before, and nobody has said whose it is.
	ErrNoFirst = errors.New("This Agenity was used before, and nobody has said yet whose it is. So it lets nobody in. " +
		"Whoever runs it has to set AGENITY_FIRST_PERSON to the address of that person, or to the name that the sign-in service of your company has for them, and start it again.")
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
	// Blocked says that they are out only for a time and keep all that they have: until Until, or without one until somebody lets
	// them in again (docs/adr/0076). A version before this one reads that they are out, and nothing more.
	Blocked bool      `json:"blocked,omitempty"`
	Until   time.Time `json:"until,omitzero"`
	// Awaited says that somebody has noted them, and that they have not come in yet, see Prepare.
	Awaited bool `json:"awaited,omitempty"`
	// Open says that they are here only because a sign-in service knows them: everybody of it may come in, or it has sent them. Nobody
	// here has added them or given them a link, see ByOpenDoor.
	Open bool `json:"open,omitempty"`
	// Checked is when their sign-in at the company was checked last. A phone renews Seen, and never this.
	Checked     time.Time `json:"checked,omitzero"`
	MailChecked bool      `json:"mail_checked,omitempty"` // the issuer says that the address is theirs
	MailAt      time.Time `json:"mail_at,omitzero"`       // when it has said that last
	// Sent is what the sign-in service has said of them by itself, see sent.go, and Called the ID that they have there when they sign in.
	// Off is since when they are not active there, or not there at all when Sent is gone. That holds beside what somebody here has decided.
	Sent   *Sent     `json:"sent,omitempty"`
	Called string    `json:"called,omitempty"`
	Off    time.Time `json:"off,omitzero"`

	noted, checked time.Time // Seen and Checked in the file
}

// outAt says whether they may not come in at a time.
func (o *Person) outAt(at time.Time) bool { return !o.Off.IsZero() || o.outHere(at) }

// outHere says whether that is so because somebody here has decided it. A block whose end has come is none any more, whether that was noted
// or not.
func (o *Person) outHere(at time.Time) bool {
	return !o.Out.IsZero() && (!o.Blocked || o.Until.IsZero() || at.Before(o.Until))
}

// asNow is a copy without a block that is over. Who is off at the service is as one who is blocked, and who is not there any more as one who
// was taken out.
func (o *Person) asNow() Person {
	is := *o
	if !is.outHere(time.Now()) {
		is.Out, is.Blocked, is.Until = time.Time{}, false, time.Time{}
	}
	if !is.Off.IsZero() && !is.Awaited && (is.Sent == nil || is.Out.IsZero() || is.Blocked) {
		is.Out, is.Blocked, is.Until = is.Off, is.Sent != nil, time.Time{}
	}
	return is
}

// whyOut is what somebody hears who may not come in.
func (o *Person) whyOut() error {
	if !o.Off.IsZero() {
		return &off{}
	}
	if !o.Blocked {
		return ErrOut
	}
	return &blocked{o.Until}
}

// blocked is an ErrOut that says for how long.
type blocked struct{ until time.Time }

func (b *blocked) Is(err error) bool { return err == ErrOut }

func (b *blocked) Error() string {
	if b.until.IsZero() {
		return "You are blocked in this Agenity. Whoever runs it can let you in again."
	}
	return "You are blocked in this Agenity until " + b.until.Local().Format("2 January 2006, 15:04 MST") + ". Then you can come in again."
}

// SignIn is what the sign-in of a company says of somebody. Its signature was checked.
type SignIn struct {
	Issuer, Subject string
	Name, Mail      string
	MailIsTheirs    bool      // the issuer has checked that
	Made            time.Time // when the issuer has said all this, now without it
	Called          string    // the ID that they have in what the service sends by itself, "" where that is Subject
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
	By    string    `json:"by,omitempty"`  // the ID of who has made it
	Until time.Time `json:"until"`
}

type link struct {
	Link
	Sum string `json:"sum"`
}

// Browser is one in which a person is signed in. Whoever may make a link for somebody can come in as them, so each person
// sees where they are signed in and with whose link, and each of their browsers says it when another one has come in.
type Browser struct {
	ID    string    `json:"id"`
	What  string    `json:"what,omitempty"` // as it calls itself
	By    string    `json:"by,omitempty"`   // the ID of somebody else who has made the link
	Since time.Time `json:"since"`
	Seen  time.Time `json:"seen"`
	Me    bool      `json:"me,omitempty"`  // it is the one that asks
	New   bool      `json:"new,omitempty"` // it came in after the one that asks, where nobody has read that yet
}

type session struct {
	ID     string    `json:"id"`
	Sum    string    `json:"sum"`
	Person string    `json:"person"`
	Since  time.Time `json:"since"`
	Seen   time.Time `json:"seen"`
	What   string    `json:"what,omitempty"`
	By     string    `json:"by,omitempty"`
	Read   time.Time `json:"read,omitzero"` // until when the person has read in this one which others came in

	// Goes is there when it is one of the sign-in service, see service.go.
	Goes *Goes `json:"goes,omitempty"`

	noted time.Time
	over  context.Context
	end   context.CancelFunc
}

// kept is what the file has.
type kept struct {
	First string `json:"first"`
	// Found is when somebody became the first person only because they were the first who
	// signed in. They are told until they have read it.
	Found time.Time `json:"found,omitzero"`
	// Named is what the installation said when the first person became it, and Taken since when somebody who
	// signs in is it. Were are those who were it before, and Now is the ID today of somebody who had another one.
	Named string            `json:"named,omitempty"`
	Taken time.Time         `json:"taken,omitzero"`
	Were  []firstBefore     `json:"were,omitempty"`
	Now   map[string]string `json:"now,omitempty"`

	People   []*Person                    `json:"people"`
	Sessions []*session                   `json:"sessions,omitempty"`
	Serviced []*session                   `json:"serviced,omitempty"` // only in the file, see MarshalJSON
	Links    []*link                      `json:"links,omitempty"`
	Owns     map[string]map[string]string `json:"owns,omitempty"` // what → which one → whose
}

// People are all of them.
type People struct {
	dir   string
	names string // who the first person is at the sign-in of the company, "" when nobody said it

	Limits limits.Reads // of the work. It is set before anybody comes in

	mu     sync.Mutex
	kept   kept
	visits map[string]visit // by the ID of the person
	news   []Change         // that nobody has heard yet
	hears  func(Change)
	clock  *time.Timer // for the next block that ends by itself
	back   func(people []string)

	uses    *string // the issuer of the sign-in service that is connected, "" for none, nil where a gate signs people in
	forgets func(key string)
	unsaved bool // somebody is out because the service has said so, and that could not be written down yet
}

// unused is after how long a browser that did not come has to come in anew.
func (p *People) unused() time.Duration { return p.Limits.Long("", limits.BrowserLasts) }

// firstBefore is somebody who was the first person for a time.
type firstBefore struct {
	Person string    `json:"person"`
	From   time.Time `json:"from,omitzero"`
	Until  time.Time `json:"until"`
}

// Change is that somebody else is the first person now, or with a text alone, that somebody has come who could be meant to be it. With
// Now it is that somebody was here twice, and has that ID from now on.
type Change struct {
	Was  string // the ID that they had until now, "" when they had none or when nobody is it at the moment
	Now  string
	Left string // the ID under which whoever was it until now goes on, "" when nobody was it
	Text string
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
		one.noted, one.checked = one.Seen, one.Checked
		if one.MailChecked && one.MailAt.IsZero() { // from a version that did not note it
			one.MailAt = one.Checked
		}
	}
	for _, s := range p.kept.Sessions {
		s.noted = s.Seen
	}
	if first := p.byIDLocked(p.kept.First); p.names != "" && p.names != p.kept.Named && first.Subject != "" {
		if p.kept.Named = p.names; !p.isNamed(first) {
			p.leaveFirstLocked()
		}
		return p, p.saveLocked()
	}
	return p, nil
}

// isNamed says whether the installation names somebody as the first person. An address counts when the issuer has checked it.
func (p *People) isNamed(one *Person) bool {
	return p.names != "" && (one.Subject == p.names || one.MailChecked && strings.EqualFold(one.Mail, p.names))
}

// leaveFirstLocked: whoever is the first person is it no more, and nobody is until whom the installation names comes. They go
// on under an ID of their own, with the phones and subscriptions that they have connected and what they have said to Agenity
// itself. All that says of nobody whose it is stays with the first person, whoever that is.
func (p *People) leaveFirstLocked() {
	first := p.byIDLocked(p.kept.First)
	one := *first
	one.ID = newID()
	p.movesLocked(first.ID, one.ID)
	p.kept.Were = append(p.kept.Were, firstBefore{one.ID, p.kept.Taken, time.Now().UTC()})
	*first = Person{ID: first.ID, Since: first.Since}
	p.kept.People = append(p.kept.People, &one)
	p.kept.Taken, p.kept.Found = time.Time{}, time.Time{}
	p.news = append(p.news, Change{Left: one.ID, Text: fmt.Sprintf("AGENITY_FIRST_PERSON names somebody else now: this Agenity does not belong to %s any more. It belongs to whom it names as soon as they sign in.",
		cmp.Or(one.Name, one.Mail, one.Subject))})
}

// movesLocked gives all that is noted for one ID to another one.
func (p *People) movesLocked(from, to string) {
	for _, all := range p.kept.Owns {
		for which, whose := range all {
			if whose == from {
				all[which] = to
			}
		}
	}
	for was, is := range p.kept.Now {
		if is == from {
			p.kept.Now[was] = to
		}
	}
	for i := range p.kept.Were {
		if p.kept.Were[i].Person == from {
			p.kept.Were[i].Person = to
		}
	}
	for _, s := range p.kept.Sessions {
		if s.Person == from {
			s.Person = to
		}
		if s.By == from {
			s.By = to
		}
	}
	for _, l := range p.kept.Links {
		if l.For == from {
			l.For = to
		}
		if l.By == from {
			l.By = to
		}
	}
}

// Hears is told when somebody else becomes the first person, at once also of what changed when the list was opened.
func (p *People) Hears(hears func(Change)) {
	p.mu.Lock()
	p.hears = hears
	p.mu.Unlock()
	p.tell()
}

func (p *People) tell() {
	p.mu.Lock()
	hears, news := p.hears, p.news
	if hears != nil {
		p.news = nil
	}
	p.mu.Unlock()
	if hears != nil {
		for _, one := range news {
			hears(one)
		}
	}
}

// NoFirst says whether nobody who signs in is the first person yet, and the installation names nobody.
func (p *People) NoFirst() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.noFirstLocked()
}

func (p *People) noFirstLocked() bool {
	return p.names == "" && p.byIDLocked(p.kept.First).Subject == ""
}

// WhoIs is whom an ID means that was written down at a time, "" for the first person: whoever was the first one
// then can be another one now, and somebody can have had another ID. Without a time it is who they are now. What was written
// down under an ID of their own is theirs, whoever was the first person then.
func (p *People) WhoIs(id string, at time.Time) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	asFirst := id == "" || id == p.kept.First
	if id = p.nowLocked(id); asFirst && !at.IsZero() {
		for _, was := range p.kept.Were {
			if !at.Before(was.From) && at.Before(was.Until) {
				id = p.nowLocked(was.Person)
			}
		}
	}
	if id == p.kept.First {
		return ""
	}
	return id
}

func (p *People) nowLocked(id string) string {
	return cmp.Or(p.kept.Now[id], id, p.kept.First)
}

// IDsOf are all under which something of this person can be written down, as WhoIs reads them. "" is the first person.
func (p *People) IDsOf(id string) []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	is := p.nowLocked(id)
	var all []string
	if is == p.kept.First || slices.ContainsFunc(p.kept.Were, func(was firstBefore) bool { return p.nowLocked(was.Person) == is }) {
		all = append(all, "")
	}
	if is != p.kept.First {
		all = append(all, is)
	}
	for was, now := range p.kept.Now {
		if now == is {
			all = append(all, was)
		}
	}
	slices.Sort(all)
	return all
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
	id = cmp.Or(p.kept.Now[id], id)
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

// Several says whether more than one person is here. One who was taken out does not count, and one who is blocked does: they come
// back and see what was said meanwhile.
func (p *People) Several() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	n := 0
	for _, one := range p.kept.People {
		if one.Blocked || one.Out.IsZero() {
			n++
		}
	}
	return n > 1
}

// ByAddress is who has an address. The company can give one to somebody else, and whoever had it before does not sign in with it
// any more: it is theirs of whom the company has said it last.
func (p *People) ByAddress(mail string) (Person, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	same := func(a string) string { return strings.ToLower(strings.TrimSpace(a)) }
	var has *Person
	for _, one := range p.kept.People {
		if one.MailChecked && same(one.Mail) == same(mail) && one.Mail != "" && (has == nil || one.MailAt.After(has.MailAt)) {
			has = one
		}
	}
	if has == nil {
		return Person{}, false
	}
	return has.asNow(), true
}

// Get is one of them, also one who was taken out. No ID is the first person.
func (p *People) Get(id string) (Person, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(cmp.Or(id, p.kept.First))
	if one == nil {
		return Person{}, false
	}
	return one.asNow(), true
}

// IsHere says whether somebody can still come in. No ID is the first person.
func (p *People) IsHere(id string) bool {
	one, known := p.Get(id)
	return known && one.Out.IsZero()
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
		all = append(all, one.asNow())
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
// a person who is here. It ends after a day. by is who makes it.
func (p *People) Invite(whom, by string) (code string, l Link, err error) {
	return p.invite(whom, by, func(one *Person) bool {
		return one == nil && whom == "" || one != nil && (one.Awaited || !one.outAt(time.Now()))
	})
}

// InviteAwaited makes one for somebody who was noted and has not come in yet, and for nobody else: a link for whoever is here already would
// let its maker in as them.
func (p *People) InviteAwaited(whom, by string) (code string, l Link, err error) {
	return p.invite(whom, by, func(one *Person) bool { return one != nil && one.Awaited })
}

func (p *People) invite(whom, by string, can func(one *Person) bool) (code string, l Link, err error) {
	code, sum := secret()
	l = Link{ID: newID(), For: whom, By: by, Until: time.Now().Add(p.Limits.Long("", limits.LinkLasts)).UTC()}
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(whom)
	if !can(one) {
		return "", Link{}, ErrNobody
	}
	if one != nil && one.ID != p.kept.First && p.signsInLocked(one) {
		return "", Link{}, ErrService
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

// LinkOf is the link that a code belongs to, which is not used up by that.
func (p *People) LinkOf(code string) (Link, bool) {
	sum := sumOf(code)
	p.mu.Lock()
	defer p.mu.Unlock()
	at := slices.IndexFunc(p.kept.Links, func(l *link) bool { return l.Sum == sum && time.Now().Before(l.Until) })
	if at < 0 {
		return Link{}, false
	}
	return p.kept.Links[at].Link, true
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
// before anybody gets that, so of two who use it at the same moment one comes in. what is the browser.
func (p *People) ComeIn(code, name, what string) (token, person string, err error) {
	sum := sumOf(code)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.tidyLocked()
	at := slices.IndexFunc(p.kept.Links, func(l *link) bool { return l.Sum == sum })
	if at < 0 {
		return "", "", ErrLink
	}
	before, now := p.kept, time.Now().UTC()
	person, by := p.kept.Links[at].For, p.kept.Links[at].By
	first := false
	if i := slices.IndexFunc(p.kept.People, func(o *Person) bool { return o.ID == person && o.Awaited }); i >= 0 {
		first = true
		is := *p.kept.People[i]
		if clean(name) != "" { // else they are called as whoever has noted them has written it
			if is, err = p.describedLocked(&is, &name, nil); err != nil {
				return "", "", err
			}
		}
		is.Out, is.Awaited, is.Since, is.Seen, is.noted = time.Time{}, false, now, now, now
		p.kept.People = slices.Clone(p.kept.People)
		p.kept.People[i] = &is
	}
	// From now on somebody is them, and whoever has another link that was made before is not.
	others := func(l *link) bool { return first && l.For == person }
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
	if by == person {
		by = ""
	}
	token, mine := secret()
	p.kept.Links = slices.DeleteFunc(slices.Delete(slices.Clone(p.kept.Links), at, at+1), others)
	p.kept.Sessions = append(slices.Clone(p.kept.Sessions), &session{ID: newID(), Sum: mine, Person: person, Since: now, Seen: now, What: what, By: by, noted: now})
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
	p.kept.Sessions = slices.DeleteFunc(slices.Clone(p.kept.Sessions), func(s *session) bool {
		if now.Sub(s.Seen) <= p.unused() && (s.Goes == nil || s.Goes.Key != "" || now.Before(s.Goes.Until)) {
			return false
		}
		p.forgetsLocked(s)
		return true
	})
}

// BySession is who has a session. One of the sign-in service counts until the time that the service has said, see GoesOn.
func (p *People) BySession(token string) (Visit, bool) {
	sum, now := sumOf(token), time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if s.Sum != sum || now.Sub(s.Seen) > p.unused() || s.Goes != nil && !now.Before(s.Goes.Until) {
			continue
		}
		one := p.byIDLocked(s.Person)
		if one == nil || one.outAt(now) {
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
			if s.Goes != nil {
				id := s.ID
				time.AfterFunc(s.Goes.Until.Sub(now), func() { p.lapses(id) })
			}
		}
		return Visit{Person: one.ID, Session: s.ID, Over: s.over}, true
	}
	return Visit{}, false
}

// NotNow is why somebody does not come in whose session goes on: they are blocked. It is nil for everybody else.
func (p *People) NotNow(token string) error {
	sum, now := sumOf(token), time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if one := p.byIDLocked(s.Person); s.Sum == sum && one != nil && one.Blocked && one.outAt(now) {
			return one.whyOut()
		}
	}
	return nil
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
	if one.outAt(time.Now()) {
		return Visit{}, one.whyOut()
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

// Browsers are those in which somebody is signed in, the one that came in last first. at is the one that asks.
func (p *People) Browsers(person, at string) []Browser {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := []Browser{}
	i := slices.IndexFunc(p.kept.Sessions, func(s *session) bool { return s.ID == at })
	for _, s := range p.kept.Sessions {
		if s.Person == person && time.Since(s.Seen) <= p.unused() {
			isNew := i >= 0 && s.ID != at && s.Since.After(p.kept.Sessions[i].Since) && s.Since.After(p.kept.Sessions[i].Read)
			all = append(all, Browser{ID: s.ID, What: s.What, By: s.By, Since: s.Since, Seen: s.Seen, Me: s.ID == at, New: isNew})
		}
	}
	slices.SortStableFunc(all, func(a, b Browser) int { return b.Since.Compare(a.Since) })
	return all
}

// HasReadOf notes that the person has read in this browser which others are there. Each browser asks for itself: else
// whoever came in as somebody could take the word away from them.
func (p *People) HasReadOf(at string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.kept.Sessions {
		if s.ID == at {
			s.Read = time.Now().UTC()
			return p.saveLocked()
		}
	}
	return ErrNobody
}

// EndsBrowser signs a person out in one of their browsers.
func (p *People) EndsBrowser(person, id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !slices.ContainsFunc(p.kept.Sessions, func(s *session) bool { return s.ID == id && s.Person == person }) {
		return ErrNobody
	}
	return p.endLocked(func(s *session) bool { return s.ID == id })
}

func (p *People) endLocked(which func(*session) bool) error {
	p.dropsLocked(which)
	return p.saveLocked()
}

func (p *People) dropsLocked(which func(*session) bool) {
	var whose []string
	p.kept.Sessions = slices.DeleteFunc(slices.Clone(p.kept.Sessions), func(s *session) bool {
		if !which(s) {
			return false
		}
		if s.end != nil {
			s.end()
		}
		p.forgetsLocked(s)
		whose = append(whose, s.Person)
		return true
	})
	for _, id := range whose {
		if one := p.byIDLocked(id); one != nil {
			p.endsWithoutWayLocked(one)
		}
	}
}

// ─── the way in of a company ─────────────────────────────────────

// BySignIn is who signs in there, somebody new when nobody of the list is it. The first person is whom the installation
// names, also when they came before. When it names nobody it is the first one who comes, but only where there is nothing from
// before (past): nobody gets the conversations and the subscriptions of somebody else by being first.
func (p *People) BySignIn(is SignIn, past func() bool) (Visit, error) {
	if is.Issuer == "" || is.Subject == "" {
		return Visit{}, ErrNobody
	}
	v, err := p.bySignIn(is, p.NoFirst() && !past()) // past asks who the people are, so it is asked without the lock
	p.tell()
	return v, err
}

func (p *People) bySignIn(is SignIn, nothingBefore bool) (Visit, error) {
	now := time.Now().UTC()
	p.mu.Lock()
	defer p.mu.Unlock()
	first := p.byIDLocked(p.kept.First)
	at := p.atLocked(is)
	one := &Person{ID: newID(), Since: now, Issuer: is.Issuer, Subject: is.Subject}
	if at >= 0 {
		one = p.kept.People[at]
	}
	if one.outAt(now) {
		return Visit{}, one.whyOut()
	}
	changed := one.hears(is, now)
	named := first.Subject == "" && p.isNamed(one)
	if at >= 0 && !named {
		if changed || now.Sub(one.checked) > noted {
			one.checked = now
			_ = p.saveLocked() // the next sign-in says it again
		}
		p.seenLocked(one, now)
		return Visit{Person: one.ID, Over: p.visitLocked(one.ID).over}, nil
	}
	byComing := !named && p.noFirstLocked()
	if byComing && (!nothingBefore || len(p.kept.Were) > 0) {
		return Visit{}, ErrNoFirst
	}
	if at < 0 && !named && !byComing && len(p.kept.People) >= mostPeople {
		return Visit{}, fmt.Errorf("There are %d people here, and there can be no more.", mostPeople)
	}
	before := p.copyLocked()
	one.Seen, one.noted, one.checked = now, now, now
	was := ""
	if named || byComing {
		if at >= 0 { // what they had until now comes along
			was = one.ID
			p.kept.People = slices.Delete(p.kept.People, at, at+1)
			if p.movesLocked(was, first.ID); p.kept.Now == nil {
				p.kept.Now = map[string]string{}
			}
			p.kept.Now[was] = first.ID
		}
		one.ID, one.Since = first.ID, first.Since
		*first = *one
		one, p.kept.Taken, p.kept.Named = first, now, p.names
		if byComing {
			p.kept.Found = now
		}
	} else {
		p.kept.People = append(p.kept.People, one)
	}
	if err := p.saveLocked(); err != nil { // else somebody else could be the first person after a restart
		p.kept = before
		return Visit{}, err
	}
	if v, is := p.visits[was]; is { // what they have open began as somebody else
		v.end()
		delete(p.visits, was)
	}
	if at < 0 && !named && p.names != "" && first.Subject == "" {
		why := "names somebody else, who has not come yet. If they are meant, set it to their address"
		if strings.EqualFold(one.Mail, p.names) {
			why = "names their address, but the sign-in service of your company does not say that it has checked it (email_verified). Let it say so, or set it to the ID that it has for them (sub)"
		}
		p.news = append(p.news, Change{Text: fmt.Sprintf("%s has signed in and does not see what is from before: AGENITY_FIRST_PERSON %s, and start Agenity again. Nothing is lost.", cmp.Or(one.Name, one.Mail, one.Subject), why)})
	}
	if named {
		p.news = append(p.news, Change{Was: was, Text: fmt.Sprintf("This Agenity belongs to %s now, whom AGENITY_FIRST_PERSON names.", cmp.Or(one.Name, one.Mail, one.Subject))})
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
func (p *People) Rename(id, name string) error { return p.Describe(id, &name, nil) }

// TakeOut lets somebody in no more, from this moment on: their sessions, their links and all that they have
// open end. Their name stays for what they have said. An error says that it cannot be written down, and that
// they are out only until Agenity ends.
func (p *People) TakeOut(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	one, err := p.canGoLocked(id)
	if err != nil {
		return err
	}
	if one.Awaited && one.Issuer == "" && !one.sentBy(p.usesNow()) { // nobody has ever heard of them. Whom a service has sent would come again
		p.kept.People = slices.DeleteFunc(slices.Clone(p.kept.People), func(o *Person) bool { return o == one })
	}
	one.outAsNow()
	one.Out, one.Blocked, one.Until, one.Awaited = time.Now().UTC(), false, time.Time{}, false
	p.goesLocked(one.ID)
	p.clockLocked()
	return p.endLocked(func(s *session) bool { return s.Person == one.ID })
}

// Block lets somebody in no more until a time, or without one until LetBack. What they have open ends at once, and their links do.
// Their sessions, their phones and all that is theirs stay, and count again afterwards. An error is as with TakeOut.
func (p *People) Block(id string, until time.Time) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now().UTC()
	one, err := p.canGoLocked(id)
	switch {
	case err != nil:
		return err
	case one.Awaited:
		return ErrAwaited
	case !until.IsZero() && !now.Before(until):
		return ErrBefore
	}
	if !one.Blocked || !one.outHere(now) {
		one.Out = now
	}
	one.outAsNow()
	one.Blocked, one.Until = true, until.UTC() // the zero time stays one
	p.goesLocked(one.ID)
	for _, s := range p.kept.Sessions {
		if s.Person == one.ID {
			s.over, s.end = nil, nil // what was open under it has ended with the visit
		}
	}
	p.clockLocked()
	return p.saveLocked()
}

// canGoLocked is somebody who can be taken out or blocked: one who is here, who is blocked, or who has not come yet.
func (p *People) canGoLocked(id string) (*Person, error) {
	one := p.byIDLocked(id)
	switch {
	case one == nil:
		return nil, ErrNobody
	case !one.Awaited && !one.asNow().Blocked && !one.asNow().Out.IsZero():
		return nil, ErrNobody
	case one.ID == p.kept.First:
		return nil, ErrFirst
	}
	return one, nil
}

// goesLocked ends what somebody has open, and the links for them and by them: whoever has made one can still know it.
func (p *People) goesLocked(id string) {
	p.kept.Links = slices.DeleteFunc(slices.Clone(p.kept.Links), func(l *link) bool { return l.For == id || l.By == id })
	p.visitEndsLocked(id)
}

// visitEndsLocked ends what somebody has open without a session: by a phone, or behind a gate.
func (p *People) visitEndsLocked(id string) {
	if v, is := p.visits[id]; is {
		v.end()
		delete(p.visits, id)
	}
}

// LetBack lets somebody in again who was taken out and signs in with the company, or who is blocked.
func (p *People) LetBack(id string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(id)
	if one == nil || one.Awaited || !one.outAt(time.Now()) {
		return ErrNobody
	}
	sent := one.sentBy(p.usesNow())
	if sent && !one.Off.IsZero() {
		return ErrOff
	}
	before := *one
	one.Out, one.Blocked, one.Until, one.Off = time.Time{}, false, time.Time{}, time.Time{}
	if one.neverCame() {
		one.Out, one.Awaited = before.Out, true
		if one.Sent != nil { // from now on they are who the service says
			one.Name, one.Mail = "", ""
			one.fills()
		}
	}
	if err := p.saveLocked(); err != nil {
		*one = before
		return err
	}
	p.clockLocked()
	return nil
}

// ComesBack hears who is in again because a block has ended by itself, without a lock. It is told at once of those whose block
// ended while Agenity did not run.
func (p *People) ComesBack(back func(people []string)) {
	p.mu.Lock()
	p.back = back
	p.mu.Unlock()
	p.blocksEnd()
}

func (p *People) clockLocked() {
	var next time.Time
	for _, one := range p.kept.People {
		if one.Blocked && !one.Until.IsZero() && (next.IsZero() || one.Until.Before(next)) {
			next = one.Until
		}
	}
	if p.clock != nil {
		p.clock.Stop()
		p.clock = nil
	}
	if !next.IsZero() {
		p.clock = time.AfterFunc(max(0, time.Until(next)), p.blocksEnd)
	}
}

// blocksEnd notes which blocks are over. From their minute on they did not count any more, see outAt.
func (p *People) blocksEnd() {
	p.mu.Lock()
	var who []string
	over := false
	for _, one := range p.kept.People {
		if one.Blocked && !one.outHere(time.Now()) {
			one.Out, one.Blocked, one.Until, over = time.Time{}, false, time.Time{}, true
			if one.Off.IsZero() {
				who = append(who, one.ID)
			}
		}
	}
	if over {
		_ = p.saveLocked() // it is over in any case, also after a restart
	}
	p.clockLocked()
	back := p.back
	p.mu.Unlock()
	if back != nil && len(who) > 0 {
		back(who)
	}
}

// ─── whose is it ─────────────────────────────────────────────────

// Own notes whose a phone or a subscription is.
func (p *People) Own(what, which, person string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	person = p.nowLocked(person)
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

// WhoseSubscription is for the runtime, where "" is the first person. here is false when they were taken out.
func (p *People) WhoseSubscription(id string) (person string, here bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	whose := p.kept.Owns[Subscription][id]
	if whose == "" || whose == p.kept.First {
		return "", true
	}
	one := p.byIDLocked(whose)
	return whose, one != nil && !one.outAt(time.Now())
}

// Whose is whose something is that opens what this human alone may see: it goes with them, whoever is the first person now or
// later. here is false when they were taken out. What nobody has noted is nobody's, and not the first person's.
func (p *People) Whose(what, which string) (person string, here bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	one := p.byIDLocked(p.kept.Owns[what][which])
	if one == nil {
		return "", false
	}
	return one.ID, !one.outAt(time.Now())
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
	person = p.nowLocked(person)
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

// copyLocked is what is kept, to go back to when a change cannot be written down.
func (p *People) copyLocked() (all kept) {
	b, _ := json.Marshal(p.kept)
	_ = json.Unmarshal(b, &all)
	return all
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
