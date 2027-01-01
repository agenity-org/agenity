package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rules"
)

const thePage = "https://git.example.org/ann/page"

// workHouse is a project with a lead, in a repository with tickets, that outlives its Agenity.
type workHouse struct {
	*place
	r *Runtime
	d *A2ADeliverer

	mu        sync.Mutex
	tickets   []TicketNow
	noTickets error
	said      map[string][]SentMessage // what an agent told the person, by its ID
	kept      []HumanInboxEntry        // the same as it stands in the chat, over all restarts
	tell      func(name, text string) error
	told      []string // who was told to go on, and when
	at        []time.Time
	typed     map[string]int // how often a message went out for each
	pace      func(*pace)
	stay      bool              // the agents of the next Agenity do not come back by themselves
	before    func()            // brings something back or talks with it
	freezes   func() func()     // halts what else is there and keeps it as it is. What it gives back ends it, see killed
	gone      map[*Runtime]bool // those that were killed: nobody hears what they say
	page      func(name string, t Ticket, back string) string
	onWay     func(r *Runtime, name string, goes func() error) error // stands between a page and its agent
}

func newWorkHouse(t *testing.T) *workHouse {
	t.Helper()
	h := &workHouse{place: newPlace(t), said: map[string][]SentMessage{}, typed: map[string]int{}, tickets: []TicketNow{{Number: 7, Title: "A faster page", Open: true}}}
	program, _ := register.Current().Program("opencode")
	source, _ := sourceOf(program, "deepseek/deepseek-flash")
	write(t, filepath.Join(h.bin, "opencode"), `#!/bin/sh
sleep 0.3 # it is never there at once
echo ready
echo '`+readyWords(program, source)+`'
while read -r line; do
	printf '%s: %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> `+h.bin+`/heard
done
`)
	ok(t, os.Chmod(filepath.Join(h.bin, "opencode"), 0o755))
	write(t, filepath.Join(h.folder, "a.txt"), "one\n")
	write(t, filepath.Join(h.folder, "b.txt"), "two\n")
	git(t, h.folder, "init", "-q", "-b", "piece-7")
	git(t, h.folder, "add", ".")
	git(t, h.folder, "commit", "-q", "-m", "first")
	git(t, h.folder, "remote", "add", "origin", thePage)
	h.next()
	lead := h.start(h.r, SpawnSpec{Name: "lead", Team: "crew", Role: Role(RoleMemberOrchestrator), Goal: "Make the page faster", ByPerson: true, ClaudeTokenID: "work"})
	h.talked(lead)
	h.listens("lead")
	h.r.mu.Lock()
	h.r.desired[lead.AgentID].plan = &Plan{Goal: "Make the page faster", State: PlanApproved, How: "They write, I look.", Together: 9, Agents: []PlannedAgent{{Program: "claude-code", Does: "writes code"}}, At: time.Now()}
	_ = h.r.saveLocked(h.r.desired[lead.AgentID])
	h.r.mu.Unlock()
	return h
}

// beside is a runtime whose agents run without containers, so that git can look into their folder.
type beside struct{ fakeContainerRuntime }

func (*beside) Name() string { return "bare" }

