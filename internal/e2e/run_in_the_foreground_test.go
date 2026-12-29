package e2e

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

// onTerminal starts the program as a person does, and returns their keys. What the
// person sees goes into its log.
func (d *startedDaemon) onTerminal() (keys *os.File) {
	d.t.Helper()
	seen, err := os.Create(d.log)
	if err != nil {
		d.t.Fatal(err)
	}
	terminal, err := pty.StartWithSize(d.cmd, &pty.Winsize{Rows: 30, Cols: 120})
	if err != nil {
		d.t.Fatal(err)
	}
	// Not blocking, or it stays open for as long as somebody waits for output.
	fd, err := syscall.Dup(int(terminal.Fd()))
	if err != nil {
		d.t.Fatal(err)
	}
	syscall.CloseOnExec(fd)
	_ = terminal.Close()
	if err := syscall.SetNonblock(fd, true); err != nil {
		d.t.Fatal(err)
	}
	keys = os.NewFile(uintptr(fd), "the terminal")
	d.t.Cleanup(func() { _, _ = keys.Close(), seen.Close() })
	d.started()
	go func() { _, _ = io.Copy(seen, keys) }()
	return keys
}

// intoAPipe starts the program as in `agenity run | tee log`, and returns the end from
// which the other program reads.
func (d *startedDaemon) intoAPipe() (reads *os.File) {
	d.t.Helper()
	seen, err := os.Create(d.log)
	if err != nil {
		d.t.Fatal(err)
	}
	reads, writes, err := os.Pipe()
	if err != nil {
		d.t.Fatal(err)
	}
	d.cmd.Stdout, d.cmd.Stderr = writes, writes
	err = d.cmd.Start()
	_ = writes.Close()
	if err != nil {
		d.t.Fatal(err)
	}
	d.t.Cleanup(func() { _, _ = reads.Close(), seen.Close() })
	d.started()
	go func() { _, _ = io.Copy(seen, reads) }()
	return reads
}

// shows waits until want is on the terminal.
func (d *startedDaemon) shows(want string) {
	d.t.Helper()
	for end := time.Now().Add(20 * time.Second); !strings.Contains(d.output(), want); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			d.t.Fatalf("no %q after 20 seconds, only %q", want, d.output())
		}
	}
}

// saysWhoIsSignedIn begins a script in place of claude-code: Agenity asks it before a start.
const saysWhoIsSignedIn = "#!/bin/sh\n[ \"$1\" = --version ] && { echo '2.1.357 (Claude Code)'; exit 0; }\n[ \"$1 $2\" = 'auth status' ] && { echo '{\"loggedIn\": true}'; exit 0; }\n"

