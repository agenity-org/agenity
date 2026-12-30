package rooms

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// unread fails the test when somebody reads it.
type unread struct{ t *testing.T }

func (u unread) Read([]byte) (int, error) {
	u.t.Error("the body of a stranger is read")
	return 0, io.EOF
}

func signedBy(k ed25519.PrivateKey) http.Header {
	_, room := number(1)
	r := httptest.NewRequest("GET", "/v2/rooms/"+room+"/line", nil)
	sign(r, k, nil)
	return r.Header
}

// The own address of an Agenity stands open to everybody. Its own guests get a line there, and a
// stranger gets nothing: no room, no place in the memory, and no word about who is there.
func TestAFrontIsForItsOwnGuestsAlone(t *testing.T) {
	f := NewFront()
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	owner, room := number(1)
	guest, guestName := number(2)
	stranger, strangerName := number(3)
	lines := make(chan net.Conn, 4)
	o := NewOwner(Room{Hub: srv.URL + "/a/folder", Key: owner, Front: f}, func(c net.Conn) { lines <- c; echo(c) })
	if err := (Room{Hub: srv.URL, Name: room, Key: guest}).ask(t.Context(), "GET", "/relay", nil, nil); !errors.Is(err, ErrNotThere) {
		t.Errorf("before the owner has said who may come in: %v", err)
	}
	if err := o.Let(t.Context(), List{Guests: []string{guestName}}); err != nil {
		t.Fatal(err)
	}

	c, err := (Room{Hub: srv.URL, Name: room, Key: guest}).Dial(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(c, "hello")
	b := make([]byte, 5)
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "hello" {
		t.Errorf("the line says %q, %v", b, err)
	}
	_ = c.Close()

	// A room of his own, also one with the name of ours, or anything in ours.
	h := f.hub
	_, before := holds(h)
	for _, one := range []struct{ method, room, more string }{
		{"PUT", strangerName, ""}, {"PUT", room, ""}, {"GET", strangerName, "/relay"}, {"GET", room, "/relay"}, {"GET", room, "/line"}, {"GET", room, "/frames?wait=200"}, {"POST", room, "/frames"},
	} {
		r := httptest.NewRequest(one.method, "/v2/rooms/"+one.room+one.more, unread{t})
		sign(r, stranger, nil)
		w := httptest.NewRecorder()
		began := time.Now()
		if h.ServeHTTP(w, r); w.Code != http.StatusNotFound || time.Since(began) > time.Second {
			t.Errorf("a stranger gets %d %s for %+v after %s", w.Code, w.Body, one, time.Since(began))
		}
	}
	// Somebody who only says that he is the guest, or the owner.
	for _, as := range []http.Header{signedBy(guest), signedBy(owner)} {
		r := httptest.NewRequest("GET", "/v2/rooms/"+room+"/line", nil)
		r.Header = as
		r.Header.Set(headProof, signedBy(stranger).Get(headProof))
		w := httptest.NewRecorder()
		if h.ServeHTTP(w, r); w.Code != http.StatusUnauthorized {
			t.Errorf("with the name of another one: %d %s", w.Code, w.Body)
		}
	}
	// What the owner has signed is good inside alone: a common hub from before may still have it.
	for _, one := range []struct{ method, more string }{{"PUT", ""}, {"GET", "/frames?wait=0"}, {"POST", "/frames"}} {
		body := []byte(`{"guests":[]}`)
		r := httptest.NewRequest(one.method, "/v2/rooms/"+room+one.more, bytes.NewReader(body))
		sign(r, owner, body)
		w := httptest.NewRecorder()
		if f.ServeHTTP(w, r); w.Code != http.StatusNotFound {
			t.Errorf("the owner from outside, %+v: %d %s", one, w.Code, w.Body)
		}
	}
	// Nobody learns from the answer whose room is here.
	seen := func(key ed25519.PrivateKey) string {
		r := httptest.NewRequest("GET", "/v2/rooms/"+room+"/relay", nil)
		sign(r, key, nil)
		w := httptest.NewRecorder()
		f.ServeHTTP(w, r)
		return fmt.Sprint(w.Code, w.Header(), w.Body)
	}
	if a, b := seen(owner), seen(stranger); a != b {
		t.Errorf("the key of the owner gets %s, one that nobody knows gets %s", a, b)
	}
	if rooms, bytes := holds(h); rooms != 1 || bytes != before {
		t.Errorf("strangers left %d rooms and %d bytes, before that it was %d", rooms, bytes, before)
	}

	// A guest of an older version offers a way as over a hub, and hears what to do. The same request
	// opens no second line.
	err = (Room{Hub: srv.URL, Name: room, Key: guest}).ask(t.Context(), "POST", "/frames", frame{Talk: "x", Payload: []byte("1")}, nil)
	if refused := (*Refused)(nil); !errors.As(err, &refused) || refused.Status != http.StatusUpgradeRequired || !strings.Contains(err.Error(), "update your Agenity") {
		t.Errorf("a guest leaves something: %v", err)
	}
	again, _ := (Room{Hub: srv.URL, Name: room, Key: guest}).request(t.Context(), "GET", "/line", nil)
	for n, want := range []bool{true, false} {
		c, _, err := websocket.Dial(t.Context(), again.URL.String(), &websocket.DialOptions{HTTPHeader: again.Header})
		if (err == nil) != want {
			t.Errorf("time %d: %v", n+1, err)
		}
		if err == nil {
			_ = c.CloseNow()
		}
	}

	// The owner rings, and who was let out hears it from the owner.
	rung := make(chan error, 1)
	go func() {
		got, err := (Room{Hub: srv.URL, Name: room, Key: guest}).Rung(t.Context())
		if err == nil && !got {
			err = errors.New("no bell")
		}
		rung <- err
	}()
	if err := o.Ring(t.Context(), guestName); err != nil {
		t.Error(err)
	}
	if err := <-rung; err != nil {
		t.Error(err)
	}
	if err := o.Let(t.Context(), List{Gone: map[string]string{guestName: Farewell(owner, guestName)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := (Room{Hub: srv.URL, Name: room, Key: guest}).straight(t.Context()); !errors.Is(err, ErrFarewell) {
		t.Errorf("let in when it asked, and no more when it came: %v", err)
	}
	if _, err := (Room{Hub: srv.URL, Name: room, Key: stranger}).straight(t.Context()); !errors.Is(err, ErrNotThere) {
		t.Errorf("a stranger's line: %v", err)
	}
	if _, err := (Room{Hub: srv.URL, Name: room, Key: guest}).Dial(t.Context()); !errors.Is(err, ErrFarewell) {
		t.Errorf("who was let out: %v", err)
	}

	// The questions of the owner end with their context.
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	began := time.Now()
	if _, err := o.room.frames(ctx, longest); !errors.Is(err, context.DeadlineExceeded) || time.Since(began) > 5*time.Second {
		t.Errorf("%v after %s", err, time.Since(began))
	}
}
