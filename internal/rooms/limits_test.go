package rooms

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// number is one of as many keys as a test needs.
func number(n int) (ed25519.PrivateKey, string) {
	k := ed25519.NewKeyFromSeed(fmt.Appendf(nil, "%032d", n))
	return k, Name(k.Public().(ed25519.PublicKey))
}

// signed sends the hub one request of k, and gives the status.
func signed(h *Hub, k ed25519.PrivateKey, from, method, room, more string, body any) int {
	b, _ := json.Marshal(body)
	if body == nil {
		b = nil
	}
	r := httptest.NewRequest(method, "/v2/rooms/"+room+more, bytes.NewReader(b))
	r.RemoteAddr = from
	sign(r, k, b)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Code
}

const here = "192.0.2.1:4711"

// opens puts the room of key n.
func opens(h *Hub, n int, from string, guests ...string) int {
	k, name := number(n)
	return signed(h, k, from, "PUT", name, "", List{Guests: guests})
}

func holds(h *Hub) (rooms, bytes int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.rooms), h.bytes
}

// A full hub gives the place of an owner who does not speak to the next one, and keeps the place
// of one who does.
func TestAFullHubKeepsWhoSpeaks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHub()
		h.most = 1000
		for n := range h.most {
			if got := opens(h, n, here); got != http.StatusOK {
				t.Fatalf("room %d: %d", n, got)
			}
		}
		if got := opens(h, h.most, here); got != http.StatusServiceUnavailable {
			t.Errorf("one more: %d", got)
		}
		k, name := number(0)
		for range 2 {
			time.Sleep(longest)
			if got := signed(h, k, here, "GET", name, "/frames", nil); got != http.StatusOK {
				t.Errorf("the one that speaks: %d", got)
			}
		}
		if got := opens(h, h.most, here); got != http.StatusOK {
			t.Errorf("one more, later: %d", got)
		}
		if got := signed(h, k, here, "GET", name, "/frames", nil); got != http.StatusOK {
			t.Errorf("the one that spoke all the time: %d", got)
		}
		if n, _ := holds(h); n != 2 {
			t.Errorf("%d rooms", n)
		}
	})
}

// With places left, an owner may be away for some minutes.
func TestAHubForgetsWhatNobodyKeeps(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHub()
		_, guest := number(7)
		for n := range 3 {
			opens(h, n, here, guest)
		}
		time.Sleep(keepsRoom - time.Second)
		if opens(h, 0, here); len(h.rooms) != 3 {
			t.Errorf("%d rooms", len(h.rooms))
		}
		time.Sleep(20 * time.Second)
		if opens(h, 0, here); len(h.rooms) != 1 {
			t.Errorf("%d rooms, later", len(h.rooms))
		}
		time.Sleep(keepsRoom + time.Minute)
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.sweepLocked(); len(h.rooms) != 0 || h.bytes != 0 {
			t.Errorf("%d rooms, and %d bytes are counted for nothing", len(h.rooms), h.bytes)
		}
	})
}

// However much others ask, whoever has a room goes on, and whoever has none gets one.
func TestOthersWhoAskWithoutEndKeepNobodyOut(t *testing.T) {
	h := NewHub()
	if got := opens(h, 0, here); got != http.StatusOK {
		t.Fatal(got)
	}
	taken := 0
	for n := range 3000 { // as if they had signed it
		_, name := number(n + 10)
		for m := range 400 {
			if status, _ := h.letIn(asker{room: name, key: name}, nil, request{uint64(m), time.Now().Unix()}, true); status == 0 {
				taken++
			}
		}
	}
	if taken < 1<<20 {
		t.Errorf("only %d were taken, that is no flood", taken)
	}
	if got := opens(h, 0, here); got != http.StatusOK {
		t.Errorf("who has a room: %d", got)
	}
	if got := opens(h, 1, here); got != http.StatusOK {
		t.Errorf("who comes new: %d", got)
	}
}

