package runtimehttp

import (
	"fmt"
	"os"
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
		l.mu.Lock()
		busy := h.using > 0
		l.mu.Unlock()
		if !busy && l.end(name) {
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

// end stops a helper. It reports whether there was one.
func (l *signIns) end(name string) bool {
	l.mu.Lock()
	h := l.open[name]
	delete(l.open, name)
	l.mu.Unlock()
	if h == nil {
		return false
	}
	h.timer.Stop()
	h.stop()
	return true
}
