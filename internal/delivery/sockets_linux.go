package delivery

import (
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Unix sockets in a box that is no container. A browser, a database or a server for tests opens one for its own
// programs, and it must not reach those of the computer: behind the one of an engine of containers or of a desktop stands the whole
// account. Landlock says that only from version 9 on, and a filter of system calls sees no names. So the filter hands
// socket, bind, listen and connect to the outer half of the box, which does them itself for a Unix socket:
//
//   - A program that opens one gets a blank: an end of a pair, which the kernel connects to nothing any more.
//   - At listen and at connect it gets the real one in its place, which listens in a folder of the box, or is
//     connected to one that this box has opened itself. So it never holds a Unix socket that could still be
//     connected to something, and what the kernel itself does for all other sockets cannot be turned into a way out
//     by a second thread that swaps two of them just then.
//   - Names are read once. To connect, one is looked up once, and what was found is used and not the name again. To
//     listen, the name has to be the program's own, because the kernel gives it back to whoever asks: a thread that
//     has the walls of the box itself does that.
//
// Names that lie in no folder (abstract ones) and sockets for datagrams stay shut.
// docs/adr/0058-a-browser-for-the-checks.md

// sockets is the outer half of that.
type sockets struct {
	listener int
	roots    []string // in which the box may write: there it may listen
	also     string   // one more socket that it may connect to: its display
	names    chan naming

	mu     sync.Mutex
	blanks map[uint64]*blank // by the number of the socket, which comes once
	ours   map[file]listens  // where somebody of this box listens, or has
	next   int               // with so many of both somebody looks which of them are closed
}

// file is one of this computer, whatever its name.
type file struct{ disk, number uint64 }

// listens is one of our own files. It is held open: so its number belongs to no other file for as long as it stands here.
type listens struct {
	held   int
	socket uint64 // the number of the socket that has its name
}

// blank is a Unix socket that has no part in anything yet. Its real one is there from bind on.
type blank struct {
	number uint64
	kind   int
	real   int // 0 for none
}

const (
	fewSockets  = 256     // below that nobody looks which are closed
	mostSockets = 1 << 16 // that the programs of a box have open at once
)

// room forgets the sockets that the programs of the box have closed, each time there are twice as many as were left.
// The kernel says nobody when that happens, but it has a list of all that are open. s.mu is held.
func (s *sockets) room() error {
	if len(s.blanks)+len(s.ours) < max(s.next, fewSockets) {
		return nil
	}
	if open, err := openSockets(); err == nil {
		for number, one := range s.blanks {
			if !open[number] {
				if one.real != 0 {
					_ = unix.Close(one.real)
				}
				delete(s.blanks, number)
			}
		}
		for at, one := range s.ours {
			if !open[one.socket] {
				_ = unix.Close(one.held)
				delete(s.ours, at)
			}
		}
	}
	if s.next = 2 * (len(s.blanks) + len(s.ours)); s.next >= 2*mostSockets {
		return unix.EMFILE
	}
	return nil
}

// openSockets are the numbers of all Unix sockets of this computer, or of this container.
func openSockets() (map[uint64]bool, error) {
	open := map[uint64]bool{}
	for range 2 { // when others close just then, one can be missing in the list
		text, err := os.ReadFile("/proc/self/net/unix")
		if err != nil {
			return nil, err
		}
		for line := range strings.Lines(string(text)) {
			if of := strings.Fields(line); len(of) > 6 {
				if number, err := strconv.ParseUint(of[6], 10, 64); err == nil {
					open[number] = true
				}
			}
		}
	}
	return open, nil
}

type notice struct {
	id    uint64
	tid   uint32
	flags uint32
	call  int32
	arch  uint32
	at    uint64
	args  [6]uint64
}

type reply struct {
	id    uint64
	val   int64
	no    int32
	flags uint32
}

type gives struct {
	id                       uint64
	flags, from, to, toFlags uint32
}

func ioctl(fd int, what uintptr, with unsafe.Pointer) (uintptr, syscall.Errno) {
	r, _, no := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), what, uintptr(with))
	return r, no
}

// serve answers until nobody of the box is left. The program of the outer half ends then.
func (s *sockets) serve() {
	for {
		var n notice
		switch _, no := ioctl(s.listener, unix.SECCOMP_IOCTL_NOTIF_RECV, unsafe.Pointer(&n)); no {
		case 0:
			go s.answer(n) // one that waits for its server holds up no other one
		case unix.EINTR, unix.ENOENT: // it has gone meanwhile
			if hungUp(s.listener) {
				return
			}
		default:
			return
		}
	}
}

