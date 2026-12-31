package runtimehttp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/mobile/core"
)

// says asks one of the addresses of the chats, as the page does it.
func (h *talkers) says(method, path string, body any, code int, into any) {
	h.t.Helper()
	mux := http.NewServeMux()
	h.person.chatRoutes(mux)
	rec := h.ask(mux.ServeHTTP, method, "/api/v1/chats"+path, body)
	if rec.Code != code {
		h.t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body, code)
	}
	if into != nil {
		if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil {
			h.t.Fatalf("%s: %v", rec.Body, err)
		}
	}
}

// chat is the conversation with one agent, the oldest line first.
func (h *talkers) chat(name string) (lines []string) {
	h.t.Helper()
	var got struct{ Messages []chatRow }
	h.says(http.MethodGet, "/"+url.PathEscape(name)+"/messages", nil, 200, &got)
	for _, m := range got.Messages {
		line := name
		if m.ByPerson {
			line = "I"
		}
		if m.Kind != "" {
			line += " (" + m.Kind + ")"
		}
		if m.Missed {
			line += " (missed)"
		}
		lines = append(lines, line+": "+m.Body)
	}
	return lines
}

func (h *talkers) list() (names []string, by map[string]chat) {
	h.t.Helper()
	var got struct{ Chats []chat }
	h.says(http.MethodGet, "", nil, 200, &got)
	by = map[string]chat{}
	for _, c := range got.Chats {
		names, by[c.Name] = append(names, c.Name), c
	}
	return names, by
}

func (h *talkers) chats(want map[string][]string) {
	h.t.Helper()
	for name, lines := range want {
		if got := h.chat(name); !slices.Equal(got, lines) {
			h.t.Errorf("the chat with %s:\n  %s\nwant\n  %s", name, strings.Join(got, "\n  "), strings.Join(lines, "\n  "))
		}
	}
}

// A chat has what the person and one agent wrote each other and nothing else. What the agents
// write each other stands only in the room of their team.
func TestAChatIsBetweenThePersonAndOneAgent(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	h.asked("bob", "one", "qa-engineer")
	h.asked("cat", "two", "tech-lead")
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": " what is new? "}, 201, nil)
	h.rt.HumanInbox("ann", "I ask bob")
	h.writes("ann", "bob", "is it done?")
	h.writes("bob", "ann", "it is")
	h.rt.HumanInbox("ann", "[question] all is done, shall I go on?")
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "yes, and tell @bob and @everyone"}, 201, nil)
	h.says(http.MethodPost, "/bob/messages", map[string]any{"body": "hello bob"}, 201, nil)
	h.posts("one", "to nobody by name")
	h.posts("one", "@bob from the room")
	h.rt.HumanInbox("cat", "hello from two")
	h.rt.HumanInbox("runtime", "[failure] of this moment")
	h.chats(map[string][]string{
		"ann": {"I: what is new?", "ann: I ask bob", "ann (question): all is done, shall I go on?", "I: yes, and tell @bob and @everyone", "I: to nobody by name"},
		"bob": {"I: hello bob", "I: from the room"},
		"cat": {"cat: hello from two"},
	})
	room := h.talk("one")
	for _, line := range []string{"operator: yes, and tell @bob and @everyone | delivered ann", "ann: is it done? | delivered bob", "operator: hello bob | delivered bob"} {
		if !slices.Contains(room, line) {
			t.Errorf("in the room of the team is no %q:\n  %s", line, strings.Join(room, "\n  "))
		}
	}

	h.fails("bob")
	var got struct{ Missed bool }
	if h.says(http.MethodPost, "/bob/messages", map[string]any{"body": "are you there?"}, 201, &got); !got.Missed {
		t.Error("the answer does not say that nobody got it")
	}
	if last := h.chat("bob"); last[len(last)-1] != "I (missed): are you there?" {
		t.Errorf("the chat with bob: %q", last)
	}
	h.says(http.MethodPost, "/bob/messages", map[string]any{"body": " "}, 400, nil)
	h.says(http.MethodGet, "/nobody/messages", nil, 404, nil)
	h.says(http.MethodPost, "/nobody/messages", map[string]any{"body": "x"}, 404, nil)
	h.says(http.MethodPost, "/nobody/read", map[string]any{"at": time.Now()}, 404, nil)
}