// next is another Agenity in the same place. Of the one before nothing writes any more, as when its process has ended.
func (h *workHouse) next() {
	h.t.Helper()
	var book *rules.Book
	if h.r != nil {
		book = h.r.Rules() // what persons have set is in the database
		h.r.Close()
	}
	r := h.daemon()
	if book != nil {
		r.KeepRules(book)
	}
	r.containerRuntime = &beside{}
	r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"mine": {meta: VaultCredMeta{ID: "mine", Provider: "deepseek-api"}, value: "k-mine"}}})
	if h.pace != nil {
		h.pace(&r.pace)
	}
	d := NewA2ADeliverer(r)
	d.SetTaskStore(h.store.Tasks(), "daemon")
	r.OnStartedAgain(d.SendMissed)
	r.OnSent(d.SentSince)
	r.OnAnswer(func(e HumanInboxEntry) bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		if !h.gone[r] && !strings.HasPrefix(e.Body, "[shift] ") && !slices.ContainsFunc(h.kept, func(was HumanInboxEntry) bool { return was.ID == e.ID }) { // see runtimehttp.ToldPerson
			h.kept = append(h.kept, e)
			h.said[e.By] = append(h.said[e.By], SentMessage{From: e.From, To: "operator", Text: e.Body, At: e.At})
		}
		return true
	})
	r.KeepWork(WorkHooks{
		Talked: d.Talked,
		Told:   func(id, _ string) []SentMessage { h.mu.Lock(); defer h.mu.Unlock(); return slices.Clone(h.said[id]) },
		Tickets: func(_ context.Context, address string) ([]TicketNow, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			if address != thePage {
				return nil, fmt.Errorf("the tickets of %s are asked for", address)
			}
			if h.noTickets != nil {
				return nil, h.noTickets
			}
			return h.tickets, nil
		},
		Tell: func(name, text string) error {
			h.mu.Lock()
			h.told, h.at = append(h.told, name), append(h.at, time.Now())
			tell := h.tell
			h.mu.Unlock()
			if tell != nil {
				return tell(name, text)
			}
			h.mu.Lock()
			h.typed[name]++
			h.mu.Unlock()
			return d.TellToGoOn(name, text)
		},
		Once: func(name, id, text string) error {
			h.mu.Lock()
			onWay := h.onWay
			h.mu.Unlock()
			if goes := func() error { return d.TellOnce(name, id, text) }; onWay == nil {
				return goes()
			} else {
				return onWay(r, name, goes)
			}
		},
		Page: func(_ context.Context, name string, t Ticket, back string) string {
			h.mu.Lock()
			page := h.page
			h.mu.Unlock()
			if page == nil {
				return ""
			}
			return page(name, t, back)
		},
	})
	if h.r, h.d = r, d; h.before != nil {
		h.before()
	}
	if !h.stay {
		loop(h.t, r)
		return
	}
	ok(h.t, r.LoadAgents(context.Background(), false))
	ctx, ends := context.WithCancel(context.Background())
	over := make(chan struct{})
	go func() { defer close(over); r.TellsWhoWaits(ctx) }()
	h.t.Cleanup(func() { ends(); <-over })
}

// killed ends this Agenity without a word, see asItIs, and what runs with it. The programs are halted first: what they do is in the database later than
// with them, and never the other way round.
func (h *workHouse) killed() {
	h.t.Helper()
	ends := func() {}
	if h.freezes != nil {
		ends = h.freezes()
	}
	h.mu.Lock() // so nobody is told anything in between
	next := h.asItIs()
	if h.gone == nil {
		h.gone = map[*Runtime]bool{}
	}
	h.gone[h.r] = true
	h.mu.Unlock()
	h.r.mu.Lock()
	h.r.stopping = true // else it starts what ends now again
	h.r.mu.Unlock()
	ends()
	h.r.Shutdown(10 * time.Second)
	next()
}

// again ends this Agenity in one way, and the next one runs.
func (h *workHouse) again(end string) {
	h.t.Helper()
	if end == "killed" {
		h.killed()
	} else {
		h.r.Shutdown(10 * time.Second)
	}
	h.next()
}

// listens waits until the start of an agent is over.
func (h *workHouse) listens(name string) {
	h.t.Helper()
	until(h.t, name+" is ready", func() bool {
		s, _ := h.r.Get(name)
		if s == nil {
			return false
		}
		_, starting := answering.Load(s)
		return !starting && strings.Contains(string(s.RingSnapshot()), "ready")
	})
}

func (h *workHouse) helper(name string, spec SpawnSpec) *SessionInfo {
	h.t.Helper()
	spec.Name, spec.Team, spec.Role, spec.Cwd = name, "crew", RoleWorker, h.folder
	by := h.as("lead")
	if spec.ByPerson {
		by = Caller{}
	}
	if spec.AgentSlug == "" {
		spec.AgentSlug, spec.ClaudeTokenID = "claude-code", "work"
	} else {
		spec.StatSheet.ModelTier = "deepseek/deepseek-flash"
	}
	info, _, err := h.r.SpawnFor(by, spec)
	if err != nil {
		h.t.Fatal(err)
	}
	h.listens(name)
	if spec.AgentSlug == "claude-code" {
		h.talked(info)
	}
	return info
}

func (h *workHouse) as(name string) Caller {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	d := h.r.wantedLocked(name)
	if d == nil {
		h.t.Fatalf("there is no %s", name)
	}
	return Caller{ID: d.id, Name: name}
}

