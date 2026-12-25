package runtime

import (
	"cmp"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
)

// engines puts programs called podman and docker first in the PATH. Each prints what it
// is given here, whatever it is asked, unless that is "": then it has no agent image. docker
// also names the kernel of this machine when it is asked for that.
func engines(t *testing.T, podman, docker string) {
	t.Helper()
	does := map[string]string{}
	for name, says := range map[string]string{"podman": podman, "docker": docker} {
		if does[name] = "echo '" + says + "'"; says == "" {
			does[name] = `[ "$1" != image ]`
		}
	}
	does["docker"] = `case "$*" in *KernelVersion*) uname -r | tr '\n' ' ';; esac; ` + does["docker"]
	enginesDoing(t, does)
}

// enginesDoing puts programs that do this first in the PATH.
func enginesDoing(t *testing.T, programs map[string]string) {
	t.Helper()
	bin := t.TempDir()
	for name, does := range programs {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+does+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	for _, name := range []string{"CHEPHERD_CONTAINER_NETWORK", "CHEPHERD_MCP_URL", "CHEPHERD_FORCE_BAREEXEC"} {
		t.Setenv(name, "")
	}
}

// Ctrl-C goes to every program of the terminal. Pressed again while Agenity ends its
// agents, it must not end the podman that removes them.
func TestThePodmanThatStopsAnAgentDoesNotGetCtrlC(t *testing.T) {
	calls := filepath.Join(t.TempDir(), "calls")
	enginesDoing(t, map[string]string{"podman": `! kill -0 -$$ 2> /dev/null || echo "$1 in a group of its own" >> ` + calls})
	if err := (&PodmanRuntime{}).StopContainer("ann"); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(calls); string(got) != "stop in a group of its own\nrm in a group of its own\n" {
		t.Errorf("Ctrl-C reaches podman: %q", got)
	}
}

// inTheContainer makes this process one that has the podman socket of the machine, as
// scripts/start.sh starts the daemon.
func inTheContainer(t *testing.T) {
	t.Helper()
	was := hostPodmanSocketPath
	hostPodmanSocketPath = filepath.Join(t.TempDir(), "podman.sock")
	t.Cleanup(func() { hostPodmanSocketPath = was })
	if err := os.WriteFile(hostPodmanSocketPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// othersMayRun says whether other users may run this program.
func othersMayRun(t *testing.T, may bool) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(exe, map[bool]os.FileMode{true: 0o755, false: 0o700}[may]); err != nil {
		t.Fatal(err)
	}
}

func on(t *testing.T, system string) {
	t.Helper()
	was := hostOS
	hostOS = system
	t.Cleanup(func() { hostOS = was })
}

// Where the daemon and the containers run decides on the network of an agent and on its
// way to the tools. An agent never gets the network of the machine by itself.
func TestTheNetworkOfAnAgentAndItsWayToTheTools(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	const image = "/usr/local/bin/chepherd"
	mask := syscall.Umask(0o077) // of a careful person
	t.Cleanup(func() { syscall.Umask(mask) })
	for _, c := range []struct {
		name            string
		engine          ContainerRuntime
		system          string // "" is linux
		docker          string // what `docker info` says
		beside          bool
		network, url    string // of the person
		wantNetwork     string // "" is none, so the one of podman or docker
		wantURL         string
		socket          bool
		program, listen string
	}{
		{name: "podman", engine: &PodmanRuntime{}, wantURL: "ws://127.0.0.1:9095/mcp/ws", socket: true, program: exe},
		{name: "docker", engine: &DockerRuntime{}, wantURL: "ws://127.0.0.1:9095/mcp/ws", socket: true, program: exe},
		{name: "podman, the daemon in its container", engine: &PodmanRuntime{}, beside: true, listen: "0.0.0.0:9095",
			wantNetwork: "container:chepherd", wantURL: "ws://127.0.0.1:9095/mcp/ws", program: image},
		{name: "podman on a Mac", engine: &PodmanRuntime{}, system: "darwin", wantURL: "ws://host.containers.internal:9095/mcp/ws", program: image},
		{name: "docker on a Mac", engine: &DockerRuntime{}, system: "darwin", wantURL: "ws://host.docker.internal:9095/mcp/ws", program: image},
		{name: "Docker Desktop on Linux", engine: &DockerRuntime{}, docker: "Docker Desktop", wantURL: "ws://host.docker.internal:9095/mcp/ws", program: exe},
		{name: "no containers", engine: &BareExecRuntime{}, wantURL: "ws://127.0.0.1:9095/mcp/ws", program: exe},
		{name: "another network", engine: &PodmanRuntime{}, network: "host", wantNetwork: "host", wantURL: "ws://127.0.0.1:9095/mcp/ws", socket: true, program: exe},
		{name: "another network, the daemon in its container", engine: &PodmanRuntime{}, beside: true, network: "a-net",
			wantNetwork: "a-net", wantURL: "ws://127.0.0.1:9095/mcp/ws", program: image},
		{name: "another way", engine: &DockerRuntime{}, url: "ws://192.0.2.7:9090/mcp/ws", wantURL: "ws://192.0.2.7:9090/mcp/ws", program: exe},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.docker == "" {
				c.docker = "Ubuntu 26.04.1 LTS"
			}
			engines(t, "yes", c.docker)
			on(t, "linux")
			if c.system != "" {
				on(t, c.system)
			}
			t.Setenv("CHEPHERD_CONTAINER_NETWORK", c.network)
			t.Setenv("CHEPHERD_MCP_URL", c.url)
			if c.beside {
				inTheContainer(t)
			}
			r := &Runtime{stateDir: t.TempDir(), containerRuntime: c.engine, inVM: nameInVM(c.engine)}
			if r.mcpListenAddr = "127.0.0.1:9095"; c.listen != "" {
				r.mcpListenAddr = c.listen
			}
			var socket string
			if err := r.ShareTools(func(addr string) error {
				socket = strings.TrimPrefix(addr, "unix://")
				return os.WriteFile(socket, nil, 0o600)
			}); err != nil {
				t.Fatal(err)
			}
			if (socket != "") != c.socket {
				t.Fatalf("the tool server listens on the socket %q, want one: %v", socket, c.socket)
			}

			if c.url == "" { // else writeMCPConfig takes that
				if got := r.deriveAgentMCPURL(); got != c.wantURL {
					t.Errorf("the tools are at %s, want %s", got, c.wantURL)
				}
			}
			if got := r.agentsProgram(); c.program == image && got != image || c.program != image && got != exe {
				t.Errorf("the program in the container is %s, want %s", got, c.program)
			}

			agent := []string{"/usr/bin/claude", "--flag"}
			mounts, argv := r.withTools([]Mount{{"/work", "/work", "rw"}}, agent, "the-session")
			want, starts := agent, map[any]any{}
			r.ports.Range(func(start, session any) bool { starts[session] = start; return true })
			if start, _ := starts["the-session"].(string); (uuid.Validate(start) == nil) != c.socket || len(starts) > 1 {
				t.Errorf("the start is known as %v", starts)
			}
			if c.socket {
				want = append([]string{exe, "with-tools-port", "9095", "/run/agenity/tools.sock", starts["the-session"].(string)}, agent...)
			}
			if !slices.Equal(argv, want) {
				t.Errorf("the container runs %q, want %q", argv, want)
			}
			if c.engine.Name() == "bare" {
				return
			}

			args, _ := c.engine.SpawnArgs("ann", t.TempDir(), "", "/work", mounts, argv, nil)
			line := strings.Join(args, " ")
			if n := strings.Count(line, "--network"); c.wantNetwork == "" && n != 0 || c.wantNetwork != "" && (n != 1 || !strings.Contains(line, " --network "+c.wantNetwork+" ")) {
				t.Errorf("want the network %q in: %s", c.wantNetwork, line)
			}
			if !strings.Contains(line, " --security-opt label=disable ") {
				t.Errorf("with SELinux it can use nothing that is mounted: %s", line)
			}
			if got := strings.Contains(line, exe+":"+exe+":ro"); got != (c.program == exe) {
				t.Errorf("this program is mounted: %v, in: %s", got, line)
			}
			dir := filepath.Join(r.stateDir, "tools", "mounted")
			if got := strings.Contains(line, " -v "+dir+":/run/agenity:ro "); got != c.socket {
				t.Errorf("the folder of the socket is mounted: %v, in: %s", got, line)
			}
			if !c.socket {
				return
			}
			// An agent without a folder of its own has only this mount.
			if args, _ = c.engine.SpawnArgs("ann", t.TempDir(), "", "/work", mounts[1:], argv, nil); !slices.Contains(args, dir+":/run/agenity:ro") {
				t.Errorf("the only mount: %q", args)
			}
			// The agents' user in a container is somebody else, and has to reach it. The
			// other users of this machine must not.
			for path, mode := range map[string]os.FileMode{filepath.Dir(dir): 0o700, dir: 0o755, filepath.Join(dir, "tools.sock"): 0o666, filepath.Join(dir, "ports.sock"): 0o666} {
				if info, err := os.Stat(path); err != nil || info.Mode().Perm() != mode {
					t.Errorf("%s: %v, %v, want %v", path, info, err, mode)
				}
			}
		})
	}
}

