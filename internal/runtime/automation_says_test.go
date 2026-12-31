package runtime

import (
	"maps"
	"slices"
	"testing"
)

// The automations of a project rest when nobody is in it any more. So nobody may be overlooked, and what nobody can say is no
// answer.
func TestWhereSomebodyIs(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	is := func(name, repo string, spec SpawnSpec) *desired {
		spec.Name = name
		d := &desired{id: "id-" + name, repo: &repo, spec: spec}
		r.mu.Lock()
		defer r.mu.Unlock()
		r.desired[d.id] = d
		return d
	}
	want := func(want ...string) {
		t.Helper()
		if here, known := r.ReposHere(); !known || !slices.Equal(slices.Sorted(maps.Keys(here)), want) {
			t.Errorf("somebody is in %v, known: %v, and not in %q", here, known, want)
		}
	}
	want()
	is("mira", "https://git.example.org/crew/shop", SpawnSpec{Team: "shop", Role: RoleWorker}).stopped = true
	is("noor", "git@git.example.org:crew/bakery.git", SpawnSpec{Team: "bakery", Role: RoleWorker})
	is("omar", "", SpawnSpec{Team: "notes", Role: RoleWorker}) // in a folder without a repository
	is("keeps", "https://git.example.org/crew/old", SpawnSpec{Team: "old", Role: RoleShepherd})
	is("tries", "https://git.example.org/crew/try", SpawnSpec{Team: "try", Role: RoleWorker, trial: "x"})
	want("https://git.example.org/crew/bakery", "https://git.example.org/crew/shop")
	late := is("lina", "", SpawnSpec{Team: "farm", Role: RoleWorker})
	late.repo = nil // it has not begun yet
	if here, known := r.ReposHere(); known {
		t.Errorf("nobody knows where Lina works, and it says %v", here)
	}
	late.spec.RepoURL = "https://git.example.org/crew/farm.git"
	want("https://git.example.org/crew/bakery", "https://git.example.org/crew/farm", "https://git.example.org/crew/shop")
}
