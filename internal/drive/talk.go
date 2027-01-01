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

	clock func() time.Time // of a test, nil for that of the computer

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
	older     int64 // the lines up to here can have waited for us, so the time at which they come says nothing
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
	said      words  // the newest answer of the turn that runs
	nameless  int    // answers without an ID in this turn
	open      string // the one that goes on
	context   UsedData
	limited   bool
	faults    []byte // what the program wrote last where it writes its faults
	speaks    bool   // it has said in this start that it speaks ACP
	opened    bool   // it has opened a conversation at least once in this start
	shuts     int    // so often since then it has opened no conversation, and was started again for that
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
	Owes    []owed            `json:"owes,omitempty"`    // the messages that nothing proves to be read, see owes.go
	Open    map[string]opencl `json:"open,omitempty"`    // calls that run, by the ID that the program gave
	Asks    []openAsk         `json:"asks,omitempty"`    // questions that nobody has answered
	Replies []sentReply       `json:"replies,omitempty"` // answers that the program may not have
	Forgot  map[string][]int  `json:"forgot,omitempty"`  // calls that the program did not keep, see nth
	Helpers []string          `json:"helpers,omitempty"` // that work
	Helped  []Asker           `json:"helped,omitempty"`  // for whom the helpers work
	Stirs   bool              `json:"stirs,omitempty"`   // a helper of this program has ended, so what it says can be of a turn that it began by itself
	Wakes   time.Time         `json:"wakes,omitzero"`    // the last helper has ended, and by then the agent has said something to that
	Left    []Asker           `json:"left,omitempty"`    // who has no answer yet, because the turn was cut off: they have the next one
}

type turn struct {
	ID     string `json:"id"`               // of the message that began it
	Own    bool   `json:"own,omitempty"`    // the program began it by itself
	Took   bool   `json:"took,omitempty"`   // the program was given the message
	Shown  bool   `json:"shown,omitempty"`  // it has said or done something in it
	Says   bool   `json:"says,omitempty"`   // an answer of the model is there, or a call of it runs: what is put into the turn now is read after that
	Off    bool   `json:"off,omitempty"`    // somebody ended it
	Over   bool   `json:"over,omitempty"`   // the program says that no turn runs, and its end is on the way
	Busy   bool   `json:"busy,omitempty"`   // the program did not take the message, because it is in a turn that it began by itself
	Before int    `json:"before,omitempty"` // so often it was refused for that
	Tries  int    `json:"tries,omitempty"`  // the program died, and has not kept the message
	Faults int    `json:"faults,omitempty"` // so many offers have ended with a fault

	For []Asker `json:"for,omitempty"` // the model has their messages, and has not answered them, see answers.go
	Had []Asker `json:"had,omitempty"` // who has had the answer before
}

// call names the call that gives the program its message.
func (on *turn) call() string { return "turn:" + nthName(on.ID, on.Before) }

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

const (
	mostTries  = 3 // to give a program a message
	mostFaults = 3 // of it when a message is put into a turn. Then that one has a turn of its own
)

