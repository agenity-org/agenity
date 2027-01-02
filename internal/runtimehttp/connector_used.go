package runtimehttp

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Where a connector is used (docs/adr/0086): in every project, or in those that somebody has chosen. New ones are used nowhere. Beside
// that stands which of its tools may change something in a project without a question, and there a person takes that back.

// shownUsed is where it is used, as far as whoever asks may see it.
type shownUsed struct {
	Every  bool       `json:"every,omitempty"`
	In     []string   `json:"in"`
	Others int        `json:"others,omitempty"` // so many more, which whoever asks does not see
	Yeses  []shownYes `json:"yeses"`
	// Asks says whether a person is asked there before a tool changes something (limits.ToolsAsk): "no", "yes", or "some" when it differs.
	// It is "" for a connector without tools.
	Asks string `json:"asks,omitempty"`
	// Hears are the services that hear what happens there. What it says are only numbers, for everybody who sees the connector.
	Hears []shownHears `json:"hears,omitempty"`
}

// shownHears is how it stands with one of them.
type shownHears struct {
	Name  string     `json:"name"`
	Off   bool       `json:"off,omitempty"`
	Last  *time.Time `json:"last,omitempty"` // when it took the last one
	Waits int        `json:"waits,omitempty"`
	Aside int        `json:"aside,omitempty"` // did not arrive, and are not tried again by themselves
	Fault string     `json:"fault,omitempty"`
	Next  *time.Time `json:"next,omitempty"` // when it is tried again
}

// Telling tells connected services what happens, see internal/telling.
type Telling interface {
	Again(ctx context.Context, hearer string) error
	Gone(ctx context.Context, hearer string) error
	Stands(ctx context.Context, hearer string) (persistence.Told, error)
}

type shownYes struct {
	Project string    `json:"project"`
	Server  string    `json:"server"`
	Tool    string    `json:"tool"`
	By      string    `json:"by,omitempty"` // "": whoever asks
	At      time.Time `json:"at"`
	Mine    bool      `json:"mine,omitempty"` // whoever asks may take it back
}

// usedOf is nil for a connector that is used for the whole Agenity, such as one with models.
func (s *Server) usedOf(ctx context.Context, it connectors.Item) *shownUsed {
	if !slices.ContainsFunc(it.Gives, func(g connectors.Gift) bool { return g.Kind == connectors.Tools || g.Kind == connectors.Events }) {
		return nil
	}
	book := s.rt.Rules()
	is := &shownUsed{In: []string{}, Yeses: []shownYes{}}
	every, in := book.UsedIn(it.ID)
	is.Every = every
	for _, project := range in {
		if s.sees(ctx, project) {
			is.In = append(is.In, project)
		} else {
			is.Others++
		}
	}
	for _, y := range book.ToolYeses(it.ID) {
		if s.sees(ctx, y.Project) && s.rt.Limit(y.Project, limits.ToolsAsk) != 0 { // else nobody is asked there anyway
			is.Yeses = append(is.Yeses, shownYes{y.Project, y.Server, y.Tool, s.notMe(ctx, y.By), y.At, s.mayEndYes(ctx, y.Project)})
		}
	}
	is.Hears = s.hearsOf(ctx, it)
	if slices.ContainsFunc(it.Gives, func(g connectors.Gift) bool { return g.Kind == connectors.Tools }) {
		is.Asks = s.asksAt(ctx, is)
	}
	return is
}

// asksAt is that of the places where it is used, as far as whoever asks sees them.
func (s *Server) asksAt(ctx context.Context, is *shownUsed) string {
	at := is.In
	if is.Every || len(at) == 0 {
		at = []string{""}
	}
	if is.Every {
		at = append(at, slices.DeleteFunc(s.rt.Rules().Projects(), func(project string) bool { return !s.sees(ctx, project) })...)
	}
	asks := 0
	for _, project := range at {
		if s.rt.Limit(project, limits.ToolsAsk) != 0 {
			asks++
		}
	}
	switch asks {
	case 0:
		return "no"
	case len(at):
		return "yes"
	}
	return "some"
}

