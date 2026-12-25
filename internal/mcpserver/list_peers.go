// internal/mcpserver/list_peers.go — V0.9.2-ARCHITECTURE §10 Pattern
// 1 step 1: agenity.list_peers MCP tool — Agent Card directory in
// the caller's team scope.
//
// Wire shape matches worker2's Wave D1 (#467) /api/v1/agents/
// directory endpoint verbatim: {sid, name, agent_card_url} per
// entry. Data source is rt.List() filtered by team — same path
// agentsDirectory uses in internal/runtimehttp/agents_v172.go. The
// k3 MCP tool is the agent-facing wrapper; D1 is the operator/
// dashboard-facing HTTP surface. ONE shape, two callers.
//
// agent_card_url construction:
//   - If Server.a2aBaseURL is set (via SetA2ABaseURL, wired from
//     cmd/run.go), uses scheme://host portion to template the §12.1
//     well-known URI: <a2aBaseURL>/a2a/<sid>/.well-known/agent-card.json
//   - Otherwise emits the RELATIVE path /a2a/<sid>/.well-known/
//     agent-card.json. Callers (agents inside containers) resolve
//     relative to the daemon they're already talking to.
//
// Wave R3 (per-runner Agent Card hosting) replaces this with each
// runner's own A2ABaseURL from the registration record. Shape stays.
//
// Refs #474 #467 #455 V0.9.2-ARCHITECTURE §10 Pattern 1 §12.2.
package mcpserver

import (
	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/runtime"
)

// listPeerEntry is the per-peer wire shape. JSON tags MUST match
// internal/runtimehttp/agents_v172.go directoryEntry — the spec is
// frozen at the D1 contract. The External flag (#671) lets callers
// distinguish chepherd-managed PTY sessions from externally-registered
// A2A peers (#669); omitted on the wire when false to preserve the
// frozen shape for managed entries.
type listPeerEntry struct {
	SID          string `json:"sid"`
	Name         string `json:"name"`
	AgentCardURL string `json:"agent_card_url"`
	External     bool   `json:"external,omitempty"`
}

// buildListPeersEntries filters the runtime's session registry AND the
// #669 external peer registry to the given team, excludes the caller's
// own session, and projects each entry into {sid, name, agent_card_url,
// external?}. External A2A peers carry External=true and use their
// self-advertised AgentCardURL verbatim (peers self-host their cards).
//
// Empty teamFilter returns an empty slice (callers in no team have no
// team peers; agenity.list is the right tool for global view).
func buildListPeersEntries(rt *runtime.Runtime, caller, teamFilter, baseURL string) []listPeerEntry {
	entries := []listPeerEntry{}
	if rt == nil {
		return entries
	}
	in := map[string]bool{}
	if teamFilter != "" {
		for _, a := range rt.AgentsIn(teamFilter) {
			in[a.Name] = a.Runs && a.Name != caller
		}
	}
	for _, info := range rt.List() {
		if info == nil || info.Exited || !in[info.Name] {
			continue
		}
		entries = append(entries, listPeerEntry{
			SID:          info.ID,
			Name:         info.Name,
			AgentCardURL: agentCardURL(baseURL, info.ID),
		})
	}
	if teamFilter != "" && rt.Peers() != nil {
		for _, p := range rt.Peers().ListByTeam(teamFilter) {
			if p.Name == caller {
				continue
			}
			entries = append(entries, listPeerEntry{
				SID:          p.Name,
				Name:         p.Name,
				AgentCardURL: p.AgentCardURL,
				External:     true,
			})
		}
	}
	return entries
}

// agentCardURL templates the §12.1 well-known URI. If baseURL is
// empty the result is a relative path the caller resolves against
// its daemon's known origin.
func agentCardURL(baseURL, sid string) string {
	if baseURL == "" {
		return "/a2a/" + sid + a2a.AgentCardPath
	}
	// baseURL is "scheme://host[:port]"; trim trailing slash so we
	// don't emit a double-slash.
	for len(baseURL) > 0 && baseURL[len(baseURL)-1] == '/' {
		baseURL = baseURL[:len(baseURL)-1]
	}
	return baseURL + "/a2a/" + sid + a2a.AgentCardPath
}

// SetA2ABaseURL configures the daemon's externally-reachable base
// URL (scheme://host:port) so agenity.list_peers emits absolute
// agent_card_urls. Empty leaves URLs relative — agents resolve
// against the daemon they're already connected to. Wired by
// cmd/run.go after the runtime HTTP listen address is known.
//
// Refs #474.
func (s *Server) SetA2ABaseURL(url string) {
	s.a2aBaseURL = url
}
