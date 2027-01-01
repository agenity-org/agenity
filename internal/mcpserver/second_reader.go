package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/delivery"
)

// Somebody who has not built a change reads it a second time where a mistake would be costly (docs/adr/0085).

const mostToReader = 3000 // characters of the ticket, for whoever reads its change

// asIs is what an agent gets without quotes around it. A change in JSON has a sign more at each end of a line and five at each "<", and the
// agent pays for all of them.
type asIs string

func readTool() map[string]any {
	text, whole := map[string]any{"type": "string"}, map[string]any{"type": "integer"}
	return map[string]any{"name": "agenity.read_change", "description": "Only for whoever was asked to read a change a second time. With number, that of its ticket, and nothing else it gives you the ticket and what has changed; with file too, one file that was too long for that. Then call it with number and passed true, or passed false and wrong: what must be repaired before it is merged, at most five points. Without a ticket say branch instead of number.", "inputSchema": map[string]any{
		"type": "object",
		"properties": map[string]any{"number": whole, "branch": text, "file": text, "passed": map[string]any{"type": "boolean"}, "wrong": map[string]any{"type": "array", "items": map[string]any{
			"type": "object", "required": []string{"file", "line", "what"}, "properties": map[string]any{"file": text, "line": whole, "what": text},
		}}},
	}}
}

func (s *Server) readCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Number       int
		Branch, File string
		Passed       *bool
		Wrong        []delivery.Point
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	a.Branch, a.File = strings.TrimPrefix(strings.TrimSpace(a.Branch), "refs/heads/"), strings.TrimSpace(a.File)
	switch {
	case (a.Number > 0) == (a.Branch != ""):
		return nil, &rpcErr{Code: -32602, Message: "say number, that of the ticket, or branch when it is for none"}
	case a.Passed == nil && len(a.Wrong) > 0:
		return nil, &rpcErr{Code: -32602, Message: "say passed too: false when that must be repaired before it is merged"}
	}
	_, repo, no := s.ticketsOf(w)
	switch {
	case no != nil:
		return nil, no
	case !w.agent:
		return nil, &rpcErr{Code: -32602, Message: "A person reads a change at its ticket, and says there what they think of it."}
	case s.Rounds == nil:
		return nil, &rpcErr{Code: -32000, Message: "Nobody checks here what is pushed, so nothing is read a second time either."}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	me := delivery.Reader{Name: w.Name, ID: s.by(w).ID}
	if a.Passed != nil {
		did, err := s.Rounds.HasRead(ctx, repo, a.Number, a.Branch, me, "", *a.Passed, a.Wrong)
		if err != nil {
			return nil, &rpcErr{Code: -32000, Message: err.Error()}
		}
		return asIs(did), nil
	}
	text, first, err := s.Rounds.ToRead(ctx, repo, a.Number, a.Branch, me, a.File)
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	if first && a.Number > 0 {
		text = s.toReader(ctx, repo, a.Number) + text
	}
	return asIs(text), nil
}

// toReader is the ticket for whoever reads its change: what it should do, and when that is proven.
func (s *Server) toReader(ctx context.Context, repo string, number int) string {
	b, err := board.OpenForAgent(s.rt.StateDir(), repo)
	var issue board.Issue
	if err == nil {
		issue, err = b.Read(ctx, number)
	}
	if err != nil {
		return fmt.Sprintf("Ticket #%d cannot be read now: %v\n\n", number, err)
	}
	about := fmt.Sprintf("Ticket #%d “%s”\n", number, cut(issue.Title, 200))
	if issue.Proven != "" {
		about += "Proven when: " + cut(issue.Proven, 600) + "\n"
	}
	if text := strings.TrimSpace(board.Signature.ReplaceAllString(board.WithProvenWhen(issue.Text, ""), "")); text != "" {
		about += quoted(cut(text, mostToReader)) + "\n" + fromOthers + "\n"
	}
	return about + "\n"
}

// notRead says why a pull request is not merged before somebody has read it a second time, "" when nothing of that speaks against it. What persons
// have said at the Git server is asked for only when it would be refused.
func (s *Server) notRead(ctx context.Context, b *board.Board, repo string, pull board.Pull) string {
	if s.Rounds == nil {
		return ""
	}
	why := s.Rounds.MayMerge(ctx, repo, pull.Branch, pull.Commit)
	if why == "" {
		return ""
	}
	if is, there, err := b.Review(ctx, pull.Number, pull.Author, pull.Commit); err == nil && there && s.Rounds.Reviewed(ctx, repo, pull.Branch, pull.Commit, is.By, is.Passed, is.Said, is.At) {
		return s.Rounds.MayMerge(ctx, repo, pull.Branch, pull.Commit)
	}
	return why
}
