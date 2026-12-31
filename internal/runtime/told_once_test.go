package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// A message is told to an agent once, whatever ends while it is on its way. Each test here halts Agenity where the message and that end cross, and
// lets it go on when the other one had its time. So none of them needs luck.

// lateLog is a log of conversations in which Agenity reads and writes no sooner than a test lets it.
type lateLog struct {
	persistence.ConversationRepository
	reads  func([]persistence.ConversationEvent)       // before Agenity hears of these
	writes func([]persistence.ConversationEvent) error // before these are stored
}

func (s *lateLog) Read(ctx context.Context, id string, after int64, limit int) ([]persistence.ConversationEvent, error) {
	all, err := s.ConversationRepository.Read(ctx, id, after, limit)
	if err == nil && s.reads != nil {
		s.reads(all)
	}
	return all, err
}

func (s *lateLog) Append(ctx context.Context, id string, state []byte, events []persistence.ConversationEvent) ([]persistence.ConversationEvent, error) {
	if s.writes != nil {
		if err := s.writes(events); err != nil {
			return nil, err
		}
	}
	return s.ConversationRepository.Append(ctx, id, state, events)
}

func cutOffIn(all []persistence.ConversationEvent) bool {
	return slices.ContainsFunc(all, func(e persistence.ConversationEvent) bool {
		return e.Kind == drive.TurnEnded && strings.Contains(string(e.Data), `"`+drive.Cut+`"`)
	})
}

func toldIn(all []persistence.ConversationEvent, text string) bool {
	return slices.ContainsFunc(all, func(e persistence.ConversationEvent) bool {
		return e.Kind == drive.Told && strings.HasSuffix(e.Text, text)
	})
}

// within waits until something is so, and goes on after a while when it never is.
func within(d time.Duration, is func() bool) {
	for end := time.Now().Add(d); !is() && time.Now().Before(end); time.Sleep(2 * time.Millisecond) {
	}
}

func to(name, from, text string) a2a.Message {
	return a2a.Message{Role: "user", Kind: "message", From: from, ContextID: name, Parts: []a2a.Part{{Kind: "text", Text: text}}}
}

// timesIn is how often an agent that is spoken with has got a message. Agenity itself may not say it in its own words.
func timesIn(t *testing.T, got []string, id, text string) (times int) {
	t.Helper()
	for _, m := range got {
		switch {
		case strings.Contains(m, "[agenity-message "+id):
			times++
		case strings.Contains(m, id), strings.Contains(m, text):
			t.Errorf("Agenity says the message %q, which comes by itself: %.1500q", text, m)
		}
	}
	return times
}

// A program ended in the middle of a turn, and the next one takes messages again before Agenity has noted that end. What somebody writes in between
// is on its way: it comes by itself, and what Agenity tells the agent after that does not say it once more.
func TestAMessageJustAfterTheProgramIsBack(t *testing.T) {
	const text = "say 6"
	for _, end := range []string{"killed", "told to stop", "its program dies"} {
		t.Run(end, func(t *testing.T) {
			h := newSpokenHouse(t)
			crosses := func() {
				now := h.r
				h.r.TalkOverACP(Spoken{Again: h.d.Again, Log: &lateLog{h.store.Conversations(), func(all []persistence.ConversationEvent) {
					if cutOffIn(all) { // Agenity hears of it when the message is noted
						within(10*time.Second, func() bool { _, unread := now.WorksForTest("bob"); return len(unread) > 0 })
					}
				}, func(all []persistence.ConversationEvent) error {
					if toldIn(all, text) { // and the program has the message when Agenity had its time to tell the agent something
						within(1500*time.Millisecond, func() bool { return slices.Contains(h.names(), "bob") })
					}
					return nil
				}}})
			}
			first := "say 5\nstill"
			if end == "its program dies" {
				first = "say 5\ndie"
				crosses()
			}
			o := h.bob()
			first = h.says("lead", "bob", first, false)
			if end != "its program dies" {
				until(t, "it says something", func() bool { return strings.Contains(string(o.sess.RingSnapshot()), "wörd4") })
				h.before = crosses
				h.again(end)
				o = h.open("bob")
			}
			h.ended(o, first) // the driver has noted it
			id := h.says("lead", "bob", text, false)
			h.ended(o, id)
			until(t, "it was told to go on", func() bool {
				return slices.ContainsFunc(h.got("bob"), func(m string) bool { return strings.Contains(m, "from=Agenity]") })
			})
			until(t, "it is done", o.rests)
			if n := timesIn(t, h.got("bob"), id, text); n != 1 {
				t.Errorf("the message came %d times in %q", n, h.got("bob"))
			}
		})
	}
}

