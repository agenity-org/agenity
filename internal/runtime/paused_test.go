package runtime

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/rights"
)

// Two agents are at work when somebody pauses their project (docs/adr/0083). Both end their step and begin nothing new, also after a restart. What is
// written to them waits, and each of it is answered once when the project goes on.
func TestAProjectIsPausedAndGoesOn(t *testing.T) {
	h := newSpokenHouse(t)
	h.r.KnowPeople(bothPeople)
	worker := func(name string) *spoke {
		_, _, err := h.r.SpawnFor(h.as("lead"), SpawnSpec{Name: name, Team: "crew", Role: RoleWorker, Cwd: h.folder, AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-flash"}})
		ok(t, err)
		return h.open(name)
	}
	both := map[string]*spoke{"bob": worker("bob"), "eve": worker("eve")}
	steps := map[string]string{}
	for name := range both {
		task, err := h.d.Deliver(t.Context(), to(name, "operator", "say 3\nwait 1500ms\nsay 2")) // what it says last is the answer, so a restart leaves nothing open
		ok(t, err)
		steps[name] = task.ID
	}
	for name := range both {
		until(t, name+" works", func() bool { return !h.wanted(name).work.Turn.IsZero() })
	}

	if _, err := h.r.PauseProject("nobody", "", true); !errors.Is(err, ErrNoSuchProject) {
		t.Errorf("a project that is not there is paused: %v", err)
	}
	is, err := h.r.PauseProject("crew", "p-1", true)
	ok(t, err)
	if again, err := h.r.PauseProject("crew", "", true); err != nil || *again != *is {
		t.Errorf("somebody pauses it once more, and now it is %+v, %v", again, err)
	}
	shows := func(name string) bool {
		_, info := h.r.Get(name)
		return info.Paused
	}
	if shows("bob") {
		t.Error("it finishes its step, and shows as paused")
	}
	for name, o := range both {
		h.ended(o, steps[name])
		until(t, name+" is done", func() bool { return h.wanted(name).work.Turn.IsZero() })
	}

	const word, other = "say 4", "say 6"
	task, err := h.d.Deliver(t.Context(), to("bob", "operator", word))
	ok(t, err)
	if says := task.Status.Message; says == nil || !strings.Contains(says.Parts[0].Text, "the project is paused") {
		t.Errorf("whoever writes hears %+v", says)
	}
	second := h.says("lead", "bob", other, false)
	ok(t, h.d.TellToGoOn("eve", "say 7")) // a word of Agenity itself
	h.r.sayTo(h.r.wantedLocked("eve"), "say 8")

	var paused *ProjectPaused
	if _, _, err := h.r.SpawnFor(h.as("lead"), SpawnSpec{Name: "dan", Team: "crew", Role: RoleWorker, Cwd: h.folder, AgentSlug: "opencode", StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-flash"}}); !errors.As(err, &paused) || paused.Project != "crew" {
		t.Errorf("one more agent: %v", err)
	}
	if err := h.r.WorksIn("crew", ""); !errors.As(err, &paused) {
		t.Errorf("work begins in it: %v", err)
	}
	if _, err := h.r.StartNow(Doer{Person: "p-1"}, "bob", false, false); !errors.As(err, &paused) {
		t.Errorf("somebody starts an agent of it: %v", err)
	}

	quiet := func(when string) {
		t.Helper()
		time.Sleep(700 * time.Millisecond)
		for name, want := range map[string]int{"bob": 1, "eve": 1} {
			if got := h.got(name); len(got) != want {
				t.Errorf("%s %s has got %q", when, name, got)
			}
			if !shows(name) {
				t.Errorf("%s %s does not show that it is paused", when, name)
			}
		}
	}
	quiet("while it is paused")
	h.again("")
	both = map[string]*spoke{"bob": h.open("bob"), "eve": h.open("eve")}
	h.r.KnowPeople(bothPeople)
	quiet("after a restart")
	all := h.r.ListTeams()
	if i := slices.IndexFunc(all, func(t *Team) bool { return t.Name == "crew" }); all[i].Paused == nil || all[i].Paused.Name != "Grace" || !all[i].Paused.Since.Equal(is.Since) {
		t.Errorf("after a restart it is %+v", all[i].Paused)
	}

	on, err := h.r.PauseProject("crew", "", false)
	if ok(t, err); on != nil {
		t.Errorf("it goes on, and is %+v", on)
	}
	h.ended(both["bob"], task.ID)
	h.ended(both["bob"], second)
	until(t, "eve has both words", func() bool { return len(h.got("eve")) == 3 })
	time.Sleep(500 * time.Millisecond)
	if got := h.got("bob"); len(got) != 3 || !strings.Contains(got[1], word) || !strings.Contains(got[2], other) {
		t.Errorf("bob has got %q", got)
	}
	if got := h.got("eve"); len(got) != 3 || !strings.Contains(got[1], "say 7") || !strings.Contains(got[2], "say 8") {
		t.Errorf("eve has got %q", got)
	}
	if h.wanted("bob").about.Waits != nil && len(h.wanted("bob").about.Waits) > 0 || shows("bob") {
		t.Errorf("something still waits for bob: %q", h.wanted("bob").about.Waits)
	}
}

// Who has paused a project stays that person when their ID becomes another one, and a pause that could not be saved is none.
func TestThePauseOfAPerson(t *testing.T) {
	h := newWorkHouse(t)
	h.r.KnowPeople(bothPeople)
	_, err := h.r.PauseProject("crew", "", true)
	ok(t, err)
	h.r.pausesGoTo("", "p-1")
	h.again("")
	if is := h.r.PauseOf("crew"); is == nil || is.By != "p-1" {
		t.Errorf("it is paused by %+v", is)
	}
	_, err = h.r.PauseProject("crew", "p-1", false)
	ok(t, err)
	ok(t, h.store.Close())
	if is, err := h.r.PauseProject("crew", "p-1", true); !errors.Is(err, ErrNotSaved) || is != nil || h.r.PauseOf("crew") != nil {
		t.Errorf("nobody could save it, and it is paused by %+v, %v", is, err)
	}
	if err := h.r.WorksIn("crew", ""); err != nil && !errors.Is(err, rights.ErrTaken) {
		t.Errorf("work begins there: %v", err)
	}
}
