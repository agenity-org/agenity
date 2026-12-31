//go:build !linux

package delivery

import (
	"io"
	"syscall"
)

// WithScreen has no display for anybody here: a window of a browser opens on the one of the person.
func WithScreen(_, program string, args, env []string, _ io.Writer) (code int, err error) {
	return 0, syscall.Exec(program, args, env)
}
