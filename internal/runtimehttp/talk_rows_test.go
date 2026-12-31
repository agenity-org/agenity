package runtimehttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// talkers is a household whose messages are stored as the program does it.
type talkers struct {
	*household
	store     *sqlite.Store
	path      string
	deliverer *runtime.A2ADeliverer
}

func newTalkers(t *testing.T) *talkers { return newTalkersIn(t, true) }

// newTalkersIn gives the daemon the database too, or lets it work with files alone.
func newTalkersIn(t *testing.T, database bool) *talkers {
	t.Helper()
	path := filepath.Join(t.TempDir(), "agenity.db")
	store, err := sqlite.NewStore(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	var given persistence.Store
	if database {
		given = store
	}
	all := &talkers{household: newHouseholdWith(t, given), store: store, path: path}
	all.stores()
	return all
}

// stores lets the household of this moment store its messages.
func (h *talkers) stores() {
	h.deliverer = runtime.NewA2ADeliverer(h.rt)
	h.deliverer.SetTaskStore(h.store.Tasks(), "daemon")
	h.deliverer.OnMessage(RememberMembers(h.rt, h.store.Channels()))
	h.rt.OnAnswer(KeepAnswers(h.rt, h.store.Channels()))
	h.rt.OnStartedAgain(h.deliverer.SendMissed)
	h.person.ChannelStore, h.person.TaskStore, h.person.Deliverer = h.store.Channels(), h.store.Tasks(), h.deliverer
}

// posts lets the person write to a team, and returns what the answer says.
func (h *talkers) posts(team, body string) (got struct {
	ID                                 string
	Recipients, Delivered, Undelivered []string
	ReachedNobody                      bool `json:"reached_nobody"`
}) {
	h.t.Helper()
	rec := h.ask(h.person.teamMessagesHandler, http.MethodPost, "/api/v1/teams/"+team+"/messages", map[string]any{"body": body})
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusCreated {
		h.t.Fatalf("%s: %d %s", team, rec.Code, rec.Body)
	}
	return got
}

// writes lets an agent write to another one, or a person to an agent directly.
func (h *talkers) writes(from, to, body string) {
	h.t.Helper()
	if _, err := h.deliverer.Deliver(h.t.Context(), a2a.Message{Role: "user", Kind: "message", From: from, ContextID: to, Parts: []a2a.Part{{Kind: "text", Text: body}}}); err != nil {
		h.t.Fatal(err)
	}
}

// talk is what stands in the Talk of a team, the oldest first, each with what became of it.
func (h *talkers) talk(team string) (all []string) {
	h.t.Helper()
	rec := h.ask(h.person.teamMessagesHandler, http.MethodGet, "/api/v1/teams/"+team+"/messages", nil)
	return h.lines(rec.Body.Bytes(), "")
}

func (h *talkers) lines(body []byte, team string) (all []string) {
	h.t.Helper()
	var got struct {
		Messages []struct {
			Author, Body, Team             string
			Delivered, Undelivered, Failed []string
			ReachedNobody                  bool `json:"reached_nobody"`
		}
	}
	if err := json.Unmarshal(body, &got); err != nil {
		h.t.Fatalf("%v: %s", err, body)
	}
	for _, m := range slices.Backward(got.Messages) {
		if team != "" && m.Team != team || strings.HasSuffix(m.Body, "exited (code -1)") { // that stands everywhere
			continue
		}
		line := m.Author + ": " + m.Body
		for i, names := range [][]string{m.Delivered, m.Failed, m.Undelivered} {
			slices.Sort(names)
			if len(names) > 0 {
				line += []string{" | delivered ", " | failed ", " | not delivered "}[i] + strings.Join(names, ",")
			}
		}
		if m.ReachedNobody {
			line += " | nobody"
		}
		all = append(all, line)
	}
	return all
}

// stands checks the Talk of each team, alone and in the answer for all teams.
func (h *talkers) stands(when string, want map[string][]string) {
	h.t.Helper()
	rec := h.ask(h.person.transcriptMultiTeamHandler, http.MethodGet, "/api/v1/transcript?teams=all", nil)
	for team, lines := range want {
		if got := h.talk(team); !slices.Equal(got, lines) {
			h.t.Errorf("%s, the Talk of %s:\n  %s\nwant\n  %s", when, team, strings.Join(got, "\n  "), strings.Join(lines, "\n  "))
		}
		if got := h.lines(rec.Body.Bytes(), team); !slices.Equal(got, lines) {
			h.t.Errorf("%s, %s in the Talk of all teams:\n  %s\nwant\n  %s", when, team, strings.Join(got, "\n  "), strings.Join(lines, "\n  "))
		}
	}
}

// What a person writes to a team stands in the Talk of that team, once, and says whom it
// has reached.
func TestAMessageStandsOnceInItsTeam(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.asked("bob", "one", "qa-engineer")
	h.asked("cat", "two", "tech-lead")
	if _, _, err := h.rt.CreateTeam("empty", "", runtime.TopologyMesh); err != nil {
		t.Fatal(err)
	}
	h.posts("one", "for the lead")
	h.posts("one", "@everyone hello")
	h.posts("two", "hello")
	h.posts("two", "hello")
	h.posts("two", "@bob from the team two")
	h.fails("bob")
	if got := h.posts("one", "@everyone again, @operator too"); !slices.Equal(got.Delivered, []string{"ann"}) || !slices.Equal(got.Undelivered, []string{"bob"}) || got.ReachedNobody {
		t.Errorf("the answer: %+v", got)
	}
	if got := h.posts("one", "@zoe are you there?"); !slices.Equal(got.Undelivered, []string{"zoe"}) {
		t.Errorf("the answer: %+v", got)
	}
	h.posts("one", "a note for @operator")
	if _, err := h.deliverer.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "ann", ContextID: "bob", Parts: []a2a.Part{{Kind: "text", Text: "bob?"}}}); err == nil {
		t.Error("bob gets it, and has ended")
	}
	for _, body := range []string{"is anybody there?", "@everyone hello?"} {
		if got := h.posts("empty", body); !got.ReachedNobody || len(got.Recipients)+len(got.Delivered)+len(got.Undelivered) > 0 {
			t.Errorf("%s: the answer: %+v", body, got)
		}
	}
	want := map[string][]string{
		"one": {
			"operator: for the lead | delivered ann", "operator: @everyone hello | delivered ann,bob",
			"operator: @everyone again, @operator too | delivered ann | not delivered bob", "operator: @zoe are you there? | not delivered zoe",
			"operator: a note for @operator", "ann: bob? | not delivered bob",
		},
		"two":   {"operator: hello | delivered cat", "operator: hello | delivered cat", "operator: @bob from the team two | delivered bob"},
		"empty": {"operator: is anybody there? | nobody", "operator: @everyone hello? | nobody"},
	}
	h.stands("at once", want)

	// The work on one fails later, and the agents end.
	tasks, err := h.store.Tasks().List(t.Context(), persistence.TaskListOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if err := a2a.TransitionTask(tasks[0], a2a.TaskStateFailed, "it ended"); err != nil {
		t.Fatal(err)
	}
	if err := h.store.Tasks().Save(t.Context(), tasks[0]); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"ann", "bob", "cat"} {
		if err := h.rt.Stop(name); err != nil {
			t.Fatal(err)
		}
	}
	want["one"][0] = "operator: for the lead | failed ann"
	h.stands("when all have ended", want)

	// Many others come after it: what did not arrive is still told.
	for i := range howManyTasksThen {
		id := fmt.Sprintf("later-%03d", i)
		blob, _ := json.Marshal(map[string]any{"contextId": "x", "chepherd_channels": []string{"elsewhere"}, "parts": []any{map[string]string{"kind": "text", "text": id}}})
		if err := h.store.Tasks().Save(t.Context(), &persistence.Task{ID: id, RunnerSID: "daemon", State: string(a2a.TaskStateCompleted), InputBlob: blob}); err != nil {
			t.Fatal(err)
		}
	}
	h.stands("after many others", map[string][]string{"empty": want["empty"], "two": {"operator: hello", "operator: hello", "operator: @bob from the team two"}, "one": {
		"operator: for the lead | failed ann", "operator: @everyone hello",
		"operator: @everyone again, @operator too | not delivered bob", "operator: @zoe are you there? | not delivered zoe", "operator: a note for @operator", "ann: bob? | not delivered bob",
	}})
}

