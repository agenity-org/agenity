package drive

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
)

// ACP is the driver that speaks with programs. Each conversation has one goroutine, and all that
// happens in it happens there, one after the other: first it is stored, then it has its effect.
type ACP struct {
	log persistence.ConversationRepository

	mu    sync.Mutex
	talks map[Conversation]*talk
}

func NewACP(log persistence.ConversationRepository) *ACP {
	return &ACP{log: log, talks: map[Conversation]*talk{}}
}

var _ Driver = (*ACP)(nil)

// Spec is what a conversation needs.
type Spec struct {
	ID      Conversation // of the one that goes on. A new one gets an ID when this is empty
	Agent   string
	Program string
	Dir     string             // the folder of the work, as the program sees it
	Session string             // a conversation that the program has and that is not in the log yet
	Line    io.ReadWriteCloser // the terminal in which the carrier runs
	Begins  <-chan struct{}    // is closed when the carrier begins there. nil: it begins now

	// Who says what every event carries. It may not wait for anything.
	Who func() Who
	// Rule answers a question of the program. Where it does not, somebody has to (Answer).
	Rule func(AsksData) (Answer, bool)
	// Shows gets what stands in the terminal beside the conversation, before the program speaks.
	Shows func([]byte)
	// Unfit is called once when the program does not speak ACP at all, or opens no conversation any more, see ErrOpensNone.
	Unfit func(why error)
}

// Tests change them.
var (
	callPatience  = 60 * time.Second // for the answer to a call that is no turn
	openPatience  = 3 * time.Minute  // for that a long conversation is said again
	quietTurn     = 2 * time.Minute  // then a program is asked whether it lives
	ownTurnStill  = 700 * time.Millisecond
	stillWithout  = 8 * time.Second // the same of a program that cannot be asked
	wakesWithin   = 10 * time.Second
	cancelWithin  = 30 * time.Second
	tickEach      = 250 * time.Millisecond
	whoEach       = 15 * time.Second      // the carrier is asked whether it is there, and what it has
	lineIsAway    = 5 * time.Second       // when it does not answer to that
	writeAgain    = time.Second           // after the line has refused something
	joinPieces    = 80 * time.Millisecond // so long pieces of text are put together
	storeAgain    = time.Second
	longestPieces = 64 << 10 // of text in one event
)

// Open implements Driver. It returns when the conversation is in the log. The program is asked in
// the background, and the event opened says when it takes messages. Until then they wait.
func (a *ACP) Open(ctx context.Context, s Spec) (Conversation, error) {
	known, err := (*persistence.Conversation)(nil), error(nil)
	if s.ID != "" {
		if known, err = a.log.Get(ctx, string(s.ID)); err != nil {
			return "", err
		}
	}
	if s.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			return "", err
		}
		s.ID = Conversation(id.String())
	}
	t := &talk{a: a, id: s.ID, spec: s, in: make(chan arrived, 64), do: make(chan command), done: make(chan struct{}), news: make(chan struct{})}
	isNew := known == nil
	if isNew {
		err = a.log.Begin(ctx, persistence.Conversation{ID: string(s.ID), Agent: s.Agent, Program: s.Program, Began: time.Now()})
		known = &persistence.Conversation{}
	}
	if err == nil {
		err = t.recalls(ctx, known)
	}
	if err == nil && !isNew && known.Agent != s.Agent {
		err = a.log.Goes(ctx, known.ID, s.Agent)
	}
	if err != nil {
		return "", err
	}
	if t.st.Session == "" && s.Session != "" {
		t.st.Session, t.st.Can.Resume = s.Session, true
	}
	a.mu.Lock()
	if old := a.talks[s.ID]; old != nil && !old.over() {
		a.mu.Unlock()
		return "", fmt.Errorf("the conversation %s has a writer already", s.ID)
	}
	a.talks[s.ID] = t
	a.mu.Unlock()
	t.out = newOutbox(s.Line)
	if isNew {
		if err := t.takesOver(ctx); err != nil {
			return "", err
		}
	}
	go t.reads()
	go t.run()
	return s.ID, nil
}

