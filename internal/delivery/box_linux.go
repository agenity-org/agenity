package delivery

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// The box on Linux has two halves. The first stays outside: it is the parent of all that the
// program starts, also of what cuts itself loose, and ends it. The second takes its own rights away
// and then turns into the program:
//   - Landlock (https://docs.kernel.org/userspace-api/landlock.html) lets it open only the files that
//     are named, needs no root, and works in a container too. It also keeps the memory and the
//     environment of processes outside from it, from version 4 on ports, and from 6 on signals.
//   - Landlock does not see who connects to a socket file, and behind the one of podman or of systemd
//     stands the whole account. So a filter of system calls (seccomp) refuses new Unix sockets.
//     Pairs of them, with which programs talk to their children, work.

// landlockVersion is 0 where there is none.
func landlockVersion() int {
	v, _, no := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, 0, 0, unix.LANDLOCK_CREATE_RULESET_VERSION)
	if no != 0 {
		return 0
	}
	return int(v)
}

var thisKind = map[string]uint32{"amd64": unix.AUDIT_ARCH_X86_64, "arm64": unix.AUDIT_ARCH_AARCH64}[runtime.GOARCH]

// WallsHere says what a box can close on this computer.
func WallsHere() Walls {
	v := landlockVersion()
	// Asking for a filter without one says whether there are any: EFAULT where they are, EINVAL else.
	filters := unix.Prctl(unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, 0, 0, 0)
	return Walls{Files: v >= 1, Sockets: thisKind != 0 && errors.Is(filters, unix.EFAULT), Ports: v >= 4, Signals: v >= 6}
}

// ServeBox is BoxCommand. It returns the exit code.
func ServeBox(args []string, in io.Reader, says io.Writer) int {
	run, no := outside, "the box: "
	if slices.Equal(args, []string{boxInside}) {
		run, no = inside, "the box, inside: "
	}
	code, err := run(in)
	if err != nil {
		_, _ = fmt.Fprintln(says, no+err.Error())
		return errNoBox
	}
	return code
}

func outside(in io.Reader) (int, error) {
	from := bufio.NewReader(in)
	text, err := from.ReadBytes('\n')
	if err != nil {
		return 0, err
	}
	self, err := os.Executable()
	if err != nil {
		return 0, err
	}
	// Whoever cuts itself loose becomes a child of this process, and not of the first one of the system.
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return 0, err
	}
	// The agents go first: at the processor, at the disk, and when there is not enough memory the
	// system ends this here and none of them.
	_ = unix.Setpriority(unix.PRIO_PROCESS, 0, 19)
	const idle, ofProcess = 3 << 13, 1
	_, _, _ = unix.Syscall(unix.SYS_IOPRIO_SET, ofProcess, 0, idle)
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)

	reads, writes, err := os.Pipe()
	if err != nil {
		return 0, err
	}
	nothing, err := os.Open(os.DevNull)
	if err != nil {
		return 0, err
	}
	child, err := syscall.ForkExec(self, []string{self, BoxCommand, boxInside}, &syscall.ProcAttr{
		Env: []string{}, Files: []uintptr{nothing.Fd(), 1, 2, reads.Fd()}, Sys: &syscall.SysProcAttr{Setsid: true},
	})
	_ = reads.Close()
	if err != nil {
		return 0, err
	}
	var gone atomic.Bool // then its number can belong to another process
	go func() {
		_, _ = writes.Write(text)
		_ = writes.Close()
		_, _ = io.Copy(io.Discard, from) // until Agenity ends it, or has ended
		if !gone.Load() {
			_ = syscall.Kill(child, syscall.SIGKILL)
		}
	}()
	code, over := 0, false
	for {
		var is syscall.WaitStatus
		ended, err := syscall.Wait4(-1, &is, 0, nil)
		switch {
		case errors.Is(err, syscall.EINTR):
			continue
		case err != nil: // nobody is left
			return code, nil
		case ended == child:
			gone.Store(true)
			code, over = is.ExitStatus(), true
			if is.Signaled() {
				code = 128 + int(is.Signal())
			}
		}
		if over { // what it left behind ends too, one generation after the other
			for _, pid := range childrenOf(os.Getpid()) {
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
		}
	}
}

func childrenOf(parent int) (all []int) {
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, name := range stats {
		text, err := os.ReadFile(name)
		if err != nil {
			continue // it has ended
		}
		// "pid (name) state parent ...", and the name can have anything in it
		fields := strings.Fields(string(text[strings.LastIndexByte(string(text), ')')+1:]))
		if len(fields) > 1 && fields[1] == strconv.Itoa(parent) {
			pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(name)))
			all = append(all, pid)
		}
	}
	return all
}

