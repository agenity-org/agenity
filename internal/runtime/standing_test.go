package runtime

import (
	"slices"
	"strings"
	"testing"
	"time"
)

// Rights follow from what a role counts as. Only names that are known give any.
func TestWhatARoleCountsAs(t *testing.T) {
	for role, want := range map[Role]MembershipRole{
		"shepherd": "shepherd", " Shepherd ": "shepherd",
		"orchestrator": "orchestrator", "tech-lead": "orchestrator", "scrum-master": "orchestrator", "Tech-Lead": "orchestrator",
		"reviewer": "reviewer", "reviewer-economics": "reviewer", "code-reviewer": "reviewer", "security-engineer": "reviewer",
		"tester": "tester", "qa-engineer": "tester", "architect": "architect",
		"": "worker", "worker": "worker", "generalist": "worker", "product-owner": "worker", "reviewers": "worker", "co-orchestrator": "worker",
		"ѕhepherd": "worker", // with a Cyrillic letter
	} {
		if got := KindOf(role); got != want {
			t.Errorf("%q counts as %s, want %s", role, got, want)
		}
		if got := Leads(role); got != (want == "shepherd" || want == "orchestrator") {
			t.Errorf("%q leads: %v", role, got)
		}
	}
}

// What an agent is counts from the moment its start begins until somebody stops it,
// also while it waits, and it holds for that agent and not for its name.
func TestTheStandingOfAnAgent(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	spec := SpawnSpec{Name: "boss", Team: "crew", Role: "tech-lead", Member: true, AgentSlug: "claude-code", Cwd: p.folder}
	d, err := r.reserve(spec) // it is being started
	ok(t, err)
	if s, known := r.Standing("boss"); !known || s.Team != "crew" || !s.Leads() || s.Off {
		t.Errorf("while it starts: %+v, %v", s, known)
	}
	r.giveBack("boss", "", d, true)
	r.starts.Done()
	if s, known := r.Standing("boss"); known {
		t.Errorf("after a start that failed: %+v", s)
	}

	p.start(r, spec)
	join(t, r, "boss", "guests", "tester", "")
	kid, _, err := r.SpawnFor("boss", SpawnSpec{Name: "kid", AgentSlug: "claude-code"})
	ok(t, err)
	check := func(when string, r *Runtime, started bool) {
		t.Helper()
		boss, _ := r.Standing("boss")
		teams := slices.Sorted(slices.Values(boss.Teams))
		if got := strings.Join(teams, " "); boss.Team != "crew" || got != "crew guests" || !boss.Is(RoleMemberTester) || !boss.Is(RoleMemberOrchestrator) || boss.Is(RoleMemberShepherd) || !boss.Leads() {
			t.Errorf("%s: boss is %+v", when, boss)
		}
		kid, known := r.Standing("kid")
		if !known || kid.Leads() || boss.Started(kid) != started || kid.Started(boss) || boss.Started(boss) || kid.Started(kid) {
			t.Errorf("%s: kid is %+v, boss started it: %v, want %v", when, kid, boss.Started(kid), started)
		}
	}
	check("they run", r, true)
	if _, err := r.Restart("boss"); err != nil {
		t.Fatal(err)
	}
	check("boss was restarted", r, true)
	if _, info := r.Get("kid"); info.AgentID != kid.AgentID {
		t.Errorf("kid is another one: %+v", info)
	}
	r.Shutdown(5 * time.Second)

	check("they wait", p.next(), true)
	r = p.daemon()
	comeBack(t, r, 2)
	check("they came back", r, true)
	ok(t, r.Stop("boss"))
	if s, known := r.Standing("boss"); known {
		t.Errorf("boss was stopped: %+v", s)
	}
	p.start(r, SpawnSpec{Name: "boss", Team: "crew"})
	boss, _ := r.Standing("boss")
	if kid, _ := r.Standing("kid"); boss.Leads() || len(boss.Teams) != 1 || boss.Started(kid) {
		t.Errorf("a new one with the name: %+v", boss)
	}
	// Two that nobody knows more of have nothing to do with each other.
	if (Standing{}).Started(Standing{}) {
		t.Error("nobody started somebody")
	}
}
