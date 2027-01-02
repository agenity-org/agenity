// Package signin keeps the sign-in service by which people come in where no gate stands in front of Agenity (docs/adr/0084): which
// one it is, who has begun to sign in there, and whether a sign-in of before goes on. What the service says about somebody is
// checked in internal/auth, and who they are here stands in internal/people.
package signin

import (
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/vault"
)

// Back is where the service sends the browser, behind the address of this Agenity.
const Back = "/api/v1/sign-in/callback"

const (
	// BeginLasts is how long somebody can take at the service.
	BeginLasts = 10 * time.Minute
	trialLasts = 30 * time.Minute // from the sign-in to the yes
	waitLasts  = time.Minute      // until the page has taken its session
	away       = 30 * time.Second // after a service has not answered
	mostWaits  = 1000
	file       = "sign-in.json"
)

var (
	// ErrNone: nobody has connected a service.
	ErrNone = errors.New("No sign-in service is connected here.")
	// ErrChanged: a yes that was said to something else than what there is now.
	ErrChanged = errors.New("How people sign in here has changed since this page was opened. Look at it once more.")
	// ErrHome: Agenity does not know at which address people open it, so no service can send anybody back.
	ErrHome = errors.New("Agenity does not know at which address people open it, so no sign-in service can send them back. Start it with AGENITY_PUBLIC_URL set to that address.")
	// ErrAway: it has not answered, and what it said last counts no more.
	ErrAway = errors.New("The sign-in service does not answer, so Agenity cannot check whether you are still signed in. Try again in a minute.")
	// ErrTrial: nobody has signed in through it yet, or too long ago.
	ErrTrial = errors.New("Sign in through it once more first, with Try it.")
	// ErrAddress: nobody could trust what comes from there.
	ErrAddress = errors.New("The address of a sign-in service begins with https:// and has no ? and no # in it.")
	// ErrWaits: there is no session to take, or it was taken.
	ErrWaits = errors.New("This sign-in does not wait any more. Sign in again.")
)

// Service is a sign-in service, as the first person has connected it.
type Service struct {
	Connector string            `json:"connector,omitempty"`
	Name      string            `json:"name"` // as a person reads it
	Issuer    string            `json:"issuer"`
	Client    string            `json:"client"`
	Secret    string            `json:"secret,omitempty"` // under which it is kept, never the secret itself
	Scopes    []string          `json:"scopes,omitempty"`
	With      map[string]string `json:"with,omitempty"`
	Values    map[string]string `json:"values,omitempty"`  // what was typed for it, for the one who changes it. No secret is in it
	Anybody   bool              `json:"anybody,omitempty"` // whom it signs in comes in. Else only those who are known here
	Renews    bool              `json:"renews,omitempty"`  // whether it can be asked again, as the trial has shown
	Since     time.Time         `json:"since"`
	Ways      Ways              `json:"ways,omitzero"`
	Push      *Push             `json:"push,omitempty"` // a new one each time that something of it changes
}