const howManyTasksThen = 200

// A message between two agents stands in the team that they share, once, and in the team
// of each when they share none. It stays there when one of them is moved or ends.
func TestAMessageBetweenAgentsStandsInTheTeamThatTheyShare(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.asked("bob", "one", "qa-engineer")
	h.asked("cat", "two", "tech-lead")
	h.asked("dan", "three", "qa-engineer")
	h.asked("eve", "two", "qa-engineer")
	joins := func(name, team string) {
		t.Helper()
		if rec := h.ask(h.person.membershipsHandler, http.MethodPost, "/api/v1/memberships", map[string]any{"agent": name, "team": team, "role": "worker"}); rec.Code != http.StatusCreated {
			t.Fatal(rec.Body)
		}
	}
	joins("bob", "two") // a guest there
	joins("bob", "three")
	joins("eve", "three")
	h.writes("ann", "bob", "in one")
	h.writes("cat", "bob", "in two, as a guest")
	h.writes("bob", "eve", "in two, that is her own")
	h.writes("ann", "cat", "between one and two")
	h.writes("operator", "bob", "from the person")
	want := map[string][]string{
		"one":   {"ann: in one | delivered bob", "ann: between one and two | delivered cat", "operator: from the person | delivered bob"},
		"two":   {"cat: in two, as a guest | delivered bob", "bob: in two, that is her own | delivered eve", "ann: between one and two | delivered cat"},
		"three": nil,
	}
	h.stands("at first", want)

	h.moves("bob", "one", "three", "worker")
	if err := h.rt.Stop("cat"); err != nil {
		t.Fatal(err)
	}
	h.stands("later", want)
	h.writes("bob", "dan", "in three")
	h.writes("ann", "bob", "between one and three")
	want["one"] = append(want["one"], "ann: between one and three | delivered bob")
	want["three"] = []string{"bob: in three | delivered dan", "ann: between one and three | delivered bob"}
	h.stands("after the move", want)
}

