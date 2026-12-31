package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/persistence"
)

// What a person gets who has written to an agent that Agenity talks with (docs/adr/0041, 14). The made-up program says N words to "say N".

func (h *spokenHouse) writes(person, text string) string {
	h.t.Helper()
	task, err := h.d.Deliver(h.t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", Person: person, Talk: "talk-" + person, ContextID: "bob",
		Parts: []a2a.Part{{Kind: "text", Text: text}}})
	ok(h.t, err)
	return task.ID
}

func (h *spokenHouse) events(o *spoke) []persistence.ConversationEvent {
	h.t.Helper()
	all, err := h.store.Conversations().Read(h.t.Context(), string(o.conv), 0, 1000000)
	ok(h.t, err)
	return all
}

// tells shows what happened when a test is red.
func (h *spokenHouse) tells(o *spoke) {
	if !h.t.Failed() {
		return
	}
	all, _ := h.store.Conversations().Of(context.Background(), o.by.ID)
	for _, c := range all {
		h.t.Logf("%.8s stands at %.700s", c.ID, c.State)
		events, _ := h.store.Conversations().Read(context.Background(), c.ID, 0, 1000000)
		for _, e := range events {
			h.t.Logf("%.8s %3d %s %-12s about=%s turn=%s %q %.160s", c.ID, e.N, e.At.Format("05.000"), e.Kind, e.About, e.Turn, shortLine(e.Text, 40), e.Data)
		}
	}
	if d := h.wanted("bob"); d.id != "" {
		h.t.Logf("its work: %+v", d.work)
	}
}

func (h *spokenHouse) joins(o *spoke, message string) {
	h.t.Helper()
	until(h.t, "the message is in the turn that runs", func() bool {
		return slices.ContainsFunc(h.events(o), func(e persistence.ConversationEvent) bool { return e.Kind == drive.SteeredNow && e.About == message })
	})
}

// chat is what bob has said to people, over all restarts: whom an answer names, and how many words it has. A sentence of Agenity stands as it is.
func (h *spokenHouse) chat() (all []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, e := range h.kept {
		to, words, _ := strings.Cut(e.Body, "wörd0")
		if words == "" {
			all = append(all, e.Body)
			continue
		}
		all = append(all, strings.TrimSpace(strings.Join(strings.Fields(to), " ")+fmt.Sprintf(" %d words", 1+strings.Count(words, "wörd"))))
	}
	return all
}

func (h *spokenHouse) chatHas(what string, want ...string) {
	h.t.Helper()
	defer func() {
		if h.t.Failed() {
			h.t.Logf("%s: the chat has %q, want %q", what, h.chat(), want)
		}
	}()
	until(h.t, what, func() bool { return slices.Equal(h.chat(), want) })
}

func (h *spokenHouse) isDone(o *spoke) {
	h.t.Helper()
	until(h.t, "it is done", func() bool { return o.rests() && h.wanted("bob").work.Turn.IsZero() })
}

var bothPeople = theyAre{"": "Ada", "p-1": "Grace"}

// Somebody writes while the answer to somebody is being said, be it another person or the same one. The answer that is said to its end stands in
// the chat, whole and once, before the next one.
func TestAnAnswerIsThereAlthoughSomebodyWritesMeanwhile(t *testing.T) {
	for _, second := range []string{"", "p-1"} {
		t.Run("the second is of "+bothPeople[second], func(t *testing.T) {
			h := newSpokenHouse(t)
			h.r.KnowPeople(bothPeople)
			o := h.bob()
			h.writes("", "say 3000")
			until(t, "it answers", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "wörd9") })
			h.joins(o, h.writes(second, "say 7"))
			h.chatHas("both have their answer", "3000 words", "7 words")
			h.isDone(o)
			h.chatHas("and only once", "3000 words", "7 words")
			h.mu.Lock()
			defer h.mu.Unlock()
			for i, talk := range []string{"talk-", "talk-" + second} {
				if of := h.r.forYou.To(h.kept[i].ID); of != talk {
					t.Errorf("the answer %d belongs to %q, want %q", i, of, talk)
				}
			}
		})
	}
}

