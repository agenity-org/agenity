package runtime

import (
	"time"

	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// QuickForTests shortens the waits that a real agent program needs and its stand-in in a test does
// not. A package calls it in its TestMain, before the first test: nothing here may change while an
// agent runs. The recordings of claude-code run in a time of their own, with the usual waits.
func QuickForTests() {
	lookEvery.Store(int64(100 * time.Millisecond))
	enterPause.Store(int64(200 * time.Millisecond))
	betweenAgents = 50 * time.Millisecond
	betweenSaves = 100 * time.Millisecond
	itselfLooks = 300 * time.Millisecond
	session.CloseWait = time.Second
}