// The list has the newest chat first, and says how much of each the person has not read, on
// every device and after a restart too.
func TestTheListOfTheChats(t *testing.T) {
	h := lasting(t)
	h.adds("ann", "one")
	h.adds("bob", "one")
	h.adds("eve", "one")
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "hello"}, 201, nil)
	h.rt.HumanInbox("ann", "one")
	h.rt.HumanInbox("ann", "two\n\n"+strings.Repeat("long ", 60))
	h.rt.HumanInbox("ann", "[shift] another one goes on")
	h.rt.HumanInbox("bob", "from bob")
	names, by := h.list()
	if !slices.Equal(names, []string{"bob", "ann", "eve"}) {
		t.Errorf("in the order %q", names)
	}
	// The page opens links to the built-in Git server itself, so it has to know its address, and nothing else of it.
	writeFile(t, filepath.Join(h.state, "embedded-gitea", "credentials.json"), `{"clone_url_base":"http://10.0.0.2:3000","admin_pass":"made-up"}`)
	var whole map[string]any
	if h.says(http.MethodGet, "", nil, 200, &whole); whole["git"] != "http://10.0.0.2:3000" || len(whole) != 6 { // and when the last conversation aloud began, how much waits for the person, and the numbers of the Inbox
		t.Errorf("the address of the built-in Git server: %v", whole)
	}
	if a, b, e := by["ann"], by["bob"], by["eve"]; a.Unread != 2 || b.Unread != 1 || e.Unread != 0 || e.Last != nil || a.Team != "one" || a.Lead == b.Lead && a.Lead {
		t.Errorf("the chats: %+v", by)
	}
	if last := by["ann"].Last; last.ByPerson || !strings.HasPrefix(last.Text, "two long long") || len([]rune(last.Text)) != 141 {
		t.Errorf("the last message: %+v", last)
	}

	page, end := h.person.transcripts.subscribe(allTeams)
	defer end()
	h.says(http.MethodPost, "/ann/read", map[string]any{"at": by["ann"].Last.At}, 200, nil)
	select {
	case <-page:
	default:
		t.Error("the other device does not hear that it was read")
	}
	h.says(http.MethodPost, "/ann/read", map[string]any{"at": by["ann"].Last.At.Add(-time.Hour)}, 200, nil) // an old page
	h.says(http.MethodPost, "/ann/read", map[string]any{}, 400, nil)
	if _, by := h.list(); by["ann"].Unread != 0 || by["bob"].Unread != 1 {
		t.Errorf("after ann was read: %+v", by)
	}
	h.rt.HumanInbox("ann", "three")
	select {
	case <-page:
	default:
		t.Error("the page does not hear of a message at once")
	}
	h.comeBack()
	h.person.read = readMarks{}
	if _, by := h.list(); by["ann"].Unread != 1 || by["bob"].Unread != 1 {
		t.Errorf("after the restart: %+v", by)
	}
}