// openQuestion is what stands on the screen of an agent in its terminal, so that a message waits until the person has answered.
const openQuestion = "Enter to confirm"

func asksOn(t *testing.T, s *session.Session) {
	t.Helper()
	_, err := s.Write([]byte(openQuestion))
	ok(t, err)
	until(t, "a question is open", func() bool { return strings.Contains(string(s.RingSnapshot()), openQuestion) })
}

func answersOn(t *testing.T, s *session.Session) {
	t.Helper()
	_, err := s.Write([]byte("\ra\rb\rc\r"))
	ok(t, err)
}

// tellings is how often an agent in its terminal was told of a message: by its knock, or by the words of Agenity.
func tellings(t *testing.T, store persistence.TaskRepository, lines []string, id, text string) (times int) {
	t.Helper()
	for _, line := range lines {
		if strings.Contains(line, "taskID="+id) {
			times++
		} else if m := fromAgenity.FindStringSubmatch(line); m != nil {
			row, err := store.Get(context.Background(), m[1])
			ok(t, err)
			var msg a2a.Message
			ok(t, json.Unmarshal(row.InputBlob, &msg))
			if words := msg.Parts[0].Text; strings.Contains(words, id) || strings.Contains(words, text) {
				times++
			}
		}
	}
	return times
}

// The program of an agent that works in its terminal ends and is started again while a message for it is on its way. The next program hears of it
// once, whoever brings it: a knock that comes by itself, or Agenity that tells it to go on. And it hears of it also when it had nothing else to do.
func TestTheProgramInATerminalEndsWithAMessageOnItsWay(t *testing.T) {
	const text = "Make the pictures smaller."
	for _, c := range []struct {
		name, from  string
		works, asks bool
		stores      bool // it ends while the message is stored
		fresh       bool // Agenity leaves it ended, and the person starts it without its conversation
		restart     bool // it has not heard yet that Agenity was started again
	}{
		{name: "it is being stored", from: "lead", works: true, stores: true},
		{name: "it waits for the person, who wrote it", from: "operator", works: true, asks: true},
		{name: "it waits, and nothing else is open", from: "lead", asks: true},
		{name: "it was typed and not read, and nothing else is open", from: "lead"},
		{name: "it was typed after a restart, of which the agent has not heard yet", from: "somebody", restart: true},
		{name: "it waits for the person, who then starts the agent anew", from: "operator", asks: true, fresh: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newWorkHouse(t)
			toldAgain := func() bool { return len(h.names()) > 0 }
			h.before = func() {
				h.r.TalkOverACP(Spoken{Log: h.store.Conversations(), Again: h.d.Again})
				if c.fresh {
					h.r.pace.steady = 0 // each has run long enough
				}
				d := h.d
				h.r.OnStartedAgain(func(name string, since time.Time) { // Agenity could be faster
					within(time.Second, toldAgain)
					d.SendMissed(name, since)
				})
			}
			h.helper("ann", SpawnSpec{})
			h.again("told to stop") // one that has just come back is started again when its program ends
			until(t, "ann is back", func() bool { s, _ := h.r.Get("ann"); return s != nil })
			h.listens("ann")
			h.settled()
			if c.works {
				h.says("lead", "ann", "Measure the page.", true)
			}
			h.forgets()
			s, _ := h.r.Get("ann")
			before := len(h.heard("ann"))
			if c.restart {
				h.change("ann", func(d *desired) { d.work.Cut, d.tellAt = &cut{At: time.Now(), Mid: true}, time.Now().Add(time.Hour) })
			}
			id := ""
			ends := func() {
				_, err := s.Inject([]byte("\rcrash\r"))
				ok(t, err)
				if c.fresh {
					until(t, "the message has not got there", func() bool {
						row, err := h.store.Tasks().Get(t.Context(), id)
						ok(t, err)
						return row.State == string(a2a.TaskStateFailed)
					})
					until(t, "her end is noted", func() (noted bool) {
						h.change("ann", func(d *desired) { noted = d.ended != "" && !d.missing.IsZero() })
						return noted
					})
					h.change("ann", func(*desired) { h.r.pace.steady = quickPace.steady }) // the next one has just begun
					_, err := h.r.StartNow(Doer{Actor: "operator"}, "ann", false, false)
					ok(t, err)
				}
				until(t, "ann is back", func() bool { now, _ := h.r.Get("ann"); return now != nil && now != s })
				h.change("ann", func(d *desired) { d.tellAt = time.Time{} })
			}
			if c.asks {
				asksOn(t, s)
			}
			if c.stores {
				h.d.SetTaskStore(&tasksThatWait{h.store.Tasks(), text, func() {
					if now, _ := h.r.Get("ann"); now == s {
						ends()
						h.listens("ann")
						within(time.Second, toldAgain)
					}
				}}, "daemon")
			}
			task, err := h.d.Deliver(t.Context(), to("ann", c.from, text))
			ok(t, err)
			id = task.ID
			if !c.stores {
				if !c.asks {
					until(t, "the knock is there", func() bool { return tellings(t, h.store.Tasks(), h.heard("ann")[before:], id, text) == 1 })
					before = len(h.heard("ann"))
				}
				ends()
			}
			times := func() int { return tellings(t, h.store.Tasks(), h.heard("ann")[before:], id, text) }
			within(5*time.Second, func() bool { return times() > 0 })
			time.Sleep(700 * time.Millisecond)
			if n := times(); n != 1 {
				t.Errorf("the next program hears of the message %d times: %q", n, h.heard("ann")[before:])
			}
		})
	}
}

