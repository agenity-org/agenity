package mcpserver

import (
	"encoding/json"
	"fmt"
	"net/http"
)

// handleKits answers `agenity commands` in the place of an agent: how the project that it works in is built and tested.
func (s *Server) handleKits(w http.ResponseWriter, r *http.Request) {
	by, ok := s.caller(r, "")
	if !ok || !by.agent {
		http.Error(w, errNoCaller, http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(s.rt.KitsFor(by.Caller).Wire())
}

// handleGitLogin answers `agenity git-login`, which git runs in the clone of an agent: with the
// login for one server, in git's own words. The agent shows its own credential, and gets only
// what the project that it works in has.
func (s *Server) handleGitLogin(w http.ResponseWriter, r *http.Request) {
	by, ok := s.caller(r, "")
	if !ok || !by.agent {
		http.Error(w, errNoCaller, http.StatusUnauthorized)
		return
	}
	user, password, err := s.rt.GitLoginFor(by.Caller, r.FormValue("server"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, "username=%s\npassword=%s\n", user, password)
}