// What somebody has read goes with them when the installation names somebody else as the first person, also while the program runs.
func TestWhatSomebodyHasReadGoesWithThem(t *testing.T) {
	dir, began := t.TempDir(), time.Now().Add(-time.Hour).UTC()
	first, grace := &readMarks{}, &readMarks{of: "p-grace"}
	for m, name := range map[*readMarks]string{first: "ann", grace: "bob"} {
		m.begin(dir, began)
		if _, err := m.mark(dir, name, began.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range [][2]string{{"", "p-ada"}, {"p-grace", ""}, {"p-grace", ""}} { // the last one again, as after a start
		if err := ReadGoesWith(dir, c[0], c[1]); err != nil {
			t.Fatal(err)
		}
	}
	for m, name := range map[*readMarks]string{first: "bob", {of: "p-ada"}: "ann"} {
		other := map[string]string{"ann": "bob", "bob": "ann"}[name]
		if !m.until(dir, name).Equal(began.Add(time.Minute)) || !m.until(dir, other).Equal(began) {
			t.Errorf("%q has read %s until %s, and %s until %s", m.of, name, m.until(dir, name), other, m.until(dir, other))
		}
	}
}

// An agent whose program ended is no dead end: its chat says why it does not answer, it can be
// started there, and it hears by itself, once, what the person wrote meanwhile.
func TestTheChatWithAnAgentWhoseProgramEnded(t *testing.T) {
	h := lasting(t)
	h.adds("ann", "one")
	h.fails("ann")
	is := func(ended bool, line string, later bool) {
		t.Helper()
		_, by := h.list()
		if a := by["ann"]; ended && (a.State != "ended" || a.Why != "Its program ended soon after it was started.") || !ended && (a.State == "ended" || a.Why != "") {
			t.Errorf("it has ended: %v, and the list says %q and %q", ended, a.State, a.Why)
		}
		all, _ := above{h.person}.Projects(context.Background())
		if told := all.(map[string]any)["projects"].([]itsProject)[0].Agents[0].State; strings.HasPrefix(told, "does not run: its program has ended") != ended {
			t.Errorf("it has ended: %v, and Agenity itself is told %q", ended, told)
		}
		var got struct {
			Messages []struct{ Later bool }
		}
		h.says(http.MethodGet, "/ann/messages", nil, 200, &got)
		if len(got.Messages) != 1 || got.Messages[0].Later != later {
			t.Errorf("the message waits for the next start: %+v, want %v", got.Messages, later)
		}
		h.chats(map[string][]string{"ann": {line}})
	}
	call := func(what string, code int) {
		t.Helper()
		if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/ann/"+what, nil); rec.Code != code {
			t.Fatalf("%s: %d %s", what, rec.Code, rec.Body)
		}
	}
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Make a page"}, 201, nil)
	is(true, "I (missed): Make a page", true)
	call("start", 200)
	is(false, "I: Make a page", false)
	h.fails("ann")
	is(true, "I: Make a page", false)
	call("start-fresh", 200)
	call("start", 400) // it runs

	call("stop", 200)
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "And now?"}, 201, nil)
	call("start", 200)
	h.chats(map[string][]string{"ann": {"I: Make a page", "I (missed): And now?"}}) // whoever stops one knows that it hears nothing
}

// The page hears of them on the stream that it has open anyway.
func TestTheNewsOfTheChatsComeWithTheEvents(t *testing.T) {
	h := newTalkers(t)
	h.adds("ann", "one")
	server := httptest.NewServer(http.HandlerFunc(h.person.eventsStream))
	defer server.Close()
	ctx, end := context.WithTimeout(t.Context(), 10*time.Second)
	defer end()
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := http.DefaultClient.Do(ask)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	h.rt.HumanInbox("ann", "hello")
	for lines := bufio.NewScanner(res.Body); lines.Scan(); {
		if lines.Text() == "event: chats" {
			return
		}
	}
	t.Error("the page is not told")
}

// What an agent wrote only on its own screen is its answer, when it owes the person one.
func TestTheLastWordsOfATurnAreTheAnswer(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	_, info := h.rt.Get("ann")
	ann := runtime.Caller{ID: info.AgentID, Name: "ann"}
	ends := func(words string, want bool) {
		t.Helper()
		if got := h.rt.EndsTurn(ann, words); got != want {
			t.Errorf("%q went to the person: %v, want %v", words, got, want)
		}
	}
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "is it done?"}, 201, nil)
	ends("from the turn before", false) // it has not read the message yet
	h.rt.HeardPerson(ann)
	ends("  ", false)
	ends("Yes, it is done.\n", true)
	ends("Yes, it is done.", false) // the hook ran twice
	h.rt.HeardPerson(ann)
	h.rt.HumanInbox("ann", "with the tool")
	ends("I told them.", false)
	if h.rt.EndsTurn(runtime.Caller{ID: "nobody"}, "x") {
		t.Error("an agent that is gone has told something")
	}
	h.chats(map[string][]string{"ann": {"I: is it done?", "ann: Yes, it is done.", "ann: with the tool"}})
}

