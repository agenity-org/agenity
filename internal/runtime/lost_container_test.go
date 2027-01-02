package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/ptyhost/session"
)

// podHouse is ada in a container of the cluster, for boss, whose Agenity tells its agents to go on.
type podHouse struct {
	*afar
	r    *Runtime
	d    *A2ADeliverer
	told atomic.Int32 // how often somebody was told to go on
	boss *SessionInfo
}

func newPodHouse(t *testing.T) *podHouse {
	h := &podHouse{afar: newAfar(t)}
	h.next()
	h.boss = h.start2(h.r, "boss", "")
	return h
}

func (h *podHouse) next() {
	h.t.Helper()
	h.r = h.daemon()
	quick(&h.r.pace)
	h.d = NewA2ADeliverer(h.r)
	h.d.SetTaskStore(h.store.Tasks(), "daemon")
	h.r.OnStartedAgain(h.d.SendMissed)
	h.r.OnSent(h.d.SentSince)
	h.r.TalkOverACP(Spoken{Log: h.store.Conversations(), Again: h.d.Again})
	h.r.KeepWork(WorkHooks{Talked: h.d.Talked, Tell: func(name, text string) error { h.told.Add(1); return h.d.TellToGoOn(name, text) }})
	loop(h.t, h.r)
}

// asks gives ada an order that she reads, so that her turn runs.
func (h *podHouse) asks(name, text string) {
	h.t.Helper()
	task, err := h.d.Deliver(h.t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: name, Parts: []a2a.Part{{Kind: "text", Text: text}}})
	ok(h.t, err)
	until(h.t, name+" has heard it", func() bool { return len(h.hearsOf(name, task.ID)) > 0 })
	_, info := h.r.Get(name)
	h.r.HasRead(Caller{ID: info.AgentID, Name: name}, task.ID)
}

// moves empties the folder: the next container is on another computer, and has the sign-in from its disk.
func (h *podHouse) moves() { ok(h.t, os.RemoveAll(farFolder)) }

func (h *podHouse) orders() int {
	h.there.mu.Lock()
	defer h.there.mu.Unlock()
	return len(h.there.orders)
}

// back waits until ada runs in the container of the nth order.
func (h *podHouse) back(n int) (*farRun, *session.Session) {
	h.t.Helper()
	var s *session.Session
	var info *SessionInfo
	until(h.t, "ada is in a new container", func() bool {
		s, info = h.r.Get("ada")
		return h.orders() == n && s != nil && !info.Exited && strings.Contains(string(s.RingSnapshot()), "I am ada")
	})
	return h.r.farOf(info.ID), s
}

// loses ends her container when she has run for longer than steady, so it is no start that failed. It
// waits until she runs in that of the nth order.
func (h *podHouse) loses(run *farRun, n int) *farRun {
	h.t.Helper()
	time.Sleep(100 * time.Millisecond)
	h.moves()
	h.there.usesUp(run.At)
	run, _ = h.back(n)
	return run
}

// passes lets time go by for what ada was told.
func (h *podHouse) passes(length time.Duration) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	w := &h.r.wantedLocked("ada").work
	for _, all := range [][]time.Time{w.Told, w.Lost} {
		for i := range all {
			all[i] = all[i].Add(-length)
		}
	}
	w.Word = w.Word.Add(-length)
}

// stood is what the person read of an agent that stands still.
func (h *podHouse) stood() (all []string) {
	for _, e := range h.r.Inbox() {
		if strings.Contains(e.Body, "again and again") {
			all = append(all, strings.TrimPrefix(e.Body, "[shift] "))
		}
	}
	return all
}

