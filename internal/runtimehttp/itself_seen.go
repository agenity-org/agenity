package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// What a person sees of Agenity itself on the page: beside the agents, with its screen and the model
// on which it answers. It is in no list of agents all the same (docs/adr/0019).

// itselfSeen is Agenity itself as the page shows it beside the agents.
type itselfSeen struct {
	Name    string     `json:"name"`
	Itself  bool       `json:"itself"`
	ID      string     `json:"id,omitempty"` // of the run, "" while no program runs
	Live    bool       `json:"live"`         // a program runs, and it has a screen
	Agent   string     `json:"agent,omitempty"`
	State   string     `json:"state,omitempty"` // as in chat
	Why     string     `json:"why,omitempty"`
	Program string     `json:"program,omitempty"` // these three as in chat
	Model   string     `json:"model,omitempty"`
	Account string     `json:"account,omitempty"`
	Untried bool       `json:"untried,omitempty"` // nobody has put this model to the questions of docs/adr/0019 yet
	Paid    bool       `json:"paid,omitempty"`    // the model is paid by use, and there is no program
	Used    *float64   `json:"used,omitempty"`    // per cent of its subscription, nil when nobody knows
	Reset   *time.Time `json:"reset,omitempty"`   // when that is fresh again
}

func (s *Server) itselfRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/itself", s.itselfChoices)
	mux.HandleFunc("PUT /api/v1/itself", s.itselfChoose)
}

// seenItself is what this person sees of it, nil where there is no Agenity itself.
func (s *Server) seenItself(who string) *itselfSeen {
	if s.rt == nil || !s.rt.HasItself() {
		return nil
	}
	is := &itselfSeen{Name: runtime.Itself, Itself: true, Paid: s.rt.ItselfPaid(who), Untried: s.rt.ItselfUntried(who)}
	is.State, is.Why = s.itselfState(who)
	is.Program, is.Model, is.Account = s.rt.ItselfOn(who)
	if _, info := s.rt.Get(runtime.Itself); info != nil {
		is.ID, is.Agent, is.Live = info.ID, info.AgentSlug, !info.Exited
	}
	if used, reset, known := s.rt.ItselfRoom(who); known {
		is.Used = &used
		if !reset.IsZero() {
			is.Reset = &reset
		}
	}
	return is
}

// itselfState is what it does: "works", "starts", "off" and then why, or "" when it is ready.
func (s *Server) itselfState(who string) (state, why string) {
	switch _, up, why := s.rt.ItselfState(who); {
	case up && s.rt.ItselfWorks(who):
		return "works", ""
	case !up && why == "":
		return "starts", ""
	case !up:
		return "off", plain(errors.New(why))
	}
	return "", ""
}

// itselfByName does what a person can do with it: look at it, open its screen and start it again.
// Whoever wants to be without it says so to the installation, for the page has no way back.
func (s *Server) itselfByName(w http.ResponseWriter, r *http.Request, sub string) {
	who := s.who(r.Context())
	is := s.seenItself(who)
	if is == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "Agenity itself is not here. It needs a subscription or a source of models that it can run on."})
		return
	}
	switch {
	case sub == "" && r.Method == http.MethodGet:
		writeJSON(w, http.StatusOK, is)
	case sub == "attach" && r.Method == http.MethodGet:
		run, ok := s.rt.ItselfScreen(who)
		if !ok {
			writeJSON(w, http.StatusConflict, map[string]any{"error": "Agenity speaks with somebody else at this moment, and its screen shows their words.", "name": is.Name, "live": false})
			return
		}
		if sess, _ := s.rt.Get(runtime.Itself); sess != nil && sess.ID == run {
			s.handleAttach(w, r, sess, true)
			return
		}
		writeJSON(w, http.StatusGone, map[string]any{"error": "Agenity itself has no terminal now.", "name": is.Name, "live": false})
	case sub == "restart" && r.Method == http.MethodPost:
		if err := s.rt.RestartItself(); err != nil {
			refuse(w, err, "")
			return
		}
		writeJSON(w, http.StatusOK, s.seenItself(who))
	default:
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Agenity itself is always here, so that you have somebody to speak with. You can start it again and choose its model."})
	}
}

// itselfChoices are the models that it can answer on here, and what it has done without a program.
func (s *Server) itselfChoices(w http.ResponseWriter, r *http.Request) {
	who := s.who(r.Context())
	options, steps := s.rt.ItselfOptions(who), s.rt.ItselfSteps(who)
	if options == nil {
		options = []runtime.ItselfOption{}
	}
	if steps == nil {
		steps = []runtime.ItselfStep{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"options": options, "steps": steps})
}

func (s *Server) itselfChoose(w http.ResponseWriter, r *http.Request) {
	var c runtime.Choice
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&c); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	who := s.who(r.Context())
	err := s.rt.ChooseItself(c, who)
	if no := runtime.SetupRefusal(""); errors.As(err, &no) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": no.Error()})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "The choice could not be kept: " + plain(err)})
		return
	}
	s.transcripts.notify(allTeams) // the pages say on what it runs
	writeJSON(w, http.StatusOK, map[string]any{"itself": s.seenItself(who)})
}