// What rooms have in common can be used up, and what each has of its own is enough to meet.
func TestBigRoomsStopNoSmallOne(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHub()
		body, _ := json.Marshal(frame{Talk: "x", Payload: make([]byte, 48000)})
		send := func(room, key string) int {
			w := httptest.NewRecorder()
			h.post(w, nil, asker{room, key, body})
			return w.Code
		}
		full := 0
		for n := 0; full < 3; n++ {
			if n > 2*mostBytes/mostInRoom {
				t.Fatal("there is no end")
			}
			guests := make([]string, 4)
			for i := range guests {
				_, guests[i] = number(100000 + i)
			}
			_, name := number(n)
			if got := opens(h, n, here, guests...); got != http.StatusOK {
				t.Fatalf("room %d: %d", n, got)
			}
			sent := 0
			for _, guest := range guests {
				for send(name, guest) == http.StatusAccepted {
					sent++
				}
			}
			if sent == 0 {
				full++
			}
			if in := h.rooms[name].bytes; in > mostInRoom {
				t.Fatalf("one room holds %d", in)
			}
		}
		if h.bytes > mostBytes+len(h.rooms)*ofItsOwn {
			t.Errorf("all together hold %d", h.bytes)
		}
		guest, guestName := number(100000)
		owner, name := number(99999)
		if got := opens(h, 99999, here, guestName); got != http.StatusOK {
			t.Errorf("a new room: %d", got)
		}
		offer := frame{Talk: "x", Payload: make([]byte, 4000)}
		if got := signed(h, guest, here, "POST", name, "/frames", offer); got != http.StatusAccepted {
			t.Errorf("the offer: %d", got)
		}
		if got := signed(h, owner, here, "GET", name, "/frames", nil); got != http.StatusOK {
			t.Errorf("the owner: %d", got)
		}
		offer.To = guestName
		if got := signed(h, owner, here, "POST", name, "/frames", offer); got != http.StatusAccepted {
			t.Errorf("the answer: %d", got)
		}
		time.Sleep(keepsRoom + time.Minute)
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.sweepLocked(); len(h.rooms) != 0 || h.bytes != 0 {
			t.Errorf("%d rooms, and %d bytes are counted for nothing", len(h.rooms), h.bytes)
		}
	})
}

// One address has limits where the hub knows it, and they are its own.
func TestALimitForAnAddressIsForThatOneAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHub()
		h.From = func(r *http.Request) netip.Addr {
			at, _ := netip.ParseAddrPort(r.RemoteAddr)
			return at.Addr()
		}
		const same, other = "[2001:db8::1]:1", "[2001:db8:0:1::1]:1"
		for n := range roomsFromOne {
			if got := opens(h, n, fmt.Sprintf("[2001:db8::%x]:1", n+1)); got != http.StatusOK {
				t.Fatalf("room %d: %d", n, got)
			}
		}
		if got := opens(h, 9999, same); got != http.StatusTooManyRequests {
			t.Errorf("one room more: %d", got)
		}
		if got := opens(h, 0, same); got != http.StatusOK {
			t.Errorf("a room that is there: %d", got)
		}
		if got := opens(h, 9999, other); got != http.StatusOK {
			t.Errorf("from another address: %d", got)
		}
		for range burstFromOne {
			signed(h, nobody, same, "GET", "x", "/frames", nil)
		}
		if got := opens(h, 0, same); got != http.StatusTooManyRequests {
			t.Errorf("after too much at once: %d", got)
		}
		if got := opens(h, 9999, other); got != http.StatusOK {
			t.Errorf("another address after that: %d", got)
		}
		time.Sleep(keepsRoom + time.Minute)
		if got := opens(h, 9998, same); got != http.StatusOK {
			t.Errorf("when its rooms are gone: %d", got)
		}
		if len(h.callers) != 1 {
			t.Errorf("it remembers %d addresses", len(h.callers))
		}
	})
}

var nobody, _ = number(424242)

// Behind a proxy that says no address all come from one. Nobody is held back for that.
func TestWithoutAnAddressThereIsNoLimitForOne(t *testing.T) {
	for what, from := range map[string]func(*http.Request) netip.Addr{
		"nobody told it":      nil,
		"it can not be known": func(*http.Request) netip.Addr { return netip.Addr{} },
	} {
		h := NewHub()
		h.From = from
		for n := range burstFromOne + 1 {
			if got := opens(h, n, here); got != http.StatusOK {
				t.Fatalf("%s, room %d: %d", what, n, got)
			}
		}
	}
}

