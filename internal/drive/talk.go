package drive

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
)

// talk is one conversation while its program runs.
type talk struct {
	a    *ACP
	id   Conversation
	spec Spec
	out  *outbox
	in   chan arrived
	do   chan command
	done chan struct{}

	st   state // where it stands. It is stored with the events
	last int64 // the number of the newest event

	// What this step of the goroutine adds. store writes it, and only then goes sends go out.
	events  []Event
	changed bool
	sends   [][]byte

	// What is in the log already, by the message or the call.
	have  map[string]int64 // how much of a text, by its kind and message
	began map[string]bool  // calls of tools
	ended map[string]bool
	calls map[string]int  // how often an ID has come
	told  map[string]bool // messages

	attached  bool // the carrier sends us its lines
	expect    int64
	got       int64 // has arrived, and the carrier does not know it yet
	rewound   time.Time
	askedWho  time.Time // when we asked the carrier whether it is there
	awaits    time.Time // since when it owes an answer to that, zero when it does not
	helloSeen time.Time // when it answered last
	begun     bool      // it has said something at all
	found     string    // the program that took messages when the Agenity before ended, until the carrier says whether it runs
	me        string    // stands in our questions and in its answers, so that they are not those of an Agenity before
	heard     time.Time // a line of the program came
	tolds     map[string]*sent
	asked     map[string]chan error
	replay    *replay
	count     int
	said      struct{ about, text string } // the newest answer of the turn that runs
	nameless  int                          // answers without an ID in this turn
	open      string                       // the one that goes on
	context   UsedData
	limited   bool
	faults    []byte // what the program wrote last where it writes its faults
	opened    bool   // it has spoken at least once in this start
	unfit     bool
	early     int    // how often it died in this start
	gone      bool   // there is no log any more
	hung      string // the run that we have ended
	hungAt    time.Time

	newsMu sync.Mutex
	news   chan struct{}

	now struct {
		sync.Mutex
		is Now
	}
}

// state is what the next Agenity has to know to go on with a conversation.
type state struct {
	Session string            `json:"session,omitempty"` // as the program calls it
	Store   string            `json:"store,omitempty"`   // of the carrier
	Kept    int64             `json:"kept,omitempty"`    // its lines up to here are in the log
	Run     string            `json:"run,omitempty"`     // of the program
	Stage   string            `json:"stage,omitempty"`
	How     string            `json:"how,omitempty"` // it was opened: new, load, resume
	Can     Abilities         `json:"can,omitzero"`
	Version string            `json:"version,omitempty"`
	Model   string            `json:"model,omitempty"`
	Turn    *turn             `json:"turn,omitempty"`
	Queue   []waiting         `json:"queue,omitempty"`
	Open    map[string]opencl `json:"open,omitempty"`    // calls that run, by the ID that the program gave
	Asks    []openAsk         `json:"asks,omitempty"`    // questions that nobody has answered
	Replies []sentReply       `json:"replies,omitempty"` // answers that the program may not have
	Forgot  map[string][]int  `json:"forgot,omitempty"`  // calls that the program did not keep, see nth
	Helpers []string          `json:"helpers,omitempty"` // that work
	Wakes   time.Time         `json:"wakes,omitzero"`    // the last helper has ended, and by then the agent has said something to that
}

type turn struct {
	Message
	Own    bool     `json:"own,omitempty"`    // the program began it by itself
	Took   bool     `json:"took,omitempty"`   // the program was given the message
	Off    bool     `json:"off,omitempty"`    // somebody ended it
	Tries  int      `json:"tries,omitempty"`  // the program died, and has not kept the message
	Joined []joined `json:"joined,omitempty"` // see joined.go
}

type waiting struct {
	Message
	Joins bool   `json:"joins,omitempty"` // it is being put into the turn that runs
	Into  string `json:"into,omitempty"`  // the turn that it was put into then
}

type opencl struct {
	About string   `json:"about"`
	Began bool     `json:"began,omitempty"`
	Tool  ToolData `json:"tool"`
}

type openAsk struct {
	Key     string          `json:"key"`
	ID      json.RawMessage `json:"id"`
	Options []Option        `json:"options,omitempty"`
}

type sentReply struct {
	ID   string          `json:"id"`
	Line json.RawMessage `json:"line"`
}

const (
	stageAsked   = "asked"   // it is asked what it can do
	stageOpening = "opening" // it opens the conversation
	stageOpen    = "open"
)

const mostTries = 3 // to give a program a message

// replay is a conversation that the program says once more.
type replay struct {
	have  map[string]int64
	calls map[string]int
	open  map[string]opencl
	user  struct{ id, text string }

	users    []string // the messages of ours that were in it
	answered int      // so many of them had something behind them
}

