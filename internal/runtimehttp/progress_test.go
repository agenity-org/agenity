package runtimehttp

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Without a repository there are no tickets, and the page still gets its answer.
func TestTheProgressOfAProjectWithoutTickets(t *testing.T) {
	s, _, _ := bareServer(t)
	rec := call(t, s, http.MethodGet, "/api/v1/teams/nobody/progress", "")
	var got struct {
		Tickets, Agents []any
		Repo, Error     string
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.Tickets == nil || got.Agents == nil || got.Repo != "" || got.Error != "" {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	if rec = call(t, s, http.MethodGet, "/api/v1/teams/nobody/raci", ""); rec.Code != http.StatusOK {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
}