// Two people write in the same second to an agent that rests.
func TestTwoPeopleWriteInTheSameSecond(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	var want []string
	for i := range 5 {
		h.writes("", fmt.Sprintf("wait 300ms\nsay %d", 1000+i))
		h.writes("p-1", fmt.Sprintf("say %d", 10+i))
		want = append(want, fmt.Sprintf("%d words", 1000+i), fmt.Sprintf("%d words", 10+i))
		h.chatHas("both have their answer", want...)
		h.isDone(o)
	}
}

// A message that comes while the agent works on another one is read together with what its tool says: the next answer is the first after both,
// so it is for both, and says so.
func TestOneAnswerForTwoPeopleSaysSo(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	h.writes("", "say 5\ntool c1\nwait 2s\ntool c2\nsay 9")
	until(t, "it works", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "run c1") })
	second := h.writes("p-1", "say 7")
	h.isDone(o)
	var forGrace []string
	for _, words := range h.chat() {
		if strings.Contains(words, "Grace") {
			forGrace = append(forGrace, words)
		}
	}
	if len(forGrace) != 1 && !slices.Contains(h.chat(), "7 words") {
		t.Errorf("Grace has %q as her answer to %s, of %q", forGrace, second, h.chat())
	}
	if !slices.ContainsFunc(h.chat(), func(words string) bool {
		return strings.HasSuffix(words, "9 words") || strings.HasSuffix(words, "7 words")
	}) {
		t.Errorf("the last words are not there: %q", h.chat())
	}
}

// Two people write twenty messages at the same moment: each is answered, by an answer that is for it.
func TestTwentyMessagesOfTwoPeople(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	var mu sync.Mutex
	who := map[string]string{}
	var all sync.WaitGroup
	for i := range 20 {
		all.Go(func() {
			person := []string{"", "p-1"}[i%2]
			id := h.writes(person, fmt.Sprintf("say %d\ntool c%d\nsay 2", 30+i, i))
			mu.Lock()
			defer mu.Unlock()
			who[id] = bothPeople[person]
		})
	}
	all.Wait()
	until(t, "all are read", func() bool { return len(h.got("bob")) >= 20 && o.rests() })
	answers := map[string]string{}
	for _, e := range h.events(o) {
		var is drive.AnswerData
		if e.Kind != drive.SaidAll && e.Kind != drive.TurnEnded || e.Text == "" {
			continue
		}
		ok(t, json.Unmarshal(e.Data, &is))
		names := map[string]bool{}
		for _, a := range is.For {
			names[bothPeople[a.Person]] = true
		}
		id := o.lastWords(drive.Event{ID: e.ID, Text: e.Text}, is, true).id
		at := slices.IndexFunc(h.kept, func(m HumanInboxEntry) bool { return m.ID == id })
		if at < 0 || !strings.HasSuffix(h.kept[at].Body, strings.TrimSpace(e.Text)) {
			t.Errorf("the answer of %d words is in no chat", len(strings.Fields(e.Text)))
			continue
		}
		if says := strings.HasPrefix(h.kept[at].Body, "For Ada and Grace:") || strings.HasPrefix(h.kept[at].Body, "For Grace and Ada:"); says != (len(names) == 2) {
			t.Errorf("an answer for %v begins with %.30q", names, h.kept[at].Body)
		}
		for _, a := range is.For {
			answers[a.ID] = e.ID
		}
	}
	for id, name := range who {
		if answers[id] == "" {
			t.Errorf("%s of %s has no answer", id, name)
		}
	}
}

// Somebody asks while a helper of the agent works in the background. The answer is there when it is given, and what the helper has found comes later.
func TestAQuestionWhileAHelperWorks(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	defer h.tells(o)
	h.ended(o, h.writes("", "say 3\nlater 4s"))
	h.chatHas("Ada has the first words", "3 words")
	h.writes("p-1", "say 7")
	h.chatHas("Grace has her answer while the helper works", "3 words", "7 words")
	if !o.works() || h.wanted("bob").work.Turn.IsZero() {
		t.Error("it counts as done, and its helper still works")
	}
	h.isDone(o)
	h.chatHas("what the helper has found is there too, in two answers", "3 words", "7 words", "5 words", "5 words")
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, m := range h.kept[2:] {
		if of := h.r.forYou.To(m.ID); of != "talk-" {
			t.Errorf("what the helper of Ada has found belongs to %q", of)
		}
	}
}

