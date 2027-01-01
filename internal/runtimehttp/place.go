package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/runtime"
)

// onPage is what a person had in front of them on the page when they said something to Agenity. With it "that"
// and "here" mean something.
type onPage struct {
	Place   string    // a name of web/src/lib/address.js
	Project string    // "" for all of them
	Ticket  int       // the one that is open
	Agent   string    // whose page it is, or whose ticket
	At      time.Time // the moment that the page showed, zero when that was now
	Before  bool      // they stand in the conversation, and came to it from there
}

// inWords is how a person reads the places in the bar and over the page. One that is not here is not said.
var inWords = map[string]string{
	"home": "Home", "state": "State", "score": "State, what one of its scores is made of", "board": "Board", "ticket": "Board", "team": "Team", "agent": "the page of an agent", "watch": "terminals side by side",
	"room": "the messages of the team", "library": "Library", "document": "Library, a document", "mine": "Library, what Agenity knows about them",
	"own": "Library, what Agenity knows about them", "projects": "Projects", "waits": "Who waits for whom", "more": "More", "settings": "Settings", "new": "New work",
	"inbox": "Inbox", "chat": "Chat", "map": "Library", "people": "People", "users": "Users", "connectors": "Connectors", "places": "Places", "records": "Records", "me": "their own pages",
}

// stands says in a word where a ticket is.
var stands = map[string]string{"backlog": "open", "in-progress": "in work", "uat": "in review", "completed": "done", "parked": "parked"}

// inFront is one line of JSON for Agenity itself, "" where nobody knows it. The page says only which project, ticket and
// agent it is: what they are called says the daemon, and what it does not know is left out.
func (s *Server) inFront(ctx context.Context, p *onPage) string {
	if p == nil || inWords[p.Place] == "" {
		return ""
	}
	type ticket struct {
		Number int    `json:"number"`
		Title  string `json:"title,omitempty"`
		Is     string `json:"is,omitempty"`
	}
	is := struct {
		Place   string  `json:"place"`
		Before  bool    `json:"before_this_conversation,omitempty"`
		Project string  `json:"project,omitempty"`
		Lead    string  `json:"lead,omitempty"`
		Ticket  *ticket `json:"ticket,omitempty"`
		Agent   string  `json:"agent,omitempty"`
		At      string  `json:"as_it_was_on,omitempty"`
	}{Place: inWords[p.Place], Before: p.Before}
	project := p.Project
	if one, known := s.rt.Standing(p.Agent); known && !one.Itself() && s.seesAgent(ctx, p.Agent) {
		is.Agent = p.Agent
		project = cmp.Or(one.Team, project)
	}
	if !s.sees(ctx, project) {
		project = ""
	}
	clock := s.rt.PersonsClock(s.who(ctx))
	if repo, names, _ := s.repoOf(project); project != "" && len(names) > 0 {
		is.Project, is.Lead = project, s.resolveTeamLead(project)
		if p.Ticket > 0 {
			if slices.Contains(names, is.Agent) { // without a project each of them can have a repository of its own
				one, _ := s.rt.Standing(is.Agent)
				repo = cmp.Or(s.rt.TicketRepo(one), repo)
			}
			is.Ticket = &ticket{Number: p.Ticket}
			ctx, cancel := context.WithTimeout(ctx, waitsForTickets) // the person waits
			defer cancel()
			if known, _ := s.Scribe.Known(ctx, repo, false, clock); repo != "" {
				if at := slices.IndexFunc(known.Issues, func(i board.Issue) bool { return i.Number == p.Ticket }); at >= 0 {
					is.Ticket.Title, is.Ticket.Is = short(known.Issues[at].Title, 120), stands[known.Issues[at].Column]
				}
			}
		}
	}
	if project == "" && slices.Contains([]string{"home", "inbox", "team", "watch", "projects"}, p.Place) {
		is.Project = "all of them"
	}
	if !p.At.IsZero() {
		is.At = p.At.In(clock.Location()).Format("2 January 2006, 15:04")
	}
	b, _ := json.Marshal(is)
	return string(b)
}

type inFrontKey struct{}

// withPlace lets what is sent with this context say where the person stood, see a2a.Message.Place.
func (s *Server) withPlace(ctx context.Context, to string, p *onPage) context.Context {
	if to != runtime.Itself {
		return ctx
	}
	return context.WithValue(ctx, inFrontKey{}, s.inFront(ctx, p))
}

func placeIn(ctx context.Context) string {
	place, _ := ctx.Value(inFrontKey{}).(string)
	return place
}

// placeOf is what the person had in front of them when they sent this message.
func (all sent) placeOf(message string) string {
	for _, d := range all.of[message] {
		if d.place != "" {
			return d.place
		}
	}
	return ""
}
