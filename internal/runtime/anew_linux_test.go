package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/drive/drivetest"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/register"
)

// anewHouse is a work house with an agent of each kind, bob on OpenCode and ann on Claude Code. Each of them writes down what it was told in which
// conversation.
type anewHouse struct {
	*spokenHouse
	log *someLog
}

var bothKinds = []string{"ann on Claude Code", "bob on OpenCode"}

func newAnewHouse(t *testing.T) *anewHouse {
	t.Helper()
	h := &anewHouse{spokenHouse: newSpokenHouse(t), log: &someLog{}}
	wasThere := `while read -r line; do`
	notes := `talk=$(echo "$*" | tr '\n' ' ' | sed -n 's/.*--\(session-id\|resume\) \([0-9a-f-]*\).*/\2/p')
case "$*" in *--session-id*) [ -f "` + h.bin + `/$CHEPHERD_AGENT_NAME.full" ] && { echo "no space left on device"; exit 7; };; esac
` + wasThere + `
	printf '%s|%s %s\n' "$CHEPHERD_AGENT_NAME" "$talk" "$line" >> ` + h.bin + `/talks`
	h.place.program("claude", strings.Replace(h.programs["claude"], "echo ready\n", "", 1))
	h.place.program("claude", strings.Replace(h.programs["claude"], wasThere, "echo ready\n"+notes, 1))
	open, err := os.ReadFile(filepath.Join(h.bin, "opencode"))
	ok(t, err)
	full := h.spokenHouse.program + `/$CHEPHERD_AGENT_NAME/` + drivetest.Full
	write(t, filepath.Join(h.bin, "opencode"), strings.Replace(string(open), "sleep 0.3\n", `[ "$(cat "`+full+`" 2>/dev/null || echo 0)" = 0 ] || { echo "no space left on device"; exit 7; }
sleep 0.3
`, 1))
	t.Cleanup(h.tells)
	h.page = func(_ string, t Ticket, back string) string {
		return fmt.Sprintf("Your ticket is #%d.\nsay 2\n%s", t.Number, back)
	}
	h.before = func() { h.talks(); h.r.KeepLog(h.log) }
	h.r.KeepLog(h.log)
	return h
}

// tells says of each agent how it stands when a test has failed.
func (h *anewHouse) tells() {
	if !h.t.Failed() {
		return
	}
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	for _, d := range h.r.desired {
		about, _ := json.Marshal(d.about)
		work, _ := json.Marshal(d.work)
		took, _ := json.Marshal(d.took)
		promise, _ := json.Marshal(d.promise)
		h.t.Logf("%s is %q, %q, %q, about %s, work %s, promise %s, took %s", d.spec.Name, d.state, d.lastError, d.quiet, about, work, promise, took)
	}
}

// one starts the agent of a kind, and returns its name.
func (h *anewHouse) one(kind string) string {
	h.t.Helper()
	name, _, _ := strings.Cut(kind, " ")
	if name == "bob" {
		h.bob()
	} else {
		h.helper(name, SpawnSpec{})
	}
	return name
}

func (h *anewHouse) info(name string) *SessionInfo {
	h.t.Helper()
	_, info := h.r.Get(name)
	if info == nil {
		h.t.Fatalf("there is no %s", name)
	}
	return info
}

// talk is the ID of the conversation that an agent has now.
func (h *anewHouse) talk(name string) string {
	h.t.Helper()
	info := h.info(name)
	if o := h.r.overOf(info.ID); o != nil {
		return string(o.conv)
	}
	return info.ClaudeUUID
}

// told are the conversations of an agent in which it was told something, each with all of that, as its program got it.
func (h *anewHouse) toldIn(name string) (all [][]string) {
	h.t.Helper()
	if name == "bob" {
		files, _ := filepath.Glob(filepath.Join(h.spokenHouse.program, name, "*.kept"))
		for _, f := range files {
			var one []string
			for _, k := range drivetest.KeptBy(f) {
				if k.Kind == "user" {
					one = append(one, k.Text)
				}
			}
			if len(one) > 0 {
				all = append(all, one)
			}
		}
		return all
	}
	var talks []string
	knock := regexp.MustCompile(`knock taskID=(\S+) from=`)
	for _, line := range h.lines("talks", name, "|") {
		talk, said, _ := strings.Cut(line, " ")
		m := knock.FindStringSubmatch(said)
		if m == nil {
			continue
		}
		i := slices.Index(talks, talk)
		if i < 0 {
			i, talks, all = len(talks), append(talks, talk), append(all, nil)
		}
		row, err := h.store.Tasks().Get(context.Background(), m[1])
		ok(h.t, err)
		var msg a2a.Message
		ok(h.t, json.Unmarshal(row.InputBlob, &msg))
		if text := msg.Parts[0].Text; !slices.Contains(all[i], text) { // the same one is typed again until it is read
			all[i] = append(all[i], text)
		}
	}
	return all
}

