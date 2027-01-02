package e2e

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// What stands before the first word of work, by who wrote it (docs/adr/0093).
const (
	ofProgram = iota // its own instructions, and what it says about the computer and the day
	toolsOfProgram
	toolsOfAgenity
	textOfAgenity // what the agent is, its roles, how to work, skills, what the team has agreed on
	ofRepository  // the files with rules that the program reads by itself
	firstMessage
	lightParts
)

var lightNames = [lightParts]string{"the program's own instructions", "the program's own tools", "Agenity's tools", "Agenity's text", "files of the repository", "the first message"}

// reading is one request to the maker of a model, in characters. Of a tool all counts that is sent about it, of the rest the text.
type reading struct {
	parts [lightParts]int
	tools map[string]int // Agenity's, by name
	heads []counted      // Agenity's text, by heading
	later []counted      // what came after the first message: calls and answers
}

type counted struct {
	name  string
	chars int
}

func (r reading) all() (sum int) {
	for _, n := range r.parts {
		sum += n
	}
	for _, one := range r.later {
		sum += one.chars
	}
	return sum
}

var (
	oursAmong  = regexp.MustCompile(`(?:mcp__)?agenity_+(?:agenity_)?([a-z_]+)`)
	deferredBy = regexp.MustCompile(`(?m)^mcp__agenity__(\S+)\n`) // Claude Code names a tool first, and fetches what it takes when it is needed
	headOfText = regexp.MustCompile(`(?m)^(?:## |### skill: ).*$`)
	inScripts  = regexp.MustCompile("(?m)^#{2,3} .*$") // Codex offers the tools to a script, and describes all of them in one
	pageOfWork = regexp.MustCompile(`^(?:\[agenity-|Your ticket is #)`)
)

func chars(s string) int { return utf8.RuneCountInString(s) }

// readingOf takes a request apart, of any of the three APIs.
func readingOf(t *testing.T, body string) reading {
	t.Helper()
	type message struct {
		Type, Role string
		Content    json.RawMessage
		Tools      []struct{ Tools []json.RawMessage }
		ToolCalls  []struct {
			Function struct{ Name, Arguments string }
		} `json:"tool_calls"`
	}
	var q struct {
		Tools           []json.RawMessage
		System          []struct{ Text string }
		Messages, Input []message
	}
	if err := json.Unmarshal([]byte(body), &q); err != nil {
		t.Fatalf("%v: %.300s", err, body)
	}
	r := reading{tools: map[string]int{}}
	for _, tool := range q.Tools {
		r.tool(tool)
	}
	for _, one := range q.System {
		r.text(one.Text)
	}
	begun, calls := false, []string{}
	for _, m := range slices.Concat(q.Messages, q.Input) {
		for _, space := range m.Tools {
			for _, tool := range space.Tools {
				r.tool(tool)
			}
		}
		if begun && (m.Role == "assistant" || m.Role == "tool") {
			for _, call := range m.ToolCalls {
				calls = append(calls, strings.TrimPrefix(call.Function.Name, "agenity_agenity_"))
				r.later = append(r.later, counted{"call " + calls[len(calls)-1], chars(call.Function.Arguments)})
			}
			if text := textIn(m.Content); m.Role == "tool" && len(calls) > 0 {
				r.later = append(r.later, counted{"answer " + calls[len(calls)-1], chars(text)})
			} else if text != "" {
				r.later = append(r.later, counted{"words", chars(text)})
			}
			continue
		}
		for _, text := range textsIn(m.Content) {
			if m.Role == "user" && pageOfWork.MatchString(text) {
				r.parts[firstMessage] += chars(text)
				begun = true
				continue
			}
			r.text(text)
		}
	}
	return r
}

func textsIn(content json.RawMessage) (all []string) {
	var one string
	var parts []struct{ Text string }
	if json.Unmarshal(content, &one) == nil {
		return []string{one}
	}
	_ = json.Unmarshal(content, &parts) // what has no text is none
	for _, p := range parts {
		all = append(all, p.Text)
	}
	return all
}

