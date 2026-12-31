package runtime

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
)

// oneDay is the source of the helpers here with a limit for the day.
const oneDay = `version: agenity.org/v1
kind: provider
id: deepseek
name: Open models
account: deepseek-api
offers: {openai-chat: "https://models.example.com/v1"}
env: DEEPSEEK_API_KEY
usd_per_day: 3
models: [{id: deepseek-flash, name: DeepSeek V4.1 Flash, price: {in: 1, out: 1}}]
`

// aSpender is a project with a lead on Claude and a helper whose calls cost money, on a source with a limit for the day.
func aSpender(t *testing.T, most float64) *workHouse {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	write(t, filepath.Join(dir, "deepseek.yaml"), oneDay)
	h := newWorkHouse(t)
	h.change("lead", func(d *desired) { d.spec.StatSheet.TokenBudgetUSD = 0 }) // no limit
	h.helper("ben", SpawnSpec{AgentSlug: "opencode", StatSheet: AgentStatSheet{TokenBudgetUSD: most}})
	h.change("ben", func(d *desired) { d.spec.StatSheet.TokenBudgetUSD = most })
	h.listens("ben")
	return h
}

// calls is a call of an agent to its model that costs so much, and what the gate says to it.
func (h *workHouse) calls(name string, usd float64) error {
	h.t.Helper()
	call, err := h.r.ModelFor(h.as(name), "deepseek")
	if err == nil {
		h.r.CountModel(call, Spent{Out: int64(usd * 1e6)})
	}
	return err
}

func (h *workHouse) shows(name string) SessionInfo {
	all, waits := h.r.Agents()
	for _, info := range slices.Concat(all, waits) {
		if info.Name == name {
			return *info
		}
	}
	h.t.Fatalf("there is no %s", name)
	return SessionInfo{}
}

// writes is a message of the person, and what its sender hears at once.
func (h *workHouse) writes(to, text string) (id, hears string) {
	h.t.Helper()
	task, err := h.d.Deliver(h.t.Context(), a2a.Message{Role: "user", Kind: "message", From: "operator", ContextID: to, Parts: []a2a.Part{{Kind: "text", Text: text}}})
	ok(h.t, err)
	if m := task.Status.Message; m != nil {
		hears = m.Parts[0].Text
	}
	return task.ID, hears
}

func (h *workHouse) knows(name, message string) bool {
	return slices.ContainsFunc(h.heard(name), func(line string) bool { return strings.Contains(line, message) })
}

func (h *workHouse) looks(times int) {
	for range times {
		h.r.lookAtShifts(time.Now())
	}
}

// aDayOn is the next day for what the sources cost.
func (h *workHouse) aDayOn() {
	h.r.today.mu.Lock()
	defer h.r.today.mu.Unlock()
	h.r.today.now = func() time.Time { return time.Now().Add(24 * time.Hour) }
}

// once waits until name was told that it can go on, and says that it hears it only once.
func (h *workHouse) once(name string) string {
	h.t.Helper()
	until(h.t, name+" is told", func() bool { h.looks(1); return len(h.hears(name)) > 0 })
	h.looks(3)
	time.Sleep(50 * time.Millisecond)
	all := h.hears(name)
	if len(all) != 1 {
		h.t.Errorf("%s is told %d times: %q", name, len(all), all)
	}
	return all[0]
}

func (h *workHouse) moneyLines() (n int) {
	for _, e := range h.r.Events(1000) {
		if e.Kind == "money_used_up" {
			n++
		}
	}
	return n
}

func (h *workHouse) personReads() (all []string) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	for _, e := range h.r.humanInbox {
		all = append(all, e.Body)
	}
	return all
}

