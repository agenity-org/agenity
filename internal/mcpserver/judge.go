package mcpserver

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Who changes the tests, or what decides whether the check says yes, does not allow it (docs/adr/0049).

// Rounds are the checks after each push (internal/delivery).
type Rounds interface {
	// MayClose says why a ticket is not done yet, "" when nothing speaks against it.
	MayClose(ctx context.Context, repo string, ticket int) string
	// MayBegin says why nobody begins with a ticket now, "" when nothing speaks against it, and where nothing new begins, for a ticket
	// that does not say which place it is about (docs/adr/0081). 0 is one that is not there yet, and text is all that it says.
	MayBegin(repo string, ticket int, text string) (no, hint string)
	// Judged is the newest check of a branch that needs a yes, and who has pushed there.
	Judged(ctx context.Context, repo, branch, agent string) (delivery.Round, []delivery.Pushed, error)
	// Asks notes the question about it, and Says its answer.
	Asks(id string, a delivery.Ask) error
	Says(id, by string, yes bool, words string) error
	// GoesOn lets a ticket that stands still go on (docs/adr/0070).
	GoesOn(ctx context.Context, repo, of, by string, person bool, why, to string) error
	// TestFirst gives a ticket to its builder, which waits where somebody else writes its test first (docs/adr/0072). Test is how far that
	// one is, HowToTest what its writer reads, and ByEye its word that there can be none.
	TestFirst(repo string, ticket int, builder string, give func(until time.Time) (waits bool, err error)) (test delivery.Test, waits bool, err error)
	Test(repo string, ticket int) (delivery.Test, bool)
	HowToTest(repo string, ticket int) string
	ByEye(repo string, ticket int, agent, why string) bool
	// ToRead is a change that is read a second time, for the one who was asked to, and HasRead its answer (docs/adr/0085). HowToRead is what
	// that one reads first. MayMerge says why a commit may not be merged before that, "" when it may, and Reviewed takes what a person has
	// said at the Git server: false when that changes nothing.
	ToRead(ctx context.Context, repo string, ticket int, branch string, who delivery.Reader, file string) (text string, first bool, err error)
	HasRead(ctx context.Context, repo string, ticket int, branch string, who delivery.Reader, commit string, passed bool, points []delivery.Point) (string, error)
	HowToRead(repo string, ticket int) string
	MayMerge(ctx context.Context, repo, branch, commit string) string
	Reviewed(ctx context.Context, repo, branch, commit, by string, passed bool, said string, at time.Time) bool
}

func checksTool() map[string]any {
	text := map[string]any{"type": "string"}
	return map[string]any{"name": "agenity.change_checks", "description": "A push that takes a test away, switches one off, brings one that was never red, or changes what decides whether the check says yes (the commands of the project, settings of the tests and of the lint, scripts of the check) is sent back until somebody who has not written it says yes. Two ways. (1) You have pushed that and it is right as it is, for example because what was tested is gone for good: branch and why (one or two sentences that somebody can follow who was not there). Agenity asks somebody who has not written it: your lead, another agent, or the person; by names one of them, and 'operator' the person. Whoever is asked gets a message with all of it, so send none. You hear the answer, and after a yes the same commit is checked again by itself. Never ask for a change that only makes a red check green: repair the program instead. (2) You were asked: branch, yes (true or false) and said (why, in one sentence). Look at the change before that. Whoever has pushed it, asked for it or built its ticket cannot say yes.", "inputSchema": map[string]any{
		"type":       "object",
		"properties": map[string]any{"branch": text, "why": text, "by": text, "yes": map[string]any{"type": "boolean"}, "said": text},
	}}
}

