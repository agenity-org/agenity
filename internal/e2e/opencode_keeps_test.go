package e2e

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/drive"
)

// The person's own sign-in in OpenCode, and what they said to it themselves.
const (
	itsSignIn = "made-up-sign-in-of-the-person"
	theirOwn  = "ses_theperson5own0000000000"
)

// realOpenCode runs where AGENITY_REAL_PROGRAMS names a folder with the OpenCode of the agent image.
func realOpenCode(t *testing.T) string {
	t.Helper()
	programs := os.Getenv("AGENITY_REAL_PROGRAMS")
	if programs == "" {
		t.Skip("AGENITY_REAL_PROGRAMS names no folder with opencode")
	}
	return programs
}

// openCode is what a person does in a shell, without Agenity.
func (s *spokenWith) openCode(args ...string) string {
	s.Helper()
	cmd := exec.Command(filepath.Join(s.path, "opencode"), append([]string{"--standalone"}, args...)...)
	cmd.Dir, cmd.Env = filepath.Join(s.h.home, "work"), []string{"HOME=" + s.h.home, "PATH=" + s.path + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HTTPS_PROXY=" + s.door, "HTTP_PROXY=" + s.door, "NO_PROXY=127.0.0.1,localhost"}
	var says, faults bytes.Buffer
	cmd.Stdout, cmd.Stderr = &says, &faults
	if err := cmd.Run(); err != nil {
		s.Fatalf("opencode %q: %v %s", args, err, faults.String())
	}
	return says.String()
}

// copies is what Agenity has of the conversations on its own disk, by the name of the file.
func (s *spokenWith) copies() map[string]string {
	s.Helper()
	all := map[string]string{}
	files, _ := filepath.Glob(filepath.Join(s.h.state, "opencode", "*"))
	for _, at := range files {
		if is, err := os.Stat(at); err != nil || is.Mode().Perm() != 0o600 {
			s.Errorf("%s can be read by others: %v %v", at, is.Mode(), err)
		}
		f, err := os.Open(at)
		if err != nil {
			s.Fatal(err)
		}
		plain, err := gzip.NewReader(f)
		if err != nil {
			s.Fatal(at, err)
		}
		b, err := io.ReadAll(plain)
		if f.Close(); err != nil {
			s.Fatal(at, err)
		}
		all[filepath.Base(at)] = string(b)
	}
	return all
}

// wasTold is what the model of an agent got last with a sentence in it.
func (s *spokenWith) wasTold(sentence string) string {
	s.Helper()
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	for i := len(s.c.asked) - 1; i >= 0; i-- {
		if strings.Contains(s.c.asked[i], sentence) {
			return s.c.asked[i]
		}
	}
	s.Errorf("no model was asked %q", sentence)
	return ""
}

func (s *spokenWith) says(name, text string) {
	s.Helper()
	s.ask(http.MethodPost, "/chats/"+name+"/messages", output{"body": text})
	s.waits(name+" answers "+text, func() bool {
		return strings.Contains(s.ask(http.MethodGet, "/chats/"+name+"/messages", nil), "Answer to: "+text)
	})
}

// comesAgain waits until bob takes messages after something.
func (s *spokenWith) comesAgain(after func()) {
	s.Helper()
	n := s.count(drive.Opened, "")
	after()
	s.waits("bob takes messages again", func() bool { return s.count(drive.Opened, "") > n })
}

// goesOnIn asks for the same conversation as before.
func (s *spokenWith) goesOnIn(first drive.OpenedData, when string) {
	s.Helper()
	if now := s.last(); now.Session != first.Session || !now.Resumed {
		s.Errorf("%s: it was in %+v, and is in %+v", when, first, now)
	}
	if n := s.count(drive.Noted, "begins a new one"); n != 0 {
		s.Errorf("%s: the log says %d times that a new conversation begins", when, n)
	}
}

// An agent on OpenCode knows what was said, whatever ended (docs/adr/0063). Two of them live in one home, with a sign-in of its person and
// with a conversation that the person has had without Agenity.
func TestTheRealOpenCodeKeepsItsConversation(t *testing.T) {
	programs := realOpenCode(t)
	t.Parallel()
	s := newSpokenWith(t, programs)
	first := s.last()
	data := filepath.Join(s.h.home, ".local", "share", "opencode")
	signIn := filepath.Join(data, "auth.json")
	if err := os.WriteFile(signIn, []byte(`{"deepseek": {"type": "api", "key": "`+itsSignIn+`"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.answers("My dog is called Rufus.")
	mine := s.openCode("session", "export", first.Session)
	for _, prefix := range []string{"msg_", "prt_"} { // the same words as another conversation
		mine = strings.ReplaceAll(mine, prefix, prefix+"P")
	}
	mine = strings.ReplaceAll(strings.ReplaceAll(mine, first.Session, theirOwn), "Rufus", "nobody's business")
	own := filepath.Join(s.h.home, "own.json")
	if err := os.WriteFile(own, []byte(mine), 0o600); err != nil {
		t.Fatal(err)
	}
	s.openCode("session", "import", own, "--directory", filepath.Join(s.h.home, "work"))
	s.ask(http.MethodPost, "/sessions", output{"name": "eve", "agent": "opencode", "cwd": filepath.Join(s.h.home, "work"), "stat_sheet": output{"model_tier": "glm-plan/glm-5.4"}})
	s.says("eve", "My cat is called Mitzi.")

	// What Agenity has: the two conversations, each apart, and neither a sign-in nor what is the person's own.
	s.waits("both have handed over their conversations", func() bool {
		all := s.copies()
		return len(all) == 2 && strings.Contains(all[first.Session+".json.gz"], "Rufus")
	})
	for name, text := range s.copies() {
		if strings.Contains(text, itsSignIn) || strings.Contains(text, "nobody's business") || strings.Contains(text, "Rufus") == strings.Contains(text, "Mitzi") {
			t.Errorf("in %s stands what does not belong there", name)
		}
	}

	// Agenity ends and comes back, as with an update on a PC: the home stays as it is.
	s.comesAgain(func() { s.h.stop(); s.agenityComes() })
	s.answers("Is there bread?")
	s.goesOnIn(first, "after an update")
	once := func(told string) { // and once in its own answer
		t.Helper()
		if n := strings.Count(told, "My dog is called Rufus."); n != 2 || !strings.Contains(told, "Answer to: My dog is called Rufus.") {
			t.Errorf("it has the sentence %d times", n)
		}
	}
	once(s.wasTold("Is there bread?"))
	if list := s.openCode("session", "list"); !strings.Contains(list, theirOwn) || !strings.Contains(list, first.Session) {
		t.Errorf("OpenCode without Agenity finds only\n%s", list)
	}
	if b, err := os.ReadFile(signIn); err != nil || !strings.Contains(string(b), itsSignIn) {
		t.Errorf("the sign-in of the person is %q now: %v", b, err)
	}

	// A new image, in the middle of a step: its home and all that ran are gone.
	s.slowly("until the image is a new one")
	s.goes(true)
	s.waits("it was told to go on", func() bool { return s.count(drive.Told, `"from":"daemon"`) > 0 })
	s.answers("Who is my dog?")
	s.goesOnIn(first, "after a new image")
	told := s.wasTold("Who is my dog?")
	once(told)
	for _, is := range []string{"Is there bread?", "until the image is a new one"} {
		if !strings.Contains(told, is) {
			t.Errorf("after a new image it does not know %q any more", is)
		}
	}
	s.says("eve", "Who is my cat?")
	if told := s.wasTold("Who is my cat?"); !strings.Contains(told, "Mitzi") || strings.Contains(told, "Rufus") {
		t.Errorf("eve knows of her cat %v, and of the dog of bob %v", strings.Contains(told, "Mitzi"), strings.Contains(told, "Rufus"))
	}
	if _, err := os.Stat(signIn); err == nil {
		t.Error("a sign-in came along into the new home")
	}
	for name, text := range s.copies() {
		if strings.Contains(text, itsSignIn) {
			t.Errorf("a sign-in is in %s", name)
		}
	}

	// And once more, without a word in between.
	s.comesAgain(func() { s.goes(true) })
	s.answers("And what was it called?")
	s.goesOnIn(first, "after two new images")
	once(s.wasTold("And what was it called?"))

	// Who is deleted for good leaves nothing.
	s.ask(http.MethodDelete, "/sessions/eve", nil)
	s.waits("only the conversation of bob is left", func() bool {
		all := s.copies()
		return len(all) == 1 && strings.Contains(all[first.Session+".json.gz"], "Rufus")
	})
}

// OpenCode does not take the copy: it begins a new conversation, says why, and works on.
func TestTheRealOpenCodeDoesNotTakeItsConversation(t *testing.T) {
	programs := realOpenCode(t)
	t.Parallel()
	s := newSpokenWith(t, programs)
	first := s.last()
	s.answers("My dog is called Rufus.")
	at := filepath.Join(s.h.state, "opencode", first.Session+".json.gz")
	s.waits("it has handed it over", func() bool { _, err := os.Stat(at); return err == nil })
	s.h.stop()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_ = json.NewEncoder(w).Encode(output{"info": "of a version that nobody knows"})
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, pid := range s.running(true) {
		if p, err := os.FindProcess(pid); err == nil {
			_ = p.Kill()
		}
	}
	s.forgets(true)
	s.comesAgain(s.agenityComes)
	s.answers("Is there bread?")
	if now := s.last(); now.Session == first.Session || now.Resumed {
		t.Errorf("it was in %+v, and is in %+v", first, now)
	}
	if n := s.count(drive.Noted, "it did not take the copy of its conversation"); n != 1 {
		t.Errorf("the log says %d times why a new one begins", n)
	}
	now := s.last()
	s.waits("Agenity has the new conversation", func() bool { return strings.Contains(s.copies()[now.Session+".json.gz"], "bread") })
	s.comesAgain(func() { s.h.stop(); s.agenityComes() })
	s.answers("And salt?")
	if next := s.last(); next.Session != now.Session || !next.Resumed {
		t.Errorf("it was in %+v, and is in %+v", now, next)
	}
}