// When no socket can be made, the terminal and the start of an agent say what to do.
func TestWithoutASocketAnAgentDoesNotStartWithoutTools(t *testing.T) {
	engines(t, "yes", "yes")
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.containerRuntime = &PodmanRuntime{}
	inTheTerminal := r.ShareTools(func(string) error { return errors.New("operation not supported") })
	_, _, err = r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: t.TempDir()})
	for _, want := range []string{"agents in containers cannot reach Agenity's tools", filepath.Join(r.stateDir, "tools"), "operation not supported", "start Agenity with --state-dir"} {
		for _, err := range []error{inTheTerminal, err} {
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("it says %v, without %q", err, want)
			}
		}
	}
	// With another way it needs no socket.
	t.Setenv("CHEPHERD_MCP_URL", "ws://192.0.2.7:9090/mcp/ws")
	if err := r.canStart(); err != nil {
		t.Error(err)
	}
}

func TestWithoutRootDockerSaysWhatToDo(t *testing.T) {
	engines(t, "", "[name=seccomp,profile=builtin name=userns]")
	r := &Runtime{containerRuntime: &DockerRuntime{}}
	if err := r.canStart(); err == nil || !strings.Contains(err.Error(), "use podman, or a docker without userns-remap") {
		t.Errorf("with other numbers in the containers it says %v", err)
	}
	engines(t, "", "[name=seccomp,profile=builtin name=rootless name=cgroupns]")
	if err := r.canStart(); err == nil || !strings.Contains(err.Error(), "use podman, or the docker service of the system") {
		t.Errorf("it says %v", err)
	}
	if r.containerRuntime = (&PodmanRuntime{}); r.canStart() != nil {
		t.Errorf("podman: %v", r.canStart())
	}
}

