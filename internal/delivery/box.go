package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
)

// What a round runs is code that an agent wrote, and it runs as the user of the daemon. So it runs
// in a box: a process of this program that takes the rights away before the first line of that code,
// and ends everything that it has started when the round is over (box_linux.go). Where a round has a
// container of its own (docs/adr/0039) the same process runs in there, and tells how a step ended.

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
	// List are folders in which it may see what lies there by its name, all the way down, and read none of it.
	List  []string `json:"list,omitempty"`
	Ports []int    `json:"ports"` // of this computer that it does not reach: those of Agenity
	Must  bool     `json:"must"`  // it does not run where files or sockets cannot be kept from it
	// Screen is for a program that may open a window: it gets a display that nobody sees, where there is a program for one.
	Screen bool `json:"screen,omitempty"`

	// In a container of its own: Folder is the only one in which the program can write, Most is how
	// much may lie there and Left what the disk has to keep free, both in bytes. No socket file of
	// this computer is in there, so the program may open its own.
	Folder string `json:"folder,omitempty"`
	Most   int64  `json:"most,omitempty"`
	Left   int64  `json:"left,omitempty"`
	Memory int64  `json:"memory,omitempty"` // that the container has, in bytes

	// Keep are files that only lie in memory while the program runs: {keep} in Run is their folder, and KeepAs
	// names the variables that say where one of them is. Set are more variables. Both go only with boxKeys.
	Keep   map[string][]byte `json:"keep,omitempty"`
	KeepAs map[string]string `json:"keep_as,omitempty"`
	Set    map[string][]byte `json:"set,omitempty"`
}

// ending is how a step ended. Our own program tells it, and not the one that ran.
type ending struct {
	Code int `json:"-"` // below 0 when the step ended the program that ran it
	// Limit is what ended it: limitMemory, limitDisk, or limitFull and limitComputer when the disk or
	// the memory of the whole computer was used up. limitUnclear is one of both memories, and nobody can say
	// which.
	Limit string `json:"limit,omitempty"`
	Fault string `json:"fault,omitempty"` // the box could not be built
}

const (
	limitTime     = "time"
	limitMemory   = "memory"
	limitDisk     = "disk"
	limitFull     = "full"
	limitComputer = "computer"
	limitUnclear  = "unclear"
)

// errNoEnd: what a step has left running would change the files of the next one, so then nobody knows
// what comes out. AppArmor can forbid each signal in a container, see places.Podman.
var errNoEnd = errors.New("what the step has started cannot be ended")

// read is an ending out of the exit code and what our program said on its own way.
func readEnding(code int, said string) (e ending, err error) {
	if said = strings.TrimSpace(said); said != "" && json.Unmarshal([]byte(said), &e) != nil {
		e.Fault = said
	}
	e.Code = code
	switch e.Fault {
	case "":
		return e, nil
	case errNoEnd.Error():
		return e, errNoEnd
	}
	return e, errors.New(e.Fault)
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

// ErrNotBeside says that a program did not run because this installation gives it a container of its own, or nothing.
var ErrNotBeside = errors.New("in this installation the code of a project runs only in a container of its own")

// runBox runs a program in a box and writes what it says to out. self is how this program is called.
// When ctx ends, all that the program has started ends, and the error is the cause of ctx.
func runBox(ctx context.Context, self []string, spec Spec, out io.Writer) (ending, error) {
	none := ending{Code: errNoBox}
	if apart.Only() { // whoever asks, this is where a program of a project begins beside Agenity
		return none, ErrNotBeside
	}
	if walls := WallsHere(); spec.Must && !(walls.Files && walls.Sockets) {
		return none, ErrNoWalls
	}
	text, err := json.Marshal(spec)
	if err != nil {
		return none, err
	}
	cmd := exec.CommandContext(ctx, self[0], append(append([]string(nil), self[1:]...), BoxCommand)...)
	cmd.Env = []string{} // the box has no use for any
	cmd.Dir = spec.Dir
	var said bytes.Buffer // our own program alone writes there
	cmd.Stdout, cmd.Stderr = out, &said
	// The box lives as long as this pipe is open. So it ends also when Agenity is killed.
	in, err := cmd.StdinPipe()
	if err != nil {
		return none, err
	}
	cmd.Cancel, cmd.WaitDelay = in.Close, boxEnds
	if err := cmd.Start(); err != nil {
		return none, err
	}
	_, writes := in.Write(append(text, '\n'))
	err = cmd.Wait()
	if ctx.Err() != nil {
		return none, context.Cause(ctx)
	}
	if ended := (*exec.ExitError)(nil); err != nil && !errors.As(err, &ended) || err == nil && writes != nil {
		return none, errors.Join(err, writes)
	}
	return readEnding(cmd.ProcessState.ExitCode(), said.String())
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
		// The box may not read what a computer has set for all its people, and git ends where it is refused.
		"GIT_CONFIG_NOSYSTEM=1",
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
