package runtime

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// Programs that are no agents and that Agenity starts for itself, such as the small models that
// listen and speak (voice.go). Where one runs is behind one interface: whoever needs a program
// asks StartProgram and learns nothing about containers.

// RunningProgram is one that StartProgram has started.
type RunningProgram struct {
	Address string          // such as http://127.0.0.1:41234
	Key     string          // it answers only to calls with this one
	Kept    string          // the folder with what it fetches once, "" where nobody here can look into it
	Ended   <-chan struct{} // closed when it does not run any more
	Why     func() string   // the reason for that, in words
	Stop    func()          // comes back when it has ended
	Waits   func() string   // nil, or what it still waits for, in words, "" once it can work
	// At says Address and Key where they are known only after the start, else nil.
	At func() (address, key string)
}

// Where is where it answers, and the key that it wants to see.
func (p *RunningProgram) Where() (address, key string) {
	if p.At != nil {
		return p.At()
	}
	return p.Address, p.Key
}

// programStarter starts programs in one kind of place.
type programStarter interface {
	// missing says in one line why it cannot start this one, "" when it can.
	missing(name string, o register.ProgramOrder) string
	// start comes back when the program runs. It may still take a while until it answers. ctx is
	// for the start only.
	start(ctx context.Context, name string, o register.ProgramOrder) (*RunningProgram, error)
}

// StartProgram starts a program in a place of the register. Of each name there is one: what is
// left of an earlier one is removed first.
func (r *Runtime) StartProgram(ctx context.Context, place, name string, o register.ProgramOrder) (*RunningProgram, error) {
	if why := r.NoProgram(place, name, o); why != "" {
		return nil, errors.New(why)
	}
	return r.starter(place).start(ctx, name, o)
}

// starter is who starts programs in a place: at a connector that is a rented computer.
func (r *Runtime) starter(place string) programStarter {
	if s := r.programs[place]; s != nil {
		return s
	}
	if _, is := register.Current().Connector(place); is {
		return rented{r}
	}
	return nil
}

// NoProgram says in one line why StartProgram cannot start this one there, "" when it can.
func (r *Runtime) NoProgram(place, name string, o register.ProgramOrder) string {
	starter := r.starter(place)
	if starter == nil {
		return "Agenity cannot start a program there."
	}
	return starter.missing(name, o)
}

// onCluster are the programs of a cluster. Agenity has no right to start any there: the
// installation has set them up beside it (voice.small of the Helm chart), and they run already.
type onCluster struct{}

// address is that of a program such as voice-small, "" when the installation has none.
func (onCluster) address(name string) string {
	return os.Getenv("CHEPHERD_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_")) + "_URL")
}

func (c onCluster) missing(name string, _ register.ProgramOrder) string {
	if c.address(name) == "" {
		return "It is not set up on this cluster. Whoever runs this Agenity can switch it on in the Helm chart (voice.small.enabled)."
	}
	return ""
}

func (c onCluster) start(_ context.Context, name string, _ register.ProgramOrder) (*RunningProgram, error) {
	// The cluster starts it again when it ends. Only the Pod of Agenity gets to it, so no key.
	return &RunningProgram{Address: c.address(name), Ended: make(chan struct{}), Why: func() string { return "" }, Stop: func() {}}, nil
}

// besideAgenity starts programs in containers on this machine, with the podman or docker of
// the agents. Only this machine reaches them, and only with their key.
type besideAgenity struct {
	r  *Runtime
	mu sync.Mutex
	is *engineFacts
}

// engineFacts are those of the machine where the containers run. That can be a virtual one.
type engineFacts struct {
	cores, memoryMiB int
	more             string // podman: what it can limit; docker: how it separates containers
}

const (
	fetchTime = 20 * time.Minute // for the image, over a slow line
	askTime   = 10 * time.Second
)

