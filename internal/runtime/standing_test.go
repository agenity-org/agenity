package runtime

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// What an agent was in a team goes with that team: it has the rights of a role only where
// it is.
func TestARoleGoesWithItsTeam(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	_, _, err := r.CreateTeam("crew", "", TopologyMesh)
	ok(t, err)
	p.start(r, SpawnSpec{Name: "looks", Team: "crew", Role: "reviewer"})
	p.start(r, SpawnSpec{Name: "boss", Team: "crew", Role: "tech-lead"})
	is := func(when, name, teams, roles string) {
		t.Helper()
		for _, r := range []*Runtime{r, p.next()} {
			s, _ := r.Standing(name)
			got := ""
			for i, role := range slices.Sorted(slices.Values(s.Roles)) {
				got += strings.Repeat(" ", min(i, 1)) + string(role)
			}
			if in := strings.Join(slices.Sorted(slices.Values(s.Teams)), " "); in != teams || got != roles {
				t.Errorf("%s: %s is in %q as %q, want %q as %q", when, name, in, got, teams, roles)
			}
		}
	}
	is("at first", "looks", "crew", "reviewer")
	is("at first", "boss", "crew", "tech-lead")
	join(t, r, "looks", "others", "", "")
	join(t, r, "boss", "others", "orchestrator", "")
	is("added to another one", "looks", "crew others", "reviewer worker")
	is("added to another one", "boss", "crew others", "orchestrator tech-lead")
	if !r.LeaveTeam("looks", "crew") || !r.LeaveTeam("boss", "crew") {
		t.Error("they cannot be taken out of the team of their start")
	}
	is("moved", "looks", "others", "worker")
	is("moved", "boss", "others", "orchestrator")
	join(t, r, "looks", "crew", "", "")
	is("in the old team again", "looks", "crew others", "worker")
	if !r.LeaveTeam("looks", "crew") {
		t.Error("looks was not in it")
	}
	is("out of it again", "looks", "others", "worker")
	ok(t, r.DeleteTeam("", "crew"))
	is("the old team is gone", "boss", "others", "orchestrator")
	if !r.LeaveTeam("looks", "others") || !r.LeaveTeam("boss", "others") {
		t.Error("they were not in it")
	}
	is("in none", "looks", "", "worker")
	is("in none", "boss", "", "worker")
	join(t, r, "boss", "crew", "", "")
	is("in a new one with the old name", "boss", "crew", "worker")
	// The same when its first team is deleted while it leads another one.
	_, _, err = r.CreateTeam("fourth", "", TopologyMesh)
	ok(t, err)
	p.start(r, SpawnSpec{Name: "lent", Team: "fourth", Role: "reviewer"})
	join(t, r, "lent", "others", "orchestrator", "")
	is("in two", "lent", "fourth others", "orchestrator reviewer")
	ok(t, r.DeleteTeam("", "fourth"))
	is("its first team is gone", "lent", "others", "orchestrator")
	join(t, r, "lent", "fourth", "", "")
	is("in a new one with that name", "lent", "fourth others", "orchestrator worker")
}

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
	kid, _, err := r.SpawnFor(Caller{Name: "boss"}, SpawnSpec{Name: "kid", AgentSlug: "claude-code"})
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
	if _, err := r.Restart(Doer{}, "boss"); err != nil {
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

// A person can rename an agent in the moment in which it starts another one. The new one is
// its own all the same, and not that of an agent that has the old name by now.
func TestARenamedAgentStartsItsOwn(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	folders := []string{t.TempDir(), t.TempDir()}
	by := Caller{Name: "boss", ID: p.start(r, SpawnSpec{Name: "boss", Team: "crew", Cwd: folders[0]}).AgentID}
	ok(t, r.Rename(Doer{}, "boss", "chief"))
	p.start(r, SpawnSpec{Name: "boss", Team: "others", Cwd: folders[1]})
	kid, _, err := r.SpawnFor(by, SpawnSpec{Name: "kid", AgentSlug: "claude-code"})
	ok(t, err)
	chief, _ := r.Standing("chief")
	boss, _ := r.Standing("boss")
	if its, _ := r.Standing("kid"); !chief.Started(its) || boss.Started(its) || kid.Cwd != folders[0] {
		t.Errorf("chief started it: %v, boss: %v, it works in %s", chief.Started(its), boss.Started(its), kid.Cwd)
	}
	if me, known := r.StandingOf(by); !known || me.Team != "crew" {
		t.Errorf("the caller is %+v, %v", me, known)
	}
	// Of an agent that is gone nothing starts any more: the new one would be nobody's.
	ok(t, r.Stop("chief"))
	if _, known := r.StandingOf(by); known {
		t.Error("it is still there")
	}
	if _, _, err := r.SpawnFor(by, SpawnSpec{Name: "late", AgentSlug: "claude-code", Cwd: folders[0]}); err == nil || !strings.Contains(err.Error(), `there is no agent "boss" any more`) {
		t.Errorf("the answer is %v", err)
	}
	if _, known := r.Standing("late"); known {
		t.Error("it was started")
	}
}

// before makes the saved agents what 0.11.0 wrote: it had no "out".
func (p *place) before() {
	p.t.Helper()
	rows, _ := p.saved()
	for _, row := range rows {
		var spec map[string]any
		ok(p.t, json.Unmarshal(row.Spec, &spec))
		delete(spec, "out")
		row.Spec, _ = json.Marshal(spec)
	}
	ok(p.t, p.store.DesiredAgents().Change(p.t.Context(), persistence.DesiredChange{SaveAgents: rows}))
}

// To add an agent to another team takes it out of none, whether or not it has a membership
// in the team of its start. The shepherd that Agenity starts by itself has none, and
// neither has an agent that another one started.
func TestAnAgentThatIsAddedToATeamStaysInItsOwn(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "shepherd", Team: "default", Role: RoleShepherd})
	p.start(r, SpawnSpec{Name: "boss", Team: "crew", Role: "scrum-master", Member: true})
	_, _, err := r.SpawnFor(Caller{Name: "boss"}, SpawnSpec{Name: "kid", AgentSlug: "claude-code", Team: "crew", Role: "reviewer", Cwd: p.folder})
	ok(t, err)
	check := func(when string, want map[string]string) {
		t.Helper()
		for name, want := range want {
			s, _ := r.Standing(name)
			slices.Sort(s.Teams)
			slices.Sort(s.Roles)
			if got := fmt.Sprint(s.Teams, s.Roles); got != want {
				t.Errorf("%s: %s is in %s, want %s", when, name, got, want)
			}
			if name == "kid" && slices.Contains(s.Teams, "crew") && listed(r, name) != "crew "+string(s.Roles[0]) {
				t.Errorf("%s: the list shows kid as %q", when, listed(r, name))
			}
			for _, team := range []string{"default", "crew", "product"} {
				if in := slices.Contains(r.TeamMembers(team), name); in != slices.Contains(s.Teams, team) {
					t.Errorf("%s: %s in %s: %v, and it is in %s", when, name, team, in, s.Teams)
				}
			}
		}
	}
	again := func(old bool) {
		t.Helper()
		r.Shutdown(5 * time.Second)
		if old {
			p.before()
		}
		r = p.daemon()
		comeBack(t, r, 3)
	}
	first := map[string]string{"shepherd": "[default] [shepherd]", "kid": "[crew] [reviewer]"}
	for _, role := range []MembershipRole{"shepherd", "worker"} {
		check("at first", first)
		join(t, r, "shepherd", "product", role, "")
		join(t, r, "kid", "product", "worker", "")
		both := map[string]string{"shepherd": "[default product] [shepherd]", "kid": "[crew product] [reviewer worker]"}
		if role == "worker" {
			both["shepherd"] = "[default product] [shepherd worker]"
		}
		check("in two", both)
		again(false)
		check("in two, after a restart", both)
		again(true)
		check("in two, after an update", both)
		if !r.LeaveTeam("shepherd", "product") || !r.LeaveTeam("kid", "product") {
			t.Error("they were not in it")
		}
		check("out of the second", first)
		again(false)
		check("out of the second, after a restart", first)
	}
	// A tool moves it: out of its own team, and it stays in the second one.
	join(t, r, "kid", "product", "worker", "")
	ok(t, r.Assign("kid", "third", "tester"))
	check("moved by a tool", map[string]string{"kid": "[product third] [tester worker]"})
	ok(t, r.Assign("kid", "crew", ""))
	check("moved back by a tool", map[string]string{"kid": "[crew product] [worker]"})
	if !r.LeaveTeam("kid", "crew") {
		t.Error("kid was not in it")
	}
	check("moved", map[string]string{"kid": "[product] [worker]"})
	again(false)
	check("moved, after a restart", map[string]string{"kid": "[product] [worker]"})
	// The team of its start may be one that nobody made. When it stays there it is a team.
	p.start(r, SpawnSpec{Name: "alone", Team: "own", Role: "tester"})
	join(t, r, "alone", "product", "orchestrator", "")
	ok(t, r.Assign("alone", "third", ""))
	check("moved out of the second, a team that nobody made", map[string]string{"alone": "[own third] [tester worker]"})
	if now, then := teams(r)["own"], teams(p.next())["own"]; now != "hub:alone tester" || now != then {
		t.Errorf("the team is %q, and %q after a restart", now, then)
	}
	ok(t, r.Stop("alone"))
	// What a person took from it does not come back when it is moved.
	p.start(r, SpawnSpec{Name: "lowered", Team: "own", Role: "reviewer"})
	join(t, r, "lowered", "own", "worker", "")
	p.start(r, SpawnSpec{Name: "taken", Team: "own", Role: "reviewer"})
	if !r.LeaveTeam("taken", "own") {
		t.Error("it cannot be taken out")
	}
	for _, name := range []string{"lowered", "taken"} {
		join(t, r, name, "product", "orchestrator", "")
		ok(t, r.Assign(name, "third", ""))
	}
	check("two moved by a tool", map[string]string{"lowered": "[own third] [worker]", "taken": "[third] [worker]"})
	ok(t, r.Assign("taken", "own", ""), r.Assign("lowered", "own", ""))
	check("two moved back by a tool", map[string]string{"lowered": "[own] [worker]", "taken": "[own] [worker]"})
	ok(t, r.Stop("lowered"), r.Stop("taken"))
	// Its new team gets the name of the old one: what it was there does not come back.
	if !r.LeaveTeam("boss", "crew") {
		t.Error("boss was not in it")
	}
	ok(t, r.DeleteTeam("", "crew"), r.UpdateTeam("product", "crew", ""))
	check("moved, and the name came after it", map[string]string{"kid": "[crew] [worker]"})
}

