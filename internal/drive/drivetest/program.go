// Package drivetest is a made-up program that speaks ACP, for the tests of who talks with one.
package drivetest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
)

// Variables of the program.
const (
	Dir   = "DRIVE_TEST_DIR"   // where it keeps what is said
	Plain = "DRIVE_TEST_PLAIN" // what it cannot do: load, resume, steer, or hurry when it says it all again
)

// Full is a file in its folder: so often as it says there the program begins no new conversation.
const Full = "full"

type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
}

// made is a made-up program. As OpenCode does, it keeps what is said in a file before it says it,
// and says it all again when the conversation is loaded. What it does stands in the message, after
// a line of its own: "say 20", "think 5", "tool c1", "ask c2", "wait 50ms", "gets 1", "die" and so on.
//
// Each of those that says something stands for one call of its model. What comes into a turn is kept apart until
// the next one begins, and that takes it into the conversation. What nobody took goes into the next turn. All this is as
// OpenCode 2.6.7 does it.
type made struct {
	dir     string
	session string

	out  sync.Mutex
	mu   sync.Mutex
	runs *madeTurn
	asks map[string]chan string
	next int
}

type madeTurn struct {
	todo    []string
	unread  []Kept // messages that came into it
	got     int    // how many those were from the beginning
	leaves  bool   // it looks for no message any more
	cancel  chan struct{}
	stopped bool
}

// Kept is one line in the file of the made-up program.
type Kept struct {
	Kind string `json:"kind"` // user, put, said, thought, tool, ended. A message is put into a turn first, and a user's when the model has it
	ID   string `json:"id"`
	Text string `json:"text,omitempty"`
	Over string `json:"over,omitempty"` // of a tool: completed. Of a message: began, when a turn began with it, late, when it was put into an earlier one. Of a turn: why
}

func (p *made) cannot(what string) bool { return strings.Contains(os.Getenv(Plain), what) }

// Run is the program, in a process of its own whose environment has Dir.
func Run() int {
	p := &made{dir: os.Getenv(Dir), asks: map[string]chan string{}}
	return p.run()
}

func (p *made) run() int {
	_ = os.WriteFile(filepath.Join(p.dir, "pid"), []byte(strconv.Itoa(os.Getpid())), 0o600)
	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	for {
		text, err := in.ReadBytes('\n')
		if err != nil {
			return 0
		}
		if _, err := os.Stat(filepath.Join(p.dir, "deaf")); err == nil {
			time.Sleep(time.Hour)
		}
		var m message
		if json.Unmarshal(text, &m) == nil {
			p.hears(m)
		}
	}
}

func (p *made) say(v any) {
	b, _ := json.Marshal(v)
	p.raw(append(b, '\n'))
}

func (p *made) raw(b []byte) {
	p.out.Lock()
	defer p.out.Unlock()
	_, _ = os.Stdout.Write(b)
}

// reads is the beginning of a call of the model.
func (p *made) reads(on *madeTurn) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, k := range on.unread {
		p.keep(k)
	}
	on.unread = nil
}

// late are the messages that were put into an earlier turn, and that nobody took.
func (p *made) late() (all []Kept) {
	taken := map[string]bool{}
	for _, k := range slices.Backward(KeptBy(p.file())) {
		switch k.Kind {
		case "user":
			taken[k.ID] = true
		case "put":
			if !taken[k.ID] {
				all = append(all, Kept{Kind: "user", ID: k.ID, Text: k.Text, Over: "late"})
			}
		}
	}
	slices.Reverse(all)
	return all
}

