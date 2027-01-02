package runtimehttp

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Automations over HTTP (docs/adr/0060). Each answer has all that a page shows after it, so a page needs one
// call for each thing that a person does.

// automation is one as a page sends it.
type automation struct {
	Team    string // the project: by its name, or by its repository
	Project string
	Name    string
	Does    string
	When    automations.When
	On      automations.On
	May     []automations.Kind
	Limits  automations.Limits
	Active  bool
	// AgentKey opens the agent of others on which it runs. It is taken, and shown to nobody: nil leaves it as it is, "" takes it away.
	AgentKey *string `json:"agent_key"`
}

type seenAutomation struct {
	automations.View
	OwnerName string    `json:"owner_name,omitempty"`
	AgentKey  bool      `json:"agent_key,omitempty"` // there is a key for its agent of others
	Call      *seenCall `json:"call,omitempty"`      // of one that is started from outside
}

type seenCall struct {
	Path   string `json:"path"`   // where a signed call goes to
	A2A    string `json:"a2a"`    // and an agent of others
	Secret bool   `json:"secret"` // there is one. Without it nobody comes in
}

func (s *Server) seenAutomation(v automations.View) seenAutomation {
	is := seenAutomation{View: v}
	if s.People != nil && v.Proposed == "" {
		is.OwnerName = s.People.NameOf(v.Owner)
	}
	is.AgentKey = v.On.Agent != nil && s.secretOf(AgentKey(v.ID)) != ""
	if v.When.Call {
		is.Call = &seenCall{Path: "/api/v1/automations/" + v.ID + "/call", A2A: "/a2a/automations/" + v.ID, Secret: s.secretOf(callSecret(v.ID)) != ""}
	}
	return is
}

func (s *Server) saysAutomation(w http.ResponseWriter, v automations.View, err error) {
	if err != nil {
		noAutomation(w, err)
		return
	}
	writeJSON(w, http.StatusOK, s.seenAutomation(v))
}

func noAutomation(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	switch {
	case errors.Is(err, automations.ErrNone):
		status = http.StatusNotFound
	case errors.Is(err, automations.ErrNotTheirs):
		status = http.StatusForbidden
	case errors.As(err, new(automations.ErrNo)):
		status = http.StatusBadRequest
	case errors.Is(err, errKeyStays):
		status = http.StatusServiceUnavailable
	case errors.As(err, new(keychain.NotKept)):
		status, err = http.StatusServiceUnavailable, errors.New("The secret was not kept. "+sentence(err))
	default: // of the disk or the database: the person cannot do anything with the words
		fmt.Fprintf(os.Stderr, "[automations] %v\n", err)
		err = errors.New("Agenity could not write or read it. Try again.")
	}
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

// automationsHere is the engine, or it has said that there is none.
func (s *Server) automationsHere(w http.ResponseWriter) *automations.Engine {
	if s.Automations == nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "There are no automations in this Agenity: what is stored of them cannot be read. Its log says why."})
	}
	return s.Automations
}

func (s *Server) whoAutomates(r *http.Request) automations.Who {
	return automations.Who{Person: s.who(r.Context())}
}

// automations answers GET /api/v1/automations: those of a project (?team= or ?repo=), or of all in which whoever asks reads
// along, and what there is to choose from for a new one.
func (s *Server) automations(w http.ResponseWriter, r *http.Request) {
	e := s.automationsHere(w)
	if e == nil {
		return
	}
	project, team := runtime.RepoAddress(r.URL.Query().Get("repo")), r.URL.Query().Get("team")
	if team != "" {
		repo, _, err := s.repoOf(team)
		if err != nil { // else it would say that there are none
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": plain(err)})
			return
		}
		if project = runtime.RepoAddress(repo); project == "" {
			project = "-" // it has none, so it has no automation
		}
	}
	who := s.whoAutomates(r)
	found, err := e.List(r.Context(), project, who)
	if err != nil {
		noAutomation(w, err)
		return
	}
	all, reads := []seenAutomation{}, map[string]bool{}
	for _, v := range found {
		may, asked := reads[v.Project]
		if !asked && project == "" {
			at, _ := s.rightAt(r.Context(), v.Project)
			may = at.Has(rights.ReadHistory)
			reads[v.Project] = may
		}
		if may || project != "" { // that one was asked before the route answered
			all = append(all, s.seenAutomation(v))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"automations": all, "choices": map[string]any{
		"models": s.rt.TaskModels(who.Person), "agents": connectors.Here.Agents(), "events": automations.Events, "may": automations.Ways, "limits": e.Usual()}})
}

// readAutomation is what a page has sent, false when it was answered already.
func (s *Server) readAutomation(w http.ResponseWriter, r *http.Request) (is automation, ok bool) {
	from := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	from.DisallowUnknownFields() // what nobody knows would be gone without a word
	if err := from.Decode(&is); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "This automation cannot be read: " + err.Error()})
		return is, false
	}
	if is.Team != "" {
		repo, _, err := s.repoOf(is.Team)
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": plain(err)})
			return is, false
		}
		is.Project = repo
	}
	is.Project = runtime.RepoAddress(is.Project)
	return is, true
}

