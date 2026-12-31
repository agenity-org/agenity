package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
)

// shiftHouse is a lead and a helper on the subscription "work", and "newest" that nobody works
// on. The clock of the hand-overs is the test's own.
type shiftHouse struct {
	*place
	r      *Runtime
	now    time.Time
	before func() // act calls it when it knows what to do, and has not done it
}

const leadNote = "Ann wants the page to load in one second. We agreed to keep the old addresses, because others link to them. #7 is with helper. Next: measure again."

func newShiftHouse(t *testing.T) *shiftHouse {
	t.Helper()
	h := &shiftHouse{place: newPlace(t), now: time.Now()}
	h.r = h.daemon()
	loop(t, h.r)
	lead := h.start(h.r, SpawnSpec{Name: "lead", Team: "crew", Role: Role(RoleMemberOrchestrator), Goal: "Make the page faster", ByPerson: true, ClaudeTokenID: "work"})
	h.r.mu.Lock()
	d := h.r.desired[lead.AgentID]
	d.plan = &Plan{Goal: "Make the page faster", State: PlanApproved, How: "One writes, I look.", Together: 1, Agents: []PlannedAgent{{Program: "claude-code", Does: "writes code"}}, At: h.now}
	_ = h.r.saveLocked(d)
	h.r.mu.Unlock()
	info, _, err := h.r.SpawnFor(Caller{ID: lead.AgentID, Name: "lead"}, SpawnSpec{Name: "helper", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker, Cwd: h.folder, ClaudeTokenID: "work"})
	if err != nil {
		t.Fatal(err)
	}
	until(t, "the helper is ready", func() bool { return len(h.lines("starts", "helper", "|")) == 1 && !h.starting("helper") })
	h.r.mu.Lock()
	h.r.desired[info.AgentID].tickets = []Ticket{{Repo: "https://git.example.org/ann/page", Number: 7}}
	_ = h.r.saveLocked(h.r.desired[info.AgentID])
	h.r.mu.Unlock()
	return h
}

// starting says whether nothing can be typed into an agent yet.
func (h *shiftHouse) starting(name string) bool {
	s, _ := h.r.Get(name)
	if s == nil {
		return true
	}
	_, starting := answering.Load(s)
	return starting
}

// uses notes how full the subscription of an agent is, as its status line does.
func (h *shiftHouse) uses(name string, five float64, left time.Duration) {
	h.t.Helper()
	h.r.mu.Lock()
	d := h.r.wantedLocked(name)
	id, home, start := d.id, d.home, d.start
	h.r.mu.Unlock()
	link := filepath.Join(agentHome(home, h.state), ".agenity", id+useEnds)
	_ = os.MkdirAll(filepath.Dir(link), 0o755)
	_ = os.Remove(link)
	if err := os.Symlink(fmt.Sprintf("%s/%d,%g,%d,,", start, h.now.Unix(), five, h.now.Add(left).Unix()), link); err != nil {
		h.t.Fatal(err)
	}
}

// aLook passes between two looks where a test waits for something. It is short, because agents
// start in the time of the computer: else hours pass before one of them runs.
const aLook = 150 * time.Millisecond

// look lets some time pass, in which all agents work, and lets Agenity look at the shifts.
func (h *shiftHouse) look(later time.Duration) {
	h.now = h.now.Add(later)
	was := map[*sessionActivity]time.Time{}
	h.r.mu.Lock()
	for _, act := range h.r.activity {
		act.mu.Lock()
		was[act], act.last = act.last, h.now
		act.mu.Unlock()
	}
	h.r.mu.Unlock()
	h.r.lookAtShifts(h.now)
	for act, last := range was { // whoever starts agents waits until they are quiet
		act.mu.Lock()
		if act.last.Equal(h.now) {
			act.last = last
		}
		act.mu.Unlock()
	}
}

func (h *shiftHouse) caller(name string) Caller {
	h.t.Helper()
	is, known := h.r.Standing(name)
	if !known {
		h.t.Fatalf("there is no %s", name)
	}
	return Caller{ID: is.id, Name: name}
}

// one is what the table says about an agent.
func (h *shiftHouse) one(name string) desired {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	if d := h.r.wantedLocked(name); d != nil {
		return *d
	}
	return desired{}
}

// leads are the agents that lead, by the table: with a plan, and not one that only answers.
func (h *shiftHouse) leads() (all []string) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	for _, d := range h.r.desired {
		if d.plan != nil || Leads(d.spec.Role) {
			all = append(all, d.spec.Name)
		}
	}
	return all
}

// act does what the agents do that were asked something, one thing at a time, and says what.
func (h *shiftHouse) act() string {
	h.r.mu.Lock()
	var hands, takes Caller
	note := ""
	for _, d := range h.r.desired {
		if d.state != stateRuns || h.r.sessions[h.r.byName[d.spec.Name]] == nil {
			continue
		}
		if d.shift != nil && d.shift.Note == "" && d.shift.in != "" {
			hands, note = Caller{ID: d.id, Name: d.spec.Name}, "Go on in page.go, the test is red. The cache did not help."
			if d.plan != nil {
				note = leadNote
			}
		} else if d.took != nil && d.took.From != "" {
			takes = Caller{ID: d.id, Name: d.spec.Name}
		}
	}
	h.r.mu.Unlock()
	if h.before != nil {
		h.before()
	}
	switch {
	case hands.ID != "":
		if err := h.r.HandOver(hands, note); err != nil {
			h.t.Fatal(err)
		}
		return hands.Name + " hands over"
	case takes.ID != "" && !h.starting(takes.Name):
		if _, err := h.r.TakeOver(takes); errors.Is(err, ErrBusy) {
			return "" // the lead is starting itself: it tries again, as it is told
		} else if err != nil {
			h.t.Fatal(err)
		}
		return takes.Name + " takes over"
	}
	return ""
}

