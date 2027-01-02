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
	"sync"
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
//   - Landlock does not see who connects to a socket file, and behind the one of an engine of containers or of systemd
//     stands the whole account. So a filter of system calls (seccomp) hands them to the first half,
//     which opens them between programs of the box alone (sockets_linux.go), and refuses them where the
//     system cannot do that. Pairs of them, with which programs talk to their children, work.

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

// ServeBox is BoxCommand. It returns the exit code. What it has to say itself goes to says, where
// the program that it runs cannot write.
func ServeBox(args []string, in io.Reader, out, says io.Writer) int {
	var e ending
	var err error
	switch strings.Join(args, " ") {
	case "":
		e, err = outside(in, out)
	case boxInside:
		says = os.NewFile(tellsAt, "says")
		err = inside()
	default: // in a container of its own
		e.Code, err = inContainer(args[0], args[1:], in, out, says)
	}
	if err != nil {
		e = ending{Code: errNoBox, Fault: err.Error()}
	}
	if e.Limit != "" || e.Fault != "" {
		_ = json.NewEncoder(says).Encode(e)
	}
	return e.Code
}

// The files that the second half gets from the first one, besides the usual three.
const (
	specAt  = 3
	tellsAt = 4
	handsAt = 5
)

// hide keeps the memory, the environment and the open files of this process from all others of the
// same user: the code that it is about to run is one of them. The kernel asks for this at ptrace,
// /proc/<pid>/mem, /proc/<pid>/fd and the like. A program that is started has it no more.
func hide() error { return unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0) }

// kill is how this program ends another one in its box. Tests change it.
var kill = syscall.Kill

func outside(in io.Reader, out io.Writer) (e ending, err error) {
	if err := hide(); err != nil {
		return e, err
	}
	from := bufio.NewReader(in)
	text, err := from.ReadBytes('\n')
	if err != nil {
		return e, err
	}
	var spec Spec
	if err := json.Unmarshal(text, &spec); err != nil {
		return e, err
	}
	if len(spec.Keep)+len(spec.Set) > 0 {
		folder, err := inMemoryOnly(&spec)
		if err != nil {
			return e, err
		}
		defer os.RemoveAll(folder)
		if text, err = json.Marshal(spec); err != nil {
			return e, err
		}
	}
	self, err := os.Executable()
	if err != nil {
		return e, err
	}
	// Whoever cuts itself loose becomes a child of this process, and not of the first one of the system.
	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		return e, err
	}

	if link := shortTmp(&spec); link != "" {
		defer os.Remove(link)
	}
	hands := &sockets{roots: realPaths(spec.Write), blanks: map[uint64]*blank{}, ours: map[file]listens{}, names: make(chan naming)}
	if spec.Screen {
		if s, err := opensScreen(self, spec); err != nil {
			_, _ = fmt.Fprintf(out, "[there is no display here for a program that opens a window: %v]\n", err)
		} else {
			defer s.close()
			spec.Env, hands.also = withValue(withValue(spec.Env, "DISPLAY", s.name), "XAUTHORITY", s.key), s.socket
		}
	}
	if text, err = json.Marshal(spec); err != nil {
		return e, err
	}
	reads, writes, err := os.Pipe()
	if err != nil {
		return e, err
	}
	pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return e, err
	}
	nothing, err := os.Open(os.DevNull)
	if err != nil {
		return e, err
	}
	before := memoryNow()
	child, err := syscall.ForkExec(self, []string{self, BoxCommand, boxInside}, &syscall.ProcAttr{
		Env: []string{}, Files: []uintptr{nothing.Fd(), 1, 1, reads.Fd(), 2, uintptr(pair[1])}, Sys: &syscall.SysProcAttr{Setsid: true},
	})
	_, _ = reads.Close(), unix.Close(pair[1])
	if err != nil {
		return e, err
	}
	go func() {
		if listener, ok := handedOver(pair[0]); ok {
			hands.listener = listener
			go hands.givesNames(spec)
			hands.serve()
		}
	}()
	refused := make(chan struct{})
	refuse := sync.OnceFunc(func() { close(refused) })
	ends := func(pid int) {
		if no := kill(pid, syscall.SIGKILL); (errors.Is(no, syscall.EACCES) || errors.Is(no, syscall.EPERM)) && runs(pid) {
			refuse()
		}
	}
	var gone atomic.Bool // then its number can belong to another process
	end := func() {
		if !gone.Load() {
			ends(child)
		}
	}
	go func() {
		_, _ = writes.Write(text)
		_ = writes.Close()
		_, _ = io.Copy(io.Discard, from) // until Agenity ends it, or has ended
		end()
	}()
	var full atomic.Value // the limit of the disk that ended it
	if spec.Folder != "" {
		go watchDisk(spec, func(limit string) { full.Store(limit); end() })
	}
	over := make(chan ending, 1)
	go func() {
		e := untilNobodyIsLeft(child, &gone, ends)
		if e.Code == 0 { // it got over it
		} else if limit, _ := full.Load().(string); limit != "" {
			e.Limit = limit
		} else {
			e.Limit = memoryNow().since(before, spec)
		}
		over <- e
	}()
	select {
	case e = <-over:
	case <-refused:
	}
	select {
	case <-refused: // also when it has ended by itself meanwhile: until then it could do anything
		return ending{}, errNoEnd
	default:
		return e, nil
	}
}

