package cmd

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/rooms"
)

// ownWay asks no server for the way: the two are on one machine.
var ownWay = []webrtc.ICEServer{{}}

// homeOnAHub is an Agenity that its containers reach only over a hub.
type homeOnAHub struct {
	*line.Host
	key  ed25519.PrivateKey
	url  string
	hub  atomic.Pointer[rooms.Hub]
	ends func()       // the connections to the hub, as when it ends
	went atomic.Int64 // what the hub got to read
}

func newHomeOnAHub(t *testing.T) *homeOnAHub {
	t.Helper()
	h := &homeOnAHub{key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32))}
	h.hub.Store(rooms.NewHub())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.went.Add(max(r.ContentLength, 0))
		h.hub.Load().ServeHTTP(w, r)
	}))
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	h.url, h.ends = srv.URL, srv.CloseClientConnections
	var err error
	if h.Host, err = line.NewHost(h.key); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(h.Close)
	room := newHubRoom(rooms.Room{Hub: h.url, Key: h.key, ICE: ownWay}, h.Host)
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { defer close(over); room.keep(ctx) }()
	t.Cleanup(func() { cancel(); <-over })
	return h
}

func (h *homeOnAHub) invites(id string) line.Door {
	return line.Door{To: overHub + h.url, As: id, Token: h.Invite(id, time.Minute), Key: h.Fingerprint()}
}

// atHome is a container that calls home: cut breaks its line, and ended hears how it ended.
func atHome(t *testing.T, door line.Door) (cut func(), ended <-chan error) {
	t.Helper()
	g, err := guestOf(door, ownWay)
	if err != nil {
		t.Fatal(err)
	}
	var now atomic.Value
	dial := g.Dial
	g.Dial = func(ctx context.Context) (net.Conn, error) {
		c, err := dial(ctx)
		if err == nil {
			now.Store(c)
		}
		return c, err
	}
	g.At, g.Say = "127.0.0.1:0", t.Logf
	ctx, cancel := context.WithCancel(context.Background())
	how, over := make(chan error, 1), make(chan struct{})
	go func() { defer close(over); how <- g.Run(ctx) }()
	t.Cleanup(func() { cancel(); <-over })
	return func() { _ = now.Load().(net.Conn).Close() }, how
}

// comesIn waits until the line of a container stands that was opened after a time.
func (h *homeOnAHub) comesIn(t *testing.T, id string, after time.Time) {
	t.Helper()
	for end := time.Now().Add(40 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if up, since := h.Line(id); up && since.After(after) {
			return
		}
		if time.Now().After(end) {
			t.Fatalf("%s does not come in", id)
		}
	}
}

func isRefused(t *testing.T, ended <-chan error) {
	t.Helper()
	select {
	case err := <-ended:
		if !errors.Is(err, line.ErrRefused) {
			t.Fatalf("it ended with %v", err)
		}
	case <-time.After(40 * time.Second):
		t.Fatal("it still looks for its Agenity")
	}
}

// All that an agent on another computer prints arrives, also when the line breaks, and the hub
// sees none of it.
func TestAnAgentCallsHomeOverTheHub(t *testing.T) {
	h := newHomeOnAHub(t)
	cut, _ := atHome(t, h.invites("ada"))
	const n = 3_000_000
	s, err := h.Session("ada", "t", session.Spec{RingBytes: session.MaxRingBytes, Command: []string{"sh", "-c",
		"stty raw -echo; yes 0123456789abcde | head -c 1500000; read x; yes 0123456789abcde | head -c 1500000; exit 4"}})
	if err != nil {
		t.Fatal(err)
	}
	size := func(want int) {
		t.Helper()
		for end := time.Now().Add(40 * time.Second); len(s.RingSnapshot()) < want; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%d bytes came, want %d", len(s.RingSnapshot()), want)
			}
		}
	}
	size(n / 2)
	cut()
	if _, err := s.Write([]byte("go\n")); err != nil {
		t.Fatal(err)
	}
	size(n)
	<-s.Done()
	if got := string(s.RingSnapshot()); got != strings.Repeat("0123456789abcde\n", n/16) || s.ExitCode() != 4 {
		t.Errorf("%d bytes came and it ended with %d", len(got), s.ExitCode())
	}
	if went := h.went.Load(); went == 0 || went > 100_000 {
		t.Errorf("%d bytes went to the hub: it carries only how the two computers find each other", went)
	}
}