// replay is a conversation that the program says once more.
type replay struct {
	have  map[string]int64
	calls map[string]int
	open  map[string]opencl
	user  struct{ id, text string }

	said     string   // the newest words in it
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
	t.comes()
	for {
		var cmd *command
		over := false
		select {
		case one := <-t.in:
			over = t.gather(one)
		case c := <-t.do:
			cmd = &c
		case <-tick.C:
			t.looks(t.time())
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

// comes is the beginning of an Agenity that talks here.
func (t *talk) comes() {
	t.me = uuid.NewString()
	if t.st.Stage == stageOpen {
		t.found = t.st.Run
	}
	t.askedWho = t.time() // the carrier says by itself that it is there, once a second
}

func (t *talk) time() time.Time {
	if t.clock != nil {
		return t.clock()
	}
	return time.Now()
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

// recalls takes a conversation up where it stands.
func (t *talk) recalls(ctx context.Context, known *persistence.Conversation) error {
	if len(known.State) > 0 {
		if err := json.Unmarshal(known.State, &t.st); err != nil {
			return err
		}
	}
	t.last = known.Last
	return t.remember(ctx)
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
			switch r.Kind {
			case ToolBegan:
				t.said.behind = true
			case Said:
				if t.said.isNew(r.About) {
					t.said = words{about: r.About}
					_, from, _ := strings.Cut(r.ID, Said+":"+r.About+":")
					t.said.from, _ = strconv.ParseInt(from, 10, 64)
				}
				t.said.grows(r.Text)
			case SaidAll:
				t.said.given = t.said.given || r.About == t.said.about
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
	e := Event{ID: id, At: t.time(), Kind: kind, About: about, Text: text}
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
	if what, _, _ := strings.Cut(id, ":"); what == openID {
		most = openPatience
	}
	if t.tolds[id] == nil {
		t.tolds[id] = &sent{text: text, at: t.time(), again: t.time(), most: most}
	}
	t.sends = append(t.sends, frame("tell", t.st.Run, id, text))
}

func (t *talk) next(what string) string {
	t.count++
	return fmt.Sprintf("%s:%d-%d", what, t.time().UnixMilli(), t.count)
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
	t.now.is = Now{Open: t.st.Stage == stageOpen, Turn: t.st.Turn != nil, Waits: t.st.waiting(), Helpers: len(t.st.Helpers), Heard: t.heard, Last: t.last}
	t.now.Unlock()
	for _, b := range t.sends {
		t.out.put(b)
	}
	t.events, t.changed, t.sends = nil, false, nil
}

// ─── the carrier ─────────────────────────────────────────────────

func (t *talk) arrives(one arrived) (over bool) {
	now := t.time()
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
			t.older = max(t.older, n)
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
		t.tolds = map[string]*sent{} // the one that was to hear them is gone, and the new one can take a while
	}
	t.opened = t.opened || t.st.Stage == stageOpen // for an Agenity before this one. So a program that ends or hangs now is started again
	t.st.Kept = min(t.st.Kept, n)                  // the computer went off, and the carrier lost what we have
	t.expect, t.attached, t.changed, t.replay, t.older = t.st.Kept+1, true, true, nil, n
	t.rewound = now
	t.sends = append(t.sends, frame("kept", t.st.Kept), frame("from", store, t.st.Kept))
	if t.found != "" { // nobody has said yet whether that one runs
		t.asksWho(now)
	}
	t.tellsAgain()
	if t.st.Stage == "" && t.st.Run != "" && run == t.st.Run { // the one before went between its note and its order
		t.again()
	}
}

// tellsAgain gives the program once more what it may not have. The carrier knows what it has.
func (t *talk) tellsAgain() {
	switch t.st.Stage {
	case stageAsked:
		t.asksWhatItCan()
	case stageOpening:
		t.opens()
	case stageOpen:
		on := t.st.Turn
		if on != nil && !on.Busy {
			t.prompts()
		}
		if i := t.st.which(isOffered); i >= 0 {
			t.offers(t.st.Owes[i])
		}
		switch { // that may not have got there either
		case on == nil:
		case on.Off:
			t.stops()
		case on.Over:
			t.hasToEnd()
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
	if t.st.Turn != nil && id == t.st.Turn.call() && !t.st.Turn.Took {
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
	openID = "open"     // the conversation that was
	newID  = "open:new" // a new one. The carrier gives a program once what has one name, and one start can need both
)

// opening names the call that opens the conversation.
func (st *state) opening() string {
	if st.How == "new" {
		return newID
	}
	return openID
}

func (t *talk) starts(run string) {
	t.st.Run, t.st.Stage, t.st.How = run, stageAsked, ""
	t.st.Asks, t.st.Replies = nil, nil
	t.tolds, t.replay, t.st.Wakes = map[string]*sent{}, nil, time.Time{}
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
	says := "The program has ended with the code " + code + "." + t.saidLast()
	t.faults = nil
	t.add(Noted, "ended:"+run, "", says, nil)
	if t.early++; !t.opened && (code == "127" || t.early > 1) {
		t.notFit(errors.New(says))
	}
	for id := range t.tolds {
		delete(t.tolds, id)
	}
}

// saidLast is what the program said beside the conversation since it began, and what went wrong before that.
func (t *talk) saidLast() string {
	if f := strings.TrimSpace(clean(string(t.faults))); f != "" {
		return " It said last: " + f
	}
	return ""
}

// notFit gives the agent to its terminal. Whoever hears of it learns whether the program speaks ACP and only opens nothing.
func (t *talk) notFit(why error) {
	if !t.unfit {
		t.unfit = true
		if t.speaks {
			why = fmt.Errorf("%w: %w", ErrOpensNone, why)
		}
		if t.spec.Unfit != nil {
			t.spec.Unfit(why)
		}
	}
}

// shut starts a program again that opens no conversation: a disk that was full or a line that was away may be back. When the next
// one opens none either, waiting does not help any more. A start that did not go wrong lets both count anew.
func (t *talk) shut(why string) {
	t.st.Stage, t.changed = "", true
	if t.shuts++; t.shuts > 1 {
		t.notFit(errors.New(why))
		return
	}
	t.again()
}

func (t *talk) canDo(m message) {
	var is initialized
	if m.Error != nil || !fits(m.Result, &is) || is.Version != 1 {
		why := fmt.Errorf("it answers with version %d of the protocol", is.Version)
		if m.Error != nil {
			why = errors.New(clean(m.Error.Message))
		}
		if t.opened { // it is another one than before
			t.shut(why.Error())
			return
		}
		t.notFit(why)
		return
	}
	t.speaks = true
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
	id := t.st.opening()
	t.tell(id, call(id, method, with))
}

func (t *talk) isOpen(m message) {
	var is opened
	if t.replay != nil {
		t.userSaid() // the last thing that it kept can be a message
	}
	if m.Error != nil {
		_, says := m.Error.failure()
		if t.st.How != "new" { // it does not know the conversation any more
			if last := t.saidLast(); last != "" {
				says = strings.TrimSuffix(says, ".") + "." + last
			}
			t.add(Noted, "lost:"+t.st.Run, "", "The program cannot go on with the conversation and begins a new one: "+says, nil)
			t.replay, t.st.How = nil, "new" // and the old one stays the one to go on with until the new one is there
			t.opens()
			return
		}
		f, _ := m.Error.failure()
		t.add(Failed, "failed:"+t.st.Run, "", says, f)
		t.shut(says)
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
	t.st.Stage, t.opened, t.shuts = stageOpen, true, 0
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
	t.afterDeath(was) // first what went into the turn, and then the turn itself
	t.losesHelpers()
	if t.st.Turn != nil {
		if reason := t.begunBefore(was); reason != "" {
			t.endTurn(reason)
		}
	}
	t.st.Stirs = false
}

// losesHelpers is after the end of the program: its helpers ended with it. When no turn ran, the work of the agent was with them.
func (t *talk) losesHelpers() {
	if t.st.Turn == nil && len(t.st.Helpers) > 0 {
		t.beginTurn(&turn{ID: "own:" + t.place(), Own: true}, ToldData{})
	}
	t.st.Helpers = nil
}

// ─── turns ───────────────────────────────────────────────────────

func (t *talk) beginTurn(on *turn, from ToldData) {
	t.st.Turn, t.changed = on, true
	t.said, t.nameless, t.open, t.st.Wakes = words{}, 0, "", time.Time{}
	t.context = UsedData{}
	t.isAsked(on, from)
	t.add(TurnBegan, "turn:"+on.ID+":began", on.ID, "", from)
}

func (t *talk) turnOver(name string, m message) {
	if t.st.Turn == nil || t.st.Turn.Own || t.st.Turn.call() != "turn:"+name {
		return // it was said already
	}
	id := t.st.Turn.ID
	if m.Error != nil && m.Error.busy() {
		t.st.Turn.Busy, t.changed = true, true
		return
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
	of := t.maybeFor()
	t.passes(reason == Done && !on.Own) // how one of its own ends nobody says: it can be that no answer came
	if i := t.st.which(began); i >= 0 {
		t.settles(i, "", "")
	}
	if on.Off && reason == Done {
		reason = Cancelled
	}
	for id, c := range t.st.Open {
		t.endCall(id, c, false, "", 0)
	}
	t.st.Asks = nil
	text, whose := t.lastWords(reason, of)
	t.add(TurnEnded, "turn:"+on.ID+":ended", on.ID, text, EndedData{Reason: reason, Helpers: len(t.st.Helpers), AnswerData: whose})
	t.st.Turn, t.changed = nil, true
	if t.limited {
		t.limited = false
		t.add(Limit, "turn:"+on.ID+":free", "", "", LimitData{Over: true})
	}
	delete(t.tolds, on.call())
}

func (t *talk) cancels() {
	t.st.Turn.Off, t.changed = true, true
	t.mayBeAnother()
	for _, open := range slices.Clone(t.st.Asks) { // nobody answers them any more
		_ = t.answers(open.Key, Answer{By: "rule", Why: "the turn was ended"})
	}
	t.stops()
}

func (t *talk) stops() {
	id := t.next("cancel")
	t.tell(id, news("session/cancel", map[string]any{"sessionId": t.st.Session}))
	t.hasToEnd()
}

// hasToEnd gives the end of the turn a time in which it has to come.
func (t *talk) hasToEnd() {
	if s := t.tolds[t.st.Turn.call()]; s != nil {
		s.took, s.most = t.time(), cancelWithin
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
		t.beginTurn(&turn{ID: t.next("own"), Own: true}, ToldData{})
		t.endTurn(Done)
	case on == nil:
	case (on.Own || on.Busy) && (on.Off || len(t.st.Open) == 0 || still > quietTurn) && t.st.Can.Steer && still > ownTurnStill && t.waitsFor("runs") == 0:
		// It has no word for the end of a turn that it began by itself. But it says whether one runs before it looks at what it is given,
		// and a picture without a picture it does not take.
		id := t.next("runs")
		t.tell(id, call(id, steering, map[string]any{"sessionId": t.st.Session, "prompt": []any{map[string]any{"type": "image", "data": "", "mimeType": "image/png"}}}))
	case (on.Own || on.Busy) && (on.Off || len(t.st.Open) == 0 || still > quietTurn) && !t.st.Can.Steer && still > stillWithout && t.heardSince(t.heard.Add(stillWithout), now):
		t.isFree() // when that is wrong, the program refuses the next message, and it waits as before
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
	switch {
	case !t.opened:
		t.notFit(errors.New(why))
	case t.st.Stage != stageOpen && t.shuts > 0:
		t.shut(why)
		return
	case t.st.Stage != stageOpen:
		t.shuts++
	}
	t.add(Noted, t.next("hangs"), "", "The program hangs and is started again. "+why, nil)
	t.st.Stage, t.changed = "", true
	t.again()
}

// again ends the program that runs, and the carrier starts the next one.
func (t *talk) again() {
	t.tolds = map[string]*sent{}
	t.hung, t.hungAt = t.st.Run, t.time()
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
