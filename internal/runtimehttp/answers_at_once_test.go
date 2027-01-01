package runtimehttp

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// quickAgent is one that answers in the same moment in which a message reaches it, before whoever has sent it goes on.
type quickAgent struct {
	a2a.Deliverer
	answers func(a2a.Message)
}

func (a *quickAgent) Deliver(ctx context.Context, m a2a.Message) (*a2a.Task, error) {
	task, err := a.Deliverer.Deliver(ctx, m)
	if err == nil {
		a.answers(m)
	}
	return task, err
}

// What an agent says to the answer to its question stands under that question, whichever way the answer took and however fast
// the agent is, and not in the conversation. What the person only types in the conversation goes on there (docs/adr/0065).
func TestAnAnswerAtOnceStandsUnderItsQuestion(t *testing.T) {
	h := newTalkers(t)
	git := boardtest.New(t, "gitea")
	git.Clock = time.Now
	in := filepath.Join(h.repos, "a")
	h.git(in, "init", "-q")
	h.git(in, "remote", "add", "origin", git.Repo()+".git")
	h.connects(git)
	h.gives()
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "backend-developer")
	h.person.Scribe = board.NewScribe(h.rt.StateDir(), someLog(t), h.rt.Holding)
	h.person.rt.KeepLog(h.person.Scribe.Log())
	mux := http.NewServeMux()
	mux.Handle("/", h.page())
	mux.HandleFunc("/api/v1/kanban/move", h.person.kanbanMove)

	says := ""
	h.person.Deliverer = &quickAgent{Deliverer: h.person.Deliverer, answers: func(m a2a.Message) {
		if m.ContextID != "ann" || m.Talk == "" {
			return
		}
		_, info := h.rt.Get("ann")
		by := runtime.Caller{ID: info.AgentID, Name: "ann"}
		h.rt.HeardPerson(by)
		h.rt.AnswersTo(by, m.Talk, "")
		h.tells("ann", "finished", says)
	}}
	for n, way := range []struct {
		name, path string
		body       func(question string, number int) map[string]any
		code       int
		talks      bool
	}{
		{"under the question", "/api/v1/inbox/%s/answer", func(string, int) map[string]any { return map[string]any{"text": board.Works} }, 201, false},
		{"on the ticket", "/api/v1/kanban/move", func(_ string, number int) map[string]any {
			return map[string]any{"repo": git.Repo() + ".git", "number": number, "to": ledger.Proven}
		}, 200, false},
		{"to the question in the chat", "/api/v1/chats/ann/messages", func(question string, _ int) map[string]any {
			return map[string]any{"body": board.Works, "answers": []string{question}}
		}, 201, false},
		{"typed in the chat", "/api/v1/chats/ann/messages", func(string, int) map[string]any { return map[string]any{"body": "It works."} }, 201, true},
	} {
		number := n + 1
		git.Add(boardtest.Issue{Title: fmt.Sprint("Piece ", number), Text: "Proven when: it is there", Labels: []string{"status/completed", "points/3"}})
		if err := h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: number}); err != nil {
			t.Fatal(err)
		}
		if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
			t.Fatal(err)
		}
		if _, err := h.person.Scribe.AsksForProof(t.Context(), git.Repo(), number, ledger.By{Agent: "ann"}, ledger.By{Person: true}, ledger.By{Agent: "bob"}, "whether the red is that of your shop", strings.TrimSpace); err != nil {
			t.Fatal(err)
		}
		q, _ := h.rt.AsksPerson("ann", foryou.Item{Text: fmt.Sprintf("Ticket %d, Piece %d: does it work?", number, number), Choices: []string{board.Works, board.WorksNot}, Ticket: number, Repo: git.Repo(), Proof: true})
		says = fmt.Sprintf("Piece %d is finished.", number)
		path := way.path
		if strings.Contains(path, "%s") {
			path = fmt.Sprintf(path, q.ID)
		}
		goesOn := git.HoldLists(t)
		rec := h.ask(mux.ServeHTTP, http.MethodPost, path, way.body(q.ID, number))
		goesOn()
		if rec.Code != way.code {
			t.Fatalf("%s: %d %s", way.name, rec.Code, rec.Body)
		}
		is, _ := h.rt.ForYou().One(q.ID)
		under := slices.ContainsFunc(is.Thread, func(l foryou.Line) bool { return l.From == "ann" && l.Text == says })
		if all, _ := h.inTheTalk("ann"); is.Open() || is.Owes || under == way.talks || slices.Contains(all, says) != way.talks {
			t.Errorf("%s: under the question: %v; in the conversation: %q; the question: %+v", way.name, under, all, is)
		}
	}
}
