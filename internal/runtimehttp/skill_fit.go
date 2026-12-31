package runtimehttp

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/runtime"
)

// How much of a skill each model gets (docs/adr/0016), for the page with the skills.
func (s *Server) skillFitRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/skill-fit", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, s.rt.SkillFit())
	})
	// A person chooses the version for a model, "" takes it back; or whether new models are
	// measured by themselves.
	mux.HandleFunc("PUT /api/v1/skill-fit", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Skill, Program, Model string
			Level                 fit.Level
			Checks                *bool
		}
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req)
		switch {
		case err != nil:
		case req.Checks != nil:
			err = s.rt.CheckSkills(*req.Checks)
		default:
			err = s.rt.ChooseSkillFit(req.Skill, req.Program, req.Model, req.Level)
		}
		s.skillFitAnswer(w, err)
	})
	mux.HandleFunc("POST /api/v1/skill-fit/measure", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Program, Model string }
		err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req)
		if err == nil {
			err = s.rt.MeasureSkills(req.Program, req.Model, true, s.who(r.Context()))
		}
		s.skillFitAnswer(w, err)
	})
}

func (s *Server) skillFitAnswer(w http.ResponseWriter, err error) {
	var says runtime.ErrTrial
	switch {
	case errors.As(err, &says):
		writeJSON(w, http.StatusConflict, map[string]any{"error": says.Error()})
	case err != nil:
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
	default:
		writeJSON(w, http.StatusOK, s.rt.SkillFit())
	}
}
