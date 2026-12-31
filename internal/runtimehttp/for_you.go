package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	checks "github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// What waits for a person (docs/adr/0031): the questions of all projects, and the ways on which
// they are answered. An answer is a message of the person to the agent, like every other one.
//
// Each of them is for one person (docs/adr/0029): the others neither read nor answer it, and whoever asks for one of
// theirs hears that there is none.

func (s *Server) forYouRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/for-you", s.forYou)
	mux.HandleFunc("POST /api/v1/for-you/{id}/answer", s.answersQuestion)
	mux.HandleFunc("POST /api/v1/for-you/{id}/take-back", s.takesBack)
	mux.HandleFunc("GET /api/v1/asks", s.askedOf)
	s.lookRoutes(mux)
	s.mineRoutes(mux)
}

func (s *Server) forYou(w http.ResponseWriter, r *http.Request) {
	if s.rt == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "Nothing is kept here."})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"questions": s.waiting(r.Context(), foryou.Question, nil), "to_look_at": s.waiting(r.Context(), foryou.Look, nil)})
}

// isFor says whether whoever asks may see what an agent has put before one person. What is for everybody in a project
// is for them too.
func (s *Server) isFor(ctx context.Context, i foryou.Item) bool {
	return !foryou.OfOne(i.Kind) || s.isMine(ctx, i.Person, i.At)
}

// oneFor is the one with this ID, when it is for whoever asks.
func (s *Server) oneFor(ctx context.Context, id string) (foryou.Item, bool) {
	is, known := s.rt.ForYou().One(id)
	if !known || !s.isFor(ctx, is) {
		return foryou.Item{}, false
	}
	return is, true
}

// waiting are the open ones of a kind for whoever asks, the oldest first, with the names that the agents have now.
// project is nil for all of them.
func (s *Server) waiting(ctx context.Context, kind foryou.Kind, project *string) []foryou.Item {
	all := []foryou.Item{}
	for _, i := range s.rt.ForYou().Waiting(kind) {
		if (project == nil || i.Team == *project) && s.isFor(ctx, i) {
			all = append(all, s.asItIsNow(i))
		}
	}
	return all
}

func (s *Server) asItIsNow(i foryou.Item) foryou.Item {
	i.From = cmp.Or(s.rt.NameNow(i.By), i.From)
	return i
}

// asksNow are the open questions to whoever asks of the agent that has this name now.
func (s *Server) asksNow(ctx context.Context, name string) []foryou.Item {
	return slices.DeleteFunc(s.waiting(ctx, foryou.Question, nil), func(q foryou.Item) bool { return q.From != name })
}

// itsAnswer is what the agent reads before the words of the person, so that it knows what they are
// about. The chat shows the question over them instead.
var itsAnswer = regexp.MustCompile(`^(?:\((?:Answers your question|Takes back your decision) “[^”]*”[^\n]*\)\n)+\n`)

func about(what, text, more string) string {
	text = strings.ReplaceAll(strings.Join(strings.Fields(text), " "), "”", "\"")
	return fmt.Sprintf("(%s “%s”%s)\n", what, short(text, 300), more)
}

// answersTo stands over an answer of whoever asks to a question that an agent asked them. With several people it says that
// it is between the two, but for what a ticket keeps in any case: whether it works. A lead reads whether the answer to its
// plan is noted already.
func (s *Server) answersTo(ctx context.Context, q foryou.Item) string {
	more := ""
	if between := s.rt.BetweenYou(s.who(ctx)); between != "" && !q.Proof {
		more = "." + between
	}
	if q.Plan != "" {
		more = ". " + s.rt.NextOnPlan(q) + strings.TrimPrefix(more, ".")
	}
	if q.Ask != "" {
		more = ". Agenity does what they say about it, so do nothing about it yourself" + more
	}
	return about("Answers your question", q.Text, more)
}

