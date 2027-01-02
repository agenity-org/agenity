package runtimehttp

import (
	"context"
	"net/http"
	"slices"

	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/vault"
)

// The steps with a key on the page Rules (docs/adr/0080): which there are in all projects that a person sees, which agents may ask for one,
// and whether a person is asked before it runs. The steps themselves are in steps.go, docs/adr/0059. Nothing here has a key, only what it
// is called.
const (
	keysAt     = "/api/v1/rules/keys"
	stepStarts = "/api/v1/steps/starts"
	stepStands = "/api/v1/steps/stands"
)

func (s *Server) keysRoutes(mux router) {
	mux.HandleFunc("GET "+keysAt, func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, s.theKeys(r.Context(), r.URL.Query().Get("project")))
	})
	mux.HandleFunc("POST "+stepStarts, s.stepStarts)
	mux.HandleFunc("POST "+stepStands, s.stepStands)
}

type theKeys struct {
	Project   string       `json:"project"`
	Steps     []keyStep    `json:"steps"`
	Proposals []keyStep    `json:"proposals"`
	Projects  []keyProject `json:"projects"` // where the person may make one
	Off       string       `json:"off,omitempty"`
}

type keyProject struct {
	Project string `json:"project"`
	Repo    string `json:"repo"`
}

type keyStep struct {
	keyProject
	Name     string           `json:"name"`
	Does     string           `json:"does"`
	Keys     []string         `json:"keys,omitempty"`
	Starts   string           `json:"starts"`
	ByRules  string           `json:"by_rules"` // who that is where the table says it
	Standing []steps.Standing `json:"standing,omitempty"`
	Each     bool             `json:"each,omitempty"`    // somebody is asked before each run
	Nobodys  bool             `json:"nobodys,omitempty"` // nobody answers for it
	Mine     bool             `json:"mine,omitempty"`    // whoever reads this is asked, and can say yes from now on
	Asks     string           `json:"asks,omitempty"`    // who is asked when it is somebody else
	May      bool             `json:"may,omitempty"`     // they can change it
	Last     *keyRun          `json:"last,omitempty"`
	Agent    string           `json:"agent,omitempty"` // that proposes it
}

type keyRun struct {
	State steps.State  `json:"state"`
	At    steps.Moment `json:"at"`
}

// theKeys are the steps of a project, or with "" of all that the person sees. What of a repository without a project is theirs they see too.
func (s *Server) theKeys(ctx context.Context, project string) theKeys {
	all := theKeys{Project: project, Steps: []keyStep{}, Proposals: []keyStep{}, Projects: []keyProject{}}
	for _, one := range s.rt.ProjectNames() {
		if project != "" && one != project || !s.right(ctx, one).Has(rights.OrderWork) {
			continue
		} else if repo := s.rt.RepoOf(one); repo != "" {
			all.Projects = append(all.Projects, keyProject{one, repo})
		}
	}
	if s.Steps == nil {
		all.Off = "No step with a key can run here, because the checks after each push are switched off in this installation."
		return all
	}
	labels := map[string]string{}
	if s.Vault != nil {
		for _, one := range s.Vault.ListByProvider(vault.StepKey) {
			if s.mayChange(ctx, one.ID) {
				labels[one.ID] = one.Label
			}
		}
	}
	first, me := askedBy(ctx).first, s.who(ctx)
	for _, repo := range s.Steps.Repos() {
		at := keyProject{s.rt.ProjectAt(repo), repo}
		if project != "" && at.Project != project || at.Project != "" && !s.right(ctx, at.Project).Has(rights.SeeProject) {
			continue
		}
		is, live := s.Steps.Show(ctx, repo), s.rt.DoneBy(at.Project, rules.PutLive)
		all.Off = is.Off
		for _, step := range is.Steps {
			mine := step.Accepted != nil && step.Accepted.Person == me
			if at.Project == "" && !mine && !first {
				continue
			}
			one := keyStep{keyProject: at, Name: step.Name, Does: step.Does, Keys: calledKeys(step, labels), Starts: step.StartsNow(), ByRules: live, Standing: step.Standing, Each: step.Each && len(step.Standing) == 0, Nobodys: step.Accepted == nil, Mine: mine, May: mine || first}
			if step.Accepted != nil {
				one.Asks = s.notMe(ctx, step.Accepted.Person)
			}
			if i := slices.IndexFunc(is.Runs, func(r steps.Run) bool { return r.Step == step.Name && r.Began != nil }); i >= 0 {
				one.Last = &keyRun{is.Runs[i].State, *is.Runs[i].Began}
			}
			all.Steps = append(all.Steps, one)
		}
		if at.Project != "" || first {
			for _, step := range is.Proposals {
				all.Proposals = append(all.Proposals, keyStep{keyProject: at, Name: step.Name, Does: step.Does, Agent: step.Proposed.Agent})
			}
		}
	}
	return all
}

// calledKeys are the keys of a step as a person knows them: by the name in the vault where the key is theirs, else by that of its variable.
func calledKeys(step steps.Step, labels map[string]string) (all []string) {
	for _, k := range step.Keys {
		switch label := labels[k.From.ID]; {
		case k.From.Kind == steps.FromVault && label != "":
			all = append(all, label)
		case k.From.Kind == steps.FromMounted:
			all = append(all, k.From.ID)
		default:
			all = append(all, k.Name)
		}
	}
	return all
}

// loosens is what it means when more agents may ask for a step than before, "" when it lets nothing loose.
func loosens(step steps.Step, to string) string {
	asked := "You are asked before each run."
	if len(step.Standing) > 0 {
		asked = "Within the limits of your yes it runs at once, and nobody is asked."
	}
	switch from := step.StartsNow(); {
	case to == from || to == steps.ByPerson:
		return ""
	case to == steps.ByEvery:
		return "Every agent of the project can ask for this step then, also one that has read pages from outside. " + asked
	case from == steps.ByPerson:
		return "Agents can ask for this step then. " + asked
	}
	return ""
}

// lets reads to whom a step is opened, and says it to the person before it is done: then known comes with the answer.
func (s *Server) lets(w http.ResponseWriter, step steps.Step, to string, known bool) bool {
	means := loosens(step, to)
	if means == "" || known {
		return true
	}
	writeJSON(w, http.StatusConflict, map[string]any{"error": means, "loose": ""})
	return false
}

// stepStarts answers POST /api/v1/steps/starts: which agents may ask for a step.
func (s *Server) stepStarts(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Repo, Name, Who string
		Known           bool
	}
	if !s.hasSteps(w) || !readStep(w, r, &a) || !s.myStep(w, r, a.Repo, a.Name) {
		return
	}
	if step, is := s.Steps.One(a.Repo, a.Name); !is || s.lets(w, step, a.Who, a.Known) {
		s.stepDid(w, s.Steps.Starts(a.Repo, a.Name, a.Who))
	}
}

// stepStands answers POST /api/v1/steps/stands: a yes from now on, by whoever has accepted the step, for it as they have read it.
func (s *Server) stepStands(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Repo, Name, Sum string
		Choices         map[string]string
		From            steps.Limits
	}
	if s.hasSteps(w) && readStep(w, r, &a) && s.myStep(w, r, a.Repo, a.Name) {
		s.stepDid(w, s.Steps.Stands(a.Repo, a.Name, a.Sum, s.who(r.Context()), a.Choices, a.From))
	}
}