// shift lets everybody work until the lead and the helper are on another subscription.
func (h *shiftHouse) shift(to string) {
	h.t.Helper()
	until(h.t, "both go on with "+to, func() bool {
		h.look(aLook)
		h.act()
		if all := h.leads(); len(all) != 1 || all[0] != "lead" {
			h.t.Fatalf("those who lead: %v", all)
		}
		lead, helper := h.one("lead"), h.one("helper")
		return lead.spec.ClaudeAccount == to && helper.spec.ClaudeAccount == to && lead.state == stateRuns && helper.state == stateRuns &&
			!h.starting("lead") && !h.starting("helper")
	})
}

func (h *shiftHouse) said(part string) (n int) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	for _, e := range h.r.humanInbox {
		if strings.Contains(e.Body, part) {
			n++
		}
	}
	return n
}

func hears(t *testing.T, h *shiftHouse, name, part string) {
	t.Helper()
	until(t, fmt.Sprintf("%s hears %q", name, part), func() bool {
		return slices.ContainsFunc(h.heard(name), func(line string) bool { return strings.Contains(line, part) })
	})
}

// Everything of a shift, twice: from the first subscription to the second and back.
func TestTheAgentsOfOneSubscriptionHandOverToThoseOfTheNext(t *testing.T) {
	h := newShiftHouse(t)
	lead, helper := h.one("lead"), h.one("helper")
	h.uses("helper", 80, 2*time.Hour)
	h.look(time.Second)
	if h.one("lead").shift != nil || h.one("helper").shift != nil {
		t.Fatal("somebody hands over at 80 per cent")
	}

	h.uses("helper", 93, 2*time.Hour)
	h.look(time.Second)
	hears(t, h, "helper", "nearly used up")
	h.look(20 * time.Second)
	if len(h.heard("lead")) != 0 {
		t.Error("the lead is asked before its helper has handed over")
	}
	if got := h.act(); got != "helper hands over" {
		t.Fatalf("first %s", got)
	}
	h.look(20 * time.Second) // the helper is replaced
	until(t, "the next helper is there", func() bool { return h.one("helper").state == stateRuns && !h.starting("helper") })
	now := h.one("helper")
	if now.id == helper.id || now.spec.ClaudeAccount != "newest" || now.spec.Cwd != helper.spec.Cwd || now.home != helper.home || now.volume == "" ||
		!slices.Equal(now.tickets, helper.tickets) || now.spec.startedBy != lead.id || now.conversation == helper.conversation {
		t.Errorf("the next helper: %+v", now)
	}
	hears(t, h, "helper", "Begin with it now")
	if text := h.r.asItIs(SpawnSpec{Name: "helper", AgentSlug: "claude-code"}).tookOver; !strings.Contains(text, "#7") || !strings.Contains(text, "The cache did not help") {
		t.Errorf("its briefing: %s", text)
	}

	h.look(20 * time.Second)
	hears(t, h, "lead", "An agent on another one becomes the lead")
	h.act()
	h.look(20 * time.Second)
	until(t, "the next lead is there", func() bool { return h.one("lead-next").state == stateRuns && !h.starting("lead-next") })
	hears(t, h, "lead-next", "You take over the lead")
	if is, _ := h.r.Standing("lead-next"); is.Takes != "lead" || is.Leads() {
		t.Errorf("before it leads: %+v", is)
	}
	if _, _, err := h.r.SpawnFor(h.caller("lead-next"), SpawnSpec{Name: "x", AgentSlug: "claude-code"}); !errors.Is(err, ErrPlan) {
		t.Errorf("it starts others before it leads: %v", err)
	}
	next := h.caller("lead-next")
	say, err := h.r.TakeOver(next)
	if err != nil || !strings.Contains(say, "You are the lead now") {
		t.Fatalf("%s, %v", say, err)
	}
	if _, err := h.r.TakeOver(next); err == nil {
		t.Error("it takes over twice")
	}
	first := h.one("lead")
	if first.id != next.ID || first.plan == nil || first.plan.Term != 1 || first.plan.How != lead.plan.How || !Leads(first.spec.Role) || first.spec.ClaudeAccount != "newest" {
		t.Errorf("the next lead: %+v", first)
	}
	if got := h.one("helper").spec.startedBy; got != next.ID {
		t.Error("the helper is not the next lead's")
	}
	is, _ := h.r.Standing("lead-before")
	if is.Led != "lead" || is.Leads() || len(is.Teams) != 0 {
		t.Errorf("the one before: %+v", is)
	}
	if _, _, err := h.r.SpawnFor(Caller{ID: lead.id, Name: "lead"}, SpawnSpec{Name: "x", AgentSlug: "claude-code"}); !errors.Is(err, ErrPlan) {
		t.Errorf("the lead of before starts others: %v", err)
	}
	if _, err := h.r.ProposePlan(Caller{ID: lead.id, Name: "lead"}, Plan{}); err == nil {
		t.Error("the lead of before proposes a plan")
	}
	if got := h.r.NameNow(lead.id); got != "lead" {
		t.Errorf("what it said is by %q", got)
	}
	if n := h.said("A new lead goes on with this"); n != 1 {
		t.Errorf("the person is told %d times", n)
	}
	h.look(answersFor + time.Minute)
	if got := running(h.r); !slices.Equal(got, []string{"helper", "lead"}) {
		t.Errorf("there are %v", got)
	}

	// Back, once the first one is fresh again.
	h.now = h.now.Add(2 * time.Hour)
	h.uses("lead", 94, 3*time.Hour)
	h.look(time.Second)
	if h.one("lead").shift != nil || h.one("helper").shift != nil {
		t.Error("the last hand-overs were short, and this one does not begin later")
	}
	h.uses("lead", 98.5, 3*time.Hour)
	h.shift("work")
	if got := h.r.NameNow(next.ID); got != "lead" {
		t.Errorf("what the second one said is by %q", got)
	}
	back := h.one("lead")
	if back.plan.Term != 2 || back.home != lead.home || back.id == lead.id || len(back.before) != 2 {
		t.Errorf("the third lead: number %d, home %s, before it %d", back.plan.Term, back.home, len(back.before))
	}
	h.look(answersFor + time.Minute)
	if got := running(h.r); !slices.Equal(got, []string{"helper", "lead"}) {
		t.Errorf("there are %v", got)
	}
	if h.r.mu.Lock(); len(h.r.shifts.Took) == 0 {
		t.Error("how long it took is not measured")
	}
	h.r.mu.Unlock()
}

