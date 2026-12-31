package runtimehttp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/google/uuid"
)

// Which message stands in which Talk (the transcript of a team).
//
// What somebody writes to a team stands in the channel of that team, once. A task carries
// it to each agent. Such a task names the message, and it is no row of its own: its state
// is told at the message. What one agent sends another stands only in a task, and the task
// says in the Talk of which teams. That is decided once, when it is sent, and an agent that
// is moved later, renamed or stopped does not take it along.
//
// Version 0.11.0 and those before wrote neither into a task. There it is found out when
// somebody reads (before).

// place is who takes part in a message: its own team, and all that it is in. A person has
// none, and neither has a name that nobody knows.
type place struct {
	own   string
	teams []string
}

// placeOf is the place of an agent or of a registered peer, given by its name or the ID of
// its session.
func placeOf(rt *runtime.Runtime, name string) place {
	if rt == nil || runtime.IsPerson(name) {
		return place{}
	}
	if _, info := rt.GetByContextID(name); info != nil {
		name = info.Name
	}
	if is, known := rt.Standing(name); known {
		return place{is.Team, is.Teams}
	}
	if peers := rt.Peers(); peers != nil {
		name, _, _ = strings.Cut(strings.TrimPrefix(name, "@"), "/")
		if p, known := peers.Get(name); known && p.Team != "" {
			return place{p.Team, []string{p.Team}}
		}
	}
	return place{}
}

// talksOf are the teams in whose Talk a message between two stands: one team that both are
// in, and that is the own team of one of them when it can be. When there is none, it is the
// own team of each. When neither is in a team there is none, and the message stands in every
// Talk, as what the program itself tells the person does: else nobody would see it.
func talksOf(from, to place) []string {
	both := func(team string) bool { return slices.Contains(from.teams, team) && slices.Contains(to.teams, team) }
	for _, team := range append([]string{from.own, to.own}, slices.Sorted(slices.Values(from.teams))...) {
		if both(team) {
			return []string{team}
		}
	}
	return slices.DeleteFunc([]string{from.own, to.own}, func(team string) bool { return team == "" })
}

// RememberMembers returns what to call with who writes a message and who gets it. It
// returns the IDs of the channels in whose Talk the message stands, nil when they cannot be
// read. Such a channel keeps the members that its team has at that moment.
func RememberMembers(rt *runtime.Runtime, channels persistence.ChannelRepository) func(ctx context.Context, from, to string) []string {
	return func(ctx context.Context, from, to string) []string {
		ids := []string{}
		for _, team := range talksOf(placeOf(rt, from), placeOf(rt, to)) {
			ch, err := ensureTeamChannel(ctx, channels, rt, team)
			if err != nil {
				fmt.Fprintf(os.Stderr, "[talk] the channel of the team %s: %v\n", team, err)
				return nil
			}
			ids = append(ids, ch.ID)
		}
		return ids
	}
}

// sent is what the stored tasks say.
type sent struct {
	of  map[string][]delivery // of a message in the Talk of a team, by its ID
	own []direct
}

// delivery is what became of a message with one recipient.
type delivery struct {
	to              string // "" when there was none
	reached, failed bool
	place           string // see a2a.Message.Place
}

// direct is a message that stands only in its task.
type direct struct {
	row             transcriptRow
	channels, teams []string // the teams when the task does not name the channels
}

func (d direct) in(ch *persistence.Channel, team string) bool {
	return len(d.teams)+len(d.channels) == 0 || slices.Contains(d.teams, team) || ch.ID != "" && slices.Contains(d.channels, ch.ID)
}

// howManyTasks are read for the Talk: the newest ones, and as many that failed, so that a
// message does not lose its note when many others came after it. Of what was written in one
// Talk, by the person and by agents to the person, howManyRows are shown: a task that
// carries such a message is no row, so it cannot stand in for it.
const (
	howManyTasks = 200
	howManyRows  = 500
)