// The day of a source is used up. Everybody who asks hears why and until when, a message waits and is not typed into a
// terminal that only prints the refusal, and on the next day the agent goes on with it by itself.
func TestTheDayOfASourceIsUsedUp(t *testing.T) {
	h := aSpender(t, 0)
	if err := h.calls("ben", 2); err != nil {
		t.Fatal(err)
	}
	if is := h.shows("ben"); is.Halt != nil {
		t.Fatalf("with a dollar left: %+v", is.Halt)
	}
	ok(t, h.calls("ben", 1.5))
	before := time.Now().UTC()
	is := h.shows("ben").Halt
	next := time.Date(before.Year(), before.Month(), before.Day()+1, 0, 0, 0, 0, time.UTC)
	if is == nil || is.Kind != HaltDay || is.Of != "Open models" || is.Most != 3 || is.Until == nil || !is.Until.Equal(next) || is.Answered == nil {
		t.Fatalf("it rests: %+v", is)
	}
	if is := h.shows("lead").Halt; is != nil {
		t.Errorf("the lead has another source and rests: %+v", is)
	}

	id, hears := h.writes("ben", "How far are you?")
	has(t, "the sender", hears, "accepted and waits", "$3.50 of the $3.00 that Open models may cost in a day", "goes on by itself")
	for range 5 { // its program asks again and again
		if err := h.calls("ben", 1); err == nil {
			t.Fatal("the gate passes a call on")
		}
	}
	h.looks(3)
	time.Sleep(50 * time.Millisecond)
	if h.knows("ben", id) || len(h.hears("ben")) != 0 {
		t.Errorf("it hears of the message while its model takes no calls: %q", h.heard("ben"))
	}
	if got := h.moneyLines(); got != 1 {
		t.Errorf("the log says %d times that the money is used up", got)
	}
	if !slices.Equal(h.r.Unread("ben"), []string{id}) {
		t.Errorf("it has not read %q", h.r.Unread("ben"))
	}

	h.aDayOn()
	if is := h.shows("ben"); is.Halt != nil {
		t.Errorf("the next day: %+v", is.Halt)
	}
	has(t, "ben", h.once("ben"), "money for your model again", "agenity.get_task", id)
	ok(t, h.calls("ben", 1))
	if all := h.personReads(); len(all) != 0 {
		t.Errorf("the person is told %q", all)
	}
	h.r.HasRead(h.as("ben"), id)
	id, hears = h.writes("ben", "Thank you.")
	if hears != "" {
		t.Errorf("the sender hears %q", hears)
	}
	until(t, "a message is typed at once again", func() bool { return h.knows("ben", id) })
}

// The knock was typed when there was money still, and its first call is refused. It is not typed again for nothing.
func TestNoKnockWhileTheMoneyIsUsedUp(t *testing.T) {
	fastReknock(t, "200", "3")
	h := aSpender(t, 0)
	id, _ := h.writes("ben", "How far are you?")
	until(t, "it is typed", func() bool { return h.knows("ben", id) })
	ok(t, h.calls("ben", 3))
	time.Sleep(time.Second)
	if n := len(slices.DeleteFunc(h.heard("ben"), func(line string) bool { return !strings.Contains(line, id) })); n != 1 {
		t.Errorf("it is typed %d times", n)
	}
	h.aDayOn()
	has(t, "ben", h.once("ben"), id)
}

// The next Agenity knows nothing of what the one before kept in its memory.
func TestAMessageWaitsForTheNextDayThroughARestart(t *testing.T) {
	for _, end := range []string{"ended", "killed"} {
		t.Run(end, func(t *testing.T) {
			h := aSpender(t, 0)
			ok(t, h.calls("ben", 3))
			id, _ := h.writes("ben", "How far are you?")
			h.again(end)
			h.listens("ben")
			if is := h.shows("ben").Halt; is == nil || is.Kind != HaltDay || is.Answered == nil {
				t.Errorf("after the restart: %+v", is)
			}
			h.looks(3)
			time.Sleep(300 * time.Millisecond)
			if all := h.hears("ben"); len(all) != 0 {
				t.Errorf("it is told while its model takes no calls: %q", all)
			}
			h.aDayOn()
			has(t, "ben", h.once("ben"), id)
		})
	}
}

// The money of an agent is used up, or that of its lead. It goes on when a person gives more, whoever pays.
func TestTheMoneyOfAnAgentIsUsedUp(t *testing.T) {
	for _, one := range []struct {
		of   string
		most map[string]float64
	}{{"ben", map[string]float64{"ben": 1}}, {"lead", map[string]float64{"lead": 1}}} {
		t.Run(one.of, func(t *testing.T) {
			h := aSpender(t, one.most["ben"])
			h.change("lead", func(d *desired) { d.spec.StatSheet.TokenBudgetUSD = one.most["lead"] })
			ok(t, h.calls("ben", 1))
			if is := h.shows("ben").Halt; is == nil || is.Kind != HaltMoney || is.Of != one.of || is.Most != 1 || is.Until != nil {
				t.Fatalf("it rests: %+v", is)
			}
			if is := h.shows("lead").Halt; is != nil {
				t.Errorf("the lead has a subscription and rests: %+v", is)
			}
			id, hears := h.writes("ben", "How far are you?")
			has(t, "the sender", hears, "accepted and waits", "A person can give it more")
			h.looks(3)
			time.Sleep(50 * time.Millisecond)
			if len(h.heard("ben")) != 0 {
				t.Errorf("it hears %q", h.heard("ben"))
			}
			ok(t, h.r.GiveMoney(one.of, 5))
			if is := h.shows("ben").Halt; is != nil {
				t.Errorf("with more money: %+v", is)
			}
			has(t, "ben", h.once("ben"), id)
		})
	}
}

