package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strings"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
)

// The network of an agent's container, and its way to the tool server. That server
// listens on 127.0.0.1 where the daemon runs, and 127.0.0.1 of a container is another
// one. Facts decide between three cases, no name does:
//
//   - The daemon is in a container itself and podman's socket of the machine is mounted
//     there (scripts/start.sh, see besideAgents). The agents share its network.
//   - The containers run in a virtual machine (macOS, Docker Desktop, see nameInVM).
//     They have a name for 127.0.0.1 of this machine.
//   - Else the daemon and the containers are on one Linux. An agent has the network that
//     podman or docker gives to every container. The tool server listens on a socket too,
//     a file that is mounted into the container (ShareTools), and a small process there
//     hands its 127.0.0.1 on to that file (WithToolsPort).
//
// CHEPHERD_CONTAINER_NETWORK sets another network, CHEPHERD_MCP_URL another way.

const (
	toolsAt     = "/run/agenity" // the folder of the socket, in the container
	toolsSocket = "tools.sock"
	portsSocket = "ports.sock" // beside it, see hearPorts

	// WithToolsPortCommand is the subcommand that runs WithToolsPort, and with only the
	// path of a socket and a start HandToolsOn.
	WithToolsPortCommand = "with-tools-port"
)

var hostOS = goruntime.GOOS // for tests

// besideAgents says whether the daemon runs in a container beside those of the agents.
func besideAgents() bool {
	_, err := os.Stat(hostPodmanSocketPath)
	return err == nil
}

// agentNetwork returns the arguments of podman or docker for the network of an agent.
func agentNetwork() []string {
	if n := os.Getenv("CHEPHERD_CONTAINER_NETWORK"); n != "" {
		return []string{"--network", n}
	}
	if besideAgents() {
		return []string{"--network", "container:chepherd"}
	}
	return nil
}

// nameInVM is the name that containers have for this machine when podman or docker runs
// them in a virtual machine, and "" when they run on this machine.
func nameInVM(cr ContainerRuntime) string {
	switch cr.Name() {
	case "podman":
		if hostOS != "linux" {
			return "host.containers.internal"
		}
	case "docker":
		if hostOS != "linux" {
			return "host.docker.internal"
		}
		if on, _ := inTime("docker", "info", "--format", "{{.OperatingSystem}}"); strings.TrimSpace(on) == "Docker Desktop" {
			return "host.docker.internal"
		}
	}
	return ""
}

// bySocket says whether agents reach the tool server through the mounted socket.
func (r *Runtime) bySocket() bool {
	return !r.sharedHome() && r.inVM == "" && !besideAgents() && os.Getenv("CHEPHERD_MCP_URL") == ""
}

// ShareTools lets the tool server listen on the socket that is mounted into the
// containers of agents, when they need it. It takes calls as the port does, with the
// same credentials. When that does not work, the error says what to do, and so does the
// start of an agent.
func (r *Runtime) ShareTools(listen func(addr string) error) error {
	if !r.bySocket() {
		return nil
	}
	// The agents' user in the container can be another one than the daemon's (asDaemon), so
	// the file is open. The folder above the mounted one keeps the machine's others out.
	closed := filepath.Join(r.stateDir, "tools")
	mounted := filepath.Join(closed, "mounted")
	err := os.MkdirAll(mounted, 0o755)
	if err == nil {
		err = errors.Join(os.Chmod(closed, 0o700), os.Chmod(mounted, 0o755))
	}
	var dir *os.File
	if err == nil {
		dir, err = os.Open(mounted)
	}
	if err == nil {
		// The path of a socket may have 107 characters, that of a state folder more.
		in := fmt.Sprintf("/proc/self/fd/%d/", dir.Fd())
		if err = listen("unix://" + in + toolsSocket); err == nil {
			err = os.Chmod(in+toolsSocket, 0o666)
		}
		if err == nil {
			err = r.hearPorts(in + portsSocket)
		}
	}
	r.toolsDir, r.toolsErr = dir, err
	return r.canStart()
}

