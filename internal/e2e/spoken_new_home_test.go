package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/persistence"
)

// spokenWith is an Agenity with one agent, bob, on the real OpenCode, and a model that is made up.
type spokenWith struct {
	*testing.T
	h     *house
	c     *coder
	door  string
	path  string
	agent string
}

func newSpokenWith(t *testing.T, programs string) *spokenWith {
	t.Helper()
	s := &spokenWith{T: t, h: newHouse(t, "state", "work", "register"), c: &coder{t: t, offered: map[string]json.RawMessage{}}, path: programs}
	door := httptest.NewServer(s.c)
	t.Cleanup(door.Close)
	s.door = door.URL
	for name, body := range map[string]string{
		"key": "made-up",
		"register/glm.yaml": "version: agenity.org/v1\nkind: provider\nid: glm-plan\nname: GLM Coding Plan\naccount: glm-plan\noffers: {openai-chat: \"" + door.URL + "/glm\"}\nenv: ZAI_API_KEY\n" +
			"key_file: " + filepath.Join(s.h.home, "key") + "\nmodels: [{id: glm-5.4, name: GLM-5.4}]\n",
	} {
		if err := os.WriteFile(filepath.Join(s.h.home, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s.agenityComes()
	s.ask(http.MethodPut, "/setup", output{"finished": true})
	s.ask(http.MethodPost, "/sessions", output{"name": "bob", "agent": "opencode", "cwd": filepath.Join(s.h.home, "work"), "stat_sheet": output{"model_tier": "glm-plan/glm-5.4"}})
	var info struct {
		AgentID string `json:"agent_id"`
	}
	_ = json.Unmarshal([]byte(s.ask(http.MethodGet, "/sessions/bob", nil)), &info)
	s.agent = info.AgentID
	s.waits("OpenCode takes messages", func() bool { return s.count(drive.Opened, "") > 0 })
	return s
}

func (s *spokenWith) agenityComes() {
	s.Helper()
	s.h.startedDaemon = startDaemon(s.T, s.h.bin, s.h.state, []string{
		"HOME=" + s.h.home, "CHEPHERD_AUTH_MODE=none", "CHEPHERD_REGISTER_DIR=" + filepath.Join(s.h.home, "register"),
		"HTTPS_PROXY=" + s.door, "HTTP_PROXY=" + s.door, "ALL_PROXY=" + s.door, "NO_PROXY=127.0.0.1,localhost",
		"https_proxy=" + s.door, "http_proxy=" + s.door, "all_proxy=" + s.door, "no_proxy=127.0.0.1,localhost",
		"PATH=" + s.path + string(os.PathListSeparator) + os.Getenv("PATH"),
	}, "--no-shepherd", "--cwd", filepath.Join(s.h.home, "work"))
	s.h.serves(s.h.http, "/healthz")
}

func (s *spokenWith) ask(method, path string, body any) string {
	s.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, "http://"+s.h.http+"/api/v1"+path, bytes.NewReader(b))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.Fatalf("%v\n%s", err, s.h.output())
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		s.Fatalf("%s %s: %d %s\n%s", method, path, resp.StatusCode, got, s.h.output())
	}
	return string(got)
}

func (s *spokenWith) events() []persistence.ConversationEvent {
	s.Helper()
	return conversationOf(s.T, s.h, s.agent)
}

func (s *spokenWith) count(kind, part string) (n int) {
	s.Helper()
	for _, e := range s.events() {
		if e.Kind == kind && strings.Contains(e.Text+string(e.Data), part) {
			n++
		}
	}
	return n
}

func (s *spokenWith) waits(what string, is func() bool) {
	s.Helper()
	for end := time.Now().Add(90 * time.Second); !is(); time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			var last []string
			for _, e := range s.events() {
				last = append(last, fmt.Sprintf("%s %d %s %s %.120q %.200s", e.At.Format("05.000"), e.N, e.Kind, e.About, e.Text, e.Data))
			}
			s.Fatalf("it did not happen: %s\n%s\n%s", what, strings.Join(last[max(len(last)-40, 0):], "\n"), s.h.output())
		}
	}
}

// answers writes a sentence, and waits until the person reads the answer.
func (s *spokenWith) answers(text string) {
	s.Helper()
	began := time.Now()
	s.ask(http.MethodPost, "/chats/bob/messages", output{"body": text})
	s.waits("the person reads the answer to "+text, func() bool {
		return strings.Contains(s.ask(http.MethodGet, "/chats/bob/messages", nil), "Answer to: "+text)
	})
	s.Logf("%q was answered after %s", text, time.Since(began).Round(100*time.Millisecond))
}

// asked is how many requests the model has got that hold a text.
func (s *spokenWith) asked(text string) (n int) {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	for _, one := range s.c.asked {
		if strings.Contains(one, text) {
			n++
		}
	}
	return n
}

func (s *spokenWith) last() (is drive.OpenedData) {
	s.Helper()
	for _, e := range s.events() {
		if e.Kind == drive.Opened {
			is = drive.OpenedData{}
			_ = json.Unmarshal(e.Data, &is)
		}
	}
	return is
}

// forgets empties the home of OpenCode, and with a new computer also what the carrier has kept beside it.
func (s *spokenWith) forgets(newComputer bool) {
	s.Helper()
	var gone []string
	_ = filepath.WalkDir(s.h.home, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() && (strings.HasSuffix(path, "/share/opencode") || newComputer && d.Name() == "spoken") {
			gone = append(gone, path)
			return filepath.SkipDir
		}
		return nil
	})
	if len(gone) == 0 {
		s.Fatal("OpenCode keeps nothing where this test looks for it")
	}
	for _, dir := range gone {
		if err := os.RemoveAll(dir); err != nil {
			s.Fatal(err)
		}
	}
}