// with are the conversations in which these words were said to it.
func (h *anewHouse) with(name, words string) (all [][]string) {
	h.t.Helper()
	for _, one := range h.toldIn(name) {
		if strings.Contains(strings.Join(one, "\n"), words) {
			all = append(all, one)
		}
	}
	return all
}

// works lets an agent read a message and do what it says until its turn is over.
func (h *anewHouse) works(from, name, text string) {
	h.t.Helper()
	id := h.says(from, name, text, name != "bob")
	h.over(name, id)
}

func (h *anewHouse) over(name, id string) {
	h.t.Helper()
	if name == "bob" {
		h.ended(h.open(name), id)
	} else {
		info := h.info(name)
		if at := filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"); !fileIs(at) {
			h.talked(info)
		}
		h.ends(name)
	}
	until(h.t, name+" has nothing to do", func() bool { d := h.wanted(name); return d.work.Turn.IsZero() && len(d.work.Unread) == 0 })
}

func fileIs(path string) bool { _, err := os.Stat(path); return err == nil }

func (h *anewHouse) gives(name string, number int) {
	h.t.Helper()
	ok(h.t, h.r.GiveTicket(name, Ticket{Repo: thePage, Number: number}))
}

// begins lets time pass until an agent has its page about a ticket, and has done what that says.
func (h *anewHouse) begins(name string, number int) {
	h.t.Helper()
	h.pages(name, number)
	h.over(name, h.reads(name))
}

// reads lets an agent read the page that it has, as Claude Code does with the ID that is typed.
func (h *anewHouse) reads(name string) (id string) {
	h.t.Helper()
	id = h.wanted(name).took.Anew.ID
	if name != "bob" {
		until(h.t, "the page is typed", func() bool { return strings.Contains(strings.Join(h.lines("talks", name, "|"), "\n"), "taskID="+id) })
		h.r.HasRead(h.as(name), id)
	}
	return id
}

func (h *anewHouse) pages(name string, number int) {
	h.t.Helper()
	defer h.tells()
	until(h.t, fmt.Sprintf("%s begins anew for #%d", name, number), func() bool {
		h.r.lookAtShifts(time.Now())
		d := h.wanted(name)
		return d.about.Ticket.Number == number && d.took != nil && d.took.Anew != nil && d.took.Told && d.state == stateRuns
	})
}

// settles lets its new conversation prove that it works.
func (h *anewHouse) settles(name string) {
	h.t.Helper()
	until(h.t, "the new conversation works", func() bool {
		h.r.lookAtShifts(time.Now().Add(2 * time.Minute))
		d := h.wanted(name)
		return d.took != nil && d.took.Worked && d.took.Anew.Page == ""
	})
}

// stays fails when an agent begins anew although it is not to.
func (h *anewHouse) stays(name, talk, why string) {
	h.t.Helper()
	for range 3 {
		h.r.lookAtShifts(time.Now())
		time.Sleep(20 * time.Millisecond)
	}
	if got := h.talk(name); got != talk {
		h.t.Errorf("%s: %s has begun anew", why, name)
	}
}

func (h *anewHouse) anews() (all []ledger.Event) {
	h.log.mu.Lock()
	defer h.log.mu.Unlock()
	for _, e := range h.log.events {
		if e.Kind == ledger.WorkAnew {
			all = append(all, e)
		}
	}
	return all
}

