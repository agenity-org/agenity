package runtime

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// fetchLimit is how long a fetch may take in all. Git ends itself earlier when the
// server says nothing.
const fetchLimit = 10 * time.Minute

// freshClone is how long nobody asks again whether a clone is old: a team starts
// together, and one fetch is enough for it.
const freshClone = 10 * time.Second

// fetchNews only gets what is new on the server: the branches as they are there
// (origin/main). No file, no branch and no commit of those who work in the clone
// changes, and nobody is asked for anything.
var fetchNews = []string{
	"git", "-c", "http.lowSpeedLimit=1", "-c", "http.lowSpeedTime=120",
	"fetch", "--quiet", "--no-auto-maintenance", "--no-write-fetch-head", "--no-recurse-submodules", "origin",
}

var fetchAsksNobody = []string{"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "GIT_SSH_COMMAND=ssh -o BatchMode=yes"}

// newsAreDue is true once for all who start together.
func (r *Runtime) newsAreDue(clone string, now time.Time) bool {
	last, asked := r.fetched.LoadOrStore(clone, now)
	return !asked || now.Sub(last.(time.Time)) >= freshClone && r.fetched.CompareAndSwap(clone, last, now)
}

// fetchClone gets what is new for the clone in which an agent has started, so that
// the agent sees how old its files are. An agent writes the settings of the clone,
// and git runs what they name. So this git runs where the agent runs, with the
// environment of the agent and not with that of the daemon.
func (r *Runtime) fetchClone(info *SessionInfo, name, folder string, env []string) {
	clone, ok := r.cloneOf(folder)
	if !ok || info.AgentID == itselfID { // that one has an empty folder
		return
	}
	if !r.newsAreDue(clone, time.Now()) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), fetchLimit+10*time.Second)
	defer cancel()
	command := fetchNews
	if !r.sharedHome() {
		command = podmanArgs()
		if r.containerRuntime.Name() == "docker" {
			command = []string{"docker"}
		}
		command = append(command, "exec")
		for _, v := range fetchAsksNobody {
			command = append(command, "-e", v)
		}
		// Who ends podman does not end what runs in the container: the limit is there.
		command = append(command, containerNamePrefix(r.instanceUUID)+cmp.Or(info.container, name),
			"timeout", "-k", "5", strconv.Itoa(int(fetchLimit.Seconds())))
		command = append(command, fetchNews...)
	}
	cmd := exec.CommandContext(ctx, command[0], command[1:]...)
	if r.sharedHome() {
		cmd.Dir, cmd.Env = clone, append(append([]string(nil), env...), fetchAsksNobody...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} // no terminal to ask in
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	}
	said := &lastWords{}
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = said, said, 5*time.Second
	if err := cmd.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: %s works in a clone whose news could not be fetched: %v %s\n", name, err, withoutLogins(said.plain(), env))
	}
}

// withoutLogins is a text without the passwords for git that an environment has.
func withoutLogins(text string, env []string) string {
	for _, v := range env {
		if name, login, _ := strings.Cut(v, "="); strings.HasPrefix(name, "AGENITY_GIT_") {
			if _, password, _ := strings.Cut(login, ":"); password != "" {
				text = strings.ReplaceAll(text, password, "…")
			}
		}
	}
	return text
}
