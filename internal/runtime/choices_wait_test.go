package runtime

import (
	"os"
	"path/filepath"
	"testing"
)

// Where the cluster shares one storage for the sign-ins, Claude Code is asked once whether it takes
// its sign-in from a folder of its own. That can take seconds, and nobody else waits for it.
func TestTheFirstQuestionToClaudeHoldsNobodyUp(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	asked, answers := filepath.Join(p.bin, "asked"), filepath.Join(p.bin, "answers")
	write(t, filepath.Join(p.bin, "claude"), "#!/bin/sh\n: > "+asked+"\nwhile [ ! -e "+answers+" ]; do sleep 0.05; done\necho '{\"loggedIn\": true}'\n")
	ok(t, os.Chmod(filepath.Join(p.bin, "claude"), 0o755))
	r.far.places = map[string]FarPlace{"kubernetes": {Brought: true, SignIns: true}}
	r.claude.apart = nil
	finds := make(chan bool)
	go func() {
		_, signIns, _ := r.ownCluster("kubernetes")
		finds <- signIns
	}()
	until(t, "Claude Code is asked", func() bool { _, err := os.Stat(asked); return err == nil })
	if r.mu.TryLock() {
		r.mu.Unlock()
	} else {
		t.Error("all of Agenity waits for the answer")
	}
	write(t, answers, "")
	if !<-finds {
		t.Error("an agent on Claude finds no sign-in there")
	}
}
