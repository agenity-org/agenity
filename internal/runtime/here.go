package runtime

import (
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/foryou"
)

// With whom a person is talking right now (docs/adr/0065). The page or phone that shows a conversation says so again and again;
// what does not say it any more has left. Nothing of it is written down: after a start nobody is in a conversation.

// hereFor is how long one such word holds. Pages say it every 20 seconds, so one that is lost does no harm. Only tests change it.
var hereFor = 45 * time.Second

type presence struct {
	mu sync.Mutex
	at map[page]*stay
}

// page is one open page or phone of a person.
type page struct{ person, id string }

type stay struct {
	with string // the lasting ID of the agent
	ends *time.Timer
}

// Here notes that a person has the conversation with this agent open on a page, or with "" that the page shows none any more.
func (r *Runtime) Here(person, on, agent string) {
	at, with := page{person, on}, ""
	if agent == Itself {
		with = itselfID
	} else if is, known := r.Standing(agent); known {
		with = is.id
	}
	p := &r.withs
	p.mu.Lock()
	was := p.at[at]
	if was != nil {
		was.ends.Stop()
		delete(p.at, at)
	}
	if with != "" {
		if p.at == nil {
			p.at = map[page]*stay{}
		}
		now := &stay{with: with}
		now.ends = time.AfterFunc(hereFor, func() {
			p.mu.Lock()
			still := p.at[at] == now
			if still {
				delete(p.at, at)
			}
			with := now.with // another one can have its place by now
			if p.mu.Unlock(); still {
				r.hasLeft(person, with)
			}
		})
		p.at[at] = now
	}
	if p.mu.Unlock(); was != nil && was.with != with {
		r.hasLeft(person, was.with)
	}
}

// IsWith is whether a person is in the conversation with the agent that has this lasting ID now.
func (r *Runtime) IsWith(person, id string) bool {
	r.withs.mu.Lock()
	defer r.withs.mu.Unlock()
	for at, stay := range r.withs.at {
		if at.person == person && stay.with == id {
			return true
		}
	}
	return false
}

// HasAsked notes what a person asks an agent, so that they see who works on it, and find the answer on it. id is that of the message.
func (r *Runtime) HasAsked(person, agent, id, words string) {
	is, _ := r.Standing(agent)
	i := foryou.Item{ID: id, Kind: foryou.Asked, Person: person, Team: is.Team, By: is.id, From: agent, Text: words, At: time.Now()}
	if agent == Itself {
		i.Team, i.By = "", itselfID
	}
	if i.By != "" {
		r.forYou.Add(i)
	}
}

// hasLeft lays into the Inbox what that agent has asked in the conversation and got no answer to.
func (r *Runtime) hasLeft(person, id string) {
	if r.IsWith(person, id) { // on another device
		return
	}
	teams := map[string]bool{}
	if r.forYou.LeavesChat(time.Now(), func(i foryou.Item) bool {
		mine := i.Person == person && i.By == id
		if mine {
			teams[i.Team] = true
		}
		return mine
	}) {
		r.AsksNoMore()
		for team := range teams {
			r.wakeForPerson(team)
		}
	}
}

// lays brings what an agent has said to where foryou.Goes says, beside the chat, in which all of it stands. of is the message that it
// answers, and with is who wrote that.
func (r *Runtime) lays(m told, e HumanInboxEntry, with string, h foryou.Happens, of string) {
	if e.By == "" {
		return
	}
	private := e.Private
	if private == a2a.ForEverybody { // whoever is in the project
		private = ""
	}
	id, team, line := m.id, e.Team, foryou.Line{ID: m.id, From: e.From, Text: strings.TrimPrefix(m.body, "[failure] "), At: e.At, Private: private}
	if e.By == itselfID {
		team, h.Asks = "", false                    // what it asks at the end of an answer is part of that
		if strings.HasPrefix(m.body, "[failure]") { // whoever waits for its answer gets none but this
			r.forYou.Answers(e.By, "", line, func(person string) bool { return r.IsWith(person, e.By) })
			return
		}
		if about, is := r.forYou.One(of); is && about.By != e.By { // it tells them what an agent asks, and that stands there already
			return
		}
	}
	if strings.HasPrefix(m.body, "[shift] ") || strings.HasPrefix(m.body, "[passed] ") { // of Agenity, in the name of the agent
		return
	}
	if h.Owed && h.Kind != foryou.Progress && !foryou.Asks(h.Kind) {
		if i, said, is := r.forYou.Under(of); is {
			r.forYou.Replied(i.ID, line, !said) // what an agent says after it has its answer calls nobody
			return
		}
	}
	if !h.Owed && of == "" {
		with = r.forWhom(e.From)
	}
	asks := foryou.Asks(h.Kind) || h.Kind == "" && h.Asks && !h.Owed
	here := func(person string) bool { // Agenity itself says there what an agent has to say to an order that it has passed on
		return r.IsWith(person, e.By) || !asks && r.IsWith(person, itselfID) && r.ToldThroughItself(e.From, person)
	}
	h.Here = here(with)
	at, kind := foryou.Goes(h)
	switch {
	case kind == foryou.Question && h.Kind == "" && at == foryou.InInbox && !r.AgentAsks(e.From, kind): // see asksNobody
	case kind == foryou.Question && h.Kind == "":
		r.forYou.Ask(foryou.Item{ID: id, Kind: kind, Person: with, Team: team, By: e.By, From: e.From, Text: m.body, At: e.At, Over: foryou.ByAgent, Private: private,
			Talking: at == foryou.InChat, InChat: at == foryou.InChat})
	case kind == foryou.Answer || kind == foryou.Look && h.Owed:
		seen := func(person string) bool { return kind == foryou.Look || here(person) }
		if len(r.forYou.Answers(e.By, of, line, seen)) > 0 || at != foryou.InInbox || kind == foryou.Look || !r.isHere(with) {
			return
		}
		if _, is := r.forYou.One(id); is { // it also stands there as something that is finished, for everybody in the project
			id += "-answer"
		}
		r.forYou.Add(foryou.Item{ID: id, Kind: kind, Person: with, Team: team, By: e.By, From: e.From, Text: m.body, At: e.At, Over: foryou.ByAgent, Of: of, Thread: []foryou.Line{line}})
	}
}
