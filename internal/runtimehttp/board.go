package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/ledger"
)

// boardSays answers with the sentence of a refusal. It is never a 401: at that the page
// asks a person to sign in to Agenity again.
func boardSays(w http.ResponseWriter, err error) {
	refusal := board.Refusal{Status: http.StatusBadGateway, Words: "This did not work. Try again in a few minutes."}
	errors.As(err, &refusal)
	writeJSON(w, refusal.Status, map[string]any{"error": refusal.Words})
}

// kanbanIssues answers GET /api/v1/kanban?repo=<address>&state=all with the issues of a
// repository on GitHub, GitLab or Gitea, in one form for all: {server, issues, more}.
// more says that there are others than these, which are the newest. What was closed because
// nobody wants it any more is not on the Board.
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
	issues = slices.DeleteFunc(issues, func(i board.Issue) bool { return i.Dropped })
	for i := range issues {
		issues[i].Text = "" // the cards do not show it, and it can be long
		issues[i].Column = issues[i].Shown()
	}
	if issues == nil {
		issues = []board.Issue{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"server": b.Server, "issues": issues, "more": more})
}

// kanbanMove puts an issue into another column. The person has the last word: what they put under
// Done is closed, and what they take from there is open again.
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
		s.Scribe.Moves(req.Repo, req.IssueNumber, req.StatusLabel, ledger.By{Person: true})
		err = b.Move(r.Context(), req.IssueNumber, req.StatusLabel)
	}
	if err == nil {
		var is board.Issue
		done := strings.EqualFold(req.StatusLabel, board.Done.Label)
		if is, err = b.Read(r.Context(), req.IssueNumber); err == nil && is.Closed != done {
			s.Scribe.Closes(req.Repo, req.IssueNumber, done, ledger.By{Person: true})
			err = b.Change(r.Context(), req.IssueNumber, board.Change{Closed: &done})
		}
	}
	if err != nil {
		boardSays(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