// canStart is nil when a container of an agent can work, else it says what to do.
func (r *Runtime) canStart() error {
	if r.toolsErr != nil && r.bySocket() {
		return fmt.Errorf("agents in containers cannot reach Agenity's tools, because no socket can be made in %s (%w): start Agenity with --state-dir and a folder on a local disk",
			filepath.Join(r.stateDir, "tools"), r.toolsErr)
	}
	if r.containerRuntime == nil || r.sharedHome() {
		return nil
	}
	engine := r.containerRuntime.Name()
	if exe := mountedProgram(); exe != "" && engine == "podman" && asDaemon(engine) == nil { // so this is root
		if is, err := os.Stat(exe); err == nil && is.Mode()&0o001 == 0 {
			return fmt.Errorf("an agent cannot run %s, because Agenity runs as root here and an agent never does: let other users run it, with `chmod 755 %s`", exe, exe)
		}
		// The mounts have the path of this machine, and the image has a /root too, a closed one.
		for _, path := range []string{exe, r.stateDir} {
			if strings.HasPrefix(path, "/root/") {
				return fmt.Errorf("Agenity runs as root here and an agent never does, so an agent in its container cannot reach %s: start Agenity as another user, or keep the program and the state folder (--state-dir) outside of /root", path)
			}
		}
	}
	if engine == "docker" { // podman is not taken without the image
		if _, err := inTime("docker", "image", "inspect", agentImage); err != nil && strings.Contains(strings.ToLower(err.Error()), "no such image") {
			return fmt.Errorf("docker does not have the image that agents run in: build it with `docker build -t %s -f Dockerfile.agent .` in the source of Agenity", agentImage)
		}
		info, _ := inTime("docker", "info", "--format", "{{.KernelVersion}} {{.SecurityOptions}}")
		kernel, options, _ := strings.Cut(strings.TrimSpace(info), " ")
		if here, _ := os.ReadFile("/proc/sys/kernel/osrelease"); r.bySocket() && kernel != "" && kernel != strings.TrimSpace(string(here)) {
			return fmt.Errorf("docker runs its containers on another machine or in a virtual one (Linux %s, here it is %s), where agents reach neither their files nor Agenity's tools: use a docker or podman that runs on this machine itself", kernel, strings.TrimSpace(string(here)))
		}
		// There the person is root in the container and every other user a stranger.
		if strings.Contains(options, "name=rootless") {
			return errors.New("docker runs without root here, and then an agent cannot write into its own home: use podman, or the docker service of the system")
		}
		if strings.Contains(options, "name=userns") { // likewise
			return errors.New("docker gives the users in its containers other numbers here (userns-remap), and then an agent cannot write into its own home: use podman, or a docker without userns-remap")
		}
		if uid, _ := daemonUser(); uid == 0 && hostOS == "linux" {
			return errors.New("Agenity runs as root here, and then an agent, which is never root, cannot write into its own home with docker: start Agenity as another user, one who may use docker")
		}
	}
	return nil
}

// closedFolder says that an agent sees nothing of its folder, and "" when it does. The
// folder has the path of this machine in the container, and /root is closed there too.
func (r *Runtime) closedFolder(cwd string) string {
	if r.containerRuntime.Name() != "podman" || hostOS != "linux" || asDaemon("podman") != nil || besideAgents() || !strings.HasPrefix(cwd+"/", "/root/") {
		return ""
	}
	return fmt.Sprintf("It sees nothing of its folder %s, because Agenity runs as root here and an agent never does. Give it a folder outside of /root, or start Agenity as another user.", cwd)
}

// hearPorts listens to the processes that open the port of the tools in the containers
// (WithToolsPort). Each one says which start it belongs to and holds its connection as
// long as it lives.
func (r *Runtime) hearPorts(socket string) error {
	_ = os.Remove(socket) // of an earlier daemon
	ln, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	toSay := startTime
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				time.Sleep(100 * time.Millisecond) // too many open files, for example
				continue
			}
			go r.hearPort(c, toSay)
		}
	}()
	return os.Chmod(socket, 0o666)
}

// startTime is how long such a process may take to say its start. Tests shorten it.
var startTime = 10 * time.Second

func (r *Runtime) hearPort(c net.Conn, toSay time.Duration) {
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(toSay))
	start := make([]byte, len(uuid.UUID{}.String()))
	if _, err := io.ReadFull(c, start); err != nil {
		return
	}
	// An agent can come here too. It knows no start but its own, which counts once.
	id, known := r.ports.LoadAndDelete(string(start))
	if !known {
		return
	}
	_ = c.SetReadDeadline(time.Time{}) // it says nothing more as long as it lives
	_, _ = c.Read(start)               // until that process ends
	r.portGone(id.(string))
}

// endTime is how long the end of a container may take to reach the daemon. Tests shorten it.
var endTime = 3 * time.Second