type command struct {
	do   func() error
	done chan error
}

// arrived is one message of the carrier, or other text of the terminal.
type arrived struct {
	verb string
	n    int64
	text []byte
	rest []string
	code int // of its program, at the end of a terminal
}

type sent struct {
	text  []byte
	at    time.Time
	again time.Time // it was sent once more, because a terminal can lose something
	took  time.Time // the program has been given it
	most  time.Duration
}

// ─── the goroutine ───────────────────────────────────────────────

// reads takes what the terminal shows apart.
func (t *talk) reads() {
	gives := func(one arrived) {
		select {
		case t.in <- one:
		case <-t.done:
		}
	}
	in := &split{
		frame: func(verb string, rest []byte) {
			switch verb {
			case "line":
				n, text, ok := readLine(rest)
				if !ok {
					n = -1
				}
				gives(arrived{verb: verb, n: n, text: bytes.Clone(text)})
			case "hello", "took":
				gives(arrived{verb: verb, rest: strings.Fields(string(rest))})
			}
		},
		other: func(b []byte) { gives(arrived{verb: "other", text: bytes.Clone(b)}) },
	}
	b := make([]byte, 64<<10)
	for {
		n, err := t.spec.Line.Read(b)
		_, _ = in.Write(b[:n])
		if err != nil {
			end := arrived{verb: "end"}
			if p, ok := t.spec.Line.(interface{ ExitCode() int }); ok {
				end.code = p.ExitCode() // it waits until the program has ended
			}
			gives(end)
			return
		}
	}
}

func (t *talk) run() {
	defer func() {
		t.out.end()
		close(t.done)
		for _, said := range t.asked {
			said <- ErrClosed
		}
	}()
	tick := time.NewTicker(tickEach)
	defer tick.Stop()
	t.me = uuid.NewString()
	if t.st.Stage == stageOpen {
		t.found = t.st.Run
	}
	t.askedWho = time.Now() // it says by itself that it is there, once a second
	for {
		var cmd *command
		over := false
		select {
		case one := <-t.in:
			over = t.gather(one)
		case c := <-t.do:
			cmd = &c
		case <-tick.C:
			t.looks(time.Now())
		}
		var err error
		if cmd != nil {
			err = cmd.do()
		}
		t.givesNext()
		t.store()
		if t.gone {
			err = ErrClosed
		}
		if cmd != nil {
			cmd.done <- err
		}
		if over || t.gone {
			return
		}
	}
}

// gather takes a message and those that come right after it. Pieces of a text come quickly one
// after the other, and one event for many of them is enough.
func (t *talk) gather(one arrived) (over bool) {
	var late <-chan time.Time
	size := 0
	for {
		over = t.arrives(one)
		if t.got > 0 && (len(t.in) == 0 || size>>16 != (size+len(one.text))>>16) {
			t.out.put(frame("got", t.got)) // it does not wait for the log: more can come meanwhile
			t.got = 0
		}
		size += len(one.text)
		if over || size > 1<<20 {
			return over
		}
		if one.verb != "line" || !bytes.Contains(one.text, []byte(`_chunk"`)) {
			select { // what is there already
			case one = <-t.in:
				continue
			default:
				return false
			}
		}
		if late == nil {
			late = time.After(joinPieces)
		}
		select {
		case one = <-t.in:
		case <-late:
			return false
		}
	}
}

func (t *talk) over() bool {
	select {
	case <-t.done:
		return true
	default:
		return false
	}
}

func (t *talk) waitsForNews() <-chan struct{} {
	t.newsMu.Lock()
	defer t.newsMu.Unlock()
	return t.news
}

// remember reads what of this conversation is in the log.
func (t *talk) remember(ctx context.Context) error {
	t.have, t.began, t.ended, t.calls, t.told = map[string]int64{}, map[string]bool{}, map[string]bool{}, map[string]int{}, map[string]bool{}
	t.tolds, t.asked = map[string]*sent{}, map[string]chan error{}
	for _, kind := range []string{Said, Thought} {
		all, err := t.a.log.Sizes(ctx, string(t.id), kind)
		if err != nil {
			return err
		}
		for about, size := range all {
			t.have[kind+":"+about] = size
		}
	}
	for kind, in := range map[string]map[string]bool{ToolBegan: t.began, ToolEnded: t.ended, Told: t.told} {
		all, err := t.a.log.Sizes(ctx, string(t.id), kind)
		if err != nil {
			return err
		}
		for about := range all {
			in[about] = true
			if kind == ToolBegan {
				id, k := callOf(about)
				t.calls[id] = max(t.calls[id], k)
			}
		}
	}
	for id, c := range t.st.Open { // it may not have begun yet: it waits for an answer
		_, k := callOf(c.About)
		t.calls[id] = max(t.calls[id], k)
	}
	return t.rememberTurn(ctx)
}

