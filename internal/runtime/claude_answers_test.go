package runtime

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// claudeFile makes lines as Claude Code 2.1.357 writes them into the file of a conversation. The model's messages m1, m2 … are its own; the
// ones of people are those that begin with p, and with q when they ask something.
type claudeFile struct {
	n    int
	at   time.Time
	file strings.Builder
}

func (c *claudeFile) line(v map[string]any) {
	if c.at.IsZero() {
		c.at = time.Now()
	}
	c.n++
	v["uuid"], v["timestamp"] = fmt.Sprintf("u%d", c.n), c.at.Add(time.Duration(c.n)*time.Millisecond).UTC().Format("2006-01-02T15:04:05.000Z")
	if v["isSidechain"] == nil {
		v["isSidechain"] = false
	}
	b, _ := json.Marshal(v)
	c.file.Write(append(b, '\n'))
}

// does writes what a line of a test says:
//
//	says <message>: words    called <message>: tool {input}    ran    hears: text    queued: text    ended    helper: words    summary: text    meta: text
func (c *claudeFile) does(line string) {
	what, rest, _ := strings.Cut(line, ": ")
	kind, of, _ := strings.Cut(what, " ")
	model := func(id string, part map[string]any) map[string]any {
		return map[string]any{"type": "assistant", "message": map[string]any{"id": id, "role": "assistant", "model": "claude-opus-5-6", "content": []any{part}, "usage": map[string]any{"input_tokens": 10}}}
	}
	switch kind {
	case "says":
		c.line(model(of, map[string]any{"type": "text", "text": rest}))
	case "called":
		tool, in, _ := strings.Cut(rest, " ")
		var input map[string]any
		_ = json.Unmarshal([]byte(in), &input)
		c.line(model(of, map[string]any{"type": "tool_use", "id": "call-" + of, "name": tool, "input": input}))
	case "reads":
		c.line(model("get-"+rest, map[string]any{"type": "tool_use", "id": "call-get-" + rest, "name": "mcp__agenity__agenity_get_task", "input": map[string]any{"taskID": rest}}))
		c.does("ran")
	case "tells":
		c.line(model("tell"+of, map[string]any{"type": "tool_use", "id": "call-tell", "name": "mcp__agenity__agenity_send_to_session", "input": map[string]any{"name": of, "body": rest}}))
		c.does("ran")
	case "through": // the same with the tool behind which the seldom ones stand
		c.line(model("tell"+of, map[string]any{"type": "tool_use", "id": "call-tell", "name": "mcp__agenity__agenity_more_tools", "input": map[string]any{"tool": "agenity.send_to_session", "arguments": map[string]any{"name": of, "body": rest}}}))
		c.does("ran")
	case "ran":
		c.line(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "tool_result", "tool_use_id": "x", "content": "says one: assistant"}}}})
	case "hears":
		c.line(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": rest}})
	case "esc":
		c.line(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": []any{map[string]any{"type": "text", "text": "[Request interrupted by user]"}}}})
	case "queued":
		c.line(map[string]any{"type": "attachment", "attachment": map[string]any{"type": "queued_command", "prompt": rest}})
	case "ended":
		c.line(map[string]any{"type": "system", "subtype": "stop_hook_summary"})
		c.line(map[string]any{"type": "system", "subtype": "turn_duration", "durationMs": 1})
	case "helper":
		one := model("h", map[string]any{"type": "text", "text": rest})
		one["isSidechain"] = true
		c.line(one)
	case "summary":
		c.line(map[string]any{"type": "user", "isCompactSummary": true, "message": map[string]any{"role": "user", "content": rest}})
	case "meta":
		c.line(map[string]any{"type": "user", "isMeta": true, "message": map[string]any{"role": "user", "content": rest}})
	default:
		panic(line)
	}
}

const aKnock = "[agenity-knock taskID=x from=operator]"

