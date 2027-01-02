package drive

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/drive/drivetest"
)

// The test binary is also the carrier and the program: with testAs it runs as one of them.
const (
	testAs     = "DRIVE_TEST_AS"
	testWindow = "DRIVE_TEST_WINDOW" // of the carrier
	testAlone  = "DRIVE_TEST_ALONE"
	testApart  = "DRIVE_TEST_APART"
)

func TestMain(m *testing.M) {
	switch os.Getenv(testAs) {
	case "carrier":
		os.Exit(asCarrier())
	case "program":
		os.Exit(drivetest.Run())
	case "older": // the way in the terminal, which an older Agenity types into
		fmt.Println("the program in its terminal")
		_, _ = io.Copy(io.Discard, os.Stdin)
		os.Exit(0)
	case "rude": // it speaks no ACP
		fmt.Println("Welcome! What shall we build today?")
		time.Sleep(time.Hour)
	}
	tickEach, ownTurnStill, helloEach, overtakes = 20*time.Millisecond, 150*time.Millisecond, 100*time.Millisecond, 5*time.Millisecond
	os.Exit(m.Run())
}

func asCarrier() int {
	back := Plain(0)
	restartsMost, restartPause, helloEach = 1000, 5*time.Millisecond, 100*time.Millisecond
	if n, err := strconv.ParseInt(os.Getenv(testWindow), 10, 64); err == nil {
		windowSize = n
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	alone, _ := time.ParseDuration(os.Getenv(testAlone))
	c := &Carrier{Alone: alone, Apart: os.Getenv(testApart) != "", Dir: os.Args[1], Command: os.Args[2:], Env: os.Environ(), In: os.Stdin, Out: os.Stdout}
	for i, e := range c.Env {
		if strings.HasPrefix(e, testAs+"=carrier") {
			c.Env[i] = testAs + "=program"
			if os.Getenv("DRIVE_TEST_RUDE") != "" {
				c.Env[i] = testAs + "=rude"
			}
		}
	}
	c.Instead = func() error {
		back()
		for i, e := range c.Env {
			if strings.HasPrefix(e, testAs+"=") {
				c.Env[i] = testAs + "=older"
			}
		}
		return syscall.Exec(os.Args[2], os.Args[2:], c.Env)
	}
	code, err := c.Run(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
	}
	return code
}
