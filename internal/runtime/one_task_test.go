package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/rights"
)

// An agent with one task is held as a seat is, and has the tools that read its project and the one with which it
// says what came out: on each of the programs. When it is gone, nothing of it is here.
func TestAnAgentForOneTask(t *testing.T) {
	const repo = "https://git.example.org/crew/shop"
	p := newPlace(t)
	r, _ := choosing(t, p, nil)
	codex, _ := p.withPrograms(r)
	ctx, end := context.WithTimeout(t.Context(), 60*time.Second)
	defer end()
	if err := r.Opens(Caller{ID: p.start(r, SpawnSpec{Name: "reads"}).AgentID, Name: "reads"}, []string{""}); err != nil {
		t.Fatal(err)
	}
	all := r.seatsFor(Order{}, time.Now())
	for _, c := range []struct{ maker, heard string }{{"", filepath.Join(p.bin, "heard")}, {"chatgpt", filepath.Join(codex, "codex-heard")}, {"glm-plan", filepath.Join(p.bin, "heard")}} {
		seat := seatOf(t, all, c.maker)
		t.Run(seat.Name, func(t *testing.T) {
			var said []Reported
			var did []string
			one, err := r.BeginTask(OneTask{Repo: repo, Choice: Choice{seat.Program, seat.Model}, Account: seat.Account, Briefing: "You look once.", Kinds: []string{"ticket"},
				Report: func(is Reported) error { said = append(said, is); return nil }, Did: func(what string) { did = append(did, what) }})
			if err != nil {
				t.Fatal(err)
			}
			if one.name != taskName+"1" || one.On() == "" || !strings.Contains(one.On(), seat.Name) {
				t.Errorf("%s works on %q", one.name, one.On())
			}
			me := Caller{ID: one.id, Name: one.name}
			answer := make(chan string, 1)
			go func() { words, _ := one.Ask(ctx, "Look now, "+seat.Name); answer <- words }()
			until(t, "it hears its task", func() bool { return slices.Contains(p.linesOf(c.heard), one.name+": Look now, "+seat.Name) })

			is, _ := r.StandingOf(me)
			if !is.Sits() || !slices.Equal(is.Tools(), taskTools) || !slices.Equal(is.Says(), []string{"ticket"}) || r.TicketRepo(is) != repo {
				t.Errorf("for itself it is %+v in %q", is, r.TicketRepo(is))
			}
			if got := r.ReadAlong(me); len(got) > 0 {
				t.Errorf("what it says can go to everybody, and it gets the documents that only %q may read", got)
			}
			if r.HearsFrom(me, "reads") == nil {
				t.Error("what it says can go to everybody, and it hears an agent that has read what only one person may")
			}
			if len(r.TicketRepos()) > 0 {
				t.Error("it counts as one who works there")
			}
			if err := r.Reports(me, Reported{Kind: "ticket", Text: "x"}); err != nil || len(said) != 1 {
				t.Errorf("it reports %v: %+v", err, said)
			}
			if r.DoesInTask(me, "search"); len(did) != 1 {
				t.Errorf("its steps are %v", did)
			}
			if err := r.Reports(Caller{ID: itselfID}, Reported{}); err == nil {
				t.Error("somebody else reports in its place")
			}
			r.EndsTurn(me, "Done.")
			if got := <-answer; got != "Done." {
				t.Errorf("its last words are %q", got)
			}

			home := filepath.Join(r.stateDir, "agents", one.home)
			switch c.maker {
			case "":
				starts := p.lines("starts", one.name, "|")
				if s := starts[len(starts)-1]; !strings.Contains(s, "--tools  --permission-mode dontAsk --allowedTools mcp__agenity__* --strict-mcp-config") || strings.Contains(s, mayAll) {
					t.Errorf("Claude Code starts as %q", s)
				}
			case "chatgpt":
				settings := mustRead(t, filepath.Join(home, "home", ".codex", "config.toml"))
				if !strings.Contains(settings, `enabled_tools = ["agenity.search","agenity.fetch","agenity.related","agenity.tickets","agenity.ticket","agenity.report","agenity.said"]`) || !strings.Contains(settings, codexHeld) {
					t.Errorf("Codex starts with\n%s", settings)
				}
				talk := filepath.Join(home, "home", ".codex", "sessions", "2026", "12", "31")
				if err := os.MkdirAll(talk, 0o700); err != nil {
					t.Fatal(err)
				}
				write(t, filepath.Join(talk, "rollout-2026-12-31T10-00-00-x.jsonl"), `{"type":"event_msg","payload":{"type":"token_count","info":null}}
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":900,"output_tokens":100,"total_tokens":1000}}}}
{"type":"event_msg","payload":{"type":"token_count","info":{"total_token_usage":{"input_tokens":1900,"output_tokens":200,"total_tokens":2100}}}}
`)
				if tokens, _ := one.Used(); tokens != 2100 {
					t.Errorf("Codex has used %d tokens", tokens)
				}
			default:
				lines := p.lines("open-starts", one.name, "|")
				settings := mustRead(t, strings.Split(lines[len(lines)-1], "|")[1])
				if strings.Count(settings, `"allow"`) != 2*len(taskTools) || !strings.Contains(settings, "agenity_agenity_report") {
					t.Errorf("OpenCode starts with\n%s", settings)
				}
			}
			signIn := r.signInFolder(seat.Account)
			before, _ := os.ReadDir(signIn)
			one.End()
			until(t, "it is gone", func() bool { return !r.sits(one.name) })
			for _, at := range []string{home, filepath.Join(r.stateDir, "sessions", one.home)} {
				if isThere(at) {
					t.Errorf("%s is left", at)
				}
			}
			if after, _ := os.ReadDir(signIn); len(after) != len(before) {
				t.Errorf("of the sign-in there were %v, and now %v", before, after)
			}
			if kept, err := r.desiredRepo.List(ctx); err != nil || len(kept) != 1 || kept[0].Name != "reads" {
				t.Errorf("it is stored: %+v, %v", kept, err)
			}
		})
	}
}

