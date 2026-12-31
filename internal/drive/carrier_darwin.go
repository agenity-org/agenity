package drive

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// withParent puts the program into a group of its own, which can be ended as a whole. When the
// carrier is killed, the program sees the end of its input, and ends by itself.
func withParent() *syscall.SysProcAttr { return &syscall.SysProcAttr{Setpgid: true} }

const (
	readTerm = unix.TIOCGETA
	setTerm  = unix.TIOCSETA
)
