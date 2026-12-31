package rooms

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

// No server, so two computers use their own addresses.
var nowhere = []webrtc.ICEServer{{}}

func key(t testing.TB, n byte) (ed25519.PrivateKey, string) {
	t.Helper()
	k := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{n}, 32))
	return k, Name(k.Public().(ed25519.PublicKey))
}

// hubs is a hub that can start again under its address.
type hubs struct {
	*httptest.Server
	now atomic.Pointer[Hub]
}

func newHub(t testing.TB) *hubs {
	h := &hubs{}
	h.now.Store(NewHub())
	h.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.now.Load().ServeHTTP(w, r) }))
	t.Cleanup(h.CloseClientConnections)
	return h
}

func echo(c net.Conn) { _, _ = io.Copy(c, c) }

// keep keeps the room of an owner until the test ends.
func keep(t testing.TB, o *Owner) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); o.Keep(ctx, func(error) {}) }()
	t.Cleanup(func() { cancel(); <-done })
}

func says(t *testing.T, r Room, words string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	c, err := r.Dial(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := io.WriteString(c, words); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, len(words))
	if _, err := io.ReadFull(c, got); err != nil || string(got) != words {
		t.Errorf("%q came back: %v", got, err)
	}
}

func quick(t testing.TB) {
	was := firstPause
	firstPause = 20 * time.Millisecond
	t.Cleanup(func() { firstPause = was })
}

func TestAGuestMeetsTheOwnerAlsoAfterTheHubStartedAgain(t *testing.T) {
	quick(t)
	hub := newHub(t)
	owner, name := key(t, 1)
	guest, itsName := key(t, 2)
	o := NewOwner(Room{Hub: hub.URL, Key: owner, ICE: nowhere}, echo)
	if err := o.Let(t.Context(), List{Guests: []string{itsName}}); err != nil {
		t.Fatal(err)
	}
	keep(t, o)
	in := Room{Hub: hub.URL, Name: name, Key: guest, ICE: nowhere}
	says(t, in, "hello")

	hub.now.Store(NewHub())
	hub.CloseClientConnections()
	for end := time.Now().Add(20 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if n, _ := holds(hub.now.Load()); n > 0 {
			break
		}
		if time.Now().After(end) {
			t.Fatal("the owner does not bring the room back")
		}
	}
	says(t, in, "hello again")
}

// A list that the hub did not hear is said again, also when the room is still there.
func TestAListThatTheHubMissedIsSaidAgain(t *testing.T) {
	quick(t)
	var miss atomic.Bool
	real := NewHub()
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && miss.CompareAndSwap(true, false) {
			http.Error(w, "nobody is there", http.StatusBadGateway)
			return
		}
		real.ServeHTTP(w, r)
	}))
	t.Cleanup(hub.CloseClientConnections)
	owner, name := key(t, 1)
	first, firstName := key(t, 2)
	second, secondName := key(t, 3)
	o := NewOwner(Room{Hub: hub.URL, Key: owner, ICE: nowhere}, echo)
	if err := o.Let(t.Context(), List{Guests: []string{firstName}}); err != nil {
		t.Fatal(err)
	}
	keep(t, o)
	says(t, Room{Hub: hub.URL, Name: name, Key: first, ICE: nowhere}, "hello")
	miss.Store(true)
	if err := o.Let(t.Context(), List{Guests: []string{firstName, secondName}}); err == nil {
		t.Fatal("the hub has heard it")
	}
	says(t, Room{Hub: hub.URL, Name: name, Key: first, ICE: nowhere}, "hello again") // the owner does not wait longest for it
	in := Room{Hub: hub.URL, Name: name, Key: second, ICE: nowhere}
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if _, _, err := in.ice(t.Context()); err == nil {
			break
		} else if time.Now().After(end) {
			t.Fatalf("the hub never hears of the second one: %v", err)
		}
	}
	says(t, in, "hello too")
}

