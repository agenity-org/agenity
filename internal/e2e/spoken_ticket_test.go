package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
)

// step is one that the stand-in model wants to take: a call of a tool, and what stands in its result when it was done.
type step struct {
	tool   string
	args   map[string]any
	result string
}

// turnOf is one message of a conversation, as the program sends it to the model.
type turnOf struct {
	Role       string
	Content    json.RawMessage
	ToolCallID string `json:"tool_call_id"`
	ToolCalls  []struct {
		ID       string
		Function struct{ Name, Arguments string }
	} `json:"tool_calls"`
}

// next is the first step that has no result in the conversation, nil when all are done. A model decides in the same way: by what
// it reads there, and not by what it remembers. why says what came out when a step has failed three times.
func next(plan []step, all []turnOf) (one *step, why string) {
	results := map[string]string{}
	for _, m := range all {
		if m.Role == "tool" {
			results[m.ToolCallID] = textIn(m.Content)
		}
	}
	for i, s := range plan {
		tries, done := 0, false
		for _, m := range all {
			for _, c := range m.ToolCalls {
				if c.Function.Name == s.tool && are(json.RawMessage(c.Function.Arguments), s.args) {
					tries++
					done = done || strings.Contains(results[c.ID], s.result)
					why = results[c.ID]
				}
			}
		}
		if !done && tries < 3 {
			return &plan[i], ""
		}
		if !done {
			return nil, fmt.Sprintf("I cannot do step %d: %s", i+1, why)
		}
	}
	return nil, ""
}

// are says whether a call has all these arguments. The program can add some of its own.
func are(given json.RawMessage, wanted map[string]any) bool {
	var args, as map[string]any
	b, _ := json.Marshal(wanted)
	_, _ = json.Unmarshal(given, &args), json.Unmarshal(b, &as)
	for name, value := range as {
		if fmt.Sprint(args[name]) != fmt.Sprint(value) {
			return false
		}
	}
	return true
}

// TestASpokenAgentTakesATicketToItsMerge runs where AGENITY_REAL_PROGRAMS names a folder with the OpenCode of the agent image. A
// person wishes for something in the chat. The agent makes a ticket of it, builds it, opens a pull request and merges it. In the
// middle of the building Agenity is started again, and nobody tells the agent anything: it goes on, and no step is taken twice.
func TestASpokenAgentTakesATicketToItsMerge(t *testing.T) {
	ticketToMerge(t, newHouse(t, "state", "work", "register"), func(string) {})
}