// inMemory are where a box can have a folder that is on no disk.
var inMemory = []string{"/dev/shm", "/tmp"}

// inMemoryOnly lays out Spec.Keep in memory, and puts its names and Spec.Set where the program finds them.
func inMemoryOnly(spec *Spec) (folder string, err error) {
	for _, one := range inMemory {
		var is unix.Statfs_t
		if unix.Statfs(one, &is) != nil || is.Type != unix.TMPFS_MAGIC {
			continue
		}
		if folder, err = os.MkdirTemp(one, "keep-"); err == nil {
			break
		}
	}
	if folder == "" {
		return "", errors.New("this box has no folder in memory, and a key does not get onto a disk")
	}
	for name, is := range spec.Keep {
		if err := os.WriteFile(filepath.Join(folder, name), is, 0o600); err != nil {
			_ = os.RemoveAll(folder)
			return "", err
		}
	}
	for i, one := range spec.Run {
		spec.Run[i] = strings.ReplaceAll(one, "{keep}", folder)
	}
	for variable, name := range spec.KeepAs {
		spec.Env = append(spec.Env, variable+"="+filepath.Join(folder, name))
	}
	for name, is := range spec.Set {
		spec.Env = append(spec.Env, name+"="+string(is))
	}
	spec.Read = append(spec.Read, folder)
	spec.Keep, spec.KeepAs, spec.Set = nil, nil, nil
	return folder, nil
}

// untilNobodyIsLeft waits for the program, ends what it has left behind, and says how the program ended.
func untilNobodyIsLeft(child int, gone *atomic.Bool, ends func(pid int)) (e ending) {
	over, killedNow := false, map[int]bool{}
	for {
		var is syscall.WaitStatus
		ended, err := syscall.Wait4(-1, &is, 0, nil)
		delete(killedNow, ended)
		switch {
		case errors.Is(err, syscall.EINTR):
			continue
		case err != nil: // nobody is left
			return e
		case ended == child:
			gone.Store(true)
			e.Code, over = is.ExitStatus(), true
			if is.Signaled() {
				e.Code = 128 + int(is.Signal())
			}
		}
		// What it left behind ends too, one generation after the other: who is an orphan now was a child
		// of one that has just ended. To look again after each one took minutes with 2,000 of them.
		if over && len(killedNow) == 0 {
			for _, pid := range childrenOf(os.Getpid()) {
				ends(pid)
				killedNow[pid] = true
			}
		}
	}
}

// ofContainer and ofComputer are where the kernel counts how often there was no memory. Tests change it.
var ofContainer, ofComputer = "/sys/fs/cgroup", "/proc/vmstat"

// noMemory is how often there was none left: own when this container was at its limit, killed when one
// of its programs was ended for memory, by whichever limit, and computer when one was ended anywhere
// on this computer. A computer that does not say it says 0. The kernel counts own at the group whose limit
// it was and at those around it, and killed at the group of the program and at those around it.
type noMemory struct{ own, killed, computer int64 }

