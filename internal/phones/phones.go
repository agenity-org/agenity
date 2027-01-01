// Package phones is who may talk to this Agenity from a phone, and how a phone finds it.
//
// Agenity runs where nobody can reach it from outside: on a computer at home, behind the sign-in
// of a platform. So neither side opens a port. Agenity keeps a room of its own for phones on a
// hub, a phone calls there, and the line between the two is SSH: the hub carries bytes that it
// cannot read. A phone comes in once with a code that the page shows, and from then on with a key
// that it has made itself. See docs/adr/0020. An Agenity that has an address of its own, as on a
// platform, is that hub itself, for its own phones alone (docs/adr/0023).
package phones

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/rooms"
)

const (
	most    = 20               // phones of one person
	lasts   = 10 * time.Minute // a code on the screen
	ways    = 12               // that one phone has open at once
	keeps   = 30 * 24 * time.Hour
	noted   = time.Hour // how exact "last used" is after a restart
	longest = 60        // letters of a name
	file    = "phones.json"
)

// Options are what New needs.
type Options struct {
	Dir  string // where it is kept
	Hub  string // "" when this Agenity has none: then no phone finds it, or only under Address
	Home string // how a hub knows this Agenity that lets only some of them in
	ICE  []webrtc.ICEServer
	// Address is where phones reach what Door answers. With it the hub is not asked.
	Address string
	// Front is what answers there when others have their rooms in it too, and nil for one of its own.
	Front *rooms.Front
}

// Phone is a phone as the page shows it.
type Phone struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Added time.Time `json:"added"`
	Seen  time.Time `json:"seen"`
	Here  bool      `json:"here"` // it has a line now
}

type phone struct {
	ID    string    `json:"id"`
	Name  string    `json:"name,omitempty"`
	Key   string    `json:"key,omitempty"` // "" while the code waits
	Added time.Time `json:"added,omitzero"`
	Seen  time.Time `json:"seen,omitzero"`
	Rings bool      `json:"rings,omitempty"` // it wants to hear of new messages while its app is closed

	knock string // the name in the room of whoever has the code
	until time.Time
	noted time.Time // Seen in the file
}

// Phones are all of them. The codes are only in memory: whoever starts Agenity anew asks for
// another one.
type Phones struct {
	o    Options
	ctx  context.Context
	stop context.CancelFunc
	host *line.Host
	door *rooms.Front // nil without an address of its own

	letting sync.Mutex // the newest list goes last

	mu    sync.Mutex
	owner *rooms.Owner // nil until the first code
	kept  struct {
		Seed   []byte               `json:"seed"`
		Phones []*phone             `json:"phones"`
		Gone   map[string]time.Time `json:"gone,omitempty"` // names in the room that may not come in again
	}
	trouble string
}

// ErrNoHub: no phone can find this Agenity.
var ErrNoHub = errors.New("This Agenity has no hub, and a phone finds it there. Start it with --hub-url and the address of one, or with --direct-address when phones reach it itself.")

// ErrMost: there are too many.
var ErrMost = fmt.Errorf("There are %d phones, and there can be no more. Remove one that you do not use.", most)

// New reads who is known, and begins to wait for them.
func New(o Options) (*Phones, error) {
	p := &Phones{}
	if o.Address != "" {
		o.Hub, p.door = o.Address, cmp.Or(o.Front, rooms.NewFront())
	}
	o.Hub = strings.TrimRight(o.Hub, "/")
	if o.Hub != "" {
		if err := rooms.CheckHub(o.Hub); err != nil {
			return nil, err
		}
	}
	p.o = o
	b, err := os.ReadFile(filepath.Join(o.Dir, file))
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(b, &p.kept); err != nil {
			return nil, fmt.Errorf("the file with the phones cannot be read: %w", err)
		}
	}
	if len(p.kept.Seed) != ed25519.SeedSize {
		if len(p.kept.Phones) > 0 {
			return nil, errors.New("the file with the phones has no key")
		}
		p.kept.Seed = make([]byte, ed25519.SeedSize)
		_, _ = rand.Read(p.kept.Seed) // never fails
	}
	if p.host, err = line.NewHost(p.key()); err != nil {
		return nil, err
	}
	p.host.Most = ways
	p.host.OnKey = p.came
	p.ctx, p.stop = context.WithCancel(context.Background())
	context.AfterFunc(p.ctx, p.host.Close)
	for _, one := range p.kept.Phones {
		one.noted = one.Seen
		p.host.Admit(one.ID, one.Key)
	}
	if len(p.kept.Phones) > 0 {
		p.mu.Lock()
		p.openLocked()
		p.mu.Unlock()
	}
	return p, nil
}