// Three tickets one after the other, each in a conversation of its own that begins with the page about it. It is the same agent all the time.
// The third one waits until the second is handed in, and begins not before the turn is over.
func TestATicketBeginsANewConversation(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newAnewHouse(t)
			name := h.one(kind)
			was, first := *h.info(name), h.talk(name)
			h.gives(name, 7)
			if got := h.r.GivenTo(name, Ticket{thePage, 7}); got.Anew {
				t.Errorf("who has done nothing yet begins anew: %+v", got)
			}
			h.works("lead", name, "Take #7, and remember the word peach.\nsay 2")
			h.stays(name, first, "it has one ticket")
			h.r.HandedIn(name, 7, false)
			h.stays(name, first, "no other ticket waits")

			h.gives(name, 12)
			if got := h.r.GivenTo(name, Ticket{thePage, 12}); !got.Anew || got.After != 0 {
				t.Errorf("the lead hears %+v", got)
			}
			h.begins(name, 12)
			second := h.talk(name)
			if second == first || second == "" {
				t.Errorf("its conversation is %q, and it was %q", second, first)
			}
			now := h.info(name)
			if now.AgentID != was.AgentID || now.Name != was.Name || now.Role != was.Role || now.Cwd != was.Cwd || now.Note != "Began anew for ticket 12." {
				t.Errorf("it is another one: %+v", now)
			}
			talks := h.toldIn(name)
			if len(talks) != 2 {
				t.Fatalf("it has %d conversations: %q", len(talks), talks)
			}
			about := h.with(name, "Your ticket is #12.")
			if len(about) != 1 || len(about[0]) != 1 || strings.Contains(about[0][0], "peach") || strings.Contains(about[0][0], "#7") {
				t.Fatalf("the second conversation is %q", about)
			}
			has(t, name, about[0][0], "say 2")
			if name == "ann" {
				has(t, name, about[0][0], "`agenity.look_back`")
			}
			h.settles(name)
			all := h.anews()
			if len(all) != 1 || all[0].Ticket != 12 || all[0].Data.WasTalk != first || all[0].Data.Talk != second || all[0].By.ID != was.AgentID || all[0].Data.Why != ledger.Next {
				t.Errorf("the log says %+v", all)
			}

			// The third one comes in the middle of a turn.
			busy := h.says("lead", name, "Go on with #12, and remember the word pear.\nwait 1s\nsay 1", name != "bob")
			until(t, "it works", func() bool { return !h.wanted(name).work.Turn.IsZero() })
			h.gives(name, 13)
			if got := h.r.GivenTo(name, Ticket{thePage, 13}); !got.Anew || got.After != 12 || h.r.NextOf(name) != 0 {
				t.Errorf("the lead hears %+v, and the next one is %d", got, h.r.NextOf(name))
			}
			h.r.beginsAll(time.Now())
			h.r.HandedIn(name, 12, false)
			if got := h.r.NextOf(name); got != 13 {
				t.Errorf("its next ticket is %d", got)
			}
			h.r.beginsAll(time.Now())
			if got := h.talk(name); got != second || h.wanted(name).work.Turn.IsZero() {
				t.Error("it was cut off in the middle of its turn")
			}
			h.over(name, busy)
			h.begins(name, 13)
			h.settles(name)
			if got := h.with(name, "Your ticket is #13."); len(got) != 1 || len(got[0]) != 1 || strings.Contains(got[0][0], "pear") || len(h.toldIn(name)) != 3 {
				t.Errorf("the third one is %q of %q", got, h.toldIn(name))
			}
			if d := h.wanted(name); len(d.about.Next) != 0 || len(d.about.Waits) != 0 || len(d.before) != 2 {
				t.Errorf("there is something left: %+v, and %d before", d.about, len(d.before))
			}
		})
	}
}

// Who does not begin anew: one that has just said hello, one that somebody takes the ticket away from, and one that a person talks with.
// One that has talked about something else for a while does.
func TestWhoBeginsAnew(t *testing.T) {
	h := newAnewHouse(t)
	name := h.one("bob on OpenCode")
	first := h.talk(name)
	h.works("lead", name, "Who are you?\nsay 1")
	h.works("lead", name, "What can you do?\nsay 1")
	h.gives(name, 7)
	h.stays(name, first, "after a short first exchange")
	if d := h.wanted(name); d.about.Ticket.Number != 7 {
		t.Errorf("its conversation is about %+v", d.about)
	}
	h.works("lead", name, "Take #7.\nsay 1")

	// #12 is given to it while it works at #7, goes to somebody else, and comes back.
	ann := h.one("ann on Claude Code")
	h.gives(name, 12)
	h.gives(ann, 12)
	if got := h.r.GivenTo(name, Ticket{thePage, 12}); got.Anew {
		t.Errorf("it is not its ticket any more: %+v", got)
	}
	h.r.HandedIn(name, 7, false)
	h.stays(name, first, "its next ticket was taken away")
	h.gives(name, 12)
	h.gives(name, 12) // a second time says nothing new
	h.begins(name, 12)
	h.settles(name)
	if got := len(h.toldIn(name)); got != 2 {
		t.Errorf("it has %d conversations", got)
	}

	// The ticket of its conversation goes to somebody else and comes back: what it knows of it is old.
	second := h.talk(name)
	h.gives(ann, 12)
	h.stays(name, second, "it has no ticket")
	h.gives(name, 12)
	h.begins(name, 12)
	h.settles(name)

	// A person talks with it. The ticket goes into that conversation, and with the lead the same.
	third := h.talk(name)
	h.works("operator", name, "How does it look?\nsay 1")
	h.r.HandedIn(name, 12, false)
	h.gives(name, 14)
	h.stays(name, third, "a person talks with it")
	if got := h.r.GivenTo(name, Ticket{thePage, 14}); got.Anew {
		t.Errorf("the lead is not told to send a message: %+v", got)
	}
	lead := h.talk("lead")
	for _, n := range []int{20, 21} {
		h.gives("lead", n)
		h.r.HandedIn("lead", n, false)
	}
	h.stays("lead", lead, "it leads")

	h.works("lead", ann, "Look around.")
	h.works("lead", ann, "And there.")
	h.works("lead", ann, "And there as well.")
	h.gives(ann, 15)
	h.begins(ann, 15)
}

