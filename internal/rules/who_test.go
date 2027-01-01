package rules

import (
	"context"
	"errors"
	"maps"
	"slices"
	"testing"

	"github.com/agenity-org/agenity/internal/persistence"
)

// kept is a repository in the memory. With broken set nothing can be written.
type kept struct {
	rows   map[place]persistence.RuleRow
	broken bool
}

func (k *kept) Rules(context.Context) ([]persistence.RuleRow, error) {
	return slices.Collect(maps.Values(k.rows)), nil
}

func (k *kept) ChangeRules(_ context.Context, set, gone []persistence.RuleRow) error {
	if k.broken {
		return errors.New("the disk is full")
	}
	for _, one := range gone {
		delete(k.rows, place{one.Area, one.Project, one.Key})
	}
	for _, one := range set {
		k.rows[place{one.Area, one.Project, one.Key}] = one
	}
	return nil
}

func (k *kept) RenameRules(_ context.Context, was, now string) error {
	for at, one := range k.rows {
		if at.project == was {
			delete(k.rows, at)
			at.project, one.Project = now, now
			k.rows[at] = one
		}
	}
	return nil
}

func (k *kept) EndRules(_ context.Context, project string) error {
	maps.DeleteFunc(k.rows, func(at place, _ persistence.RuleRow) bool { return at.project == project })
	return nil
}