func (p *Phones) key() ed25519.PrivateKey { return ed25519.NewKeyFromSeed(p.kept.Seed) }

// Serve answers what the phones ask, until Close. Who asks is known by the line (Asking).
func (p *Phones) Serve(handler http.Handler) {
	p.host.ServeHome(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, ok := line.Caller(r.Context()); ok {
			p.seen(id)
		}
		handler.ServeHTTP(w, r)
	}))
}

// Door answers the phones under Options.Address, and nobody else. It is nil without one.
func (p *Phones) Door() http.Handler {
	if p.door == nil {
		return nil
	}
	mux := http.NewServeMux()
	mux.Handle("/v2/rooms/", p.door)
	mux.HandleFunc("GET /phone", rooms.PhonePage)
	return mux
}

// Close ends all lines. The phones look for Agenity until it is back.
func (p *Phones) Close() { p.stop() }

// Hub is where the phones find this Agenity, "" for nowhere, and what is wrong with it now.
func (p *Phones) Hub() (address, trouble string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.o.Hub, p.trouble
}

// openLocked keeps the room from now on.
func (p *Phones) openLocked() {
	if p.owner != nil || p.o.Hub == "" {
		return
	}
	owner := rooms.NewOwner(rooms.Room{Hub: p.o.Hub, Key: p.key(), Home: p.o.Home, ICE: p.o.ICE, Front: p.door}, func(c net.Conn) { _ = p.host.Serve(c) })
	p.owner = owner
	go func() {
		_ = p.let(p.ctx) // Keep says what is wrong
		owner.Keep(p.ctx, func(err error) {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.trouble = ""; err != nil {
				p.trouble = err.Error()
			}
		})
	}()
}

// let tells the hub who may come in.
func (p *Phones) let(ctx context.Context) error {
	p.letting.Lock()
	defer p.letting.Unlock()
	p.mu.Lock()
	owner, list := p.owner, rooms.List{Gone: map[string]string{}}
	for _, one := range p.kept.Phones {
		if one.Key != "" || time.Now().Before(one.until) {
			list.Guests = append(list.Guests, one.room())
		}
	}
	for name, at := range p.kept.Gone {
		if time.Since(at) > keeps {
			delete(p.kept.Gone, name)
			continue
		}
		list.Gone[name] = rooms.Farewell(p.key(), name)
	}
	p.mu.Unlock()
	if owner == nil {
		return nil
	}
	return owner.Let(ctx, list)
}

func (one *phone) room() string {
	if one.Key != "" {
		return rooms.Of(one.Key)
	}
	return one.knock
}

// Invite makes the code with which one phone comes in, once. A code from before that nobody has
// used is good no more.
func (p *Phones) Invite(ctx context.Context) (link, id string, until time.Time, err error) {
	if p.o.Hub == "" {
		return "", "", until, ErrNoHub
	}
	token, sum := line.NewToken()
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	one := &phone{ID: hex.EncodeToString(b), knock: rooms.Name(rooms.KeyOf(token).Public().(ed25519.PublicKey)), until: time.Now().Add(lasts)}
	p.mu.Lock()
	p.forgetLocked(func(o *phone) bool { return o.Key == "" })
	if len(p.kept.Phones) >= most {
		p.mu.Unlock()
		return "", "", until, ErrMost
	}
	p.kept.Phones = append(p.kept.Phones, one)
	p.host.Expect(one.ID, sum, one.until)
	p.openLocked()
	p.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if err := p.let(ctx); err != nil {
		p.mu.Lock()
		p.forgetLocked(func(o *phone) bool { return o == one })
		p.mu.Unlock()
		p.letSoon()
		return "", "", until, fmt.Errorf("There is no code now: %w", err)
	}
	time.AfterFunc(time.Until(one.until), p.letSoon) // a code that nobody has used is gone then
	door := line.Door{To: "hub+" + p.o.Hub, As: one.ID, Token: token, Key: p.host.Fingerprint()}
	return p.o.Hub + "/phone#" + base64.RawURLEncoding.EncodeToString([]byte(door.String())), one.ID, one.until, nil
}

func (p *Phones) forgetLocked(which func(*phone) bool) {
	p.kept.Phones = slices.DeleteFunc(p.kept.Phones, func(one *phone) bool {
		if !which(one) {
			return false
		}
		if p.owner != nil {
			p.owner.Hold(one.room())
		}
		p.host.Drop(one.ID)
		return true
	})
}

