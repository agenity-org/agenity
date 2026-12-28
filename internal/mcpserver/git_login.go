package mcpserver

import (
	"fmt"
	"net/http"
)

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
