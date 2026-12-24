package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// model is a stand-in for the model. It keeps what it was asked.
type model struct {
	mu    sync.Mutex
	asked []question
}

type question struct {
	Agent, Model, System string
	MaxTokens            int `json:"max_tokens"`
	Messages             []string
}

func (m *model) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var q question
	if err := json.NewDecoder(r.Body).Decode(&q); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, q)
	fmt.Fprintf(w, "answer %d", len(m.asked))
}

func (m *model) all() []question {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]question(nil), m.asked...)
}

type sessionRow struct {
	Name       string `json:"name"`
	Live       bool   `json:"live"`
	CameBack   bool   `json:"came_back"`
	Resumed    bool   `json:"resumed"`
	Note       string `json:"note"`
	Model      string
	ComingBack *struct {
		State, Reason string
	} `json:"coming_back"`
}

// The daemon is a process of its own here, and is killed like one. What it
// started is there again after the next start and goes on with its conversation.
// Before a person writes to it, its model gets only the one word that claude-code
// itself asks at every start.
func TestTheAgentsAreThereAgainAfterTheDaemonIsKilled(t *testing.T) {
	bin, tools := buildDaemon(t), t.TempDir()
	if out, err := exec.Command("go", "build", "-o", filepath.Join(tools, "claude"), "./testdata/claude").CombinedOutput(); err != nil {
		t.Fatalf("the stand-in for claude-code: %v\n%s", err, out)
	}
	asked := &model{}
	server := httptest.NewServer(asked)
	defer server.Close()
	home, state := t.TempDir(), t.TempDir()
	home, _ = filepath.EvalSymlinks(home)
	state, _ = filepath.EvalSymlinks(state)
	work := filepath.Join(home, "work")
	for path, body := range map[string]string{
		filepath.Join(work, "README"):                    "",
		filepath.Join(home, ".claude/.credentials.json"): fmt.Sprintf(`{"claudeAiOauth":{"accessToken":"x","refreshToken":"y","expiresAt":%d}}`, time.Now().Add(9*time.Hour).UnixMilli()),
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	var d *startedDaemon
	comeBack := "AGENITY_AGENTS_COME_BACK=" // as when nobody set it
	start := func(args ...string) {
		t.Helper()
		d = startDaemon(t, bin, state, []string{
			"HOME=" + home, "CHEPHERD_AUTH_MODE=none", "ANTHROPIC_BASE_URL=" + server.URL, comeBack,
			"PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH"),
		}, args...)
		d.serves(d.http, "/healthz")
	}
	ask := func(method, path, body string, want int) string {
		t.Helper()
		req, err := http.NewRequest(method, "http://"+d.http+"/api/v1/sessions"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%v\n%s", err, d.output())
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d, want %d: %s\n%s", method, path, resp.StatusCode, want, b, d.output())
		}
		return string(b)
	}
	list := func() map[string]sessionRow {
		t.Helper()
		var got struct{ Sessions []sessionRow }
		if err := json.Unmarshal([]byte(ask(http.MethodGet, "", "", http.StatusOK)), &got); err != nil {
			t.Fatal(err)
		}
		all := map[string]sessionRow{}
		for _, s := range got.Sessions {
			all[s.Name] = s
		}
		return all
	}
	until := func(what string, ok func() bool) {
		t.Helper()
		for limit := time.Now().Add(90 * time.Second); !ok(); time.Sleep(100 * time.Millisecond) {
			if time.Now().After(limit) {
				t.Fatalf("not in time: %s: %+v\n%s", what, list(), d.output())
			}
		}
	}
	live := func(names ...string) {
		t.Helper()
		until(fmt.Sprint(names, " live"), func() bool {
			all := list()
			for _, name := range names {
				if !all[name].Live {
					return false
				}
			}
			return len(all) == len(names)
		})
	}
	// types writes a line as a person does, and returns what the model was asked.
	types := func(name, line string) question {
		t.Helper()
		before := len(asked.all())
		conn, _, err := websocket.DefaultDialer.Dial("ws://"+d.http+"/api/v1/sessions/"+name+"/attach", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		if err := conn.WriteMessage(websocket.BinaryMessage, []byte(line+"\r")); err != nil {
			t.Fatal(err)
		}
		var got question
		until("the model is asked for "+name, func() bool {
			for _, q := range asked.all()[before:] {
				if n := len(q.Messages); q.Agent == name && q.Messages[n-1] == line {
					got = q
					return true
				}
			}
			return false
		})
		return got
	}
	// onlyTheOneWord checks what the model was asked since the daemon started.
	onlyTheOneWord := func(before int, names ...string) {
		t.Helper()
		until(fmt.Sprint(names, " have asked their one word"), func() bool { return len(asked.all()) >= before+len(names) })
		time.Sleep(4 * time.Second)
		now := asked.all()[before:]
		var by []string
		for _, q := range now {
			if q.MaxTokens == 1 && slices.Equal(q.Messages, []string{"quota"}) {
				by = append(by, q.Agent)
			}
		}
		slices.Sort(by)
		if len(now) != len(names) || !slices.Equal(by, names) {
			t.Errorf("before anybody wrote the model was asked %+v, want one word from each of %v", now, names)
		}
	}

	start("--no-shepherd")
	ask(http.MethodPost, "", `{"name":"a","agent":"claude-code","cwd":"`+work+`","systemPrompt":"be brief","stat_sheet":{"model_tier":"claude-opus-4-7"}}`, http.StatusCreated)
	ask(http.MethodPost, "", `{"name":"b","agent":"claude-code","cwd":"`+work+`"}`, http.StatusCreated)
	ask(http.MethodPost, "", `{"name":"c","agent":"claude-code","cwd":"`+work+`"}`, http.StatusCreated)
	// What an agent talked about must not be taken for a question of claude-code.
	types("a", "❯ Yes, I trust this folder. The word is walnut")
	types("b", "The word is hazel")
	types("c", "The word is almond")
	ask(http.MethodDelete, "/c", "", http.StatusOK)

	// A second daemon on the folder would start them all once more.
	other := startDaemon(t, bin, state, nil, "--no-shepherd")
	select {
	case <-other.ended:
	case <-time.After(30 * time.Second):
		t.Fatalf("two daemons work with %s", state)
	}
	if out := other.output(); other.cmd.ProcessState.ExitCode() == 0 || !strings.Contains(out, "another Agenity works with the folder "+state) {
		t.Errorf("the second daemon ended with code %d: %s", other.cmd.ProcessState.ExitCode(), out)
	}

	for _, end := range []string{"killed", "stopped"} {
		if end == "killed" {
			_ = d.cmd.Process.Kill()
			<-d.ended
		} else {
			d.stop()
		}
		before := len(asked.all())
		start("--no-shepherd")
		live("a", "b")
		onlyTheOneWord(before, "a", "b")
		for name, s := range list() {
			if !s.CameBack || !s.Resumed || s.Note != "" {
				t.Errorf("%s: %s is %+v", end, name, s)
			}
		}
		now := types("a", "Which word is it?")
		if all := strings.Join(now.Messages, " "); now.Model != "claude-opus-4-7" || !strings.Contains(now.System, "be brief") || !strings.Contains(all, "walnut") || strings.Contains(all, "hazel") {
			t.Errorf("%s: the model %s was asked %s; briefing: %v", end, now.Model, all, strings.Contains(now.System, "be brief"))
		}
	}

	// Nobody sets the ID of a conversation by hand here.
	ask(http.MethodPost, "/a/handoff", `{"target":"b"}`, http.StatusOK)
	live("b")
	if all := strings.Join(types("b", "And now?").Messages, " "); !strings.Contains(all, "walnut") || strings.Contains(all, "hazel") {
		t.Errorf("b goes on with %s", all)
	}

	d.stop()
	comeBack = "AGENITY_AGENTS_COME_BACK=false"
	start("--no-shepherd")
	if b := list()["b"]; b.Live || b.ComingBack == nil || b.ComingBack.State != "off" {
		t.Errorf("switched off: %+v", b)
	}
	ask(http.MethodPost, "/b/start", "", http.StatusOK)
	live("b")
	if all := strings.Join(types("b", "Still there?").Messages, " "); !strings.Contains(all, "walnut") {
		t.Errorf("b goes on with %s", all)
	}

	// The default shepherd comes back like the others, and no second one is tried.
	comeBack = "AGENITY_AGENTS_COME_BACK=true"
	for _, back := range []bool{false, true} {
		d.stop()
		start("--no-shepherd=false", "--cwd", work)
		live("b", "shepherd")
		if s := list()["shepherd"]; s.CameBack != back || strings.Contains(d.output(), "default shepherd failed") {
			t.Errorf("the shepherd came back: %v, want %v\n%s", s.CameBack, back, d.output())
		}
	}
}
