package runtime

import (
	"context"
	_ "embed"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What an agent tells the person goes through a tool of Agenity. Now and then one writes its
// answer only on its own screen and ends its turn, and the person waits for nothing. So Claude
// Code (lastWordsHook), Codex (codexSettings) and OpenCode (withLastWords) hand over the last words
// of each turn, and they are the answer when the agent has read a message of the person and has
// told them nothing since. One that said "I begin" and then worked owes them the end as well:
// OpenCode says when it worked last.

// wish is what is known of the messages of the person that an agent works on.
type wish struct {
	Owes   bool      `json:"owes,omitempty"`   // it has read one and has told them nothing since
	Serves bool      `json:"serves,omitempty"` // the step of now is for them
	Open   bool      `json:"open,omitempty"`   // that step, or one that it started and that still works, is for them
	Told   time.Time `json:"told,omitzero"`    // it has told them something then
	Of     string    `json:"of,omitempty"`     // the message of them that it has read last, see AnswersTo
	With   string    `json:"with,omitempty"`   // who wrote that one, "" for the first person
}

// mostWords is how long such an answer can be.
const mostWords = 64 << 10

// HeardPerson notes that an agent has read a message of the person.
func (r *Runtime) HeardPerson(by Caller) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil {
		r.newStepLocked(d)
		d.asked = time.Time{}
		r.wishLocked(d, wish{Owes: true, Serves: true, Open: true, Told: d.wish.Told})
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
	r.turnEnds(by)
	r.hearsTurn(by)
	if len(words) > mostWords {
		words = words[:mostWords] + " …"
	}
	words = strings.TrimSpace(strings.ToValidUTF8(words, ""))
	r.mu.Lock()
	d := r.desired[by.ID]
	if d != nil {
		d.over = time.Now()
	}
	// For the person there is one lead: neither the one before it nor the next one speaks to them.
	if d == nil || !d.spec.itself && (d.led != "" || d.took != nil && r.desired[d.took.From] != nil) {
		r.mu.Unlock()
		return false
	}
	if d.spec.seat != nil {
		r.mu.Unlock()
		d.spec.seat.says(saidThere{words: words})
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
	tells := words != "" && (w.Owes || w.Serves && d.worked.After(w.Told) && d.asked.IsZero() && !r.toldLocked(d, words))
	r.wishLocked(d, wish{Owes: w.Owes && !tells, Open: w.Open && r.worksBelowLocked(d), Told: w.Told, Of: w.Of, With: w.With})
	r.mu.Unlock()
	if tells {
		r.HumanInbox(name, words)
	}
	return tells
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

// withLastWords names it in the settings of an agent. tools is where our tool server is.
func withLastWords(settings map[string]any, tools, agent string) {
	settings["plugins"] = []any{map[string]any{"package": "./" + path.Dir(openCodePluginAt), "options": map[string]any{"url": tools, "agent": agent}}}
}

// lastWordsHook is the hook of Claude Code that calls EndsTurn, through the tool server that the
// agent has anyway. nil when this Claude Code does not know such hooks: it could leave out all
// settings beside one that it does not understand.
func (r *Runtime) lastWordsHook() []any {
	if !r.claudeCallsTools() {
		return nil
	}
	return saidHook(map[string]any{"text": "${last_assistant_message}"})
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
	return saidHook(map[string]any{"turn": "begins"})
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
