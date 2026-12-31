package delivery

import (
	"errors"
	"slices"
	"testing"
	"time"
)

// The rule of the main branch is looked at when Agenity starts and after each push, and it asks for the
// check from the first green one on.
func TestTheMainBranchGetsItsRule(t *testing.T) {
	b := newBench(t)
	guarded := func() []string {
		b.server.mu.Lock()
		defer b.server.mu.Unlock()
		return slices.Clone(b.server.guarded)
	}
	until := func(what string, is func(all []string) bool) {
		t.Helper()
		for end := time.Now().Add(20 * time.Second); !is(guarded()); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: %q", what, guarded())
			}
		}
	}
	b.run()
	until("at its start", func(all []string) bool { return slices.Contains(all, "main false") })
	b.ends(b.push("feat/7-x", "red (#7)", map[string]string{"tasks/check": "echo no\nexit 1\n"}), Red)
	if all := guarded(); slices.Contains(all, "main true") {
		t.Errorf("nothing was good yet, and the main branch asks for it: %q", all)
	}
	b.ends(b.push("feat/7-x", "good (#7)", map[string]string{"tasks/check": honest}), Green)
	until("after the first green one", func(all []string) bool { return slices.Contains(all, "main true") })
	n := len(guarded())
	time.Sleep(300 * time.Millisecond)
	if all := guarded(); len(all) != n {
		t.Errorf("nobody has pushed, and it was looked at %d times more", len(all)-n)
	}

	// A server that does not let it holds up nobody, and it is tried again.
	b.server.mu.Lock()
	b.server.down = errors.New("the server is busy")
	b.server.mu.Unlock()
	b.ends(b.push("feat/7-x", "better (#7)", map[string]string{"more.go": "package shop\n"}), Green)
	until("while the server does not let it", func(all []string) bool { return len(all) >= n+2 })
	b.server.mu.Lock()
	b.server.down = nil
	b.server.mu.Unlock()
	time.Sleep(200 * time.Millisecond)
	n = len(guarded())
	time.Sleep(300 * time.Millisecond)
	if all := guarded(); len(all) != n {
		t.Errorf("it has its rule, and it was looked at %d times more", len(all)-n)
	}
}
