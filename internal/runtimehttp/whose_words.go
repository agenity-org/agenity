package runtimehttp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Who else reads what a person has written to an agent (docs/adr/0029, 6d). The daemon knows it at the moment at which it
// sends the message, and writes it down with the message and with its task. No text says it: whoever writes one that looks like
// an answer hides nothing with it. "" is a message of an earlier version, see ofBefore.
const (
	forEverybody = a2a.ForEverybody
	anAnswer     = "answer" // to what somebody was asked alone: nobody else reads a word of it
	ownWords     = "words"  // what they told Agenity itself stands in it: the others read only what Agenity made of it
)

// isAnAnswer is the mark of what the person writes to an agent now. ids are the questions that it answers, as in answers, which
// ends them: ask this one first. While that agent waits for an answer of theirs and nobody says whether this is it, it is one.
func (s *Server) isAnAnswer(ctx context.Context, agent string, ids *[]string) string {
	if ids != nil {
		if len(*ids) == 0 {
			return forEverybody
		}
		for _, id := range *ids {
			if is, known := s.oneFor(ctx, id); known && foryou.OfOne(is.Kind) {
				return anAnswer
			}
		}
	}
	if len(s.asksNow(ctx, agent)) > 0 {
		return anAnswer
	}
	return forEverybody
}

// theirs is the kind of a line about something that was for somebody else alone. Its words are not there. Of what is gone there
// is not even a line.
const theirs, gone = "theirs", "gone"

// withoutWords leaves out of a row what whoever asks may not read, and says whether that was anything. All that shows a message
// to a person asks this: the room of a project, the chats, the lists of tasks, the inbox.
//
// It is what an agent has put before one person alone (foryou.OfOne), what they have answered to it, and what they have told
// Agenity itself. The line says for whom it was, so that everybody sees why a project waits.
func (s *Server) withoutWords(ctx context.Context, row *transcriptRow) (left bool) {
	kind, _ := foryou.KindOf(strings.TrimPrefix(row.Kind, "alert:"))
	asks := strings.HasPrefix(row.Kind, "alert:") && foryou.OfOne(kind)
	said := row.Kind == "message" && (row.Author == "" || runtime.IsPerson(row.Author))
	name := s.notMeThen(ctx, row.person, row.CreatedAt)
	if name != "" && ofBefore(row) {
		row.Kind, row.Body = gone, ""
		return true
	}
	if name == "" || !asks && (!said || row.private == forEverybody || row.private == "") {
		return false
	}
	if at := strings.LastIndex(row.Body, passedOn); row.private == ownWords && at >= 0 {
		// The daemon writes this behind their words, so the last one is not theirs. It is what goes out when others are here.
		row.Body = strings.TrimSuffix(row.Body[at:], viaRule) + answerRule
		return true
	}
	switch {
	case row.private == ownWords:
		row.Body = "What " + name + " has told Agenity. Nobody else reads it."
	case said:
		row.Body = "An answer to a question. Only " + name + " and the agent read it."
	case kind == foryou.Question:
		row.Body = "A question to " + name + ". Nobody else reads it."
	case kind == foryou.Decision:
		row.Body = "A decision for " + name + ". Nobody else reads it."
	default:
		row.Body = "Something for " + name + " to look at. Nobody else sees it."
	}
	row.Kind = theirs
	return true
}

// ofBefore says whether an earlier version has kept this between a person and an agent. There was one person then, who did not
// know that others would come, and that version has noted nothing about who reads it: so it is theirs alone. What they wrote into
// the room of a project to nobody by name or to everyone, and what agents write each other is for everybody. The first name says
// it, for with the one of the agent Agenity has begun what it wrote in their name.
func ofBefore(row *transcriptRow) bool {
	if row.private != "" || len(row.Recipients) == 0 || row.Recipients[0] == "everyone" {
		return false
	}
	return row.Author == "" || runtime.IsPerson(row.Author) || runtime.IsPerson(row.Recipients[0])
}

// isTheirs says whether t carries what another person has said to Agenity itself, or what withoutWords leaves out. Nobody else
// reads that, and nobody else hears that it is there. What the daemon tells an agent is of that agent alone, also for the person
// whose words stand in it: they read them where they have written them.
func (s *Server) isTheirs(ctx context.Context, t *persistence.Task) bool {
	var saved a2a.SavedMessage
	if json.Unmarshal(t.InputBlob, &saved) != nil {
		return false
	}
	if saved.Talk == a2a.AgentAlone {
		return true
	}
	if !runtime.IsPerson(saved.From) {
		return false
	}
	if saved.ContextID == runtime.Itself && !s.isMine(ctx, saved.Person, t.CreatedAt) {
		return true
	}
	text, _ := a2a.ExtractText(saved.Message)
	return s.withoutWords(ctx, &transcriptRow{ID: saved.Talk, Author: saved.From, Body: text, Recipients: []string{saved.ContextID}, CreatedAt: t.CreatedAt, Kind: "message", person: saved.Person, private: saved.Private})
}

// privateOf is the mark of several things that go out as one message: one that is an answer makes all of it one. A version
// before has not written down what one that waits is, so it counts as an answer.
func privateOf(all []point) string {
	if slices.ContainsFunc(all, func(one point) bool { return one.Private != forEverybody }) {
		return anAnswer
	}
	return forEverybody
}
