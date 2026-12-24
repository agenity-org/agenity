// internal/runtime/p0_595_mcp_url_topology_test.go is the regression
// guard for #595 — spawn-time .mcp.json URL must reflect the actual
// MCP listen port + the deployment topology, NOT the legacy
// `ws://chepherd:9090/mcp/ws` hardcode.
//
// Pre-#595 fallback: hardcoded ":9090" + assumed `chepherd` hostname.
// Broke every host-direct deploy (no `chepherd` container to resolve)
// AND every deploy that bound MCP on a non-9090 port.
//
// Post-#595: deriveAgentMCPURL picks the port from r.mcpListenAddr. Where the
// tools are for an agent in a container is in agent_network_test.go.
//
// Refs #595 #398 #414.
package runtime

import (
	"testing"
)

// An agent beside the daemon got ws://host.containers.internal, a name that
// only podman and docker give to containers, so it had none of Agenity's tools.
func TestAnAgentBesideTheDaemonGetsAnAddressThatExists(t *testing.T) {
	for listen, want := range map[string]string{
		"0.0.0.0:9090":   "ws://127.0.0.1:9090/mcp/ws",
		":9095":          "ws://127.0.0.1:9095/mcp/ws",
		"[::]:9090":      "ws://127.0.0.1:9090/mcp/ws",
		"127.0.0.1:9095": "ws://127.0.0.1:9095/mcp/ws",
		"[::1]:9090":     "ws://[::1]:9090/mcp/ws",
		"192.0.2.7:9090": "ws://192.0.2.7:9090/mcp/ws",
		"localhost:9090": "ws://localhost:9090/mcp/ws",
		"":               "ws://127.0.0.1:9090/mcp/ws",
	} {
		for _, hostname := range []string{"a-laptop", "chepherd", "workspace-0"} {
			t.Setenv("HOSTNAME", hostname)
			r := &Runtime{mcpListenAddr: listen, containerRuntime: &BareExecRuntime{}}
			if got := r.deriveAgentMCPURL(); got != want {
				t.Errorf("listening on %q as %s: got %q, want %q", listen, hostname, got, want)
			}
		}
	}
}

func TestP0_595_MCPPortFromListenAddr(t *testing.T) {
	cases := []struct {
		addr string
		want string
	}{
		{"127.0.0.1:9095", "9095"},
		{"0.0.0.0:9090", "9090"},
		{":8080", "8080"},
		{"localhost:5555", "5555"},
		{"[::1]:9090", "9090"},   // IPv6 bracketed — net.SplitHostPort handles this
		{"[::]:9099", "9099"},    // IPv6 any-address
		{"", "9090"},             // empty fallback
		{"no-colon", "9090"},     // malformed fallback
	}
	for _, c := range cases {
		if got := mcpPortFromListenAddr(c.addr); got != c.want {
			t.Errorf("mcpPortFromListenAddr(%q): got %q want %q", c.addr, got, c.want)
		}
	}
}
