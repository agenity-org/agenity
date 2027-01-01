package mcpserver

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

const (
	mostTalk  = 72 << 20 // of a conversation that is packed. How long it may be itself says the runtime
	talkTakes = 2 * time.Minute
)

// handleTalk takes the conversation of an agent on OpenCode from its program (PUT, ?id=), and gives it back to the next one (GET). Both
// are packed with gzip. The credential says whose it is: there is no word for that of another agent.
func (s *Server) handleTalk(w http.ResponseWriter, r *http.Request) {
	by, ok := s.caller(r, "")
	if !ok || !by.agent {
		http.Error(w, errNoCaller, http.StatusUnauthorized)
		return
	}
	if r.Method == http.MethodGet {
		talk := s.rt.KeptTalk(by.Caller)
		if talk == nil {
			http.NotFound(w, r)
			return
		}
		defer talk.Close()
		w.Header().Set("Content-Type", "application/gzip")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = io.Copy(w, talk) // when the line is cut, the end of it is missing, and whoever unpacks it knows
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(talkTakes))
	switch err := s.rt.KeepsTalk(by.Caller, r.URL.Query().Get("id"), http.MaxBytesReader(w, r.Body, mostTalk)); {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, runtime.ErrNotItsTalk):
		http.Error(w, err.Error(), http.StatusForbidden)
	case errors.Is(err, runtime.ErrLongTalk), errors.As(err, new(*http.MaxBytesError)):
		http.Error(w, runtime.ErrLongTalk.Error(), http.StatusRequestEntityTooLarge)
	case errors.Is(err, runtime.ErrTalkLater):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	default:
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}
