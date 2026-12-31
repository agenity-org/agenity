package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// Memory for one more agent (admission control).
//
// This is the net for an installation where the agents run beside the daemon. The usual way in a
// cluster is a container for each agent, with memory of its own (internal/places): those are not
// counted here and never refused here. Nor is Agenity itself: see needsRoom.
//
// Beside the daemon all share one limit. Whoever goes over it ends all of them at once, in the
// middle of their work. So before each start Agenity looks whether there is memory for one more,
// whoever asks for it: a person, an agent, a shift, the daemon after a restart. An agent takes
// little at first and more and more while it works. What it comes to stands in the register
// (memory_mib), and as long as one has taken less, the rest is kept for it. Who gets none reads
// what holds, and can go on with the agents that are there.
//
// Some take more than that, or start something large. When the memory gets low the leads hear
// it once, and the page says it. No agent is ended for it: only somebody who knows the work can
// say which one is not needed.

const (
	// usualMemory is what a program comes to whose entry in the register does not say it.
	usualMemory = 350 << 20
	// spareMemory stays free for what all of them run for a moment, as git or a small test.
	spareMemory = 150 << 20
)

// needsRoom is whether an agent starts only when there is memory for it. One in a container of
// its own has some there. Agenity itself starts always: it ends and begins anew in normal use, as
// when the person chooses another model, and takes what it had just given back. Without it nobody
// answers them, above all when everything is full. What it takes is counted before others start.
func (s SpawnSpec) needsRoom() bool { return s.Where == "" && !s.itself }

func memoryOf(program string) int64 {
	if p, _ := register.Current().Program(program); p.MemoryMiB > 0 {
		return int64(p.MemoryMiB) << 20
	}
	return usualMemory
}

// NoMemory says why no further agent is started now, in words for whoever wanted it. That is a
// fault of the installation and nothing that anybody should get used to, so it begins with that.
type NoMemory struct {
	Runs  int   // agents here, with those that are starting
	Left  int64 // bytes, beside what those still come to
	Needs int64 // what one more comes to
	// Anyway: a person may start it all the same. What is missing fits on the disk then, where
	// the system keeps memory that nobody uses at the moment (swap), so all get slower and
	// nobody is ended. Without that place it would end one of them, or all in one container.
	Anyway bool
}

func (e *NoMemory) Error() string {
	runs, need := "No other agent runs", "what Agenity itself needs"
	switch words := []string{"Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"}; {
	case e.Runs == 1:
		runs, need = "One agent runs", "what it needs"
	case e.Runs > 1 && e.Runs-2 < len(words):
		runs, need = words[e.Runs-2]+" agents run", "what they need"
	case e.Runs > 1:
		runs, need = fmt.Sprintf("%d agents run", e.Runs), "what they need"
	}
	left := "no memory is"
	if e.Left > 5e6 {
		left = inMB(e.Left) + " of memory are"
	}
	return fmt.Sprintf("This installation is too small for one more agent, because all its agents share one memory. %s, and %s left beside %s. One more needs %s", runs, left, need, inMB(e.Needs))
}

// ForPerson is the same with what they can do about it.
func (e *NoMemory) ForPerson() string {
	says := e.Error() + ". " + ownContainers
	if e.Anyway {
		return says + " Until then, stop one that has finished, or start this one all the same: then all of them get slower."
	}
	return says + " Until then, stop one that has finished and start this one."
}

// ownContainers is what whoever runs the installation can do about it for good.
const ownContainers = "Each agent can have a container of its own instead: whoever runs this installation turns that on."

// inMB is a size for a person, to ten MB.
func inMB(bytes int64) string { return fmt.Sprintf("%d MB", (max(bytes, 0)+5e6)/1e7*10) }

// noMemoryLocked says why n agents on program are not started now, nil when they can be. m is
// from memoryNow. but is the agent that it is about, when there is one already. While no other
// one runs, nobody can be ended by it, and a wait would free nothing. The caller holds mu from
// here until the new one is in the list, so of two that ask at once each sees the other one.
func (r *Runtime) noMemoryLocked(m memoryLeft, program string, n int64, but *desired) *NoMemory {
	if !m.known {
		return nil
	}
	no := &NoMemory{Left: m.free - spareMemory, Needs: n * memoryOf(program)}
	alone := true
	for _, d := range r.desired {
		id := r.byName[d.spec.Name]
		info := r.info[id]
		starts := id == spawnPendingSentinel || d.state == stateStarting
		if d == but || d.spec.Where != "" || !starts && (info == nil || info.Exited) {
			continue
		}
		alone = false
		if !d.spec.itself { // the person sees it apart from the others
			no.Runs++
		}
		comes := memoryOf(d.spec.AgentSlug)
		if starts {
			no.Left -= comes
		} else if takes, known := m.takes[info.PID]; known {
			no.Left -= max(comes-takes, 0)
		} else if time.Since(info.CreatedAt) < r.pace.grows {
			no.Left -= comes // later nobody knows what it still comes to
		}
	}
	if alone || no.Left >= no.Needs {
		return nil
	}
	no.Anyway = no.Left+m.swap >= no.Needs
	return no
}