// running are the processes of the agent: OpenCode, and with all also the carrier in front of it.
func (s *spokenWith) running(all bool) (pids []int) {
	s.Helper()
	dirs, _ := filepath.Glob("/proc/[0-9]*")
	for _, dir := range dirs {
		env, _ := os.ReadFile(filepath.Join(dir, "environ"))
		line, _ := os.ReadFile(filepath.Join(dir, "cmdline"))
		if !bytes.Contains(env, []byte(s.h.home)) || !bytes.Contains(line, []byte("opencode")) || !all && bytes.Contains(line, []byte("speak-acp")) {
			continue
		}
		pid, _ := strconv.Atoi(filepath.Base(dir))
		pids = append(pids, pid)
	}
	return pids
}

// goes ends the program in the middle of whatever it does, and its home is empty then. With a new computer the carrier and Agenity go
// too, and Agenity comes back.
func (s *spokenWith) goes(newComputer bool) {
	s.Helper()
	pids := s.running(newComputer)
	if len(pids) == 0 {
		s.Fatal("OpenCode does not run")
	}
	if newComputer {
		s.h.stop()
	}
	for _, pid := range pids { // else it writes something more
		_ = syscall.Kill(pid, syscall.SIGSTOP)
	}
	s.forgets(newComputer)
	for _, pid := range pids {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	if newComputer {
		s.agenityComes()
	}
}

// slowly gives it something that takes long, and returns in the middle of the answer.
func (s *spokenWith) slowly(what string) {
	s.Helper()
	before := s.count(drive.Said, "piece5 ")
	s.ask(http.MethodPost, "/chats/bob/messages", output{"body": "Take your time.\nslowly: " + what})
	s.waits("it speaks", func() bool { return s.count(drive.Said, "piece5 ") > before })
}

// TestTheRealOpenCodeWithANewHome runs where AGENITY_REAL_PROGRAMS names a folder with the OpenCode of the agent image. Its home is
// emptied, as when its Pod is made anew, before anybody has said something to it. It answers what is said to it then, whenever that comes, and it goes on with the new
// conversation from then on.
func TestTheRealOpenCodeWithANewHome(t *testing.T) {
	programs := os.Getenv("AGENITY_REAL_PROGRAMS")
	if programs == "" {
		t.Skip("AGENITY_REAL_PROGRAMS names no folder with opencode")
	}
	for _, after := range []time.Duration{0, 200 * time.Millisecond, time.Second, 3 * time.Second} {
		t.Run(fmt.Sprint("a sentence ", after, " after its start"), func(t *testing.T) {
			t.Parallel()
			s := newSpokenWith(t, programs)
			first := s.last()
			for n := range 2 { // stopped and started, and then once more
				s.ask(http.MethodPost, "/sessions/bob/stop", output{})
				s.forgets(true)
				s.ask(http.MethodPost, "/sessions/bob/start", output{})
				if n == 0 {
					s.waits("it has a home again", func() bool { return s.count(drive.Opened, "") == 2 })
				}
			}
			time.Sleep(after)
			s.answers("is there bread?")
			now := s.last()
			if now.Session == "" || now.Session == first.Session || now.Resumed {
				t.Errorf("first %+v, and now %+v", first, now)
			}
			if n := s.asked("is there bread?"); n != 1 {
				t.Errorf("the model has got it %d times", n)
			}

			s.ask(http.MethodPost, "/sessions/bob/stop", output{})
			s.ask(http.MethodPost, "/sessions/bob/start", output{})
			s.answers("and salt?")
			if next := s.last(); next.Session != now.Session || !next.Resumed {
				t.Errorf("it went on with %+v after %+v", next, now)
			}
			if n := s.asked("is there bread?"); n != 2 {
				t.Errorf("its model does not know any more what was said in the new conversation: %d", n)
			}
		})
	}

	// Its computer goes in the middle of a step, and it goes on in the same conversation (docs/adr/0063). Or only its program goes, with its
	// home: that begins a new one. It is told to go on, and that reaches its model. Then Agenity itself ends and comes back during a step.
	for name, newComputer := range map[string]bool{"its computer goes in a step": true, "only its program goes in a step": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSpokenWith(t, programs)
			first := s.last()
			s.slowly("before it goes")
			s.goes(newComputer)
			s.waits("it was told to go on", func() bool { return s.count(drive.Told, `"from":"daemon"`) == 1 })
			s.answers("are you there?")
			now, anew := s.last(), 1
			if newComputer {
				anew = 0
			}
			if now.Session == "" || (now.Session == first.Session) != newComputer || now.Resumed != newComputer {
				t.Errorf("first %+v, and now %+v", first, now)
			}
			if n := s.count(drive.Noted, "begins a new one"); n != anew {
				t.Errorf("the log says %d times that a new conversation begins", n)
			}
			told := ""
			for _, e := range s.events() {
				if e.Kind == drive.Told && strings.Contains(string(e.Data), `"from":"daemon"`) {
					told = e.About
				}
			}
			if s.asked(told) == 0 {
				t.Error("its model never got the word to go on")
			}

			s.slowly("until Agenity comes back")
			s.h.stop()
			s.agenityComes()
			s.waits("it was told to go on once more", func() bool { return s.count(drive.Told, `"from":"daemon"`) == 2 })
			s.answers("and now?")
			if next := s.last(); next.Session != now.Session {
				t.Errorf("it went on with %+v after %+v", next, now)
			}
			if n := s.count(drive.Noted, "begins a new one"); n != anew {
				t.Errorf("the log says %d times that a new conversation begins", n)
			}
		})
	}
}