// reads is what ada was told to go on with, the newest.
func (h *podHouse) reads(n int32) string {
	h.t.Helper()
	until(h.t, "ada is told to go on", func() bool { return h.told.Load() >= n && len(h.hearsOf("ada", "from=daemon]")) >= int(n) })
	time.Sleep(200 * time.Millisecond)
	if got := h.told.Load(); got != n {
		h.t.Errorf("somebody was told to go on %d times, want %d", got, n)
	}
	lines := h.hearsOf("ada", "from=daemon]")
	row, err := h.store.Tasks().Get(context.Background(), fromAgenity.FindStringSubmatch(lines[len(lines)-1])[1])
	ok(h.t, err)
	var msg a2a.Message
	ok(h.t, json.Unmarshal(row.InputBlob, &msg))
	return msg.Parts[0].Text
}

// The cluster ends the container of an agent in the middle of its turn. It gets a new one by itself,
// hears once what happened and what it had to do, and answers. The person and whoever started it
// read the true reason.
func TestAnAgentWhoseContainerEndsGoesOn(t *testing.T) {
	h := newPodHouse(t)
	run, _ := h.begin(h.r, SpawnSpec{RepoURL: h.git, startedBy: h.boss.AgentID})
	h.asks("ada", "Measure how much memory the page needs.")
	h.r.pace.pauses = []time.Duration{300 * time.Millisecond}
	h.moves()
	h.there.usesUp(run.At)
	until(t, "the person reads why", func() bool {
		why, _ := h.r.Ended("ada")
		return why == usedUp+" Agenity starts it again by itself."
	})
	_, s := h.back(2)
	text := h.reads(1)
	for _, want := range []string{
		"Your container ended at ", "The reason: “" + usedUp + "” You run in a new one, and what you had not pushed is gone. That cut off what you were doing. Go on where you stopped. But do not run that step again as it was",
		"so you know nothing of what you did before", "> Measure how much memory the page needs.", "You are on the branch `agenity/ada`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("ada does not read %q but %s", want, text)
		}
	}
	if strings.Contains(text, "Agenity was started again") {
		t.Errorf("ada reads of a restart that was none: %s", text)
	}
	types(t, h.r, "ada", "are you there?")
	h.shows(s, "heard: are you there?")
	if got := h.hearsOf("boss", `"ada"`); len(got) != 1 || !strings.Contains(got[0], `"ada" has lost its container: `+usedUp+` What it pushed is on the branch agenity/ada, and its ticket is as it was. It gets a new one by itself, and Agenity tells it to go on, or tells you that it does not. So start no other one`) {
		t.Errorf("boss hears %q", got)
	}
	var failures []string
	for _, e := range h.r.Inbox() {
		if strings.HasPrefix(e.Body, "[failure]") {
			failures = append(failures, e.Body)
		}
	}
	if !slices.Equal(failures, []string{`[failure] agent "ada" ended with its container. ` + usedUp}) {
		t.Errorf("the person reads %q", failures)
	}

	// Only its program is killed, and nobody knows for sure why.
	_, info := h.r.Get("ada")
	h.r.turnEnds(Caller{ID: info.AgentID, Name: "ada"})
	h.asks("ada", "Once more, with half of it.")
	_, rest, _ := strings.Cut(string(s.RingSnapshot()), "I am ada (")
	is, _, _ := strings.Cut(rest, ")")
	pid, err := strconv.Atoi(is)
	ok(t, err)
	h.moves()
	ok(t, syscall.Kill(pid, syscall.SIGKILL))
	h.back(3)
	if text := h.reads(2); !strings.Contains(text, "“Its program was ended from outside, as the system does when the memory of the container is used up.”") || !strings.Contains(text, "> Once more, with half of it.") {
		t.Errorf("ada reads %s", text)
	}
}