// The first repair goes on in the conversation that knows the work. When the same ticket comes back a second time, a new one begins with what was
// said both times. The same for a second red round.
func TestATicketThatComesBackTwice(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newAnewHouse(t)
			name := h.one(kind)
			seven := Ticket{thePage, 7}
			h.gives(name, 7)
			h.works("lead", name, "Take #7, and remember the word peach.\nsay 1")
			first := h.talk(name)
			h.r.HandedIn(name, 7, false)
			if h.r.SentBack(name, seven, "The button is grey.", true, false) {
				t.Error("it begins anew for the first repair")
			}
			h.r.WorksAt(name, 7, true)
			h.works("lead", name, "It came back: the button is grey.\nsay 1")
			h.stays(name, first, "it came back once")
			h.r.HandedIn(name, 7, false)
			h.gives(name, 12) // this one waits until #7 is repaired
			if !h.r.SentBack(name, seven, "Now it is green, and does nothing.", true, false) {
				t.Fatal("it does not begin anew for the second repair")
			}
			if got := h.r.GivenTo(name, Ticket{thePage, 12}); got.After != 7 {
				t.Errorf("#12 begins after %d", got.After)
			}
			if !h.r.SentBack(name, seven, "The step test is red as well.", false, false) { // before it has begun
				t.Error("what is said now goes into the conversation that ends")
			}
			h.begins(name, 7)
			h.settles(name)
			about := h.with(name, "Now it is green")
			if len(about) != 1 || len(about[0]) != 1 || strings.Contains(about[0][0], "peach") {
				t.Fatalf("it reads %q", about)
			}
			has(t, name, about[0][0], "Your ticket is #7.", "- The button is grey.\n- Now it is green, and does nothing.\n- The step test is red as well.")
			if all := h.anews(); len(all) != 1 || all[0].Data.Why != ledger.Back || all[0].Ticket != 7 {
				t.Errorf("the log says %+v", all)
			}

			// In this one it counts from the beginning, and a red round counts as the delivery says.
			if h.r.SentBack(name, seven, "The step test is red.", false, false) {
				t.Error("it begins anew for the first red round")
			}
			if !h.r.SentBack(name, seven, "The step test is red again.", false, true) {
				t.Error("it does not begin anew for the second red round in a row")
			}
			h.begins(name, 7)
			h.settles(name)
			has(t, name, h.with(name, "is red again")[0][0], "- The step test is red.\n- The step test is red again.")
			h.r.HandedIn(name, 7, false)
			h.begins(name, 12)
			if got := len(h.toldIn(name)); got != 4 {
				t.Errorf("it has %d conversations", got)
			}
			if h.r.SentBack(name, seven, "It is blue.", true, false) || h.talk(name) == first {
				t.Error("it leaves #12 for an earlier ticket")
			}
		})
	}
}

// Whatever is said to an agent that is about to begin comes after the page, in its order and once: from the lead, and from the person.
func TestWhatIsSaidWhileItBeginsAnew(t *testing.T) {
	for _, kind := range bothKinds {
		for _, end := range []string{"", "killed", "told to stop"} {
			t.Run(strings.TrimSpace(kind+" "+end), func(t *testing.T) {
				h := newAnewHouse(t)
				name := h.one(kind)
				h.gives(name, 7)
				h.works("lead", name, "Take #7.\nsay 1")
				h.r.HandedIn(name, 7, false)
				h.gives(name, 12)
				id := h.says("lead", name, "Look at the door as well, pear.\nsay 1", false)
				if row, err := h.store.Tasks().Get(t.Context(), id); err != nil || !strings.Contains(string(row.InputBlob), "pear") {
					t.Fatalf("it is not kept: %v", err)
				}
				h.says("operator", name, "And it shall be blue, plum.\nsay 1", false)
				if got := len(h.with(name, "pear")); got != 0 {
					t.Fatal("it went into the conversation that ends")
				}
				if end != "" {
					h.again(end)
					until(t, "it is back", func() bool { return h.wanted(name).state == stateRuns })
				}
				h.pages(name, 12)
				in := func() []string {
					h.r.lookAtShifts(time.Now())
					if all := h.with(name, "Your ticket is #12."); len(all) == 1 {
						return all[0]
					}
					return nil
				}
				until(t, "it has all three", func() bool { return len(in()) == 3 })
				if got := in(); !strings.Contains(got[0], "#12") || !strings.Contains(got[1], "pear") || !strings.Contains(got[2], "plum") {
					t.Errorf("it reads %q", got)
				}
				if len(h.with(name, "pear")) != 1 || len(h.with(name, "plum")) != 1 {
					t.Error("it was told in two conversations")
				}
				until(t, "nothing waits", func() bool { h.r.lookAtShifts(time.Now()); return len(h.wanted(name).about.Waits) == 0 })
				times := 0
				for _, m := range h.d.Talked() {
					if m.To == name && strings.Contains(m.Text, "plum") { // the lead hears what it has to do
						times++
					}
				}
				if times != 1 {
					t.Errorf("the chat has what the person wrote %d times", times)
				}
			})
		}
	}
}