// rememberTurn finds the last words of a turn that runs on while there was no Agenity.
func (t *talk) rememberTurn(ctx context.Context) error {
	if t.st.Turn == nil {
		return nil
	}
	from, err := t.a.log.Find(ctx, string(t.id), "turn:"+t.st.Turn.ID+":began")
	if err != nil || from == nil {
		return err
	}
	for after := from.N; ; {
		rows, err := t.a.log.Read(ctx, string(t.id), after, 500)
		if err != nil || len(rows) == 0 {
			return err
		}
		for _, r := range rows {
			after = r.N
			switch {
			case r.Kind == ToolBegan:
				t.said.about, t.said.text = "", ""
			case r.Kind == Said && r.About != t.said.about:
				t.said.about, t.said.text = r.About, r.Text
			case r.Kind == Said:
				t.said.text += r.Text
			}
		}
	}
}

// aboutCall names a call. Some makers of models count their calls anew in each answer, so the
// same ID can come again.
func aboutCall(id string, k int) string {
	if k <= 1 {
		return id
	}
	return fmt.Sprintf("%s#%d", id, k)
}

// nth is which call of an ID the n-th one is that the program says again. It can die after it has
// said a call and before it has kept that, and then it does not say that one again.
func (st *state) nth(id string, n int) int {
	for _, gone := range st.Forgot[id] { // the smallest first
		if gone <= n {
			n++
		}
	}
	return n
}

// forgot notes the calls that a whole replay did not have.
func (t *talk) forgot(r *replay) {
	for id, n := range t.calls {
		if r.calls[id] == 0 {
			continue // it can be from before the program made its conversation shorter
		}
		for k := t.st.nth(id, r.calls[id]) + 1; k <= n; k++ {
			if t.st.Forgot == nil {
				t.st.Forgot = map[string][]int{}
			}
			t.st.Forgot[id] = append(t.st.Forgot[id], k)
		}
	}
}

func callOf(about string) (id string, k int) {
	if at := strings.LastIndexByte(about, '#'); at > 0 {
		if k, err := strconv.Atoi(about[at+1:]); err == nil && k > 1 {
			return about[:at], k
		}
	}
	return about, 1
}

// add puts an event into this step.
func (t *talk) add(kind, id, about, text string, data any) {
	e := Event{ID: id, At: time.Now(), Kind: kind, About: about, Text: text}
	if t.st.Turn != nil {
		e.Turn = t.st.Turn.ID
	}
	if data != nil {
		e.Data, _ = json.Marshal(data)
	}
	t.events = append(t.events, e)
}

// tell gives the program a line. It goes out after the events of this step are stored.
func (t *talk) tell(id string, text []byte) {
	if t.st.Run == "" {
		return
	}
	most := callPatience
	if id == openID {
		most = openPatience
	}
	if t.tolds[id] == nil {
		t.tolds[id] = &sent{text: text, at: time.Now(), again: time.Now(), most: most}
	}
	t.sends = append(t.sends, frame("tell", t.st.Run, id, text))
}

func (t *talk) next(what string) string {
	t.count++
	return fmt.Sprintf("%s:%d-%d", what, time.Now().UnixMilli(), t.count)
}

// store writes the events of this step and where the conversation stands, and then sends what
// follows from them. It tries that until it works: nothing may happen that is not in the log.
func (t *talk) store() {
	if len(t.events) > 0 || t.changed {
		who := Who{Agent: t.spec.Agent, Program: t.spec.Program}
		if t.spec.Who != nil {
			who = t.spec.Who()
		}
		who.Version, who.Model = t.st.Version, cmp.Or(who.Model, t.st.Model)
		of, _ := json.Marshal(who)
		rows := make([]persistence.ConversationEvent, len(t.events))
		for i, e := range t.events {
			rows[i] = persistence.ConversationEvent{ID: e.ID, At: e.At, Kind: e.Kind, Turn: e.Turn, About: e.About, Who: of, Text: e.Text, Data: e.Data}
		}
		state, err := json.Marshal(t.st)
		if err != nil {
			log.Printf("[drive] %s: %v", t.id, err) // only maps and strings of ours are in it
		}
		for pause := storeAgain; ; pause = min(2*pause, 30*time.Second) {
			added, err := t.a.log.Append(context.Background(), string(t.id), state, rows)
			if err == nil {
				if len(added) > 0 {
					t.last = added[len(added)-1].N
				}
				break
			}
			if strings.Contains(err.Error(), "database is closed") { // Agenity ends. The next one gets these lines once more
				t.gone = true
				return
			}
			log.Printf("[drive] what %s says cannot be stored, it waits: %v", t.spec.Agent, err)
			time.Sleep(pause)
		}
		if t.attached && t.replay == nil {
			t.sends = append(t.sends, frame("kept", t.st.Kept))
		}
		if len(t.events) > 0 {
			t.newsMu.Lock()
			close(t.news)
			t.news = make(chan struct{})
			t.newsMu.Unlock()
		}
	}
	t.now.Lock()
	t.now.is = Now{Open: t.st.Stage == stageOpen, Turn: t.st.Turn != nil, Waits: len(t.st.Queue), Helpers: len(t.st.Helpers), Heard: t.heard}
	t.now.Unlock()
	for _, b := range t.sends {
		t.out.put(b)
	}
	t.events, t.changed, t.sends = nil, false, nil
}

