package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// What Ada answers alone, and what the agent says to that, nobody else reads in its steps: not when a colleague writes before the
// answer, and not when the record is read long after the message.
func TestTheStepsKeepWhatOnePersonSaid(t *testing.T) {
	for name, later := range map[string]int{"a colleague comes between": 0, "read after 501 other messages": 501} {
		t.Run(name, func(t *testing.T) {
			h := theTwo(t, "link")
			h.rt.TalkOverACP(runtime.Spoken{Log: h.store.Conversations()})
			h.keepsHistory()
			h.gives()
			h.asked("ann", "shop", "tech-lead")
			h.asked("bob", "shop", "backend-developer")
			h.rt.KeepWork(runtime.WorkHooks{Talked: h.deliverer.Talked, Message: h.deliverer.Message})
			_, info := h.rt.Get("ann")
			h.talkers.tells("ann", "question", "Who leaves the team?", "why=Only they can say it")
			_, list := h.lies("")
			answer(t, h.person, h.ada(), "POST", "/api/v1/inbox/"+list.Items[0].ID+"/answer", `{"text":"Bruno leaves"}`, 201, nil)
			theirs := ""
			for _, m := range h.deliverer.Talked() {
				if strings.Contains(m.Text, "Bruno leaves") {
					theirs = m.ID
				}
			}
			saves := func(id, text string) {
				blob, _ := json.Marshal(a2a.SavedMessage{Message: a2a.Message{Role: "user", Kind: "message", ContextID: "ann", From: "bob", Parts: []a2a.Part{{Kind: "text", Text: text}}}})
				if err := h.store.Tasks().Save(t.Context(), &persistence.Task{ID: id, RunnerSID: "daemon", State: "completed", Method: "message/send", InputBlob: blob, OutputBlob: []byte("{}"), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}); err != nil {
					t.Fatal(err)
				}
			}
			for i := range later {
				saves(fmt.Sprint("later-", i), "a step is done")
			}
			saves("bobs", "The tests are green")
			told := func(id, from, text string) persistence.ConversationEvent {
				return persistence.ConversationEvent{Kind: drive.Told, Turn: "t1", About: id, Text: text, Data: []byte(`{"from":"` + from + `"}`)}
			}
			h.talks(info.AgentID, "c1", told(theirs, "operator", "Bruno leaves"), told("bobs", "bob", "The tests are green"),
				persistence.ConversationEvent{Kind: drive.SaidAll, Turn: "t1", About: "m3", Text: "I prepare that Bruno leaves"})
			h.rt.StepsUntilNow(t.Context())
			got := answer(t, h.person, h.grace(), "GET", "/api/v1/history/"+info.AgentID, "", 200, nil).Body.String()
			if strings.Contains(got, "Bruno") || !strings.Contains(got, "The tests are green") {
				t.Errorf("Grace reads %.900s", got)
			}
		})
	}
}

// The Board and Home say the same number of tickets, also when Agenity itself has put one there.
func TestTheBoardAndHomeCountTheSame(t *testing.T) {
	h, git, log := aShop(t)
	h.home(h.firstPage(), "")
	if err := log.Append(t.Context(), ledger.Event{ID: "own", Project: runtime.RepoAddress(git.Repo()), Ticket: 1, Kind: ledger.TicketOwn, At: time.Now(), Learned: time.Now(), From: ledger.Own}); err != nil {
		t.Fatal(err)
	}
	board, _ := tableOf(t, h.person, git)
	home, kinds := h.numbers("?project=shop&zone=UTC").Projects[0], 0
	for _, k := range board.Backlog.Kinds {
		kinds += k.All
	}
	if is := board.Backlog.Tickets; is == 0 || is != home.Tickets[1] || is != kinds {
		t.Errorf("the Board has %d tickets, by kind %d, and Home %d", is, kinds, home.Tickets[1])
	}
}

// The answer arrives and its reply is lost on the way, so the page sends the same once more: the agent hears it once.
func TestAnAnswerThatIsSentTwice(t *testing.T) {
	h := aTeam(t)
	h.tells("ann", "question", "Which name does the shop get?", "why=Their taste")
	h.tells("ann", "approval", "May the page go online?", "facts=It reaches: everybody", "choices=Yes, publish it|No")
	_, list := h.lies("")
	for _, i := range list.Items {
		is, _ := h.rt.ForYou().One(i.ID)
		body := map[string]any{"text": "Sugar and salt", "id": "6f1c2a34-5b6c-4d7e-8f90-a1b2c3d4e5f6", "shown": is.Sign()}
		if is.Kind == foryou.Approval {
			body = map[string]any{"choices": []string{"Yes, publish it"}, "id": "7f1c2a34-5b6c-4d7e-8f90-a1b2c3d4e5f6", "shown": is.Sign()}
		}
		for _, want := range []int{http.StatusCreated, http.StatusConflict} {
			if rec := h.ask(h.page().ServeHTTP, http.MethodPost, "/api/v1/inbox/"+i.ID+"/answer", body); rec.Code != want {
				t.Errorf("%s: %d %s", is.Kind, rec.Code, rec.Body)
			}
		}
	}
	got := func() string { return strings.Join(h.got("ann"), "\n") }
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end) && (!strings.Contains(got(), "Sugar") || !strings.Contains(got(), "publish")); {
		time.Sleep(20 * time.Millisecond)
	}
	for _, words := range []string{"Sugar and salt", "Yes, publish it"} {
		if n := strings.Count(got(), words); n != 1 {
			t.Errorf("the agent has heard %q %d times: %q", words, n, got())
		}
	}
}