// Agenity is killed at any step between the old conversation and the page of the new one. The next one begins exactly one.
func TestAgenityEndsWhileOneBeginsAnew(t *testing.T) {
	for _, kind := range bothKinds {
		for _, step := range []string{"before the old one ends", "before the page goes out", "when the page is out"} {
			t.Run(kind+" "+step, func(t *testing.T) {
				h := newAnewHouse(t)
				name := h.one(kind)
				h.gives(name, 7)
				h.works("lead", name, "Take #7, and remember the word peach.\nsay 1")
				h.r.HandedIn(name, 7, false)
				r, there := h.r, make(chan struct{})
				waits := func() { // until this Agenity is gone
					select {
					case <-there:
						return
					default:
						close(there)
					}
					until(t, "Agenity is killed", func() bool { h.mu.Lock(); defer h.mu.Unlock(); return h.gone[r] })
				}
				h.mu.Lock()
				page := h.page
				h.page = func(name string, t Ticket, back string) string {
					h.mu.Lock()
					gone := h.gone[r]
					h.mu.Unlock()
					if step == "before the old one ends" && !gone {
						waits()
					}
					return page(name, t, back)
				}
				h.onWay = func(of *Runtime, _ string, goes func() error) error {
					if of != r {
						return goes()
					}
					if step == "before the page goes out" {
						waits()
						return errors.New("it is gone")
					}
					err := goes()
					waits()
					return err
				}
				h.mu.Unlock()
				h.gives(name, 12)
				done := make(chan struct{})
				go func() { // as its own loop does: one look alone can come while the agent is not ready yet
					defer close(done)
					for {
						r.lookAtShifts(time.Now())
						select {
						case <-there:
							return
						case <-t.Context().Done():
							return
						case <-time.After(5 * time.Millisecond):
						}
					}
				}()
				until(t, "it begins anew", func() bool {
					select {
					case <-there:
						return true
					default:
						return false
					}
				})
				if step == "when the page is out" && name == "bob" {
					until(t, "its program has the page", func() bool { return len(h.with(name, "Your ticket is #12.")) == 1 })
				}
				h.killed()
				<-done
				h.next()
				h.begins(name, 12)
				h.settles(name)
				about := h.with(name, "Your ticket is #12.")
				if len(about) != 1 || strings.Contains(strings.Join(about[0], ""), "peach") {
					t.Errorf("the page stands in %d conversations: %q", len(about), h.toldIn(name))
				}
				if name == "bob" && len(about) == 1 && len(about[0]) > 2 {
					t.Errorf("it was told %q", about[0])
				}
				if d := h.wanted(name); len(d.about.Next) != 0 || len(d.before) != 1 {
					t.Errorf("there is something left: %+v, and %d before", d.about, len(d.before))
				}
				if all := h.anews(); len(all) != 1 {
					t.Errorf("the log says %+v", all)
				}
			})
		}
	}
}

// A program that cannot begin a conversation leaves nobody without a ticket: the old conversation goes on, with the page, and the log says so.
func TestAnAgentThatCannotBeginAnew(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newAnewHouse(t)
			name := h.one(kind)
			h.gives(name, 7)
			h.works("lead", name, "Take #7, and remember the word peach.\nsay 1")
			first := h.talk(name)
			h.r.HandedIn(name, 7, false)
			if name == "bob" {
				write(t, filepath.Join(h.spokenHouse.program, name, drivetest.Full), "1000")
			} else {
				write(t, filepath.Join(h.bin, name+".full"), "")
			}
			h.gives(name, 12)
			until(t, "it goes on in the old one", func() bool {
				h.r.lookAtShifts(time.Now())
				d := h.wanted(name)
				return d.state == stateRuns && d.took != nil && d.took.Anew != nil && d.took.Anew.Stays != "" && d.took.Told
			})
			h.over(name, h.reads(name))
			h.settles(name)
			if got := h.talk(name); got != first {
				t.Errorf("it is in the conversation %q, and not in %q", got, first)
			}
			talks := h.toldIn(name)
			if len(talks) != 1 || len(talks[0]) != 2 {
				t.Fatalf("it was told %q", talks)
			}
			has(t, name, talks[0][1], "Your ticket is #12.")
			all := h.anews()
			if len(all) != 1 || all[0].Data.How != ledger.Stays || all[0].Ticket != 12 {
				t.Errorf("the log says %+v", all)
			}
			d := h.wanted(name)
			if d.about.Ticket.Number != 12 || len(d.about.Next) != 0 {
				t.Errorf("its conversation is about %+v", d.about)
			}
			has(t, "the person", fmt.Sprint(h.r.Inbox()), "It could not begin anew for ticket 12: ")

			// For the next one it is tried again.
			if name == "bob" {
				write(t, filepath.Join(h.spokenHouse.program, name, drivetest.Full), "0")
			} else {
				ok(t, os.Remove(filepath.Join(h.bin, name+".full")))
			}
			h.r.HandedIn(name, 12, false)
			h.gives(name, 13)
			h.begins(name, 13)
			if got := len(h.toldIn(name)); got != 2 || h.talk(name) == first {
				t.Errorf("it has %d conversations", got)
			}
		})
	}
}

