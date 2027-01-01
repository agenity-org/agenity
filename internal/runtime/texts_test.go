package runtime

import (
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/texts"
)

// What a person writes under Rules is what an agent reads, with what stands at the marks, in the project for which it was written.
func TestAnAgentReadsTheTextOfThePerson(t *testing.T) {
	r := planHouse(t)
	someLead(t, r)
	team := r.info[r.byName["lead"]].Team
	reads := func(name string) string {
		return renderAgentClaudeMD(r.asItIs(SpawnSpec{Name: name, AgentSlug: "coder"}), nil)
	}
	was := reads("lead")
	for _, want := range []string{"## How you work together", "## You lead this work", "`agenity.ask` is for what you need"} {
		if !strings.Contains(was, want) {
			t.Errorf("as shipped it reads no %q:\n%s", want, was)
		}
	}
	textIs(t, r, team, texts.Everybody, "## Here\n\nStop after {red-checks} red checks. {merging}")
	textIs(t, r, "another", texts.Lead, "Lead: {goal}")
	now := reads("lead")
	if !strings.Contains(now, "## Here\n\nStop after 3 red checks. `agenity.merge` brings") || strings.Contains(now, "## How you work together") || !strings.Contains(now, "## You lead this work") {
		t.Errorf("it reads\n%s", now)
	}
	textIs(t, r, team, texts.Lead, "Lead: {goal}")
	if now = reads("lead"); strings.Contains(now, "## You lead this work") || !strings.Contains(now, "Lead: ") || strings.Contains(now, "{goal}") {
		t.Errorf("it reads\n%s", now)
	}
}

// What persons had written before there were rules for it is taken over: that about the place once, those of the projects from their files.
// What the rules say is brought to the file of a project, when it is another one there.
func TestTheTextsOfBefore(t *testing.T) {
	r := planHouse(t)
	someLead(t, r)
	team := r.info[r.byName["lead"]].Team
	_, _, err := r.CreateTeam(team, "", "")
	ok(t, err)
	book := ruled(t, r)
	ok(t, r.changeSetup(func(s *Setup) error { s.About = "We speak English."; return nil }))
	for n, want := range []string{"We speak English.", ""} {
		got := ""
		ok(t, r.PlaceOfBefore(func(text string) error { got = text; return nil }))
		if got != want {
			t.Errorf("the %d. time: %q", n+1, got)
		}
	}

	takes := func(project, text string) error { return book.TakesText(t.Context(), project, texts.Project, text) }
	file := func(want string) {
		t.Helper()
		if _, is, err := r.TeamText(team); err != nil || !strings.Contains(is, want) {
			t.Errorf("its file has %q, %v, and not %q", is, err, want)
		}
	}
	r.materializeTeamCanon(team)
	ok(t, r.ProjectsSay(takes))
	if own := r.ProjectOwnText(team); book.Text(team, texts.Project) != "" || own == "" || strings.Contains(own, teamTextEnd) {
		t.Errorf("what Agenity wrote itself is a rule now, %q, or is not shown: %q", book.Text(team, texts.Project), own)
	}
	ok(t, r.SetTeamText(team, "Be kind."), r.ProjectsSay(takes))
	if got := book.Text(team, texts.Project); got != "Be kind." || r.ProjectOwnText(team) != "" {
		t.Errorf("the rule says %q", got)
	}
	textIs(t, r, team, texts.Project, "Be quick.")
	file("Be kind.")
	ok(t, r.ProjectsSay(takes))
	file("Be quick.")
	ok(t, r.ProjectSays(team, ""))
	file("lead")
}
