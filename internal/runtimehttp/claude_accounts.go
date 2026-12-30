package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/agenity-org/agenity/internal/people"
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
//	POST   /api/v1/claude-logins                   opens the window: {"account": ...}, or a new one of a {"kind": ...}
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
	changes := id != "" && sub == "" && (r.Method == http.MethodPatch || r.Method == http.MethodDelete)
	switch {
	case id == "" && r.Method == http.MethodGet:
		all, byItself := s.rt.Subscriptions()
		owners := map[string]string{} // the names of the others
		for _, one := range all {
			if name := s.notMe(r.Context(), s.ownerOf(people.Subscription, one.ID)); name != "" {
				owners[one.ID] = name
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"accounts": all, "hand_over": byItself, "owners": owners})
		return
	case changes && !s.mayChange(r.Context(), id):
		notTheirs(w)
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
		if err = s.rt.RemoveClaudeAccount(id); err == nil && s.People != nil {
			s.People.Disown(people.Subscription, id)
		}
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

// mayChange says whether who asks may do something with a subscription: it is theirs, or this is their Agenity. The agents
// work on all of them, whoever connected them.
func (s *Server) mayChange(ctx context.Context, id string) bool {
	return s.People == nil || askedBy(ctx).first || s.mine(ctx, people.Subscription, id)
}

func notTheirs(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]any{"error": "Somebody else has connected this one. They can change it, or the person whose Agenity this is."})
}

// owns notes that who asks has connected a subscription.
func (s *Server) owns(ctx context.Context, id string) error {
	if s.People == nil {
		return nil
	}
	return s.People.Own(people.Subscription, id, s.me(ctx))
}

func (s *Server) claudeLogins(w http.ResponseWriter, r *http.Request) {
	path := strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/api/v1/claude-logins"), "/")
	id, sub, _ := strings.Cut(path, "/")
	if id == "" {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var body struct{ Account, Kind string }
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		if body.Account != "" && !s.mayChange(r.Context(), body.Account) {
			notTheirs(w)
			return
		}
		l, err := s.rt.StartLogin(body.Kind, body.Account)
		if err == nil && body.Account == "" {
			if err = s.owns(r.Context(), l.Account); err != nil {
				l.End()
			}
		}
		if err != nil {
			refuseAccount(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": l.Session.ID, "account": l.Account})
		return
	}
	l := s.rt.ClaudeLogin(id)
	if l == nil || !s.mayChange(r.Context(), l.Account) { // in the window stands a sign-in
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
