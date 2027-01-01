package runtime

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	opus  = "claude-opus-5-6"
	haiku = "claude-haiku-5-5"
)

// connects gives the house two plans of other makers and a source that costs per use.
func (h *shiftHouse) connects() {
	h.withPlans(map[string]string{"glm": "glm-plan", "kimi": "kimi-plan", "deep": "deepseek-api"})
	write(h.t, filepath.Join(h.bin, "opencode"), `#!/bin/sh
printf '%s|opencode\n' "$CHEPHERD_AGENT_NAME" >> `+h.bin+`/starts
[ -f "`+h.bin+`/opencode.ends" ] && { cat "`+h.bin+`/opencode.ends"; exit 7; }
printf 'Build · GLM-5.4\nBuild · GLM-5.3\nBuild · DeepSeek V4.1 Flash\nBuild · Kimi K3.1 Pro\nready\n'
while read -r line; do printf '%s: %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> `+h.bin+`/heard; done
`)
}

func onto(program, model, account string) Onto { return Onto{Choice{program, model}, account} }

func (h *shiftHouse) continues(name string, to Onto) {
	h.t.Helper()
	if err := h.r.ContinueWith(name, to, false); err != nil {
		h.t.Fatalf("%s cannot go on with %+v: %v", name, to, err)
	}
}

// goesOn lets everybody work until name runs on that, and returns the steps that the page showed.
func (h *shiftHouse) goesOn(name string, to Onto) (steps []string) {
	h.t.Helper()
	notes := func() {
		if c := h.shows(name).Continues; c != nil && !slices.Contains(steps, c.Step+" "+c.With) {
			steps = append(steps, c.Step+" "+c.With)
			if c.Step == stepReads {
				h.continues(name, to) // a second press, when no other one can be chosen any more
			}
		}
	}
	h.before = notes // the next one may have begun to run since the last look, and act ends that step
	defer func() { h.before = nil }()
	until(h.t, fmt.Sprintf("%s goes on with %+v", name, to), func() bool {
		notes()
		if all := h.leads(); len(all) != 1 || all[0] != "lead" {
			h.t.Fatalf("those who lead: %v", all)
		}
		d := h.one(name)
		if d.runsOnto() == to && d.state == stateRuns && d.shift == nil && !h.starting(name) {
			return true
		}
		h.look(aLook)
		notes()
		h.act()
		return false
	})
	return steps
}

// shows is what the page gets about an agent.
func (h *shiftHouse) shows(name string) SessionInfo {
	all, waits := h.r.Agents()
	for _, info := range append(all, waits...) {
		if info.Name == name {
			return *info
		}
	}
	return SessionInfo{}
}

// reads are the lines about changes that the person reads.
func (h *shiftHouse) reads() (all []string) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	for _, e := range h.r.humanInbox {
		if line, is := strings.CutPrefix(e.Body, "[shift] "); is {
			all = append(all, e.From+": "+line)
		}
	}
	return all
}

// last waits until the last one of them has this.
func (h *shiftHouse) last(part string) {
	h.t.Helper()
	until(h.t, "the person reads "+part, func() bool {
		all := h.reads()
		return len(all) > 0 && strings.Contains(all[len(all)-1], part)
	})
}

func (h *shiftHouse) briefing(name string) string {
	d := h.one(name)
	return h.r.asItIs(SpawnSpec{Name: name, AgentSlug: d.spec.AgentSlug}).tookOver
}

func (h *shiftHouse) optionOf(name string, to Onto) AgentOption {
	h.t.Helper()
	all, err := h.r.ContinueOptions(name)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, o := range all.Options {
		if o.Onto == to {
			return o
		}
	}
	h.t.Fatalf("%+v is not offered: %+v", to, all.Options)
	return AgentOption{}
}