// A docker of another machine, or one in a virtual machine that is not Docker Desktop, gets
// neither the files nor the socket of this one.
func TestDockerOfAnotherMachineSaysWhatToDo(t *testing.T) {
	enginesDoing(t, map[string]string{"docker": `case "$*" in *KernelVersion*) echo '6.1.0-of-the-other []';; *) echo Alpine Linux;; esac`})
	r := &Runtime{containerRuntime: &DockerRuntime{}}
	if err := r.canStart(); err == nil || !strings.Contains(err.Error(), "(Linux 6.1.0-of-the-other, here it is ") || !strings.Contains(err.Error(), "use a docker or podman that runs on this machine itself") {
		t.Errorf("it says %v", err)
	}
	// The person who names another way to the tools has one.
	t.Setenv("CHEPHERD_MCP_URL", "ws://192.0.2.7:9090/mcp/ws")
	if err := r.canStart(); err != nil {
		t.Error(err)
	}
}

// Agents do not have the number of root. An installer under a strict umask leaves a program
// that only its owner can run.
func TestAsRootTheProgramMustBeOpenToOthers(t *testing.T) {
	engines(t, "yes", "yes")
	othersMayRun(t, false)
	t.Cleanup(func() { othersMayRun(t, true) })
	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &PodmanRuntime{}}
	asPerson(t, 0, 0)
	exe, _ := os.Executable()
	if err := r.canStart(); err == nil || !strings.Contains(err.Error(), "with `chmod 755 "+exe+"`") {
		t.Errorf("it says %v", err)
	}
	asPerson(t, 1001, 100) // whose agents have that number too
	if err := r.canStart(); err != nil {
		t.Error(err)
	}
}

// The image has a /root of its own, which is closed for an agent. With the state folder
// there it could not read its settings.
func TestAsRootNothingOfAnAgentLiesInTheHomeOfRoot(t *testing.T) {
	engines(t, "yes", "yes")
	othersMayRun(t, true)
	r := &Runtime{stateDir: "/root/.local/state/agenity", containerRuntime: &PodmanRuntime{}}
	asPerson(t, 0, 0)
	if err := r.canStart(); err == nil || !strings.Contains(err.Error(), "cannot reach /root/.local/state/agenity: start Agenity as another user, or keep") {
		t.Errorf("it says %v", err)
	}
	r.stateDir = "/rooted/state"
	if err := r.canStart(); err != nil {
		t.Error(err)
	}
	r.stateDir = "/root/.local/state/agenity" // in the container of scripts/start.sh it is another matter
	inTheContainer(t)
	if err := r.canStart(); err != nil {
		t.Error(err)
	}
}

