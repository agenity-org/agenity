package sources

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/vault"
)

// Options are what the Keeper needs.
type Options struct {
	Store  persistence.SourceRepository
	Vault  *vault.Vault // where the renewal tokens lie, and nowhere else
	Memory *memory.Keeper
	// Kinds are the services at which people sign in, by the id of their connector.
	Kinds map[string]Kind
	// Here says how such a service is called, and whether it is switched on for what a connection asks for. It is asked each time. nil is for
	// all of them, by their ids.
	Here func(kind string, sites bool) (name string, on bool)
	// Services are those that are connected, nil for none.
	Services Services
	Owners   Owners
	// Rests says that no sign-in may be made or used now, because agents of several persons run as the same user as Agenity
	// and could read it. It is asked each time.
	Rests func() bool
	// Noted hears that a person has connected something or taken it away.
	Noted func(what, person string)
	Now   func() time.Time // for tests
}

// Owners know whose a connection is, by its ID. It is that of a human and stays with them: whoever is the first person now or later
// changes nothing.
type Owners interface {
	Own(id, person string) error
	// Whose is their ID of today. here is false when they were taken out, or when nobody has said whose it is.
	Whose(id string) (person string, here bool)
	Disown(id string)
}

// Connection is the sign-in of a person at a source, with the folders that they chose.
type Connection struct {
	ID      string    `json:"-"`
	Since   time.Time `json:"-"`
	Person  string    `json:"person"` // for whom its documents were read last. Whose it is the Owners say
	Kind    string    `json:"kind"`
	Ask     Ask       `json:"ask"`
	Account Account   `json:"account"`
	Token   string    `json:"token"` // its name in the vault, "" for one of Given

	State  string           `json:"state,omitempty"` // of the last round, "" when all went well
	Until  time.Time        `json:"until,omitzero"`  // of Busy
	Read   time.Time        `json:"read,omitzero"`   // when the source was last asked with success
	Rules  string           `json:"rules,omitempty"` // by which its documents were read, see memory.ReadingRules
	Feeds  map[string]*Feed `json:"feeds,omitempty"` // by the library
	Places []*Place         `json:"places,omitempty"`
}

// Feed is how far the changes of a library were followed.
type Feed struct {
	Mark     string    `json:"mark"`
	Complete time.Time `json:"complete"` // when all of it was gone through
}

// Place is a folder that a person chose for a project, or a whole library of a site.
type Place struct {
	ID      string `json:"id"`
	Project string `json:"project"`
	Drive   string `json:"drive"`
	Folder  string `json:"folder,omitempty"`
	Top     string `json:"top,omitempty"` // of a whole library: its top folder
	Title   string `json:"title"`
	URL     string `json:"url,omitempty"`

	New    bool   `json:"new,omitempty"`    // it was not gone through yet
	State  string `json:"state,omitempty"`  // Vanished, Many, Admin or TooMany
	Goes   int    `json:"goes,omitempty"`   // how many documents would go
	Of     int    `json:"of,omitempty"`     // of how many
	Agreed bool   `json:"agreed,omitempty"` // the person said that they are gone
}

func (p *Place) root() string { return cmp.Or(p.Folder, p.Top) }

func (c *Connection) place(id string) *Place {
	if i := slices.IndexFunc(c.Places, func(p *Place) bool { return p.ID == id }); i >= 0 {
		return c.Places[i]
	}
	return nil
}

// anew lets what was too large be gone through once more, in one library or with "" in all. is says that there was something.
func (c *Connection) anew(drive string) (is bool) {
	for _, p := range c.Places {
		if p.State == TooMany && (drive == "" || p.Drive == drive) {
			p.State, is = "", true
		}
	}
	return is
}

// Keeper has the connections of all persons.
type Keeper struct {
	o    Options
	wake chan string

	write sync.Mutex // held while a connection is changed
	mu    sync.Mutex
	live  map[string]*live
	signs map[string]*signIn
}