// Agenity is killed while the helper works, right after the answer: that is there, once.
func TestAnAnswerBesideAHelperIsKept(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	h.ended(o, h.writes("", "say 7\nlater 30s"))
	h.again("killed")
	h.open("bob")
	count := func() (n int) {
		for _, words := range h.chat() {
			if words == "7 words" {
				n++
			}
		}
		return n
	}
	until(t, "the answer is in the chat", func() bool { return count() > 0 })
	time.Sleep(time.Second)
	if n := count(); n != 1 {
		t.Errorf("the answer is there %d times: %q", n, h.chat())
	}
}

// Somebody starts an agent anew while Grace waits. What nobody has read is given to the new conversation. She hears when it was read and gets no answer.
func TestStartedAnewWhileSomebodyWaits(t *testing.T) {
	for name, c := range map[string]struct {
		ada     string
		joins   bool
		lost    bool // the new conversation does not get it
		of, say string
	}{
		"her message waits":                     {ada: "wait 60s\nsay 5"},
		"it is in the turn, and nobody read it": {ada: "say 5\nwait 60s\nsay 5", joins: true},
		"the agent works on it":                 {lost: true},
	} {
		t.Run(name, func(t *testing.T) {
			h := newSpokenHouse(t)
			h.r.KnowPeople(bothPeople)
			o := h.bob()
			text := "say 7"
			if c.lost {
				text = "wait 60s\nsay 7"
			} else {
				h.writes("", c.ada)
				until(t, "it works", o.works)
			}
			grace := h.writes("p-1", text)
			if c.joins {
				h.joins(o, grace)
			}
			until(t, "the agent works", func() bool { return len(h.got("bob")) > 0 })
			_, err := h.r.StartNow(itDoes, "bob", false, true)
			ok(t, err)
			now := h.open("bob")
			if now.conv == o.conv {
				t.Fatal("it is no new conversation")
			}
			if c.lost {
				until(t, "Grace hears it", func() bool {
					return slices.ContainsFunc(h.chat(), func(s string) bool {
						return strings.HasPrefix(s, "[passed] For Grace: I have not answered your message \"wait 60s say 7\".")
					})
				})
				return
			}
			until(t, "Grace has her answer", func() bool { return slices.Contains(h.chat(), "7 words") })
			h.isDone(now)
			if n := strings.Count(strings.Join(h.got("bob"), "\n"), "[agenity-message "+grace); n < 1 || n > 2 {
				t.Errorf("her message was given %d times", n)
			}
			if d := h.wanted("bob"); len(d.work.Unread) > 0 {
				t.Errorf("it counts as not read: %v", d.work.Unread)
			}
		})
	}
}

// Somebody else stops the agent in the middle of an answer: what was said until then is there.
func TestAnAnswerThatSomebodyStops(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	h.writes("p-1", "say 20\nstill")
	until(t, "it says something", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "wörd19") })
	ok(t, h.r.TypesTo(o.sess, "", []byte{0x1b}))
	h.isDone(o)
	if chat := h.chat(); len(chat) != 1 || chat[0] != "20 words" || !strings.HasSuffix(h.kept[0].Body, "[It was stopped here.]") {
		t.Errorf("Grace reads %q", chat)
	}
}

// A message that ends the program each time it gets it: who wrote it hears that.
func TestSomebodyHearsThatTheirMessageWasNotTaken(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	h.r.mu.Lock()
	id := h.r.wantedLocked("bob").id
	h.r.mu.Unlock()
	data, _ := json.Marshal(drive.ToldData{From: "operator", Person: "p-1", Talk: "talk", Says: "Read this file."})
	o.reacts(drive.Event{ID: "not.taken:m1", Kind: drive.NotTaken, About: "m1", Text: "My program has ended 3 times when it was given this, so other words can help.", Data: data, At: time.Now()})
	if len(h.kept) != 1 || h.kept[0].By != id {
		t.Fatalf("the chat has %+v", h.kept)
	}
	if want := `[passed] For Grace: I have not answered your message "Read this file.". My program has ended 3 times when it was given this, so other words can help. Send it again if you still want it.`; h.kept[0].Body != want {
		t.Errorf("Grace reads %q, want %q", h.kept[0].Body, want)
	}
}

