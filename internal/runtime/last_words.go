package runtime

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// What an agent tells the person goes through a tool of Agenity. Now and then one writes its
// answer only on its own screen and ends its turn, and the person waits for nothing. So Claude
// Code (lastWordsHook), Codex (codexSettings) and OpenCode (withLastWords) hand over the last words
// of each turn, and they are the answer when the agent has read a message of the person and has
// told them nothing since. One that said "I begin" and then worked owes them the end as well:
// OpenCode says when it worked last, and of Claude Code it stands in its conversation, as do its
// answers before the last one (claude_reads.go).

// wish is what is known of the messages of the person that an agent works on.
type wish struct {
	Owes   bool      `json:"owes,omitempty"`   // it has read one and has told them nothing since
	Serves bool      `json:"serves,omitempty"` // the step of now is for them
	Open   bool      `json:"open,omitempty"`   // that step, or one that it started and that still works, is for them
	Told   time.Time `json:"told,omitzero"`    // it has told them something then
	Tool   time.Time `json:"tool,omitzero"`    // and that with a tool, and not with its last words
	Of     string    `json:"of,omitempty"`     // the message of them that it has read last, see AnswersTo
	With   string    `json:"with,omitempty"`   // who wrote that one, "" for the first person
	Asked  bool      `json:"asked,omitempty"`  // the step of now began with it, and not with the message of another agent
}

// mostWords is how long such an answer can be.
const mostWords = 64 << 10

// HeardPerson notes that an agent has read a message of the person.
func (r *Runtime) HeardPerson(by Caller) {
	r.mu.Lock()
	d := r.desired[by.ID]
	if d != nil {
		r.newStepLocked(d)
		d.asked = time.Time{}
		r.wishLocked(d, wish{Owes: true, Serves: true, Open: true, Asked: true, Told: d.wish.Told, Tool: d.wish.Tool})
	}
	if r.mu.Unlock(); d != nil {
		r.followsAnswers(d)
	}
}

// Heard notes that an agent has read a message of another one. What one that it started reports
// belongs to what the person wants, as long as that is not done.
func (r *Runtime) Heard(by Caller, from string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil {
		r.newStepLocked(d)
		if o := r.wantedLocked(from); d.wish.Open && o != nil && slices.Contains(o.above(), d.id) {
			w := d.wish
			w.Serves = true
			r.wishLocked(d, w)
		}
	}
}

// wishLocked notes and saves what is so now. The caller holds mu.
func (r *Runtime) wishLocked(d *desired, now wish) {
	if d.wish != now {
		d.wish = now
		_ = r.saveLocked(d) // when that does not work, an event says so
	}
}

// Worked notes how long ago an agent used a tool last, apart from telling somebody something.
func (r *Runtime) Worked(by Caller, ago time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil {
		d.worked = time.Now().Add(-ago)
	}
}

// EndsTurn takes the last words of a turn and says whether they went to the person.
func (r *Runtime) EndsTurn(by Caller, words string) bool {
	return r.endsTurn(by, saidLast{text: words})
}

// Said is an answer as a program hands it over that knows which messages it answers.
type Said struct {
	Text   string
	ID     string   // what the program calls it, so that it is in the chat once
	To     []string // the messages that it answers
	GoesOn bool     // the turn is not over, or helpers of the agent still work
}

// Says is EndsTurn for such an answer. Only a message that this agent got counts.
func (r *Runtime) Says(by Caller, s Said) bool {
	last := saidLast{text: s.Text, goesOn: s.GoesOn}
	if s.ID != "" {
		last.id = inTheChat(by.ID, s.ID)
	}
	r.mu.Lock()
	d, talked := r.desired[by.ID], r.workHooks.Talked
	owes, name := d != nil && d.wish.Owes, ""
	if d != nil {
		name = d.spec.Name
	}
	r.mu.Unlock()
	if len(s.To) > 0 && talked != nil && (owes || s.GoesOn) { // else a tool has told them
		for _, m := range talked() {
			if m.To == name && IsPerson(m.From) && slices.Contains(s.To, m.ID) {
				last.isFor(asker{talk: cmp.Or(m.Talk, m.ID), person: m.Person, read: time.Now()}, r.NameOfPerson(m.Person))
			}
		}
	}
	return r.endsTurn(by, last)
}

// inTheChat is the ID of an answer there: the same one each time that it is handed over.
func inTheChat(from, id string) string {
	return "msg-" + uuid.NewSHA1(uuid.NameSpaceOID, []byte(from+" "+id)).String()
}

