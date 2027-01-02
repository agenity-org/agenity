package wayout

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

var ofHill = []string{"api.hill.example", "login.hill.example"}

// hill is a maker of models, and the door to it for the agent ada.
type hill struct {
	*Makers
	at string // where ada finds the door

	mu      sync.Mutex
	dialed  []string
	log     bytes.Buffer
	hosts   []string // of ada now
	came    int      // what was said to the maker, in bytes
	service string
}

func (h *hill) Write(b []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.log.Write(b)
}

func (h *hill) may() (string, []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return "hill", h.hosts
}

func (h *hill) did() (dialed []string, came int, log string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.dialed), h.came, h.log.String()
}

// opensHill begins one. The maker answers over TLS, and keeps the connection.
func opensHill(t *testing.T) *hill {
	t.Helper()
	h := &hill{hosts: ofHill}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, "Hill at "+r.Host) }))
	t.Cleanup(s.Close)
	h.service = s.Listener.Addr().String()
	h.Makers = &Makers{Log: h, Directly: func(ctx context.Context, network, address string) (net.Conn, error) {
		h.mu.Lock()
		h.dialed = append(h.dialed, address)
		h.mu.Unlock()
		c, err := (&net.Dialer{}).DialContext(ctx, network, h.service)
		return toHill{c, h}, err
	}}
	door := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { h.Serve(w, r, "1", "ada", h.may) }))
	t.Cleanup(door.Close)
	h.at = strings.TrimPrefix(door.URL, "http://")
	return h
}

// toHill counts what is said to the maker.
type toHill struct {
	net.Conn
	h *hill
}

func (c toHill) Write(b []byte) (int, error) {
	c.h.mu.Lock()
	c.h.came += len(b)
	c.h.mu.Unlock()
	return c.Conn.Write(b)
}

// asks is what a program does: it asks the door for a connection, and then the maker, with the name inside in TLS.
func (h *hill) asks(t *testing.T, hostport, name string) (c *tls.Conn, status int, says string) {
	t.Helper()
	raw, err := net.Dial("tcp", h.at)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { raw.Close() })
	there, answer, err := Ask(t.Context(), raw, hostport, http.Header{})
	if err != nil {
		t.Fatal(err)
	}
	if answer.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(answer.Body)
		return nil, answer.StatusCode, string(b)
	}
	return tls.Client(there, &tls.Config{ServerName: name, InsecureSkipVerify: true}), answer.StatusCode, ""
}

// An agent gets the hosts of its maker at port 443, and for everything else a sentence with the name of the host.
func TestWhichHostsAnAgentGets(t *testing.T) {
	h := opensHill(t)
	for i, one := range []struct {
		to     string
		is     Verdict
		status int
	}{
		{"api.hill.example:443", admitted, 200},
		{"API.Hill.example.:443", admitted, 200},
		{"login.hill.example:443", admitted, 200},
		{"api.hill.example:80", otherWay, 403},
		{"api.hill.example:8443", otherWay, 403},
		{"api.lake.example:443", notIts, 403},
		{"hill.example:443", notIts, 403},
		{"www.api.hill.example:443", notIts, 403},
		{"notapi.hill.example:443", notIts, 403},
		{"evil-api.hill.example:443", notIts, 403},
		{"api.hill.example.evil.example:443", notIts, 403},
		{"93.184.216.34:443", notIts, 403},
		{"[2606:4700::6810:85e5]:443", notIts, 403},
		{"169.254.169.254:443", notIts, 403},
		{"localhost:443", notIts, 403},
	} {
		before, _, _ := h.did()
		host := strings.ToLower(strings.TrimSuffix(one.to[:strings.LastIndex(one.to, ":")], "."))
		c, status, says := h.asks(t, one.to, host)
		if status != one.status {
			t.Errorf("%s: %d %s", one.to, status, says)
			continue
		}
		if c != nil {
			if err := c.Handshake(); err != nil {
				t.Errorf("%s: %v", one.to, err)
			}
			c.Close()
		}
		want := host
		if !IsHost(host) {
			want = ""
			host = "This address"
		}
		if one.is != admitted && !strings.Contains(says, host) {
			t.Errorf("%s is refused without its name: %s", one.to, says)
		}
		after, _, log := h.did()
		if (one.is == admitted) != (len(after) > len(before)) {
			t.Errorf("%s: dialed %v", one.to, after[len(before):])
		}
		lines := strings.Split(strings.TrimSpace(log), "\n")
		var line map[string]string
		if len(lines) != i+1 || json.Unmarshal([]byte(lines[i]), &line) != nil {
			t.Fatalf("%s: the lines are\n%s", one.to, log)
		}
		if at, err := time.Parse(time.RFC3339, line["time"]); err != nil || time.Since(at) > time.Minute || len(line) != 4 {
			t.Errorf("%v %v", line, err)
		}
		if line["agent"] != "ada" || line["host"] != want || line["verdict"] != string(one.is) {
			t.Errorf("%s: %v", one.to, line)
		}
	}
}

