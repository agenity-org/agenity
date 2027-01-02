package delivery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/connectors/kubernetes/pods/podstest"
	"github.com/agenity-org/agenity/internal/places/podmantest"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// The test program is the box too, as Agenity is.
func TestMain(m *testing.M) {
	os.Setenv("CHEPHERD_AGENTS_BESIDE", "1") // most rounds of these tests run without a box
	standin.Main(nil)
	if len(os.Args) > 1 && os.Args[1] == BoxCommand {
		diskOfTests()
		if _, err := os.Stat("tree/kernel"); err == nil { // what the kernel counts, as the commit says it
			ofContainer, _ = filepath.Abs("tree/kernel")
		}
		if _, err := os.Stat("tree/kernel/no-signals"); err == nil { // as AppArmor says no
			kill = func(int, syscall.Signal) error { return syscall.EACCES }
		}
		os.Exit(ServeBox(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	}
	if len(os.Args) > 1 && os.Args[1] == holdsABox {
		os.Exit(holdABox())
	}
	if len(os.Args) > 2 && os.Args[1] == usesSockets {
		os.Exit(useSockets(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == podmantest.Command {
		os.Exit(podmantest.Main(os.Args[2:]))
	}
	if len(os.Args) > 1 && os.Args[1] == podstest.Command {
		os.Exit(podstest.Main(os.Args[2:]))
	}
	if os.Getenv("AGENITY_TEST_PODMAN") != "" { // some have two boxes at once, and the disk is small there
		usualDisk = leastDisk
	}
	// A program with the race detector sleeps a second before it ends. Each call of the stand-in is one.
	if err := os.Setenv("GORACE", strings.TrimSpace(os.Getenv("GORACE")+" atexit_sleep_ms=0")); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

// diskOfTests makes the disk of a box of the stand-in so large as its file "disk" says, in MB. All
// boxes lie on it, and a file with holes takes as much of it as if it had none.
func diskOfTests() {
	about, err := os.ReadFile("../../../disk") // from the home of a container
	if err != nil {
		return
	}
	takesOf = func(is *syscall.Stat_t) int64 { return max(is.Size, is.Blocks*512) }
	freeOn = func(folder string) (int64, error) {
		mib, err := strconv.ParseInt(strings.TrimSpace(string(about)), 10, 64)
		return mib<<20 - sizeOf(filepath.Join(folder, "../..")), err
	}
}

// Whose limit it was at which a program was ended for memory.
func TestWhoHadNoMemory(t *testing.T) {
	was := ofContainer
	t.Cleanup(func() { ofContainer = was })
	in, beside := Spec{Folder: "/box", Memory: 1000}, Spec{}
	for name, c := range map[string]struct {
		files map[string]string
		now   noMemory
		spec  Spec
		want  string
	}{
		"nobody was ended":                   {nil, noMemory{}, in, ""},
		"another program of this computer":   {nil, noMemory{computer: 1}, in, ""},
		"the limit of the box":               {nil, noMemory{own: 1, killed: 1, computer: 1}, in, limitMemory},
		"it was short of it and got over":    {nil, noMemory{own: 1}, in, limitMemory}, // its last program ended with a fault
		"the computer had none":              {map[string]string{"memory.max": "1000\n", "memory.peak": "300\n"}, noMemory{killed: 1, computer: 1}, in, limitComputer},
		"a group around it, or the computer": {map[string]string{"memory.max": "1000\n", "memory.peak": "990\n"}, noMemory{killed: 1, computer: 1}, in, limitUnclear},
		"a limit that nobody sees":           {map[string]string{"memory.max": "max\n", "memory.peak": "990\n"}, noMemory{killed: 1, computer: 1}, in, limitUnclear},
		"a limit that nobody sees, another":  {map[string]string{"memory.max": "max\n", "memory.peak": "300\n"}, noMemory{killed: 1, computer: 1}, in, limitComputer},
		"a kernel that keeps no peak":        {map[string]string{"memory.max": "1000\n"}, noMemory{killed: 1, computer: 1}, in, limitUnclear},
		"beside Agenity":                     {nil, noMemory{computer: 1}, beside, limitComputer},
		"beside Agenity, and nobody was":     {nil, noMemory{own: 1, killed: 1}, beside, ""},
	} {
		ofContainer = t.TempDir()
		put(t, ofContainer, c.files)
		if got := c.now.since(noMemory{}, c.spec); got != c.want {
			t.Errorf("%s: %q, not %q", name, got, c.want)
		}
	}
	put(t, ofContainer, map[string]string{"memory.events": "low 0\nhigh 0\nmax 12\noom 3\noom_kill 2\noom_group_kill 0\n"})
	if is := memoryNow(); is.own != 3 || is.killed != 2 {
		t.Errorf("%+v", is)
	}
}

func self(t *testing.T) []string {
	t.Helper()
	me, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	return []string{me}
}

// boxed runs a script in a box. own is the folder that belongs to it.
func boxed(t *testing.T, ctx context.Context, own, script string, more func(*Spec)) (string, int, error) {
	t.Helper()
	var out bytes.Buffer
	spec := Spec{Run: []string{"/bin/sh", "-c", script}, Dir: own, Env: boxEnv(own, own, own), Write: []string{own}}
	if more != nil {
		more(&spec)
	}
	e, err := runBox(ctx, self(t), spec, &out)
	return out.String(), e.Code, err
}

func TestABoxHidesWhatIsNotItsOwn(t *testing.T) {
	walls := WallsHere()
	t.Logf("this kernel: Landlock %d, %+v", landlockVersion(), walls)
	if !walls.Files || !walls.Sockets {
		t.Skip("this computer has no walls: a round would not run beside agents that have containers")
	}
	state, own := t.TempDir(), t.TempDir()
	put(t, state, map[string]string{"git-accounts.json": "ghp_secret", "homes/ben/.claude/.credentials.json": "sk_secret"})
	t.Setenv("AGENITY_AUTH_TOKEN", "env_secret")
	me := strconv.Itoa(os.Getpid())
	asked := exec.Command("sleep", "60")
	asked.Env = []string{"CLAUDE_CODE_OAUTH_TOKEN=agent_secret"}
	if err := asked.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = asked.Process.Kill(); _ = asked.Wait() }()

	for name, script := range map[string]string{
		"the state folder":            "cat " + state + "/git-accounts.json",
		"the names in it":             "ls " + state,
		"the sign-in of an agent":     "cat " + state + "/homes/ben/.claude/.credentials.json",
		"writing there":               "echo x > " + state + "/new",
		"by a link":                   "ln -s " + state + " l && cat l/git-accounts.json",
		"the home of the person":      "ls " + os.Getenv("HOME"),
		"the environment of Agenity":  "cat /proc/" + me + "/environ",
		"the environment of an agent": "cat /proc/" + strconv.Itoa(asked.Process.Pid) + "/environ",
		"the memory of Agenity":       "head -c1 /proc/" + me + "/mem",
		"the files that it has open":  "ls -l /proc/" + me + "/fd/",
		"the root of Agenity":         "cat /proc/" + me + "/root" + state + "/git-accounts.json",
		"another folder for all":      "ls /tmp /var/tmp",
		"keys of the installation":    "ls /etc/shadow /etc/ssh /etc",
	} {
		out, code, err := boxed(t, t.Context(), own, script, nil)
		if err != nil {
			t.Fatal(err)
		}
		if code == 0 || strings.Contains(out, "secret") {
			t.Errorf("%s: exit %d, %s", name, code, out)
		}
	}
	// Its own environment has none of them, and what a build needs works.
	out, code, err := boxed(t, t.Context(), own, "env; echo a > f && mkdir d && mv f d/g && cat d/g && ls /usr/bin >/dev/null && echo x | cat >/dev/null && (sleep 0.1 & wait) && echo fine", nil)
	if err != nil || code != 0 || !strings.HasSuffix(out, "a\nfine\n") {
		t.Errorf("exit %d, %v: %s", code, err, out)
	}
	if strings.Contains(out, "secret") || strings.Contains(out, "HOME="+os.Getenv("HOME")+"\n") {
		t.Errorf("the environment of the round has more than it should:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(state, "new")); err == nil {
		t.Error("it wrote into the state folder")
	}
}

// Behind a socket file can stand a program with all rights of the person: podman, systemd, an ssh-agent.
func TestABoxReachesNoSocketAndNoPortOfAgenity(t *testing.T) {
	if walls := WallsHere(); !walls.Sockets {
		t.Skip("no walls here")
	}
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 to knock with")
	}
	own := t.TempDir()
	socket := filepath.Join(own, "s") // also in a folder of its own: it is the call that is refused
	ln, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	knock := func(kind, at string) string {
		return fmt.Sprintf("%s -c 'import socket\ns=socket.socket(socket.%s)\ns.connect(%s)\nprint(\"in\")'", python, kind, at)
	}
	if out, code, err := boxed(t, t.Context(), own, knock("AF_UNIX", `"`+socket+`"`), nil); err != nil || code == 0 || strings.Contains(out, "in\n") || !strings.Contains(out, "ermission denied") {
		t.Errorf("a socket file: exit %d, %v: %s", code, err, out)
	}
	if out, code, err := boxed(t, t.Context(), own, python+" -c 'import socket\na,b=socket.socketpair()\na.send(b\"x\")\nprint(b.recv(1))'", nil); err != nil || code != 0 {
		t.Errorf("a pair of sockets, which Node and Python need: exit %d, %v: %s", code, err, out)
	}

	agenity, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer agenity.Close()
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	port := func(ln net.Listener) int { return ln.Addr().(*net.TCPAddr).Port }
	closed := func(s *Spec) { s.Ports = []int{port(agenity)} }
	began := time.Now()
	out, code, err := boxed(t, t.Context(), own, knock("AF_INET", fmt.Sprintf(`("127.0.0.1",%d)`, port(other))), closed)
	if err != nil || code != 0 {
		t.Errorf("another port: exit %d, %v: %s", code, err, out)
	}
	t.Logf("a box with closed ports takes %s", time.Since(began))
	out, code, err = boxed(t, t.Context(), own, knock("AF_INET", fmt.Sprintf(`("127.0.0.1",%d)`, port(agenity))), closed)
	if WallsHere().Ports && (err != nil || code == 0) {
		t.Errorf("the port of Agenity: exit %d, %v: %s", code, err, out)
	}
}

func alive(pid int) bool { return syscall.Kill(pid, 0) == nil }

func pidIn(t *testing.T, file string) int {
	t.Helper()
	for range 3000 {
		if b, err := os.ReadFile(file); err == nil && len(bytes.TrimSpace(b)) > 0 {
			pid, err := strconv.Atoi(string(bytes.TrimSpace(b)))
			if err != nil {
				t.Fatal(err)
			}
			return pid
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s does not come", file)
	return 0
}

func goesAway(t *testing.T, pid int) {
	t.Helper()
	for range 200 {
		if !alive(pid) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Errorf("process %d is still there", pid)
	_ = syscall.Kill(pid, syscall.SIGKILL)
}

func TestNothingOfABoxStays(t *testing.T) {
	const loose = "setsid sh -c 'echo $$ >pid; exec sleep 300' >/dev/null 2>&1 &\nwhile [ ! -s pid ]; do sleep 0.02; done\n"
	t.Run("what cuts itself loose, when the round is over", func(t *testing.T) {
		own := t.TempDir()
		_, code, err := boxed(t, t.Context(), own, loose+"touch over\nexit 3", nil)
		ended := time.Now()
		if err != nil || code != 3 {
			t.Errorf("exit %d, %v", code, err)
		}
		over, err := os.Stat(filepath.Join(own, "over"))
		if err != nil {
			t.Fatal(err)
		}
		if d := ended.Sub(over.ModTime()); d > 10*time.Second { // not from its start, which takes long on a full computer
			t.Errorf("it waited %s for what was left behind", d)
		}
		goesAway(t, pidIn(t, filepath.Join(own, "pid")))
	})
	// A box may have 2,048 (places.jobPids), and a check that starts as many as it can leaves them all.
	t.Run("almost as many as a box can have", func(t *testing.T) {
		var began, over time.Time
		many := "touch began; i=0; while [ $i -lt 1800 ]; do sleep 300 >/dev/null 2>&1 & i=$((i+1)); done\ntouch over\nexit 3"
		own := t.TempDir()
		_, code, err := boxed(t, t.Context(), own, many, nil)
		for name, at := range map[string]*time.Time{"began": &began, "over": &over} {
			is, e := os.Stat(filepath.Join(own, name))
			if e != nil {
				t.Fatal(e)
			}
			*at = is.ModTime()
		}
		if err != nil || code != 3 {
			t.Errorf("exit %d, %v", code, err)
		}
		d, starts := time.Since(over), over.Sub(began)
		t.Logf("what it left behind was started in %s and gone after %s", starts, d)
		if d > max(5*time.Second, 12*starts) { // on a full computer to start them takes long too, and to end them five times as long
			t.Errorf("it took %s to end what was started in %s", d, starts)
		}
	})
	t.Run("at the limit", func(t *testing.T) {
		own := t.TempDir()
		limit := errors.New("the limit")
		ctx, reached := context.WithCancelCause(t.Context())
		go func() {
			defer reached(limit)
			for range 6000 { // until it has left something behind
				if is, err := os.Stat(filepath.Join(own, "pid")); err == nil && is.Size() > 0 {
					return
				}
				time.Sleep(10 * time.Millisecond)
			}
		}()
		if _, _, err := boxed(t, ctx, own, loose+"trap '' TERM INT; while :; do sleep 1; done", nil); !errors.Is(err, limit) {
			t.Errorf("it ended with %v", err)
		}
		goesAway(t, pidIn(t, filepath.Join(own, "pid")))
	})
	t.Run("when Agenity is killed", func(t *testing.T) {
		own := t.TempDir()
		daemon := exec.Command(self(t)[0], "-test.run=^TestDaemonOfABox$")
		daemon.Env = append(os.Environ(), "BOX_OF="+own)
		if err := daemon.Start(); err != nil {
			t.Fatal(err)
		}
		pid := pidIn(t, filepath.Join(own, "pid"))
		_ = daemon.Process.Kill()
		_ = daemon.Wait()
		goesAway(t, pid)
	})
}

// TestDaemonOfABox is no test: it is the program that is killed in the one before.
func TestDaemonOfABox(t *testing.T) {
	own := os.Getenv("BOX_OF")
	if own == "" {
		t.Skip("only a helper")
	}
	_, _, _ = boxed(t, t.Context(), own, "echo $$ >pid; exec sleep 300", nil)
}

func TestABoxGoesLast(t *testing.T) {
	out, code, err := boxed(t, t.Context(), t.TempDir(), "nice; cat /proc/self/oom_score_adj; ulimit -H -c", nil)
	if err != nil || code != 0 || out != "19\n1000\n0\n" {
		t.Errorf("exit %d, %v: %q", code, err, out)
	}
}

func TestNoWallsNoRound(t *testing.T) {
	if walls := WallsHere(); walls.Files && walls.Sockets {
		t.Skip("there are walls here")
	}
	if _, _, err := boxed(t, t.Context(), t.TempDir(), "true", func(s *Spec) { s.Must = true }); !errors.Is(err, ErrNoWalls) {
		t.Errorf("it ran: %v", err)
	}
}