// portGone tells the person when an agent goes on without the process that leads to its
// tools. Mostly the whole container has ended, or is about to.
func (r *Runtime) portGone(id string) {
	time.Sleep(endTime)
	runs := func() *SessionInfo {
		if info := r.info[id]; info != nil && !info.Exited && !info.stopped && !r.stopping && !r.eventsClosed {
			return info
		}
		return nil
	}
	r.mu.Lock()
	info, container := runs(), ""
	if info != nil {
		container = info.container
	}
	r.mu.Unlock()
	if info == nil {
		return
	}
	if running, _, err := r.containerRuntime.ProbeContainerRunning(container); err != nil || !running {
		return
	}
	const what = "It has no tools of Agenity any more, because a process in its container ended. Restart it."
	r.mu.Lock()
	name := ""
	if info = runs(); info != nil {
		name, info.Note = info.Name, strings.TrimSpace(info.Note+" "+what)
	}
	r.mu.Unlock()
	if name != "" {
		r.tell(name, "tools-gone", fmt.Sprintf("agent %q: %s", name, what))
		r.broadcast()
	}
}

// withTools adds to the mounts and the command of an agent what it needs to reach the
// tool server through the socket. session is what hearPorts finds by the start, which
// nobody else can know.
func (r *Runtime) withTools(mounts []Mount, argv []string, session string) ([]Mount, []string) {
	if r.toolsDir == nil || !r.bySocket() {
		return mounts, argv
	}
	start := uuid.NewString()
	r.ports.Store(start, session)
	return append(mounts, Mount{r.toolsDir.Name(), toolsAt, "ro"}),
		append([]string{r.agentsProgram(), WithToolsPortCommand, mcpPortFromListenAddr(r.mcpListenAddr), toolsAt + "/" + toolsSocket, start}, argv...)
}

// programIn is where the agent image has the program of an agent. here is where one lies on
// this machine, perhaps: in the home of the person, for example, which no container has.
func programIn(agent agentcatalog.Agent, here string) string { return agent.Binary }

var programInContainer = programIn // the engines of most tests start the program here

// resolve returns the command of an agent and its environment.
func (r *Runtime) resolve(agent agentcatalog.Agent, args []string, set map[string]string) (argv, env []string) {
	argv, env = agent.Resolve(args, set)
	if !r.sharedHome() {
		argv[0] = programInContainer(agent, argv[0])
	}
	return argv, env
}

// withName gives the agent a name in its container when the image has none for its number
// (asDaemon): ssh, for one, does not work for a user without a name, and so neither does
// git over ssh.
func (r *Runtime) withName(mounts []Mount) []Mount {
	uid, gid := daemonUser()
	if uid == 1000 || asDaemon(r.containerRuntime.Name()) == nil {
		return mounts
	}
	path := filepath.Join(r.stateDir, "agents-passwd")
	users := fmt.Sprintf("root:x:0:0:root:/root:/bin/bash\nagent:x:%d:%d:agent:/home/agent:/bin/bash\nnobody:x:65534:65534:nobody:/nonexistent:/usr/sbin/nologin\n", uid, gid)
	if had, _ := os.ReadFile(path); string(had) != users {
		if err := os.WriteFile(path, []byte(users), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "runtime: agents have no name in their containers, so git over ssh does not work there: %v\n", err)
			return mounts
		}
	}
	return append(mounts, Mount{path, "/etc/passwd", "ro"})
}

// agentsProgram is where an agent finds this program.
func (r *Runtime) agentsProgram() string {
	if r.sharedHome() {
		exe, _ := os.Executable()
		return cmp.Or(exe, "chepherd")
	}
	return cmp.Or(mountedProgram(), "/usr/local/bin/chepherd") // the one in the agent image
}

// mountedProgram is the path of this program when containers get it mounted there (see
// mcpMounts), else "". A container cannot run the program of a Mac, podman on the
// machine does not see the one in the daemon's container, and an update can have
// removed it.
func mountedProgram() string {
	exe, err := os.Executable()
	if err == nil {
		_, err = os.Stat(exe)
	}
	if err != nil || hostOS != "linux" || besideAgents() {
		return ""
	}
	return exe
}