// inPlaceOfClaude makes dir a home with a sign-in, and gives the settings for a
// daemon that starts this script there in place of claude-code.
func inPlaceOfClaude(t *testing.T, dir, script string) (env []string) {
	t.Helper()
	agent, agents, signIn := filepath.Join(dir, "agent"), filepath.Join(dir, "agents.json"), filepath.Join(dir, ".claude/.credentials.json")
	rows, _ := json.Marshal([]map[string]string{{"slug": "claude-code", "binary": agent}})
	mkdir(t, filepath.Dir(signIn))
	for file, content := range map[string]string{
		agent:  saysWhoIsSignedIn + script,
		agents: string(rows),
		signIn: "made-up",
	} {
		if err := os.WriteFile(file, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"HOME=" + dir, "CHEPHERD_AGENTS_PATH=" + agents}
}

// The person reads it before the first agent has the address, and reads no address:
// that can have a password in it.
func TestTheStartSaysWhereTheSignInGoes(t *testing.T) {
	env := inPlaceOfClaude(t, t.TempDir(), "echo 'bypass permissions on'\nexec sleep 600\n")
	d := newDaemon(t, buildDaemon(t), t.TempDir(), append(env, "ANTHROPIC_BASE_URL=http://ann:secret@gateway.example", "ANTHROPIC_AUTH_TOKEN=", "ANTHROPIC_API_KEY="),
		"--no-shepherd=false", "--cwd", t.TempDir())
	d.start()
	d.shows("Default shepherd spawned")
	out := d.output()
	says, starts := strings.Index(out, "note: Claude Code agents send your sign-in for Claude to the server in ANTHROPIC_BASE_URL"), strings.Index(out, "shepherd: spawner.Spawn")
	if says < 0 || starts < says || strings.Contains(out, "secret@") {
		t.Errorf("it says it at %d, and starts the first agent at %d:\n%s", says, starts, out)
	}
}

func TestARunEndsWithItsAgents(t *testing.T) {
	bin, dir := buildDaemon(t), t.TempDir()
	// It outlives its terminal, so only whoever stops it ends it.
	env := inPlaceOfClaude(t, dir, "trap '' HUP\necho $$ > \""+dir+"/pid\"\necho 'bypass permissions on'\nexec sleep 600\n")
	for name, c := range map[string]struct {
		start func(d *startedDaemon) (other *os.File) // the other end of its output
		end   func(d *startedDaemon, other *os.File)
		code  int
	}{
		"Ctrl-C":                 {(*startedDaemon).onTerminal, func(_ *startedDaemon, keys *os.File) { _, _ = keys.WriteString("\x03") }, 0},
		"SIGINT":                 {(*startedDaemon).onTerminal, func(d *startedDaemon, _ *os.File) { _ = d.cmd.Process.Signal(syscall.SIGINT) }, 0},
		"SIGTERM":                {(*startedDaemon).onTerminal, func(d *startedDaemon, _ *os.File) { _ = d.cmd.Process.Signal(syscall.SIGTERM) }, 0},
		"the terminal is closed": {(*startedDaemon).onTerminal, func(_ *startedDaemon, keys *os.File) { _ = keys.Close() }, 0},
		// Ctrl-C reaches both programs of `agenity run | tee log`, and tee ends first.
		"Ctrl-C, nobody reads": {(*startedDaemon).intoAPipe, func(d *startedDaemon, reads *os.File) {
			_ = reads.Close()
			_ = d.cmd.Process.Signal(syscall.SIGINT)
		}, 0},
		// As after the end of `ssh machine agenity run`. It notices at its next line.
		"nobody reads": {(*startedDaemon).intoAPipe, func(_ *startedDaemon, reads *os.File) { _ = reads.Close() }, 1},
	} {
		t.Run(name, func(t *testing.T) {
			state := t.TempDir()
			d := newDaemon(t, bin, state, env)
			other := c.start(d)
			d.shows("Press Ctrl-C to stop")
			file := regexp.MustCompile(`Sign-in token: in the file (\S+)`).FindStringSubmatch(d.output())
			if file == nil {
				t.Fatalf("it does not say where the token is: %s", d.output())
			}
			token, err := os.ReadFile(file[1])
			if err != nil {
				t.Fatal(err)
			}
			var pids []int
			for _, name := range []string{"ada", "ben", "removed"} {
				if code := d.ask(http.MethodPost, "http://"+d.http+"/api/v1/sessions", `{"name":"`+name+`","agent":"claude-code"}`, string(token)); code/100 != 2 {
					t.Fatalf("the start of an agent answers %d: %s", code, d.output())
				}
				pid := pidIn(t, filepath.Join(dir, "pid"))
				if err := syscall.Kill(pid, 0); err != nil {
					t.Fatalf("the agent does not run: %v", err)
				}
				t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
				pids = append(pids, pid)
			}
			if code := d.ask(http.MethodDelete, "http://"+d.http+"/api/v1/sessions/removed", "", string(token)); code != http.StatusOK {
				t.Fatalf("the stop of an agent answers %d: %s", code, d.output())
			}

			start := time.Now()
			c.end(d, other)
			select {
			case <-d.ended:
			case <-time.After(50 * time.Second):
				t.Fatal("it still runs after 50 seconds")
			}
			t.Logf("it ended after %v", time.Since(start).Round(time.Millisecond))
			if code := d.cmd.ProcessState.ExitCode(); code != c.code {
				t.Errorf("exit code %d, not %d", code, c.code)
			}
			for n, pid := range pids {
				if err := syscall.Kill(pid, 0); !errors.Is(err, syscall.ESRCH) {
					t.Errorf("agent %d of %d still runs: %v", n+1, len(pids), err)
				}
			}
			// The next start knows which ones ran, and which one a person removed.
			next := newDaemon(t, bin, state, env, "--agents-come-back=false")
			next.start()
			next.serves(next.http, "/healthz")
			for name, want := range map[string]int{"ada": http.StatusGone, "ben": http.StatusGone, "removed": http.StatusNotFound} {
				if code := next.ask(http.MethodGet, "http://"+next.http+"/api/v1/sessions/"+name, "", string(token)); code != want {
					t.Errorf("the next start answers %d about %s, want %d", code, name, want)
				}
			}
		})
	}
}

// chepherd-start and many scripts start it like this.
func TestUnderNohupItOutlivesItsTerminal(t *testing.T) {
	nohup, err := exec.LookPath("nohup")
	if err != nil {
		t.Skip("no nohup here")
	}
	d := newDaemon(t, buildDaemon(t), t.TempDir(), nil)
	d.cmd.Path, d.cmd.Args = nohup, append([]string{"nohup"}, d.cmd.Args...)
	d.start()
	d.shows("Press Ctrl-C to stop")
	_ = d.cmd.Process.Signal(syscall.SIGHUP)
	select {
	case <-d.ended:
		t.Errorf("it ended with its terminal: %s", d.output())
	case <-time.After(time.Second):
	}
}

// pidIn waits for the process number in the file, and takes the file away.
func pidIn(t *testing.T, file string) int {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		text, _ := os.ReadFile(file)
		if pid, err := strconv.Atoi(strings.TrimSpace(string(text))); err == nil {
			_ = os.Remove(file)
			return pid
		}
	}
	t.Fatalf("nobody has written %s", file)
	return 0
}

func TestTheStartNamesTheDashboardOnlyWhenItIsThere(t *testing.T) {
	const token = "the-token-of-the-start-before"
	bin, web, state := buildDaemon(t), t.TempDir(), t.TempDir()
	mkdir(t, filepath.Join(web, "app"))
	if err := os.WriteFile(filepath.Join(web, "app/index.html"), []byte("<title>the dashboard</title>"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"auth.printed", "auth.renewed"} {
		if err := os.WriteFile(filepath.Join(state, name), []byte(token), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	dashboard := regexp.MustCompile(`http://\S+/app/`)

	with := newDaemon(t, bin, state, nil, "--web-dir", web)
	with.onTerminal()
	with.shows("Press Ctrl-C to stop")
	address := dashboard.FindString(with.output())
	if address == "" {
		t.Fatalf("it does not name the dashboard: %s", with.output())
	}
	if code := with.ask(http.MethodGet, address, "", ""); code != http.StatusOK {
		t.Errorf("%s answers %d", address, code)
	}
	if strings.Contains(with.output(), token) {
		t.Errorf("the token itself is on the terminal: %s", with.output())
	}
	with.stop()

	without := newDaemon(t, bin, state, nil)
	without.onTerminal()
	without.shows("Press Ctrl-C to stop")
	if address := dashboard.FindString(without.output()); address != "" || !strings.Contains(without.output(), "npm run build") {
		t.Errorf("it names %q, or does not say how to get the dashboard: %s", address, without.output())
	}
}
