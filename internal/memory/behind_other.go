//go:build !linux

package memory

import (
	"runtime"

	"golang.org/x/sys/unix"
)

// behindAgents lets the thread of this goroutine take only what no other program wants. The thread ends with the goroutine,
// because nobody unlocks it, so nothing else ever runs on it.
func behindAgents() {
	runtime.LockOSThread()
	const thread, background = 3, 0x1000 // of macOS: PRIO_DARWIN_THREAD, PRIO_DARWIN_BG
	_ = unix.Setpriority(thread, 0, background)
}
