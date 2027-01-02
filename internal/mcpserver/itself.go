package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/runtime"
)

// The tools of Agenity itself (internal/runtime/itself.go). It has these and no others, and nobody
// else has them: it speaks with the person and with the leads, and does no work.

// Above is what they do. The daemon has it, see SetItself.
type Above interface {
	// Projects are all projects, with who works on them and what each lead told the person last.
	Projects(ctx context.Context) (any, error)
	// PassOn gives an agent a message: that of the person, with what they said about it, or of the
	// agent that wrote to Agenity. answers are the questions that it answers, as in Answers, which ends them after it.
	PassOn(ctx context.Context, to, text string, quote *string, answers *[]string, now bool) (any, error)
	// NewProject starts a lead on a new repository, or on the one that is named.
	NewProject(ctx context.Context, wanted runtime.NewProject) (any, error)
	// Connect opens the chat with this agent on the page of the person.
	Connect(ctx context.Context, agent string) (any, error)
	// Answers ends the questions of an agent that the message of the person has answered. ids is nil
	// when the model has forgotten to say it, and empty when it answers none.
	Answers(to string, ids *[]string, words string)
}

// SetItself says who does what Agenity itself asks for.
func (s *Server) SetItself(a Above) { s.above = a }

func words(of map[string]string, must ...string) map[string]any {
	all := map[string]any{}
	for name, what := range of {
		all[name] = map[string]any{"type": "string", "description": what}
	}
	return map[string]any{"type": "object", "required": must, "properties": all}
}

// withNow adds what is no text.
func withNow(schema map[string]any) map[string]any {
	schema["properties"].(map[string]any)["answers"] = map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "the ids of the questions under waits_for_the_person that the person has answered with this. An empty list when it answers none"}
	schema["properties"].(map[string]any)["now"] = map[string]any{"type": "boolean", "description": "true only when the person wants the agent to stop, or to do something else than it does at this moment: then it does not wait for the end of the step"}
	return schema
}

// withSecond adds the one thing that only the words of a person can open.
func withSecond(schema map[string]any) map[string]any {
	schema["properties"].(map[string]any)["second"] = map[string]any{"type": "boolean", "description": "true only when the person knows that a project works on this already, and has said that they want a second one beside it, with a lead of its own"}
	return schema
}

// itsQuote is what it is told about the words of the person that go along.
const itsQuote = "the sentences of the person that belong to this, word for word as they said them, and none about something else or to somebody beside them. When you are not sure of one, leave it out. Of a text of several lines the first line is enough: all of it goes along then. Empty when there is none"

func itsTools() []map[string]any {
	return []map[string]any{
		{"name": "agenity.projects", "description": "All projects at this moment: the goal, who works on it and for which roles, how far it is, and what the lead told the person last. A message of the person can bring the same in short, in its last line. Look here for what that does not say, and always when there is no such line.", "inputSchema": words(nil)},
		{"name": "agenity.pass_on", "description": "Give an agent a message. An agent in the middle of a step gets it when the step ends.", "inputSchema": withNow(words(map[string]string{
			"to":    "the name of the agent as agenity.projects gives it; the lead, unless the person named somebody else",
			"text":  "what is wanted, in short and complete sentences, without anything that nobody said. It has to be enough without the quote",
			"quote": itsQuote + ", or when an agent has written to you",
		}, "to", "text", "quote"))},
		{"name": "agenity.new_project", "description": "Begin a new project: it gets a repository on the person's Git account and a lead, who starts with the goal at once. Only when the person asked for it. More work for a project that is there goes to its lead with agenity.pass_on.", "inputSchema": withSecond(words(map[string]string{
			"name":       "short, in lower case, with hyphens and without spaces",
			"goal":       "what the person wants, as they said it",
			"quote":      itsQuote,
			"repository": "only when the person named one that exists: owner/name",
			"git":        "only when the person named the Git server on which the code has to lie, by its host, such as git.example.com. For Agenity's own one: agenity",
		}, "name", "goal", "quote"))},
		{"name": "agenity.connect", "description": "Open the person's own chat with an agent on their page. Only when they want to speak with it themselves.", "inputSchema": words(map[string]string{"agent": "the name of the agent"}, "agent")},
	}
}

// onlyItself says whether the tool is one of those.
func onlyItself(tool string) bool {
	switch tool {
	case "projects", "pass_on", "new_project", "connect":
		return true
	}
	return false
}

// notItsTool is why somebody may not use a tool because of what Agenity itself is, "" when they may.
func notItsTool(tool string, w who, me runtime.Standing) string {
	itself := w.agent && me.Itself()
	switch {
	case w.agent && me.Sits() && tool != "said" && !slices.Contains(me.Tools(), tool):
		if len(me.Tools()) > 0 {
			return "you have only the tools " + strings.Join(me.Tools(), ", ") + " here"
		}
		return "you have no tools here. Answer in words"
	case onlyItself(tool) && !itself, tool == "report" && !itself && !(w.agent && me.Sits()):
		return "unknown tool: " + tool
	case itself && !onlyItself(tool) && tool != "said":
		return "Agenity itself has only the tools projects, pass_on, new_project and connect"
	}
	return ""
}

// itselfDoes runs one of them.
func (s *Server) itselfDoes(tool string, args json.RawMessage) (any, *rpcErr) {
	if s.above == nil {
		return nil, &rpcErr{Code: -32000, Message: "this is not possible here"}
	}
	var a struct {
		To, Text, Name, Goal, Repository, Git, Agent string
		Quote                                        *string // nil when the model has forgotten it
		Now, Second                                  bool
		Answers                                      *[]string // nil in the same way
	}
	if err := json.Unmarshal(args, &a); err != nil && len(args) > 0 {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	var out any
	var err error
	ctx, clean := context.Background(), strings.TrimSpace
	switch tool {
	case "projects":
		out, err = s.above.Projects(ctx)
	case "pass_on":
		to, said := strings.TrimPrefix(clean(a.To), "@"), clean(a.Text)
		if out, err = s.above.PassOn(ctx, to, said, a.Quote, a.Answers, a.Now); err == nil {
			if a.Quote != nil {
				said = cmp.Or(clean(*a.Quote), said)
			}
			s.above.Answers(to, a.Answers, said)
		}
	case "new_project":
		out, err = s.above.NewProject(ctx, runtime.NewProject{Name: clean(a.Name), Goal: clean(a.Goal), Quote: a.Quote, Repository: clean(a.Repository), Git: clean(a.Git), Second: a.Second})
	case "connect":
		out, err = s.above.Connect(ctx, strings.TrimPrefix(clean(a.Agent), "@"))
	}
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	return out, nil
}
