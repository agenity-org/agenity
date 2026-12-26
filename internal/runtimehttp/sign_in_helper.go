package runtimehttp

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// signInLimit is how long a sign-in helper lives after the last request about
// it. The page ends it when a person leaves, but a browser that was closed or
// lost its network sends nothing.
const signInLimit = 10 * time.Minute

// signInEnded is what the page shows when it asks for a helper that is gone.
const signInEnded = "this sign-in has ended; start it again"

// signInRefused is what it shows when claude-code has ended after the code.
const signInRefused = "Claude did not take this code. Start again: open the new link, and copy the whole code that Claude shows you"

// signInNotWhole is what it shows when claude-code asks for the code once more.
const signInNotWhole = "This is not the whole code. Copy all of it, with the # and what stands after it, and paste it here again"

// signInSlow is what it shows when claude-code said nothing to the code in time.
const signInSlow = "Claude has not answered yet. Try the same code once more, or cancel and start again"

// refusedCode reads in what claude-code printed after a code whether it refused it: for
// good, so that it needs a new link, or as one that is not whole. Its screen has moves of
// the cursor in place of the blanks, so the words are compared without them.
func refusedCode(output []byte) (refused, notWhole bool) {
	said := strings.Join(strings.Fields(string(ansiAndCRStrip.ReplaceAll(output, nil))), "")
	return strings.Contains(said, "OAutherror:"), strings.Contains(said, "looklikethefullcode")
}

// signIns holds the running sign-in helpers. They are not agents, so they stand
// here and not in the runtime. The zero value is ready to use.
type signIns struct {
	mu    sync.Mutex
	open  map[string]*signIn
	limit time.Duration // 0 means signInLimit; tests set it
}

type signIn struct {
	sess  *session.Session
	stop  func()
	timer *time.Timer
	using int // requests that work with it now; the timer waits for them
}

func (l *signIns) add(name string, sess *session.Session, stop func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.limit == 0 {
		l.limit = signInLimit
	}
	if l.open == nil {
		l.open = map[string]*signIn{}
	}
	h := &signIn{sess: sess, stop: stop}
	l.open[name] = h
	h.timer = time.AfterFunc(l.limit, func() {
		if l.take(name, true) != nil {
			stop()
			fmt.Fprintf(os.Stderr, "[agenity] sign-in helper %s ended: nobody asked for it for %s\n", name, l.limit)
		}
	})
}

// use returns the session of a helper, or nil when there is none with this name.
// The time that is left starts again when the caller calls done.
func (l *signIns) use(name string) (sess *session.Session, done func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.open[name]
	if h == nil {
		return nil, func() {}
	}
	h.using++
	h.timer.Stop()
	return h.sess, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		h.using--
		if h.using == 0 && l.open[name] == h {
			h.timer.Reset(l.limit)
		}
	}
}

// take removes a helper from the list and returns it, or nil, so only one caller
// stops it. With onlyIdle it leaves a helper that a request works with.
func (l *signIns) take(name string, onlyIdle bool) *signIn {
	l.mu.Lock()
	defer l.mu.Unlock()
	h := l.open[name]
	if h == nil || onlyIdle && h.using > 0 {
		return nil
	}
	delete(l.open, name)
	h.timer.Stop()
	return h
}

// end stops a helper, if there is one with this name.
func (l *signIns) end(name string) {
	if h := l.take(name, false); h != nil {
		h.stop()
	}
}

// EndSignIns stops the open sign-in helpers and returns when they are gone. The
// runtime does not know them, so the daemon calls this when it stops.
func (s *Server) EndSignIns() {
	l := &s.signIns
	l.mu.Lock()
	names := slices.Collect(maps.Keys(l.open))
	l.mu.Unlock()
	var wg sync.WaitGroup
	for _, name := range names {
		wg.Go(func() { l.end(name) })
	}
	wg.Wait()
}
