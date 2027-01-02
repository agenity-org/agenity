// Package signedin keeps the sign-ins of people at the services that they connect (docs/adr/0090). The protocol is in
// internal/connectors/there, and here is what stays of a sign-in: whose account it is, the key that opens the service now, and what
// renews it.
//
// The store of accounts has two entries for each. One is the account, which everybody in Agenity handles as any other, and its value is
// only a word that stands for the sign-in. The other one has the keys in it, and nobody reads it but this package. So a key is in one
// place, it is renewed in one place, and no way through Agenity but the transport to the service itself ever has it.
package signedin

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/vault"
)

const (
	// BeginLasts is how long a person can take for a sign-in.
	BeginLasts = 10 * time.Minute
	mostBegun  = 200
	early      = time.Minute // before its end a key is renewed
)

// Options are what a Keeper needs from around it.
type Options struct {
	Vault *vault.Vault
	// Home is the address at which people open this Agenity, "" when it does not know it, and Open says that everybody can read there.
	Home string
	Open bool
	// Item finds a connector as it stands now.
	Item func(id string) (connectors.Item, bool)
	// Stores keeps an account of a person, and Removes takes one away that has just been stored.
	Stores  func(person, kind, label, value string, hosts []string) (id string, err error)
	Removes func(id string)
	Clock   func() time.Time // nil: that of the computer
}

// Keeper has all sign-ins of this Agenity. Its methods can be called at the same time.
type Keeper struct {
	o     Options
	mu    sync.Mutex // nothing of the store of accounts or of the shelf is asked while it is held: both ask here
	all   map[string]*grant
	begun map[string]*begun
	ends  sync.WaitGroup
}

// grant is one sign-in.
type grant struct {
	id  string        // of its entry in the store
	one chan struct{} // whoever has put something in there is the only one who changes what is kept
	kept
	wants []string // what the service wanted to be allowed beside that
}

// kept is what the store has of it. Opens, Renews and the secret of Client are never anywhere else.
type kept struct {
	Word      string       `json:"word"` // the value of the account
	Account   string       `json:"account"`
	Connector string       `json:"connector"`
	Door      there.Door   `json:"door"`
	Client    there.Client `json:"client"`
	Back      string       `json:"back"`
	Opens     string       `json:"opens"`
	Renews    string       `json:"renews,omitempty"`
	Due       time.Time    `json:"due,omitzero"`   // when it is renewed
	Until     time.Time    `json:"until,omitzero"` // when it ends, as the service says
	Scopes    []string     `json:"scopes,omitempty"`
	Ended     bool         `json:"ended,omitempty"`
}

// begun is a sign-in that is under way.
type begun struct {
	Want
	there.Begun
	stands string
	until  time.Time
}

// Open reads what is kept. A sign-in whose account is gone is ended.
func Open(o Options) (*Keeper, error) {
	if o.Clock == nil {
		o.Clock = time.Now
	}
	k := &Keeper{o: o, all: map[string]*grant{}, begun: map[string]*begun{}}
	for _, c := range o.Vault.ListByProvider(vault.ThereKey) {
		g := &grant{id: c.ID, one: make(chan struct{}, 1)}
		is, err := o.Vault.GetValue(c.ID, connectors.At(c.Label))
		if err == nil {
			err = json.Unmarshal([]byte(is), &g.kept)
		}
		if err != nil { // its account stays and does not work, so its person sees that
			fmt.Fprintf(os.Stderr, "[sign-in there] what came of a sign-in cannot be read: %v\n", err)
			continue
		}
		if !o.Vault.Has(g.Account) {
			k.end(g)
			continue
		}
		k.all[g.Word] = g
	}
	return k, nil
}

// Close waits until what was taken away is ended at its service.
func (k *Keeper) Close() { k.ends.Wait() }