// answers ends the questions that the person has just answered, and returns them. ids are the ones that
// they meant. When whoever sends the message does not say it (nil), it is the only open question of that
// agent, unless the person asks something themselves.
//
// Whether a ticket works they say in so many words, see board.Verdict: that is its proof, and nothing is
// taken for it that only could be meant. Nor is it for the yes to a plan: the lead reads what they write, and notes it.
func (s *Server) answers(ctx context.Context, agent string, ids *[]string, words string) (ended []foryou.Item) {
	how := foryou.Answered
	verdict, passed, seen := board.Verdict(words)
	open := s.asksNow(ctx, agent)
	if ids == nil {
		open = slices.DeleteFunc(open, func(q foryou.Item) bool { return q.Plan != "" })
		if how = foryou.InTheChat; len(open) != 1 || runtime.IsQuestion(words) {
			return nil
		}
	} else {
		open = slices.DeleteFunc(open, func(q foryou.Item) bool { return !slices.Contains(*ids, q.ID) })
	}
	for _, q := range open {
		if q.Proof && ids == nil && !verdict {
			continue
		}
		if is, _, _ := checks.Verdict(words); q.Checks != "" && ids == nil && !is {
			continue
		}
		q, first := s.rt.ForYou().End(q.ID, how, words, time.Now())
		if !first {
			continue
		}
		if q.Proof && verdict {
			if err := s.judges(ctx, q, passed, seen); err != nil {
				fmt.Fprintf(os.Stderr, "[for-you] the proof of ticket #%d: %v\n", q.Ticket, err)
				s.rt.ForYou().Again(q.ID)
				continue
			}
		}
		if s.saysToPlan(ctx, q, words) != nil || s.saysToChecks(q, words) != nil {
			continue
		}
		ended = append(ended, q)
	}
	return ended
}

// belongs notes which questions a message of the person answers, or lets them wait again when it
// could not be kept.
func (s *Server) belongs(message string, ended []foryou.Item, err error) {
	for _, q := range ended {
		if err != nil {
			s.rt.ForYou().Again(q.ID)
		} else {
			s.rt.ForYou().Belongs(message, q.ID)
		}
	}
	if len(ended) > 0 && s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
}

// answersQuestion sends the answer that the person gave under a question.
func (s *Server) answersQuestion(w http.ResponseWriter, r *http.Request) {
	s.ends(w, r, foryou.Question, foryou.Answered, func(q foryou.Item, words string) string {
		return s.answersTo(r.Context(), q) + "\n" + words
	})
}

// takesBack tells the agent that a decision does not hold any more.
func (s *Server) takesBack(w http.ResponseWriter, r *http.Request) {
	s.ends(w, r, foryou.Decision, foryou.TakenBack, func(d foryou.Item, words string) string {
		return about("Takes back your decision", d.Text, ". Undo what followed from it where that is possible, and ask before you decide this again."+s.rt.BetweenYou(s.who(r.Context()))) + "\n" + words
	})
}

func (s *Server) ends(w http.ResponseWriter, r *http.Request, kind foryou.Kind, how foryou.How, body func(foryou.Item, string) string) {
	if !s.keepsChats(w) {
		return
	}
	var a struct {
		Text string
		Zone *int   // as in chatWrite
		By   string // as in fromPage
	}
	err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&a)
	a.Text = strings.TrimSpace(a.Text)
	if kind == foryou.Decision && a.Text == "" {
		a.Text = "I take this back."
	}
	if err != nil || a.Text == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "The answer is empty, or it cannot be read."})
		return
	}
	if a.Zone != nil {
		s.rt.PersonIsAt(s.who(r.Context()), *a.Zone)
	}
	if err := s.canBe(r.Context(), fromPage{By: a.By}); err != nil {
		notSaid(w, err)
		return
	}
	r = r.WithContext(context.WithoutCancel(r.Context())) // as in chatWrite: a question that is over has its answer
	list := s.rt.ForYou()
	is, known := s.oneFor(r.Context(), r.PathValue("id"))
	if !known || is.Kind != kind {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This is not there any more."})
		return
	}
	to := s.rt.NameNow(is.By)
	if to == "" && is.Open() {
		s.rt.NobodyAsks()
		writeJSON(w, http.StatusGone, map[string]any{"error": "The agent that wrote this is gone."})
		return
	}
	is, first := list.End(is.ID, how, a.Text, time.Now())
	if !first { // on another device, or it is over
		writeJSON(w, http.StatusConflict, map[string]any{"error": over(is), "item": s.asItIsNow(is)})
		return
	}
	if verdict, passed, seen := board.Verdict(a.Text); is.Proof && verdict {
		if err := s.judges(r.Context(), is, passed, seen); err != nil {
			list.Again(is.ID)
			boardSays(w, err)
			return
		}
	}
	if err := s.saysToPlan(r.Context(), is, a.Text); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Your answer does not count: " + err.Error() + "."})
		return
	}
	if err := s.saysToChecks(is, a.Text); err != nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error()})
		return
	}
	sent, err := s.toAgent(r.Context(), to, body(is, a.Text))
	if err != nil {
		s.belongs("", []foryou.Item{is}, err)
		fmt.Fprintf(os.Stderr, "[for-you] an answer to %s: %v\n", to, err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("The answer could not be kept.", err)})
		return
	}
	s.belongs(sent["id"].(string), []foryou.Item{is}, nil)
	writeJSON(w, http.StatusCreated, map[string]any{"id": sent["id"], "at": sent["created_at"], "to": to, "missed": len(sent["delivered"].([]string)) == 0, "stopped": s.rt.IsStopped(to)})
}

