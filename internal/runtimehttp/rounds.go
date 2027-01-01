package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Rounds is what the page shows of the checks after each push (internal/delivery).
type Rounds interface {
	// Show is all of a repository, or of the whole installation for "".
	Show(repo string) checks.Shown
	// Busy is what agents try now, away from themselves, and how full the boxes are when somebody waits for one.
	Busy() checks.Busy
	// LogFile is where the log of a round lies, "" when there is no such round.
	LogFile(id string) string
	// Set takes the settings of the person: where the rounds run, how much one may use and which hosts it
	// reaches.
	Set(checks.Settings) error
	// Again puts a round that is over into the queue once more.
	Again(id string) error
	// Checking says whether the checks of a ticket are red, or not over yet.
	Checking(ctx context.Context, repo string, ticket int) bool
	// Says is the yes or the no to what a push changes about the checks (docs/adr/0049), and Open whether that waits for one.
	Says(id, by string, yes bool, words string) error
	Open(id string) bool
	// Found is what the last look at the main branch has found that is not safe, false when nobody has looked.
	Found(repo string) (checks.Found, bool)
	// Stands are the tickets that stand still after red rounds, and GoesOn is the word that lets one go on (docs/adr/0070).
	Stands(repo string) map[int]board.Held
	// Shut are the places where nothing new begins (docs/adr/0081).
	Shut(repo string) []checks.Shut
	GoesOn(ctx context.Context, repo, of, by string, person bool, why, to string) error
	// SecondReads are the changes of a repository that are read a second time, and what persons have said about that, by the ticket (docs/adr/0085).
	SecondReads(repo string) (now map[int]checks.Reading, words map[int]checks.Need)
	// NeedsReader and HasRead are what a person says there.
	NeedsReader(ctx context.Context, repo string, ticket int, by string, need *bool) error
	HasRead(ctx context.Context, repo string, ticket int, branch string, who checks.Reader, commit string, passed bool, points []checks.Point) (string, error)
}

// standsStill says it at a card, while somebody still wants the ticket built.
func (s *Server) standsStill(repo string, cards ...*board.Card) {
	if s.Rounds == nil {
		return
	}
	held := s.Rounds.Stands(runtime.RepoAddress(repo))
	for _, c := range cards {
		if is, stands := held[c.Number]; stands && c.Column != ledger.Proven && c.Column != ledger.Parked {
			if is.Place != "" && c.Column != ledger.Wishes && c.Column != ledger.Ready { // the person has let it begin all the same
				is.Place, is.Anew = "", 0
			}
			if is != (board.Held{}) {
				c.Held = &is
			}
		}
	}
}

// letsGoOn is for a ticket that the person has moved: that is their word for one that stands still, but not where they put it aside.
func (s *Server) letsGoOn(ctx context.Context, repo string, number int, to, said string) {
	if s.Rounds == nil || to == ledger.Proven || to == ledger.Parked {
		return
	}
	err := s.Rounds.GoesOn(ctx, runtime.RepoAddress(repo), strconv.Itoa(number), "the person", true, cmp.Or(said, "I have moved it on the Board."), "")
	if err != nil && !errors.Is(err, checks.ErrGoes) {
		fmt.Fprintf(os.Stderr, "[board] ticket #%d still stands: %v\n", number, err)
	}
}

// saysToChecks lets a change of the checks stay, or not, when that is what the person has answered to the question about it.
// Other words are for the agent that asked. When their word does not count and still could, the question waits again.
func (s *Server) saysToChecks(q foryou.Item, words string) error {
	is, yes, said := checks.Verdict(words)
	if q.Checks == "" || !is || s.Rounds == nil {
		return nil
	}
	err := s.Rounds.Says(q.Checks, "the person", yes, said)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[for-you] the answer to a change of the checks: %v\n", err)
		if s.Rounds.Open(q.Checks) {
			s.rt.ForYou().Again(q.ID)
		}
	}
	return err
}

// endsChecks ends the questions about changes of the checks that are gone, or that somebody else has allowed.
func (s *Server) endsChecks() {
	for _, q := range s.rt.ForYou().Waiting(foryou.Question) {
		if q.Checks != "" && s.Rounds != nil && !s.Rounds.Open(q.Checks) {
			s.rt.NoCheckAsks(q.ID)
		}
	}
}

// mostLog is how much of a log a page gets: the beginning, where the first error is, and the end.
const mostLog = 512 << 10

// rounds answers GET /api/v1/rounds: the queue of the installation and what came out.
func (s *Server) rounds(w http.ResponseWriter, r *http.Request) {
	if s.Rounds == nil {
		writeJSON(w, http.StatusOK, checks.Shown{Rounds: []checks.Round{}, Off: "The checks after each push are switched off in this installation."})
		return
	}
	is := s.Rounds.Show(r.URL.Query().Get("repo"))
	sees := map[string]bool{}
	is.Rounds = slices.DeleteFunc(is.Rounds, func(one checks.Round) bool {
		if _, asked := sees[one.Repo]; !asked {
			sees[one.Repo] = s.seesRepository(r.Context(), one.Repo)
		}
		return !sees[one.Repo]
	})
	writeJSON(w, http.StatusOK, is)
}

// teamFound answers GET /api/v1/teams/{name}/found: what is not safe in the project, each with its file and line, the worst
// first. No secret is in it, see internal/safety. While nobody has looked it is empty, without a time.
func (s *Server) teamFound(w http.ResponseWriter, r *http.Request, team string) {
	repo, _, err := s.repoOf(team)
	if err != nil { // else it would say that nobody has looked
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": plain(err)})
		return
	}
	if repo != "" && s.Rounds != nil {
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
	ofARound(w, err)
}

// roundAllow answers POST /api/v1/rounds/{id}/allow: the person lets stay what a push changes about the checks. Whoever has
// asked them needs no answer any more.
func (s *Server) roundAllow(w http.ResponseWriter, r *http.Request) {
	err := checks.ErrNoRound
	if s.Rounds != nil {
		err = s.Rounds.Says(r.PathValue("id"), "the person", true, "")
		s.endsChecks()
	}
	ofARound(w, err)
}

func ofARound(w http.ResponseWriter, err error) {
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
