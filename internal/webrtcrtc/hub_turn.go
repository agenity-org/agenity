// internal/webrtcrtc/hub_turn.go: the relay of a hub, for two computers that cannot reach each
// other. The hub gives an account that is good for some minutes (/v2/rooms/<name>/relay, see
// internal/rooms). With it ICE gathers relay candidates beside its own.
package webrtcrtc

import "github.com/pion/webrtc/v4"

// HubTURNCredentials is an account at the relay, as the hub writes it.
type HubTURNCredentials struct {
	Username string   `json:"username"`
	Password string   `json:"password"`
	TTL      int      `json:"ttl"` // seconds
	URIs     []string `json:"uris"`
	Realm    string   `json:"realm"`
}

// ICEServer converts the creds into a webrtc.ICEServer. Returns
// the zero value (no URIs) when the hub has no TURN configured.
func (c HubTURNCredentials) ICEServer() webrtc.ICEServer {
	return webrtc.ICEServer{
		URLs:       c.URIs,
		Username:   c.Username,
		Credential: c.Password,
	}
}

// MergeTURN returns a copy of cfg with the TURN ICEServer appended to
// its ICEServers. STUN defaults are preserved (when cfg.ICEServers was
// empty, DefaultICEServers() is materialized first so the TURN entry
// doesn't suppress the STUN fallback inside NewPeerConnection). A creds
// value with no URIs (TURN disabled) returns cfg unchanged.
func MergeTURN(cfg Config, creds HubTURNCredentials) Config {
	if len(creds.URIs) == 0 {
		return cfg
	}
	servers := cfg.ICEServers
	if len(servers) == 0 {
		servers = DefaultICEServers()
	}
	merged := make([]webrtc.ICEServer, 0, len(servers)+1)
	merged = append(merged, servers...)
	merged = append(merged, creds.ICEServer())
	out := cfg
	out.ICEServers = merged
	return out
}
