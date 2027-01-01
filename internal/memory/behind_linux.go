package memory

import (
	"runtime"

	"golang.org/x/sys/unix"
)

// behindAgents lets the thread of this goroutine take only what no other program wants. The thread ends with the goroutine,
// because nobody unlocks it, so nothing else ever runs on it.
func behindAgents() {
	runtime.LockOSThread()
	_ = unix.Setpriority(unix.PRIO_PROCESS, 0, 19) // on Linux that is the thread and not the process
}
