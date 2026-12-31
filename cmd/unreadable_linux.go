package cmd

import "golang.org/x/sys/unix"

// unreadable keeps the memory, the environment and the open files of this process from all others of the same user, and lets the
// kernel write no core dump of it: where agents have no container of their own, they run as that user, and in the memory lie the
// keys of all Git accounts and the logins of all projects. A program that this one starts has it no more.
// The files in the state folder stay as readable as they were, see docs/adr/0053, point 5.
func unreadable() error { return unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0) }
