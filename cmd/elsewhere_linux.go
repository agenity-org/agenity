package cmd

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/sys/unix"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/webrtcrtc"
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
	g := &line.Guest{Door: door, Say: log.Printf}
	if hub, ok := strings.CutPrefix(door.To, "hub+"); ok {
		at := strings.LastIndex(hub, "/")
		g.Dial = overHub(hub[:max(at, 0)], hub[at+1:], door.As)
	}
	if err := g.Run(ctx); !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

// overHub finds the way to an Agenity that has no address of its own, as two of them find each
// other. The hub knows the agent as home~id.
func overHub(hub, home, id string) func(context.Context) (net.Conn, error) {
	me, client := home+"~"+id, &http.Client{Timeout: 30 * time.Second}
	signaler := webrtcrtc.NewHubSignaler(hub, me, client)
	return func(ctx context.Context) (net.Conn, error) {
		relay, err := webrtcrtc.FetchHubTURN(ctx, client, hub, me) // it is good for some minutes
		if err != nil {
			return nil, err
		}
		return webrtcrtc.DialStream(ctx, webrtcrtc.MergeTURN(webrtcrtc.Config{}, relay), signaler, webrtcrtc.HubPeerScheme+home)
	}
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