// A person moves a helper to another model: of its own subscription, of another one, of another
// maker, and to one that costs per use. The name, the folder, the tickets and the lead stay, the note
// is there, and the choice is still there after a restart.
func TestAPersonContinuesAHelperWithAnotherModel(t *testing.T) {
	for _, one := range []struct {
		to   Onto
		says string // the line for the person
	}{
		{onto("claude-code", haiku, "work"), `helper: Goes on as Haiku 5.5 now, on "ann@example.org".`},
		{onto("claude-code", opus, "newest"), `helper: Goes on as Opus 5.6 now, on "ann@example.org".`},
		{onto("opencode", "glm-plan/glm-5.4", "glm"), `helper: Goes on as GLM-5.4 now, with OpenCode, on "Plan glm".`},
		{onto("opencode", "deepseek/deepseek-flash", ""), `helper: Goes on as DeepSeek V4.1 Flash now, with OpenCode. This model costs per use.`},
	} {
		t.Run(one.to.Model, func(t *testing.T) {
			h := newShiftHouse(t)
			h.connects()
			was := h.one("helper")
			name := h.optionOf("helper", one.to).Name
			h.continues("helper", one.to)
			h.continues("helper", one.to) // a second press
			h.look(aLook)
			hears(t, h, "helper", "The person wants this work to go on with "+name)
			if got := h.shows("helper").Continues; got == nil || *got != (Continues{Step: stepNote, With: name}) {
				t.Errorf("while it writes, the page shows %+v", got)
			}
			steps := h.goesOn("helper", one.to)
			if !slices.Contains(steps, stepStarts+" "+name) {
				t.Errorf("the page showed the steps %q", steps)
			}
			now := h.one("helper")
			if now.id == was.id || now.spec.Cwd != was.spec.Cwd || now.home != was.home || now.place != was.place || now.spec.startedBy != was.spec.startedBy ||
				now.spec.Role != was.spec.Role || !slices.Equal(now.tickets, was.tickets) || now.volume != volumeOf(was.id) || now.conversation == was.conversation && was.conversation != "" {
				t.Errorf("it was %+v and is %+v", was, now)
			}
			hears(t, h, "helper", beginText)
			if text := h.briefing("helper"); !strings.Contains(text, "The cache did not help") || !strings.Contains(text, "`operator`") || !strings.Contains(text, "#7") || strings.Contains(text, "used up") {
				t.Errorf("it reads: %s", text)
			}
			if got := h.reads(); !slices.Equal(got, []string{one.says}) {
				t.Errorf("the person reads %q", got)
			}
			if h.one("lead").shift != nil || h.one("lead").spec.ClaudeAccount != "work" {
				t.Error("the lead changes too")
			}
			if err := h.r.ContinueWith("helper", onto("claude-code", "claude-sonnet-5-6", "newest"), false); err == nil || !strings.Contains(err.Error(), "in a minute") {
				t.Errorf("another one at once: %v", err)
			}
			h.told("helper", false) // the daemon was slow
			h.look(61 * time.Second)
			if d := h.one("helper"); d.took.Worked || d.took.Back == nil {
				t.Errorf("before its first word: %+v", d.took)
			}
			h.told("helper", true)
			h.look(time.Second)
			if d := h.one("helper"); one.to.Program == "opencode" {
				if d.took.Worked {
					t.Error("no model has answered, and it counts as working")
				}
				h.answered("helper")
				h.look(time.Second)
			}
			if d := h.one("helper"); !d.took.Worked || d.took.Back != nil {
				t.Errorf("after a minute: %+v", d.took)
			}
			if got := h.shows("helper").ModelName; got != name {
				t.Errorf("the list of the agents calls its model %q, not %q", got, name)
			}
			if is := h.shows("helper"); is.ProgramName != programName(is.AgentSlug) || is.ProgramName == is.AgentSlug {
				t.Errorf("the list of the agents calls its program %q", is.ProgramName)
			}
			if all := h.r.Raci(h.shows("helper").Team).Who; !slices.ContainsFunc(all, func(a RaciAgent) bool { return a.Name == "helper" && a.ModelName == name }) {
				t.Errorf("the matrix has %+v", all)
			}
			if o := h.optionOf("helper", one.to); !o.Now || !o.Chosen {
				t.Errorf("the list has %+v", o)
			}

			h.r = h.daemon()
			h.connects()
			loop(t, h.r)
			until(t, "it is back", func() bool { return h.one("helper").state == stateRuns })
			if d := h.one("helper"); d.runsOnto() != one.to || d.chosen == nil || d.chosen.Onto != one.to || !h.shows("helper").Chosen {
				t.Errorf("after a restart it runs on %+v, chosen %+v", d.runsOnto(), d.chosen)
			}
			if got := h.reads(); len(got) != 0 {
				t.Errorf("after a restart the person reads %q", got)
			}
		})
	}
}

