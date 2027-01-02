package mcpserver

import (
	"encoding/json"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// While the lead changes, one of the two starts agents and speaks with the person. A tool that is
// new is one of the lead alone until somebody writes it down as another.
func TestOnlyOneLeads(t *testing.T) {
	next, before := runtime.Standing{Takes: "lead"}, runtime.Standing{Led: "lead"}
	to := func(name string) json.RawMessage { b, _ := json.Marshal(map[string]string{"name": name}); return b }
	for tool := range rights {
		if onlyItself(tool) || tool == "report" {
			continue // no lead has them, see TestWhatAgenityItselfMayDo and TestWhatTheAgentOfARunMayDo
		}
		reads := false
		switch tool {
		case "spawn", "spawn_worker", "propose_plan", "plan_answered", "write_ticket", "epics", "prove", "step", "change_checks", "read_change", "merge", "sprint", "ask", "alert_human", "close_question", "stop_session", "pause", "hand_over", "note", "remember", "learn", "judge_lesson", "record_event",
			"assign", "create_team", "join_team", "leave_team", "grant_channel", "set_review_axis", "set_scorecard", "record_verdict", "project_ticket", "try", "propose_automation", "propose_connector", "use_tool", "artifact":
		default:
			reads = true
		}
		if may := notTheLead(tool, to("lead"), next) == ""; may != reads {
			t.Errorf("the next lead may use %s: %v", tool, may)
		}
		if may := notTheLead(tool, to("lead"), before) == ""; may != (tool == "get_task" || tool == "send_to_session" || tool == "said") {
			t.Errorf("the lead of before may use %s: %v", tool, may)
		}
		if why := notTheLead(tool, to("lead"), runtime.Standing{}); why != "" {
			t.Errorf("an agent in no shift: %s", why)
		}
	}
	for _, person := range []string{"operator", "human"} {
		if notTheLead("send_to_session", to(person), next) == "" || notTheLead("send_to_session", to(person), before) == "" {
			t.Errorf("one that does not lead writes to %s", person)
		}
	}
	if notTheLead("send_to_session", to("helper"), before) == "" {
		t.Error("the lead of before writes to a helper")
	}
}