// ─── the carrier ─────────────────────────────────────────────────

func (t *talk) arrives(one arrived) (over bool) {
	now := time.Now()
	switch one.verb {
	case "other":
		if t.spec.Shows != nil {
			t.spec.Shows(one.text)
		}
	case "hello":
		if len(one.rest) >= 4 {
			t.helloed(one.rest[0], one.rest[1], one.rest[3], len(one.rest) > 4 && one.rest[4] == t.me, now)
		}
	case "took":
		if len(one.rest) == 2 && one.rest[0] == t.st.Run {
			t.took(one.rest[1], now)
		}
	case "line":
		switch {
		case !t.attached || one.n >= 0 && one.n < t.expect: // it was here before
		case one.n != t.expect:
			t.rewinds(now)
		default:
			t.expect++
			t.heard = now
			t.got = one.n
			t.lineOf(one.text[0], one.text[1:])
			if t.replay == nil {
				t.st.Kept = one.n
				t.changed = true
			}
		}
	case "end":
		if !t.begun {
			t.notFit(ErrNoCarrier)
		}
		if t.opened {
			t.add(Closed, "closed:"+t.st.Run, "", "", ClosedData{Code: one.code})
		}
		return true
	}
	return false
}

// rewinds asks for the lines from the last whole one on.
func (t *talk) rewinds(now time.Time) {
	if now.Sub(t.rewound) > 3*time.Second {
		t.rewound = now
		t.sends = append(t.sends, frame("from", t.st.Store, t.expect-1))
	}
}

// helloed hears that the carrier is there, how much it has and which program runs. answer says that it answers us. Without that it
// can be an old word: the terminal of another computer says all once more to an Agenity that comes back.
func (t *talk) helloed(store, last, run string, answer bool, now time.Time) {
	n, _ := strconv.ParseInt(last, 10, 64)
	t.begun = true
	if answer { // whoever reads the log from now on does not know from the Agenity before that this one takes messages
		if t.found != "" && t.found == run && t.st.Stage == stageOpen && t.st.Run == run {
			t.add(Opened, t.next("opened"), "", "", OpenedData{Session: t.st.Session, Run: run, Can: t.st.Can, Resumed: true, Again: true})
		}
		t.found = ""
	}
	if answer {
		if t.isAway(now) {
			t.isBack(now)
		}
		t.helloSeen, t.awaits = now, time.Time{}
	}
	if t.attached && store == t.st.Store {
		// Without a question it says so because it did not hear where to begin. And it can have lines
		// that never came here, or did not hear that they did.
		if !answer || n >= t.expect && now.Sub(t.heard) > 3*time.Second {
			t.rewinds(now)
		}
		return
	}
	if store == t.st.Store && n < t.st.Kept && !answer {
		t.asksWho(now)
		return
	}
	if store != t.st.Store { // it is a new one, and so is the program
		t.st.Store, t.st.Kept, t.st.Run, t.st.Stage = store, 0, "", ""
	}
	t.st.Kept = min(t.st.Kept, n) // the computer went off, and the carrier lost what we have
	t.expect, t.attached, t.changed, t.replay = t.st.Kept+1, true, true, nil
	t.rewound = now
	t.sends = append(t.sends, frame("kept", t.st.Kept), frame("from", store, t.st.Kept))
	if t.found != "" { // nobody has said yet whether that one runs
		t.asksWho(now)
	}
	t.tellsAgain()
}

// tellsAgain gives the program once more what it may not have. The carrier knows what it has.
func (t *talk) tellsAgain() {
	switch t.st.Stage {
	case stageAsked:
		t.asksWhatItCan()
	case stageOpening:
		t.opens()
	case stageOpen:
		if t.st.Turn != nil && !t.st.Turn.Own {
			t.prompts()
		}
		for i, m := range t.st.Queue {
			if m.Joins {
				t.st.Queue[i].Joins = false
				t.joins(i)
			}
		}
	}
	for _, r := range t.st.Replies {
		t.tell(r.ID, r.Line)
	}
}

