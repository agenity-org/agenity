package runtime

import (
	"os"
	"testing"
	"testing/synctest"
)

// What a person of the product waits, before TestMain makes it shorter.
var usualLook, usualEnter = lookEvery.Load(), enterPause.Load()

func TestMain(m *testing.M) {
	os.Setenv("CHEPHERD_AGENTS_BESIDE", "1") // the agents of most tests have no container
	QuickForTests()
	os.Exit(m.Run())
}

// inItsOwnTime plays what a program has printed, with the usual waits: in there an hour takes no time.
func inItsOwnTime(t *testing.T, f func(*testing.T)) {
	t.Helper()
	look, enter := lookEvery.Load(), enterPause.Load()
	defer func() { lookEvery.Store(look); enterPause.Store(enter) }()
	lookEvery.Store(usualLook)
	enterPause.Store(usualEnter)
	synctest.Test(t, f)
}