func memoryNow() noMemory {
	events := filepath.Join(ofContainer, "memory.events")
	return noMemory{own: countIn(events, "oom"), killed: countIn(events, "oom_kill"), computer: countIn(ofComputer, "oom_kill")}
}

// since is the limit of the memory at which a step ended, "" for none.
func (now noMemory) since(before noMemory, spec Spec) string {
	if spec.Folder == "" { // beside Agenity, where no program has a limit of its own
		if now.computer > before.computer {
			return limitComputer
		}
		return ""
	}
	switch {
	case now.own > before.own:
		return limitMemory
	case now.killed == before.killed:
		return ""
	}
	// One was ended, and this group did not come to its limit. The computer had no memory, or a group around
	// this one came to its limit first: with the same limit it does so each time, because it holds a little
	// more. It counts that for itself, and nobody sees it from in here. An engine on this computer starts a box
	// without such a group; not every place can. A box that was never near its limit was not ended by it.
	limit := spec.Memory
	if own, err := strconv.ParseInt(oneLine(filepath.Join(ofContainer, "memory.max")), 10, 64); err == nil {
		limit = own
	}
	if most, err := strconv.ParseInt(oneLine(filepath.Join(ofContainer, "memory.peak")), 10, 64); err == nil && most < limit/10*9 {
		return limitComputer
	}
	return limitUnclear
}

func oneLine(file string) string {
	text, _ := os.ReadFile(file)
	return strings.TrimSpace(string(text))
}

// countIn is the number behind a name in a file of the kernel.
func countIn(file, name string) (n int64) {
	for line := range strings.Lines(oneLine(file)) {
		if count, is := strings.CutPrefix(line, name+" "); is {
			n, _ = strconv.ParseInt(strings.TrimSpace(count), 10, 64)
		}
	}
	return n
}

func childrenOf(parent int) (all []int) {
	stats, _ := filepath.Glob("/proc/[0-9]*/stat")
	for _, name := range stats {
		if _, of := standing(name); of == strconv.Itoa(parent) {
			pid, _ := strconv.Atoi(filepath.Base(filepath.Dir(name)))
			all = append(all, pid)
		}
	}
	return all
}

// runs says whether a process is there and has not ended.
func runs(pid int) bool {
	state, _ := standing(fmt.Sprintf("/proc/%d/stat", pid))
	return state != "" && state != "Z" && state != "X"
}

// standing is the state of a process and its parent, "" when it has ended.
func standing(stat string) (state, parent string) {
	text, err := os.ReadFile(stat)
	if err != nil {
		return "", ""
	}
	// "pid (name) state parent ...", and the name can have anything in it
	fields := strings.Fields(string(text[strings.LastIndexByte(string(text), ')')+1:]))
	if len(fields) < 2 {
		return "", ""
	}
	return fields[0], fields[1]
}

