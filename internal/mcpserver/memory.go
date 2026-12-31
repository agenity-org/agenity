package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/runtime"
)

// What the project of an agent knows (docs/adr/0036): decisions, texts, commits, tickets and pull
// requests, found in words and opened at their place. The project is the one that the agent works
// in. The daemon knows it from the credential of the agent, so no argument names another one.

const mostOpened = 20000 // characters of one source

// Hits of one answer. Each costs an agent tokens in every turn that follows.
const (
	usualHits = 5
	mostHits  = 10
)

var memoryKinds = []string{memory.Decision, memory.Lesson, memory.Rule, memory.Text, memory.Ticket, memory.Change, memory.Commit}

func memoryTools() []map[string]any {
	text := map[string]any{"type": "string"}
	id := map[string]any{"type": "string", "description": "as a result of agenity.search has it, or '#57', or the path of a file"}
	return []map[string]any{
		{"name": "agenity.search", "description": "What is known in this project: its decisions, texts, commit messages, tickets and pull requests. Ask it before you ask a person why something is as it is, before you decide something again, and before you change what others have built. With where = person it looks in what the person for whom you work has said that holds longer, and in what they kept. Args: query (a question in the words that the texts can have), where (project, or person), kinds (only of these), about (paths or ids: what speaks of them comes first), limit (default 5). Each result has its id, the passage, when its source was last changed and its state: 'replaced' holds no more, and 'by' says what holds now; 'amended' is a clause that another document has changed: 'by' is that document, and its words stand before it; 'source-changed' speaks of lines that are not in their file any more. No results means that no text has it: then say so and do not guess. not_asked names what could not be read. " + fromOthers, "inputSchema": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"query": text, "about": map[string]any{"type": "array", "items": text}, "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": mostHits},
				"where": map[string]any{"type": "string", "enum": []string{"project", inPerson}},
				"kinds": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": memoryKinds}},
			},
		}},
		{"name": "agenity.fetch", "description": "The whole text of what agenity.search has found, or the lines around its place. A clause of a document is 'clause 7.3 of the Supply Agreement', or its id. What it says beside the text counts: changed and passages name what another document has changed, left counts what the document has and the text does not (changes that nobody has accepted, comments, pictures, hidden parts), and unread says that only the name of the file is known. Args: id. " + fromOthers, "inputSchema": map[string]any{
			"type": "object", "required": []string{"id"}, "properties": map[string]any{"id": id},
		}},
		{"name": "agenity.related", "description": "How something belongs to the rest: what it rests on (up) and what speaks of it (down), each with the sentence that says so. alike are passages that share rare words with it, though no text says that they belong together. For a file it is the decisions and commits about it, for a ticket the work that it led to. Args: id, how (only relations of these kinds), limit (default 8 for each direction). " + fromOthers, "inputSchema": map[string]any{
			"type": "object", "required": []string{"id"},
			"properties": map[string]any{
				"id": id, "limit": map[string]any{"type": "integer", "minimum": 1, "maximum": 50},
				"how": map[string]any{"type": "array", "items": map[string]any{"type": "string", "enum": memory.Kinds}},
			},
		}},
	}
}

// memoryCall does what one of the three tools is asked for.
func (s *Server) memoryCall(tool string, args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Query, ID, Where  string
		Kinds, About, How []string
		Limit             int
	}
	if len(args) > 0 {
		if err := json.Unmarshal(args, &a); err != nil {
			return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
		}
	}
	switch {
	case tool == "search" && strings.TrimSpace(a.Query) == "" && len(a.About) == 0:
		return nil, &rpcErr{Code: -32602, Message: "query is needed, or about"}
	case tool != "search" && strings.TrimSpace(a.ID) == "":
		return nil, &rpcErr{Code: -32602, Message: "id is needed"}
	}
	if w.agent && (tool == "search" && a.Where == inPerson || tool != "search" && strings.HasPrefix(strings.TrimSpace(a.ID), memory.Own+":")) {
		if a.Limit <= 0 {
			a.Limit = usualHits
		}
		return s.personCall(tool, a.Query, strings.TrimSpace(a.ID), min(a.Limit, mostHits), w)
	}
	if s.Memory == nil {
		return nil, &rpcErr{Code: -32000, Message: "there is no memory of projects here"}
	}
	me, runs := s.rt.Standing(w.Name)
	if w.agent {
		me, runs = s.rt.StandingOf(w.Caller)
	}
	if !runs {
		return nil, &rpcErr{Code: -32000, Message: "this is the memory of the project that the calling agent works in, and the caller is no agent"}
	}
	repo, err := s.rt.WhichRepo(me)
	if err != nil {
		return nil, notTold(err)
	}
	if repo == "" {
		return nil, &rpcErr{Code: -32000, Message: "the folder that you work in has no repository at a Git server, or had none when a person started an agent there, so the project has no memory. Look in its files"}
	}
	reader := memory.Reader{Project: runtime.RepoAddress(repo)}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var answer any
	switch tool {
	case "search":
		if a.Limit <= 0 {
			a.Limit = usualHits
		}
		var found *memory.Answer
		found, err = s.Memory.Search(ctx, reader, memory.Question{Words: a.Query, Kinds: a.Kinds, About: a.About, Limit: min(a.Limit, mostHits)})
		if err == nil {
			answer = searchAnswer(found)
		}
	case "fetch":
		var o *memory.Opened
		if o, err = s.Memory.Open(ctx, reader, a.ID); err == nil {
			// The same text once more, but for what no word of it says: that another document has changed a clause.
			o.Parts = slices.DeleteFunc(o.Parts, func(p memory.Passage) bool { return p.By == nil })
			if short := cut(o.Text, mostOpened); short != o.Text {
				o.Text, o.Cut = short, true
			}
			answer = struct {
				*memory.Opened
				Note string `json:"note"`
			}{o, fromOthers}
		}
	case "related":
		var around *memory.Around
		if around, err = s.Memory.Related(ctx, reader, a.ID, a.How, min(a.Limit, 50)); err == nil {
			answer = struct {
				*memory.Around
				Note string `json:"note"`
			}{around, fromOthers}
		}
	}
	if err != nil {
		if !errors.Is(err, memory.ErrNotHere) {
			fmt.Fprintf(os.Stderr, "mcp: agenity.%s: %v\n", tool, err)
			err = errors.New("the memory of the project cannot be read now. Look in the files of the repository and at its tickets")
		}
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	return answer, nil
}

// searchAnswer is an answer as an agent needs it: each text once.
func searchAnswer(found *memory.Answer) map[string]any {
	plain := func(hits []memory.Hit) []memory.Hit {
		for i := range hits {
			hits[i].Parts = nil
		}
		return hits
	}
	answer := map[string]any{"results": plain(found.Results), "note": fromOthers}
	if len(found.Results) == 0 {
		answer["nothing"] = "No text of this project answers that."
		if len(found.Unknown) > 0 {
			answer["words_that_stand_nowhere"] = found.Unknown
		}
		if len(found.Near) > 0 {
			answer["has_only_some_of_the_words"] = plain(found.Near)
		}
	}
	if len(found.Silent) > 0 {
		answer["not_asked"] = found.Silent
	}
	return answer
}