func (t *talk) took(id string, now time.Time) {
	if s := t.tolds[id]; s != nil && s.took.IsZero() {
		s.took = now
	}
	if t.st.Turn != nil && id == turnID(t.st.Turn.ID) && !t.st.Turn.Took {
		t.st.Turn.Took, t.changed = true, true
	}
	t.st.Replies = slices.DeleteFunc(t.st.Replies, func(r sentReply) bool {
		t.changed = t.changed || r.ID == id
		return r.ID == id
	})
	if strings.HasPrefix(id, "reply:") || strings.HasPrefix(id, "cancel:") {
		delete(t.tolds, id)
	}
}

func (t *talk) lineOf(kind byte, text []byte) {
	switch kind {
	case lineBegan:
		t.starts(string(text))
	case lineEnded:
		run, code, _ := strings.Cut(string(text), " ")
		t.dies(run, code)
	case lineErr:
		t.faults = append(append(t.faults, text...), '\n')
		if over := len(t.faults) - 4<<10; over > 0 {
			t.faults = t.faults[over:]
		}
	case lineAlone:
		var a allowed
		if json.Unmarshal(text, &a) == nil {
			t.answeredAlone(a)
		}
	case lineLong:
		size, head, _ := strings.Cut(string(text), " ")
		t.add(Noted, fmt.Sprintf("long:%s:%d", t.st.Store, t.expect-1), "", fmt.Sprintf("The program sent one message of %s bytes. It is not kept. It begins with: %s", size, clean(shorten(head, 300))), nil)
	case lineOut:
		var m message
		if err := json.Unmarshal(text, &m); err != nil && !errors.As(err, new(*json.UnmarshalTypeError)) {
			t.add(Noted, fmt.Sprintf("rubbish:%s:%d", t.st.Store, t.expect-1), "", "The program said something that is no message: "+clean(shorten(string(text), 300)), nil)
			return
		}
		t.hears(m)
	}
}

// ─── the life of the program ─────────────────────────────────────

const (
	initID = "init"
	openID = "open"
)

func turnID(message string) string { return "turn:" + message }

func (t *talk) starts(run string) {
	t.st.Run, t.st.Stage, t.st.How = run, stageAsked, ""
	t.st.Asks, t.st.Replies = nil, nil
	t.tolds, t.replay, t.faults, t.st.Wakes = map[string]*sent{}, nil, nil, time.Time{}
	for i := range t.st.Queue {
		t.st.Queue[i].Joins = t.st.Queue[i].Joins && t.st.Session != "" // whether it went in, the program will say
	}
	for id, said := range t.asked {
		said <- ErrClosed
		delete(t.asked, id)
	}
	t.asksWhatItCan()
}

func (t *talk) asksWhatItCan() {
	t.tell(initID, call(initID, "initialize", map[string]any{
		"protocolVersion": 1,
		"clientInfo":      map[string]any{"name": "agenity", "title": "Agenity", "version": "1"},
		// It works with the files and the shell of its own container. And it is not told that a
		// person could be asked: nobody may sit there.
		"clientCapabilities": map[string]any{
			"fs": map[string]any{"readTextFile": false, "writeTextFile": false}, "terminal": false,
			"_meta": map[string]any{childUpdates: true},
		},
	}))
}

func (t *talk) dies(run, code string) {
	if run != t.st.Run {
		return
	}
	t.st.Stage, t.replay = "", nil
	says := "The program has ended with the code " + code + "."
	if f := strings.TrimSpace(clean(string(t.faults))); f != "" {
		says += " It said last: " + f
	}
	t.add(Noted, "ended:"+run, "", says, nil)
	if t.early++; !t.opened && (code == "127" || t.early > 1) {
		t.notFit(errors.New(says))
	}
	for id := range t.tolds {
		delete(t.tolds, id)
	}
}

func (t *talk) notFit(why error) {
	if !t.unfit && !t.opened {
		t.unfit = true
		if t.spec.Unfit != nil {
			t.spec.Unfit(why)
		}
	}
}

func (t *talk) canDo(m message) {
	var is initialized
	if m.Error != nil || !fits(m.Result, &is) || is.Version != 1 {
		why := fmt.Errorf("it answers with version %d of the protocol", is.Version)
		if m.Error != nil {
			why = errors.New(clean(m.Error.Message))
		}
		t.notFit(why)
		return
	}
	t.st.Can = Abilities{Replay: is.Capabilities.Load, Resume: is.Capabilities.Load || is.Capabilities.Session.Resume != nil, Steer: is.Meta.Steering.Supported}
	t.st.Version = clean(is.Agent.Version)
	switch {
	case t.st.Session == "" || !t.st.Can.Resume:
		t.st.How = "new"
	case t.st.Can.Replay:
		t.st.How = "load"
	default:
		t.st.How = "resume"
	}
	t.opens()
}