// Many hosts share one address. The name inside of the connection has to be the one that the agent asked for, and nobody
// reaches another host by writing another name there, or by hiding it.
func TestTheNameInsideOfAConnection(t *testing.T) {
	h := opensHill(t)
	ends := func(c net.Conn) bool {
		_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
		n, err := c.Read(make([]byte, 1))
		late, is := err.(net.Error)
		return n == 0 && err != nil && !(is && late.Timeout())
	}
	c, _, _ := h.asks(t, "api.hill.example:443", "api.lake.example")
	if err := c.Handshake(); err == nil {
		t.Error("it reached another host of the same address")
	}
	c, _, _ = h.asks(t, "api.hill.example:443", "api.hill.example")
	hides := tls.Client(c.NetConn(), &tls.Config{ServerName: "api.lake.example", MinVersion: tls.VersionTLS13, EncryptedClientHelloConfigList: hiddenBehind(t, "api.hill.example")})
	if err := hides.Handshake(); err == nil {
		t.Error("it reached a host whose name is hidden")
	}
	c, _, _ = h.asks(t, "api.hill.example:443", "")
	if _, err := io.WriteString(c.NetConn(), "GET / HTTP/1.1\r\nHost: api.lake.example\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	if !ends(c.NetConn()) {
		t.Error("it is open without TLS")
	}
	c, _, _ = h.asks(t, "api.hill.example:443", "")
	c.NetConn().Close()
	until(t, "four lines", func() bool { _, _, log := h.did(); return strings.Count(log, "\n") == 4 })
	_, came, log := h.did()
	if strings.Count(log, `"verdict":"other-name"`) != 3 || strings.Count(log, `"verdict":"no-name"`) != 1 || strings.Contains(log, "lake") {
		t.Errorf("the lines are\n%s", log)
	}
	if came != 0 {
		t.Errorf("the maker heard %d bytes", came)
	}
}

// hiddenBehind is a list of one key with which a client of TLS hides the name that it wants behind another one.
func hiddenBehind(t *testing.T, name string) []byte {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	two := func(b []byte, n int) []byte { return binary.BigEndian.AppendUint16(b, uint16(n)) }
	is := two([]byte{1}, 0x0020) // its number, and X25519 with SHA-256
	is = append(two(is, 32), key.PublicKey().Bytes()...)
	is = two(two(two(is, 4), 1), 1) // HKDF-SHA256 with AES-128-GCM
	is = append(is, 0, byte(len(name)))
	is = two(append(is, name...), 0)
	one := append(two(two(nil, secretName), len(is)), is...)
	return append(two(nil, len(one)), one...)
}

func until(t *testing.T, what string, is func() bool) {
	t.Helper()
	for limit := time.Now().Add(20 * time.Second); !is(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Fatalf("there is no end of waiting for %s", what)
		}
	}
}