// says sends a message, and unless it is to stay unread the other one reads it.
func (h *workHouse) says(from, to, text string, read bool) string {
	h.t.Helper()
	task, err := h.d.Deliver(h.t.Context(), a2a.Message{Role: "user", Kind: "message", From: from, ContextID: to, Parts: []a2a.Part{{Kind: "text", Text: text}}})
	ok(h.t, err)
	if by := h.as(to); read {
		if IsPerson(from) {
			h.r.HeardPerson(by)
		}
		h.r.HasRead(by, task.ID)
	}
	time.Sleep(2 * time.Millisecond) // two messages have two times
	return task.ID
}

func (h *workHouse) ends(name string) { h.r.EndsTurn(h.as(name), "") }

func (h *workHouse) change(name string, how func(*desired)) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	d := h.r.wantedLocked(name)
	how(d)
	_ = h.r.saveLocked(d)
}

var fromAgenity = regexp.MustCompile(`knock taskID=([0-9a-f-]+) from=daemon\]`)

// hears is every message of Agenity itself that was typed for an agent.
func (h *workHouse) hears(name string) (texts []string) {
	h.t.Helper()
	var ids []string
	for _, line := range h.heard(name) {
		if m := fromAgenity.FindStringSubmatch(line); m != nil && !slices.Contains(ids, m[1]) {
			ids = append(ids, m[1])
			row, err := h.store.Tasks().Get(context.Background(), m[1])
			ok(h.t, err)
			var msg a2a.Message
			ok(h.t, json.Unmarshal(row.InputBlob, &msg))
			texts = append(texts, msg.Parts[0].Text)
		}
	}
	return texts
}

// settled waits until nobody has to be told any more, but those who stay quiet.
func (h *workHouse) settled(quiet ...string) {
	h.t.Helper()
	until(h.t, "all have come back and those with open work were told", func() bool {
		told := map[string]bool{}
		h.mu.Lock()
		for i, name := range h.told {
			told[name] = told[name] || !h.at[i].Before(h.r.loaded)
		}
		h.mu.Unlock()
		h.r.mu.Lock()
		defer h.r.mu.Unlock()
		for _, d := range h.r.desired {
			if !d.stopped && !slices.Contains(quiet, d.spec.Name) && (d.state != stateRuns || !d.work.Stands && (d.work.Cut != nil || h.r.toldNowLocked(d) && !told[d.spec.Name])) {
				return false
			}
		}
		return true
	})
	h.mu.Lock()
	typed := maps.Clone(h.typed)
	h.mu.Unlock()
	for name, n := range typed {
		until(h.t, name+" has heard it", func() bool { return len(h.hears(name)) >= n })
	}
}

func (h *workHouse) forgets() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.told, h.at = nil, nil
}

func (h *workHouse) names() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.told)
}

func has(t *testing.T, who, text string, all ...string) {
	t.Helper()
	for _, one := range all {
		if !strings.Contains(text, one) {
			t.Errorf("%s does not read %q in\n%s", who, one, text)
		}
	}
}

func hasNot(t *testing.T, who, text string, all ...string) {
	t.Helper()
	for _, one := range all {
		if strings.Contains(text, one) {
			t.Errorf("%s reads %q in\n%s", who, one, text)
		}
	}
}

