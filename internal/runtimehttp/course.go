package runtimehttp

import (
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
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

// courseMark is how much of a course a page has: a ledger.Bookmark, the titles of so many tickets with their hash, and that
// of the sprints. The log has no titles, so nothing else says that somebody has written another one. Of the scores it is
// their hash, the last day that is over and the version of the rules.
type courseMark struct {
	ledger.Bookmark
	cards   int
	sum     string
	sprints string
	scores  string
	day     string
	rules   int
}

func (m courseMark) String() string {
	return fmt.Sprintf("%s_%d_%s_%s_%s_%s_%d", m.Bookmark, m.cards, m.sum, m.sprints, m.scores, m.day, m.rules)
}

func readCourseMark(s string) courseMark {
	parts := strings.Split(s, "_")
	if len(parts) != 7 {
		return courseMark{}
	}
	cards, err := strconv.Atoi(parts[1])
	rules, wrong := strconv.Atoi(parts[6])
	if err != nil || cards < 0 || wrong != nil {
		return courseMark{}
	}
	return courseMark{ledger.ReadBookmark(parts[0]), cards, parts[2], parts[3], parts[4], parts[5], rules}
}

func sumOf(cards []card) string {
	h := sha256.New()
	for _, c := range cards {
		_, _ = fmt.Fprintf(h, "%d %q %q\n", c.Number, c.Title, c.URL)
	}
	return fmt.Sprintf("%x", h.Sum(nil)[:8])
}

// sprintsOf are those of a project with their hash. They are counted anew each time, and are seldom others.
func (s *Server) sprintsOf(ctx context.Context, repo string, now time.Time) (*board.Sprints, string, error) {
	if s.Scribe == nil {
		return nil, "", nil
	}
	all, err := s.Scribe.SprintsOf(ctx, repo, now)
	if err != nil {
		return nil, "", err
	}
	text, err := json.Marshal(all)
	return &all, fmt.Sprintf("%x", sha256.Sum256(text))[:16], err
}

// repoOf is the repository of a project, "" when it has none, and the names of its agents. The error says why
// nobody can tell it now, and then nobody says that it has none.
func (s *Server) repoOf(team string) (repo string, names []string, err error) {
	for _, a := range s.rt.Raci(team).Who[1:] {
		names = append(names, a.Name)
		if is, runs := s.rt.Standing(a.Name); runs && repo == "" && err == nil { // the lead is the first
			repo, err = s.rt.WhichRepo(is)
		}
	}
	return repo, names, err
}

// teamCourse answers GET /api/v1/teams/{name}/course: the project at every moment since its first
// ticket, each of its days, and when it is done (docs/adr/0037). The page only looks things up in it. It
// is what the log knows, so it does not wait for the Git server; when there is news, the stream of events
// says "course". ?zone= says where a day ends.
//
// Each answer has a mark. Whoever asks with ?since= and that mark gets what is new behind it, with "after", and what can
// be another one at any time: what is known of the end, and of the tickets on which nobody works. When what they have is
// no part of the course any more, because something was learned late, a ticket has another title or Agenity began again,
// they get all of it. The sprints are in it when they are others than those that they have, and so are the scores, with the
// days that they do not have.
func (s *Server) teamCourse(w http.ResponseWriter, r *http.Request, team string) {
	repo, names, unknown := s.repoOf(team)
	answer := struct {
		Repo   string            `json:"repo,omitempty"`
		Server string            `json:"server,omitempty"` // as a person calls it
		Error  string            `json:"error,omitempty"`  // why it does not show the tickets now
		AsOf   *time.Time        `json:"as_of,omitempty"`  // and when it did the last time
		Mark   string            `json:"mark,omitempty"`
		After  string            `json:"after,omitempty"` // the mark behind which this is what is new, "" when it is all
		Cards  []card            `json:"cards"`
		When   *ledger.When      `json:"when,omitempty"` // when it is done, as far as that can be said
		Alone  []alone           `json:"alone"`          // in work, and nobody works on them
		Models map[string]string `json:"models"`         // what a person reads for each model in State
		Sprint *board.Sprints    `json:"sprints,omitempty"`
		Scores *ledger.Scores    `json:"scores,omitempty"`
		*ledger.State
	}{Repo: repo, Cards: []card{}, Alone: []alone{}, Models: map[string]string{}}
	if repo == "" {
		if unknown != nil {
			answer.Error = plain(unknown)
		}
		writePacked(w, r, answer)
		return
	}
	now := time.Now().In(zone(r))
	if r.URL.Query().Get("zone") != "" {
		s.Scribe.Clock(now.Location())
	}
	is, err := s.Scribe.Known(r.Context(), repo, false, now)
	var sprints *board.Sprints
	var sum string
	if err == nil {
		sprints, sum, err = s.sprintsOf(r.Context(), repo, now)
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "The log of this project cannot be read now."})
		return
	}
	if b, err := board.Open(s.rt.StateDir(), repo); err == nil {
		answer.Server = b.Server
	}
	end := s.endsWhen(r.Context(), repo, is, now)
	answer.When, answer.Alone = &end, s.leftAlone(r.Context(), runtime.RepoAddress(repo), names, is.State, s.doing(now))
	if answer.Error = is.Said; is.Said != "" && !is.AsOf.IsZero() {
		answer.AsOf = &is.AsOf
	}
	var cards []card
	for _, i := range slices.Backward(is.Issues) { // the new ones stand at the end
		cards = append(cards, card{i.Number, i.Title, i.URL})
	}
	scores := s.Scribe.Scores(repo, is, now)
	mark := courseMark{Bookmark: is.Bookmark(), cards: len(cards), sum: sumOf(cards), sprints: sum}
	if text, err := json.Marshal(scores); err == nil {
		mark.scores = fmt.Sprintf("%x", sha256.Sum256(text))[:16]
	}
	mark.day, mark.rules = scores.Last()
	answer.Mark = mark.String()
	// The mark stands for all the rest, so whoever has the same hears that before the rest is written.
	if text, err := json.Marshal(answer); err == nil && hasIt(w, r, text) {
		return
	}
	asked := r.URL.Query().Get("since")
	had := readCourseMark(asked)
	news, goesOn := is.Since(had.Bookmark)
	if goesOn && had.cards <= len(cards) && had.sum == sumOf(cards[:had.cards]) {
		answer.After, cards, scores = asked, cards[had.cards:], scores.After(had.day, had.rules)
	} else {
		news = is.State
	}
	if answer.After == "" || had.sprints != sum {
		answer.Sprint = sprints
	}
	if (answer.After == "" || had.scores != mark.scores) && scores.Now != nil {
		answer.Scores = &scores
	}
	answer.State, answer.Cards = &news, append(answer.Cards, cards...)
	for _, name := range news.Cost.Names() {
		if model, by := strings.CutPrefix(name, ledger.ByModel); by && model != "" {
			answer.Models[model] = runtime.ShownModel(model)
		}
	}
	for _, model := range news.Course.Models() {
		answer.Models[model] = runtime.ShownModel(model)
	}
	text, err := json.Marshal(answer)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
		return
	}
	pack(w, r, text)
}

