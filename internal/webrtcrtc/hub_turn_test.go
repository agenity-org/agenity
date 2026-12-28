package webrtcrtc

import "testing"

func TestMergeTURN_PreservesSTUNDefaults(t *testing.T) {
	t.Parallel()
	creds := HubTURNCredentials{
		Username: "u", Password: "p",
		URIs: []string{"turn:hub:3478?transport=udp"},
	}
	merged := MergeTURN(Config{}, creds)
	// STUN defaults + the TURN entry.
	if len(merged.ICEServers) != len(DefaultICEServers())+1 {
		t.Fatalf("merged ICE servers = %d, want %d", len(merged.ICEServers), len(DefaultICEServers())+1)
	}
	last := merged.ICEServers[len(merged.ICEServers)-1]
	if last.Username != "u" || last.Credential != "p" {
		t.Errorf("TURN entry = %+v", last)
	}
}

func TestMergeTURN_NoURIsReturnsUnchanged(t *testing.T) {
	t.Parallel()
	in := Config{ChannelLabel: "a2a"}
	out := MergeTURN(in, HubTURNCredentials{})
	if len(out.ICEServers) != 0 || out.ChannelLabel != "a2a" {
		t.Fatalf("expected unchanged cfg, got %+v", out)
	}
}
