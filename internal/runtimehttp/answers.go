package runtimehttp

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// ofNoTeam is the channel of what agents without a team tell the person. It stands in
// every Talk. No team can have such a name, see CheckName.
const ofNoTeam = "#/"

// KeepAnswers returns what to call with something an agent tells the person: it stores it
// in the Talk of the team that the agent has at that moment, beside what the person wrote,
// and says whether it could. The Talk shows howManyRows, so it keeps as many answers. What
// a person wrote is never removed.
func KeepAnswers(rt *runtime.Runtime, channels persistence.ChannelRepository) func(runtime.HumanInboxEntry) bool {
	return func(e runtime.HumanInboxEntry) bool {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ch, err := channelOfAnswer(ctx, rt, channels, e.Team)
		if err != nil { // another one made it at the same moment
			ch, err = channelOfAnswer(ctx, rt, channels, e.Team)
		}
		if err == nil {
			err = channels.SaveMessage(ctx, &persistence.ChannelMessage{
				ID: e.ID, ChannelID: ch.ID, Author: e.From, AuthorID: e.By, Person: e.Person, Private: cmp.Or(e.Private, forEverybody), Body: e.Body, CreatedAt: e.At.UTC()})
		}
		if err != nil && !isKept(ctx, channels, ch, e.ID) { // an agent that is spoken with says the same once more after a restart
			fmt.Fprintf(os.Stderr, "[talk] what %s told the person is there only until the daemon ends: %v\n", e.From, err)
			return false
		}
		if err := channels.KeepNewestAnswers(ctx, ch.ID, howManyRows); err != nil {
			fmt.Fprintf(os.Stderr, "[talk] old answers of agents could not be removed: %v\n", err)
		}
		return true
	}
}

// isKept is whether a message stands in a room already.
func isKept(ctx context.Context, channels persistence.ChannelRepository, in *persistence.Channel, id string) bool {
	if in == nil {
		return false
	}
	rows, err := channels.Messages(ctx, in.ID, howManyRows)
	return err == nil && slices.ContainsFunc(rows, func(m *persistence.ChannelMessage) bool { return m.ID == id })
}

// ToldPerson returns what to call for the last messages of an agent to the person, the oldest
// first. What Agenity itself says in the name of an agent is none of them.
func ToldPerson(channels persistence.ChannelRepository) func(agentID, team string) []runtime.SentMessage {
	return func(agentID, team string) (all []runtime.SentMessage) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		name := ofNoTeam
		if team != "" {
			name = "#" + team
		}
		ch, err := channels.GetByName(ctx, name)
		if err != nil || ch == nil { // nobody has written there yet
			return nil
		}
		rows, err := channels.Messages(ctx, ch.ID, howManyRows)
		if err != nil {
			fmt.Fprintf(os.Stderr, "[talk] what %s told the person cannot be read: %v\n", agentID, err)
		}
		for _, m := range slices.Backward(rows) {
			if m.AuthorID == agentID && !strings.HasPrefix(m.Body, "[shift] ") && !strings.HasPrefix(m.Body, "[passed] ") {
				all = append(all, runtime.SentMessage{From: m.Author, To: "operator", Text: m.Body, At: m.CreatedAt})
			}
		}
		return all
	}
}

func channelOfAnswer(ctx context.Context, rt *runtime.Runtime, channels persistence.ChannelRepository, team string) (*persistence.Channel, error) {
	if team != "" {
		return ensureTeamChannel(ctx, channels, rt, team)
	}
	if ch, err := channels.GetByName(ctx, ofNoTeam); err == nil && ch != nil {
		return ch, nil
	}
	ch := &persistence.Channel{ID: uuid.NewString(), Name: ofNoTeam, Kind: "team", CreatedBy: "operator", CreatedAt: time.Now().UTC(), Visibility: "irc"}
	return ch, channels.Save(ctx, ch)
}

// answersOfNoTeam are the kept answers that stand in every Talk.
func (s *Server) answersOfNoTeam(ctx context.Context) []*persistence.ChannelMessage {
	ch, err := s.ChannelStore.GetByName(ctx, ofNoTeam)
	if err != nil || ch == nil {
		return nil
	}
	all, _ := s.ChannelStore.Messages(ctx, ch.ID, howManyRows)
	return all
}

// authors are the names of the agents that wrote messages, by their IDs: the one that an
// agent has now, and for an agent that is gone its last one. The newest message comes first.
func (s *Server) authors(messages []*persistence.ChannelMessage) map[string]string {
	names := map[string]string{}
	for _, m := range messages {
		if m.AuthorID == "" || names[m.AuthorID] != "" {
			continue
		}
		names[m.AuthorID] = m.Author
		if s.rt != nil {
			if now := s.rt.NameNow(m.AuthorID); now != "" {
				names[m.AuthorID] = now
			}
		}
	}
	return names
}

// ofAgenity are the kinds of lines that stand in the name of an agent, but that Agenity wrote.
var ofAgenity = map[string]bool{"alert:shift": true, "alert:passed": true, theirs: true}

// answerRow is the row of something that an agent told the person, in this version: its kind says who reads it.
func answerRow(id, author, body string, at time.Time) transcriptRow {
	kind := "alert"
	if m := alertKindPrefixRegex.FindStringSubmatch(body); m != nil {
		kind, body = "alert:"+m[1], body[len(m[0]):]
	}
	return transcriptRow{ID: "alert:" + id, Author: author, Body: body, Recipients: []string{"operator"}, CreatedAt: at, Kind: kind, private: forEverybody}
}