// live is what is known of a connection while the program runs.
type live struct {
	round sync.Mutex // held while its source is gone through, or its places are taken away
	files Source

	mu     sync.Mutex
	end    context.CancelFunc // of the round that runs
	access string             // never written anywhere
	ends   time.Time
	renews chan struct{} // closed when the renewal that runs has ended
	failed error         // the last one
	misses misses
}

var (
	// ErrNotTheirs is also said of what is not there.
	ErrNotTheirs = errors.New("there is no such connection of this person")
	// ErrNotRegistered says that nobody has said as whom Agenity comes to a source.
	ErrNotRegistered = errors.New("no registration for this source")
	// ErrWhole says that a person has to choose folders of what is their own.
	ErrWhole = errors.New("choose a folder, and not all that is yours")
	// ErrOther says that a sign-in came back with another account.
	ErrOther = errors.New("that is another account than the one of this connection")
)

// TokenKind is under which the renewal tokens lie in the vault.
const TokenKind = "document-source"

// New is a Keeper. Follow makes it work.
func New(o Options) *Keeper {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Rests == nil {
		o.Rests = func() bool { return false }
	}
	if o.Noted == nil {
		o.Noted = func(string, string) {}
	}
	return &Keeper{o: o, wake: make(chan string, 16), live: map[string]*live{}, signs: map[string]*signIn{}}
}

// Registration is as whom Agenity comes to a kind of source. carried says that it is the one of this release.
func (k *Keeper) Registration(ctx context.Context, kind string) (r Registration, carried bool, err error) {
	body, err := k.o.Store.Registration(ctx, kind)
	if err != nil {
		return r, false, err
	}
	if body != "" {
		if err := json.Unmarshal([]byte(body), &r); err != nil {
			return r, false, fmt.Errorf("sources: the registration of %s: %w", kind, err)
		}
	}
	if r.Client == "" {
		if at := k.o.Kinds[kind]; at != nil {
			r = at.Carried()
		}
		return r, r.Client != "", nil
	}
	return r, false, nil
}

// Kind is the service of this kind at which people sign in, nil when Agenity has none.
func (k *Keeper) Kind(kind string) Kind { return k.o.Kinds[kind] }

// here says how the service of a connection is called, and whether it can be asked now.
func (k *Keeper) here(kind string, sites bool) (name string, on bool) {
	name, on = kind, true
	if k.o.Here != nil {
		name, on = k.o.Here(kind, sites)
	}
	return name, on && k.o.Kinds[kind] != nil
}

// Register writes it down. One without a client takes the one of this release again.
func (k *Keeper) Register(ctx context.Context, kind string, r Registration) error {
	if k.o.Kinds[kind] == nil {
		return ErrNotRegistered
	}
	body, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return k.o.Store.SetRegistration(ctx, kind, string(body))
}

func (k *Keeper) all(ctx context.Context) ([]*Connection, error) {
	rows, err := k.o.Store.Connections(ctx)
	if err != nil {
		return nil, err
	}
	var all []*Connection
	for _, r := range rows {
		c := &Connection{}
		if err := json.Unmarshal([]byte(r.Body), c); err != nil {
			return nil, fmt.Errorf("sources: the connection %s: %w", r.ID, err)
		}
		c.ID, c.Since = r.ID, r.Since
		all = append(all, c)
	}
	return all, nil
}

func (k *Keeper) get(ctx context.Context, id string) (*Connection, error) {
	all, err := k.all(ctx)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(all, func(c *Connection) bool { return c.ID == id }); i >= 0 {
		return all[i], nil
	}
	return nil, ErrNotTheirs
}

// theirs is a connection for the person whose it is. For everybody else it is not there.
func (k *Keeper) theirs(ctx context.Context, person, id string) (*Connection, error) {
	c, err := k.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if now, here := k.o.Owners.Whose(id); !here || now != person {
		return nil, ErrNotTheirs
	}
	return c, nil
}

// change writes a connection as do leaves it, together with what has changed in its places.
func (k *Keeper) change(ctx context.Context, id string, do func(*Connection) error, changes ...persistence.SourceChange) error {
	k.write.Lock()
	defer k.write.Unlock()
	c, err := k.get(ctx, id)
	if err != nil {
		return err
	}
	if err := do(c); err != nil {
		return err
	}
	return k.take(ctx, c, changes...)
}