// saysToPlan lets a plan hold, or takes it away, when that is what the person has answered to the question about it. Other
// words the lead reads and notes. When it cannot be, the question waits again.
func (s *Server) saysToPlan(ctx context.Context, q foryou.Item, words string) error {
	s.saysToAsk(q, words)
	is, yes := runtime.PlanWord(words)
	if q.Plan == "" || !is {
		return nil
	}
	err := s.rt.SaysToPlan(q, s.who(ctx), yes)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[for-you] the answer to the plan of %s: %v\n", q.From, err)
		s.rt.ForYou().Again(q.ID)
		s.rt.AsksAboutPlans()
	}
	return err
}

// over says why something does not wait any more.
func over(i foryou.Item) string {
	switch i.How {
	case foryou.Answered, foryou.InTheChat:
		return "This is answered already: “" + short(i.Said, 300) + "”"
	case foryou.TakenBack:
		return "This is taken back already."
	case foryou.Kept:
		return "This is kept for the project already."
	case foryou.KeptForMe:
		return "You have kept this already."
	case foryou.NotKept:
		return "You have said no to this already."
	}
	return cmp.Or(i.Said, "This is over already.")
}

// toAgent is a message of the person to this agent alone, about something that only they were asked.
func (s *Server) toAgent(ctx context.Context, name, body string) (map[string]any, error) {
	is, _ := s.chatPartner(ctx, name)
	ch, err := channelOfAnswer(ctx, s.rt, s.ChannelStore, is.Team)
	if err != nil {
		return nil, err
	}
	return s.postTo(ctx, "", ch, is.Team, "operator", body, name, anAnswer)
}

// ─── what ends by itself ─────────────────────────────────────────

// looksEach is how often somebody looks whether the open questions still need an answer.
const looksEach = time.Minute

// KeepsForYou ends the questions that nobody needs an answer to any more, until ctx ends: their
// ticket is closed, also by somebody at the Git server, or the agent is gone. Whether a ticket works
// nobody asks any more the moment that it goes back. And it asks about the plans that wait since before this program began.
func (s *Server) KeepsForYou(ctx context.Context) {
	s.rt.AsksAboutPlans()
	round := time.NewTicker(looksEach)
	defer round.Stop()
	var asked <-chan time.Time // see asksSettle
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.moved:
			// What is known here can be a moment behind, so it only says for which ones the Git server is asked.
			s.endsAbout(ctx, func(q foryou.Item) bool { return q.Proof && s.Scribe.Looks(q.Repo, q.Ticket) != ledger.Person })
		case <-s.rt.AsksNews():
			if asked == nil {
				asked = time.After(asksSettle)
			}
		case <-asked:
			asked = nil
			s.bringsAsks(ctx, time.Now())
		case <-round.C:
			s.endsWhatIsOver(ctx)
		}
	}
}

