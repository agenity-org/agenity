package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// The person makes an epic, puts a ticket into it, makes one in it, and the Board has all of it at once.
func TestThePersonHasEpics(t *testing.T) {
	for kind := range allServers {
		t.Run(kind, func(t *testing.T) {
			s, h := aBoard(t, kind)
			if rec := saveAccount(t, s, kind, h.URL, leak); rec.Code >= 300 {
				t.Fatalf("the account: %d %s", rec.Code, rec.Body)
			}
			h.Add(boardtest.Issue{Title: "Colours", Labels: []string{"points/3"}})
			asks := func(path string, body map[string]any, code int, into any) string {
				t.Helper()
				body["repo"] = h.Repo()
				said, _ := json.Marshal(body)
				rec := call(t, s, http.MethodPost, "/api/v1/kanban/"+path, string(said))
				if rec.Code != code {
					t.Errorf("%s %s: %d %s, want %d", path, said, rec.Code, rec.Body, code)
				}
				if into != nil {
					if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
						t.Fatal(err)
					}
				}
				return rec.Body.String()
			}
			var made struct {
				Epic struct {
					Number int
					Name   string
				}
			}
			asks("epics", map[string]any{"name": "Settings", "text": "What a person chooses"}, http.StatusOK, &made)
			if made.Epic.Number == 0 || made.Epic.Name != "Settings" {
				t.Fatalf("made: %+v", made)
			}
			epic := made.Epic.Number
			asks("epic", map[string]any{"number": 1, "epic": epic}, http.StatusOK, nil)
			var ticket struct{ Number int }
			if asks("tickets", map[string]any{"title": "It flickers", "kind": "bug", "epic": epic}, http.StatusOK, &ticket); ticket.Number != 2 {
				t.Errorf("made %+v", ticket)
			}
			table, _ := tableOf(t, s, h)
			if len(table.Epics) != 1 || table.Epics[0].Tickets != 2 || table.Epics[0].Kinds["bug"].Open != 1 || table.Epics[0].Points < 3 || table.Backlog.Tickets != 2 || len(table.Cards) != 2 || table.Cards[0].Kind != "bug" || table.Cards[1].Epic != epic || table.Cards[1].Rank != 1 {
				t.Errorf("the board has %+v, %+v and %+v", table.Epics, table.Backlog, table.Cards)
			}
			asks("epics", map[string]any{"number": epic, "closed": true}, http.StatusOK, nil)
			if m := h.Milestones()[0]; !m.Closed || m.Title != "Settings" || m.Text != "What a person chooses" {
				t.Errorf("closed: %+v", m)
			}
			for _, no := range []struct {
				path, words string
				body        map[string]any
				code        int
			}{
				{"epics", "There is an epic “Settings” already.", map[string]any{"name": "settings"}, http.StatusConflict},
				{"epics", "needs a name", map[string]any{}, http.StatusUnprocessableEntity},
				{"epic", "not there any more", map[string]any{"number": 1, "epic": epic + 70}, http.StatusNotFound},
				{"tickets", "needs a title", map[string]any{"title": ""}, http.StatusUnprocessableEntity},
			} {
				if said := asks(no.path, no.body, no.code, nil); !strings.Contains(said, no.words) {
					t.Errorf("%s %v: %s, want %q", no.path, no.body, said, no.words)
				}
			}
			h.Silent = true // the account may make issues, and no more
			var half struct {
				Number int
				Error  string
			}
			if asks("tickets", map[string]any{"title": "Third", "epic": epic}, http.StatusOK, &half); half.Number != 3 || !strings.Contains(half.Error, "Ticket #3 is there, but not all of it") {
				t.Errorf("only half of it: %+v", half)
			}
		})
	}
	for _, path := range []string{"epic", "epics", "tickets"} {
		if code := call(t, &Server{}, http.MethodGet, "/api/v1/kanban/"+path, "").Code; code == http.StatusOK {
			t.Error("to read is to change it: " + path)
		}
		if rec := call(t, &Server{}, http.MethodPost, "/api/v1/kanban/"+path, "{"); rec.Code != http.StatusBadRequest {
			t.Error(fmt.Sprint(path, " takes half a body: ", rec.Code))
		}
	}
}