// The daemon is killed after each step of a hand-over. The next one goes on from there: there is
// one lead at any time, and in the end both work on the other subscription.
func TestAHandOverGoesOnAfterARestart(t *testing.T) {
	for after := 1; ; after++ {
		done := false
		t.Run(fmt.Sprint("killed after step ", after), func(t *testing.T) {
			h := newShiftHouse(t)
			h.uses("helper", 95, 3*time.Hour)
			h.uses("lead", 95, 3*time.Hour)
			var steps []string
			for range 500 { // every look and every act that did something is a step
				was := fmt.Sprint(h.table())
				h.look(aLook)
				if fmt.Sprint(h.table()) != was {
					steps = append(steps, "Agenity looked")
				}
				if len(steps) == after {
					break
				}
				if did := h.act(); did != "" {
					steps = append(steps, did)
				}
				if len(steps) == after {
					break
				}
				time.Sleep(10 * time.Millisecond)
			}
			done = len(steps) < after
			t.Logf("the last step was: %v", steps[len(steps)-1])

			h.killed(h.r)
			h.r = h.daemon()
			loop(t, h.r)
			if all := h.leads(); len(all) != 1 || all[0] != "lead" {
				t.Fatalf("after the restart those who lead: %v", all)
			}
			h.shift("newest")
			h.look(answersFor + time.Minute)
			if got := running(h.r); !slices.Equal(got, []string{"helper", "lead"}) {
				t.Errorf("there are %v", got)
			}
			if lead := h.one("lead"); lead.plan.Term != 1 || h.one("helper").spec.startedBy != lead.id {
				t.Errorf("the lead has the number %d, and the helper is of %s", lead.plan.Term, h.one("helper").spec.startedBy)
			}
		})
		if done || t.Failed() {
			return
		}
	}
}

// table is what is saved of the hand-overs.
func (h *shiftHouse) table() (all []string) {
	rows, err := h.store.DesiredAgents().List(context.Background())
	if err != nil {
		h.t.Fatal(err)
	}
	for _, row := range rows {
		if d, err := desiredOf(row); err == nil {
			shift, _ := json.Marshal(d.shift)
			took, _ := json.Marshal(d.took)
			all = append(all, d.id+" "+d.spec.Name+string(shift)+string(took)+d.led)
		}
	}
	slices.Sort(all)
	return all
}

// The next lead cannot start on one subscription. Then it is tried on another one, and when
// there is none, the lead stays and the person hears it.
func TestTheNextLeadCannotStart(t *testing.T) {
	h := newShiftHouse(t)
	signedIn(t, h.state, "another")
	write(t, filepath.Join(h.bin, "lead-next.ends"), "a fault")
	h.uses("lead", 97, 3*time.Hour)
	tried := map[string]bool{}
	until(t, "it is tried on both", func() bool {
		h.look(aLook)
		h.act2("lead-next")
		if d := h.one("lead-next"); d.id != "" {
			tried[d.spec.ClaudeAccount] = true
		}
		return h.one("lead").rests != nil
	})
	if !tried["another"] || !tried["newest"] || tried["work"] {
		t.Errorf("tried: %v", tried)
	}
	if h.leads()[0] != "lead" || h.one("lead").spec.ClaudeAccount != "work" || h.one("lead-next").id != "" {
		t.Error("the lead did not stay")
	}
	if n := h.said("Your agents on it pause"); n != 1 {
		t.Errorf("the person hears it %d times", n)
	}
	if err := os.Remove(filepath.Join(h.bin, "lead-next.ends")); err != nil {
		t.Fatal(err)
	}
	h.now = h.now.Add(triedAgain)
	until(t, "the lead goes on", func() bool {
		h.look(aLook)
		h.act()
		d := h.one("lead")
		return d.spec.ClaudeAccount != "work" && d.state == stateRuns
	})
	if got := h.leads(); !slices.Equal(got, []string{"lead"}) {
		t.Errorf("those who lead: %v", got)
	}
}

// A helper that is gone from its subscription starts elsewhere when that one asks for a sign-in.
func TestTheNextHelperGoesWhereSomebodyIsSignedIn(t *testing.T) {
	h := newShiftHouse(t)
	signedIn(t, h.state, "ended")
	signedOut(t, h.state, "ended") // nobody noticed yet
	write(t, filepath.Join(h.state, accountsFolder, "ended", ".claude", signInFileName), "")
	h.uses("lead", 97, 3*time.Hour)
	h.shift("newest")
}

