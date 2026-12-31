package runtimehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

// got are the messages that this agent was given, the oldest first.
func (h *talkers) got(name string) (all []string) {
	h.t.Helper()
	for _, m := range h.deliverer.Talked() {
		if m.To == name && !m.Failed {
			all = append(all, m.Text)
		}
	}
	return all
}

type saidOnce struct {
	ID       string
	Missed   bool
	Answered []string
	Error    string
	Other    bool
}

// A page that has heard no answer sends once more. The agent hears it once, also when both come at the same moment, when
// the daemon was started again in between, and in the room of the team.
func TestAMessageThatComesASecondTimeIsHeardOnce(t *testing.T) {
	h := lasting(t)
	h.adds("ann", "shop")
	id := uuid.NewString()
	bake := map[string]any{"id": id, "body": "Bake bread"}
	var first, again saidOnce
	h.says(http.MethodPost, "/ann/messages", bake, 201, &first)
	h.says(http.MethodPost, "/ann/messages", bake, 200, &again)
	if first.ID != id || again.ID != id || first.Missed || again.Missed {
		t.Errorf("the message %s is %+v, and then %+v", id, first, again)
	}
	h.chats(map[string][]string{"ann": {"I: Bake bread"}})

	// Two tabs of the same browser, both at once.
	both := uuid.NewString()
	var all sync.WaitGroup
	codes := make([]int, 12)
	for n := range codes {
		all.Go(func() {
			body, _ := json.Marshal(map[string]any{"id": both, "body": "And rolls"})
			rec := httptest.NewRecorder()
			h.page().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/chats/ann/messages", bytes.NewReader(body)))
			codes[n] = rec.Code
		})
	}
	all.Wait()
	for _, code := range codes {
		if code/100 != 2 {
			t.Errorf("one of twelve was not taken: %v", codes)
			break
		}
	}
	h.chats(map[string][]string{"ann": {"I: Bake bread", "I: And rolls"}})
	if got := h.got("ann"); len(got) != 2 {
		t.Errorf("ann was given %q", got)
	}

	// In the room of the team.
	room := map[string]any{"id": uuid.NewString(), "body": "@ann and cake"}
	for range 2 {
		if rec := h.ask(h.person.teamMessagesHandler, http.MethodPost, "/api/v1/teams/shop/messages", room); rec.Code != http.StatusCreated || !strings.Contains(rec.Body.String(), room["id"].(string)) {
			t.Errorf("the room: %d %s", rec.Code, rec.Body)
		}
	}
	want := []string{"I: Bake bread", "I: And rolls", "I: and cake"}
	h.chats(map[string][]string{"ann": want})

	// Its word was lost with the daemon, and the next one knows it too.
	h.comeBack()
	h.says(http.MethodPost, "/ann/messages", bake, 200, &again)
	if again.ID != id {
		t.Errorf("after a restart it is %+v", again)
	}
	h.chats(map[string][]string{"ann": want})
	if got := h.got("ann"); len(got) != 3 {
		t.Errorf("after a restart ann was given %q", got)
	}
	h.says(http.MethodPost, "/ann/messages", map[string]any{"id": "../7", "body": "x"}, 400, nil)
	// Words alone say nothing: whoever writes the same thing twice means it twice.
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "More"}, 201, nil)
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "More"}, 201, nil)
	if got := h.chat("ann"); len(got) != 5 {
		t.Errorf("without an ID: %q", got)
	}
}

// What came to nobody says so the second time too, and so does what answered a question.
func TestASecondTimeSaysWhatTheFirstOneSaid(t *testing.T) {
	h := aTeam(t)
	q := h.asksThem("ann", "Which bread?")
	said := map[string]any{"id": uuid.NewString(), "body": "Rye", "answers": []string{q.ID}}
	var got saidOnce
	h.says(http.MethodPost, "/ann/messages", said, 201, nil)
	if h.says(http.MethodPost, "/ann/messages", said, 200, &got); !slices.Equal(got.Answered, []string{q.ID}) {
		t.Errorf("the answer that came again: %+v", got)
	}
	h.fails("bob")
	lost := map[string]any{"id": uuid.NewString(), "body": "Are you there?"}
	h.says(http.MethodPost, "/bob/messages", lost, 201, nil)
	if h.says(http.MethodPost, "/bob/messages", lost, 200, &got); !got.Missed {
		t.Errorf("nobody got it, and the second time it is %+v", got)
	}
}

