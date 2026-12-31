//go:build linux

// Package podmantest stands in for podman where there is none. It takes the arguments apart as
// strictly as podman does, and a flag that it does not know is a fault, so a test sees a wrong
// order. A container of it is a process in a folder of its own: it has no walls, no network of its
// own and no limits. Those are proven with the real podman, in the job "boxes" of ci.yml.
package podmantest

import (
	"errors"
	"fmt"
	"io/fs"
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

	"golang.org/x/sys/unix"
)

// Command is the first argument with which a test program becomes the stand-in: its TestMain calls
// Main then.
const Command = "podman-stand-in"

const stateVariable = "AGENITY_PODMAN_STANDIN"

// Engine is a podman with its containers in a folder.
type Engine struct {
	t   testing.TB
	Dir string
}

// New makes one that has an image. env is the environment of that image.
func New(t testing.TB, env ...string) *Engine {
	t.Helper()
	e := &Engine{t, Folder(t)}
	t.Setenv(stateVariable, e.Dir)
	e.Put("facts", "8 17179869184 [cpu io memory pids]")
	e.Put("image", "sha256:0123456789ab 1")
	e.Put("env", strings.Join(env, "\n"))
	if err := os.Mkdir(filepath.Join(e.Dir, "containers"), 0o755); err != nil {
		t.Fatal(err)
	}
	return e
}

// Folder is where the containers lie. A job may write in /tmp, which a real container has for itself.
// These have it in common, so none of them may lie there: the others could reach it. t.TempDir is
// there on most computers.
func Folder(t testing.TB) string {
	t.Helper()
	home, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	err = os.MkdirAll(home, 0o700)
	dir, e := os.MkdirTemp(home, "agenity-stand-in-")
	if err := errors.Join(err, e); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := removes(dir); err != nil {
			t.Error(err)
		}
	})
	return dir
}

