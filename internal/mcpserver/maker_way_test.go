package mcpserver

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/wayout"
)

// lines is the output of Agenity.
type lines struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *lines) Write(b []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(b) }
func (l *lines) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// An agent gets a connection to the maker of its own model with its own credential, and to no other. Both makers are files of
// the installation, and no line of Agenity knows them.
func TestAnAgentReachesTheMakerOfItsModel(t *testing.T) {
	const maker = "version: agenity.org/v1\nkind: provider\nid: NAME\nname: NAME\naccount: NAME-api\nenv: HOUSE_KEY\noffers: {openai-chat: \"https://api.NAME.example/v1\"}\nhosts: [api.NAME.example]\nmodels: [{id: peak}]\n"
	_, rt, _, starts := gate(t, "openai-chat", strings.ReplaceAll(maker, "NAME", "hill"), strings.ReplaceAll(maker, "NAME", "lake"))
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	home := httptest.NewServer(s.Handler())
	t.Cleanup(home.Close)
	service := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = io.WriteString(w, r.Host) }))
	t.Cleanup(service.Close)
	log := &lines{}
	rt.Makers.Log = log
	rt.Makers.Directly = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, service.Listener.Addr().String())
	}
	asks := func(at, credential, host string) (*tls.Conn, int, string) {
		t.Helper()
		raw, err := net.Dial("tcp", strings.TrimPrefix(at, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { raw.Close() })
		shows := http.Header{}
		if credential != "" {
			shows.Set("Authorization", "Bearer "+credential)
		}
		c, a, err := wayout.Ask(t.Context(), raw, host+":443", shows)
		if err != nil {
			t.Fatal(err)
		}
		if a.StatusCode != http.StatusOK {
			b, _ := io.ReadAll(a.Body)
			return nil, a.StatusCode, string(b)
		}
		in := tls.Client(c, &tls.Config{ServerName: host, InsecureSkipVerify: true})
		if err := in.Handshake(); err != nil {
			t.Fatalf("%s: %v", host, err)
		}
		return in, a.StatusCode, ""
	}

	ada, bob := starts("ada", "hill/peak", 0), starts("bob", "lake/peak", 0)
	eve := starts("eve", "house/free", 0) // its maker names no hosts
	open, _, _ := asks(home.URL, ada, "api.hill.example")
	if open == nil {
		t.Fatal("ada does not reach the maker of her model")
	}
	if c, _, _ := asks(home.URL, bob, "api.lake.example"); c == nil {
		t.Error("bob does not reach the maker of his")
	}
	for what, one := range map[string]struct {
		credential, host string
		status           int
	}{
		"no credential":                 {"", "api.hill.example", 407},
		"one that somebody made up":     {"made-up", "api.hill.example", 407},
		"the token of the person":       {"the-token-of-the-person", "api.hill.example", 407},
		"the one of an agent on a lake": {bob, "api.hill.example", 403},
		"ada, for the lake":             {ada, "api.lake.example", 403},
		"ada, for a third one":          {ada, "www.example.com", 403},
		"eve, whose maker names none":   {eve, "api.hill.example", 403},
	} {
		if c, status, says := asks(home.URL, one.credential, one.host); c != nil || status != one.status || status == 403 && !strings.Contains(says, one.host) {
			t.Errorf("%s: %d %s", what, status, says)
		}
	}
	// The listeners for agents beside Agenity and for persons give no connection to anybody.
	if c, status, _ := asks(serve(t, s), ada, "api.hill.example"); c != nil || status == http.StatusOK {
		t.Errorf("another listener gives one: %d", status)
	}

	// With the agent its connections end, and its credential opens no other one.
	if err := rt.Stop("ada"); err != nil {
		t.Fatal(err)
	}
	_ = open.SetReadDeadline(time.Now().Add(time.Minute))
	_, err := open.Read(make([]byte, 1))
	if late, is := err.(net.Error); err == nil || is && late.Timeout() {
		t.Errorf("her connection is still open: %v", err)
	}
	if c, status, _ := asks(home.URL, ada, "api.hill.example"); c != nil || status != 407 {
		t.Errorf("she was stopped and gets %d", status)
	}

	said := log.String()
	for _, line := range []string{
		`"agent":"ada","host":"api.hill.example","verdict":"admitted"`, `"agent":"bob","host":"api.lake.example","verdict":"admitted"`,
		`"agent":"ada","host":"www.example.com","verdict":"not-its-maker"`, `"agent":"bob","host":"api.hill.example","verdict":"not-its-maker"`,
	} {
		if !strings.Contains(said, line) {
			t.Errorf("there is no line %s in\n%s", line, said)
		}
	}
	for _, secret := range []string{ada, bob, eve, "the-token-of-the-person", realKey} {
		if strings.Contains(said, secret) {
			t.Errorf("a credential stands in the log")
		}
	}
}
