package connectors

import (
	"net/http"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/wayout/wayouttest"
)

// Each way to a service asks the way out for the hosts that its connector names, with the ID of that connector, and for no
// other one.
func TestAConnectorReachesTheHostsThatItNames(t *testing.T) {
	alone(t)
	s, _ := added(t, hills(hillsVoice, hillsKey), nil)
	it, _ := s.Get("hills")
	at, err := s.called(it, it.Gives[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		what  string
		by    http.RoundTripper
		asked []string
	}{
		{"its service", at.client.Transport, []string{"hills voice.example.com:443"}},
		{"a client of an open form", s.Through(nil), []string{"hills voice.example.com:443"}},
		{"by its ID", s.For("hills"), []string{"hills voice.example.com:443"}},
		{"with an address that somebody typed", s.For("hills", "https://typed.example.com/realm"), []string{"hills voice.example.com:443", "hills typed.example.com:443"}},
		{"no connector", s.For("nobody"), nil},
	} {
		asked := wayouttest.Opens(t, "") // it opens nothing, so that nobody is called
		for _, address := range []string{"https://voice.example.com/v1/audio", "https://typed.example.com/", "https://evil.invalid/"} {
			r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
			if err != nil {
				t.Fatal(err)
			}
			if a, err := c.by.RoundTrip(r); err == nil {
				a.Body.Close()
				t.Errorf("%s: %s answers", c.what, address)
			}
		}
		if got := asked(); !slices.Equal(got, c.asked) {
			t.Errorf("%s asked for %q, want %q", c.what, got, c.asked)
		}
	}

	// Switched off it opens nothing.
	if err := s.Switch("hills", "voice", "hills-voice", false); err != nil {
		t.Fatal(err)
	}
	asked := wayouttest.Opens(t, "")
	r, _ := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://voice.example.com/", nil)
	if _, err := s.Through(nil).RoundTrip(r); err == nil || len(asked()) != 0 {
		t.Errorf("switched off: %v, %q", err, asked())
	}
}

// A sign-in service can have its doors at other hosts, and its file names them.
func TestASignInServiceNamesItsOtherHosts(t *testing.T) {
	alone(t)
	s, _ := added(t, hills("{kind: sign-in, form: openid-connect, address: \"https://accounts.example.com\", client_id: \"{client}\"}",
		"reaches: [keys.example.com]\nasks: [{id: account, name: Hills account, fields: [{id: client, name: Client}, {id: secret, name: Secret, secret: true}]}]\n"), nil)
	it, _ := s.Get("hills")
	if names := it.names(); !names("accounts.example.com") || !names("keys.example.com") || names("other.example.com") {
		t.Errorf("it names %q", it.Calls())
	}
}

// What is read before a person has said yes, to show them where they would sign in, is marked as that in the line of the way out.
func TestWhatIsReadBeforeAYesIsMarked(t *testing.T) {
	alone(t)
	s, _ := added(t, hills("{kind: tools, address: \"https://tools.example.com/mcp\"}", ""), nil)
	it, _ := s.Get("hills")
	asked := wayouttest.Opens(t, "")
	if _, err := s.doorBy(t.Context(), it, it.Gives[0], there.Asks{Bearer: true}); err == nil {
		t.Error("a service that nobody reaches names a place")
	}
	if got := asked(); !slices.Equal(got, []string{"hills.before-a-yes tools.example.com:443"}) {
		t.Errorf("it asked for %q", got)
	}
}
