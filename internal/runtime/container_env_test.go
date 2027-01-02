package runtime

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	_ "github.com/agenity-org/agenity/internal/envalias" // the program has it
	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// These tests start an agent the way the program does, in a process of its
// own, with a stand-in for podman or docker first in the PATH. The stand-in
// writes down its command line and its environment, works out the variables of
// the container by the rules of the real programs, and runs the command that
// stands after the image. The agent writes down the environment it got.
//
// The test binary plays all three parts; the first argument says which one.
func init() {
	programInContainer = func(_ agentcatalog.Agent, here string) string { return here }
	if len(os.Args) < 3 {
		return
	}
	switch os.Args[1] {
	case "-standin-daemon":
		standInDaemon(os.Args[2])
	case "-standin-client":
		standInClient(os.Args[2], os.Args[3:])
	case "-standin-agent":
		saveJSON(filepath.Join(os.Args[2], "agent.json"), process{Argv: os.Args[3:], Env: os.Environ()})
	default:
		return
	}
	os.Exit(0)
}

type process struct {
	Argv []string
	Env  []string
}

type daemonSetup struct {
	Runtime string
	Env     []string
}

func saveJSON(path string, v any) {
	b, err := json.Marshal(v)
	if err == nil {
		err = os.WriteFile(path, b, 0o600)
	}
	if err != nil {
		panic(err)
	}
}

func loadJSON(path string, v any) {
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if err != nil {
		panic(err)
	}
}

func standInDaemon(dir string) {
	var setup daemonSetup
	loadJSON(filepath.Join(dir, "daemon.json"), &setup)
	rt, err := New(filepath.Join(dir, "state"))
	if err != nil {
		panic(err)
	}
	switch setup.Runtime {
	case "podman":
		rt.containerRuntime = inPodman()
	case "docker":
		rt.containerRuntime = inDocker()
	}
	rt.spawner = &LocalRuntimeSpawner{cr: rt.containerRuntime}
	_, s, err := rt.Spawn(SpawnSpec{
		Name:      "worker",
		AgentSlug: "recorder",
		Cwd:       filepath.Join(dir, "work"),
		AgentArgs: []string{"an argument", "$HOME 'and' \"quotes\""},
		Env:       setup.Env,
	})
	if err != nil {
		panic(err)
	}
	<-s.Done()
}

func standInClient(dir string, argv []string) {
	run := 0
	for i, a := range argv {
		if a == "run" {
			run = i
			break
		}
	}
	if run == 0 {
		return // image exists, volume create, …: all fine
	}
	saveJSON(filepath.Join(dir, "client.json"), process{Argv: argv, Env: os.Environ()})

	env := map[string]string{"PATH": "/usr/local/bin:/usr/bin:/bin"}
	i := run + 1
	for ; i < len(argv) && strings.HasPrefix(argv[i], "-"); i++ {
		switch argv[i] {
		case "-v", "--name", "--network", "--workdir", "--user", "--security-opt":
			i++
		case "-e":
			i++
			name, value, given := strings.Cut(argv[i], "=")
			if argv[0] == "podman" {
				name = strings.TrimLeft(name, " \t")
				if prefix, pattern := strings.CutSuffix(name, "*"); pattern && !given {
					for n, v := range envSliceToMap(os.Environ()) {
						if strings.HasPrefix(n, prefix) {
							env[n] = v
						}
					}
					continue
				}
			}
			if !given {
				value, given = os.LookupEnv(name)
			}
			if given {
				env[name] = value
			}
		}
	}
	command := argv[i+1:] // argv[i] is the image
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Env = []string{}
	for name, value := range env {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		panic(err)
	}
}

