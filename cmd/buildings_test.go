package cmd

import (
	"strings"
	"testing"
)

func TestWhereAClusterCalls(t *testing.T) {
	for _, c := range []struct{ direct, public, hub, to string }{
		{"https://door.example.org", "https://agenity.example.org", "", "wss://door.example.org/building"}, // no sign-in stands in front of it
		{"", "https://agenity.example.org", "", "wss://agenity.example.org/building"},
		{"", "https://agenity.example.org", "https://hub.example.org", "wss://agenity.example.org/building"}, // its own address is the shorter way
		{"", "http://192.0.2.7:8080", "", "ws://192.0.2.7:8080/building"},
		{"", "https://example.org/agenity/", "", "wss://example.org/agenity/building"},
		{"", "http://localhost:8080", "https://hub.example.org/", "hub+https://hub.example.org"},
		{"", "http://127.0.0.1:8080", "", ""},
		{"", "http://[::1]:8080", "", ""},
		{"", "", "", ""},
	} {
		to, why := whereBuildingsCall(c.direct, c.public, c.hub)
		if to != c.to || (why == "") != (to != "") || to == "" && !strings.Contains(why, "--public-url") {
			t.Errorf("%q, %q and the hub %q: %q, %q", c.direct, c.public, c.hub, to, why)
		}
	}
}
