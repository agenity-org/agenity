package drive

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// world is a conversation with all that can happen to it, in one goroutine and without a clock of its own: the real driver, and
// around it a line, a carrier and a program that do one small step each. A seed decides who is next, so each order of
// events comes some time, and comes again with its seed. The hundred deaths show the same with real processes, but only the orders
// that a computer happens to make.
type world struct {
	by    *rand.Rand
	log   *memory
	t     *talk // nil while there is no Agenity
	now   time.Time
	calm  bool // nothing dies any more
	unfit bool // the program does not do for this way, and the agent goes into its terminal
	trace []string

	far   bool     // the line says all once more to each Agenity that comes
	down  [][]byte // from Agenity, and not yet there
	up    [][]byte // from the carrier, and not yet here
	shown [][]byte // all that the terminal has shown

	store string   // the name of the store of the carrier, a new one in a new home
	lines []string // of that store: the kind and the text
	sent  int      // the number of the newest one that was sent
	asked bool     // it knows from where on
	tells []given1
	gave  map[string]bool
	runs  int // so often a program was started
	homes int // so often it had a new home

	prog *prog             // nil when none runs
	file map[string][]kept // what the programs have kept, by the conversation
	had  []*had            // each time that a program has got a message
	full []*full           // each answer that a program has said to its end
	ids  int

	newest *full // of them, until something comes behind it

	deaf bool  // its program takes nothing into a turn that runs
	shut int   // so often from now on its program begins no new conversation
	why  error // it does not do
}

// full is an answer behind which its model has called no tool. The program goes on after it only for another message.
type full struct {
	id, text string
	to       []string // the messages that the model had by then, and had not answered
	called   bool     // the next thing that it does is a call of a tool: nobody can tell whether that belongs to the same answer
}

type given1 struct{ id, text string }

type kept struct {
	kind, id, text string
	over           bool // of a call
	taken          bool // of a message that was put into a turn: the model has it
	had            *had
}

// had is one time that a program has got a message.
type had struct {
	name  string // of the call: turn:m3, steer:m3#2
	text  string
	began bool // a turn began with it
	read  bool // a call of the model has taken it in the turn that it was put into
	said  int  // so many answers with words have begun since
	after int  // so much was said since the model has it
	calls int  // so many calls have ended since
	ended string
	own   bool // the program began that turn by itself
	gone  bool // the program has lost that conversation
	full  bool // the model has it, and has said an answer to its end since
	fault bool // the program has it, and has said that it did not work
	heard bool // the model has it, and has said something since, in whatever turn
}

func (h *had) message() string {
	_, id, _ := strings.Cut(h.name, ":")
	id, _, _ = strings.Cut(id, "#")
	return id
}

type prog struct {
	run     string
	in      []string // it was given that, and has not read it
	slow    []string // its turn has said that, and it is not out yet: the answer to an offer goes another way, and overtakes it
	out     []string // it has said that, and the carrier has not stored it
	session string
	again   []string // what it says once more before it reads on
	on      *does
	helps   bool // a helper of it works
}

// does is a turn of the program.
type does struct {
	id      string // of the call, "" when it began it by itself
	calls   int    // of the model, that are to come
	steps   []func()
	had     []*had
	unread  []int // in what it has kept
	stopped bool
	leaves  bool
	broke   bool
}

// ─── the log ─────────────────────────────────────────────────────

type memory struct {
	persistence.ConversationRepository
	state []byte
	all   []persistence.ConversationEvent
	is    map[string]bool
}

func (m *memory) Append(_ context.Context, _ string, state []byte, events []persistence.ConversationEvent) (added []persistence.ConversationEvent, _ error) {
	m.state = slices.Clone(state)
	for _, e := range events {
		if m.is[e.ID] {
			continue
		}
		m.is[e.ID] = true
		e.N = int64(len(m.all) + 1)
		m.all, added = append(m.all, e), append(added, e)
	}
	return added, nil
}

func (m *memory) Get(context.Context, string) (*persistence.Conversation, error) {
	return &persistence.Conversation{ID: "one", Agent: "nova", Program: "made", Last: int64(len(m.all)), State: m.state}, nil
}

func (m *memory) Heard(context.Context, string, int64) error { return nil }

func (m *memory) Sizes(_ context.Context, _ string, kinds ...string) (map[string]int64, error) {
	is := map[string]int64{}
	for _, e := range m.all {
		if slices.Contains(kinds, e.Kind) {
			is[e.About] += int64(len(e.Text))
		}
	}
	return is, nil
}

