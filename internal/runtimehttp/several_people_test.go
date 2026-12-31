package runtimehttp

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/vault"
)

// twoPeople are Ada, whose Agenity it is, and Grace. Each function gives a token with which that person asks.
type twoPeople struct {
	*aboveAll
	ada, grace func() string
	graceID    string
	apart      bool // neither is let into the projects that the other one begins
}

// asked lets Ada start an agent, and Grace orders work in its project too.
func (h *twoPeople) asked(name, team, role string) {
	h.t.Helper()
	h.starts("", team, name, map[string]any{"roles": []string{role}})
}

// begins is asked for a project with a goal, see aboveAll.begins.
func (h *twoPeople) begins(team, lead, goal string) {
	h.t.Helper()
	h.starts("", team, lead, map[string]any{"goal": goal})
}

func (h *twoPeople) sells() (*boardtest.Host, ledger.Log) {
	h.t.Helper()
	defer h.both("shop")
	return h.aboveAll.sells()
}

// starts lets somebody start an agent that works in the folder a or in cwd, as if it were a clone. "" is Ada.
func (h *twoPeople) starts(person, team, name string, with map[string]any) {
	h.t.Helper()
	with["name"], with["agent"], with["team"] = name, "sovereign-shell", team
	if with["cwd"] == nil {
		with["cwd"] = filepath.Join(h.repos, "a")
	}
	body, _ := json.Marshal(with)
	w, r := httptest.NewRecorder(), httptest.NewRequest("POST", "/api/v1/sessions", bytes.NewReader(body))
	h.person.sessionsRoot(w, r.WithContext(h.person.inNameOf(r.Context(), person)))
	if w.Code != 201 {
		h.t.Fatalf("%s: %d %s", name, w.Code, w.Body)
	}
	h.container()
	if h.apart {
		h.itsOwn(name) // the token of the daemon is that of the first person, who is not in each project
	}
	h.both(team)
}

// both lets each of them order work in a project of the other one.
func (h *twoPeople) both(team string) {
	h.t.Helper()
	for _, who := range []string{"", h.graceID} {
		if book := h.rt.Rights(); !h.apart && h.graceID != "" && book.Set(team, who) == rights.None {
			h.works("letting them in", book.Let(team, rights.Who{Person: who, May: rights.Orders}))
		}
	}
}

func (h *twoPeople) lets(team, who string, may rights.Set) {
	h.t.Helper()
	body, _ := json.Marshal(map[string]any{"who": who, "may": may})
	answer(h.t, h.person, h.ada(), "POST", "/api/v1/teams/"+team+"/people", string(body), 200, nil)
}

// theTwo lets both in: "link" is a PC, "company" an installation behind the sign-in of one.
func theTwo(t *testing.T, how string) *twoPeople {
	t.Helper()
	var comes func(subject string) string
	var comesIn func(name string) (token, id string)
	h := &twoPeople{aboveAll: newAboveAll(t, func(s *Server) { // before Agenity itself starts, as in cmd/run.go
		if how == "company" {
			_, comes = atACompany(t, s, "ada")
		} else {
			comesIn = onAPC(t, s)
		}
	})}
	if how == "company" {
		h.ada, h.grace = func() string { return comes("ada") }, func() string { return comes("grace") }
		answer(t, h.person, h.ada(), "GET", "/api/v1/people", "", 200, nil) // she is the first who comes
	} else {
		token, _ := comesIn("Grace")
		h.ada, h.grace = func() string { return firstToken }, func() string { return token }
		answer(t, h.person, h.ada(), "PATCH", "/api/v1/people/me", `{"name":"Ada"}`, 200, nil)
	}
	var is struct{ Me struct{ ID string } }
	answer(t, h.person, h.grace(), "GET", "/api/v1/people", "", 200, &is)
	h.graceID = is.Me.ID
	return h
}

func (h *twoPeople) writes(token, to, text string) {
	h.t.Helper()
	body, _ := json.Marshal(map[string]string{"body": text})
	answer(h.t, h.person, token, "POST", "/api/v1/chats/"+to+"/messages", string(body), 201, nil)
}