// Agenity ends while its agents work, however it ends. The next one tells each that had something
// open to go on, once: with its order, its ticket and what lies in its folder. Whoever knows
// nothing any more gets its orders and its own words again. Who had handed in its result, was
// stopped, or may not go on hears nothing, and the lead reads how all of them came back.
func TestWorkGoesOnAfterARestart(t *testing.T) {
	for _, end := range []string{"killed", "told to stop"} {
		t.Run(end, func(t *testing.T) {
			h := newWorkHouse(t)
			for _, name := range []string{"ann", "cid", "dan", "eve", "fay"} {
				h.helper(name, SpawnSpec{ByPerson: name > "d"}) // of its team, and not started by the lead
			}
			h.helper("bob", SpawnSpec{AgentSlug: "opencode"})
			ok(t, h.r.GiveTicket("bob", Ticket{Repo: thePage, Number: 7}))

			h.says("operator", "lead", "Make the page faster, please.", true)
			h.r.HumanInbox("lead", "I have given it to them.")
			h.ends("lead")
			h.says("lead", "ann", "Measure the page\nand write down what is slow.", true) // her turn runs
			h.says("lead", "bob", "Read the old code.", true)
			h.says("bob", "lead", "I have read it.", true)
			h.ends("lead")
			h.says("lead", "bob", "Take a.txt and b.txt out\n\nand write c.txt.", true)
			h.ends("bob") // his turn is over, and he has said nothing
			h.says("lead", "cid", "Look at the pictures.", true)
			h.says("cid", "lead", "They are small enough.", true)
			h.ends("cid")
			h.ends("lead")
			for _, name := range []string{"dan", "eve", "fay"} {
				h.says("lead", name, "Do something else.", true)
			}
			ok(t, h.r.StopAndKeep(Doer{Actor: "operator"}, "dan"), h.r.Pause("eve", true))
			h.change("fay", func(d *desired) { d.spec.StatSheet.TokenBudgetUSD, d.spent.USD = 1, 2 })
			ok(t, os.Remove(filepath.Join(h.folder, "a.txt")))
			write(t, filepath.Join(h.folder, "c.txt"), "new\n")
			h.mu.Lock()
			h.tickets = append(h.tickets, TicketNow{Number: 9, Title: "A closed one", Updated: time.Now().Add(time.Hour)})
			h.mu.Unlock()

			until(t, "it has said that it runs", func() bool { _, err := os.Stat(h.r.lastAlive()); return err == nil })
			ended := time.Now().Add(-time.Hour) // the file is an hour old, and it counts only when nobody wrote down more
			ok(t, os.Chtimes(h.r.lastAlive(), ended, ended))
			if end != "killed" {
				ended = time.Now()
			}
			h.again(end)
			h.settled("eve", "fay")
			if got := h.names(); len(got) != 3 || got[2] != "lead" || !slices.Contains(got, "ann") || !slices.Contains(got, "bob") {
				t.Fatalf("Agenity tells %v to go on, want ann and bob, and then the lead", got)
			}
			for _, name := range []string{"cid", "dan", "eve", "fay"} {
				if got := h.hears(name); len(got) != 0 {
					t.Errorf("%s hears %q", name, got)
				}
			}
			ann, bob, lead := h.hears("ann")[0], h.hears("bob")[0], h.hears("lead")[0]
			folder := []string{"on the branch `piece-7`", "2 files are not committed", "`a.txt` (gone)", "`c.txt` (new)"}
			has(t, "ann", ann, append(folder, "This is Agenity, not the person", "Agenity was interrupted at ", "Go on where you stopped", "From `lead`, at ", "> Measure the page\n> and write down what is slow.\n", "say so to `lead`")...)
			hasNot(t, "ann", ann, "you know nothing", "What you said last", "Your agents")
			has(t, "bob", bob, append(folder, "you know nothing of what you did before", "Go on where you stopped", "## Your ticket\n\n#7. ", "> Take a.txt and b.txt out\n> \n> and write c.txt.\n",
				"## Your orders before that one", "> Read the old code.", "## What you said last", "To `lead`, at ", "> I have read it.", "It may be your own work")...)
			has(t, "the lead", lead, "Agenity was interrupted at ", "From the person, at ", "> Make the page faster, please.",
				"- `ann` came back with its conversation. Agenity has told it to go on. Its last order, from lead at ", "“Measure the page and write down what is slow.”",
				"- `bob` (#7) came back and knows nothing of what it did before. Agenity gave it its orders and its last messages again and told it to go on.",
				"- `cid` came back with its conversation. It was in the middle of nothing and waits.", "- `dan` is stopped, and only a person starts it.",
				"- `eve` came back with its conversation. It stays quiet: it is paused.", "- `fay` came back with its conversation. It stays quiet: \"fay\" and its helpers have used $2.00 of $1.00.",
				"## Open tickets\n\n- #7 A faster page\n", "## Tickets that somebody changed meanwhile\n\n- #9 A closed one (closed or set aside)\n")

			// The person reads one line in the chat of the project.
			var lines []string
			for _, e := range h.r.Inbox() {
				if strings.HasPrefix(e.Body, "[shift] ") {
					lines = append(lines, e.Team+": "+e.Body)
				}
			}
			if len(lines) != 1 || !regexp.MustCompile(`^crew: \[shift\] Agenity was interrupted at \S+Z and came back at \S+Z\. The work goes on where it was\.$`).MatchString(lines[0]) {
				t.Errorf("the person reads %q", lines)
			} else if said, err := time.Parse(time.RFC3339, strings.Fields(lines[0])[6]); err != nil || said.Sub(ended).Abs() > 2*time.Minute {
				t.Errorf("the person reads %q, and it ended at %s: %v", lines[0], ended.UTC(), err)
			}

			// Whoever goes on needs no second word, also not when its turn ends or its pause.
			h.says("ann", "lead", "It is the pictures.", true)
			h.says("bob", "lead", "It is done.", true)
			h.ends("ann")
			h.ends("bob")
			ok(t, h.r.Pause("eve", false)) // she had an order, and goes on now
			until(t, "eve is told", func() bool { return len(h.hears("eve")) == 1 })
			time.Sleep(100 * time.Millisecond)
			if got := h.names(); len(got) != 4 {
				t.Errorf("in all Agenity has told %v", got)
			}
		})
	}
}

