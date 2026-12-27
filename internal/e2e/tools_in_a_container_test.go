package e2e

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// docker without containers: it runs the command of an agent on this machine, with the
// folder that is mounted at /run/agenity in its place. $OUT gets the command line.
const dockerStandIn = `#!/bin/bash
case "$1" in
run) ;;
info) uname -r; exit 0;;
inspect) echo running; exit 0;;
stop) sleep 5.5; exit 0;; # an agent that ignores the signal, and what docker needs itself
rm) echo "$*" >> "$OUT.removed"; exit 0;;
*) echo Linux; exit 0;;
esac
echo "$*" >> "$OUT"; shift
while [[ "$1" == -* ]]; do
  case "$1" in
  -v) [[ "$2" == *:/run/agenity:ro ]] && tools=${2%:/run/agenity:ro}; shift 2;;
  -e|--name|--network|--workdir|--user|--security-opt) shift 2;;
  --entrypoint) program=$2; shift 2;;
  *) shift;;
  esac
done
shift
exec $program "${@/#\/run\/agenity/$tools}"
`

// The program as a person starts it, with docker on the machine: an agent gets no network
// of the machine, and the command in its settings finds the tools on 127.0.0.1 there. Here
// both have one 127.0.0.1, so the tool server listens on another address.
func TestAnAgentInAContainerFindsTheTools(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("elsewhere containers run in a virtual machine")
	}
	bin, tools := buildDaemon(t), t.TempDir()
	// A short one: here the socket is reached through its real path, which may have 107
	// characters. In a container that is short.
	state, err := os.MkdirTemp("", "s")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(state) })
	state, _ = filepath.EvalSymlinks(state)
	if err := os.WriteFile(filepath.Join(tools, "docker"), []byte(dockerStandIn), 0o755); err != nil {
		t.Fatal(err)
	}
	// podman is there too, without the agent image.
	if err := os.WriteFile(filepath.Join(tools, "podman"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = exec.Command("pkill", "-f", bin+" with-tools-port").Run() }) // it ends with the container
	port, ran := freeTCPPort(t), filepath.Join(tools, "ran")
	d := startDaemon(t, bin, state, []string{
		"CHEPHERD_FORCE_BAREEXEC=", "OUT=" + ran, "PATH=" + tools + string(os.PathListSeparator) + os.Getenv("PATH"),
	}, "--mcp-listen", fmt.Sprintf("127.0.0.2:%d", port))
	d.serves(d.http, "/healthz")
	b, err := os.ReadFile(filepath.Join(state, "auth.printed"))
	if err != nil {
		t.Fatal(err)
	}
	token := strings.TrimSpace(string(b))

	work := t.TempDir()
	req, _ := http.NewRequest(http.MethodPost, "http://"+d.http+"/api/v1/sessions", strings.NewReader(fmt.Sprintf(`{"name":"ann","agent":"sovereign-shell","cwd":%q}`, work)))
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	answer, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		t.Fatalf("the start: %d %s\n%s", resp.StatusCode, answer, d.output())
	}

	doctor := exec.Command(bin, "doctor")
	doctor.Env = d.cmd.Env
	if out, _ := doctor.CombinedOutput(); !strings.Contains(string(out), "a container of docker reaches them") {
		t.Errorf("doctor says:\n%s", out)
	}

	address := fmt.Sprintf("127.0.0.1:%d", port)
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(100 * time.Millisecond) {
		c, err := net.Dial("tcp", address)
		if err == nil {
			c.Close()
			break
		}
		if time.Now().After(limit) {
			t.Fatalf("nothing opened the port of the tools for the agent: %v\n%s", err, d.output())
		}
	}
	// Ctrl-C in the terminal of the agent is not for the process that opened it, and that
	// one has nothing of the agent's environment, where secrets are.
	found, err := exec.Command("pgrep", "-f", bin+" with-tools-port").Output()
	pid, bad := strconv.Atoi(strings.TrimSpace(string(found)))
	if err != nil || bad != nil {
		t.Fatalf("that process is %q, %v", found, err)
	}
	if sid, err := exec.Command("ps", "-o", "sid=", "-p", strconv.Itoa(pid)).Output(); err != nil || strings.TrimSpace(string(sid)) != strconv.Itoa(pid) {
		t.Errorf("process %d is in the session %s (%v)", pid, sid, err)
	}
	if env, err := os.ReadFile(fmt.Sprintf("/proc/%d/environ", pid)); err != nil || len(env) != 0 {
		t.Errorf("process %d has an environment of %d bytes, %v", pid, len(env), err)
	}
	line, err := os.ReadFile(ran)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(line), "--network") {
		t.Errorf("the agent did not get docker's own network: %s", line)
	}

	b, err = os.ReadFile(filepath.Join(state, "sessions", "ann", ".mcp.json"))
	if err != nil {
		t.Fatal(err)
	}
	var settings struct {
		Servers map[string]struct {
			Command string
			Args    []string
			Env     map[string]string
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(b, &settings); err != nil {
		t.Fatal(err)
	}
	server, ok := settings.Servers["agenity"]
	if !ok || !strings.Contains(strings.Join(server.Args, " "), "ws://"+address+"/") {
		t.Fatalf("the settings of the agent do not name %s: %s", address, b)
	}
	for _, c := range []struct {
		token string
		found bool
	}{{token, true}, {"wrong", false}} {
		bridge := exec.Command(server.Command, server.Args...)
		bridge.Env = append(os.Environ(), "CHEPHERD_TOKEN="+c.token, "CHEPHERD_AGENT_NAME=ann")
		in, err := bridge.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := bridge.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := bridge.Start(); err != nil {
			t.Fatal(err)
		}
		end := time.AfterFunc(20*time.Second, func() { _ = bridge.Process.Kill() })
		fmt.Fprintln(in, `{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)
		answer := make([]byte, 1<<20)
		n, _ := io.ReadAtLeast(out, answer, 2000)
		_ = in.Close()
		_ = bridge.Process.Kill()
		_ = bridge.Wait()
		end.Stop()
		if got := strings.Contains(string(answer[:n]), "send_to_session"); got != c.found {
			t.Errorf("with the token of the agent: %v; got tools: %v, %.500s\n%s", c.found, got, answer[:n], d.output())
		}
	}

	// It dies, and the agent goes on: the person reads it at the agent.
	if err := syscall.Kill(pid, syscall.SIGKILL); err != nil {
		t.Fatal(err)
	}
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(200 * time.Millisecond) {
		req, _ := http.NewRequest(http.MethodGet, "http://"+d.http+"/api/v1/sessions", nil)
		req.Header.Set("Authorization", "Bearer "+token)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		answer, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if strings.Contains(string(answer), "It has no tools of Agenity any more") {
			break
		}
		if time.Now().After(limit) {
			t.Errorf("nobody says that the agent has no tools any more: %s\n%s", answer, d.output())
			break
		}
	}

	// Ctrl-C ends the agents before Agenity ends, also one that ignores the signal, as a
	// shell does. Else its container would go on.
	before, _ := os.ReadFile(ran + ".removed") // its start has removed what an earlier one may have left
	if strings.Count(string(before), "-ann\n") != 1 {
		t.Fatalf("the container of the agent is gone already: %s", before)
	}
	if err := d.cmd.Process.Signal(os.Interrupt); err != nil {
		t.Fatal(err)
	}
	select {
	case <-d.ended:
	case <-time.After(19 * time.Second): // scripts/stop.sh gives it 20
		t.Error("Agenity does not end")
	}
	if removed, err := os.ReadFile(ran + ".removed"); err != nil || !strings.Contains(strings.TrimPrefix(string(removed), string(before)), "-ann") {
		t.Errorf("Agenity has ended and its agent has not: %s, %v\n%s", removed, err, d.output())
	}
}

// The port of the tools can be taken in the network of a container: by the tool server
// itself when that is the network of the machine, then all is well, or by a program that
// has nothing to do with Agenity, then the agent would have no tools and nobody would know.
func TestAnotherProgramOnThePortOfTheTools(t *testing.T) {
	bin := buildDaemon(t)
	for _, c := range []struct {
		name, says string
		code       int
	}{{"the tool server", "ok\n", 0}, {"another program", "<html>ok</html>\n", 1}} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, c.says) }))
		_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
		cmd := exec.Command(bin, "with-tools-port", port, "/nowhere/tools.sock", "a-start", "/bin/echo", "the agent runs")
		out, _ := cmd.CombinedOutput()
		server.Close()
		said := string(out)
		if cmd.ProcessState.ExitCode() != c.code || strings.Contains(said, "the agent runs") != (c.code == 0) ||
			strings.Contains(said, "another program has port "+port) != (c.code != 0) {
			t.Errorf("%s has the port: exit %d, %s", c.name, cmd.ProcessState.ExitCode(), said)
		}
	}
}
