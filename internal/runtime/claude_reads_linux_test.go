package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A Claude Code in a container of its own has the same hooks as one of here, and its answers are read there, over the line.
func TestAClaudeCodeInAContainerOfItsOwnAnswers(t *testing.T) {
	m := newMovers(t)
	m.lead()
	m.apart("ada")
	// Only what runs in this container: other tests on the same computer have programs with these hooks too.
	const itsProgram = `for p in $(pgrep -f -- '--settings'); do
		[ $p != $$ ] && tr '\0' '\n' < /proc/$p/environ | grep -qxF "HOME=$HOME" && tr '\0' ' ' < /proc/$p/cmdline
	done 2>/dev/null; true`
	if args := m.container("ada", itsProgram); !strings.Contains(args, `"Stop"`) || !strings.Contains(args, `"UserPromptSubmit"`) {
		t.Errorf("RED: its program has no hooks: %.300s", args)
	}
	m.r.mu.Lock()
	d := m.r.wantedLocked("ada")
	by, asked := Caller{ID: d.id, Name: "ada"}, SentMessage{ID: "11111111-1111-4111-8111-111111111111", From: "operator", To: "ada", Text: "Which port?"}
	hooks := m.r.workHooks
	hooks.Talked = func() []SentMessage { return []SentMessage{asked} }
	m.r.workHooks = hooks
	m.r.mu.Unlock()

	record := filepath.Join(t.TempDir(), "talk.jsonl") // the containers of this test see it, and nobody tells Agenity but the hook
	f := claudeFile{at: time.Now()}
	put := func(lines ...string) {
		for _, l := range lines {
			f.does(l)
		}
		ok(t, os.WriteFile(record, []byte(f.file.String()), 0o600))
	}
	put("reads: "+asked.ID, "says m1: It is 8080. I go on.", `called m1: Bash {}`)
	m.r.KnowsRecord(by, record)
	m.r.HeardPerson(by)
	m.looks("the answer in the middle of its turn", func() bool { return m.chat("It is 8080. I go on.") == 1 })
	put("ran", "says m2: All done.")
	m.r.Says(by, m.r.ClaudeEnds(by, "All done.", "[]"))
	if m.chat("All done.") != 1 || m.chat("It is 8080. I go on.") != 1 {
		t.Errorf("RED: the chat has %q", m.heard())
	}
	part, err := m.r.partThere(d.far, record, int64(f.file.Len()))
	if err != nil || len(part.bytes) != 0 || part.from != int64(f.file.Len()) || part.ahead.Abs() > 2*time.Second {
		t.Errorf("RED: with nothing new it reads %+v, %v", part, err)
	}
	if part, err = m.r.partThere(d.far, record, -1); err != nil || string(part.bytes) != f.file.String() {
		t.Errorf("RED: an unknown file is read as %d bytes of %d, %v", len(part.bytes), f.file.Len(), err)
	}
}
