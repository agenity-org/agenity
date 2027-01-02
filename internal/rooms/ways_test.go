package rooms

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"

	"github.com/agenity-org/agenity/internal/webrtcrtc"
	"github.com/agenity-org/agenity/internal/webrtcrtc/stuntest"
)

// asked are the servers that one in a room asks.
func asked(t *testing.T, r Room) (all []string) {
	t.Helper()
	cfg, _, err := r.ice(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range cfg.ICEServers {
		all = append(all, one.URLs...)
	}
	return all
}

func until(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(30 * time.Second); !is(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(what)
		}
	}
}

// A phone has no connectors. It asks the servers that its computer asks, and hears it when people change them there. A computer asks its own.
func TestAGuestWithoutServersAsksThoseOfTheOwner(t *testing.T) {
	quick(t)
	hub := newHub(t)
	owner, name := key(t, 1)
	guest, itsName := key(t, 2)
	first, second := stuntest.New(t), stuntest.New(t)
	o := NewOwner(Room{Hub: hub.URL, Key: owner, ICE: []webrtc.ICEServer{{URLs: []string{first.Address}}, {URLs: []string{"turn:turn.example.org:3478"}, Username: "u", Credential: "p"}}}, echo)
	if err := o.Let(t.Context(), List{Guests: []string{itsName}}); err != nil {
		t.Fatal(err)
	}
	phone := Room{Hub: hub.URL, Name: name, Key: guest}
	if got := asked(t, phone); !slices.Equal(got, []string{first.Address}) {
		t.Errorf("the phone asks %q", got)
	}
	keep(t, o)
	says(t, phone, "hello")
	if first.Asked.Load() == 0 {
		t.Error("nobody has asked the server")
	}
	if got := asked(t, Room{Hub: hub.URL, Name: name, Key: guest, ICE: []webrtc.ICEServer{{URLs: []string{second.Address}}}}); !slices.Equal(got, []string{second.Address}) {
		t.Errorf("one with a server of its own asks %q", got)
	}

	// A computer where people have switched all of them off asks nobody, whatever the owner asks.
	t.Cleanup(func() { webrtcrtc.Plug(nil) })
	webrtcrtc.Plug(func() []string { return nil })
	if got := asked(t, phone); len(got) != 0 {
		t.Errorf("a computer without servers asks %q", got)
	}
	// With the relay of a hub they come beside each other.
	webrtcrtc.Plug(nil)
	hub.now.Load().Relay = func(string, bool) (webrtcrtc.HubTURNCredentials, error) {
		return webrtcrtc.HubTURNCredentials{Username: "u", Password: "p", URIs: []string{"turn:hub.example.org:3478"}}, nil
	}
	if got := asked(t, phone); !slices.Equal(got, []string{first.Address, "turn:hub.example.org:3478"}) {
		t.Errorf("with a relay it asks %q", got)
	}
}

// What people switch is on the hub without a new list of guests.
func TestTheHubHearsOfOtherServers(t *testing.T) {
	quick(t)
	owner, _ := key(t, 1)
	o := NewOwner(Room{Key: owner}, echo)
	now := []string{"stun:one.example.org:3478"}
	t.Cleanup(func() { webrtcrtc.Plug(nil) })
	webrtcrtc.Plug(func() []string { return now })
	if o.ways = o.room.ways(); !o.told() {
		t.Error("nothing has changed")
	}
	if now = append(now, "stun:two.example.org:3478"); o.told() {
		t.Error("the hub does not know the second one")
	}
}

func TestTheHubTakesOnlyServersOfThisKind(t *testing.T) {
	h := NewHub()
	k, name := number(1)
	opens(h, 1, here)
	_, before := holds(h)
	for _, ways := range [][]string{{"turn:turn.example.org:3478"}, {"https://example.org"}, {""}, slices.Repeat([]string{"stun:stun.example.org:3478"}, mostWays+1)} {
		if got := signed(h, k, here, http.MethodPut, name, "", List{Guests: []string{}, Ways: ways}); got != http.StatusBadRequest {
			t.Errorf("%q: %d", ways, got)
		}
	}
	if got := signed(h, k, here, http.MethodGet, name, "/relay", nil); got != http.StatusServiceUnavailable {
		t.Errorf("there is neither a relay nor a server, and the hub says %d", got)
	}
	if got := signed(h, k, here, http.MethodPut, name, "", List{Guests: []string{}, Ways: []string{"stun:stun.example.org:3478"}}); got/100 != 2 {
		t.Errorf("a right one: %d", got)
	}
	if _, now := holds(h); now <= before {
		t.Error("the hub does not count them")
	}
	if got := signed(h, k, here, http.MethodGet, name, "/relay", nil); got != http.StatusOK {
		t.Errorf("without a relay the servers are not said: %d", got)
	}
}

// A hub and an app of a version before do not know of them, and go on.
func TestAVersionWithoutServers(t *testing.T) {
	b, _ := json.Marshal(way{HubTURNCredentials: webrtcrtc.HubTURNCredentials{Username: "u"}, Ways: []string{"stun:stun.example.org:3478"}})
	var old struct {
		webrtcrtc.HubTURNCredentials
		Straight bool `json:"straight,omitempty"`
	}
	if err := json.Unmarshal(b, &old); err != nil || old.Username != "u" || !strings.Contains(string(b), `"ways"`) {
		t.Errorf("%s: %v", b, err)
	}
	if b, _ = json.Marshal(List{Guests: []string{}}); strings.Contains(string(b), "ways") {
		t.Errorf("an owner without servers says %s", b)
	}
}
