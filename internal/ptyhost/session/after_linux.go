package session

import (
	"runtime"

	"golang.org/x/sys/unix"
)

// after runs start so that a program it starts, and all that this one starts, comes after this
// process when they want the processor at the same moment: by steps of nice(2).
//
// On Linux a thread has its own priority, and a program begins with that of the thread that
// started it. Nobody without rights gets a priority back. So the thread is not given back to Go
// either: it ends with this goroutine.
//
// Where the kernel shares the processor by session (sched_autogroup, only outside of containers),
// each terminal has its part anyway, and the steps count inside of it.
func after(steps int, start func() error) error {
	done := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		if unix.Gettid() == unix.Getpid() { // the first thread cannot end, and tools show its priority as that of all
			done <- after(steps, start) // this one is held meanwhile, so it gets another
			runtime.UnlockOSThread()
			return
		}
		// The call gives 20 less the priority. A kernel that refuses starts it as before.
		if now, err := unix.Getpriority(unix.PRIO_PROCESS, 0); err == nil {
			_ = unix.Setpriority(unix.PRIO_PROCESS, 0, min(20-now+steps, 19))
		}
		done <- start()
	}()
	return <-done
}