// No subscription has room. The agents pause, the person is told once, and they go on by
// themselves.
func TestTheAgentsPauseWhenAllIsUsedUp(t *testing.T) {
	for _, off := range []bool{false, true} {
		t.Run(fmt.Sprint("turned off ", off), func(t *testing.T) {
			h := newShiftHouse(t)
			if off {
				if err := h.r.HandsOver(false); err != nil {
					t.Fatal(err)
				}
			} else {
				h.r.mu.Lock()
				h.r.shifts.meterOf("newest").Five.add(h.now, 96, h.now.Add(4*time.Hour), 1, usualShiftRules.Look)
				h.r.mu.Unlock()
			}
			h.uses("lead", 97, 2*time.Hour)
			for range 5 {
				h.look(time.Second)
			}
			hears(t, h, "lead", "You are told when the subscription is fresh again")
			hears(t, h, "helper", "You are told when the subscription is fresh again")
			fresh := h.one("lead").rests
			if fresh == nil || h.said("pause, and go on by themselves "+timeFor(*fresh)) != 1 || h.said("[shift]") != 1 {
				t.Errorf("they pause until %v, and the person hears %d lines", fresh, h.said("[shift]"))
			}
			if _, _, err := h.r.SpawnFor(h.caller("lead"), SpawnSpec{Name: "more", AgentSlug: "claude-code"}); err == nil {
				t.Error("the lead starts another one")
			}
			h.look(2 * time.Hour)
			hears(t, h, "lead", goOnText)
			hears(t, h, "helper", goOnText)
			if h.one("lead").rests != nil || h.one("lead").spec.ClaudeAccount != "work" || len(h.heard("lead")) != 2 {
				t.Errorf("it heard %q", h.heard("lead"))
			}
		})
	}
}

// The limit comes before anybody could write a note. The next ones go on from the tickets and
// the commits, and hear what had no answer.
func TestALimitThatCameTooEarly(t *testing.T) {
	h := newShiftHouse(t)
	d := NewA2ADeliverer(h.r)
	d.SetTaskStore(h.store.Tasks(), "daemon")
	h.r.OnSent(d.SentSince)
	answered := time.Now()
	time.Sleep(10 * time.Millisecond)
	task, err := d.Deliver(context.Background(), a2a.Message{ContextID: "lead", From: "operator", Parts: []a2a.Part{{Kind: "text", Text: "And what does it cost?"}}})
	if err != nil {
		t.Fatal(err)
	}
	stamp := func(at time.Time) string { return at.UTC().Format(time.RFC3339Nano) }
	for _, name := range []string{"lead", "helper"} {
		_, info := h.r.Get(name)
		write(t, filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"),
			fmt.Sprintf(realAnswer, stamp(answered))+"\n"+fmt.Sprintf(limited, stamp(answered.Add(50*time.Millisecond)), h.now.Add(3*time.Hour).Unix())+"\n")
	}
	var say string
	until(t, "the next lead takes over", func() bool {
		h.look(aLook)
		if d := h.one("lead-next"); d.id == "" || h.starting("lead-next") {
			return false
		}
		say, err = h.r.TakeOver(h.caller("lead-next"))
		return err == nil
	})
	if !strings.Contains(say, task.ID+" (from operator)") {
		t.Errorf("it hears: %s", say)
	}
	hears(t, h, "helper", beginText)
	if len(h.heard("helper")) != 1 { // the first one was asked nothing
		t.Errorf("the helpers heard %q", h.heard("helper"))
	}
	if text := h.one("helper").took.Text; !strings.Contains(text, noNote) {
		t.Errorf("the next helper reads: %s", text)
	}
}

// What the person writes while the lead changes gets to somebody who answers it.
func TestAMessageDuringTheSwitch(t *testing.T) {
	h := newShiftHouse(t)
	d := NewA2ADeliverer(h.r)
	d.SetTaskStore(h.store.Tasks(), "daemon")
	h.r.OnSent(d.SentSince)
	send := func(text string) string {
		t.Helper()
		task, err := d.Deliver(context.Background(), a2a.Message{ContextID: "lead", From: "operator", Parts: []a2a.Part{{Kind: "text", Text: text}}})
		if err != nil {
			t.Fatal(err)
		}
		return task.ID
	}
	long := send("long before")
	time.Sleep(5 * time.Millisecond)
	h.now = time.Now()
	h.uses("lead", 97, 3*time.Hour)
	h.look(0)
	time.Sleep(5 * time.Millisecond)
	until(t, "the next lead is there", func() bool { h.look(aLook); h.act2("lead-next"); return !h.starting("lead-next") })
	during := send("during it")
	hears(t, h, "lead", during)
	say, err := h.r.TakeOver(h.caller("lead-next"))
	if err != nil || !strings.Contains(say, during) || strings.Contains(say, long) {
		t.Errorf("it hears %s, %v", say, err)
	}
	after := send("after it")
	hears(t, h, "lead-next", after) // that is the name with which its program began
	if slices.ContainsFunc(h.heard("lead"), func(line string) bool { return strings.Contains(line, after) }) {
		t.Error("the lead of before gets it")
	}
}

// act2 is act, but the one called name does not take over.
func (h *shiftHouse) act2(name string) {
	if h.one(name).id == "" {
		h.act()
	}
}

// Two want it at the same time, and it happens once.
func TestTwoHandOversAtOnce(t *testing.T) {
	h := newShiftHouse(t)
	if n, err := h.r.HandOverNow("work"); n != 2 || err != nil {
		t.Fatalf("%d begin, %v", n, err)
	}
	if n, err := h.r.HandOverNow("work"); n != 0 || err == nil || !strings.Contains(err.Error(), "already") {
		t.Errorf("once more: %d begin, %v", n, err)
	}
	if _, err := h.r.HandOverNow("newest"); err == nil {
		t.Error("a subscription that nobody works on hands over")
	}
	until(t, "the next lead is there", func() bool { h.look(aLook); h.act2("lead-next"); return !h.starting("lead-next") })
	next := h.caller("lead-next")
	var all sync.WaitGroup
	var took sync.Map
	for i := range 8 {
		all.Go(func() {
			if i%2 == 0 {
				h.r.lookAtShifts(h.now)
			} else if _, err := h.r.TakeOver(next); err == nil {
				took.Store(i, true)
			}
		})
	}
	all.Wait()
	n := 0
	took.Range(func(any, any) bool { n++; return true })
	if n != 1 || h.one("lead").plan.Term != 1 || !slices.Equal(h.leads(), []string{"lead"}) {
		t.Errorf("%d took over, the number is %d, and %v lead", n, h.one("lead").plan.Term, h.leads())
	}
}