// The same for the lead: the next one reads beside it and takes over, with the plan and the helper.
func TestAPersonContinuesTheLeadWithAnotherModel(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	was, to := h.one("lead"), onto("opencode", "kimi-plan/k3.1-pro", "kimi")
	h.continues("lead", to)
	steps := h.goesOn("lead", to)
	for _, step := range []string{stepNote, stepStarts, stepReads} {
		if !slices.Contains(steps, step+" Kimi K3.1 Pro") {
			t.Errorf("the page showed the steps %q, without %s", steps, step)
		}
	}
	now := h.one("lead")
	if now.id == was.id || now.plan == nil || now.plan.Term != 1 || now.plan.How != was.plan.How || h.one("helper").spec.startedBy != now.id || now.spec.Cwd != was.spec.Cwd || now.chosen == nil {
		t.Errorf("the next lead: %+v", now)
	}
	if got := h.reads(); !slices.Equal(got, []string{`lead: Goes on as Kimi K3.1 Pro now, with OpenCode, on "Plan kimi".`}) {
		t.Errorf("the person reads %q", got)
	}
	if text := h.briefing("lead"); !strings.Contains(text, "Tell them there first") || !strings.Contains(text, "One writes, I look.") || !strings.Contains(text, tookOverSince) || strings.Contains(text, "used up") {
		t.Errorf("it reads: %s", text)
	}
	if d := h.one("helper"); d.spec.ClaudeAccount != "work" || d.shift != nil {
		t.Error("the helper changes too")
	}
}

// The daemon is killed after each step, for a helper and for the lead at once. The next one goes on
// from there: one lead at any time, one line for the person, and in the end both run on what was chosen.
func TestAChoiceGoesOnAfterARestart(t *testing.T) {
	helper, lead := onto("opencode", "glm-plan/glm-5.4", "glm"), onto("claude-code", haiku, "newest")
	for after := 1; ; after++ {
		done := false
		t.Run(fmt.Sprint("killed after step ", after), func(t *testing.T) {
			h := newShiftHouse(t)
			h.connects()
			h.continues("helper", helper)
			h.continues("lead", lead)
			steps := []string{"the person chose"}
			for range 500 {
				if len(steps) == after {
					break
				}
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
				time.Sleep(10 * time.Millisecond)
			}
			done = len(steps) < after
			t.Logf("the last step was: %v", steps[len(steps)-1])

			h.killed(h.r)
			h.r = h.daemon()
			h.connects()
			loop(t, h.r)
			h.goesOn("helper", helper)
			h.goesOn("lead", lead)
			h.look(answersFor + time.Minute)
			if got := running(h.r); !slices.Equal(got, []string{"helper", "lead"}) {
				t.Errorf("there are %v", got)
			}
			if l := h.one("lead"); l.plan.Term != 1 || h.one("helper").spec.startedBy != l.id || l.chosen == nil || h.one("helper").chosen == nil {
				t.Errorf("the lead has the number %d, and the helper is of %s", l.plan.Term, h.one("helper").spec.startedBy)
			}
			for _, line := range h.reads() {
				if !strings.Contains(line, "Goes on as") {
					t.Errorf("the person reads %q", line)
				}
			}
		})
		if done || t.Failed() {
			return
		}
	}
}

