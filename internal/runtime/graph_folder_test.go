package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// All files of the folder are read and copied for a code graph. So the folder has
// to be a repository, and nobody's home.
func TestACodeGraphIsMadeInARepositoryOnly(t *testing.T) {
	top, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	at := func(path string) string { return filepath.Join(top, path) }
	for _, dir := range []string{
		"people/me/.git", // the settings of a person, kept in git
		"people/me/plain", "people/me/repo/.git", "people/me/repo/pkg/deep", "people/me/tree/pkg",
		"people/me/state/.git", "people/me/state/workspaces/clone/.git", "people/me/state/workspaces/clone/pkg", "people/me/state/workspaces/empty",
		"people/.git", "around/.git", "around/pkg", "around/state/workspaces/clone/.git", "around/state/workspaces/empty", "links",
	} {
		if err := os.MkdirAll(at(dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, at("people/me/tree/.git"), "gitdir: elsewhere\n")
	for link, to := range map[string]string{"links/repo": "people/me/repo", "links/me": "people/me", "links/plain": "people/me/plain"} {
		if err := os.Symlink(at(to), at(link)); err != nil {
			t.Fatal(err)
		}
	}
	const home, own, none = "the home of the person", "Agenity's own data", "no git repository"
	for _, on := range []struct {
		home, state string
		folders     map[string]string // the folder of the graph, or what the error says
	}{
		{"people/me", "people/me/state", map[string]string{
			"people/me": home, "people": home, ".": home, "links/me": home,
			"people/me/plain": none, "links/plain": none,
			"people/me/repo": "people/me/repo", "people/me/repo/pkg/deep": "people/me/repo/pkg/deep", "links/repo/pkg": "people/me/repo/pkg",
			"people/me/tree/pkg":                   "people/me/tree/pkg",
			"people/me/state/workspaces/clone":     "people/me/state/workspaces/clone",
			"people/me/state/workspaces/clone/pkg": "people/me/state/workspaces/clone/pkg",
			"people/me/state/workspaces/empty":     none, "people/me/state/workspaces": none, "people/me/state": own,
		}},
		{"links/me", "around/state", map[string]string{ // a home that is a link
			"people/me": home, "people": home, "links/me": home, "people/me/plain": none, "people/me/repo": "people/me/repo",
			"around": own, "around/pkg": "around/pkg",
			"around/state/workspaces/clone": "around/state/workspaces/clone", "around/state/workspaces/empty": none,
		}},
	} {
		t.Setenv("HOME", at(on.home))
		r := &Runtime{stateDir: at(on.state)}
		for dir, want := range on.folders {
			got, err := r.GraphFolder(at(dir))
			if want == home || want == own || want == none {
				if err == nil || !strings.Contains(err.Error(), want) {
					t.Errorf("home %s, a graph of %s: %q, %v; want: %s", on.home, dir, got, err, want)
				}
			} else if err != nil || got != at(want) {
				t.Errorf("home %s, a graph of %s: %q, %v; want %s", on.home, dir, got, err, want)
			}
		}
	}
}