func (m *memory) Find(_ context.Context, _, id string) (*persistence.ConversationEvent, error) {
	for _, e := range m.all {
		if e.ID == id {
			return &e, nil
		}
	}
	return nil, nil
}

func (m *memory) Read(_ context.Context, _ string, after int64, limit int) ([]persistence.ConversationEvent, error) {
	all := m.all[min(int(after), len(m.all)):]
	return all[:min(limit, len(all))], nil
}

// ─── Agenity ─────────────────────────────────────────────────────

func newWorld(seed uint64) *world {
	w := &world{by: rand.New(rand.NewPCG(seed, 2)), log: &memory{is: map[string]bool{}}, now: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC),
		store: "store0", file: map[string][]kept{}, gave: map[string]bool{}}
	w.far, w.deaf = w.by.IntN(2) == 0, w.by.IntN(5) == 0
	w.comes()
	return w
}

func (w *world) notes(says string, args ...any) {
	w.trace = append(w.trace, fmt.Sprintf(says, args...))
}

func (w *world) comes() {
	w.notes("Agenity comes")
	w.now = w.now.Add(time.Millisecond) // its questions have the time in their names
	t := &talk{a: NewACP(w.log), id: "one", spec: Spec{Agent: "nova", Program: "made", Dir: "/work", Unfit: func(why error) { w.unfit, w.why = true, why }}, done: make(chan struct{}), news: make(chan struct{}),
		clock: func() time.Time { return w.now }, last: int64(len(w.log.all))}
	if len(w.log.state) > 0 {
		if err := json.Unmarshal(w.log.state, &t.st); err != nil {
			panic(err)
		}
	}
	if err := t.remember(context.Background()); err != nil {
		panic(err)
	}
	t.out = &outbox{}
	t.out.some = sync.NewCond(&t.out.mu)
	w.t, w.up = t, nil
	if w.far {
		w.up = slices.Clone(w.shown)
	}
	t.comes()
}

// does is one step of the goroutine of a conversation.
func (w *world) does(do func()) {
	from := len(w.log.all)
	do()
	w.t.givesNext()
	w.t.store()
	w.down, w.t.out.all = append(w.down, w.t.out.all...), nil
	for _, e := range w.log.all[from:] {
		w.notes("  %d %s about=%s turn=%s %.60q %s", e.N, e.Kind, e.About, e.Turn, e.Text, short(string(e.Data)))
	}
}

func short(s string) string {
	if len(s) > 90 {
		return s[:90]
	}
	return s
}

// hears gives Agenity the next piece of what the terminal shows, or some.
func (w *world) hears() (over bool) {
	n := 1 + w.by.IntN(min(4, len(w.up)))
	w.does(func() {
		for _, b := range w.up[:n] {
			in := &split{frame: func(verb string, rest []byte) {
				one := arrived{verb: verb}
				if verb == "line" {
					var ok bool
					if one.n, one.text, ok = readLine(rest); !ok {
						panic("a line that nobody can read")
					}
					w.notes("Agenity hears %d %.150s", one.n, one.text)
				} else {
					one.rest = strings.Fields(string(rest))
					w.notes("Agenity hears %s %s", verb, rest)
				}
				w.t.arrives(one)
			}, other: func([]byte) {}}
			_, _ = in.Write(b)
		}
	})
	w.up = w.up[n:]
	return false
}

// goes ends Agenity. What it wrote last may never have come into the line.
func (w *world) goes() {
	w.t = nil
	w.down = w.down[:len(w.down)-w.by.IntN(min(3, len(w.down)+1))]
	w.up = nil
	w.notes("Agenity goes, %d pieces of it are on their way", len(w.down))
}

// ─── the carrier ─────────────────────────────────────────────────

func (w *world) shows(b []byte) {
	if w.far {
		w.shown = append(w.shown, b)
	}
	if w.t != nil {
		w.up = append(w.up, b)
	}
}

func (w *world) hello(to string) {
	run := "-"
	if w.prog != nil {
		run = w.prog.run
	}
	w.shows(frame("hello", w.store, len(w.lines), frameVersion, run, to))
}