// The last thing that the agent does is a call, and it says nothing behind it: what it said before is the answer.
func TestWordsBeforeALastCallAreTheAnswer(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	h.writes("", "say 5\ntool c1")
	h.chatHas("the answer is there", "5 words")
	h.isDone(o)
	h.writes("", "say 6\ntool c2\nsay 7")
	h.chatHas("and words with others behind the call are none", "5 words", "7 words")
	h.isDone(o)
	h.chatHas("each once", "5 words", "7 words")
}

// Of an answer that is too long for the chat its beginning is there, and where the rest is. It comes as fast as its program can
// say it: with a pause after each word the 9,000 pauses alone took ten of the twenty seconds that it has here.
func TestAVeryLongAnswerBeginsAtItsBeginning(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	h.writes("", "quickly 9000")
	until(t, "the answer is there", func() bool { return len(h.chat()) > 0 })
	h.isDone(o)
	body := h.kept[0].Body
	if !strings.HasPrefix(body, "wörd0 wörd1 ") || !strings.Contains(body, "[This is the beginning of an answer of ") || !strings.HasSuffix(body, "The rest stands in the terminal of bob.]") {
		t.Errorf("the person reads %d KB, from %.20q to %q", len(body)>>10, body, body[len(body)-120:])
	}
	if !strings.Contains(string(o.sess.RingSnapshot()), "wörd8999") {
		t.Error("the rest does not stand there")
	}
}

// ─── the terminal ────────────────────────────────────────────────

// saved is a message as it is kept: whose it is, and who else reads it.
func (h *spokenHouse) saved(message string) (is a2a.SavedMessage) {
	h.t.Helper()
	row, err := h.store.Tasks().Get(h.t.Context(), message)
	ok(h.t, err)
	ok(h.t, json.Unmarshal(row.InputBlob, &is))
	return is
}

func (h *spokenHouse) asksGrace(o *spoke) {
	h.r.forYou.Ask(foryou.Item{Kind: foryou.Question, ID: "q-1", From: "bob", By: o.by.ID, Team: "crew", Person: "p-1", Text: "Which password?", At: time.Now()})
}

// Two people type at the same time. Each has a line of their own.
func TestTwoPeopleTypeAtOneTerminal(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	h.asksGrace(o)
	for _, k := range []struct{ person, keys string }{{"p-1", "say 1 the ans"}, {"", "say 2 of A"}, {"p-1", "wer of Grace"}, {"", "da\r"}, {"p-1", "\r"}} {
		ok(t, h.r.TypesTo(o.sess, k.person, []byte(k.keys)))
	}
	until(t, "it has heard both", func() bool { return len(h.got("bob")) == 2 })
	for i, want := range []struct{ text, person, private string }{{"say 2 of Ada", "", a2a.ForEverybody}, {"say 1 the answer of Grace", "p-1", a2a.AnAnswer}} {
		got := h.got("bob")[i]
		if is := h.saved(strings.Fields(got)[1]); !strings.HasSuffix(got, want.text) || is.Person != want.person || is.Private != want.private {
			t.Errorf("message %d is %q of %q with the mark %q, want %+v", i, got, is.Person, is.Private, want)
		}
	}
	has(t, "who looks", string(o.sess.RingSnapshot()), "Grace: say 1 the answer of Grace")
}

// The agent takes its question back while she types her answer. The others do not read that all the same.
func TestTheQuestionIsTakenBackWhileSheTypes(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	o := h.bob()
	h.asksGrace(o)
	ok(t, h.r.TypesTo(o.sess, "p-1", []byte("say 1 my private answer")))
	h.r.forYou.End("q-1", foryou.Found, "The agents have found the answer.", time.Now())
	ok(t, h.r.TypesTo(o.sess, "p-1", []byte("\r")))
	until(t, "it has heard it", func() bool { return len(h.got("bob")) == 1 })
	if is := h.saved(strings.Fields(h.got("bob")[0])[1]); is.Private != a2a.AnAnswer {
		t.Errorf("her answer has the mark %q", is.Private)
	}
	ok(t, h.r.TypesTo(o.sess, "p-1", []byte("say 1 for all\r")))
	until(t, "it has heard that too", func() bool { return len(h.got("bob")) == 2 })
	if is := h.saved(strings.Fields(h.got("bob")[1])[1]); is.Private != a2a.ForEverybody {
		t.Errorf("what she types afterwards has the mark %q", is.Private)
	}
}

