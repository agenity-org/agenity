package drive

import (
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"time"
)

// Brings is the conversation that a program is to go on with and may not have: its home can be a new
// one. Agenity keeps a copy, and the program takes it with commands of its own (docs/adr/0063).
type Brings struct {
	From string     `json:"from"` // the address of the copy, for whoever has the credential of this agent
	With [][]string `json:"with"` // the commands, one after the other. Only the last one has to work. TheCopy is where the copy lies then
}

// TheCopy stands in a command of Brings.
const TheCopy = "{copy}"

// Tests change them.
var (
	bringsWithin = 45 * time.Second // for all of it. A driver waits for callPatience until somebody hears what it says
	mostBrought  = int64(256 << 20)
)

// gives fetches the copy and lets the program take it. No copy is no fault: the program has the conversation itself, or there is none.
func (b *Brings) gives(ctx context.Context, dir string, env []string) error {
	ctx, cancel := context.WithTimeout(ctx, bringsWithin)
	defer cancel()
	at, err := b.fetches(ctx, dir, tokenIn(env))
	if err != nil {
		return fmt.Errorf("the copy of its conversation did not come: %w", err)
	} else if at == "" {
		return nil
	}
	defer os.Remove(at)
	var last error
	for _, command := range b.With {
		command = slices.Clone(command)
		for i := range command {
			command[i] = strings.ReplaceAll(command[i], TheCopy, at)
		}
		last = runs(ctx, command, env)
	}
	if last != nil {
		return fmt.Errorf("it did not take the copy of its conversation: %w", last)
	}
	return nil
}

// tokenIn is the credential of the agent, which its tools have too.
func tokenIn(env []string) (token string) {
	for _, kv := range env {
		if v, is := strings.CutPrefix(kv, "CHEPHERD_TOKEN="); is {
			token = v
		}
	}
	return token
}

// fetches writes the copy into a file of its own. at is "" when there is none. Agenity can be on its way back.
func (b *Brings) fetches(ctx context.Context, dir, token string) (at string, err error) {
	for {
		again := false
		if at, again, err = b.fetchesOnce(ctx, dir, token); !again {
			return at, err
		}
		select {
		case <-ctx.Done():
			return "", err
		case <-time.After(time.Second):
		}
	}
}

func (b *Brings) fetchesOnce(ctx context.Context, dir, token string) (at string, again bool, err error) {
	ask, err := http.NewRequestWithContext(ctx, http.MethodGet, b.From, nil)
	if err != nil {
		return "", false, err
	}
	ask.Header.Set("Authorization", "Bearer "+token)
	way := &http.Transport{DisableCompression: true} // Agenity is beside us, or at the end of our line: no proxy knows it
	defer way.CloseIdleConnections()
	answer, err := (&http.Client{Transport: way}).Do(ask)
	if err != nil {
		return "", true, err
	}
	defer answer.Body.Close()
	switch {
	case answer.StatusCode == http.StatusNotFound:
		return "", false, nil
	case answer.StatusCode != http.StatusOK:
		return "", true, fmt.Errorf("Agenity answered %s", answer.Status)
	}
	f, err := os.CreateTemp(dir, "brought-*.json")
	if err != nil {
		return "", false, err
	}
	plain, err := gzip.NewReader(answer.Body)
	if err == nil {
		var n int64
		if n, err = io.Copy(f, io.LimitReader(plain, mostBrought)); err == nil && n == mostBrought {
			err = errors.New("it is too long")
		}
	}
	if err = errors.Join(err, f.Close()); err != nil { // the line was cut in the middle of it
		_ = os.Remove(f.Name())
		return "", true, err
	}
	return f.Name(), false, nil
}

// runs is one of the commands. It ends with the carrier.
func runs(ctx context.Context, command, env []string) error {
	runtime.LockOSThread() // see withParent
	defer runtime.UnlockOSThread()
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env, cmd.SysProcAttr, cmd.WaitDelay = env, withParent(), 2*time.Second
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	said, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("%w: %s", err, shorten(strings.TrimSpace(clean(string(said))), 600))
	}
	return nil
}
