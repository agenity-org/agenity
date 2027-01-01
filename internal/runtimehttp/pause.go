package runtimehttp

import (
	"encoding/json"
	"net/http"
)

// pauseTeam answers POST /api/v1/teams/{name}/pause: a person pauses a project, or lets it go on (docs/adr/0083). body: {paused}.
func (s *Server) pauseTeam(w http.ResponseWriter, r *http.Request) {
	var is struct {
		Paused *bool `json:"paused"`
	}
	if err := json.NewDecoder(r.Body).Decode(&is); err != nil || is.Paused == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "say whether the project is paused"})
		return
	}
	pause, err := s.rt.PauseProject(r.PathValue("name"), s.who(r.Context()), *is.Paused)
	if err != nil {
		writeJSON(w, busyOr400(err), map[string]any{"error": plain(err)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"paused": pause})
}