// withAdvice adds to an error what to do now.
type withAdvice struct {
	error
	do string
}

func (i withAdvice) Error() string { return strings.TrimSuffix(i.error.Error(), ".") + ". " + i.do }
func (i withAdvice) Unwrap() error { return i.error }

// goOnWithout is what an agent reads that wanted another one, and there is no room for it.
func (r *Runtime) goOnWithout(no error, by string) error {
	var has []string
	r.mu.Lock()
	for _, d := range r.desired {
		if info := r.info[r.byName[d.spec.Name]]; by != "" && slices.Contains(d.above(), by) && info != nil && !info.Exited {
			has = append(has, d.spec.Name)
		}
	}
	r.mu.Unlock()
	if len(has) == 0 {
		return withAdvice{no, "Do this piece yourself, or after one that is finished"}
	}
	slices.Sort(has)
	return withAdvice{no, fmt.Sprintf("Give the work to one of yours that run (%s), or end one that has finished with agenity.stop_session and then start this one", strings.Join(has, ", "))}
}

// ─── while they run ──────────────────────────────────────────────

// lowText is what a lead hears, once. It costs one turn, so it says that nobody needs an answer.
const lowText = "The memory of this installation is nearly used up: %s are free, and %d agents run. When nothing is left, agents are ended in the middle of their work. " +
	"Start nobody now, let no large builds or tests run side by side, and end those of your helpers that have finished with `agenity.stop_session`. Then go on with your work. This needs no answer."

// lookAtMemory tells the leads that the memory gets low. They hear it again only when there was
// enough for one more agent in between.
func (r *Runtime) lookAtMemory() {
	m := r.memoryNow()
	r.mu.Lock()
	runs := 0
	var leads []*desired
	for _, d := range r.desired {
		if info := r.info[r.byName[d.spec.Name]]; d.spec.Where != "" || d.spec.itself || info == nil || info.Exited {
			continue
		}
		if runs++; r.leadsNowLocked(d) && d.led == "" && d.rests == nil {
			leads = append(leads, d)
		}
	}
	was := r.memoryLow
	switch {
	case m.known && m.free < spareMemory && runs > 0:
		r.memoryLow = true
	case !m.known || runs == 0 || m.free >= spareMemory+usualMemory:
		r.memoryLow = false
	}
	is := r.memoryLow
	r.mu.Unlock()
	if was || !is {
		return
	}
	r.RecordEvent(Event{Kind: "memory_low", Actor: "runtime", Body: fmt.Sprintf("%s of memory are free, and %d agents run", inMB(m.free), runs)})
	for _, d := range leads {
		r.sayTo(d, fmt.Sprintf(lowText, inMB(m.free), runs))
	}
}

// MemoryIsLow is what the person reads while the memory is low, else "".
func (r *Runtime) MemoryIsLow() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.memoryLow {
		return ""
	}
	return "This installation is too small: all its agents share one memory, and that is nearly used up. When nothing is left, they are ended in the middle of their work. " + ownContainers + " Until then, stop one that has finished: it stays in the list, and you can start it again."
}

// ─── how much there is ───────────────────────────────────────────

// memoryLeft is one look at the memory, in bytes.
type memoryLeft struct {
	known bool
	free  int64 // for new agents
	swap  int64 // what fits on the disk after that
	// takes is what each agent has taken, with all that it has started, by its process. An
	// agent in a container of its own is not in it: nobody tells the daemon.
	takes map[int]int64
}

// memoryNow looks. It reads many small files, so the caller does not hold mu.
func (r *Runtime) memoryNow() memoryLeft {
	r.mu.Lock()
	look, agents := r.memory, map[int]bool{}
	for _, info := range r.info {
		if !info.Exited && info.PID > 0 && info.Where == "" {
			agents[info.PID] = true
		}
	}
	r.mu.Unlock()
	if look != nil {
		return look()
	}
	m := freeMemory("/", r.sharedHome())
	if m.known && r.sharedHome() {
		m.takes = takenBy("/", agents)
	}
	return m
}