func (k *Keeper) take(ctx context.Context, c *Connection, changes ...persistence.SourceChange) error {
	body, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return k.o.Store.Take(ctx, persistence.SourceConnection{ID: c.ID, Since: c.Since, Body: string(body)}, changes...)
}

func (k *Keeper) of(c *Connection) *live {
	k.mu.Lock()
	defer k.mu.Unlock()
	l := k.live[c.ID]
	if l == nil {
		l = &live{}
		id := c.ID
		switch kind := k.o.Kinds[c.Kind]; {
		case c.Kind != Given:
			its := gate{on: func() bool { _, on := k.here(c.Kind, c.Ask.Sites); return on }}
			if kind != nil {
				its.at = kind.As(func(ctx context.Context, refused bool) (string, error) { return k.access(ctx, l, id, refused) })
			}
			l.files = its
		case k.o.Services != nil:
			l.files = k.o.Services.As(c.Account.Key, id, func() (string, error) { return k.whoseNow(id) })
		}
		k.live[c.ID] = l
	}
	return l
}

// whoseNow is with whose account a connected service is asked.
func (k *Keeper) whoseNow(id string) (person string, err error) {
	if k.o.Rests() {
		return "", &Trouble{State: Resting}
	}
	person, here := k.o.Owners.Whose(id)
	if !here {
		return "", ErrNotTheirs
	}
	return person, nil
}

// Rests says whether all connections rest now.
func (k *Keeper) Rests() bool { return k.o.Rests() }

