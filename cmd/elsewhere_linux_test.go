package cmd

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"fmt"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
	"github.com/agenity-org/agenity/internal/rooms"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/safety/standin"
)

// This test program is the container too: with asContainer it does what `agenity elsewhere`
// does, and with asFirst what that does as the first process of a container. The git of an
// agent runs it as `agenity git-login`.
const asContainer, asFirst, asAgenity = "TEST_IS_A_CONTAINER", "TEST_IS_THE_FIRST_PROCESS", "TEST_IS_AGENITY"

func init() { standin.Registers() }

func TestMain(m *testing.M) {
	os.Setenv("CHEPHERD_AGENTS_BESIDE", "1") // the agents of these tests have no container
	standin.Main(nil)
	switch {
	case len(os.Args) >= 2 && os.Args[1] == delivery.BoxCommand: // a step of a round, see rounds_linux_test.go
		os.Exit(delivery.ServeBox(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	case len(os.Args) == 2 && os.Args[1] == runtime.GitLoginCommand:
		if err := Execute(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	case os.Getenv(asAgenity) != "":
		if err := Execute(); err != nil {
			os.Exit(1)
		}
		os.Exit(0)
	case os.Getenv(asFirst) != "":
		_ = os.Unsetenv(asFirst)
		_ = unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0)
		_ = unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0)
		if err := asInit(); err != nil {
			panic(err)
		}
	case os.Getenv(asContainer) != "":
		aloneAtThePort()
		if err := elsewhere(); err != nil {
			_, _ = os.Stderr.WriteString(err.Error() + "\n")
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// aloneAtThePort waits until no other test has a container: each real one has an address of its own, and
// here they all listen at the same port of this computer. It ends with this process.
func aloneAtThePort() {
	for {
		ln, err := net.Listen("unix", "@agenity-test-container")
		if err == nil {
			theOnlyContainer = ln
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
}

var theOnlyContainer net.Listener

// containerProcess starts `agenity elsewhere` as a process of its own, with a token.
func containerProcess(t *testing.T, more ...string) (h *line.Host, token, home string, p *exec.Cmd) {
	t.Helper()
	h, err := line.NewHost(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, 32)))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(func() { h.Close(); srv.Close() })
	token, home = h.Invite("ada", time.Minute), t.TempDir()
	door := line.Door{To: "ws" + strings.TrimPrefix(srv.URL, "http") + "/line", As: "ada", Token: token, Key: h.Fingerprint()}
	p = exec.Command(os.Args[0], "elsewhere")
	p.Env = append([]string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + home, asContainer + "=1",
		line.Variable + "=" + door.String(), "CHEPHERD_LINE=" + door.String(),
	}, more...)
	var said bytes.Buffer
	p.Stderr, p.WaitDelay = &said, 3*time.Second
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = p.Process.Signal(syscall.SIGTERM) // the first process of a container ends the others
		_ = p.Wait()
		if t.Failed() {
			t.Logf("the container says: %s", &said)
		}
	})
	return h, token, home, p
}

func runsIn(t *testing.T, h *line.Host, script string) string {
	t.Helper()
	s, err := h.Session("ada", t.Name(), session.Spec{Command: []string{"sh", "-c", script}, RingBytes: session.MaxRingBytes})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.Done():
	case <-time.After(30 * time.Second):
		t.Fatalf("it does not end; it shows %q", s.RingSnapshot())
	}
	return string(s.RingSnapshot())
}

// What the agent can read in its container holds nothing with which somebody gets in: not its
// environment, no command line, not what the other processes were started with, and no file.
func TestAnAgentElsewhereFindsNoToken(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root reads everything")
	}
	h, token, home, _ := containerProcess(t, asFirst+"=1")
	out := runsIn(t, h, `env; for p in $PPID $(ps -o ppid= -p $PPID); do echo "process $p"
		cat /proc/$p/cmdline | tr '\0' ' '; cat /proc/$p/environ | tr '\0' '\n'; head -c 1 /proc/$p/mem; done; ls -laR `+home+`; echo end`)
	if strings.Contains(out, token) || strings.Contains(out, "_LINE=") || !strings.Contains(out, "end") {
		t.Errorf("the agent sees its token: %s", out)
	}
	if n := strings.Count(out, "environ: Permission denied"); n != 2 {
		t.Errorf("the agent can read what %d of the two processes above it were started with: %s", 2-n, out)
	}
	err := filepath.WalkDir(home, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			t.Errorf("there is a file that nobody asked for: %s", p)
		}
		return err
	})
	if err != nil {
		t.Error(err)
	}
}

// The container of a computer in the open internet finds the hub by its door, and ends when
// Agenity does not want it any more. Its last line says why.
func TestAContainerWithItsDoorOnAHub(t *testing.T) {
	h := newHomeOnAHub(t)
	door := h.invites("ada")
	h.Drop("ada")
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	p := exec.CommandContext(ctx, os.Args[0], "elsewhere")
	p.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir(), asContainer + "=1", line.Variable + "=" + door.String()}
	out, err := p.CombinedOutput()
	if err == nil || ctx.Err() != nil || !strings.HasSuffix(string(out), "\n"+line.ErrRefused.Error()+" ("+rooms.ErrFarewell.Error()+")\n") {
		t.Errorf("it ended with %v and said %s", err, out)
	}
}

// The first process of a container takes away what ended without a parent, and ends as the
// real one does.
func TestTheFirstProcessOfAContainer(t *testing.T) {
	h, _, _, p := containerProcess(t, asFirst+"=1")
	out := runsIn(t, h, `sh -c 'sleep 0.2 & echo left $!'; sleep 1; echo end`)
	left := regexp.MustCompile(`left (\d+)`).FindStringSubmatch(out)
	if left == nil {
		t.Fatalf("it shows %q", out)
	}
	if _, err := os.Stat("/proc/" + left[1]); err == nil {
		t.Errorf("process %s ended and is still there", left[1])
	}
	if err := p.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := p.Wait(); err != nil {
		t.Errorf("it ends with %v after a SIGTERM", err)
	}
}

// The last line of a container that has ended is all that its place knows of the reason. So it is
// that reason alone.
func TestTheLastLineOfAContainerSaysWhy(t *testing.T) {
	h, _, _, p := containerProcess(t)
	h.Drop("ada")
	said := p.Stderr.(*bytes.Buffer)
	err := p.Wait()
	if p.ProcessState.ExitCode() != 1 {
		t.Errorf("it ended with %v", err)
	}
	lines := strings.Split(strings.TrimSpace(said.String()), "\n")
	if last := lines[len(lines)-1]; last != "Agenity does not let this computer in: Agenity does not expect this computer (any more)" {
		t.Errorf("its last line is %q", last)
	}
}