// The daemon ends when the lead has written its note, and Agenity looks before that lead is back. Then
// the next one takes its place at once, and is the next one all the same: with the next number, the plan
// and the helper.
func TestTheNextLeadDoesNotWaitForOneThatHasNotComeBack(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	was, to := h.one("lead"), onto("claude-code", haiku, "newest")
	h.continues("lead", to)
	until(t, "the lead hands over", func() bool { h.look(aLook); return h.act() == "lead hands over" })
	h.r = h.daemon()
	h.connects()
	if err := h.r.LoadAgents(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	h.look(aLook)
	now := h.one("lead")
	if now.id == was.id || now.plan == nil || now.plan.Term != was.plan.Term+1 || now.plan.How != was.plan.How || h.one("helper").spec.startedBy != now.id || now.runsOnto() != to {
		t.Errorf("the next lead: %+v", now)
	}
	bring(t, h.r)
	h.goesOn("lead", to)
	if got := h.leads(); !slices.Equal(got, []string{"lead"}) || h.one("lead").plan.Term != 1 {
		t.Errorf("%v lead, with the number %d", got, h.one("lead").plan.Term)
	}
	if text := h.briefing("lead"); !strings.Contains(text, "One writes, I look.") {
		t.Errorf("it does not read the plan: %s", text)
	}
}

// The new one does not start, or gets no answer. Then the old one goes on in its conversation, on
// what it ran, and one sentence says why. The same when the daemon was killed right after the change.
func TestTheOldOneGoesOnWhenTheNewOneDoesNotStart(t *testing.T) {
	glm := onto("opencode", "glm-plan/glm-5.4", "glm")
	ends := func(h *shiftHouse) { write(h.t, filepath.Join(h.bin, "opencode.ends"), "a fault\n") }
	refuses := func(status int) func(h *shiftHouse) {
		return func(h *shiftHouse) {
			until(h.t, "the next one runs", func() bool {
				h.look(aLook)
				return h.one("helper").state == stateRuns
			})
			if !h.r.RefusedModel(h.one("helper").id, status) {
				h.t.Error("nobody notes that it was refused")
			}
		}
	}
	halted := func(kind string) func(h *shiftHouse) {
		return func(h *shiftHouse) {
			until(h.t, "the next one runs", func() bool {
				h.look(aLook)
				return h.one("helper").state == stateRuns && !h.starting("helper")
			})
			_, info := h.r.Get("helper")
			write(h.t, filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], info.ClaudeUUID+".jsonl"),
				fmt.Sprintf(`{"type":"assistant","timestamp":%q,"message":{"model":"<synthetic>"},"isApiErrorMessage":true,"error":%q}`, time.Now().UTC().Format(time.RFC3339Nano), kind)+"\n")
		}
	}
	for _, one := range []struct {
		name       string
		to         Onto
		wrong, now func(h *shiftHouse) // before the change, and after it
		why        string
		killed     bool
		once       bool // and once more when it went back
	}{
		{name: "its program ends", to: glm, wrong: ends, why: "GLM-5.4 did not start: it ended 0s after its start with code 7: a fault."},
		{name: "its program ends, and the daemon was killed", to: glm, wrong: ends, why: "GLM-5.4 did not start: it ended 0s after its start with code 7: a fault.", killed: true},
		{name: "its program ends, and the daemon was killed when it went back", to: glm, wrong: ends, why: "GLM-5.4 did not start: it ended 0s after its start with code 7: a fault.", once: true},
		{name: "its source refuses it", to: onto("opencode", "deepseek/deepseek-flash", ""), now: refuses(http.StatusUnauthorized), why: "DeepSeek V4.1 Flash did not start: its source does not let Agenity in any more."},
		{name: "its source has no money", to: onto("opencode", "deepseek/deepseek-flash", ""), now: refuses(http.StatusPaymentRequired), why: "DeepSeek V4.1 Flash did not start: there is no money left for it."},
		{name: "its source has no such model", to: glm, now: refuses(http.StatusNotFound), why: "GLM-5.4 did not start: its source does not have this model."},
		{name: "its subscription has no such model", to: onto("claude-code", opus, "newest"), now: halted("model_not_found"), why: "Opus 5.6 did not start: its subscription does not have this model."},
		{name: "its subscription is not for this", to: onto("claude-code", opus, "newest"), now: halted("oauth_org_not_allowed"), why: "Opus 5.6 did not start: its maker does not let agents use this subscription."},
	} {
		t.Run(one.name, func(t *testing.T) {
			h := newShiftHouse(t)
			h.connects()
			_, info := h.r.Get("helper")
			h.talked(info)
			was := h.one("helper")
			h.r.mu.Lock()
			h.r.wantedLocked("helper").spec.StatSheet.ModelTier = "claude-sonnet-5-6"
			h.r.mu.Unlock()
			if one.wrong != nil {
				one.wrong(h)
			}
			h.continues("helper", one.to)
			until(t, "another one is in its place", func() bool { h.look(aLook); h.act(); return h.one("helper").id != was.id })
			if one.killed {
				h.killed(h.r)
				h.r = h.daemon()
				h.connects()
				loop(t, h.r)
			}
			if one.now != nil {
				one.now(h)
			}
			if one.once {
				until(t, "it goes back", func() bool { h.look(aLook); return h.one("helper").chosen == nil })
				h.r.mu.Lock()
				d := h.r.wantedLocked("helper")
				d.took.Says = "helper has not read this yet"
				_ = h.r.saveLocked(d)
				h.r.mu.Unlock()
				h.r = h.daemon()
				h.connects()
				loop(t, h.r)
			}
			until(t, "the old one is back", func() bool {
				h.look(aLook)
				d := h.one("helper")
				return d.runsOnto() == onto("claude-code", "claude-sonnet-5-6", "work") && d.state == stateRuns && !h.starting("helper")
			})
			d := h.one("helper")
			if d.conversation != was.conversation || d.chosen != nil || d.home != was.home || len(d.before) != 0 || !slices.Equal(d.tickets, was.tickets) || d.spec.startedBy != was.spec.startedBy {
				t.Errorf("it was %+v and is %+v", was, d)
			}
			if all := h.lineStarts("helper"); !strings.Contains(all[len(all)-1], "--resume "+was.conversation) {
				t.Errorf("it starts with %q", all[len(all)-1])
			}
			hears(t, h, "helper", againBegins)
			want := "helper: " + one.why + " It goes on as before, on Sonnet 5.6."
			if one.once {
				want = "helper: helper has not read this yet"
			}
			if got := h.reads(); len(got) == 0 || got[len(got)-1] != want || len(got) > 2 {
				t.Errorf("the person reads %q, and not %q", got, want)
			}
			h.look(61 * time.Second)
			h.look(time.Second)
			if d := h.one("helper"); !d.took.Worked || d.shift != nil || h.shows("helper").Continues != nil {
				t.Errorf("a minute later: %+v", d.took)
			}
			if err := os.Remove(filepath.Join(h.bin, "opencode.ends")); err != nil && !errors.Is(err, os.ErrNotExist) {
				t.Fatal(err)
			}
			h.continues("helper", one.to) // and it can be tried again
		})
	}
}

