package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Each agent says what it is for, and the ticket that Home names for it.
func TestTheCrewSaysWhoIsForWhat(t *testing.T) {
	h, git, _ := aShop(t)
	h.adds("cem", "blog") // of another project, without a role
	git.Add(boardtest.Issue{Title: "The till", Labels: []string{"status/in-progress"}})
	crew := func() (all []string) {
		t.Helper()
		for _, way := range []http.Handler{h.firstPage(), h.person.whatAPhoneAsks()} {
			var got struct{ Agents []crewMember }
			rec := h.ask(way.ServeHTTP, http.MethodGet, "/api/v1/crew", nil)
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			all = nil
			for _, a := range got.Agents {
				on := ""
				if a.Ticket != nil {
					on = fmt.Sprintf(" #%d %s", a.Ticket.Number, a.Ticket.Title)
				}
				all = append(all, fmt.Sprintf("%s %s %q%s", a.Team, a.Name, a.Roles, on))
			}
		}
		return all
	}
	is := func(when string, want ...string) {
		t.Helper()
		if got := crew(); !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", when, got, want)
		}
	}
	gives := func(n int) {
		t.Helper()
		if err := h.rt.GiveTicket("bob", runtime.Ticket{Repo: git.Repo(), Number: n}); err != nil {
			t.Fatal(err)
		}
	}
	is("nobody has a ticket", `blog cem []`, `shop ann ["Tech Lead"]`, `shop bob ["Backend Developer"]`)
	gives(2)
	is("bob has one", `blog cem []`, `shop ann ["Tech Lead"]`, `shop bob ["Backend Developer"] #2 Order page`)
	h.person.steps = func() map[string]bool { return map[string]bool{"bob": true} }
	if work := h.home(h.firstPage(), "?project=shop").Work; len(work) != 1 || work[0].Ticket == nil || work[0].Ticket.Number != 2 {
		t.Errorf("Home names another one: %+v", work)
	}
	gives(4)
	is("of two the one in work", `blog cem []`, `shop ann ["Tech Lead"]`, `shop bob ["Backend Developer"] #4 The till`)
	for _, n := range []int{2, 4} {
		git.Edit(n, func(i *boardtest.Issue) { i.Closed = true })
	}
	if err := h.person.Scribe.Read(t.Context(), git.Repo()); err != nil {
		t.Fatal(err)
	}
	h.moves("cem", "blog", "shop", "reviewer")
	is("it is done, and another one looks at it", `shop ann ["Tech Lead"]`, `shop bob ["Backend Developer"]`, `shop cem ["Reviewer"]`)
}

// What waits to be read is told apart from what was read and needs no answer.
func TestWhatAnAgentHasNotReadYet(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "shop", "tech-lead")
	h.asked("bob", "shop", "backend-developer")
	var ids []string
	for _, text := range []string{"Please try the page.", "And the menu."} {
		task, err := h.deliverer.Deliver(t.Context(), a2a.Message{From: "ann", ContextID: "bob", Parts: []a2a.Part{{Kind: "text", Text: text}}})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, task.ID)
	}
	_, info := h.rt.Get("bob")
	h.rt.HasRead(runtime.Caller{ID: info.AgentID, Name: "bob"}, ids[0])
	h.person.TaskStore = h.store.Tasks()
	rec := httptest.NewRecorder()
	h.person.tasksList(rec, httptest.NewRequest(http.MethodGet, "/api/v1/tasks?to=bob", nil))
	var got struct {
		Tasks []struct {
			ID               string
			Unread, Answered bool
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got.Tasks) != 2 {
		t.Fatalf("%v: %s", err, rec.Body)
	}
	for _, one := range got.Tasks {
		if one.Answered || one.Unread != (one.ID == ids[1]) {
			t.Errorf("bob has read the first and not the second: %+v", got.Tasks)
		}
	}
}
