package e2e

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A podman that says yes to everything. $QUESTION is what the container does in which
// start.sh asks the image; what touches Agenity itself is noted in $CALLS, and how it is
// started in $CALLS.start. $BACKEND is what makes podman's networks.
const podmanAsked = `#!/bin/bash
case "$1 $2" in
"--version ") echo "podman version 3.4.4";;
"container inspect") ! grep -qs stop "$CALLS";;
"ps -aq") grep -qs stop "$CALLS" || echo 0123456789ab;;
"port chepherd") printf '8080/tcp -> 127.0.0.1:8083\n9090/tcp -> 127.0.0.1:9090\n';;
"image exists") [ "$3" != "$MISSING" ];;
"info --format") echo "$BACKEND";;
"pull "*) echo "pull $2" >> "$CALLS"; [ "$MISSING" = elsewhere/agenity ];;
"build "*) echo build >> "$CALLS";;
"stop "* | "rm "*) echo stop >> "$CALLS";;
run*)
  if [[ " $* " == *" --name chepherd "* ]]; then echo start >> "$CALLS"; printf '%s\n' "$@" > "$CALLS.start"
    [ "$PWD" -ef "$CLONE" ] && [[ " $* " == *" $PWD/web/dist:/app/web/dist:ro "* ]] || exit 125
  else eval "$QUESTION"; fi;;
esac
`

// cloneWithDashboard is a folder with the scripts and a built dashboard, and nothing else.
func cloneWithDashboard(t *testing.T) string {
	t.Helper()
	clone := t.TempDir()
	for _, name := range []string{"scripts/start.sh", "scripts/stop.sh", "Dockerfile.agent", "web/dist/app/index.html"} {
		text, err := os.ReadFile(filepath.Join(repository(t), name))
		if err != nil && !strings.HasPrefix(name, "web/") {
			t.Fatal(err)
		}
		if err := errors.Join(os.MkdirAll(filepath.Dir(filepath.Join(clone, name)), 0o755), os.WriteFile(filepath.Join(clone, name), text, 0o755)); err != nil {
			t.Fatal(err)
		}
	}
	return clone
}

// startWithStandIns is start.sh of this clone, called by a relative path from another
// folder. The question may take this many seconds in place of 60. calls is the file $CALLS.
func startWithStandIns(t *testing.T, clone string, limit int, env ...string) (cmd *exec.Cmd, calls string) {
	t.Helper()
	timeout, err := exec.LookPath("timeout")
	if err != nil {
		t.Skip("no timeout here")
	}
	bin, elsewhere := t.TempDir(), t.TempDir()
	for name, text := range map[string]string{
		"podman": podmanAsked, "systemctl": "#!/bin/sh\n",
		"timeout": fmt.Sprintf("#!/bin/bash\n[ \"$1 $2 $3\" = '-k 5 60' ] || exit 99\nexec %s %d \"${@:4}\"\n", timeout, limit),
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	script, err := filepath.Rel(elsewhere, filepath.Join(clone, "scripts", "start.sh"))
	if err != nil {
		t.Fatal(err)
	}
	calls = filepath.Join(bin, "calls")
	cmd = exec.Command("bash", script)
	cmd.Dir = elsewhere
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "HOME="+t.TempDir(), "TMPDIR="+t.TempDir(), "CALLS="+calls, "CLONE="+clone,
		"MISSING=", "CHEPHERD_IMAGE=", "CHEPHERD_PORT=", "CHEPHERD_AGENT_IMAGE=", "CHEPHERD_SKIP_AGENT_IMAGE_CHECK=")
	cmd.Env = append(cmd.Env, env...)
	return cmd, calls
}