// The daemon ends right after the change. The agent goes on in its conversation then, and is not told
// again to say what is done. One without its conversation begins again.
func TestItsFirstSentenceIsAskedOnce(t *testing.T) {
	for _, one := range []struct {
		talked bool
		begins int
	}{{true, 1}, {false, 2}} {
		t.Run(fmt.Sprint("its conversation is there: ", one.talked), func(t *testing.T) {
			h := newShiftHouse(t)
			to := onto("claude-code", haiku, "newest")
			h.continues("helper", to)
			h.goesOn("helper", to)
			hears(t, h, "helper", beginText)
			if _, info := h.r.Get("helper"); one.talked {
				h.talked(info)
			}
			h.r = h.daemon()
			loop(t, h.r)
			begun := func() (n int) {
				for _, line := range h.heard("helper") {
					n += strings.Count(line, beginText)
				}
				return n
			}
			if one.talked {
				hears(t, h, "helper", stillText)
			}
			until(t, "it is asked", func() bool { return begun() >= one.begins })
			if n := begun(); n != one.begins {
				t.Errorf("it is told to begin %d times, not %d", n, one.begins)
			}
		})
	}
}

func (h *shiftHouse) told(name string, is bool) {
	h.r.mu.Lock()
	defer h.r.mu.Unlock()
	h.r.wantedLocked(name).took.Told = is
}

