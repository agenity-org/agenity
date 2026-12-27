package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The accounts of Claude, and the window in which a person signs in to one. What signs in is
// Claude Code itself, see claude_accounts.go in the runtime. No request here carries a code, a
// key or a sign-in: what a person types goes to the terminal of that program.
//
//	GET    /api/v1/claude-accounts            what is known about each
//	PATCH  /api/v1/claude-accounts/{id}       {"name": ...}
//	DELETE /api/v1/claude-accounts/{id}       signs it out and removes it
//	POST   /api/v1/claude-logins              opens the window: {"account": ...}, or a new one
//	GET    /api/v1/claude-logins/{id}         whether it is over, and whether it worked
//	WS     /api/v1/claude-logins/{id}/attach  its terminal, as that of an agent
//	DELETE /api/v1/claude-logins/{id}         ends it

func (s *Server) claudeAccounts(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/v1/claude-accounts"), "/")
	var err error
	switch {
	case id == "" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, map[string]any{"accounts": s.rt.ClaudeAccounts()})
		return
	case id != "" && r.Method == http.MethodPatch:
		var body struct{ Name string }
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		err = s.rt.NameClaudeAccount(id, body.Name)
	case id != "" && r.Method == http.MethodDelete:
		err = s.rt.RemoveClaudeAccount(id)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		refuseAccount(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (s *Server) claudeLogins(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/v1/claude-logins"), "/")
	id, sub, _ := strings.Cut(path, "/")
	if id == "" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct{ Account string }
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		l, err := s.rt.StartClaudeLogin(body.Account)
		if err != nil {
			refuseAccount(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": l.Session.ID, "account": l.Account})
		return
	}
	l := s.rt.ClaudeLogin(id)
	if l == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This window has ended. Start again."})
		return
	}
	switch {
	case sub == "attach" && r.Method == http.MethodGet:
		s.handleAttach(w, r, l.Session)
	case sub == "" && r.Method == http.MethodGet:
		over, signedIn := l.Over()
		writeJSON(w, http.StatusOK, map[string]any{"id": id, "account": l.Account, "over": over, "signed_in": signedIn})
	case sub == "" && r.Method == http.MethodDelete:
		l.End()
		writeJSON(w, http.StatusOK, map[string]any{"id": id})
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func refuseAccount(w http.ResponseWriter, err error) {
	code := http.StatusBadRequest
	switch {
	case errors.Is(err, runtime.ErrNoSuchAccount):
		code = http.StatusNotFound
	case errors.Is(err, runtime.ErrAccountInUse):
		code = http.StatusConflict
	}
	writeJSON(w, code, map[string]any{"error": plain(err)})
}
