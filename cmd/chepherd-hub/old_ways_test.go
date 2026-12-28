package main

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// waits reads what the hub counts of messages on their way.
func waits(h *held) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.n
}

// Offers for everybody together have a limit too, and one that is fetched or too old gives its
// room back.
func TestAllOffersTogetherHaveALimit(t *testing.T) {
	q := newSignalingQueue()
	defer q.CloseAll()
	payload := bytes.Repeat([]byte("x"), 250<<10)
	taken := 0
	for ; taken < 1000; taken++ {
		if q.Enqueue(&SignalingFrame{ToOrgID: fmt.Sprint(taken), SessionID: "s", Kind: SignalingOffer, Payload: payload}) != nil {
			break
		}
	}
	if most := mostSignalingWait / len(payload); taken < most-2 || taken > most {
		t.Fatalf("%d offers wait, at most %d", taken, most)
	}
	if got := q.DrainPending("0"); len(got) != 1 {
		t.Fatal(len(got))
	}
	if err := q.Enqueue(&SignalingFrame{ToOrgID: "x", SessionID: "s", Kind: SignalingOffer, Payload: payload}); err != nil {
		t.Errorf("after one was fetched: %v", err)
	}
	q.mu.Lock()
	for _, all := range q.frames {
		for _, f := range all {
			f.CreatedAt = time.Now().Add(-2 * signalingFrameTTL)
		}
	}
	q.mu.Unlock()
	q.gcOnce()
	if n := waits(&q.waits); n != 0 {
		t.Errorf("%d bytes are counted for nothing", n)
	}
}

// A message through a tunnel has an end, also when its sender knows none.
func TestAMessageInATunnelHasAnEnd(t *testing.T) {
	hub, srv := newHubServer(t, &config{oldAddresses: true})
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(hub.URL, "http")+"/v1/relay/tunnel", http.Header{"X-Chepherd-Org": {"ada.example"}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	w, err := c.NextWriter(websocket.BinaryMessage)
	if err != nil {
		t.Fatal(err)
	}
	piece, sent := bytes.Repeat([]byte("x"), 1<<20), 0
	_ = c.SetWriteDeadline(time.Now().Add(30 * time.Second))
	for ; sent < 200; sent++ {
		if _, err = w.Write(piece); err != nil {
			break
		}
	}
	if err == nil {
		t.Errorf("the hub takes %d MB in one message", sent)
	}
	gone(t, &srv.tunnels.waits)
}

func gone(t *testing.T, h *held) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); waits(h) != 0; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Errorf("%d bytes are counted for nothing", waits(h))
			return
		}
	}
}

// What waits in tunnels is counted while it does, in both directions.
func TestAllMessagesInTunnelsTogetherHaveALimit(t *testing.T) {
	hub, srv := newHubServer(t, &config{oldAddresses: true})
	all := &srv.tunnels.waits
	c, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(hub.URL, "http")+"/v1/relay/tunnel", http.Header{"X-Chepherd-Org": {"bob.example"}})
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	whileThere := make(chan int, 4)
	go func() {
		for {
			var f relayFrame
			if c.ReadJSON(&f) != nil {
				return
			}
			whileThere <- waits(all)
			_ = c.WriteJSON(&relayFrame{RequestID: "nobody", Direction: "to-hub", Body: f.Body}) // that no one asked for
			_ = c.WriteJSON(&relayFrame{RequestID: f.RequestID, Direction: "to-hub", Status: 200, Body: f.Body})
		}
	}()
	for end := time.Now().Add(5 * time.Second); srv.tunnels.lookup("bob.example") == nil; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no tunnel")
		}
	}
	post := func(body []byte) (int, []byte) {
		req, _ := http.NewRequest("POST", hub.URL+"/v1/relay/bob.example/x", bytes.NewReader(body))
		req.Header.Set("X-Chepherd-Org", "ada.example")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}
	body := bytes.Repeat([]byte("y"), 1<<20)
	if got, said := post(body); got != 200 || !bytes.Equal(said, body) {
		t.Fatalf("%d, %d bytes", got, len(said))
	}
	if n := <-whileThere; n < len(body) {
		t.Errorf("%d bytes are counted while %d wait", n, len(body))
	}
	gone(t, all)

	if got, said := post(bytes.Repeat([]byte("y"), mostRelayBody+1)); got != http.StatusBadRequest {
		t.Errorf("one that is too long: %d %s", got, said)
	}
	gone(t, all)

	if !all.take(mostRelayWaits - 1000) {
		t.Fatal("something is there still")
	}
	if got, said := post(body); got != http.StatusServiceUnavailable {
		t.Errorf("when all is full: %d %.100s", got, said)
	}
	all.give(mostRelayWaits - 1000)
	gone(t, all)
}

// The answer that comes when nobody waits any more is not counted for ever.
func TestALateAnswerGivesItsRoomBack(t *testing.T) {
	all := &held{most: 1000}
	tn := &tunnel{pending: map[string]chan *relayFrame{}, waits: all}
	tn.sendFn = func(f *relayFrame) error {
		all.take(100)
		if !tn.dispatch(&relayFrame{RequestID: f.RequestID, size: 100}) {
			t.Error("nobody waits for it")
		}
		return io.ErrClosedPipe // so roundTrip does not look at the answer
	}
	if _, err := tn.roundTrip(t.Context(), &relayFrame{}); err == nil {
		t.Fatal("no error")
	}
	if n := waits(all); n != 0 {
		t.Errorf("%d bytes are counted for nothing", n)
	}
	if tn.dispatch(&relayFrame{RequestID: "x"}) {
		t.Error("an answer that nobody asked for has somebody")
	}
}

func TestTheOldAddressesAreThereWithTheFlag(t *testing.T) {
	for _, args := range [][]string{nil, {"--old-addresses"}} {
		srv := newServer(parseFlags(args))
		r := httptest.NewRequest("GET", "/v1/turn/credentials", nil)
		w := httptest.NewRecorder()
		srv.mux().ServeHTTP(w, r)
		srv.signaling.CloseAll()
		if want := map[bool]int{false: http.StatusUpgradeRequired, true: http.StatusUnauthorized}[args != nil]; w.Code != want {
			t.Errorf("%v: %d, want %d", args, w.Code, want)
		}
	}
}