// answered is an answer that the model of an agent gave it.
func (h *shiftHouse) answered(name string) {
	h.r.CountModel(ModelCall{agent: h.one(name).id}, Spent{})
}

// lineStarts are the starts of the claude of an agent, not those of its opencode.
func (h *shiftHouse) lineStarts(name string) []string {
	return slices.DeleteFunc(h.lines("starts", name, "|"), func(line string) bool { return line == "opencode" })
}

// The next lead does not start. The lead was there all the time, and stays.
func TestTheLeadStaysWhenTheNextOneDoesNotStart(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	write(t, filepath.Join(h.bin, "opencode.ends"), "a fault\n")
	was := h.one("lead")
	h.continues("lead", onto("opencode", "glm-plan/glm-5.4", "glm"))
	until(t, "the change is over", func() bool { h.look(aLook); h.act2("lead-next"); return h.one("lead").shift == nil })
	now := h.one("lead")
	if now.id != was.id || now.state != stateRuns || now.chosen != nil || h.one("lead-next").id != "" || h.said("tried again") != 0 {
		t.Errorf("the lead is %+v", now)
	}
	hears(t, h, "lead", staysText)
	if got := h.reads(); len(got) != 1 || !strings.HasPrefix(got[0], "lead: GLM-5.4 did not start: it ended 0s after its start with code 7") || !strings.Contains(got[0], "It goes on as before") {
		t.Errorf("the person reads %q", got)
	}
}

// What cannot be used now is in the list with the reason, and nobody can choose it. When it ends
// while the agent writes its note, the agent stays.
func TestWhatCannotBeChosenNow(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	signedIn(t, h.state, "ended")
	signedOut(t, h.state, "ended")
	h.isFull("newest", 97)
	h.isFull("work", 95) // that is where it is: another model there is no way around a limit
	why := func(to Onto) string {
		t.Helper()
		o, err := h.optionOf("helper", to), h.r.ContinueWith("helper", to, false)
		no := SetupRefusal("")
		if (o.Why != "") != errors.As(err, &no) || o.Why != "" && !strings.Contains(err.Error(), o.Why) {
			t.Errorf("the list says %q, and the choice %v", o.Why, err)
		}
		return o.Why
	}
	ended := onto("claude-code", opus, "ended") // nobody has noticed yet
	if err := h.r.ContinueWith("helper", ended, false); err == nil || !strings.Contains(err.Error(), connectAgain) {
		t.Errorf("without a sign-in: %v", err)
	}
	if got := why(ended); got != connectAgain {
		t.Errorf("without a sign-in the list says %q", got)
	}
	if got := why(onto("claude-code", opus, "newest")); !strings.HasPrefix(got, "It is nearly used up, and is fresh again at ") {
		t.Errorf("used up: %q", got)
	}
	if err := h.r.ContinueWith("helper", onto("claude-code", "something", "work"), false); err == nil {
		t.Error("a model that nobody has can be chosen")
	}
	if err := h.r.ContinueWith("nobody", onto("claude-code", opus, "work"), false); err == nil || errors.As(err, new(SetupRefusal)) {
		t.Errorf("for nobody: %v", err)
	}
	glm := onto("opencode", "glm-plan/glm-5.4", "glm")
	if got := why(glm) + why(onto("claude-code", opus, "work")); got != "" {
		t.Errorf("what can be used: %q", got)
	}
	if o := h.optionOf("lead", glm); o.Untried {
		t.Error("the register names this model for leads, and it counts as untried")
	}
	for to, untried := range map[Onto]bool{
		onto("opencode", "kimi-plan/k3.2-flash", "kimi"):   true,
		onto("opencode", "deepseek/deepseek-flash", ""):    false,
		onto("claude-code", "claude-sonnet-5-6", "newest"): false,
	} {
		if o := h.optionOf("helper", to); o.Untried != untried {
			t.Errorf("%s: untried is %v", to.Model, o.Untried)
		}
	}

	h.continues("helper", glm)
	h.look(aLook)
	hears(t, h, "helper", "to go on with GLM-5.4")
	h.withPlans(map[string]string{"kimi": "kimi-plan"})
	h.act()
	h.look(aLook)
	if d := h.one("helper"); d.shift != nil || d.runsOnto() != onto("claude-code", "", "work") || d.state != stateRuns {
		t.Errorf("it is %+v", d)
	}
	hears(t, h, "helper", staysText)
	if got := h.reads(); len(got) != 1 || !strings.HasPrefix(got[0], "helper: GLM-5.4 is not here any more. It goes on as before") {
		t.Errorf("the person reads %q", got)
	}
}

