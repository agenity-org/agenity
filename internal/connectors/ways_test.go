package connectors

import (
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/webrtcrtc"
	"github.com/agenity-org/agenity/internal/webrtcrtc/stuntest"
)

// A server that somebody brings is asked as those of the folders are, and each can be on or off by itself.
func TestAWayOfAPerson(t *testing.T) {
	alone(t)
	stun := stuntest.New(t)
	before := (&Shelf{}).Ways()
	s, _ := added(t, hills("{kind: way, address: \"stun:{host}\"}", "asks: [{id: where, name: Where it is, fields: [{id: host, name: Host}]}]\n"), nil)
	if got := s.Ways(); !slices.Equal(got, before) {
		t.Errorf("nobody has typed where it is, and %q is asked", got)
	}
	if err := s.Fill("hills", map[string]string{"host": strings.TrimPrefix(stun.Address, "stun:")}); err != nil {
		t.Fatal(err)
	}
	if got := s.Ways(); !slices.Equal(got, append(slices.Clone(before), stun.Address)) {
		t.Fatalf("%q is asked", got)
	}
	it, _ := s.Get("hills")
	if says, err := s.try(t.Context(), it, it.Gives[0]); err != nil || says != "It says how the internet sees this computer." || stun.Asked.Load() == 0 {
		t.Errorf("%q %v", says, err)
	}
	if calls := it.Calls(); !slices.Contains(calls, strings.TrimPrefix(stun.Address, "stun:")) {
		t.Errorf("a person does not read where it goes: %q", calls)
	}
	stun.PacketConn.Close()
	if _, err := s.try(t.Context(), it, it.Gives[0]); err == nil || err.Error() != it.Name+" does not answer" {
		t.Errorf("it is silent: %v", err)
	}
	if err := s.Switch(it.ID, it.Gives[0].Kind, it.Gives[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if got := s.Ways(); !slices.Equal(got, before) {
		t.Errorf("it is switched off, and %q is asked", got)
	}
}

func TestTheAddressOfAWay(t *testing.T) {
	for address, is := range map[string]bool{
		"stun:stun.example.org:3478": true, "stun:{host}": true, "stun:{host}:{port}": true, "{address}": true,
		"https://stun.example.org": false, "turn:turn.example.org:3478": false, "stun.example.org:3478": false,
	} {
		if err := (&WayGift{}).check(address); (err == nil) != is {
			t.Errorf("%s: %v", address, err)
		}
	}
}

// Whoever opens a connection hears of them from the program itself, without a line in it that names one.
func TestTheShelfIsPluggedIn(t *testing.T) {
	if _, known := webrtcrtc.Servers(); !known {
		t.Error("nobody says which servers there are")
	}
}