// The step cannot be saved. Then nothing of it is so, and it can be done again.
func TestTheSwitchIsSavedOrNot(t *testing.T) {
	h := newShiftHouse(t)
	h.uses("lead", 97, 3*time.Hour)
	until(t, "the next lead is there", func() bool { h.look(aLook); h.act2("lead-next"); return !h.starting("lead-next") })
	old, next := h.one("lead"), h.caller("lead-next")
	h.r.mu.Lock()
	repo := h.r.desiredRepo
	h.r.desiredRepo = full{repo}
	h.r.mu.Unlock()
	if _, err := h.r.TakeOver(next); !errors.Is(err, ErrNotSaved) {
		t.Fatalf("it took over: %v", err)
	}
	if now := h.one("lead"); now.id != old.id || now.plan != old.plan || now.shift != old.shift || h.one("lead-next").id != next.ID || h.one("helper").spec.startedBy != old.id {
		t.Errorf("the lead is %+v", now)
	}
	if is, _ := h.r.Standing("lead"); !is.Leads() || is.Team != "crew" {
		t.Errorf("it is %+v", is)
	}
	h.r.mu.Lock()
	h.r.desiredRepo = repo
	h.r.mu.Unlock()
	if _, err := h.r.TakeOver(next); err != nil || h.one("lead").id != next.ID {
		t.Errorf("not the second time: %v", err)
	}
}

// Somebody stops the lead while the next one reads. Then there is nothing to take over.
func TestTheLeadIsStoppedMeanwhile(t *testing.T) {
	h := newShiftHouse(t)
	h.uses("lead", 97, 3*time.Hour)
	until(t, "the next lead is there", func() bool { h.look(aLook); h.act2("lead-next"); return !h.starting("lead-next") })
	next := h.caller("lead-next")
	if err := h.r.Stop("lead"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.r.TakeOver(next); err == nil {
		t.Error("it leads all the same")
	}
	h.look(time.Second)
	if got := running(h.r); !slices.Equal(got, []string{"helper"}) {
		t.Errorf("there are %v", got)
	}
}

// A helper whose piece is done ends its turn without a note. The next one is told nothing, and
// waits as that one did.
func TestAHelperThatIsDone(t *testing.T) {
	h := newShiftHouse(t)
	h.uses("helper", 97, 3*time.Hour)
	h.look(time.Second)
	hears(t, h, "helper", "nearly used up")
	h.now = h.now.Add(2 * time.Minute) // in which it prints nothing
	h.r.lookAtShifts(h.now)
	until(t, "the next helper is there", func() bool { return h.one("helper").spec.ClaudeAccount == "newest" && !h.starting("helper") })
	if got := h.heard("helper"); len(got) != 1 {
		t.Errorf("they heard %q", got)
	}
}

// How much the next lead reads, against the conversation of the one before.
func TestTheNextLeadReadsLittle(t *testing.T) {
	h := newShiftHouse(t)
	_, info := h.r.Get("lead")
	var talk strings.Builder
	for i := range 400 { // some hours of a lead
		said := fmt.Sprintf("Step %d. ", i) + strings.Repeat("The page asks for its pictures one after the other, so I looked at the cache of the server. ", 8)
		if i == 123 {
			said += "The old addresses stay, because the shop of Bert links to them."
		}
		line, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "text", "text": said}}}})
		result, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "content": strings.Repeat("x", 1200)}}}})
		talk.Write(append(line, '\n'))
		talk.Write(append(result, '\n'))
	}
	write(t, filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"), talk.String())
	h.uses("lead", 97, 3*time.Hour)
	until(t, "the next lead is there", func() bool { h.look(aLook); h.act2("lead-next"); return !h.starting("lead-next") })
	text := h.r.asItIs(SpawnSpec{Name: "lead-next", AgentSlug: "claude-code"})
	reads := len([]rune(text.tookOver)) + len([]rune(leadsText(text.Goal, text.asksFirst)))
	most := reads - len([]rune(leadNote)) + mostNote
	t.Logf("the next lead reads %d characters for the hand-over, %d with the longest note; the conversation of the one before has %d", reads, most, talk.Len())
	if most > 12000 || most*50 > talk.Len() {
		t.Errorf("it reads up to %d characters", most)
	}
	found, err := h.r.LookBack(h.caller("lead-next"), "old addresses Bert")
	if err != nil || len(found) != 1 || !strings.Contains(found[0], "shop of Bert") || len(found[0]) > excerptIsAtMost+40 {
		t.Errorf("found %q, %v", found, err)
	}
	if found, _ := h.r.LookBack(h.caller("lead-next"), "pictures"); len(found) != mostExcerpts || !strings.Contains(found[0], "Step 399") {
		t.Errorf("found %d parts, the first one is %q", len(found), found[0])
	}
	if found, _ := h.r.LookBack(h.caller("helper"), "pictures"); len(found) != 0 {
		t.Error("a helper looks into a conversation that is not of its work")
	}
	if err := h.r.HandOver(h.caller("helper"), "x"); err == nil {
		t.Error("a helper that nobody asked hands over")
	}
}

