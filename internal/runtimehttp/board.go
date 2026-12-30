package runtimehttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// boardSays answers with the sentence of a refusal. It is never a 401: at that the page
// asks a person to sign in to Agenity again.
func boardSays(w http.ResponseWriter, err error) {
	refusal := board.Refusal{Status: http.StatusBadGateway, Words: "This did not work. Try again in a few minutes."}
	errors.As(err, &refusal)
	writeJSON(w, refusal.Status, map[string]any{"error": refusal.Words})
}

// kanbanTable answers GET /api/v1/kanban?repo=<address> with the board of a repository on GitHub,
// GitLab or Gitea, in one form for all, see board.Table. all=1 is with every proven card. What was
// closed because nobody wants it any more is not on the board.
func (s *Server) kanbanTable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	address := r.URL.Query().Get("repo")
	if address == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "repo required"})
		return
	}
	table, err := s.Scribe.Table(r.Context(), address, r.URL.Query().Get("all") != "")
	if err != nil {
		boardSays(w, err)
		return
	}
	writeJSON(w, http.StatusOK, table)
}

// kanbanMove puts a ticket into another column for the person, who has the last word: what they put
// under Proven is proven, and what they take from there is open again. With said they say what they
// saw. A page from before the update names a label instead of a column.
// POST /api/v1/kanban/move  body: {repo, number, to, said}
func (s *Server) kanbanMove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Repo, To, Said string
		Number         int
		IssueNumber    int    `json:"issue_number"`
		StatusLabel    string `json:"status_label"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	if req.To == "" {
		req.Number, req.To = req.IssueNumber, columnOfLabel(req.StatusLabel)
	}
	put, err := s.Scribe.Puts(r.Context(), req.Repo, req.Number, req.To, req.Said)
	if err != nil {
		boardSays(w, err)
		return
	}
	answer := map[string]any{"ok": true, "column": put.Column}
	if put.Failed {
		if name := s.rt.Repairs(put.Builders, put.Holder.Agent, ""); name != "" {
			s.rt.WorksAt(name, req.Number, true)
			_, info := s.rt.Get(name)
			if there, err := s.tell(r.Context(), info.Team, name, fmt.Sprintf("Ticket #%d “%s” does not work yet: %s", req.Number, put.Issue.Title, strings.TrimSpace(req.Said))); err == nil && there {
				answer["told"] = name
			}
		}
	}
	writeJSON(w, http.StatusOK, answer)
}

func columnOfLabel(label string) string {
	switch strings.ToLower(label) {
	case board.Columns[1].Label:
		return ledger.InWork
	case board.Columns[2].Label:
		return ledger.Unproven
	case board.Done.Label:
		return ledger.Proven
	case board.Columns[4].Label:
		return ledger.Parked
	}
	return ledger.Ready
}

// teamTicket answers GET /api/v1/teams/{name}/tickets/{number} with all that there is to say about
// one ticket, see board.Sheet. It goes by the name of a project that is here, and the address of its
// repository comes from the agents that work in it. Nobody can name another one: this is open to
// phones, and whoever finds one must not read all that the connected account can reach.
func (s *Server) teamTicket(w http.ResponseWriter, r *http.Request) {
	number, err := strconv.Atoi(r.PathValue("number"))
	if err != nil || number < 1 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "A ticket has a number."})
		return
	}
	repo, _ := s.repoOf(r.PathValue("name"))
	if repo == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no project with this name here, or it is at no Git server."})
		return
	}
	sheet, err := s.Scribe.Sheet(r.Context(), repo, number)
	if err != nil {
		boardSays(w, err)
		return
	}
	writeJSON(w, http.StatusOK, sheet)
}

// proofPicture answers GET /api/v1/kanban/picture?id=<proof> with the picture that somebody showed.
// An agent has made the file, so a browser is told that it is a picture and nothing else.
func (s *Server) proofPicture(w http.ResponseWriter, r *http.Request) {
	picture, err := s.Scribe.Picture(r.URL.Query().Get("id"))
	if r.Method != http.MethodGet || err != nil || !runtime.IsPicture(picture) {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	h.Set("Content-Type", http.DetectContentType(picture))
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	_, _ = w.Write(picture)
}
