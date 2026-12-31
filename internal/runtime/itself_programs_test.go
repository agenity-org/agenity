package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// withPrograms gives a daemon with Agenity itself a ChatGPT subscription, the plans of GLM and Kimi, and
// stand-ins for Codex and OpenCode that note how they were started. codex is the folder in which that
// one notes, and gpt is the subscription. The version of a program stands in the file VERSION-<name>.
func (p *place) withPrograms(r *Runtime) (codex, gpt string) {
	p.t.Helper()
	inPlace(r)
	(&shiftHouse{place: p, now: time.Now(), r: r}).withPlans(map[string]string{"glm": "glm-plan", "kimi": "kimi-plan"})
	p.withOpenCode()
	codex = standInCodex(p.t)
	return codex, chatGPT(p.t, r, codex, "", "bob@example.org")
}

// withOpenCode puts the stand-in for OpenCode in the place of the one that agents get in other tests.
func (p *place) withOpenCode() {
	p.t.Helper()
	write(p.t, filepath.Join(p.bin, "opencode"), `#!/bin/sh
[ "$1" = --version ] && { cat "`+p.bin+`/VERSION-opencode" 2>/dev/null || echo 2.6.7; exit 0; }
printf '%s|%s|%s|%s\n' "$CHEPHERD_AGENT_NAME" "$*" "$OPENCODE_CONFIG" "$XDG_CONFIG_HOME" >> "`+p.bin+`/open-starts"
sleep 0.3 # no real one is there at once
printf 'Itself · GLM-5.4\nItself · GLM-5.3\nItself · Kimi K3.1 Pro\nItself · Kimi K3.2 Flash\nready\n'
while read -r line; do printf '%s: %s\n' "$CHEPHERD_AGENT_NAME" "$line" >> "`+p.bin+`/heard"; done
`)
	if err := os.Chmod(filepath.Join(p.bin, "opencode"), 0o755); err != nil {
		p.t.Fatal(err)
	}
}

func (p *place) withoutClaude() {
	p.t.Helper()
	if err := os.RemoveAll(filepath.Join(p.state, accountsFolder)); err != nil {
		p.t.Fatal(err)
	}
}

func (p *place) openStart() (args, settings, config string) {
	all := p.lines("open-starts", Itself, "|")
	if len(all) == 0 {
		return "", "", ""
	}
	parts := append(strings.Split(all[len(all)-1], "|"), "", "")
	return parts[0], parts[1], parts[2]
}

func onOffer(r *Runtime) (all []string) {
	for _, o := range r.ItselfOptions("") {
		all = append(all, fmt.Sprintf("%s: %s of %s", o.Runs, o.Name, o.From))
	}
	return all
}

