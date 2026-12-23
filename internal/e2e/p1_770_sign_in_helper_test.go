package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// standInPodman keeps a list of its containers as podman does: `run` adds one
// and only `rm` takes it away.
const standInPodman = `#!/bin/bash
case "$1" in
  ps) ls "$LIST" ;;
  run)
    while [ $# -gt 0 ]; do [ "$1" = --name ] && touch "$LIST/$2"; shift; done
    exec sleep 60 ;;
  rm) rm -f "$LIST/${@: -1}" ;;
esac
`

// deafClaude does not end when its terminal goes away.
const deafClaude = `#!/bin/sh
trap "" HUP
echo $$ > "$LIST/pid"
while :; do sleep 1; done
`

// The helper of a sign-in is in no list of agents, so the daemon has to end it
// by itself when it stops (#770).
func TestSignInHelperGoesWithTheDaemon(t *testing.T) {
	if testing.Short() {
		t.Skip("skipping real-binary boot in -short mode")
	}
	gomod, err := exec.Command("go", "env", "GOMOD").Output()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "agenity")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = filepath.Dir(strings.TrimSpace(string(gomod)))
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	// setup returns a function that starts the daemon, always on the same state,
	// and the folder where the stand-in for `program` leaves its traces.
	setup := func(t *testing.T, program, script, bare string) (start func() (*exec.Cmd, string), list string) {
		path, home, state := t.TempDir(), t.TempDir(), newTestStateDir(t)
		list = t.TempDir()
		if err := os.WriteFile(filepath.Join(path, program), []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		return func() (*exec.Cmd, string) {
			addr := fmt.Sprintf("127.0.0.1:%d", freeTCPPort(t))
			log, err := os.Create(filepath.Join(t.TempDir(), "log"))
			if err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(bin, "run", "--headless", "--no-shepherd=true", "--state-dir", state,
				"--listen", addr, "--mcp-listen", fmt.Sprintf("127.0.0.1:%d", freeTCPPort(t)))
			cmd.Env = append(os.Environ(), "HOME="+home, "LIST="+list, "CHEPHERD_FORCE_BAREEXEC="+bare,
				"PATH="+path+string(os.PathListSeparator)+os.Getenv("PATH"))
			cmd.Stdout, cmd.Stderr = log, log
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				if b, _ := os.ReadFile(log.Name()); t.Failed() {
					t.Logf("log of the daemon:\n%s", b)
				}
			})
			if err := waitForHTTPOK(addr, "/healthz", 10*time.Second); err != nil {
				t.Fatal(err)
			}
			token, err := os.ReadFile(filepath.Join(state, "auth.printed"))
			if err != nil {
				t.Fatal(err)
			}
			return cmd, addr + " " + strings.TrimSpace(string(token))
		}, list
	}
	begin := func(t *testing.T, access string) {
		addr, token, _ := strings.Cut(access, " ")
		req, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/api/v1/claude-tokens/login-begin", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		var got struct{ Name string }
		if json.Unmarshal(body, &got) != nil || got.Name == "" {
			t.Fatalf("login-begin: %d %s", resp.StatusCode, body)
		}
	}
	count := func(list string) int { l, _ := os.ReadDir(list); return len(l) }
	started := func(t *testing.T, list string) {
		for end := time.Now().Add(10 * time.Second); count(list) == 0; time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the helper never started")
			}
		}
	}

	t.Run("its container, when the daemon is told to stop", func(t *testing.T) {
		start, list := setup(t, "podman", standInPodman, "")
		cmd, access := start()
		begin(t, access)
		started(t, list)
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
		if n := count(list); n != 0 {
			t.Errorf("%d containers left, want none", n)
		}
	})
	t.Run("its container, at the next start after the daemon was killed", func(t *testing.T) {
		start, list := setup(t, "podman", standInPodman, "")
		cmd, access := start()
		begin(t, access)
		started(t, list)
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if n := count(list); n != 1 {
			t.Fatalf("%d containers after the kill, want the one of the helper", n)
		}
		start()
		if n := count(list); n != 0 {
			t.Errorf("%d containers left after the next start, want none", n)
		}
	})
	t.Run("its process, without containers", func(t *testing.T) {
		if _, err := os.Stat("/usr/bin/claude"); err == nil {
			t.Skip("a real claude-code lies at /usr/bin/claude and would run in place of the script")
		}
		start, list := setup(t, "claude", deafClaude, "1")
		cmd, access := start()
		begin(t, access)
		started(t, list)
		var pid int
		for end := time.Now().Add(10 * time.Second); pid == 0 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			b, _ := os.ReadFile(filepath.Join(list, "pid"))
			pid, _ = strconv.Atoi(strings.TrimSpace(string(b)))
		}
		if pid == 0 {
			t.Fatal("the helper did not write its number")
		}
		_ = cmd.Process.Signal(syscall.SIGTERM)
		_ = cmd.Wait()
		if syscall.Kill(pid, 0) == nil {
			t.Error("the helper still runs")
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
	})
}
