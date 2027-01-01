package runtimehttp

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/rules"
)

// The limits of the work on the page Rules (docs/adr/0080). What the program counts with is internal/limits, and what persons have set
// internal/rules. At technicalAt are the numbers that steer no work: they are read there, and nobody changes them.
const (
	limitsAt    = "/api/v1/rules/limits"
	technicalAt = limitsAt + "/technical"
)

func (s *Server) limitsRoutes(mux router) {
	mux.HandleFunc("GET "+limitsAt, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.theLimits(r.Context(), r.URL.Query().Get("project")))
	})
	mux.HandleFunc("GET "+technicalAt, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"numbers": limits.Technical()})
	})
	route := func(at string, do func(ctx context.Context, book *rules.Book, a aboutLimit) error) {
		mux.HandleFunc(at, func(w http.ResponseWriter, r *http.Request) {
			var a aboutLimit
			s.changesRule(w, r, &a, &a.Project, func(ctx context.Context, book *rules.Book) error { return do(ctx, book, a) }, func() any { return s.theLimits(r.Context(), a.Project) })
		})
	}
	route("PUT "+limitsAt, func(ctx context.Context, book *rules.Book, a aboutLimit) error {
		err := book.ChangeLimit(ctx, s.me(ctx), a.Project, a.Limit, a.Value, a.Known)
		if err == nil && a.Limit == string(limits.SprintHours) && a.Zone != "" {
			s.sprintsGoOn(ctx, a)
		}
		return err
	})
	route("POST "+limitsAt+"/back", func(ctx context.Context, book *rules.Book, a aboutLimit) error {
		return book.LimitBack(ctx, s.me(ctx), a.Project, a.Limit, a.Known)
	})
}

// aboutLimit is a limit for a project or for all. Known says that the person has read what it means to let it loose, and Zone whose
// clock it is where it is one of the clock.
type aboutLimit struct {
	Project, Limit, Zone string
	Value                int
	Known                bool
}

// sprintsGoOn ends the sprint that runs by the length that was chosen just now, and by the clock of whoever chose it: in the project, or in
// each that has no length of its own. Where the log does not take it now, it takes the length at its next look (internal/board, follows).
func (s *Server) sprintsGoOn(ctx context.Context, a aboutLimit) {
	projects := []string{a.Project}
	if a.Project == "" {
		projects = s.rt.ProjectNames()
	}
	for _, one := range projects {
		if repo := s.rt.RepoOf(one); s.Scribe != nil && repo != "" && s.rt.Limit(one, limits.SprintHours) == a.Value {
			_ = s.Scribe.Flows(ctx, repo, ledger.Flow{Off: a.Value == limits.NoSprints, Hours: a.Value, Zone: a.Zone})
		}
	}
}

type limitSays struct {
	ID      limits.ID       `json:"id"`
	Area    limits.Area     `json:"area"`
	Name    string          `json:"name"`
	Unit    string          `json:"unit,omitempty"`
	Is      int             `json:"is"`
	Least   int             `json:"least"`
	Most    int             `json:"most"`
	Choices []limits.Choice `json:"choices,omitempty"`
	All     bool            `json:"all,omitempty"` // one for all projects
	Set     *settingSays    `json:"set,omitempty"` // it was changed here
	Above   *setAbove       `json:"above,omitempty"`
}

// setAbove says who has set for all projects what holds in this one.
type setAbove struct {
	By string    `json:"by,omitempty"`
	At time.Time `json:"at"`
}

type theLimits struct {
	Project   string        `json:"project"`
	Areas     []limits.Area `json:"areas"`
	Limits    []limitSays   `json:"limits"`
	Technical int           `json:"technical"` // how many there are
	Changed   int           `json:"changed"`
	May       bool          `json:"may"`
	File      *ruleFile     `json:"file,omitempty"`
}

// theLimits are all of them as they hold for a project, or with "" for all.
func (s *Server) theLimits(ctx context.Context, project string) theLimits {
	all := theLimits{Project: project, Areas: limits.Areas, Technical: len(limits.Technical()), May: s.mayRule(ctx, project), File: s.ruleFile(project, rules.LimitsFile)}
	for _, l := range s.rt.Rules().Limits(project) {
		is := limitSays{ID: l.ID, Area: l.Area, Name: l.Name, Unit: l.Unit, Is: l.Is, Least: l.Least, Most: l.Most, Choices: l.Choices, All: l.All}
		if l.Set != nil {
			is.Set = new(s.settingSays(*l.Set))
			all.Changed++
		} else if l.Org != nil {
			is.Above = &setAbove{s.nameOf(l.Org.By), l.Org.At}
		}
		all.Limits = append(all.Limits, is)
	}
	return all
}

// limitNamed is a limit as it is in a layer.
func (s *Server) limitNamed(project, id string) (is rules.LimitIn) {
	all := s.rt.Rules().Limits(project)
	if i := slices.IndexFunc(all, func(l rules.LimitIn) bool { return string(l.ID) == id }); i >= 0 {
		return all[i]
	}
	return is
}

// limitSaysChange says for the records which limit a person changes, from what and to what.
func limitSaysChange(s *Server, _ *http.Request, of func(string) string) string {
	l := s.limitNamed(of("project"), of("limit"))
	to, err := strconv.Atoi(of("value"))
	if l.ID == "" || err != nil {
		return ""
	}
	return fmt.Sprintf("“%s”%s: from %s to %s", l.Name, whereSaid(of("project")), l.Says(l.Is), l.Says(to))
}

// limitSaysBack says what goes back.
func limitSaysBack(s *Server, _ *http.Request, of func(string) string) string {
	if of("limit") == "" {
		return "all limits" + whereSaid(of("project")) + " to what they were"
	}
	l := s.limitNamed(of("project"), of("limit"))
	if l.Set == nil {
		return ""
	}
	to, _ := strconv.Atoi(l.Set.Base)
	return fmt.Sprintf("the limit “%s”%s: from %s to %s", l.Name, whereSaid(of("project")), l.Says(l.Is), l.Says(to))
}
