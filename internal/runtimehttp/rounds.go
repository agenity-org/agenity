package runtimehttp

import (
	"io"
	"net/http"
	"os"

	checks "github.com/agenity-org/agenity/internal/delivery"
)

// Rounds is what the page shows of the checks after each push (internal/delivery).
type Rounds interface {
	// Show is all of a repository, or of the whole installation for "".
	Show(repo string) checks.Shown
	// LogFile is where the log of a round lies, "" when there is no such round.
	LogFile(id string) string
}

// mostLog is how much of a log a page gets: the beginning, where the first error is, and the end.
const mostLog = 512 << 10

// rounds answers GET /api/v1/rounds: the queue of the installation and what came out.
func (s *Server) rounds(w http.ResponseWriter, r *http.Request) {
	if s.Rounds == nil {
		writeJSON(w, http.StatusOK, checks.Shown{Rounds: []checks.Round{}, Off: "The checks after each push are switched off in this installation."})
		return
	}
	writeJSON(w, http.StatusOK, s.Rounds.Show(r.URL.Query().Get("repo")))
}

// roundLog answers GET /api/v1/rounds/{id}/log. The text comes from code of an agent, so it goes
// out as a value and never as a page.
func (s *Server) roundLog(w http.ResponseWriter, r *http.Request) {
	no := func() { writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no log of this round."}) }
	if s.Rounds == nil {
		no()
		return
	}
	f, err := os.Open(s.Rounds.LogFile(r.PathValue("id")))
	if err != nil {
		no()
		return
	}
	defer f.Close()
	text, err := io.ReadAll(io.LimitReader(f, mostLog))
	if err != nil {
		no()
		return
	}
	if is, err := f.Stat(); err == nil && is.Size() > 2*mostLog {
		end := make([]byte, mostLog)
		n, _ := f.ReadAt(end, is.Size()-mostLog)
		text = append(append(text, "\n[some of it is left out here]\n"...), end[:n]...)
	} else {
		rest, _ := io.ReadAll(f)
		text = append(text, rest...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"log": string(text)})
}
