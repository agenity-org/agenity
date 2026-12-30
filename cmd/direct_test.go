package cmd

import (
	"io"
	"net"
	"net/http"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/phones"
)

// At the address where others come straight in there is nothing of the page and the API, whatever
// somebody writes.
func TestTheAddressForOthersHasOnlyTheRooms(t *testing.T) {
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	at := free.Addr().String()
	_ = free.Close()
	front, err := frontAt(at, "https://agenity.example.org")
	if err != nil {
		t.Fatal(err)
	}
	known, err := phones.New(phones.Options{Dir: t.TempDir(), Address: "https://agenity.example.org", Front: front})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(known.Close)
	if err := comeStraight(t.Context(), at, front); err != nil {
		t.Fatal(err)
	}
	link, _, _, err := known.Invite(t.Context())
	if err != nil || !strings.HasPrefix(link, "https://agenity.example.org/phone#") {
		t.Errorf("the code is %s, %v", link, err)
	}
	for path, want := range map[string]int{
		"/phone": 200, "/join": 200, "/": 404, "/app/": 404, "/healthz": 404, "/api/v1/sessions": 404, "/ws": 404, "/mcp": 404, "/api/v1/projects": 404, "/v2/rooms/x/relay": 404, "/v2/rooms/%2e%2e/%2e%2e/api/v1/sessions": 404,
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
	if err := comeStraight(t.Context(), at, front); err == nil || !strings.Contains(err.Error(), "--direct-listen") {
		t.Errorf("somebody else listens there: %v", err)
	}
	for _, one := range []struct{ listen, address, want string }{
		{"", "https://agenity.example.org", "go together"}, {":0", "", "go together"}, {":0", "agenity.example.org", "is no address"}, {":0", "https://agenity.example.org/?a=b", "is no address"},
	} {
		if _, err := frontAt(one.listen, one.address); err == nil || !strings.Contains(err.Error(), one.want) {
			t.Errorf("%q and %q: %v", one.listen, one.address, err)
		}
	}
	if none, err := frontAt("", ""); none != nil || err != nil || comeStraight(t.Context(), "", none) != nil {
		t.Errorf("without both: %v %v", none, err)
	}
}

// 0.35 had the two flags for phones alone. They are the same as the new ones, and no help shows them.
func TestTheFlagsForPhonesAreThoseForAll(t *testing.T) {
	for old, now := range map[string]string{"phones-listen": "direct-listen", "phones-address": "direct-address"} {
		was, is := runCmd.Flags().Lookup(old), runCmd.Flags().Lookup(now)
		if was == nil || is == nil || !was.Hidden || is.Hidden {
			t.Fatalf("%s and %s: %v %v", old, now, was, is)
		}
		before := is.Value.String()
		if err := was.Value.Set("x"); err != nil || is.Value.String() != "x" {
			t.Errorf("%s does not set %s: %v", old, now, err)
		}
		_ = is.Value.Set(before)
	}
}