func (w *world) carries() {
	b := w.down[0]
	w.down = w.down[1:]
	in := &split{other: func([]byte) {}, frame: func(verb string, rest []byte) {
		first, rest, _ := bytes.Cut(rest, []byte{' '})
		switch verb {
		case "who":
			w.hello(string(first))
		case "from":
			w.asked, w.sent = true, 0
			if string(first) == w.store {
				_, _ = fmt.Sscan(string(rest), &w.sent)
			}
		case "tell":
			id, text, _ := bytes.Cut(rest, []byte{' '})
			if w.prog == nil || w.prog.run != string(first) {
				return
			}
			if has, is := w.gave[string(id)]; is {
				if has {
					w.shows(frame("took", w.prog.run, string(id)))
				}
				return
			}
			w.gave[string(id)] = false
			w.tells = append(w.tells, given1{string(id), string(text)})
		case "again":
			if w.prog != nil && w.prog.run == string(first) {
				w.dies("it hangs")
			}
		}
	}}
	_, _ = in.Write(b)
}

func (w *world) givesOn() {
	one := w.tells[0]
	w.tells = w.tells[1:]
	w.prog.in = append(w.prog.in, one.text)
	w.gave[one.id] = true
	w.shows(frame("took", w.prog.run, one.id))
}

func (w *world) stores() {
	w.lines = append(w.lines, string(lineOut)+w.prog.out[0])
	w.prog.out = w.prog.out[1:]
}

func (w *world) sends() {
	w.shows(lineFrame(int64(w.sent+1), []byte(w.lines[w.sent])))
	w.sent++
}

func (w *world) starts() {
	w.runs++
	run := fmt.Sprintf("run%d", w.runs)
	w.lines = append(w.lines, string(lineBegan)+run)
	w.prog, w.gave, w.tells = &prog{run: run}, map[string]bool{}, nil
	w.notes("the program %s starts", run)
}

// dies ends the program. What it has said is stored first.
func (w *world) dies(why string) {
	w.notes("the program dies: %s", why)
	for len(w.prog.out) > 0 {
		w.stores()
	}
	w.lines = append(w.lines, string(lineEnded)+w.prog.run+" 137")
	w.prog, w.tells = nil, nil
}

// off ends the carrier, the program and the terminal. Agenity hears what was in the line, and that it ends.
func (w *world) off() {
	w.notes("the carrier dies")
	w.prog, w.tells, w.gave, w.asked, w.down = nil, nil, map[string]bool{}, false, nil
	if w.t != nil {
		for len(w.up) > 0 {
			w.hears()
		}
		w.does(func() { w.t.arrives(arrived{verb: "end"}) })
	}
	w.t, w.up, w.shown = nil, nil, nil
}

// forgets takes away what the programs have kept. The next one begins with nothing.
func (w *world) forgets() {
	if w.prog != nil {
		w.dies("somebody clears its home")
	}
	w.file = map[string][]kept{}
	for _, h := range w.had {
		h.gone = true
	}
	if w.by.IntN(4) == 0 {
		w.shut = 1 + w.by.IntN(3)
	}
}

// newHome is a computer of its own that is made anew: neither the carrier nor the program finds what was there.
func (w *world) newHome() {
	w.off()
	w.notes("its home is a new one")
	w.homes++
	w.store, w.lines, w.sent = fmt.Sprint("store", w.homes), nil, 0
	w.forgets()
}

// ─── the program ─────────────────────────────────────────────────

func (w *world) name(of string) string { w.ids++; return fmt.Sprint(of, w.ids) }

func (w *world) keeps(k kept) {
	w.file[w.prog.session] = append(w.file[w.prog.session], k)
	w.notes("the program keeps %s %s %.60q", k.kind, k.id, k.text)
}

func (w *world) says(v map[string]any) {
	v["jsonrpc"] = "2.0"
	b, _ := json.Marshal(v)
	w.prog.out = append(w.prog.out, string(b))
}

// slowly says what belongs to a turn. All of that stays in its order.
func (w *world) slowly(v map[string]any) {
	p := w.prog
	before := len(p.out)
	w.says(v)
	p.slow, p.out = append(p.slow, p.out[before]), p.out[:before]
}

// isOut is when all that its turns have said is out.
func (p *prog) isOut() { p.out, p.slow = append(p.out, p.slow...), nil }

func (w *world) news(u map[string]any) {
	for _, h := range w.had { // whatever it says now, it has that in front of it
		h.heard = h.heard || h.read && len(w.prog.again) == 0 && w.prog.on != nil
	}
	w.slowly(map[string]any{"method": "session/update", "params": map[string]any{"sessionId": w.prog.session, "update": u}})
}

func textOf(text string) map[string]any { return map[string]any{"type": "text", "text": text} }

