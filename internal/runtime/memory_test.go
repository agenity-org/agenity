package runtime

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// left is how much memory a test says is free, and how much more fits on the disk.
type left struct {
	free, swap atomic.Int64
	takes      map[int]int64
}

func hasLeft(r *Runtime, free int64) *left {
	l := &left{}
	l.free.Store(free)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.memory = func() memoryLeft {
		return memoryLeft{known: true, free: l.free.Load(), swap: l.swap.Load(), takes: l.takes}
	}
	return l
}

const (
	ofClaude = 300 << 20 // as the register has it
	oneMore  = ofClaude + spareMemory
	noRoom   = spareMemory + 210e6
)

func grown(t *testing.T, r *Runtime) {
	t.Helper()
	until(t, "nobody has just started", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, info := range r.info {
			if time.Since(info.CreatedAt) < r.pace.grows {
				return false
			}
		}
		return true
	})
}

// Whoever asks for one more agent gets none while there is no memory for it, reads why, and
// nothing of the refused start is left. With memory it starts.
func TestNoAgentStartsWithoutMemoryForIt(t *testing.T) {
	h := newShiftHouse(t)
	grown(t, h.r)
	l := hasLeft(h.r, noRoom)
	lead, _ := h.r.Standing("lead")
	byLead := func() error {
		_, _, err := h.r.SpawnFor(Caller{ID: lead.id, Name: "lead"}, SpawnSpec{Name: "second", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker, Cwd: h.folder})
		return err
	}
	h.r.mu.Lock()
	h.r.desired[lead.id].plan.Together = 3
	h.r.mu.Unlock()
	const holds = "This installation is too small for one more agent, because all its agents share one memory. Two agents run, and 210 MB of memory are left beside what they need. One more needs 310 MB"
	if err := byLead(); err == nil || !strings.HasSuffix(err.Error(), holds+". Give the work to one of yours that run (helper), or end one that has finished with agenity.stop_session and then start this one") {
		t.Errorf("the lead reads: %v", err)
	}
	_, _, err := h.r.Spawn(SpawnSpec{Name: "third", AgentSlug: "claude-code", Team: "new-crew", Member: true, Cwd: h.folder, ByPerson: true, Anyway: true})
	no := (*NoMemory)(nil)
	if !errors.As(err, &no) || no.Error() != holds || no.Anyway || no.ForPerson() != holds+". Each agent can have a container of its own instead: whoever runs this installation turns that on. Until then, stop one that has finished and start this one." {
		t.Errorf("the person reads: %v", err)
	}
	if len(h.r.Waiting()) != 0 || !slices.Equal(running(h.r), []string{"helper", "lead"}) || h.attempts("second") != -1 || h.attempts("third") != -1 {
		t.Errorf("%v run and %d wait", running(h.r), len(h.r.Waiting()))
	}
	if teams := h.r.ListTeams(); slices.ContainsFunc(teams, func(t *Team) bool { return t.Name == "new-crew" }) {
		t.Error("the team of the refused one is there")
	}
	l.free.Store(oneMore)
	if err := byLead(); err != nil {
		t.Error(err)
	}
}

// With a place on the disk nobody is ended when a person starts one all the same, and only a
// person may.
func TestAPersonMayStartOneAllTheSame(t *testing.T) {
	h := newShiftHouse(t)
	grown(t, h.r)
	hasLeft(h.r, noRoom).swap.Store(oneMore)
	lead, _ := h.r.Standing("lead")
	h.r.mu.Lock()
	h.r.desired[lead.id].plan.Together = 3
	h.r.mu.Unlock()
	if _, _, err := h.r.SpawnFor(Caller{ID: lead.id, Name: "lead"}, SpawnSpec{Name: "second", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker, Cwd: h.folder, Anyway: true}); !errors.As(err, new(*NoMemory)) {
		t.Errorf("an agent may: %v", err)
	}
	spec := SpawnSpec{Name: "third", AgentSlug: "claude-code", Cwd: h.folder, ByPerson: true}
	_, _, err := h.r.Spawn(spec)
	if no := (*NoMemory)(nil); !errors.As(err, &no) || !no.Anyway || !strings.HasSuffix(no.ForPerson(), "or start this one all the same: then all of them get slower.") {
		t.Errorf("the person reads: %v", err)
	}
	spec.Anyway = true
	if _, _, err := h.r.Spawn(spec); err != nil {
		t.Error(err)
	}
}