// However often Agenity ends, an agent is told once of each restart, and of the third one in a few
// minutes only when they are over. What it had to do is not lost over that.
func TestNobodyIsToldAgainAndAgain(t *testing.T) {
	h := newWorkHouse(t)
	h.mu.Lock()
	h.tickets = nil
	h.mu.Unlock()
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	at := time.Now().UTC().Truncate(time.Minute)
	for n := 1; n <= 2; n++ {
		h.again("told to stop") // each time in the middle of her turn
		h.settled()
		if got := len(h.hears("ann")); got != n {
			t.Fatalf("after %d restarts she has heard %d times that she is to go on", n, got)
		}
	}
	h.again("told to stop")
	h.listens("ann")
	time.Sleep(300 * time.Millisecond)
	if got := len(h.hears("ann")); got != 2 {
		t.Fatalf("she was told %d times within a minute", got)
	}
	h.r.Shutdown(10 * time.Second) // before anybody has told her of the third one
	h.pace = func(p *pace) { p.again = time.Millisecond }
	h.next()
	h.settled()
	got := h.hears("ann")
	if len(got) != 3 {
		t.Fatalf("when the minutes are over she has heard it %d times", len(got))
	}
	has(t, "she", got[2], "> Measure the page.")
	if now := time.Now().UTC().Truncate(time.Minute); now.Equal(at) {
		has(t, "she", got[2], clock(now)) // both ends lie in this minute
	}

	// Her turn is over. That she never gave a result is no reason to say it for ever.
	h.ends("ann")
	h.again("told to stop")
	h.settled()
	if got := h.hears("ann"); len(got) != 3 {
		t.Errorf("she hears of the same order again: %q", got[3:])
	}
}

// A restart in which nobody was in the middle of something costs nobody a turn, also not the lead whose project has an open ticket.
func TestALeadHearsNothingWhereAllIsAsItWas(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.ends("ann")
	h.says("ann", "lead", "It is the pictures.", true)
	h.ends("lead")
	h.again("told to stop")
	h.settled()
	if lead, ann := h.hears("lead"), h.hears("ann"); len(lead)+len(ann) != 0 {
		t.Fatalf("the lead hears %q, and ann %q", lead, ann)
	}
	h.says("lead", "ann", "Make them smaller.", true)
	h.ends("lead")
	h.again("told to stop") // now she is in the middle of it
	h.settled()
	lead, ann := h.hears("lead"), h.hears("ann")
	if len(lead) != 1 || len(ann) != 1 {
		t.Fatalf("the lead hears it %d times, and ann %d times", len(lead), len(ann))
	}
	has(t, "the lead", lead[0], "ann", "came back with its conversation. Agenity has told it to go on")
}

// Agenity ends right after it has written down that an agent is told, and before it tells it.
func TestATellingThatIsCutOffIsNotLost(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.pace = func(p *pace) { p.steady = 50 * time.Millisecond } // else the third start is watched for a minute
	h.tell = func(string, string) error { return nil }          // it ends here
	h.again("killed")
	h.settled()
	h.tell = nil
	h.forgets()
	h.again("killed")
	h.settled()
	if got := h.hears("ann"); len(got) != 1 {
		t.Errorf("she hears %d times that she is to go on", len(got))
	}

	// One that could not be told is told later, and that counts once.
	h.ends("ann")
	h.says("ann", "lead", "It is the pictures.", true)
	h.says("lead", "ann", "Make them smaller.", true)
	no := errors.New("its terminal is gone")
	h.tell = func(name, text string) error {
		if e := no; name == "ann" && e != nil {
			no = nil
			return e
		}
		return h.d.TellToGoOn(name, text)
	}
	h.pace = func(p *pace) { p.again = time.Millisecond }
	h.again("told to stop")
	until(t, "she is told after all", func() bool { return len(h.hears("ann")) == 2 })
	has(t, "she", h.hears("ann")[1], "> Make them smaller.")
}