// Now implements connectors.Guests.
func (k *Keeper) Now(ctx context.Context, word, to, refused string) (now string, is bool, err error) {
	k.mu.Lock()
	g := k.all[word]
	k.mu.Unlock()
	if g == nil {
		return "", false, nil
	}
	select { // whoever comes while it is renewed waits for that, and takes the same
	case g.one <- struct{}{}:
		defer func() { <-g.one }()
	case <-ctx.Done():
		return "", true, ctx.Err()
	}
	name := k.name(g.Connector)
	if connectors.OriginOf(to) != connectors.OriginOf(g.Door.Service) {
		return "", true, &connectors.NotIn{Says: "The sign-in at " + name + " was for another address than the one that it has now.", Again: true}
	}
	late := !g.Due.IsZero() && !k.o.Clock().Before(g.Due)
	switch {
	case g.Ended:
		return "", true, ended(name)
	case refused != "" && refused != g.Opens, refused == "" && (!late || g.Renews == ""):
		return g.Opens, true, nil
	case g.Renews == "":
		k.keeps(g, func(is *kept) { is.Ended = true })
		return "", true, ended(name)
	}
	// Once it is asked for, it counts for everybody: the one before is spent, whether who asked still waits or not.
	key, err := k.way(g.Connector).Renews(context.WithoutCancel(ctx), g.Door, g.Client, g.Renews)
	if err == nil && steps.Fits([]byte(key.Opens)) != nil {
		err = errShort
	}
	switch {
	case errors.Is(err, there.ErrEnded):
		k.keeps(g, func(is *kept) { is.Ended = true })
		return "", true, ended(name)
	case err != nil && refused == "" && k.o.Clock().Before(g.Until):
		return g.Opens, true, nil
	case err != nil:
		return "", true, &connectors.NotIn{Says: "The sign-in at " + name + " could not be renewed. " + err.Error()}
	}
	k.keeps(g, func(is *kept) { is.takes(key, k.o.Clock()) })
	return g.Opens, true, nil
}

var errShort = there.No("It gives a key that is so short that nobody could take it out of an answer.")

func ended(name string) error {
	return &connectors.NotIn{Says: name + " has ended the sign-in.", Again: true}
}

func (is *kept) takes(key there.Key, now time.Time) {
	is.Opens, is.Renews, is.Until, is.Scopes, is.Due = key.Opens, key.Renews, key.Ends, key.Scopes, time.Time{}
	if !key.Ends.IsZero() {
		is.Due = key.Ends.Add(-min(early, key.Ends.Sub(now)/5))
	}
}

// keeps changes what is kept and writes it down. The caller is the only one who changes this sign-in now.
func (k *Keeper) keeps(g *grant, change func(*kept)) {
	next := g.kept
	change(&next)
	k.mu.Lock()
	g.kept = next
	k.mu.Unlock()
	b, err := json.Marshal(next)
	if err == nil {
		err = k.o.Vault.Replace(g.id, string(b))
	}
	if err != nil { // it goes on as long as Agenity runs, and after that its person signs in again
		fmt.Fprintf(os.Stderr, "[sign-in there] what came of a renewal for %s cannot be written down: %v\n", g.Connector, err)
	}
}

// Wants implements connectors.Guests.
func (k *Keeper) Wants(word string, scopes []string) error {
	k.mu.Lock()
	g := k.all[word]
	name := ""
	if g != nil {
		g.wants, name = scopes, g.Connector
	}
	k.mu.Unlock()
	// What exactly it wants is in its own words, and those are for the page and not for whoever reads this sentence.
	return &connectors.NotIn{Says: k.name(name) + " does not allow this with the sign-in that is there.", Again: true}
}

// Hosts implements connectors.Guests: those of the sign-ins that are there, and of those that somebody has just begun.
func (k *Keeper) Hosts(connector string) (all []string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	add := func(of string, d there.Door) {
		if of != connector {
			return
		}
		for _, at := range append(d.Goes(), d.Authorize) {
			if host := connectors.OriginOf(at); !slices.Contains(all, host) {
				all = append(all, host)
			}
		}
	}
	for _, g := range k.all {
		add(g.Connector, g.Door)
	}
	for _, b := range k.begun {
		if k.o.Clock().Before(b.until) {
			add(b.Connector, b.Door)
		}
	}
	return all
}

// State is how it is with a sign-in, for the page.
type State struct {
	Host   string   `json:"host"`
	Ended  bool     `json:"ended,omitempty"`
	Wants  []string `json:"wants,omitempty"` // what it is not allowed, and the service asked for
	Scopes []string `json:"scopes,omitempty"`
}

