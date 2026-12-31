package e2e

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime/knock"
)

// coder stands in for the model of an agent that works. What it does stands in the last line of the
// message, and it writes down what it was asked. Nobody else is reached: it refuses every other name.
type coder struct {
	t *testing.T

	mu      sync.Mutex
	asked   []string // each request of a turn, as it came
	offered map[string]json.RawMessage
	out     []string // who else was asked for
	slow    int      // answers that were cut off before their end
	plan    []step   // with it the last line says nothing: it takes one step after the other
	says    string   // when all of them are taken
}

func (c *coder) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect || !strings.HasSuffix(r.URL.Path, "/chat/completions") {
		c.mu.Lock()
		c.out = append(c.out, r.Method+" "+r.Host+r.URL.Path)
		c.mu.Unlock()
		http.Error(w, "nobody goes there from here", http.StatusForbidden)
		return
	}
	body, _ := io.ReadAll(r.Body)
	var q struct {
		Messages []turnOf
		Tools    []struct {
			Function struct {
				Name       string
				Parameters struct{ Properties map[string]json.RawMessage }
			}
		}
	}
	if err := json.Unmarshal(body, &q); err != nil {
		c.t.Errorf("%v: %.300s", err, body)
	}
	person, done := "", 0
	for _, m := range q.Messages {
		switch m.Role {
		case "user":
			person, done = textIn(m.Content), 0
		case "tool":
			done++
		}
	}
	does := strings.TrimSpace(person)
	does = strings.TrimSpace(does[strings.LastIndexByte(does, '\n')+1:])
	c.mu.Lock()
	n := len(c.asked)
	if len(q.Tools) > 0 { // else it is for a title
		c.asked = append(c.asked, string(body))
	}
	knows := map[string]bool{}
	for _, t := range q.Tools {
		names, _ := json.Marshal(slices.Sorted(maps.Keys(t.Function.Parameters.Properties)))
		c.offered[t.Function.Name] = names
		if t.Function.Name == "write" {
			for name := range t.Function.Parameters.Properties {
				knows[name] = true
			}
		}
	}
	c.mu.Unlock()

	w.Header().Set("Content-Type", "text/event-stream")
	say := func(choices []output) bool {
		b, _ := json.Marshal(output{"id": "r", "object": "chat.completion.chunk", "created": 1, "model": "m", "choices": choices, "usage": output{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}})
		_, err := fmt.Fprintf(w, "data: %s\n\n", b)
		w.(http.Flusher).Flush()
		return err == nil && r.Context().Err() == nil
	}
	words := func(text string) { say([]output{{"index": 0, "delta": output{"role": "assistant", "content": text}}}) }
	calls := func(name string, args map[string]any) {
		b, _ := json.Marshal(args)
		say([]output{{"index": 0, "delta": output{"role": "assistant", "tool_calls": []output{{"index": 0, "id": fmt.Sprint("c", n), "type": "function", "function": output{"name": name, "arguments": string(b)}}}}}})
	}
	ends := "stop"
	what, of, _ := strings.Cut(does, ": ")
	switch {
	case len(q.Tools) == 0:
		words("A title")
	case c.plan != nil:
		one, why := next(c.plan, q.Messages)
		switch {
		case one != nil:
			calls(one.tool, one.args)
			ends = "tool_calls"
		case why != "":
			words(why)
		default:
			words(c.says)
		}
	case what == "write" && done == 0:
		file := "filePath"
		if knows["path"] {
			file = "path"
		}
		calls("write", map[string]any{file: of, "content": "<h1>made</h1>\n"})
		ends = "tool_calls"
	case what == "run" && done == 0:
		calls("shell", map[string]any{"command": of, "description": "runs it"})
		ends = "tool_calls"
	case what == "help" && done == 0:
		calls("subagent", map[string]any{"description": "helps", "prompt": "Help.\n" + of, "agent": "general"})
		ends = "tool_calls"
	case what == "briefly":
		for i := range 30 {
			words(fmt.Sprintf("word%d ", i))
			time.Sleep(100 * time.Millisecond)
		}
		words("That was " + of + ".")
	case what == "slowly":
		for i := range 600 {
			if !say([]output{{"index": 0, "delta": output{"role": "assistant", "content": fmt.Sprintf("piece%d ", i)}}}) {
				c.mu.Lock()
				c.slow++
				c.mu.Unlock()
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	default:
		words("Answer to: " + does)
	}
	say([]output{{"index": 0, "delta": output{}, "finish_reason": ends}})
	say([]output{})
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// conversationOf is all that the log has of the one conversation of an agent.
func conversationOf(t *testing.T, h *house, agent string) (all []persistence.ConversationEvent) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(h.state, "*.db"))
	if len(files) != 1 {
		t.Fatalf("the databases are %v", files)
	}
	db, err := sqlite.NewStore(context.Background(), files[0])
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	talks, err := db.Conversations().Of(context.Background(), agent)
	if err != nil || len(talks) > 1 {
		t.Fatalf("%q has %d conversations: %v", agent, len(talks), err)
	}
	for _, one := range talks {
		if all, err = db.Conversations().Read(context.Background(), one.ID, 0, 100000); err != nil {
			t.Fatal(err)
		}
	}
	return all
}

