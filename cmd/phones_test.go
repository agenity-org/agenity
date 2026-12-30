package cmd

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/phones"
)

// At the address of the phones there is nothing of the page and the API, whatever somebody writes.
func TestOnlyPhonesComeInAtTheirAddress(t *testing.T) {
	known, err := phones.New(phones.Options{Dir: t.TempDir(), Address: "https://agenity.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(known.Close)
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at := free.Addr().String()
	_ = free.Close()
	if err := openForPhones(t.Context(), at, known.Door()); err != nil {
		t.Fatal(err)
	}
	link, _, _, err := known.Invite(t.Context())
	if err != nil || !strings.HasPrefix(link, "https://agenity.example.org/phone#") {
		t.Errorf("the code is %s, %v", link, err)
	}
	for path, want := range map[string]int{
		"/phone": 200, "/": 404, "/app/": 404, "/healthz": 404, "/api/v1/sessions": 404, "/ws": 404, "/v2/rooms/x/relay": 404, "/v2/rooms/%2e%2e/%2e%2e/api/v1/sessions": 404,
	} {
		resp, err := http.Get("http://" + at + path)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("%s: %d %s", path, resp.StatusCode, b)
		}
	}
	for _, one := range []struct {
		listen string
		door   http.Handler
	}{{"", known.Door()}, {":0", nil}} {
		if err := openForPhones(t.Context(), one.listen, one.door); err == nil || !strings.Contains(err.Error(), "go together") {
			t.Errorf("one without the other: %v", err)
		}
	}
	if err := openForPhones(t.Context(), "", nil); err != nil {
		t.Errorf("without both: %v", err)
	}
}

// A stranger who announces a body and never sends it gets his answer at once and loses the
// connection. Without that some hundred of them keep the phones of the owner out.
func TestAStrangerHoldsNoConnection(t *testing.T) {
	known, err := phones.New(phones.Options{Dir: t.TempDir(), Address: "https://agents.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(known.Close)
	half := func(srv *http.Server, first string) (*bufio.Reader, net.Conn) {
		at, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		go func() { _ = srv.Serve(at) }()
		t.Cleanup(func() { _ = srv.Close() })
		c, err := net.Dial("tcp", at.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		_, _ = io.WriteString(c, first+" HTTP/1.1\r\nHost: x\r\nContent-Length: 1000\r\n\r\n1")
		_ = c.SetReadDeadline(time.Now().Add(8 * time.Second))
		return bufio.NewReader(c), c
	}
	for _, first := range []string{"POST /v2/rooms/nobody/frames", "GET /v2/rooms/nobody/line", "GET /phone", "GET /", "POST /phone"} {
		srv := serverForPhones(known.Door())
		if srv.ReadTimeout == 0 || srv.ReadTimeout > time.Minute {
			t.Fatalf("a request may take %s", srv.ReadTimeout)
		}
		srv.ReadTimeout = time.Hour // so that the answer cannot come from it
		in, _ := half(srv, first)
		if resp, err := http.ReadResponse(in, nil); err != nil || !resp.Close {
			t.Errorf("%s: no answer, or one that keeps the connection: %v", first, err)
		}
		srv = serverForPhones(known.Door())
		srv.ReadTimeout = 300 * time.Millisecond
		if in, _ = half(srv, first); true {
			if _, err := io.Copy(io.Discard, in); err != nil {
				t.Errorf("%s: the connection stays: %v", first, err)
			}
		}
	}
}
