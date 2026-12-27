package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/agenity-org/agenity/internal/board"
)

// boardSays answers with the sentence of a refusal. It is never a 401: at that the page
// asks a person to sign in to Agenity again.
func boardSays(w http.ResponseWriter, err error) {
	refusal := board.Refusal{Status: http.StatusBadGateway, Words: "This did not work. Try again in a few minutes."}
	errors.As(err, &refusal)
	writeJSON(w, refusal.Status, map[string]any{"error": refusal.Words})
}

// kanbanIssues answers GET /api/v1/kanban?repo=<address>&state=open with the issues of a
// repository on GitHub, GitLab or Gitea, in one form for all: {server, issues, more}.
// more says that there are others than these, which are the newest.
func (s *Server) kanbanIssues(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	address := r.URL.Query().Get("repo")
	if address == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "repo required"})
		return
	}
	b, err := board.Open(s.rt.StateDir(), address)
	if err != nil {
		boardSays(w, err)
		return
	}
	issues, more, err := b.List(r.Context(), r.URL.Query().Get("state"))
	if err != nil {
		boardSays(w, err)
		return
	}
	for i := range issues {
		issues[i].Text = "" // the cards do not show it, and it can be long
	}
	if issues == nil {
		issues = []board.Issue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"server": b.Server, "issues": issues, "more": more})
}

// kanbanMove puts an issue into another column.
// POST /api/v1/kanban/move  body: {repo, issue_number, status_label}
func (s *Server) kanbanMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Repo        string `json:"repo"`
		IssueNumber int    `json:"issue_number"`
		StatusLabel string `json:"status_label"` // "" = backlog (no status label)
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	b, err := board.Open(s.rt.StateDir(), req.Repo)
	if err == nil {
		err = b.Move(r.Context(), req.IssueNumber, req.StatusLabel)
	}
	if err != nil {
		boardSays(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
