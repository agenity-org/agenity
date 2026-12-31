package places

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/places/podmantest"
)

// The test program is the stand-in for podman, and the program in its containers too.
func TestMain(m *testing.M) {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case podmantest.Command:
			os.Exit(podmantest.Main(os.Args[2:]))
		case "job":
			os.Exit(aJob(os.Args[2:]))
		}
	}
	os.Exit(m.Run())
}

// aJob is what runs in the containers of these tests: it answers each line.
func aJob(args []string) int {
	fmt.Fprintln(os.Stderr, "the job begins")
	for lines := bufio.NewScanner(os.Stdin); lines.Scan(); {
		switch line := lines.Text(); line {
		case "end":
			return 7
		case "pass":
			fmt.Println(os.Getenv("THE_PASS"))
		default:
			here, _ := os.Getwd()
			fmt.Printf("%s %q in %s\n", line, args, here)
		}
	}
	return 0
}

func aJobOrder(id string) Order {
	return Order{ID: id, Name: "a job", Job: true, CPUs: 2, MemoryMiB: 2048, DiskMiB: 4096, EndsAfter: time.Minute, Arguments: []string{"job", "one"}, Settings: map[string]string{"THE_PASS": "secret-value"}}
}

func aPodman(t *testing.T) (*Podman, *podmantest.Engine) {
	engine := podmantest.New(t)
	return &Podman{Command: engine.Call(), Image: "chepherd-agent:latest", Owner: "0a1b2c3d"}, engine
}

func ends(t *testing.T, p *Podman, id string) Status {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	for now := (Status{}); ; {
		next, err := p.State(ctx, id, now)
		if err != nil {
			t.Fatalf("%s: %v after %+v", id, err, now)
		}
		if now = next; now.State.Over() {
			return now
		}
	}
}

func TestAJobInPodman(t *testing.T) {
	p, engine := aPodman(t)
	if err := p.Offers(t.Context(), aJobOrder("r1")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"r1", "r2"} { // side by side
		if _, err := p.Start(t.Context(), aJobOrder(id)); err != nil {
			t.Fatal(err)
		}
	}
	var folders []string
	for _, id := range []string{"r1", "r2"} {
		line, err := p.Line(id)
		if err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(line, "hello")
		fmt.Fprintln(line, "pass")
		from := bufio.NewReader(line)
		said, _ := from.ReadString('\n')
		pass, _ := from.ReadString('\n')
		if !strings.HasPrefix(said, `hello ["one"] in `) || pass != "secret-value\n" {
			t.Errorf("%s said %q and %q", id, said, pass)
		}
		folders = append(folders, said)
	}
	if folders[0] == folders[1] {
		t.Errorf("they share a folder: %q", folders)
	}
	if left := engine.Left(); len(left) != 2 || left[0] != "agenity-job-0a1b2c3d-r1" {
		t.Errorf("the containers are %q", left)
	}
	if all, err := p.List(t.Context()); err != nil || len(all) != 2 || all[0].ID != "r1" || all[0].State != Starting {
		t.Errorf("%+v, %v", all, err)
	}
	line, _ := p.Line("r1")
	fmt.Fprintln(line, "end")
	if s := ends(t, p, "r1"); s.State != Ended || s.ExitCode == nil || *s.ExitCode != 7 {
		t.Errorf("%+v", s)
	}
	if said, err := p.Log(t.Context(), "r1"); err != nil || !strings.Contains(said, "the job begins") {
		t.Errorf("%q, %v", said, err)
	}
	if err := p.Stop(t.Context(), "r2"); err != nil {
		t.Fatal(err)
	}
	if s := ends(t, p, "r2"); s.State != Stopped {
		t.Errorf("%+v", s)
	}
	if left := engine.Left(); len(left) != 0 {
		t.Errorf("%q are left", left)
	}
	for _, call := range engine.Calls() {
		if strings.Contains(call, "secret-value") {
			t.Errorf("everybody on this computer reads the pass: %s", call)
		}
	}
}

// Whoever writes the order wrong hears it from the stand-in, as from podman. This holds what the
// record promises (docs/adr/0039), word for word.
func TestTheOrderOfABox(t *testing.T) {
	p := &Podman{Owner: "0a1b2c3d", Flags: func() []string { return []string{"--no-healthcheck"} }}
	got := strings.Join(p.arguments(Facts{image: "sha256:ab"}, aJobOrder("r1")), " ")
	want := "run --interactive --rm --name agenity-job-0a1b2c3d-r1 --label agenity.org/job-of=0a1b2c3d --pull never --log-driver none --network none --hostname box " +
		"--http-proxy=false --cap-drop all --security-opt no-new-privileges --read-only --tmpfs /tmp:rw,exec,nosuid,nodev,size=512m --volume /home/agent --workdir /home/agent " +
		"--stop-signal KILL --timeout 60 --entrypoint /usr/local/bin/agenity --memory 2048m --memory-swap 2048m --shm-size 512m --cpus 2 --cpu-shares 256 --pids-limit 2048 " +
		"--no-healthcheck --env THE_PASS sha256:ab job one"
	if got != want {
		t.Errorf("\n%s, not\n%s", got, want)
	}
}