func (t *talk) opens() {
	t.st.Stage, t.changed = stageOpening, true
	with := map[string]any{"cwd": t.spec.Dir, "mcpServers": []any{}}
	method := "session/" + t.st.How
	if t.st.How != "new" {
		with["sessionId"] = t.st.Session
	}
	if t.st.How == "load" {
		t.replay = &replay{have: map[string]int64{}, calls: map[string]int{}, open: map[string]opencl{}}
	}
	t.tell(openID, call(openID, method, with))
}

func (t *talk) isOpen(m message) {
	var is opened
	if t.replay != nil {
		t.userSaid() // the last thing that it kept can be a message
	}
	if m.Error != nil {
		_, says := m.Error.failure()
		if t.st.How != "new" { // it does not know the conversation any more
			t.add(Noted, "lost:"+t.st.Run, "", "The program cannot go on with the conversation and begins a new one: "+says, nil)
			t.replay, t.st.How = nil, "new"
			delete(t.tolds, openID)
			t.opens()
			return
		}
		f, _ := m.Error.failure()
		t.add(Failed, "failed:"+t.st.Run, "", says, f)
		t.notFit(errors.New(says))
		t.st.Stage = ""
		return
	}
	_ = fits(m.Result, &is)
	if is.Session != "" {
		t.st.Session = clean(is.Session)
	}
	for _, o := range is.Options {
		t.st.Can.Set = true
		if o.Category == "model" || o.ID == "model" {
			t.st.Model, _ = o.Current.(string)
		}
	}
	t.st.Stage, t.opened = stageOpen, true
	was := t.replay
	t.replay = nil
	if was != nil {
		t.st.Kept = t.expect - 1
		t.forgot(was)
	}
	t.add(Opened, "opened:"+t.st.Run, "", "", OpenedData{Session: t.st.Session, Run: t.st.Run, Can: t.st.Can, Resumed: t.st.How != "new"})
	t.afterCut(was)
}

// afterCut looks at what the last program left open.
func (t *talk) afterCut(was *replay) {
	t.afterReplay(was)                             // first what went into the turn: its end forgets that
	if t.st.Turn == nil && len(t.st.Helpers) > 0 { // the work of the agent was with them
		t.beginTurn(&turn{Message: Message{ID: "own:" + t.place()}, Own: true})
	}
	t.st.Helpers = nil // they ended with it
	if on := t.st.Turn; on != nil {
		if on.Took { // else it cannot have died of it
			on.Tries++
		}
		kept, _ := was.has(on.Text)
		switch {
		case on.Own || kept || was == nil && on.Took: // it has the message, and it can have done half of it
			t.endTurn(Cut)
		case on.Tries >= mostTries: // it dies of it
			t.add(NotTaken, "not.taken:"+on.ID, on.ID, "The program has ended "+strconv.Itoa(on.Tries)+" times when it was given this.", nil)
			t.endTurn(Broke)
		default:
			on.Took = false
			t.prompts()
		}
	}
}

// ─── turns ───────────────────────────────────────────────────────

// takes puts a message of somebody into the queue. The same one comes in once.
func (t *talk) takes(m Message) {
	if t.told[m.ID] {
		return
	}
	t.told[m.ID] = true
	m.Text, m.Says = clean(m.Text), clean(m.Says)
	t.events = append(t.events, Event{ID: "told:" + m.ID, At: time.Now(), Kind: Told, About: m.ID, Text: m.Text})
	t.events[len(t.events)-1].Data, _ = json.Marshal(ToldData{From: m.From, Talk: m.Talk, Person: m.Person, Says: m.Says})
	m.Says = ""
	t.st.Queue = append(t.st.Queue, waiting{Message: m})
}

// givesNext gives the program the next message, when it can take one.
func (t *talk) givesNext() {
	if t.st.Stage != stageOpen || len(t.st.Queue) == 0 {
		return
	}
	if t.st.Turn != nil {
		if t.st.Can.Steer && !t.st.Queue[0].Joins && (t.st.Turn.Own || t.st.Turn.Took) {
			t.st.Queue[0].Into = t.st.Turn.ID
			t.joins(0)
		}
		return
	}
	if t.st.Queue[0].Joins {
		return // what became of that comes at once
	}
	m := t.st.Queue[0].Message
	t.st.Queue = t.st.Queue[1:]
	t.beginTurn(&turn{Message: m})
	t.prompts()
}

func (t *talk) beginTurn(on *turn) {
	t.st.Turn, t.changed = on, true
	t.said.about, t.said.text, t.nameless, t.open, t.st.Wakes = "", "", 0, "", time.Time{}
	t.context = UsedData{}
	t.add(TurnBegan, "turn:"+on.ID+":began", on.ID, "", ToldData{From: on.From, Talk: on.Talk, Person: on.Person})
}