// Agenity has a message in its hands and goes away. The next one brings it: nobody else knows of it, and whoever wrote it was told that it comes, or
// nothing. The program of an agent on another computer runs on meanwhile and may have it. That one gets it once too.
func TestAgenityGoesAwayWithAMessageInItsHands(t *testing.T) {
	const text = "say 7"

	t.Run("it is being stored for one that rests", func(t *testing.T) {
		h := newWorkHouse(t)
		h.helper("ann", SpawnSpec{})
		h.says("lead", "ann", "Look at the pictures.", true)
		h.says("ann", "lead", "They are small enough.", true)
		h.ends("ann")
		stands, goes := make(chan struct{}), make(chan struct{})
		stand := sync.OnceFunc(func() { close(stands) }) // it is stored again when it failed
		h.d.SetTaskStore(&tasksThatWait{h.store.Tasks(), text, func() { stand(); <-goes }}, "daemon")
		was := h.d
		go func() { _, _ = was.Deliver(context.Background(), to("ann", "lead", text)) }()
		<-stands
		next := h.asItIs()
		close(goes)
		h.r.Shutdown(10 * time.Second)
		next()
		before := len(h.heard("ann"))
		h.next()
		h.listens("ann")
		id := rowOf(t, h.store.Tasks(), text)
		times := func() int { return tellings(t, h.store.Tasks(), h.heard("ann")[before:], id, text) }
		within(5*time.Second, func() bool { return times() > 0 })
		time.Sleep(500 * time.Millisecond)
		if n := times(); n != 1 {
			t.Errorf("she hears of the message %d times: %q", n, h.heard("ann")[before:])
		}
	})

	t.Run("in a Pod and spoken with", func(t *testing.T) {
		a := newSpokenAfar(t)
		var d *A2ADeliverer
		talks := func(writes func([]persistence.ConversationEvent) error) {
			d = NewA2ADeliverer(a.r)
			d.SetTaskStore(a.store.Tasks(), "daemon")
			a.r.OnStartedAgain(d.SendMissed)
			a.r.TalkOverACP(Spoken{Log: &lateLog{ConversationRepository: a.store.Conversations(), writes: writes}, Again: d.Again})
			a.r.KeepWork(WorkHooks{Talked: d.Talked, Tell: d.TellToGoOn})
		}
		stands, goes := make(chan struct{}), make(chan struct{})
		stand := sync.OnceFunc(func() { close(stands) }) // the program tries to store it more than once
		talks(func(all []persistence.ConversationEvent) error {
			if toldIn(all, text) {
				stand()
				<-goes
				return errors.New("sql: database is closed")
			}
			return nil
		})
		o := a.bob(a.git)
		a.ended(o, a.says(o, "say 2"))
		until(t, "it is done", o.rests)
		was := d
		go func() { _, _ = was.Deliver(context.Background(), to("bob", "operator", text)) }()
		<-stands
		next := a.asItIs()
		close(goes)
		a.r.Shutdown(5 * time.Second)
		next()
		a.starts()
		talks(nil)
		comeBack(t, a.r, 1)
		o = a.open()
		id := rowOf(t, a.store.Tasks(), text)
		within(5*time.Second, func() bool { return timesIn(t, a.got(), id, text) > 0 })
		time.Sleep(300 * time.Millisecond)
		until(t, "it is done", o.rests)
		if n := timesIn(t, a.got(), id, text); n != 1 {
			t.Errorf("the message came %d times in %q", n, a.got())
		}
		if unread := a.r.Unread("bob"); len(unread) > 0 {
			t.Errorf("it has read all, and Agenity still has %q", unread)
		}
		a.r.mu.Lock()
		defer a.r.mu.Unlock()
		if waits := a.r.wantedLocked("bob").work.Waits; len(waits) > 0 {
			t.Errorf("it has read all, and the next Agenity would look at %q", waits)
		}
	})

	for _, c := range []struct {
		name   string
		typed  bool // her program has it, but has not read it
		killed bool // Agenity, and not told to stop
		toGoOn bool // she was told to go on in a new container meanwhile
	}{
		{name: "in the terminal of a Pod where it waits killed", killed: true},
		{name: "in the terminal of a Pod where it waits told to stop"},
		{name: "in the terminal of a Pod where it waits and she goes on killed", killed: true, toGoOn: true},
		{name: "in the terminal of a Pod where it was typed killed", killed: true, typed: true},
		{name: "in the terminal of a Pod where it was typed told to stop", typed: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newPodHouse(t)
			_, s := h.begin(h.r, SpawnSpec{RepoURL: h.git, startedBy: h.boss.AgentID})
			h.asks("ada", "Measure how much memory the page needs.")
			change := func(how func(*desired)) {
				h.r.mu.Lock()
				defer h.r.mu.Unlock()
				d := h.r.wantedLocked("ada")
				how(d)
				ok(t, h.r.saveLocked(d))
			}
			work := func() work {
				h.r.mu.Lock()
				defer h.r.mu.Unlock()
				return h.r.wantedLocked("ada").work
			}
			if !c.typed {
				asksOn(t, s)
			}
			before := len(h.heard("ada"))
			task, err := h.d.Deliver(t.Context(), to("ada", "operator", text))
			ok(t, err)
			times := func() int { return tellings(t, h.store.Tasks(), h.heard("ada")[before:], task.ID, text) }
			if c.typed {
				until(t, "the knock is there, and Agenity knows it", func() bool { return times() == 1 && len(work().Waits) == 0 })
			}
			if c.toGoOn {
				change(func(d *desired) { d.work.Cut = &cut{At: time.Now(), Mid: true, Own: true, Why: "It was evicted."} })
				until(t, "she is told to go on", func() bool { return h.told.Load() == 1 && work().Cut == nil })
			}
			// She was told to go on before, and the person has written nothing since.
			change(func(d *desired) { d.work.Told, d.work.Word = []time.Time{time.Now()}, time.Time{} })
			if c.killed {
				h.killed(h.r)
			} else {
				h.r.Shutdown(10 * time.Second)
			}
			h.next()
			until(t, "ada is there", func() bool {
				s, _ = h.r.Get("ada")
				return s != nil && strings.Contains(string(s.RingSnapshot()), "I am ada")
			})
			if !c.typed {
				answersOn(t, s)
			}
			within(6*time.Second, func() bool { return times() > 0 })
			time.Sleep(700 * time.Millisecond)
			if n := times(); n != 1 {
				t.Errorf("ada hears of the message %d times: %q", n, h.heard("ada")[before:])
			}
			if w := work(); !w.Word.IsZero() {
				t.Error("the message counts as a new word of the person, and agents that stand still would go on")
			} else if len(w.Waits) > 0 {
				t.Errorf("she has it, and the next Agenity would bring %q", w.Waits)
			}
		})
	}
}

// A message that is held back for want of money comes with the word that there is money again. The next Agenity does not bring it beside that.
func TestAMessageThatIsHeldBackIsBroughtByNobodyElse(t *testing.T) {
	h := aSpender(t, 0)
	ok(t, h.calls("ben", 3))
	h.change("ben", func(d *desired) { d.work.Unread, d.work.Waits = []string{"a message"}, []string{"a message"} })
	if h.r.holdsBack("a message") == "" {
		t.Fatal("it is not held back")
	}
	h.change("ben", func(d *desired) {
		if !d.owed || len(d.work.Waits) > 0 || len(d.work.Unread) != 1 {
			t.Errorf("he is told of it: %v, and it is brought besides: %q", d.owed, d.work.Waits)
		}
	})
}

// rowOf is the message with this text.
func rowOf(t *testing.T, store persistence.TaskRepository, text string) string {
	t.Helper()
	rows, err := store.List(t.Context(), persistence.TaskListOpts{Newest: true, Limit: 50})
	ok(t, err)
	for _, row := range rows {
		if strings.Contains(string(row.InputBlob), text) {
			return row.ID
		}
	}
	t.Fatalf("no message says %q", text)
	return ""
}
