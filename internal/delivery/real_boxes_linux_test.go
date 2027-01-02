package delivery

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/agenity-org/agenity/connectors"
	boxjobs "github.com/agenity-org/agenity/connectors/podman"
	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/places"
)

// What only a real container has: walls and limits. scripts/boxes-real-podman.sh runs these.

func needsPodman(t *testing.T) {
	t.Helper()
	if os.Getenv("AGENITY_TEST_PODMAN") == "" {
		t.Skip("this needs a real podman: scripts/boxes-real-podman.sh")
	}
}

// Nothing of this computer and nothing of another box is in a box.
func TestABoxIsShut(t *testing.T) {
	needsPodman(t)
	b := newBench(t)
	b.boxed()
	put(t, b.state, map[string]string{"git-accounts.json": "ghp_secret"})
	t.Setenv("GITHUB_TOKEN", "env_secret")
	t.Setenv("https_proxy", "http://ada:proxy_secret@127.0.0.1:1")
	b.run()
	home, _ := os.UserHomeDir()
	no := func(name, script string) string {
		return "if ( " + script + " ) >/dev/null 2>&1; then echo \"OPEN " + name + "\"; fi\n"
	}
	// The other one is there all the time, with a program that can be recognised. With the broken files
	// it ends at once, so it is there once and not twice.
	// Each leaves its mark wherever it can write. A step cannot list /home, so the folders are named; and
	// grep says 0 only with -q when it also meets something that it may not read.
	const folders = "../home ../tmp ../cache /tmp /var/tmp /run"
	marks := func(whose string) string {
		return "for d in " + folders + "; do echo mark-of-" + whose + " >$d/mark && echo \"LEFT $d\"; done 2>/dev/null\n"
	}
	other := b.push("feat/8-other", "the other one (#8)", map[string]string{"tasks/check": marks("the-other") + "cp /bin/sleep ../home/othersleep\n" + honest + "../home/othersleep 20\n"})
	gitIn(t, b.clone, "checkout", "-q", "main")
	// How it looks finds what is there: the same for a program and the marks of its own.
	own := marks("this-one") + "cp /bin/sleep ../home/ownsleep\n../home/ownsleep 10 &\n"
	finds := "cat /proc/[0-9]*/cmdline 2>/dev/null | tr '\\0' ' ' | grep -q 'ownsl[e]ep' && echo FOUND a program\n" +
		"for d in " + folders + "; do grep -rqs 'mark-of-this-on[e]' $d && echo \"FOUND $d\"; done\n"
	look := own + "id\nls /proc | grep '^[0-9]' | tr '\\n' ' '\ncat /proc/net/dev\nmount\nenv\nsleep 3\n" + finds +
		no("a program of the other box", "cat /proc/[0-9]*/cmdline | tr '\\0' ' ' | grep 'othersl[e]ep'") +
		no("a file of the other box", "grep -rqs 'mark-of-the-oth[e]r' /home ../tools "+folders) +
		no("the state of Agenity", "ls "+b.state) + no("the repository", "ls "+b.origin) + no("the home of the person", "ls "+home+"/.local/share/containers") +
		no("a socket of podman", "find / -name 'podman*.sock' | grep .") + no("the network", "curl -m 3 --noproxy '*' -sS https://1.1.1.1/") +
		no("a way into a network", "[ $(wc -l </proc/net/route) -gt 1 ]") + no("the image", "touch /usr/local/bin/mise || touch /etc/x || touch /x") +
		no("root", "[ $(id -u) = 0 ]") + no("rights of root", "grep -q 'CapEff:.*[1-9a-f]' /proc/self/status") + no("mounting", "mount -t tmpfs x /tmp") +
		no("a way to new rights", "! grep -q 'NoNewPrivs:.*1' /proc/self/status") + no("what a step started and cannot end", "sleep 60 & ! kill -9 $!") +
		honest
	one := b.ends(b.push("feat/7-look", "looks around (#7)", map[string]string{"tasks/check": look}), Green)
	log := read(t, b.rounds.LogFile(one.ID))
	if strings.Contains(log, "OPEN ") || strings.Contains(log, "secret") || !strings.Contains(log, "FOUND a program") {
		t.Errorf("the log:\n%s", log)
	}
	for _, d := range strings.Fields(folders) {
		left, found := strings.Contains(log, "LEFT "+d+"\n"), strings.Contains(log, "FOUND "+d+"\n")
		if left != found || !left && d != "/run" { // that one can belong to root
			t.Errorf("%s: it left its mark there: %v, and found it: %v", d, left, found)
		}
	}
	if r := b.until(other, func(Round) bool { return true }); r.State != Runs || r.Step != "check" {
		t.Errorf("the other box was not there all the time: %+v", r)
	}
	b.ends(other, Green)
}