func (p *made) answer(id json.RawMessage, result any) {
	p.say(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func (p *made) fault(id json.RawMessage, code int, says string, data any) {
	p.say(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": says, "data": data}})
}

func (p *made) update(u map[string]any) {
	p.say(map[string]any{"jsonrpc": "2.0", "method": "session/update", "params": map[string]any{"sessionId": p.session, "update": u}})
}

// keep adds a line. Who is killed while he writes leaves the half of one, where a page of the file ends. So each line begins with an
// end of its own: else the next one would be a part of that half, and nobody could read either.
func (p *made) keep(k Kept) {
	b, _ := json.Marshal(k)
	f, err := os.OpenFile(p.file(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err == nil {
		_, err = f.Write(slices.Concat([]byte{'\n'}, b, []byte{'\n'}))
		_ = f.Close()
	}
	if err != nil {
		panic(err)
	}
}

func (p *made) file() string { return filepath.Join(p.dir, p.session+".kept") }

// KeptBy reads what a made-up program has kept, with the pieces of each text put together.
func KeptBy(file string) (all []Kept) {
	b, _ := os.ReadFile(file)
	at := map[string]int{}
	for _, text := range bytes.Split(b, []byte{'\n'}) {
		var k Kept
		if json.Unmarshal(text, &k) != nil {
			continue
		}
		if i, is := at[k.Kind+k.ID]; is && k.Kind != "user" {
			all[i].Text += k.Text
			all[i].Over += k.Over
			continue
		}
		at[k.Kind+k.ID] = len(all)
		all = append(all, k)
	}
	return all
}

// Still lets the program in dir stand still. Then it is as one that is about to die: it is given what somebody says to it, and never reads that.
// pid is 0 when none runs. A signal to stop returns before each of its threads has stopped, and one of them can still say or keep something.
func Still(dir string) (pid int, err error) {
	b, _ := os.ReadFile(filepath.Join(dir, "pid"))
	pid, _ = strconv.Atoi(string(b))
	env, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid))
	is := pid > 0 && (err != nil || strings.Contains(string(env), Dir+"="+dir)) // the number can be that of another one by now
	if !is || syscall.Kill(pid, syscall.SIGSTOP) != nil {
		return 0, nil
	}
	for until := time.Now().Add(10 * time.Second); !stands(pid); time.Sleep(time.Millisecond) {
		if time.Now().After(until) {
			return pid, fmt.Errorf("the program %d does not stand still", pid)
		}
	}
	return pid, nil
}

// Forget takes away what the program in dir has kept, and ends the program when it runs. It stands still before that: else one more line
// comes into a new file, and that is a conversation again.
func Forget(dir string) error {
	pid, err := Still(dir)
	if pid > 0 {
		defer func() { _ = syscall.Kill(pid, syscall.SIGKILL) }()
	}
	if err != nil {
		return err
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.kept"))
	for _, f := range files {
		if err := os.Remove(f); err != nil {
			return err
		}
	}
	return nil
}

func stands(pid int) bool {
	threads, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/stat", pid))
	for _, f := range threads {
		b, _ := os.ReadFile(f)
		if i := bytes.LastIndexByte(b, ')'); i > 0 && i+2 < len(b) && !bytes.ContainsRune([]byte("TtZX"), rune(b[i+2])) {
			return false
		}
	}
	return true
}

func (p *made) hears(m message) {
	var with struct {
		Session string `json:"sessionId"`
		Prompt  []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"prompt"`
	}
	_ = json.Unmarshal(m.Params, &with)
	text := ""
	for _, b := range with.Prompt {
		text += b.Text
	}
	switch m.Method {
	case "initialize":
		session := map[string]any{}
		if !p.cannot("resume") {
			session["resume"] = map[string]any{}
		}
		p.answer(m.ID, map[string]any{"protocolVersion": 1, "agentInfo": map[string]any{"name": "made", "version": "7.7"},
			"agentCapabilities": map[string]any{"loadSession": !p.cannot("load"), "sessionCapabilities": session},
			"_meta":             map[string]any{"steering": map[string]any{"supported": !p.cannot("steer")}}})
	case "session/new":
		full := filepath.Join(p.dir, Full)
		times, _ := os.ReadFile(full)
		if n, _ := strconv.Atoi(string(times)); n > 0 {
			_ = os.WriteFile(full, []byte(strconv.Itoa(n-1)), 0o600)
			p.fault(m.ID, -32603, "Internal error", map[string]any{"message": "no space left on device"})
			return
		}
		p.session = "ses_" + strings.ReplaceAll(uuid.NewString(), "-", "")
		p.keep(Kept{Kind: "began"})
		p.answer(m.ID, map[string]any{"sessionId": p.session, "configOptions": []any{map[string]any{"id": "model", "category": "model", "currentValue": "made/one"}}})
	case "session/load", "session/resume":
		p.session = with.Session
		if _, err := os.Stat(p.file()); err != nil {
			p.fault(m.ID, -32602, "Session not found", nil)
			return
		}
		if m.Method == "session/load" {
			p.sayAgain()
		}
		p.answer(m.ID, map[string]any{})
	case "session/set_config_option":
		p.answer(m.ID, map[string]any{})
	case "session/cancel":
		p.mu.Lock()
		if p.runs != nil && !p.runs.stopped {
			p.runs.stopped = true
			close(p.runs.cancel)
		}
		p.mu.Unlock()
	case "session/prompt":
		if strings.Contains(text, "never kept") {
			os.Exit(4)
		}
		p.mu.Lock()
		if p.runs != nil {
			p.mu.Unlock()
			p.fault(m.ID, -32603, "Session already has an active ACP prompt", nil)
			return
		}
		on := &madeTurn{todo: todo(text), cancel: make(chan struct{})}
		p.runs = on
		for _, k := range p.late() {
			p.keep(k)
		}
		p.keep(Kept{Kind: "user", ID: uuid.NewString(), Text: text, Over: "began"})
		p.mu.Unlock()
		go p.turn(on, m.ID)
	case "_session/steering":
		p.mu.Lock()
		on := p.runs
		switch {
		case on == nil:
			p.answer(m.ID, map[string]any{"outcome": "promptRequired", "reason": "noRunningTurn"})
		case len(with.Prompt) == 1 && with.Prompt[0].Type != "text":
			p.fault(m.ID, -32602, "Invalid params", nil)
		default:
			id := uuid.NewString()
			p.keep(Kept{Kind: "put", ID: id, Text: text})
			on.todo, on.unread = append(on.todo, todo(text)...), append(on.unread, Kept{Kind: "user", ID: id, Text: text})
			on.got++
			p.answer(m.ID, map[string]any{"outcome": "injected"})
		}
		p.mu.Unlock()
	case "":
		var is struct {
			Outcome struct {
				Outcome string `json:"outcome"`
				Option  string `json:"optionId"`
			} `json:"outcome"`
		}
		_ = json.Unmarshal(m.Result, &is)
		p.mu.Lock()
		if c := p.asks[string(m.ID)]; c != nil {
			c <- is.Outcome.Outcome + is.Outcome.Option
		}
		p.mu.Unlock()
	default:
		p.fault(m.ID, -32601, "Method not found", nil)
	}
}

// todo is what a message wants: its first line says only who writes.
func todo(text string) []string {
	_, text, _ = strings.Cut(text, "\n")
	return strings.Split(text, "\n")
}

func (p *made) sayAgain() {
	for _, k := range KeptBy(p.file()) {
		if p.cannot("hurry") {
			time.Sleep(100 * time.Millisecond)
		}
		switch k.Kind {
		case "user":
			p.update(map[string]any{"sessionUpdate": "user_message_chunk", "messageId": k.ID, "content": map[string]any{"type": "text", "text": k.Text}})
		case "said", "thought":
			kind := map[string]string{"said": "agent_message_chunk", "thought": "agent_thought_chunk"}[k.Kind]
			for text := range slices.Chunk([]rune(k.Text), 37) { // other pieces than the first time
				p.update(map[string]any{"sessionUpdate": kind, "messageId": k.ID, "content": map[string]any{"type": "text", "text": string(text)}})
			}
		case "tool":
			id, _, _ := strings.Cut(k.ID, "@")
			p.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": id, "name": "shell", "status": "pending", "locations": at(k.ID)})
			status := "completed"
			if k.Over == "" {
				status = "failed"
			}
			p.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": id, "status": status, "rawInput": map[string]any{"command": "run " + k.ID},
				"content": []any{map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": "out of " + k.ID}}}})
		}
	}
}

func (p *made) turn(on *madeTurn, id json.RawMessage) {
	reason, broke := "end_turn", ""
	twice := false
	for {
		p.mu.Lock()
		if len(on.todo) == 0 || on.stopped || on.leaves || broke != "" {
			if on.stopped {
				reason = "cancelled"
			}
			p.runs = nil
			p.keep(Kept{Kind: "ended", ID: uuid.NewString(), Over: reason + broke})
			if id != nil {
				if broke != "" {
					p.fault(id, -32603, "Internal error", map[string]any{"status": 402, "message": broke})
				} else {
					end := map[string]any{"stopReason": reason, "usage": map[string]any{"inputTokens": 100, "outputTokens": 20, "totalTokens": 120}}
					p.answer(id, end)
					if twice {
						p.answer(id, end)
					}
				}
			}
			p.mu.Unlock()
			return
		}
		does := on.todo[0]
		on.todo = on.todo[1:]
		p.mu.Unlock()
		what, of, _ := strings.Cut(strings.TrimSpace(does), " ")
		n, _ := strconv.Atoi(of)
		switch what {
		case "say", "think", "slowly", "last", "quickly": // slowly begins after a while, last is the end of the turn whatever comes meanwhile, and quickly has no pause between its words
			kind, as := "agent_message_chunk", "said"
			if what == "think" {
				kind, as = "agent_thought_chunk", "thought"
			}
			p.reads(on)
			of := "msg_" + uuid.NewString()
			if what == "slowly" {
				time.Sleep(300 * time.Millisecond)
			}
			for i := range n {
				select {
				case <-on.cancel:
				default:
					word := fmt.Sprintf("wörd%d ", i)
					p.keep(Kept{Kind: as, ID: of, Text: word})
					p.update(map[string]any{"sessionUpdate": kind, "messageId": of, "content": map[string]any{"type": "text", "text": word}})
				}
				if what != "quickly" { // the shortest pause that there is takes a millisecond on Linux, whatever is asked for
					time.Sleep(200 * time.Microsecond)
				}
				if on.leaves = what == "last"; on.leaves {
					time.Sleep(20 * time.Millisecond)
				}
			}
		case "unkept": // it says a call and dies before it has kept that
			p.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": of, "name": "shell", "status": "pending"})
			time.Sleep(50 * time.Millisecond)
			os.Exit(3)
		case "unsent": // it dies before it can say that
			p.keep(Kept{Kind: "said", ID: "msg_" + uuid.NewString(), Text: strings.Repeat("unsent ", n)})
		case "nameless": // some say no ID
			p.update(map[string]any{"sessionUpdate": "agent_message_chunk", "content": map[string]any{"type": "text", "text": of}})
		case "tool", "ask":
			own := of + "@" + uuid.NewString()
			if !strings.HasPrefix(of, "and-") { // those come from the same call of the model as the one before
				p.reads(on)
			}
			p.keep(Kept{Kind: "tool", ID: own})
			p.update(map[string]any{"sessionUpdate": "tool_call", "toolCallId": of, "name": "shell", "title": "shell", "kind": "execute", "status": "pending", "locations": at(own)})
			if what == "ask" && !p.asked(on, of) {
				p.keep(Kept{Kind: "tool", ID: own, Over: "no"})
				p.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": of, "status": "failed"})
				continue
			}
			for range 2 {
				p.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": of, "title": "run " + of, "status": "in_progress", "rawInput": map[string]any{"command": "run " + own}})
			}
			time.Sleep(time.Millisecond)
			p.keep(Kept{Kind: "tool", ID: own, Over: "yes"})
			p.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": of, "status": "completed",
				"content": []any{map[string]any{"type": "content", "content": map[string]any{"type": "text", "text": "out of " + own}}}})
			p.update(map[string]any{"sessionUpdate": "tool_call_update", "toolCallId": of, "status": "completed"}) // and once more
		case "wait":
			d, _ := time.ParseDuration(of)
			select {
			case <-time.After(d):
			case <-on.cancel:
			}
		case "gets": // it goes on when so many messages have come into this turn
			for there := 0; there < n; {
				select {
				case <-time.After(5 * time.Millisecond):
					p.mu.Lock()
					there = on.got
					p.mu.Unlock()
				case <-on.cancel:
					there = n
				}
			}
		case "die":
			os.Exit(3)
		case "mute": // it dies when it has read what came meanwhile, and before it says a word
			p.reads(on)
			os.Exit(3)
		case "deaf": // it reads nothing any more, also the next time when that is not taken away
			_ = os.WriteFile(filepath.Join(p.dir, "deaf"), nil, 0o600)
			time.Sleep(time.Hour)
		case "ends": // the turn is over, and the program says so only after a while
			p.mu.Lock()
			p.runs, on.leaves = nil, true
			p.mu.Unlock()
			d, _ := time.ParseDuration(of)
			time.Sleep(d)
		case "still": // it reads, but the turn never ends
			<-on.cancel
		case "rubbish":
			p.raw([]byte("Segmentation fault \x1b[31m(not really)\x00\xff\n{\"jsonrpc\":\n[]\n{\"method\":7,\"params\":\"x\"}\n\x1eline 5 0 Lx\n"))
		case "big":
			p.raw([]byte(`{"jsonrpc":"2.0","method":"session/update","params":{"text":"`))
			part := bytes.Repeat([]byte("x"), 1<<20)
			for range n {
				p.raw(part)
			}
			p.raw([]byte("\"}}\n"))
		case "twice":
			twice = true
		case "limit":
			p.update(map[string]any{"sessionUpdate": "session_info_update", "_meta": map[string]any{"opencode/retry": map[string]any{"attempt": 1, "nextRetryAt": "2026-12-31T10:00:00Z", "error": map[string]any{"message": "Too many", "status": 429}}}})
		case "broke":
			broke = of
		case "later": // it goes on with something after the turn, and says so when that is done
			d, _ := time.ParseDuration(of)
			child := "ses_child"
			status := func(is string) {
				p.say(map[string]any{"jsonrpc": "2.0", "method": "opencode/session/child_update", "params": map[string]any{"childSessionId": child, "parentSessionId": p.session, "type": "status", "status": is, "title": "help"}})
			}
			status("created")
			status("running")
			go func() {
				time.Sleep(d)
				own := &madeTurn{todo: []string{"say 5", "wait 300ms", "say 5"}, cancel: make(chan struct{})}
				p.mu.Lock()
				p.runs = own
				p.mu.Unlock()
				status("completed")
				p.turn(own, nil)
			}()
		}
	}
}

// at lets the log say which call it was: the ID of the program can come again.
func at(own string) []any { return []any{map[string]any{"path": own}} }

// asked asks for a permission, and says its question twice.
func (p *made) asked(on *madeTurn, call string) bool {
	p.mu.Lock()
	id := strconv.Itoa(p.next)
	p.next++
	c := make(chan string, 4)
	p.asks[id] = c
	p.mu.Unlock()
	what := map[string]any{"toolCallId": call, "title": "run " + call, "kind": "execute"}
	if strings.HasPrefix(call, "/") { // it wants to delete this
		what = map[string]any{"toolCallId": call, "title": "rm " + call, "kind": "delete", "locations": at(call)}
	}
	for range 2 {
		p.say(map[string]any{"jsonrpc": "2.0", "id": json.RawMessage(id), "method": "session/request_permission", "params": map[string]any{"sessionId": p.session,
			"toolCall": what,
			"options":  []any{map[string]any{"optionId": "always", "kind": "allow_always"}, map[string]any{"optionId": "once", "kind": "allow_once"}, map[string]any{"optionId": "reject", "kind": "reject_once"}}}})
	}
	select {
	case a := <-c:
		return a == "selectedonce"
	case <-on.cancel:
		return false
	}
}
