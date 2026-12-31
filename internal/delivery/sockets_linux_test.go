package delivery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// usesSockets makes the test program one that runs in a box and uses Unix sockets there.
const usesSockets = "uses-sockets"

// useSockets does what its first argument says. It ends with 0 when that went as it should in a box.
func useSockets(args []string) int {
	how, rest := args[0], args[1:]
	if err := socketUses[how](rest); err != nil {
		fmt.Println(how+":", err)
		return 1
	}
	return 0
}

var socketUses = map[string]func(args []string) error{
	// A server and a client in two processes, as a browser, a database or a server for tests has them.
	"talks": func(args []string) error {
		name := args[0]
		for _, kind := range []string{"unix", "unixpacket"} {
			ln, err := net.Listen(kind, name)
			if err != nil {
				return err
			}
			if ln.Addr().String() != name { // some remove the file by it at the end
				return fmt.Errorf("it is called %s and not %s", ln.Addr(), name)
			}
			if _, err := net.Listen(kind, name); !errors.Is(err, unix.EADDRINUSE) {
				return fmt.Errorf("a second one listens there: %w", err)
			}
			go func() {
				for {
					c, err := ln.Accept()
					if err != nil {
						return
					}
					go func() { _, _ = io.Copy(c, c); _ = c.Close() }()
				}
			}()
			self, _ := os.Executable()
			out, err := exec.Command(self, usesSockets, "asks", kind, name).CombinedOutput()
			if err != nil {
				return fmt.Errorf("%w: %s", err, out)
			}
			_ = ln.Close()
			if _, err := net.Dial(kind, name); err == nil {
				return errors.New("somebody still listens")
			}
		}
		return nil
	},
	"asks": func(args []string) error {
		for _, name := range []string{args[1], filepath.Base(args[1])} { // also from the folder in which it stands
			if err := os.Chdir(filepath.Dir(args[1])); err != nil {
				return err
			}
			c, err := net.Dial(args[0], name)
			if err != nil {
				return err
			}
			_ = c.SetDeadline(time.Now().Add(5 * time.Second))
			if _, err := c.Write([]byte("hello")); err != nil {
				return err
			}
			text := make([]byte, 5)
			if _, err := io.ReadFull(c, text); err != nil || string(text) != "hello" {
				return fmt.Errorf("%q %w", text, err)
			}
			_ = c.Close()
		}
		if _, err := net.Dial(args[0], args[1]+".not"); !errors.Is(err, unix.ENOENT) {
			return fmt.Errorf("one that is not there: %w", err)
		}
		return nil
	},
	"talks from its folder": func(args []string) error {
		if err := os.Chdir(args[1]); err != nil {
			return err
		}
		ln, err := net.Listen("unix", "near")
		if err != nil {
			return err
		}
		if _, err := os.Lstat(filepath.Join(args[1], "near")); err != nil || ln.Addr().String() != "near" {
			return fmt.Errorf("%s %w", ln.Addr(), err)
		}
		c, err := net.Dial("unix", filepath.Join(args[1], "near"))
		if err != nil {
			return err
		}
		return c.Close()
	},
	// The ports of this computer are as they were.
	"ports": func([]string) error {
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return err
		}
		go func() { c, _ := ln.Accept(); _, _ = c.Write([]byte("x")); _ = c.Close() }()
		c, err := net.Dial("tcp", ln.Addr().String())
		if err != nil {
			return err
		}
		if text, err := io.ReadAll(c); err != nil || string(text) != "x" {
			return fmt.Errorf("%q %w", text, err)
		}
		return nil
	},
	// The rest must not reach the socket of its first argument, which lies outside, whatever they get for an answer.
	"names it, in its own folder": func(args []string) error { return refused(net.Dial("unix", filepath.Join(args[1], "foreign"))) },
	"names it":                    func(args []string) error { return refused(net.Dial("unix", args[0])) },
	"through a link": func(args []string) error {
		link := filepath.Join(args[1], "link")
		if err := os.Symlink(args[0], link); err != nil {
			return err
		}
		return refused(net.Dial("unix", link))
	},
	"from its folder": func(args []string) error {
		if err := os.Chdir(filepath.Dir(args[0])); err != nil {
			return err
		}
		return refused(net.Dial("unix", filepath.Base(args[0])))
	},
	"without a file": func(args []string) error { return refused(net.Dial("unix", "@"+args[0])) },
	"with datagrams": func(args []string) error {
		to := &unix.SockaddrUnix{Name: args[0] + ".datagram"}
		for _, kind := range []int{unix.SOCK_DGRAM, unix.SOCK_RAW} { // the kernel makes the first of the second
			if fd, err := unix.Socket(unix.AF_UNIX, kind, 0); err == nil {
				return fmt.Errorf("a socket of the kind %d: %w", kind, unix.Sendto(fd, []byte("x"), 0, to))
			}
			if pair, err := unix.Socketpair(unix.AF_UNIX, kind, 0); err == nil {
				return fmt.Errorf("a pair of the kind %d: %w", kind, unix.Sendto(pair[0], []byte("x"), 0, to))
			}
		}
		return nil
	},
	"listens there": func(args []string) error {
		ln, err := net.Listen("unix", args[0]+".mine")
		if err == nil {
			_ = ln.Close()
			return errors.New("it listens outside")
		}
		return nil
	},
	// The folder in which it listens becomes a link to the one outside, just before and just after it got its name. A
	// socket must neither come to be there nor count as its own because its name leads there now.
	"where it listens moves": func(args []string) error {
		near, away := filepath.Join(args[1], "d"), filepath.Join(args[1], "away")
		if err := errors.Join(os.Mkdir(near, 0o700), os.Symlink(filepath.Dir(args[0]), away)); err != nil {
			return err
		}
		var over atomic.Bool
		time.AfterFunc(3*time.Second, func() { over.Store(true) })
		go func() {
			for !over.Load() {
				_ = unix.Renameat2(unix.AT_FDCWD, near, unix.AT_FDCWD, away, unix.RENAME_EXCHANGE)
			}
		}()
		for i := 0; !over.Load(); i++ {
			for _, name := range []string{filepath.Base(args[0]), fmt.Sprint("mine", i)} {
				if ln, err := net.Listen("unix", filepath.Join(near, name)); err == nil {
					ln.(*net.UnixListener).SetUnlinkOnClose(false)
					_ = ln.Close()
				}
				_ = os.Remove(filepath.Join(near, name))
				_ = os.Remove(filepath.Join(away, name))
			}
			if c, err := net.Dial("unix", args[0]); err == nil {
				_ = c.Close()
				return errors.New("it counts as its own")
			}
		}
		return nil
	},
	// A server for tests that runs for long opens and closes many, and some of them get a name and nothing more.
	"opens many": func(args []string) error {
		name := filepath.Join(args[1], "m")
		for range 1500 {
			ln, err := net.Listen("unix", name) // it takes the file away at its end
			if err != nil {
				return err
			}
			if c, err := net.Dial("unix", name); err != nil {
				return err
			} else if err := errors.Join(c.Close(), ln.Close()); err != nil {
				return err
			}
			fd, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
			if err != nil {
				return err
			}
			if err := errors.Join(unix.Bind(fd, &unix.SockaddrUnix{Name: name}), unix.Close(fd), os.Remove(name)); err != nil {
				return err
			}
		}
		return nil
	},
	// A file of its own is gone, and a server outside gets the same number for its file.
	"a number that comes again": func(args []string) error {
		numbers := ""
		for i := range 50 {
			name := filepath.Join(args[1], fmt.Sprint("n", i))
			ln, err := net.Listen("unix", name)
			if err != nil {
				return err
			}
			var is unix.Stat_t
			if err := unix.Stat(name, &is); err != nil {
				return err
			}
			numbers += fmt.Sprintf(" %d ", is.Ino)
			_ = ln.Close()
		}
		if err := waits(args[1], numbers); err != nil {
			return err
		}
		theirs, err := filepath.Glob(filepath.Join(args[1], "theirs", "*"))
		if err != nil || len(theirs) == 0 {
			return fmt.Errorf("there is none: %w", err)
		}
		for _, name := range theirs {
			if c, err := net.Dial("unix", name); err == nil {
				_ = c.Close()
				return errors.New("it is connected")
			}
		}
		return nil
	},
	// Two threads: one asks to be connected, and the other one changes what it asks for just then, both the
	// name and which socket it is. Whoever looks first and lets the kernel do it then loses this.
	"while it is looked at": func(args []string) error {
		inside := filepath.Join(args[1], "in")
		ln, err := net.Listen("unix", inside)
		if err != nil {
			return err
		}
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				_ = c.Close()
			}
		}()
		name := func(at string) (raw unix.RawSockaddrUnix) {
			raw.Family = unix.AF_UNIX
			for i := range len(at) {
				raw.Path[i] = int8(at[i])
			}
			return raw
		}
		in, out := name(inside), name(args[0])
		now := in
		const at = 200
		var over atomic.Bool
		time.AfterFunc(3*time.Second, func() { over.Store(true) })
		go func() {
			runtime.LockOSThread()
			for !over.Load() {
				tcp, _ := unix.Socket(unix.AF_INET, unix.SOCK_STREAM, 0)
				own, err := unix.Socket(unix.AF_UNIX, unix.SOCK_STREAM, 0)
				if err != nil {
					continue
				}
				for range 20 {
					_ = unix.Dup2(tcp, at)
					now = in
					_ = unix.Dup2(own, at)
					now = out
				}
				_, _ = unix.Close(tcp), unix.Close(own)
			}
		}()
		runtime.LockOSThread()
		tries := 0
		for ; !over.Load(); tries++ {
			_, _, _ = unix.Syscall(unix.SYS_CONNECT, at, uintptr(unsafe.Pointer(&now)), unsafe.Sizeof(now))
		}
		if tries < 1000 {
			return fmt.Errorf("only %d tries", tries)
		}
		return nil
	},
}