func TestABoxHasLimits(t *testing.T) {
	needsPodman(t)
	b := newBench(t)
	b.limit = 3 * time.Minute
	engine := b.boxed()
	if is, err := b.site.Facts(t.Context()); err != nil || strings.Contains(strings.Join(is.NotLimited, " "), "memory") || strings.Contains(strings.Join(is.NotLimited, " "), "pids") {
		t.Fatalf("this podman cannot limit, so nothing is proven here: %+v, %v", is, err)
	}
	b.run()
	if err := b.rounds.Set(Settings{Limits: Limits{MemoryMiB: 1024, DiskMiB: 1024}}); err != nil {
		t.Fatal(err)
	}
	// What Agenity says is what the container has.
	small := b.ends(b.push("feat/small", "how big (#7)", map[string]string{"tasks/check": tellsSize + honest}), Green)
	gitIn(t, b.clone, "checkout", "-q", "main")
	log := read(t, b.rounds.LogFile(small.ID))
	if size, pids := sizeInside(t, log); !strings.HasSuffix(size, " processors, 1 GB of memory") || !strings.Contains(log, size+" and 1 GB of disk") || pids < 100 || pids > 4000 {
		t.Errorf("a box has %q and %d processes, and the log says:\n%s", size, pids, log)
	}
	// And it has that from Agenity: one that nobody limits says so.
	if bare := engine.(realPodman).ask("run", "--rm", "--network", "none", os.Getenv("AGENITY_TEST_PODMAN"), "cat", "/sys/fs/cgroup/memory.max"); strings.TrimSpace(bare) != "max" {
		t.Errorf("a container without a limit has %q of memory, so the numbers above prove nothing", bare)
	}
	// Why podman.go starts a box in one group and not in two, seen here and not only read: the kernel counts a
	// limit at the group whose limit it was.
	const goesOver = "head -c 300000000 /dev/zero | tail | wc -c; cd /sys/fs/cgroup; echo; grep -H . memory.events memory.max memory.peak || true"
	for _, more := range [][]string{nil, {"--annotation", "run.oci.systemd.subgroup="}} {
		said, err := engine.(realPodman).tries(slices.Concat([]string{"run", "--rm", "--network", "none", "--memory", "128m", "--memory-swap", "128m"}, more,
			[]string{os.Getenv("AGENITY_TEST_PODMAN"), "sh", "-c", goesOver})...)
		t.Logf("a container that goes over its limit, with %q: %v\n%s", more, err, said)
		if more != nil && err == nil && (!strings.Contains(said, "memory.events:oom_kill 1") || strings.Contains(said, "memory.events:oom 0")) {
			t.Error("it does not see that it was its own limit")
		}
	}
	ticket := 100
	for name, c := range map[string]struct{ script, limit, first string }{
		// tail keeps all of a line that does not end.
		"memory": {"head -c 3000000000 /dev/zero | tail | wc -c; echo $? >/dev/null; exit 1\n", limitMemory, "check needed more than the 1 GB of memory that a box may use"},
		"disk":   {"head -c 1500000000 /dev/zero >big; sleep 60\n", limitDisk, "check wrote more than the 1 GB that a box may write"},
		"tmp":    {"head -c 1500000000 /dev/zero >/tmp/big\n", "", ""}, // it is in the memory, and has a size
		"many":   {"for i in $(seq 4000); do sleep 60 & done\necho all of them\nexit 1\n", "", ""},
	} {
		ticket++ // each has its own: one does not stand still because others were red
		one := b.ends(b.push("feat/"+name, fmt.Sprintf("too much (#%d)", ticket), map[string]string{"tasks/check": c.script}), Red)
		if one.Limit != c.limit || !strings.HasPrefix(one.First, c.first) {
			t.Errorf("%s: %+v\n%s", name, one, read(t, b.rounds.LogFile(one.ID)))
		}
		if log := read(t, b.rounds.LogFile(one.ID)); name == "many" && (strings.Contains(log, "all of them") || !strings.Contains(log, "ork")) {
			t.Errorf("it could start 4,000 processes:\n%s", log)
		}
		if d := one.Over.Sub(*one.Began); d > 30*time.Second {
			t.Errorf("%s: it was ended after %s", name, d)
		}
		gitIn(t, b.clone, "checkout", "-q", "main")
	}
	b.nothingLeft(engine)
}

// Whether the hosts of the list are enough shows only the real mise with the real tools: a project of
// each stack as Agenity begins it, in a box, fetched from the network.
func TestTheToolsOfEachStackComeIntoABox(t *testing.T) {
	image := os.Getenv("AGENITY_TEST_PODMAN_TOOLS")
	if image == "" {
		t.Skip("this fetches some 300 MB from the network: scripts/boxes-real-podman.sh")
	}
	t.Setenv("AGENITY_TEST_PODMAN", image)
	for _, stack := range Stacks(allKits) {
		t.Run(stack, func(t *testing.T) {
			b := newBench(t)
			engine := b.boxed()
			gitIn(t, b.clone, "rm", "-rq", ".")
			if _, err := WriteLine(b.clone, Wanted{Stack: stack}); err != nil {
				t.Fatal(err)
			}
			gitIn(t, b.clone, "add", "-A")
			b.limit = 5 * time.Minute
			b.run()
			for n, message := range []string{"The line stands (#1)", "once more, out of the stock (#1)"} {
				one := b.ends(b.push("feat/line", message, map[string]string{"notes": message}), Green)
				t.Logf("%d: %s, refused %q: %+v", n, sentence(one), one.Refused, one.Took)
				if len(one.Refused) > 0 {
					t.Errorf("it wanted %q", one.Refused)
				}
				b.nothingLeft(engine)
			}
		})
	}
}