// It runs on what is its owner's, also when others with a subscription are in the project. "work" is Ada's here
// and "newest" Grace's, and Eve has none.
func TestATaskRunsOnlyOnWhatIsItsOwners(t *testing.T) {
	h := newShiftHouse(t)
	h.owned()
	claude := h.r.ableAt("", false).helper
	on := func(person, account string) (string, error) {
		task := OneTask{Person: person, Repo: "https://git.example.org/crew/shop", Account: account, Report: func(Reported) error { return nil }}
		if account != "" {
			task.Choice = Choice(claude)
		}
		one, err := h.r.BeginTask(task)
		if err != nil {
			return "", err
		}
		defer one.End()
		return one.Account, nil
	}
	if got, err := on("", ""); got != "work" || err != nil {
		t.Errorf("that of the first person runs on %q, %v", got, err)
	}
	if got, err := on("p-1", ""); got != "newest" || err != nil {
		t.Errorf("that of Grace runs on %q, %v", got, err)
	}
	if got, err := on("p-1", "work"); err == nil {
		t.Errorf("Grace takes the subscription of Ada: %q", got)
	}
	h.inBook(rights.Who{Person: "p-1", May: rights.Orders}, rights.Who{Person: "p-2", May: rights.Orders})
	if got, err := on("p-2", ""); !errors.As(err, new(NoRoom)) {
		t.Errorf("that of Eve, who has none, runs on %q, %v", got, err)
	}
	h.r.mu.Lock()
	for _, account := range []string{"work", "newest"} {
		h.r.shifts.meterOf(account).Five = quota{Seen: []reading{{At: time.Now(), Used: 100}}, Reset: time.Now().Add(time.Hour)}
	}
	h.r.mu.Unlock()
	if got, err := on("", ""); !errors.As(err, new(NoRoom)) {
		t.Errorf("one on a full plan runs on %q, %v", got, err)
	}
}
