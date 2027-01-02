package connectors

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/wayout"
)

// A service can want that a person signs in there, and say so itself (docs/adr/0090). What the shelf has to do with that is in this
// file: it finds out that a service wants it, and it shows the key that came of it, renewed, wherever the service is called. The
// sign-ins themselves are kept by internal/signedin.

// Guests keeps what came of a sign-in at a service. The value of such an account is only a word that stands for the sign-in, so nobody
// between the store of accounts and the service has the key, and nobody has to say where an account is from.
type Guests interface {
	// Now is the key that stands behind this word, for the service at the address to. refused is the one to which the service has just
	// said no, "" before it was asked. is says whether it is such a word at all. An error is a *NotIn.
	Now(ctx context.Context, word, to, refused string) (now string, is bool, err error)
	// Wants notes what the service wants to be allowed beside what it is, and is the error for whoever called it.
	Wants(word string, scopes []string) error
	// Hosts are those at which people have said that they sign in for a connector.
	Hosts(connector string) []string
}

// signInWord is how the value of such an account begins. No key that somebody types does.
const signInWord = "sign-in-there-"

// NewWord is the value for one more account that came of a sign-in.
func NewWord() string { return signInWord + rand.Text() + rand.Text() }

// IsWord says whether this is the value of an account that came of a sign-in, whether that still holds or not.
func IsWord(value string) bool { return strings.HasPrefix(value, signInWord) }

// Guests names who keeps them.
func (s *Shelf) Guests(g Guests) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.guests = g
}

// NotIn is that a sign-in at a service does not hold any more, or not for what was called. Nothing was done there.
type NotIn struct {
	Says  string // for the person whose sign-in it is, where they can sign in again
	Again bool   // it goes on as soon as the person has signed in again
}

// Error is for everybody else, such as an agent.
func (n *NotIn) Error() string {
	if n.Again {
		return n.Says + " Its person signs in there again, on the page of this connector."
	}
	return n.Says
}

// ForPerson is for whoever calls a service without knowing of sign-ins, see internal/places.
func (n *NotIn) ForPerson() string { return n.Error() }

// guest is the transport to a service. In the place of the word it shows the key that counts now, and when the service says no to
// it, it asks for another one once. A call with any other account, or with none, goes on as it is.
type guest struct {
	s     *Shelf
	below http.RoundTripper
	heard *heard // nil: nobody wants to know
	mu    sync.Mutex
	shown []string
}

// heard is what a service said to somebody without a key.
type heard struct {
	mu   sync.Mutex
	asks there.Asks
}

func (h *heard) is() there.Asks {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.asks
}

func (s *Shelf) guest(it Item, below http.RoundTripper) *guest {
	if below == nil {
		below = http.DefaultTransport
	}
	return &guest{s: s, below: below, heard: it.heard}
}

func (g *guest) RoundTrip(req *http.Request) (*http.Response, error) {
	g.s.mu.Lock()
	keeps := g.s.guests
	g.s.mu.Unlock()
	word, has := strings.CutPrefix(req.Header.Get("Authorization"), "Bearer ")
	now, is := "", false
	if has && keeps != nil {
		var err error
		if now, is, err = keeps.Now(req.Context(), word, req.URL.String(), ""); err != nil {
			if req.Body != nil {
				req.Body.Close()
			}
			return nil, err
		}
	}
	if !is {
		a, err := g.below.RoundTrip(req)
		if err == nil && !has && a.StatusCode == http.StatusUnauthorized && g.heard != nil {
			g.heard.mu.Lock()
			g.heard.asks = there.Heard(a.Header)
			g.heard.mu.Unlock()
		}
		return a, err
	}
	a, err := g.shows(req, now)
	if err != nil {
		return nil, err
	}
	if asks := there.Heard(a.Header); a.StatusCode == http.StatusForbidden && asks.More {
		a.Body.Close()
		return nil, keeps.Wants(word, asks.Scopes)
	}
	if a.StatusCode != http.StatusUnauthorized || req.Body != nil && req.GetBody == nil { // what was sent cannot be sent once more
		return a, nil
	}
	a.Body.Close()
	if now, _, err = keeps.Now(req.Context(), word, req.URL.String(), now); err != nil {
		return nil, err
	}
	if req.Body != nil {
		again := req.Clone(req.Context())
		if again.Body, err = req.GetBody(); err != nil {
			return nil, err
		}
		req = again
	}
	return g.shows(req, now)
}

