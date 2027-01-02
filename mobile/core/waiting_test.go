package core

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/rooms"
)

// board is what a phone shows while the app is closed.
type board struct {
	said  chan string
	kept  chan string
	count *atomic.Int64 // of the icon
}

func (b board) Say(n *Note) {
	how := "says"
	if n.Rings {
		how = "rings"
	}
	only := ""
	if n.InApp {
		only = " only"
	}
	b.said <- how + " " + n.Place + ": " + n.Title + ": " + strings.ReplaceAll(n.Text, "\n", " / ") + " [" + strings.ReplaceAll(n.Choices, "\n", ", ") + "] ->" + only + " " + n.Opens
}
func (b board) Read(place string) { b.said <- "read " + place }
func (b board) Counts(n int)      { b.count.Store(int64(n)) }
func (b board) Works(bool)        {}
func (b board) Keep(shown string) { b.kept <- shown }
func (b board) Over(why string)   { b.said <- "over " + why }

func (b board) next(t *testing.T) string {
	t.Helper()
	select {
	case one := <-b.said:
		return one
	case <-time.After(30 * time.Second):
		t.Fatal("nothing was said")
		return ""
	}
}

func (b board) looked(t *testing.T) (shown string) {
	t.Helper()
	select {
	case shown = <-b.kept:
		return shown
	case <-time.After(30 * time.Second):
		t.Fatal("the phone did not look")
		return ""
	}
}

func (b board) quiet(t *testing.T) {
	t.Helper()
	select {
	case one := <-b.said:
		t.Errorf("it says %q", one)
	default:
	}
}

func listens(t *testing.T, connection, before string) (*Waiting, board) {
	t.Helper()
	b := board{make(chan string, 100), make(chan string, 100), new(atomic.Int64)}
	w, err := Listen(connection, before, b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	return w, b
}

func TestAClosedPhoneHearsTheBell(t *testing.T) {
	rests = []time.Duration{50 * time.Millisecond, 200 * time.Millisecond}
	ways(t, hearsTheBell)
}

func hearsTheBell(t *testing.T, h *home) {
	connection, err := Connect(h.code(t), "a")
	if err != nil {
		t.Fatal(err)
	}
	h.Ring() // this phone does not want it yet
	if err := h.Rings(h.List()[0].ID, true); err != nil {
		t.Fatal(err)
	}

	t0 := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	at := func(minutes int) string { return t0.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339Nano) }
	h.lists(`{"chats":[{"name":"Agenity","itself":true,"unread":0,"last":{"text":"Hello","at":"` + at(1) + `"}},{"name":"lead","team":"shop","lead":true,"unread":2,"last":{"text":"The old one","at":"` + at(2) + `"}}]}`)

	// The person has just seen these, so none of them is news.
	w, b := listens(t, connection, Since("", at(2)))
	b.looked(t)
	b.quiet(t)

	h.lists(`{"chats":[{"name":"lead","team":"shop","lead":true,"unread":3,"last":{"text":"May I delete it?","kind":"question","at":"` + at(3) + `"}},{"name":"kim","team":"shop","unread":1,"through":true,"last":{"text":"Agenity tells it in short","at":"` + at(3) + `"}},{"name":"ann","team":"shop","unread":0,"last":{"by_person":true,"text":"Go on","at":"` + at(3) + `"}}]}`)
	h.Ring()
	if one := b.next(t); one != "rings n1: Tech Lead · shop: May I delete it? [Yes, No] -> chat/lead" {
		t.Errorf("it says %q", one)
	}
	known := b.looked(t)
	for end := time.Now().Add(10 * time.Second); h.List()[0].Here; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the line of a closed phone stays open")
		}
	}

	// The answer goes out at once, also while it waits for the bell.
	time.Sleep(200 * time.Millisecond)
	began := time.Now()
	if err := w.Answer("lead", "", "Yes."); err != nil || time.Since(began) > 10*time.Second {
		t.Errorf("the answer went out after %s: %v", time.Since(began), err)
	}
	if got := <-h.written; got != `lead: {"body":"Yes."}` {
		t.Errorf("Agenity got %s", got)
	}
	if err := w.Answer("gone", "", "Yes."); err == nil || err.Error() != "There is no such agent." {
		t.Errorf("a no is said as %v", err)
	}

	// The same is not said twice, also not by the next one, for example after the phone was off.
	b.looked(t)
	w.Close()
	_, b = listens(t, connection, known)
	b.looked(t)
	b.quiet(t)

	// Agenity was away, and the hub has started again: what came meanwhile is found.
	h.Close()
	h.hub.Store(rooms.NewHub())
	h.breaks()
	h.lists(`{"chats":[{"name":"ann","team":"shop","unread":1,"last":{"text":"Done","at":"` + at(9) + `"}}]}`)
	h.starts(t)
	h.Ring() // as Agenity does when it starts: the phone may wait at the new hub already
	// The question of the lead is answered. Its note goes, also when it is only a few seconds old, and this one rings.
	if one := b.next(t); one != "read n1" {
		t.Errorf("it says %q", one)
	}
	if one := b.next(t); one != "rings n2: ann · shop: Done [] -> chat/ann" {
		t.Errorf("it says %q", one)
	}

	// The person takes the phone out.
	if _, err := h.Remove(h.List()[0].ID); err != nil {
		t.Fatal(err)
	}
	if one := b.next(t); !strings.HasPrefix(one, "over ") || !strings.Contains(one, "Connect it again") {
		t.Errorf("it says %q", one)
	}
}