// Ten starts at the same moment, and memory for two: an agent that has just started has not
// taken its memory yet, and the machine still says that it is free.
func TestThoseThatStartAreCounted(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	r.pace.grows = time.Hour
	p.start(r, SpawnSpec{Name: "first"})
	hasLeft(r, 3*ofClaude+spareMemory)
	var wg sync.WaitGroup
	var refused atomic.Int32
	for i := range 10 {
		wg.Go(func() {
			if _, _, err := r.Spawn(SpawnSpec{Name: fmt.Sprintf("a%d", i), AgentSlug: "claude-code", Cwd: p.folder}); errors.As(err, new(*NoMemory)) {
				refused.Add(1)
			} else if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := len(running(r)); n != 3 || refused.Load() != 8 {
		t.Errorf("%d run and %d were refused, want 3 and 8", n, refused.Load())
	}
	_, _, err := r.Spawn(SpawnSpec{Name: "late", AgentSlug: "claude-code", Cwd: p.folder})
	if want := "Three agents run, and no memory is left beside what they need. One more needs 310 MB"; err == nil || !strings.HasSuffix(err.Error(), want) {
		t.Errorf("the next one reads %v, want %s", err, want)
	}
}

// An agent takes little at first and more while it works. What it still comes to is kept for it,
// however long ago it was started, and one that has more than that already keeps nothing.
func TestWhatAnAgentStillComesToIsKept(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	young, old := p.start(r, SpawnSpec{Name: "young"}), p.start(r, SpawnSpec{Name: "old"})
	grown(t, r)
	l := hasLeft(r, oneMore+ofClaude-60<<20-1)
	l.takes = map[int]int64{young.PID: 60 << 20, old.PID: 900 << 20}
	spec := SpawnSpec{Name: "next", AgentSlug: "claude-code", Cwd: p.folder}
	if _, _, err := r.Spawn(spec); !errors.As(err, new(*NoMemory)) {
		t.Errorf("a byte is missing: %v", err)
	}
	l.free.Add(1)
	if _, _, err := r.Spawn(spec); err != nil {
		t.Error(err)
	}
}

func TestWhatAnAgentTakesWithAllThatItStarted(t *testing.T) {
	root := t.TempDir()
	for _, p := range []struct{ pid, above, own, shared int }{
		{1, 0, 9, 9}, {10, 1, 9, 9}, {20, 10, 100, 1}, {21, 20, 20, 0}, {22, 21, 3, 0}, {30, 10, 50, 0}, {40, 1, 9, 9},
	} {
		in := filepath.Join(root, "proc", fmt.Sprint(p.pid))
		write(t, filepath.Join(in, "stat"), fmt.Sprintf("%d (a) (b c) S %d 1 1 0\n", p.pid, p.above))
		write(t, filepath.Join(in, "status"), fmt.Sprintf("Name:\tx\nVmRSS:\t   999 kB\nRssAnon:\t   %d kB\nRssFile:\t   999 kB\nRssShmem:\t   %d kB\n", p.own, p.shared))
	}
	if got, want := takenBy(root, map[int]bool{20: true, 30: true, 50: true}), map[int]int64{20: 124 << 10, 30: 50 << 10}; !maps.Equal(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	me := os.Getpid()
	if got := takenBy("/", map[int]bool{me: true})[me]; got < 1<<20 {
		t.Skipf("this machine says of this program %d", got) // no /proc
	}
}

// Start and Start fresh ask too, and a refused agent stays as it was. One that runs is
// restarted: it gives back what it takes.
func TestAStoppedAgentWaitsForMemory(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	loop(t, r)
	for _, name := range []string{"stays", "stopped", "crashed"} {
		p.start(r, SpawnSpec{Name: name})
	}
	if err := r.StopAndKeep(Doer{Actor: "operator"}, "stopped"); err != nil {
		t.Fatal(err)
	}
	types(t, r, "crashed", "crash")
	until(t, "it crashed", func() bool { _, info := r.Get("crashed"); return info != nil && info.Exited })
	grown(t, r)
	l := hasLeft(r, noRoom)
	for _, name := range []string{"stopped", "crashed"} {
		for what, start := range map[string]func(string) (*SessionInfo, error){"start": r.Start, "start fresh": r.StartFresh} {
			if _, err := start(name); !errors.As(err, new(*NoMemory)) {
				t.Errorf("%s of %s: %v", what, name, err)
			}
		}
	}
	if a := waiting(r, "stopped"); a == nil || a.State != stateStopped || !r.IsStopped("stopped") {
		t.Errorf("the stopped one is %+v", a)
	}
	if _, err := r.Restart(Doer{}, "stays"); err != nil {
		t.Errorf("a restart: %v", err)
	}
	grown(t, r)
	l.swap.Store(oneMore)
	if _, err := r.StartNow(Doer{}, "stopped", true, true); err != nil {
		t.Error(err)
	}
	l.free.Store(oneMore + 2*ofClaude)
	if _, err := r.Start("crashed"); err != nil {
		t.Error(err)
	}
}

// The first agent starts whatever there is: it can end nobody.
func TestTheFirstAgentAlwaysStarts(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	hasLeft(r, 0)
	p.start(r, SpawnSpec{Name: "only"})
}

// While they run the memory gets low. The lead hears it once, and the page says it until there
// is enough again; then it is news once more.
func TestTheLeadHearsOnceThatTheMemoryIsLow(t *testing.T) {
	h := newShiftHouse(t)
	l := hasLeft(h.r, spareMemory)
	says := func(want int) {
		t.Helper()
		h.r.lookAtMemory()
		h.r.lookAtMemory()
		heard := func(name string) (n int) {
			for _, line := range h.heard(name) {
				if strings.Contains(line, "is nearly used up: 100 MB are free, and 2 agents run") {
					n++
				}
			}
			return n
		}
		until(t, fmt.Sprintf("the lead hears it %d times", want), func() bool { return heard("lead") >= want })
		if heard("lead") != want || heard("helper") != 0 {
			t.Errorf("the lead hears it %d times and the helper %d, want %d and 0", heard("lead"), heard("helper"), want)
		}
	}
	says(0)
	if low := h.r.MemoryIsLow(); low != "" {
		t.Errorf("the page says %q", low)
	}
	l.free.Store(100e6)
	says(1)
	if h.r.MemoryIsLow() == "" {
		t.Error("the page says nothing")
	}
	l.free.Store(spareMemory + 1) // a little more is nothing new
	h.r.lookAtMemory()
	l.free.Store(100e6)
	says(1)
	l.free.Store(spareMemory + usualMemory)
	h.r.lookAtMemory()
	if low := h.r.MemoryIsLow(); low != "" {
		t.Errorf("the page still says %q", low)
	}
	l.free.Store(100e6)
	says(2)
	if len(running(h.r)) != 2 {
		t.Errorf("only %v run", running(h.r))
	}
}

// What fits on the disk counts only where the container may use it.
func TestFreeSwap(t *testing.T) {
	root := t.TempDir()
	const mib = 1 << 20
	group := func(file, says string) { write(t, filepath.Join(root, "sys/fs/cgroup/memory."+file), says+"\n") }
	swap := func(want int64) {
		t.Helper()
		if got := freeMemory(root, true); got.swap/mib != want {
			t.Errorf("%d MiB, want %d", got.swap/mib, want)
		}
	}
	write(t, filepath.Join(root, "proc/meminfo"), "MemAvailable:    8192000 kB\nSwapTotal:       4096000 kB\nSwapFree:        2048000 kB\n")
	write(t, filepath.Join(root, "proc/self/cgroup"), "0::/\n")
	swap(2000)
	group("max", "max")
	swap(2000)
	group("max", fmt.Sprint(2048*mib))
	swap(0) // nobody says that it may
	group("swap.max", "max")
	swap(2000)
	group("swap.max", "0")
	swap(0)
	group("swap.max", fmt.Sprint(500*mib))
	group("swap.current", fmt.Sprint(100*mib))
	swap(400)
}

// What works beside the agents gets what they do not come to: an agent that has just started
// has not taken its memory yet.
func TestWhatIsLeftBesideTheAgents(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	r.pace.grows = time.Hour
	hasLeft(r, 3*ofClaude+spareMemory)
	if left, known := r.MemoryLeft(); !known || left != 3*ofClaude {
		t.Errorf("without agents %d are left, %v", left>>20, known)
	}
	p.start(r, SpawnSpec{Name: "first"})
	if left, known := r.MemoryLeft(); !known || left != 2*ofClaude {
		t.Errorf("beside an agent that has just started %d are left, %v", left>>20, known)
	}
	r.mu.Lock()
	r.memory = func() memoryLeft { return memoryLeft{} }
	r.mu.Unlock()
	if _, known := r.MemoryLeft(); known {
		t.Error("nobody can say it, and it is known")
	}
}