// WithToolsPort runs first in the container of an agent. It opens the port of the tool
// server on 127.0.0.1 there, leaves a process that hands each connection on to the
// mounted socket, and becomes the program of the agent. That program has a child from the
// start; none is known that waits until it has no child at all, which would be for ever.
func WithToolsPort(port, socket, start string, command []string) error {
	program, err := exec.LookPath(command[0])
	if err != nil {
		return err
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	switch {
	case errors.Is(err, syscall.EADDRINUSE):
		// With CHEPHERD_CONTAINER_NETWORK=host it is the port of the tool server itself, with
		// the network of another agent the one that this agent has opened.
		if !toolsAnswer(port) {
			return fmt.Errorf("another program has port %s in the network of this container, so the agent would have no tools of Agenity: end that program, or start Agenity with another port (--mcp-listen)", port)
		}
	case err != nil:
		return err
	default:
		f, err := ln.(*net.TCPListener).File()
		if err != nil {
			return err
		}
		self, err := os.Executable()
		if err != nil {
			return err
		}
		hand := exec.Command(self, WithToolsPortCommand, socket, start)
		hand.Env = []string{}
		hand.ExtraFiles = []*os.File{f}
		hand.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // Ctrl-C in the terminal is for the agent
		if err := hand.Start(); err != nil {
			return err
		}
	}
	return syscall.Exec(program, command, os.Environ())
}

const healthy = "ok\n" // what the tool server says on /mcp/healthz

// toolsAnswer says whether the tool server answers on that port here.
func toolsAnswer(port string) bool {
	resp, err := (&http.Client{Timeout: 10 * time.Second}).Get("http://" + net.JoinHostPort("127.0.0.1", port) + "/mcp/healthz")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	said, _ := io.ReadAll(io.LimitReader(resp.Body, 9))
	return resp.StatusCode == http.StatusOK && string(said) == healthy
}

// HandToolsOn is the process that WithToolsPort leaves. It got the open port as a file.
// It ends with the container.
func HandToolsOn(socket, start string) error {
	ln, err := net.FileListener(os.NewFile(3, "port"))
	if err != nil {
		return err
	}
	if alive, err := net.Dial("unix", filepath.Join(filepath.Dir(socket), portsSocket)); err == nil {
		defer alive.Close()
		_, _ = io.WriteString(alive, start) // see hearPorts
	}
	for {
		from, err := ln.Accept()
		if err != nil {
			time.Sleep(100 * time.Millisecond) // too many open files, for example
			continue
		}
		go func() {
			defer from.Close()
			to, err := net.Dial("unix", socket)
			if err != nil {
				return
			}
			defer to.Close()
			go func() {
				_, _ = io.Copy(to, from)
				_ = to.(*net.UnixConn).CloseWrite()
			}()
			_, _ = io.Copy(from, to)
		}()
	}
}

// CheckTools starts a container with the network of an agent and asks from there for an
// answer of this process, as an agent asks for its tools. It works in stateDir and
// removes what it made. engine is "" when agents run without containers.
func CheckTools(stateDir string) (engine string, err error) {
	var cr ContainerRuntime
	for _, c := range []ContainerRuntime{&PodmanRuntime{}, &DockerRuntime{}} {
		if c.Available() == nil {
			cr = c
			break
		}
	}
	if cr == nil {
		return "", nil
	}
	if _, err := os.Stat(stateDir); err != nil {
		stateDir = "" // no Agenity ran here yet
	}
	dir, err := os.MkdirTemp(stateDir, "check-tools-")
	if err != nil {
		return cr.Name(), err
	}
	defer os.RemoveAll(dir)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return cr.Name(), err
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, healthy) })}
	defer server.Close()
	go func() { _ = server.Serve(ln) }()
	r := &Runtime{stateDir: dir, containerRuntime: cr, inVM: nameInVM(cr), mcpListenAddr: ln.Addr().String()}
	if err := r.ShareTools(func(addr string) error {
		ln, err := net.Listen("unix", strings.TrimPrefix(addr, "unix://"))
		if err == nil {
			go func() { _ = server.Serve(ln) }()
		}
		return err
	}); err != nil {
		return cr.Name(), err
	}

	mounts, argv := r.withTools(nil, []string{"curl", "-sS", "--max-time", "10", strings.Replace(r.deriveAgentMCPURL(), "ws://", "http://", 1)}, "")
	command := []string{"docker"}
	if podman, ok := cr.(*PodmanRuntime); ok {
		command = podmanArgs()
		if err := podman.copyImage(); err != nil {
			return cr.Name(), err
		}
	}
	command = append(append(append(append(command, "run", "--rm"), noLabels...), asDaemon(cr.Name())...), agentNetwork()...)
	for _, m := range mounts {
		command = append(command, "-v", m.From+":"+m.At+":"+m.Mode)
	}
	if exe := mountedProgram(); exe != "" {
		command = append(command, "-v", exe+":"+exe+":ro")
	}
	out, err := inTime(append(append(command, "--entrypoint", argv[0], agentImage), argv[1:]...)...)
	if err == nil && strings.TrimSpace(out) != strings.TrimSpace(healthy) {
		err = fmt.Errorf("%s: %.200q in place of an answer", cr.Name(), out)
	}
	return cr.Name(), err
}
