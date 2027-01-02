package mcpserver

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Models write the fields in other forms, and that breaks nothing.
func TestAFieldInAnotherForm(t *testing.T) {
	for in, want := range map[string]string{
		`{"choices": ["Blue", "Red"], "ticket": 12}`:                      "[Blue Red] 12",
		`{"choices": "Blue | Red", "ticket": "#12"}`:                      "[Blue Red] 12",
		`{"choices": "Blue\nRed\n", "ticket": "12"}`:                      "[Blue Red] 12",
		`{"choices": [{"label": "Blue", "x": 1}, {"text": "Red"}, null]}`: "[Blue Red] 0",
		`{"choices": [1, 2, 2]}`:                                          "[1 2] 0",
		`{"choices": "Blue", "ticket": "the first"}`:                      "[] 0",
		`{"choices": {"a": 1}, "ticket": {"a": "b"}}`:                     "[] 0",
		`{"choices": null, "ticket": null}`:                               "[] 0",
		`{"choices": "[\"Blue\", \"Red\"]"}`:                              "[Blue Red] 0",
	} {
		var a toPerson
		if err := json.Unmarshal([]byte(in), &a); err != nil || fmt.Sprint(a.Choices, a.Ticket) != want {
			t.Errorf("%s: %v %v %v, want %s", in, a.Choices, a.Ticket, err, want)
		}
	}
}

func TestFilesInAnotherForm(t *testing.T) {
	for in, want := range map[string]string{
		`["a.png", " b.png ", "a.png", ""]`: "[a.png b.png]",
		`"a.png"`:                           "[a.png]",
		`"a b.png\nc.png\n"`:                "[a b.png c.png]",
		`"[\"a.png\", \"b.png\"]"`:          "[a.png b.png]",
		`[{"path": "a.png"}, {"file": "b.png", "size": 3}, 7, null]`: "[a.png b.png]",
		`{"path": "a.png"}`: "[a.png]",
		`null`:              "[]",
	} {
		var a toPerson
		if err := json.Unmarshal([]byte(`{"files": `+in+`}`), &a); err != nil || fmt.Sprint(a.Files) != want {
			t.Errorf("%s: %q %v, want %s", in, a.Files, err, want)
		}
	}
}

func TestAQuestionSaysWhy(t *testing.T) {
	s, rt := newServerWithRuntime(t)
	isAsked(t, rt, limits.AgentsAsk, 1)
	asks := func(why string) (string, *rpcErr) {
		got, no := s.tellsPerson("qa", toPerson{Body: "Which bank account?", Kind: "question", Why: why})
		return fmt.Sprint(got), no
	}
	if _, no := asks(""); no == nil || !strings.Contains(no.Message, "Nothing was sent") || len(rt.Inbox()) != 0 {
		t.Errorf("a question without a reason: %+v, %+v", no, rt.Inbox())
	}
	// A model that never says it does not turn in a circle, and nothing is lost.
	if got, no := asks(""); no != nil || !strings.Contains(got, "calls the person") || len(rt.Inbox()) != 1 || len(rt.ForYou().Waiting(foryou.Question)) != 0 {
		t.Errorf("the second time: %s %+v", got, no)
	}
	if _, no := asks("Only they have it"); no != nil || len(rt.ForYou().Waiting(foryou.Question)) != 1 {
		t.Errorf("with a reason: %+v", no)
	}
	if got, no := asks("Only they have it"); no != nil || !strings.Contains(got, "waits for the person already") || len(rt.Inbox()) != 2 {
		t.Errorf("once more: %s %+v", got, no)
	}
}

// A message to the person has the kinds in its schema, and one to another agent needs none.
func TestTheToolNamesTheKinds(t *testing.T) {
	s, _ := newServerWithRuntime(t)
	for _, tool := range s.toolList() {
		name := tool["name"].(string)
		if name != "agenity.send_to_session" && name != "agenity.alert_human" {
			continue
		}
		schema := tool["inputSchema"].(map[string]any)
		b, _ := json.Marshal(schema["properties"].(map[string]any)["kind"])
		for _, kind := range foryou.Kinds {
			if !strings.Contains(string(b), `"`+string(kind)+`"`) {
				t.Errorf("%s does not name %s: %s", name, kind, b)
			}
		}
		if must := fmt.Sprint(schema["required"]); strings.Contains(must, "kind") != (name == "agenity.alert_human") {
			t.Errorf("%s requires %s", name, must)
		}
	}
	if s.toolCallDirect(nil, "close_question", json.RawMessage(`{"why":"found"}`), who{runtime.Caller{Name: "qa"}, false}).Error == nil {
		t.Error("nothing is open, and one is closed")
	}
}