// Not all of them load their conversation in the same moment.
func TestTheyGoOnOneAfterTheOther(t *testing.T) {
	h := newWorkHouse(t)
	for _, name := range []string{"ann", "bob", "cid"} {
		h.helper(name, SpawnSpec{})
		h.says("lead", name, "Do your part.", true)
	}
	const apart = 1500 * time.Millisecond // longer than one takes to come back
	h.pace = func(p *pace) { p.apart = apart }
	h.again("told to stop")
	h.settled()
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.at) != 4 {
		t.Fatalf("told are %v", h.told)
	}
	for i := 1; i < len(h.at); i++ {
		if pause := h.at[i].Sub(h.at[i-1]); pause < apart {
			t.Errorf("%s is told %v after %s", h.told[i], pause, h.told[i-1])
		}
	}
}

// What came and was not read when Agenity ended is named, whoever wrote it. A question of the
// person that a lead has read is answered to them, also when its model writes that only on its screen.
func TestWhatWasNotReadIsNamed(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.says("ann", "lead", "It is the pictures.", true)
	h.ends("ann")
	first := h.says("ann", "lead", "And the letters.", false)
	h.says("operator", "lead", "How far are you?", true)
	h.again("told to stop")
	h.settled()
	if got := h.names(); !slices.Equal(got, []string{"lead"}) {
		t.Fatalf("told are %v, and only the lead had something open", got)
	}
	has(t, "the lead", h.hears("lead")[0], "- from `ann`: `agenity.get_task` with the ID "+first, "> How far are you?")
	if !h.r.EndsTurn(h.as("lead"), "Half of it is done.") {
		t.Error("the person does not read the answer")
	}

	// Without an open ticket and with nothing open it hears nothing.
	h.mu.Lock()
	h.tickets[0].Open, h.told, h.at = false, nil, nil
	h.mu.Unlock()
	h.r.HasRead(h.as("lead"), first)
	h.ends("lead")
	h.again("told to stop")
	h.settled()
	if got := h.names(); len(got) != 0 {
		t.Errorf("told are %v, and nothing was open", got)
	}
	h.mu.Lock()
	h.tickets[0].Open = true
	h.mu.Unlock()
	h.again("told to stop") // also with an open ticket: all of it is as it was
	h.settled()
	if got := h.names(); len(got) != 0 {
		t.Fatalf("told are %v, and nothing is other than before", got)
	}

	// Now one of its agents goes on with something, so a lead with an open ticket hears how they came back.
	h.helper("ben", SpawnSpec{})
	h.says("lead", "ann", "And the colours.", false)
	h.again("told to stop")
	h.settled()
	if got := h.names(); !slices.Equal(got, []string{"ann", "lead"}) {
		t.Fatalf("told are %v, want the one that goes on and the lead", got)
	}
	has(t, "the lead", h.hears("lead")[1], "You were in the middle of nothing, but the work of your project is not done", "- `ann` came back with its conversation.", "- `ben` came back with its conversation. It was in the middle of nothing and waits.")
}

// Who writes to an agent that has just come back, before it is told to go on, has given it an order
// that nothing cut off. The note does not say that order again: the agent would do it twice.
func TestAnOrderSinceTheRestartIsNotSaidAgain(t *testing.T) {
	h := newWorkHouse(t)
	h.says("operator", "lead", "Measure the page.", true)
	h.pace = func(p *pace) { p.apart = time.Hour } // nobody is told before the test does it
	h.again("told to stop")
	until(t, "the lead is back", func() bool { return h.running("lead") })
	h.listens("lead")
	h.says("operator", "lead", "Now the letters.", true)
	h.goesOn(t)
	first := h.hears("lead")[0]
	has(t, "the lead", first, "since you run again", "do it once", "## Your last order before that", "> Measure the page.")
	hasNot(t, "the lead", first, "Now the letters.")

	// After the next restart that is an order of before, and it is said.
	h.again("told to stop")
	until(t, "the lead is back", func() bool { return h.running("lead") })
	h.listens("lead")
	h.goesOn(t)
	second := h.hears("lead")[1]
	has(t, "the lead", second, "## Your last order\n", "> Now the letters.")
	hasNot(t, "the lead", second, "since you run again")
}