// One that writes no note in its time is replaced all the same, and the person reads that. What it
// runs on now ends a change that is on its way.
func TestAChangeWithoutANoteAndOneThatIsTakenBack(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	now, err := h.r.ContinueOptions("helper")
	if err != nil {
		t.Fatal(err)
	}
	to := onto("claude-code", opus, "newest")
	h.continues("helper", to)
	h.look(aLook)
	hears(t, h, "helper", "to go on with Opus 5.6")
	h.continues("helper", now.Now.Onto)
	hears(t, h, "helper", staysText)
	h.look(aLook)
	if d := h.one("helper"); d.shift != nil || d.chosen != nil || len(h.reads()) != 0 {
		t.Errorf("it was taken back, and it is %+v", d)
	}

	h.continues("helper", to)
	h.look(aLook)
	h.look(time.Hour)
	h.now = time.Now()
	until(t, "the next one runs", func() bool {
		h.look(aLook)
		d := h.one("helper")
		return d.runsOnto() == to && d.state == stateRuns
	})
	h.last("There was no note, so it goes on from the tickets and the commits.")
}

// A person stops an agent and then chooses another model for it: it starts on that at once, and a lead
// keeps its plan. Whoever stops it while it writes its note has stopped the change.
func TestAChoiceForOneThatIsStopped(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	was, to := h.one("lead"), onto("claude-code", haiku, "newest")
	if err := h.r.StopAndKeep(Doer{Actor: "operator"}, "lead"); err != nil {
		t.Fatal(err)
	}
	h.continues("lead", to)
	h.goesOn("lead", to)
	now := h.one("lead")
	if now.id == was.id || now.stopped || now.plan == nil || now.plan.How != was.plan.How || h.one("helper").spec.startedBy != now.id || h.one("helper").leadGone != "" || h.one("lead-before").id != "" {
		t.Errorf("the lead was %+v and is %+v", was, now)
	}
	if text := h.briefing("lead"); !strings.Contains(text, stoodNote) || !strings.Contains(text, "One writes, I look.") || strings.Contains(text, tookOverSince) {
		t.Errorf("it reads: %s", text)
	}

	h.continues("helper", to)
	h.look(aLook)
	hears(t, h, "helper", "to go on with Haiku 5.5")
	if err := h.r.StopAndKeep(Doer{Actor: "operator"}, "helper"); err != nil {
		t.Fatal(err)
	}
	h.look(aLook)
	h.look(aLook)
	if d := h.one("helper"); d.shift != nil || !d.stopped || d.chosen != nil {
		t.Errorf("it is %+v", d)
	}
}