// moves is what the page does when a person drags an agent into another team.
func (h *talkers) moves(name, from, to, role string) {
	h.t.Helper()
	h.takesOut(name, from)
	if rec := h.ask(h.person.membershipsHandler, http.MethodPost, "/api/v1/memberships", map[string]any{"agent": name, "team": to, "role": role}); rec.Code != http.StatusCreated {
		h.t.Fatal(rec.Body)
	}
}

func (h *talkers) takesOut(name, team string) {
	h.t.Helper()
	rec := h.ask(h.person.membershipsHandler, http.MethodDelete, "/api/v1/memberships?agent="+name+"&team="+team, nil)
	if !strings.Contains(rec.Body.String(), "true") {
		h.t.Fatalf("%s is not taken out of %s: %s", name, team, rec.Body)
	}
}

// What stands in the database from before reads right too: the messages, and the tasks of
// which nobody wrote down what they are.
func TestTheTalkOfAnEarlierVersion(t *testing.T) {
	h := newTalkers(t)
	at := time.Now().UTC().Add(-time.Hour)
	channels := map[string]string{}
	members := func(team string, names ...string) {
		t.Helper()
		channels[team] = "channel-" + team
		if err := h.store.Channels().Save(t.Context(), &persistence.Channel{ID: channels[team], Name: "#" + team, Kind: "team", CreatedAt: at}); err != nil {
			t.Fatal(err)
		}
		for _, name := range append(names, "operator") {
			if err := h.store.Channels().AddMember(t.Context(), &persistence.ChannelMember{ChannelID: channels[team], Member: name, JoinedAt: at}); err != nil {
				t.Fatal(err)
			}
		}
	}
	members("one", "ann", "bob")
	members("two", "cat", "dan") // dan has ended long ago
	members("gone", "zed")
	n := 0
	message := func(team, body string, mentions ...string) {
		t.Helper()
		n++
		at = at.Add(2 * time.Minute)
		if err := h.store.Channels().SaveMessage(t.Context(), &persistence.ChannelMessage{ID: fmt.Sprint("m", n), ChannelID: channels[team], Author: "operator", Body: body, Mentions: mentions, CreatedAt: at}); err != nil {
			t.Fatal(err)
		}
	}
	task := func(after time.Duration, from, to, body string, state a2a.TaskState) {
		t.Helper()
		n++
		in, _ := json.Marshal(map[string]any{"role": "user", "kind": "message", "contextId": to, "chepherd_from": from, "parts": []any{map[string]string{"kind": "text", "text": body}}})
		out, _ := json.Marshal(map[string]any{"status": map[string]any{"state": state}})
		if err := h.store.Tasks().Save(t.Context(), &persistence.Task{ID: fmt.Sprintf("t%03d", n), RunnerSID: "daemon", State: string(state), InputBlob: in, OutputBlob: out, CreatedAt: at.Add(after)}); err != nil {
			t.Fatal(err)
		}
	}
	const works, failed = a2a.TaskStateWorking, a2a.TaskStateFailed
	message("one", "hello") // to the lead
	task(time.Millisecond, "operator", "ann", "hello", works)
	message("two", "hello")
	task(time.Millisecond, "operator", "cat", "hello", works)
	message("one", "@everyone hello", "everyone")
	task(time.Millisecond, "operator", "ann", "@everyone hello", works)
	task(200*time.Millisecond, "operator", "bob", "@everyone hello", works)
	task(210*time.Millisecond, "operator", "bob", "@everyone hello", failed)
	message("two", "@ann look", "ann")
	task(time.Millisecond, "operator", "ann", "@ann look", works)
	message("one", "@zoe hello", "zoe") // she did not run, and there was no task
	message("gone", "to a team that is no more", "zed")
	task(time.Millisecond, "operator", "zed", "to a team that is no more", works)
	at = at.Add(5 * time.Minute)
	task(0, "operator", "bob", "hello", works) // the same words, directly
	task(time.Second, "ann", "bob", "in one", works)
	task(2*time.Second, "ann", "cat", "between one and two", works)
	task(3*time.Second, "dan", "cat", "in two", works)
	task(3010*time.Millisecond, "ann", "bob", "lost", works) // he had ended, and there are two
	task(3020*time.Millisecond, "ann", "bob", "lost", failed)
	task(4*time.Second, "operator", "dan", "directly", works)
	task(5*time.Second, "ann", "dan", "go on", works) // he got it, and had ended half a minute later
	task(35*time.Second, "ann", "dan", "go on", failed)

	h.asked("ann", "one", "tech-lead")
	h.asked("bob", "one", "qa-engineer")
	h.asked("cat", "two", "tech-lead")
	want := map[string][]string{
		"one": {
			"operator: hello | delivered ann", "operator: @everyone hello | delivered ann | not delivered bob", "operator: @zoe hello",
			"operator: hello | delivered bob", "ann: in one | delivered bob", "ann: between one and two | delivered cat", "ann: lost | not delivered bob",
			"ann: go on | delivered dan", "ann: go on | not delivered dan",
		},
		"two": {
			"operator: hello | delivered cat", "operator: @ann look | delivered ann",
			"ann: between one and two | delivered cat", "dan: in two | delivered cat", "operator: directly | delivered dan",
			"ann: go on | delivered dan", "ann: go on | not delivered dan",
		},
	}
	h.stands("in the first look", want)
	h.posts("one", "hello")
	want["one"] = append(want["one"], "operator: hello | delivered ann")
	h.stands("with a new one", want)
	for _, name := range []string{"ann", "bob", "cat"} {
		if err := h.rt.Stop(name); err != nil {
			t.Fatal(err)
		}
	}
	h.stands("when the agents have ended", want)
}

