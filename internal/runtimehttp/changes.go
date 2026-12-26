package runtimehttp

import (
	"errors"
	"net/http"

	"github.com/agenity-org/agenity/internal/runtime"
)

// changes answers GET /api/v1/sessions/{name}/changes: what this agent, or whoever works in
// the same repository, changed since the last commit, and which commits are not sent yet.
// With ?file=<id of the list> it answers with the difference of that file. It only reads.
func (s *Server) changes(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	// First of all: a browser keeps a 410 for good, also when the agent runs again.
	w.Header().Set("Cache-Control", "no-store")
	if s.rt == nil {
		s.sessionByName(w, r)
		return
	}
	if running, _ := s.rt.Get(name); running == nil {
		s.sessionByName(w, r) // it knows who is stopped and who never was
		return
	}
	var (
		answer any
		err    error
	)
	if r.URL.Query().Has("file") {
		answer, err = s.rt.Difference(r.Context(), name, r.URL.Query().Get("file"))
	} else {
		answer, err = s.rt.Changes(r.Context(), name)
	}
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, answer)
	case errors.Is(err, runtime.ErrNoPlace):
		writeJSON(w, http.StatusGone, map[string]any{"error": err.Error(), "name": name, "live": false})
	case errors.Is(err, runtime.ErrNoSuchFile):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
	case errors.Is(err, runtime.ErrSlowLook):
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
}
