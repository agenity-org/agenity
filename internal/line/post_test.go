package line

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// building is a program behind a wall: it calls Agenity over a wire, and nobody can call it.
type building struct {
	*Post
	posts, agents *Host
	wire          *wire
}

func newBuilding(t *testing.T, key byte) *building {
	t.Helper()
	b := &building{posts: newHost(t, 1), agents: newHost(t, 1), wire: &wire{}}
	b.posts.Carried = func(_, door string) func(net.Conn) {
		if door != "line" {
			return nil
		}
		return func(c net.Conn) { _ = b.agents.Serve(c) }
	}
	b.wire.to.Store(b.posts)
	b.run(t, doorOf(b.posts, "cellar"), key)
	return b
}

// run starts the program, with the key that it has kept. It returns what ends it.
func (b *building) run(t *testing.T, d Door, key byte) (stop func()) {
	t.Helper()
	b.Post = &Post{Door: d, Dial: b.wire.dial, Key: ed25519.NewKeyFromSeed(bytes.Repeat([]byte{key}, 32)), Say: t.Logf,
		Orders: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "you ask for "+r.URL.Path) })}
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	p := b.Post
	go func() { defer close(over); _ = p.Run(ctx) }()
	stop = sync.OnceFunc(func() { cancel(); <-over })
	t.Cleanup(stop)
	return stop
}

func (b *building) asks(t *testing.T, path string) (string, error) {
	t.Helper()
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return b.posts.Orders(ctx, "cellar")
	}}}
	defer client.CloseIdleConnections()
	res, err := client.Get("http://cellar" + path)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	said, err := io.ReadAll(res.Body)
	return string(said), err
}

// told keeps all that passes through it.
type told struct {
	net.Conn
	mu   sync.Mutex
	seen bytes.Buffer
}

func (l *told) keep(p []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seen.Write(p)
}

func (l *told) Read(p []byte) (int, error) {
	n, err := l.Conn.Read(p)
	l.keep(p[:n])
	return n, err
}

func (l *told) Write(p []byte) (int, error) { l.keep(p); return l.Conn.Write(p) }

// Agenity orders over a line that the other side opened, and a container there comes in over it too.
func TestOrdersGoToABuildingThatCalls(t *testing.T) {
	b := newBuilding(t, 7)
	if _, err := b.posts.Await(t.Context(), "cellar"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if said, err := b.asks(t, "/v1/pods"); err != nil || said != "you ask for /v1/pods" {
			t.Fatalf("%q, %v", said, err)
		}
	}
	// A container there knows only the program beside it.
	var passed []*told
	var mu sync.Mutex
	g := &Guest{Door: doorOf(b.agents, "ada"), At: "127.0.0.1:0", Say: t.Logf, Dial: func(ctx context.Context) (net.Conn, error) {
		near, far := net.Pipe()
		one := &told{Conn: far}
		mu.Lock()
		passed = append(passed, one)
		mu.Unlock()
		go func() { _ = b.Carry(context.WithoutCancel(ctx), "line", one) }()
		return near, nil
	}}
	ctx, cancel := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { defer close(over); _ = g.Run(ctx) }()
	defer func() { cancel(); <-over }()
	s := start(t, b.agents, "ada", "t", "echo made-up-secret; cat")
	shows(t, s, "made-up-secret")
	mu.Lock()
	for _, one := range passed {
		one.mu.Lock()
		if one.seen.Len() < 500 || bytes.Contains(one.seen.Bytes(), []byte("made-up-secret")) || bytes.Contains(one.seen.Bytes(), []byte(g.Door.Token)) {
			t.Errorf("the program that passes %d bytes on can read them", one.seen.Len())
		}
		one.mu.Unlock()
	}
	mu.Unlock()

	// The line breaks. Both find back over a new one, and the terminal is the same.
	b.wire.cut()
	if _, err := s.Write([]byte("still here\n")); err != nil {
		t.Fatal(err)
	}
	shows(t, s, "still here")
	if said, err := b.asks(t, "/healthz"); err != nil || said != "you ask for /healthz" {
		t.Errorf("after the break: %q, %v", said, err)
	}
}

