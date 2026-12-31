package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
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
//	PUT    /api/v1/claude-accounts/{id}/lent/{project}  the work of this project may run on it, whoever ordered it
//	DELETE /api/v1/claude-accounts/{id}/lent/{project}  and no more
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
	project, lends := strings.CutPrefix(sub, "lent/")
	switch {
	case id == "" && r.Method == http.MethodGet:
		all, byItself := s.rt.Subscriptions()
		owners, yours, left := map[string]string{}, []string{}, []string{} // the names of the others, what is who asks', and what they may take away
		for _, one := range all {
			if name := s.notMe(r.Context(), s.ownerOf(people.Subscription, one.ID)); name != "" {
				owners[one.ID] = name
				if s.mayRemove(r.Context(), one.ID) {
					left = append(left, one.ID)
				}
			} else {
				yours = append(yours, one.ID)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"accounts": all, "hand_over": byItself, "owners": owners, "yours": yours, "left": left, "lent": s.rt.LentTo(), "rules": s.People == nil || askedBy(r.Context()).first})
		return
	case id == "" && s.People != nil && !askedBy(r.Context()).first:
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "This holds for the agents of everybody here. Only the person whose Agenity this is can change it."})
		return
	case id != "" && r.Method == http.MethodDelete && !lends && !s.mayRemove(r.Context(), id), id != "" && (r.Method != http.MethodDelete || lends) && !s.mayChange(r.Context(), id):
		notTheirs(w)
		return
	case lends && (r.Method == http.MethodPut || r.Method == http.MethodDelete):
		if err = s.rt.Lend(id, project, r.Method == http.MethodPut); err == nil {
			says := fmt.Sprintf("lends a subscription to the project %q", project)
			if r.Method == http.MethodDelete {
				says = fmt.Sprintf("has taken a subscription back from the project %q", project)
			}
			s.record(r.Context(), runtime.Event{Kind: "subscription_lent", Body: says, Meta: map[string]any{"team": project}})
		}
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
		if err = s.rt.RemoveClaudeAccount(id); err == nil {
			s.isGone(id)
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

// mayChange says whether who asks may do something with a subscription or a stored key: only whoever connected it. That
// holds for the person whose Agenity this is too (docs/adr/0029, 6).
func (s *Server) mayChange(ctx context.Context, id string) bool {
	return s.People == nil || s.mine(ctx, people.Subscription, id)
}

// maySignIn is the same for the window of a sign-in. there: it is one in the cluster, where somebody can have an account
// that this installation does not have.
func (s *Server) maySignIn(ctx context.Context, id string, there bool) bool {
	if !there || s.People == nil {
		return s.mayChange(ctx, id)
	}
	whose, _ := s.rt.WhoseThere(id)
	return whose == s.who(ctx)
}

// mayRemove is the same for taking it away. What somebody has left who was taken out, the first person takes away: nobody
// else could.
func (s *Server) mayRemove(ctx context.Context, id string) bool {
	if s.mayChange(ctx, id) {
		return true
	}
	one, known := s.People.Get(s.ownerOf(people.Subscription, id))
	return askedBy(ctx).first && known && !one.Out.IsZero()
}

func notTheirs(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]any{"error": "Somebody else has connected this one, and only they can change it."})
}

// notForYou is for work that somebody wants to have on what is somebody else's.
func notForYou(w http.ResponseWriter) {
	writeJSON(w, http.StatusForbidden, map[string]any{"error": "This subscription belongs to somebody else. Your work runs on your own, which you connect under More, Accounts, or on one that somebody has lent to the project."})
}

// orderOf is for whom a page asks what there is: for the work of who asks, and with ?team= in that project.
func (s *Server) orderOf(r *http.Request) runtime.Order {
	return runtime.Order{Person: s.who(r.Context()), Team: r.URL.Query().Get("team")}
}

// namesAnothers is whose subscription somebody wants an agent on that is neither theirs nor lent to its project, "" when it is
// not so. The one that the agent is on already it keeps.
func (s *Server) namesAnothers(r *http.Request, agent, on, account string) string {
	if account == "" || account == on || s.mayChange(r.Context(), account) {
		return ""
	}
	if by, known := s.rt.OrderIn(agent); known && slices.Contains(s.rt.LentTo()[account], by.Team) {
		return ""
	}
	return s.nameOf(s.ownerOf(people.Subscription, account))
}

// isGone forgets whose a subscription or a key was, and to whom it was lent.
func (s *Server) isGone(id string) {
	if s.People != nil {
		s.People.Disown(people.Subscription, id)
	}
	s.rt.NotLent(id)
}

// owns notes that who asks has connected a subscription.
func (s *Server) owns(ctx context.Context, id string) error {
	if s.People == nil {
		return nil
	}
	return s.People.Own(people.Subscription, id, s.me(ctx))
}

// stores keeps a key of who asks, in the place of the one with this ID or as a new one. Whose a new one is, is written down
// before it is there: one of which nobody has said it is the first person's, also after a stop between the two.
func (s *Server) stores(ctx context.Context, id, provider, label, envVar, value string) (string, error) {
	noted := ""
	is, err := s.Vault.SetFor(id, provider, label, envVar, value, func(id string) error {
		noted = id
		return s.owns(ctx, id)
	})
	if err != nil && noted != "" && s.People != nil {
		s.People.Disown(people.Subscription, noted)
	}
	return is, err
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
		if body.Account != "" && !s.maySignIn(r.Context(), body.Account, body.There) {
			notTheirs(w)
			return
		}
		start := s.rt.StartLogin
		if body.There {
			start = func(_, account string) (*runtime.ClaudeLogin, error) {
				return s.rt.StartLoginThere(s.who(r.Context()), account)
			}
		}
		l, err := start(body.Kind, body.Account)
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
	if l == nil || !s.maySignIn(r.Context(), l.Account, l.There) { // in the window stands a sign-in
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