// Only this machine reaches the ports of Agenity, whatever makes podman's networks.
func TestStartOpensThePortsToThisMachineOnly(t *testing.T) {
	clone := cloneWithDashboard(t)
	for backend, own := range map[string]bool{"netavark": true, "something else": false} {
		cmd, calls := startWithStandIns(t, clone, 60, "QUESTION=:", "BACKEND="+backend)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%s: %v\n%s", backend, err, out)
		}
		b, err := os.ReadFile(calls + ".start")
		if err != nil {
			t.Fatal(err)
		}
		if args := string(b); strings.Contains(args, "--network\nchepherd-net\n") != own {
			t.Errorf("%s: another network than this test is about:\n%s", backend, args)
		}
		var ports []string
		for args := strings.Split(string(b), "\n"); len(args) > 1; args = args[1:] {
			if args[0] == "-p" || args[0] == "--publish" {
				ports = append(ports, args[1])
			}
		}
		if want := []string{"127.0.0.1:8083:8080", "127.0.0.1:9090:9090"}; !slices.Equal(ports, want) {
			t.Errorf("%s: it opens %q, want %q", backend, ports, want)
		}
	}
}

// Agenity does not start with a time that it cannot read, and its container goes with the
// reason. So start.sh looks at it before it stops the one that runs.
func TestStartLooksAtTheTimeOfATerminalFirst(t *testing.T) {
	clone := cloneWithDashboard(t)
	for after, good := range map[string]bool{
		"": true, "5m": true, "1h30m": true, "90s": true, "1s": true, "10m0s": true,
		"15": false, "0s": false, "0h0m": false, "-5m": false, "5 m": false, "m": false, "500ms": false, "never": false, "5m\n": false,
	} {
		cmd, calls := startWithStandIns(t, clone, 60, "QUESTION=:", "AGENITY_RECONNECT_AFTER="+after)
		out, _ := cmd.CombinedOutput()
		did, _ := os.ReadFile(calls)
		started, _ := os.ReadFile(calls + ".start")
		if good {
			passed := strings.Contains(string(started), "-e\nAGENITY_RECONNECT_AFTER="+after+"\n")
			if cmd.ProcessState.ExitCode() != 0 || len(started) == 0 || passed != (after != "") {
				t.Errorf("%q: exit %d, passed on: %v\n%s", after, cmd.ProcessState.ExitCode(), passed, out)
			}
			if d, err := time.ParseDuration(after); after != "" && (err != nil || d < time.Second) {
				t.Errorf("%q is let through, and Agenity refuses it", after)
			}
			continue
		}
		if cmd.ProcessState.ExitCode() != 1 || len(did) != 0 || !strings.Contains(string(out), "AGENITY_RECONNECT_AFTER is "+after+".") || !strings.Contains(string(out), "An Agenity that is running was not touched.") {
			t.Errorf("%q: exit %d, it did %q\n%s", after, cmd.ProcessState.ExitCode(), did, out)
		}
	}
}

