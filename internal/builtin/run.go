package builtin

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
)

// Command is a program of a tool that runs beside the agents. It starts processes of its own, and they end with it.
func Command(ctx context.Context, program string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Env = environment()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	return cmd
}

// environment is that of Agenity. Where no agent runs beside it Python loads only the modules of the image, and none out of the home or the
// folder in which it starts: an agent that ran here before could have written them.
func environment() []string {
	if !apart.Anew() {
		return os.Environ()
	}
	return append(os.Environ(), "PYTHONNOUSERSITE=1", "PYTHONSAFEPATH=1")
}

// Run is cmd.Run for a Command, which goes before the agents when the memory is full. nice is how far it stands behind them for the rest.
func Run(cmd *exec.Cmd, nice int) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	if nice > 0 {
		const group = 1 // PRIO_PGRP
		_ = syscall.Setpriority(group, cmd.Process.Pid, nice)
	}
	_ = os.WriteFile(fmt.Sprintf("/proc/%d/oom_score_adj", cmd.Process.Pid), []byte("1000"), 0o600)
	err := cmd.Wait()
	_ = cmd.Cancel() // also when the program itself was killed
	return err
}
