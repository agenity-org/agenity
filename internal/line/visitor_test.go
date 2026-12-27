package line

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func visitorKey(n byte) ed25519.PrivateKey {
	return ed25519.NewKeyFromSeed(bytes.Repeat([]byte{n}, 32))
}

// call opens a line as another Agenity.
func call(t *testing.T, h *Host, d Door, key byte) (*Visit, error) {
	t.Helper()
	w := &wire{}
	w.to.Store(h)
	v, err := Call(t.Context(), d, visitorKey(key), w.dial)
	if err == nil {
		t.Cleanup(v.Close)
	}
	return v, err
}

func TestAnotherAgenityAsks(t *testing.T) {
	h := newHost(t, 1)
	keys := make(chan string, 1)
	h.OnKey = func(id, key string) { keys <- id + " " + key }
	go h.ServeHome(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, _ := Caller(r.Context())
		_, _ = fmt.Fprintf(w, "%s asks for %s", id, r.URL.Path)
	}))
	d := doorOf(h, "ben")
	v, err := call(t, h, d, 7)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return v.Dial(ctx) }}}
	resp, err := client.Get("http://project/tickets")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(b) != "ben asks for /tickets" {
		t.Errorf("%s", b)
	}
	// The one that was asked can start nothing where the question came from.
	if err := h.Run(t.Context(), "ben", Command{Argv: []string{"true"}}, nil, nil); err == nil {
		t.Error("a command ran at the visitor")
	}
	if _, err := h.Session("ben", "t", shell("true")); err == nil {
		time.Sleep(200 * time.Millisecond)
		if up, _ := h.Line("ben"); !up {
			t.Error("a terminal that nobody opens ends the line")
		}
	}
	// Its key opens the line again, also after the other Agenity has started again. The token does not.
	known := <-keys
	h2 := newHost(t, 1)
	h2.Admit("ben", known[len("ben "):])
	d.Token = ""
	if _, err := call(t, h2, d, 7); err != nil {
		t.Error(err)
	}
	h2.Drop("ben")
	if _, err := call(t, h2, d, 7); !errors.Is(err, ErrNoMore) {
		t.Errorf("one that was sent away: %v", err)
	}
}

func TestAnInvitationThatIsNotGood(t *testing.T) {
	h := newHost(t, 1)
	used := doorOf(h, "ben")
	if _, err := call(t, h, used, 7); err != nil {
		t.Fatal(err)
	}
	if _, err := call(t, h, used, 8); !errors.Is(err, ErrUsed) {
		t.Errorf("a second one with the same token: %v", err)
	}
	token, sum := NewToken()
	h.Expect("late", sum, time.Now().Add(-time.Second))
	if _, err := call(t, h, Door{As: "late", Token: token, Key: h.Fingerprint()}, 7); !errors.Is(err, ErrLate) {
		t.Errorf("one whose time is over: %v", err)
	}
	h.Expect("cid", sum, time.Now().Add(time.Minute))
	if _, err := call(t, h, Door{As: "cid", Token: "another", Key: h.Fingerprint()}, 7); !errors.Is(err, ErrNoMore) {
		t.Errorf("a wrong token: %v", err)
	}
	if _, err := call(t, h, Door{As: "cid", Token: token, Key: ssh.FingerprintSHA256(newHost(t, 2).signer.PublicKey())}, 7); !errors.Is(err, ErrSomebody) {
		t.Errorf("somebody else: %v", err)
	}
	if _, err := call(t, h, Door{As: "cid", Token: token, Key: h.Fingerprint()}, 7); err != nil {
		t.Errorf("the right one, after all that: %v", err)
	}
}

func TestOneVisitorOpensOnlySoMuch(t *testing.T) {
	h := newHost(t, 1)
	h.Most = 3
	go h.ServeHome(http.NotFoundHandler())
	v, err := call(t, h, doorOf(h, "ben"), 7)
	if err != nil {
		t.Fatal(err)
	}
	var open []io.Closer
	for range h.Most {
		c, err := v.Dial(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, c)
	}
	if _, err := v.Dial(t.Context()); err == nil {
		t.Error("one more was opened")
	}
	_ = open[0].Close()
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err = v.Dial(t.Context()); err == nil {
			break
		} else if time.Now().After(end) {
			t.Fatalf("after one was closed: %v", err)
		}
	}
}