// aKnock is one that is typed. The briefing explains the line too, with "<uuid>" in the place of the ID.
var aKnock = regexp.MustCompile(`-knock taskID=[0-9a-f]{8}-[0-9a-f-]+ from=[A-Za-z0-9_-]+`)

func TestAKnockThatIsTypedIsSeen(t *testing.T) {
	if got := aKnock.FindString("[agenity-knock taskID=<uuid> from=<name>]"); got != "" {
		t.Errorf("the example in the briefing counts as %q", got)
	}
	if aKnock.FindString(fmt.Sprintf(knock.Marker, uuid.NewString(), "ada")) == "" {
		t.Error("nobody would see a real one")
	}
}

// TestTheRealOpenCodeIsSpokenWith runs where AGENITY_REAL_PROGRAMS names a folder with the OpenCode of the agent
// image. A person writes to an agent on it in the chat: it writes a file and runs a command, a second message goes
// into the turn that runs, Esc stops it, and Agenity is started again in the middle of a turn. Nothing is typed for
// it, its rights are asked for and given, each answer comes once, and the conversation is one.
func TestTheRealOpenCodeIsSpokenWith(t *testing.T) {
	programs := os.Getenv("AGENITY_REAL_PROGRAMS")
	if programs == "" {
		t.Skip("AGENITY_REAL_PROGRAMS names no folder with opencode")
	}
	h := newHouse(t, "state", "work", "register")
	c := &coder{t: t, offered: map[string]json.RawMessage{}}
	door := httptest.NewServer(c)
	t.Cleanup(door.Close)
	work := filepath.Join(h.home, "work")
	for path, body := range map[string]string{
		filepath.Join(h.home, "key"): "made-up",
		filepath.Join(h.home, "register/glm.yaml"): "version: agenity.org/v1\nkind: provider\nid: glm-plan\nname: GLM Coding Plan\naccount: glm-plan\noffers: {openai-chat: \"" + door.URL + "/glm\"}\nenv: ZAI_API_KEY\n" +
			"key_file: " + filepath.Join(h.home, "key") + "\nmodels: [{id: glm-5.4, name: GLM-5.4}]\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	starts := func() {
		t.Helper()
		h.startedDaemon = startDaemon(t, h.bin, h.state, []string{
			"HOME=" + h.home, "CHEPHERD_AUTH_MODE=none", "CHEPHERD_REGISTER_DIR=" + filepath.Join(h.home, "register"),
			"HTTPS_PROXY=" + door.URL, "HTTP_PROXY=" + door.URL, "ALL_PROXY=" + door.URL, "NO_PROXY=127.0.0.1,localhost",
			"https_proxy=" + door.URL, "http_proxy=" + door.URL, "all_proxy=" + door.URL, "no_proxy=127.0.0.1,localhost",
			"PATH=" + programs + string(os.PathListSeparator) + os.Getenv("PATH"),
		}, "--no-shepherd", "--cwd", work)
		h.serves(h.http, "/healthz")
	}
	ask := func(method, path string, body any) string {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, "http://"+h.http+"/api/v1"+path, bytes.NewReader(b))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%v\n%s", err, h.output())
		}
		defer resp.Body.Close()
		got, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %s\n%s", method, path, resp.StatusCode, got, h.output())
		}
		return string(got)
	}
	var info struct { // the ID stays, and while the agent comes back nobody can ask for it
		AgentID string `json:"agent_id"`
	}
	events := func() (all []persistence.ConversationEvent) {
		t.Helper()
		if info.AgentID == "" {
			_ = json.Unmarshal([]byte(ask(http.MethodGet, "/sessions/bob", nil)), &info)
		}
		return conversationOf(t, h, info.AgentID)
	}
	waits := func(what string, is func() bool) {
		t.Helper()
		for end := time.Now().Add(90 * time.Second); !is(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(end) {
				var last []string
				for _, e := range events() {
					last = append(last, fmt.Sprintf("%d %s %s %.120q %.200s", e.N, e.Kind, e.About, e.Text, e.Data))
				}
				t.Fatalf("it did not happen: %s\n%s\n%s", what, strings.Join(last[max(len(last)-40, 0):], "\n"), h.output())
			}
		}
	}
	reads := func() (all []string) { // what the person reads of it
		var got struct {
			Messages []struct {
				ByPerson bool `json:"by_person"`
				Body     string
			}
		}
		_ = json.Unmarshal([]byte(ask(http.MethodGet, "/chats/bob/messages", nil)), &got)
		for _, one := range got.Messages {
			if !one.ByPerson {
				all = append(all, one.Body)
			}
		}
		return all
	}
	has := func(kind, part string) func() bool {
		return func() bool {
			return slices.ContainsFunc(events(), func(e persistence.ConversationEvent) bool {
				return e.Kind == kind && strings.Contains(e.Text+string(e.Data), part)
			})
		}
	}
	count := func(kind, part string) (n int) {
		for _, e := range events() {
			if e.Kind == kind && strings.Contains(e.Text+string(e.Data), part) {
				n++
			}
		}
		return n
	}
	writes := func(text string) { t.Helper(); ask(http.MethodPost, "/chats/bob/messages", output{"body": text}) }
	hears := func(want string) {
		t.Helper()
		waits("the person reads "+want, func() bool { return strings.Contains(strings.Join(reads(), "\n"), want) })
	}

	starts()
	ask(http.MethodPut, "/setup", output{"finished": true})
	ask(http.MethodPost, "/sessions", output{"name": "bob", "agent": "opencode", "cwd": work, "stat_sheet": output{"model_tier": "glm-plan/glm-5.4"}})
	waits("OpenCode takes messages", has(drive.Opened, ""))

	page := filepath.Join(work, "page.html")
	writes("Please make a page.\nwrite: " + page)
	hears("Answer to: write: " + page)
	if b, err := os.ReadFile(page); err != nil || !strings.Contains(string(b), "made") {
		t.Errorf("the page is %q: %v", b, err)
	}
	writes("Now a command.\nrun: echo ran > " + filepath.Join(work, "ran.txt"))
	hears("Answer to: run: ")
	if b, _ := os.ReadFile(filepath.Join(work, "ran.txt")); string(b) != "ran\n" {
		t.Errorf("the command left %q", b)
	}
	asks, answers := count(drive.Asks, ""), count(drive.Answered, `"by":"rule"`)
	t.Logf("it has asked %d times, and got %d answers by the rule", asks, answers)
	if asks < 2 || answers != asks {
		t.Errorf("of two things that it may do it has asked for %d, and %d were answered", asks, answers)
	}
	if n := count(drive.ToolEnded, `"ok":true`); n != 2 {
		t.Errorf("%d calls have ended well, want 2", n)
	}

	esc := func() {
		t.Helper()
		key, _, err := websocket.DefaultDialer.Dial("ws://"+h.http+"/api/v1/sessions/bob/attach", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer key.Close()
		before := count(drive.TurnEnded, drive.Cancelled)
		if err := key.WriteMessage(websocket.BinaryMessage, []byte{0x1b}); err != nil {
			t.Fatal(err)
		}
		waits("Esc has stopped it", func() bool { return count(drive.TurnEnded, drive.Cancelled) > before })
	}
	writes("Take your time.\nslowly: now")
	waits("it speaks", has(drive.Said, "piece5 "))
	esc()

	writes("Again.\nslowly: until the restart")
	begun := count(drive.Said, "piece5 ")
	waits("it speaks again", func() bool { return count(drive.Said, "piece5 ") > begun })
	h.stop()
	starts()
	waits("it is there again", func() bool { return count(drive.Opened, "") == 2 })
	if n := count(drive.Opened, `"resumed":true`); n != 1 {
		t.Error("it does not go on with its conversation")
	}
	waits("it was told to go on", func() bool { return count(drive.Told, `"from":"daemon"`) > 0 })
	writes("And now?\nare you there?")
	hears("Answer to: are you there?")

	// The person writes while it speaks, and then stops it: what they wrote last is still to be answered.
	begun = count(drive.Said, "piece5 ")
	writes("Once more.\nslowly: a last time")
	waits("it speaks once more", func() bool { return count(drive.Said, "piece5 ") > begun })
	writes("One more thing.\nwhat is new?")
	waits("the message is in the turn that runs", has(drive.SteeredNow, ""))
	esc()
	hears("Answer to: what is new?")

	// Somebody writes while it answers somebody. The first answer is there too.
	writes("Shortly.\nbriefly: the first answer")
	waits("it begins to answer", has(drive.Said, "word3 "))
	joined := count(drive.SteeredNow, "")
	writes("And another one.\nwhat is next?")
	waits("the message is in the turn that runs", func() bool { return count(drive.SteeredNow, "") > joined })
	hears("Answer to: what is next?")
	if all := strings.Join(reads(), "\n"); !strings.Contains(all, "word0 ") || strings.Index(all, "That was the first answer.") > strings.Index(all, "Answer to: what is next?") {
		t.Errorf("the first answer is not there before the second one: %.900q", all)
	}

	// It answers while a helper of it works.
	helps := func(state string) int { return count(drive.Helper, `"state":"`+state+`"`) }
	writes("Let somebody help you.\nhelp: briefly: what the helper found")
	hears("Answer to: help: ")
	if helps("completed") > 0 || helps("running")+helps("created") == 0 {
		t.Error("the answer came only when the helper was done, or there was no helper")
	}
	before := len(reads())
	waits("what the helper has found is there too", func() bool { return helps("completed") > 0 && len(reads()) > before })

	said := strings.Join(reads(), "\n")
	for _, once := range []string{"Answer to: write: ", "Answer to: run: ", "Answer to: what is new?", "Answer to: are you there?", "That was the first answer.", "Answer to: what is next?", "Answer to: help: "} {
		if n := strings.Count(said, once); n != 1 {
			t.Errorf("the person reads %q %d times", once, n)
		}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	last := c.asked[len(c.asked)-1]
	for _, before := range []string{"Please make a page.", "Take your time.", "until the restart"} {
		if !strings.Contains(last, before) {
			t.Errorf("after the restart the model does not know %q any more", before)
		}
	}
	if typed := aKnock.FindString(strings.Join(c.asked, "\n")); typed != "" {
		t.Errorf("%q was typed for it", typed)
	}
	t.Logf("its tools: %s", must(json.Marshal(c.offered)))
	t.Logf("it wanted to ask %q, and %d answers were cut off", slices.Compact(slices.Sorted(slices.Values(c.out))), c.slow)
	kinds := map[string]int{}
	for _, e := range events() {
		kinds[e.Kind]++
	}
	t.Logf("the log: %v", kinds)
}