// A connection ends with what it was given for, and when nothing comes any more. There are never more than the most.
func TestWhatEndsTheWayToAMaker(t *testing.T) {
	h := opensHill(t)
	h.again = 20 * time.Millisecond
	gets := func() *tls.Conn {
		t.Helper()
		c, status, says := h.asks(t, "api.hill.example:443", "api.hill.example")
		if c == nil {
			t.Fatalf("%d %s", status, says)
		}
		if err := c.Handshake(); err != nil {
			t.Fatal(err)
		}
		return c
	}
	over := func(c *tls.Conn) {
		t.Helper()
		_ = c.SetReadDeadline(time.Now().Add(20 * time.Second))
		_, err := c.Read(make([]byte, 1))
		if late, is := err.(net.Error); err == nil || is && late.Timeout() {
			t.Fatalf("it is still open: %v", err)
		}
	}
	has := func(hosts ...string) { h.mu.Lock(); h.hosts = hosts; h.mu.Unlock() }

	first := gets()
	has() // it was stopped
	over(first)
	has(ofHill...)
	first = gets()
	has("api.lake.example") // it goes on with a model of another maker
	over(first)
	has(ofHill...)

	var all []*tls.Conn
	until(t, "the end of the two", func() bool { h.Makers.mu.Lock(); defer h.Makers.mu.Unlock(); return len(h.open) == 0 })
	for range mostOpen {
		all = append(all, gets())
	}
	if _, status, says := h.asks(t, "api.hill.example:443", ""); status != http.StatusTooManyRequests || !strings.Contains(says, "32 connections") {
		t.Errorf("one more: %d %s", status, says)
	}
	all[0].Close()
	until(t, "a free place", func() bool { h.Makers.mu.Lock(); defer h.Makers.mu.Unlock(); return h.open["1"] < mostOpen })
	gets().Close()

	h = opensHill(t)
	h.still = 2 * time.Second
	over(gets()) // without a byte
}

// Whoever is stopped, or goes on with another maker, while the connection comes about has none: nothing that it says goes on.
func TestStoppedWhileItIsConnected(t *testing.T) {
	h := opensHill(t)
	h.again = time.Minute // what looks later comes too late for this
	dials := h.Makers.Directly
	h.Makers.Directly = func(ctx context.Context, network, address string) (net.Conn, error) {
		c, err := dials(ctx, network, address)
		h.mu.Lock()
		h.hosts = nil
		h.mu.Unlock()
		return c, err
	}
	c, status, says := h.asks(t, "api.hill.example:443", "api.hill.example")
	if c == nil {
		t.Fatalf("%d %s", status, says)
	}
	if err := c.Handshake(); err == nil {
		t.Error("it reached the maker")
	}
	if _, came, log := h.did(); came != 0 || !strings.Contains(log, `"host":"api.hill.example","verdict":"not-its-maker"`) || strings.Count(log, "\n") != 1 {
		t.Errorf("the maker heard %d bytes, and the lines are\n%s", came, log)
	}
}

// Where there is a way out, the connection takes it, for the connector of the maker. The agent hears nothing of it.
func TestAnAgentOverTheWayOut(t *testing.T) {
	h := opensHill(t)
	o := opens(t, h.service)
	o.names = map[string][]string{"api.hill.example.": {"93.184.216.34"}, "login.hill.example.": {"10.0.0.7"}}
	h.Makers.Directly = nil
	c := &http.Client{Transport: &http.Transport{
		Proxy: http.ProxyURL(&url.URL{Scheme: "http", Host: h.at}), TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true,
	}}
	a, err := c.Get("https://api.hill.example/")
	if err != nil {
		t.Fatal(err)
	}
	defer a.Body.Close()
	if b, _ := io.ReadAll(a.Body); string(b) != "Hill at api.hill.example" {
		t.Errorf("the maker says %q", b)
	}
	if _, log := o.did(); !strings.Contains(log, `"for":"hill","host":"api.hill.example","verdict":"admitted"`) {
		t.Errorf("the way out says\n%s", log)
	}
	// A name that leads into the network here opens it to nobody: Agenity does not go there itself, as it does for a person.
	if _, status, says := h.asks(t, "login.hill.example:443", ""); status != http.StatusForbidden || !strings.Contains(says, "login.hill.example") {
		t.Errorf("%d %s", status, says)
	}
	t.Setenv("CHEPHERD_WAY_OUT", "127.0.0.1:1")
	_, status, says := h.asks(t, "api.hill.example:443", "")
	if status != http.StatusBadGateway || !strings.Contains(says, "the way out of this installation does not answer") {
		t.Errorf("%d %s", status, says)
	}
	dialed, _ := o.did()
	if _, _, log := h.did(); len(dialed) != 1 || !strings.Contains(log, `"host":"login.hill.example","verdict":"inside"`) || !strings.Contains(log, `"verdict":"shut"`) || strings.Contains(log, "good") {
		t.Errorf("%v\n%s", dialed, log)
	}
}
