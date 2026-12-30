package session

import (
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Every program gets a terminal of its own, in the size that was asked for, also when
// Go moves the stack of the start meanwhile. The kernel writes the number of a new
// terminal to an address. With creack/pty up to 1.1.24 that could be the place where
// the stack had been. The number then stayed 0, and the start took terminal 0, on which
// somebody else ran: "operation not permitted", about once in 20,000 starts under load.
func TestEveryStartHasItsOwnTerminal(t *testing.T) {
	var stop atomic.Bool
	var all sync.WaitGroup
	defer all.Wait()
	defer stop.Store(true)
	all.Go(func() {
		for !stop.Load() {
			runtime.GC() // halves each stack that is mostly empty, and so moves it
		}
	})
	var starts atomic.Int32
	end := time.Now().Add(3 * time.Second)
	var workers sync.WaitGroup
	for range 4 {
		workers.Go(func() {
			for time.Now().Before(end) && !t.Failed() {
				deep(64)
				s, err := New("own", Spec{Command: []string{"/bin/sh", "-c", "stty size"}, Rows: 31, Cols: 97})
				if err != nil {
					t.Errorf("start %d: %v", starts.Load(), err)
					return
				}
				starts.Add(1)
				<-s.Done()
				if got := strings.TrimSpace(string(s.RingSnapshot())); got != "31 97" {
					t.Errorf("start %d: the terminal of the program is %q, want 31 97", starts.Load(), got)
				}
			}
		})
	}
	workers.Wait()
	t.Logf("%d starts", starts.Load())
}

// deep makes the stack of its goroutine large.
//
//go:noinline
func deep(n int) byte {
	var room [1024]byte
	if n > 0 {
		room[n] = deep(n - 1)
	}
	return room[n/2]
}

// Who reads a terminal to its end can ask for the code at once, also while the session waits for the end too.
func TestTheExitCodeWaitsForTheEnd(t *testing.T) {
	program, err := Start(&Spec{Command: []string{"/bin/sh", "-c", "exec >/dev/null 2>&1 </dev/null; sleep 0.3; exit 7"}})
	if err != nil {
		t.Fatal(err)
	}
	defer program.Close()
	var all sync.WaitGroup
	for range 3 {
		all.Go(func() {
			if code := program.ExitCode(); code != 7 {
				t.Errorf("the code is %d", code)
			}
		})
		all.Go(func() {
			if err := program.Wait(); err == nil {
				t.Error("it does not say that it ended with a code")
			}
		})
	}
	all.Wait()
}
