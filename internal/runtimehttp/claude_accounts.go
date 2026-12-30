package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The subscriptions, and the window in which a person signs in to one. What signs in is Claude
// Code itself, or Codex, see claude_accounts.go and signers.go in the runtime. No request here carries a code, a
// key or a sign-in: what a person types goes to the terminal of that program.
//
//	GET    /api/v1/claude-accounts                 what is known about each, and how full it is
//	PATCH  /api/v1/claude-accounts                 {"hand_over": bool}, whether agents do it by themselves
//	PATCH  /api/v1/claude-accounts/{id}            {"name": ...} or {"use": ...}
//	DELETE /api/v1/claude-accounts/{id}            signs it out and removes it
//	POST   /api/v1/claude-accounts/{id}/hand-over  its agents hand over now
//	POST   /api/v1/claude-logins                   opens the window: {"account": ...}, or a new one of a {"kind": ...};
//	                                               with "there" for the account in the cluster of this installation
//	GET    /api/v1/claude-logins/{id}              whether it is over, and whether it worked
//	WS     /api/v1/claude-logins/{id}/attach       its terminal, as that of an agent
//	DELETE /api/v1/claude-logins/{id}              ends it

func (s *Server) claudeAccounts(w http.ResponseWriter, r *http.Request) {
	id, sub, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/v1/claude-accounts"), "/"), "/")
	var body struct {
		Name, Use *string
		HandOver  *bool `json:"hand_over"`
	}
	if r.Method == http.MethodPatch && json.NewDecoder(r.Body).Decode(&body) != nil {
		http.Error(w, "bad json", http.StatusBadRequest)
		return
	}
	var err error
	switch {
	case id == "" && r.Method == http.MethodGet:
		all, byItself := s.rt.Subscriptions()
		writeJSON(w, http.StatusOK, map[string]any{"accounts": all, "hand_over": byItself})
		return
	case id == "" && body.HandOver != nil:
		err = s.rt.HandsOver(*body.HandOver)
	case sub == "hand-over" && r.Method == http.MethodPost:
		_, err = s.rt.HandOverNow(id)
	case id != "" && sub == "" && r.Method == http.MethodPatch && body.Use != nil:
		err = s.rt.UseFor(id, *body.Use)
	case id != "" && sub == "" && r.Method == http.MethodPatch:
		name := ""
		if body.Name != nil {
			name = *body.Name
		}
		err = s.rt.NameClaudeAccount(id, name)
	case id != "" && sub == "" && r.Method == http.MethodDelete:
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
		var body struct {
			Account, Kind string
			There         bool
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		start := s.rt.StartLogin
		if body.There {
			start = func(_, account string) (*runtime.ClaudeLogin, error) { return s.rt.StartLoginThere(account) }
		}
		l, err := start(body.Kind, body.Account)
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
		s.handleAttach(w, r, l.Session, false)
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