// A phone has no list of the agents: at the chat stands what its agent does.
func TestTheChatSaysWhatItsAgentDoes(t *testing.T) {
	for _, c := range []struct {
		is   *runtime.SessionInfo
		want bool
	}{
		{nil, false},
		{&runtime.SessionInfo{Bytes5m: 9, IdleSeconds: 2}, true},
		{&runtime.SessionInfo{Bytes5m: 9, IdleSeconds: 7}, false},
		{&runtime.SessionInfo{IdleSeconds: 2}, false}, // it has only started
		{&runtime.SessionInfo{Bytes5m: 9, IdleSeconds: 2, Exited: true}, false},
		{&runtime.SessionInfo{Bytes5m: 9, IdleSeconds: 2, Halt: &runtime.Halt{Kind: runtime.HaltDay}}, false}, // it prints the refusal
	} {
		if got := atWork(c.is); got != c.want {
			t.Errorf("%+v is at work: %v", c.is, got)
		}
	}
	h := lasting(t)
	h.adds("ann", "one")
	h.adds("bob", "one")
	if err := h.rt.StopAndKeep(runtime.Doer{Actor: "operator"}, "bob"); err != nil {
		t.Fatal(err)
	}
	if _, by := h.list(); by["bob"].State != "stopped" || by["ann"].State == "stopped" {
		t.Errorf("the chats: %+v", by)
	}
}

func TestTheListShowsAMessageWithoutTheSignsOfMarkdown(t *testing.T) {
	for text, want := range map[string]string{
		"## Done\n\nThe **page** has a `title`:\n\n1. blue\n2. large\n- and a line": "Done The page has a title: 1. blue 2. large and a line",
		"```go\nx := 2 * y\n```": "x := 2 * y",
		"a-b * c > d # e":        "a-b * c > d # e",
	} {
		if got := beginning(text); got != want {
			t.Errorf("%q: %q, not %q", text, got, want)
		}
	}
	if got := []rune(beginning(strings.Repeat("é", 200))); len(got) != 141 || got[140] != '…' {
		t.Errorf("%d letters", len(got))
	}
}