// A person moves an agent, or takes it out of its team. Everybody who asks who is in the
// team gets the same answer: @everyone, the list of the agents, the text for the others.
func TestAMovedAgentIsInItsNewTeam(t *testing.T) {
	for how, move := range map[string]func(h *talkers, name, from, to, role string){
		"by the page": (*talkers).moves,
		"by a tool": func(h *talkers, name, _, to, role string) {
			h.t.Helper()
			if err := h.rt.Assign(name, to, runtime.Role(role)); err != nil {
				h.t.Fatal(err)
			}
		},
	} {
		t.Run(how, func(t *testing.T) {
			h := newTalkers(t)
			h.asked("ann", "one", "tech-lead")
			h.asked("bob", "one", "qa-engineer")
			h.asked("cat", "two", "tech-lead")
			check := func(when string, one, two []string, bob string) {
				t.Helper()
				for team, want := range map[string][]string{"one": one, "two": two} {
					got := h.posts(team, "@everyone "+when)
					slices.Sort(got.Delivered)
					if !slices.Equal(got.Delivered, want) || len(got.Undelivered) > 0 {
						t.Errorf("%s: @everyone in %s reaches %q and not %q, want %q", when, team, got.Delivered, got.Undelivered, want)
					}
					members := h.rt.TeamMembers(team)
					slices.Sort(members)
					if !slices.Equal(members, want) {
						t.Errorf("%s: in %s are %q, want %q", when, team, members, want)
					}
					peers, _ := h.call("ann", "list_peers", map[string]any{"team": team})
					if strings.Contains(peers, `"bob"`) != slices.Contains(want, "bob") {
						t.Errorf("%s: the peers in %s are %s", when, team, peers)
					}
				}
				if got := fmt.Sprint(h.agents()["bob"]["team"], " ", h.agents()["bob"]["role"]); got != bob {
					t.Errorf("%s: the list shows bob as %q, want %q", when, got, bob)
				}
			}
			check("at first", []string{"ann", "bob"}, []string{"cat"}, "one qa-engineer")
			move(h, "bob", "one", "two", "worker")
			check("after the move", []string{"ann"}, []string{"bob", "cat"}, "two worker")
			move(h, "bob", "two", "one", "reviewer")
			check("back again", []string{"ann", "bob"}, []string{"cat"}, "one reviewer")
			h.takesOut("bob", "one")
			check("in no team", []string{"ann"}, []string{"cat"}, " worker")
			if rec := h.ask(h.person.teamByName, http.MethodDelete, "/api/v1/teams/one", nil); rec.Code != http.StatusBadRequest {
				t.Errorf("a team with ann in it is deleted: %s", rec.Body)
			}
			move(h, "ann", "one", "two", "worker")
			if rec := h.ask(h.person.teamByName, http.MethodDelete, "/api/v1/teams/one", nil); rec.Code != http.StatusOK {
				t.Errorf("a team that all have left cannot be deleted: %s", rec.Body)
			}
			h.takesOut("ann", "two")
			if got := h.rt.TeamMembers("one"); len(got) > 0 {
				t.Errorf("in the deleted team are %q", got)
			}
		})
	}
}