// came is told by the line when a phone has used its code.
func (p *Phones) came(id, key string) {
	p.mu.Lock()
	i := slices.IndexFunc(p.kept.Phones, func(one *phone) bool { return one.ID == id })
	if i < 0 {
		p.mu.Unlock()
		return
	}
	one, now := p.kept.Phones[i], time.Now().UTC()
	one.Key, one.Name, one.Added, one.Seen, one.noted = key, "Phone", now, now, now
	err := p.saveLocked()
	p.mu.Unlock()
	if err != nil {
		fmt.Fprintf(os.Stderr, "[phones] a phone is connected, but only until Agenity ends: %v\n", err)
	}
	p.letSoon()
}

func (p *Phones) letSoon() {
	go func() {
		ctx, cancel := context.WithTimeout(p.ctx, 30*time.Second)
		defer cancel()
		_ = p.let(ctx) // when the hub does not hear it now, Keep says it again
	}()
}

func (p *Phones) seen(id string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, one := range p.kept.Phones {
		if one.ID != id {
			continue
		}
		if one.Seen = time.Now().UTC(); one.Seen.Sub(one.noted) > noted {
			one.noted = one.Seen
			_ = p.saveLocked() // it is only a time
		}
	}
}

// Asking is the phone that a request came from.
func (p *Phones) Asking(ctx context.Context) (Phone, bool) {
	id, ok := line.Caller(ctx)
	if !ok {
		return Phone{}, false
	}
	for _, one := range p.List() {
		if one.ID == id {
			return one, true
		}
	}
	return Phone{}, false
}

// List are the phones that are connected, the newest first, without a code that waits.
func (p *Phones) List() []Phone {
	p.mu.Lock()
	defer p.mu.Unlock()
	all := []Phone{}
	for _, one := range p.kept.Phones {
		if one.Key != "" {
			up, _ := p.host.Line(one.ID)
			all = append(all, Phone{one.ID, one.Name, one.Added, one.Seen, up})
		}
	}
	slices.SortStableFunc(all, func(a, b Phone) int { return cmp.Or(b.Added.Compare(a.Added), cmp.Compare(a.ID, b.ID)) })
	return all
}

// Name is how the person sees a phone in the list. The phone says it itself.
func (p *Phones) Name(id, name string) error {
	name = strings.Join(strings.Fields(strings.ToValidUTF8(name, "")), " ")
	if letters := []rune(name); len(letters) > longest {
		name = string(letters[:longest])
	}
	if name == "" {
		return nil
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, one := range p.kept.Phones {
		if one.ID == id && one.Name != name {
			one.Name = name
			return p.saveLocked()
		}
	}
	return nil
}

// ring tries it again for some minutes: a hub that starts anew, or a way that is gone for a moment.
func (p *Phones) ring(owner *rooms.Owner, guest string) {
	for _, pause := range []time.Duration{0, 5 * time.Second, 30 * time.Second, 2 * time.Minute, 10 * time.Minute} {
		select {
		case <-p.ctx.Done():
			return
		case <-time.After(pause):
		}
		err := owner.Ring(p.ctx, guest)
		if err == nil || errors.Is(err, rooms.ErrFarewell) {
			return
		}
	}
}

// Rings says whether a phone waits for the bell while its app is closed.
func (p *Phones) Rings(id string, on bool) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, one := range p.kept.Phones {
		if one.ID == id && one.Rings != on {
			one.Rings = on
			return p.saveLocked()
		}
	}
	return nil
}

// Ring rings the phones that want it. What there is they ask for themselves, over their line. One
// that does not hear it, because it is off or without a network, looks when it is back.
func (p *Phones) Ring() { p.RingThose(func(string) bool { return true }) }

// RingThose does so with some of them, by their ID.
func (p *Phones) RingThose(which func(id string) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, one := range p.kept.Phones {
		if one.Rings && one.Key != "" && p.owner != nil && which(one.ID) {
			go p.ring(p.owner, one.room())
		}
	}
}

// Remove lets a phone in no more, from this moment on. It says whether there was one.
func (p *Phones) Remove(id string) (bool, error) {
	p.mu.Lock()
	i := slices.IndexFunc(p.kept.Phones, func(one *phone) bool { return one.ID == id })
	if i < 0 {
		p.mu.Unlock()
		return false, nil
	}
	if p.kept.Phones[i].Key != "" {
		if p.kept.Gone == nil {
			p.kept.Gone = map[string]time.Time{}
		}
		p.kept.Gone[p.kept.Phones[i].room()] = time.Now().UTC()
	}
	p.forgetLocked(func(one *phone) bool { return one.ID == id })
	err := p.saveLocked()
	p.mu.Unlock()
	p.letSoon()
	return true, err
}

func (p *Phones) saveLocked() error {
	k := p.kept
	k.Phones = slices.DeleteFunc(slices.Clone(k.Phones), func(one *phone) bool { return one.Key == "" })
	b, err := json.Marshal(k)
	if err != nil {
		return err
	}
	path := filepath.Join(p.o.Dir, file)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
