package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
)

// A step is what needs a key. An agent asks for one by its name and never holds the key (docs/adr/0059).

func stepTool() map[string]any {
	text := map[string]any{"type": "string"}
	names := map[string]any{"type": "array", "items": text}
	return map[string]any{"name": "agenity.step", "description": "Do what needs a key (publish a release, put a version onto a server) without having the key. Call it with nothing: you get the steps of your project and the values to choose from. Then name and values (and ticket, why) asks for one: a person says yes, it runs where you are not, and you get a message with what it printed, so end your turn and do not wait. run (such as s-12) shows how one stands. If no step fits, propose one: name, does, file (its bash program on the main branch, which gets values and keys as variables), keys and hosts (names only). A person completes and accepts it. Never ask anybody for a key itself.", "inputSchema": map[string]any{
		"type": "object",
		"properties": map[string]any{
			"name": text, "values": map[string]any{"type": "object", "additionalProperties": text}, "ticket": map[string]any{"type": "integer"}, "why": text,
			"run": text, "propose": map[string]any{"type": "object", "properties": map[string]any{"name": text, "does": text, "file": text, "keys": names, "hosts": names}},
		},
	}}
}

func (s *Server) stepCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Name    string
		Values  map[string]any // a model writes 3 and not "3"
		Ticket  int
		Why     string
		Run     string
		Propose *struct {
			Name, Does, File string
			Keys, Hosts      []string
		}
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	_, slug, no := s.ticketsOf(w)
	if no != nil {
		return nil, no
	}
	if w.Name == "" { // a wish without an agent is one of the person
		return nil, &rpcErr{Code: -32000, Message: "nobody knows which agent asks for this"}
	}
	if s.Steps == nil {
		return nil, &rpcErr{Code: -32000, Message: "no step with a key can run in this installation. Tell the person what is needed, and do not look for a key"}
	}
	repo := runtime.RepoAddress(slug)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	switch {
	case a.Run != "":
		r, is := s.Steps.RunOf(a.Run)
		if !is || r.Repo != repo {
			return nil, &rpcErr{Code: -32000, Message: fmt.Sprintf("this project has no run %.40q", a.Run)}
		}
		return s.runFor(r), nil
	case a.Propose != nil:
		return s.proposesStep(ctx, repo, steps.Step{Repo: repo, Name: a.Propose.Name, Does: a.Propose.Does, Program: steps.Program{File: a.Propose.File}, Hosts: a.Propose.Hosts}, a.Propose.Keys, a.Why, w)
	case a.Name != "":
		values := map[string]string{}
		for name, is := range a.Values {
			switch is := is.(type) {
			case string:
				values[name] = is
			case float64:
				values[name] = strconv.FormatFloat(is, 'f', -1, 64)
			default:
				return nil, &rpcErr{Code: -32602, Message: "the value " + name + " is a text"}
			}
		}
		if a.Ticket < 0 {
			a.Ticket = 0
		}
		r, err := s.Steps.Ask(ctx, steps.Wish{Repo: repo, Step: a.Name, Values: values, Agent: w.Name, AgentID: s.rt.By(w.Name).ID, Ticket: a.Ticket, Why: a.Why})
		if err != nil {
			return nil, &rpcErr{Code: -32000, Message: strings.TrimSuffix(err.Error(), ".") + ". Nothing has run"}
		}
		return s.runFor(r), nil
	}
	return s.stepsFor(ctx, repo), nil
}

func (s *Server) runFor(r steps.Run) map[string]any {
	is := map[string]any{"run": r.ID, "step": r.Step, "with": r.With(), "state": r.State}
	switch r.State {
	case steps.Asked:
		is["next"] = "It waits for the yes of the person. You get a message when it is over. Go on with something else or end your turn, and do not ask again."
	case steps.Waits, steps.Makes, steps.Runs:
		is["next"] = "It may run. You get a message when it is over: end your turn, and do not wait."
	default:
		is["is"] = r.ForAgent(s.Steps.UndoneBy(r.Repo, r.Step))
	}
	return is
}

func (s *Server) stepsFor(ctx context.Context, repo string) map[string]any {
	all := s.Steps.Show(ctx, repo)
	some, runs := []map[string]any{}, []map[string]any{}
	for _, one := range all.Steps {
		if one.Never {
			continue
		}
		is := map[string]any{"name": one.Name, "does": one.Does, "values": map[string]string{}}
		for _, v := range one.Values {
			if v.Kind != steps.Commit {
				is["values"].(map[string]string)[v.Name] = v.Offers()
			}
		}
		if one.Undoes != "" {
			is["undoes"] = one.Undoes
		}
		switch one.Starts {
		case steps.ByEvery:
			is["who_asks"] = "every agent of the project"
		case steps.ByLead:
			is["who_asks"] = "only whoever leads the project"
		}
		some = append(some, is)
	}
	for _, r := range all.Runs[:min(len(all.Runs), 10)] {
		runs = append(runs, map[string]any{"run": r.ID, "step": r.Step, "with": r.With(), "state": r.State, "asked": r.Asked.Wall.Format(time.RFC3339)})
	}
	answer := map[string]any{"steps": some, "last_runs": runs}
	if all.Off != "" {
		answer["none_can_run"] = all.Off
	}
	if len(some) == 0 {
		answer["note"] = "This project has no step yet. Offer one with propose, or tell the person what is needed."
	}
	return answer
}

func (s *Server) proposesStep(ctx context.Context, repo string, step steps.Step, keys []string, why string, w who) (any, *rpcErr) {
	fail := func(err error) (any, *rpcErr) {
		return nil, &rpcErr{Code: -32000, Message: strings.TrimSuffix(err.Error(), ".") + ". Nothing was proposed"}
	}
	if step.Program.File == "" || s.StepFile == nil {
		return fail(fmt.Errorf("say with file which bash program of the main branch it is. Write it, let it be merged, and propose it then"))
	}
	var err error
	if step.Program.Text, step.Program.Commit, err = s.StepFile(ctx, repo, step.Program.File); err != nil {
		return fail(err)
	}
	for _, name := range slices.Compact(slices.Sorted(slices.Values(keys))) {
		step.Keys = append(step.Keys, steps.Key{Name: name})
	}
	if err := s.Steps.Propose(step, w.Name, why); err != nil {
		return fail(err)
	}
	return map[string]any{"did": "It stands on the Board of the project, under Pipeline, Steps with a key. The person reads the program, says where the keys come from, and accepts it. Until then nobody can ask for it. If your work waits for it, ask them with agenity.send_to_session (operator, question)."}, nil
}