// An update from a version that knew nothing of this, with an agent in the middle of its ticket: nothing changes for that one.
func TestAnUpdateInTheMiddleOfATicket(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newAnewHouse(t)
			name := h.one(kind)
			h.gives(name, 7)
			h.works("lead", name, "Take #7.\nsay 1")
			first := h.talk(name)
			h.r.Shutdown(10 * time.Second)
			rows, err := h.store.DesiredAgents().List(t.Context())
			ok(t, err)
			for _, row := range rows {
				var all map[string]json.RawMessage
				ok(t, json.Unmarshal(row.Spec, &all))
				if all["about"] == nil {
					t.Fatalf("the row of %s says nothing of its conversation", row.Name)
				}
				delete(all, "about")
				row.Spec, err = json.Marshal(all)
				ok(t, err, h.store.DesiredAgents().Change(t.Context(), persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{row}}))
			}
			h.next()
			until(t, "it is back and told to go on", func() bool { d := h.wanted(name); return d.state == stateRuns && len(d.work.Told) > 0 })
			if name == "ann" {
				h.ends(name)
			}
			h.stays(name, first, "it is in the middle of a ticket")
			h.gives(name, 12)
			if got := h.r.GivenTo(name, Ticket{thePage, 12}); got.After != 7 {
				t.Errorf("the next one waits for %+v", got)
			}
			h.works("lead", name, "How far is #7?\nsay 1")
			h.stays(name, first, "#7 is not handed in")
			h.r.HandedIn(name, 7, false)
			h.begins(name, 12)
			if got := len(h.with(name, "#7")); got != 1 {
				t.Errorf("#7 was worked at in %d conversations", got)
			}
		})
	}
}

// For which ticket the use of an agent counts when nobody has said at what it works.
func TestForWhichTicketItsUseIs(t *testing.T) {
	one := func(n int) Ticket { return Ticket{thePage, n} }
	for what, c := range map[string]struct {
		has   []Ticket
		about about
		want  int
	}{
		"none":                             {nil, about{}, 0},
		"nobody knows its conversation":    {[]Ticket{one(8), one(9)}, about{}, 9},
		"that of its conversation":         {[]Ticket{one(8), one(9)}, about{Ticket: one(8)}, 8},
		"somebody else has that one":       {[]Ticket{one(8), one(9)}, about{Ticket: one(5)}, 9},
		"the newest waits":                 {[]Ticket{one(8), one(9)}, about{Ticket: one(8), Next: []nextOne{{Ticket: one(9)}}}, 8},
		"it talked, and its first waits":   {[]Ticket{one(9)}, about{Next: []nextOne{{Ticket: one(9)}}}, 0},
		"it begins anew for the same once": {[]Ticket{one(8)}, about{Ticket: one(8), Next: []nextOne{{Ticket: one(8)}}}, 8},
	} {
		if got := (&desired{tickets: c.has, about: c.about}).worksNowAt().Number; got != c.want {
			t.Errorf("%s: it is for #%d and not for #%d", what, got, c.want)
		}
	}
}