// isFor adds somebody who waits for it. name is theirs when there are several people.
func (l *saidLast) isFor(a asker, name string) {
	if name != "" && !slices.ContainsFunc(l.askers, func(b asker) bool { return b.person == a.person }) {
		l.names = append(l.names, name)
	}
	l.askers = append(l.askers, a)
}

// saidLast is an answer of an agent. Of a program that Agenity talks with it knows more than the text.
type saidLast struct {
	text   string
	size   int      // of all of it, when text is only the beginning
	id     string   // of the message that it becomes in the chat: the same answer stands there once
	askers []asker  // whose messages it answers, as far as they are people
	names  []string // of them, when several people wait for this one answer
	goesOn bool     // the turn is not over, or helpers of the agent still work
}

// asker is a person who waits for an answer.
type asker struct {
	talk, person string
	read         time.Time // since then the agent has their message
}

// EndsTurn and an answer in the middle of a turn, see saidLast.
func (r *Runtime) endsTurn(by Caller, last saidLast) bool {
	if !last.goesOn {
		r.turnEnds(by)
		r.hearsTurn(by)
	}
	words := last.beginning(by.Name)
	r.mu.Lock()
	d := r.desired[by.ID]
	left, all := "", []int(nil)
	if d != nil && !last.goesOn && words != "" && (d.wish.Owes || d.wish.Serves) { // who knows that asks the log
		r.mu.Unlock()
		left, all = r.whatIsLeft(d, words)
		r.mu.Lock()
		d = r.desired[by.ID]
	}
	if d != nil && !last.goesOn {
		d.over = time.Now()
		if words == "" { // it has nothing to add to what it wrote before it heard what is left
			words = d.kept
		}
		if words != "" && (d.promise.Gave != "" || len(d.promise.Hear) > 0) {
			d.promise.Words = cutTo(words, lastOfTurn)
			_ = r.saveLocked(d)
		}
	}
	// For the person there is one lead: neither the one before it nor the next one speaks to them.
	if d == nil || !d.spec.itself && (d.led != "" || d.took != nil && r.desired[d.took.From] != nil) {
		r.mu.Unlock()
		return false
	}
	if d.spec.seat != nil {
		if r.mu.Unlock(); !last.goesOn {
			d.spec.seat.says(saidThere{words: words})
		}
		return false
	}
	if d.spec.itself {
		on := d.spec.ClaudeAccount
		r.mu.Unlock()
		if words != "" {
			r.isGoodAgain(on)
		}
		return r.itselfSaid(words, false)
	}
	w, name := d.wish, d.spec.Name
	m := told{id: cmp.Or(last.id, newMessage(time.Now())), from: name, answers: true, of: w.Of, with: w.With}
	waits := w.Owes
	if n := len(last.askers); n > 0 { // whoever was told something with a tool since has had the answer
		waits = slices.ContainsFunc(last.askers, func(a asker) bool { return a.read.After(w.Tool) })
		m.of, m.with = last.askers[n-1].talk, last.askers[n-1].person
		for _, a := range last.askers {
			r.forYou.Gets(a.talk, a.read)
		}
	}
	tells := words != "" && (waits || w.Serves && d.worked.After(w.Told) && d.asked.IsZero() && !r.toldLocked(d, words))
	if tells && left != "" {
		r.keepsWordsLocked(d, w, words, left, all)
		r.mu.Unlock()
		return false
	}
	if !last.goesOn {
		d.kept = ""
		w = wish{Owes: w.Owes && !tells, Open: w.Open && r.worksBelowLocked(d), Told: w.Told, Tool: w.Tool, Of: w.Of, With: w.With}
	}
	r.wishLocked(d, w)
	r.mu.Unlock()
	if tells {
		if len(last.names) > 1 {
			words = "For " + strings.Join(last.names[:len(last.names)-1], ", ") + " and " + last.names[len(last.names)-1] + ":\n\n" + words
		}
		m.body, m.heard = words, words
		r.inbox(m)
	}
	return tells
}

// beginning is what of an answer goes into the chat: all of it, or its beginning and where the rest stands.
func (l saidLast) beginning(agent string) string {
	words, size := l.text, max(l.size, len(l.text))
	if len(words) > mostWords {
		words = words[:mostWords]
	}
	short := len(words) < size
	if words = strings.TrimSpace(strings.ToValidUTF8(words, "")); short && words != "" {
		words += fmt.Sprintf(" …\n\n[This is the beginning of an answer of %d KB. The rest stands in the terminal of %s.]", size>>10, agent)
	}
	return words
}

