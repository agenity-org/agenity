package mcpserver

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/foryou"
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
