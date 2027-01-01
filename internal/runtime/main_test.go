package runtime

import (
	"os"
	"testing"
	"testing/synctest"
)

// What a person of the product waits, before TestMain makes it shorter.
var usualLook, usualEnter = lookEvery, enterPause

func TestMain(m *testing.M) {
	QuickForTests()
	os.Exit(m.Run())
}

// inItsOwnTime plays what a program has printed, with the usual waits: in there an hour takes no time.
func inItsOwnTime(t *testing.T, f func(*testing.T)) {
	t.Helper()
	look, enter := lookEvery, enterPause
	defer func() { lookEvery, enterPause = look, enter }()
	lookEvery, enterPause = usualLook, usualEnter
	synctest.Test(t, f)
}