// What the hub counts is what it holds, so that the most it says is the most.
func TestWhatARoomCosts(t *testing.T) {
	const many = 4000
	heap := func() int {
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return int(m.HeapAlloc)
	}
	names := make([]string, many)
	for n := range names {
		_, names[n] = number(n)
	}
	_, guest := number(100000)
	h := NewHub()
	before := heap()
	for n := range names {
		if got := opens(h, n, here); got != http.StatusOK {
			t.Fatal(got)
		}
	}
	empty := (heap() - before) / many
	t.Logf("an empty room costs %d bytes", empty)
	if empty > 1500 {
		t.Errorf("an empty room costs %d bytes", empty)
	}
	for n, name := range names {
		opens(h, n, here, guest)
		for m := range 300 {
			h.letIn(asker{room: name, key: guest}, nil, request{uint64(m), time.Now().Unix()}, false)
			h.letIn(asker{room: name, key: name}, nil, request{uint64(m), time.Now().Unix()}, false)
		}
		body, _ := json.Marshal(frame{Talk: "x", Payload: make([]byte, 4000)})
		h.post(httptest.NewRecorder(), nil, asker{name, guest, body})
	}
	_, counted := holds(h)
	real := heap() - before
	t.Logf("%d rooms cost %d bytes each, %d of them counted", many, real/many, counted/many)
	if real > counted+many*1500 {
		t.Errorf("the hub holds %d bytes and counts %d", real, counted)
	}
	runtime.KeepAlive(h)
}

// When a key asks more than the hub remembers of it, what is forgotten is still not taken twice.
func TestWhatIsForgottenIsNotTakenAgain(t *testing.T) {
	now := time.Now().Unix()
	var m memory
	for n := range 10 {
		if m.again(request{uint64(n), now + int64(n/4)}, 10) {
			t.Fatal(n)
		}
	}
	if !m.again(request{3, now}, 10) {
		t.Error("the same again")
	}
	if m.again(request{100, now + 2}, 10) {
		t.Error("a new one when it is full")
	}
	for n := range 4 {
		if !m.again(request{uint64(n), now}, 10) {
			t.Errorf("%d, that it forgot, is taken again", n)
		}
	}
	if len(m.seen) != 7 || m.floor != now {
		t.Errorf("%d are left, and nothing up to %d counts", len(m.seen), m.floor-now)
	}
	if m = (memory{seen: []request{{1, now - 3600}, {2, now}}}); !m.again(request{2, now}, 10) || len(m.seen) != 1 {
		t.Errorf("it remembers what is too old anyway: %v", m.seen)
	}
}

// Only the hub knows who is the owner of a room, so it says that to the relay.
func TestTheRelayHearsWhoAsks(t *testing.T) {
	h := NewHub()
	heard := map[string]bool{}
	h.Relay = func(key string, owner bool) (webrtcrtc.HubTURNCredentials, error) {
		heard[key] = owner
		return webrtcrtc.HubTURNCredentials{}, nil
	}
	owner, name := number(1)
	guest, guestName := number(2)
	stranger, _ := number(3)
	opens(h, 1, here, guestName)
	for k, want := range map[*ed25519.PrivateKey]int{&owner: 200, &guest: 200, &stranger: 404} {
		if got := signed(h, *k, here, "GET", name, "/relay", nil); got != want {
			t.Errorf("%d, want %d", got, want)
		}
	}
	if len(heard) != 2 || !heard[name] || heard[guestName] {
		t.Errorf("%v", heard)
	}
}

// A phone whose app is closed waits for minutes. Each guest has one such wait, and the next question
// ends it: nobody can hold many of them open, and one that was left takes nothing away.
func TestAGuestHasOneLongWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := NewHub()
		k, guest := number(2)
		_, room := number(1)
		if got := opens(h, 1, here, guest); got != http.StatusOK {
			t.Fatal(got)
		}
		began, ended := time.Now(), make(chan string, 4)
		waits := func(name string, seconds int) {
			go func() {
				got := signed(h, k, here, "GET", room, fmt.Sprintf("/frames?wait=%d", seconds), nil)
				ended <- fmt.Sprint(name, " ", got, " ", time.Since(began))
			}()
			synctest.Wait()
		}
		owner, _ := number(1)
		waits("first", 240)
		waits("short", 20)
		time.Sleep(time.Second)
		if got := signed(h, owner, here, "POST", room, "/frames", frame{To: guest, Talk: "x", Payload: []byte("1")}); got != http.StatusAccepted {
			t.Fatal(got)
		}
		synctest.Wait() // the short one takes it, before another one can
		waits("second", 3600)
		waits("third", 3600)
		for _, want := range []string{"first 200 0s", "short 200 1s", "second 200 1s", "third 200 4m1s"} {
			if got := <-ended; got != want {
				t.Errorf("%s, want %s", got, want)
			}
		}
		if in := h.rooms[room]; in != nil && len(in.dozing) != 0 {
			t.Errorf("the hub still counts %d", len(in.dozing))
		}
	})
}