// Nobody hands a password on: not in the note, not in a plan, not by looking back into what the one before said.
func TestNoSecretIsHandedOver(t *testing.T) {
	h := newShiftHouse(t)
	h.uses("helper", 93, 2*time.Hour)
	h.look(time.Second)
	hears(t, h, "helper", "nearly used up")
	for _, note := range []string{"Done: the page. The password of the shop is Tulip-Garden-4711xy.", "Next: the import.\nPassword: sunflower"} {
		if err := h.r.HandOver(h.caller("helper"), note); err == nil || !strings.Contains(err.Error(), "looks like a password or a key") || !strings.Contains(err.Error(), "Keys of this installation") {
			t.Errorf("%q: %v", note, err)
		}
	}
	if err := h.r.HandOver(h.caller("helper"), "Done: the page for a new password. Next: the import, its key is in the vault as SHOP_KEY."); err != nil {
		t.Errorf("a note without one: %v", err)
	}

	is := h.one("lead")
	h.r.mu.Lock()
	is.plan.How = "First the page.\nThe password of the till is sunflower.\nThen the import."
	is.plan.Goal = "A shop for bread.\nThe password of the bank is marigold.\nIt opens in May."
	stands := h.r.leadStands(&is)
	h.r.mu.Unlock()
	if strings.Contains(stands, "sunflower") || !strings.Contains(stands, "Then the import.") {
		t.Errorf("the plan goes on as %s", stands)
	}
	if text := inQuotes("It works.\nPassword: sunflower\nGo on."); strings.Contains(text, "sunflower") || strings.Count(text, "\n> ") != 2 || !strings.Contains(text, "Go on.") {
		t.Errorf("in quotes: %q", text)
	}

	_, info := h.r.Get("lead")
	line, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"content": []any{map[string]any{"type": "text", "text": "The person said it.\nThe password of the shop is Tulip-Garden-4711xy.\nThe shop opens at nine."}}}})
	write(t, filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"), string(line)+"\n")
	h.uses("lead", 97, 3*time.Hour)
	until(t, "the next lead is there", func() bool { h.look(aLook); h.act2("lead-next"); return !h.starting("lead-next") })
	if first, next := h.r.asItIs(SpawnSpec{Name: "lead", AgentSlug: "claude-code"}).Goal, h.r.asItIs(SpawnSpec{Name: "lead-next", AgentSlug: "claude-code"}); !strings.Contains(first, "marigold") ||
		strings.Contains(next.Goal+next.tookOver, "marigold") || !strings.Contains(next.Goal, "It opens in May.") {
		t.Errorf("the first one leads to %q, and the next one to %q", first, next.Goal)
	}
	for words, want := range map[string]int{"password shop": 1, "opens nine": 1} {
		if found, err := h.r.LookBack(h.caller("lead-next"), words); err != nil || len(found) != want || strings.Contains(strings.Join(found, ""), "Tulip") {
			t.Errorf("%s: %q, %v", words, found, err)
		}
	}
}

// ─── the note of the status line ─────────────────────────────────

func TestTheStatusLineNotesTheLimitsAndNothingElse(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "with a space")
	note := useNote{dir, "7.use", "0190-start"}
	run := func(theirs, in string) (shows, noted string) {
		t.Helper()
		_ = os.Remove(filepath.Join(dir, "7.use"))
		cmd := exec.Command("sh", "-c", note.command(theirs))
		cmd.Stdin = strings.NewReader(in)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		noted, _ = os.Readlink(filepath.Join(dir, "7.use"))
		return string(out), noted
	}
	const both = `{"cwd":"/x/five_hour","model":{"id":"m"},
	"rate_limits": {"five_hour": {"used_percentage": 23.5, "resets_at": 1738425600}, "seven_day": {"resets_at": 1738857600, "used_percentage": 41}}}`
	now := time.Now()
	if shows, got := run("", both); shows != "" || !strings.HasPrefix(got, "0190-start/") {
		t.Errorf("it shows %q and notes %q", shows, got)
	} else if at, five, week, resets, ok := readUse(filepath.Base(got), now); !ok || now.Sub(at).Abs() > time.Minute || five.Used != 23.5 || week.Used != 41 ||
		resets[0].Unix() != 1738425600 || resets[1].Unix() != 1738857600 {
		t.Errorf("%q is read as %v, %v, %v", got, five, week, resets)
	}
	if _, got := run("", `{"rate_limits":{"seven_day":{"used_percentage":100,"resets_at":1738857600}}}`); !strings.HasSuffix(got, ",,,100,1738857600,") {
		t.Errorf("only the week: %q", got)
	}
	if _, got := run("", `{"cost":{"total_cost_usd":1.25}}`); !strings.HasSuffix(got, ",,,,,1.25") {
		t.Errorf("only what it was worth: %q", got)
	}
	for _, in := range []string{`{"model":{"id":"m"}}`, "", `{"rate_limits":{"five_hour":{"used_percentage":"$(touch x)","resets_at":";"}}}`} {
		if _, got := run("", in); got != "" {
			t.Errorf("%s: it notes %q", in, got)
		}
	}
	// The person's own one gets all of it and shows what it always did.
	if shows, got := run(`cat; printf ' it'"'"'s mine'`, both); shows != both+" it's mine" || got == "" {
		t.Errorf("it shows %q and notes %q", shows, got)
	}
}