// readSent reads the tasks for the Talk of all teams.
func (s *Server) readSent(ctx context.Context) sent {
	all := sent{of: map[string][]delivery{}}
	if s.TaskStore == nil {
		return all
	}
	// Newest:true — without it List orders by ascending UUIDv7 id, so the limit returns
	// the OLDEST tasks and recent messages vanish from the Talk once there are more.
	tasks, err := s.TaskStore.List(ctx, persistence.TaskListOpts{Limit: howManyTasks, Newest: true})
	if err != nil {
		return all
	}
	if len(tasks) == howManyTasks {
		failed, _ := s.TaskStore.List(ctx, persistence.TaskListOpts{State: string(a2a.TaskStateFailed), Limit: howManyTasks, Newest: true})
		for _, f := range failed {
			if !slices.ContainsFunc(tasks, func(t *persistence.Task) bool { return t.ID == f.ID }) {
				tasks = append(tasks, f)
			}
		}
	}
	var old *before
	missed := map[string]time.Time{} // when an old message did not get there
	for _, t := range tasks {
		var msg a2a.SavedMessage
		if json.Unmarshal(t.InputBlob, &msg) != nil {
			continue
		}
		body := ""
		for _, p := range msg.Parts {
			if p.Kind == "text" {
				body = p.Text
				break
			}
		}
		if body == "" {
			continue
		}
		var was struct {
			Status struct{ State a2a.TaskState }
		}
		_ = json.Unmarshal(t.OutputBlob, &was)
		d := delivery{to: msg.ContextID, failed: t.State == string(a2a.TaskStateFailed), place: msg.Place}
		// That it never got there is written with the task itself, and not later.
		d.reached = was.Status.State != a2a.TaskStateFailed && was.Status.State != a2a.TaskStateRejected
		if msg.Talk != "" {
			d.to, _, _ = strings.Cut(strings.TrimPrefix(d.to, "@"), "/") // a peer behind the hub
			all.of[msg.Talk] = append(all.of[msg.Talk], d)
			continue
		}
		if d.to == "" {
			d.to = t.RunnerSID
		}
		m := direct{channels: msg.Channels}
		if msg.Channels == nil {
			if old == nil {
				old = s.readBefore(ctx)
			}
			// 0.11.0 stored two tasks of a message that an agent could not get because it had
			// ended. The later one says so, and it came at once: two that lie further apart
			// are two messages.
			this := msg.From + "\x00" + d.to + "\x00" + body
			if at, is := missed[this]; is && d.reached && at.Sub(t.CreatedAt) < 5*time.Second {
				delete(missed, this)
				continue
			} else if !d.reached {
				missed[this] = t.CreatedAt
			}
			if of := old.delivers(t, msg.From, d.to, body); of != "" {
				all.of[of] = append(all.of[of], d)
				continue
			}
			m.teams = talksOf(old.place(s.rt, msg.From, t.CreatedAt), old.place(s.rt, d.to, t.CreatedAt))
		}
		author := msg.From
		if author == "" {
			author = msg.Role
		}
		if author == "" {
			author = "?"
		}
		if author == runtime.Itself {
			body = strings.TrimSuffix(body, endsHere) // that is for the agent alone
		}
		m.row = transcriptRow{ID: "task:" + t.ID, Author: author, Body: body, Recipients: []string{d.to}, CreatedAt: t.CreatedAt, Kind: "message", person: msg.Person, private: msg.Private}
		m.row.became(d)
		all.own = append(all.own, m)
	}
	return all
}

// became notes on a row what became of it with one recipient.
func (row *transcriptRow) became(d delivery) {
	switch {
	case d.to == "":
		row.ReachedNobody = true
	case !d.reached:
		row.Undelivered = append(row.Undelivered, d.to)
	case d.failed:
		row.Failed = append(row.Failed, d.to)
	default:
		row.Delivered = append(row.Delivered, d.to)
	}
}

// state notes on the row of m whom it has reached. A row says nothing of somebody of whom
// no task is known: 0.11.0 stored none for an agent that did not run, nor for a peer.
func (all sent) state(row *transcriptRow, m *persistence.ChannelMessage) {
	names := map[string]bool{}
	for _, d := range slices.Backward(all.of[m.ID]) { // in the order in which they were sent
		if !names[d.to] {
			row.became(d)
			names[d.to] = true
		}
	}
	if len(names) > 0 {
		row.Recipients = slices.Concat(row.Delivered, row.Failed, row.Undelivered)
	}
}