// Of is the state of this account. is says whether it came of a sign-in at all.
func (k *Keeper) Of(account string) (s State, is bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	g := k.of(account)
	if g == nil {
		return s, false
	}
	return State{g.Door.Host(), g.Ended, g.wants, g.Scopes}, true
}

func (k *Keeper) of(account string) *grant {
	for _, g := range k.all {
		if account != "" && g.Account == account {
			return g
		}
	}
	return nil
}

// End is called when an account was taken away. What came of its sign-in is ended at the service too, where it has a way for that.
func (k *Keeper) End(account string) {
	k.mu.Lock()
	g := k.of(account)
	if g != nil {
		delete(k.all, g.Word)
	}
	k.mu.Unlock()
	if g != nil {
		k.end(g)
	}
}

// end takes a sign-in out of the store and ends it there. If a renewal is under way, it ends what comes of that.
func (k *Keeper) end(g *grant) {
	k.ends.Go(func() {
		g.one <- struct{}{}
		was := g.kept
		k.mu.Lock()
		g.kept.Ended = true // for who waits for it
		k.mu.Unlock()
		<-g.one
		if err := k.o.Vault.Delete(g.id); err != nil {
			fmt.Fprintf(os.Stderr, "[sign-in there] what is left of a sign-in cannot be destroyed: %v\n", err)
		}
		k.revokes(was.Connector, was.Door, was.Client, there.Key{Opens: was.Opens, Renews: was.Renews})
	})
}

// revokes ends keys at the service. When it does not answer, they end there by themselves.
func (k *Keeper) revokes(connector string, d there.Door, c there.Client, key there.Key) {
	way, ctx := k.way(connector), context.Background()
	_ = way.Ends(ctx, d, c, key.Renews, there.ThatRenews)
	_ = way.Ends(ctx, d, c, key.Opens, there.ThatOpens)
}

func (k *Keeper) way(connector string) there.Way {
	it, _ := k.o.Item(connector)
	return it.ToThere()
}

func (k *Keeper) name(connector string) string {
	it, _ := k.o.Item(connector)
	return cmp.Or(it.Name, "The service")
}

// Back is the path to which a service sends the browser, and Document the one where it can read what Agenity is.
const (
	Back     = "/api/v1/connectors/signed-in"
	Document = "/api/v1/connectors/client"
)

var (
	// ErrHome: Agenity does not know at which address people open it, so nobody can send them back.
	ErrHome = errors.New("Agenity does not know at which address people open it, so nobody can send you back after a sign-in. Start it with AGENITY_PUBLIC_URL set to that address.")
	// ErrClient: the service takes only a program that somebody has made known there by hand.
	ErrClient = errors.New("It takes only programs that somebody has registered there. Register one for Agenity, and type its client ID here.")
)

// Home is the address at which people open this Agenity, "" when it does not know it.
func (k *Keeper) Home() string { return k.o.Home }

// Describes is the document that says what Agenity is, for a service that takes one. is says whether there is one here.
func (k *Keeper) Describes() (is map[string]any, here bool) {
	if !k.o.Open || !strings.HasPrefix(k.o.Home, "https://") {
		return nil, false
	}
	return there.Describes(k.o.Home+Document, k.o.Home+Back, "none"), true
}

// Want is what a person wants when they press the button.
type Want struct {
	Person    string
	Connector string
	Kind      string // the account that the connector asks for
	Name      string // how it is called then
	Account   string // the one that gets a new sign-in, "" for another one
	ID        string // of the client, and its secret, when the person has typed them
	Secret    string
}

// Asks is the door with all that is wanted for this account: what it was allowed before, and what the service has wanted since.
func (k *Keeper) Asks(d there.Door, account string) there.Door {
	k.mu.Lock()
	defer k.mu.Unlock()
	if g := k.of(account); g != nil {
		d = d.And(g.Scopes).And(g.wants)
	}
	return d
}

// Types says whether a person has to type a client for this door.
func (k *Keeper) Types(ctx context.Context, connector string, d there.Door) bool {
	_, has := k.known(connector, d)
	return !has && !k.reads(ctx, connector, d) && d.Register == ""
}

