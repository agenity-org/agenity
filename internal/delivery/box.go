package delivery

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
)

// What a round runs is code that an agent wrote, and it runs as the user of the daemon. So it runs
// in a box: a process of this program that takes the rights away before the first line of that code,
// and ends everything that it has started when the round is over (box_linux.go). Until a round has a
// container of its own (docs/adr/0030, point 6) this is what keeps it apart.

// BoxCommand is the command of this program that is the box.
const BoxCommand = "round-box"

const boxInside = "inside" // its second half, which turns into the program

// Spec is what runs in a box.
type Spec struct {
	Run   []string `json:"run"`
	Dir   string   `json:"dir"`
	Env   []string `json:"env"`   // all of it: nothing of the daemon's goes along
	Write []string `json:"write"` // the folders that are its own
	Read  []string `json:"read"`  // what it may read beside the programs of the system
	Ports []int    `json:"ports"` // of this computer that it does not reach: those of Agenity
	Must  bool     `json:"must"`  // it does not run where files or sockets cannot be kept from it
}

// Walls are what this computer can keep from the program in a box.
type Walls struct {
	Files   bool // all but Spec.Write, Spec.Read and the programs of the system, and the memory of other processes
	Sockets bool // those with a name in the file system, such as that of podman, and the keyring
	Ports   bool // Spec.Ports
	Signals bool // it cannot end a process outside
}

// Open names what is not kept from it, for a person.
func (w Walls) Open() (open []string) {
	for _, one := range []struct {
		closed bool
		name   string
	}{{w.Files, "your files"}, {w.Sockets, "programs that listen on a socket file"}, {w.Ports, "the ports of Agenity"}, {w.Signals, "ending other programs of yours"}} {
		if !one.closed {
			open = append(open, one.name)
		}
	}
	return open
}

// boxEnds is how long a box has to end all that runs in it, before it is ended itself.
const boxEnds = 15 * time.Second

// errNoBox is the exit code of a box that could not be built. No shell gives it by itself.
const errNoBox = 125

// ErrNoWalls says that a program did not run because nothing would keep it from the rest.
var ErrNoWalls = errors.New("this computer cannot keep the code of a round apart from your files. It needs Linux 5.13 or newer, with Landlock")

// runBox runs a program in a box and writes what it says to out. self is how this program is called.
// When ctx ends, all that the program has started ends, and the error is the cause of ctx.
func runBox(ctx context.Context, self []string, spec Spec, out io.Writer) (code int, err error) {
	if walls := WallsHere(); spec.Must && !(walls.Files && walls.Sockets) {
		return errNoBox, ErrNoWalls
	}
	text, err := json.Marshal(spec)
	if err != nil {
		return errNoBox, err
	}
	cmd := exec.CommandContext(ctx, self[0], append(append([]string(nil), self[1:]...), BoxCommand)...)
	cmd.Env = []string{} // the box has no use for any
	cmd.Dir = spec.Dir
	cmd.Stdout, cmd.Stderr = out, out
	// The box lives as long as this pipe is open. So it ends also when Agenity is killed.
	in, err := cmd.StdinPipe()
	if err != nil {
		return errNoBox, err
	}
	cmd.Cancel, cmd.WaitDelay = in.Close, boxEnds
	if err := cmd.Start(); err != nil {
		return errNoBox, err
	}
	_, writes := in.Write(append(text, '\n'))
	err = cmd.Wait()
	if ctx.Err() != nil {
		return errNoBox, context.Cause(ctx)
	}
	var ended *exec.ExitError
	if errors.As(err, &ended) {
		return ended.ExitCode(), nil
	}
	return cmd.ProcessState.ExitCode(), errors.Join(err, writes)
}

// boxEnv is the environment of a round. It is made from nothing: no token of the daemon or of an
// agent is in it. more goes last, so it wins.
func boxEnv(home, tmp, cache string, more ...string) []string {
	return append([]string{
		"PATH=/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin",
		"HOME=" + home, "TMPDIR=" + tmp, "USER=round", "LOGNAME=round", "SHELL=/bin/sh",
		"LANG=C.UTF-8", "TZ=UTC", "CI=true", "TERM=dumb", "NO_COLOR=1",
		// What was fetched once is kept for the next round of the same project.
		"XDG_CACHE_HOME=" + cache, "npm_config_cache=" + cache + "/npm", "GOMODCACHE=" + cache + "/go-mod", "GOFLAGS=-modcacherw",
		"npm_config_update_notifier=false", "UV_PYTHON_DOWNLOADS=never", "GOTELEMETRY=off",
	}, more...)
}

// proxies are the variables that say how to get to the network. An agent in a container gets the same.
func proxies(env []string) (some []string) {
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(name) {
		case "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY":
			some = append(some, kv)
		}
	}
	return some
}
