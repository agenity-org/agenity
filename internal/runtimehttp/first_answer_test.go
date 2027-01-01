package runtimehttp

import (
	"net/http"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Somebody who asks an agent at work gets a first answer, and nothing in it is a guess: not from a model
// that likes to say how long it takes, and not from one that says nothing.
func TestTheFirstAnswerWhileAnAgentIsAtWork(t *testing.T) {
	was := firstWithin
	t.Cleanup(func() { firstWithin = was })
	firstWithin = 20 * time.Second
	h := newAboveAll(t)
	h.sells()
	var busy atomic.Bool
	h.person.steps = func() map[string]bool { return map[string]bool{"ann": busy.Load()} }
	asks := func(text string) (id string) {
		t.Helper()
		var got struct{ ID string }
		h.says(http.MethodPost, "/ann/messages", map[string]any{"body": text}, 201, &got)
		return got.ID
	}
	row := func(id string) chatRow {
		t.Helper()
		var got struct{ Messages []chatRow }
		h.says(http.MethodGet, "/ann/messages", nil, 200, &got)
		for _, m := range got.Messages {
			if m.ID == id {
				return m
			}
		}
		t.Fatalf("no message %s", id)
		return chatRow{}
	}
	gets := func(what, id, by, text string) {
		t.Helper()
		eventually(t, what, func() bool { return row(id).First != nil })
		if got := row(id).First; got.By != by || got.Text != text || time.Since(got.At) > time.Minute {
			t.Errorf("%s: %+v, want %q by %q", what, got, text, by)
		}
	}
	const plain = "Your Tech Lead is in the middle of a step and answers when this step is over."
	const asked = "[the person asks ann, the lead of the project shop, who is in the middle of a step] "

	// Without a model for Agenity the daemon says what it knows.
	busy.Store(true)
	gets("without a model", asks("Is the menu there?"), "", plain)

	h.can.Store(true)
	h.writesTo(runtime.Itself, "hello")
	h.hears("[the person] hello")
	h.ends("Hello.")

	// It answers out of the tickets, for the agent, and does nothing else with the question.
	id := asks("How far is the order page?")
	h.hears(asked + "How far is the order page?\n\nFACTS {")
	h.hears(`#2 Order page: waits`)
	h.hears(`#1 Menu: done since `)
	if _, by := h.list(); by[runtime.Itself].State == "works" {
		t.Error("the page says that Agenity writes to the person, and that stands in another chat")
	}
	_, err := h.above.PassOn(t.Context(), "bob", "How far is the order page?", nil, nil, true)
	h.cannot("to pass it on once more", "nobody has said anything to you", err)
	h.ends("The order page, #2, waits: nobody works on it yet.")
	gets("out of the tickets", id, runtime.Itself, "The order page, #2, waits: nobody works on it yet.")
	if got := strings.Join(h.chat(runtime.Itself), "\n"); strings.Contains(got, "order page") {
		t.Errorf("it stands in the chat of Agenity too: %s", got)
	}

	// What the agent says later stands under the same question.
	_, info := h.rt.Get("ann")
	h.rt.AnswersTo(runtime.Caller{ID: info.AgentID, Name: "ann"}, id, "") // its program says that it has read it
	h.tells("ann", "answer", "It is half done.")
	var got struct{ Messages []chatRow }
	h.says(http.MethodGet, "/ann/messages", nil, 200, &got)
	if last := got.Messages[len(got.Messages)-1]; last.Body != "It is half done." || last.Answers != id || row(id).First == nil {
		t.Errorf("the answer of the agent: %+v", last)
	}

	// A model that estimates, one that has nothing to say, and one that says nothing in time.
	id = asks("When is it done?")
	h.hears(asked + "When is it done?")
	h.ends("It is done in ten minutes.")
	gets("instead of a guess", id, "", plain)
	id = asks("Why is it blue?")
	h.hears(asked + "Why is it blue?")
	h.ends("-")
	gets("when nothing is known", id, "", plain)
	firstWithin = 300 * time.Millisecond
	id = asks("Which bank is it?")
	h.hears(asked + "Which bank is it?")
	gets("when the model takes too long", id, "", plain)
	h.ends("The one of the shop.")
	time.Sleep(50 * time.Millisecond)
	gets("after that nothing changes it", id, "", plain)
	firstWithin = 20 * time.Second

	// The agent was faster.
	id = asks("Does it sell socks?")
	h.hears(asked + "Does it sell socks?")
	h.tells("ann", "answer", "Yes.")
	h.ends("Nothing says so.")
	h.writesTo(runtime.Itself, "thank you")
	h.hears("[the person] thank you")
	if first := row(id).First; first != nil {
		t.Errorf("the answer is there, and before it comes %+v", first)
	}

	// Nobody waits: a wish, an answer to a question of the agent, and an agent that can read it now.
	question, _ := h.tells("ann", "question", "Which colour?", "why=It is your shop.")["question"].(string)
	var said struct {
		ID       string
		Answered []string
	}
	h.says(http.MethodPost, "/ann/messages", map[string]any{"body": "Is blue good?", "answers": []string{question}}, 201, &said)
	if len(said.Answered) != 1 {
		t.Errorf("answered: %+v", said)
	}
	quiet := []string{said.ID, asks("Make it blue.")}
	busy.Store(false)
	quiet = append(quiet, asks("Is it blue now?"))
	time.Sleep(300 * time.Millisecond)
	for _, id := range quiet {
		if m := row(id); m.First != nil {
			t.Errorf("%q gets %+v", m.Body, m.First)
		}
	}
	h.ends("You are welcome.")
	h.writesTo(runtime.Itself, "bye")
	h.hears("[the person] bye")
	if h.heard("Is it blue now?") || h.heard("Make it blue.") {
		t.Error("Agenity hears what the agent can answer now")
	}
}

// What the daemon says itself has a number only where one was measured.
func TestTheWordsOfTheDaemonForAnAgentAtWork(t *testing.T) {
	for want, is := range map[string]itsState{
		"bob is in the middle of a step and answers when this step is over.":                                                                                  {Agent: "bob", Began: "3 minutes ago"},
		"Your Tech Lead works on ticket #12 Order page and answers when this step is over. Its steps take about 4 minutes, and this one began 3 minutes ago.": {Agent: "ann, the lead", Ticket: "#12 Order page", Takes: "about 4 minutes, measured at its last 7", Began: "3 minutes ago"},
	} {
		if got := is.inWords(); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	for want, long := range map[string]time.Duration{"10 seconds": 5 * time.Second, "50 seconds": 49 * time.Second, "1 minute": 80 * time.Second, "4 minutes": 230 * time.Second, "2 hours": 2 * time.Hour} {
		if got := aboutLong(long); got != want {
			t.Errorf("%s: %q, want %q", long, got, want)
		}
	}
}

func TestAFirstAnswerSaysOnlyWhatIsKnown(t *testing.T) {
	const facts = `{"works_on_ticket":"#12 Order page","its_steps_take":"about 4 minutes, measured at its last 7","tickets":["#12 Order page: in work","#9 Menu: done since 30 December 2026, 04:05"]} Is it there?`
	for answer, good := range map[string]bool{
		"The order page is in work.":                              true,
		"It works on #12, and its steps take about four minutes.": true,
		"The menu is done since 4:05.":                            true,
		"القائمة جاهزة، والعمل على ١٢ مستمر.":                     true,
		"It is there in 10 minutes.":                              false,
		"It is there in ten minutes.":                             false,
		"It takes half an hour.":                                  false,
		"It is there soon.":                                       false,
		"يستغرق ١٠ دقائق.":                                        false,
		"It is there in 12 minutes.":                              false, // twelve is a ticket,
		"It is there in thirty minutes.":                          false, // thirty a day,
		"It is there in five minutes.":                            false, // and five belongs to a time of the day
		"It is there at 5.":                                       false,
		"It is there in an hour.":                                 false,
		"Es ist in 12 Minuten da.":                                false,
		"12 dakikada orada.":                                      false,
		"سيكون جاهزا خلال ١٢ دقيقة.":                              false,
		"It is in work, as a second step.":                        true,
		"The menu is done since 30 December.":                     true,
		"-":                                                       false,
		"":                                                        false,
		strings.Repeat("It works. ", 80):                          false,
	} {
		if onlyKnown(answer, facts) != good {
			t.Errorf("%q: %v", answer, !good)
		}
	}
}

func TestWhoAsksSomething(t *testing.T) {
	for text, wants := range map[string]bool{
		"Is it done?": true, "is it done": true, "How far are you": true, "متى تنتهي؟": true, "Look at it. Why is it red? I like blue.": true, "Really?)": true,
		"Make it blue.": false, "Yes": false, "See a.com/?q=1": false, "Isolate it": false, "do the blue one": false, "do it": false, "do you know the price": true, "will it be blue": true, "": false,
	} {
		if runtime.IsQuestion(text) != wants {
			t.Errorf("%q: %v", text, !wants)
		}
	}
}

// What was said first stays with its question for as long as the rest of the list.
func TestAFirstAnswerIsKept(t *testing.T) {
	dir := t.TempDir()
	store, err := sqlite.NewStore(t.Context(), filepath.Join(dir, "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	at := time.Now().UTC().Truncate(time.Second)
	foryou.In(dir, store.Inbox()).AnsweredFirst("m1", foryou.First{Text: "It works on it.", By: runtime.Itself, At: at})
	if got := foryou.In(dir, store.Inbox()).First("m1"); got == nil || *got != (foryou.First{Text: "It works on it.", By: runtime.Itself, At: at}) {
		t.Errorf("after a restart: %+v", got)
	}
	if got := foryou.In(dir, store.Inbox()).First("m2"); got != nil {
		t.Errorf("another message: %+v", got)
	}
}