// writeStandIn puts a program called name into bin that starts the test binary.
func writeStandIn(t *testing.T, bin, name, dir string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/bash\nexec '%s' -standin-client '%s' %s \"$@\"\n", exe, dir, name)
	if err := os.WriteFile(filepath.Join(bin, name), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestAgentVariablesReachOnlyTheAgent(t *testing.T) {
	// Every value that must stay out of sight holds the word "marker".
	given := map[string]string{
		"GITEA_TOKEN":       "marker-git-token",
		"ANTHROPIC_API_KEY": "marker-api-key",
		"NEW_API_KEY":       "marker-one\nmarker-two\n",
		"DEPLOY_KEY":        "marker-begin\n  '\"$HOME `id` \\n\r\nmarker-end\n",
		"with.dot":          "marker-dot",
		" LEADING":          "marker-leading",
		"\t MY_KEY":         "marker-tab",
		"EMPTY":             "",
		// The client reads these for itself.
		"PATH":            "/marker/bin",
		"DOCKER_HOST":     "tcp://marker-docker:1",
		"CONTAINER_HOST":  "tcp://marker-podman:1",
		"XDG_RUNTIME_DIR": "/marker/run",
		"HTTPS_PROXY":     "http://user:marker-password@proxy:1",
		"DOCKER_CONFIG":   "/marker/docker",
		// The container gets its own value for these.
		"HOME": "/marker/home",
		"TERM": "marker-term",
		// These cannot be handed over by name.
		"DOCKER_*":           "marker-pattern",
		"BASH_FUNC_stored%%": "() { echo marker-function; }",
	}
	leftOut := []string{"HOME", "TERM", "DOCKER_*", "BASH_FUNC_stored%%"}
	var env []string
	for name, value := range given {
		env = append(env, name+"="+value)
	}
	sort.Strings(env)

	for _, runtimeName := range []string{"podman", "docker", "bare"} {
		t.Run(runtimeName, func(t *testing.T) {
			dir := t.TempDir()
			bin := filepath.Join(dir, "bin")
			for _, d := range []string{bin, filepath.Join(dir, "work"), filepath.Join(dir, "home")} {
				if err := os.Mkdir(d, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			writeStandIn(t, bin, "podman", dir)
			writeStandIn(t, bin, "docker", dir)
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			saveJSON(filepath.Join(dir, "agents.json"), []map[string]any{{
				"slug": "recorder", "binary": exe, "defaultArgs": []string{"-standin-agent", dir},
			}})
			saveJSON(filepath.Join(dir, "daemon.json"), daemonSetup{Runtime: runtimeName, Env: env})

			brought := t.TempDir()
			write(t, filepath.Join(brought, "dale.yaml"), hidesItsToken)
			own := map[string]string{
				"PATH":              bin + ":" + os.Getenv("PATH"),
				"HOME":              filepath.Join(dir, "home"),
				"TERM":              "dumb",
				"DOCKER_HOST":       "unix:///the/daemon/uses/docker.sock",
				"CONTAINER_HOST":    "unix:///the/daemon/uses/podman.sock",
				"XDG_RUNTIME_DIR":   dir,
				"DAEMON_KEY":        "marker-of-the-daemon's-environment",
				"ASKED_FOR":         "marker-of-a-name-in-the-setting",
				"AGENITY_AGENT_ENV": "ASKED_FOR, CHEPHERD_TOKEN",
				"LC_ALL":            "C.UTF-8",
				"TZ":                "Asia/Muscat",
				"no_proxy":          "localhost",
				"LLM_BASE_URL":      "http://model.example",
				"LLM_API_KEY":       "marker-key-for-that-address",
				// The agent has an ANTHROPIC_API_KEY for another place.
				"ANTHROPIC_BASE_URL":   "http://gateway.example",
				"ANTHROPIC_AUTH_TOKEN": "marker-of-the-gateway",
				"LC_TERMINAL":          "of the person",
				// The daemon's own.
				"CHEPHERD_TOKEN":           "marker-token-of-the-person",
				"AGENITY_TOKEN":            "marker-token-of-the-person",
				"CHEPHERD_HUB_TURN_SECRET": "marker-relay",
				"AGENITY_TURN_SERVERS":     "relay:3478:user:marker-relay",
				"DALE_TOKEN":               "marker-dale",
				"CHEPHERD_CONNECTORS_DIR":  brought,
				"CHEPHERD_AUTH_MODE":       "local",
				"LEADING":                  "from the daemon",
				"COLORTERM":                "from the daemon",
			}
			for _, name := range personsTerminal {
				own[name] = "of the person"
			}
			daemon := exec.Command(exe, "-standin-daemon", dir)
			for name, value := range envSliceToMap(os.Environ()) {
				if _, ours := given[name]; !ours {
					daemon.Env = append(daemon.Env, name+"="+value)
				}
			}
			daemon.Env = append(daemon.Env, "CHEPHERD_FORCE_BAREEXEC=1", "CHEPHERD_AGENTS_PATH="+filepath.Join(dir, "agents.json"))
			for name, value := range own {
				daemon.Env = append(daemon.Env, name+"="+value)
			}
			out, err := daemon.CombinedOutput()
			if err != nil {
				t.Fatalf("daemon: %v\n%s", err, out)
			}

			printed := string(out)
			if !strings.Contains(printed, "worker: session.New OK") {
				t.Fatalf("the start is not in the log:\n%s", printed)
			}
			var agent process
			loadJSON(filepath.Join(dir, "agent.json"), &agent)
			credential := envSliceToMap(agent.Env)["CHEPHERD_TOKEN"]
			for _, line := range strings.Split(printed, "\n") {
				if strings.Contains(line, "marker") || strings.Contains(line, credential) {
					t.Errorf("a value is in the log: %s", line)
				}
			}
			if got := strings.Join(agent.Argv, "|"); got != "an argument|$HOME 'and' \"quotes\"" {
				t.Errorf("arguments of the agent = %s", got)
			}
			got := envSliceToMap(agent.Env)
			want := map[string]string{"CHEPHERD_AGENT_NAME": "worker"}
			for _, name := range []string{"ASKED_FOR", "LC_ALL", "TZ", "no_proxy", "LLM_BASE_URL", "LLM_API_KEY"} {
				want[name] = own[name]
			}
			if b, err := base64.RawURLEncoding.DecodeString(credential); err != nil || len(b) != 32 {
				t.Errorf("CHEPHERD_TOKEN is %q, no credential of the agent's own", credential)
			}
			for name, value := range got {
				if strings.Contains(value, "marker-relay") || strings.Contains(value, "marker-dale") || strings.Contains(value, "marker-token") {
					t.Errorf("the agent got the daemon's %s", name)
				}
			}
			for _, name := range []string{"DAEMON_KEY", "CHEPHERD_AUTH_MODE", "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN"} { // the rest of the daemon's environment
				if _, set := got[name]; set != (runtimeName == "bare") {
					t.Errorf("the agent got %s: %v", name, set)
				}
			}
			for name, value := range given {
				want[name] = value
			}
			if runtimeName != "bare" {
				for _, name := range leftOut {
					delete(want, name)
				}
				want["HOME"] = "/home/agent"
			}
			want["TERM"], want["COLORTERM"] = "xterm-256color", "truecolor"
			for _, name := range personsTerminal {
				if v, set := got[name]; set {
					t.Errorf("the agent got %s = %q, which is about the terminal of the person", name, v)
				}
			}
			if runtimeName == "bare" {
				want["LEADING"] = own["LEADING"]
			}
			if runtimeName == "podman" {
				// podman cuts what stands in front of a name; the stored one comes last.
				delete(want, " LEADING")
				delete(want, "\t MY_KEY")
				want["LEADING"], want["MY_KEY"] = "marker-leading", "marker-tab"
			}
			for name, value := range want {
				if v, set := got[name]; !set || v != value {
					t.Errorf("the agent got %s = %q (set: %v), want %q", name, v, set, value)
				}
			}
			for name := range got {
				if strings.HasPrefix(name, "_AGENT_ENV_") {
					t.Errorf("the agent still sees %s", name)
				}
			}
			if runtimeName == "bare" {
				if strings.Contains(printed, "left out") {
					t.Errorf("without containers nothing is left out:\n%s", printed)
				}
				return
			}
			for _, name := range leftOut {
				if n := strings.Count(printed, fmt.Sprintf("worker: the variable %q is left out", name)); n != 1 {
					t.Errorf("%d log lines say that %s is left out, want 1", n, name)
				}
			}
			if n := strings.Count(printed, "is left out"); n != len(leftOut) {
				t.Errorf("%d variables are left out, want %d:\n%s", n, len(leftOut), printed)
			}

			if !strings.Contains(printed, "worker: it does not get the ANTHROPIC_BASE_URL of the daemon") {
				t.Errorf("the log does not say what it does not get:\n%s", printed)
			}

			var client process
			loadJSON(filepath.Join(dir, "client.json"), &client)
			if client.Argv[0] != runtimeName {
				t.Fatalf("started %s, want %s", client.Argv[0], runtimeName)
			}
			for _, a := range client.Argv {
				if strings.Contains(a, "marker") || strings.Contains(a, credential) {
					t.Errorf("a value is on the command line: %q", a)
				}
			}
			clientEnv := envSliceToMap(client.Env)
			for _, name := range []string{"DOCKER_*", "BASH_FUNC_stored%%"} {
				if _, set := clientEnv[name]; set || slices.Contains(client.Argv, name) {
					t.Errorf("%s got %s", runtimeName, name)
				}
			}
			for _, name := range []string{"PATH", "HOME", "TERM", "DOCKER_HOST", "CONTAINER_HOST", "XDG_RUNTIME_DIR", "HTTPS_PROXY", "DOCKER_CONFIG"} {
				v, set := clientEnv[name]
				value, inDaemon := own[name]
				if v != value || set != inDaemon {
					t.Errorf("%s runs with %s = %q (set: %v), want %q (set: %v)", runtimeName, name, v, set, value, inDaemon)
				}
			}
			// Who asks the container for its variables still finds the tokens.
			if !strings.Contains(strings.Join(client.Argv, " "), " -e GITEA_TOKEN ") {
				t.Error("the container itself does not have GITEA_TOKEN")
			}
		})
	}
}

// The administrator of the embedded Gitea must not have the password on a
// command line either, and the program must find the password again. The
// login of the project that it makes is on none either.
func TestEmbeddedGiteaPasswordStaysOffTheCommandLine(t *testing.T) {
	inTheContainer(t)
	ip := containerAddress(t)
	ln, err := net.Listen("tcp", fmt.Sprintf("%s:%d", ip, giteaInternalPort))
	if err != nil {
		t.Skipf("the test needs port %d: %v", giteaInternalPort, err)
	}
	var signedIn []string
	var host *giteatest.Host
	var shown string // the folder with what the server shows
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); ok {
			signedIn = append(signedIn, user+":"+pass)
		}
		if name, ok := strings.CutPrefix(r.URL.Path, "/assets/"); ok {
			http.ServeFile(w, r, filepath.Join(shown, filepath.Base(name)))
			return
		}
		host.ServeHTTP(w, r)
	})}
	go srv.Serve(ln)
	defer srv.Close()

	// What `gitea admin user create` of 1.21 prints.
	const created = "generated random password is 'markerFromGitea1'\nNew user 'chepherd-admin' has been successfully created!"
	const exists = "generated random password is 'markerNotUsed'\nCommand error: CreateUser: user already exists [name: chepherd-admin]"
	const broken = "generated random password is 'markerNotUsed'\nCommand error: CreateUser: database is locked"

	for _, tc := range []struct {
		name, stored, answer string
		exit                 int
		want, wantErr        string
	}{
		{name: "first start", answer: created, want: "markerFromGitea1"},
		{name: "account is there", stored: "markerStored", answer: exists, exit: 1, want: "markerStored"},
		{name: "account is there, password lost", answer: exists, exit: 1, wantErr: "already exists"},
		{name: "error", answer: broken, exit: 1, wantErr: "database is locked"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			giteaCached = nil
			t.Cleanup(func() { giteaCached = nil })
			dir := t.TempDir()
			shown = dir
			state := filepath.Join(dir, "state")
			if err := os.MkdirAll(filepath.Join(state, "embedded-gitea"), 0o755); err != nil {
				t.Fatal(err)
			}
			if tc.stored != "" {
				if err := saveGiteaCredsToState(state, &EmbeddedGiteaInfo{AdminUser: giteaAdminUser, AdminPass: tc.stored}); err != nil {
					t.Fatal(err)
				}
			}
			calls, answer := filepath.Join(dir, "calls"), filepath.Join(dir, "answer")
			if err := os.WriteFile(answer, []byte(tc.answer+"\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			script := fmt.Sprintf("#!/bin/sh\necho \"$*\" >> '%s'\ncase \"$*\" in\n*'user create'*) cat '%s'; exit %d;;\n*inspect*) echo %s;;\n*' /data/gitea/public/assets '*) while test $# -gt 1; do shift; done; cat > '%s'/\"$1\";;\nesac\n", calls, answer, tc.exit, ip, shown)
			if err := os.WriteFile(filepath.Join(dir, "podman"), []byte(script), 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
			signedIn, host = nil, giteatest.Open("", giteaAdminUser, tc.want)

			info, err := EnsureEmbeddedGitea(state, "repo")
			projects := must1(readGiteaProjects(state))(t)
			b, _ := os.ReadFile(calls)
			for _, line := range strings.Split(string(b), "\n") {
				if strings.Contains(line, "marker") || slices.ContainsFunc(projects, func(p giteaProject) bool { return strings.Contains(line, p.Token) }) || strings.Contains(line, "--password ") {
					t.Errorf("the password is on the command line: podman %s", line)
				}
			}
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) || strings.Contains(err.Error(), "marker") {
					t.Fatalf("error = %v, want one with %q and no password", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if info.AdminPass != tc.want {
				t.Errorf("password = %q, want %q", info.AdminPass, tc.want)
			}
			if stored, err := loadGiteaCredsFromState(state); err != nil || stored.AdminPass != tc.want {
				t.Errorf("stored = %+v (%v), want the password %q", stored, err, tc.want)
			}
			if slices.Sort(signedIn); !slices.Equal(slices.Compact(signedIn), []string{giteaAdminUser + ":" + tc.want}) {
				t.Errorf("signed in to Gitea as %q", signedIn)
			}
			if len(projects) != 1 || host.May(projects[0].User, projects[0].Token, giteaAdminUser+"/repo") != "write" {
				t.Errorf("the project has no login: %d of them", len(projects))
			}
		})
	}
}