// What a person has to know before a yes, how they answer, and by when: models write these in several forms too.
func TestWhatAnApprovalSays(t *testing.T) {
	for in, want := range map[string]facts{
		`{"facts": [{"name": "It reaches", "text": "41 customers"}, {"name": "The way back", "text": "none"}]}`: {{Name: "It reaches", Text: "41 customers"}, {Name: "The way back", Text: "none"}},
		`{"facts": {"It reaches": "41 customers", "Costs": 12}}`:                                                {{Name: "Costs", Text: "12"}, {Name: "It reaches", Text: "41 customers"}},
		`{"facts": "It reaches: 41 customers\nThere is no way back"}`:                                           {{Name: "It reaches", Text: "41 customers"}, {Text: "There is no way back"}},
		`{"facts": ["It reaches: 41 customers", "", 7]}`:                                                        {{Name: "It reaches", Text: "41 customers"}},
		// How a value is laid out is for Agenity to say: what stands in rows is exactly what a call sends.
		`{"facts": [{"name": "With", "text": "a boat", "warns": true, "rows": [{"name": "boat", "text": "Anna"}]}]}`: {{Name: "With", Text: "a boat"}},
		`{"facts": null}`: nil,
	} {
		var a toPerson
		if err := json.Unmarshal([]byte(in), &a); err != nil || len(a.Facts) != len(want) || len(want) > 0 && !reflect.DeepEqual(a.Facts, want) {
			t.Errorf("%s: %+v %v, want %+v", in, a.Facts, err, want)
		}
	}
	for in, want := range map[string]string{`{"number": 3}`: "3 ", `{"number": "3"}`: "3 ", `{"number": {"is": 3, "unit": "agents"}}`: "3 agents", `{"number": "many"}`: "none", `{}`: "none"} {
		var a toPerson
		got := "none"
		if err := json.Unmarshal([]byte(in), &a); err != nil {
			t.Fatal(err)
		} else if a.Number.Number != nil {
			got = fmt.Sprint(a.Number.Is, " ", a.Number.Unit)
		}
		if got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
	if at := day("2027-01-08"); at.Day() != 8 || at.Hour() != 23 || !day("soon").IsZero() {
		t.Errorf("a day: %v", at)
	}
}

// An approval says what it does before it is sent. Each time it is asked for it is another one: the yes from before counts for nothing.
func TestAnApprovalCountsOnce(t *testing.T) {
	s, rt := newServerWithRuntime(t)
	isAsked(t, rt, limits.AgentsAsk, 1)
	asks := func(reaches ...string) (map[string]any, *rpcErr) {
		a := toPerson{Title: "Send the invitation", Body: "The invitation goes to all customers.", Kind: "approval", Choices: choices{"Yes, send it", "No"}, Due: "2027-01-08"}
		for _, one := range reaches {
			a.Facts = append(a.Facts, foryou.Fact{Name: "It reaches", Text: one})
		}
		got, no := s.tellsPerson("qa", a)
		is, _ := got.(map[string]any)
		return is, no
	}
	if _, no := asks(); no == nil || !strings.Contains(no.Message, "Give facts") || len(rt.ForYou().Waiting(foryou.Approval)) != 0 {
		t.Fatalf("one that does not say what it does: %+v", no)
	}
	got, no := asks("41 customers")
	open := rt.ForYou().Waiting(foryou.Approval)
	if no != nil || len(open) != 1 || !strings.Contains(fmt.Sprint(got["note"]), "Do nothing of it before their yes") || open[0].Title != "Send the invitation" || open[0].Due.IsZero() {
		t.Fatalf("%+v %+v %+v", got, no, open)
	}
	if got, _ = asks("41 customers"); got["question"] != open[0].ID {
		t.Errorf("the same waits already, and there is %+v", got)
	}
	if got, _ = asks("4100 customers"); got["question"] == open[0].ID || len(rt.ForYou().Waiting(foryou.Approval)) != 2 {
		t.Errorf("another one is taken for the one that waits: %+v", got)
	}
	reply, err := open[0].Reply(foryou.Given{Choices: []string{"Yes, send it"}, Shown: open[0].Sign()})
	if is, took := rt.ForYou().Says(open[0].ID, reply, time.Now()); err != nil || took != foryou.Counts || !is.Agreed() {
		t.Fatal(is, took, err)
	}
	if got, _ = asks("41 customers"); got["answered"] != nil || got["question"] == open[0].ID {
		t.Errorf("a yes that was given counts a second time: %+v", got)
	}
}
