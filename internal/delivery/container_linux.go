package delivery

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

// This is the side of a box that has a container of its own (docs/adr/0039). Its first process holds
// the line to Agenity and runs what comes over it, which is one of the verbs below and nothing else.
// The code of the change is the same user as they are, so each of them hides itself first.
//
// Nobody outside knows where the folder of a box is. So {box} stands for it in what Agenity says, the
// name of the program that runs the commands, in the same brackets, for the place of that one, and
// {proxy} for the address at which the programs in the box find their way out.

// processor is the kind for which the programs of this image are. Tests change it.
var processor = runtime.GOARCH

// proxyVariable tells the verbs of a box where its proxy listens.
const proxyVariable = "AGENITY_BOX_PROXY"

func inContainer(verb string, args []string, in io.Reader, out, says io.Writer) (int, error) {
	if err := hide(); err != nil {
		return 0, err
	}
	box, err := os.Getwd()
	if err != nil {
		return 0, err
	}
	switch verb {
	case boxFirst:
		return 0, firstOfAll(box, says)
	case boxTakes:
		return 0, takes(box, args, in)
	case boxStock:
		return 0, unpack(box, in)
	case boxPack:
		if len(args) == 0 {
			args = []string{"tools", "cache"}
		}
		return 0, pack(box, out, args...)
	case boxStep, boxKeys:
		e, err := outside(filled(in, box), out)
		if err == nil && (e.Limit != "" || e.Fault != "") {
			err = json.NewEncoder(says).Encode(e)
		}
		return e.Code, err
	case boxReach:
		if len(args) != 1 {
			return 0, errors.New("reach <host:port>")
		}
		if err := reaches(args[0], in, out); err != nil { // whoever reads the log of the step reads it
			_, _ = fmt.Fprintln(says, err)
			return 1, nil
		}
		return 0, nil
	case boxBreak:
		var sources []string
		if err := json.NewDecoder(in).Decode(&sources); err != nil {
			return 0, err
		}
		n, err := breakAll(filepath.Join(box, "tree"), sources)
		_, _ = fmt.Fprint(out, n)
		return 0, err
	case boxKeeps:
		return 0, keeps(box, args, in)
	case boxLay:
		var files []laid
		if err := json.NewDecoder(in).Decode(&files); err != nil {
			return 0, err
		}
		return 0, layAll(filepath.Join(box, "tree"), files)
	case boxWall:
		if len(args) != 1 {
			return 0, errors.New("wall <address>")
		}
		_, err := fmt.Fprint(out, tries(args[0], 10*time.Second))
		return 0, err
	case boxKind:
		_, err := fmt.Fprint(out, processor)
		return 0, err
	case boxFree:
		free, err := freeOn(box)
		_, _ = fmt.Fprint(out, free)
		return 0, err
	}
	return 0, fmt.Errorf("the box does not know %q. Its image is of another version of Agenity", verb)
}

// filled puts what is so in this box into the first line of in. The rest stays open: it ends when
// Agenity ends the step.
func filled(in io.Reader, box string) io.Reader {
	var line []byte
	for one := make([]byte, 1); !bytes.HasSuffix(line, []byte("\n")); line = append(line, one[0]) {
		if _, err := io.ReadFull(in, one); err != nil {
			return bytes.NewReader(line)
		}
	}
	self, _ := os.Executable()
	is := []string{"{box}", box, "{self}", self, "{proxy}", os.Getenv(proxyVariable)}
	for _, one := range kits.Launchers() {
		is = append(is, one.Stands(), one.InImage())
	}
	return io.MultiReader(strings.NewReader(strings.NewReplacer(is...).Replace(string(line))), in)
}

// reaches connects its input and output with a host, through the proxy of the box: for a program such as ssh, which knows
// no proxy but a command.
func reaches(hostport string, in io.Reader, out io.Writer) error {
	by, err := url.Parse(os.Getenv("HTTPS_PROXY"))
	if err != nil || by.Host == "" {
		return errors.New("there is no way out of this box")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*reachTime)
	defer cancel()
	c, err := through(ctx, by, hostport, (&net.Dialer{}).DialContext)
	if err != nil && strings.Contains(err.Error(), "403") {
		return fmt.Errorf("this step does not name %s among its hosts", hostport)
	} else if err != nil && strings.Contains(err.Error(), "502") {
		return fmt.Errorf("%s was not reached: nobody knows this name, or nothing answers there", hostport)
	} else if err != nil {
		return err
	}
	defer c.Close()
	go func() {
		_, _ = io.Copy(c, in)
		if half, is := c.(interface{ CloseWrite() error }); is {
			_ = half.CloseWrite()
		}
	}()
	_, err = io.Copy(out, c)
	return err
}