// Whoever gives an agent money tells it so. Nothing waits for it, so it does not hear the same twice.
func TestWhoeverGetsMoneyHearsItOnce(t *testing.T) {
	h := aSpender(t, 1)
	ok(t, h.calls("ben", 1))
	if h.calls("ben", 1) == nil {
		t.Fatal("the gate passes a call on")
	}
	ok(t, h.r.GiveMoney("ben", 5))
	h.looks(3)
	time.Sleep(100 * time.Millisecond)
	if all := h.hears("ben"); len(all) != 0 {
		t.Errorf("it is told as well: %q", all)
	}
}

// An agent that nobody has refused anything and that nobody has written to is not disturbed.
func TestWhoeverWasNotRefusedIsNotTold(t *testing.T) {
	h := aSpender(t, 0)
	h.helper("dan", SpawnSpec{AgentSlug: "opencode"})
	h.listens("dan")
	ok(t, h.calls("ben", 3))
	if h.calls("ben", 1) == nil || h.shows("dan").Halt == nil {
		t.Fatal("the day is not used up")
	}
	h.aDayOn()
	h.once("ben")
	if all := h.hears("dan"); len(all) != 0 {
		t.Errorf("dan had ended its turn and is told %q", all)
	}
}

// Who pauses until its subscription is fresh again hears then of a message that came meanwhile.
func TestAMessageForOneThatPauses(t *testing.T) {
	h := newShiftHouse(t)
	d := NewA2ADeliverer(h.r)
	d.SetTaskStore(h.store.Tasks(), "daemon")
	ok(t, h.r.HandsOver(false))
	h.uses("lead", 97, 2*time.Hour)
	until(t, "it pauses", func() bool { h.look(time.Second); return h.one("lead").rests != nil })
	task, err := d.Deliver(t.Context(), a2a.Message{ContextID: "lead", From: "operator", Parts: []a2a.Part{{Kind: "text", Text: "And what does it cost?"}}})
	ok(t, err)
	h.look(2 * time.Hour)
	hears(t, h, "lead", goOnText+unreadText([]string{task.ID}))
}

// A person lets a helper go on with another model because its money is used up. It cannot write a note, so nobody waits for
// one, and the message that waited goes to the next one.
func TestAMessageGoesAlongToTheNextModel(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	write(t, filepath.Join(dir, "deepseek.yaml"), oneDay)
	h := newShiftHouse(t)
	h.connects()
	d := NewA2ADeliverer(h.r)
	d.SetTaskStore(h.store.Tasks(), "daemon")
	h.r.OnSent(d.SentSince)
	h.goes("helper", onto("opencode", "deepseek/deepseek-flash", ""))
	h.answered("helper")
	until(t, "it works on that", func() bool { h.look(time.Second); return h.one("helper").took.Worked })
	h.r.today.add("deepseek", 3)
	if is := h.shows("helper").Halt; is == nil || is.Kind != HaltDay {
		t.Fatalf("it rests: %+v", is)
	}
	task, err := d.Deliver(t.Context(), a2a.Message{ContextID: "helper", From: "operator", Parts: []a2a.Part{{Kind: "text", Text: "And what does it cost?"}}})
	ok(t, err)
	to := onto("claude-code", haiku, "work")
	h.continues("helper", to)
	h.look(aLook)
	if sh := h.one("helper").shift; sh != nil && sh.Note != noNote {
		t.Errorf("it waits for a note of one that cannot write: %+v", sh)
	}
	h.goesOn("helper", to)
	hears(t, h, "helper", beginText+" These messages came during the hand-over")
	if line := h.heard("helper"); !strings.Contains(line[len(line)-1], task.ID) {
		t.Errorf("the next one does not hear of the message: %q", line)
	}
}

// goes lets a person choose another model, and everything until it runs.
func (h *shiftHouse) goes(name string, to Onto) {
	h.t.Helper()
	h.continues(name, to)
	h.goesOn(name, to)
}
