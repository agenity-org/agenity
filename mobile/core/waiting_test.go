package core

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/rooms"
)

// board is what a phone shows while the app is closed.
type board struct {
	said chan string
	kept chan string
}

func (b board) Say(chat, title, text string, asks bool) {
	if asks {
		text += " (asks)"
	}
	b.said <- "say " + chat + ": " + title + ": " + text
}
func (b board) Read(chat string)  { b.said <- "read " + chat }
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
	b := board{make(chan string, 100), make(chan string, 100)}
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
	if one := b.next(t); one != "read Agenity" {
		t.Errorf("it says %q", one)
	}
	b.quiet(t)

	h.lists(`{"chats":[{"name":"lead","team":"shop","lead":true,"unread":3,"last":{"text":"May I delete it?","kind":"question","at":"` + at(3) + `"}},{"name":"kim","team":"shop","unread":1,"through":true,"last":{"text":"Agenity tells it in short","at":"` + at(3) + `"}},{"name":"ann","team":"shop","unread":0,"last":{"by_person":true,"text":"Go on","at":"` + at(3) + `"}}]}`)
	h.Ring()
	if one := b.next(t); one != "say lead: Tech Lead · shop: May I delete it? (asks)" {
		t.Errorf("it says %q", one)
	}
	if one := b.next(t); one != "read ann" {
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
	if err := w.Answer("lead", "Yes."); err != nil || time.Since(began) > 10*time.Second {
		t.Errorf("the answer went out after %s: %v", time.Since(began), err)
	}
	if got := <-h.written; got != `lead: {"body":"Yes."}` {
		t.Errorf("Agenity got %s", got)
	}
	if err := w.Answer("gone", "Yes."); err == nil || err.Error() != "There is no such agent." {
		t.Errorf("a no is said as %v", err)
	}

	// The same is not said twice, also not by the next one, for example after the phone was off.
	b.looked(t)
	w.Close()
	_, b = listens(t, connection, known)
	b.looked(t)
	if one := b.next(t); one != "read ann" {
		t.Errorf("it says again: %q", one)
	}

	// Agenity was away, and the hub has started again: what came meanwhile is found.
	h.Close()
	h.hub.Store(rooms.NewHub())
	h.breaks()
	h.lists(`{"chats":[{"name":"ann","team":"shop","unread":1,"last":{"text":"Done","at":"` + at(9) + `"}}]}`)
	h.starts(t)
	h.Ring() // as Agenity does when it starts: the phone may wait at the new hub already
	if one := b.next(t); one != "say ann: ann · shop: Done" {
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
	h.lists(`{"for_you":1,"chats":[` + chat("ann", `,"calls":{"text":"Which bank account?","at":"`+at(3)+`","question":true}`) + `,` + chat("bob", "") + `]}`)
	_, b := listens(t, connection, Since("", at(2)))
	for _, want := range []string{"say ann: ann · shop: Which bank account? (asks)", "read bob"} {
		if one := b.next(t); one != want {
			t.Errorf("it says %q, want %q", one, want)
		}
	}
	b.looked(t)

	// It is answered on the computer, and ann writes on: the note goes, and no other one comes.
	h.lists(`{"for_you":0,"chats":[` + chat("ann", "") + `]}`)
	h.Ring()
	if one := b.next(t); one != "read ann" {
		t.Errorf("it says %q", one)
	}
	b.looked(t)
	b.quiet(t)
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