func (t *talk) prompts() {
	id := turnID(t.st.Turn.ID)
	t.tell(id, call(id, "session/prompt", map[string]any{"sessionId": t.st.Session, "prompt": textBlock(t.st.Turn.Text)}))
}

// joins puts a message into the turn that runs, or asks again what became of it: then that turn can be over.
func (t *talk) joins(i int) {
	m := &t.st.Queue[i]
	m.Joins, t.changed = true, true
	id := "steer:" + m.offer()
	delete(t.tolds, id)
	t.tell(id, call(id, steering, map[string]any{"sessionId": t.st.Session, "prompt": textBlock(m.Text)}))
}

// steering is what OpenCode and the adapter of Codex call it.
const steering = "_session/steering"

func (t *talk) joined(offer string, says message) {
	i := slices.IndexFunc(t.st.Queue, func(w waiting) bool { return w.offer() == offer })
	if i < 0 || !t.st.Queue[i].Joins {
		return
	}
	t.changed = true
	var is struct {
		Outcome string `json:"outcome"`
	}
	_ = fits(says.Result, &is)
	t.st.Queue[i].Before++ // the next one is another offer
	m, in := t.st.Queue[i].Message, says.Error == nil && is.Outcome == "injected"
	switch {
	case t.st.Turn == nil || t.st.Turn.ID != t.st.Queue[i].Into: // that turn has ended meanwhile, and nobody reads it there. Another one can run by now
		if in {
			m = m.again()
		}
		t.st.Queue[i] = waiting{Message: m}
	case in:
		t.add(SteeredNow, "joined:"+offer, m.ID, "", ToldData{From: m.From, Talk: m.Talk, Person: m.Person})
		t.st.Queue = slices.Delete(t.st.Queue, i, i+1)
		t.st.Turn.Joined = append(t.st.Turn.Joined, joined{Message: m})
	case t.st.Turn.Own && says.Error == nil: // no turn runs
		t.st.Queue[i].Joins = false
		t.endTurn(Done)
	default: // its end is on the way, and then it is the next one
		t.st.Can.Steer = says.Error == nil
	}
}

func (t *talk) turnOver(id string, m message) {
	if t.st.Turn == nil || t.st.Turn.Own || t.st.Turn.ID != id {
		return // it was said already
	}
	if m.Error != nil {
		f, says := m.Error.failure()
		t.add(Failed, "turn:"+id+":failed", id, says, f)
		t.endTurn(Broke)
		return
	}
	var is prompted
	_ = fits(m.Result, &is)
	if u := is.Usage; u != nil {
		t.context.In, t.context.Out, t.context.Cached, t.context.Thought, t.context.Total = u.In, u.Out, u.Cached, u.Thought, u.Total
	}
	if t.context != (UsedData{}) {
		t.add(Used, "turn:"+id+":used", id, "", t.context)
	}
	t.endTurn(reasonOf(is.Reason))
}

// endTurn ends the turn that runs, and what is still open in it.
func (t *talk) endTurn(reason string) {
	on := t.st.Turn
	if on.Off && reason == Done {
		reason = Cancelled
	}
	for id, c := range t.st.Open {
		t.endCall(id, c, false, "", 0)
	}
	t.st.Asks = nil
	words := t.said.text
	t.add(TurnEnded, "turn:"+on.ID+":ended", on.ID, words, EndedData{Reason: reason, Helpers: len(t.st.Helpers)})
	t.st.Turn, t.changed = nil, true
	if t.limited {
		t.limited = false
		t.add(Limit, "turn:"+on.ID+":free", "", "", LimitData{Over: true})
	}
	delete(t.tolds, turnID(on.ID))
	for i, m := range t.st.Queue { // the program has not taken it any more, unless its answer is on the way
		t.st.Queue[i].Joins = m.Joins && t.tolds["steer:"+m.offer()] != nil
	}
	t.comeNext(on.unread(reason))
}

func (t *talk) cancels() {
	t.st.Turn.Off, t.changed = true, true
	for _, open := range slices.Clone(t.st.Asks) { // nobody answers them any more
		_ = t.answers(open.Key, Answer{By: "rule", Why: "the turn was ended"})
	}
	id := t.next("cancel")
	t.tell(id, news("session/cancel", map[string]any{"sessionId": t.st.Session}))
	if s := t.tolds[turnID(t.st.Turn.ID)]; s != nil {
		s.took, s.most = time.Now(), cancelWithin
	}
}

// ─── the clock ───────────────────────────────────────────────────

