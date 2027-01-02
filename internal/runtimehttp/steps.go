package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/vault"
)

// StepPeople says to the steps whose they are, see steps.People.
type StepPeople struct {
	Known *people.People
	Rt    *runtime.Runtime
}

func (p StepPeople) Accepts(step, person string) error { return p.Known.Own(people.Step, step, person) }
func (p StepPeople) Drops(step string)                 { p.Known.Disown(people.Step, step) }

// Answers is whoever has accepted the step, as long as they order work at its repository (docs/adr/0062): else nobody says yes to it
// until somebody who does accepts it once more.
func (p StepPeople) Answers(step string) (person string, known bool) {
	person, here := p.Known.Whose(people.Step, step)
	if person == "" {
		return "", false
	} else if !here || person == p.Known.First() { // that one is "" everywhere
		person = ""
	}
	if repo, _, _ := strings.Cut(step, " "); p.Rt != nil {
		if may, _, _ := p.Rt.RightAt(repo, runtime.Asker{Person: person}); !may.Has(rights.OrderWork) {
			return "", false
		}
	}
	return person, true
}

func (p StepPeople) WhoIs(person string, at time.Time) string { return p.Known.WhoIs(person, at) }

// What a person does with the steps that need a key (docs/adr/0059): they make and accept them, say yes or no, and see
// what became of them. An agent has none of these routes, only the tool agenity.step.

// StepWork is what the page asks of the main branch of a project.
type StepWork interface {
	FileOnMain(ctx context.Context, repo, name string) (text, commit string, err error)
}

func (s *Server) hasSteps(w http.ResponseWriter) bool {
	if s.Steps == nil {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "No step with a key can run here, because the checks after each push are switched off in this installation, and a step runs in a box as they do."})
	}
	return s.Steps != nil
}

func readStep(w http.ResponseWriter, r *http.Request, into any) bool {
	from := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10))
	from.DisallowUnknownFields()
	if err := from.Decode(into); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "This cannot be read: " + err.Error()})
		return false
	}
	return true
}

func stepError(w http.ResponseWriter, err error) {
	text := strings.TrimSuffix(err.Error(), ".") + "."
	writeJSON(w, http.StatusConflict, map[string]any{"error": strings.ToUpper(text[:1]) + text[1:]})
}

type stepKeyShown struct {
	ID    string   `json:"id"`
	Label string   `json:"label"`
	Used  []string `json:"used,omitempty"`
}

// stepsOf answers GET /api/v1/steps?repo=...: all of a project, what one can begin with, and whose keys there are.
func (s *Server) stepsOf(w http.ResponseWriter, r *http.Request) {
	if s.Steps == nil {
		writeJSON(w, http.StatusOK, map[string]any{"steps": []any{}, "proposals": []any{}, "runs": []any{}, "off": "No step with a key can run here, because the checks after each push are switched off in this installation."})
		return
	}
	repo := r.URL.Query().Get("repo")
	keys := []stepKeyShown{}
	if s.Vault != nil {
		for _, one := range s.Vault.ListByProvider(vault.StepKey) {
			if s.mayChange(r.Context(), one.ID) {
				keys = append(keys, stepKeyShown{one.ID, one.Label, s.Steps.UsesKey(one.ID)})
			}
		}
	}
	var mounted []string
	first := askedBy(r.Context()).first
	if s.MountedKeys != nil && first { // the installation is theirs
		mounted = s.MountedKeys()
	}
	is, clusters, sums := s.Steps.Show(r.Context(), repo), map[string]string{}, map[string]string{}
	for i, one := range is.Runs {
		is.Runs[i] = toldTo(s.who(r.Context()), one)
	}
	for _, step := range is.Steps {
		sums[step.Name] = step.Sum()
		if step.At != "" && s.Clusters != nil {
			clusters[step.At] = ClusterCalled(s.Clusters.Buildings, step.At)
		}
	}
	tools := []string{}
	for _, one := range s.rt.StepTools(repo) {
		if one.Off == "" {
			tools = append(tools, one.Name)
		}
	}
	writeJSON(w, http.StatusOK, struct {
		steps.Shown
		Me        string            `json:"me"`
		Keys      []stepKeyShown    `json:"keys"`
		Mounted   []string          `json:"mounted,omitempty"`
		Git       bool              `json:"git"` // they may give a step the sign-in at the Git server
		Tools     []string          `json:"tools"`
		Templates []steps.Template  `json:"templates"`
		Clusters  map[string]string `json:"clusters,omitempty"` // what those are called in which a step runs
		Sums      map[string]string `json:"sums"`               // of each step as it is shown here: a yes from now on is for that one
	}{is, s.who(r.Context()), keys, mounted, first, tools, steps.Templates(repo, s.rt.StepTemplates(repo)...), clusters, sums})
}