// What an agent tells the person stands in the team that it had then, also when it has
// ended, and nothing is lost of what no agent of a team says.
func TestWhatAnAgentTellsThePersonStandsInItsTeam(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.asked("cat", "two", "tech-lead")
	h.rt.HumanInbox("ann", "[question] which one?")
	h.rt.HumanInbox("runtime", "[failure] for all")
	h.moves("ann", "one", "two", "worker")
	h.rt.HumanInbox("ann", "from here now")
	want := map[string][]string{"one": {"ann: which one?", "runtime: for all"}, "two": {"runtime: for all", "ann: from here now"}}
	h.stands("after the move", want)
	if err := h.rt.Stop("ann"); err != nil {
		t.Fatal(err)
	}
	h.stands("when it has ended", want)
}

// A team keeps its Talk when a person gives it another name.
func TestARenamedTeamKeepsItsTalk(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.asked("bob", "one", "qa-engineer")
	h.posts("one", "hello")
	h.writes("ann", "bob", "done")
	h.rt.HumanInbox("ann", "it is done")
	if rec := h.ask(h.person.teamByName, http.MethodPatch, "/api/v1/teams/one", map[string]any{"new_name": "first"}); rec.Code != http.StatusOK {
		t.Fatal(rec.Body)
	}
	h.stands("under the new name", map[string][]string{"first": {"operator: hello | delivered ann", "ann: done | delivered bob", "ann: it is done"}})
	h.posts("first", "@everyone hello")
	h.stands("and after it", map[string][]string{"first": {
		"operator: hello | delivered ann", "ann: done | delivered bob", "ann: it is done", "operator: @everyone hello | delivered ann,bob"}})
}