func (is automation) wanted() automations.Automation {
	return automations.Automation{Project: is.Project, Name: is.Name, Does: is.Does, When: is.When, On: is.On, May: is.May, Limits: is.Limits, Active: is.Active}
}

func (s *Server) makeAutomation(w http.ResponseWriter, r *http.Request) {
	e := s.automationsHere(w)
	if e == nil {
		return
	}
	if is, ok := s.readAutomation(w, r); ok {
		v, err := e.Make(r.Context(), is.wanted(), s.whoAutomates(r))
		if err == nil {
			err = s.keepsAgentKey(v.ID, is.AgentKey)
		}
		s.saysAutomation(w, v, err)
	}
}

func (s *Server) oneAutomation(w http.ResponseWriter, r *http.Request) {
	if e := s.automationsHere(w); e != nil {
		v, err := e.One(r.Context(), r.PathValue("id"), s.whoAutomates(r))
		s.saysAutomation(w, v, err)
	}
}

func (s *Server) changeAutomation(w http.ResponseWriter, r *http.Request) {
	e := s.automationsHere(w)
	if e == nil {
		return
	}
	is, ok := s.readAutomation(w, r)
	if !ok {
		return
	}
	s.automationKeys.Lock()
	defer s.automationKeys.Unlock()
	id, who, v := r.PathValue("id"), s.whoAutomates(r), automations.View{}
	moves, err := e.Moves(id, is.wanted(), who)
	if err == nil && (moves || is.AgentKey != nil && *is.AgentKey == "") {
		err = s.forgets(AgentKey(id)) // first, so no run finds the key of the old agent at the address of the new one
	}
	if err == nil {
		v, err = e.Change(r.Context(), id, is.wanted(), who)
	}
	if err == nil {
		err = s.keepsAgentKey(id, is.AgentKey)
	}
	s.saysAutomation(w, v, err)
}

func (s *Server) removeAutomation(w http.ResponseWriter, r *http.Request) {
	e := s.automationsHere(w)
	if e == nil {
		return
	}
	who := s.whoAutomates(r)
	may, _ := s.rightAt(r.Context(), e.ProjectOf(r.PathValue("id")))
	who.Owns = may.Has(rights.ChangeProject)
	if err := e.Remove(r.Context(), r.PathValue("id"), who); err != nil {
		noAutomation(w, err)
		return
	}
	if s.AutomationSecrets != nil {
		for _, name := range []string{AgentKey(r.PathValue("id")), callSecret(r.PathValue("id"))} {
			_ = s.AutomationSecrets.Delete(name) // most have none
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// automationOff answers POST /api/v1/automations/{id}/off.
func (s *Server) automationOff(w http.ResponseWriter, r *http.Request) {
	if e := s.automationsHere(w); e != nil {
		v, err := e.Switch(r.Context(), r.PathValue("id"), false, s.whoAutomates(r))
		s.saysAutomation(w, v, err)
	}
}

// automationOn answers POST /api/v1/automations/{id}/on. For a proposed one the page sends as "seen" the version that the
// person has looked at. The secret for its calls that somebody has made until then opens nothing any more.
func (s *Server) automationOn(w http.ResponseWriter, r *http.Request) {
	e := s.automationsHere(w)
	if e == nil {
		return
	}
	var yes struct{ Seen string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&yes); err != nil && !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "This cannot be read: " + err.Error()})
		return
	}
	s.automationKeys.Lock()
	defer s.automationKeys.Unlock()
	id, who := r.PathValue("id"), s.whoAutomates(r)
	v, err := e.One(r.Context(), id, who)
	switch {
	case err != nil:
	case v.Proposed == "":
		v, err = e.Switch(r.Context(), id, true, who)
	default:
		if v.Version == yes.Seen {
			err = s.forgets(callSecret(id))
		}
		if err == nil {
			v, err = e.Accept(r.Context(), id, yes.Seen, who)
		}
	}
	s.saysAutomation(w, v, err)
}

func (s *Server) runAutomation(w http.ResponseWriter, r *http.Request) {
	e := s.automationsHere(w)
	if e == nil {
		return
	}
	if _, err := e.Now(r.Context(), r.PathValue("id"), s.whoAutomates(r)); err != nil {
		noAutomation(w, err)
		return
	}
	s.oneAutomation(w, r)
}

func (s *Server) stopAutomationRun(w http.ResponseWriter, r *http.Request) {
	e := s.automationsHere(w)
	if e == nil {
		return
	}
	if err := e.Stop(r.Context(), r.PathValue("id"), r.PathValue("run")); err != nil {
		noAutomation(w, err)
		return
	}
	s.oneAutomation(w, r)
}