// What an agent uses stands at the ticket for which it was used, and once: until its old conversation has ended at that one, and then at the next.
func TestTheTokensOfTwoConversations(t *testing.T) {
	h := newAnewHouse(t)
	name := h.one("bob on OpenCode")
	id := h.info(name).AgentID
	uses := func(in int64) {
		h.r.CountModel(ModelCall{Model: register.Model{ID: "big"}, agent: id}, Spent{In: in, Cached: 0, Out: 1, USD: 1})
	}
	used := func() (all []string) {
		h.r.BookUse()
		for _, line := range h.log.has() {
			if strings.Contains(line, "tokens by bob") || strings.Contains(line, "work.anew") {
				all = append(all, line)
			}
		}
		return all
	}
	h.gives(name, 7)
	h.works("lead", name, "Take #7.\nsay 1")
	used()
	uses(100)
	h.gives(name, 12)
	uses(200) // it works at #7 still
	expect(t, "while the next one waits", used(), "#7 tokens by bob on big: build 2 300 0 2")
	h.r.HandedIn(name, 7, false)
	uses(300) // its last words about it
	h.mu.Lock()
	h.page = func(string, Ticket, string) string { uses(400); return "Your ticket is #12.\nsay 1" }
	h.mu.Unlock()
	h.begins(name, 12)
	uses(500)
	h.settles(name)
	uses(600)
	all := h.anews()
	if len(all) != 1 || all[0].Data.Calls != 4 || all[0].Data.In != 1000 || all[0].Data.Out != 4 {
		t.Errorf("in the old conversation it used %+v", all)
	}
	expect(t, "in the new one", used(), "#12 tokens by bob on big: build 2 1100 0 2", "#12 work.anew by bob", "#7 tokens by bob on big: rework 2 700 0 2")
}

// Many tickets are given at once, and one is built after the other. Whatever happens first between two of them, each call of the model stands at the
// one that the agent has then, and never at none: also when it goes right on with the next one in the conversation that it has.
func TestEachCallStandsAtATicket(t *testing.T) {
	h := newAnewHouse(t)
	name := h.one("bob on OpenCode")
	id := h.info(name).AgentID
	stands := func() string {
		h.r.CountModel(ModelCall{Model: register.Model{ID: "big"}, agent: id}, Spent{In: 1})
		h.r.BookUse()
		return strings.Join(slices.DeleteFunc(h.log.has(), func(line string) bool { return !strings.Contains(line, "tokens by bob") }), ", ")
	}
	orders := []string{ // what happens, and where a call after that stands
		"in here, anew next, proven next, work next",
		"in here, anew next, proven next, takes next",
		"in here, anew next, work next, proven next",
		"in here, anew next, takes next, proven next",
		"in here, proven next, anew next, work next",
		"in here, proven next, work next, anew next",
		"in here, work next, proven next, anew next",
		"work here, in here, anew next, proven next",
		"proven next, anew next",
		"in here, proven next, work next", // and no new conversation: it hands the next one in where it is
		"in here, work next, proven next",
		"work here, in here, proven next",
		"in here, proven next, takes next",
		"in here, takes next, proven next",
		"takes next, in next, proven next",
		"in here",
		"in here, stays next, proven next",
		"in here, proven next, stays next",
		"in here, closed here, work next",
		"in here, anew next, closed next",
	}
	for n := range len(orders) + 1 {
		h.gives(name, 2+n)
	}
	h.works("lead", name, "Take #2.\nsay 1")
	for i, order := range orders {
		n, in := 2+i, false
		for _, one := range strings.Split(order, ", ") {
			what, where, _ := strings.Cut(one, " ")
			switch what {
			case "in":
				in = true
				h.r.HandedIn(name, n, false)
			case "anew":
				h.begins(name, n+1)
				h.settles(name)
			case "proven":
				h.r.HandedIn(name, n, true)
				h.r.TicketClosed(thePage, n)
			case "closed": // a person closes it on the page, and the agent does not hear of it
				h.r.TicketClosed(thePage, n)
			case "takes": // the agent itself begins with it
				h.r.TakesUp(name, n+1)
				h.r.WorksAt(name, n+1, false)
			case "work": // the lead says that it is in work
				h.r.WorksAt(name, n+1, false)
			case "stays": // it cannot begin anew, and gets its page where it is
				h.r.mu.Lock()
				d := h.r.wantedLocked(name)
				b := d.about.Next[0]
				h.r.mu.Unlock()
				h.r.staysFor(d, b, "Your ticket is the next one.\nsay 1", "its work could not be saved")
				h.over(name, h.reads(name))
				h.settles(name)
			}
			at, does := n+1, ledger.Build
			if where == "here" {
				at, does = n, map[bool]string{true: ledger.Rework, false: ledger.Build}[in]
			}
			want := fmt.Sprintf("#%d tokens by bob on big: %s 1 1 0 0", at, does)
			if got, now := stands(), h.r.TicketNow(name); got != want || now != at {
				t.Errorf("%s: after %q of #%d the log says %q, and not %q, and it works at #%d", order, what, n, got, want, now)
			}
		}
	}
	last := 2 + len(orders)
	h.r.HandedIn(name, last, false)
	h.r.HandedIn(name, last, true)
	if got := stands(); got != "#0 tokens by bob on big: planning 1 1 0 0" {
		t.Errorf("it has no ticket any more, and the log says %q", got)
	}
}