func (w *world) reads() {
	p := w.prog
	var m struct {
		ID     string `json:"id"`
		Method string `json:"method"`
		Params struct {
			Session string `json:"sessionId"`
			Prompt  []struct{ Type, Text string }
		} `json:"params"`
	}
	if err := json.Unmarshal([]byte(p.in[0]), &m); err != nil {
		panic(err)
	}
	p.in = p.in[1:]
	w.notes("the program reads %s %s", m.Method, m.ID)
	text := ""
	for _, b := range m.Params.Prompt {
		text += b.Text
	}
	answer := func(v any) { w.says(map[string]any{"id": m.ID, "result": v}) }
	fault := func(code int, says string) {
		w.says(map[string]any{"id": m.ID, "error": map[string]any{"code": code, "message": says}})
	}
	switch m.Method {
	case "initialize":
		answer(map[string]any{"protocolVersion": 1, "agentInfo": map[string]any{"name": "made", "version": "1"},
			"agentCapabilities": map[string]any{"loadSession": true}, "_meta": map[string]any{"steering": map[string]any{"supported": !w.deaf}}})
	case "session/new":
		if w.shut > 0 {
			w.shut--
			fault(-32603, "Internal error: no space left on device")
			return
		}
		p.session = w.name("ses")
		w.file[p.session] = []kept{}
		answer(map[string]any{"sessionId": p.session})
	case "session/load":
		if _, is := w.file[m.Params.Session]; !is {
			fault(-32602, "Session not found")
			return
		}
		p.session = m.Params.Session
		w.saysAgain()
		answer(map[string]any{})
		p.again, p.out = append(p.again, p.out[len(p.out)-1]), p.out[:len(p.out)-1] // after all the rest
	case "session/cancel":
		if p.on != nil {
			p.on.stopped = true
		}
	case "session/prompt":
		if p.on != nil {
			fault(-32603, "Session already has an active ACP prompt")
			return
		}
		all := w.file[p.session]
		for i, k := range all { // what nobody took goes in beside it
			if k.kind == "put" && !k.taken {
				all[i].taken = true
				w.keeps(kept{kind: "user", id: w.name("late"), text: k.text})
			}
		}
		p.isOut()
		h := &had{name: m.ID, text: text, began: true, read: true}
		w.had = append(w.had, h)
		w.keeps(kept{kind: "user", id: w.name("user"), text: text, had: h})
		p.on = &does{id: m.ID, calls: 1 + w.by.IntN(3), had: []*had{h}}
	case steering:
		switch {
		case w.deaf:
			fault(noSuchMethod, "Method not found")
		case p.on == nil:
			answer(map[string]any{"outcome": "promptRequired"})
		case m.Params.Prompt[0].Type != "text":
			fault(-32602, "Invalid params")
		case !w.calm && w.by.IntN(20) == 0:
			fault(-32603, "Internal error: database is locked")
		default:
			h := &had{name: m.ID, text: text, own: p.on.id == ""}
			w.had = append(w.had, h)
			w.keeps(kept{kind: "put", id: w.name("put"), text: text, had: h})
			p.on.had, p.on.unread = append(p.on.had, h), append(p.on.unread, len(w.file[p.session])-1)
			if !w.calm && w.by.IntN(20) == 0 {
				w.dies("it has kept a message, and has not said so")
				return
			}
			if !w.calm && w.by.IntN(20) == 0 {
				h.fault = true
				fault(-32603, "Internal error: database is locked")
				return
			}
			answer(map[string]any{"outcome": "injected"})
		}
	default:
		fault(-32601, "Method not found")
	}
}