// The name of a team that nobody made, and in which agents are, is in use: its Talk stays.
func TestATeamDoesNotGetTheNameOfOneWithAgents(t *testing.T) {
	h := newTalkers(t)
	if _, _, err := h.rt.Spawn(runtime.SpawnSpec{Name: "solo", AgentSlug: "sovereign-shell", Team: "default", Cwd: filepath.Join(h.repos, "a"), ByPerson: true}); err != nil {
		t.Fatal(err)
	}
	h.container()
	h.asked("ann", "one", "tech-lead")
	h.posts("default", "in default")
	h.posts("one", "in one")
	if rec := h.ask(h.person.teamByName, http.MethodPatch, "/api/v1/teams/one", map[string]any{"new_name": "default"}); rec.Code != http.StatusBadRequest {
		t.Errorf("%d %s", rec.Code, rec.Body)
	}
	for team, want := range map[string]string{"default": "operator: in default | delivered solo", "one": "operator: in one | delivered ann"} {
		if got := h.talk(team); !slices.Equal(got, []string{want}) {
			t.Errorf("the Talk of %s is %q, want %q", team, got, want)
		}
	}
}

// When nobody leads, the agents of the team come before a guest who is older.
func TestAGuestComesAfterTheAgentsOfTheTeam(t *testing.T) {
	h := newTalkers(t)
	h.asked("old", "one", "backend-developer")
	h.asked("own", "two", "qa-engineer")
	if _, err := h.rt.JoinTeam("old", "two", "worker", ""); err != nil {
		t.Fatal(err)
	}
	h.leads("two", "own", "with a guest")
	h.leads("one", "old", "at home")
	if err := h.rt.Stop("own"); err != nil {
		t.Fatal(err)
	}
	h.leads("two", "old", "alone")
}

// A message between two that are in no team stands in every Talk: else nobody sees it.
func TestAMessageOutsideOfAllTeamsIsSeen(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.asked("cat", "two", "tech-lead")
	h.asked("bob", "one", "qa-engineer")
	h.takesOut("bob", "one")
	h.writes("operator", "bob", "to one in no team")
	h.writes("bob", "ann", "from one in no team")
	if _, err := h.deliverer.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: "gone", Parts: []a2a.Part{{Kind: "text", Text: "to nobody"}}}); err == nil {
		t.Error("there is somebody")
	}
	h.stands("at once", map[string][]string{
		"one": {"operator: to one in no team | delivered bob", "bob: from one in no team | delivered ann", "operator: to nobody | not delivered gone"},
		"two": {"operator: to one in no team | delivered bob", "operator: to nobody | not delivered gone"},
	})
}

// What was written in a Talk is there as long as in 0.11.0, which filled up with the tasks.
func TestATalkShowsManyMessages(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.posts("one", "the last one")
	ch, err := h.store.Channels().GetByName(t.Context(), "#one")
	if err != nil {
		t.Fatal(err)
	}
	for i := range 150 {
		if err := h.store.Channels().SaveMessage(t.Context(), &persistence.ChannelMessage{ID: fmt.Sprint("before-", i), ChannelID: ch.ID, Author: "operator", Body: fmt.Sprint("number ", i), CreatedAt: time.Now().UTC().Add(-time.Duration(i+1) * time.Minute)}); err != nil {
			t.Fatal(err)
		}
	}
	if got := h.talk("one"); len(got) != 151 || got[150] != "operator: the last one | delivered ann" {
		t.Errorf("%d messages, the last is %q", len(got), got[len(got)-1])
	}
}