// toldLocked is whether the last message of d to the person says that already. The caller holds mu.
func (r *Runtime) toldLocked(d *desired, words string) bool {
	for _, e := range slices.Backward(r.humanInbox) {
		if e.By == d.id {
			return strings.Contains(e.Body, words)
		}
	}
	return false
}

// worksBelowLocked is whether one that d started is at work, or has only just begun. The caller holds mu.
func (r *Runtime) worksBelowLocked(d *desired) bool {
	for _, o := range r.desired {
		if act := r.activity[r.byName[o.spec.Name]]; act != nil && slices.Contains(o.above(), d.id) {
			if printed, lately, _, idle := act.snapshot(); printed == 0 || lately > 0 && idle < stillFor.Seconds() {
				return true
			}
		}
	}
	return false
}

// openCodePlugin is what tells the end of a turn of OpenCode, and openCodePluginAt where it lies
// beside the settings.
//
//go:embed opencode_plugin.js
var openCodePlugin string

const openCodePluginAt = "agenity/index.js"

// withLastWords names it in the settings of an agent. at gives an address at our tool server, as the agent reaches it.
func withLastWords(settings map[string]any, at func(string) string, agent string) {
	settings["plugins"] = []any{map[string]any{"package": "./" + path.Dir(openCodePluginAt), "options": map[string]any{"url": at("/mcp"), "talk": at(TalkPath), "agent": agent}}}
}

// lastWordsHook is the hook of Claude Code that calls EndsTurn, through the tool server that the
// agent has anyway. nil when this Claude Code does not know such hooks: it could leave out all
// settings beside one that it does not understand.
func (r *Runtime) lastWordsHook() []any {
	if !r.claudeCallsTools() {
		return nil
	}
	return endsHook()
}

// endsHook also says which helpers still work, and where the conversation lies.
func endsHook() []any {
	return saidHook(map[string]any{"text": "${last_assistant_message}", "beside": "${background_tasks}", "record": "${transcript_path}"})
}

// farHooks are the same for a Claude Code on another computer, where ours runs in the version of our image. at is what else it does at the
// start of a conversation.
func farHooks(at []any) string {
	hooks := map[string]any{"Stop": endsHook(), "UserPromptSubmit": hearsHook()}
	if at != nil {
		hooks["SessionStart"] = at
	}
	settings, _ := json.Marshal(map[string]any{"hooks": hooks})
	return string(settings)
}

// refusedHook is the same for a turn that ends because its model gave no answer: then Claude Code
// calls no Stop, and the text is what it shows instead of an answer.
func refusedHook() []any {
	return saidHook(map[string]any{"text": "${last_assistant_message}", "refused": "${error}"})
}

// hearsHook runs before an agent hears a message: its turn begins (TurnBegins). And Claude Code
// connects its tool servers beside its start and asks its model whether they are there or not. A hook
// that calls a tool waits, for as long as its timeout, until the server is connected and its tools are
// known. Else the first answer of Agenity itself can be that it sees no projects, and a lead cannot
// read what the person wrote.
func hearsHook() []any {
	return saidHook(map[string]any{"turn": "begins", "record": "${transcript_path}"})
}

func saidHook(input map[string]any) []any {
	return []any{map[string]any{"hooks": []any{map[string]any{
		"type": "mcp_tool", "server": "agenity", "tool": "agenity.said", "input": input, "timeout": 20,
	}}}}
}

// callsToolsSince is the first version of Claude Code with hooks that call a tool. Our image has a later one.
var (
	callsToolsSince = [3]int{2, 1, 118}
	versionOfClaude = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)`)
)

// claudeHooks is whether the hooks of the Claude Code of this machine can call a tool.
type claudeHooks struct {
	mu    sync.Mutex
	can   bool
	asked time.Time
}

// askVersionAgain: somebody may have updated it meanwhile, or the machine was too busy to answer.
const askVersionAgain = 10 * time.Minute

func (r *Runtime) claudeCallsTools() bool {
	if !r.sharedHome() {
		return true
	}
	h := &r.hooks
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.can && time.Since(h.asked) > askVersionAgain {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		ask := exec.CommandContext(ctx, "claude", "--version")
		ask.WaitDelay = time.Second // what it started may hold the output open
		said, err := ask.Output()
		h.can, h.asked = err == nil && atLeast(string(said), callsToolsSince), time.Now()
	}
	return h.can
}

func atLeast(said string, least [3]int) bool {
	parts := versionOfClaude.FindStringSubmatch(strings.TrimSpace(said))
	if parts == nil {
		return false
	}
	for i, want := range least {
		if is, _ := strconv.Atoi(parts[i+1]); is != want {
			return is > want
		}
	}
	return true
}
