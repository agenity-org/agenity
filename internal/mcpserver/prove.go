package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A ticket is proven when somebody who did not build it has seen it work (docs/adr/0035).

func proveTool() map[string]any {
	text := map[string]any{"type": "string"}
	return map[string]any{"name": "agenity.prove", "description": "The last step of a ticket: somebody who did not build it has seen it work where people use it. Only then does it count as done. Two ways. (1) You have looked yourself: number, passed (true or false), seen (what you did and what you saw, so that others can do the same) and something to show: picture (a PNG, JPEG, GIF or WebP file in your folder), link, or output (what the program printed); for a bug or an incident also check (the name of the test that holds it from now on, as it stands in the code, or of a watch elsewhere, with its link), for a test or a debt also before (what it printed with a fault planted, or the number at the start). With passed true the ticket is closed as proven, with false it goes back into work and whoever built it hears what you saw. Whoever built a ticket, or a part of it, cannot prove it. (2) Ask somebody else to look: number and by (the name of an agent that did not build it, or 'operator' for the person, with why: what only they can see there, and where they look; it stands in the ticket too, where others read it). The agent gets a message with all that it needs, so send it none. What the ticket has to show stands in its line \"Proven when\".", "inputSchema": map[string]any{
		"type": "object", "required": []string{"number"},
		"properties": map[string]any{
			"number": map[string]any{"type": "integer"}, "passed": map[string]any{"type": "boolean"},
			"seen": text, "picture": text, "link": text, "before": text, "output": text, "check": text, "by": text, "why": text,
		},
	}}
}

// ticketsOf is the repository whose tickets a caller works with.
func (s *Server) ticketsOf(w who) (me runtime.Standing, repo string, no *rpcErr) {
	me, runs := s.rt.Standing(w.Name)
	if w.agent {
		me, runs = s.rt.StandingOf(w.Caller)
	}
	if !runs {
		return me, "", &rpcErr{Code: -32000, Message: "these are the tickets of the repository that the calling agent works in, and the caller is no agent"}
	}
	if repo = s.rt.TicketRepo(me); repo == "" {
		return me, "", &rpcErr{Code: -32000, Message: "the folder that you work in has no repository at a Git server, or had none when a person started an agent there, so there are no tickets. Keep the state of the work in the file .agenity/state.md"}
	}
	return me, repo, nil
}

// by is whose word a call is. What a person's own tools say is the word of the person, whatever name
// they send: nobody gets the word of an agent that way, and no agent that of the person.
func (s *Server) by(w who) ledger.By {
	if !w.agent {
		return ledger.By{Person: true}
	}
	return s.rt.By(w.Name)
}

