package runtime

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/drive/drivetest"
	"github.com/agenity-org/agenity/internal/persistence"
)

// An agent that moves by itself is told something by Agenity before that, at each step of its way, and right after it. It hears each of it
// once, and whoever waits for it has the answer once. What cannot be brought at a moment is brought again, as internal/toolcalls does it. And
// it does not begin to move while a call is on its way to which a person has said yes: what comes of that is its next work.
func TestWhatAgenitySaysWhileAnAgentMovesIsHeardOnce(t *testing.T) {
	m := newMovers(t)
	exe, err := os.Executable()
	ok(t, err)
	was := farProgram
	farProgram = exe
	t.Cleanup(func() { farProgram = was })
	m.program("opencode", strings.Replace(strings.ReplaceAll(theProgram, "BIN", m.bin), "#!/bin/sh\n", `#!/bin/sh
[ "$1" = acp ] && { mkdir -p "$HOME/made"; exec env `+asMadeUp+`=1 `+drivetest.Dir+`="$HOME/made" `+exe+`; }
`, 1))
	d := NewA2ADeliverer(m.r)
	d.SetTaskStore(m.store.Tasks(), "daemon")
	m.r.TalkOverACP(Spoken{Log: m.store.Conversations(), Again: d.Again, Person: func(msg a2a.Message) error {
		_, err := d.Deliver(context.Background(), msg)
		return err
	}})
	var calls atomic.Bool  // a call of hers is on its way
	var asked atomic.Int64 // how often somebody has asked while it was
	calls.Store(true)
	m.r.KeepWork(WorkHooks{Calls: func(name string) bool {
		if !calls.Load() || name != "ada" {
			return false
		}
		asked.Add(1)
		return true
	}})
	m.r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "made-up"}}})
	info, s, err := m.r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "opencode", Cwd: m.clones("ada"), RepoURL: m.git, ClaudeTokenID: "k1", ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	ok(t, err)
	open := func() bool {
		s, _ := m.r.Get("ada")
		if s == nil {
			return false
		}
		o := m.r.overOf(s.ID)
		return o != nil && m.r.spoken.acp.Now(o.conv).Open
	}
	m.looks("ada takes messages", open)

	const words = 7 // of the first answer, and the next ones have more
	n, refused := 0, 0
	tells := func() {
		one := fmt.Sprintf("Your call %03d is over.\nsay %d", n, words+n)
		for end := time.Now().Add(30 * time.Second); ; time.Sleep(50 * time.Millisecond) {
			err := d.TellWaiting("ada", one, []a2a.Waiter{{Talk: fmt.Sprintf("talk-%d", n), At: time.Now()}})
			if err == nil {
				break
			}
			if refused++; time.Now().After(end) {
				t.Errorf("message %d is never taken: %v", n, err)
				break
			}
		}
		n++
	}
	stands := func() string { // how far it is on its way
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		one := m.r.wantedLocked("ada")
		if one == nil {
			return "gone"
		}
		at := fmt.Sprintf("%s in %q", one.state, one.spec.Where)
		if info := m.r.info[m.r.byName["ada"]]; info == nil || info.Exited {
			at += " without a program"
		}
		return at
	}
	tells() // before
	m.looks("she could go, if it were not for her call", func() bool { return asked.Load() > 2 })
	if m.one("ada").shift != nil {
		t.Errorf("she moves while her call is on its way, and is %s", stands())
	}
	calls.Store(false)
	m.looks("it is asked for its note", func() bool {
		return strings.Contains(string(s.RingSnapshot()), "You move into a container of your own.")
	})
	var over atomic.Bool
	var all sync.WaitGroup
	ok(t, m.r.HandOver(Caller{ID: info.AgentID, Name: "ada"}, "The second page is still red."))
	var way []string
	all.Go(func() {
		for !over.Load() {
			if now := stands(); len(way) == 0 || way[len(way)-1] != now { // all the time would keep it at work, and who is at work does not move
				way = append(way, now)
				tells()
			}
			time.Sleep(time.Millisecond)
		}
	})
	m.looks("it has moved", m.settled("ada", "kubernetes"))
	over.Store(true)
	all.Wait()
	tells() // right after
	m.looks("ada takes messages there", open)
	t.Logf("%d messages, %d times one was not taken at once. Its way: %q", n, refused, way)
	if !slices.ContainsFunc(way, func(at string) bool { return strings.HasPrefix(at, "queued") }) {
		t.Errorf("no message came between its two places: %q", way)
	}

	heard := func() (times []int) { // in which turns it was, over all conversations
		times = make([]int, n)
		which := map[string]int{}
		var convs []persistence.Conversation
		for _, id := range slices.Compact([]string{info.AgentID, m.one("ada").id}) { // it is another one there
			all, err := m.store.Conversations().Of(t.Context(), id)
			ok(t, err)
			convs = append(convs, all...)
		}
		for _, kinds := range [][]string{{drive.Told}, {drive.TurnBegan, drive.SteeredNow}} {
			for _, c := range convs {
				events, err := m.store.Conversations().Read(t.Context(), c.ID, 0, 100000)
				ok(t, err)
				for _, e := range events {
					var i int
					if !slices.Contains(kinds, e.Kind) {
						continue
					} else if e.Kind != drive.Told {
						if i, is := which[e.About]; is {
							times[i]++
						}
					} else if _, after, is := strings.Cut(string(e.Data), "Your call "); is {
						if _, err := fmt.Sscanf(after, "%03d is over.", &i); err == nil {
							which[e.About] = i
						}
					}
				}
			}
		}
		return times
	}
	answered := func() (times []int) {
		times = make([]int, n)
		m.r.mu.Lock()
		defer m.r.mu.Unlock()
		for _, e := range m.r.humanInbox {
			var i int
			if _, err := fmt.Sscanf(m.r.forYou.To(e.ID), "talk-%d", &i); err == nil && i < n && strings.Contains(e.Body, "wörd") {
				times[i]++
			}
		}
		return times
	}
	m.looks("each is answered", func() bool {
		for _, is := range answered() {
			if is == 0 {
				return false
			}
		}
		return true
	})
	read := heard()
	for i, is := range answered() {
		if is != 1 || read[i] != 1 {
			t.Errorf("call %d was read in %d turns, and who waits for it has %d answers", i, read[i], is)
		}
	}
}
