package runtime

import (
	"fmt"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/fit"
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
		"no \"token-econom": {"token-economy"}, // it comes with the role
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
			head := "### skill: " // within a longer text, and at the top of a file of its own
			if program == "claude-code" {
				head = "name: "
			}
			for _, want := range []string{head + "tdd\n", "smallest test that shows", head + "debugging\n"} {
				if n := strings.Count(all, want); n != 1 {
					t.Errorf("%s, short %v: %q stands %d times in its briefing", program, short, want, n)
				}
			}
			if strings.Contains(all, head+"api-design\n") {
				t.Errorf("%s: it has a skill that nobody chose", program)
			}
		}
	}
	if got := sharedHomeBriefing(r.asItIs(SpawnSpec{Name: "one", AgentSlug: "claude-code"}), nil); !strings.Contains(got, "smallest test that shows") {
		t.Error("Claude Code in the home of the daemon has no skill")
	}
}

// An agent of a person gets the skills that its roles name, each in the version that its model
// needs, and what is about Agenity on every model. What good work has every one of them reads.
func TestTheSkillsOfARoleFollowTheModel(t *testing.T) {
	r := planHouse(t)
	for _, skill := range []string{"tdd", "debugging"} {
		if err := r.ChooseSkillFit(skill, "", "house/big", fit.None); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.ChooseSkillFit("debugging", "coder", "small", fit.Light); err != nil {
		t.Fatal(err)
	}
	for _, wrong := range []string{"token-economy", "juggling"} {
		if r.ChooseSkillFit(wrong, "", "house/big", fit.None) == nil {
			t.Errorf("a person can take away %s", wrong)
		}
	}
	for model, want := range map[string]string{"house/small": "tdd debugging token-economy", "house/big": "token-economy"} {
		name := strings.TrimPrefix(model, "house/")
		if _, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "coder", Cwd: t.TempDir(), ByPerson: true, Carries: []string{"frontend-developer", "finance-manager"}, StatSheet: AgentStatSheet{ModelTier: model}}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = r.Stop(name) })
		spec := r.asItIs(SpawnSpec{Name: name, AgentSlug: "coder"})
		var got []string
		for _, one := range spec.skills {
			got = append(got, one.ID)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s has the skills %q, want %q", model, got, want)
		}
		if len(spec.roles) != 2 {
			t.Errorf("%s has the roles %v", model, spec.roles)
		}
		text := rolesText(spec)
		if !strings.Contains(text, "- Test first: Each change of behaviour has a test") || strings.Contains(text, "Review of a change:") {
			t.Errorf("%s reads this about good work: %s", model, text)
		}
		if model == "house/small" && (spec.skills[1].EffectiveBody() != spec.skills[1].Light || spec.skills[0].EffectiveBody() == spec.skills[0].Light) {
			t.Errorf("%s has the texts %+v", model, spec.skills)
		}
		want = strings.Replace(want, "debugging", "debugging (light)", 1)
		if _, info := r.Get(name); info == nil || strings.Join(BuildPeerAgentCard(info).Skills, " ") != want {
			t.Errorf("%s: its card shows %+v, want %q", model, info, want)
		}
	}
	if r.CheckRoles([]string{"juggler"}) == nil {
		t.Error("a role that there is not")
	}
}

// A lead that says nothing about skills gives those of the roles. It can name others, or say
// that it wants none.
func TestAHelperGetsTheSkillsOfItsRolesByItself(t *testing.T) {
	r := planHouse(t)
	info, _, err := r.Spawn(SpawnSpec{Name: "lead", AgentSlug: "coder", Team: "x", Role: Role(RoleMemberOrchestrator), Cwd: t.TempDir(), ByPerson: true, Goal: "Make it faster", StatSheet: AgentStatSheet{ModelTier: "house/small"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("lead") })
	for i, c := range []struct {
		model  string
		skills []string
		want   string
	}{
		{"house/small", nil, "tdd debugging"},
		{"house/small", []string{"planning"}, "planning"},
		{"house/small", []string{}, ""},
	} {
		name := fmt.Sprintf("h%d", i)
		_, _, err := r.SpawnFor(Caller{ID: info.AgentID, Name: "lead"}, SpawnSpec{Name: name, AgentSlug: "coder", Carries: []string{"frontend-developer"}, Skills: c.skills, StatSheet: AgentStatSheet{ModelTier: c.model}})
		if err != nil {
			t.Fatal(name, err)
		}
		t.Cleanup(func() { _ = r.Stop(name) })
		if _, got := r.Get(name); strings.Join(got.Skills, " ") != c.want {
			t.Errorf("with %#v on %s it has %q, want %q", c.skills, c.model, got.Skills, c.want)
		}
	}
}