// The cluster gives a computer up that is only cut off, so the old container goes on beside the new one
// of the same agent. When its network is back, Agenity does not let it in: it pushes nothing, says
// nothing in the name of the agent, and ends by itself.
func TestTheOldContainerOfAnAgentIsNotLetIn(t *testing.T) {
	h := newPodHouse(t)
	run, _ := h.begin(h.r, SpawnSpec{RepoURL: h.git, startedBy: h.boss.AgentID})
	h.asks("ada", "Measure how much memory the page needs.")
	lives, dies := context.WithCancel(t.Context()) // whatever runs in the old container
	defer dies()
	// calls asks Agenity from inside of a container, 0 when nobody answers.
	calls := func(from, path string) int {
		req, err := http.NewRequestWithContext(lives, http.MethodGet, from+path, nil)
		ok(t, err)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0
		}
		_ = res.Body.Close()
		return res.StatusCode
	}
	ways := []string{farRepository + "/info/refs?service=git-receive-pack", "/mcp"}
	old := farAddress
	for _, way := range ways {
		if got := calls(old, way); got != http.StatusOK {
			t.Fatalf("while it is her container, %s answers %d", way, got)
		}
	}
	for len(h.calls) > 0 {
		<-h.calls
	}

	ends := make(chan error, 1)
	h.there.mu.Lock()
	h.there.cut = map[string]chan error{run.At: ends}
	h.there.mu.Unlock()
	time.Sleep(100 * time.Millisecond)      // longer than steady, so it is no start that failed
	farAddress = "http://" + freeAddress(t) // of the next container: the old one still has its own
	h.moves()
	h.there.set(places.Status{ID: run.At, State: places.Gone, Reason: "The computer of the cluster went away with it.", Runs: 1})
	until(t, "Agenity gives it up", func() bool { up, _ := h.host.Load().Line(run.ID); return !up })
	began, got := time.Now(), make(chan int, len(ways))
	for _, way := range ways {
		go func() { got <- calls(old, way) }()
	}
	_, s := h.back(2)
	h.shows(s, "I am ada")
	select {
	case err := <-ends:
		if !errors.Is(err, line.ErrRefused) {
			t.Errorf("the old one ends with %v", err)
		}
		t.Logf("the old one ended %s after Agenity had given it up", time.Since(began).Round(time.Second))
	case <-time.After(time.Minute):
		t.Fatal("the old one goes on beside the new one")
	}
	dies()
	for range ways {
		if status := <-got; status != 0 {
			t.Errorf("Agenity answers the old one with %d", status)
		}
	}
	if n := len(h.calls); n > 0 {
		t.Errorf("%d calls of the old one came to the tools", n)
	}
	res, err := http.Get(farAddress + ways[0])
	ok(t, err)
	if _ = res.Body.Close(); res.StatusCode != http.StatusOK {
		t.Errorf("the new one gets %d for its repository", res.StatusCode)
	}
}

// The same while no Agenity is there.
func TestAContainerThatEndsWithoutAgenity(t *testing.T) {
	h := newPodHouse(t)
	run, _ := h.begin(h.r, SpawnSpec{RepoURL: h.git, startedBy: h.boss.AgentID})
	h.asks("ada", "Measure how much memory the page needs.")
	h.r.Shutdown(5 * time.Second)
	h.moves()
	h.there.usesUp(run.At)
	h.next()
	h.back(2)
	text := h.reads(1)
	for _, want := range []string{"The person has read that Agenity was started again", "Agenity was interrupted at ", "Your container ended meanwhile. The reason: “" + usedUp + "” You run in a new one", "do not run that step again as it was", "> Measure how much memory the page needs."} {
		if !strings.Contains(text, want) {
			t.Errorf("ada does not read %q but %s", want, text)
		}
	}
}

// She has a new container, and Agenity ends before it has told her to go on: here she is paused, and
// the limit of her subscription does the same. The next Agenity finds her at work in it, and still
// tells her: she began anew there and knows nothing.
func TestWhoHasANewContainerIsToldAlsoAfterARestart(t *testing.T) {
	h := newPodHouse(t)
	run, _ := h.begin(h.r, SpawnSpec{RepoURL: h.git, startedBy: h.boss.AgentID})
	h.r.pace.pauses = []time.Duration{time.Millisecond}
	h.asks("ada", "Measure how much memory the page needs.")
	ok(t, h.r.Pause("ada", true))
	h.loses(run, 2)
	h.r.Shutdown(5 * time.Second)
	h.next()
	until(t, "ada is there", func() bool { s, info := h.r.Get("ada"); return s != nil && !info.Exited })
	ok(t, h.r.Pause("ada", false))
	text := h.reads(1)
	for _, want := range []string{"The reason: “" + usedUp + "” You run in a new one", "so you know nothing of what you did before", "> Measure how much memory the page needs."} {
		if !strings.Contains(text, want) {
			t.Errorf("ada does not read %q but %s", want, text)
		}
	}
	if n := h.orders(); n != 2 {
		t.Errorf("%d containers were ordered", n)
	}
}