func TestAPersonsStatusLineStays(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	repo := t.TempDir()
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	spec := SpawnSpec{Name: "a", AgentSlug: "claude-code", Cwd: repo, folder: folder{at: repo, real: repo}, use: useNote{"/d", "7.use", "s"}}
	personal := filepath.Join(home, ".claude")
	line := func(given map[string]any) map[string]any { return r.statusLine(spec, given, personal) }
	if got := line(nil); got["type"] != "command" || strings.Contains(got["command"].(string), "sh -c") {
		t.Errorf("without one: %v", got)
	}
	set := func(file, command string) {
		write(t, file, fmt.Sprintf(`{"statusLine":{"type":"command","command":%q,"padding":2}}`, command))
	}
	set(filepath.Join(personal, "settings.json"), "mine")
	if got := line(nil); !strings.HasSuffix(got["command"].(string), "sh -c 'mine'") || got["padding"] != 2.0 {
		t.Errorf("the person's: %v", got)
	}
	set(filepath.Join(repo, ".claude", "settings.json"), "ours")
	set(filepath.Join(repo, ".claude", "settings.local.json"), "local")
	if got := line(nil); !strings.HasSuffix(got["command"].(string), "sh -c 'local'") {
		t.Errorf("that of the folder: %v", got)
	}
	if got := line(map[string]any{"statusLine": map[string]any{"command": "given"}}); !strings.HasSuffix(got["command"].(string), "sh -c 'given'") {
		t.Errorf("that of the start: %v", got)
	}
}

// What a subscription is for, and how much room it has, decides where a new agent of a lead
// starts.
func TestWhereANewAgentStarts(t *testing.T) {
	h := newShiftHouse(t)
	pick := func(spec SpawnSpec) string {
		t.Helper()
		spec.AgentSlug = "claude-code"
		if err := h.r.chooseAccount(&spec); err != nil {
			return err.Error()
		}
		return spec.account
	}
	helper := SpawnSpec{startedBy: "somebody"}
	if got := pick(helper); got != "newest" {
		t.Errorf("both are empty, and it starts on %s", got)
	}
	h.r.mu.Lock()
	h.r.shifts.meterOf("newest").Five.add(h.now, 50, h.now.Add(4*time.Hour), 1, usualShiftRules.Look)
	h.r.mu.Unlock()
	if got := pick(helper); got != "work" {
		t.Errorf("the newest one is half full, and it starts on %s", got)
	}
	if err := h.r.UseFor("work", ForLeads); err != nil {
		t.Fatal(err)
	}
	if got := pick(helper); got != "newest" {
		t.Errorf("work is for leads, and a helper starts on %s", got)
	}
	if got := pick(SpawnSpec{Goal: "x"}); got != "work" {
		t.Errorf("work is for leads, and a lead starts on %s", got)
	}
	if err := h.r.UseFor("newest", ForLeads); err != nil {
		t.Fatal(err)
	}
	if got := pick(helper); !strings.Contains(got, "meant for this work") {
		t.Errorf("nothing is for helpers, and one starts on %s", got)
	}
	if got := pick(SpawnSpec{}); got != "work" { // a person starts it
		t.Errorf("a person starts one on %s", got)
	}
	if err := h.r.UseFor("work", "x"); err == nil {
		t.Error("a subscription is for anything")
	}
	if err := h.r.UseFor("nobody", ForAll); !errors.Is(err, ErrNoSuchAccount) {
		t.Errorf("%v", err)
	}
	// It is known after a restart too.
	if b, err := readShiftBook(h.state); err != nil || b.Use["work"] != ForLeads {
		t.Errorf("%+v, %v", b, err)
	}
}

// picks is the subscription on which spec would start now, or why on none.
func (h *shiftHouse) picks(spec SpawnSpec) string {
	h.t.Helper()
	spec.AgentSlug = "claude-code"
	if err := h.r.chooseAccount(&spec); err != nil {
		return err.Error()
	}
	return spec.account
}

func (h *shiftHouse) useFor(account, use string) {
	h.t.Helper()
	if err := h.r.UseFor(account, use); err != nil {
		h.t.Fatal(err)
	}
}

// isFull notes how full a subscription is, whoever works on it.
func (h *shiftHouse) isFull(account string, five float64) {
	h.now = h.now.Add(time.Second)
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	h.r.shifts.meterOf(account).Five.add(h.now, five, h.now.Add(4*time.Hour), 1, usualShiftRules.Look)
}

// A helper starts on the subscription of the one that starts it, as long as that one has room
// and is for helpers.
func TestAHelperStartsWhereItsStarterIs(t *testing.T) {
	h := newShiftHouse(t)
	lead := h.one("lead").id
	h.r.mu.Lock()
	h.r.desired["other"] = &desired{id: "other", spec: SpawnSpec{Name: "other", AgentSlug: "codex", startedBy: lead}}
	h.r.mu.Unlock()
	t.Cleanup(func() {
		h.r.mu.Lock()
		defer h.r.mu.Unlock()
		delete(h.r.desired, "other")
	})
	of := map[string]SpawnSpec{"the lead": {startedBy: lead}, "an agent of another program": {startedBy: "other", further: []string{lead}}}
	all := func(want string) {
		t.Helper()
		for who, spec := range of {
			if got := h.picks(spec); got != want {
				t.Errorf("the helper of %s starts on %s, not on %s", who, got, want)
			}
		}
	}
	all("work")
	h.isFull("work", 60)
	all("work")
	h.useFor("work", ForLeads)
	all("newest")
	h.useFor("work", ForAll)
	h.isFull("work", 99)
	all("newest")
}