// inside reads what to run from the pipe that the first half left, takes the rights away and turns
// into the program.
func inside(io.Reader) (int, error) {
	pipe := os.NewFile(3, "spec")
	var spec Spec
	if err := json.NewDecoder(pipe).Decode(&spec); err != nil {
		return 0, err
	}
	_ = pipe.Close()
	if len(spec.Run) == 0 {
		return 0, errors.New("nothing to run")
	}
	if err := os.Chdir(spec.Dir); err != nil {
		return 0, err
	}
	runtime.LockOSThread() // the rights are those of a thread, and this one becomes the program
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return 0, err
	}
	walls := WallsHere()
	if spec.Must && !(walls.Files && walls.Sockets) {
		return 0, ErrNoWalls
	}
	if walls.Files {
		if err := closeFiles(spec); err != nil {
			return 0, fmt.Errorf("the files could not be closed: %w", err)
		}
	}
	if walls.Sockets {
		if err := closeSockets(); err != nil {
			return 0, fmt.Errorf("the sockets could not be closed: %w", err)
		}
	}
	return 0, fmt.Errorf("%s: %w", spec.Run[0], syscall.Exec(spec.Run[0], spec.Run, spec.Env))
}

const (
	mayRead  = unix.LANDLOCK_ACCESS_FS_EXECUTE | unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_READ_DIR
	mayWrite = unix.LANDLOCK_ACCESS_FS_WRITE_FILE | unix.LANDLOCK_ACCESS_FS_REMOVE_DIR | unix.LANDLOCK_ACCESS_FS_REMOVE_FILE |
		unix.LANDLOCK_ACCESS_FS_MAKE_CHAR | unix.LANDLOCK_ACCESS_FS_MAKE_DIR | unix.LANDLOCK_ACCESS_FS_MAKE_REG | unix.LANDLOCK_ACCESS_FS_MAKE_SOCK |
		unix.LANDLOCK_ACCESS_FS_MAKE_FIFO | unix.LANDLOCK_ACCESS_FS_MAKE_BLOCK | unix.LANDLOCK_ACCESS_FS_MAKE_SYM |
		unix.LANDLOCK_ACCESS_FS_REFER | unix.LANDLOCK_ACCESS_FS_TRUNCATE | unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
	// What a file that is no folder can have. The kernel refuses the others there.
	ofAFile = unix.LANDLOCK_ACCESS_FS_EXECUTE | unix.LANDLOCK_ACCESS_FS_READ_FILE | unix.LANDLOCK_ACCESS_FS_WRITE_FILE |
		unix.LANDLOCK_ACCESS_FS_TRUNCATE | unix.LANDLOCK_ACCESS_FS_IOCTL_DEV
)

// ofTheSystem is what every program needs to run. Of /etc only what says how the system is set up:
// an installation can keep keys there.
var ofTheSystem = []string{
	"/usr", "/bin", "/sbin", "/lib", "/lib32", "/lib64", "/libx32", "/opt", "/nix/store", "/proc", "/sys", "/run/systemd/resolve",
	"/etc/alternatives", "/etc/ca-certificates", "/etc/crypto-policies", "/etc/debian_version", "/etc/fonts", "/etc/gai.conf", "/etc/group",
	"/etc/host.conf", "/etc/hosts", "/etc/ld.so.cache", "/etc/ld.so.conf", "/etc/ld.so.conf.d", "/etc/localtime", "/etc/lsb-release",
	"/etc/mime.types", "/etc/nsswitch.conf", "/etc/os-release", "/etc/passwd", "/etc/pki", "/etc/protocols", "/etc/redhat-release",
	"/etc/resolv.conf", "/etc/services", "/etc/ssl", "/etc/timezone",
}

var devices = []string{"/dev/null", "/dev/zero", "/dev/full", "/dev/random", "/dev/urandom", "/dev/tty", "/dev/ptmx", "/dev/pts", "/dev/shm"}