func (s *Server) endsWhatIsOver(ctx context.Context) {
	s.rt.NobodyAsks()
	s.rt.NoProject()
	s.rt.AsksAboutPlans()
	s.rt.ForYou().Sweep(time.Now())
	s.endsChecks()
	s.endsAbout(ctx, func(foryou.Item) bool { return true })
	s.asksInPlace(ctx, time.Now())
	s.bringsAsks(ctx, time.Now())
}

// endsAbout asks the Git server about the tickets of these questions, and ends those that are over. Whoever asked hears
// that: somebody can have closed the ticket at the Git server, and an agent that waits for an answer waits for good.
func (s *Server) endsAbout(ctx context.Context, these func(foryou.Item) bool) {
	looked := map[string]bool{}
	for _, q := range s.rt.ForYou().Waiting(foryou.Question) {
		ticket := fmt.Sprint(q.Repo, "#", q.Ticket)
		if q.Ticket == 0 || q.Repo == "" || looked[ticket] || len(looked) >= 20 || !these(q) {
			continue
		}
		looked[ticket] = true
		b, err := board.Open(s.rt.StateDir(), q.Repo)
		if err != nil {
			continue // nobody can look there now
		}
		asks, cancel := context.WithTimeout(ctx, 10*time.Second)
		issue, err := b.Read(asks, q.Ticket)
		over := false
		if err == nil && s.Scribe != nil {
			is, _, err := s.Scribe.Standing(asks, q.Repo, issue)
			over = err == nil && is.Looks() != ledger.Person
		}
		cancel()
		if err != nil || s.hand.has(q.Repo, q.Ticket) { // the person says it now, and then they hear that
			continue
		}
		if issue.Closed {
			s.noAnswer(ctx, s.rt.TicketShut(q.Repo, q.Ticket), fmt.Sprintf("Ticket #%d “%s” is closed now, so nobody answers what you asked about it. Go on with what comes next.", q.Ticket, issue.Title))
		}
		if over {
			s.noAnswer(ctx, s.rt.NoProof(q.Repo, q.Ticket), fmt.Sprintf("Ticket #%d “%s” does not wait for its proof any more, so nobody says now whether it works. Look at how it stands, and ask again when it is built.", q.Ticket, issue.Title))
		}
	}
}

// noAnswer lets everybody who had asked one of these hear why no answer comes.
func (s *Server) noAnswer(ctx context.Context, ended []foryou.Item, why string) {
	heard := map[string]bool{"": true}
	for _, q := range ended {
		if to := s.rt.NameNow(q.By); !heard[to] {
			heard[to] = true
			if err := s.fromItself(ctx, to, why); err != nil {
				fmt.Fprintf(os.Stderr, "[for-you] %s does not hear that nobody answers about ticket #%d: %v\n", to, q.Ticket, err)
			}
		}
	}
}

// ─── what calls the person ───────────────────────────────────────

// calling is the newest thing in a chat that calls the person: a question that is open, or an answer
// that they have not read. Nothing else does.
type calling struct {
	Text     string    `json:"text"`
	At       time.Time `json:"at"`
	Question bool      `json:"question,omitempty"`
	Choices  []string  `json:"choices,omitempty"`
}

// newestCall is when the last of them came to whoever asks.
func (s *Server) newestCall(ctx context.Context) (newest time.Time) {
	for _, c := range s.chatList(ctx) {
		if c.Calls != nil && c.Calls.At.After(newest) {
			newest = c.Calls.At
		}
	}
	return newest
}

// isRead says whether the chat counts a message of an agent as one to read: a question, an answer, and
// what has no kind. The others stand there, and nobody has to look.
func isRead(kind string) bool {
	k, named := foryou.KindOf(kind)
	return !named || k == foryou.Question || k == foryou.Answer
}

// answersThem says whether a message is an answer that the person waits for. What Agenity itself says is one,
// but for what it says about the question of an agent, which has called them already.
func (s *Server) answersThem(m chatRow, itself bool) bool {
	if !itself || m.Kind == "note" {
		return m.Kind == string(foryou.Answer)
	}
	about, known := s.rt.ForYou().One(m.Answers)
	return !known || about.Kind != foryou.Question
}
