package runtimehttp

import (
	"encoding/json"
	"net/http"

	"github.com/agenity-org/agenity/internal/board"
)

// What the person does with epics, see internal/board/epics.go and docs/adr/0067. All three change the project of the
// repository that they name.

// takesBody takes what is asked for out of the body. It has answered when it says no.
func takesBody(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(into); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return false
	}
	return true
}

// kanbanEpic puts a ticket into an epic, or out of its one with 0.
// POST /api/v1/kanban/epic  body: {repo, number, epic}
func (s *Server) kanbanEpic(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo         string
		Number, Epic int
	}
	if !takesBody(w, r, &req) {
		return
	}
	if err := s.Scribe.IntoEpic(r.Context(), req.Repo, req.Number, req.Epic); err != nil {
		boardSays(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "epic": req.Epic})
}

// kanbanEpics makes an epic, or changes the one with this number.
// POST /api/v1/kanban/epics  body: {repo, number, name, text, closed}
func (s *Server) kanbanEpics(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo       string
		Number     int
		Name, Text *string
		Closed     *bool
	}
	if !takesBody(w, r, &req) {
		return
	}
	e, err := s.Scribe.WritesEpic(r.Context(), req.Repo, req.Number, board.EpicChange{Name: req.Name, Text: req.Text, Closed: req.Closed})
	if err != nil {
		boardSays(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "epic": e})
}

// kanbanNew makes a ticket. When it is there and something of it is missing the answer says both.
// POST /api/v1/kanban/tickets  body: {repo, title, text, kind, epic}
func (s *Server) kanbanNew(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo, Title, Text, Kind string
		Epic                    int
	}
	if !takesBody(w, r, &req) {
		return
	}
	n, err := s.Scribe.Wants(r.Context(), req.Repo, board.Wish{Title: req.Title, Text: req.Text, Kind: req.Kind, Epic: req.Epic})
	switch {
	case n == 0:
		boardSays(w, err)
	case err != nil:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "number": n, "error": err.Error()})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "number": n})
	}
}