// known is the client as which Agenity has come to this door before, for the same connector.
func (k *Keeper) known(connector string, d there.Door) (c there.Client, has bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, g := range k.all {
		old := g.Client
		if g.Connector != connector || g.Door.Issuer != d.Issuer || g.Door.Token != d.Token || g.Back != k.o.Home+Back || !old.Ends.IsZero() && !k.o.Clock().Before(old.Ends) {
			continue
		}
		if old.Typed || !g.Ended { // one that the service itself gave can be what it does not know any more
			c, has = old, true
		}
	}
	return c, has
}

// reads says whether the service can read at its door what Agenity is.
func (k *Keeper) reads(ctx context.Context, connector string, d there.Door) bool {
	home, err := url.Parse(k.o.Home)
	_, is := k.Describes()
	return d.Document && is && err == nil && k.way(connector).Where(ctx, home.Hostname()) == there.Outside
}

func (k *Keeper) client(ctx context.Context, w Want, d there.Door) (there.Client, error) {
	if w.ID != "" {
		return d.TypedClient(w.ID, w.Secret)
	}
	if c, has := k.known(w.Connector, d); has {
		return c, nil
	}
	if k.reads(ctx, w.Connector, d) {
		return there.Client{ID: k.o.Home + Document, Shows: "none"}, nil
	}
	if d.Register == "" {
		return there.Client{}, ErrClient
	}
	return k.way(w.Connector).Registers(ctx, d, k.o.Home+Back)
}