func (a *ACP) talk(c Conversation) *talk {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.talks[c]
}

func (a *ACP) in(ctx context.Context, c Conversation, do func(*talk) error) error {
	t := a.talk(c)
	if t == nil {
		return ErrNoneSuch
	}
	done := make(chan error, 1)
	select {
	case t.do <- command{func() error { return do(t) }, done}:
	case <-t.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
	select {
	case err := <-done:
		return err
	case <-t.done:
		select {
		case err := <-done:
			return err
		default:
			return ErrClosed
		}
	}
}

// Send implements Driver.
func (a *ACP) Send(ctx context.Context, c Conversation, m Message) error {
	return a.in(ctx, c, func(t *talk) error {
		t.takes(m)
		return nil
	})
}

// Steer implements Driver. Send does the same by itself where it can.
func (a *ACP) Steer(ctx context.Context, c Conversation, m Message) error {
	return a.in(ctx, c, func(t *talk) error {
		if t.st.Turn == nil || !t.st.Can.Steer {
			return ErrNotOffered
		}
		t.takes(m)
		return nil
	})
}

// Cancel implements Driver.
func (a *ACP) Cancel(ctx context.Context, c Conversation) error {
	return a.in(ctx, c, func(t *talk) error {
		if t.st.Stage != stageOpen || t.st.Turn == nil {
			return nil
		}
		t.cancels()
		return nil
	})
}

// Answer implements Driver.
func (a *ACP) Answer(ctx context.Context, c Conversation, request string, answer Answer) error {
	return a.in(ctx, c, func(t *talk) error { return t.answers(request, answer) })
}

// Set implements Driver. It returns when the program has said yes.
func (a *ACP) Set(ctx context.Context, c Conversation, option, value string) error {
	said := make(chan error, 1)
	err := a.in(ctx, c, func(t *talk) error {
		if t.st.Stage != stageOpen || !t.st.Can.Set {
			return ErrNotOffered
		}
		id := t.next("set")
		t.asked[id] = said
		t.tell(id, call(id, "session/set_config_option", map[string]any{"sessionId": t.st.Session, "configId": option, "value": value}))
		return nil
	})
	if err != nil {
		return err
	}
	select {
	case err := <-said:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Can implements Driver.
func (a *ACP) Can(c Conversation) (can Abilities) {
	_ = a.in(context.Background(), c, func(t *talk) error { can = t.st.Can; return nil })
	return can
}

// Session is the ID that the program itself gives a conversation, "" when it has none yet.
func (a *ACP) Session(c Conversation) (id string) {
	if a.in(context.Background(), c, func(t *talk) error { id = t.st.Session; return nil }) == nil {
		return id
	}
	if one, err := a.log.Get(context.Background(), string(c)); err == nil && one != nil { // it does not run
		var st state
		_ = json.Unmarshal(one.State, &st)
		id = st.Session
	}
	return id
}

// WorksFor are those who wait for what the agent does at this moment, nobody when it works for itself or not at all.
func (a *ACP) WorksFor(ctx context.Context, c Conversation) (who []Asker, err error) {
	err = a.in(ctx, c, func(t *talk) error { who = slices.Clone(t.worksFor()); return nil })
	return who, err
}

// Now is how a conversation stands at this moment.
type Now struct {
	Open    bool      // the program takes messages
	Turn    bool      // it works on one
	Waits   int       // messages that it has not begun with
	Helpers int       // of its own, that work
	Heard   time.Time // when it said something last
	Last    int64     // the newest event, see Event.N. Who follows them may be behind
}

// Now is all zero when the conversation does not run.
func (a *ACP) Now(c Conversation) Now {
	t := a.talk(c)
	if t == nil || t.over() {
		return Now{}
	}
	t.now.Lock()
	defer t.now.Unlock()
	return t.now.is
}

// Last is the newest conversation of an agent with a program, and whether the program can go on with it.
func (a *ACP) Last(ctx context.Context, agent, program string) (c Conversation, goes bool, err error) {
	all, err := a.log.Of(ctx, agent)
	if err != nil {
		return "", false, err
	}
	for _, one := range slices.Backward(all) {
		if one.Program == program {
			var st state
			_ = json.Unmarshal(one.State, &st)
			return Conversation(one.ID), st.Session == "" || st.Can.Resume, nil
		}
	}
	return "", false, nil
}

// takesOver is for a conversation that begins although the agent had one before: somebody has started it anew, or its program does not go on
// with that. What the program never got or read then comes into this one, and whoever waits for an answer to what it has read hears that there
// will be none. It is stored here before it is taken away there, so nothing gets lost in between.
func (t *talk) takesOver(ctx context.Context) error {
	all, err := t.a.log.Of(ctx, t.spec.Agent)
	if err != nil {
		return err
	}
	i := len(all) - 1
	for i >= 0 && (all[i].ID == string(t.id) || all[i].Program != t.spec.Program) {
		i--
	}
	if i < 0 {
		return nil
	}
	last := Conversation(all[i].ID)
	if old := t.a.talk(last); old != nil {
		select {
		case <-old.done:
		case <-time.After(callPatience): // where it stands is in the log after each step
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	one, err := t.a.log.Get(ctx, string(last))
	if err != nil || one == nil {
		return err
	}
	var st state
	if err := json.Unmarshal(one.State, &st); err != nil {
		return fmt.Errorf("the conversation before: %w", err)
	}
	waits := st.Left
	if st.Turn != nil {
		waits = append(slices.Clone(waits), st.Turn.For...)
	}
	works := st.Turn != nil && st.Turn.Took && !st.Turn.Busy
	for _, o := range st.Owes {
		if o.Stands == began && works {
			continue // the program has it, so it is one of those that wait for an answer
		}
		waits = slices.DeleteFunc(slices.Clone(waits), func(a Asker) bool { return a.of(o.ID) })
		m := o.Message
		m.Says, m.Before = t.a.wrote(last, m), 0
		t.takes(m)
	}
	for _, a := range waits {
		a.Says = t.a.wrote(last, Message{ID: a.ID})
		t.add(NotTaken, NotTaken+":"+a.ID, a.ID, "I was started anew while I worked on it, and I do not know it any more.", a.ToldData)
	}
	if len(t.events) == 0 {
		return nil
	}
	t.store()
	st.Owes, st.Left, st.Turn = nil, nil, nil
	state, err := json.Marshal(st)
	if err == nil {
		_, err = t.a.log.Append(ctx, string(last), state, nil)
	}
	return err
}

// wrote is what somebody has written, as it stands in the chat, "" when nobody knows.
func (a *ACP) wrote(c Conversation, m Message) string {
	if a == nil || m.Says != "" {
		return m.Says
	}
	var d ToldData
	if row, err := a.log.Find(context.Background(), string(c), "told:"+m.ID); err == nil && row != nil {
		_ = json.Unmarshal(row.Data, &d)
	}
	return d.Says
}

// TakeBack gives up a conversation that is over, because its agent works on without this program. It returns the messages to which the
// program has said nothing, for somebody who brings them another way, and whether the agent was cut off in its work, which it has to hear
// then. Nothing else follows from what this writes into the log, so whoever does that notes nothing as heard after it any more.
func (a *ACP) TakeBack(ctx context.Context, c Conversation) (all []Message, cut bool, err error) {
	t := &talk{a: a, id: c, news: make(chan struct{})}
	if last := a.talk(c); last != nil {
		select {
		case <-last.done:
		case <-ctx.Done():
			return nil, false, ctx.Err()
		}
		t.spec = last.spec
	}
	known, err := a.log.Get(ctx, string(c))
	if err != nil || known == nil {
		return nil, false, err
	}
	t.spec.Agent, t.spec.Program = known.Agent, known.Program
	if err := t.recalls(ctx, known); err != nil {
		return nil, false, err
	}
	t.expect = t.st.Kept + 1
	all, cut = t.givesUp()
	if t.store(); t.gone {
		return nil, false, ErrClosed
	}
	return all, cut, a.log.Heard(ctx, string(c), t.last)
}

// Heard notes that all that follows from the events up to n is done, and HeardTo is the last one.
func (a *ACP) Heard(ctx context.Context, c Conversation, n int64) error {
	return a.log.Heard(ctx, string(c), n)
}

func (a *ACP) HeardTo(ctx context.Context, c Conversation) (int64, error) {
	one, err := a.log.Get(ctx, string(c))
	if err != nil || one == nil {
		return 0, err
	}
	return one.Heard, nil
}

// Done is closed when the program and its terminal have ended and the last event is stored.
func (a *ACP) Done(c Conversation) <-chan struct{} {
	if t := a.talk(c); t != nil {
		return t.done
	}
	none := make(chan struct{})
	close(none)
	return none
}

// Events implements Driver. A reader that is slow holds nobody up: it reads from the log.
func (a *ACP) Events(ctx context.Context, c Conversation, after int64) (<-chan Event, error) {
	if known, err := a.log.Get(ctx, string(c)); err != nil {
		return nil, err
	} else if known == nil {
		return nil, ErrNoneSuch
	}
	out := make(chan Event)
	go func() {
		defer close(out)
		for {
			var news, over <-chan struct{}
			if t := a.talk(c); t != nil {
				news, over = t.waitsForNews(), t.done
			}
			rows, err := a.log.Read(ctx, string(c), after, 500)
			if err != nil && ctx.Err() == nil {
				log.Printf("[drive] the log of %s cannot be read: %v", c, err)
				rows = nil
				select {
				case <-ctx.Done():
				case <-time.After(storeAgain):
				}
				continue
			}
			for _, r := range rows {
				select {
				case out <- fromRow(r):
					after = r.N
				case <-ctx.Done():
					return
				}
			}
			if len(rows) > 0 {
				continue
			}
			if over == nil {
				return // nobody writes to it
			}
			select {
			case <-ctx.Done():
				return
			case <-news:
			case <-over:
				if rows, err := a.log.Read(ctx, string(c), after, 1); err == nil && len(rows) == 0 {
					return
				}
			}
		}
	}()
	return out, nil
}

func fromRow(r persistence.ConversationEvent) Event {
	e := Event{Conversation: Conversation(r.Conversation), N: r.N, ID: r.ID, At: r.At, Kind: r.Kind, Turn: r.Turn, About: r.About, Text: r.Text, Data: r.Data}
	_ = json.Unmarshal(r.Who, &e.Who)
	return e
}

// ─── what goes to the carrier ────────────────────────────────────

// outbox writes to a terminal in its own goroutine, because that can wait for the other side.
type outbox struct {
	mu   sync.Mutex
	some *sync.Cond
	all  [][]byte
	over bool
}

func newOutbox(to io.Writer) *outbox {
	o := &outbox{}
	o.some = sync.NewCond(&o.mu)
	again := writeAgain // read here: this goroutine can end after whoever began it
	go func() {
		for {
			o.mu.Lock()
			for len(o.all) == 0 && !o.over {
				o.some.Wait()
			}
			if len(o.all) == 0 {
				o.mu.Unlock()
				return
			}
			b := o.all[0]
			o.all = o.all[1:]
			o.mu.Unlock()
			for {
				if _, err := to.Write(b); err == nil || errors.Is(err, io.ErrShortWrite) {
					break
				}
				if o.ended() { // the reader sees the end of the terminal too
					return
				}
				time.Sleep(again) // else its line is away, and full
			}
		}
	}()
	return o
}

func (o *outbox) put(b []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.over {
		o.all = append(o.all, b)
		o.some.Signal()
	}
}

func (o *outbox) ended() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.over
}

func (o *outbox) end() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.over = true
	o.some.Signal()
}