// command calls podman or docker. Ctrl-C in the terminal of the daemon does not reach it:
// the daemon ends the programs itself.
func (b *besideAgenity) command(ctx context.Context, env []string, args ...string) (string, error) {
	command := []string{b.r.containerRuntime.Name()}
	if command[0] == "podman" {
		command = podmanArgs()
	}
	command = append(command, args...)
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	cmd.Env = append(os.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.WaitDelay = time.Second
	var out, said strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &said
	err := cmd.Run()
	if ctx.Err() != nil {
		err = errNoReply
	}
	if err != nil {
		lines := strings.Split(strings.TrimSpace(said.String()), "\n")
		err = fmt.Errorf("%s: %s", command[0], cmp.Or(lines[len(lines)-1], err.Error()))
	}
	return strings.TrimSpace(out.String()), err
}

func (b *besideAgenity) facts() (engineFacts, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.is != nil {
		return *b.is, nil
	}
	format := "{{.Host.CPUs}} {{.Host.MemTotal}} {{.Host.CgroupControllers}}"
	if b.r.containerRuntime.Name() == "docker" {
		format = "{{.NCPU}} {{.MemTotal}} {{.SecurityOptions}}"
	}
	ctx, cancel := context.WithTimeout(context.Background(), askTime)
	defer cancel()
	out, err := b.command(ctx, nil, "info", "--format", format)
	if err != nil {
		return engineFacts{}, err
	}
	f := strings.SplitN(out+"  ", " ", 3)
	cores, _ := strconv.Atoi(f[0])
	bytes, _ := strconv.ParseInt(f[1], 10, 64)
	b.is = &engineFacts{cores, int(bytes >> 20), f[2]}
	return *b.is, nil
}

func (b *besideAgenity) missing(_ string, o register.ProgramOrder) string {
	if b.r.containerRuntime == nil || b.r.sharedHome() {
		return "Agenity works without containers here, so it cannot start one. Whoever runs this Agenity can start such a service beside it and enter its address."
	}
	is, err := b.facts()
	if err != nil {
		return fmt.Sprintf("It runs in a container, and %s does not answer.", b.r.containerRuntime.Name())
	}
	if is.memoryMiB > 0 && is.memoryMiB < o.MemoryMiB {
		return fmt.Sprintf("This machine has %.1f GB of memory. It needs %.1f GB.", float64(is.memoryMiB)/1024, float64(o.MemoryMiB)/1024)
	}
	return ""
}

// asOwner gives a program the number of whoever owns the folder that it keeps. podman without
// root and docker without root make root in the container that person already.
func (b *besideAgenity) asOwner(is engineFacts) []string {
	uid, gid := daemonUser()
	docker := b.r.containerRuntime.Name() == "docker"
	if !besideAgents() && (hostOS != "linux" || !docker || strings.Contains(is.more, "name=rootless")) {
		return nil
	}
	return []string{"--user", fmt.Sprintf("%d:%d", uid, gid)}
}

func (b *besideAgenity) start(ctx context.Context, name string, o register.ProgramOrder) (*RunningProgram, error) {
	is, err := b.facts()
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(b.r.stateDir, "programs", name)
	kept, settings := filepath.Join(dir, "kept"), filepath.Join(dir, "settings")
	if err := os.MkdirAll(kept, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(settings, []byte(o.Settings.Text), 0o600); err != nil {
		return nil, err
	}
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	key := rand.Text()
	container := "agenity-" + name + "-" + b.r.instanceUUID
	cores := o.Cores
	if is.cores > 0 {
		cores = min(cores, is.cores)
	}

	// Nothing of what it says is kept: it could repeat what a person said.
	args := append([]string{"run", "-d", "--name", container, "--log-driver", "none", "--no-healthcheck",
		"--cap-drop", "all", "--security-opt", "no-new-privileges", "--read-only", "--tmpfs", "/tmp"}, noLabels...)
	host := "0.0.0.0" // of its own network, of which this machine opens one port to itself
	if besideAgents() {
		host = "127.0.0.1"
		args = append(args, "--network", "container:chepherd")
	} else {
		args = append(args, "-p", fmt.Sprintf("127.0.0.1:%d:%d", port, port))
	}
	args = append(args, b.asOwner(is)...)
	// podman without root can set only the limits that the system hands on to a person, and
	// refuses to start with another one.
	limits := func(what string) bool {
		return b.r.containerRuntime.Name() == "docker" || slices.Contains(strings.Fields(strings.Trim(is.more, "[] ")), what)
	}
	if limits("memory") {
		args = append(args, "--memory", fmt.Sprintf("%dm", o.MemoryMiB))
	}
	if limits("cpu") {
		args = append(args, "--cpus", strconv.Itoa(cores))
	}
	if o.Keeps != "" {
		args = append(args, "-v", toHostPath(kept)+":"+o.Keeps+":rw")
	}
	if o.Settings.At != "" {
		args = append(args, "-v", toHostPath(settings)+":"+o.Settings.At+":ro")
	}
	for name, value := range o.Env {
		args = append(args, "-e", name+"="+value)
	}
	args = append(args, "-e", o.KeyEnv, o.Image) // the value of the key comes from the environment
	say := strings.NewReplacer("{host}", host, "{port}", strconv.Itoa(port), "{cores}", strconv.Itoa(cores))
	for _, a := range o.Args {
		args = append(args, say.Replace(a))
	}

	remove := func() {
		ctx, cancel := context.WithTimeout(context.Background(), askTime)
		defer cancel()
		_, _ = b.command(ctx, nil, "rm", "-f", container)
	}
	remove()
	ctx, cancel := context.WithTimeout(ctx, fetchTime)
	defer cancel()
	if _, err := b.command(ctx, []string{o.KeyEnv + "=" + key}, args...); err != nil {
		remove()
		return nil, err
	}

	ended, why := make(chan struct{}), ""
	go func() {
		defer close(ended)
		why = b.untilItEnds(container, o)
	}()
	var once sync.Once
	return &RunningProgram{
		Address: fmt.Sprintf("http://127.0.0.1:%d", port), Key: key, Kept: kept, Ended: ended,
		Why: func() string { <-ended; return why },
		Stop: func() {
			once.Do(func() {
				ctx, cancel := context.WithTimeout(context.Background(), askTime)
				defer cancel()
				_, _ = b.command(ctx, nil, "stop", "-t", "2", container)
				remove()
				select {
				case <-ended:
				case <-ctx.Done(): // podman or docker hangs
				}
			})
		},
	}, nil
}

// untilItEnds waits for the end of a container and says why it ended.
func (b *besideAgenity) untilItEnds(container string, o register.ProgramOrder) string {
	for {
		_, _ = b.command(context.Background(), nil, "wait", container)
		ctx, cancel := context.WithTimeout(context.Background(), askTime)
		out, err := b.command(ctx, nil, "inspect", "--format", "{{.State.Running}} {{.State.OOMKilled}} {{.State.ExitCode}}", container)
		cancel()
		is := strings.Fields(out)
		switch {
		case err != nil || len(is) != 3:
			return "Its container is gone."
		case is[0] == "true": // only the waiting broke off
			time.Sleep(time.Second)
		case is[1] == "true":
			return fmt.Sprintf("It ran out of memory. It gets %.1f GB.", float64(o.MemoryMiB)/1024)
		default:
			return fmt.Sprintf("Its program ended with code %s.", is[2])
		}
	}
}

// freePort is a port of this machine that nobody has at the moment.
func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port, nil
}