// MemoryLeft is how much something beside the agents can take for some minutes, without what they
// still come to. known is false where nobody can say it.
func (r *Runtime) MemoryLeft() (bytes int64, known bool) {
	m := r.memoryNow()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.memory == nil && !r.sharedHome() { // it works in the daemon's container, wherever the agents are
		m = freeMemory("/", true)
	}
	if no := r.noMemoryLocked(m, "", 1<<20, nil); no != nil { // nowhere is room for so many, so it counts
		return no.Left, true
	}
	return m.free - spareMemory, m.known // nobody runs
}

// SetFreeMemoryForTest says how much is free, and how much fits on the disk, instead of a look.
func (r *Runtime) SetFreeMemoryForTest(free, swap int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.memory = func() memoryLeft { return memoryLeft{known: true, free: free, swap: swap} }
}

// freeMemory is what the machine has left and, when agents run beside the daemon, what its
// container or service may still take.
func freeMemory(root string, beside bool) (m memoryLeft) {
	b, _ := os.ReadFile(filepath.Join(root, "proc/meminfo"))
	m.free, m.known = kibIn(string(b), "MemAvailable:")
	m.swap, _ = kibIn(string(b), "SwapFree:")
	if !beside {
		return m
	}
	// Version 2 of the control groups; each one on the way up may have a limit.
	b, _ = os.ReadFile(filepath.Join(root, "proc/self/cgroup"))
	_, group, _ := strings.Cut(strings.TrimSpace(string(b)), "0::")
	for group = filepath.Clean("/" + group); ; group = filepath.Dir(group) {
		dir := filepath.Join(root, "sys/fs/cgroup", group)
		number := func(file, key string) (int64, error) {
			b, err := os.ReadFile(filepath.Join(dir, file))
			_, after, found := strings.Cut("\n"+string(b), "\n"+key)
			f := strings.Fields(after)
			if err != nil || !found || len(f) == 0 {
				return 0, errors.Join(err, os.ErrNotExist)
			}
			return strconv.ParseInt(f[0], 10, 64) // "max" is no limit
		}
		limit, none := number("memory.max", "")
		if none == nil {
			// Files that were read are given back when somebody needs the memory: after a clone or
			// a build that is most of it. The programs that run are files too, and stay.
			used, _ := number("memory.current", "")
			old, _ := number("memory.stat", "inactive_file ")
			young, _ := number("memory.stat", "active_file ")
			mapped, _ := number("memory.stat", "file_mapped ")
			if left := limit - used + old + max(young-mapped, 0); !m.known || left < m.free {
				m.free, m.known = left, true
			}
		}
		most, all := number("memory.swap.max", "")
		on, _ := number("memory.swap.current", "")
		if all == nil {
			m.swap = min(m.swap, max(most-on, 0))
		} else if none == nil && errors.Is(all, os.ErrNotExist) {
			m.swap = 0 // nobody says that it may use any
		}
		if group == "/" {
			return m
		}
	}
}

func kibIn(text, name string) (bytes int64, ok bool) {
	_, after, _ := strings.Cut(text, name)
	f := strings.Fields(after)
	if len(f) == 0 {
		return 0, false
	}
	kib, err := strconv.ParseInt(f[0], 10, 64)
	return kib << 10, err == nil
}

// takenBy is the memory that each of these processes has taken with all that it has started.
// The files of a program do not count: all that run it share them.
func takenBy(root string, agents map[int]bool) map[int]int64 {
	above := map[int]int{}
	all, _ := os.ReadDir(filepath.Join(root, "proc"))
	for _, e := range all {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		b, _ := os.ReadFile(filepath.Join(root, "proc", e.Name(), "stat"))
		_, after, _ := strings.Cut(string(b[strings.LastIndexByte(string(b), ')')+1:]), " ") // the name before it can hold anything
		if f := strings.Fields(after); len(f) > 1 {
			above[pid], _ = strconv.Atoi(f[1])
		}
	}
	takes := map[int]int64{}
	for pid := range above {
		for of, n := pid, 0; of > 1 && n < len(above); of, n = above[of], n+1 {
			if !agents[of] {
				continue
			}
			b, _ := os.ReadFile(filepath.Join(root, "proc", strconv.Itoa(pid), "status"))
			own, _ := kibIn(string(b), "RssAnon:")
			shared, _ := kibIn(string(b), "RssShmem:")
			takes[of] += own + shared
			break
		}
	}
	return takes
}