// With its project in /root an agent of root runs and sees nothing of it. It is told, and not
// refused: an agent that only talks to others needs no folder.
func TestAsRootAnAgentSeesNoFolderOfRoot(t *testing.T) {
	for _, c := range []struct {
		name, folder string
		engine       ContainerRuntime
		uid          int
		beside, says bool
		system       string // "" is linux
	}{
		{name: "on a Mac", folder: "/root/project", engine: &PodmanRuntime{}, system: "darwin"},
		{name: "a project of root", folder: "/root/project", engine: &PodmanRuntime{}, says: true},
		{name: "the home of root", folder: "/root", engine: &PodmanRuntime{}, says: true},
		{name: "another folder", folder: "/rooted", engine: &PodmanRuntime{}},
		{name: "a person", folder: "/root/project", engine: &PodmanRuntime{}, uid: 1001},
		{name: "beside the agents", folder: "/root/project", engine: &PodmanRuntime{}, beside: true},
		{name: "without containers", folder: "/root/project", engine: &BareExecRuntime{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			asPerson(t, c.uid, 0)
			on(t, cmp.Or(c.system, "linux"))
			if c.beside {
				inTheContainer(t)
			}
			r := &Runtime{containerRuntime: c.engine}
			if says := r.closedFolder(c.folder); (says != "") != c.says || c.says && !strings.Contains(says, "nothing of its folder "+c.folder+",") {
				t.Errorf("it says %q", says)
			}
		})
	}
	// It stands at the agent in the dashboard.
	engines(t, "yes", "yes")
	othersMayRun(t, true)
	asPerson(t, 0, 0)
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	info, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell", Cwd: "/root"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(info.Note, "It sees nothing of its folder /root,") {
		t.Errorf("at the agent stands %q", info.Note)
	}
}

// docker is taken without the agent image too. Its own error speaks of a repository that
// does not exist and of a login.
func TestWithoutTheAgentImageDockerSaysHowToBuildIt(t *testing.T) {
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.containerRuntime = &DockerRuntime{}
	engines(t, "yes", "yes")
	if err := r.canStart(); err != nil {
		t.Errorf("with the image: %v", err)
	}
	enginesDoing(t, map[string]string{"docker": `[ "$1" = image ] && echo "Error response from daemon: No such image: $3" >&2; [ "$1" != image ]`})
	if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: t.TempDir()}); err == nil || !strings.Contains(err.Error(), "build it with `docker build -t chepherd-agent:latest -f Dockerfile.agent .`") {
		t.Errorf("the answer is %v", err)
	}
	enginesDoing(t, map[string]string{"docker": `echo "Cannot connect to the Docker daemon" >&2; exit 1`})
	if err := r.canStart(); err != nil {
		t.Errorf("this is not about the image: %v", err)
	}
}

func TestTheCheckOfTheTools(t *testing.T) {
	const here = `case "$*" in *KernelVersion*) exec uname -r;; esac; ` // the kernel of docker is that of this machine
	for _, c := range []struct{ podman, docker, engine, says string }{
		{"exit 1", "exit 1", "", ""},
		{`[ "$1" = image ] || case "$*" in *" label=disable "*" --userns=keep-id "*) echo ok;; esac`, "exit 1", "podman", ""},
		{"exit 1", here + "echo ok", "docker", ""},
		{"exit 1", here + "echo something else", "docker", "something else"},
		{`[ "$1" = image ] || { echo 'no route to host' >&2; exit 7; }`, "exit 1", "podman", "no route to host"},
	} {
		enginesDoing(t, map[string]string{"podman": c.podman, "docker": c.docker})
		state := t.TempDir()
		engine, err := CheckTools(state)
		if engine != c.engine || (err != nil) != (c.says != "") || err != nil && !strings.Contains(err.Error(), c.says) {
			t.Errorf("podman does %q and docker %q: %q, %v", c.podman, c.docker, engine, err)
		}
		if left, err := os.ReadDir(state); err != nil || len(left) != 0 {
			t.Errorf("it leaves %v, %v", left, err)
		}
	}
	// It asks from the network that agents get, else it would say nothing about them.
	enginesDoing(t, map[string]string{"podman": `[ "$1" = image ] || case "$*" in *" --network a-net "*) echo ok;; esac`})
	t.Setenv("CHEPHERD_CONTAINER_NETWORK", "a-net")
	if engine, err := CheckTools(t.TempDir()); engine != "podman" || err != nil {
		t.Errorf("with a network of the person: %q, %v", engine, err)
	}
}