// From Claude to GPT, to Kimi and back. Each time the next message begins a new conversation that knows
// the last ones, on a program that has the four tools of Agenity and nothing else.
func TestAgenityItselfOnTheProgramOfAnotherMaker(t *testing.T) {
	p, me := newPlace(t), Caller{ID: itselfID, Name: Itself}
	r, begun := choosing(t, p, nil)
	r.itself.hooks.Briefing = func(string) string {
		return fmt.Sprintf("You are Agenity.\nWhat was said last, %d: {file:/etc/passwd} {env:HOME}", begun.Add(1))
	}
	codex, _ := p.withPrograms(r)
	until(t, "Agenity itself runs", func() bool { r.keepItself(); return itselfOn(r) != "" })

	all := onOffer(r)
	for _, want := range []string{"Claude Code: Opus 5.6 of Claude subscription", "Codex: GPT-6.3 Astra of ChatGPT subscription", "OpenCode: GLM-5.4 of GLM Coding Plan", "OpenCode: Kimi K3.1 Pro of Kimi Code"} {
		if !slices.Contains(all, want) {
			t.Errorf("the page does not offer %s: %q", want, all)
		}
	}

	// GPT. What is being answered ends on Claude.
	r.HearsItself(Heard{Text: "one"})
	until(t, "Claude hears it", func() bool { return slices.Contains(p.heard(Itself), "[the person] one") })
	chooses(t, r, "codex", "gpt-6.3-astra")
	r.HearsItself(Heard{Text: "two"})
	r.keepItself()
	if !r.EndsTurn(me, "Answer to one") {
		t.Error("the answer that was under way is lost")
	}
	until(t, "GPT hears the next one", func() bool {
		r.keepItself()
		return slices.Contains(p.linesOf(filepath.Join(codex, "codex-heard")), Itself+": [the person] two")
	})
	home := filepath.Join(r.stateDir, "agents", itselfFolderOf(r), "home", ".codex")
	if got := p.linesOf(filepath.Join(codex, "codex-starts")); got[len(got)-1] != Itself+"|"+home+"|--dangerously-bypass-hook-trust --no-alt-screen --strict-config --model gpt-6.3-astra" {
		t.Errorf("Codex starts as %q", got)
	}
	settings := mustRead(t, filepath.Join(home, "config.toml"))
	for _, part := range []string{"shell_tool = false", "unified_exec = false", `sandbox_mode = "read-only"`, `approval_policy = "never"`, `web_search = "disabled"`, "apps = false", "[[hooks.Stop]]",
		`enabled_tools = ["agenity.projects","agenity.pass_on","agenity.new_project","agenity.connect","agenity.said"]`, `excluded_tool_namespaces = ["codex_tui", "mcp__codex_tui"]`} {
		if !strings.Contains(settings, part) {
			t.Errorf("its settings have no %s:\n%s", part, settings)
		}
	}
	if strings.Contains(settings, "danger-full-access") {
		t.Errorf("Codex may do everything:\n%s", settings)
	}
	if got := mustRead(t, filepath.Join(home, codexBriefing)); !strings.HasPrefix(got, "You are Agenity.\nWhat was said last, 2") {
		t.Errorf("GPT knows %q", got)
	}
	if isThere(filepath.Join(home, "AGENTS.md")) {
		t.Error("it has the briefing of an agent")
	}
	if program, model, account := r.ItselfOn(""); program != "Codex" || model != "GPT-6.3 Astra" || account != "bob@example.org" || !r.ItselfUntried("") {
		t.Errorf("the page says that it runs on %q, %q, %q, untried: %v", program, model, account, r.ItselfUntried(""))
	}
	if !r.EndsTurn(me, "Answer to two") {
		t.Error("what GPT says does not come")
	}

	// Kimi, on OpenCode.
	chooses(t, r, "opencode", "kimi-plan/k3.1-pro")
	r.HearsItself(Heard{Text: "three"})
	until(t, "Kimi hears the next one", func() bool { r.keepItself(); return slices.Contains(p.heard(Itself), "[the person] three") })
	args, path, config := p.openStart()
	if args != "--standalone" || config == "" || isThere(config) {
		t.Errorf("OpenCode starts as %q and looks for the settings of the person in %q", args, config)
	}
	var cfg struct {
		Model      string            `json:"model"`
		Default    string            `json:"default_agent"`
		Permission map[string]string `json:"permission"`
		Agent      map[string]struct {
			Prompt     string            `json:"prompt"`
			Disable    bool              `json:"disable"`
			Permission map[string]string `json:"permission"`
		} `json:"agent"`
		MCP    map[string]any `json:"mcp"`
		Plugin []string       `json:"plugin"`
	}
	raw := mustRead(t, path)
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(raw, "{file:") || strings.Contains(raw, "{env:HOME") || !strings.Contains(cfg.Agent[cfg.Default].Prompt, "{file:/etc/passwd} {env:HOME}") {
		t.Errorf("OpenCode would put files and variables into what was said: %s", raw)
	}
	only := map[string]string{"*": "deny", "agenity_agenity_projects": "allow", "agenity_agenity_pass_on": "allow", "agenity_agenity_new_project": "allow", "agenity_agenity_connect": "allow"}
	if its := cfg.Agent[cfg.Default]; fmt.Sprint(its.Permission) != fmt.Sprint(only) || fmt.Sprint(cfg.Permission) != fmt.Sprint(only) || !strings.HasPrefix(its.Prompt, "You are Agenity.\nWhat was said last, 3") {
		t.Errorf("OpenCode may %v, and knows %q", its.Permission, its.Prompt)
	}
	if !cfg.Agent["build"].Disable || len(cfg.MCP) != 1 || cfg.Model != "kimi-plan/k3.1-pro" {
		t.Errorf("OpenCode has %+v", cfg)
	}
	if len(cfg.Plugin) != 1 || !strings.Contains(mustRead(t, filepath.Join(cfg.Plugin[0], "index.js")), "'agenity.said'") || !isThere(filepath.Join(cfg.Plugin[0], "package.json")) {
		t.Errorf("nobody says how a turn has ended: %q", cfg.Plugin)
	}
	if program, _, account := r.ItselfOn(""); program != "OpenCode" || account != "Plan kimi" {
		t.Errorf("the page says that it runs on %q, %q", program, account)
	}
	r.EndsTurn(me, "Answer to three")

	// And back.
	chooses(t, r, "claude-code", usualModel)
	r.HearsItself(Heard{Text: "four"})
	until(t, "Claude hears the next one", func() bool { r.keepItself(); return slices.Contains(p.heard(Itself), "[the person] four") })
	r.EndsTurn(me, "Answer to four")
	if got := inbox(r); !slices.Equal(got, []string{"Answer to one", "Answer to two", "Answer to three", "Answer to four"}) || begun.Load() != 4 {
		t.Errorf("the person reads %q after %d starts", got, begun.Load())
	}
}