// Each try uses up the memory again. After three within an hour ada stands still, the person reads
// that and why, and her lead too. What the person writes starts her again.
func TestAContainerThatEndsAgainAndAgain(t *testing.T) {
	h := newPodHouse(t)
	run, _ := h.begin(h.r, SpawnSpec{RepoURL: h.git, startedBy: h.boss.AgentID})
	h.r.pace.pauses = []time.Duration{time.Millisecond}
	h.asks("ada", "Measure how much memory the page needs.")
	for n := range 3 {
		run = h.loses(run, n+2)
		h.reads(int32(n + 1))
	}
	h.loses(run, 5)
	until(t, "the person reads it", func() bool { return len(h.stood()) > 0 })
	time.Sleep(200 * time.Millisecond)
	const line = "The container of ada has ended again and again within an hour, each time in the middle of this work. So that nothing more is used up in vain, ada stands still now. " + usedUp + " It is tried again in an hour, and then after longer pauses. Write here, and it goes on at once. Say how it can do that in smaller steps, or it ends the same way."
	if got := h.stood(); !slices.Equal(got, []string{line}) || h.told.Load() != 3 {
		t.Errorf("the person reads %q, and ada was told %d times", got, h.told.Load())
	}
	h.r.mu.Lock()
	_, info := h.r.Get, h.r.info[h.r.byName["ada"]]
	if says := h.r.goesOnLocked(h.r.wantedLocked("ada"), info); !strings.HasPrefix(says, "It stays quiet: it ended again and again in the middle of its work") || !strings.Contains(says, "4 GB") {
		t.Errorf("her lead reads %q", says)
	}
	h.r.mu.Unlock()
	h.asks("ada", "Try it with a tenth.")
	if text := h.reads(4); !strings.Contains(text, "do it once") || strings.Contains(text, "> Try it with a tenth.") || !strings.Contains(text, "> Measure how much memory the page needs.") {
		t.Errorf("ada has heard that already, and reads %s", text)
	}
}

// Her container ends each hour and a half, so three times never fall into one hour. After six within
// twelve hours she stands still. The person and her lead read that once, with what they can do, and
// no end after that costs her lead a turn. What her lead gives her then she does, and when that is cut
// off, it hears so.
func TestAContainerThatEndsAllNight(t *testing.T) {
	h := newPodHouse(t)
	run, _ := h.begin(h.r, SpawnSpec{RepoURL: h.git, startedBy: h.boss.AgentID})
	h.r.pace.pauses = []time.Duration{time.Millisecond}
	h.asks("ada", "Measure how much memory the page needs.")
	for n := range 6 {
		run = h.loses(run, n+2)
		h.reads(int32(n + 1))
		h.passes(90 * time.Minute)
	}
	run = h.loses(run, 8)
	stands := func() []string {
		return h.hearsOf("boss", `"ada" stands still now: its container has ended again and again within 12 hours`)
	}
	until(t, "both read it", func() bool { return len(h.stood()) > 0 && len(stands()) > 0 })
	run = h.loses(run, 9)
	run = h.loses(run, 10)
	time.Sleep(200 * time.Millisecond)
	const line = "The container of ada has ended again and again within 12 hours, each time in the middle of this work. So that nothing more is used up in vain, ada stands still now. " + usedUp + " It is tried again in an hour, and then after longer pauses. Write here, and it goes on at once. Say how it can do that in smaller steps, or it ends the same way."
	if got := h.stood(); !slices.Equal(got, []string{line}) || h.told.Load() != 6 {
		t.Errorf("the person reads %q, and ada was told %d times", got, h.told.Load())
	}
	if got := h.hearsOf("boss", `"ada"`); len(got) != 8 || len(stands()) != 1 || !strings.Contains(got[7], "You can give it a smaller or another piece with agenity.send_to_session") {
		t.Errorf("her lead hears %q", got)
	}

	task, err := h.d.Deliver(t.Context(), a2a.Message{Role: "user", Kind: "message", From: "boss", ContextID: "ada", Parts: []a2a.Part{{Kind: "text", Text: "Measure only the head of the page."}}})
	ok(t, err)
	until(t, "ada has heard it", func() bool { return len(h.hearsOf("ada", task.ID)) > 0 })
	_, info := h.r.Get("ada")
	h.r.HasRead(Caller{ID: info.AgentID, Name: "ada"}, task.ID)
	h.loses(run, 11)
	until(t, "her lead hears that this is cut off", func() bool {
		return len(h.hearsOf("boss", `It gets a new one by itself, but Agenity does not tell it to go on`)) == 1
	})
	h.asks("ada", "Try it with a tenth.") // the person, and that begins the count anew
	h.reads(7)
}