// The choice stays: a shift at a limit goes on with the same model on the next subscription, and "As
// its role says" brings back what the lead gave.
func TestAShiftAtALimitBeginsFromTheChoice(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	h.r.mu.Lock()
	h.r.wantedLocked("helper").spec.StatSheet.ModelTier = haiku
	h.r.mu.Unlock()
	if err := h.r.ContinueWith("helper", Onto{}, true); err != nil || h.one("helper").shift != nil {
		t.Fatalf("nobody has chosen: %v", err)
	}
	h.continues("helper", onto("claude-code", opus, "work"))
	h.goesOn("helper", onto("claude-code", opus, "work"))
	h.look(61 * time.Second)
	h.useFor("glm", ForItself)
	h.useFor("kimi", ForItself)
	h.uses("helper", 97, 3*time.Hour)
	h.goesOn("helper", onto("claude-code", opus, "newest"))
	all, err := h.r.ContinueOptions("helper")
	if err != nil || h.one("helper").chosen == nil || all.Role == nil || all.Role.Name != ShownModel(haiku) || all.Role.Why != "" {
		t.Fatalf("after the shift the choice is %+v, and its role says %+v, %v", h.one("helper").chosen, all.Role, err)
	}
	h.look(61 * time.Second)
	h.now = time.Now()
	if err := h.r.ContinueWith("helper", Onto{}, true); err != nil {
		t.Fatal(err)
	}
	h.goesOn("helper", onto("claude-code", haiku, "newest"))
	if all, _ := h.r.ContinueOptions("helper"); h.one("helper").chosen != nil || all.Role != nil {
		t.Error("the choice is still there")
	}
	h.last("Goes on as Haiku 5.5 now, as its role says")
}

// The change cannot be saved. Then nothing of it is so.
func TestAChoiceIsSavedOrNot(t *testing.T) {
	h := newShiftHouse(t)
	h.connects()
	h.r.mu.Lock()
	repo := h.r.desiredRepo
	h.r.desiredRepo = full{repo}
	h.r.mu.Unlock()
	if err := h.r.ContinueWith("helper", onto("claude-code", opus, "newest"), false); !errors.Is(err, ErrNotSaved) {
		t.Errorf("%v", err)
	}
	if h.one("helper").shift != nil {
		t.Error("it hands over all the same")
	}
	h.r.mu.Lock()
	h.r.desiredRepo = repo
	h.r.mu.Unlock()
}

// On another computer the next one gets a new one, and goes on on the same branch. A program that signs
// in by itself is not offered there.
func TestAnAgentOnAnotherComputerContinuesWithAnotherModel(t *testing.T) {
	a := newAfar(t)
	a.there.fresh = true
	r := a.daemon()
	write(t, filepath.Join(a.bin, "opencode"), strings.NewReplacer("BIN", a.bin, "echo '┃ Build · '", "printf '┃ Build · DeepSeek V4.1 Flash\\n┃ Build · DeepSeek V4 Pro\\n'").Replace(theProgram))
	loop(t, r)
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api"}, value: "x"}}})
	info, s, err := r.Spawn(SpawnSpec{Name: "ada", AgentSlug: "opencode", Where: "kubernetes", RepoURL: a.git, StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-flash"}})
	if err != nil {
		t.Fatal(err)
	}
	a.shows(s, "in "+farFolder+" on agenity/ada")
	all, err := r.ContinueOptions("ada")
	if err != nil {
		t.Fatal(err)
	}
	for _, o := range all.Options {
		if (o.Program == "opencode") != (o.Why == "") {
			t.Errorf("%s on %s: %q", o.Name, o.Runs, o.Why)
		}
	}
	to := onto("opencode", "deepseek/deepseek-v4-pro", "")
	if err := r.ContinueWith("ada", to, false); err != nil {
		t.Fatal(err)
	}
	r.lookAtShifts(time.Now())
	a.shows(s, "The person wants this work to go on with DeepSeek V4 Pro")
	if err := r.HandOver(Caller{ID: info.AgentID, Name: "ada"}, "It is pushed."); err != nil {
		t.Fatal(err)
	}
	until(t, "the next one runs", func() bool { // as soon as it has said its last words
		r.lookAtShifts(time.Now())
		now := infoOf(r, "ada")
		return now != nil && now.AgentID != info.AgentID && now.StatSheet.ModelTier == to.Model && farStateOf(r, "ada").State == "runs"
	})
	next, _ := r.Get("ada")
	a.shows(next, "on agenity/ada")
	if left := a.there.runs(); len(left) != 1 {
		t.Errorf("there run %v", left)
	}
}
