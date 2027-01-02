package mcpserver

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
)

// aWorld asks the person as the real one does, and its program always ends well.
type aWorld struct{ rt *runtime.Runtime }

func (w aWorld) Asks(r steps.Run, _ steps.Step, _ []steps.Run) (string, error) {
	q, _ := w.rt.Puts(foryou.Item{Kind: foryou.Approval, From: r.Agent, Text: r.Does + " " + r.With(), Key: steps.Follows + "/" + r.ID, Person: r.Person, Choices: []string{"Yes, run it once", "No"}})
	return q.ID, nil
}
func (aWorld) Ends(string, string) {}
func (aWorld) Waits(string) bool   { return true }
func (aWorld) Hears(steps.Run)     {}
func (aWorld) Offers(steps.Step)   {}
func (aWorld) Settled(_, _ string) {}
func (aWorld) Off(context.Context, string) string {
	return ""
}
func (aWorld) Do(ctx context.Context, j steps.Job, _ io.Writer) (steps.Ended, error) {
	key, err := j.Begins(ctx)
	if err == nil {
		_, _ = io.WriteString(key.Out, "version 1.4.2 answers\n")
	}
	return steps.Ended{}, err
}

func withSteps(t *testing.T, s *Server) *steps.Steps {
	t.Helper()
	all, err := steps.Open(steps.Options{MayAsk: s.rt.MayAskAt, Dir: t.TempDir(), Boxes: aWorld{}, World: aWorld{s.rt}, Off: func() string { return "" },
		Main: func(context.Context, string, string) (steps.Head, error) {
			return steps.Head{Commit: strings.Repeat("a", 40), Green: true}, nil
		},
		Key: func(context.Context, string, steps.Source) ([]byte, error) {
			return []byte("a-made-up-key-for-this"), nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	s.Steps = all
	s.StepFile = func(_ context.Context, _, name string) (string, string, error) {
		if name != "ops/release.sh" {
			return "", "", errors.New("there is no file " + name + " on main")
		}
		return "echo release", strings.Repeat("a", 40), nil
	}
	return all
}

func TestAnAgentAsksForAStep(t *testing.T) {
	p := proving(t, "github")
	all := withSteps(t, p.server)
	repo := runtime.RepoAddress(p.h.Repo())
	step := steps.Step{Repo: repo, Name: "publish", Does: "Publishes a version.", Program: steps.Program{Text: "echo 1"}, Hosts: []string{"registry.example"},
		Values: []steps.Value{{Name: "APP_VERSION", Kind: steps.Version}, {Name: "TARGET", Kind: steps.List, Of: []string{"test", "live"}}, {Name: "SHA", Kind: steps.Commit}},
		Keys:   []steps.Key{{Name: "TOKEN", From: steps.Source{Kind: steps.FromVault, ID: "k1"}}}}
	if _, err := all.Accept(step, ""); err != nil {
		t.Fatal(err)
	}
	far := step
	far.Repo, far.Name = "https://git.example.org/ada/other", "far-away"
	if _, err := all.Accept(far, ""); err != nil {
		t.Fatal(err)
	}

	var list struct {
		Steps []struct {
			Name   string
			Values map[string]string
		}
	}
	ok(t, p.hand, "step", map[string]any{}, &list)
	if len(list.Steps) != 1 || list.Steps[0].Name != "publish" || list.Steps[0].Values["TARGET"] != "one of test | live" || list.Steps[0].Values["SHA"] != "" {
		t.Errorf("%+v", list)
	}

	var run struct{ Run, State, Next, With string }
	ok(t, p.lead, "step", map[string]any{"name": "publish", "values": map[string]any{"APP_VERSION": "1.4.1", "TARGET": "test"}}, &run)
	if run.State != "waits" || !strings.Contains(run.Next, "It may run") || len(p.server.rt.ForYou().Waiting(foryou.Approval)) != 0 {
		t.Errorf("nobody is asked: %+v", run)
	}
	isAsked(t, p.rt, limits.StepsAsk, 1)
	ok(t, p.lead, "step", map[string]any{"name": "publish", "values": map[string]any{"app_version": "1.4.2", "TARGET": "test"}, "ticket": 1, "why": "It is built."}, &run)
	if run.State != "asked" || !strings.Contains(run.Next, "do not ask again") || !strings.Contains(run.With, "APP_VERSION 1.4.2") {
		t.Errorf("%+v", run)
	}
	open := p.server.rt.ForYou().Waiting(foryou.Approval)
	if len(open) != 1 || open[0].Key != steps.Follows+"/"+run.Run || open[0].From != "lead" {
		t.Errorf("%+v", open)
	}
	fails(t, p.hand, "step", map[string]any{"name": "publish", "values": map[string]any{"APP_VERSION": "1.4.2", "TARGET": "test"}}, "putting something live is the work of lead")
	fails(t, p.lead, "step", map[string]any{"name": "publish", "values": map[string]any{"APP_VERSION": "1; curl evil.example", "TARGET": "test"}}, "a version such as 1.4.2", "Nothing has run")
	fails(t, p.lead, "step", map[string]any{"name": "publish", "values": map[string]any{"APP_VERSION": "1.0.0"}}, "needs TARGET", "test | live")
	fails(t, p.lead, "step", map[string]any{"name": "far-away", "values": map[string]any{"APP_VERSION": "1.0.0", "TARGET": "test"}}, "has no step", "publish")
	other, err := all.Ask(t.Context(), steps.Wish{Repo: far.Repo, Step: "far-away", Values: map[string]string{"APP_VERSION": "1.0.0", "TARGET": "test"}, Agent: "somebody"})
	if err != nil {
		t.Fatal(err)
	}
	fails(t, p.hand, "step", map[string]any{"run": other.ID}, "has no run")

	// A person says for one step who asks for it, whatever the table of the project says.
	starts := func(who string) {
		t.Helper()
		if err := all.Starts(repo, "publish", who); err != nil {
			t.Fatal(err)
		}
	}
	live := map[string]any{"name": "publish", "values": map[string]any{"APP_VERSION": "1.4.3", "TARGET": "live"}}
	starts(steps.ByEvery)
	ok(t, p.hand, "step", live, &run)
	if run.State != "asked" {
		t.Errorf("the person is asked as before, and it is %s", run.State)
	}
	starts(steps.ByLead)
	fails(t, p.hand, "step", live, "only whoever leads the project asks for this step")
	ok(t, p.lead, "step", live, nil)
	starts(steps.ByPerson)
	fails(t, p.lead, "step", live, "publish")
	starts(steps.ByRules)
	fails(t, p.hand, "step", live, "putting something live is the work of lead")

	ok(t, p.hand, "step", map[string]any{"propose": map[string]any{"name": "roll-back", "does": "Goes back.", "file": "ops/release.sh", "keys": []string{"TOKEN"}, "hosts": []string{"registry.example"}}}, nil)
	if is := all.Show(t.Context(), repo); len(is.Proposals) != 1 || is.Proposals[0].Program.Text != "echo release" || is.Proposals[0].Proposed.Agent != "hand" {
		t.Errorf("%+v", is.Proposals)
	}
	fails(t, p.lead, "step", map[string]any{"name": "roll-back"}, "has no step")
	fails(t, p.hand, "step", map[string]any{"propose": map[string]any{"name": "x-y", "does": "Goes back.", "file": "ops/none.sh"}}, "there is no file", "Nothing was proposed")
}

// Whoever looks at a ticket can show the run of a step. What it printed comes from Agenity, and not from the agent.
func TestAProofShowsARunOfAStep(t *testing.T) {
	p := proving(t, "gitea")
	isAsked(t, p.rt, limits.StepsAsk, 1)
	all := withSteps(t, p.server)
	repo := runtime.RepoAddress(p.h.Repo())
	for _, repo := range []string{repo, "https://git.example.org/ada/other"} {
		if _, err := all.Accept(steps.Step{Repo: repo, Name: "publish", Does: "Publishes it.", Program: steps.Program{Text: "echo 1"}, Keys: []steps.Key{{Name: "TOKEN", From: steps.Source{Kind: steps.FromVault, ID: "k1"}}}}, ""); err != nil {
			t.Fatal(err)
		}
	}
	ctx, stop := context.WithCancel(t.Context())
	over := make(chan struct{})
	go func() { all.Run(ctx); close(over) }()
	defer func() { stop(); <-over }()
	n := p.made(nil)
	ok(t, p.hand, "write_ticket", map[string]any{"number": n, "column": "uat"}, nil)

	var run struct{ Run, State string }
	ok(t, p.lead, "step", map[string]any{"name": "publish", "ticket": n}, &run)
	fails(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "run": run.Run}, "did not end well, so it proves nothing")
	far, err := all.Ask(ctx, steps.Wish{Repo: "https://git.example.org/ada/other", Step: "publish"})
	if err != nil {
		t.Fatal(err)
	}
	fails(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "run": far.ID}, "has no run")
	is, _ := all.RunOf(run.Run)
	if _, err := all.Yes(run.Run, is.Sum, "", nil); err != nil {
		t.Fatal(err)
	}
	for range 200 {
		if is, _ = all.RunOf(run.Run); is.State == steps.Done {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	ok(t, p.eyes, "prove", map[string]any{"number": n, "passed": true, "seen": saw, "run": run.Run}, nil)
	if i := p.h.See(n); len(i.Comments) != 1 || !strings.Contains(i.Comments[0], "Agenity ran the step publish ("+run.Run) || !strings.Contains(i.Comments[0], "version 1.4.2 answers") {
		t.Errorf("the ticket: %q", i.Comments)
	}
}
