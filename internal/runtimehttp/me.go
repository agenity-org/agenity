package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/agenity-org/agenity/internal/runtime"
)

// What Agenity keeps for the person who asks, and shows to nobody else: the projects they want at the top of the page
// (docs/adr/0064). It is of no project: a name in it says nothing about whether there is such a project.

func (s *Server) meRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/me", s.ownPage)
	mux.HandleFunc("PUT /api/v1/me", s.keepsMe)
}

type meSeen struct {
	Stars []string `json:"stars"` // null while they have never chosen any
}

func (s *Server) ownPage(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, meSeen{Stars: s.rt.StarsOf(s.who(r.Context()))})
}

func (s *Server) keepsMe(w http.ResponseWriter, r *http.Request) {
	var is meSeen
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&is); err != nil || is.Stars == nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "Say which projects: {\"stars\": [\"shop\"]}."})
		return
	}
	err := s.rt.KeepStars(s.who(r.Context()), is.Stars)
	if no := runtime.SetupRefusal(""); errors.As(err, &no) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": no.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "The choice could not be kept: " + plain(err)})
		return
	}
	s.ownPage(w, r)
}
