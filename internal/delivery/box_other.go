//go:build !linux

package delivery

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
)

// WallsHere: nothing here keeps files from a program of the same user. Its home and its environment
// are its own all the same.
func WallsHere() Walls { return Walls{} }

// freeOn is known on Linux alone.
func freeOn(string) (int64, error) { return 0, errors.New("nobody says it here") }

// ServeBox is BoxCommand: it runs the program, and ends all of its group with it.
func ServeBox(args []string, in io.Reader, _, says io.Writer) int {
	code, err := 0, errors.New("this is for a container, and those have Linux")
	if len(args) == 0 {
		code, err = outside(in)
	}
	if err != nil {
		_ = json.NewEncoder(says).Encode(ending{Fault: err.Error()})
		return errNoBox
	}
	return code
}

func outside(in io.Reader) (int, error) {
	from := bufio.NewReader(in)
	text, err := from.ReadBytes('\n')
	if err != nil {
		return 0, err
	}
	var spec Spec
	if err := json.Unmarshal(text, &spec); err != nil {
		return 0, err
	}
	if spec.Must {
		return 0, ErrNoWalls
	}
	if len(spec.Run) == 0 {
		return 0, errors.New("nothing to run")
	}
	cmd := exec.Command(spec.Run[0], spec.Run[1:]...)
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = spec.Dir, spec.Env, os.Stdout, os.Stdout
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	_ = syscall.Setpriority(syscall.PRIO_PGRP, cmd.Process.Pid, 19) // the agents go first
	end := func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	go func() {
		_, _ = io.Copy(io.Discard, from) // until Agenity ends it, or has ended
		end()
	}()
	err = cmd.Wait()
	end()
	var ended *exec.ExitError
	if errors.As(err, &ended) {
		if by := ended.Sys().(syscall.WaitStatus); by.Signaled() {
			return 128 + int(by.Signal()), nil
		}
		return ended.ExitCode(), nil
	}
	return 0, err
}
