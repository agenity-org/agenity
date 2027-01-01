package mcpserver

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
)

// At the built-in Git server Agenity merges, and not the agent: the agent could write the check itself
// that a merge needs (docs/adr/0049).

func mergeTool() map[string]any {
	text := map[string]any{"type": "string"}
	return map[string]any{"name": "agenity.merge", "description": "Brings finished work into the main branch of your project at the Git server that Agenity runs itself. There Agenity merges and nobody else, and as soon as a check has been green once, only what Agenity itself has checked and found good. Push your branch, wait until you hear that its check is green, then call this with branch; title and text are those of the pull request, which it opens when there is none (in text, 'closes #7' closes a ticket). With number instead of branch it takes one that is open. When it does not merge it says what is missing: do that, and do not look for another way into the main branch. At GitHub, GitLab and every other server you merge as you did until now.", "inputSchema": map[string]any{
		"type":       "object",
		"properties": map[string]any{"branch": text, "title": text, "text": text, "number": map[string]any{"type": "integer"}},
	}}
}

func (s *Server) mergeCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Branch, Title, Text string
		Number              int
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	a.Branch, a.Title = strings.TrimPrefix(strings.TrimSpace(a.Branch), "refs/heads/"), strings.TrimSpace(a.Title)
	if (a.Branch == "") == (a.Number < 1) {
		return nil, &rpcErr{Code: -32602, Message: "say branch, the one that you have pushed, or number, that of an open pull request"}
	}
	_, repo, no := s.ticketsOf(w)
	if no != nil {
		return nil, no
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	agenity, err := board.Open(s.rt.StateDir(), repo)
	if err != nil {
		return nil, notNow(err)
	}
	if !agenity.Merges() {
		return nil, &rpcErr{Code: -32000, Message: "Agenity merges only at the Git server that it runs itself, and this project is at " + agenity.Server + ". Merge there as you did until now."}
	}
	// All but the merge itself is done with the login of the project.
	its, err := board.OpenForAgent(s.rt.StateDir(), repo)
	if err != nil {
		return nil, notNow(err)
	}
	from, err := its.Fork(ctx)
	if err != nil {
		return nil, notNow(err)
	}
	var pull board.Pull
	switch {
	case a.Number > 0:
		pull, err = its.Pull(ctx, a.Number)
	case a.Branch == from.Branch:
		return nil, &rpcErr{Code: -32000, Message: fmt.Sprintf("%s is the main branch itself. Push your work to a branch of its own, and name that.", a.Branch)}
	default:
		pull, err = its.Offer(ctx, from, a.Branch, cmp.Or(a.Title, a.Branch), signed(a.Text, w))
	}
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	about := fmt.Sprintf("Pull request #%d ", pull.Number)
	switch {
	case pull.Merged:
		return nil, &rpcErr{Code: -32000, Message: about + "is merged already."}
	case !pull.Open:
		return nil, &rpcErr{Code: -32000, Message: about + "is closed. Open it again, or name the branch: then there is a new one."}
	case pull.Into != from.Branch:
		return nil, &rpcErr{Code: -32000, Message: fmt.Sprintf("%sgoes into %s, and Agenity merges only into the main branch, %s. Into another one you merge yourself.", about, pull.Into, from.Branch)}
	}
	if why := s.notRead(ctx, agenity, repo, pull); why != "" {
		return nil, &rpcErr{Code: -32000, Message: why}
	}
	if err := agenity.Merge(ctx, pull.Number, pull.Commit); err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	return map[string]any{"number": pull.Number, "merged": true, "commit": pull.Commit, "into": from.Branch, "url": pull.URL}, nil
}