// inside reads what to run from the pipe that the first half left, takes the rights away and turns
// into the program.
func inside() error {
	unix.CloseOnExec(tellsAt) // before anything else: the program does not get it
	unix.CloseOnExec(handsAt)
	pipe := os.NewFile(specAt, "spec")
	var spec Spec
	if err := json.NewDecoder(pipe).Decode(&spec); err != nil {
		return err
	}
	_ = pipe.Close()
	if len(spec.Run) == 0 {
		return errors.New("nothing to run")
	}
	// When there is not enough memory the system ends the program, and neither an agent nor the
	// first half, which has to say so.
	_ = os.WriteFile("/proc/self/oom_score_adj", []byte("1000"), 0)
	if err := os.Chdir(spec.Dir); err != nil {
		return err
	}
	runtime.LockOSThread() // the rights and the rank are those of a thread, and this one becomes the program
	// The agents go first, at the processor and at the disk.
	_ = unix.Setpriority(unix.PRIO_PROCESS, 0, 19)
	const idle, ofProcess = 3 << 13, 1
	_, _, _ = unix.Syscall(unix.SYS_IOPRIO_SET, ofProcess, 0, idle)
	// The kernel hands the memory of one that crashes to a program of the computer, also out of a container,
	// and that one keeps it on the disk of the computer.
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{}); err != nil {
		return err
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return err
	}
	walls := WallsHere()
	if spec.Must && !(walls.Files && walls.Sockets) {
		return ErrNoWalls
	}
	if walls.Files {
		if err := closeFiles(spec); err != nil {
			return fmt.Errorf("the files could not be closed: %w", err)
		}
	}
	if walls.Sockets {
		if err := closeSockets(spec.Folder != ""); err != nil {
			return fmt.Errorf("the sockets could not be closed: %w", err)
		}
	}
	return fmt.Errorf("%s: %w", spec.Run[0], syscall.Exec(spec.Run[0], spec.Run, spec.Env))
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
	}{{ofTheSystem, mayRead, false}, {devices, mayRead&^unix.LANDLOCK_ACCESS_FS_READ_DIR | mayWrite, false}, {spec.List, unix.LANDLOCK_ACCESS_FS_READ_DIR, true}, {spec.Read, mayRead, true}, {spec.Write, mayRead | mayWrite, true}} {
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

// closeSockets hands new Unix sockets to the outer half, or refuses them where that cannot be. It refuses the second
// way to them (io_uring), the keyring of the person, and every call in the form of another processor, whose numbers
// mean something else. With own the program may open its own Unix sockets: it is in a container, where no other ones
// are. Two containers of one person have the keyring in common, so that stays shut.
func closeSockets(own bool) error {
	const (
		load   = unix.BPF_LD | unix.BPF_W | unix.BPF_ABS
		and    = unix.BPF_ALU | unix.BPF_AND | unix.BPF_K
		equal  = unix.BPF_JMP | unix.BPF_JEQ | unix.BPF_K
		atMost = unix.BPF_JMP | unix.BPF_JGE | unix.BPF_K
		give   = unix.BPF_RET | unix.BPF_K
		number = 0  // where the number of the call stands
		kind   = 4  // of the processor
		first  = 16 // the lower half of the first argument
		second = 24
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
	}
	allow := unix.SockFilter{Code: give, K: unix.SECCOMP_RET_ALLOW}
	when := func(call uint32, then ...unix.SockFilter) []unix.SockFilter {
		return append([]unix.SockFilter{{Code: equal, K: call, Jf: uint8(len(then))}}, then...)
	}
	// Sockets for datagrams stay shut.
	noDatagrams := func(answer uint32) []unix.SockFilter {
		return []unix.SockFilter{
			{Code: load, K: first},
			{Code: equal, K: unix.AF_UNIX, Jf: 6},
			{Code: load, K: second},
			{Code: and, K: 0xf},
			{Code: equal, K: unix.SOCK_STREAM, Jt: 2},
			{Code: equal, K: unix.SOCK_SEQPACKET, Jt: 1},
			{Code: give, K: refuse(unix.EACCES)},
			{Code: give, K: answer},
			allow,
		}
	}
	if !own {
		const ask = unix.SECCOMP_RET_USER_NOTIF
		filter = append(filter, when(unix.SYS_SOCKETPAIR, noDatagrams(unix.SECCOMP_RET_ALLOW)...)...)
		asks := append(slices.Clone(filter), when(unix.SYS_SOCKET, noDatagrams(ask)...)...)
		for _, call := range []uint32{unix.SYS_BIND, unix.SYS_LISTEN, unix.SYS_CONNECT} {
			asks = append(asks, when(call, unix.SockFilter{Code: give, K: ask})...)
		}
		if handsOver(append(asks, allow), handsAt) == nil {
			return nil
		}
		filter = append(filter, when(unix.SYS_SOCKET, noDatagrams(refuse(unix.EACCES))...)...)
	}
	filter = append(filter, allow)
	program := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	if _, _, no := unix.Syscall(unix.SYS_PRCTL, unix.PR_SET_SECCOMP, unix.SECCOMP_MODE_FILTER, uintptr(unsafe.Pointer(&program))); no != 0 {
		return no
	}
	return nil
}
