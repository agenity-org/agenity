package delivery

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
)

// WithScreen runs a program with a display that nobody sees, for as long as it runs, when it has none and Xvfb is
// installed. self is how this program is called. In every other case the program takes the place of this one.
func WithScreen(self string, program string, args, env []string, log io.Writer) (code int, err error) {
	instead := func() (int, error) { return 0, syscall.Exec(program, args, env) }
	if valueOf(env, "DISPLAY")+valueOf(env, "WAYLAND_DISPLAY") != "" {
		return instead()
	}
	if _, err := os.Stat(screenProgram); err != nil {
		return instead()
	}
	s, err := opensScreen(self, Spec{Env: env})
	if err != nil {
		_, _ = fmt.Fprintf(log, "[there is no display: %v]\n", err)
		return instead()
	}
	defer s.close()
	cmd := exec.Command(program, args[1:]...)
	cmd.Env = withValue(withValue(env, "DISPLAY", s.name), "XAUTHORITY", s.key)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL} // it ends with this one, as if it had its place
	runtime.LockOSThread()                                             // for that the thread that starts it has to stay
	defer runtime.UnlockOSThread()
	told := make(chan os.Signal, 4)
	signal.Notify(told, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP)
	defer signal.Stop(told)
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	go func() {
		for is := range told {
			if is == syscall.SIGTERM || is == syscall.SIGHUP { // the keys of a terminal reach it without us
				_ = cmd.Process.Signal(is)
			}
		}
	}()
	err = cmd.Wait()
	var ended *exec.ExitError
	if errors.As(err, &ended) {
		if by := ended.Sys().(syscall.WaitStatus); by.Signaled() {
			return 128 + int(by.Signal()), nil
		}
		return ended.ExitCode(), nil
	}
	return 0, err
}