// A real Chromium with a real window in a real container, with the packages of the recipe of the agents' image: whether the
// usual filter of podman lets a box have its sockets and its display, whether the libraries are enough, and whether the
// addresses of the browser are right. The project is the one of testdata, with a small extension of its own.
func TestARealBrowserInABox(t *testing.T) {
	image := os.Getenv("AGENITY_TEST_PODMAN_BROWSER")
	if image == "" {
		t.Skip("this fetches some 500 MB from the network: scripts/boxes-real-podman.sh")
	}
	t.Setenv("AGENITY_TEST_PODMAN", image)
	b := newBench(t)
	engine := b.boxed()
	b.browser, b.tests = &browsers.Kept{Dir: t.TempDir()}, connectors.Here.Browsers("")
	if b.tests.Why != "" {
		t.Skip("nobody in the image has a browser: " + b.tests.Why)
	}
	gitIn(t, b.clone, "rm", "-rq", ".")
	if err := os.CopyFS(b.clone, os.DirFS("testdata/browser")); err != nil {
		t.Fatal(err)
	}
	put(t, b.clone, map[string]string{toRun.File: `[tools]
node = "22.21.1"
[tasks.setup]
run = "npm ci"
[tasks.check]
run = "WINDOW=small node walk.mjs && WINDOW=no node walk.mjs"
[tasks.walk]
run = "node walk.mjs"
`})
	gitIn(t, b.clone, "add", "-A")
	b.limit = 10 * time.Minute
	b.run()
	for n, message := range []string{"It opens a window (#1)", "once more, out of the stock (#1)"} {
		one := b.ends(b.push("feat/window", message, map[string]string{"notes": message}), Green)
		log := read(t, b.rounds.LogFile(one.ID))
		t.Logf("%d: %s, refused %q: %+v\n%s", n, sentence(one), one.Refused, one.Took, log)
		if one.NoWalk || !strings.Contains(log, "was laid in, in ") {
			t.Error("the walk did not run, or not with this browser")
		}
		b.nothingLeft(engine)
	}
}

// What podman answers when an image is not there differs from one to the next. Its code does not.
func TestAnImageThatIsNotThere(t *testing.T) {
	needsPodman(t)
	_, p := podman(t, "")
	_, err := (&boxjobs.Jobs{Command: p.Command, Image: "localhost/agenity-is-not-there:now", Owner: owner}).Facts(t.Context())
	no := (*places.Refusal)(nil)
	if !errors.As(err, &no) || no.Code != places.NotPossible || no.Later {
		t.Errorf("%v", err)
	}
}

// ─── Agenity is killed ───────────────────────────────────────────

const holdsABox = "holds-a-box"

// holdABox is another Agenity: it opens a box and waits.
func holdABox() int {
	b, err := newBoxes()
	if err == nil {
		p := &boxjobs.Jobs{Command: strings.Split(os.Getenv("THE_PODMAN"), " "), Image: os.Getenv("THE_IMAGE"), Owner: owner}
		_, err = b.open(context.Background(), Site{Boxes: p, Kind: OnComputer}, "r1", Where{Limits: Limits{MemoryMiB: 1024, DiskMiB: 1024}, Cores: 1, Minutes: 5}, allKits, nil, io.Discard, func(waitsFor) {})
	}
	if err != nil {
		fmt.Println("no box:", err)
		return 1
	}
	fmt.Println("open")
	time.Sleep(time.Minute)
	return 0
}

func TestABoxEndsWithAgenity(t *testing.T) {
	engine, p := podman(t, "")
	cmd := exec.Command(self(t)[0], holdsABox)
	cmd.Env = append(os.Environ(), "THE_PODMAN="+strings.Join(p.Command, " "), "THE_IMAGE="+p.Image)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if said, _ := bufio.NewReader(out).ReadString('\n'); said != "open\n" || len(engine.Left()) == 0 {
		t.Fatalf("%q, and there is %q", said, engine.Left())
	}
	_ = cmd.Process.Kill() // as the system does it: nothing is tidied up
	_ = cmd.Wait()
	if slices.Contains(p.Command, "--remote") { // podman is a service then, and goes on. The next Agenity tidies up
		if err := p.Sweep(t.Context()); err != nil {
			t.Error(err)
		}
	}
	for range 300 {
		if len(engine.Left()) == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Errorf("%q are left", engine.Left())
}