// shows sends a call with this key.
func (g *guest) shows(req *http.Request, key string) (*http.Response, error) {
	g.mu.Lock()
	if !slices.Contains(g.shown, key) {
		g.shown = append(g.shown, key)
	}
	g.mu.Unlock()
	req = req.Clone(req.Context())
	req.Header.Set("Authorization", "Bearer "+key)
	return g.below.RoundTrip(req)
}

// keys are all that the service has seen.
func (g *guest) keys() []string {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Clone(g.shown)
}

// ToThere is how Agenity reads what the sign-in of this connector says, and sends there what belongs to it. The way out carries each of
// these calls for this connector, also the first one, to a host that only the service has named: what is read there is public, no account
// goes along, and without it nobody could show the person where they would sign in. The page says so beside "Try it".
func (it Item) ToThere() there.Way { return it.toThere(it.ID) }

// beforeYes stands behind the name of a connector in the line of the way out when the call was made before a person has said yes to the host:
// to read where one signs in, and nothing else.
const beforeYes = ".before-a-yes"

func (it Item) toThere(who string) there.Way {
	return there.Way{Client: func(at string) *http.Client { return calls(wayout.For(who, it.names(at))) }, Where: where}
}

// Door is where a person signs in for a service. Nobody's account is shown to find it, and nothing else is sent there but questions
// that anybody can ask. The error is a sentence for a person.
func (s *Shelf) Door(ctx context.Context, it Item, g Gift) (*there.Door, error) {
	if why := s.noSignIn(it, g); why != "" {
		return nil, errors.New(why)
	}
	it.trial, it.heard = map[string]string{}, &heard{}
	_, _ = s.try(ctx, it, g)
	asks := it.heard.is()
	if !asks.Bearer { // it lets anybody in, and can want a sign-in for single calls
		asks = there.Asks{Bearer: true}
	}
	return s.doorBy(ctx, it, g, asks)
}

func (s *Shelf) doorBy(ctx context.Context, it Item, g Gift, asks there.Asks) (*there.Door, error) {
	at, err := fill(g.Address, it.Values)
	if err != nil {
		return nil, errors.New("An address is missing.")
	}
	d, err := it.toThere(it.ID+beforeYes).Find(ctx, at, asks)
	if errors.Is(err, there.ErrNone) {
		return nil, noDoor{g.Name}
	}
	return d, err
}

// noDoor is that a service names no sign-in.
type noDoor struct{ name string }

func (n noDoor) Error() string { return n.name + " names no place where one signs in." }

// wantsSignIn says whether a try ended because somebody has to sign in there, and where that is. came is its error.
func (s *Shelf) wantsSignIn(ctx context.Context, it Item, g Gift, came error) (*there.Door, error) {
	a, asks, not := it.ask(g.Account), it.heard.is(), (*NotIn)(nil)
	switch {
	case errors.As(came, &not) && not.Again: // the door can be another one since, or want more
		return s.Door(ctx, it, g)
	case came != nil && asks.Bearer:
		d, err := s.doorBy(ctx, it, g, asks)
		if (noDoor{g.Name}) == err { // a 401 that is no more than that
			return nil, came
		}
		if why := s.noSignIn(it, g); why != "" && err == nil {
			return nil, errors.New("It wants a sign-in. " + why)
		}
		return d, err
	case came == nil && a.With == WithThere && !a.Implied && s.accountFor(it, g, InHand()) == "": // only single calls need it, as its file says
		return s.Door(ctx, it, g)
	}
	return nil, came
}

// There says whether a person can sign in for this service there, as far as this connector goes.
func (s *Shelf) There(it Item, g Gift) bool { return s.noSignIn(it, g) == "" }

