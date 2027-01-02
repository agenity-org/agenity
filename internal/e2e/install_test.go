package e2e

import (
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// installation is a home of its own in which install.sh runs. The program and the
// dashboard that it would fetch and build are ready.
type installation struct {
	t         *testing.T
	home      string
	work      string
	env       []string
	http      string
	dashboard string
	opened    string // what the browser got to open
}

func newInstallation(t *testing.T, node bool) *installation {
	t.Helper()
	without, dir := buildDaemon(t), t.TempDir()
	with, err := build(t, withDashboard(t, map[string]string{"index.html": "the first page", "app/index.html": "the dashboard"})...)
	if err != nil {
		t.Fatal(err)
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil { // macOS
		dir = real
	}
	i := &installation{t: t, home: filepath.Join(dir, "my home"), work: filepath.Join(dir, "100% mine"), opened: filepath.Join(dir, "opened")}
	port, tools := freeTCPPort(t), filepath.Join(dir, "tools")
	i.http = fmt.Sprintf("127.0.0.1:%d", port)
	i.dashboard = "http://" + i.http + "/app/"
	for _, d := range []string{i.home, i.work, tools} {
		mkdir(t, d)
	}
	for _, tool := range strings.Fields("basename bash cat chmod curl cut dirname env grep ln mkdir mv nohup ps sed sh sleep tail touch") {
		file, err := exec.LookPath(tool)
		if err != nil {
			t.Skipf("the installer needs %s", tool)
		}
		if err := os.Symlink(file, filepath.Join(tools, tool)); err != nil {
			t.Fatal(err)
		}
	}
	goStandIn := `case "$1 $3" in version*) echo go version go1.25.0; exit;; "build dashboard") bin="` + with + `";; *) bin="` + without + `";; esac
		while [ "$1" != -o ]; do shift; done; mkdir -p "${2%/*}"; cat "$bin" > "$2"`
	standIns := map[string]string{
		"git":       `[ "$1" != clone ] || { mkdir -p "$3/.git" "$3/web" "$3/scripts" "$3/connectors/dale/adapter"; cat "` + filepath.Join(repository(t), "scripts/adapters.sh") + `" > "$3/scripts/adapters.sh"; }`,
		"go":        goStandIn,
		"systemctl": "true",
		"xdg-open":  `echo "$1" >> "` + i.opened + `"`,
		"open":      `echo "$1" >> "` + i.opened + `"`,
	}
	if node {
		standIns["node"] = "echo v22.0.0"
		// In an update npm ci fails: the old development server still uses node_modules.
		standIns["npm"] = `[ "$1" != ci ]`
	}
	for name, does := range standIns {
		if err := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\n"+does+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	i.env = []string{"HOME=" + i.home, "PATH=" + tools, "TMPDIR=" + dir, "CHEPHERD_FORCE_BAREEXEC=1", "AGENITY_AGENTS_BESIDE=1",
		fmt.Sprintf("CHEPHERD_MCP_LISTEN=127.0.0.1:%d", freeTCPPort(t)), fmt.Sprintf("CHEPHERD_PORT=%d", port), "CHEPHERD_CWD=" + i.work}
	return i
}

func (i *installation) run(name string, args ...string) (code int, out string) {
	i.t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Env, cmd.Dir, cmd.WaitDelay = i.env, i.home, 5*time.Second
	b, _ := cmd.CombinedOutput()
	return cmd.ProcessState.ExitCode(), string(b)
}

func (i *installation) install() (code int, out string) {
	i.t.Helper()
	return i.run("bash", filepath.Join(repository(i.t), "install.sh"))
}

func (i *installation) start() (code int, out string) {
	i.t.Helper()
	return i.run(filepath.Join(i.home, ".local/bin/chepherd-start"))
}

func (i *installation) state(file string) string {
	return filepath.Join(i.home, ".local/state/chepherd", file)
}

// started finds the process that the text names, and ends it with the test.
func (i *installation) started(out string) (pid int) {
	i.t.Helper()
	found := regexp.MustCompile(`Agenity started, as process (\d+)`).FindStringSubmatch(out)
	if found == nil {
		i.t.Fatalf("nothing was started: %s", out)
	}
	pid, _ = strconv.Atoi(found[1])
	i.t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	return pid
}

// ask uses the web API with the sign-in token of this installation.
func (i *installation) ask(method, path, body string) (code int) {
	i.t.Helper()
	token, err := os.ReadFile(i.state("auth.printed"))
	if err != nil {
		i.t.Fatal(err)
	}
	req, err := http.NewRequest(method, "http://"+i.http+path, strings.NewReader(body))
	if err != nil {
		i.t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+string(token))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func (i *installation) asks(url string) (code int) {
	resp, err := http.Get(url)
	if err != nil {
		return 0
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// namedLike starts a process with this command line, which does nothing.
func namedLike(t *testing.T, line string) (ended chan struct{}) {
	t.Helper()
	cmd := exec.Command("sh")
	cmd.Args = []string{line, "-c", "read _"}
	if _, err := cmd.StdinPipe(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	ended = make(chan struct{})
	go func() { _ = cmd.Wait(); close(ended) }()
	t.Cleanup(func() { _ = cmd.Process.Kill(); <-ended })
	return ended
}

func mode(t *testing.T, file string) os.FileMode {
	t.Helper()
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	return info.Mode().Perm()
}

func TestTheInstallerStartsAgenityAndLeavesOthersAlone(t *testing.T) {
	i := newInstallation(t, true)
	// An installation of an older version: everybody may read it.
	if err := os.MkdirAll(i.state(""), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(i.state("runtime.log"), []byte("a line of before\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	agent, agents := filepath.Join(i.home, "agent"), filepath.Join(i.home, "agents.json")
	mkdir(t, filepath.Join(i.home, ".claude"))
	for file, content := range map[string]string{
		agent:  saysWhoIsSignedIn + "echo 'bypass permissions on'\nexec sleep 600\n",
		agents: `[{"slug":"claude-code","binary":"` + agent + `"}]`,
		filepath.Join(i.home, ".claude/.credentials.json"): "made-up",
	} {
		if err := os.WriteFile(file, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	i.env = append(i.env, "CHEPHERD_AGENTS_PATH="+agents)

	code, out := i.install()
	first := i.started(out)
	if code != 0 || !strings.Contains(out, "Dashboard at "+i.dashboard) || i.asks(i.dashboard) != http.StatusOK {
		t.Errorf("exit code %d, the dashboard answers %d: %s", code, i.asks(i.dashboard), out)
	}
	if opened, _ := os.ReadFile(i.opened); string(opened) != i.dashboard+"\n" {
		t.Errorf("the browser opens %q", opened)
	}
	if _, err := os.Stat(filepath.Join(i.home, ".local/lib/agenity/adapters/dale/adapter")); err != nil {
		t.Errorf("what speaks for a service with a form of its own is not there: %v", err)
	}
	if folder, log := mode(t, i.state("")), mode(t, i.state("runtime.log")); folder != 0o700 || log != 0o600 {
		t.Errorf("the sign-in token is in a log with mode %o in a folder with mode %o", log, folder)
	}
	unit, _ := os.ReadFile(filepath.Join(i.home, ".config/systemd/user/chepherd.service"))
	for _, want := range []string{
		`ExecStart="` + i.home + `/.local/bin/chepherd" run --cwd "` + strings.Replace(i.work, "%", "%%", 1) + `" `,
		` --state-dir "` + i.state("") + `"` + "\n",
	} {
		if !strings.Contains(string(unit), want) {
			t.Errorf("the service does not have %s: %s", want, unit)
		}
	}

	// The start script, while Agenity runs.
	code, out = i.start()
	if code == 0 || strings.Contains(out, "started, as") || !strings.Contains(out, "is taken") {
		t.Errorf("a second start: exit code %d: %s", code, out)
	}
	if log, _ := os.ReadFile(i.state("runtime.log")); !strings.HasPrefix(string(log), "a line of before\n") || !strings.Contains(string(log), "Agenity is up.") {
		t.Errorf("the second start has emptied the log: %q", log)
	}
	if i.asks(i.dashboard) != http.StatusOK {
		t.Error("the second start has ended Agenity")
	}

	for _, name := range []string{"kept", "removed"} {
		if code := i.ask(http.MethodPost, "/api/v1/sessions", `{"name":"`+name+`","agent":"claude-code"}`); code != http.StatusCreated {
			t.Fatalf("the start of an agent answers %d", code)
		}
	}
	if code := i.ask(http.MethodDelete, "/api/v1/sessions/removed", ""); code != http.StatusOK {
		t.Errorf("the stop of an agent answers %d", code)
	}

	// The same installer again, as for an update.
	server := namedLike(t, "node "+i.home+"/src/chepherd/web/node_modules/.bin/astro dev --port 4321")
	program := i.home + "/.local/bin/chepherd run"
	others := map[string]chan struct{}{}
	for _, line := range []string{
		"tmux new " + program + " --cwd x --state-dir " + i.state(""),
		program,
		program + " --state-dir " + i.state(""),
		program + " --state-dir " + i.home + "/other-state",
		program + " --cwd x --state-dir " + i.state("") + "-two",
	} {
		others[line] = namedLike(t, line)
	}
	code, out = i.install()
	if second := i.started(out); code != 0 || second == first || syscall.Kill(first, 0) == nil {
		t.Errorf("exit code %d, process %d after %d: %s", code, second, first, out)
	}
	// The agents come back, but the one that a person removed does not.
	for end := time.Now().Add(time.Minute); i.ask(http.MethodGet, "/api/v1/sessions/kept", "") != http.StatusOK; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(end) {
			log, _ := os.ReadFile(i.state("runtime.log"))
			t.Fatalf("after the update the agent does not come back: %s", log)
		}
	}
	if code := i.ask(http.MethodGet, "/api/v1/sessions/removed", ""); code != http.StatusNotFound {
		t.Errorf("after the update Agenity answers %d about an agent that was removed", code)
	}
	select {
	case <-server:
	case <-time.After(5 * time.Second):
		t.Error("the development server of the older installer still runs")
	}
	for line, ended := range others {
		select {
		case <-ended:
			t.Errorf("the installer has ended what it did not start: %s", line)
		default:
		}
	}
}

// An older Agenity that somebody started in a terminal does not end when it is asked to.
func TestTheInstallerDoesNotTakeAnotherAgenityForItsOwn(t *testing.T) {
	i := newInstallation(t, true)
	other := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/healthz" {
			http.NotFound(w, r)
		}
	}))
	port, err := net.Listen("tcp", i.http)
	if err != nil {
		t.Fatal(err)
	}
	other.Listener = port
	other.Start()
	t.Cleanup(other.Close)

	code, out := i.install()
	if code == 0 || strings.Contains(out, "Dashboard at") || strings.Contains(out, "started, as") {
		t.Errorf("exit code %d: %s", code, out)
	}
	if !strings.Contains(out, "is taken") || !strings.Contains(out, "Close that terminal") {
		t.Errorf("it does not say what to do: %s", out)
	}
	if _, err := os.Stat(i.opened); err == nil {
		t.Error("the browser opens the page of the other program")
	}
}

func TestTheInstallerNamesNoDashboardWithoutNode(t *testing.T) {
	i := newInstallation(t, false)
	code, out := i.install()
	i.started(out)
	if code != 0 || strings.Contains(out, "Dashboard at") || !strings.Contains(out, "Node.js is missing") {
		t.Errorf("exit code %d: %s", code, out)
	}
	if _, err := os.Stat(i.opened); err == nil {
		t.Error("the browser opens a page that is not there")
	}
}

// The program does not start on macOS 12, so the installer that downloads it must not
// put it in the place of one that does.
func TestTheDownloadingInstallerLeavesAnOldMacAlone(t *testing.T) {
	for version, stops := range map[string]bool{"12.7.6": true, "13.0": false, "26.1": false, "": false} {
		t.Run("macOS "+version, func(t *testing.T) {
			home, tools := t.TempDir(), t.TempDir()
			for _, tool := range strings.Fields("sh basename cat chmod ln mkdir mktemp mv rm tar tr grep head sed") {
				file, err := exec.LookPath(tool)
				if err != nil {
					t.Skipf("the installer needs %s", tool)
				}
				if err := os.Symlink(file, filepath.Join(tools, tool)); err != nil {
					t.Fatal(err)
				}
			}
			asked := filepath.Join(home, "asked")
			for name, does := range map[string]string{
				"uname":   `[ "$1" = -s ] && echo Darwin || echo arm64`,
				"sw_vers": `echo "` + version + `"`,
				"curl":    `echo "$@" >> "` + asked + `"; exit 22`,
			} {
				if err := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\n"+does+"\n"), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			cmd := exec.Command("sh", filepath.Join(repository(t), "web/public/install.sh"))
			cmd.Env = []string{"HOME=" + home, "PATH=" + tools}
			out, _ := cmd.CombinedOutput()
			_, err := os.Stat(asked)
			if went := err == nil; went == stops {
				t.Errorf("it went on to the download: %v\n%s", went, out)
			}
			if said := strings.Contains(string(out), "needs macOS 13"); said != stops || cmd.ProcessState.ExitCode() != 1 {
				t.Errorf("code %d\n%s", cmd.ProcessState.ExitCode(), out)
			}
		})
	}
}

// Whatever the umask is, other users may run the program. An agent in a container is one,
// when root runs Agenity.
func TestTheInstallersLetOthersRunTheProgram(t *testing.T) {
	i := newInstallation(t, false)
	program := filepath.Join(i.home, ".local/bin/chepherd")
	code, out := i.run("sh", "-c", `umask 077; exec bash "$0"`, filepath.Join(repository(t), "install.sh"))
	i.started(out)
	if code != 0 || mode(t, program) != 0o755 {
		t.Errorf("install.sh: exit code %d, the program has %v: %s", code, mode(t, program), out)
	}

	home, tools := t.TempDir(), t.TempDir()
	for name, does := range map[string]string{
		// The first call asks for the newest version, the second fetches it.
		"curl": `case "$1" in -sL) echo https://example.org/releases/tag/v9.9.9;; *) echo > "$4";; esac`,
		"tar":  `printf '#!/bin/sh\n' > "$4/chepherd"`,
	} {
		if err := os.WriteFile(filepath.Join(tools, name), []byte("#!/bin/sh\n"+does+"\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("sh", "-c", `umask 077; exec sh "$0"`, filepath.Join(repository(t), "web/public/install.sh"))
	cmd.Env = []string{"HOME=" + home, "PATH=" + tools + ":" + os.Getenv("PATH"), "TMPDIR=" + tools}
	b, err := cmd.CombinedOutput()
	if program = filepath.Join(home, ".local/bin/chepherd"); err != nil || mode(t, program) != 0o755 {
		t.Errorf("web/public/install.sh: %v, the program has %v: %s", err, mode(t, program), b)
	}
}