// Stands is another one as soon as another service is put into use, or this one anew, or its key is another one. The page sends it back
// with each yes, so that it holds for what the page has shown (as connectors.Item.Stands). That the service calls changes nothing of it.
func (s Service) Stands() string {
	key := ""
	if s.Push != nil {
		key = s.Push.Sum
	}
	b, _ := json.Marshal([]any{s.Connector, s.Issuer, s.Client, s.Since, key})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// Vault keeps the secret of the client and the refresh tokens, each for the address at which it was good (docs/adr/0077). *vault.Vault is one.
type Vault interface {
	SetFor(id, kind, label, variable, value string, hosts []string, note func(id string) error) (string, error)
	Replace(id, value string) error
	Delete(id string) error
	GetValue(id string, to connectors.To) (string, error)
	ListByProvider(kind string) []vault.CredMeta
}

// keeps puts something into the vault that goes to this address and to no other one.
func (k *Keeper) keeps(label, value, address string) (id string, err error) {
	return k.o.Vault.SetFor("", vault.SignInKey, label, "", value, []string{connectors.OriginOf(address)}, func(string) error { return nil })
}

// Options are what a Keeper needs.
type Options struct {
	Dir    string
	Home   string // the address at which people open this Agenity, "" when it does not know it
	People *people.People
	Vault  Vault
	// Heard is given what the service says of somebody beside their name: the groups. An error keeps them out.
	Heard func(person string, who *auth.Identity) error
	// Notes writes down what has happened to a person, in a sentence without its subject.
	Notes func(person, did string)
	// Quiet hears that no service says by itself any more who is in which group.
	Quiet func() error
	// Turns hears the issuer that signs people in from now on, "" for none, before the first one comes in by it.
	Turns func(issuer string) error
}

// turns says everywhere which service it is from now on. change is held, or nobody has the keeper yet.
func (k *Keeper) turns(issuer string) (err error) {
	if k.o.Turns != nil {
		err = k.o.Turns(issuer)
	}
	return errors.Join(err, k.o.People.Uses(issuer))
}

// Keeper is the sign-in of one Agenity.
type Keeper struct {
	o       Options
	seal    cipher.AEAD
	now     func() time.Time
	flights singleflight.Group
	change  sync.Mutex // one change of the service after the other, before mu

	// Nothing of people or the vault is called while mu is held.
	mu      sync.Mutex
	service *Service
	client  *auth.Client
	trial   *trial
	waits   map[string]waiting
	open    map[string]*watched
	later   map[string]time.Time // by session: it is not asked again before then
	closed  bool
	beside  sync.WaitGroup // what nobody waits for but Close
}

// beginsLocked says whether something may still be done beside, and then beside.Done has to be called.
func (k *Keeper) beginsLocked() bool {
	if !k.closed {
		k.beside.Add(1)
	}
	return !k.closed
}

// Close ends what the keeper does by itself, and waits for it. The next Open destroys the keys that are left.
func (k *Keeper) Close() {
	k.mu.Lock()
	k.closed = true
	for _, w := range k.open {
		w.timer.Stop()
	}
	k.mu.Unlock()
	k.beside.Wait()
}

// forgets destroys the key of a session that has ended. Whoever is out writes down that they are, and holds a lock with that. The
// vault has one too, and asks people under it. So it is done beside it.
func (k *Keeper) forgets(key string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.beginsLocked() {
		go func() {
			defer k.beside.Done()
			_ = k.o.Vault.Delete(key)
		}()
	}
}

// trial is a service through which the first person is about to sign in, or has.
type trial struct {
	id      string
	service Service
	secret  string
	client  *auth.Client
	signed  *auth.Signed
	no      string // why it did not work
	at      time.Time
}

// waiting is somebody who has signed in and whose page has not taken the session yet.
type waiting struct {
	person string
	signed *auth.Signed
	ends   time.Time
}

// begun is what the browser carries until it comes back. It is sealed, so Agenity keeps nothing of those who never do.
type begun struct {
	auth.Begun
	For    string    `json:"for"`
	Person string    `json:"person,omitempty"`
	Trial  string    `json:"trial,omitempty"`
	Issuer string    `json:"issuer"`
	Ends   time.Time `json:"ends"`
}

// What a sign-in is for.
const (
	in   = "in"
	try  = "try"
	join = "join"
)

// Open reads what is connected, and says so to people.
func Open(o Options) (*Keeper, error) {
	key := make([]byte, 32)
	_, _ = rand.Read(key) // never fails. After a restart a sign-in that had begun begins again
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	k := &Keeper{o: o, now: time.Now, waits: map[string]waiting{}, open: map[string]*watched{}, later: map[string]time.Time{}}
	if k.seal, err = cipher.NewGCM(block); err != nil {
		return nil, err
	}
	b, err := os.ReadFile(filepath.Join(o.Dir, file))
	if err == nil {
		err = json.Unmarshal(b, &k.service)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("the connected sign-in cannot be read: %w", err)
	}
	uses, kept := "", map[string]bool{}
	if k.service != nil {
		uses, kept[k.service.Secret] = k.service.Issuer, true
		if k.client, err = k.newClient(*k.service, ""); err != nil && o.Home != "" {
			return nil, fmt.Errorf("the connected sign-in: %w", err)
		}
	}
	o.People.Forgets(k.forgets)
	if err := k.turns(uses); err != nil {
		return nil, err
	}
	if k.service == nil || k.service.Push == nil { // the program ended before it could say so
		if err := k.quiet(); err != nil {
			return nil, err
		}
	}
	for _, key := range o.People.Keys() {
		kept[key] = true
	}
	for _, c := range o.Vault.ListByProvider(vault.SignInKey) { // the program ended before it could destroy them
		if !kept[c.ID] {
			_ = o.Vault.Delete(c.ID)
		}
	}
	return k, nil
}

// newClient shows the service what was typed just now, or else the secret that is kept for it.
func (k *Keeper) newClient(s Service, typed string) (*auth.Client, error) {
	if k.o.Home == "" {
		return nil, ErrHome
	}
	var secret auth.Kept
	switch {
	case typed != "":
		secret = func(string) (string, error) { return typed, nil }
	case s.Secret != "":
		secret = func(at string) (string, error) { return k.o.Vault.GetValue(s.Secret, connectors.At(at)) }
	}
	c, err := auth.NewClient(auth.Registration{Issuer: s.Issuer, Client: s.Client, Secret: secret, Back: k.o.Home + Back, Scopes: s.Scopes, With: s.With, Way: connectors.Here.For(s.Connector, s.Issuer)})
	if err != nil {
		return nil, fmt.Errorf("%w (%v)", ErrAddress, err)
	}
	return c, nil
}

// Home is the address at which people open this Agenity, "" when it does not know it.
func (k *Keeper) Home() string { return k.o.Home }

// Now is the connected service.
func (k *Keeper) Now() (Service, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.service == nil {
		return Service{}, false
	}
	return *k.service, true
}

func (k *Keeper) uses() (Service, *auth.Client, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	switch {
	case k.service == nil:
		return Service{}, nil, ErrNone
	case k.client == nil:
		return Service{}, nil, ErrHome
	}
	return *k.service, k.client, nil
}

// ─── the way there and back ──────────────────────────────────────

// Begin is where the browser goes that wants to sign in, and what it carries until it comes back.
func (k *Keeper) Begin(ctx context.Context) (address, carries string, err error) {
	s, c, err := k.uses()
	if err != nil {
		return "", "", err
	}
	return k.begins(ctx, c, begun{For: in, Issuer: s.Issuer})
}

// Joins is the same for somebody who is here already, and wants to come in by the service from now on.
func (k *Keeper) Joins(ctx context.Context, person string) (address, carries string, err error) {
	s, c, err := k.uses()
	if err != nil {
		return "", "", err
	}
	return k.begins(ctx, c, begun{For: join, Person: person, Issuer: s.Issuer})
}

// Tries begins a sign-in through a service that is not in use. Nothing of the one in use changes with it.
func (k *Keeper) Tries(ctx context.Context, s Service, secret string) (address, carries string, err error) {
	s.Secret, s.Since, s.Renews = "", time.Time{}, false
	if now, is := k.Now(); is && secret == "" && now.Issuer == s.Issuer && now.Client == s.Client { // nobody reads it, so nobody can type it again
		s.Secret = now.Secret
	}
	c, err := k.newClient(s, secret)
	if err != nil {
		return "", "", err
	}
	t := &trial{id: rand.Text(), service: s, secret: secret, client: c, at: k.now()}
	address, carries, err = k.begins(ctx, c, begun{For: try, Trial: t.id, Issuer: s.Issuer})
	if err != nil {
		return "", "", err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.trial = t
	return address, carries, nil
}

func (k *Keeper) begins(ctx context.Context, c *auth.Client, one begun) (address, carries string, err error) {
	if address, one.Begun, err = c.Begin(ctx); err != nil {
		return "", "", err
	}
	one.Ends = k.now().Add(BeginLasts)
	b, err := json.Marshal(one)
	if err != nil {
		return "", "", err
	}
	nonce := make([]byte, k.seal.NonceSize())
	_, _ = rand.Read(nonce)
	return address, base64.RawURLEncoding.EncodeToString(k.seal.Seal(nonce, nonce, b, []byte(file))), nil
}

func (k *Keeper) opens(carries string) (one begun, ok bool) {
	b, err := base64.RawURLEncoding.DecodeString(carries)
	if err != nil || len(b) < k.seal.NonceSize() {
		return one, false
	}
	b, err = k.seal.Open(nil, b[:k.seal.NonceSize()], b[k.seal.NonceSize():], []byte(file))
	return one, err == nil && json.Unmarshal(b, &one) == nil && k.now().Before(one.Ends)
}

// How a sign-in went. The page has a sentence for each.
const (
	Came    = "came"    // their session waits for the page
	Joined  = "joined"  // the same, and they are one person now
	Tried   = "tried"   // the result of the trial is there, good or not
	Again   = "again"   // it did not begin in this browser, or too long ago
	Refused = "refused" // the service, or they themselves, said no
	Unknown = "unknown" // nobody has added them here
	Out     = "out"     // they were taken out, or are blocked
	Other   = "other"   // they sign in with another account of the service already
	Away    = "away"    // the service does not answer
	Failed  = "failed"  // the log has why
)

// Returns takes the browser that comes back. waits is under what its page gets the session, see Takes.
func (k *Keeper) Returns(ctx context.Context, carries string, q url.Values) (how, waits string) {
	one, ok := k.opens(carries)
	if !ok {
		return Again, ""
	}
	if one.For == try {
		return k.hasTried(ctx, one, q), ""
	}
	s, c, err := k.uses()
	if err != nil || s.Issuer != one.Issuer {
		return Again, ""
	}
	signed, err := c.Finish(ctx, one.Begun, q)
	if err != nil {
		return howOf(err), ""
	}
	return k.letsIn(one, c, signed)
}

// letsIn goes by how the service stands now, and not by how it stood when it was asked: the door can have been shut since, or another
// service be in use. Nothing of that changes until whoever it is has come in.
func (k *Keeper) letsIn(one begun, by *auth.Client, signed *auth.Signed) (how, waits string) {
	k.change.Lock()
	defer k.change.Unlock()
	s, now, err := k.uses()
	if err != nil || now != by {
		return Again, ""
	}
	person, how := one.Person, Joined
	if one.For == join {
		err = k.o.People.Joins(person, s.person(signed.Who))
	} else {
		how = Came
		person, err = k.o.People.Comes(s.person(signed.Who), people.Door{Anybody: s.Door()})
	}
	if err == nil {
		person = k.o.People.WhoIs(cmp.Or(person, k.o.People.First()), time.Time{})
		person = cmp.Or(person, k.o.People.First())
		err = k.o.Heard(person, signed.Who)
	}
	if err != nil {
		return howOf(err), ""
	}
	if how == Joined {
		k.notes(person, "signs in with "+s.Name+" from now on")
	}
	waits = rand.Text()
	k.mu.Lock()
	defer k.mu.Unlock()
	maps.DeleteFunc(k.waits, func(_ string, w waiting) bool { return k.now().After(w.ends) })
	if len(k.waits) >= mostWaits {
		return Away, ""
	}
	k.waits[waits] = waiting{person, signed, k.now().Add(waitLasts)}
	return how, waits
}

func howOf(err error) string {
	switch {
	case errors.Is(err, auth.ErrNotBegun):
		return Again
	case errors.Is(err, auth.ErrRefused):
		fmt.Fprintf(os.Stderr, "[sign-in] %v\n", err)
		return Refused
	case errors.Is(err, people.ErrUnknown):
		fmt.Fprintln(os.Stderr, "[sign-in] the service has signed somebody in whom nobody has added here")
		return Unknown
	case errors.Is(err, people.ErrOut):
		return Out
	case errors.Is(err, people.ErrOther):
		return Other
	}
	fmt.Fprintf(os.Stderr, "[sign-in] somebody cannot come in: %v\n", err)
	if errors.Is(err, auth.ErrIssuerAway) {
		return Away
	}
	return Failed
}

// person is what the service says of somebody who signs in.
func (s Service) person(who *auth.Identity) people.SignIn {
	is := people.SignIn{Issuer: who.Issuer, Subject: who.Subject, Name: who.Extra["name"], Mail: who.Extra["mail"], MailIsTheirs: who.Extra["mail_is_theirs"] != "", Made: who.Made}
	if s.Ways.ID != "" {
		is.Called = who.Says(s.Ways.ID)
	}
	return is
}

// Takes gives the page the session of whoever has signed in, once. browser is what they came with.
func (k *Keeper) Takes(waits, browser string) (token, person string, err error) {
	k.mu.Lock()
	one, is := k.waits[waits]
	delete(k.waits, waits)
	k.mu.Unlock()
	if !is || k.now().After(one.ends) {
		return "", "", ErrWaits
	}
	goes := people.Goes{Issuer: one.signed.Who.Issuer, Subject: one.signed.Who.Subject, Until: one.signed.Until, Asked: k.now().UTC()}
	if one.signed.Refresh != "" {
		if goes.Key, err = k.keeps("A sign-in that goes on", one.signed.Refresh, one.signed.From); err != nil {
			return "", "", err
		}
	}
	token, err = k.o.People.Begins(one.person, browser, goes)
	if err != nil {
		if goes.Key != "" {
			_ = k.o.Vault.Delete(goes.Key)
		}
		return "", "", err
	}
	k.notes(one.person, "has signed in")
	return token, one.person, nil
}

func (k *Keeper) notes(person, did string) {
	if k.o.Notes != nil {
		k.o.Notes(person, did)
	}
}

// ─── try it, then use it ─────────────────────────────────────────

func (k *Keeper) hasTried(ctx context.Context, one begun, q url.Values) string {
	k.mu.Lock()
	t := k.trial
	k.mu.Unlock()
	if t == nil || t.id != one.Trial {
		return Again
	}
	signed, err := t.client.Finish(ctx, one.Begun, q)
	if errors.Is(err, auth.ErrNotBegun) {
		return Again
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.trial != t || t.signed != nil {
		return Again
	}
	t.at, t.signed, t.no = k.now(), signed, ""
	if err != nil {
		t.no = err.Error()
	}
	return Tried
}

// Trial is what came of trying a service.
type Trial struct {
	ID          string    `json:"id"`
	Connector   string    `json:"connector"`
	Service     string    `json:"service"`
	Same        bool      `json:"same,omitempty"` // people sign in at that address now: nobody loses their way in
	Done        bool      `json:"done"`           // they have come back
	No          string    `json:"no,omitempty"`
	Name        string    `json:"name,omitempty"`
	Mail        string    `json:"mail,omitempty"`
	MailChecked bool      `json:"mail_checked,omitempty"`
	Groups      []string  `json:"groups,omitempty"`
	Renews      bool      `json:"renews,omitempty"`
	Until       time.Time `json:"until,omitzero"` // until when one sign-in counts there
	At          time.Time `json:"at"`
}

// Trial is the one that is under way, or has come back not long ago.
func (k *Keeper) Trial() (Trial, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	t := k.trial
	if t == nil || k.now().Sub(t.at) > trialLasts {
		return Trial{}, false
	}
	is := Trial{ID: t.id, Connector: t.service.Connector, Service: t.service.Name, Done: t.signed != nil || t.no != "", No: t.no, At: t.at, Same: k.service != nil && k.service.Issuer == t.service.Issuer}
	if t.signed != nil {
		who := t.signed.Who
		is.Name, is.Mail, is.MailChecked, is.Groups, is.Renews, is.Until = who.Extra["name"], who.Extra["mail"], who.Extra["mail_is_theirs"] != "", who.Groups, t.signed.Refresh != "", t.signed.Until
	}
	return is, true
}

// Uses puts the service into use through which the first person has signed in with this trial. That sign-in is theirs from now on.
func (k *Keeper) Uses(id string, anybody bool) (Service, error) {
	k.change.Lock()
	defer k.change.Unlock()
	k.mu.Lock()
	t, was := k.trial, k.service
	if t == nil || t.id != id || t.signed == nil || k.now().Sub(t.at) > trialLasts ||
		t.service.Secret != "" && (was == nil || was.Secret != t.service.Secret) { // with what it was tried is gone
		k.mu.Unlock()
		return Service{}, ErrTrial
	}
	k.trial = nil // a yes counts once
	k.mu.Unlock()

	s := t.service
	s.Anybody, s.Renews, s.Since = anybody, t.signed.Refresh != "", k.now().UTC()
	if was != nil && was.Issuer == s.Issuer && s.Ways.Push { // it goes on sending them
		s.Push = was.Push
	}
	if t.secret != "" {
		var err error
		if s.Secret, err = k.keeps("The client at "+s.Name, t.secret, t.signed.From); err != nil {
			return Service{}, err
		}
	}
	back := func(err error) (Service, error) {
		_ = k.writes(was)
		if t.secret != "" {
			_ = k.o.Vault.Delete(s.Secret)
		}
		k.mu.Lock()
		defer k.mu.Unlock()
		if k.trial == nil {
			k.trial = t
		}
		return Service{}, err
	}
	client, err := k.newClient(s, "") // that of the trial has what was typed, and shows it at any address
	if err == nil {
		err = k.writes(&s)
	}
	if err == nil {
		err = k.o.People.Joins("", s.person(t.signed.Who))
	}
	if err != nil {
		return back(err)
	}
	k.mu.Lock()
	k.service, k.client = &s, client
	clear(k.waits)
	k.mu.Unlock()
	if was != nil && was.Secret != "" && was.Secret != s.Secret {
		_ = k.o.Vault.Delete(was.Secret)
	}
	if err := k.turns(s.Issuer); err != nil {
		return s, err
	}
	if was != nil && was.Push != nil && s.Push == nil {
		if err := k.quiet(); err != nil {
			return s, err
		}
	}
	return s, k.o.Heard(k.o.People.First(), t.signed.Who)
}

// Opens says who may come in by the service that is in use. stands, here and below, is how it stood when a person was asked: see
// Service.Stands. Whoever does not say it has been shown nothing, and changes nothing.
func (k *Keeper) Opens(stands string, anybody bool) error {
	k.change.Lock()
	defer k.change.Unlock()
	return k.changesAs(stands, func(s *Service) error { s.Anybody = anybody; return nil })
}

// stood is the service that is in use, when it is the one that was shown. change is held.
func (k *Keeper) stood(stands string) (Service, error) {
	now, is := k.Now()
	switch {
	case !is:
		return now, ErrNone
	case stands != now.Stands():
		return now, ErrChanged
	}
	return now, nil
}

func (k *Keeper) changesAs(stands string, change func(*Service) error) error {
	if _, err := k.stood(stands); err != nil {
		return err
	}
	return k.changes(change)
}

// changes makes one change of the service that is in use. It counts when it is written down. change is held.
func (k *Keeper) changes(change func(*Service) error) error {
	s, is := k.Now()
	if !is {
		return ErrNone
	}
	if err := change(&s); err != nil {
		return err
	}
	if err := k.writes(&s); err != nil {
		return err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.service = &s
	return nil
}

// Ends takes the service away. Whoever came in by it is out, but for the first person, who has their own way.
func (k *Keeper) Ends(stands string) error {
	k.change.Lock()
	defer k.change.Unlock()
	was, err := k.stood(stands)
	if err != nil {
		return err
	}
	if err := k.writes(nil); err != nil {
		return err
	}
	k.mu.Lock()
	k.service, k.client, k.trial = nil, nil, nil
	clear(k.waits)
	k.mu.Unlock()
	if was.Secret != "" {
		_ = k.o.Vault.Delete(was.Secret)
	}
	err = k.turns("")
	if was.Push != nil {
		err = errors.Join(err, k.quiet())
	}
	return err
}

func (k *Keeper) writes(s *Service) error {
	path := filepath.Join(k.o.Dir, file)
	if s == nil {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	b, err := json.MarshalIndent(s, "", " ")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path+".tmp", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	err = errors.Join(err, f.Sync(), f.Close())
	if err == nil {
		err = os.Rename(path+".tmp", path)
	}
	return err
}