// An Agenity that knows the kinds of messages says itself what calls the person. What is only unread does not.
func TestAClosedPhoneSaysOnlyWhatCalls(t *testing.T) {
	rests = []time.Duration{50 * time.Millisecond, 200 * time.Millisecond}
	ways(t, saysOnlyWhatCalls)
}

func saysOnlyWhatCalls(t *testing.T, h *home) {
	connection, err := Connect(h.code(t), "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Rings(h.List()[0].ID, true); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	at := func(minutes int) string { return t0.Add(time.Duration(minutes) * time.Minute).Format(time.RFC3339Nano) }
	chat := func(name, calls string) string {
		return `{"name":"` + name + `","team":"shop","unread":4,"last":{"text":"Thanks, it goes on.","at":"` + at(20) + `"}` + calls + `}`
	}
	h.lists(`{"for_you":1,"chats":[` + chat("ann", `,"open":[{"id":"q1","text":"Which bank account?","choices":["The old one","You decide"],"asked":"`+at(3)+`"}],"calls":{"text":"Which bank account?","at":"`+at(3)+`","question":true}`) + `,` + chat("bob", "") + `]}`)
	w, b := listens(t, connection, Since("", at(2)))
	if one := b.next(t); one != "rings n1: ann · shop: Which bank account? [The old one, You decide] -> inbox" {
		t.Errorf("it says %q", one)
	}
	b.looked(t)
	b.quiet(t)
	if n := b.count.Load(); n != 1 {
		t.Errorf("the icon says %d", n)
	}

	// The answer names its question. Of two devices the first one counts, and the second one hears that.
	if err := w.Answer("ann", "q1", "The old one"); err != nil {
		t.Fatal(err)
	}
	if got := <-h.written; !strings.HasPrefix(got, `question q1: {"text":"The old one","zone":`) {
		t.Errorf("Agenity got %s", got)
	}
	if err := w.Answer("ann", "gone", "The old one"); err == nil || err.Error() != "It has its answer already." {
		t.Errorf("a no is said as %v", err)
	}

	// It is answered, and ann writes on: the note goes, and no other one comes.
	h.lists(`{"for_you":0,"chats":[` + chat("ann", "") + `]}`)
	h.Ring()
	if one := b.next(t); one != "read n1" {
		t.Errorf("it says %q", one)
	}
	b.looked(t)
	b.quiet(t)
	if n := b.count.Load(); n != 0 {
		t.Errorf("the icon says %d", n)
	}

	// While the person speaks with the app its own line is open, and the answer goes over that one.
	w.Close()
	p, _ := opens(t, connection)
	if err := p.Answer("ann", "q2", "You decide"); err != nil {
		t.Fatal(err)
	}
	if got := <-h.written; !strings.HasPrefix(got, `question q2: {"text":"You decide","zone":`) {
		t.Errorf("Agenity got %s", got)
	}
	if err := p.Answer("gone", "", "Yes."); err == nil || err.Error() != "There is no such agent." {
		t.Errorf("a no is said as %v", err)
	}
}

// tapped is a phone on which the person taps at a moment of its own: after a look, before the phone waits for the bell.
type tapped struct {
	board
	tap func()
}

func (b tapped) Keep(shown string) {
	b.tap()
	b.board.Keep(shown)
}

// The number at the icon goes down with every answer, whenever it comes. The bell does not ring for what this phone did itself.
func TestTheNumberGoesDownWithAnAnswerBeforeTheWait(t *testing.T) {
	h := newHome(t)
	connection, err := Connect(h.code(t), "a")
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Rings(h.List()[0].ID, true); err != nil {
		t.Fatal(err)
	}
	open := `{"for_you":1,"chats":[{"name":"ann","open":[{"id":"q1","text":"Which bank account?","asked":"2026-12-30T08:03:00Z"}]}]}`
	h.lists(open)
	b := tapped{board: board{make(chan string, 100), make(chan string, 100), new(atomic.Int64)}}
	var w *Waiting
	ready, taps := make(chan struct{}), 0
	b.tap = func() {
		<-ready
		if taps++; taps > 1 {
			return
		}
		if n := b.count.Load(); n != 1 {
			t.Errorf("the icon says %d", n)
		}
		if err := w.Answer("ann", "q1", "The old one"); err != nil {
			t.Error(err)
		}
		h.lists(`{"for_you":0,"chats":[{"name":"ann"}]}`)
	}
	w, err = Listen(connection, "", b)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(w.Close)
	close(ready)
	b.looked(t)
	b.looked(t)
	if n := b.count.Load(); n != 0 {
		t.Errorf("after the answer the icon says %d", n)
	}

	// An answer that is on its way gets the line, and does not stand behind a wait of minutes.
	if again, err := (&Waiting{ctx: t.Context(), nudge: make(chan struct{}, 1), answers: 1}).rung(); !again || err != nil {
		t.Errorf("the phone waits while the person answers: %v, %v", again, err)
	}
}

// What calls the person within a minute is one note, which rings once.
func TestWhatComesTogetherIsOneNote(t *testing.T) {
	type question struct {
		who, id string
		at      int // in seconds, as all the others here
	}
	t0 := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	clock := func(s int) time.Time { return t0.Add(time.Duration(s) * time.Second) }
	list := func(open []question, answers ...question) string {
		all := map[string]map[string]any{}
		of := func(q question) map[string]any {
			if all[q.who] == nil {
				all[q.who] = map[string]any{"name": q.who, "team": "shop", "open": []any{}}
			}
			return all[q.who]
		}
		for _, q := range open {
			c := of(q)
			c["open"] = append(c["open"].([]any), map[string]any{"id": q.id, "text": "What about " + q.id + "?", "choices": []string{"Yes", "No"}, "asked": clock(q.at)})
			c["calls"] = map[string]any{"text": "What about " + q.id + "?", "at": clock(q.at), "question": true}
		}
		for _, a := range answers {
			of(a)["calls"] = map[string]any{"text": a.id, "at": clock(a.at)}
		}
		b, _ := json.Marshal(map[string]any{"for_you": len(open), "chats": slices.Collect(maps.Values(all))})
		return string(b)
	}
	a, b, c := question{"ann", "a", 1}, question{"bob", "b", 20}, question{"ann", "c", 90}
	again := question{"ann", "a", 200}
	kept := Since("", clock(0).Format(time.RFC3339Nano))
	for _, step := range []struct {
		what    string
		at      int
		list    string
		partner string
		want    []string
	}{
		{"the first one rings at once", 1, list([]question{a}), "", []string{"rings n1: ann · shop: What about a? [Yes, No, You decide] -> inbox"}},
		{"nothing is new", 5, list([]question{a}), "", nil},
		{"the second one joins it without a sound", 20, list([]question{a, b}), "", []string{"says n1: 2 questions for you: ann · shop: What about a? / bob · shop: What about b? [] -> inbox"}},
		{"one is answered on the computer: the other one has its buttons again", 30, list([]question{b}), "", []string{"says n1: bob · shop: What about b? [Yes, No, You decide] -> inbox"}},
		{"after a minute the next one rings, in a note of its own", 90, list([]question{b, c}), "", []string{"rings n2: ann · shop: What about c? [Yes, No, You decide] -> inbox"}},
		{"an answer that they wait for joins, and it is no question", 100, list([]question{b, c}, question{"dan", "Done.", 99}), "", []string{"says n2: 2 messages for you: ann · shop: What about c? / dan · shop: Done. [] -> inbox"}},
		{"all is answered and read", 110, list(nil), "", []string{"read n1", "read n2"}},
		{"what is asked once more rings once more", 200, list([]question{again}), "", []string{"rings n3: ann · shop: What about a? [Yes, No, You decide] -> inbox"}},
		{"what the partner of a conversation says is heard", 300, list([]question{again}, question{"Agenity", "Hello", 300}), "Agenity", nil},
		{"and does not ring when the conversation is over", 310, list([]question{again}, question{"Agenity", "Hello", 300}), "", nil},
		{"the clock of the phone went back: better a sound too much", 150, list([]question{again, {"bob", "b", 311}}), "", []string{"rings n4: bob · shop: What about b? [Yes, No, You decide] -> inbox"}},
		{"all of it is answered, and something else comes within the minute: that rings", 160, list([]question{{"dan", "d", 320}}), "", []string{"read n3", "read n4", "rings n5: dan · shop: What about d? [Yes, No, You decide] -> inbox"}},
		{"it is asked once more within the minute: its note stays, without a sound", 170, list([]question{{"dan", "d", 330}}), "", []string{"says n5: dan · shop: What about d? [Yes, No, You decide] -> inbox"}},
		{"and later: it rings, and does not lie there twice", 300, list([]question{{"dan", "d", 400}}), "", []string{"read n5", "rings n6: dan · shop: What about d? [Yes, No, You decide] -> inbox"}},
	} {
		// Each step begins with what the one before has kept, as after a restart of the phone.
		var is shown
		var got chats
		if err := json.Unmarshal([]byte(kept), &is); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal([]byte(step.list), &got); err != nil {
			t.Fatal(err)
		}
		things := got.call(step.partner)
		slices.SortFunc(things, func(x, y thing) int { return x.at.Compare(y.at) })
		say, gone := is.meets(things, clock(step.at))
		hears := board{said: make(chan string, 9)}
		for _, place := range gone {
			hears.Read(place)
		}
		for _, n := range say {
			hears.Say(&n)
		}
		close(hears.said)
		if said := slices.Collect(func(yield func(string) bool) {
			for one := range hears.said {
				if !yield(one) {
					return
				}
			}
		}); !slices.Equal(said, step.want) {
			t.Errorf("%s:\n got %q\nwant %q", step.what, said, step.want)
		}
		b, _ := json.Marshal(is)
		kept = string(b)
	}
}

// What waits for a yes gets it where all about it stands. A note says that it waits, and has neither a choice nor a place for an answer.
func TestAnApprovalIsNotAnsweredInANote(t *testing.T) {
	at, b := time.Now().UTC().Format(time.RFC3339Nano), board{said: make(chan string, 9), kept: make(chan string, 9), count: &atomic.Int64{}}
	list := func(open string) string {
		return `{"for_you":0,"approvals":[{"id":"a1","title":"Run the step publish with 1.4.2?","from":"ann","team":"shop","at":"` + at + `"}],"chats":[{"name":"ann","team":"shop","open":[` + open + `]}]}`
	}
	kept := Meet("", list(""), "", b)
	if said := b.next(t); said != "rings n1: ann · shop: Run the step publish with 1.4.2? [] -> only inbox" || b.count.Load() != 1 {
		t.Errorf("the note is %q, and the icon says %d", said, b.count.Load())
	}
	kept = Meet(kept, list(`{"id":"q2","text":"With tax?","choices":["Yes","No"],"asked":"`+at+`"}`), "", b)
	if said := b.next(t); said != "says n1: 2 questions for you: ann · shop: Run the step publish with 1.4.2? / ann · shop: With tax? [] -> inbox" {
		t.Errorf("two in one are %q", said)
	}
	Meet(kept, list(""), "", b)
	if said := b.next(t); said != "says n1: ann · shop: Run the step publish with 1.4.2? [] -> only inbox" {
		t.Errorf("the other one is answered: %q", said)
	}
}

// A tap leads to where it stands: one thing to its own place in the Inbox, several to the Inbox, and messages of an Agenity from before to
// the agents. The number at the icon is the one of the Inbox.
func TestANoteLeadsToWhereItStands(t *testing.T) {
	at := time.Now().UTC().Format(time.RFC3339Nano)
	const inbox = `"inbox":{"open":4},`
	ask, done := `"open":[{"id":"q/1","text":"Now?","asked":"`+at+`"}]`, func(id string) string { return `"calls":{` + id + `"text":"Done","at":"` + at + `"}` }
	for _, is := range []struct {
		what, list, opens string
		count             int64
	}{
		{"a question", inbox + `"for_you":1,"chats":[{"name":"ann",` + ask + `}]`, "inbox/q%2F1", 4},
		{"a yes", inbox + `"for_you":0,"approvals":[{"id":"a1","title":"Publish?","from":"ann","at":"` + at + `"}]`, "only inbox/a1", 4},
		{"an answer", inbox + `"for_you":0,"chats":[{"name":"ann",` + done(`"id":"m1",`) + `}]`, "inbox/m1", 4},
		{"an answer that does not say where it stands", inbox + `"for_you":0,"chats":[{"name":"ann",` + done("") + `}]`, "inbox", 4},
		{"two answers", inbox + `"for_you":0,"chats":[{"name":"ann",` + done("") + `},{"name":"bob",` + done("") + `}]`, "inbox", 4},
		{"a question, and there is no Inbox", `"for_you":1,"chats":[{"name":"ann",` + ask + `}]`, "inbox", 1},
		{"an answer, and there is no Inbox", `"for_you":0,"chats":[{"name":"ann",` + done("") + `}]`, "chat/ann", 0},
		{"two answers, and there is no Inbox", `"for_you":0,"chats":[{"name":"ann",` + done("") + `},{"name":"bob",` + done("") + `}]`, "agents", 0},
	} {
		b := board{said: make(chan string, 9), kept: make(chan string, 9), count: &atomic.Int64{}}
		Meet("", "{"+is.list+"}", "", b)
		if said := b.next(t); !strings.HasSuffix(said, "-> "+is.opens) || b.count.Load() != is.count {
			t.Errorf("%s: the note is %q, and the icon says %d", is.what, said, b.count.Load())
		}
	}
}

// The person speaks with the app while the screen is off. It has its own line, and asks for the chats itself.
func TestAnAppThatNobodySeesSaysWhatCalls(t *testing.T) {
	b := board{make(chan string, 9), make(chan string, 9), new(atomic.Int64)}
	list := `{"for_you":1,"chats":[{"name":"ann","team":"shop","open":[{"id":"q1","text":"Now?","asked":"2026-12-30T09:00:00Z"}]},{"name":"Agenity","itself":true,"calls":{"text":"Hello","at":"2026-12-30T09:00:00Z"}}]}`
	kept := Meet("", list, "Agenity", b)
	if one := b.next(t); one != "rings n1: ann · shop: Now? [You decide] -> inbox" || b.count.Load() != 1 {
		t.Errorf("it says %q, and the icon %d", one, b.count.Load())
	}
	if again := Meet(kept, list, "Agenity", b); again != kept {
		t.Errorf("it keeps %s after %s", again, kept)
	}
	if again := Meet(kept, "<html>", "", b); again != kept {
		t.Error("what is no answer takes away what was known")
	}
	b.quiet(t)
	// Then the app was opened: its notes are gone, and nothing joins one that is not there.
	if again := Since(kept, ""); strings.Contains(again, "notes") {
		t.Error("it still knows a note", again)
	}
}

func TestANoteNamesWhatHasNoButton(t *testing.T) {
	n := &Note{Text: "How?", Choices: "Now\nLater\nNever\nYou decide"}
	for buttons, want := range map[int]string{2: "How?\n\nOr: Never · You decide", 3: "How?\n\nOr: You decide", 4: "How?"} {
		if got := n.Says(buttons); got != want {
			t.Errorf("with %d buttons it says %q", buttons, got)
		}
	}
	if got := (&Note{Text: "Done."}).Says(0); got != "Done." {
		t.Errorf("a message says %q", got)
	}
}

func TestANudgeLeavesAWaitThatIsWellAlone(t *testing.T) {
	ended := 0
	w := &Waiting{nudge: make(chan struct{}, 1), ends: func() { ended++ }, since: time.Now()}
	if w.Nudge(false); ended != 0 {
		t.Error("it ends a wait that has just begun")
	}
	if w.Nudge(true); ended != 1 || len(w.nudge) != 1 {
		t.Error("another network does not end it")
	}
	w.since = time.Now().Add(-6 * time.Minute)
	if w.Nudge(false); ended != 2 {
		t.Error("nobody notices that the hub has not answered")
	}
	var is shown
	if err := json.Unmarshal([]byte(Since(`{"since":"2026-12-30T09:00:00Z","chats":{"a":"2026-12-30T09:30:00Z"}}`, "2026-12-30T08:00:00Z")), &is); err != nil || is.Chats["a"].IsZero() {
		t.Error("an older time takes away what was known", is, err)
	}
	if err := json.Unmarshal([]byte(Since("", "")), &is); err != nil {
		t.Error(err)
	}
}

// lists says what Agenity answers for the chats from now on.
func (h *home) lists(chats string) { h.chats.Store(&chats) }

func (h *home) chatRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/chats", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, *h.chats.Load()) })
	mux.HandleFunc("POST /api/v1/for-you/{id}/answer", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("id") == "gone" {
			w.WriteHeader(http.StatusConflict)
			_, _ = io.WriteString(w, `{"error":"It has its answer already."}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		h.written <- "question " + r.PathValue("id") + ": " + string(b)
		w.WriteHeader(http.StatusCreated)
	})
	mux.HandleFunc("POST /api/v1/chats/{name}/messages", func(w http.ResponseWriter, r *http.Request) {
		if r.PathValue("name") == "gone" {
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `{"error":"There is no such agent."}`)
			return
		}
		b, _ := io.ReadAll(r.Body)
		h.written <- r.PathValue("name") + ": " + string(b)
		w.WriteHeader(http.StatusCreated)
	})
}

// A lead to whom a person gave a name is called by it in a note as well (web/src/words/home.js).
func TestANoteBearsTheNameOfTheAgent(t *testing.T) {
	for name, want := range map[string]string{"ada": "ada · shop", "leader": "leader · shop", "lead": "Tech Lead · shop", "lead-2": "Tech Lead · shop", "shop-lead": "Tech Lead · shop"} {
		var got chats
		if err := json.Unmarshal([]byte(`{"chats":[{"name":"`+name+`","team":"shop","lead":true,"unread":1,"last":{"text":"Done","at":"2026-12-30T08:00:00Z"}}]}`), &got); err != nil {
			t.Fatal(err)
		}
		if all := got.call(""); len(all) != 1 || all[0].Title != want {
			t.Errorf("a note of %s says %+v, and not %s", name, all, want)
		}
	}
}