// sees is the chat with an agent as this person sees it, the oldest line first.
func (h *twoPeople) sees(token, name string) (lines []string) {
	h.t.Helper()
	var got struct{ Messages []chatRow }
	answer(h.t, h.person, token, "GET", "/api/v1/chats/"+name+"/messages", "", 200, &got)
	for _, m := range got.Messages {
		line := name
		if m.ByPerson {
			if line = "I"; m.By != "" {
				line = m.By
			}
		}
		lines = append(lines, line+": "+m.Body)
	}
	return lines
}

func (h *twoPeople) chatOf(token, name string) chat {
	h.t.Helper()
	var got struct{ Chats []chat }
	answer(h.t, h.person, token, "GET", "/api/v1/chats", "", 200, &got)
	for _, c := range got.Chats {
		if c.Name == name {
			return c
		}
	}
	h.t.Fatalf("no chat with %s in %+v", name, got.Chats)
	return chat{}
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// Two people sign in to one Agenity, and each has a conversation of their own with it: in the list, on its screen, in
// what it knows, and on every other way that there is to ask.
func TestEachPersonSpeaksWithAgenityAlone(t *testing.T) {
	for _, how := range []string{"link", "company"} {
		t.Run(how, func(t *testing.T) {
			h := theTwo(t, how)
			h.can.Store(true)
			h.asked("ann", "shop", "tech-lead")
			const hers, theirs = "bluebird", "redfox"
			h.write(filepath.Join(h.household.home, ".claude/projects/-state-workspaces-agenity-itself/one.jsonl"), `{"type":"user","cwd":"/x","message":{"content":"`+hers+` `+theirs+`"}}`)

			h.writes(h.ada(), runtime.Itself, "what is new, "+hers+"?")
			h.hears("[the person] what is new, " + hers + "?")
			h.writes(h.grace(), runtime.Itself, "good morning, "+theirs)
			if h.heard(theirs) {
				t.Error("it hears the second in the turn of the first")
			}
			h.ends("Nothing, dear " + hers + ".")
			h.hears("[the person] good morning, " + theirs)
			if h.heard(hers) {
				t.Error("the words of the one stand in the conversation with the other")
			}
			if at := h.rt.ItselfSpeaksFor(); at != h.graceID {
				t.Errorf("it speaks for %q", at)
			}
			// Its screen is for the one whose words it shows.
			answer(t, h.person, h.ada(), "GET", "/api/v1/sessions/Agenity/attach", "", 409, nil)
			if w := answer(t, h.person, h.grace(), "GET", "/api/v1/sessions/Agenity/attach", "", 0, nil); w.Code == 409 {
				t.Errorf("she does not see her own: %s", w.Body)
			}
			h.ends("Good morning, " + theirs + ".")
			same(t, "Ada", h.sees(h.ada(), runtime.Itself), "I: what is new, "+hers+"?", "Agenity: Nothing, dear "+hers+".")
			same(t, "Grace", h.sees(h.grace(), runtime.Itself), "I: good morning, "+theirs, "Agenity: Good morning, "+theirs+".")
			if c := h.chatOf(h.ada(), runtime.Itself); c.Unread != 1 || !strings.Contains(c.Last.Text, hers) || c.Team != runtime.Itself {
				t.Errorf("Ada's list says %+v %+v", c, c.Last)
			}
			if c := h.chatOf(h.grace(), runtime.Itself); c.Unread != 1 || !strings.Contains(c.Last.Text, theirs) || c.Team != runtime.Itself {
				t.Errorf("Grace's list says %+v %+v", c, c.Last)
			}
			hooks := h.person.itsHooks(t.Context())
			for person, knows := range map[string]string{"": hers, h.graceID: theirs, runtime.NoPerson: "nothing"} {
				text := hooks.Briefing(person)
				if strings.Contains(text, hers) != (knows == hers) || strings.Contains(text, theirs) != (knows == theirs) {
					t.Errorf("the conversation of %q begins with the words of somebody else, or without its own", person)
				}
			}

			// What an agent asks it, it answers to the agent: in that conversation stands nothing of the two.
			h.aboveAll.writes("ann", runtime.Itself, "what do they say?")
			h.hears("writes to you, and the person does not see it] what do they say?")
			if h.heard(hers) || h.heard(theirs) {
				t.Error("an agent could ask it for the words of a person")
			}
			h.ends("I do not know.")

			h.askEverything(h.grace, hers)
			h.askEverything(h.ada, theirs)
		})
	}
}

// askEverything asks for all that a GET can give, as one person, and looks for words of the other one.
func (h *twoPeople) askEverything(who func() string, secrets ...string) {
	h.t.Helper()
	paths := []string{
		"/api/v1/teams/Agenity/messages", "/api/v1/teams/Agenity%2F" + h.graceID + "/messages", "/api/v1/teams/Agenity/ticket-mentions",
		"/api/v1/transcript?teams=Agenity,Agenity/" + h.graceID, "/api/v1/transcript?teams=all", "/api/v1/chats/Agenity%2F" + h.graceID + "/messages",
		"/api/v1/sessions/Agenity", "/api/v1/sessions/Agenity/peer-status", "/api/v1/sessions/Agenity/attach", "/api/v1/peers", "/api/v1/tasks", "/api/v1/tasks?to=" + runtime.Itself,
	}
	for route := range whoMay {
		r := asIn(route)
		if r.Method != http.MethodGet {
			continue
		}
		paths = append(paths, r.URL.Path)
		for _, name := range []string{runtime.Itself, "ann", "shop"} {
			paths = append(paths, strings.ReplaceAll(strings.ReplaceAll(inBraces.ReplaceAllString(route, name), "GET ", ""), "//", "/"))
		}
	}
	all, err := h.store.Tasks().List(h.t.Context(), persistence.TaskListOpts{Limit: 100})
	if err != nil || len(all) == 0 {
		h.t.Fatalf("%d tasks, %v", len(all), err)
	}
	for _, one := range all {
		paths = append(paths, "/api/v1/tasks/"+one.ID)
	}
	var asked sync.WaitGroup
	free := make(chan struct{}, 16) // side by side, because a stream says what it has and then stays open
	for _, path := range paths {
		token := who()
		free <- struct{}{}
		asked.Go(func() {
			defer func() { <-free }()
			ctx, stop := context.WithTimeout(h.t.Context(), 500*time.Millisecond)
			defer stop()
			r := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
			r.Header.Set("Authorization", "Bearer "+token)
			w := httptest.NewRecorder()
			h.person.Handler().ServeHTTP(w, r)
			for _, secret := range secrets {
				if at := strings.Index(w.Body.String(), secret); at >= 0 {
					h.t.Errorf("%s shows %q, which is for somebody else alone: %.300s", path, secret, w.Body.String()[max(0, at-150):])
				}
			}
		})
	}
	asked.Wait()
}

// A project is common, and each message there says who wrote it. What an agent answers comes back to the one who asked.
func TestAMessageSaysWhoWroteIt(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	h.writes(h.ada(), "ann", "begin")
	h.writes(h.grace(), runtime.Itself, "tell the shop to sell socks")
	h.hears("[the person] tell the shop to sell socks")
	_, err := h.above.PassOn(t.Context(), "ann", "Sell socks.", nil, nil, false)
	h.works("the word of Grace", err)
	h.ends("The shop has it.")
	const went = "(Agenity passed this on, in short: Sell socks.)"
	same(t, "ann, for Ada", h.sees(h.ada(), "ann"), "I: begin", "Grace: "+went)
	same(t, "ann, for Grace", h.sees(h.grace(), "ann"), "Ada: begin", "I: "+went)
	if h.chatOf(h.ada(), "ann").Through || !h.chatOf(h.grace(), "ann").Through {
		t.Error("the answer of ann comes through Agenity to Grace, and not to Ada")
	}
	if last := h.chatOf(h.ada(), "ann").Last; last.By != "Grace" {
		t.Errorf("the list says %+v", last)
	}
	var room struct{ Messages []transcriptRow }
	answer(t, h.person, h.ada(), "GET", "/api/v1/teams/shop/messages", "", 200, &room)
	if n := slices.IndexFunc(room.Messages, func(m transcriptRow) bool { return m.By == "Grace" && strings.Contains(m.Body, "socks") }); n < 0 {
		t.Errorf("the room of the project does not say who it was: %+v", room.Messages)
	}
	h.rt.HumanInbox("ann", "Done: socks.")
	h.hears("tells the person] Done: socks.")
	h.ends("The shop sells socks now.")
	if last := h.sees(h.grace(), runtime.Itself); last[len(last)-1] != "Agenity: The shop sells socks now." {
		t.Errorf("Grace hears %q", last)
	}
	if got := h.sees(h.ada(), runtime.Itself); len(got) > 0 {
		t.Errorf("Ada hears %q", got)
	}
	// What one of them has read is new for the other.
	var got struct{ Messages []chatRow }
	answer(t, h.person, h.ada(), "GET", "/api/v1/chats/ann/messages", "", 200, &got)
	at, _ := json.Marshal(map[string]any{"at": got.Messages[len(got.Messages)-1].At})
	answer(t, h.person, h.ada(), "POST", "/api/v1/chats/ann/read", string(at), 200, nil)
	if a, g := h.chatOf(h.ada(), "ann").Unread, h.chatOf(h.grace(), "ann").Unread; a != 0 || g != 1 {
		t.Errorf("not read yet: Ada %d, Grace %d", a, g)
	}
	// And a conversation aloud of the one does not take the word from the other.
	var talks, since struct{ Talks, Since int64 }
	answer(t, h.person, h.grace(), "POST", "/api/v1/speech/begin", "", 200, &since)
	answer(t, h.person, h.ada(), "GET", "/api/v1/chats", "", 200, &talks)
	if since.Since == 0 || talks.Talks != 0 {
		t.Errorf("Ada's devices fall silent when Grace speaks: %d, %d", since.Since, talks.Talks)
	}
}

// While an agent is in the middle of a step, what two people say for it waits, and arrives as a message of each.
func TestWhatWaitsForAnAgentStaysWithItsPerson(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	h.person.steps = func() map[string]bool { return map[string]bool{"ann": true} }
	passes := func(token, text, short string) {
		t.Helper()
		h.writes(token, runtime.Itself, text)
		h.hears("[the person] " + text)
		_, err := h.above.PassOn(t.Context(), "ann", short, nil, nil, false)
		h.works(text, err)
		h.ends("It waits.")
	}
	passes(h.ada(), "make it blue", "Blue.")
	passes(h.grace(), "make it red", "Red.")
	since, _ := h.person.points.waiting(h.state, h.person.whoIs)
	if len(since) != 2 {
		t.Fatalf("what waits: %v", since)
	}
	for person, not := range map[string]string{"": "Red.", h.graceID: "Blue."} {
		all := h.person.itsProjects(h.person.inNameOf(t.Context(), person), itsLook{when: ago})
		if b, _ := json.Marshal(all[0].Agents[0].Waits); strings.Contains(string(b), not) {
			t.Errorf("in the conversation of %q it reads %s", person, b)
		}
	}
	h.person.steps = func() map[string]bool { return nil }
	h.person.handOverNow(t.Context(), time.Now())
	got := h.sees(h.ada(), "ann")
	slices.Sort(got)
	same(t, "ann, for Ada", got, "Grace: (Agenity passed this on, in short: Red.)", "I: (Agenity passed this on, in short: Blue.)")
}

// Somebody who is taken out is out at once: nothing more happens on their word, their phone is out, and what they
// have connected and written stays.
func TestNothingGoesOnForSomebodyWhoIsOut(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	h.person.Vault, h.person.Phones = v, phonesOf(t, "")
	var key struct{ ID string }
	answer(t, h.person, h.grace(), "POST", "/api/v1/vault", `{"provider":"custom","label":"hers","value":"made-up"}`, 200, &key)
	if err := h.person.People.Own(people.Phone, "a-phone", h.graceID); err != nil {
		t.Fatal(err)
	}
	h.writes(h.grace(), "ann", "I am here")
	h.person.steps = func() map[string]bool { return map[string]bool{"ann": true} }
	h.writes(h.grace(), runtime.Itself, "delete the shop")
	h.hears("[the person] delete the shop")
	_, err = h.above.PassOn(t.Context(), "ann", "Delete it.", nil, nil, false)
	h.works("her word", err)
	h.writes(h.grace(), runtime.Itself, "and quickly")

	token := h.grace()
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/people/"+h.graceID, "", 200, nil)
	answer(t, h.person, token, "GET", "/api/v1/chats", "", 401, nil)
	h.person.steps = func() map[string]bool { return nil }
	h.person.handOverNow(t.Context(), time.Now().Add(time.Hour))
	h.ends("It is done.")
	h.writes(h.ada(), runtime.Itself, "hello")
	h.hears("[the person] hello")
	if h.heard("quickly") {
		t.Error("Agenity goes on with what she said")
	}
	same(t, "ann", h.sees(h.ada(), "ann"), "Grace: I am here")
	if all := h.person.People.Of(people.Phone, h.graceID); len(all) != 0 {
		t.Errorf("her phones: %v", all)
	}
	var keys []struct{ ID, Owner string }
	answer(t, h.person, h.ada(), "GET", "/api/v1/vault", "", 200, &keys)
	if len(keys) != 1 || keys[0].Owner != "Grace" {
		t.Errorf("what she has connected: %+v", keys)
	}
}

// A subscription belongs to the person who has connected it. All agents work on it, and nobody else changes it but the
// first person.
func TestASubscriptionBelongsToWhoConnectedIt(t *testing.T) {
	h := theTwo(t, "link")
	var link struct{ Code string }
	answer(t, h.person, h.ada(), "POST", "/api/v1/people/links", `{}`, 201, &link)
	var in struct{ Token string }
	answer(t, h.person, "", "POST", "/api/v1/people/come-in", `{"code":"`+link.Code+`","name":"Eve"}`, 201, &in)
	eve := func() string { return in.Token }
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	old, err := v.Set("", "custom", "from before", "", "made-up")
	if err != nil {
		t.Fatal(err)
	}
	h.person.Vault = v
	var one struct{ ID string }
	answer(t, h.person, h.grace(), "POST", "/api/v1/vault", `{"provider":"custom","label":"hers","value":"made-up"}`, 200, &one)
	for who, want := range map[string]map[string]string{h.ada(): {old: "", one.ID: "Grace"}, h.grace(): {old: "Ada", one.ID: ""}} {
		var all []struct{ ID, Owner string }
		answer(t, h.person, who, "GET", "/api/v1/vault", "", 200, &all)
		if len(all) != 2 || all[0].Owner != want[all[0].ID] || all[1].Owner != want[all[1].ID] {
			t.Errorf("%+v, want %v", all, want)
		}
	}
	for _, id := range []string{old, one.ID} {
		answer(t, h.person, eve(), "POST", "/api/v1/vault", `{"id":"`+id+`","provider":"custom","label":"x","value":"another"}`, 403, nil)
		answer(t, h.person, eve(), "DELETE", "/api/v1/vault/"+id, "", 403, nil)
		answer(t, h.person, eve(), "PATCH", "/api/v1/claude-accounts/"+id, `{"name":"x"}`, 403, nil)
		answer(t, h.person, eve(), "DELETE", "/api/v1/claude-accounts/"+id, "", 403, nil)
		answer(t, h.person, eve(), "POST", "/api/v1/claude-logins", `{"account":"`+id+`"}`, 403, nil)
	}
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/vault/"+old, "", 403, nil)
	answer(t, h.person, h.grace(), "DELETE", "/api/v1/vault/"+one.ID, "", 200, nil)
	answer(t, h.person, h.ada(), "DELETE", "/api/v1/vault/"+old, "", 200, nil)
}

// When Agenity opens a chat for one person, the page of nobody else moves.
func TestAChatOpensOnlyForWhoAsked(t *testing.T) {
	h := theTwo(t, "link")
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	door := httptest.NewServer(h.person.Handler())
	t.Cleanup(door.Close)
	stream := func(token string) func() string {
		r, err := http.Get(door.URL + "/api/v1/events/stream?token=" + token)
		if err != nil {
			t.Fatal(err)
		}
		all := make(chan string, 1)
		go func() {
			b, _ := io.ReadAll(r.Body)
			all <- string(b)
		}()
		return func() string { _ = r.Body.Close(); return <-all }
	}
	h.writes(h.grace(), runtime.Itself, "I want to speak with ann")
	h.hears("[the person] I want to speak with ann")
	ada, grace := stream(h.ada()), stream(h.grace())
	time.Sleep(100 * time.Millisecond)
	_, err := h.above.Connect(t.Context(), "ann")
	h.works("connect", err)
	time.Sleep(200 * time.Millisecond)
	if got := ada(); strings.Contains(got, "event: connect") || strings.Contains(got, "opens the chat") {
		t.Error("Ada's page opens the chat that Grace has asked for")
	}
	if got := grace(); !strings.Contains(got, "event: connect") {
		t.Errorf("Grace's page does not open it: %s", got)
	}
	var list struct{ Events []runtime.Event }
	answer(t, h.person, h.ada(), "GET", "/api/v1/events", "", 200, &list)
	if slices.ContainsFunc(list.Events, func(e runtime.Event) bool { return e.Kind == "connect" }) {
		t.Error("the list of what happened tells Ada of it")
	}
	// What somebody did says who it was.
	answer(t, h.person, h.grace(), "POST", "/api/v1/sessions/ann/pause", `{"paused":true}`, 200, nil)
	answer(t, h.person, h.ada(), "GET", "/api/v1/events", "", 200, &list)
	if i := slices.IndexFunc(list.Events, func(e runtime.Event) bool { return e.Kind == "agent_paused" }); i < 0 || list.Events[i].By != "Grace" {
		t.Errorf("nobody knows that it was Grace: %+v", list.Events)
	}
}

// Who types in the terminal of a lead has said something too.
func TestATerminalSaysWhoTypes(t *testing.T) {
	h := theTwo(t, "link")
	h.begins("shop", "ann", "Sell socks")
	_, info := h.rt.Get("ann")
	if _, err := h.rt.ProposePlan(runtime.Caller{ID: info.AgentID, Name: "ann"}, runtime.Plan{How: "I do it alone."}); err != nil {
		t.Fatal(err)
	}
	door := httptest.NewServer(h.person.Handler())
	t.Cleanup(door.Close)
	conn, _, err := websocket.DefaultDialer.Dial(strings.Replace(door.URL, "http", "ws", 1)+"/api/v1/sessions/ann/attach?token="+h.grace(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.WriteMessage(websocket.BinaryMessage, []byte("yes\r")); err != nil {
		t.Fatal(err)
	}
	eventually(t, "her word is noted", func() bool {
		_, info := h.rt.Get("ann")
		return info.Plan != nil && slices.Equal(info.Plan.Voices, []string{h.graceID})
	})
}

// All that was there before there were several people belongs to the first one, and the version before finds it again.
func TestWhatWasThereBelongsToTheFirstPerson(t *testing.T) {
	h := newAboveAll(t)
	h.can.Store(true)
	h.asked("ann", "shop", "tech-lead")
	h.writesTo(runtime.Itself, "hello")
	h.hears("[the person] hello")
	h.ends("Good day.")
	h.writesTo("ann", "begin")
	h.rt.HumanInbox("ann", "I begin.")
	before := map[string][]string{runtime.Itself: h.chat(runtime.Itself), "ann": h.chat("ann")}
	if len(before[runtime.Itself]) != 2 || len(before["ann"]) != 2 {
		t.Fatal(before)
	}

	token, grace := onAPC(t, h.person)("Grace")
	two := &twoPeople{aboveAll: h, graceID: grace, ada: func() string { return firstToken }}
	for name, want := range before {
		same(t, name+", for the first person", two.sees(firstToken, name), want...)
	}
	same(t, "Agenity, for somebody new", two.sees(token, runtime.Itself))
	answer(t, h.person, token, "GET", "/api/v1/chats/ann/messages", "", 404, nil) // the project is not hers
	two.lets("shop", grace, rights.Orders)
	same(t, "ann, for somebody who is let in", two.sees(token, "ann"), "The first person: begin", "ann: I begin.")
	if c := two.chatOf(token, "ann"); c.Unread != 0 {
		t.Errorf("for somebody new all of before is new: %d", c.Unread)
	}
	two.writes(token, runtime.Itself, "a word of Grace")
	h.hears("[the person] a word of Grace")
	h.ends("Good day, Grace.")
	two.writes(firstToken, runtime.Itself, "and one of the first")
	h.hears("[the person] and one of the first")
	h.ends("Again good day.")

	h.person.People, h.person.AuthToken = nil, "" // as the version before, which knows one person
	h.rt.KnowPeople(nil)
	same(t, "Agenity, in the version before", h.chat(runtime.Itself), append(slices.Clone(before[runtime.Itself]), "I: and one of the first", "Agenity: Again good day.")...)
}
