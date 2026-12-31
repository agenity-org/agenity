package runtime

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/ledger"
)

func seatOf(t *testing.T, all []Seat, maker string) Seat {
	t.Helper()
	at := slices.IndexFunc(all, func(s Seat) bool { return s.Maker == maker })
	if at < 0 {
		t.Fatalf("there is no seat on %q: %+v", maker, all)
	}
	return all[at]
}

func inInbox(r *Runtime) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.humanInbox)
}

// Whoever sits has no tool, nobody sees it, and nothing of it stays: on each of the programs.
func TestASeatHearsAndAnswersAndDoesNothingElse(t *testing.T) {
	p := newPlace(t)
	r, _ := choosing(t, p, nil)
	codex, _ := p.withPrograms(r)
	all := r.seatsFor(Order{}, time.Now())
	ctx, end := context.WithTimeout(t.Context(), 30*time.Second)
	defer end()

	for _, c := range []struct{ maker, heard string }{{"", filepath.Join(p.bin, "heard")}, {"chatgpt", filepath.Join(codex, "codex-heard")}, {"glm-plan", filepath.Join(p.bin, "heard")}} {
		maker := seatOf(t, all, c.maker)
		t.Run(maker.Name, func(t *testing.T) {
			persons, events, runs := inInbox(r), len(r.Events(0)), r.Count()
			one, err := r.SitDown(maker, "You say how big it is.")
			if err != nil {
				t.Fatal(err)
			}
			defer one.End()
			if one.name != seatName+"1" {
				t.Errorf("it is called %s: the one before is still there", one.name)
			}
			r.mu.Lock()
			d := r.wantedLocked(one.name)
			me := Caller{ID: d.id, Name: one.name}
			r.mu.Unlock()
			if me.ID == itselfID {
				t.Error("it is Agenity itself")
			}

			type answer struct {
				words string
				err   error
			}
			got := make(chan answer, 1)
			ask := func(text string) {
				go func() { words, err := one.Ask(ctx, text); got <- answer{words, err} }()
				until(t, "it hears "+text, func() bool { return slices.Contains(p.linesOf(c.heard), one.name+": "+text) })
			}
			ask("Ticket 7 for " + maker.Name)
			if r.EndsTurn(me, "[3]") {
				t.Error("what it says goes to the person")
			}
			if is := <-got; is.words != "[3]" || is.err != nil {
				t.Errorf("it answers %q, %v", is.words, is.err)
			}
			ask("Once more, " + maker.Name)
			r.NoAnswer(me, "rate_limit", "You have hit your limit, bob@example.org")
			if is := <-got; is.err == nil || strings.Contains(is.err.Error(), "bob") {
				t.Errorf("when its model gives no answer: %q, %v", is.words, is.err)
			}

			// Nobody sees it.
			if _, info := r.Get(one.name); info != nil {
				t.Error("somebody can read its screen")
			}
			if _, info := r.GetByContextID(one.session); info != nil {
				t.Error("somebody can write to it")
			}
			if _, known := r.Standing(one.name); known {
				t.Error("somebody hears of it")
			}
			if is, _ := r.StandingOf(me); !is.Sits() || is.Itself() {
				t.Errorf("for itself it is %+v", is)
			}
			for _, info := range r.List() {
				if isSeat(info.Name) {
					t.Error("it is in the list")
				}
			}
			if n := r.Count(); n != runs {
				t.Errorf("%d run, and before it was %d", n, runs)
			}
			if kept, err := r.desiredRepo.List(ctx); err != nil || len(kept) != 0 {
				t.Errorf("it is stored: %+v, %v", kept, err)
			}

			// It is held.
			switch c.maker {
			case "":
				starts := p.lines("starts", one.name, "|")
				if s := starts[len(starts)-1]; !strings.Contains(s, "--tools  --permission-mode dontAsk") || !strings.Contains(s, "--system-prompt You say how big it is.") || strings.Contains(s, mayAll) {
					t.Errorf("Claude Code starts as %q", s)
				}
			case "chatgpt":
				settings := mustRead(t, filepath.Join(r.stateDir, "agents", one.name, "home", ".codex", "config.toml"))
				if !strings.Contains(settings, `enabled_tools = ["agenity.said"]`) || !strings.Contains(settings, codexHeld) {
					t.Errorf("Codex starts with\n%s", settings)
				}
			default:
				lines := p.lines("open-starts", one.name, "|")
				settings := mustRead(t, strings.Split(lines[len(lines)-1], "|")[1])
				if strings.Contains(settings, `"allow"`) || !strings.Contains(settings, `"*":"deny"`) && !strings.Contains(settings, `"*": "deny"`) || !strings.Contains(settings, "You say how big it is.") {
					t.Errorf("OpenCode starts with\n%s", settings)
				}
			}

			r.mu.Lock()
			d.spent = Spent{Calls: 2, In: 900, Cached: 100, Out: 30} // what our gate has counted
			r.mu.Unlock()
			if used := one.End(); used != (ledger.Tokens{Calls: 2, In: 900, Cached: 100, Out: 30}) {
				t.Errorf("it has used %+v", used)
			}
			until(t, "it is gone", func() bool { return !r.sits(one.name) })
			if _, err := one.Ask(ctx, "Are you there?"); err == nil {
				t.Error("one that is gone answers")
			}
			if got := inInbox(r) - persons; got > 0 {
				t.Errorf("the person reads %d messages of it", got)
			}
			if got := r.Events(0)[events:]; len(got) > 0 {
				t.Errorf("the events say %+v", got)
			}
		})
	}

	// One whose program never takes a message: whoever asks waits no longer than they want to.
	write(t, filepath.Join(p.bin, "opencode"), "#!/bin/sh\n[ \"$1\" = --version ] && { echo 2.6.7; exit 0; }\nexec sleep 600\n")
	one, err := r.SitDown(seatOf(t, all, "glm-plan"), "You say how big it is.")
	if err != nil {
		t.Fatal(err)
	}
	short, over := context.WithTimeout(ctx, 300*time.Millisecond)
	defer over()
	if words, err := one.Ask(short, "Ticket 7"); err == nil || !strings.Contains(err.Error(), "no answer in time") {
		t.Errorf("one that does not get ready says %q, %v", words, err)
	}
	one.End()
	until(t, "it is gone too", func() bool { return !r.sits(one.name) })

	if _, _, err := r.Spawn(SpawnSpec{Name: "Agenity-Seat-9", AgentSlug: "claude-code", Cwd: t.TempDir()}); err == nil {
		t.Error("another agent can take such a name")
	}
}