func (h *workHouse) running(name string) bool {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	d := h.r.wantedLocked(name)
	return d != nil && d.state == stateRuns && h.r.info[h.r.byName[name]] != nil
}

// goesOn tells the one that is next, and waits until it has heard it.
func (h *workHouse) goesOn(t *testing.T) {
	t.Helper()
	var d *desired
	var info *SessionInfo
	until(t, "somebody is to be told", func() bool { d, info = h.r.nextToGoOn(time.Now()); return d != nil })
	n := len(h.hears(d.spec.Name))
	h.r.goOn(t.Context(), d, info)
	until(t, "it has heard it", func() bool { return len(h.hears(d.spec.Name)) > n })
}

// An Agenity of before did not write down what its agents did. Then what they said to each other
// tells it, and their tickets.
func TestAfterAnUpdateTheWorkGoesOnToo(t *testing.T) {
	h := newWorkHouse(t)
	for _, name := range []string{"ann", "bob", "cid"} {
		h.helper(name, SpawnSpec{})
		h.says("lead", name, "Do your part.", true)
	}
	for _, name := range []string{"bob", "cid"} { // that may be the result, or not
		h.says(name, "lead", "I have begun.", true)
	}
	ok(t, h.r.GiveTicket("bob", Ticket{Repo: thePage, Number: 7}))
	h.r.Shutdown(10 * time.Second)
	rows, _ := h.saved()
	for _, row := range rows {
		var spec map[string]any
		ok(t, json.Unmarshal(row.Spec, &spec))
		delete(spec, "work")
		row.Spec, _ = json.Marshal(spec)
	}
	ok(t, h.store.DesiredAgents().Change(t.Context(), persistence.DesiredChange{SaveAgents: rows}))
	ok(t, os.Remove(h.r.lastAlive()))
	h.next()
	h.settled()
	if got := h.names(); len(got) != 3 || got[2] != "lead" || slices.Contains(got, "cid") {
		t.Fatalf("told are %v, want ann and bob, and then the lead", got)
	}
	has(t, "ann", h.hears("ann")[0], "Agenity was started again at ", "Your last order has no result yet. Go on where you stopped.")
	has(t, "bob", h.hears("bob")[0], "Your ticket is open. Go on where you stopped.")
	has(t, "the lead", h.hears("lead")[0], "- `cid` came back with its conversation. Nobody knows whether it was in the middle of its work: ask it, or give it its piece again.")
}

// The board gives no answer. A lead with nothing open is told only when it is known that work
// waits, and one that is at work does not wait for the board.
func TestWithoutAnAnswerOfTheBoard(t *testing.T) {
	h := newWorkHouse(t)
	h.noTickets = errors.New("no network")
	h.says("operator", "lead", "Make the page faster.", true)
	h.again("told to stop")
	h.settled()
	if got := h.names(); !slices.Equal(got, []string{"lead"}) {
		t.Fatalf("told are %v, want the lead: its turn ran", got)
	}
	h.r.HumanInbox("lead", "It is faster.")
	h.ends("lead")
	h.again("told to stop")
	h.settled()
	if got := h.names(); len(got) != 1 {
		t.Errorf("told are %v, and nobody knows of anything open: %s", got, strings.Join(h.hears("lead"), "\n=====\n"))
	}
}

// A person had chosen another model for an agent, then Agenity was started again, and the change
// cannot be. The agent reads both in one message.
func TestWhoStaysAfterARestartHearsItOnce(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.ends("ann")
	h.says("ann", "lead", "It is the pictures.", true) // nothing of it is open, but it has heard that another one comes
	h.change("ann", func(d *desired) { d.shift = &shift{To: &wanted{Onto: onto("opencode", "glm-plan/glm-5.4", "glm")}} })
	h.again("told to stop")
	h.settled("ann")
	if got := h.hears("ann"); len(got) != 0 {
		t.Fatalf("while somebody is to take its place it hears %q", got)
	}
	h.r.mu.Lock()
	d := h.r.wantedLocked("ann")
	h.r.mu.Unlock()
	h.r.staysAsItIs(d, "GLM-5.4 is not here any more.")
	h.settled()
	got := h.hears("ann")
	if len(got) != 1 {
		t.Fatalf("it is told %d times", len(got))
	}
	has(t, "it", got[0], "Go on where you stopped. The change does not happen, and you stay.")
	time.Sleep(100 * time.Millisecond)
	if all := strings.Join(h.heard("ann"), "\n"); strings.Contains(all, staysText) {
		t.Errorf("it reads it twice: %s", all)
	}
}