// The line was cut while the message was on its way in. It is kept and given to the agent, or it is neither.
func TestAPageThatGoesAwayInTheMiddleTakesNothingAlong(t *testing.T) {
	h := aTeam(t)
	q := h.asksThem("ann", "Which bread?")
	gone, away := context.WithCancel(t.Context())
	away()
	for path, body := range map[string]map[string]any{
		"/api/v1/chats/bob/messages":          {"id": uuid.NewString(), "body": "Bake bread"},
		"/api/v1/for-you/" + q.ID + "/answer": {"text": "Rye"},
	} {
		b, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		h.page().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, bytes.NewReader(b)).WithContext(gone))
		if rec.Code != http.StatusCreated {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	if got := h.got("bob"); len(got) != 1 || !strings.Contains(got[0], "Bake bread") {
		t.Errorf("bob was given %q", got)
	}
	if got := h.got("ann"); len(got) != 1 || !strings.Contains(got[0], "Rye") {
		t.Errorf("ann was given %q", got)
	}
	h.chats(map[string][]string{"bob": {"I: Bake bread"}})
}

// New work that is asked for twice begins once: one agent, that hears one goal.
func TestNewWorkBeginsOnce(t *testing.T) {
	h := lasting(t)
	h.gives()
	work := map[string]any{"name": "ada", "agent": "sovereign-shell", "team": "bakery", "cwd": filepath.Join(h.repos, "a"), "goal": "A page for my bakery", "said": uuid.NewString()}
	begins := func(work map[string]any, code int) (is struct{ Name, Error string }) {
		t.Helper()
		rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", work)
		if err := json.Unmarshal(rec.Body.Bytes(), &is); err != nil || rec.Code != code {
			t.Fatalf("%d %s, want %d", rec.Code, rec.Body, code)
		}
		return is
	}
	var all sync.WaitGroup
	for range 3 {
		all.Go(func() { h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", work) })
	}
	all.Wait()
	if is := begins(work, 201); is.Name != "ada" {
		t.Errorf("asked again it is %+v", is)
	}
	if n := len(h.rt.List()); n != 1 {
		t.Errorf("%d agents have begun", n)
	}
	if got := h.got("ada"); len(got) != 1 || !strings.Contains(got[0], "A page for my bakery") {
		t.Errorf("ada was given %q", got)
	}
	if err := h.rt.Stop("ada"); err != nil {
		t.Fatal(err)
	}
	if is := begins(work, 400); !strings.Contains(is.Error, "its agent is gone") {
		t.Errorf("its agent is gone, and it says %q", is.Error)
	}
	bad := maps.Clone(work)
	bad["said"] = "no ID"
	begins(bad, 400)
}

// What Ada wrote is never sent by Grace, who uses the same browser after her, and an ID tells nobody what another one wrote.
func TestNobodySendsWhatSomebodyElseWrote(t *testing.T) {
	for _, how := range []string{"link", "company"} {
		t.Run(how, func(t *testing.T) {
			h := theTwo(t, how)
			h.asked("ann", "shop", "tech-lead")
			var ada struct{ Me struct{ ID string } }
			answer(t, h.person, h.ada(), "GET", "/api/v1/people", "", 200, &ada)
			id := uuid.NewString()
			says := func(token, by, id string, code int) (is saidOnce) {
				t.Helper()
				b, _ := json.Marshal(map[string]string{"id": id, "by": by, "body": "Raise my pay"})
				answer(t, h.person, token, "POST", "/api/v1/chats/ann/messages", string(b), code, &is)
				return is
			}
			if is := says(h.grace(), ada.Me.ID, id, 409); !is.Other {
				t.Errorf("Grace sends what Ada wrote: %+v", is)
			}
			same(t, "nothing of it is there", h.sees(h.grace(), "ann"))
			says(h.ada(), ada.Me.ID, id, 201)
			says(h.ada(), ada.Me.ID, id, 200)
			if is := says(h.grace(), h.graceID, id, 409); is.Other || strings.Contains(is.Error, "Ada") || is.ID != "" {
				t.Errorf("Grace asks for the message of Ada: %+v", is)
			}
			says(h.grace(), h.graceID, uuid.NewString(), 201)

			b, _ := json.Marshal(map[string]string{"by": ada.Me.ID, "body": "@ann in the room", "id": uuid.NewString()})
			answer(t, h.person, h.grace(), "POST", "/api/v1/teams/shop/messages", string(b), 409, nil)
			b, _ = json.Marshal(map[string]string{"by": ada.Me.ID, "text": "Yes"})
			var is saidOnce
			if answer(t, h.person, h.grace(), "POST", "/api/v1/for-you/none/answer", string(b), 409, &is); !is.Other {
				t.Errorf("Grace answers with the words of Ada: %+v", is)
			}
		})
	}
}
