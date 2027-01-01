package runtimehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/automations"
)

// quick is an agent that says at once what the test wants, or waits until it is stopped.
type quick struct{ waits bool }

type quickOne struct {
	quick
	j automations.Job
}

func (q quick) Begin(_ context.Context, j automations.Job) (automations.Worker, error) {
	return quickOne{q, j}, nil
}
func (q quickOne) On() string             { return "Claude Code with a model" }
func (q quickOne) Used() (int64, float64) { return 1500, 0 }
func (q quickOne) End()                   {}
func (q quickOne) Ask(ctx context.Context, _ string) (string, error) {
	if q.waits {
		<-ctx.Done()
		return "", ctx.Err()
	}
	q.j.Did("tickets")
	return "", q.j.Report(automations.Result{Kind: automations.Nothing, Text: "All is well."})
}

type answersAll struct {
	Automations []seenAutomation `json:"automations"`
	Choices     struct {
		Models []json.RawMessage  `json:"models"`
		Events []json.RawMessage  `json:"events"`
		May    []automations.Kind `json:"may"`
		Limits automations.Limits `json:"limits"`
	} `json:"choices"`
}

// bothInTheCrew are Ada, who began the project, and Grace, who orders work in it.
func bothInTheCrew(t *testing.T) *twoPeople {
	t.Helper()
	h := theTwo(t, "link")
	in := filepath.Join(h.repos, "a")
	h.talkers.git(in, "init", "-q")
	h.talkers.git(in, "remote", "add", "origin", "https://git.example.org/crew/shop.git")
	h.starts("", "crew", "ann", map[string]any{"roles": []string{"tech-lead"}})
	h.asksToLet(h.ada(), "crew", map[string]string{"who": h.graceID, "may": "orders"}, 200)
	return h
}

// All that a page does with automations, each with one call, and what somebody else may do with them.
func TestAutomationsOverHTTP(t *testing.T) {
	h := bothInTheCrew(t)
	engine := func(q quick) {
		e, err := automations.New(t.Context(), automations.Options{Store: h.store.Automations(), Here: q})
		if err != nil {
			t.Fatal(err)
		}
		h.person.Automations = e
	}
	engine(quick{})
	const at, wanted = "/api/v1/automations", `{"project": "https://git.example.org/crew/shop.git", "name": "Morning look", "does": "Look.", "when": {"clock": {"at": "08:00"}, "zone": "Asia/Muscat"}, "may": ["lead"], "active": true}`
	var one seenAutomation
	do := func(token, method, path, body string, code int) {
		t.Helper()
		one = seenAutomation{}
		answer(t, h.person, token, method, path, body, code, &one)
	}
	do(h.grace(), "POST", at, wanted, 200)
	id := one.ID
	if !one.Active || one.Owner != h.graceID || one.OwnerName != "Grace" || !one.Mine || one.Next.IsZero() || one.Project != "https://git.example.org/crew/shop" || one.Starts != "every day at 08:00" || one.Limits != automations.Usual(nil) {
		t.Errorf("it is %+v", one)
	}
	for _, wrong := range []string{strings.Replace(wanted, "08:00", "8 o'clock", 1), strings.Replace(wanted, `"does"`, `"do"`, 1), "{"} {
		var no struct{ Error string }
		if answer(t, h.person, h.grace(), "POST", at, wrong, 400, &no); no.Error == "" {
			t.Errorf("nobody says what is wrong with %s", wrong)
		}
	}

	// Ada sees it, stops it and switches it off. What runs on Grace's subscription she does not start.
	var all answersAll
	answer(t, h.person, h.ada(), "GET", at+"?repo=https://git.example.org/crew/shop", "", 200, &all)
	if len(all.Automations) != 1 || all.Automations[0].Mine || len(all.Choices.Events) != len(automations.Events) || len(all.Choices.May) != 4 || all.Choices.Limits != automations.Usual(nil) {
		t.Errorf("Ada sees %+v", all)
	}
	// A project of which nobody has ever said whose it is would be Ada's, who is the first person. Others learn nothing of it.
	if answer(t, h.person, h.ada(), "GET", at+"?team=nobody", "", 200, &all); len(all.Automations) != 0 {
		t.Errorf("a project that there is not has %+v", all)
	}
	answer(t, h.person, h.grace(), "GET", at+"?team=nobody", "", 404, nil)
	for _, path := range []string{"/run", "/on"} {
		do(h.ada(), "POST", at+"/"+id+path, "", 403)
	}
	do(h.ada(), "PUT", at+"/"+id, wanted, 403)

	h.person.Automations.Once(t.Context())
	do(h.grace(), "POST", at+"/"+id+"/run", "", 200)
	if len(one.Runs) != 1 || one.Runs[0].State != automations.Waits {
		t.Errorf("after run now it has %+v", one.Runs)
	}
	h.person.Automations.Once(t.Context())
	eventually(t, "it has said its result", func() bool { do(h.ada(), "GET", at+"/"+id, "", 200); return one.Last.State == automations.Said })
	h.person.Automations.Once(t.Context())
	if do(h.ada(), "GET", at+"/"+id, "", 200); one.Last.State != automations.Done || one.Last.Says != "All is well." || one.Today.Tokens != 1500 || len(one.Last.Steps) != 1 {
		t.Errorf("it has said %+v", one.Last)
	}

	engine(quick{waits: true})
	do(h.grace(), "POST", at+"/"+id+"/run", "", 200)
	h.person.Automations.Once(t.Context())
	run := one.Runs[0].ID
	do(h.ada(), "POST", at+"/"+id+"/runs/"+run+"/stop", "", 200)
	eventually(t, "it is stopped", func() bool { do(h.ada(), "GET", at+"/"+id, "", 200); return one.Last.State == automations.Stopped })
	if do(h.ada(), "POST", at+"/"+id+"/off", "", 200); one.Active {
		t.Error("it is on")
	}
	if do(h.grace(), "PUT", at+"/"+id, strings.Replace(wanted, "Morning look", "Evening look", 1), 200); one.Name != "Evening look" || one.Active {
		t.Errorf("changed it is %+v", one.Automation)
	}
	if do(h.grace(), "POST", at+"/"+id+"/on", "", 200); !one.Active {
		t.Error("it is off")
	}
	answer(t, h.person, h.grace(), "DELETE", at+"/"+id, "", 200, nil)
	answer(t, h.person, h.grace(), "GET", at+"/"+id, "", 404, nil)
	h.person.Automations = nil
	answer(t, h.person, h.grace(), "GET", at, "", 409, nil)
}

// The answer that the tests of the page stand on has the form of a real one.
func TestTheStandInAnswerIsAsTheRealOne(t *testing.T) {
	b, err := os.ReadFile("../../web/tests/automations.json")
	if err != nil {
		t.Fatal(err)
	}
	var all answersAll
	from := json.NewDecoder(bytes.NewReader(b))
	from.DisallowUnknownFields()
	if err := from.Decode(&all); err != nil {
		t.Fatal(err)
	}
	states := map[automations.State]bool{}
	for _, a := range all.Automations {
		if a.ID == "" || a.Name == "" || a.Starts == "" || a.Does == "" || a.Limits.Minutes == 0 {
			t.Errorf("half an automation: %+v", a)
		}
		for _, r := range a.Runs {
			states[r.State] = true
		}
	}
	if len(all.Automations) < 4 || len(states) != 7 || len(all.Choices.Models) == 0 {
		t.Errorf("%d automations, and runs in the states %v", len(all.Automations), states)
	}
}
