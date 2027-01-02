package cmd

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var tryModelsWait time.Duration

var tryModelsCmd = &cobra.Command{
	Use:   "try-models <source>/<model>...",
	Short: "Say which of these models answer, each through an agent",
	Long: `Starts an Agenity of its own, with the sources and keys that this installation
brings, and in it one agent after the other, one for each model. It prints the
first answer of each, and never a key. The Agenity that runs already is not
touched, and all that this one made is gone at the end.

The agents run as all others do, each in a container of its own from podman or
Docker. Where neither is there, as in a container that is made for this alone and
holds the programs of the agents, AGENITY_AGENTS_BESIDE=1 lets them run there.

It ends with an error when a model does not answer.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, models []string) error {
		cmd.SilenceUsage = true
		program, err := os.Executable()
		if err != nil {
			return err
		}
		return tryModels(cmd.Context(), cmd.OutOrStdout(), program, models, tryModelsWait)
	},
}

func init() {
	rootCmd.AddCommand(tryModelsCmd)
	tryModelsCmd.Flags().DurationVar(&tryModelsWait, "wait", 100*time.Second, "how long each model has for its answer")
}

// tryModels starts the program as an Agenity in a folder of its own and asks each model there.
func tryModels(ctx context.Context, out io.Writer, program string, models []string, wait time.Duration) error {
	home, err := os.MkdirTemp("", "agenity-try-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(home)
	for _, part := range []string{"home", "state", "work"} {
		if err := os.Mkdir(filepath.Join(home, part), 0o700); err != nil {
			return err
		}
	}
	page, tools, err := twoFreeAddresses()
	if err != nil {
		return err
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var log bytes.Buffer // read only when the program has ended
	daemon := exec.CommandContext(ctx, program, "run", "--headless", "--listen", page, "--mcp-listen", tools,
		"--state-dir", filepath.Join(home, "state"), "--cwd", filepath.Join(home, "work"), "--itself=false")
	daemon.Env = append(os.Environ(), "HOME="+filepath.Join(home, "home"), "CHEPHERD_AUTH_MODE=none",
		"KUBERNETES_SERVICE_HOST=", "KUBERNETES_SERVICE_PORT=", "KUBERNETES_PORT=") // it is no workspace of a cluster
	daemon.Stdout, daemon.Stderr = &log, &log
	daemon.Cancel = func() error { return daemon.Process.Signal(os.Interrupt) }
	daemon.WaitDelay = 20 * time.Second
	if err := daemon.Start(); err != nil {
		return err
	}
	ended := make(chan struct{})
	go func() { defer close(ended); _ = daemon.Wait() }()

	api := "http://" + page
	if err = isUp(ctx, api, ended); err == nil {
		err = askModels(ctx, out, api, models, wait, time.Second)
	}
	stop()
	<-ended
	if err != nil {
		lines := strings.Split(strings.TrimSpace(log.String()), "\n")
		fmt.Fprintln(out, "---- the last lines of Agenity")
		for _, line := range lines[max(len(lines)-25, 0):] {
			fmt.Fprintln(out, line[:min(len(line), 240)])
		}
	}
	return err
}

func twoFreeAddresses() (one, other string, err error) {
	a, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", err
	}
	defer a.Close()
	b, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", "", err
	}
	defer b.Close()
	return a.Addr().String(), b.Addr().String(), nil
}

func isUp(ctx context.Context, api string, ended <-chan struct{}) error {
	for limit := time.Now().Add(time.Minute); ; {
		if ask(ctx, http.MethodGet, api+"/healthz", nil, nil) == nil {
			return nil
		}
		select {
		case <-ended:
			return errors.New("Agenity does not start")
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		if time.Now().After(limit) {
			return errors.New("Agenity does not answer after a minute")
		}
	}
}

// askModels starts an agent on each model, and prints the first that it says to the person. look is
// the time between two looks.
func askModels(ctx context.Context, out io.Writer, api string, models []string, wait, look time.Duration) error {
	bad := 0
	for i, model := range models {
		name, began := fmt.Sprintf("try-%d", i+1), time.Now()
		said, err := askModel(ctx, api, name, model, wait, look)
		if err != nil {
			bad++
			fmt.Fprintf(out, "NO   %s: %v\n", model, err)
		} else {
			fmt.Fprintf(out, "OK   %s after %.0f s: %s\n", model, time.Since(began).Seconds(), said)
		}
		_ = ask(ctx, http.MethodDelete, api+"/api/v1/sessions/"+name, nil, nil)
	}
	if bad > 0 {
		return fmt.Errorf("%d of %d models do not answer", bad, len(models))
	}
	return nil
}

func askModel(ctx context.Context, api, name, model string, wait, look time.Duration) (said string, err error) {
	if err := ask(ctx, http.MethodPost, api+"/api/v1/sessions", map[string]any{
		"name": name, "agent": "opencode", "team": name,
		"goal":       "This is only a check of the connection. Send the person one short message that begins with the word READY, and end. Plan nothing, start nobody, write no file.",
		"stat_sheet": map[string]any{"model_tier": model, "token_budget_usd": 0.3},
	}, nil); err != nil {
		return "", err
	}
	for limit := time.Now().Add(wait); time.Now().Before(limit); {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(look):
		}
		var chat struct {
			Messages []struct {
				ByPerson   bool `json:"by_person"`
				Body, Kind string
			}
		}
		if err := ask(ctx, http.MethodGet, api+"/api/v1/chats/"+name+"/messages", nil, &chat); err != nil {
			continue // it is looked at again until the time is up
		}
		for _, m := range chat.Messages {
			words, itself := strings.CutPrefix(strings.Join(strings.Fields(m.Body), " "), "[shift] ")
			if m.ByPerson || words == "" {
				continue
			}
			if itself || m.Kind == "shift" { // a word of Agenity, such as that the key is refused
				return "", errors.New(words)
			}
			r := []rune(words)
			return string(r[:min(len(r), 160)]), nil
		}
	}
	return "", fmt.Errorf("no answer in %.0f s", wait.Seconds())
}

// ask sends one request to an Agenity. An answer that is no success is an error with its words.
func ask(ctx context.Context, method, address string, body, answer any) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var b bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&b).Encode(body); err != nil {
			return err
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, address, &b)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	text, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode >= 300 {
		var no struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(text, &no)
		return errors.New(cmp.Or(no.Error, strings.TrimSpace(string(text[:min(len(text), 300)])), resp.Status))
	}
	if answer == nil {
		return nil
	}
	return json.Unmarshal(text, answer)
}