// Only a subscription with much room is asked that is for helpers.
func TestWhereSomebodyCanSit(t *testing.T) {
	p := newPlace(t)
	r, _ := choosing(t, p, nil)
	p.withPrograms(r)
	makers := func() (all []string) {
		for _, s := range r.seatsFor(Order{}, time.Now()) {
			if s.Name == "" || s.Account == "" || s.Model == "" || s.Program == "" {
				t.Errorf("half a seat: %+v", s)
			}
			all = append(all, s.Maker)
		}
		slices.Sort(all)
		return all
	}
	if got := makers(); !slices.Equal(got, []string{"", "", "chatgpt", "glm-plan", "kimi-plan"}) {
		t.Fatalf("somebody can sit at %q", got)
	}
	of, claude := map[string]string{}, []string{}
	for _, s := range r.seatsFor(Order{}, time.Now()) {
		if of[s.Maker] = s.Account; s.Maker == "" {
			claude = append(claude, s.Account)
		}
	}
	r.mu.Lock()
	r.shifts.Use = map[string]string{of["glm-plan"]: ForLeads, of["kimi-plan"]: ForItself}
	for _, account := range claude {
		r.shifts.meterOf(account).Five = quota{Seen: []reading{{At: time.Now(), Used: roomy}}, Reset: time.Now().Add(time.Hour)}
	}
	r.mu.Unlock()
	if got := makers(); !slices.Equal(got, []string{"chatgpt"}) {
		t.Errorf("one is for leads, one for itself and two are 60 per cent full, and somebody can sit at %q", got)
	}
}

// Poker is work of the project: it runs on what its work may run on, and on nobody else's subscription
// (docs/adr/0029, 6a). "work" is Ada's here and "newest" Grace's, and Eve has none.
func TestASeatRunsOnWhatTheWorkOfTheProjectMayRunOn(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	const repo = "https://git.example.org/crew/shop.git"
	for _, a := range []SpawnSpec{{Name: "a-hand", Team: "crew", Role: RoleWorker}, {Name: "boss", Team: "crew", Role: Role(RoleMemberOrchestrator), For: "p-1", ByPerson: true}} {
		h.start(h.r, a)
		h.r.mu.Lock()
		at := repo
		h.r.wantedLocked(a.Name).repo = &at
		h.r.mu.Unlock()
	}
	sits := func(when, want string) {
		t.Helper()
		var got []string
		for _, s := range h.r.SeatsFree("https://git.example.org/crew/shop", time.Now()) {
			got = append(got, s.Account)
			one, err := h.r.SitDown(s, "You say how big it is.")
			if err != nil {
				t.Errorf("%s: nobody can sit on %q: %v", when, s.Account, err)
				continue
			}
			h.r.mu.Lock()
			if on := h.r.wantedLocked(one.name).spec.ClaudeAccount; on != s.Account {
				t.Errorf("%s: whoever sits on %q runs on %q", when, s.Account, on)
			}
			h.r.mu.Unlock()
			one.End()
		}
		if is := strings.Join(got, ", "); is != want {
			t.Errorf("%s one can sit on %q, want %q", when, is, want)
		}
	}
	orders := func(person string) {
		h.r.mu.Lock()
		defer h.r.mu.Unlock()
		h.r.wantedLocked("boss").spec.For = person
	}
	sits("for Grace, who has ordered it,", "newest")
	orders("")
	sits("for Ada", "work")
	orders("p-2")
	sits("for Eve", "")
	h.lends(true)
	sits("for Eve, with what Grace has lent to the project,", "newest")
	if got := h.r.SeatsFree("https://git.example.org/crew/other", time.Now()); len(got) > 0 {
		t.Errorf("for a repository in which nobody works one can sit on %+v", got)
	}
}
