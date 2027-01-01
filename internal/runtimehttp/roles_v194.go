package runtimehttp

import (
	"net/http"
	"slices"

	"github.com/agenity-org/agenity/internal/roles"
)

// The roles that an agent can be given, as they are now (docs/adr/0014). Whoever starts an agent chooses among them. They are
// changed at the page Rules, see rules_roles.go.

func (s *Server) listRoles(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.rt.RoleLibrary(""))
}

func (s *Server) oneRole(w http.ResponseWriter, r *http.Request) {
	all := s.rt.RoleLibrary("")
	i := slices.IndexFunc(all, func(one roles.Role) bool { return one.ID == r.PathValue("id") })
	if i < 0 {
		http.Error(w, "role not found", http.StatusNotFound)
		return
	}
	writeJSON(w, http.StatusOK, all[i])
}