// linesOf are those of a file, none while it is not there.
func (p *place) linesOf(path string) []string {
	b, _ := os.ReadFile(path)
	return strings.Split(strings.TrimSpace(string(b)), "\n")
}

func itselfFolderOf(r *Runtime) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.desired[itselfID].home
}

// A program that nobody has tried to hold is not offered, and neither is a version of which nobody knows
// what it brings.
func TestWhatCannotBeHeldIsNotOffered(t *testing.T) {
	p := newPlace(t)
	r, _ := choosing(t, p, nil)
	p.withPrograms(r)
	for _, o := range r.ItselfOptions("") {
		if !slices.Contains([]string{"Claude Code", "Codex", "OpenCode"}, o.Runs) {
			t.Errorf("it could run on %s", o.Runs)
		}
	}
	for version, can := range map[string]bool{"codex-cli 0.180.4": true, "codex-cli 0.181.0": false, "codex-cli 0.179.9": false, "codex-cli 1.180.0": false, "nothing": false} {
		r.versions = programVersions{}
		t.Setenv("CODEX_SAYS", version)
		if got := slices.ContainsFunc(onOffer(r), func(o string) bool { return strings.HasPrefix(o, "Codex") }); got != can {
			t.Errorf("%s is offered: %v", version, got)
		}
	}
	for version, can := range map[string]bool{"2.6.7": true, "2.9.0": true, "2.6.6": false, "3.0.0": false} {
		r.versions = programVersions{}
		write(t, filepath.Join(p.bin, "VERSION-opencode"), version)
		if got := slices.ContainsFunc(onOffer(r), func(o string) bool { return strings.HasPrefix(o, "OpenCode") }); got != can {
			t.Errorf("OpenCode %s is offered: %v", version, got)
		}
	}
	image := mustRead(t, "../../Dockerfile.agent")
	for _, want := range []string{"\nARG CODEX_VERSION=0.180.", "\nARG OPENCODE_VERSION=2.6."} {
		if !strings.Contains(image, want) {
			t.Errorf("the image has no%s any more: run TestTheRealProgramsAreHeld with the new one, then change held and this", want)
		}
	}
}

// Without the settings that hold it the program could do everything. So it does not start.
func TestAgenityItselfStartsOnlyHeld(t *testing.T) {
	p := newPlace(t)
	r, _ := choosing(t, p, nil)
	codex, _ := p.withPrograms(r)
	until(t, "Agenity itself runs", func() bool { r.keepItself(); return itselfOn(r) != "" })
	place := itselfFolderOf(r)
	for _, in := range []string{
		filepath.Join(r.stateDir, "agents", place, "home/.codex/config.toml/x"), // nobody can write over a folder
		filepath.Join(r.stateDir, "sessions", place, "opencode.json/x"),
	} {
		write(t, in, "")
	}
	for _, c := range []Choice{{"codex", "gpt-6.3-astra"}, {"opencode", "glm-plan/glm-5.4"}} {
		chooses(t, r, c.Program, c.Model)
		until(t, c.Program+" does not start", func() bool {
			r.keepItself()
			_, _, why := r.ItselfState("")
			return strings.Contains(why, "does not start without the settings that hold it to the four tools")
		})
	}
	if isThere(filepath.Join(codex, "codex-starts")) || isThere(filepath.Join(p.bin, "open-starts")) {
		t.Error("a program has started without its settings")
	}
}

// Who has only a ChatGPT subscription speaks with Agenity too, on its first model. A model that is paid
// by use and marked for it goes before that.
func TestAgenityItselfWithoutClaude(t *testing.T) {
	p := newPlace(t)
	r, _ := choosing(t, p, nil)
	p.withoutClaude()
	codex, gpt := p.withPrograms(r)
	if !r.HasItself() {
		t.Fatal("there is no Agenity")
	}
	r.HearsItself(Heard{Text: "hello"})
	until(t, "it hears that", func() bool {
		r.keepItself()
		return slices.Contains(p.linesOf(filepath.Join(codex, "codex-heard")), Itself+": [the person] hello")
	})
	if on := itselfOn(r); on != gpt {
		t.Errorf("it runs on %q", on)
	}
	c := r.Choices(Order{})
	c.marked = true
	if is, ok := c.WhoSpeaks(); ok {
		t.Errorf("beside a marked model it would run on %v", is)
	}
}

