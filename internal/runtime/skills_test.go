package runtime

import (
	"strings"
	"testing"
)

// What a lead chooses for a helper is in its briefing, for each kind of program, and also when
// the daemon was started again.
func TestAnAgentHasTheSkillsThatWereChosenForIt(t *testing.T) {
	r := planHouse(t)
	info, _, err := r.Spawn(SpawnSpec{Name: "first", AgentSlug: "coder", Team: "x", Cwd: t.TempDir(), ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "house/small"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("first") })
	first := Caller{ID: info.AgentID, Name: "first"}
	helper := func(name string, skills ...string) error {
		_, _, err := r.SpawnFor(first, SpawnSpec{Name: name, AgentSlug: "coder", Team: "x", Skills: skills, StatSheet: AgentStatSheet{ModelTier: "house/small"}})
		if err == nil {
			t.Cleanup(func() { _ = r.Stop(name) })
		}
		return err
	}
	for say, skills := range map[string][]string{
		"at most 3":         {"tdd", "debugging", "api-design", "planning"},
		"no \"juggling\"":   {"juggling"},
		"\"tdd\" stands":    {"tdd", "tdd"},
		"no \"team-orchest": {"team-orchestration"}, // it is for the lead
	} {
		if err := helper("refused", skills...); err == nil || !strings.Contains(err.Error(), say) {
			t.Errorf("%v: %v, want it refused with %q", skills, err, say)
		}
	}
	if err := helper("one", "tdd", "debugging"); err != nil {
		t.Fatal(err)
	}

	r.mu.Lock()
	d := r.wantedLocked("one")
	row, err := r.rowLocked(d)
	r.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(row.Spec), `"skills":["tdd","debugging"]`) {
		t.Errorf("the row of the agent has no skills: %s", row.Spec)
	}

	for _, program := range []string{"claude-code", "opencode"} {
		for _, short := range []bool{false, true} {
			spec := r.asItIs(SpawnSpec{Name: "one", AgentSlug: program})
			all := ""
			for at, text := range briefingFiles(spec, nil, "", short) {
				if program != "claude-code" || strings.Contains(at, "skills/") {
					all += at + "\n" + text
				}
			}
			for _, want := range []string{"name: tdd\n", "smallest failing test", "name: debugging\n"} {
				if n := strings.Count(all, want); n != 1 {
					t.Errorf("%s, short %v: %q stands %d times in its briefing", program, short, want, n)
				}
			}
			if strings.Contains(all, "name: api-design\n") {
				t.Errorf("%s: it has a skill that nobody chose", program)
			}
		}
	}
	if got := sharedHomeBriefing(r.asItIs(SpawnSpec{Name: "one", AgentSlug: "claude-code"}), nil); !strings.Contains(got, "smallest failing test") {
		t.Error("Claude Code in the home of the daemon has no skill")
	}
}
