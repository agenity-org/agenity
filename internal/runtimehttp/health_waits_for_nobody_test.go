package runtimehttp

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The cluster ends a daemon that does not answer its check. So the answer does not wait for
// whoever works with the agents at that moment.
func TestTheHealthCheckWaitsForNobody(t *testing.T) {
	s, _, _ := bareServer(t)
	s.rt.UpsertSessionInfoForTest(&runtime.SessionInfo{ID: "1", Name: "ann"})
	ask := func() (sessions int) {
		t.Helper()
		got := make(chan int, 1)
		go func() {
			var said struct {
				OK       bool `json:"ok"`
				Sessions int  `json:"sessions"`
			}
			rec := call(t, s, http.MethodGet, "/healthz", "")
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &said) != nil || !said.OK {
				t.Errorf("the health check: %d %s", rec.Code, rec.Body)
			}
			got <- said.Sessions
		}()
		select {
		case sessions = <-got:
		case <-time.After(5 * time.Second):
			t.Error("the health check waits")
		}
		return sessions
	}
	if n := ask(); n != 1 {
		t.Fatalf("%d agents, want 1", n)
	}
	release := s.rt.HoldForTest()
	defer release()
	if n := ask(); n != 1 {
		t.Errorf("%d agents while somebody works with them, want the last number, 1", n)
	}
}
