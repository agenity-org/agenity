package runtimehttp

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// One that was moved to another team in the dashboard gets nothing of what a person writes
// to its old team and to nobody by name, also when no other one runs there.
func TestAMovedAgentLeavesTheMessagesOfItsOldTeam(t *testing.T) {
	for _, first := range []string{"backend-developer", "tech-lead"} {
		t.Run(first, func(t *testing.T) {
			h := newHousehold(t)
			h.asked("first", "crew", first)
			h.asked("second", "crew", "code-reviewer")
			h.leads("crew", "first", "at first")
			h.rt.LeaveTeam("first", "crew")
			if _, err := h.rt.JoinTeam("first", "product", "worker", ""); err != nil {
				t.Fatal(err)
			}
			h.leads("crew", "second", "after the move")
			h.leads("product", "first", "after the move")
			if answer, no := h.call("second", "spawn", map[string]any{"name": "a-helper", "agent": "sovereign-shell"}); no {
				t.Fatal(answer)
			}
			h.container()
			h.leads("crew", "second", "with a helper")
			for _, stop := range []struct{ name, next string }{{"second", "a-helper"}, {"a-helper", "operator"}} {
				if err := h.rt.Stop(stop.name); err != nil {
					t.Fatal(err)
				}
				h.leads("crew", stop.next, "without "+stop.name)
			}
		})
	}
}

// One that ended with an error stays in the list, so that the person sees why. What the
// person writes to the team goes to one that runs, and when none does, the answer says so.
func TestAFailedAgentGetsNoMessageToItsTeam(t *testing.T) {
	for _, first := range []string{"backend-developer", "tech-lead"} {
		t.Run(first, func(t *testing.T) {
			h := newHousehold(t)
			store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = store.Close() })
			deliverer := runtime.NewA2ADeliverer(h.rt)
			deliverer.SetTaskStore(store.Tasks(), "daemon")
			h.person.ChannelStore, h.person.TaskStore, h.person.Deliverer = store.Channels(), store.Tasks(), deliverer
			h.asked("first", "crew", first)
			h.asked("second", "crew", "code-reviewer")
			for _, now := range []struct {
				failed                 string
				delivered, undelivered []string
			}{
				{"", []string{"first"}, nil},
				{"first", []string{"second"}, nil},
				{"second", nil, []string{"first"}},
			} {
				if now.failed != "" {
					h.fails(now.failed)
				}
				rec := h.ask(h.person.teamMessagesHandler, http.MethodPost, "/api/v1/teams/crew/messages", map[string]any{"body": "who is there?"})
				var got struct{ Delivered, Undelivered []string }
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated {
					t.Fatalf("%d %s", rec.Code, rec.Body)
				}
				if !slices.Equal(got.Delivered, now.delivered) || !slices.Equal(got.Undelivered, now.undelivered) {
					t.Errorf("after the end of %q the message reaches %q and not %q; want %q and %q", now.failed, got.Delivered, got.Undelivered, now.delivered, now.undelivered)
				}
			}
		})
	}
}

// fails ends an agent with an error.
func (h *household) fails(name string) {
	h.t.Helper()
	sess, _ := h.rt.Get(name)
	if sess == nil {
		h.t.Fatalf("%s does not run", name)
	}
	if err := sess.Signal(syscall.SIGKILL); err != nil {
		h.t.Fatal(err)
	}
	for limit := time.Now().Add(10 * time.Second); time.Now().Before(limit); time.Sleep(5 * time.Millisecond) {
		if _, info := h.rt.Get(name); info != nil && info.Exited {
			if why, _ := h.rt.Ended(name); why != "" { // is noted a moment after the end
				return
			}
		}
	}
	h.t.Fatalf("%s is not in the list as one that ended", name)
}