func TestAComputerThatCannotLimit(t *testing.T) {
	p, engine := aPodman(t)
	engine.Put("facts", "8 17179869184 [memory pids]")
	is, err := p.Facts(t.Context())
	if err != nil || !slices.Equal(is.NotLimited, []string{"cpu"}) || is.Cores != 8 || is.MemoryMiB != 16384 {
		t.Fatalf("%+v, %v", is, err)
	}
	if _, err := p.Start(t.Context(), aJobOrder("r1")); err != nil {
		t.Fatal(err)
	}
	line, _ := p.Line("r1")
	fmt.Fprintln(line, "end")
	if s := ends(t, p, "r1"); s.State != Ended || *s.ExitCode != 7 {
		t.Errorf("without a limit for the processor it does not start: %+v", s)
	}
}

func TestWhyThereIsNoBox(t *testing.T) {
	for name, c := range map[string]struct {
		put, text, want string
		later           bool
	}{
		"no image":     {"image", "", "but not the image of the agents", false},
		"an old image": {"image", "sha256:ab", "from before Agenity had boxes", false},
		"no answer":    {"fault", "cannot connect to the socket", "Podman does not answer: cannot connect", false},
		// It is there, and podman cannot look at it now.
		"a locked storage": {"locked", "database is locked", "Podman does not answer: database is locked", true},
	} {
		p, engine := aPodman(t)
		engine.Put(c.put, c.text)
		_, err := p.Facts(t.Context())
		if no := (*Refusal)(nil); !errors.As(err, &no) || !strings.Contains(no.Message, c.want) || no.Later != c.later {
			t.Errorf("%s: %+v", name, err)
		}
	}
	p := &Podman{Command: []string{"podman-that-nobody-has"}}
	if _, err := p.Facts(t.Context()); CodeOf(err) != NotPossible {
		t.Errorf("%v", err)
	}

	// One that has answered once is waited for.
	p, engine := aPodman(t)
	if _, err := p.Facts(t.Context()); err != nil {
		t.Fatal(err)
	}
	engine.Put("fault", "it is restarted")
	p.asked = time.Now().Add(-time.Hour)
	if _, err := p.Facts(t.Context()); !errors.Is(err, err.(*Refusal)) || !err.(*Refusal).Later {
		t.Errorf("%+v", err)
	}

	bad := aJobOrder("r1")
	for name, change := range map[string]func(*Order){
		"no end": func(o *Order) { o.EndsAfter = 0; o.Stays = true }, "no limit of the disk": func(o *Order) { o.DiskMiB = 0 },
		"a sign-in": func(o *Order) { o.SignIn = "claude" }, "a port": func(o *Order) { o.Port = 80 }, "an image of its own": func(o *Order) { o.Image = "x" },
	} {
		o := bad
		change(&o)
		if _, err := p.Start(t.Context(), o); CodeOf(err) != BadOrder {
			t.Errorf("%s: %v", name, err)
		}
	}
	agent := aJobOrder("a1")
	agent.Job, agent.DiskMiB = false, 0
	if err := p.Offers(t.Context(), agent); CodeOf(err) != NotPossible {
		t.Errorf("an agent: %v", err)
	}
}

// Podman says why it does not start a container, with 125. That is no exit code of the job.
func TestPodmanDoesNotStartIt(t *testing.T) {
	p, engine := aPodman(t)
	if _, err := p.Facts(t.Context()); err != nil {
		t.Fatal(err)
	}
	engine.Put("fault", "no space left on device")
	if _, err := p.Start(t.Context(), aJobOrder("r1")); err != nil {
		t.Fatal(err)
	}
	if s := ends(t, p, "r1"); s.State != Failed || s.Reason != "Podman could not start it: no space left on device" || s.ExitCode != nil {
		t.Errorf("%+v", s)
	}
}

// The time of a job is podman's to keep, so it also ends when nobody watches it.
func TestAJobHasAnEnd(t *testing.T) {
	p, engine := aPodman(t)
	o := aJobOrder("r1")
	o.EndsAfter = time.Second
	if _, err := p.Start(t.Context(), o); err != nil {
		t.Fatal(err)
	}
	if s := ends(t, p, "r1"); s.State != Stopped || s.Reason != "Its time was up." {
		t.Errorf("%+v", s)
	}
	if left := engine.Left(); len(left) != 0 {
		t.Errorf("%q are left", left)
	}
}

// What an Agenity that was killed has left goes away at the next start, and nothing of another one.
func TestWhatIsLeftOfAnEarlierRun(t *testing.T) {
	p, engine := aPodman(t)
	for name, owner := range map[string]string{"agenity-job-0a1b2c3d-r9": "0a1b2c3d", "agenity-job-ffffffff-r9": "ffffffff"} {
		if err := os.MkdirAll(filepath.Join(engine.Dir, "containers", name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(engine.Dir, "containers", name, "label"), []byte("agenity.org/job-of="+owner), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Sweep(t.Context()); err != nil {
		t.Fatal(err)
	}
	if left := engine.Left(); !slices.Equal(left, []string{"agenity-job-ffffffff-r9"}) {
		t.Errorf("%q are left", left)
	}
}

func TestOtherPlacesRefuseAJob(t *testing.T) {
	for name, place := range map[string]Place{
		"kubernetes": &Kubernetes{Address: "http://127.0.0.1:1"}, "ioGrid": &IoGrid{Key: func() string { return "k" }},
	} {
		if _, err := place.Start(t.Context(), aJobOrder("r1")); CodeOf(err) != NotPossible {
			t.Errorf("%s: %v", name, err)
		}
	}
}