func (w *world) saysAgain() {
	p := w.prog
	out := p.out
	p.out = nil
	for _, k := range w.file[p.session] {
		switch k.kind {
		case "user":
			w.news(map[string]any{"sessionUpdate": "user_message_chunk", "messageId": k.id, "content": textOf(k.text)})
		case "said":
			w.news(map[string]any{"sessionUpdate": "agent_message_chunk", "messageId": k.id, "content": textOf(k.text)})
		case "thought":
			w.news(map[string]any{"sessionUpdate": "agent_thought_chunk", "messageId": k.id, "content": textOf(k.text)})
		case "tool":
			w.news(map[string]any{"sessionUpdate": "tool_call", "toolCallId": k.id, "status": "pending"})
			w.news(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": k.id, "status": map[bool]string{true: "completed", false: "failed"}[k.over]})
		}
	}
	p.isOut()
	p.again, p.out = p.out, out
}

// said notes for each message in the turn that something came behind it.
func (on *does) said(words bool) {
	for _, h := range on.had {
		if words {
			h.said++
		}
		if h.read {
			h.after++
		}
	}
}

// piece is a piece of a text. It is kept and then said, and the program can die between the two.
func (w *world) piece(kind, id, text string, first bool) func() {
	return func() {
		if w.prog.on.said(kind == "said" && first); kind == "said" {
			w.newest = nil
		}
		all := w.file[w.prog.session]
		if i := slices.IndexFunc(all, func(k kept) bool { return k.kind == kind && k.id == id }); i >= 0 {
			all[i].text += text
		} else {
			w.keeps(kept{kind: kind, id: id, text: text})
		}
		if !w.calm && w.by.IntN(40) == 0 {
			w.dies("it has kept a word, and has not said it")
			return
		}
		w.news(map[string]any{"sessionUpdate": map[string]string{"said": "agent_message_chunk", "thought": "agent_thought_chunk"}[kind], "messageId": id, "content": textOf(text)})
	}
}

// works is one small step of a turn.
func (w *world) works() {
	p := w.prog
	on := p.on
	ends := func(why string) {
		for _, h := range on.had {
			h.ended = why
		}
		w.notes("the turn %s ends: %s", on.id, why)
		p.on = nil
		switch {
		case on.id == "":
		case why == "broke":
			w.slowly(map[string]any{"id": on.id, "error": map[string]any{"code": -32603, "message": "Internal error", "data": map[string]any{"status": 402}}})
		default:
			w.slowly(map[string]any{"id": on.id, "result": map[string]any{"stopReason": why}})
		}
	}
	switch {
	case on.stopped:
		ends("cancelled")
	case len(on.steps) > 0:
		do := on.steps[0]
		on.steps = on.steps[1:]
		do()
	case on.leaves && on.broke:
		ends("broke")
	case on.leaves:
		ends("end_turn")
	case len(on.unread) == 0 && on.calls <= 0:
		on.leaves = true // it has looked for the last time
	default:
		on.calls--
		w.thinks(on)
	}
}

// thinks is a call of the model: it takes all messages that are there, and then an answer comes.
func (w *world) thinks(on *does) {
	all := w.file[w.prog.session]
	for _, i := range on.unread {
		all[i].taken, all[i].had.read = true, true
		w.keeps(kept{kind: "user", id: all[i].id, text: all[i].text})
	}
	on.unread = nil
	if w.by.IntN(12) == 0 {
		on.broke, on.leaves = true, true
		return
	}
	// A model takes longer than the way out: before its first word comes, all that was before its call is out. But when it is called, not yet.
	on.steps = append(on.steps, w.prog.isOut)
	var is *full
	for _, kind := range []string{"thought", "said"} {
		if w.by.IntN(3) > 0 {
			id := w.name(kind)
			is = &full{id: id}
			for n := range 1 + w.by.IntN(3) {
				text := fmt.Sprintf("%s-w%d ", id, n)
				is.text += text
				on.steps = append(on.steps, w.piece(kind, id, text, n == 0))
			}
			if kind == "thought" {
				is = nil
			}
		}
	}
	var calls []string
	for range max(w.by.IntN(4)-1, 0) { // an answer says all its calls before the first one runs
		calls = append(calls, w.name("call"))
	}
	if is != nil && len(calls) == 0 {
		var to []*had
		for _, h := range on.had {
			if h.read && !h.full {
				to, is.to = append(to, h), append(is.to, h.message())
			}
		}
		on.steps = append(on.steps, func() {
			w.notes("%s was said to its end, for %v", is.id, is.to)
			w.full, w.newest = append(w.full, is), is
			for _, h := range to {
				h.full = true
			}
		})
	}
	for _, id := range calls {
		on.steps = append(on.steps, func() {
			if on.said(false); w.newest != nil {
				w.newest.called, w.newest = true, nil
			}
			w.keeps(kept{kind: "tool", id: id})
			w.news(map[string]any{"sessionUpdate": "tool_call", "toolCallId": id, "status": "pending"})
		})
	}
	for _, id := range calls {
		on.steps = append(on.steps, func() {
			w.news(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": id, "status": "in_progress"})
		}, func() {
			all := w.file[w.prog.session]
			all[slices.IndexFunc(all, func(k kept) bool { return k.id == id })].over = true
			if w.by.IntN(12) == 0 {
				w.notes("nobody says that %s has ended", id)
				return
			}
			for _, h := range on.had {
				h.calls++
			}
			w.news(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": id, "status": "completed"})
		})
	}
	if len(calls) > 0 { // what came out goes to the model
		on.calls = max(on.calls, 1)
	}
	if !w.prog.helps && w.by.IntN(8) == 0 {
		on.steps = append(on.steps, func() { w.prog.helps = true; w.helper("running") })
	}
}

func (w *world) helper(is string) {
	w.slowly(map[string]any{"method": childUpdate, "params": map[string]any{"childSessionId": "child", "parentSessionId": w.prog.session, "type": "status", "status": is}})
}

// wakes is a turn that the program begins by itself, because its helper is done. Nothing says that it begins.
func (w *world) wakes() {
	w.notes("the program begins a turn by itself")
	w.prog.helps = false
	w.helper("completed")
	w.prog.on = &does{calls: 1 + w.by.IntN(2)}
}

// ─── who is next ─────────────────────────────────────────────────

// next lets one of those do a step that can. It says no when nobody can.
func (w *world) next() bool {
	var can []func()
	add := func(is bool, do func()) {
		if is {
			can = append(can, do)
		}
	}
	add(w.t != nil && len(w.up) > 0, func() { w.hears() })
	add(len(w.down) > 0, w.carries)
	add(w.asked && w.sent < len(w.lines), w.sends)
	if p := w.prog; p != nil {
		add(len(w.tells) > 0, w.givesOn)
		add(len(p.out) > 0, w.stores)
		add(len(p.slow) > 0, func() { p.out, p.slow = append(p.out, p.slow[0]), p.slow[1:] })
		add(len(p.again) > 0, func() { p.out, p.again = append(p.out, p.again[0]), p.again[1:] })
		add(len(p.in) > 0 && len(p.again) == 0, w.reads)
		add(p.on != nil, w.works)
		add(p.on == nil && p.helps, w.wakes)
	}
	add(w.prog == nil, w.starts)
	add(w.t == nil, w.comes)
	if len(can) == 0 {
		return false
	}
	can[w.by.IntN(len(can))]()
	return true
}

func (w *world) ticks(d time.Duration) {
	if w.prog != nil { // the slow way takes less time than the driver thinks, see overtakes and ownTurnStill
		w.prog.isOut()
	}
	if w.t != nil && slices.ContainsFunc(w.t.st.Owes, func(o owed) bool { return o.Stands == inTurn || o.Stands == isOffered }) {
		w.arrives()
	}
	w.now = w.now.Add(d)
	if !w.asked {
		w.hello("")
	}
	if w.t != nil {
		w.does(func() { w.t.looks(w.now) })
	}
}

// arrives lets all that the program has said come to Agenity.
func (w *world) arrives() {
	if w.prog != nil {
		for w.prog.isOut(); len(w.prog.out) > 0; {
			w.stores()
		}
	}
	for w.asked && w.sent < len(w.lines) {
		w.sends()
	}
	for len(w.up) > 0 {
		w.hears()
	}
}

// harms does something that nobody can foresee.
func (w *world) harms(told *int) {
	switch w.by.IntN(14) {
	case 12:
		w.newHome()
	case 13:
		w.forgets()
	case 0, 1:
		if w.prog != nil {
			w.dies("killed")
		}
	case 2:
		w.off()
	case 3, 4:
		if w.t != nil {
			w.goes()
		}
	case 5, 6:
		if w.t != nil && w.t.st.Stage == stageOpen && w.t.st.Turn != nil {
			w.notes("somebody presses Esc in %s", w.t.st.Turn.ID)
			w.does(w.t.cancels)
		}
	case 7:
		w.ticks(time.Duration(w.by.IntN(4000)) * time.Millisecond)
	default:
		if w.t != nil {
			*told++
			id := fmt.Sprint("m", *told)
			w.does(func() {
				w.t.takes(Message{ID: id, From: "operator", Person: writerOf(id), Talk: "talk of " + id, Text: "message " + id})
			})
		}
	}
}

func (w *world) rests() bool {
	return w.t != nil && w.prog != nil && w.prog.on == nil && !w.prog.helps && len(w.up)+len(w.down)+len(w.tells)+len(w.prog.slow)+len(w.prog.out)+len(w.prog.in)+len(w.prog.again) == 0 &&
		w.t.now.is.Open && !w.t.now.is.Turn && w.t.now.is.Waits == 0
}

// live runs a world, and says what is wrong at its end.
func live(seed uint64) (w *world, wrong error) {
	w = newWorld(seed)
	defer func() {
		if r := recover(); r != nil {
			wrong = fmt.Errorf("panic: %v", r)
		}
	}()
	told := 0
	calm := 3 + w.by.IntN(30) // steps between two harms
	for range 100 + w.by.IntN(500) {
		if w.by.IntN(calm) == 0 {
			w.harms(&told)
		}
		w.next()
		if w.unfit {
			back := w.takesBack()
			return w, errors.Join(w.gaveUp(), w.lost(told, back), w.twice(), w.whose(), w.unanswered(back))
		}
	}
	w.calm = true
	for n := 0; !w.rests() && !w.unfit; n++ {
		if n > 50_000 {
			return w, fmt.Errorf("it never comes to rest: %s, tolds %v, away %v, heard %v ago", w.log.state, len(w.t.tolds), w.t.isAway(w.now), w.now.Sub(w.t.heard))
		}
		if !w.next() {
			w.ticks(time.Second)
		}
	}
	var back []string
	if w.unfit {
		back = w.takesBack()
	}
	return w, errors.Join(w.gaveUp(), w.lost(told, back), w.twice(), w.whose(), w.unanswered(back))
}

// gaveUp looks whether a program that speaks ACP was given up only after a second one had opened no conversation either.
func (w *world) gaveUp() error {
	n := 0
	for _, e := range w.log.all {
		switch {
		case e.Kind == Opened:
			n = 0
		case e.Kind == Failed && strings.HasPrefix(e.ID, "failed:"), e.Kind == Noted && strings.HasPrefix(e.ID, "ended:"):
			n++
		}
	}
	if errors.Is(w.why, ErrOpensNone) && n < 2 {
		return fmt.Errorf("it is given up after %d: %w", n, w.why)
	}
	return nil
}

// takesBack is what the terminal gets, with what the driver has seen last. A turn that it worked on has its end in the log.
func (w *world) takesBack() (ids []string) {
	all, cut, err := NewACP(w.log).TakeBack(context.Background(), "one")
	if err != nil {
		panic(err)
	}
	for _, m := range all {
		ids = append(ids, m.ID)
	}
	w.notes("the terminal gets %v, and hears that it was cut off: %v", ids, cut)
	return ids
}

// lost looks for each message whether a model had it and could answer, or the log says why not.
func (w *world) lost(told int, back []string) error {
	notTaken := map[string]bool{}
	for _, e := range w.log.all {
		if e.Kind == NotTaken {
			notTaken[e.About] = true
		}
	}
	var all []error
	for n := range told {
		id := fmt.Sprint("m", n+1)
		if notTaken[id] || slices.Contains(back, id) || slices.ContainsFunc(w.had, func(h *had) bool {
			return h.message() == id && (h.began || h.read && (h.after > 0 || h.heard || h.ended == "end_turn"))
		}) {
			continue
		}
		all = append(all, fmt.Errorf("%s is lost", id))
	}
	return errors.Join(all...)
}

// twice looks whether a message came again without a word about that, or although the first time was enough.
func (w *world) twice() error {
	var all []error
	for i, h := range w.had {
		for _, before := range w.had[:i] {
			if before.message() != h.message() || before.gone || before.fault {
				continue
			}
			if !isAgain(h.text) {
				all = append(all, fmt.Errorf("%s came twice, and nobody says so to the model", h.message()))
			}
			enough := before.said > 2 // the call for the first one can have begun before the message, and what is said before that can come to us later
			switch {
			case before.ended == "": // the next program says what this one had
				enough = before.after > 0
			case before.ended == "end_turn" && !before.own: // nobody says how one of its own ends
				enough = before.said > 1 || before.calls > 0 && before.after > 0
			}
			if before.began || enough && !before.own { // of its own turns nobody sees where one ends
				all = append(all, fmt.Errorf("%s came again as %s, and %+v was enough", h.message(), h.name, *before))
			}
		}
	}
	return errors.Join(all...)
}

// unanswered looks whether each answer that was said to its end, and of which the log shows that, stands there whole and once, before
// the next one begins, and whether everybody whose message the model had has an answer.
func (w *world) unanswered(back []string) error {
	var all []error
	has := map[string]bool{} // the messages that have an answer, or are brought another way
	for _, id := range back {
		has[id] = true
	}
	gone := map[string]bool{}
	for _, h := range w.had { // its model says that it has answered already, or knows nothing of that and answers now
		has[h.message()] = has[h.message()] || h.read && (isAgain(h.text) || gone[h.message()])
		gone[h.message()] = gone[h.message()] || h.gone
	}
	for _, e := range w.log.all {
		var is AnswerData
		if e.Kind != SaidAll && e.Kind != TurnEnded || e.Text == "" {
			continue
		}
		if err := json.Unmarshal(e.Data, &is); err != nil {
			all = append(all, err)
		}
		for _, a := range is.For {
			has[a.ID] = true
			if a.Person != writerOf(a.ID) || a.Talk != "talk of "+a.ID || a.Read.IsZero() {
				all = append(all, fmt.Errorf("%s is for %+v", e.ID, a))
			}
		}
	}
	for _, f := range w.full {
		text, ends, stands := "", false, 0
		for _, e := range w.log.all {
			switch {
			case e.Kind == Said && e.About == f.id:
				text += e.Text
			case text == f.text && !ends && (e.Kind == SaidAll && e.About == f.id || e.Kind == TurnEnded && e.Text == f.text):
				stands++
			case text == "" || ends:
			case e.Kind == ToolBegan: // nobody can tell whether it belongs to the same answer
				text, ends = "", true
			case e.Kind == TurnEnded:
				var is EndedData
				_ = json.Unmarshal(e.Data, &is)
				if ends = true; is.Reason != Done { // nobody knows that it had come to its end
					text = ""
				}
			case e.Kind == Said:
				ends = true
			}
		}
		if text != f.text || stands == 0 && (!ends || f.called) {
			continue
		}
		if stands != 1 {
			all = append(all, fmt.Errorf("the answer %q for %v stands %d times in the log before the next one", f.text, f.to, stands))
		}
		for _, id := range f.to {
			if !has[id] {
				all = append(all, fmt.Errorf("%s was answered with %q, and nobody tells its writer", id, f.text))
			}
		}
	}
	return errors.Join(all...)
}

// writerOf is who has written a message: three people take turns, and "" is the first one.
func writerOf(id string) string { return []string{"", "p-1", "p-2"}[int(id[len(id)-1])%3] }

// whose looks whether the log names who wrote a message, wherever that begins a turn or goes into one.
func (w *world) whose() error {
	var all []error
	for _, e := range w.log.all {
		var is ToldData
		if e.Kind != TurnBegan && e.Kind != SteeredNow || !strings.HasPrefix(e.About, "m") {
			continue
		}
		if err := json.Unmarshal(e.Data, &is); err != nil || is.Person != writerOf(e.About) || is.Talk != "talk of "+e.About || is.At.IsZero() {
			all = append(all, fmt.Errorf("%s of %s says %s: %v", e.Kind, e.About, e.Data, err))
		}
	}
	return errors.Join(all...)
}

// Each order of events: at the end no message is lost, none came twice without a word, and each has its writer.
func TestEachOrderOfEvents(t *testing.T) {
	t.Parallel()
	worlds, first := 3000, uint64(time.Now().UnixNano())
	if s := orders(t); s != nil {
		first, worlds = s[0], int(s[1])
	}
	t.Logf("DRIVE_TEST_WORLDS=%d,%d", first, worlds)
	red := 0
	for n := range uint64(worlds) {
		w, wrong := live(first + n)
		if wrong == nil {
			continue
		}
		if os.Getenv("DRIVE_TEST_WORLDS") != "" { // the shortest is the one to look at
			fmt.Printf("RED %d %d %s\n", first+n, len(w.trace), strings.ReplaceAll(wrong.Error(), "\n", "; "))
		}
		if red++; red <= 3 {
			t.Errorf("DRIVE_TEST_WORLDS=%d,1: %v", first+n, wrong)
		}
		if worlds == 1 {
			t.Log(strings.Join(w.trace, "\n"))
		}
	}
	if red > 0 {
		t.Errorf("%d of %d are red", red, worlds)
	}
}

func orders(t *testing.T) []uint64 {
	var all []uint64
	for _, s := range strings.FieldsFunc(cmp.Or(os.Getenv("DRIVE_TEST_WORLDS"), ""), func(r rune) bool { return r == ',' }) {
		var n uint64
		if _, err := fmt.Sscan(s, &n); err != nil {
			t.Fatal(err)
		}
		all = append(all, n)
	}
	if len(all) != 2 {
		return nil
	}
	return all
}