// Claude Code writes down itself what it uses, in a file for each conversation.
func TestTheTokensOfTwoConversationsOfClaudeCode(t *testing.T) {
	h := newAnewHouse(t)
	name := h.one("ann on Claude Code")
	uses := func(call string, in int) {
		t.Helper()
		info := h.info(name)
		path := filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl")
		ok(t, os.MkdirAll(filepath.Dir(path), 0o755))
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		ok(t, err)
		_, err = fmt.Fprintf(f, `{"type":"assistant","timestamp":%q,"message":{"id":%q,"model":"claude","content":[],"usage":{"input_tokens":%d,"cache_creation_input_tokens":0,"cache_read_input_tokens":0,"output_tokens":1}}}`+"\n",
			time.Now().Add(time.Second).UTC().Format(time.RFC3339Nano), call, in)
		ok(t, err, f.Close())
	}
	h.gives(name, 7)
	h.works("lead", name, "Take #7.")
	uses("a", 100)
	h.r.HandedIn(name, 7, false)
	h.gives(name, 12)
	uses("b", 200)
	h.pages(name, 12)
	uses("c", 400)
	h.over(name, h.reads(name))
	h.settles(name)
	h.r.HandedIn(name, 12, false)
	h.r.BookUse()
	var got []string
	for _, line := range h.log.has() {
		if strings.Contains(line, "by ann") && strings.Contains(line, "tokens") {
			got = append(got, line)
		}
	}
	expect(t, "what it used", got, "#12 tokens by ann on claude: build 1 400 0 1 with work", "#7 tokens by ann on claude: build 1 100 0 1 with work", "#7 tokens by ann on claude: rework 1 200 0 1 with work")
	if t.Failed() {
		t.Logf("the log: %q, and its file is %q", h.log.has(), h.r.talkOf(h.info(name)))
	}
}

// What an agent has asked, and what it was asked, goes on in its new conversation, also over an Agenity that ends before that. The answer
// arrives there.
func TestWhatWasAskedGoesOnInANewConversation(t *testing.T) {
	for _, kind := range bothKinds {
		t.Run(kind, func(t *testing.T) {
			h := newAnewHouse(t)
			name := h.one(kind)
			h.gives(name, 8)
			h.works("lead", name, "Take #8.\nsay 1")
			all := asksOfAll(t, h.r, name)
			h.r.HandedIn(name, 8, false)
			h.gives(name, 12)
			if got := h.r.GivenTo(name, Ticket{thePage, 12}); !got.Anew && h.r.OwesPerson(name) {
				h.gives("lead", 12) // it talks with the person. So the ticket is given again when it has answered
			}
			h.r.HumanInbox(name, "It loads in one second.")
			h.change(name, func(d *desired) { d.about.Person = time.Time{} })
			h.gives(name, 12)
			delete(all, "How fast is it?")
			h.again("killed")
			until(t, "it is back", func() bool { return h.wanted(name).state == stateRuns })
			h.begins(name, 12)
			h.r.NobodyAsks()
			for words, id := range all {
				if is, _ := h.r.ForYou().One(id); !is.Open() || is.By != h.as(name).ID {
					t.Errorf("%q waits no more: %+v", words, is)
				}
			}
			h.works("operator", name, "The header is blue.\nsay 1")
			until(t, "the answer arrives", func() bool { return len(h.with(name, "The header is blue.")) > 0 })
			if got := h.with(name, "The header is blue."); len(got) != 1 || !strings.Contains(got[0][0], "#12") {
				t.Errorf("the answer arrives in %q", got)
			}
		})
	}
}

// Without a page of others there is one all the same, and none is longer than it may be.
func TestThePageOfAnAgent(t *testing.T) {
	h := newAnewHouse(t)
	name := h.one("ann on Claude Code")
	h.gives(name, 7)
	h.works("lead", name, "Take #7.")
	h.mu.Lock()
	h.page = nil
	h.mu.Unlock()
	page := h.r.pageFor(name, nextOne{Ticket: Ticket{thePage, 12}, Said: "- It is grey.\n- It is green."})
	has(t, "its page", page, "Your ticket is #12", "`agenity.ticket`", "- It is grey.\n- It is green.", "`agenity.look_back`")
	h.mu.Lock()
	h.page = func(string, Ticket, string) string { return strings.Repeat("wörd ", 5000) }
	h.mu.Unlock()
	page = h.r.pageFor(name, nextOne{Ticket: Ticket{thePage, 12}})
	if n := utf8.RuneCountInString(page); n > mostPage || n < mostPage-10 || !strings.Contains(page, "look_back") {
		t.Errorf("it has %d characters", n)
	}
}
