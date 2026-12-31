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
			before := reached.Load()
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			var said bytes.Buffer
			e, err := runBox(ctx, self(t), Spec{Run: append([]string{self(t)[0], usesSockets, how}, args...), Dir: own, Env: boxEnv(own, own, own),
				Write: []string{own}, Read: self(t)[:1], Must: true}, &said)
			if err != nil || e.Code != 0 {
				t.Errorf("%+v %v %s", e, err, said.String())
			}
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
