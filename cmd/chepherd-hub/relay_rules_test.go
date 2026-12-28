package main

import (
	"encoding/json"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/pion/logging"
	"github.com/pion/turn/v5"
)

func TestWhereTheRelaySendsTo(t *testing.T) {
	own := net.ParseIP("203.0.113.7")
	for at, want := range map[string]bool{
		"8.8.8.8": true, "::ffff:8.8.8.8": true, "2a01:4f8::1": true, "172.32.0.1": true, "100.128.0.1": true,
		"203.0.113.7": true, "::ffff:203.0.113.7": true, // its own, see ownPlaces
		"127.0.0.1": false, "127.9.9.9": false, "0.0.0.0": false, "0.1.2.3": false, "10.0.0.1": false,
		"172.16.0.1": false, "172.31.255.255": false, "192.168.1.1": false, "169.254.169.254": false,
		"100.64.0.1": false, "198.18.0.1": false, "203.0.113.8": false, "224.0.0.1": false, "255.255.255.255": false,
		"::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false, "::127.0.0.1": false,
		"::": false, "::1": false, "fe80::1": false, "fc00::1": false, "fd12:3456::1": false, "ff02::1": false,
		"64:ff9b::a00:1": false, "2002:a00:1::": false, "2001::1": false, "2001:db8::1": false, "fec0::1": false,
	} {
		if got := mayReach(own, net.ParseIP(at)); got != want {
			t.Errorf("%s: %v", at, got)
		}
	}
	if mayReach(own, nil) {
		t.Error("it sends to no address at all")
	}
}

// aRelay is a hub with a relay that gives out places on the address ip.
func aRelay(t *testing.T, ip string) *server {
	t.Helper()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	srv := newServer(&config{turnListen: freeUDP(t), turnSecret: "not-a-real-one", turnRelayIP: ip})
	relay, stop := startTURN(srv.cfg)
	if relay == nil {
		t.Fatal("no relay")
	}
	srv.turn = relay
	t.Cleanup(func() { stop(); srv.signaling.CloseAll() })
	return srv
}

// onTheRelay takes a place on it as key.
func onTheRelay(t *testing.T, srv *server, key string, owner bool) (net.PacketConn, error) {
	t.Helper()
	got, err := srv.rooms.Relay(key, owner)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	var c turnCredentialsResponse
	if err := json.Unmarshal(b, &c); err != nil || c.Password == "" {
		t.Fatalf("%s %v", b, err)
	}
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	quiet := logging.NewDefaultLoggerFactory()
	quiet.DefaultLogLevel = logging.LogLevelDisabled
	client, err := turn.NewClient(&turn.ClientConfig{STUNServerAddr: srv.cfg.turnListen, TURNServerAddr: srv.cfg.turnListen,
		Username: c.Username, Password: c.Password, Realm: c.Realm, Conn: conn, LoggerFactory: quiet})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { client.Close(); _ = conn.Close() })
	if err := client.Listen(); err != nil {
		t.Fatal(err)
	}
	return client.Allocate()
}

// aService says on got what it hears on this computer.
func aService(t *testing.T) (net.Addr, <-chan string) {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	got := make(chan string, 16)
	go func() {
		b := make([]byte, 1500)
		for {
			n, _, err := conn.ReadFrom(b)
			if err != nil {
				return
			}
			got <- string(b[:n])
		}
	}()
	return conn.LocalAddr(), got
}

func TestTheRelayIsNoWayIntoItsNetwork(t *testing.T) {
	for _, own := range []string{"203.0.113.7", "127.0.0.1"} { // the second one is where the service listens
		srv := aRelay(t, own)
		at, got := aService(t)
		through, err := onTheRelay(t, srv, "a key", true)
		if err != nil {
			t.Fatal(err)
		}
		_, err = through.WriteTo([]byte("hello"), at)
		if refused := own != "127.0.0.1"; refused != (err != nil) {
			t.Errorf("with %s: %v", own, err)
		}
		select {
		case said := <-got:
			t.Errorf("with %s the service hears %q", own, said)
		case <-time.After(500 * time.Millisecond):
		}
	}
}

