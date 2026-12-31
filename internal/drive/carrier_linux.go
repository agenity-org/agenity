package drive

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// withParent puts the program into a group of its own, which can be ended as a whole, and ends it
// when the carrier is killed.
func withParent() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true, Pdeathsig: syscall.SIGKILL}
}

const (
	readTerm = unix.TCGETS
	setTerm  = unix.TCSETS
)