func TestNobodyElseLearnsThatARoomIsThere(t *testing.T) {
	hub := newHub(t)
	owner, name := key(t, 1)
	guest, itsName := key(t, 2)
	stranger, _ := key(t, 3)
	_, other := key(t, 4)
	o := NewOwner(Room{Hub: hub.URL, Key: owner}, echo)
	if err := o.Let(t.Context(), List{Guests: []string{itsName}}); err != nil {
		t.Fatal(err)
	}
	answer := func(k ed25519.PrivateKey, room, method, path, body string) string {
		t.Helper()
		req, _ := http.NewRequest(method, hub.URL+"/v2/rooms/"+room+path, strings.NewReader(body))
		sign(req, k, []byte(body))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return fmt.Sprint(resp.StatusCode, " ", string(b))
	}
	offer := `{"talk":"x","payload":"aGk="}`
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/frames", ""}, {"POST", "/frames", offer}, {"GET", "/relay", ""}, {"PUT", "", `{"guests":["` + other + `"]}`},
	} {
		there, nowhere := answer(stranger, name, c.method, c.path, c.body), answer(stranger, other, c.method, c.path, c.body)
		if there != nowhere || !strings.HasPrefix(there, "404 ") {
			t.Errorf("%s %s: a stranger can tell a room that is there from one that is not:\n%s%s", c.method, c.path, there, nowhere)
		}
	}
	if got := answer(guest, name, "PUT", "", `{"guests":["`+other+`"]}`); !strings.HasPrefix(got, "404 ") {
		t.Errorf("a guest may change the list: %s", got)
	}
	// What a guest says about who it is does not count.
	if got := answer(guest, name, "POST", "/frames", `{"from":"`+other+`","to":"`+itsName+`","talk":"x","payload":"aGk="}`); !strings.HasPrefix(got, "202 ") {
		t.Fatal(got)
	}
	got, err := Room{Hub: hub.URL, Name: name, Key: owner}.frames(t.Context(), 0)
	if err != nil || len(got) != 1 || got[0].From != itsName {
		t.Errorf("the owner got %+v, %v", got, err)
	}
}

func TestARequestIsGoodOnceAndForAShortTime(t *testing.T) {
	hub := newHub(t)
	owner, name := key(t, 1)
	send := func(change func(*http.Request)) int {
		t.Helper()
		req, _ := http.NewRequest("PUT", hub.URL+"/v2/rooms/"+name, strings.NewReader(`{"guests":[]}`))
		sign(req, owner, []byte(`{"guests":[]}`))
		if change != nil {
			change(req)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		return resp.StatusCode
	}
	var first http.Header
	if got := send(func(r *http.Request) { first = r.Header.Clone() }); got != 200 {
		t.Fatal(got)
	}
	for what, change := range map[string]func(*http.Request){
		"the same one again": func(r *http.Request) { r.Header = first },
		"one that was changed": func(r *http.Request) {
			r.Body = io.NopCloser(strings.NewReader(`{"guests":  []}`))
			r.ContentLength = 15
		},
		"for another place":      func(r *http.Request) { r.URL.RawQuery = "a=b" },
		"one that nobody signed": func(r *http.Request) { r.Header.Del(headProof) },
		"one with another time":  func(r *http.Request) { r.Header.Set(headTime, fmt.Sprint(time.Now().Unix()+1)) },
		"one from an hour ago":   func(r *http.Request) { signAt(r, owner, `{"guests":[]}`, time.Now().Add(-time.Hour)) },
		"one with another one's key": func(r *http.Request) {
			k, _ := key(t, 5)
			other, _ := http.NewRequest("PUT", r.URL.String(), nil)
			sign(other, k, []byte(`{"guests":[]}`))
			r.Header.Set(headKey, other.Header.Get(headKey))
		},
	} {
		if got := send(change); got != http.StatusUnauthorized {
			t.Errorf("%s: %d", what, got)
		}
	}
}

func signAt(r *http.Request, k ed25519.PrivateKey, body string, at time.Time) {
	sign(r, k, []byte(body))
	r.Header.Set(headTime, fmt.Sprint(at.Unix()))
	r.Header.Set(headProof, base64.RawURLEncoding.EncodeToString(ed25519.Sign(k, what(r, r.Header.Get(headTime), r.Header.Get(headOnce), []byte(body)))))
}

func TestWhoMayNotComeInAnyMoreHearsItAtOnceAndFromTheOwner(t *testing.T) {
	hub := newHub(t)
	owner, name := key(t, 1)
	guest, itsName := key(t, 2)
	o := NewOwner(Room{Hub: hub.URL, Key: owner}, echo)
	if err := o.Let(t.Context(), List{Guests: []string{itsName}}); err != nil {
		t.Fatal(err)
	}
	in := Room{Hub: hub.URL, Name: name, Key: guest}
	heard := make(chan error, 1)
	go func() { _, err := in.frames(t.Context(), longest); heard <- err }()
	time.Sleep(200 * time.Millisecond)
	if err := o.Let(t.Context(), List{Gone: map[string]string{itsName: Farewell(owner, itsName)}}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-heard:
		if !errors.Is(err, ErrFarewell) {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the one that waits does not hear it")
	}
	if _, err := in.Dial(t.Context()); !errors.Is(err, ErrFarewell) {
		t.Errorf("later: %v", err)
	}
	// A hub cannot make such a note, and an owner cannot make one for the room of another.
	stranger, _ := key(t, 3)
	note := Farewell(owner, itsName)
	for _, false := range []string{"", Farewell(stranger, itsName), Farewell(owner, name), note[:len(note)-4] + "AAAA"} {
		if isFarewell(false, name, itsName) {
			t.Errorf("%q counts", false)
		}
	}
	liar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(speaks, version)
		say(w, http.StatusGone, refusal{"gone", Farewell(stranger, itsName)})
	}))
	defer liar.Close()
	in.Hub = liar.URL
	if _, err := in.frames(t.Context(), 0); err == nil || errors.Is(err, ErrFarewell) {
		t.Errorf("a hub that lies is believed: %v", err)
	}
}