// firstOfAll is the first process of the container. The kernel gives it no signal from inside that
// it has no handler for, not even SIGKILL; those that Go has handlers for go into a channel that
// nobody reads. They are not ignored: then all programs that it starts would ignore them too.
func firstOfAll(box string, says io.Writer) error {
	signal.Notify(make(chan os.Signal, 1))
	door, err := line.TakeDoor()
	if err != nil {
		return err
	}
	for _, name := range []string{"home", "tmp", "cache", "tools"} {
		if err := os.MkdirAll(filepath.Join(box, name), 0o700); err != nil {
			return err
		}
	}
	free, err := net.Listen("tcp", "127.0.0.1:0") // nobody else is here yet who could take it
	if err != nil {
		return err
	}
	at := free.Addr().String()
	_ = free.Close()
	if err := os.Setenv(proxyVariable, at); err != nil {
		return err
	}
	ctx, end := context.WithCancel(context.Background())
	defer end()
	came := false
	guest := &line.Guest{Door: door, At: at, Say: func(format string, args ...any) { _, _ = fmt.Fprintf(says, format+"\n", args...) },
		Dial: func(ctx context.Context) (net.Conn, error) {
			if came { // the line has ended, and with it the job
				end()
				return nil, errors.New("this box has one line")
			}
			if door.To == "stdio" {
				came = true
				return places.OwnStdio(), nil
			}
			c, err := line.Dial(ctx, door.To) // again and again for a while: the network of a new Pod can come late
			came = err == nil
			return c, err
		}}
	if err := guest.Run(ctx); err != nil && ctx.Err() == nil {
		return err
	}
	return nil
}

// takes lays out the files of the commit. The bundle has the commit and the main branch, each with
// its history, and no address and no account.
func takes(box string, args []string, in io.Reader) error {
	if len(args) != 2 {
		return errors.New("take <commit> <main branch>")
	}
	commit, main := args[0], args[1]
	bundle, tree := filepath.Join(box, "tmp", "commit.bundle"), filepath.Join(box, "tree")
	f, err := os.Create(bundle)
	if err != nil {
		return err
	}
	defer os.Remove(bundle)
	_, err = io.Copy(f, in)
	if err := errors.Join(err, f.Close()); err != nil {
		return fmt.Errorf("the files of the commit did not come: %w", err)
	}
	git := func(args ...string) error {
		cmd := exec.Command("git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "advice.detachedHead=false", "-c", "gc.auto=0"}, args...)...)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + filepath.Join(box, "home"), "GIT_CONFIG_NOSYSTEM=1", "GIT_TERMINAL_PROMPT=0", "LC_ALL=C"}
		if said, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("git %s: %w: %s", args[0], err, bytes.TrimSpace(said))
		}
		return nil
	}
	if err := git("init", "-q", tree); err != nil {
		return err
	}
	if err := git("-C", tree, "fetch", "-q", "--no-tags", bundle, "HEAD", "+refs/remotes/origin/*:refs/remotes/origin/*"); err != nil {
		return err
	}
	_ = git("-C", tree, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/"+main)
	return git("-C", tree, "checkout", "-q", "--detach", commit)
}

// tries says whether this box is kept from an address. The rules of a network can come a little later
// than the container, so one that is open is tried again for a while.
func tries(address string, lasts time.Duration) string {
	for end := time.Now().Add(lasts); time.Now().Before(end); time.Sleep(time.Second) {
		c, err := net.DialTimeout("tcp", address, 2*time.Second)
		if err != nil {
			return wallHolds
		}
		_ = c.Close()
	}
	return "open"
}

// freeOn is how many bytes the disk under a folder has free for this user. Tests change it, and takesOf.
var freeOn = func(folder string) (int64, error) {
	var is unix.Statfs_t
	if err := unix.Statfs(folder, &is); err != nil {
		return 0, err
	}
	return int64(is.Bavail) * is.Bsize, nil
}

// takesOf is what a file takes on the disk.
var takesOf = func(is *syscall.Stat_t) int64 { return is.Blocks * 512 }

// watchDisk ends a step that writes too much, or when the disk of the computer has nearly no room
// left. Without root nobody can give a folder a size, so what lies there is counted again and again,
// as a cluster does it. Counting costs: it takes a twentieth of the time at most.
func watchDisk(spec Spec, end func(limit string)) {
	const pause = 200 * time.Millisecond
	var next time.Time
	for ; ; time.Sleep(pause) {
		if free, err := freeOn(spec.Folder); err == nil && free < spec.Left {
			if sizeOf(spec.Folder) > spec.Most { // it was so fast
				end(limitDisk)
			} else {
				end(limitFull)
			}
			return
		}
		if time.Now().Before(next) {
			continue
		}
		began := time.Now()
		if sizeOf(spec.Folder) > spec.Most {
			end(limitDisk)
			return
		}
		next = time.Now().Add(max(time.Second, 20*time.Since(began)))
	}
}

// sizeOf is what a folder takes on the disk. A file with several names counts once.
func sizeOf(folder string) (bytes int64) {
	seen := map[uint64]bool{}
	_ = filepath.WalkDir(folder, func(_ string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil // it is gone, or shut
		}
		about, err := e.Info()
		if err != nil {
			return nil
		}
		is, ok := about.Sys().(*syscall.Stat_t)
		if !ok || is.Nlink > 1 && !e.IsDir() && seen[is.Ino] {
			return nil
		}
		if is.Nlink > 1 && !e.IsDir() {
			seen[is.Ino] = true
		}
		bytes += takesOf(is)
		return nil
	})
	return bytes
}
