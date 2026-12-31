package runtimehttp

import (
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// card is what a person reads of a ticket. The log has only its number.
type card struct {
	Number int    `json:"number"`
	Title  string `json:"title"`
	URL    string `json:"url,omitempty"`
}

// repoOf is the repository of a project, "" when it has none, and the names of its agents.
func (s *Server) repoOf(team string) (repo string, names []string) {
	for _, a := range s.rt.Raci(team).Who[1:] {
		names = append(names, a.Name)
		if is, runs := s.rt.Standing(a.Name); runs && repo == "" { // the lead is the first
			repo = s.rt.TicketRepo(is)
		}
	}
	return repo, names
}

// teamCourse answers GET /api/v1/teams/{name}/course: the project at every moment since its first
// ticket, each of its days, and when it is done (docs/adr/0037). The page only looks things up in it. It
// is what the log knows, so it does not wait for the Git server; when there is news, the stream of events
// says "course". ?zone= says where a day ends.
func (s *Server) teamCourse(w http.ResponseWriter, r *http.Request, team string) {
	repo, names := s.repoOf(team)
	answer := struct {
		Repo   string            `json:"repo,omitempty"`
		Server string            `json:"server,omitempty"` // as a person calls it
		Error  string            `json:"error,omitempty"`  // why it does not show the tickets now
		AsOf   *time.Time        `json:"as_of,omitempty"`  // and when it did the last time
		Cards  []card            `json:"cards"`
		When   *ledger.When      `json:"when,omitempty"` // when it is done, as far as that can be said
		Alone  []alone           `json:"alone"`          // in work, and nobody works on them
		Models map[string]string `json:"models"`         // what a person reads for each model in State.Cost
		*ledger.State
	}{Repo: repo, Cards: []card{}, Alone: []alone{}, Models: map[string]string{}}
	if repo != "" {
		now := time.Now().In(zone(r))
		is, err := s.Scribe.Known(r.Context(), repo, false, now)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "The log of this project cannot be read now."})
			return
		}
		if b, err := board.Open(s.rt.StateDir(), repo); err == nil {
			answer.Server = b.Server
		}
		end := s.Scribe.End(repo, is, now)
		answer.When, answer.Alone = &end, s.leftAlone(r.Context(), runtime.RepoAddress(repo), names, is.State, now)
		if answer.Error, answer.State = is.Said, &is.State; is.Said != "" && !is.AsOf.IsZero() {
			answer.AsOf = &is.AsOf
		}
		for _, i := range is.Issues {
			answer.Cards = append(answer.Cards, card{i.Number, i.Title, i.URL})
		}
		for name := range is.State.Cost.Until(now) {
			if model, by := strings.CutPrefix(name, ledger.ByModel); by && model != "" {
				answer.Models[model] = runtime.ShownModel(model)
			}
		}
	}
	writePacked(w, r, answer)
}

// teamWaited answers GET /api/v1/teams/{name}/waited: how many questions wait for whoever asks, and for each of
// the last days how many came for them and how long they waited, as Home counts them. What the others were asked is not in it. ?at= is a moment that is over. It is not
// in the course, because it changes with every minute while a question waits.
func (s *Server) teamWaited(w http.ResponseWriter, r *http.Request, team string) {
	at, past, ok := s.momentOf(w, r)
	if !ok {
		return
	}
	open := s.waiting(r.Context(), foryou.Question, &team)
	if past {
		open = s.waitedThen(r.Context(), foryou.Question, &team, at)
	}
	writeJSON(w, http.StatusOK, map[string]any{"open": len(open), "days": s.wasNeeded(r.Context(), &team, at)})
}

// writePacked answers with JSON that can be long: packed where the asker can read that, and with
// nothing at all when they have the same already.
func writePacked(w http.ResponseWriter, r *http.Request, v any) {
	text, err := json.Marshal(v)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	is := fmt.Sprintf(`"%x"`, sha256.Sum256(text))[:26] + `"`
	h := w.Header()
	h.Set("ETag", is)
	h.Set("Cache-Control", "private, no-cache") // the browser keeps it, and asks each time whether it is still so
	h.Set("Vary", "Accept-Encoding")
	if strings.TrimPrefix(r.Header.Get("If-None-Match"), "W/") == is { // a proxy that packs makes it a weak one
		w.WriteHeader(http.StatusNotModified)
		return
	}
	h.Set("Content-Type", "application/json")
	if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") || len(text) < 2<<10 {
		_, _ = w.Write(text)
		return
	}
	h.Set("Content-Encoding", "gzip")
	z, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	_, _ = z.Write(text)
	_ = z.Close()
}

// followCourses wakes the pages that are open when something is new in a project, and whoever looks after
// the questions of the person, see KeepsForYou.
func (s *Server) followCourses() {
	if s.Scribe != nil {
		s.Scribe.OnNews(func(project string) {
			s.courses.notify(runtime.RepoAddress(project))
			select {
			case s.moved <- struct{}{}:
			default: // it looks soon anyway
			}
		})
	}
}