// A guest that has broken off comes again with its invitation while the owner takes its own key into the list, and
// the one of the invitation out.
func TestAnInvitationIsGoodWhileTheListChanges(t *testing.T) {
	real := NewHub()
	guest, itsName := key(t, 2)
	own := base64.RawURLEncoding.EncodeToString(guest.Public().(ed25519.PublicKey))
	var o *Owner
	var changes sync.Once
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		real.ServeHTTP(w, r)
		if r.Header.Get(headKey) == own {
			changes.Do(func() {
				if err := o.Let(context.Background(), List{Guests: []string{itsName}}); err != nil {
					t.Error(err)
				}
			})
		}
	}))
	t.Cleanup(hub.CloseClientConnections)
	owner, name := key(t, 1)
	o = NewOwner(Room{Hub: hub.URL, Key: owner, ICE: nowhere}, echo)
	if err := o.Let(t.Context(), List{Guests: []string{Name(KeyOf("the invitation").Public().(ed25519.PublicKey))}}); err != nil {
		t.Fatal(err)
	}
	keep(t, o)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	c, err := Room{Hub: hub.URL, Name: name, Key: guest, ICE: nowhere}.DialWith(ctx, "the invitation")
	if err != nil {
		t.Fatal(err)
	}
	_ = c.Close()
}

func TestAFloodOfOneGuestKeepsNobodyOut(t *testing.T) {
	hub := newHub(t)
	owner, name := key(t, 1)
	loud, loudName := key(t, 2)
	calm, calmName := key(t, 3)
	o := NewOwner(Room{Hub: hub.URL, Key: owner, ICE: nowhere}, echo)
	if err := o.Let(t.Context(), List{Guests: []string{loudName, calmName}}); err != nil {
		t.Fatal(err)
	}
	var taken, refused atomic.Int64
	var all sync.WaitGroup
	for range 20 {
		all.Go(func() {
			for range 30 {
				err := Room{Hub: hub.URL, Name: name, Key: loud}.ask(t.Context(), "POST", "/frames", frame{Talk: "x", Payload: bytes.Repeat([]byte("x"), 40000)}, nil)
				var no *Refused
				if err == nil {
					taken.Add(1)
				} else if errors.As(err, &no) && no.Status == http.StatusTooManyRequests {
					refused.Add(1)
				} else {
					t.Error(err)
				}
			}
		})
	}
	all.Wait()
	if taken.Load() > mostFrames || refused.Load() < 500 {
		t.Errorf("%d were taken and %d refused", taken.Load(), refused.Load())
	}
	keep(t, o)
	says(t, Room{Hub: hub.URL, Name: name, Key: calm, ICE: nowhere}, "I am here too")

	err := Room{Hub: hub.URL, Name: name, Key: calm}.ask(t.Context(), "POST", "/frames", frame{Talk: "x", Payload: make([]byte, mostBody)}, nil)
	var no *Refused
	if !errors.As(err, &no) || no.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("one that is too long: %v", err)
	}
}

