package delivery

import (
	"cmp"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/big"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// A display that nobody sees, for a browser that opens a window: most tests of an extension do, and a browser ends at
// once where there is none. Each step that may need one gets its own, for as long as it runs, and never the display
// of the person. Its program (Xvfb) runs in a box of its own beside that of the step, which reaches its one socket.
// docs/adr/0058-a-browser-for-the-checks.md

const (
	screenProgram = "/usr/bin/Xvfb"
	screenSockets = "/tmp/.X11-unix"
	screenOpens   = 15 * time.Second
)

type screen struct {
	socket, lock string
	folder       string // with the key to it
	name, key    string
	line         io.Closer // to its box, which ends when this one is closed, also by the garbage collector
}

// opensScreen starts one for a step. It lives until the outer half ends all that it has started.
func opensScreen(self string, spec Spec) (*screen, error) {
	if _, err := os.Stat(screenProgram); err != nil {
		return nil, errors.New("Xvfb is not installed")
	}
	if err := os.Mkdir(screenSockets, 0o777); err == nil {
		err = os.Chmod(screenSockets, 0o777|fs.ModeSticky) // as every program of X makes it
		if err != nil {
			return nil, err
		}
	} else if !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	folder, err := os.MkdirTemp(valueOf(spec.Env, "TMPDIR"), ".screen-")
	if err != nil {
		return nil, err
	}
	s := &screen{folder: folder}
	s.key = filepath.Join(folder, "key")
	number, err := s.free()
	if err = cmp.Or(err, os.WriteFile(s.key, screenKey(), 0o600)); err != nil {
		s.close()
		return nil, err
	}
	s.name = ":" + number
	its := Spec{Run: []string{screenProgram, s.name, "-screen", "0", "1280x1024x24", "-auth", s.key, "-nolisten", "tcp", "-nolisten", "local", "-pn", "-noreset"},
		Dir: "/", Env: []string{"PATH=/usr/bin:/bin", "LANG=C.UTF-8"}, Read: []string{folder}, Write: []string{"/tmp"}, // where it writes stands in its program
		Ports: spec.Ports, Must: spec.Must, Folder: spec.Folder, Most: spec.Most, Left: spec.Left, Memory: spec.Memory}
	text, err := json.Marshal(its)
	if err != nil {
		s.close()
		return nil, err
	}
	cmd := exec.Command(self, BoxCommand)
	cmd.Env, cmd.Dir = []string{}, "/"
	in, err := cmd.StdinPipe()
	s.line = in
	if err = cmp.Or(err, cmd.Start()); err != nil {
		s.close()
		return nil, err
	}
	if _, err := in.Write(append(text, '\n')); err != nil {
		s.close()
		return nil, err
	}
	for until := time.Now().Add(screenOpens); ; time.Sleep(20 * time.Millisecond) {
		line, err := net.Dial("unix", s.socket)
		if err == nil {
			_ = line.Close()
			return s, nil
		}
		if time.Now().After(until) || !runs(cmd.Process.Pid) {
			_ = cmd.Process.Kill()
			s.close()
			return nil, fmt.Errorf("it did not open: %w", err)
		}
	}
}

// free is a number that no display of this computer has.
func (s *screen) free() (string, error) {
	for range 50 {
		n, err := rand.Int(rand.Reader, big.NewInt(900))
		if err != nil {
			return "", err
		}
		number := strconv.FormatInt(100+n.Int64(), 10)
		socket, lock := filepath.Join(screenSockets, "X"+number), "/tmp/.X"+number+"-lock"
		if _, err := os.Lstat(socket); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if _, err := os.Lstat(lock); !errors.Is(err, fs.ErrNotExist) {
			continue
		}
		s.socket, s.lock = socket, lock
		return number, nil
	}
	return "", errors.New("no number is free")
}

// close takes away what a program that was ended leaves behind.
func (s *screen) close() {
	if s.line != nil {
		_ = s.line.Close()
	}
	for _, file := range []string{s.socket, s.lock} {
		if file != "" {
			_ = os.Remove(file)
		}
	}
	_ = os.RemoveAll(s.folder)
}

// screenKey is a file of X with one key, for any name of the display: who has it may draw there.
func screenKey() (file []byte) {
	key := make([]byte, 16)
	_, _ = rand.Read(key)
	file = binary.BigEndian.AppendUint16(file, 0xffff)
	for _, part := range []string{"", "", "MIT-MAGIC-COOKIE-1", string(key)} {
		file = binary.BigEndian.AppendUint16(file, uint16(len(part)))
		file = append(file, part...)
	}
	return file
}

func valueOf(env []string, name string) (value string) {
	for _, kv := range env {
		if v, is := strings.CutPrefix(kv, name+"="); is {
			value = v
		}
	}
	return value
}

// withValue is the environment with one value in the place of what it had there: programs read the first of two.
func withValue(env []string, name, value string) []string {
	all := slices.DeleteFunc(slices.Clone(env), func(kv string) bool { return strings.HasPrefix(kv, name+"=") })
	return append(all, name+"="+value)
}

// shortTmp gives the program a short name for its folder of temporary files. The name of a Unix socket has 108
// characters at most, a browser makes one there, and the folder of a round has a long name. It is "" where it is short.
func shortTmp(spec *Spec) (link string) {
	const short = 40
	was := valueOf(spec.Env, "TMPDIR")
	if len(was) <= short || !slices.Contains(spec.Write, was) {
		return ""
	}
	name := make([]byte, 6)
	_, _ = rand.Read(name)
	link = "/tmp/agenity-" + hex.EncodeToString(name)
	if err := os.Symlink(was, link); err != nil {
		return "" // then it has its long name
	}
	spec.Env = withValue(spec.Env, "TMPDIR", link)
	return link
}