// Some lines that are pasted are one message, also from a terminal that does not say that they are. Messages that are typed one after the other keep their order.
func TestPastedLinesAreOneMessage(t *testing.T) {
	h := newSpokenHouse(t)
	o := h.bob()
	has(t, "the terminal", string(o.sess.RingSnapshot()), saysPastes)
	const lines = "think 1\rthink 2\rthink 3\rthink 4\rthink 5\rthink 6"
	ok(t, h.r.TypesTo(o.sess, "", []byte(lines+"\r")))
	ok(t, h.r.TypesTo(o.sess, "", []byte("\x1b[200~"+lines+"\x1b[201~")))
	ok(t, h.r.TypesTo(o.sess, "", []byte("\r")))
	for i := range 8 {
		ok(t, h.r.TypesTo(o.sess, "", fmt.Appendf(nil, "think 1%d\r", i)))
	}
	// Whether the model has read what came into a turn that ended at once is open, and then it comes once more and says so.
	first := func() []string {
		return slices.DeleteFunc(h.got("bob"), func(m string) bool { return strings.Contains(m, "You may have had this message before") })
	}
	until(t, "it has heard all", func() bool { return len(first()) == 10 && !o.works() })
	for i, m := range first() {
		want := strings.ReplaceAll(lines, "\r", "\n")
		if i > 1 {
			want = fmt.Sprintf("think 1%d", i-2)
		}
		if !strings.HasSuffix(m, "\n"+want) {
			t.Errorf("message %d is %q, want %q", i, m, want)
		}
	}
}

// ─── a real kill, at any moment ──────────────────────────────────

// Agenity is killed at any moment, once or again and again, while two people write. Nothing is lost, and nothing comes twice without a word about it.
func TestKilledAtAnyMomentWhileTwoPeopleWrite(t *testing.T) {
	for _, ends := range []int{1, 3} {
		for seed := range uint64(4) {
			t.Run(fmt.Sprintf("%d kills, %d", ends, seed), func(t *testing.T) {
				dice := rand.New(rand.NewPCG(seed, 11))
				h := newSpokenHouse(t)
				h.pace = quick
				h.r.KnowPeople(bothPeople)
				o := h.bob()
				defer h.tells(o)
				var ids []string
				for i := range 2 * ends {
					ids = append(ids, h.writes([]string{"", "p-1"}[i%2], fmt.Sprintf("say %d\ntool c%d\nsay 2", 3+dice.IntN(300), i)))
					time.Sleep(time.Duration(dice.IntN(40)) * time.Millisecond)
					if i%2 == 1 {
						h.again("killed")
						h.r.KnowPeople(bothPeople)
						o = h.open("bob")
					}
				}
				h.isDone(o)
				time.Sleep(2 * time.Second) // Agenity can still tell it to go on
				h.isDone(o)
				seen := map[string]int{}
				for _, m := range h.got("bob") {
					for i, id := range ids {
						switch {
						case strings.Contains(m, "[agenity-message "+id):
							if seen[id]++; seen[id] > 1 && !strings.Contains(m, "You may have had this message before") {
								t.Errorf("message %d came again without a word", i)
							}
						case strings.Contains(m, id):
							t.Errorf("Agenity names message %d, and the agent had it %d times: %.1500q", i, seen[id], m)
						}
					}
				}
				for i, id := range ids {
					if seen[id] == 0 {
						t.Errorf("message %d never came", i)
					}
				}
				once := map[string]bool{}
				for _, e := range h.kept {
					if once[e.ID] {
						t.Errorf("an answer is there twice: %q", e.Body)
					}
					once[e.ID] = true
				}
			})
		}
	}
}