// The phones with a closed app hear of what an agent writes to the person, unless the person reads
// it on the page at once.
func TestAnAgentThatWritesRingsThePhones(t *testing.T) {
	h := newTalkers(t)
	h.asked("ann", "one", "tech-lead")
	hub := rooms.NewHub()
	srv := httptest.NewServer(hub)
	defer srv.Close()
	h.person.Phones = phonesOf(t, srv.URL)
	link, _, _, err := h.person.Phones.Invite(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	go h.person.Phones.Serve(h.person.ForPhones())
	connection, err := core.Connect(link, "mine")
	if err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	go h.person.RingPhones(ctx)

	b := newBells()
	w, err := core.Listen(connection, "", b)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	b.until(t, "it has looked, without a bell", func() bool { return b.looks > 0 })
	h.person.Phones.Ring() // nobody has asked for it
	if err := h.person.Phones.Rings(h.person.Phones.List()[0].ID, true); err != nil {
		t.Fatal(err)
	}
	h.rt.HumanInbox("ann", "What has no kind calls nobody.")
	h.rt.AsksPerson("ann", foryou.Item{Text: "Shall I go on?"})
	b.shows(t, "rings: ann · one: Shall I go on? [You decide]")
	if b.count != 1 {
		t.Errorf("at the icon stands %d", b.count)
	}
}

// bells is a phone whose app is closed: what it shows, what stands at its icon, and what it keeps for the next time.
type bells struct {
	news  chan struct{} // something of the rest has changed
	mu    sync.Mutex
	notes []core.Note // all that it has shown
	seen  int         // so many of them have been checked, see shows
	count int
	looks int
	kept  string
	over  string
}

func newBells() *bells { return &bells{news: make(chan struct{}, 1)} }

func (b *bells) does(what func()) {
	b.mu.Lock()
	what()
	b.mu.Unlock()
	select {
	case b.news <- struct{}{}:
	default:
	}
}
func (b *bells) Say(n *core.Note) { b.does(func() { b.notes = append(b.notes, *n) }) }
func (b *bells) Read(string)      {}
func (b *bells) Counts(n int)     { b.does(func() { b.count = n }) }
func (b *bells) Works(bool)       {}
func (b *bells) Keep(is string)   { b.does(func() { b.kept, b.looks = is, b.looks+1 }) }
func (b *bells) Over(why string)  { b.does(func() { b.over = why }) }

// until waits until something holds, which is asked while nothing of it changes.
func (b *bells) until(t *testing.T, what string, holds func() bool) {
	t.Helper()
	for late := time.After(20 * time.Second); ; {
		b.mu.Lock()
		is, over, at := holds(), b.over, fmt.Sprintf("%d notes, %d at the icon, %d looks", len(b.notes), b.count, b.looks)
		b.mu.Unlock()
		if is {
			return
		}
		select {
		case <-b.news:
		case <-late:
			t.Fatalf("%s: the phone does not come to that. %s %s", what, at, over)
		}
	}
}

// shows is the next note that the phone shows, which has to be this one.
func (b *bells) shows(t *testing.T, want string) (n core.Note) {
	t.Helper()
	b.until(t, want, func() bool { return len(b.notes) > b.seen })
	b.mu.Lock()
	defer b.mu.Unlock()
	n = b.notes[b.seen]
	b.seen++
	if got := asShown(n); got != want {
		t.Errorf("the phone shows\n%s\nand not\n%s", got, want)
	}
	return n
}

// rest are the notes that nobody has waited for.
func (b *bells) rest() (all []string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, n := range b.notes[b.seen:] {
		all = append(all, asShown(n))
	}
	return all
}

// asShown is a note as the person has it before them, with its buttons, and whether it rings.
func asShown(n core.Note) string {
	return map[bool]string{true: "rings", false: "is quiet"}[n.Rings] + ": " + n.Title + ": " + n.Text + " [" + strings.ReplaceAll(n.Choices, "\n", "|") + "]"
}

// Each conversation aloud that begins has a higher number than the one before, a phone's too, and the pages hear of it.
func TestAConversationAloudIsKnownToTheOtherDevices(t *testing.T) {
	h := newTalkers(t)
	tick, quiet := h.person.transcripts.subscribe(allTeams)
	defer quiet()
	last := func() int64 {
		var got struct{ Talks int64 }
		h.says(http.MethodGet, "", nil, 200, &got)
		return got.Talks
	}
	if at := last(); at != 0 {
		t.Errorf("before the first one: %d", at)
	}
	for before, door := int64(0), []http.HandlerFunc{h.person.speechBegins, h.person.whatAPhoneAsks().ServeHTTP, h.person.speechBegins}; len(door) > 0; door = door[1:] {
		rec := h.ask(door[0], http.MethodPost, "/api/v1/speech/begin", nil)
		var got struct{ Since int64 }
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != 200 || got.Since <= before || last() != got.Since {
			t.Fatalf("after %d: %d %s, and the list says %d", before, rec.Code, rec.Body, last())
		}
		before = got.Since
		select {
		case <-tick:
		case <-time.After(5 * time.Second):
			t.Fatal("the pages do not hear of it")
		}
	}
}