func (s *Server) checksCall(args json.RawMessage, w who) (any, *rpcErr) {
	var a struct {
		Branch, Why, By, Said string
		Yes                   *bool
	}
	if err := json.Unmarshal(args, &a); err != nil {
		return nil, &rpcErr{Code: -32602, Message: "invalid args: " + err.Error()}
	}
	a.Why, a.Said, a.By = strings.TrimSpace(a.Why), strings.TrimSpace(a.Said), strings.TrimSpace(a.By)
	switch {
	case (a.Yes == nil) == (a.Why == ""):
		return nil, &rpcErr{Code: -32602, Message: "either a change of yours is right as it is, then say why, or you were asked about one, then say yes (true or false) and said"}
	case a.Yes != nil && (a.Branch == "" || a.Said == ""):
		return nil, &rpcErr{Code: -32602, Message: "say branch and said too: for which push your answer is, and why"}
	}
	me, repo, no := s.ticketsOf(w)
	if no != nil {
		return nil, no
	}
	if s.Rounds == nil {
		return nil, &rpcErr{Code: -32000, Message: "nobody checks here what is pushed, so nothing waits for a yes"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	one, pushed, err := s.Rounds.Judged(ctx, repo, a.Branch, w.Name)
	if err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	wrote := s.wrote(repo, one, pushed)
	if a.Yes != nil {
		return s.saysToChecks(w, me, repo, one, wrote, *a.Yes, a.Said)
	}
	return s.asksAboutChecks(w, me, repo, one, append(wrote, s.by(w)), a.By, a.Why)
}

// wrote are all whose yes does not count: who has pushed there, who has asked, and who has built the tickets.
func (s *Server) wrote(repo string, one delivery.Round, pushed []delivery.Pushed) (all []ledger.By) {
	for _, p := range pushed {
		all = append(all, ledger.By{Agent: p.Agent, ID: p.ID})
	}
	if one.Ask != nil {
		all = append(all, ledger.By{Agent: one.Ask.By, ID: one.Ask.ID})
	}
	holding := s.rt.Holding(repo)
	for _, ticket := range one.Tickets {
		all = append(all, s.Scribe.Builders(repo, ticket, holding[ticket])...)
	}
	return all
}

func (s *Server) saysToChecks(w who, me runtime.Standing, repo string, one delivery.Round, wrote []ledger.By, yes bool, said string) (any, *rpcErr) {
	by := s.by(w)
	if yes && !by.Person && s.onlyThePerson(me) {
		return nil, &rpcErr{Code: -32000, Message: "Your yes does not count: in this project only the person allows that a test is changed. Agenity asks them when whoever has pushed it says why."}
	}
	if yes && !by.Person && ledger.Built(wrote, by) {
		words := "You have pushed this, asked for it or built its ticket, so your yes does not count: somebody else has to say it."
		if others := s.rt.NotBuilders(me.Teams, repo, wrote); len(others) > 0 {
			words += " These have not written it: " + strings.Join(others[:min(len(others), 5)], ", ") + "."
		}
		return nil, &rpcErr{Code: -32000, Message: words + " Ask with why, and Agenity finds somebody."}
	}
	// Their answer is for what they were asked about: a push that changes more than that needs a question of its own.
	if one.Ask == nil {
		return nil, &rpcErr{Code: -32000, Message: fmt.Sprintf("Nobody has asked about what the newest push on %s changes, or it changes more than what you were asked about:\n%s\n%s has to say why first.", one.Branch, delivery.Listed(one.Changes), one.Agent)}
	}
	name := w.Name
	if by.Person {
		name = "the person"
	}
	if err := s.Rounds.Says(one.ID, name, yes, said); err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	answer := map[string]any{"branch": one.Branch, "did": one.Agent + " hears your no, and why"}
	if yes {
		answer["did"] = "your yes counts for exactly this change, and it is checked again by itself"
	}
	return answer, nil
}

// onlyThePerson says whether a person has set for a project that no agent allows a change of its tests (limits.TestChanges).
func (s *Server) onlyThePerson(me runtime.Standing) bool {
	return s.rt.Limit(me.Team, limits.TestChanges) == limits.ByThePerson
}

func (s *Server) asksAboutChecks(w who, me runtime.Standing, repo string, one delivery.Round, wrote []ledger.By, by, why string) (any, *rpcErr) {
	if !w.agent {
		return nil, &rpcErr{Code: -32602, Message: "You are the person: say yes or no yourself. Nobody was asked."}
	}
	if s.onlyThePerson(me) {
		by = "operator"
	}
	others, lead := s.rt.NotBuilders(me.Teams, repo, wrote), s.rt.LeadFor(w.Name)
	if i := slices.Index(others, lead); i > 0 {
		others = slices.Insert(slices.Delete(others, i, i+1), 0, lead)
	}
	others = s.rt.DoersFirst(me.Team, rules.ReadAgain, others)
	to := by
	if runtime.IsPerson(by) && !s.onlyThePerson(me) && !s.rt.MayAsk(me.Team, limits.ReadersAsk) { // docs/adr/0098
		by, to = "", ""
	}
	switch {
	case by != "" && !runtime.IsPerson(by) && !slices.Contains(others, by):
		words := fmt.Sprintf("%q cannot say yes to this: it has written it, or it is no agent at work in %s. Leave by out, and Agenity asks somebody.", by, repo)
		if len(others) > 0 {
			words += " These have not written it: " + strings.Join(others[:min(len(others), 5)], ", ") + "."
		}
		return nil, &rpcErr{Code: -32000, Message: words}
	case by != "":
	case len(others) > 0:
		to = others[0]
	case s.rt.MayAsk(me.Team, limits.ReadersAsk):
		to = "operator"
	default:
		name, err := s.rt.HelperFor(w.Name, rules.ReadAgain, runtime.Ticket{})
		if err != nil {
			s.rt.Puts(foryou.Item{Kind: foryou.News, Team: me.Team, Repo: runtime.RepoAddress(repo), Ticket: one.Ticket(), Key: "nobody-judges/" + one.ID,
				Title: fmt.Sprintf("The work on %s waits until an agent can look at its tests", one.Branch),
				Text:  fmt.Sprintf("%s has changed what says whether the work is good, and somebody who has not written it has to allow that. No agent is there for it, and none could be started: %s. You need to do nothing.", w.Name, strings.TrimSuffix(err.Error(), "."))})
			return nil, &rpcErr{Code: -32000, Message: fmt.Sprintf("Nobody is there who could say yes to that, and nobody can be started now: %s. Here the person is not asked. Go on with what does not change the checks, or end your turn and ask again when you are told to go on.", strings.TrimSuffix(err.Error(), "."))}
		}
		to = name
	}
	ask := delivery.Ask{By: w.Name, ID: s.by(w).ID, Of: to, Why: why}
	if runtime.IsPerson(to) {
		ask.Of = ""
	}
	if err := s.Rounds.Asks(one.ID, ask); err != nil {
		return nil, &rpcErr{Code: -32000, Message: err.Error()}
	}
	answer := map[string]any{"branch": one.Branch, "asked": to, "did": to + " is asked, and has all that it needs. You hear the answer, and after a yes the same commit is checked again by itself: end your turn, or go on with something else"}
	if ask.Of != "" {
		return answer, nil
	}
	// The person hears it from whoever leads (docs/adr/0031). Agenity itself does what they answer.
	from := w.Name
	if lead := s.rt.LeadFor(w.Name); lead != "" {
		from = lead
	}
	s.rt.AsksPerson(from, foryou.Item{Text: delivery.QuestionOf(one), Why: fmt.Sprintf("%s says why: %s", w.Name, why), Choices: []string{delivery.MayStay, delivery.MayNotStay}, Ticket: one.Ticket(), Repo: runtime.RepoAddress(repo), Checks: one.ID})
	answer["asked"], answer["did"] = "the person", "it waits for the person under what waits for them. You hear the answer, and after a yes the same commit is checked again by itself. Go on with what needs no answer"
	return answer, nil
}
