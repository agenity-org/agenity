package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// boardSays answers with the sentence of a refusal. It is never a 401: at that the page
// asks a person to sign in to Agenity again.
func boardSays(w http.ResponseWriter, err error) {
	refusal := board.Refusal{Status: http.StatusBadGateway, Words: "This did not work. Try again in a few minutes."}
	if !errors.As(err, &refusal) && trouble.OfTheStore(err) {
		refusal = board.Refusal{Status: http.StatusInternalServerError, Words: plain(err)}
	}
	writeJSON(w, refusal.Status, map[string]any{"error": refusal.Words})
}

// kanbanTable answers GET /api/v1/kanban?repo=<address> with the board of a repository, in one
// form for all Git services, see board.Table. all=1 is with every proven card. What was
// closed because nobody wants it any more is not on the board.
func (s *Server) kanbanTable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	address := r.URL.Query().Get("repo")
	if address == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "repo required"})
		return
	}
	s.showsBoard(w, r, address)
}

// teamBoard answers GET /api/v1/teams/{name}/board with the same table, of the project with this name. A phone asks so
// (docs/adr/0089): which repository it is Agenity looks up itself, and an address in the question is not read. Of a project
// without a repository it says just that, and why where nobody can tell it now.
func (s *Server) teamBoard(w http.ResponseWriter, r *http.Request) {
	repo, _, unknown := s.repoOf(r.PathValue("name"))
	if repo != "" {
		s.showsBoard(w, r, repo)
		return
	}
	answer := map[string]any{"repo": ""}
	if unknown != nil {
		answer["error"] = plain(unknown)
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) showsBoard(w http.ResponseWriter, r *http.Request, address string) {
	table, err := s.Scribe.Table(r.Context(), address, r.URL.Query().Get("all") != "")
	if err != nil {
		boardSays(w, err)
		return
	}
	others := s.askedOthers(r.Context(), address)
	cards := make([]*board.Card, len(table.Cards))
	for i := range table.Cards {
		cards[i] = &table.Cards[i]
		waitsFor(cards[i], others)
		s.waitForOthers(address, cards[i])
	}
	s.standsStill(address, cards...)
	table.Steps = s.wayNow(r.Context(), address).at(table.Steps, cards...)
	writePacked(w, r, table)
}

// askedOthers are the tickets of a repository where somebody else than who asks was asked last whether they work, each
// with their name. A question that is open and for who asks comes before all others.
func (s *Server) askedOthers(ctx context.Context, repo string) map[int]string {
	names, mine := map[int]string{}, []int{}
	repo = runtime.RepoAddress(repo)
	for _, q := range s.rt.ForYou().All(func(q foryou.Item) bool { return q.Proof && q.Repo == repo }) { // the oldest first
		if names[q.Ticket] = s.notMeThen(ctx, q.Person, q.At); names[q.Ticket] == "" && q.Open() {
			mine = append(mine, q.Ticket)
		}
	}
	for _, n := range mine {
		delete(names, n)
	}
	return names
}

func waitsFor(c *board.Card, others map[int]string) {
	if c.Asked == ledger.Person {
		c.WaitsFor = others[c.Number]
	}
}

// kanbanMove puts a ticket into another column for the person, who has the last word: what they put
// under Proven is proven, and what they take from there is open again. With said they say what they
// saw. A page from before the update names a label instead of a column.
// POST /api/v1/kanban/move  body: {repo, number, to, said}
func (s *Server) kanbanMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Repo, To, Said string
		Number         int
		IssueNumber    int    `json:"issue_number"`
		StatusLabel    string `json:"status_label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.To == "" {
		req.Number, req.To = req.IssueNumber, columnOfLabel(req.StatusLabel)
	}
	put, name, err := s.puts(r.Context(), req.Repo, req.Number, req.To, strings.TrimSpace(req.Said), "")
	if err != nil {
		boardSays(w, err)
		return
	}
	s.letsGoOn(context.WithoutCancel(r.Context()), req.Repo, req.Number, put.Column, strings.TrimSpace(req.Said))
	answer := map[string]any{"ok": true, "column": put.Column}
	if name != "" {
		answer["told"] = name
	}
	writeJSON(w, http.StatusOK, answer)
}

// puts puts a ticket somewhere for the person, and tells everybody whom it concerns, see tellsOf. Until they know it the
// ticket is in the person's hand: that it is closed now wakes whoever ends the questions that nobody needs an answer
// to, and a question that ended that way has lost the answer that is on its way.
func (s *Server) puts(ctx context.Context, repo string, number int, to, seen, knows string) (put board.Put, repairs string, err error) {
	defer s.hand.takes(runtime.RepoAddress(repo), number)()
	if put, err = s.Scribe.Puts(ctx, repo, number, to, seen); err != nil {
		return put, "", err
	}
	repairs = s.tellsOf(ctx, repo, number, put, seen, knows)
	s.takesIn(ctx, repo, number, put)
	return put, repairs, nil
}

// takesIn tells whoever leads that a ticket counts now whose change the main branch does not have.
func (s *Server) takesIn(ctx context.Context, repo string, number int, put board.Put) {
	if put.Outside == "" {
		return
	}
	now := time.Now()
	lead, _, _ := s.rt.LetPass(runtime.RepoAddress(repo), number, now, now)
	if lead == "" {
		return // it stands in the ticket for whoever comes
	}
	if err := s.fromItself(ctx, lead, fmt.Sprintf("Ticket #%d “%s” works, and it counts as proven. Its change lies on the branch %s, and the main branch does not have it: take it in, so that people get it.", number, put.Issue.Title, put.Outside), forEverybody); err != nil {
		fmt.Fprintf(os.Stderr, "[board] %s does not hear that ticket #%d is not in the main branch: %v\n", lead, number, err)
	}
}

// inHand are the tickets that a person puts somewhere at this moment. The zero value has none.
type inHand struct {
	mu  sync.Mutex
	now map[string]int
}

func (h *inHand) takes(repo string, number int) (gives func()) {
	ticket := fmt.Sprint(repo, "#", number)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.now == nil {
		h.now = map[string]int{}
	}
	h.now[ticket]++
	return func() {
		h.mu.Lock()
		defer h.mu.Unlock()
		if h.now[ticket]--; h.now[ticket] == 0 {
			delete(h.now, ticket)
		}
	}
}

func (h *inHand) has(repo string, number int) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.now[fmt.Sprint(repo, "#", number)] > 0
}

// kanbanSize gives a ticket the size that the person says, whatever others have said.
// POST /api/v1/kanban/size  body: {repo, number, points}
func (s *Server) kanbanSize(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Repo           string
		Number, Points int
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if err := s.Scribe.Sizes(r.Context(), req.Repo, req.Number, req.Points); err != nil {
		boardSays(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// judges does what the person answers to the question whether a ticket works, with the same words as
// on its card: it is proven, or whoever built it repairs it. Whoever asked gets the answer as every other one.
func (s *Server) judges(ctx context.Context, q foryou.Item, passed bool, seen string) error {
	to := ledger.InWork
	if passed {
		to = ledger.Proven
	}
	_, _, err := s.puts(ctx, q.Repo, q.Ticket, to, seen, s.rt.NameNow(q.By))
	return err
}

// tellsOf tells everybody whom it concerns that the person has put a ticket somewhere. Whoever had asked
// them whether it works gets that as the answer, but for knows, who has it already. Whoever repairs it
// gets what they saw, and is returned.
//
// Whoever had asked somebody else hears how it stands, and not that they have answered: they have said nothing, and what
// they were asked nobody else reads (docs/adr/0029). And an agent that works for somebody else hears it from Agenity, without
// what the person says about it: that stands in the ticket, and only whoever it works for gives it work (docs/adr/0062).
func (s *Server) tellsOf(ctx context.Context, repo string, number int, put board.Put, seen, knows string) (repairs string) {
	repo = runtime.RepoAddress(repo)
	words, heard := board.Works, []string{knows}
	stands := fmt.Sprintf("Ticket #%d “%s” works.", number, put.Issue.Title)
	fact := stands
	if put.Failed {
		words = board.WorksNot + ": " + seen
		stands = fmt.Sprintf("Ticket #%d “%s” does not work yet: %s", number, put.Issue.Title, seen)
		fact = fmt.Sprintf("Ticket #%d “%s” does not work yet. What was seen stands in the ticket.", number, put.Issue.Title)
	}
	anew := false // whoever repairs it reads in a new conversation what was seen each time
	if put.Failed {
		if repairs = s.rt.Repairs(put.Builders, put.Holder.Agent, ""); repairs != "" {
			what, at := "The person looked, and it does not work: "+seen, runtime.Ticket{Repo: repo, Number: number}
			if _, info := s.rt.Get(repairs); info != nil && s.mayTell(ctx, info.Team, repairs) != nil {
				what = fact
			}
			anew = s.rt.SentBack(repairs, at, what, true, false)
		}
	}
	hears := func(team, to string) bool {
		if s.mayTell(ctx, team, to) != nil {
			return s.fromItself(ctx, to, fact, forEverybody) == nil
		}
		there, err := s.tell(ctx, team, to, stands, forEverybody)
		return err == nil && there
	}
	for _, q := range s.rt.ForYou().Waiting(foryou.Question) {
		if !q.Proof || q.Ticket != number || q.Repo != repo || !put.Failed && put.Column != ledger.Proven {
			continue
		}
		if !s.isFor(ctx, q) {
			_, first := s.rt.ForYou().End(q.ID, foryou.Closed, runtime.NoProofNow(number), time.Now())
			if to := s.rt.NameNow(q.By); first && to != "" && !slices.Contains(heard, to) {
				if hears(q.Team, to) {
					heard = append(heard, to)
				}
			}
			continue
		}
		q, first := s.rt.ForYou().End(q.ID, foryou.Answered, words, time.Now())
		if to := s.rt.NameNow(q.By); first && to != "" {
			if s.mayTell(ctx, q.Team, to) != nil { // its work was taken over meanwhile
				if hears(q.Team, to) {
					heard = append(heard, to)
				}
				continue
			}
			id := uuid.NewString()
			s.rt.ForYou().GoesTo(id, q.ID)
			if _, err := s.toAgent(ctx, id, to, about("Answers your question", q.Text, "")+"\n"+words); err != nil {
				fmt.Fprintf(os.Stderr, "[board] the answer about ticket #%d to %s: %v\n", number, to, err)
				continue
			}
			s.rt.ForYou().Belongs(id, q.ID)
			heard = append(heard, to)
		}
	}
	switch put.Column {
	case ledger.Proven:
		s.rt.TicketClosed(repo, number)
	case ledger.Unproven:
	default:
		s.rt.NoProof(repo, number)
	}
	if s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
	if repairs == "" || anew {
		return repairs
	}
	s.rt.WorksAt(repairs, number, true)
	if slices.Contains(heard, repairs) {
		return repairs
	}
	_, info := s.rt.Get(repairs)
	if !hears(info.Team, repairs) {
		return ""
	}
	return repairs
}

func columnOfLabel(label string) string {
	switch strings.ToLower(label) {
	case board.Columns[1].Label:
		return ledger.InWork
	case board.Columns[2].Label:
		return ledger.Unproven
	case board.Done.Label:
		return ledger.Proven
	case board.Columns[4].Label:
		return ledger.Parked
	}
	return ledger.Ready
}

// ticketNamed is the ticket that /api/v1/teams/{name}/tickets/{number} names. It goes by the name of
// a project that is here, and the address of its repository comes from the agents that work in it;
// ?agent= says of which one, for agents without a project can have several. Nobody can name another
// repository: this is open to phones, and whoever finds one must not read all that the connected
// account can reach.
func (s *Server) ticketNamed(w http.ResponseWriter, r *http.Request) (repo string, number int) {
	number, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || number < 1 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "A ticket has a number."})
		return "", 0
	}
	repo, names, err := s.repoOf(r.PathValue("name"))
	if agent := r.URL.Query().Get("agent"); slices.Contains(names, agent) {
		is, _ := s.rt.Standing(agent)
		repo, err = s.rt.WhichRepo(is)
	} else if agent != "" {
		repo, err = "", nil
	}
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": plain(err)})
	} else if repo == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no project with this name here, or it is at no Git server."})
	}
	return repo, number
}

// teamTicket answers GET /api/v1/teams/{name}/tickets/{number} with all that there is to say about
// one ticket, see board.Sheet.
func (s *Server) teamTicket(w http.ResponseWriter, r *http.Request) {
	repo, number := s.ticketNamed(w, r)
	if repo == "" {
		return
	}
	sheet, err := s.Scribe.Sheet(r.Context(), repo, number)
	if err != nil {
		boardSays(w, err)
		return
	}
	waitsFor(&sheet.Card, s.askedOthers(r.Context(), repo))
	s.waitForOthers(repo, &sheet.Card)
	s.standsStill(repo, &sheet.Card)
	now := s.wayNow(r.Context(), repo)
	sheet.Steps = now.at(sheet.Steps, &sheet.Card)
	if sheet.Out != nil && sheet.Out.How == ledger.ByStep && s.Steps != nil {
		if run, there := s.Steps.RunOf(sheet.Out.Run); there {
			sheet.Out.Step, sheet.Out.Place = run.Step, run.Place
		}
	}
	answer := struct {
		board.Sheet
		Round  *checks.Round     `json:"round,omitempty"` // the newest one of its checks
		Models map[string]string `json:"models"`          // what a person reads for each
		// Roles are the names of those because of which somebody ran on a model, by their IDs.
		Roles map[string]string `json:"roles,omitempty"`
		// Several people have been here, and the log says of a person only that it was one (docs/adr/0032). So nobody
		// may read "you" there.
		Several bool          `json:"several,omitempty"`
		Voices  *int          `json:"voices,omitempty"` // how many can say how big it is, when nobody has said it
		Second  *secondReader `json:"second_reader,omitempty"`
	}{Sheet: sheet, Second: now.reads.of(number), Models: map[string]string{}, Roles: map[string]string{}, Several: !s.alone()}
	if sheet.Poker == nil && sheet.Card.Guessed && s.rt != nil {
		most := min(len(s.rt.SeatsFree(repo, time.Now())), 2)
		answer.Voices = &most
	}
	if round, there := now.round[number]; there {
		answer.Round = &round
	}
	name := func(by ledger.By) {
		if by.Model != "" {
			answer.Models[by.Model] = runtime.ShownModel(by.Model)
		}
		if by.Role != "" && s.rt != nil {
			answer.Roles[by.Role] = s.rt.RoleName(by.Role)
		}
	}
	for _, h := range sheet.Hands {
		name(h.By)
	}
	for _, p := range sheet.Proofs {
		name(p.By)
	}
	writePacked(w, r, answer)
}

// proofPicture answers GET /api/v1/teams/{name}/tickets/{number}/pictures/{proof} with the picture
// that somebody showed. An agent has made the file, so a browser is told that it is a picture and
// nothing else.
func (s *Server) proofPicture(w http.ResponseWriter, r *http.Request) {
	repo, number := s.ticketNamed(w, r)
	if repo == "" {
		return
	}
	picture, err := s.Scribe.Picture(r.Context(), repo, number, r.PathValue("proof"))
	if err != nil || !runtime.IsPicture(picture) {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", http.DetectContentType(picture))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	_, _ = w.Write(picture)
}