// Whom an answer of a Claude Code is for, and which of its words are one.
func TestWhatAClaudeCodeHasSaidToItsEnd(t *testing.T) {
	done := "hears: <task-notification>\n<task-id>a1</task-id>\n<tool-use-id>call-m1</tool-use-id>\n<status>completed</status>"
	bash := func(m string) string { return "called " + m + `: Bash {"command":"make"}` }
	for _, c := range []struct {
		what  string
		lines []string // "stop: words" is the hook
		want  string
	}{
		{"an answer, and it goes on with the work", []string{"hears: " + aKnock, "reads: p1", "says m1: It is 42. I go on.", bash("m1"), "ran", "says m2: The page is done.", "stop: The page is done.", "ended"},
			"It is 42. I go on. for p1, goes on|The page is done. for p1"},
		{"a second person asks while it works", []string{"reads: p1", "says m1: Let me look.", bash("m1"), "queued: " + aKnock, "ran", "says m2: Let me read it.", "reads: p2", "says m3: Two is 43.", bash("m3"), "ran", "says m4: All done.", "stop: All done."},
			"Two is 43. for p1 p2, goes on|All done. for p1 p2"},
		{"the answer to the first one stands beside the reading of the second message", []string{"reads: p1", bash("m1"), "ran", "queued: " + aKnock, "says m2: One is 42.", "reads: p2", "says m3: Two is 43.", "stop: Two is 43."},
			"One is 42. for p1, goes on|Two is 43. for p1 p2"},
		{"small sentences of the work", []string{"reads: p1", "says m1: Let me look at the file first.", bash("m1"), "ran", "says m2: One test is red, so I fix it.", bash("m2"), "ran", "says m3: Now the commit:", bash("m3"), "ran", "says m4: It is blue.", "stop: It is blue."},
			"It is blue. for p1"},
		{"who asks something has the answer that needed a look", []string{"reads: q1", "says m1: Let me look.", bash("m1"), "ran", "says m2: It is 8080. Back to the tests.", bash("m2"), "ran", "says m3: One test is red, so I fix it.", bash("m3"), "ran", "says m4: All green.", "stop: All green."},
			"It is 8080. Back to the tests. for q1, goes on|All green. for q1"},
		{"nobody waits", []string{"hears: go on", "says m1: It is 42.", bash("m1"), "ran", "says m2: Done.", "stop: Done."}, "Done."},
		{"another agent has written, and a person waits for something else", []string{"reads: p1", bash("m1"), "ran", "reads: other", "says m2: That is fine.", bash("m2"), "ran", "says m3: Done.", "stop: Done."}, "Done. for p1"},
		{"it has told them with a tool", []string{"reads: p1", "says m1: I answer.", "tells operator: It is 42.", "says m2: I have told them.", bash("m2"), "ran", "says m3: They know it.", "stop: They know it."}, "They know it."},
		{"or through the door to all tools", []string{"reads: p1", "through operator: It is 42.", "says m2: They know it.", "stop: They know it."}, "They know it."},
		{"and another agent is not them", []string{"reads: p1", "tells bob: Is it 42?", "says m2: Bob knows it.", "stop: Bob knows it."}, "Bob knows it. for p1"},
		{"a helper works, and says more later", []string{"reads: p1", `called m1: Agent {"prompt":"look"}`, "ran", "says m2: It is 42, and a helper looks.", "stop: It is 42, and a helper looks.", "ended", "reads: p2", "helper: It is 44.", "says m3: Two.", "stop: Two.", "ended",
			done, "says m4: It has found 43.", "stop: It has found 43."},
			"It is 42, and a helper looks. for p1|Two. for p2|It has found 43. for p1"},
		{"Esc", []string{"reads: p1", "says m1: It is", "esc", "reads: p2", "says m2: Both.", "stop: Both."}, "It is\n\n[It was stopped here.] for p1, goes on|Both. for p1 p2"},
		{"Esc while a tool runs", []string{"reads: p1", "says m1: Let me look.", bash("m1"), "esc"}, ""},
		{"nobody has heard the hook", []string{"reads: p1", "says m1: It is 42.", "ended"}, "It is 42. for p1"},
		{"the file is late", []string{"reads: p1", "stop: It is 42.", "says m1: It is 42.", "ended", "reads: p2", "says m2: It is 42.", "stop: It is 42."}, "It is 42. for p1|It is 42. for p2"},
		{"the hook has no words", []string{"reads: p1", "says m1: Let me look.", bash("m1"), "ran", "says m2: It is 42.", bash("m2"), "ran", "stop: "}, "It is 42. for p1"},
		{"or only a remark was there", []string{"reads: p1", "says m1: Let me look.", bash("m1"), "ran", "stop: "}, " for p1"},
		{"a line of Claude Code itself in between", []string{"reads: p1", "says m1: Let me look.", "meta: a reminder", bash("m1"), "ran", "says m2: It is 42.", "stop: It is 42."}, "It is 42. for p1"},
		{"the conversation was made shorter", []string{"reads: p1", bash("m1"), "ran", "summary: " + aKnock + " It is 41.", "hears: <local-command-stdout>Compacted</local-command-stdout>", "says m2: It is 42.", "stop: It is 42."}, "It is 42. for p1"},
		{"two parts of one message", []string{"reads: p1", "says m1: It is 42.", "says m1: And 43.", "stop: It is 42.\n\nAnd 43."}, "It is 42.\n\nAnd 43. for p1"},
	} {
		var f claudeFile
		talk := claudeTalk{fromPerson: func(id string) (bool, bool) { return id[0] == 'p' || id[0] == 'q', id[0] == 'q' }}
		var got []string
		says := func(s Said) {
			if len(s.To) > 0 {
				s.Text += " for " + strings.Join(s.To, " ")
			}
			if s.GoesOn {
				s.Text += ", goes on"
			}
			if s.Text != "" {
				got = append(got, s.Text)
			}
		}
		for _, l := range c.lines {
			if words, is := strings.CutPrefix(l, "stop: "); is {
				says(talk.lastWords(words))
				continue
			}
			f.file.Reset()
			f.does(l)
			for line := range strings.Lines(f.file.String()) {
				for _, s := range talk.reads([]byte(line)) {
					if s.ID == "" {
						t.Errorf("RED: %s: %q has no ID", c.what, s.Text)
					}
					says(s.Said)
				}
			}
		}
		if is := strings.Join(got, "|"); is != c.want {
			t.Errorf("RED: %s:\n it says %q\n and not %q", c.what, is, c.want)
		}
	}
}