// Begins gives the address to which the browser goes, and what it has to bring back beside the answer. The person has read where
// the door is.
func (k *Keeper) Begins(ctx context.Context, w Want, d there.Door) (address, carries string, err error) {
	if k.o.Home == "" {
		return "", "", ErrHome
	}
	it, ok := k.o.Item(w.Connector)
	if !ok {
		return "", "", errGone
	}
	now := k.o.Clock()
	one := &begun{Want: w, Begun: there.Begun{Door: d}, stands: it.Stands(), until: now.Add(BeginLasts)}
	carries = rand.Text() + rand.Text()
	k.mu.Lock()
	for was, b := range k.begun {
		if !now.Before(b.until) {
			delete(k.begun, was)
		}
	}
	for len(k.begun) >= mostBegun {
		oldest := ""
		for was, b := range k.begun {
			if oldest == "" || b.until.Before(k.begun[oldest].until) {
				oldest = was
			}
		}
		delete(k.begun, oldest)
	}
	k.begun[carries] = one // from here the hosts of this door are among those of the connector
	k.mu.Unlock()
	c, err := k.client(ctx, w, d)
	var goes there.Begun
	if err == nil {
		address, goes, err = d.Begins(c, k.o.Home+Back)
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	if err != nil {
		delete(k.begun, carries)
		return "", "", err
	}
	one.Begun = goes
	return address, carries, nil
}

var errGone = errors.New("This connector is not there any more.")

// How a sign-in ended, in one word for the address of the page.
const (
	Yes      = "yes"
	No       = "no"       // the person did not agree there
	Stranger = "again"    // nobody here began it, or too long ago
	Changed  = "changed"  // the connector is another one since
	Failed   = "failed"   // the service did not do what it has to
	Silent   = "silent"   // it did not answer
	Unstored = "unstored" // Agenity could not keep it
)

// stops is that a sign-in goes no further, for a reason that the service has nothing to do with.
type stops struct{ connector, how string }

func (s stops) Error() string { return s.how }

// Returns takes what the browser brought back. how is one of the words above, and connector where the person goes on. theirs says whether
// the one who has begun it is here, and is who comes back as far as anybody can tell.
//
// Until the end of it somebody can be taken out, and the connector can go. So that is asked before the code becomes a key, before the key is
// kept, and once more when it is, for whoever took something away meanwhile could not see it yet. A key that is not kept is ended.
func (k *Keeper) Returns(ctx context.Context, carries string, says url.Values, theirs func(person string) bool) (connector, how string) {
	k.mu.Lock()
	one := k.begun[carries]
	if one == nil || one.State == "" || one.State != says.Get("state") || !k.o.Clock().Before(one.until) { // what somebody else sends here takes nothing away
		k.mu.Unlock()
		return "", Stranger
	}
	delete(k.begun, carries) // it is good once
	k.mu.Unlock()
	goesOn := func() error {
		it, ok := k.o.Item(one.Connector)
		switch {
		case !ok:
			return stops{"", Changed}
		case it.Stands() != one.stands:
			return stops{one.Connector, Changed}
		case !theirs(one.Person):
			return stops{"", Stranger}
		}
		return nil
	}
	key, err := there.Key{}, goesOn()
	if err == nil {
		key, err = k.way(one.Connector).Takes(ctx, one.Begun, says)
	}
	if err == nil && steps.Fits([]byte(key.Opens)) != nil {
		err = errShort
	}
	silent, stop := there.Silent{}, stops{}
	switch {
	case errors.As(err, &stop):
		return stop.connector, stop.how
	case errors.Is(err, there.ErrNo):
		return one.Connector, No
	case errors.Is(err, there.ErrStranger):
		return one.Connector, Stranger
	case errors.As(err, &silent):
		return one.Connector, Silent
	case err != nil:
		fmt.Fprintf(os.Stderr, "[sign-in there] %s: %v\n", one.Connector, err)
		return one.Connector, Failed
	}
	if err := k.stores(ctx, one, key, goesOn); err != nil {
		k.revokes(one.Connector, one.Door, one.Client, key)
		if errors.As(err, &stop) {
			return stop.connector, stop.how
		}
		fmt.Fprintf(os.Stderr, "[sign-in there] what came of a sign-in for %s cannot be kept: %v\n", one.Connector, err)
		return one.Connector, Unstored
	}
	return one.Connector, Yes
}

// stores keeps what came of a sign-in: as the account that had one before, or as another one.
func (k *Keeper) stores(ctx context.Context, one *begun, key there.Key, goesOn func() error) error {
	hosts := []string{connectors.OriginOf(one.Door.Service)}
	is := kept{Connector: one.Connector, Door: one.Door, Client: one.Client, Back: one.Begun.Back}
	is.takes(key, k.o.Clock())
	k.mu.Lock()
	g := k.of(one.Account)
	k.mu.Unlock()
	if g != nil {
		select {
		case g.one <- struct{}{}:
			defer func() { <-g.one }()
		case <-ctx.Done():
			return ctx.Err()
		}
		if err := goesOn(); err != nil { // and the account stays as it was. Whoever takes that away ends what comes now too, see end
			return err
		}
		if err := k.o.Vault.GiveFor(g.Account, hosts); err != nil {
			return err
		}
		is.Word, is.Account = g.Word, g.Account
		id, err := k.writes(g.id, is)
		if err != nil {
			return err
		}
		k.mu.Lock()
		g.id, g.kept, g.wants = id, is, nil
		k.mu.Unlock()
		return nil
	}
	if err := goesOn(); err != nil {
		return err
	}
	is.Word = connectors.NewWord()
	account, err := k.o.Stores(one.Person, one.Kind, one.Name, is.Word, hosts)
	if err != nil {
		return err
	}
	is.Account = account
	id, err := k.writes("", is)
	if err != nil {
		k.o.Removes(account)
		return err
	}
	k.mu.Lock()
	k.all[is.Word] = &grant{id: id, one: make(chan struct{}, 1), kept: is}
	k.mu.Unlock()
	if !k.o.Vault.Has(account) { // it was taken away before anybody knew what belongs to it
		k.End(account)
		return errTaken
	}
	if err := goesOn(); err != nil {
		k.o.Removes(account)
		k.End(account)
		return err
	}
	return nil
}

var errTaken = errors.New("the account was taken away at once")

// writes gives it an entry in the store, or the one with this ID another sign-in. What renews it goes to one address.
func (k *Keeper) writes(id string, is kept) (string, error) {
	b, err := json.Marshal(is)
	if err != nil {
		return "", err
	}
	return k.o.Vault.SetFor(id, vault.ThereKey, is.Door.Token, "", string(b), []string{connectors.OriginOf(is.Door.Token)}, func(string) error { return nil })
}