func TestTwoMeetOnTheRelay(t *testing.T) {
	srv := aRelay(t, "127.0.0.1")
	a, err := onTheRelay(t, srv, "one", true)
	if err != nil {
		t.Fatal(err)
	}
	b, err := onTheRelay(t, srv, "two", false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.WriteTo([]byte("b is here"), a.LocalAddr()); err != nil { // so that b hears a
		t.Fatal(err)
	}
	if _, err := a.WriteTo([]byte("hello"), b.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	_ = b.SetReadDeadline(time.Now().Add(5 * time.Second))
	said := make([]byte, 100)
	n, from, err := b.ReadFrom(said)
	if err != nil || string(said[:n]) != "hello" || from.String() != a.LocalAddr().String() {
		t.Errorf("%q from %v, %v", said[:n], from, err)
	}
}

func TestOneNameDoesNotTakeTheWholeRelay(t *testing.T) {
	srv := aRelay(t, "127.0.0.1")
	var first net.PacketConn
	for n := range placesOfOthers {
		c, err := onTheRelay(t, srv, "a guest", false)
		if err != nil {
			t.Fatal(n, err)
		}
		if first == nil {
			first = c
		}
	}
	if _, err := onTheRelay(t, srv, "a guest", false); err == nil {
		t.Error("one more than it may have")
	}
	if _, err := onTheRelay(t, srv, "another guest", false); err != nil {
		t.Errorf("another one: %v", err)
	}
	_ = first.Close()
	var err error
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if _, err = onTheRelay(t, srv, "a guest", false); err == nil {
			break
		}
	}
	if err != nil {
		t.Errorf("after it gave one back: %v", err)
	}

	p := places{taken: map[string]int{}}
	name := srv.relayName("a key", true)
	p.add(name, placesOfAnOwner-1)
	if !p.free(name, "", nil) {
		t.Error("an owner has a connection for each guest")
	}
	p.add(name, 1)
	if p.free(name, "", nil) {
		t.Error("an owner takes them all")
	}
	if p.add(name, -placesOfAnOwner); len(p.taken) != 0 {
		t.Errorf("it remembers who is gone: %v", p.taken)
	}
	if other := newServer(&config{}); other.relayName("a key", true) == name {
		t.Error("the name says whose it is")
	}
}

// The room says who is its owner, so nobody has the places of one by a word of his own.
func TestOnlyTheOwnerOfARoomHasThePlacesOfOne(t *testing.T) {
	srv := newServer(&config{turnSecret: "not-a-real-one", turnPublicHost: "127.0.0.1:9"})
	defer srv.signaling.CloseAll()
	if srv.rooms.Relay == nil {
		t.Fatal("no relay")
	}
	for _, key := range []string{"a", "owner-a", "a:owner-b"} {
		name := srv.relayName(key, false)
		if strings.HasPrefix(name, ownerMark) || strings.Contains(name, ":") {
			t.Errorf("%q has the name %q", key, name)
		}
	}
}

func TestHowTheHubKnowsAnAddress(t *testing.T) {
	ask := func(from string, lines ...string) *http.Request {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = from
		r.Header["X-Forwarded-For"] = lines
		return r
	}
	if addressFrom("") != nil {
		t.Error("it knows one that nobody told it how to find")
	}
	for _, c := range []struct {
		how  string
		r    *http.Request
		want string
	}{
		{"connection", ask("192.0.2.1:80", "198.51.100.1"), "192.0.2.1"},
		{"X-Forwarded-For", ask("192.0.2.1:80", "198.51.100.1"), "198.51.100.1"},
		{"X-Forwarded-For", ask("192.0.2.1:80", "8.8.8.8, 198.51.100.1"), "198.51.100.1"},
		{"X-Forwarded-For", ask("192.0.2.1:80", "8.8.8.8", "198.51.100.1:4711"), "198.51.100.1"},
		{"x-forwarded-for", ask("192.0.2.1:80", "[2001:db8::1]:4711"), "2001:db8::1"},
		{"X-Forwarded-For", ask("192.0.2.1:80"), ""},
		{"X-Forwarded-For", ask("192.0.2.1:80", "8.8.8.8, unknown"), ""},
		{"X-Forwarded-For", ask("192.0.2.1:80", "8.8.8.8,"), ""},
	} {
		got := addressFrom(c.how)(c.r)
		if s := got.String(); got.IsValid() != (c.want != "") || got.IsValid() && s != c.want {
			t.Errorf("%s %v: %s", c.how, c.r.Header, s)
		}
	}
}

// Everybody can read /healthz, so it says what the hub has, and no number.
func TestHealthzSaysNoNumbers(t *testing.T) {
	srv := aRelay(t, "127.0.0.1")
	srv.cfg.federationTargets = "ada.example=https://ada.example"
	if _, err := onTheRelay(t, srv, "a key", true); err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	srv.mux().ServeHTTP(w, httptest.NewRequest("GET", "/healthz", nil))
	var said map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &said); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(said)
	if want := `{"binary":"chepherd-hub","ok":true,"rooms":true,"turn":{"enabled":true},"version":"` + hubVersion + `"}`; string(b) != want {
		t.Errorf("%s\nwant %s", b, want)
	}
}