// 0.11.0 and before wrote the same of an agent that a person had moved, of one that a tool
// had, and of one that was only added to a second team. So an update takes none of them out
// of a team, and a person can do it afterwards.
func TestAnUpdateTakesNoAgentOutOfATeam(t *testing.T) {
	for what, c := range map[string]struct{ row, teams, own, roles, leaves, then string }{
		"moved by a person":         {`"team":"crew","role":"worker","other_teams":[{"team":"product","role":"tester"}]`, "crew product", "product tester", "tester worker", "crew", "product tester"},
		"moved by a tool":           {`"team":"third","role":"worker","other_teams":[{"team":"crew","role":"reviewer"}]`, "crew third", "crew reviewer", "reviewer worker", "crew", "third worker"},
		"moved by a tool, a role":   {`"team":"third","role":"tester","other_teams":[{"team":"crew","role":"reviewer"}]`, "crew third", "third tester", "reviewer tester", "third", "crew reviewer"},
		"started without a team":    {`"team":"default","role":"worker","other_teams":[{"team":"crew","role":"worker"}]`, "crew default", "crew worker", "worker", "default", "crew worker"},
		"started by another, 0.10":  {`"team":"crew","role":"worker","other_teams":[{"team":"product","role":"worker"}]`, "crew product", "product worker", "worker", "product", "crew worker"},
		"started by another, 0.11":  {`"team":"crew","role":"worker","started_by":"boss","other_teams":[{"team":"product","role":"worker"}]`, "crew product", "crew worker", "worker", "product", "crew worker"},
		"a lead now, 0.11":          {`"team":"crew","role":"worker","started_by":"boss","other_teams":[{"team":"product","role":"tech-lead"}]`, "crew product", "product tech-lead", "tech-lead worker", "crew", "product tech-lead"},
		"a reviewer that was added": {`"team":"crew","role":"reviewer","started_by":"boss","other_teams":[{"team":"product","role":"worker"}]`, "crew product", "crew reviewer", "reviewer worker", "crew", "product worker"},
		"a member of both":          {`"team":"crew","role":"reviewer","member":"reviewer","other_teams":[{"team":"product","role":"worker"}]`, "crew product", "crew reviewer", "reviewer worker", "crew", "product worker"},
	} {
		t.Run(what, func(t *testing.T) {
			p := newPlace(t)
			ok(t, p.store.DesiredAgents().Change(t.Context(), persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{{
				AgentID: "id-of-a", Name: "a", CreatedAt: time.Now(), Spec: []byte(`{"agent":"claude-code","home":"a",` + c.row + `}`)}}}))
			is := func(when string, r *Runtime, teams, own, roles string) {
				t.Helper()
				s, _ := r.Standing("a")
				slices.Sort(s.Teams)
				slices.SortFunc(s.Roles, func(a, b Role) int { return strings.Compare(string(a), string(b)) })
				if got := strings.Trim(fmt.Sprint(s.Teams), "[]"); got != teams || s.Team+" "+string(s.Role) != own || roles != "" && strings.Trim(fmt.Sprint(s.Roles), "[]") != roles {
					t.Errorf("%s: it is in %q, its own is %q %q, its roles are %q, want %q, %q and %q", when, got, s.Team, s.Role, s.Roles, teams, own, roles)
				}
			}
			r := p.next()
			is("after the update", r, c.teams, c.own, c.roles)
			if what == "moved by a person" && in(r, "a", "crew") != "a worker" { // else the page has no button to take it out
				t.Errorf("as a member of crew it is %q", in(r, "a", "crew"))
			}
			join(t, r, "a", "another", "", "") // that saves it
			if !r.LeaveTeam("a", "another") {
				t.Error("it was not in another one")
			}
			r = p.next()
			is("after another start", r, c.teams, c.own, c.roles)
			if what == "a lead now, 0.11" { // the page has no button for crew then: a person adds it, and has one
				if m := r.ListMemberships("a", "crew"); len(m) != 0 {
					t.Errorf("it is a member of crew: %+v", m[0])
				}
				join(t, r, "a", "crew", "", "")
			}
			if !r.LeaveTeam("a", c.leaves) {
				t.Errorf("it cannot be taken out of %s", c.leaves)
			}
			team, _, _ := strings.Cut(c.then, " ")
			is("taken out", r, team, c.then, "")
			is("taken out, after another start", p.next(), team, c.then, "")
		})
	}
}
