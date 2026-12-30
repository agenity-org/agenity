package cmd

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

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