// hearsOf is how it stands with the services of a connector that hear what happens.
func (s *Server) hearsOf(ctx context.Context, it connectors.Item) (all []shownHears) {
	for _, h := range it.HearersIn() {
		one := shownHears{Name: h.Name, Off: h.Off}
		if s.Telling != nil {
			told, err := s.Telling.Stands(ctx, h.ID)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[telling] how it stands with %s: %v\n", h.ID, err)
			}
			one.Last, one.Waits, one.Aside, one.Fault, one.Next = timeOrNone(told.Last), told.Waits, told.Aside, told.Fault, timeOrNone(told.Next)
		}
		all = append(all, one)
	}
	return all
}

func timeOrNone(at time.Time) *time.Time {
	if at.IsZero() {
		return nil
	}
	return &at
}

// connectorTellsAgain lets a service hear what it has not taken.
func (s *Server) connectorTellsAgain(w http.ResponseWriter, r *http.Request) {
	it, ok := connector(w, r)
	if !ok {
		return
	}
	if !s.mayConnect(r.Context()) {
		refuses(w, http.StatusForbidden, forAll)
		return
	}
	all := it.HearersIn()
	if s.Telling == nil || len(all) == 0 {
		refuses(w, http.StatusNotFound, "It hears nothing of what happens here.")
		return
	}
	for _, h := range all {
		if err := s.Telling.Again(r.Context(), h.ID); err != nil {
			refuses(w, http.StatusInternalServerError, trouble.Says("It could not be written down.", err))
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// notToldAnyMore forgets what a connector that goes has yet to hear.
func (s *Server) notToldAnyMore(ctx context.Context, it connectors.Item) error {
	for _, h := range it.HearersIn() {
		if s.Telling != nil {
			if err := s.Telling.Gone(ctx, h.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// mayEndYes says whether whoever asks may let a project ask again: who changes the project, and who changes this Agenity.
func (s *Server) mayEndYes(ctx context.Context, project string) bool {
	may := s.right(ctx, project)
	return may.Has(rights.ChangeProject) || may.Has(rights.SeeProject) && s.mayConnect(ctx)
}

// useIn lets one project use a connector, or every one, or takes that away.
func (s *Server) useIn(ctx context.Context, it connectors.Item, everywhere bool, project string, on bool) (code int, why string) {
	if s.usedOf(ctx, it) == nil || everywhere == (project != "") {
		return http.StatusBadRequest, "Say for which project, or for all of them."
	}
	if !everywhere && (!s.sees(ctx, project) || on && !slices.Contains(s.projectsHere(), project)) {
		return http.StatusNotFound, "There is no such project any more."
	}
	if err := s.rt.Rules().UseIn(ctx, s.who(ctx), project, it.ID, on); err != nil {
		return http.StatusInternalServerError, trouble.Says("It could not be written down.", err)
	}
	return 0, ""
}

// connectorAsks lets a project ask again before it uses a tool.
func (s *Server) connectorAsks(w http.ResponseWriter, r *http.Request) {
	it, ok := connector(w, r)
	var a struct{ Project, Server, Tool string }
	if !ok || !readsInto(w, r, &a, 64<<10) {
		return
	}
	if !s.sees(r.Context(), a.Project) || !slices.ContainsFunc(s.rt.Rules().ToolYeses(it.ID), func(y rules.ToolYes) bool {
		return y.Project == a.Project && y.Server == a.Server && y.Tool == a.Tool
	}) {
		refuses(w, http.StatusNotFound, "It asks there already.")
		return
	}
	if !s.mayEndYes(r.Context(), a.Project) {
		refuses(w, http.StatusForbidden, "Only who may change the project can do this.")
		return
	}
	if err := s.rt.Rules().EndTool(r.Context(), a.Project, a.Server, a.Tool); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It could not be written down.", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