// tool counts what is said about one tool, and for a script about all of them.
func (r *reading) tool(raw json.RawMessage) {
	var is struct {
		Name, Description string
		Function          struct{ Name string }
	}
	_ = json.Unmarshal(raw, &is)
	size := chars(string(raw))
	if found := oursAmong.FindStringSubmatch(is.Name + is.Function.Name); found != nil {
		r.tools[found[1]] += size
		r.parts[toolsOfAgenity] += size
		return
	}
	at := inScripts.FindAllStringIndex(is.Description, -1)
	for n, head := range at {
		end := len(is.Description)
		if n+1 < len(at) {
			end = at[n+1][0]
		}
		if found := oursAmong.FindStringSubmatch(is.Description[head[0]:head[1]]); found != nil {
			its := chars(is.Description[head[0]:end])
			r.tools[found[1]] += its
			r.parts[toolsOfAgenity] += its
			size -= its
		}
	}
	r.parts[toolsOfProgram] += size
}

// text counts a text that stands before the first message, in which Agenity's own can lie.
func (r *reading) text(s string) {
	for _, found := range deferredBy.FindAllStringSubmatch(s, -1) {
		name := strings.TrimPrefix(found[1], "agenity_")
		r.tools[name] += chars(found[0])
		r.parts[toolsOfAgenity] += chars(found[0])
	}
	s = deferredBy.ReplaceAllString(s, "")
	rule := strings.TrimSpace(aShopRule)
	r.parts[ofRepository] += strings.Count(s, rule) * chars(rule)
	s = strings.ReplaceAll(s, rule, "")
	if at := strings.Index(s, "# Agenity worker briefing"); at >= 0 {
		ours := s[at:]
		for _, end := range []string{"\n</INSTRUCTIONS>", "\n\n\nToday's date:"} {
			ours, _, _ = strings.Cut(ours, end)
		}
		s = s[:at] + s[at+len(ours):]
		r.parts[textOfAgenity] += chars(ours)
		heads := headOfText.FindAllStringIndex(ours, -1)
		r.heads = append(r.heads, counted{"who it is", chars(ours[:heads[0][0]])})
		for n, head := range heads {
			end := len(ours)
			if n+1 < len(heads) {
				end = heads[n+1][0]
			}
			r.heads = append(r.heads, counted{strings.TrimLeft(ours[head[0]:head[1]], "# "), chars(ours[head[0]:end])})
		}
	}
	r.parts[ofProgram] += chars(s)
}

// table is what the first requests have in them, a column for each agent.
func table(names []string, first map[string]reading) string {
	var b strings.Builder
	line := func(title string, of func(reading) int) {
		fmt.Fprintf(&b, "%-32s", title)
		for _, name := range names {
			fmt.Fprintf(&b, "%13d", of(first[name]))
		}
		b.WriteString("\n")
	}
	fmt.Fprintf(&b, "%-32s", "characters")
	for _, name := range names {
		fmt.Fprintf(&b, "%13s", name)
	}
	b.WriteString("\n")
	for part, title := range lightNames {
		line(title, func(r reading) int { return r.parts[part] })
	}
	line("all", reading.all)
	line("tokens, at 4 characters each", func(r reading) int { return r.all() / 4 })
	return b.String()
}

func listed(all []counted) string {
	var b strings.Builder
	for _, one := range all {
		fmt.Fprintf(&b, "%7d  %s\n", one.chars, one.name)
	}
	return b.String()
}

func byName(tools map[string]int) (all []counted) {
	for _, name := range slices.Sorted(maps.Keys(tools)) {
		all = append(all, counted{name, tools[name]})
	}
	slices.SortStableFunc(all, func(a, b counted) int { return b.chars - a.chars })
	return all
}