func open(t *testing.T) (*Book, *kept) {
	t.Helper()
	repo := &kept{rows: map[place]persistence.RuleRow{}}
	b, err := Open(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	return b, repo
}

func give(t *testing.T, b *Book, project string, crew Crew, work, id, part, last string) {
	t.Helper()
	if err := b.Give(context.Background(), "p-ben", project, crew, work, id, part, last); err != nil {
		t.Fatalf("%s of %s in %q: %v", part, id, work, err)
	}
}

func back(t *testing.T, b *Book, project string, crew Crew, work, id string) {
	t.Helper()
	if err := b.Back(context.Background(), project, crew, work, id); err != nil {
		t.Fatal(err)
	}
}

func parts(r Row) map[string]string {
	all := map[string]string{}
	for id, one := range r.Cells {
		if one.Part != "" {
			all[id] = one.Part
		}
	}
	return all
}

func is(t *testing.T, what string, r Row, want map[string]string) {
	t.Helper()
	if got := parts(r); !maps.Equal(got, want) {
		t.Errorf("%s: %v, and it is %v", what, got, want)
	}
}

var shop = Crew{
	{ID: "l1", Name: "Mia", Leads: true, Roles: []string{"architect", "tech-lead", "scrum-master"}},
	{ID: "b1", Name: "Ben", Roles: []string{"backend-developer"}},
	{ID: "r1", Name: "Ada", Roles: []string{"code-reviewer", "qa-engineer"}},
}

func TestShippedEachWorkHasOneLastWord(t *testing.T) {
	var none *Book
	for _, at := range []struct {
		project string
		crew    Crew
	}{{"", nil}, {"shop", nil}, {"shop", shop}, {"shop", shop[1:]}, {"shop", Crew{{ID: "x", Name: "Zoe"}}}} {
		for _, r := range none.Rows(at.project, at.crew) {
			if last := r.Who(hasLast); len(last) != 1 {
				t.Errorf("%q with %d agents: the last word have %v", r.Work.Name, len(at.crew), last)
			}
			for id, one := range r.Cells {
				if one.Own != nil || one.Part != one.Base {
					t.Errorf("%q is as shipped, and %s says it was set: %+v", r.Work.Name, id, one)
				}
			}
		}
	}
	is(t, "the roles", none.Of("", nil, MergeIt), map[string]string{"tech-lead": "AR", "scrum-master": "I", "devops-sre": "I", "qa-engineer": "C", "code-reviewer": "C"})
	is(t, "the agents have the parts of their roles", none.Of("shop", shop, MergeIt), map[string]string{"l1": "AR", "r1": "C"})
	is(t, "the last word of a role that nobody carries falls to who leads", none.Of("shop", Crew{shop[1], {ID: "l2", Leads: true}}, MergeIt), map[string]string{"l2": "A"})
	is(t, "and without anybody who leads to the person", none.Of("shop", shop[1:], MergeIt), map[string]string{"person": "A", "r1": "C"})
}

func TestTheLastWordGoesFromOneToAnother(t *testing.T) {
	b, repo := open(t)
	give(t, b, "", nil, MergeIt, "code-reviewer", "AR", "")
	want := map[string]string{"tech-lead": "R", "scrum-master": "I", "devops-sre": "I", "qa-engineer": "C", "code-reviewer": "AR"}
	is(t, "given to the reviewer", b.Of("", nil, MergeIt), want)
	err := b.Give(context.Background(), "p-ben", "", nil, MergeIt, "code-reviewer", "R", "")
	if why := Refusal(""); !errors.As(err, &why) {
		t.Errorf("the last word was taken away without an heir: %v", err)
	}
	is(t, "and it stays", b.Of("", nil, MergeIt), want)
	give(t, b, "", nil, MergeIt, "code-reviewer", "C", "qa-engineer")
	is(t, "with an heir", b.Of("", nil, MergeIt), map[string]string{"tech-lead": "R", "scrum-master": "I", "devops-sre": "I", "qa-engineer": "A", "code-reviewer": "C"})
	if c := b.Of("", nil, MergeIt).Cells["code-reviewer"]; c.Own != nil {
		t.Errorf("it is as shipped again, and is marked: %+v", c.Own)
	}
	give(t, b, "", nil, MergeIt, "tech-lead", "AR", "")
	is(t, "and home", b.Of("", nil, MergeIt), parts((*Book)(nil).Of("", nil, MergeIt)))
	if len(repo.rows) != 0 {
		t.Errorf("all is as shipped, and this is kept: %v", repo.rows)
	}
	for _, no := range [][3]string{{"cook", "tech-lead", "R"}, {MergeIt, "tech-lead", "X"}, {MergeIt, "", "R"}, {MergeIt, "a/b", "R"}, {MergeIt, "@l1", "R"}} {
		if err := b.Give(context.Background(), "", "", nil, no[0], no[1], no[2], ""); err == nil {
			t.Errorf("%v was taken", no)
		}
	}
	if err := b.Give(context.Background(), "", "shop", shop, MergeIt, "tech-lead", "R", ""); err == nil {
		t.Error("a role is no agent of the project")
	}
}

func TestTheNearestLayerHolds(t *testing.T) {
	b, repo := open(t)
	give(t, b, "", nil, MergeIt, "code-reviewer", "AR", "")
	is(t, "from the organization", b.Of("shop", shop, MergeIt), map[string]string{"l1": "R", "r1": "AR"})
	give(t, b, "shop", shop, MergeIt, "b1", "AR", "")
	is(t, "the project has its own", b.Of("shop", shop, MergeIt), map[string]string{"l1": "R", "r1": "R", "b1": "AR"})
	is(t, "which no other project has", b.Of("other", shop, MergeIt), map[string]string{"l1": "R", "r1": "AR"})
	one := b.Of("shop", shop, MergeIt).Cells["b1"]
	if one.Base != "" || one.Own == nil || one.Own.By != "p-ben" || one.Own.Was != "" || one.Own.At.IsZero() {
		t.Errorf("who set it stands there: %+v", one)
	}
	if n := b.Set("shop", shop); n != 2 {
		t.Errorf("two were set: %d", n)
	}
	again, err := Open(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	is(t, "after a restart", again.Of("shop", shop, MergeIt), map[string]string{"l1": "R", "r1": "R", "b1": "AR"})
	b.Renamed("shop", "store")
	is(t, "under another name", b.Of("store", shop, MergeIt), map[string]string{"l1": "R", "r1": "R", "b1": "AR"})
	is(t, "without the one who had it", b.Of("store", Crew{shop[0], shop[2]}, MergeIt), map[string]string{"l1": "R", "r1": "AR"})
	back(t, b, "store", shop, MergeIt, "b1")
	is(t, "back gives it to who had it", b.Of("store", shop, MergeIt), map[string]string{"l1": "R", "r1": "AR"})
	give(t, b, "store", shop, TestFirst, Person, "AR", "")
	give(t, b, "store", shop, "code", "r1", "C", "")
	b.Ends("store")
	if got := b.Projects(); len(got) != 0 {
		t.Errorf("the project is gone, and has rules: %v", got)
	}
	give(t, b, "", nil, "code", "qa-engineer", "C", "")
	back(t, b, "", nil, "", "")
	if len(repo.rows) != 0 {
		t.Errorf("all back, and this is left: %v", repo.rows)
	}
}

func TestBeforeThereAreAgentsAProjectHasTheRoles(t *testing.T) {
	b, _ := open(t)
	give(t, b, "shop", nil, MergeIt, "code-reviewer", "AR", "")
	is(t, "for the roles", b.Of("shop", nil, MergeIt), map[string]string{"tech-lead": "R", "scrum-master": "I", "devops-sre": "I", "qa-engineer": "C", "code-reviewer": "AR"})
	is(t, "and then for those who carry them", b.Of("shop", shop, MergeIt), map[string]string{"l1": "R", "r1": "AR"})
	if b.Set("shop", shop) != 2 {
		t.Error("they are set there too")
	}
	give(t, b, "shop", nil, WriteStories, Person, "", "product-owner")
	is(t, "the person gave it away", b.Of("shop", shop, WriteStories), map[string]string{"l1": "A", "r1": "C"})
}

func TestNothingGoesLiveWithoutAPerson(t *testing.T) {
	b, _ := open(t)
	for _, no := range [][3]string{{"devops-sre", "AR", ""}, {"devops-sre", "A", ""}, {Person, "I", "devops-sre"}, {Person, "", ""}} {
		if err := b.Give(context.Background(), "", "", nil, PutLive, no[0], no[1], no[2]); err == nil {
			t.Errorf("%v was taken", no)
		}
	}
	give(t, b, "", nil, PutLive, "code-reviewer", "R", "")
	give(t, b, "", nil, PutLive, Person, "AR", "")
	if r := b.Of("", nil, PutLive); r.Part("code-reviewer") != "R" || r.Part(Person) != "AR" {
		t.Errorf("who does it is theirs to say: %v", parts(r))
	}
}

func TestWhoMay(t *testing.T) {
	b, repo := open(t)
	may := func(what string, crew Crew, want ...string) {
		t.Helper()
		var got []string
		for _, one := range shop {
			if b.Of("shop", crew, MergeIt).May(one.ID) {
				got = append(got, one.ID)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s: %v may, and it is %v", what, got, want)
		}
	}
	may("shipped", shop, "l1")
	may("nobody leads and nobody has it to do", shop[1:], "l1", "b1", "r1")
	give(t, b, "shop", shop, MergeIt, "r1", "AR", "")
	may("the reviewer too", shop, "l1", "r1")
	give(t, b, "shop", shop, MergeIt, "l1", "I", "")
	may("the reviewer alone", shop, "r1")
	give(t, b, "shop", shop[1:], MergeIt, Person, "A", "")
	give(t, b, "shop", shop[1:], MergeIt, "r1", "", "")
	may("the person has said that it is theirs", shop[1:])
	repo.broken = true
	if err := b.Give(context.Background(), "", "shop", shop, MergeIt, "b1", "AR", ""); err == nil {
		t.Error("it could not be written down, and says it was")
	}
	may("and then nothing has changed", shop[1:])
}