// A container that Agenity does not want any more ends soon: a computer that nobody uses costs.
func TestAContainerHearsOverTheHubThatItIsOver(t *testing.T) {
	h := newHomeOnAHub(t)
	start := time.Now()
	in, never := h.invites("ada"), h.invites("bob")
	_, ada := atHome(t, in)
	h.comesIn(t, "ada", start)
	_, again := atHome(t, in) // the same computer starts again, and its token is used
	isRefused(t, again)
	if up, _ := h.Line("ada"); !up {
		t.Error("the one that is in lost its line")
	}
	h.Drop("ada")
	isRefused(t, ada)
	h.Drop("bob")
	_, bob := atHome(t, never)
	isRefused(t, bob)
	late, err := guestOf(never, ownWay)
	if err != nil {
		t.Fatal(err)
	}
	if c, err := late.Dial(t.Context()); !errors.Is(err, rooms.ErrFarewell) {
		t.Errorf("the hub lets a dropped one in: %v, %v", c, err)
	}
}

// Whoever knows the name of the room and of the container, and no more, does not get as far as
// this computer, and nothing is lost for the one that is meant.
func TestAStrangerDoesNotReachAgenityOverTheHub(t *testing.T) {
	h := newHomeOnAHub(t)
	var came atomic.Int32
	h.OnRefused = func(string, string) { came.Add(1) }
	start := time.Now()
	door := h.invites("ada")
	made := door
	made.Token, _ = line.NewToken()
	stranger, err := guestOf(made, ownWay)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if c, err := stranger.Dial(t.Context()); !errors.Is(err, rooms.ErrNotThere) {
			t.Fatalf("the stranger got %v, %v", c, err)
		}
	}
	atHome(t, door)
	h.comesIn(t, "ada", start)
	if c, err := stranger.Dial(t.Context()); !errors.Is(err, rooms.ErrNotThere) {
		t.Errorf("the stranger got %v, %v", c, err)
	}
	if came.Load() != 0 {
		t.Error("the stranger came as far as Agenity")
	}
}

func TestAContainerFindsHomeAfterTheHubStartedAgain(t *testing.T) {
	h := newHomeOnAHub(t)
	start := time.Now()
	cut, _ := atHome(t, h.invites("ada"))
	h.comesIn(t, "ada", start)
	h.hub.Store(rooms.NewHub())
	h.ends()
	start = time.Now()
	cut()
	h.comesIn(t, "ada", start)
}

// The hub keeps no more names of the dropped ones than it takes, and a name that is let in
// again is not among them.
func TestTheHubHearsOfTheDroppedOnes(t *testing.T) {
	host, err := line.NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	defer host.Close()
	r := newHubRoom(rooms.Room{Hub: "http://127.0.0.1:9", Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{3}, 32))}, host)
	host.Admit("ada", "SHA256:one")
	for range mostGone + 50 {
		host.Invite("bob", time.Minute)
	}
	if l := r.list(); len(l.Guests) != 2 || len(l.Gone) != mostGone {
		t.Fatalf("%d may come in and %d are gone", len(l.Guests), len(l.Gone))
	}
	// One that gets a new command has two names until somebody comes with it, and its own key stays good.
	token := host.Renew("ada", time.Minute)
	if l := r.list(); len(l.Guests) != 3 || !slices.Contains(l.Guests, rooms.Of("SHA256:one")) || l.Gone[rooms.Of("SHA256:one")] != "" {
		t.Errorf("with a new command: %q may come in", l.Guests)
	}
	if host.Spent("ada", line.Sum("another")) || !host.Spent("ada", line.Sum(token)) || host.Spent("ada", line.Sum(token)) {
		t.Error("the token is not spent once")
	}
	if l := r.list(); len(l.Guests) != 2 || !slices.Contains(l.Guests, rooms.Of("SHA256:one")) {
		t.Errorf("after it has come: %q may come in", l.Guests)
	}
	host.Drop("ada")
	host.Admit("ada", "SHA256:one")
	if l := r.list(); l.Gone[rooms.Of("SHA256:one")] != "" {
		t.Error("the hub turns one away that is let in again")
	}
	host.Drop("bob")
	host.Drop("ada")
	if l := r.list(); len(l.Guests) != 0 || len(l.Gone) != mostGone || l.Gone[rooms.Of("SHA256:one")] == "" {
		t.Errorf("%d may come in and %d are gone", len(l.Guests), len(l.Gone))
	}
}
