package runtime

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// What an agent tells the person goes through a tool of Agenity. Now and then one writes its
// answer only on its own screen and ends its turn, and the person waits for nothing. So Claude
// Code hands over the last words of each turn (lastWordsHook), and they are the answer when the
// agent has read a message of the person and has told them nothing since.

// mostWords is how long such an answer can be.
const mostWords = 64 << 10

// HeardPerson notes that an agent has read a message of the person.
func (r *Runtime) HeardPerson(by Caller) {
	r.Heard(by)
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.desired[by.ID]; d != nil {
		d.owes, d.asked = true, time.Time{}
	}
}

// EndsTurn takes the last words of a turn and says whether they went to the person.
func (r *Runtime) EndsTurn(by Caller, words string) bool {
	r.turnEnds(by)
	if len(words) > mostWords {
		words = words[:mostWords] + " …"
	}
	words = strings.TrimSpace(strings.ToValidUTF8(words, ""))
	r.mu.Lock()
	d := r.desired[by.ID]
	// For the person there is one lead: neither the one before it nor the next one speaks to them.
	if d == nil || !d.spec.itself && (words == "" || !d.owes || d.led != "" || d.took != nil && r.desired[d.took.From] != nil) {
		r.mu.Unlock()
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
	d.owes = false
	name := d.spec.Name
	r.mu.Unlock()
	r.HumanInbox(name, words)
	return true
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