// On a subscription that is by itself runs what a person starts there, and what that starts.
func TestWhoStartsOnASubscriptionByItself(t *testing.T) {
	h := newShiftHouse(t)
	lead := h.one("lead").id
	h.useFor("newest", ForItself)
	h.isFull("work", 60)
	if got := h.picks(SpawnSpec{}); got != "work" {
		t.Errorf("a person picks none, and the agent starts on %s", got)
	}
	if got := h.picks(SpawnSpec{ClaudeTokenID: "newest"}); got != "newest" {
		t.Errorf("a person picks it, and the agent starts on %s", got)
	}
	h.isFull("work", 99)
	if got := h.picks(SpawnSpec{startedBy: lead}); !strings.Contains(got, "no subscription has room") {
		t.Errorf("the other one is full, and the helper of a lead there starts on %s", got)
	}
	if got := h.picks(SpawnSpec{Goal: "x"}); got != "work" {
		t.Errorf("the other one is full, and what a person starts goes to %s", got)
	}
	signedOut(t, h.state, "work")
	if got := h.picks(SpawnSpec{Goal: "x"}); got != "newest" {
		t.Errorf("there is no other one, and what a person starts goes to %s", got)
	}

	signedIn(t, h.state, "work")
	h.useFor("newest", ForAll)
	h.useFor("work", ForItself)
	if got := h.picks(SpawnSpec{startedBy: lead}); !strings.Contains(got, "your subscription has no room") || !strings.Contains(got, "fresh again at") {
		t.Errorf("it is full, and the helper of a lead there starts on %s", got)
	}
	h.r.mu.Lock()
	delete(h.r.shifts.Meters, "work")
	h.r.mu.Unlock()
	if got := h.picks(SpawnSpec{startedBy: lead}); got != "work" {
		t.Errorf("the helper of a lead there starts on %s", got)
	}
	signedOut(t, h.state, "work")
	if got := h.picks(SpawnSpec{startedBy: lead}); !strings.Contains(got, "needs a new sign-in") {
		t.Errorf("nobody is signed in there, and the helper of a lead there starts on %s", got)
	}
}

// A subscription that is by itself takes part in no shift: its agents wait until it is fresh
// again, and nobody hands over to it.
func TestASubscriptionByItselfTakesPartInNoShift(t *testing.T) {
	t.Run("nobody leaves it", func(t *testing.T) {
		h := newShiftHouse(t)
		h.useFor("work", ForItself)
		if n, err := h.r.HandOverNow("work"); n != 0 || err == nil || !strings.Contains(err.Error(), "stay") {
			t.Errorf("a person lets them hand over: %d, %v", n, err)
		}
		h.uses("lead", 97, 2*time.Hour)
		if all, _ := h.r.Subscriptions(); slices.ContainsFunc(all, func(s Subscription) bool { return s.Next }) {
			t.Errorf("one is next: %+v", all)
		}
		for range 5 {
			h.look(time.Second)
		}
		hears(t, h, "lead", "You are told when the subscription is fresh again")
		hears(t, h, "helper", "You are told when the subscription is fresh again")
		fresh := h.one("lead").rests
		if fresh == nil || h.said("pause, and go on by themselves "+timeFor(*fresh)) != 1 || h.said("has room for them") != 0 || h.said("[shift]") != 1 {
			t.Errorf("they pause until %v, and the person hears %d lines", fresh, h.said("[shift]"))
		}
		h.look(2 * time.Hour)
		hears(t, h, "lead", goOnText)
		hears(t, h, "helper", goOnText)
		if h.one("lead").spec.ClaudeAccount != "work" || h.one("helper").spec.ClaudeAccount != "work" {
			t.Error("they are on another one")
		}
	})
	t.Run("nobody comes to it", func(t *testing.T) {
		h := newShiftHouse(t)
		h.useFor("newest", ForItself)
		h.uses("lead", 97, 2*time.Hour)
		for range 5 {
			h.look(time.Second)
		}
		hears(t, h, "lead", "You are told when the subscription is fresh again")
		if h.one("lead").shift != nil || h.one("helper").shift != nil {
			t.Error("they hand over")
		}
	})
	t.Run("said while the next lead reads", func(t *testing.T) {
		for _, account := range []string{"work", "newest"} {
			h := newShiftHouse(t)
			h.uses("lead", 97, 2*time.Hour)
			until(t, "the next lead reads", func() bool {
				h.look(aLook)
				if sh := h.one("lead").shift; sh != nil && sh.Next != "" {
					return h.one("lead-next").state == stateRuns && !h.starting("lead-next")
				}
				h.act()
				return false
			})
			h.useFor(account, ForItself)
			until(t, "the lead stays", func() bool {
				h.look(aLook)
				return h.one("lead").rests != nil && h.one("lead-next").id == ""
			})
			if lead := h.one("lead"); lead.spec.ClaudeAccount != "work" || lead.shift != nil && lead.shift.Tries != 0 {
				t.Errorf("%s: the lead is on %s, after %+v", account, lead.spec.ClaudeAccount, lead.shift)
			}
		}
	})
}

// A person removes a subscription that was by itself. Its agents wait for the person, and get
// no other one by themselves.
func TestTheAgentsOfASubscriptionByItselfWaitForThePerson(t *testing.T) {
	for _, use := range []string{ForAll, ForItself} {
		t.Run(use, func(t *testing.T) {
			p := newPlace(t)
			first := p.daemon()
			if err := first.LoadAgents(context.Background(), true); err != nil {
				t.Fatal(err)
			}
			p.start(first, SpawnSpec{Name: "ann", Role: RoleWorker, ClaudeTokenID: "work"})
			if err := first.UseFor("work", use); err != nil {
				t.Fatal(err)
			}

			r := p.daemon()
			if err := r.LoadAgents(context.Background(), true); err != nil {
				t.Fatal(err)
			}
			if err := r.RemoveClaudeAccount("work"); err != nil {
				t.Fatal(err)
			}
			bring(t, r)
			if use == ForAll {
				until(t, "ann is back", func() bool { return slices.Equal(running(r), []string{"ann"}) })
				return
			}
			until(t, "ann waits for a person", func() bool { why := waiting(r, "ann"); return why != nil && why.State == stateFailed })
			if why := waiting(r, "ann"); !strings.Contains(why.Reason, "Start it") {
				t.Errorf("the person reads %q", why.Reason)
			}
			if info, err := r.Start("ann"); err != nil || info.ClaudeAccount != "newest" {
				t.Errorf("a person starts it: %+v, %v", info, err)
			}
		})
	}
}