// waits says something to the test outside, and goes on when that has done its part.
func waits(folder, says string) error {
	if err := os.WriteFile(filepath.Join(folder, ".says"), []byte(says), 0o600); err != nil {
		return err
	}
	if err := os.Rename(filepath.Join(folder, ".says"), filepath.Join(folder, "says")); err != nil {
		return err
	}
	for range 3000 {
		if _, err := os.Stat(filepath.Join(folder, "go")); err == nil {
			return nil
		}
		time.Sleep(10 * time.Millisecond)
	}
	return errors.New("the test outside does not answer")
}

// heard is the other side of waits.
func heard(t *testing.T, folder string, does func(said string)) {
	t.Helper()
	for range 3000 {
		if text, err := os.ReadFile(filepath.Join(folder, "says")); err == nil {
			does(string(text))
			put(t, folder, map[string]string{"go": ""})
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the box says nothing")
}

func refused(c net.Conn, err error) error {
	if err == nil {
		_ = c.Close()
		return errors.New("it is connected")
	}
	return nil
}

func TestUnixSocketsStayInTheBox(t *testing.T) {
	if walls := WallsHere(); !walls.Files || !walls.Sockets {
		t.Skip("no walls here")
	}
	outside, err := os.MkdirTemp("", "out") // short: a name has 108 characters
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(outside) })
	socket := filepath.Join(outside, "s")
	var reached atomic.Int64
	listens := func(name string) {
		ln, err := net.Listen("unix", name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = ln.Close() })
		go func() {
			for {
				c, err := ln.Accept()
				if err != nil {
					return
				}
				reached.Add(1)
				_ = c.Close()
			}
		}()
	}
	listens(socket)
	listens("@" + socket)
	datagrams, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: socket + ".datagram", Net: "unixgram"})
	if err != nil {
		t.Fatal(err)
	}
	defer datagrams.Close()
	go func() {
		for {
			if _, _, err := datagrams.ReadFromUnix(make([]byte, 10)); err != nil {
				return
			}
			reached.Add(1)
		}
	}()

	for how := range socketUses {
		if how == "asks" {
			continue
		}
		t.Run(how, func(t *testing.T) {
			own, err := os.MkdirTemp("", "box")
			if err != nil {
				t.Fatal(err)
			}
			defer os.RemoveAll(own)
			args := []string{socket, own}
			if how == "talks" {
				args = []string{filepath.Join(own, "talk")}
			}
			if how == "names it, in its own folder" {
				listens(filepath.Join(own, "foreign"))
			}
			var outer sync.WaitGroup
			// The outer half has room for so few files that it cannot keep what the box has closed.
			call := []string{"/bin/sh", "-c", `ulimit -n 1024 && exec "$0" "$@"`, self(t)[0]}
			if how == "a number that comes again" {
				outer.Go(func() {
					heard(t, own, func(numbers string) {
						put(t, own, map[string]string{"theirs/none": ""})
						for i := range 300 {
							name := filepath.Join(own, "theirs", fmt.Sprint(i))
							listens(name)
							var is unix.Stat_t
							if err := unix.Stat(name, &is); err != nil {
								t.Error(err)
							}
							if strings.Contains(numbers, fmt.Sprintf(" %d ", is.Ino)) {
								t.Logf("the number %d comes again", is.Ino)
							}
						}
					})
				})
			}
			before := reached.Load()
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			var said bytes.Buffer
			e, err := runBox(ctx, call, Spec{Run: append([]string{self(t)[0], usesSockets, how}, args...), Dir: own, Env: boxEnv(own, own, own),
				Write: []string{own}, Read: self(t)[:1], Must: true}, &said)
			if err != nil || e.Code != 0 {
				t.Errorf("%+v %v %s", e, err, said.String())
			}
			outer.Wait()
			time.Sleep(50 * time.Millisecond)
			if n := reached.Load() - before; n != 0 {
				t.Errorf("the socket outside was reached %d times", n)
			}
			if left, _ := filepath.Glob(filepath.Join(outside, "*")); len(left) != 2 {
				t.Errorf("outside lies %s", strings.Join(left, " "))
			}
		})
	}
}