// stepAccept answers POST /api/v1/steps. Whoever sends it has read the program, and says yes to each run from then on.
func (s *Server) stepAccept(w http.ResponseWriter, r *http.Request) {
	var step steps.Step
	if !s.hasSteps(w) || !readStep(w, r, &step) {
		return
	}
	me := s.who(r.Context())
	if who, known := s.Steps.WhoAnswers(step.Repo, step.Name); known && who != me && !askedBy(r.Context()).first {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Somebody else has accepted the step of this name. Give yours another one."})
		return
	}
	for _, k := range step.Keys {
		switch {
		case k.From.Kind == steps.FromVault && !(s.Vault != nil && s.Vault.IsStepKey(k.From.ID) && s.mayChange(r.Context(), k.From.ID)):
			writeJSON(w, http.StatusConflict, map[string]any{"error": "The key for " + k.Name + " is not one of yours for steps."})
			return
		case k.From.Kind == steps.FromMounted && !askedBy(r.Context()).first:
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the person whose Agenity this is gives a step the keys of the installation."})
			return
		case k.From.Kind == steps.FromGit && !askedBy(r.Context()).first:
			writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the person whose Agenity this is gives a step its sign-in at the Git server. Choose a key of your own for " + k.Name + "."})
			return
		}
	}
	is, err := s.Steps.Accept(step, me)
	if err != nil {
		stepError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, is)
}

// myStep says whether whoever asks may change a step: who has accepted it, and the first person.
func (s *Server) myStep(w http.ResponseWriter, r *http.Request, repo, name string) bool {
	who, known := s.Steps.WhoAnswers(repo, name)
	if _, is := s.Steps.One(repo, name); is && !(known && who == s.who(r.Context())) && !askedBy(r.Context()).first {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "Only the person who has accepted this step can change it."})
		return false
	}
	return true
}

func (s *Server) stepDrop(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Repo, Name string
		Proposal   bool
	}
	if !s.hasSteps(w) || !readStep(w, r, &a) || !a.Proposal && !s.myStep(w, r, a.Repo, a.Name) {
		return
	}
	s.stepDid(w, s.Steps.Drop(a.Repo, a.Name, a.Proposal))
}

func (s *Server) stepAllow(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Repo, Name   string
		Never, Known bool
	}
	if !s.hasSteps(w) || !readStep(w, r, &a) || !s.myStep(w, r, a.Repo, a.Name) {
		return
	}
	if step, is := s.Steps.One(a.Repo, a.Name); !is || a.Never || s.lets(w, step, step.Starts, a.Known) {
		s.stepDid(w, s.Steps.Allow(a.Repo, a.Name, a.Never))
	}
}

func (s *Server) stepDid(w http.ResponseWriter, err error) {
	if err != nil {
		stepError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// stepKey answers POST /api/v1/steps/keys. The key goes into the vault, and no answer has it from then on.
func (s *Server) stepKey(w http.ResponseWriter, r *http.Request) {
	var a struct{ Repo, Label, Value string } // at the repository of the step they order work, see whose_project.go
	if !s.hasSteps(w) || !readStep(w, r, &a) {
		return
	}
	if a.Label = strings.TrimSpace(a.Label); a.Label == "" || len(a.Label) > 100 || s.Vault == nil {
		stepError(w, errors.New("give the key a name"))
		return
	}
	id, err := s.storesStepKey(r.Context(), "", a.Label, a.Value)
	if err != nil {
		stepError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "label": a.Label})
}

// storesStepKey keeps the key of a step: a new one, or another value for the one with this ID. It is not stored where an agent
// could read it, nor where it could not be covered in what the step prints.
func (s *Server) storesStepKey(ctx context.Context, id, label, value string) (string, error) {
	if err := steps.Fits([]byte(value)); err != nil {
		return "", err
	}
	over, err := s.rt.StaysAlone()
	if err != nil {
		return "", err
	}
	defer over()
	if id, err = s.stores(ctx, id, vault.StepKey, label, "", value); err != nil {
		return "", errors.New("the key could not be kept")
	}
	return id, nil
}

func (s *Server) stepFile(w http.ResponseWriter, r *http.Request) {
	if !s.hasSteps(w) {
		return
	}
	text, commit, err := s.StepWork.FileOnMain(r.Context(), r.URL.Query().Get("repo"), r.URL.Query().Get("file"))
	if err != nil {
		stepError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"text": text, "commit": commit})
}