// teamFlow answers POST /api/v1/teams/{name}/flow: how a person wants the sprints of a project, or that there are none
// (docs/adr/0035, 26). body: {off, hours, zone}. Nothing else changes with that.
func (s *Server) teamFlow(w http.ResponseWriter, r *http.Request) {
	var f ledger.Flow
	if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	repo, _, err := s.repoOf(r.PathValue("name"))
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": plain(err)})
		return
	}
	if repo == "" || s.Scribe == nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "This project has no tickets, so it has no sprints."})
		return
	}
	if err := s.Scribe.Flows(r.Context(), repo, f); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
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
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	if !hasIt(w, r, text) {
		pack(w, r, text)
	}
}

// hasIt says that whoever asks has this already, and has answered them then.
func hasIt(w http.ResponseWriter, r *http.Request, text []byte) bool {
	is := fmt.Sprintf(`"%x"`, sha256.Sum256(text))[:26] + `"`
	h := w.Header()
	h.Set("ETag", is)
	h.Set("Cache-Control", "private, no-cache") // the browser keeps it, and asks each time whether it is still so
	h.Set("Vary", "Accept-Encoding")
	if strings.TrimPrefix(r.Header.Get("If-None-Match"), "W/") == is { // a proxy that packs makes it a weak one
		w.WriteHeader(http.StatusNotModified)
		return true
	}
	return false
}

func pack(w http.ResponseWriter, r *http.Request, text []byte) {
	h := w.Header()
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