// A team gets the name of one that was deleted: it keeps its own Talk, and the other one
// does not come back with the name.
func TestARenamedTeamKeepsItsTalkUnderAnOldName(t *testing.T) {
	h := newTalkers(t)
	for _, name := range []string{"ann", "bob"} { // twice, so that the name is free twice
		h.asked(name, "one", "tech-lead")
		h.posts("one", "in the first team, by "+name)
		if err := h.rt.Stop(name); err != nil {
			t.Fatal(err)
		}
		if rec := h.ask(h.person.teamByName, http.MethodDelete, "/api/v1/teams/one", nil); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
		h.asked("lead-of-"+name, "team-of-"+name, "tech-lead")
		h.posts("team-of-"+name, "from "+name)
		if rec := h.ask(h.person.teamByName, http.MethodPatch, "/api/v1/teams/team-of-"+name, map[string]any{"new_name": "one"}); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
		h.posts("one", "after it")
		h.stands("under the name of a deleted team", map[string][]string{"one": {
			"operator: from " + name + " | delivered lead-of-" + name, "operator: after it | delivered lead-of-" + name}})
		// One in which nobody has written yet gets the name after it.
		if rec := h.ask(h.person.teamByName, http.MethodPatch, "/api/v1/teams/one", map[string]any{"new_name": "now-" + name}); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
		h.asked("own-"+name, "one", "tech-lead")
		h.posts("one", "in the one after it")
		if err := h.rt.Stop("own-" + name); err != nil {
			t.Fatal(err)
		}
		if rec := h.ask(h.person.teamByName, http.MethodDelete, "/api/v1/teams/one", nil); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
		h.asked("silent-"+name, "silent-"+name, "tech-lead")
		if rec := h.ask(h.person.teamByName, http.MethodPatch, "/api/v1/teams/silent-"+name, map[string]any{"new_name": "one"}); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
		h.stands("nobody has written there", map[string][]string{"one": nil, "now-" + name: {
			"operator: from " + name + " | delivered lead-of-" + name, "operator: after it | delivered lead-of-" + name}})
		for _, agent := range []string{"lead-of-", "silent-"} {
			if err := h.rt.Stop(agent + name); err != nil {
				t.Fatal(err)
			}
		}
		if rec := h.ask(h.person.teamByName, http.MethodDelete, "/api/v1/teams/one", nil); rec.Code != http.StatusOK {
			t.Fatal(rec.Body)
		}
	}
}

// After a restart the person reads one line in the Talk of a team, and not what Agenity tells each
// agent. What an agent has told the person says whether it has answered, and that line does not.
func TestThePersonReadsOneLineAfterARestart(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.asked("bob", "one", "qa-engineer")
	h.asked("cat", "two", "tech-lead")
	h.posts("one", "Make a page")
	h.rt.HumanInbox("bob", "I look at it.")
	h.rt.HumanInbox("ann", "It is begun.")
	h.rt.HumanInbox("ann", "[question] Which colour?")
	h.rt.HumanInbox("ann", "[shift] Agenity was interrupted. The work goes on where it was.")
	h.rt.HumanInbox("cat", "Elsewhere.")
	if err := h.deliverer.TellToGoOn("ann", "This is Agenity. Go on where you stopped."); err != nil {
		t.Fatal(err)
	}
	h.stands("after a restart", map[string][]string{"two": {"cat: Elsewhere."}, "one": {
		"operator: Make a page | delivered ann", "bob: I look at it.", "ann: It is begun.", "ann: Which colour?", "ann: Agenity was interrupted. The work goes on where it was.",
	}})
	is, _ := h.rt.Get("ann")
	if is == nil {
		t.Fatal("ann does not run")
	}
	_, info := h.rt.Get("ann")
	var told []string
	for _, m := range ToldPerson(h.store.Channels())(info.AgentID, "one") {
		if !runtime.IsPerson(m.To) || m.At.IsZero() {
			t.Errorf("to %q at %v", m.To, m.At)
		}
		told = append(told, m.From+": "+m.Text)
	}
	if want := []string{"ann: It is begun.", "ann: [question] Which colour?"}; !slices.Equal(told, want) {
		t.Errorf("ann has told the person %q, want %q", told, want)
	}
	if got := ToldPerson(h.store.Channels())(info.AgentID, "nobody"); got != nil {
		t.Errorf("in a team without a Talk: %v", got)
	}
	last := h.deliverer.Talked()
	if n := len(last); n != 2 || last[0].From != "operator" || last[0].To != "ann" || last[0].Text != "Make a page" || last[1].From != "daemon" || last[1].Failed || last[1].ID == "" {
		t.Errorf("the messages of the agents: %+v", last)
	}
	if _, unread := h.rt.WorksForTest("ann"); !slices.Equal(unread, []string{last[0].ID}) {
		t.Errorf("ann has not read %v, want the message of the person alone", unread)
	}
}
