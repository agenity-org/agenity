package runtime

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
)

// A person can move an agent and give it another name while one of its calls is under way.
// It is the same agent after both: it is in its new team with its role there, what it
// starts is its own, and a repository that nobody trusts yet is asked about all the same.
func TestAnAgentThatIsRenamedAndMoved(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	work := t.TempDir()
	inner := filepath.Join(work, "inner")
	write(t, filepath.Join(inner, ".git", "HEAD"), "ref: refs/heads/main\n")
	write(t, filepath.Join(inner, ".claude", "settings.json"), `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"x"}]}]}}`)
	by := Caller{Name: "boss", ID: p.start(r, SpawnSpec{Name: "boss", Team: "crew", Role: "tech-lead", Cwd: work}).AgentID}
	join(t, r, "boss", "others", "reviewer", "")
	ok(t, r.Rename("boss", "chief"))
	if !r.LeaveTeam("chief", "crew") {
		t.Fatal("it was not in its first team")
	}
	p.start(r, SpawnSpec{Name: "boss", Team: "crew", Role: "tech-lead", Cwd: t.TempDir()})

	me, known := r.StandingOf(by)
	if !known || me.Team != "others" || !slices.Equal(me.Teams, []string{"others"}) || me.Leads() || !me.Is(RoleMemberReviewer) {
		t.Errorf("the caller is %+v, %v", me, known)
	}
	kid := SpawnSpec{Name: "kid", AgentSlug: "claude-code", Cwd: inner, Team: me.Team}
	var asks *NotTrusted
	if _, _, err := r.SpawnFor(by, kid); !errors.As(err, &asks) || asks.Folder != inner {
		t.Fatalf("it starts one in a repository that nobody trusts: %v", err)
	}
	if _, known := r.Standing("kid"); known {
		t.Error("the new one is there all the same")
	}
	ok(t, r.TrustFolder(inner))
	_, _, err := r.SpawnFor(by, kid)
	ok(t, err)
	for when, r := range map[string]*Runtime{"now": r, "after a new start": p.next()} {
		its, _ := r.Standing("kid")
		chief, _ := r.Standing("chief")
		boss, _ := r.Standing("boss")
		if !chief.Started(its) || boss.Started(its) || its.Team != "others" {
			t.Errorf("%s: chief started it: %v, the new boss: %v, it is in %q", when, chief.Started(its), boss.Started(its), its.Team)
		}
		if chief.Team != "others" || chief.Leads() || !boss.Leads() {
			t.Errorf("%s: chief is %+v, the new boss %+v", when, chief, boss)
		}
	}
}