func (s *Server) proveCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Number                                              int
		Passed                                              *bool
		Seen, Picture, Link, Before, Output, Check, By, Why string
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	switch {
	case a.Number < 1:
		return nil, &rpcErr{Code: -32602, Message: "number is needed"}
	case (a.Passed == nil) == (a.By == ""):
		return nil, &rpcErr{Code: -32602, Message: "either you have looked yourself, then say passed and seen, or somebody else is to look, then say by"}
	}
	me, repo, no := s.ticketsOf(w)
	if no != nil {
		return nil, no
	}
	if s.Scribe == nil {
		return nil, &rpcErr{Code: -32000, Message: "this Agenity keeps no log, so nobody can prove a ticket here"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	holder := ledger.By{}
	if name := s.holders(repo)[a.Number]; name != "" {
		holder = s.rt.By(name)
	}
	sign := func(text string) string { return signed(text, w) }
	if a.By != "" {
		return s.asksForProof(ctx, w, me, repo, a.Number, a.By, a.Why, holder, sign)
	}

	l := board.Looked{Number: a.Number, By: s.by(w), Holder: holder, Passed: *a.Passed, Seen: a.Seen, Link: a.Link, Before: a.Before, Output: a.Output, Check: a.Check, Sign: sign}
	if a.Picture != "" {
		var err error
		if l.Picture, err = s.rt.PictureOf(w.Caller, a.Picture); err != nil {
			return nil, &rpcErr{Code: -32602, Message: err.Error()}
		}
	}
	did, err := s.Scribe.Prove(ctx, repo, l)
	if err != nil {
		return nil, s.whoCan(err, me, repo)
	}
	answer := map[string]any{"number": a.Number, "url": did.Issue.URL}
	if did.Unseen != "" {
		answer["note"] = did.Unseen
	}
	if *a.Passed {
		answer["did"] = "it is proven and closed"
		if holder.Agent != "" {
			s.rt.HandedIn(holder.Agent, a.Number, true)
		}
		s.noAnswer(w, s.rt.TicketClosed(runtime.RepoAddress(repo), a.Number), fmt.Sprintf("Ticket #%d “%s” works, I have looked. Nobody answers any more what you asked about it.", a.Number, did.Issue.Title))
		s.changed(w, "ticket_changed", "proven: ticket #%d in %s", a.Number, repo)
		return answer, nil
	}
	answer["did"] = "it is back in work, with what you saw as a comment"
	s.noAnswer(w, s.rt.NoProof(runtime.RepoAddress(repo), a.Number), fmt.Sprintf("Ticket #%d “%s” does not work yet, I have looked. So nobody says now whether it works: ask again when it is repaired.", a.Number, did.Issue.Title))
	s.changed(w, "ticket_changed", "did not work: ticket #%d in %s", a.Number, repo)
	if to := s.rt.Repairs(did.Builders, holder.Agent, w.Name); to != "" {
		s.rt.WorksAt(to, a.Number, true)
		no := s.tells(w, to, fmt.Sprintf("Ticket #%d “%s” does not work yet. I looked, and this is what I saw: %s\nIt is back in work, and yours. Repair the cause, hand it in again, and then somebody looks once more.", a.Number, did.Issue.Title, strings.TrimSpace(a.Seen)))
		if no == nil {
			answer["told"] = to
			return answer, nil
		}
	}
	answer["note"] = "Nobody who built it is there to repair it. Tell the one who leads."
	return answer, nil
}

// noAnswer lets everybody who had asked the person one of these hear why no answer comes, but for whoever has ended them.
func (s *Server) noAnswer(w who, ended []foryou.Item, why string) {
	heard := map[string]bool{"": true, w.Name: true}
	for _, q := range ended {
		if to := s.rt.NameNow(q.By); !heard[to] {
			heard[to] = true
			if no := s.tells(w, to, why); no != nil {
				fmt.Fprintf(os.Stderr, "[board] %s does not hear that nobody answers about ticket #%d: %s\n", to, q.Ticket, no.Message)
			}
		}
	}
}

// tells writes to somebody as agenity.send_to_session does, with the same rules.
func (s *Server) tells(w who, to, text string) *rpcErr {
	args, _ := json.Marshal(map[string]string{"name": to, "body": text})
	return s.toolCallDirect(nil, "send_to_session", args, w).Error
}

func (s *Server) asksForProof(ctx context.Context, w who, me runtime.Standing, repo string, number int, by, why string, holder ledger.By, sign func(string) string) (any, *rpcErr) {
	to := ledger.By{Person: runtime.IsPerson(by)}
	if to.Person && !w.agent {
		return nil, &rpcErr{Code: -32602, Message: "You are the person: say whether it works with passed. Nobody was asked."}
	}
	if lead := s.rt.LeadFor(w.Name); to.Person && lead != "" { // docs/adr/0031
		return nil, &rpcErr{Code: -32000, Message: fmt.Sprintf("A helper does not ask the person, its lead does. Tell %s what only the person can see in ticket #%d, with agenity.send_to_session. Nobody was asked.", lead, number)}
	}
	if !to.Person {
		it, is := s.rt.Standing(by)
		if !is || it.Off || s.rt.TicketRepo(it) != repo {
			return nil, &rpcErr{Code: -32000, Message: fmt.Sprintf("there is no agent %q at work in %s, so it cannot look. Start one with agenity.spawn, or ask the person (by: \"operator\")", by, repo)}
		}
		to = s.rt.By(by)
	}
	issue, err := s.Scribe.AsksForProof(ctx, repo, number, s.by(w), to, holder, why, sign)
	if err != nil {
		return nil, s.whoCan(err, me, repo)
	}
	why = strings.TrimSpace(why)
	if to.Person {
		s.rt.AsksPerson(w.Name, foryou.Item{Text: fmt.Sprintf("Ticket %d, %s: does it work?", number, issue.Title), Why: why, Choices: []string{board.Works, board.WorksNot}, Ticket: number, Repo: runtime.RepoAddress(repo), Proof: true})
		s.changed(w, "ticket_changed", "the person is asked to look: ticket #%d in %s", number, repo)
		return map[string]any{"number": number, "url": issue.URL, "did": "it waits for the person under what waits for them, with what you wrote. Their answer is the proof, and you get it as a message. Go on with what needs no answer"}, nil
	}
	rule := ledger.RuleOf(issue.Type)
	text := fmt.Sprintf("Look whether ticket #%d “%s” works. You did not build it, so your word counts.\nProven when: %s\nWhat a ticket like this needs: %s\nUse it where people use it and as they do; reading its code is not enough. Then call agenity.prove with number %d, passed (true or false) and seen (what you did and what you saw). When it does not work, say so: that is worth as much.",
		number, issue.Title, issue.Proven, rule.Says, number)
	if needs := rule.Needs(); needs != "" {
		text += " When it works, it needs " + needs + "."
	}
	if why != "" {
		text += "\n" + why
	}
	if no := s.tells(w, by, text); no != nil {
		return nil, no
	}
	s.changed(w, "ticket_changed", "%s is asked to look: ticket #%d in %s", by, number, repo)
	return map[string]any{"number": number, "url": issue.URL, "did": by + " is asked to look, and has all that it needs"}, nil
}

// whoCan is a refusal, for the one who built a ticket with those who can prove it.
func (s *Server) whoCan(err error, me runtime.Standing, repo string) *rpcErr {
	words := err.Error()
	var built board.Builder
	if errors.As(err, &built) {
		others := s.rt.NotBuilders(me.Teams, repo, built.Builders)
		switch {
		case len(others) > 0:
			words += fmt.Sprintf(" These did not build it: %s. Ask one with agenity.prove (number and by).", strings.Join(others[:min(len(others), 5)], ", "))
		default:
			words += " Nobody else is there: start a helper for that with agenity.spawn, or ask the person with agenity.prove (by: \"operator\" and why)."
		}
	}
	return &rpcErr{Code: -32000, Message: words}
}