// ticketToMerge calls looks each time when there is something to see for the person.
func ticketToMerge(t *testing.T, h *house, looks func(what string)) {
	programs := os.Getenv("AGENITY_REAL_PROGRAMS")
	if programs == "" {
		t.Skip("AGENITY_REAL_PROGRAMS names no folder with opencode")
	}
	git := newForge(t, nil)
	git.Clock = time.Now
	folder := filepath.Join(h.home, "work", "app")
	host := strings.TrimPrefix(git.URL, "http://")
	sign := "!f() { echo username=ada; echo password=" + git.Token + "; }; f"
	for _, args := range [][]string{
		{"-c", "credential.helper=" + sign, "clone", "-q", git.Repo() + ".git", folder},
		{"-C", folder, "config", "credential.helper", sign},
		{"-C", folder, "config", "user.name", "bob"}, {"-C", folder, "config", "user.email", "bob@example.org"},
	} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	calls := fmt.Sprintf(`curl -fsS -H "Authorization: token %s" -H "Content-Type: application/json"`, git.Token)
	api := "http://" + host + "/api/v1/repos/ada/app"
	c := &coder{t: t, offered: map[string]json.RawMessage{}, says: "The hours of the bakery are on its page now, and it is merged. Look at it on your phone.", plan: []step{
		{"agenity_agenity_write_ticket", map[string]any{"title": "The page says when the bakery is open", "text": "A guest sees the hours of each day.", "proven_when": "a guest reads the hours on a phone", "type": "story", "points": 3}, `"did"`},
		{"agenity_agenity_write_ticket", map[string]any{"number": 1, "column": "in-progress"}, `"did"`},
		{"shell", map[string]any{"command": "git switch -q -C hours && if [ ! -f ../begun ]; then touch ../begun; sleep 120; fi; echo '<h1>Open from 7 to 18</h1>' > hours.html && git add hours.html && git commit -q -m 'The page says when the bakery is open (#1)' && echo built", "description": "builds the page"}, "built"},
		{"shell", map[string]any{"command": "git push -q origin hours && echo pushed", "description": "sends it"}, "pushed"},
		{"shell", map[string]any{"command": calls + ` -d '{"head":"hours","base":"main","title":"The page says when the bakery is open","body":"Closes #1"}' ` + api + "/pulls > ../pull.json && echo opened", "description": "opens a pull request"}, "opened"},
		{"shell", map[string]any{"command": calls + ` -d "{\"Do\":\"merge\",\"head_commit_id\":\"$(git rev-parse HEAD)\"}" ` + api + "/pulls/$(grep -o '\"number\":[0-9]*' ../pull.json | head -1 | cut -d: -f2)/merge > /dev/null && echo merged", "description": "merges it"}, "merged"},
		{"agenity_agenity_write_ticket", map[string]any{"number": 1, "column": "uat"}, `"did"`},
	}}
	door := httptest.NewServer(c)
	t.Cleanup(door.Close)
	for path, body := range map[string]string{
		filepath.Join(h.home, "key"): "made-up",
		filepath.Join(h.home, "register/glm.yaml"): "version: agenity.org/v1\nkind: provider\nid: glm-plan\nname: GLM Coding Plan\naccount: glm-plan\noffers: {openai-chat: \"" + door.URL + "/glm\"}\nenv: ZAI_API_KEY\n" +
			"key_file: " + filepath.Join(h.home, "key") + "\nmodels: [{id: glm-5.4, name: GLM-5.4}]\n",
	} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s := &shop{house: h, git: git.Host}
	starts := func() {
		t.Helper()
		h.startedDaemon = startDaemon(t, h.bin, h.state, []string{
			"HOME=" + h.home, "CHEPHERD_REGISTER_DIR=" + filepath.Join(h.home, "register"),
			"HTTPS_PROXY=" + door.URL, "HTTP_PROXY=" + door.URL, "ALL_PROXY=" + door.URL, "NO_PROXY=127.0.0.1,localhost",
			"https_proxy=" + door.URL, "http_proxy=" + door.URL, "all_proxy=" + door.URL, "no_proxy=127.0.0.1,localhost",
			"PATH=" + programs + string(os.PathListSeparator) + os.Getenv("PATH"),
		}, "--no-shepherd")
		h.serves(h.http, "/healthz")
		token, err := os.ReadFile(filepath.Join(h.state, "auth.printed"))
		if err != nil {
			t.Fatal(err)
		}
		h.token = string(token)
	}
	var bob struct {
		AgentID string `json:"agent_id"`
	}
	events := func() (all []persistence.ConversationEvent) { t.Helper(); return conversationOf(t, h, bob.AgentID) }
	began := time.Now()
	waits := func(what string, is func() bool) {
		t.Helper()
		defer func() { t.Logf("after %3.0f s: %s", time.Since(began).Seconds(), what) }()
		for end := time.Now().Add(90 * time.Second); !is(); time.Sleep(200 * time.Millisecond) {
			if time.Now().After(end) {
				var last strings.Builder
				for _, e := range events() {
					fmt.Fprintf(&last, "%d %s %s %.120q %.300s\n", e.N, e.Kind, e.About, e.Text, e.Data)
				}
				t.Fatalf("not within 90 s: %s\n%s\n%s", what, last.String(), h.output())
			}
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

	starts()
	s.does(http.MethodPut, "/setup", `{"finished":true}`, nil)
	s.does(http.MethodPost, "/git-providers", fmt.Sprintf(`{"kind":"gitea","repo_url":%q,"token":%q}`, git.URL, git.Token), nil)
	s.does(http.MethodPost, "/sessions", fmt.Sprintf(`{"name":"bob","agent":"opencode","team":"shop","role":"orchestrator","cwd":%q,"stat_sheet":{"model_tier":"glm-plan/glm-5.4"}}`, folder), nil)
	s.does(http.MethodGet, "/sessions/bob", "", &bob) // once: after a new start he is on his way for a moment, and is not there
	waits("OpenCode takes messages", func() bool { return count(drive.Opened, "") == 1 })
	s.does(http.MethodPost, "/chats/bob/messages", `{"body":"Guests ask me on the phone when we are open. Please put the hours on our page."}`, nil)
	waits("it builds", func() bool { _, err := os.Stat(filepath.Join(h.home, "work", "begun")); return err == nil })
	s.comes(1, ledger.InWork, 0)
	looks("it builds")

	h.stop()
	starts()
	waits("it is there again, and goes on", func() bool { return count(drive.Opened, `"resumed":true`) == 1 })
	waits("it is merged", func() bool { return git.has("hours.html") != "" })
	s.comes(1, ledger.Unproven, 0)
	waits("it is done", func() bool { return count(drive.TurnEnded, `"done"`) == 1 })
	looks("it is merged")

	if got := git.has("hours.html"); got != "<h1>Open from 7 to 18</h1>" {
		t.Errorf("the main branch has %q", got)
	}
	if n := len(strings.Fields(git.git("--git-dir", git.repository("ada"), "log", "--format=%h", "--no-merges", "main"))); n != 2 {
		t.Errorf("the main branch has %d commits, and there was one before", n)
	}
	if p := git.SeePull(2); p.Merged == "" || git.SeePull(3).Number != 0 { // #1 is the ticket
		t.Errorf("the pull requests are %+v and %+v", p, git.SeePull(3))
	}
	if n := count(drive.TurnEnded, `"cut"`); n != 1 {
		t.Errorf("%d turns were cut off", n)
	}
	if n := count(drive.Opened, `"again":true`); n != 0 {
		t.Errorf("its program ended with Agenity, and %d times it says that it has gone on", n)
	}
	for i, one := range c.plan {
		var ran, well int
		for _, e := range events() {
			var d drive.ToolData
			if e.Kind == drive.ToolBegan && json.Unmarshal(e.Data, &d) == nil && d.Name == one.tool && are(d.Input, one.args) {
				ran++
				if slices.ContainsFunc(events(), func(end persistence.ConversationEvent) bool {
					return end.Kind == drive.ToolEnded && end.About == e.About && strings.Contains(string(end.Data), `"ok":true`)
				}) {
					well++
				}
			}
		}
		if want := map[bool]int{true: 2, false: 1}[i == 2]; well != 1 || ran != want {
			t.Errorf("step %d (%v) ran %d times and ended well %d times, and it is to run %d times", i+1, one.args, ran, well, want)
		}
	}

	// The person looks at it and says that it is as they wished.
	s.does(http.MethodPost, "/kanban/move", fmt.Sprintf(`{"repo":%q,"number":1,"to":%q,"said":"I read the hours on my phone."}`, git.Repo(), ledger.Proven), nil)
	s.comes(1, ledger.Proven, 3)
	looks("it is proven")
	if t.Failed() {
		for _, e := range events() {
			t.Logf("%d %s %s %.120q %.300s", e.N, e.Kind, e.About, e.Text, e.Data)
		}
	}
	var chat struct {
		Messages []struct {
			ByPerson bool `json:"by_person"`
			Body     string
		}
	}
	s.does(http.MethodGet, "/chats/bob/messages", "", &chat)
	n := 0
	for _, m := range chat.Messages {
		if !m.ByPerson && strings.Contains(m.Body, "it is merged") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the person reads %d times that it is done: %+v", n, chat.Messages)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if typed := aKnock.FindString(strings.Join(c.asked, "\n")); typed != "" {
		t.Errorf("%q was typed for it", typed)
	}
}
