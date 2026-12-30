package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	"github.com/agenity-org/agenity/internal/line"
)

var elsewhereCmd = &cobra.Command{
	Use:    "elsewhere",
	Short:  "The role of a container that Agenity started on another computer: it calls home and runs the agent",
	Hidden: true,
	Args:   cobra.NoArgs,
	RunE:   func(*cobra.Command, []string) error { return elsewhere() },
}

func init() { rootCmd.AddCommand(elsewhereCmd) }

func elsewhere() error {
	// The agent runs as the same user. From here on it cannot read what this process was
	// started with, nor its memory.
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		return fmt.Errorf("this container cannot keep its key to itself: %w", err)
	}
	if os.Getpid() == 1 {
		return asInit()
	}
	door, err := line.TakeDoor()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer stop()
	g, err := guestOf(door, nil)
	if err != nil {
		return err
	}
	if err := g.Run(ctx); !errors.Is(err, context.Canceled) {
		// The last line of a container that ended is what its place knows of it, and a person reads it.
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return nil
}

// asInit is what the first process of a container does: it starts the real one, passes signals
// on, and takes away what the agent's programs leave behind when their parent has ended.
func asInit() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	signals := make(chan os.Signal, 8)
	signal.Notify(signals, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	real := exec.Command(self, os.Args[1:]...)
	real.Stdin, real.Stdout, real.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := real.Start(); err != nil {
		return err
	}
	go func() {
		for s := range signals {
			_ = real.Process.Signal(s)
		}
	}()
	for {
		var how syscall.WaitStatus
		switch pid, err := syscall.Wait4(-1, &how, 0, nil); {
		case errors.Is(err, syscall.EINTR):
		case err != nil:
			return err
		case pid == real.Process.Pid && how.Exited():
			os.Exit(how.ExitStatus())
		case pid == real.Process.Pid:
			os.Exit(128 + int(how.Signal()))
		}
	}
}
