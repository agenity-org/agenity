package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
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
	// Set takes the settings of the person: where the rounds run, how much one may use and which hosts it
	// reaches.
	Set(checks.Settings) error
	// Again puts a round that is over into the queue once more.
	Again(id string) error
	// Checking says whether the checks of a ticket are red, or not over yet.
	Checking(ctx context.Context, repo string, ticket int) bool
	// Found is what the last look at the main branch has found that is not safe, false when nobody has looked.
	Found(repo string) (checks.Found, bool)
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

// teamFound answers GET /api/v1/teams/{name}/found: what is not safe in the project, each with its file and line, the worst
// first. No secret is in it, see internal/safety. While nobody has looked it is empty, without a time.
func (s *Server) teamFound(w http.ResponseWriter, r *http.Request, team string) {
	if repo, _ := s.repoOf(team); repo != "" && s.Rounds != nil {
		if is, there := s.Rounds.Found(repo); there {
			writePacked(w, r, is)
			return
		}
	}
	writePacked(w, r, struct{}{})
}

// setRounds answers PUT /api/v1/rounds/settings with what holds from now on.
func (s *Server) setRounds(w http.ResponseWriter, r *http.Request) {
	if s.Rounds == nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "The checks after each push are switched off in this installation."})
		return
	}
	var want checks.Settings
	from := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	from.DisallowUnknownFields() // a setting that nobody knows would be gone without a word
	if err := from.Decode(&want); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "These settings cannot be read: " + err.Error()})
		return
	}
	// The code of every project goes there, so it is as with connecting a cluster (whoMay).
	if !askedBy(r.Context()).first && want.At != s.Rounds.Show("").Settings.At {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the person whose Agenity this is chooses where the checks run."})
		return
	}
	if err := s.Rounds.Set(want); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	is := s.Rounds.Show("")
	is.Rounds = []checks.Round{}
	writeJSON(w, http.StatusOK, is)
}

// roundAgain answers POST /api/v1/rounds/{id}/again.
func (s *Server) roundAgain(w http.ResponseWriter, r *http.Request) {
	err := checks.ErrNoRound
	if s.Rounds != nil {
		err = s.Rounds.Again(r.PathValue("id"))
	}
	switch {
	case errors.Is(err, checks.ErrNoRound):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
	case err != nil:
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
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