// Ctrl-C during the question ends start.sh at once, and the question too.
func TestStartEndsAtCtrlC(t *testing.T) {
	if signal.Ignored(syscall.SIGINT) {
		t.Skip("whoever started this test ignores Ctrl-C, and so do its children")
	}
	const limit = 60
	cmd, calls := startWithStandIns(t, cloneWithDashboard(t), limit, `QUESTION=echo $$ > "$CALLS"; sleep 60; echo late >> "$CALLS"`)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} // so that it alone gets the signal, as from a terminal
	began := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	question := 0
	for question == 0 && time.Since(began) < limit/2*time.Second {
		time.Sleep(10 * time.Millisecond)
		b, _ := os.ReadFile(calls)
		question, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	if question == 0 {
		t.Error("it asks nothing")
	}
	pressed := time.Now()
	_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGINT)
	_ = cmd.Wait()
	if code, took := cmd.ProcessState.ExitCode(), time.Since(pressed); code != 130 || took > limit/2*time.Second {
		t.Errorf("exit %d after %s, want 130 at once", code, took)
	}
	for question != 0 && syscall.Kill(question, 0) == nil {
		if time.Since(pressed) > limit/2*time.Second {
			t.Fatal("the question goes on")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if b, _ := os.ReadFile(calls); strings.TrimSpace(string(b)) != strconv.Itoa(question) {
		t.Errorf("something was built, stopped or started: %q", b)
	}
	for _, v := range cmd.Env {
		if dir, ok := strings.CutPrefix(v, "TMPDIR="); ok && dir != os.Getenv("TMPDIR") {
			if left, _ := os.ReadDir(dir); len(left) != 0 {
				t.Errorf("it left %v", left)
			}
		}
	}
}

// scripts/start.sh asks the image before it builds, stops or starts anything. An Agenity
// that runs goes on when the new image does not work here, whatever the reason is.
func TestStartAsksTheImageFirst(t *testing.T) {
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	_, taken, _ := net.SplitHostPort(other.Addr().String())
	const image, agents = "chepherd:latest", "chepherd-agent:latest"
	for _, c := range []struct {
		name, image, missing, question string
		port                           string
		calls                          string
		says                           []string
	}{
		{"it works", image, "", "echo 'Server: 4.9.3'", "", "stop start ", nil},
		{"it works, no agent image yet", image, agents, "true", "", "build stop start ", nil},
		{"an image from elsewhere, not here yet", "elsewhere/agenity", "elsewhere/agenity", "true", "", "pull elsewhere/agenity stop start ", nil},
		{"no dashboard", image, "web", "true", "", "", []string{"the dashboard is not built", "npm run build"}},
		{"another program has the port", image, agents, "true", taken, "", []string{"another program has port " + taken}},
		{"no number for the port", image, agents, "true", "dashboard", "", []string{"CHEPHERD_PORT is dashboard"}},
		{"a number too high for a port", image, agents, "true", "80830", "", []string{"CHEPHERD_PORT is 80830"}},
		{"the port of the tools", image, agents, "true", "9090", "", []string{"CHEPHERD_PORT is 9090"}},
		{"podman is too old", image, agents, "echo 'Error: server API version is too old. Client \"4.0.0\" server \"3.4.4\"' >&2; exit 125", "", "",
			[]string{"needs podman 4.0 or newer", "podman version 3.4.4", "agenity run --listen 127.0.0.1:8083 --state-dir ~/.local/state/chepherd --cwd ~/repos"}},
		{"the processor is too old", image, agents, "echo 'Fatal glibc error: CPU does not support x86-64-v2' >&2; exit 127", "", "",
			[]string{"does not work on this machine (exit 127)", "CPU does not support x86-64-v2"}},
		{"no answer", image, agents, "sleep 60", "", "", []string{"no answer within 60 seconds"}},
		{"no such image", image, image, "true", "", "pull chepherd:latest ", []string{"there is no image chepherd:latest"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			clone := cloneWithDashboard(t)
			if c.missing == "web" {
				if err := os.RemoveAll(filepath.Join(clone, "web")); err != nil {
					t.Fatal(err)
				}
			}
			cmd, calls := startWithStandIns(t, clone, 1, "QUESTION="+c.question, "MISSING="+c.missing, "CHEPHERD_IMAGE="+c.image, "CHEPHERD_PORT="+c.port)
			out, _ := cmd.CombinedOutput()
			want := 0
			if c.says != nil {
				want, c.says = 1, append(c.says, "An Agenity that is running was not touched.")
			}
			if code := cmd.ProcessState.ExitCode(); code != want {
				t.Errorf("exit %d, want %d", code, want)
			}
			for _, s := range c.says {
				if !strings.Contains(string(out), s) {
					t.Errorf("it does not say %q", s)
				}
			}
			b, _ := os.ReadFile(calls)
			got := strings.ReplaceAll(strings.ReplaceAll(string(b), "\n", " "), "stop stop ", "stop ")
			if got != c.calls {
				t.Errorf("it did %q, want %q", got, c.calls)
			}
			if t.Failed() {
				t.Logf("it said:\n%s", out)
			}
		})
	}
}