func TestAnotherServerInThePlaceOfAHub(t *testing.T) {
	k, name := key(t, 1)
	for status, want := range map[int]string{404: ErrOldHub.Error(), 501: ErrOldHub.Error(), 200: "no hub at", 500: "no hub at", 302: "no hub at"} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "http://127.0.0.1:1/")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"secret":"what stands on a page inside"}`)
		}))
		err := Room{Hub: srv.URL, Name: name, Key: k}.ask(t.Context(), "GET", "/frames", nil, nil)
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "inside") {
			t.Errorf("%d: %v", status, err)
		}
		srv.Close()
	}
	err := Room{Hub: "http://127.0.0.1:1", Name: name, Key: k}.ask(t.Context(), "GET", "/frames", nil, nil)
	if err == nil || strings.Contains(err.Error(), name) || !strings.Contains(err.Error(), "127.0.0.1:1 does not answer") || !strings.Contains(err.Error(), "has to add this one") {
		t.Errorf("nobody there: %v", err)
	}
	for _, bad := range []string{"", "hub.example.org", "file:///etc/passwd", "https://", "https://a@b", "https://hub?x", "ftp://hub"} {
		if CheckHub(bad) == nil {
			t.Errorf("%q counts as a hub", bad)
		}
	}
}

// The line of one that is taken out is cut before the hub has the new list, and it comes back at once.
func TestWhoComesBackBeforeTheHubKnowsHearsItAtOnceToo(t *testing.T) {
	hub := newHub(t)
	owner, name := key(t, 1)
	guest, itsName := key(t, 2)
	o := NewOwner(Room{Hub: hub.URL, Key: owner, ICE: nowhere}, echo)
	if err := o.Let(t.Context(), List{Guests: []string{itsName}}); err != nil {
		t.Fatal(err)
	}
	go o.Keep(t.Context(), func(error) {})
	in := Room{Hub: hub.URL, Name: name, Key: guest, ICE: nowhere}
	says(t, in, "hello")
	o.Hold(itsName)
	if err := o.Let(t.Context(), List{Guests: []string{itsName}}); err != nil {
		t.Fatal(err)
	}
	says(t, in, "hello again") // it was not taken out after all
	o.Hold(itsName)
	heard := make(chan error, 1)
	go func() { _, err := in.Dial(t.Context()); heard <- err }()
	select {
	case err := <-heard:
		t.Fatalf("it has an answer, and hears %v", err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := o.Let(t.Context(), List{Gone: map[string]string{itsName: Farewell(owner, itsName)}}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-heard:
		if !errors.Is(err, ErrFarewell) {
			t.Errorf("it hears %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Error("it does not hear that it is out")
	}
}

func TestOnlyWhomTheHubAllowsHasARoom(t *testing.T) {
	hub := newHub(t)
	hub.now.Load().May = func(r *http.Request) bool { return r.Header.Get("X-Chepherd-Org") == "ada.example" }
	owner, _ := key(t, 1)
	_, guest := key(t, 2)
	for home, want := range map[string]bool{"": false, "eve.example": false, "ada.example": true} {
		o := NewOwner(Room{Hub: hub.URL, Key: owner, Home: home}, echo)
		err := o.Let(t.Context(), List{Guests: []string{guest}})
		if (err == nil) != want {
			t.Errorf("%q: %v", home, err)
		}
	}
}

func TestTheKeyOfAnInvitationSaysNothingAboutIt(t *testing.T) {
	a, b := KeyOf("one token"), KeyOf("another token")
	if bytes.Equal(a, b) || !bytes.Equal(a, KeyOf("one token")) || bytes.Contains(a, []byte("one")) {
		t.Error("the key does not follow from the token alone")
	}
	list, _ := json.Marshal(List{Guests: []string{Name(a.Public().(ed25519.PublicKey))}})
	if bytes.Contains(list, []byte("token")) {
		t.Error(string(list))
	}
}
