package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/agenity-org/agenity/internal/runtime"
)

// "Continue with ...": another model or another kind of agent for one agent, see
// internal/runtime/continue_with.go.
//
//	GET  /api/v1/sessions/{name}/continue  on what it runs, and what it can go on with here
//	POST /api/v1/sessions/{name}/continue  {"program","model","account"}, {"as_role":true} or {"place"}
//
// A POST that is refused with "anyway" can be sent again with that in it, see allows.
// The POST answers at once. Where it stands, the list of agents says ("continues").
// It reports whether the call was one of them.
func (s *Server) continueWith(w http.ResponseWriter, r *http.Request, name, sub string) bool {
	if s.rt == nil || sub != "continue" || r.Method != http.MethodGet && r.Method != http.MethodPost {
		return false
	}
	if r.Method == http.MethodGet {
		all, err := s.rt.ContinueOptions(name)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": plain(err)})
			return true
		}
		for i, o := range all.Options {
			if whose := s.namesAnothers(r, all.Now.Account, o.Account); whose != "" && o.Why == "" {
				all.Options[i].Why = whose + " has connected this subscription, and only they can choose it for an agent."
			}
		}
		writeJSON(w, http.StatusOK, all)
		return true
	}
	var to struct {
		runtime.Onto
		AsRole bool   `json:"as_role"`
		Place  string `json:"place"` // it goes on as it is, and somewhere else, see internal/runtime/moves.go
		Anyway allows `json:"anyway"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&to); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "The choice cannot be read."})
		return true
	}
	if all, err := s.rt.ContinueOptions(name); err == nil && !to.AsRole && to.Place == "" && s.namesAnothers(r, all.Now.Account, to.Account) != "" {
		notForYou(w)
		return true
	}
	var err error
	if to.Place != "" {
		err = s.rt.MoveTo(name, to.Place, to.Anyway.reads())
	} else {
		err = s.rt.ContinueWith(name, to.Onto, to.AsRole, to.Anyway.reads())
	}
	no := runtime.SetupRefusal("")
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name})
	case errors.As(err, new(*runtime.CouldRead)):
		refuse(w, err, to.Anyway)
	case errors.As(err, &no):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": no.Error()})
	case errors.Is(err, runtime.ErrNotSaved):
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "The choice could not be kept: " + plain(err)})
	default:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": plain(err)})
	}
	return true
}