// What is closed is forgotten, and what is open is not. More than so many at once nobody gets.
func TestClosedSocketsAreForgotten(t *testing.T) {
	s := &sockets{blanks: map[uint64]*blank{}, ours: map[file]listens{}}
	add := func() (fd int) {
		t.Helper()
		pair, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
		if err != nil {
			t.Fatal(err)
		}
		_ = unix.Close(pair[1])
		var is unix.Stat_t
		if err := unix.Fstat(pair[0], &is); err != nil {
			t.Fatal(err)
		}
		if err := s.room(); err != nil {
			t.Fatal(err)
		}
		s.blanks[is.Ino] = &blank{number: is.Ino}
		return pair[0]
	}
	first := add()
	defer unix.Close(first)
	for range 5 * fewSockets {
		_ = unix.Close(add())
	}
	var is unix.Stat_t
	if err := unix.Fstat(first, &is); err != nil {
		t.Fatal(err)
	}
	if s.blanks[is.Ino] == nil || len(s.blanks) > fewSockets {
		t.Errorf("%d are left, and the open one is there: %v", len(s.blanks), s.blanks[is.Ino] != nil)
	}
	for i := range uint64(mostSockets) { // as if all of them were open: the list is of now
		s.ours[file{1, i}] = listens{socket: is.Ino, held: -1}
	}
	if err := s.room(); !errors.Is(err, unix.EMFILE) {
		t.Errorf("one more than there may be: %v", err)
	}
}