// access is the token that is good now, and every question to a source asks for it. A renewal goes on when whoever waits for it does not
// wait any longer: the new token is there once.
func (k *Keeper) access(ctx context.Context, l *live, id string, refused bool) (string, error) {
	if k.o.Rests() {
		return "", &Trouble{State: Resting}
	}
	l.mu.Lock()
	if l.access != "" && !refused && k.o.Now().Before(l.ends.Add(-time.Minute)) {
		defer l.mu.Unlock()
		return l.access, nil
	}
	if l.renews == nil {
		l.renews = make(chan struct{})
		go func() {
			ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
			defer cancel()
			access, ends, err := k.renew(ctx, id)
			l.mu.Lock()
			defer l.mu.Unlock()
			l.access, l.ends, l.failed = access, ends, err
			close(l.renews)
			l.renews = nil
		}()
	}
	done := l.renews
	l.mu.Unlock()
	select {
	case <-ctx.Done():
		return "", &Trouble{State: Silent, Says: "the sign-in is not renewed yet"}
	case <-done:
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.access, l.failed
}

func (k *Keeper) renew(ctx context.Context, id string) (access string, ends time.Time, err error) {
	c, err := k.get(ctx, id)
	if err != nil {
		return "", ends, err
	}
	if c.State == SignedOut {
		return "", ends, &Trouble{State: SignedOut}
	}
	renewal, err := k.o.Vault.GetValue(c.Token, connectors.At(k.o.Kinds[c.Kind].At()))
	if err != nil {
		return "", ends, k.signedOut(ctx, id, &Trouble{State: SignedOut, Says: "its key is not in the vault"})
	}
	g, err := k.o.Kinds[c.Kind].Renew(ctx, c.Ask, renewal)
	if err != nil {
		if s := StateOf(err); s == SignedOut || s == Registered {
			return "", ends, k.signedOut(ctx, id, err)
		}
		return "", ends, err
	}
	// The new one is kept before it is used: after that the old one can be worth nothing.
	if err := k.o.Vault.Replace(c.Token, g.Renewal); errors.Is(err, vault.ErrGone) { // its person has ended it meanwhile
		return "", ends, ErrNotTheirs
	} else if err != nil {
		return "", ends, err
	}
	return g.Access, g.Ends, nil
}

// signedOut notes it, so nobody asks again before the person has signed in.
func (k *Keeper) signedOut(ctx context.Context, id string, why error) error {
	if err := k.change(ctx, id, func(c *Connection) error { c.State = StateOf(why); return nil }); err != nil {
		return err
	}
	return why
}

// connects makes a connection of a sign-in, or gives the one that there is its new key.
func (k *Keeper) connects(ctx context.Context, s *signIn, g *Grant) error {
	if k.o.Rests() { // somebody else can have come since it was begun
		return &Trouble{State: Resting}
	}
	if _, on := k.here(s.kind, s.ask.Sites); !on { // it was switched off since
		return errOff
	}
	k.write.Lock()
	defer k.write.Unlock()
	all, err := k.all(ctx)
	if err != nil {
		return err
	}
	var c *Connection
	for _, is := range all {
		person, _ := k.o.Owners.Whose(is.ID)
		same := person == s.person && is.Kind == s.kind && is.Account.Key == g.Account.Key
		if s.again == is.ID && !same {
			return ErrOther
		}
		if s.again == is.ID || s.again == "" && same && is.Ask.Sites == s.ask.Sites {
			c = is
		}
	}
	if s.again != "" && c == nil {
		return ErrNotTheirs
	}
	fresh := c == nil
	if fresh {
		c = &Connection{ID: rand.Text()[:12], Since: k.o.Now(), Person: s.person, Kind: s.kind, Rules: memory.ReadingRules(), Feeds: map[string]*Feed{}}
		if err := k.o.Owners.Own(c.ID, s.person); err != nil { // before anything of it is there
			return err
		}
	}
	c.Account, c.Ask, c.State, c.Until = g.Account, s.ask, "", time.Time{}
	if !k.o.Vault.Has(c.Token) {
		c.Token = ""
	}
	there := []string{connectors.OriginOf(k.o.Kinds[s.kind].At())}
	if c.Token, err = k.o.Vault.SetFor(c.Token, TokenKind, "", "", g.Renewal, there, func(string) error { return nil }); err == nil {
		if err = k.take(ctx, c); err != nil && fresh {
			_ = k.o.Vault.Delete(c.Token) // a key to nothing
		}
	}
	if err != nil {
		if fresh {
			k.o.Owners.Disown(c.ID)
		}
		return err
	}
	l := k.of(c)
	l.mu.Lock()
	l.access, l.ends = g.Access, g.Ends
	l.mu.Unlock()
	if fresh {
		k.o.Noted("connected", s.person)
	}
	k.Soon(c.ID)
	return nil
}

// Services are the connected services from which a person can choose folders.
func (k *Keeper) Services(person string) []Service {
	if k.o.Services == nil {
		return []Service{}
	}
	return append([]Service{}, k.o.Services.All(person)...)
}

// Add makes a connection to one of them, for a person whose account opens it. A second time it is the one that there is.
func (k *Keeper) Add(ctx context.Context, person, service string) (id string, err error) {
	if k.o.Rests() {
		return "", &Trouble{State: Resting}
	}
	all := k.Services(person)
	i := slices.IndexFunc(all, func(s Service) bool { return s.ID == service })
	if i < 0 {
		return "", &Trouble{State: Off}
	}
	id = rand.Text()[:12]
	if _, err := k.o.Services.As(service, id, func() (string, error) { return person, nil }).Folders(ctx, id, ""); err != nil {
		return "", err
	}
	k.write.Lock()
	defer k.write.Unlock()
	there, err := k.all(ctx)
	if err != nil {
		return "", err
	}
	for _, c := range there {
		if now, here := k.o.Owners.Whose(c.ID); here && now == person && c.Kind == Given && c.Account.Key == service {
			return c.ID, nil
		}
	}
	if err := k.o.Owners.Own(id, person); err != nil { // before anything of it is there
		return "", err
	}
	if err := k.take(ctx, &Connection{ID: id, Since: k.o.Now(), Person: person, Kind: Given, Account: Account{Key: service, Name: all[i].Name}, Rules: memory.ReadingRules()}); err != nil {
		k.o.Owners.Disown(id)
		return "", err
	}
	k.o.Noted("connected", person)
	return id, nil
}

// With are the persons who have connected one of these services.
func (k *Keeper) With(ctx context.Context, services ...string) (persons []string, err error) {
	all, err := k.all(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range all {
		if person, here := k.o.Owners.Whose(c.ID); here && c.Kind == Given && slices.Contains(services, c.Account.Key) {
			persons = append(persons, person)
		}
	}
	return persons, nil
}

// SignedIn are the persons who have a connection of this kind, for what is theirs or for sites too, as sites says.
func (k *Keeper) SignedIn(ctx context.Context, kind string, sites ...bool) (persons []string, err error) {
	all, err := k.all(ctx)
	if err != nil {
		return nil, err
	}
	for _, c := range all {
		if person, here := k.o.Owners.Whose(c.ID); here && kind != Given && c.Kind == kind && slices.Contains(sites, c.Ask.Sites) {
			persons = append(persons, person)
		}
	}
	return persons, nil
}

// Gone ends the connections of all persons to the services of a connector, with what was read there, but for those that it still has. They are
// found among the connections and not among the services: nobody here knows any more what the connector had once.
func (k *Keeper) Gone(ctx context.Context, connector string, still ...string) error {
	all, err := k.all(ctx)
	if err != nil {
		return err
	}
	for _, c := range all {
		if of, _, _ := strings.Cut(c.Account.Key, "/"); c.Kind != Given || of != connector || slices.Contains(still, c.Account.Key) {
			continue
		}
		if _, err := k.endsNow(ctx, c); err != nil && !errors.Is(err, ErrNotTheirs) { // its person was faster
			return err
		}
	}
	return nil
}

// Settles takes away what has no connection: the keys of one whose making was broken off. It is called once, before anybody asks.
func (k *Keeper) Settles(ctx context.Context) error {
	all, err := k.all(ctx)
	if err != nil {
		return err
	}
	for _, key := range k.o.Vault.ListByProvider(TokenKind) {
		if !slices.ContainsFunc(all, func(c *Connection) bool { return c.Token == key.ID }) {
			if err := k.o.Vault.Delete(key.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// Drives are the libraries from which a person can choose.
func (k *Keeper) Drives(ctx context.Context, person, id, site string) ([]Drive, error) {
	c, err := k.theirs(ctx, person, id)
	if err != nil {
		return nil, err
	}
	return k.of(c).files.Drives(ctx, site)
}

// Folders are those in a folder of a library.
func (k *Keeper) Folders(ctx context.Context, person, id, drive, in string) ([]Folder, error) {
	c, err := k.theirs(ctx, person, id)
	if err != nil {
		return nil, err
	}
	return k.of(c).files.Folders(ctx, drive, in)
}

// Choose adds a folder to what a project knows. folder "" is a whole library of a site.
func (k *Keeper) Choose(ctx context.Context, person, id string, p Place) error {
	c, err := k.theirs(ctx, person, id)
	if err != nil {
		return err
	}
	if p.Project == "" || p.Drive == "" || c.Kind == Given && p.Drive != id {
		return ErrNotTheirs
	}
	if c.Kind == Given { // all that is there is a folder too
		p.Folder = strings.TrimSuffix(p.Folder, Top) + Top
	}
	if p.Folder == "" {
		own, err := k.of(c).files.Drives(ctx, "")
		if err != nil && StateOf(err) != Vanished { // somebody can have nothing of their own there
			return err
		}
		if slices.ContainsFunc(own, func(d Drive) bool { return d.ID == p.Drive }) {
			return ErrWhole
		}
	}
	p = Place{ID: rand.Text()[:12], Project: p.Project, Drive: p.Drive, Folder: p.Folder, Title: p.Title, URL: p.URL, New: true}
	err = k.change(ctx, id, func(c *Connection) error {
		if !slices.ContainsFunc(c.Places, func(o *Place) bool { return o.Project == p.Project && o.Drive == p.Drive && o.Folder == p.Folder }) {
			c.Places = append(c.Places, &p)
		}
		return nil
	})
	k.Soon(id)
	return err
}

// Answer is what a person says when much has gone at once: they are gone, or look again.
func (k *Keeper) Answer(ctx context.Context, person, id, place string, gone bool) error {
	if _, err := k.theirs(ctx, person, id); err != nil {
		return err
	}
	err := k.change(ctx, id, func(c *Connection) error {
		p := c.place(place)
		if p == nil {
			return ErrNotTheirs
		}
		p.Agreed, p.New = gone && p.State != "", true // both go through all of it
		return nil
	})
	k.Soon(id)
	return err
}

// Leave takes a folder away, and what was read in it. gone is how many documents went.
func (k *Keeper) Leave(ctx context.Context, person, id, place string) (gone int, err error) {
	c, err := k.theirs(ctx, person, id)
	if err != nil {
		return 0, err
	}
	l := k.of(c)
	l.stops()
	l.round.Lock()
	defer l.round.Unlock()
	if gone, err = k.leaves(ctx, id, place); err == nil {
		k.log(id, k.o.Store.Wipe(ctx))
		k.Soon(id)
	}
	return gone, err
}

func (k *Keeper) leaves(ctx context.Context, id, place string) (gone int, err error) {
	c, err := k.get(ctx, id)
	if err != nil {
		return 0, err
	}
	p := c.place(place)
	if p == nil {
		return 0, ErrNotTheirs
	}
	items, err := k.o.Store.Items(ctx, place)
	if err != nil {
		return 0, err
	}
	// First out of the memory: when this breaks off, the folder still stands there and can be taken away again.
	if gone, err = k.forgets(ctx, c, p, items); err != nil {
		return gone, err
	}
	return gone, k.change(ctx, id, func(c *Connection) error {
		c.Places = slices.DeleteFunc(c.Places, func(o *Place) bool { return o.ID == place })
		if !slices.ContainsFunc(c.Places, func(o *Place) bool { return o.Drive == p.Drive }) {
			delete(c.Feeds, p.Drive)
		}
		c.anew(p.Drive) // the rest can be little enough now
		return nil
	}, persistence.SourceChange{Place: place, All: true})
}

// Receipt says what went with a connection.
type Receipt struct {
	Documents int  `json:"documents"`
	Folders   int  `json:"folders"`
	Key       bool `json:"key"` // it is destroyed
}

// Disconnect ends a connection: the key first, then what was read, then the connection itself.
func (k *Keeper) Disconnect(ctx context.Context, person, id string) (*Receipt, error) {
	c, err := k.theirs(ctx, person, id)
	if err != nil {
		return nil, err
	}
	return k.endsNow(ctx, c)
}

// endsNow does not wait for the round that runs: it ends it.
func (k *Keeper) endsNow(ctx context.Context, c *Connection) (*Receipt, error) {
	l := k.of(c)
	l.stops()
	l.round.Lock()
	defer l.round.Unlock()
	return k.ends(ctx, c.ID)
}

func (k *Keeper) ends(ctx context.Context, id string) (*Receipt, error) {
	c, err := k.get(ctx, id)
	if err != nil {
		return nil, err
	}
	person, _ := k.o.Owners.Whose(id)
	if err := k.destroys(c); err != nil {
		return nil, err
	}
	if err := k.change(ctx, id, func(c *Connection) error { c.State = SignedOut; return nil }); err != nil {
		return nil, err
	}
	l := k.of(c)
	l.mu.Lock()
	l.access = ""
	l.mu.Unlock()
	r := &Receipt{Key: c.Token != ""}
	for _, p := range c.Places {
		n, err := k.leaves(ctx, id, p.ID)
		if err != nil {
			return nil, err
		}
		r.Documents, r.Folders = r.Documents+n, r.Folders+1
	}
	if err := k.removes(ctx, id); err != nil {
		return nil, err
	}
	k.log(id, k.o.Store.Wipe(ctx))
	k.mu.Lock()
	delete(k.live, id)
	k.mu.Unlock()
	k.o.Owners.Disown(id)
	k.o.Noted("disconnected", person)
	return r, nil
}

// removes is the last step of an end. Somebody can have signed in again meanwhile, and that key goes too.
func (k *Keeper) removes(ctx context.Context, id string) error {
	k.write.Lock()
	defer k.write.Unlock()
	c, err := k.get(ctx, id)
	if err != nil {
		return err
	}
	if err := k.destroys(c); err != nil {
		return err
	}
	var places []string
	for _, p := range c.Places {
		places = append(places, p.ID)
	}
	return k.o.Store.RemoveConnection(ctx, id, places)
}

// destroys takes the key of a connection out of the vault, when there is one.
func (k *Keeper) destroys(c *Connection) error {
	if !k.o.Vault.Has(c.Token) {
		return nil
	}
	return k.o.Vault.Delete(c.Token)
}

// stops ends the round that runs.
func (l *live) stops() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.end != nil {
		l.end()
	}
}

// NeedsSignIn says that a connection in this state goes on once its person has signed in again.
func NeedsSignIn(state string) bool {
	return slices.Contains([]string{SignedOut, Admin, Refused, Registered}, state)
}

// View is a connection as its person sees it.
type View struct {
	ID      string      `json:"id"`
	Kind    string      `json:"kind"`
	At      string      `json:"at,omitempty"` // what the service is called at which they have signed in
	Account string      `json:"account"`
	Service string      `json:"service,omitempty"` // the connected service, of one of these
	Sites   bool        `json:"sites,omitempty"`
	State   string      `json:"state,omitempty"`
	Until   time.Time   `json:"until,omitzero"`
	Read    time.Time   `json:"read,omitzero"`
	Reads   bool        `json:"reads,omitempty"` // at this moment
	Places  []PlaceView `json:"places"`
	Beside  []PlaceView `json:"beside,omitempty"` // folders that they chose for other projects, also for one that is not there any more
}

// PlaceView is a folder in it.
type PlaceView struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Project string `json:"project,omitempty"` // of one in Beside
	URL     string `json:"url,omitempty"`
	Whole   bool   `json:"whole,omitempty"`
	New     bool   `json:"new,omitempty"`
	State   string `json:"state,omitempty"`
	Goes    int    `json:"goes,omitempty"`
	Of      int    `json:"of,omitempty"`
	Files   int    `json:"files"`
	Unread  int    `json:"unread"`
}

// Theirs are the connections of a person, with the folders of one project.
func (k *Keeper) Theirs(ctx context.Context, person, project string) ([]View, error) {
	all, err := k.all(ctx)
	if err != nil {
		return nil, err
	}
	views := []View{}
	for _, c := range all {
		if now, here := k.o.Owners.Whose(c.ID); !here || now != person {
			continue
		}
		v := View{ID: c.ID, Kind: c.Kind, Account: c.Account.Name, Sites: c.Ask.Sites, State: c.State, Read: c.Read, Places: []PlaceView{}}
		if c.Kind == Given {
			v.Service = c.Account.Key
		}
		if c.State == Busy {
			v.Until = c.Until
		}
		if c.Kind != Given {
			name, on := k.here(c.Kind, c.Ask.Sites)
			if v.At = name; !on {
				v.State, v.Until = Off, time.Time{}
			} else if v.State == Off { // the next round notes it
				v.State = ""
			}
		}
		if k.o.Rests() { // whatever else is with it
			v.State = Resting
		}
		l := k.of(c)
		l.mu.Lock()
		v.Reads = l.end != nil
		l.mu.Unlock()
		for _, p := range c.Places {
			is := PlaceView{ID: p.ID, Title: p.Title, URL: p.URL, Whole: p.Folder == "", New: p.New, State: p.State, Goes: p.Goes, Of: p.Of}
			if is.Files, is.Unread, err = k.o.Store.Count(ctx, p.ID); err != nil {
				return nil, err
			}
			if p.Project != project {
				is.Project = p.Project
				v.Beside = append(v.Beside, is)
				continue
			}
			v.Places = append(v.Places, is)
		}
		views = append(views, v)
	}
	return views, nil
}

// log writes what went wrong, for whoever runs this Agenity: a state and the words of the source, never a name.
func (k *Keeper) log(id string, err error) {
	if err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintf(os.Stderr, "sources: connection %s: %v\n", id, err)
	}
}
