package runtimehttp

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/gitserver"
	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Who does a job that one tool at a time does (docs/adr/0096). It is chosen for all projects, and for a project where that is another one.
// The choice is kept in internal/rules, and holds from the next time that somebody needs the job.

// doneBy is who does such a job now, by project, as far as whoever asks sees the projects. "" is for each that has no choice of its own.
func (s *Server) doneBy(ctx context.Context, job string) map[string]string {
	now := map[string]string{}
	if job == connectors.Keys && s.KeysAtStart != "" {
		return map[string]string{"": s.KeysAtStart}
	}
	for project, one := range s.rt.Rules().Chosen(job) {
		if project == "" || s.sees(ctx, project) {
			now[project] = one
		}
	}
	if now[""] == "" {
		it, _, _ := connectors.Here.Doer(job, "")
		now[""] = cmp.Or(it.ID, either(connectors.Itself(job), builtin.Nobody, ""))
	}
	return now
}

// jobsNow are the lines of the page, for whoever asks.
func (s *Server) jobsNow(ctx context.Context, stores []memory.HomeState) []job {
	all := connectorJobs(stores, func(job string) map[string]string { return s.doneBy(ctx, job) })
	i := slices.IndexFunc(all, func(one job) bool { return one.ID == connectors.Keys })
	if all[i].AtStart = s.KeysAtStart != ""; !all[i].AtStart {
		if no := connectors.Here.Keeps(all[i].Now[""]).Why; no != nil {
			all[i].Why = sentence(no) + " No new secret is kept until it works again or you choose another one."
		}
	}
	return all
}