// stepRun answers POST /api/v1/steps/run: a person runs a step themselves. That they press it is their yes.
func (s *Server) stepRun(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Repo, Name string
		Values     map[string]string
		Ticket     int
	}
	if !s.hasSteps(w) || !readStep(w, r, &a) {
		return
	}
	is, err := s.Steps.Ask(r.Context(), steps.Wish{Repo: a.Repo, Step: a.Name, Values: a.Values, Person: s.who(r.Context()), Ticket: a.Ticket})
	if err != nil {
		stepError(w, err)
		return
	}
	if is.Agent != "" { // an agent had asked for the same
		s.rt.TakesBack(steps.Follows+"/"+is.ID, "You have run it yourself.")
	}
	writeJSON(w, http.StatusCreated, is)
}

// stepRunOf answers GET /api/v1/steps/runs/{id}: the run, and the step that it is one of. What a person has to know before they
// say yes to it stands in their Inbox (steps.Approval).
func (s *Server) stepRunOf(w http.ResponseWriter, r *http.Request) {
	if !s.hasSteps(w) {
		return
	}
	is, there := s.Steps.RunOf(r.PathValue("id"))
	if !there {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "There is no such run."})
		return
	}
	step, _ := s.Steps.One(is.Repo, is.Step)
	me := s.who(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"run": toldTo(me, is), "step": step, "same": step.Sum() == is.Sum, "me": me})
}

// toldTo is a run as this person may read it. The reason is in the words of an agent, which can have read what is only for some:
// it was written for whoever was asked (StepAsks).
func toldTo(person string, r steps.Run) steps.Run {
	if r.Person != person {
		r.Why = ""
	}
	return r
}

// stepSays answers POST /api/v1/steps/runs/{id}/yes and stop. To one run a person says yes or no in their Inbox, as to every
// approval, and never here. This yes is the other one: from now on and within limits, to a run that waits there for them.
func (s *Server) stepSays(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Sum, Shown string // the step and the item as they have seen them
		From       *steps.Limits
	}
	if !s.hasSteps(w) || !readStep(w, r, &a) {
		return
	}
	id, me := r.PathValue("id"), s.who(r.Context())
	was, _ := s.Steps.RunOf(id)
	var is steps.Run
	var err error
	switch r.PathValue("what") {
	case "yes":
		is, err = s.saysFromNowOn(r.Context(), was, a.Sum, a.Shown, a.From)
	case "stop":
		if was.Person != me && !askedBy(r.Context()).first {
			err = errors.New("only the person who said yes can stop it")
		} else if err = s.Steps.Stop(id); err == nil {
			is, _ = s.Steps.RunOf(id)
		}
	default:
		http.NotFound(w, r)
		return
	}
	if err != nil {
		stepError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, toldTo(me, is))
}

func (s *Server) saysFromNowOn(ctx context.Context, r steps.Run, sum, shown string, limits *steps.Limits) (steps.Run, error) {
	item, known := s.oneFor(ctx, r.Asks)
	switch {
	case !known || steps.RunIn(item) != r.ID:
		return steps.Run{}, errors.New("this waits for no answer of yours")
	case limits == nil:
		return steps.Run{}, errors.New("a yes to this one run you say in your Inbox")
	case sum == "" || shown == "" || len(item.Choices) == 0:
		return steps.Run{}, errors.New("open it once more in your Inbox: this answer says too little")
	}
	list, now := s.rt.ForYou(), time.Now()
	switch _, took := list.Says(item.ID, foryou.Reply{Chose: item.Choices[:1], Text: "Yes from now on, within limits", Sign: shown}, now); took {
	case foryou.Counts:
	case foryou.Another:
		return steps.Run{}, errors.New("this has changed since you saw it. Look at it once more: nothing was done")
	default:
		return steps.Run{}, errors.New("this does not wait for an answer any more")
	}
	is, err := s.Steps.Yes(r.ID, sum, s.who(ctx), limits)
	list.Did(item.ID, err, now) // it waits again when that could not be
	if s.transcripts != nil {
		s.transcripts.notify(allTeams)
	}
	return is, err
}

// stepLog answers GET /api/v1/steps/runs/{id}/log: what it printed, without the keys. It is a value and never a page.
func (s *Server) stepLog(w http.ResponseWriter, r *http.Request) {
	if !s.hasSteps(w) {
		return
	}
	f, err := os.Open(s.Steps.LogFile(r.PathValue("id")))
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"log": ""})
		return
	}
	defer f.Close()
	text, _ := io.ReadAll(io.LimitReader(f, 4<<20))
	writeJSON(w, http.StatusOK, map[string]any{"log": strings.ToValidUTF8(string(text), "")})
}

// keepsStepKeys says why a key of the vault cannot go yet, "" when it can.
func (s *Server) keepsStepKeys(id string) string {
	if s.Steps == nil {
		return ""
	}
	if used := s.Steps.UsesKey(id); len(used) > 0 {
		slices.Sort(used)
		return "The steps " + strings.Join(used, ", ") + " use this key. Take them away first, or give them another one."
	}
	return ""
}