// Whoever has Agenity gets no more in the building than the orders, and whoever has the building gets no
// more in Agenity than the door for containers.
func TestABuildingIsNoContainer(t *testing.T) {
	b := newBuilding(t, 7)
	conn, err := b.posts.Await(t.Context(), "cellar")
	if err != nil {
		t.Fatal(err)
	}
	var no *Refusal
	if err := b.posts.Run(t.Context(), "cellar", Command{Argv: []string{"id"}}, nil, io.Discard); !errors.As(err, &no) {
		t.Errorf("a command runs there: %v", err)
	}
	for _, kind := range []string{terminals, commands, home, carried, "session", "direct-tcpip"} {
		if ch, _, err := conn.OpenChannel(kind, []byte(`{"name":"t","start":{"argv":["id"]}}`)); err == nil {
			_ = ch.Close()
			t.Errorf("Agenity opens %q there", kind)
		}
	}
	b.mu.Lock()
	theirs := b.conn
	b.mu.Unlock()
	for _, kind := range []string{home, orders, terminals, commands} {
		if ch, _, err := theirs.OpenChannel(kind, nil); err == nil {
			_ = ch.Close()
			t.Errorf("the building opens %q in Agenity", kind)
		}
	}
	if err := b.Carry(t.Context(), "tools", &told{Conn: func() net.Conn { a, _ := net.Pipe(); return a }()}); !errors.As(err, &no) {
		t.Errorf("a door that is none: %v", err)
	}
	// And a container cannot pass others on.
	_, g, _ := container(t, b.agents, doorOf(b.agents, "eve"))
	if _, err := b.agents.Await(t.Context(), "eve"); err != nil {
		t.Fatal(err)
	}
	var line ssh.Conn
	for line == nil {
		g.mu.Lock()
		line = g.conn
		g.mu.Unlock()
	}
	if ch, _, err := line.OpenChannel(carried, []byte(`{"to":"line"}`)); err == nil {
		_ = ch.Close()
		t.Error("a container passes others on")
	}
	if _, err := b.agents.Orders(t.Context(), "eve"); !errors.As(err, &no) {
		t.Errorf("a container takes orders: %v", err)
	}
}

// The token opens one line, once. After that the key counts, also when the program is started anew, and
// until a person takes the building out.
func TestABuildingIsKnownByItsKey(t *testing.T) {
	b := newBuilding(t, 7)
	keys := make(chan string, 9)
	b.posts.OnKey = func(_, key string) { keys <- key }
	d := doorOf(b.posts, "attic")
	stop := b.run(t, d, 8)
	if _, err := b.posts.Await(t.Context(), "attic"); err != nil {
		t.Fatal(err)
	}
	if got := <-keys; !strings.HasPrefix(got, "SHA256:") {
		t.Errorf("the key: %q", got)
	}
	stop()
	// Somebody who has read the command that the person typed.
	thief := b.run(t, d, 9)
	refused := func(stood bool) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
			if is, why := b.Stands(); is && !stood {
				t.Fatal("it is let in")
			} else if strings.HasPrefix(why, "Agenity does not let this program in: ") {
				t.Log(why)
				return
			}
			if time.Now().After(end) {
				_, why := b.Stands()
				t.Fatalf("it says %q", why)
			}
		}
	}
	refused(false)
	thief()
	b.run(t, Door{To: d.To, As: d.As, Key: d.Key}, 8)
	for end := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if is, _ := b.Stands(); is {
			break
		}
		if time.Now().After(end) {
			t.Fatal("it does not find back in with its key")
		}
	}
	b.posts.Drop("attic")
	refused(true) // its line stood until now
	if _, err := b.posts.Orders(t.Context(), "attic"); !errors.Is(err, ErrBroken) {
		t.Errorf("there is a way for orders to one that was taken out: %v", err)
	}
}
