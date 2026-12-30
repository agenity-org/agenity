package line

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

// A container that has never found Agenity ends soon, and its last word says why: its place shows
// that to people, and tells nothing of one that still runs.
func TestAContainerThatNeverFindsAgenitySaysWhy(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at := closed.Addr().String()
	_ = closed.Close()
	fails := func(err error) func(context.Context) (net.Conn, error) {
		return func(context.Context) (net.Conn, error) { return nil, fmt.Errorf("the way: %w", err) }
	}
	for what, c := range map[string]struct {
		to   string
		dial func(context.Context) (net.Conn, error) // nil: the real one
		want string
	}{
		"nobody listens":         {"ws://" + at + "/line", nil, "nobody listens at " + at + " (connection refused)"},
		"no such name":           {"ws://agenity:9090/line", fails(&net.DNSError{Name: "agenity", IsNotFound: true}), "nobody there knows the name agenity"},
		"no answer for the name": {"ws://agenity:9090/line", fails(&net.DNSError{Name: "agenity", Err: "server misbehaving"}), "the name agenity could not be looked up (server misbehaving)"},
		"no answer":              {"ws://agenity:9090/line", fails(context.DeadlineExceeded), "agenity:9090 does not answer, as when a rule of the network is in the way"},
		"nothing in time":        {"hub+wss://hub.example.org/x", fails(&net.OpError{Op: "dial", Err: slowly{}}), "hub.example.org does not answer, as when a rule of the network is in the way"},
		"another reason":         {"ws://agenity:9090/line", fails(errors.New("a fault")), "agenity:9090: the way: a fault"},
	} {
		g := &Guest{Door: Door{To: c.to, As: "ada", Token: "the-token"}, Dial: c.dial, At: "127.0.0.1:0", Arrive: 200 * time.Millisecond}
		began := time.Now()
		err := g.Run(t.Context())
		if err == nil || err.Error() != "It did not reach its Agenity in 0 seconds: "+c.want {
			t.Errorf("%s: %v", what, err)
		}
		if took := time.Since(began); took < 200*time.Millisecond || took > 10*time.Second {
			t.Errorf("%s: it ended after %s", what, took)
		}
	}
}

type slowly struct{}

func (slowly) Error() string   { return "i/o timeout" }
func (slowly) Timeout() bool   { return true }
func (slowly) Temporary() bool { return true }

// One that has begun waits long for its Agenity: that is started anew now and then, and the work
// goes on meanwhile.
func TestAContainerThatHasBegunWaitsLong(t *testing.T) {
	h := newHost(t, 1)
	w := &wire{}
	w.to.Store(h)
	stands := make(chan struct{}) // Agenity sees the line a moment before the container does
	var once sync.Once
	g := &Guest{Door: doorOf(h, "ada"), Dial: w.dial, At: "127.0.0.1:0", Arrive: 300 * time.Millisecond, Say: func(says string, _ ...any) {
		if says == "The line to Agenity stands." {
			once.Do(func() { close(stands) })
		}
	}}
	ctx, stop := context.WithCancel(t.Context())
	end := make(chan error, 1)
	go func() { end <- g.Run(ctx) }()
	if _, err := h.Await(t.Context(), "ada"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-stands:
	case <-time.After(10 * time.Second):
		t.Fatal("it does not say that the line stands")
	}
	w.away.Store(true)
	w.cut()
	select {
	case err := <-end:
		t.Fatalf("it ended: %v", err)
	case <-time.After(time.Second):
	}
	w.away.Store(false)
	for limit := time.Now().Add(10 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if up, _ := h.Line("ada"); up {
			break
		} else if time.Now().After(limit) {
			t.Fatal("it does not come back")
		}
	}
	stop()
	w.cut()
	<-end
}

// One that Agenity does not let in ends with what Agenity said.
func TestARefusedContainerSaysWhy(t *testing.T) {
	h := newHost(t, 1)
	door := doorOf(h, "ada")
	door.Token = "wrong"
	_, _, end := container(t, h, door)
	select {
	case err := <-end:
		if !errors.Is(err, ErrRefused) || !strings.HasSuffix(err.Error(), ": the token is wrong") {
			t.Errorf("it ends with %q", err)
		}
	case <-time.After(20 * time.Second):
		t.Error("it does not end")
	}
}