// ForAll says whether one account of this ask is used for everybody, whoever's work it is, and where that goes. So it is with what is
// called here with a key of a sign-in, but for documents: those each person reads with an account of their own.
func (it Item) ForAll(ask string) (to To, is bool) {
	for _, g := range it.Gives {
		if g.Account == ask && g.takesKeys() && g.Kind != Documents {
			at, _ := fill(g.Address, it.Values)
			return At(at), true
		}
	}
	return To{}, false
}

// AgentsUse says whether the agents of every project work with one account of this ask, whoever has given it: for the tools of a service, and for
// the agents of others.
func (it Item) AgentsUse(ask string) bool {
	return slices.ContainsFunc(it.Gives, func(g Gift) bool { return g.Account == ask && g.takesKeys() && (g.Kind == Tools || g.Kind == Agents) })
}

// takesKeys are the kinds of service that Agenity calls with a key of a sign-in.
var takesKeys = []string{Tools, Documents, Agents, Voice, Place}

func (g Gift) takesKeys() bool {
	return g.By != ByAdapter && !g.ByPerson() && slices.Contains(takesKeys, g.Kind) && (g.Voice == nil || g.Voice.Runs == nil)
}

// noSignIn says why nobody can sign in there for this service, "" when somebody can.
func (s *Shelf) noSignIn(it Item, g Gift) string {
	a := it.ask(g.Account)
	switch {
	case g.By == ByAdapter:
		return "An adapter speaks for it, and no adapter can sign you in."
	case !g.takesKeys():
		return "Agenity cannot do that for a service of this kind."
	case a.ID == "":
		return "Its file names no account for it."
	case a.With != WithThere && (a.With != WithFields || secretName(a) != ""):
		return "Its file asks for something else: " + a.Name + "."
	}
	at, err := fill(g.Address, it.Values)
	if err != nil {
		return "An address is missing."
	}
	all, _ := s.ours(a.ID)
	all = append(append(all, it.goesTo(a.ID, true)...), it.goesTo(a.ID, false)...)
	if slices.ContainsFunc(all, func(to string) bool { return to != OriginOf(at) }) { // the key is for this service, and nobody else gets to see it
		return "Its file sends this account to more than one place."
	}
	return ""
}

// clouds are where some of them give their keys, beside the addresses of the link.
var clouds = []netip.Addr{netip.MustParseAddr("fd00:ec2::254"), netip.MustParseAddr("fd20:ce::254"), netip.MustParseAddr("100.100.100.200")}

// shared is the range of a provider's own network (RFC 6598). Nobody outside is there.
var shared = netip.MustParsePrefix("100.64.0.0/10")

// where says where a host is. A name that leads to several places is at the nearest, and there.Both says that it is outside too. One that
// is not known is outside: nothing that would answer there has a certificate for it.
func where(ctx context.Context, host string) there.Place {
	host = strings.ToLower(strings.TrimRight(host, "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		return whereIs(ip)
	}
	last := host[strings.LastIndexByte(host, '.')+1:]
	if last == "localhost" {
		return there.Here
	}
	if _, err := strconv.ParseUint(last, 0, 64); err == nil { // another way to write an address, which nobody honest takes
		return there.Never
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	is, outside := there.Outside, false
	all, _ := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	for _, ip := range all {
		at := whereIs(ip)
		is, outside = max(is, at), outside || at == there.Outside
	}
	if is == there.Here && outside {
		return there.Both
	}
	return is
}

func whereIs(ip netip.Addr) there.Place {
	switch ip = ip.Unmap().WithZone(""); {
	case ip.IsUnspecified(), ip.IsLinkLocalUnicast(), ip.IsMulticast(), slices.Contains(clouds, ip), ip == netip.AddrFrom4([4]byte{255, 255, 255, 255}):
		return there.Never
	case ip.IsLoopback(), ip.IsPrivate(), shared.Contains(ip):
		return there.Here
	}
	return there.Outside
}
