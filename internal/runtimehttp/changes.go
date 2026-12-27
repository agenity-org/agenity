package runtimehttp

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/agenity-org/agenity/internal/runtime"
)

// changes answers GET /api/v1/sessions/{name}/changes: what this agent, or whoever works in
// the same repository, changed since the last commit, which commits are not sent yet, and
// which files lie there. With ?file=<id of the list> it answers with the difference of that
// file, and with &whole=1 too with all of its lines. It only reads.
func (s *Server) changes(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !s.looksAt(w, r, name) {
		return
	}
	var (
		answer any
		err    error
	)
	switch q := r.URL.Query(); {
	case q.Has("whole"):
		answer, err = s.rt.Whole(r.Context(), name, q.Get("file"))
	case q.Has("file"):
		answer, err = s.rt.Difference(r.Context(), name, q.Get("file"))
	default:
		answer, err = s.rt.Changes(r.Context(), name)
	}
	if err != nil {
		cannotLook(w, name, err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

// files answers GET /api/v1/sessions/{name}/files with a zip of all files that changes
// lists, and with ?file=<id of the list> with that one. An agent wrote them, and a browser
// that showed one would run its scripts as this page's own: so it may only save them.
func (s *Server) files(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !s.looksAt(w, r, name) {
		return
	}
	q, began := r.URL.Query(), false
	if q.Has("file") && q.Get("file") == "" {
		cannotLook(w, name, runtime.ErrNoSuchFile)
		return
	}
	err := s.rt.Take(r.Context(), name, q.Get("file"), func(called string, size int64) io.Writer {
		began = true
		h := w.Header()
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", "attachment")
		if d := mime.FormatMediaType("attachment", map[string]string{"filename": called}); d != "" {
			h.Set("Content-Disposition", d)
		}
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		if size >= 0 {
			h.Set("Content-Length", strconv.FormatInt(size, 10))
		}
		return w
	})
	switch {
	case err != nil && began:
		panic(http.ErrAbortHandler) // so that nobody takes the part for the whole
	case err != nil:
		cannotLook(w, name, err)
	}
}

// looksAt says whether the agent runs, and otherwise answers.
func (s *Server) looksAt(w http.ResponseWriter, r *http.Request, name string) bool {
	// First of all: a browser keeps a 410 for good, also when the agent runs again.
	w.Header().Set("Cache-Control", "no-store")
	if s.rt != nil {
		if running, _ := s.rt.Get(name); running != nil {
			return true
		}
	}
	s.sessionByName(w, r) // it knows who is stopped and who never was
	return false
}

func cannotLook(w http.ResponseWriter, name string, err error) {
	switch {
	case errors.Is(err, runtime.ErrNoPlace):
		writeJSON(w, http.StatusGone, map[string]any{"error": err.Error(), "name": name, "live": false})
	case errors.Is(err, runtime.ErrNoSuchFile):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
	case errors.Is(err, runtime.ErrTooBig):
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]any{"error": err.Error()})
	case errors.Is(err, runtime.ErrSlowLook):
		writeJSON(w, http.StatusGatewayTimeout, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
	}
}
