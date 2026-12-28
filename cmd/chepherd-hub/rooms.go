package main

import (
	"net/http"
	"net/netip"
	"strings"

	"github.com/pion/turn/v5"

	"github.com/agenity-org/agenity/internal/rooms"
)

// newRooms are the rooms of this hub. Whoever is in one may use the relay.
func (s *server) newRooms() *rooms.Hub {
	h := rooms.NewHub()
	h.From = addressFrom(s.cfg.addressFrom)
	h.May = func(r *http.Request) bool {
		return s.cfg.allowedOrgs == "" || authenticatedOrg(r) != "" && s.orgAllowed(authenticatedOrg(r))
	}
	if s.cfg.turnSecret != "" {
		h.Relay = func(key string, owner bool) (any, error) {
			name, password, err := turn.GenerateLongTermTURNRESTCredentials(s.cfg.turnSecret, s.relayName(key, owner), turnCredTTL)
			return turnCredentialsResponse{name, password, int(turnCredTTL.Seconds()), s.turnURIs(), turnRealm(s.cfg)}, err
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

// join is what somebody sees who opens an invitation in a browser. What stands behind the #
// opens the project, and no browser sends that to the hub.
func join(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	w.Header().Set("Referrer-Policy", "no-referrer")
	_, _ = w.Write([]byte(joinPage))
}

const joinPage = `<!doctype html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>An invitation to a project</title>
<style>
body { font: 17px/1.55 system-ui, sans-serif; max-width: 34rem; margin: 15vh auto 0; padding: 0 1.25rem; color: #1c2430; background: #fff }
li { margin: .4rem 0 }
p.small { color: #5a6472; font-size: 15px }
@media (prefers-color-scheme: dark) { body { color: #e6eaf0; background: #12161c } p.small { color: #9aa5b4 } }
</style>
<h1>You are invited to a project</h1>
<p>Somebody wants to work with you and your agents. The whole address of this page is the invitation.</p>
<ol>
<li>Copy the address of this page.</li>
<li>Open your own Agenity and choose <b>Projects</b>, then <b>Join a project</b>.</li>
<li>Paste the address there. You see whose project it is before you say yes.</li>
</ol>
<p class="small">The invitation works once and only for a short time. Do not pass it on: whoever opens it first has it.</p>
</html>
`