func closeFiles(spec Spec) error {
	version := landlockVersion()
	handled := uint64(mayRead | mayWrite)
	for _, since := range []struct {
		version int
		right   uint64
	}{{2, unix.LANDLOCK_ACCESS_FS_REFER}, {3, unix.LANDLOCK_ACCESS_FS_TRUNCATE}, {5, unix.LANDLOCK_ACCESS_FS_IOCTL_DEV}} {
		if version < since.version {
			handled &^= since.right
		}
	}
	rules := unix.LandlockRulesetAttr{Handled_access_fs: handled}
	ports := version >= 4 && len(spec.Ports) > 0
	if ports {
		rules.Handled_access_net = unix.LANDLOCK_ACCESS_NET_CONNECT_TCP
	}
	if version >= 6 {
		rules.Scoped = unix.LANDLOCK_SCOPE_ABSTRACT_UNIX_SOCKET | unix.LANDLOCK_SCOPE_SIGNAL
	}
	const known = 24 // bytes: the three fields above
	set, _, no := unix.Syscall(unix.SYS_LANDLOCK_CREATE_RULESET, uintptr(unsafe.Pointer(&rules)), known, 0)
	if no != 0 {
		return no
	}
	for _, some := range []struct {
		names  []string
		rights uint64
		must   bool
	}{{ofTheSystem, mayRead, false}, {devices, mayRead&^unix.LANDLOCK_ACCESS_FS_READ_DIR | mayWrite, false}, {spec.Read, mayRead, true}, {spec.Write, mayRead | mayWrite, true}} {
		for _, name := range some.names {
			if err := allow(set, name, some.rights&handled); err != nil && (some.must || !errors.Is(err, os.ErrNotExist) && !errors.Is(err, os.ErrPermission)) {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	if ports {
		if err := allowPorts(set, spec.Ports); err != nil {
			return err
		}
	}
	if _, _, no := unix.Syscall(unix.SYS_LANDLOCK_RESTRICT_SELF, set, 0, 0); no != 0 {
		return no
	}
	return unix.Close(int(set))
}

func allow(set uintptr, name string, rights uint64) error {
	at, err := unix.Open(name, unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(at)
	var is unix.Stat_t
	if err := unix.Fstat(at, &is); err != nil {
		return err
	}
	if is.Mode&unix.S_IFMT != unix.S_IFDIR {
		rights &= ofAFile
	}
	rule := unix.LandlockPathBeneathAttr{Allowed_access: rights, Parent_fd: int32(at)}
	if _, _, no := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, set, unix.LANDLOCK_RULE_PATH_BENEATH, uintptr(unsafe.Pointer(&rule)), 0, 0, 0); no != 0 {
		return no
	}
	return nil
}

// allowPorts lets the program reach all ports but a few. Landlock knows only what is allowed, so
// that is a rule for each of the others.
func allowPorts(set uintptr, but []int) error {
	const rulePort = 2 // LANDLOCK_RULE_NET_PORT
	rule := struct{ access, port uint64 }{access: unix.LANDLOCK_ACCESS_NET_CONNECT_TCP}
	for port := range 1 << 16 {
		if slices.Contains(but, port) {
			continue
		}
		rule.port = uint64(port)
		if _, _, no := unix.Syscall6(unix.SYS_LANDLOCK_ADD_RULE, set, rulePort, uintptr(unsafe.Pointer(&rule)), 0, 0, 0); no != 0 {
			return no
		}
	}
	return nil
}

// closeSockets refuses new Unix sockets, the second way to them (io_uring), the keyring of the
// person, and every call in the form of another processor, whose numbers mean something else.
func closeSockets() error {
	const (
		load   = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
		equal  = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
		atMost = unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K
		give   = unix.BPF_RET | unix.BPF_K
		number = 0  // where the number of the call stands
		kind   = 4  // of the processor
		first  = 16 // the lower half of the first argument
		other  = 0x40000000
	)
	refuse := func(no syscall.Errno) uint32 { return unix.SECCOMP_RET_ERRNO | uint32(no) }
	filter := []unix.SockFilter{
		{Code: load, K: kind},
		{Code: equal, K: thisKind, Jt: 1},
		{Code: give, K: refuse(unix.ENOSYS)},
		{Code: load, K: number},
		{Code: atMost, K: other, Jf: 1}, // the 32-bit form of amd64
		{Code: give, K: refuse(unix.ENOSYS)},
		{Code: equal, K: unix.SYS_IO_URING_SETUP, Jf: 1},
		{Code: give, K: refuse(unix.ENOSYS)},
		{Code: equal, K: unix.SYS_ADD_KEY, Jt: 2},
		{Code: equal, K: unix.SYS_REQUEST_KEY, Jt: 1},
		{Code: equal, K: unix.SYS_KEYCTL, Jf: 1},
		{Code: give, K: refuse(unix.EPERM)},
		{Code: equal, K: unix.SYS_SOCKET, Jf: 3},
		{Code: load, K: first},
		{Code: equal, K: unix.AF_UNIX, Jf: 1},
		{Code: give, K: refuse(unix.EACCES)},
		{Code: give, K: unix.SECCOMP_RET_ALLOW},
	}
	program := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	if _, _, no := unix.Syscall(unix.SYS_PRCTL, unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&program))); no != 0 {
		return no
	}
	return nil
}
