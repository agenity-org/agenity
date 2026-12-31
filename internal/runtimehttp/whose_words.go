package runtimehttp

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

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
	aComment     = "comment" // of somebody who orders no work in the project: everybody reads it, and it gives no agent work
	anAnswer     = a2a.AnAnswer
	ownWords     = "words" // what they told Agenity itself stands in it: the others read only what Agenity made of it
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
//
// And it is what an agent says that has got words of documents which not everybody may open (runtime.OnlyFor).
func (s *Server) withoutWords(ctx context.Context, row *transcriptRow) (left bool) {
	if !s.isAmong(ctx, row.private, row.CreatedAt) {
		row.Kind, row.Body = theirs, s.notYours(row.private, row.CreatedAt)
		return true
	}
	kind, _ := foryou.KindOf(strings.TrimPrefix(row.Kind, "alert:"))
	asks := strings.HasPrefix(row.Kind, "alert:") && foryou.OfOne(kind)
	said := row.Kind == "message" && (row.Author == "" || runtime.IsPerson(row.Author))
	name := s.notMeThen(ctx, row.person, row.CreatedAt)
	if name != "" && ofBefore(row) {
		row.Kind, row.Body = gone, ""
		return true
	}
	_, only := a2a.WhoReads(row.private)
	if name == "" || !asks && (!said || only || row.private == forEverybody || row.private == aComment || row.private == "") {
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

// readers are the persons of a mark that was written down at a time, by the IDs that they have now. only is false when there is none.
func (who whoNow) readers(private string, at time.Time) (persons []string, only bool) {
	written, only := a2a.WhoReads(private)
	for _, id := range written {
		persons = append(persons, who(id, at))
	}
	return persons, only
}

// isAmong says whether whoever asks is one of them. That comes after the rights (mayRead), and only takes away.
func (s *Server) isAmong(ctx context.Context, private string, at time.Time) bool {
	return s.reads(s.who(ctx), private, at)
}

// reads is isAmong for a person whom somebody knows by the ID.
func (s *Server) reads(person, private string, at time.Time) bool {
	persons, only := whoNow(s.whoIs).readers(private, at)
	return !only || slices.Contains(persons, person)
}

// notYours stands in the place of words that whoever asks may not read.
func (s *Server) notYours(private string, at time.Time) string {
	return "This can have words of documents that not everybody here may open. " + s.onlyThese(private, at)
}

// onlyThese names them for the others.
func (s *Server) onlyThese(private string, at time.Time) string {
	var names []string
	persons, _ := whoNow(s.whoIs).readers(private, at)
	for _, id := range persons {
		if s.People != nil && s.People.IsHere(id) {
			names = append(names, s.People.NameOf(id))
		}
	}
	switch slices.Sort(names); len(names) {
	case 0:
		return "Nobody who is here now reads it."
	case 1:
		return "Only " + names[0] + " reads it."
	}
	return "Only " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + " read it."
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
	if !s.isAmong(ctx, saved.Private, t.CreatedAt) {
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
// before has not written down what one that waits is, so it counts as an answer. Of marks with persons it has those who are in each.
func privateOf(who whoNow, all []point) string {
	mark := forEverybody
	for _, one := range all {
		if one.Private == forEverybody {
			continue
		}
		persons, only := who.readers(one.Private, one.At)
		if !only {
			return anAnswer
		}
		if before, had := a2a.WhoReads(mark); had {
			persons = slices.DeleteFunc(persons, func(p string) bool { return !slices.Contains(before, p) })
		}
		mark = a2a.OnlyFor(persons)
	}
	return mark
}