// looks at what should have come by now.
func (t *talk) looks(now time.Time) {
	if !t.attached {
		select {
		case <-t.spec.Begins:
		default:
			if t.spec.Begins != nil { // whatever is typed now, somebody else reads
				t.askedWho = now
			}
		}
		if now.Sub(t.askedWho) > 3*time.Second { // an Agenity before this one spoke with the carrier last
			t.asksWho(now)
		}
		return
	}
	if now.Sub(t.askedWho) > whoEach {
		t.asksWho(now)
	}
	if t.unfit || t.isAway(now) {
		return
	}
	if t.hung != "" && t.hung == t.st.Run && now.Sub(t.hungAt) > 5*time.Second {
		t.hungAt = now
		t.sends = append(t.sends, frame("again", t.hung))
	}
	for id, s := range t.tolds {
		turns := strings.HasPrefix(id, "turn:") && s.most != cancelWithin // it takes as long as it takes
		switch {
		case !s.took.IsZero():
			if !turns && now.Sub(s.took) > s.most && t.heardSince(s.took.Add(s.most), now) {
				t.hangs(fmt.Sprintf("It did not answer %q in %s.", strings.SplitN(id, ":", 2)[0], s.most))
				return
			}
		case now.Sub(s.at) > s.most && t.helloSeen.After(s.at.Add(s.most/2)):
			t.hangs("It does not read what it is told.")
			return
		case now.Sub(s.again) > s.most/4 && t.heardSince(s.again, now): // the carrier gives it on once, however often it comes
			s.again = now
			t.sends = append(t.sends, frame("tell", t.st.Run, id, s.text))
			t.asksWho(now)
		}
	}
	if t.st.Stage != stageOpen {
		return
	}
	still := now.Sub(t.heard)
	on := t.st.Turn
	switch {
	case on == nil && !t.st.Wakes.IsZero() && now.After(t.st.Wakes) && t.heardSince(t.st.Wakes, now): // its helpers are done, and it says nothing to that
		t.beginTurn(&turn{Message: Message{ID: t.next("own")}, Own: true})
		t.endTurn(Done)
	case on == nil:
	case on.Own && len(t.st.Open) == 0 && t.st.Can.Steer && still > ownTurnStill && t.waitsFor("runs") == 0:
		// It has no word for the end of a turn that it began by itself. But it says whether one runs before it looks at what it is given,
		// and a picture without a picture it does not take.
		id := t.next("runs")
		t.tell(id, call(id, steering, map[string]any{"sessionId": t.st.Session, "prompt": []any{map[string]any{"type": "image", "data": "", "mimeType": "image/png"}}}))
	case on.Own && len(t.st.Open) == 0 && !t.st.Can.Steer && still > stillWithout && t.heardSince(t.heard.Add(stillWithout), now):
		t.endTurn(Done)
	case still > quietTurn && t.waitsFor("alive") == 0:
		id := t.next("alive")
		t.tell(id, call(id, "_agenity/alive", map[string]any{}))
	}
}

func (t *talk) waitsFor(what string) (n int) {
	for id := range t.tolds {
		if strings.HasPrefix(id, what+":") {
			n++
		}
	}
	return n
}

// hangs ends a program that does not answer. The carrier starts it again.
func (t *talk) hangs(why string) {
	if !t.opened {
		t.notFit(errors.New(why))
	}
	t.add(Noted, t.next("hangs"), "", "The program hangs and is started again. "+why, nil)
	t.tolds = map[string]*sent{}
	t.st.Stage, t.changed = "", true
	t.hung, t.hungAt = t.st.Run, time.Now()
	t.sends = append(t.sends, frame("again", t.st.Run))
}

func (t *talk) asksWho(now time.Time) {
	if t.askedWho = now; t.awaits.IsZero() {
		t.awaits = now
	}
	t.sends = append(t.sends, frame("who", t.me))
}

// heardSince is whether the carrier has answered after a time, and asks it when it has not. Only then the silence of the program
// says something: the line to another computer can be away for hours, and the program works on.
func (t *talk) heardSince(at, now time.Time) bool {
	if t.helloSeen.After(at) {
		return true
	}
	if t.awaits.IsZero() {
		t.asksWho(now)
	}
	return false
}

// isAway is whether there is no line to the carrier. Until it is back nobody judges the program.
func (t *talk) isAway(now time.Time) bool {
	return !t.awaits.IsZero() && now.Sub(t.awaits) > lineIsAway
}

// isBack begins each clock anew: what was told meanwhile arrives there only now.
func (t *talk) isBack(now time.Time) {
	for _, s := range t.tolds {
		if s.at = now; !s.took.IsZero() {
			s.took = now
		}
	}
	if t.heard = now; !t.st.Wakes.IsZero() {
		t.st.Wakes, t.changed = now.Add(wakesWithin), true
	}
}

var _ io.Writer = (*split)(nil)
