package main

import (
	"net/http"
	"net/netip"
	"strings"

	"github.com/pion/turn/v5"

	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/webrtcrtc"
)

// newRooms are the rooms of this hub. Whoever is in one may use the relay.
func (s *server) newRooms() *rooms.Hub {
	h := rooms.NewHub()
	h.From = addressFrom(s.cfg.addressFrom)
	h.May = func(r *http.Request) bool {
		return s.cfg.allowedOrgs == "" || authenticatedOrg(r) != "" && s.orgAllowed(authenticatedOrg(r))
	}
	if s.cfg.turnSecret != "" {
		h.Relay = func(key string, owner bool) (webrtcrtc.HubTURNCredentials, error) {
			name, password, err := turn.GenerateLongTermTURNRESTCredentials(s.cfg.turnSecret, s.relayName(key, owner), turnCredTTL)
			return webrtcrtc.HubTURNCredentials{Username: name, Password: password, TTL: int(turnCredTTL.Seconds()), URIs: s.turnURIs(), Realm: turnRealm(s.cfg)}, err
		}
	}
	return h
}

// addressFrom is how the hub knows the address of a caller, by --address-from: not at all, from
// the connection, or from the header with that name. A proxy adds to such a header at its end;
// what stands before that the caller can have written himself.
func addressFrom(how string) func(*http.Request) netip.Addr {
	switch how {
	case "":
		return nil
	case "connection":
		return func(r *http.Request) netip.Addr {
			at, _ := netip.ParseAddrPort(r.RemoteAddr)
			return at.Addr()
		}
	}
	return func(r *http.Request) netip.Addr {
		lines := r.Header.Values(how)
		if len(lines) == 0 {
			return netip.Addr{}
		}
		last := lines[len(lines)-1]
		last = strings.TrimSpace(last[strings.LastIndex(last, ",")+1:])
		if at, err := netip.ParseAddr(last); err == nil {
			return at
		}
		at, _ := netip.ParseAddrPort(last)
		return at.Addr()
	}
}

// old answers what an Agenity of a version without rooms asks for.
func old(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusUpgradeRequired, map[string]string{"error": rooms.Sentence})
}

// sameHome says whether both are one Agenity and its agents. Others meet in a room.
func sameHome(a, b string) bool {
	a, _, _ = strings.Cut(a, "~")
	b, _, _ = strings.Cut(b, "~")
	return a == b
}