func hungUp(fd int) bool {
	at := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	n, err := unix.Poll(at, 0)
	return err == nil && n > 0 && at[0].Revents&unix.POLLHUP != 0
}

// errKernel lets the kernel do the call as if nobody had asked. It is for all that is no blank.
var errKernel = errors.New("the kernel does it")

func (s *sockets) answer(n notice) {
	var err error
	switch n.call {
	case unix.SYS_SOCKET:
		if err = s.opens(n); err == nil {
			return // it has its answer
		}
	case unix.SYS_BIND:
		err = s.binds(n)
	case unix.SYS_LISTEN:
		err = s.listens(n)
	case unix.SYS_CONNECT:
		err = s.connects(n)
	default:
		err = unix.ENOSYS
	}
	r := reply{id: n.id}
	if no := syscall.Errno(0); errors.Is(err, errKernel) {
		r.flags = unix.SECCOMP_USER_NOTIF_FLAG_CONTINUE
	} else if errors.As(err, &no) {
		r.no = -int32(no)
	} else if err != nil {
		r.no = -int32(unix.EACCES)
	}
	_, _ = ioctl(s.listener, unix.SECCOMP_IOCTL_NOTIF_SEND, unsafe.Pointer(&r))
}

func (s *sockets) opens(n notice) error {
	kind := int(n.args[1]) & 0xf
	pair, err := unix.Socketpair(unix.AF_UNIX, kind|unix.SOCK_CLOEXEC|int(n.args[1])&unix.SOCK_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer unix.Close(pair[0])
	_ = unix.Close(pair[1])
	var is unix.Stat_t
	if err := unix.Fstat(pair[0], &is); err != nil {
		return err
	}
	s.mu.Lock()
	if err = s.room(); err == nil {
		s.blanks[is.Ino] = &blank{number: is.Ino, kind: kind}
	}
	s.mu.Unlock()
	if err != nil {
		return err
	}
	give := gives{id: n.id, flags: unix.SECCOMP_ADDFD_FLAG_SEND, from: uint32(pair[0]), toFlags: uint32(n.args[1]) & unix.SOCK_CLOEXEC}
	if _, no := ioctl(s.listener, unix.SECCOMP_IOCTL_NOTIF_ADDFD, unsafe.Pointer(&give)); no != 0 && no != unix.ENOENT {
		return no
	}
	return nil
}

// blankAt is the blank behind the first argument of a call, and errKernel when it is something else.
func (s *sockets) blankAt(n notice) (*blank, error) {
	link, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%d", n.tid, int32(n.args[0])))
	if err != nil {
		return nil, errKernel // it says itself what is wrong with it
	}
	number, is := strings.CutPrefix(link, "socket:[")
	if !is {
		return nil, errKernel
	}
	inode, err := strconv.ParseUint(strings.TrimSuffix(number, "]"), 10, 64)
	if err != nil {
		return nil, errKernel
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if one := s.blanks[inode]; one != nil {
		return one, nil
	}
	return nil, errKernel
}

// nameOf is the name in the second and third argument of a call.
func (s *sockets) nameOf(n notice) (string, error) {
	const most = 2 + 108
	size := n.args[2]
	if size < 2 || size > most {
		return "", unix.EINVAL
	}
	mem, err := os.Open(fmt.Sprintf("/proc/%d/mem", n.tid))
	if err != nil {
		return "", unix.EACCES
	}
	defer mem.Close()
	text := make([]byte, size)
	if _, err := mem.ReadAt(text, int64(n.args[1])); err != nil {
		return "", unix.EFAULT
	}
	id := n.id
	if _, no := ioctl(s.listener, unix.SECCOMP_IOCTL_NOTIF_ID_VALID, unsafe.Pointer(&id)); no != 0 {
		return "", no // it has gone, and its number can belong to another one
	}
	if binary.NativeEndian.Uint16(text) != unix.AF_UNIX {
		return "", unix.EINVAL
	}
	name, _, _ := strings.Cut(string(text[2:]), "\x00")
	if name == "" {
		return "", errNoFolder
	}
	return name, nil
}

// seen is a name as this process finds it: one that begins with no / counts from where the program stands.
func (n notice) seen(name string) string {
	if filepath.IsAbs(name) {
		return name
	}
	return fmt.Sprintf("/proc/%d/cwd/%s", n.tid, name)
}

// errNoFolder is for a name that lies in no folder.
var errNoFolder = errors.New("no name of a file")

func (s *sockets) within(at string) bool {
	for _, root := range s.roots {
		if at == root || strings.HasPrefix(at, root+"/") {
			return true
		}
	}
	return false
}

// found opens what a name leads to, and says where that really lies.
func found(name string, flags int) (fd int, at string, err error) {
	if fd, err = unix.Open(name, unix.O_PATH|unix.O_CLOEXEC|flags, 0); err != nil {
		return 0, "", err
	}
	if at, err = os.Readlink(here(fd)); err != nil {
		_ = unix.Close(fd)
		return 0, "", err
	}
	return fd, at, nil
}

func here(fd int) string { return "/proc/self/fd/" + strconv.Itoa(fd) }

func (s *sockets) binds(n notice) error {
	one, err := s.blankAt(n)
	if err != nil {
		return err
	}
	name, err := s.nameOf(n)
	if err != nil {
		return err
	}
	folder, at, err := found(filepath.Dir(n.seen(name)), unix.O_DIRECTORY)
	if err != nil {
		return err
	}
	defer unix.Close(folder)
	if !s.within(at) {
		return unix.EACCES
	}
	real, err := unix.Socket(unix.AF_UNIX, one.kind|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return err
	}
	if err = s.named(n, real, name); err != nil {
		_ = unix.Close(real)
		return err
	}
	// In the folder that was found: the name can lead somewhere else by now.
	held, err := unix.Openat(folder, filepath.Base(name), unix.O_PATH|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		_ = unix.Close(real)
		return err
	}
	var is, its unix.Stat_t
	err = errors.Join(unix.Fstat(held, &is), unix.Fstat(real, &its))
	s.mu.Lock()
	defer s.mu.Unlock()
	own := file{is.Dev, is.Ino}
	if _, has := s.ours[own]; err != nil || has || one.real != 0 || s.blanks[one.number] != one { // it has a name already, or was closed meanwhile
		_, _ = unix.Close(real), unix.Close(held)
		return unix.EINVAL
	}
	s.ours[own], one.real = listens{held: held, socket: its.Ino}, real
	return nil
}

// naming is a socket that gets its name.
type naming struct {
	socket, from int // from is where the program stands
	name         string
	over         chan error
}

// named gives a socket its name with the rights of the box, so that it does not matter where it leads by now.
func (s *sockets) named(n notice, socket int, name string) error {
	from, err := unix.Open(fmt.Sprintf("/proc/%d/cwd", n.tid), unix.O_PATH|unix.O_CLOEXEC, 0)
	if err != nil {
		return err
	}
	defer unix.Close(from)
	one := naming{socket: socket, from: from, name: name, over: make(chan error, 1)}
	s.names <- one
	return <-one.over
}

// givesNames is a thread with the walls of the box. Nothing else in this process counts from where it stands.
func (s *sockets) givesNames(spec Spec) {
	runtime.LockOSThread() // for ever: the walls are those of a thread
	err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0)
	if err == nil && WallsHere().Files {
		err = closeFiles(spec)
	}
	for one := range s.names {
		one.over <- func() error {
			if err != nil {
				return unix.EACCES
			}
			if err := unix.Fchdir(one.from); err != nil {
				return err
			}
			return unix.Bind(one.socket, &unix.SockaddrUnix{Name: one.name})
		}()
	}
}

// takes hands the real one out, once.
func (s *sockets) takes(one *blank) (real int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	real, one.real = one.real, 0
	return real
}

func (s *sockets) listens(n notice) error {
	one, err := s.blankAt(n)
	if err != nil {
		return err
	}
	real := s.takes(one)
	if real == 0 {
		return unix.EINVAL
	}
	defer unix.Close(real)
	if err := unix.Listen(real, int(int32(n.args[1]))); err != nil {
		return err
	}
	return s.puts(n, real)
}

func (s *sockets) connects(n notice) error {
	one, err := s.blankAt(n)
	if err != nil {
		return err
	}
	name, err := s.nameOf(n)
	if errors.Is(err, errNoFolder) {
		return unix.ECONNREFUSED // then the programs of X try the file
	} else if err != nil {
		return err
	}
	there, at, err := found(n.seen(name), 0)
	if err != nil {
		return err
	}
	defer unix.Close(there)
	var is unix.Stat_t
	if err := unix.Fstat(there, &is); err != nil {
		return err
	}
	s.mu.Lock()
	_, ours := s.ours[file{is.Dev, is.Ino}]
	s.mu.Unlock()
	if !ours && (s.also == "" || at != s.also) {
		return unix.EACCES
	}
	real := s.takes(one)
	if real == 0 {
		if real, err = unix.Socket(unix.AF_UNIX, one.kind|unix.SOCK_CLOEXEC, 0); err != nil {
			return err
		}
	}
	defer unix.Close(real)
	if flags, err := flagsOf(n); err != nil || unix.SetNonblock(real, flags&unix.O_NONBLOCK != 0) != nil {
		return unix.EBADF
	}
	if err := unix.Connect(real, &unix.SockaddrUnix{Name: here(there)}); err != nil {
		return err
	}
	return s.puts(n, real)
}

// flagsOf are those of the file behind the first argument of a call.
func flagsOf(n notice) (flags int, err error) {
	text, err := os.ReadFile(fmt.Sprintf("/proc/%d/fdinfo/%d", n.tid, int32(n.args[0])))
	if err != nil {
		return 0, err
	}
	for line := range strings.Lines(string(text)) {
		if octal, is := strings.CutPrefix(line, "flags:"); is {
			all, err := strconv.ParseInt(strings.TrimSpace(octal), 8, 64)
			return int(all), err
		}
	}
	return 0, unix.EBADF
}

// puts lays the real one where the program has the blank.
func (s *sockets) puts(n notice, real int) error {
	flags, err := flagsOf(n)
	if err != nil {
		return unix.EBADF
	}
	if err := unix.SetNonblock(real, flags&unix.O_NONBLOCK != 0); err != nil {
		return err
	}
	give := gives{id: n.id, flags: unix.SECCOMP_ADDFD_FLAG_SETFD, from: uint32(real), to: uint32(n.args[0]), toFlags: uint32(flags) & unix.O_CLOEXEC}
	if _, no := ioctl(s.listener, unix.SECCOMP_IOCTL_NOTIF_ADDFD, unsafe.Pointer(&give)); no != 0 {
		return no
	}
	return nil
}

// ─── how the inner half hands its calls over ─────────────────────

// handsOver installs a filter whose questions go to whoever has the other end of the pair.
func handsOver(filter []unix.SockFilter, pair int) error {
	program := unix.SockFprog{Len: uint16(len(filter)), Filter: &filter[0]}
	listener, no := uintptr(0), syscall.Errno(0)
	for _, more := range []uintptr{unix.SECCOMP_FILTER_FLAG_WAIT_KILLABLE_RECV, 0} { // from Linux 5.19 on a signal ends no question
		listener, _, no = unix.Syscall(unix.SYS_SECCOMP, unix.SECCOMP_SET_MODE_FILTER, unix.SECCOMP_FILTER_FLAG_NEW_LISTENER|more, uintptr(unsafe.Pointer(&program)))
		if no != unix.EINVAL {
			break
		}
	}
	if no != 0 {
		return no
	}
	return unix.Sendmsg(pair, []byte{1}, unix.UnixRights(int(listener)), nil, 0)
}

// handedOver waits for it. ok is false when the inner half went on without.
func handedOver(pair int) (listener int, ok bool) {
	defer unix.Close(pair)
	one, rights := make([]byte, 1), make([]byte, unix.CmsgSpace(4))
	for {
		n, many, _, _, err := unix.Recvmsg(pair, one, rights, unix.MSG_CMSG_CLOEXEC)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil || n == 0 {
			return 0, false
		}
		all, err := unix.ParseSocketControlMessage(rights[:many])
		if err != nil || len(all) != 1 {
			return 0, false
		}
		fds, err := unix.ParseUnixRights(&all[0])
		if err != nil || len(fds) != 1 {
			return 0, false
		}
		return fds[0], true
	}
}

// realPaths are folders as the kernel names them.
func realPaths(names []string) (all []string) {
	for _, name := range names {
		if at, err := filepath.EvalSymlinks(name); err == nil {
			all = append(all, at)
		}
	}
	return all
}
