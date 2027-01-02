package runtimehttp

import (
	"cmp"
	"context"
	"net/http"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Who does a job that one tool at a time does (docs/adr/0096). It is chosen for all projects, and for a project where that is another one.
// The choice is kept in internal/rules, and holds from the next time that somebody needs the job.

// doneBy is who does such a job now, by project, as far as whoever asks sees the projects. "" is for each that has no choice of its own.
func (s *Server) doneBy(ctx context.Context, kind string) map[string]string {
	now := map[string]string{}
	for project, one := range s.rt.Rules().Chosen(kind) {
		if project == "" || s.sees(ctx, project) {
			now[project] = one
		}
	}
	if now[""] == "" {
		it, _, _ := connectors.Here.Doer(kind, "")
		now[""] = it.ID
	}
	return now
}

// connectorDoes answers PUT /api/v1/connectors/jobs/{job}. With an empty "by" the choice ends: a project goes with all others again, and
// all others with the tool that is part of the image.
func (s *Server) connectorDoes(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("job")
	var a struct{ By, Project string }
	if !readsInto(w, r, &a, 64<<10) {
		return
	}
	ctx := r.Context()
	switch {
	case !connectors.OneDoes(kind):
		refuses(w, http.StatusNotFound, "There is no such job.")
	case a.By != "" && a.By != builtin.Nobody && !slices.ContainsFunc(connectors.Here.CanDo(kind), func(it connectors.Item) bool { return it.ID == a.By }):
		refuses(w, http.StatusNotFound, "There is no such connector any more.")
	case a.Project != "" && (!s.sees(ctx, a.Project) || !slices.Contains(s.projectsHere(), a.Project)):
		refuses(w, http.StatusNotFound, "There is no such project any more.")
	default:
		if err := s.rt.Rules().LetDo(ctx, s.who(ctx), a.Project, kind, a.By); err != nil {
			refuses(w, http.StatusInternalServerError, trouble.Says("It could not be written down.", err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// jobUses are the jobs of this kind that a connector does.
func (s *Server) jobUses(ctx context.Context, it connectors.Item, kind string) (all []runtime.ConnectorUse) {
	for _, one := range connectorJobs(nil, nil) {
		if kind != "" && kind != one.ID || !connectors.OneDoes(one.ID) {
			continue
		}
		for _, by := range s.doneBy(ctx, one.ID) {
			if by == it.ID {
				all = append(all, runtime.ConnectorUse{Kind: one.ID, What: strings.ToUpper(one.called[:1]) + one.called[1:], Why: "nobody does it then, until you choose another one. Your agents work on without it."})
				break
			}
		}
	}
	return all
}

// jobGiven is a choice in the record of what was done, such as "has given the map of the code to Dale in shop".
func jobGiven(s *Server, r *http.Request, of func(string) string) string {
	all := connectorJobs(nil, nil)
	called := of("job")
	if i := slices.IndexFunc(all, func(one job) bool { return one.ID == called }); i >= 0 {
		called = cmp.Or(all[i].called, called)
	}
	in := either(of("project") == "", "", " in "+of("project"))
	switch by := of("by"); by {
	case "":
		return "leaves " + called + in + either(in == "", " to what comes with Agenity", " to the one of all projects")
	case builtin.Nobody:
		return "has switched " + called + " off" + in
	default:
		it, _ := connectors.Here.Get(by)
		return "has given " + called + in + " to " + cmp.Or(it.Name, by)
	}
}