// removes takes a folder away in which a job has shut some, as podman can.
func removes(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(at string, e fs.DirEntry, _ error) error {
		if e != nil && e.IsDir() {
			_ = os.Chmod(at, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

// Call is how the engine is called.
func (e *Engine) Call() []string {
	me, err := os.Executable()
	if err != nil {
		e.t.Fatal(err)
	}
	return []string{me, Command}
}

// Put changes what it knows: "facts" is what podman info says, "image" the ID and the label of the
// image, "fault" what each call ends with, and "locked" what looking at the image ends with. An empty
// text takes it away.
func (e *Engine) Put(name, text string) {
	e.t.Helper()
	at := filepath.Join(e.Dir, name)
	if text == "" {
		_ = os.Remove(at)
		return
	}
	if err := errors.Join(os.WriteFile(at+".new", []byte(text), 0o644), os.Rename(at+".new", at)); err != nil {
		e.t.Fatal(err)
	}
}

// Calls are the arguments of each call, one line each.
func (e *Engine) Calls() []string {
	text, _ := os.ReadFile(filepath.Join(e.Dir, "calls"))
	return strings.Split(strings.TrimSpace(string(text)), "\n")
}

// Left are the containers that are there.
func (e *Engine) Left() (names []string) {
	all, _ := os.ReadDir(filepath.Join(e.Dir, "containers"))
	for _, one := range all {
		names = append(names, one.Name())
	}
	return names
}

// Main is the stand-in. It returns the exit code.
func Main(args []string) int {
	dir := os.Getenv(stateVariable)
	if dir == "" { // the test that made it is over, and what comes late may write nowhere else
		fmt.Fprintln(os.Stderr, "Error: this stand-in has no folder any more")
		return 125
	}
	if f, err := os.OpenFile(filepath.Join(dir, "calls"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644); err == nil {
		_, _ = fmt.Fprintln(f, strings.Join(args, " "))
		_ = f.Close()
	}
	code, err := 125, error(nil)
	if fault := read(dir, "fault"); fault != "" {
		err = errors.New(fault)
	} else if len(args) == 0 {
		err = errors.New("missing command")
	} else {
		switch args[0] {
		case "info":
			code, err = info(dir, args[1:])
		case "image":
			code, err = image(dir, args[1:])
		case "run":
			code, err = run(dir, args[1:])
		case "ps":
			code, err = ps(dir, args[1:])
		case "rm":
			code, err = remove(dir, args[1:])
		default:
			err = fmt.Errorf("unrecognized command `podman %s`", args[0])
		}
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "Error: "+err.Error())
		return max(code, 1)
	}
	return code
}

func read(dir, name string) string {
	text, _ := os.ReadFile(filepath.Join(dir, name))
	return strings.TrimSpace(string(text))
}

// flags takes the flags off the front of the arguments. known has each one that this command of
// podman has: true when a value follows.
func flags(args []string, known map[string]bool) (got map[string][]string, rest []string, err error) {
	got = map[string][]string{}
	for len(args) > 0 && strings.HasPrefix(args[0], "-") {
		name, value, with := strings.Cut(args[0], "=")
		args = args[1:]
		takes, is := known[name]
		if !is {
			return nil, nil, fmt.Errorf("unknown flag: %s", name)
		}
		if takes && !with {
			if len(args) == 0 {
				return nil, nil, fmt.Errorf("flag needs an argument: %s", name)
			}
			value, args = args[0], args[1:]
		}
		got[name] = append(got[name], value)
	}
	return got, args, nil
}

func one(got map[string][]string, name string) string {
	if all := got[name]; len(all) > 0 {
		return all[len(all)-1]
	}
	return ""
}

func info(dir string, args []string) (int, error) {
	got, rest, err := flags(args, map[string]bool{"--format": true})
	if err != nil || len(rest) > 0 || one(got, "--format") != "{{.Host.CPUs}} {{.Host.MemTotal}} {{.Host.CgroupControllers}}" {
		return 125, fmt.Errorf("the stand-in does not know this call of info: %q: %v", args, err)
	}
	fmt.Println(read(dir, "facts"))
	return 0, nil
}

func image(dir string, args []string) (int, error) {
	if len(args) == 2 && args[0] == "exists" { // podman says it with the code alone
		if read(dir, "image") == "" {
			return 1, nil
		}
		return 0, nil
	}
	if locked := read(dir, "locked"); locked != "" {
		return 125, errors.New(locked)
	}
	if len(args) != 4 || args[0] != "inspect" || args[1] != "--format" || args[2] != `{{.Id}} {{index .Labels "org.agenity.box"}}` {
		return 125, fmt.Errorf("the stand-in does not know this call of image: %q", args)
	}
	is := read(dir, "image")
	if is == "" {
		return 125, fmt.Errorf("%s: image not known", args[3])
	}
	fmt.Println(is)
	return 0, nil
}

// ofRun are the flags of podman run that the order of a box has, as podman 3.4 and 5 know them.
var ofRun = map[string]bool{
	"--interactive": false, "--rm": false, "--read-only": false, "--no-healthcheck": false, "--http-proxy": false,
	"--name": true, "--label": true, "--pull": true, "--log-driver": true, "--network": true, "--hostname": true, "--cap-drop": true,
	"--tmpfs": true, "--volume": true, "--workdir": true, "--stop-signal": true, "--timeout": true, "--entrypoint": true, "--env": true,
	"--annotation": true, "--memory": true, "--memory-swap": true, "--shm-size": true, "--cpus": true, "--cpu-shares": true, "--pids-limit": true,
}

func run(dir string, args []string) (int, error) {
	got, rest, err := flags(args, ofRun)
	if err != nil {
		return 125, err
	}
	facts := strings.Fields(strings.Trim(strings.SplitN(read(dir, "facts"), " ", 3)[2], "[]"))
	for flag, needs := range map[string]string{"--memory": "memory", "--memory-swap": "memory", "--cpus": "cpu", "--cpu-shares": "cpu", "--pids-limit": "pids"} {
		if len(got[flag]) > 0 && !slices.Contains(facts, needs) {
			return 126, fmt.Errorf("OCI runtime error: the requested cgroup controller `%s` is not available", needs)
		}
	}
	id, _, _ := strings.Cut(read(dir, "image"), " ")
	name := one(got, "--name")
	seconds, bad := strconv.Atoi(one(got, "--timeout"))
	switch {
	case len(rest) == 0 || rest[0] != id:
		return 125, fmt.Errorf("the image is not called by its ID: %q", rest)
	case name == "" || bad != nil || seconds < 1:
		return 125, errors.New("a box without a name or an end")
	case one(got, "--volume") != one(got, "--workdir") || !strings.HasPrefix(one(got, "--volume"), "/") || strings.Contains(one(got, "--volume"), ":"):
		return 125, fmt.Errorf("something of this computer is in the box: %q", got["--volume"])
	case one(got, "--network") != "none" || one(got, "--http-proxy") != "false" || len(got["--read-only"]) == 0 || one(got, "--cap-drop") != "all":
		return 125, errors.New("the box is not shut")
	}
	at := filepath.Join(dir, "containers", name)
	if err := os.Mkdir(at, 0o755); err != nil {
		return 125, fmt.Errorf("creating container storage: the container name %q is already in use", name)
	}
	if len(got["--rm"]) > 0 {
		defer removes(at)
	}
	home := filepath.Join(at, "home")
	if err := os.Mkdir(home, 0o755); err != nil {
		return 125, err
	}
	if err := os.WriteFile(filepath.Join(at, "label"), []byte(strings.Join(got["--label"], "\n")), 0o644); err != nil {
		return 125, err
	}
	me, err := os.Executable()
	if err != nil {
		return 125, err
	}
	cmd := exec.Command(me, rest[1:]...)
	cmd.Dir = home
	cmd.Env = append([]string{"PATH=/usr/local/bin:/usr/bin:/bin", "HOME=" + home}, strings.Fields(read(dir, "env"))...)
	if race := os.Getenv("GORACE"); race != "" { // the first process of a container is this program too
		cmd.Env = append(cmd.Env, "GORACE="+race)
	}
	for _, name := range got["--env"] {
		if strings.Contains(name, "=") {
			return 125, errors.New("a value stands in the arguments, where everybody reads it")
		}
		if value, is := os.LookupEnv(name); is {
			cmd.Env = append(cmd.Env, name+"="+value)
		}
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return Contain(cmd, time.Duration(seconds)*time.Second, func() error {
		return os.WriteFile(filepath.Join(at, "pid"), []byte(strconv.Itoa(cmd.Process.Pid)), 0o644)
	})
}

// Contain runs the first process of a container. All that it starts ends with it, and it ends when
// this program is asked to, or after lasts. began can be nil.
func Contain(cmd *exec.Cmd, lasts time.Duration, began func() error) (int, error) {
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return 125, err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return 127, err
	}
	if began != nil {
		if err := began(); err != nil {
			return 125, err
		}
	}
	ends := make(chan os.Signal, 1)
	signal.Notify(ends, syscall.SIGTERM, syscall.SIGINT)
	go func() {
		select {
		case <-ends:
		case <-time.After(lasts):
		}
		_ = cmd.Process.Kill()
	}()
	_ = cmd.Wait()
	code := cmd.ProcessState.ExitCode()
	if code < 0 {
		code = 137
	}
	for {
		for _, pid := range children(os.Getpid()) {
			_ = syscall.Kill(pid, syscall.SIGKILL)
		}
		if _, err := syscall.Wait4(-1, nil, 0, nil); errors.Is(err, syscall.ECHILD) {
			return code, nil
		}
	}
}

func children(of int) (all []int) {
	text, _ := os.ReadFile(fmt.Sprintf("/proc/%d/task/%d/children", of, of))
	procs, _ := filepath.Glob(fmt.Sprintf("/proc/%d/task/*/children", of))
	for _, at := range procs {
		more, _ := os.ReadFile(at)
		text = append(append(text, ' '), more...)
	}
	for _, one := range strings.Fields(string(text)) {
		if pid, err := strconv.Atoi(one); err == nil && !slices.Contains(all, pid) {
			all = append(all, pid)
		}
	}
	return all
}

func ps(dir string, args []string) (int, error) {
	got, rest, err := flags(args, map[string]bool{"--all": false, "--filter": true, "--format": true})
	label, is := strings.CutPrefix(one(got, "--filter"), "label=")
	if err != nil || len(rest) > 0 || !is || one(got, "--format") != "{{.Names}}" || len(got["--all"]) == 0 {
		return 125, fmt.Errorf("the stand-in does not know this call of ps: %q: %v", args, err)
	}
	all, _ := os.ReadDir(filepath.Join(dir, "containers"))
	for _, one := range all {
		if slices.Contains(strings.Split(read(filepath.Join(dir, "containers", one.Name()), "label"), "\n"), label) {
			fmt.Println(one.Name())
		}
	}
	return 0, nil
}

func remove(dir string, args []string) (int, error) {
	got, rest, err := flags(args, map[string]bool{"--force": false, "--volumes": false, "--ignore": false})
	if err != nil || len(rest) != 1 || len(got["--force"]) == 0 || len(got["--volumes"]) == 0 {
		return 125, fmt.Errorf("the stand-in does not know this call of rm: %q: %v", args, err)
	}
	at := filepath.Join(dir, "containers", rest[0])
	if _, err := os.Stat(at); err != nil {
		if len(got["--ignore"]) == 0 {
			return 1, fmt.Errorf("no container with name or ID %q found: no such container", rest[0])
		}
		return 0, nil
	}
	if pid, err := strconv.Atoi(read(at, "pid")); err == nil {
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}
	for range 200 { // the one that runs it removes it, unless that is gone
		if _, err := os.Stat(at); err != nil {
			return 0, nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return 0, removes(at)
}