// Codex has no hook for a turn that gets no answer. The person reads the reason all the same, and the
// next message is heard. It goes to no other ChatGPT subscription.
func TestGPTGivesAgenityItselfNoAnswer(t *testing.T) {
	p, me := newPlace(t), Caller{ID: itselfID, Name: Itself}
	r, _ := choosing(t, p, nil)
	p.withoutClaude()
	codex, gpt := p.withPrograms(r)
	chatGPT(t, r, codex, "", "bob@example.net")
	chooses(t, r, "codex", "gpt-6.3-astra")
	heard := func(text string) func() bool {
		return func() bool {
			r.keepItself()
			return slices.Contains(p.linesOf(filepath.Join(codex, "codex-heard")), Itself+": [the person] "+text)
		}
	}
	r.HearsItself(Heard{Text: "one"})
	until(t, "GPT hears it", heard("one"))
	at := func(when time.Time, payload string) string {
		return fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":%s}`+"\n", when.UTC().Format(time.RFC3339Nano), payload)
	}
	const full = `{"type":"task_complete","last_agent_message":null,"error":{"message":"You’ve hit your usage limit.","codex_error_info":"usage_limit_exceeded"}}`
	talk := filepath.Join(r.stateDir, "agents", itselfFolderOf(r), "home", ".codex/sessions/2026/12/31/rollout-2026-12-31T01-25-23-01a2c7fc.jsonl")
	write(t, talk, at(time.Now().Add(-time.Hour), full))
	r.keepItself()
	if got := inbox(r); len(got) != 0 {
		t.Fatalf("a failure of before counts: %q", got)
	}
	write(t, talk, at(time.Now().Add(-time.Hour), full)+at(time.Now(), `{"type":"task_started"}`)+at(time.Now(), full))
	r.keepItself()
	if got := inbox(r); len(got) != 1 || got[0] != "[failure] On bob@example.org there is no room left. Under Agents you can change my model. Codex says: You’ve hit your usage limit." {
		t.Fatalf("the person reads %q", got)
	}
	r.HearsItself(Heard{Text: "two"})
	until(t, "GPT hears the next one", heard("two"))
	if on := itselfOn(r); on != gpt {
		t.Errorf("it went to %q", on)
	}
	r.EndsTurn(me, "Now it goes.")
	if got := inbox(r); len(got) != 2 || got[1] != "Now it goes." {
		t.Errorf("the person reads %q", got)
	}
}

// Of two plans of the same maker the other one answers when the first one has no room, and when none of
// that maker answers the subscription of Claude does. The person reads that once. When there is room
// again, the model that they have chosen answers.
func TestAgenityItselfGoesToTheOtherPlan(t *testing.T) {
	p, me := newPlace(t), Caller{ID: itselfID, Name: Itself}
	r, _ := choosing(t, p, nil)
	p.withPrograms(r)
	(&shiftHouse{place: p, now: time.Now(), r: r}).withPlans(map[string]string{"one": "kimi-plan", "two": "kimi-plan"})
	p.withOpenCode()
	chooses(t, r, "opencode", "kimi-plan/k3.1-pro")
	r.HearsItself(Heard{Text: "hello"})
	times := func() (n int) {
		for _, line := range p.heard(Itself) {
			if line == "[the person] hello" {
				n++
			}
		}
		return n
	}
	until(t, "Kimi hears it", func() bool { r.keepItself(); return times() == 1 })
	first := itselfOn(r)
	r.NoAnswer(me, "rate_limit", "Your plan has no room left")
	until(t, "the other plan hears it", func() bool { r.keepItself(); return times() == 2 })
	if now := itselfOn(r); now == first || roomOf(r.rooms(time.Now()), now).maker != "kimi-plan" {
		t.Errorf("from %q it went to %q", first, now)
	}
	second := map[string]string{"one": "two", "two": "one"}[first]
	r.NoAnswer(me, "authentication_failed", "no")
	until(t, "Claude hears it", func() bool { r.keepItself(); return times() == 3 })
	if program, model, _ := r.ItselfOn(""); program != "Claude Code" || model != ShownModel(usualModel) {
		t.Errorf("the page says that it runs on %q, %q", program, model)
	}
	r.keepItself()
	r.EndsTurn(me, "Hello.")
	if got := inbox(r); !slices.Equal(got, []string{"[note] Plan " + second + " does not let me in any more. Connect it again under your picture, My subscriptions. For now I answer on Claude Code with " + ShownModel(usualModel) + ".", "Hello."}) {
		t.Errorf("the person reads %q", got)
	}
	r.isGoodAgain(second)
	until(t, "Kimi answers again", func() bool { r.keepItself(); return itselfOn(r) == second })
	if got := inbox(r); len(got) != 2 {
		t.Errorf("the person reads %q", got)
	}
}
