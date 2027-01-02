package mcpserver

import "net/http"

// handleMaker takes `CONNECT host:443` from the program of an agent in a container of its own. What carries its calls has put
// the credential of the agent to them, as for its tools, and the same check looks at it: now, and while the connection is open.
func (s *Server) handleMaker(w http.ResponseWriter, r *http.Request) {
	by, ok := s.caller(r, "")
	if !ok || !by.agent {
		http.Error(w, "Agenity connects only an agent that runs with the maker of its model: "+errNoCaller+".", http.StatusProxyAuthRequired)
		return
	}
	s.rt.ToMaker(w, r, by.Caller, func() bool {
		now, ok := s.caller(r, "")
		return ok && now.agent && now.ID == by.ID
	})
}