// connectorDoes answers PUT /api/v1/connectors/jobs/{job}, for a job that several tools do together with its "part". With an empty "by" the
// choice ends: a project goes with all others again, and all others with the tool that is part of the image.
func (s *Server) connectorDoes(w http.ResponseWriter, r *http.Request) {
	var a struct{ By, Project, Part string }
	if !readsInto(w, r, &a, 64<<10) {
		return
	}
	ctx := r.Context()
	kind := r.PathValue("job")
	job, is := connectors.JobOf(kind, a.Part)
	atStart := connectors.AtStart(job) // what starts the agents on this computer, and the built-in Git server, are chosen in the same way (docs/adr/0105, 0106)
	switch {
	case job == connectors.Place && a.Project != "":
		refuses(w, http.StatusUnprocessableEntity, "What starts the agents on this computer is the same for every project.")
	case job == connectors.GitServer && a.Project != "":
		refuses(w, http.StatusUnprocessableEntity, "The built-in Git server is the same for every project. Where the repository of a project lies is chosen with the project.")
	case job == connectors.Place && a.By != "" && !places.HasEngine(a.By), job == connectors.GitServer && a.By != "" && a.By != builtin.Nobody && !gitserver.Has(a.By):
		refuses(w, http.StatusNotFound, "There is no such connector any more.")
	case !atStart && !is:
		refuses(w, http.StatusNotFound, "There is no such job.")
	case connectors.Itself(job) && a.Project != "":
		refuses(w, http.StatusBadRequest, "This is the same for all projects.")
	case job == connectors.Keys && s.KeysAtStart != "":
		refuses(w, http.StatusConflict, "The start of this Agenity says where its secrets lie. It is changed there.")
	case !atStart && a.By != "" && a.By != builtin.Nobody && !slices.ContainsFunc(connectors.Here.CanDo(job), func(it connectors.Item) bool { return it.ID == a.By }):
		refuses(w, http.StatusNotFound, "There is no such connector any more.")
	case a.Project != "" && (!s.sees(ctx, a.Project) || !slices.Contains(s.projectsHere(), a.Project)):
		refuses(w, http.StatusNotFound, "There is no such project any more.")
	case a.Project != "" && jobOf(kind).Of != "":
		refuses(w, http.StatusConflict, "One does this for all projects.")
	case a.Project != "" && jobOf(kind).ForAll && a.By != "" && a.By != builtin.Nobody:
		refuses(w, http.StatusConflict, "One does this for all projects. A project can only go without it.")
	default:
		if err := s.rt.Rules().LetDo(ctx, s.who(ctx), a.Project, job, a.By); err != nil {
			refuses(w, http.StatusInternalServerError, trouble.Says("It could not be written down.", err))
			return
		}
		if s.Memory != nil && (job == connectors.PDF || job == connectors.Scans) {
			s.Memory.Soon() // files may wait for somebody who reads them
		}
		if job == connectors.Keys && s.rt.Own() != nil {
			s.rt.Own().Chosen()
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// jobOf is the job of this kind.
func jobOf(kind string) job {
	all := connectorJobs(nil, nil)
	if i := slices.IndexFunc(all, func(one job) bool { return one.ID == kind }); i >= 0 {
		return all[i]
	}
	return job{}
}

// connectorStartsHere answers GET /api/v1/connectors/jobs/place. It is a question of its own, because it asks each engine of this computer.
func (s *Server) connectorStartsHere(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.rt.StartsHere())
}

// connectorGitServer answers GET /api/v1/connectors/jobs/git-server.
func (s *Server) connectorGitServer(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.rt.BuiltInGitChoice())
}

// jobUses are the jobs of this kind that a connector does.
func (s *Server) jobUses(ctx context.Context, it connectors.Item, kind string) (all []runtime.ConnectorUse) {
	if (kind == "" || kind == connectors.Place) && it.ID == s.rt.StartedBy() {
		all = append(all, runtime.ConnectorUse{Kind: connectors.Place, What: "Agents on this computer", Why: "those that run go on until Agenity starts again. From then on another connector starts them, or nothing does."})
	}
	if (kind == "" || kind == connectors.GitServer) && it.ID == s.rt.BuiltInGitBy() {
		if address, _ := s.rt.BuiltInGitAccount(); address != "" { // until then it has nothing of anybody
			all = append(all, runtime.ConnectorUse{Kind: connectors.GitServer, What: "The built-in Git server", Why: "it goes on until Agenity starts again. Its projects rest from then on, and nothing of them is deleted."})
		}
	}
	for _, one := range connectorJobs(nil, nil) {
		if kind != "" && kind != one.ID {
			continue
		}
		if one.ID == connectors.Keys {
			all = append(all, s.keyUses(ctx, it)...)
			continue
		}
		for _, part := range append([]string{""}, connectors.PartsOf(one.ID)...) {
			job, is := connectors.JobOf(one.ID, part)
			if !is || !slices.Contains(slices.Collect(maps.Values(s.doneBy(ctx, job))), it.ID) {
				continue
			}
			called, why := one.nameOf(part), "nobody does it then, until you choose another one. Your agents work on without it."
			switch one.ID {
			case connectors.Release:
				why = "a step that needs it does not run then, until somebody brings it again."
			case connectors.Kit:
				why = "these projects keep the commands that they have, and Agenity knows nothing more of their language."
			}
			all = append(all, runtime.ConnectorUse{Kind: one.ID, What: strings.ToUpper(called[:1]) + called[1:], Why: why})
		}
	}
	return all
}

// keyUses is for a store of secrets. Nobody can see whether something lies there that this Agenity needs.
func (s *Server) keyUses(ctx context.Context, it connectors.Item) []runtime.ConnectorUse {
	now := connectors.Here.Keeps(s.doneBy(ctx, connectors.Keys)[""])
	is := func(p keychain.Place) bool { return p.ID == it.ID }
	switch {
	case is(now.Chosen):
		return []runtime.ConnectorUse{{Kind: connectors.Keys, What: "The safe for secrets", Why: "what lies there does not open until you connect it again, and no new secret is kept until you choose another one."}}
	case slices.ContainsFunc(now.Others, is):
		return []runtime.ConnectorUse{{Kind: connectors.Keys, What: "What was kept there before", Why: "it does not open until you connect it again."}}
	}
	return nil
}

// endsPrograms ends what was chosen for the programs and the languages of a connector that is gone, where no other one brings them: one that
// comes later under such a name begins anew.
func (s *Server) endsPrograms(ctx context.Context, it connectors.Item) (no error) {
	for _, g := range it.Gives {
		if g.Release == nil && g.Kit == nil || len(connectors.Here.CanDo(g.Job())) > 0 {
			continue
		}
		for project := range s.rt.Rules().Chosen(g.Job()) {
			no = errors.Join(no, s.rt.Rules().LetDo(ctx, s.who(ctx), project, g.Job(), ""))
		}
	}
	return no
}

// nameOf is what such a job is called, such as "the search for secrets" or "the program dale for steps".
func (j job) nameOf(part string) string {
	switch {
	case part == "":
		return j.called
	case j.ID == connectors.Release:
		return j.called + " " + part + " for steps"
	case j.ID == connectors.Kit:
		return j.called + " of " + cmp.Or(connectors.Here.Language(j.ID+"/"+part), "every project")
	}
	return j.called + " " + safety.LooksFor[part]
}

// jobGiven is a choice in the record of what was done, such as "has given the map of the code to Dale in shop".
func jobGiven(s *Server, r *http.Request, of func(string) string) string {
	called := of("job")
	if one := jobOf(called); one.called != "" {
		called = one.nameOf(of("part"))
	} else if called == connectors.GitServer { // it belongs to the repositories, and has no line of its own
		called = "the built-in Git server"
	}
	in := either(of("project") == "", "", " in "+of("project"))
	if connectors.Itself(of("job")) && (of("by") == "" || of("by") == builtin.Nobody) {
		return "leaves " + called + " to this computer"
	}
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