// An agent was cut off in the middle of its work, and Agenity tells it to go on. A message that comes in that moment comes by itself, however
// far it is. It is no order from before, and an agent that reads it a second time there would do it twice.
func TestAWordToGoOnNamesNoMessageThatComesMeanwhile(t *testing.T) {
	const text = "say 7"
	for _, far := range []string{"it is done", "it is only stored", "the program does not have it"} {
		t.Run(far, func(t *testing.T) {
			h := newSpokenHouse(t)
			h.r.KnowPeople(bothPeople)
			slow := &logThatWaits{ConversationRepository: h.store.Conversations()}
			h.r.TalkOverACP(Spoken{Log: slow, Again: h.d.Again})
			o := h.bob()
			defer h.tells(o)
			h.ended(o, h.writes("", "say 3"))
			h.isDone(o)

			h.r.mu.Lock()
			hooks := h.r.workHooks
			h.r.mu.Unlock()
			came, stands, told := make(chan string, 1), make(chan struct{}), make(chan struct{})
			waits := sync.OnceFunc(func() { // the message goes no further until the agent is told to go on, or could have been
				close(stands)
				select {
				case <-told:
				case <-time.After(time.Second):
				}
			})
			writes := sync.OnceFunc(func() { go func() { came <- h.writes("p-1", text) }() })
			talked, tell := hooks.Talked, hooks.Tell
			hooks.Tell = func(name, text string) error {
				defer close(told)
				return tell(name, text)
			}
			cuts := func() { h.change("bob", func(d *desired) { d.work.Cut = &cut{At: time.Now(), Mid: true} }) }
			switch far {
			case "it is done": // while Agenity looks what is open
				hooks.Talked = func() []SentMessage { // nobody else asks for that: only bob was cut off
					writes()
					until(t, far, func() bool {
						return slices.ContainsFunc(h.got("bob"), func(m string) bool { return strings.HasSuffix(m, text) }) && o.rests()
					})
					return talked()
				}
			case "it is only stored":
				h.d.SetTaskStore(&tasksThatWait{h.store.Tasks(), text, waits}, "daemon")
				hooks.Talked = func() []SentMessage { writes(); <-stands; return talked() }
			case "the program does not have it": // and Agenity hears just now that the last program has died
				slow.mu.Lock()
				slow.text, slow.waits = text, waits
				slow.mu.Unlock()
				writes()
				<-stands
				cuts = func() {
					h.change("bob", func(d *desired) { d.work.Turn = time.Now() })
					h.r.cutOffOwn(h.as("bob"))
				}
			}
			h.r.KeepWork(hooks)
			cuts()

			ofAgenity := func(m string) bool { return strings.Contains(m, "from=Agenity]") }
			until(t, "it is told to go on", func() bool { return slices.ContainsFunc(h.got("bob"), ofAgenity) })
			id := <-came
			h.isDone(o)
			times := 0
			for _, m := range h.got("bob") {
				switch {
				case strings.Contains(m, "[agenity-message "+id):
					times++
				case strings.Contains(m, id), strings.Contains(m, text):
					t.Errorf("Agenity says the message once more that comes by itself: %.1500q", m)
				}
			}
			if times != 1 {
				t.Errorf("the message came %d times", times)
			}
		})
	}
}

// tasksThatWait stores a message with this text, and then waits.
type tasksThatWait struct {
	persistence.TaskRepository
	text  string
	waits func()
}

func (s *tasksThatWait) Save(ctx context.Context, task *persistence.Task) error {
	err := s.TaskRepository.Save(ctx, task)
	if strings.Contains(string(task.InputBlob), s.text) {
		s.waits()
	}
	return err
}

// logThatWaits waits before it takes an event with this text.
type logThatWaits struct {
	persistence.ConversationRepository
	mu    sync.Mutex
	text  string
	waits func()
}

func (s *logThatWaits) Append(ctx context.Context, id string, state []byte, events []persistence.ConversationEvent) ([]persistence.ConversationEvent, error) {
	s.mu.Lock()
	text, waits := s.text, s.waits
	s.mu.Unlock()
	if text != "" && slices.ContainsFunc(events, func(e persistence.ConversationEvent) bool { return strings.HasSuffix(e.Text, text) }) {
		waits()
	}
	return s.ConversationRepository.Append(ctx, id, state, events)
}