// Who gets no new container by itself: an agent in a place that costs money, and one that a person
// stopped. When a person starts it again, it hears what was cut off, each time: Start is a word of theirs,
// as a message is.
func TestWhoGetsNoNewContainer(t *testing.T) {
	h := newPodHouse(t)
	h.r.SetVault(&fakeVault{creds: map[string]fakeCred{"k": {meta: VaultCredMeta{ID: "k", Provider: "iogrid-api", Label: "grid"}, value: "the-key"}}})
	h.r.pace.pauses = []time.Duration{time.Millisecond}
	open, _ := aGitServer(t, "", "")
	run, _ := h.begin(h.r, SpawnSpec{Where: "iogrid", RepoURL: open, startedBy: h.boss.AgentID})
	h.asks("ada", "Measure how much memory the page needs.")
	h.moves()
	h.there.over(run.At, places.Gone, "The computer went away.")
	until(t, "boss hears it", func() bool {
		return len(h.hearsOf("boss", `"ada" does not run any more: The computer went away.`)) == 1
	})
	until(t, "the list says that it ended", func() bool { info := infoOf(h.r, "ada"); return info != nil && info.Exited })
	time.Sleep(200 * time.Millisecond)
	if n := h.orders(); n != 1 || h.told.Load() != 0 {
		t.Errorf("%d containers were ordered, and %d were told", n, h.told.Load())
	}
	if why, _ := h.r.Ended("ada"); why != "The computer went away." {
		t.Errorf("the person reads %q", why)
	}
	if _, err := h.r.Start("ada"); err != nil {
		t.Fatal(err)
	}
	run, _ = h.back(2)
	if text := h.reads(1); !strings.Contains(text, "The reason: “The computer went away.”") || strings.Contains(text, "do not run that step again") || !strings.Contains(text, "> Measure how much memory the page needs.") {
		t.Errorf("ada reads %s", text)
	}

	for n := range 4 {
		time.Sleep(100 * time.Millisecond)
		h.moves()
		h.there.over(run.At, places.Gone, "The computer went away.")
		until(t, "the list says that it ended", func() bool { info := infoOf(h.r, "ada"); return info != nil && info.Exited })
		if _, err := h.r.Start("ada"); err != nil {
			t.Fatal(err)
		}
		run, _ = h.back(n + 3)
		h.reads(int32(n + 2))
	}

	ok(t, h.r.StopAndKeep(Doer{Actor: "operator"}, "ada"))
	time.Sleep(300 * time.Millisecond)
	if n := h.orders(); n != 6 || len(h.there.runs()) != 0 || run == nil {
		t.Errorf("after the stop %d were ordered, and %v run", n, h.there.runs())
	}
}
