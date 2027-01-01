package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"

	"github.com/agenity-org/agenity/internal/project"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The projects on which other Agenities work too (internal/project), for the page. Who calls
// here is the person: agents have the tools.

type projectAsk struct {
	Name, Repo, Team, You, Link, ID string
	To, Text, Project               string
	Number                          int
	Code, Self                      *bool
	Sure, Yes                       bool
}

func (s *Server) projectRoutes(mux router) {
	handle := func(route string, do func(r *http.Request, a projectAsk) (any, error)) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			var a projectAsk
			var what any
			err := error(project.Refusal{Status: http.StatusServiceUnavailable, Words: "The projects are off. " + trouble.InTheLog})
			if s.Projects != nil {
				err = nil
				if r.Method != http.MethodGet && r.ContentLength != 0 && json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&a) != nil {
					err = project.Refusal{Status: http.StatusBadRequest, Words: "This cannot be read."}
				}
			}
			if err == nil {
				what, err = do(r, a)
			}
			var no project.Refusal
			switch {
			case errors.As(err, &no):
				writeJSON(w, no.Status, map[string]any{"error": no.Words})
			case err != nil:
				fmt.Fprintf(os.Stderr, "projects: %v\n", err)
				writeJSON(w, http.StatusBadGateway, map[string]any{"error": "This did not work. Try again in a few minutes."})
			case what == nil:
				writeJSON(w, http.StatusOK, map[string]any{"ok": true})
			default:
				writeJSON(w, http.StatusOK, what)
			}
		})
	}
	const at = "/api/v1/projects"
	handle("GET "+at, func(r *http.Request, _ projectAsk) (any, error) {
		ctx := r.Context()
		theirs := slices.DeleteFunc(s.Projects.List(), func(one project.Shown) bool {
			return one.Team != "" && !s.sees(ctx, one.Team) || one.Team == "" && s.who(ctx) != ""
		})
		all := map[string]any{"hub": s.Projects.Hub(), "projects": theirs}
		if link := s.Invitation; s.who(ctx) == "" && link != "" && !s.invitationOver.Load() && s.Projects.Waits(link) {
			all["invitation"] = link
		}
		return all, nil
	})
	handle("POST "+at, func(_ *http.Request, a projectAsk) (any, error) {
		id, err := s.Projects.Create(a.Name, a.Repo, a.Team, a.You, a.Code == nil || *a.Code)
		return map[string]any{"id": id}, err
	})
	handle("PATCH "+at+"/{id}", func(r *http.Request, a projectAsk) (any, error) {
		var team *string
		if a.Team != "" {
			team = &a.Team
		}
		return nil, s.Projects.Change(r.PathValue("id"), a.Code, a.Self, team, a.Sure)
	})
	handle("DELETE "+at+"/{id}", func(r *http.Request, a projectAsk) (any, error) {
		err := s.Projects.Stop(r.PathValue("id"))
		s.over(a.Link, err == nil)
		return nil, err
	})
	handle("POST "+at+"/{id}/invitations", func(r *http.Request, _ projectAsk) (any, error) {
		link, one, err := s.Projects.Invite(r.Context(), r.PathValue("id"))
		return map[string]any{"link": link, "id": one.ID, "until": one.Until}, err
	})
	handle("DELETE "+at+"/{id}/members/{who}", func(r *http.Request, _ projectAsk) (any, error) {
		return nil, s.Projects.Remove(r.PathValue("id"), r.PathValue("who"))
	})
	handle("POST "+at+"/{id}/wishes/{number}", func(r *http.Request, a projectAsk) (any, error) {
		number, _ := strconv.Atoi(r.PathValue("number"))
		err := s.Projects.Decide(r.Context(), r.PathValue("id"), number, a.Yes)
		if err == nil && s.rt != nil {
			says := map[bool]string{true: "yes", false: "no"}[a.Yes]
			s.record(r.Context(), runtime.Event{Kind: "wish_answered", Body: fmt.Sprintf("said %s to wish %d", says, number), Meta: map[string]any{"project": r.PathValue("id"), "wish": number, "yes": a.Yes}})
		}
		return nil, err
	})
	handle("POST "+at+"/look", func(r *http.Request, a projectAsk) (any, error) {
		one, err := s.Projects.Look(r.Context(), a.Link)
		var no project.Refusal
		s.over(a.Link, errors.As(err, &no) && no.Status == http.StatusGone)
		return one, err
	})
	handle("POST "+at+"/join", func(r *http.Request, a projectAsk) (any, error) {
		return nil, s.Projects.Join(r.Context(), a.ID, a.You, a.Team, a.Self != nil && *a.Self)
	})
	handle("POST "+at+"/messages", func(r *http.Request, a projectAsk) (any, error) {
		waits, known, err := s.Projects.Send(s.writesOut(r.Context()), a.To, a.Text)
		if err == nil && !known {
			err = project.Refusal{Status: http.StatusNotFound, Words: "There is nobody with this name in a project here."}
		}
		return map[string]any{"waits": waits}, err
	})
	handle("POST "+at+"/free", func(r *http.Request, a projectAsk) (any, error) {
		return nil, s.Projects.Release(s.writesOut(r.Context()), a.Project, a.Number, a.Text)
	})
}

// writesOut is who asks, for another Agenity: that one knows the name of this Agenity in the project, and where several people use
// it, that alone would be the name of the wrong one.
func (s *Server) writesOut(ctx context.Context) (is project.Writer) {
	if s.People != nil && s.People.Several() {
		is.Person = s.nameOf(s.me(ctx))
	}
	return is
}

// over notes that the invitation with which Agenity was started needs no answer any more: the
// person said no, or nobody can use it now. After a yes the project itself says so.
func (s *Server) over(link string, is bool) {
	if is && link != "" && link == s.Invitation {
		s.invitationOver.Store(true)
	}
}