// The path of a state folder may be longer than that of a socket may be.
func TestTheSocketMayLieInALongFolder(t *testing.T) {
	engines(t, "yes", "yes")
	r := &Runtime{stateDir: filepath.Join(t.TempDir(), strings.Repeat("a-long-name/", 12)), containerRuntime: &PodmanRuntime{}}
	if err := r.ShareTools(func(addr string) error {
		ln, err := net.Listen("unix", strings.TrimPrefix(addr, "unix://"))
		if err == nil {
			t.Cleanup(func() { ln.Close() })
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(filepath.Join(r.stateDir, "tools", "mounted", "tools.sock")); err != nil || info.Mode().Type() != os.ModeSocket {
		t.Errorf("%v, %v", info, err)
	}
}

// An image that only docker has is of no use to podman, which was taken then because
// it was asked first. Its containers did not start.
func TestPodmanIsTakenOnlyWithAnImageOfItsOwn(t *testing.T) {
	for _, c := range []struct{ podman, docker, want string }{{"yes", "yes", "podman"}, {"", "yes", "docker"}} {
		engines(t, c.podman, c.docker)
		if got := DetectRuntime().Name(); got != c.want {
			t.Errorf("podman has the image: %q, docker: %q: took %s, want %s", c.podman, c.docker, got, c.want)
		}
	}
}

// The program of an agent is the one of the image, also when the person has one in another
// folder, as Claude's own installer makes it: no container has that folder. The number of the
// person has a name there, without which ssh does not work. The process with which the person
// signs in is no agent, but runs in such a container too.
func TestAnAgentRunsTheProgramOfTheImageAndHasAName(t *testing.T) {
	was := programInContainer
	programInContainer = programIn
	t.Cleanup(func() { programInContainer = was })
	asPerson(t, 1001, 100)
	home := t.TempDir()
	t.Setenv("HOME", home)
	put(t, filepath.Join(home, ".claude", ".credentials.json"), `{"claudeAiOauth":{"accessToken":"x","expiresAt":9999999999999}}`)
	for _, engine := range []ContainerRuntime{&PodmanRuntime{}, &DockerRuntime{}} {
		ran := filepath.Join(t.TempDir(), "ran")
		does := `case "$1" in run) echo "$(echo "$@" | tr '\n' ' ')" >> '` + ran + `'; exec sleep 3;; info) uname -r;; esac` // a briefing has lines
		enginesDoing(t, map[string]string{"podman": does, "docker": does, "claude": "exit 1"})
		here, err := exec.LookPath("claude")
		if err != nil {
			t.Fatal(err)
		}
		r, err := New(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(r.Close)
		r.containerRuntime, r.spawner = engine, &LocalRuntimeSpawner{cr: engine}
		if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", Cwd: t.TempDir()}); err != nil {
			t.Fatalf("%s: %v", engine.Name(), err)
		}
		_, stop, err := r.StartSignInHelper("claude-login-1", t.TempDir())
		if err != nil {
			t.Fatalf("%s: %v", engine.Name(), err)
		}
		t.Cleanup(stop)
		var lines []string
		for limit := time.Now().Add(10 * time.Second); len(lines) < 2 && time.Now().Before(limit); time.Sleep(20 * time.Millisecond) {
			b, _ := os.ReadFile(ran)
			lines = strings.Split(strings.TrimSpace(string(b)), "\n")
		}
		users := filepath.Join(r.stateDir, "agents-passwd")
		if len(lines) != 2 {
			t.Fatalf("%s runs %q", engine.Name(), lines)
		}
		for _, line := range lines {
			if !strings.Contains(line, " /usr/bin/claude") || strings.Contains(line, " "+here) {
				t.Errorf("%s does not run the program of the image: %s", engine.Name(), line)
			}
			if !strings.Contains(line, " -v "+users+":/etc/passwd:ro ") {
				t.Errorf("%s: the agent has no name: %s", engine.Name(), line)
			}
		}
		if names := got(t, users); !strings.Contains(names, "\nagent:x:1001:100:agent:/home/agent:/bin/bash\n") || !strings.HasPrefix(names, "root:x:0:0:") {
			t.Errorf("the names are %s", names)
		}
	}

	r := &Runtime{stateDir: t.TempDir(), containerRuntime: &DockerRuntime{}}
	for name, who := range map[string]func(t *testing.T){
		"the number of the image's user": func(t *testing.T) { asPerson(t, 1000, 1000) },
		"root, which an agent is not":    func(t *testing.T) { asPerson(t, 0, 0) },
		"beside the agents":              inTheContainer,
	} {
		t.Run(name, func(t *testing.T) {
			if who(t); len(r.withName(nil)) != 0 {
				t.Errorf("it gets %v", r.withName(nil))
			}
		})
	}
}

type oneContainer struct {
	*fakeContainerRuntime
	runs bool
}

func (c oneContainer) ProbeContainerRunning(string) (bool, string, error) { return c.runs, "", nil }

// When the process that leads to the tools ends and the agent goes on, the person hears of
// it once. Nobody hears of a process that ends with its container.
func TestThePersonHearsWhenAnAgentHasNoToolsAnyMore(t *testing.T) {
	was, toSay := endTime, startTime
	endTime, startTime = 50*time.Millisecond, time.Second
	t.Cleanup(func() { endTime, startTime = was, toSay })
	dir, err := os.MkdirTemp("", "s") // the path of a socket is short
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "ports.sock")
	put(t, socket, "") // of an earlier daemon, as each socket here is for the next one
	for _, c := range []struct {
		name  string
		info  SessionInfo
		runs  bool
		hears bool
		ends  bool // the agent, a moment after that process
	}{
		{name: "the agent goes on", runs: true, hears: true, info: SessionInfo{Note: "It is new."}},
		{name: "the container is gone"},
		{name: "the container is about to end", runs: true, ends: true},
		{name: "the agent has ended", runs: true, info: SessionInfo{Exited: true}},
		{name: "somebody stopped it", runs: true, info: SessionInfo{stopped: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, err := New(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(r.Close)
			r.containerRuntime = oneContainer{&fakeContainerRuntime{}, c.runs}
			if err := r.hearPorts(socket); err != nil {
				t.Fatal(err)
			}
			info, start := c.info, uuid.NewString()
			info.ID, info.Name, info.container = "id", "ann", "ann"
			r.mu.Lock()
			r.info["id"] = &info
			r.mu.Unlock()
			r.ports.Store(start, "id")
			says := func(start string) net.Conn {
				t.Helper()
				c, err := net.Dial("unix", socket)
				if err == nil {
					_, err = io.WriteString(c, start)
				}
				if err != nil {
					t.Fatal(err)
				}
				return c
			}
			// One that knows no start, or one that was said before, is sent away. What is
			// sent away has been read, so the real one was known before the second.
			sentAway := func(start string) {
				t.Helper()
				other := says(start)
				defer other.Close()
				_ = other.SetReadDeadline(time.Now().Add(5 * time.Second))
				if _, err := other.Read(make([]byte, 1)); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
					t.Errorf("%s is not sent away: %v", start, err)
				}
			}
			sentAway(uuid.NewString())
			process := says(start)
			for limit := time.Now().Add(5 * time.Second); time.Now().Before(limit); time.Sleep(5 * time.Millisecond) {
				if _, waits := r.ports.Load(start); !waits {
					break
				}
			}
			sentAway(start)
			if c.hears { // it lives longer than it may take to say its start, and that is no end
				time.Sleep(startTime)
			}
			time.Sleep(3 * endTime)
			if e := r.Events(0); len(e) != 0 {
				t.Errorf("it lives, and the person hears %v", e)
			}
			process.Close()
			if c.ends {
				time.Sleep(endTime / 5)
				r.mu.Lock()
				r.info["id"].Exited = true
				r.mu.Unlock()
			}
			for limit := time.Now().Add(5 * time.Second); c.hears && len(r.Events(0)) == 0 && time.Now().Before(limit); {
				time.Sleep(5 * time.Millisecond)
			}
			time.Sleep(4 * endTime)
			e := r.Events(0)
			r.mu.Lock()
			note := r.info["id"].Note
			r.mu.Unlock()
			if !c.hears {
				if len(e) != 0 || note != "" {
					t.Errorf("the person hears %v, %q", e, note)
				}
				return
			}
			const want = "It has no tools of Agenity any more, because a process in its container ended. Restart it."
			if len(e) != 1 || e[0].Kind != "tools-gone" || !strings.Contains(e[0].Body, `"ann": `+want) {
				t.Errorf("the person hears %v", e)
			}
			if note != "It is new. "+want {
				t.Errorf("at the agent stands %q", note)
			}
		})
	}
}