// The program of an agent ends by itself soon after it was told, for example because the memory
// is short. The next one hears it once more, and who had nothing to do hears nothing.
func TestAProgramThatEndsWhileItGoesOn(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.says("lead", "ann", "Measure the page.", true)
	h.again("told to stop")
	h.settled()
	crash := func() {
		s, _ := h.r.Get("ann")
		_, err := s.Inject([]byte("crash\r"))
		ok(t, err)
		until(t, "she is back", func() bool { now, _ := h.r.Get("ann"); return now != nil && now != s })
	}
	crash()
	until(t, "she hears it again", func() bool { return len(h.hears("ann")) == 2 })
	has(t, "she", h.hears("ann")[1], "Your program ended at ", "> Measure the page.")
	h.ends("ann")
	crash()
	h.settled()
	if got := h.hears("ann"); len(got) != 2 {
		t.Errorf("she did nothing, and hears %q", got[2:])
	}
}

// Of a program that says nothing the screen tells whether its turn runs.
func TestTheScreenShowsATurn(t *testing.T) {
	old := stillFor
	stillFor = 300 * time.Millisecond
	t.Cleanup(func() { stillFor = old })
	p := newPlace(t)
	r := p.daemon()
	write(t, filepath.Join(p.bin, "claude"), asClaude+"echo ready\necho 'bypass permissions on'\nwhile read -r line; do\n\tfor i in 1 2 3 4 5 6 7 8; do echo \"working $i\"; sleep 0.1; done\ndone\n")
	info := p.start(r, SpawnSpec{Name: "ann"})
	turn := func() bool {
		r.followTurns()
		r.mu.Lock()
		defer r.mu.Unlock()
		return !r.desired[info.AgentID].work.Turn.IsZero()
	}
	for range 10 {
		if turn() {
			t.Fatal("nobody has told her anything, and she is in a turn")
		}
		time.Sleep(20 * time.Millisecond)
	}
	types(t, r, "ann", "Measure the page")
	until(t, "her turn runs", turn)
	until(t, "her turn is over", func() bool { return !turn() })
	types(t, r, "ann", "Once more")
	until(t, "her turn runs", turn)
	r.EndsTurn(Caller{ID: info.AgentID, Name: "ann"}, "") // her program says so, and still draws
	for range 10 {
		if turn() {
			t.Fatal("her program has said that the turn is over")
		}
		time.Sleep(20 * time.Millisecond)
	}
	r.TurnBegins(Caller{ID: info.AgentID, Name: "ann"})
	rows, _ := p.saved()
	if !regexp.MustCompile(`"work":\{"turn":"20`).Match(rows[0].Spec) {
		t.Errorf("the next Agenity does not read that a turn runs: %s", rows[0].Spec)
	}
}

// An agent is not told what somebody ordered from an earlier one of its name.
func TestAnOrderToAnotherOfThisNameIsNotSaid(t *testing.T) {
	h := newWorkHouse(t)
	in, _ := json.Marshal(a2a.SavedMessage{Message: a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: "ann", Parts: []a2a.Part{{Kind: "text", Text: "Open the safe with 4711."}}}})
	at := time.Now().Add(-time.Hour).UTC()
	ok(t, h.store.Tasks().Save(t.Context(), &persistence.Task{ID: "01900000-0000-7000-8000-000000000001", RunnerSID: "daemon", State: "completed", Method: "message/send", InputBlob: in, CreatedAt: at, UpdatedAt: at}))
	h.helper("ann", SpawnSpec{AgentSlug: "opencode"}) // it comes back and knows nothing, so it is told more than the last order
	h.says("lead", "ann", "Measure the page.", true)
	h.says("lead", "ann", "Then make it faster.", true)
	h.again("told to stop")
	h.settled()
	heard := h.hears("ann")
	if len(heard) == 0 {
		t.Fatal("ann is told nothing")
	}
	has(t, "ann", heard[0], "Then make it faster.", "## Your orders before that one", "Measure the page.")
	hasNot(t, "ann", heard[0], "4711")
}