// toLead says whether a person wrote m to the team and to nobody by name.
func toLead(m *persistence.ChannelMessage) bool {
	return (m.Author == "operator" || m.Author == "") && len(m.Mentions) == 0
}

// forAgents says whether m is for the agents of a team, whoever they are.
func forAgents(m *persistence.ChannelMessage) bool {
	return toLead(m) || slices.ContainsFunc(m.Mentions, toMany)
}

// toMany says whether a mention is for all who are in a team. See resolveRecipients.
func toMany(mention string) bool { return mention == "everyone" || strings.HasPrefix(mention, "team-") }

// became stores what became of a message in a Talk where no Deliverer does so: it is in the
// hands of a peer, or it has reached nobody.
func (s *Server) became(ctx context.Context, msg a2a.Message, state a2a.TaskState) {
	if s.TaskStore == nil {
		return
	}
	id := uuid.Must(uuid.NewV7()).String()
	in, _ := json.Marshal(a2a.SavedMessage{Message: msg, Talk: msg.Talk, Person: msg.Person, Private: msg.Private, Place: msg.Place})
	out, _ := json.Marshal(a2a.Task{ID: id, ContextID: msg.ContextID, Kind: "task", Status: a2a.TaskStatus{State: state}})
	if err := s.TaskStore.Save(ctx, &persistence.Task{ID: id, RunnerSID: "daemon", State: string(state), Method: "message/send", InputBlob: in, OutputBlob: out}); err != nil {
		fmt.Fprintf(os.Stderr, "[talk] what became of a message to %q could not be stored: %v\n", msg.ContextID, err)
	}
}

// before is what tells about the tasks of 0.11.0 and earlier.
type before struct {
	messages []*persistence.ChannelMessage
	joined   map[string][]joined // by the name of the agent
}

type joined struct {
	team string
	at   time.Time
}

func (s *Server) readBefore(ctx context.Context) *before {
	b := &before{joined: map[string][]joined{}}
	if s.ChannelStore == nil {
		return b
	}
	channels, _ := s.ChannelStore.List(ctx)
	for _, ch := range channels {
		team := strings.TrimPrefix(ch.Name, "#")
		members, _ := s.ChannelStore.Members(ctx, ch.ID)
		for _, m := range members {
			if !runtime.IsPerson(m.Member) {
				b.joined[m.Member] = append(b.joined[m.Member], joined{team, m.JoinedAt})
			}
		}
		if s.isTeam(team) { // nobody sees the Talk of another one
			messages, _ := s.ChannelStore.Messages(ctx, ch.ID, howManyRows)
			for _, m := range messages {
				if m.AuthorID == "" { // an agent's answer went to the person, and has no task
					b.messages = append(b.messages, m)
				}
			}
		}
	}
	return b
}

// delivers is the ID of the message in a Talk that a task brought to its recipient, or "".
// The task has the same author and the same text, and was made right after it. A person who
// writes "go on" to an agent directly, an hour after the same in the Talk, wrote another
// message.
func (b *before) delivers(t *persistence.Task, from, to, body string) string {
	var is *persistence.ChannelMessage
	for _, m := range b.messages {
		gap := t.CreatedAt.Sub(m.CreatedAt)
		if m.Author != from || m.Body != body || gap < -time.Second || gap > time.Minute {
			continue
		}
		if len(m.Mentions) > 0 && !slices.Contains(m.Mentions, to) && !slices.ContainsFunc(m.Mentions, toMany) {
			continue
		}
		if is == nil || m.CreatedAt.After(is.CreatedAt) {
			is = m
		}
	}
	if is == nil {
		return ""
	}
	return is.ID
}

// place is where an agent was at a time, as far as that is known: the teams in whose
// channel it stands, and the ones that it is in now.
func (b *before) place(rt *runtime.Runtime, name string, at time.Time) place {
	now := placeOf(rt, name)
	p := place{own: now.own, teams: slices.Clone(now.teams)}
	last := time.Time{}
	for _, j := range b.joined[name] {
		p.teams = append(p.teams, j.team)
		if now.own == "" && (p.own == "" || j.at.After(last) && !j.at.After(at.Add(time.Minute))) {
			p.own, last = j.team, j.at
		}
	}
	return p
}
