package mcpserver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/persistence/sqlite"
	"github.com/agenity-org/agenity/internal/runtime"
)

// An agent puts something into the Library of its own project, and its next version. What a person has asked for is shown to
// them at once. A key goes nowhere, and another project has nothing of it.
func TestAnAgentPutsSomethingIntoTheLibrary(t *testing.T) {
	newRuntime(t) // the stand-in of a program, and a home of its own
	store, err := sqlite.NewStore(t.Context(), filepath.Join(t.TempDir(), "agenity.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	rt, err := runtime.NewWithStore(t.TempDir(), store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	base, dir := serve(t, New(rt)), inRepo(t, "https://git.example.org/crew/shop.git")
	hand := at(t, rt, base, "hand", runtime.RoleWorker, dir)
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	page := func(words string) string {
		return "<!doctype html><html><head><title>Sales</title></head><body><h1>Sales</h1><p>" + words + "</p></body></html>"
	}
	type said struct {
		ID, Title, Kind, Note string
		Version               int
	}

	put("sales.html", page("All three shops."))
	var first, next, same said
	ok(t, hand, "artifact", map[string]any{"file": "sales.html", "title": "What we sold", "asked": "true"}, &first)
	if !strings.HasPrefix(first.ID, "art-") || first.Version != 1 || first.Kind != "page" || !strings.Contains(first.Note, "sees it now") {
		t.Fatalf("%+v", first)
	}
	if got := rt.ForYou().Waiting(foryou.Look); len(got) != 1 || got[0].Artifact == nil || got[0].Artifact.ID != first.ID || got[0].From != "hand" {
		t.Errorf("the person sees %+v", got)
	}
	ok(t, hand, "artifact", map[string]any{"file": "sales.html"}, &same)
	if same.ID != first.ID || same.Version != 1 || !strings.Contains(same.Note, "nothing was added") {
		t.Errorf("the same once more: %+v", same)
	}
	put("better.html", page("All four shops."))
	ok(t, hand, "artifact", map[string]any{"files": []any{map[string]any{"path": "better.html"}, "gone.png"}, "replaces": first.ID, "says": "The new shop is in it."}, &next)
	if next.ID != first.ID || next.Version != 2 || !strings.Contains(next.Note, "gone.png: there is no such file") || !strings.Contains(next.Note, "sees it now") {
		t.Errorf("the next version: %+v", next)
	}
	if got := rt.ForYou().Waiting(foryou.Look); len(got) != 1 || got[0].Artifact.Version != 2 || got[0].Text != "The new shop is in it." {
		t.Errorf("the person is asked about %+v", got)
	}

	put("notes.md", "# Access\n\nThe password: hunter2-hunter2-hunter2\n")
	fails(t, hand, "artifact", map[string]any{"file": "notes.md"}, "looks like a password")
	fails(t, hand, "artifact", map[string]any{"title": "Nothing"}, "file is needed")
	fails(t, hand, "artifact", map[string]any{"file": "gone.png"}, "Nothing was put in", "gone.png")
	put("other.html", page("Something else."))
	fails(t, hand, "artifact", map[string]any{"file": "other.html", "replaces": "What nobody knows"}, "is no “What nobody knows”")

	all, err := rt.Artifacts().List(t.Context(), artifacts.Query{Teams: []string{"crew"}})
	if err != nil || len(all) != 1 || all[0].Title != "What we sold" || all[0].Version != 2 || all[0].Program != "telling" {
		t.Errorf("in the Library lies %+v, %v", all, err)
	}
}

// Without a database there is no Library, and the agent hears that.
func TestWithoutADatabaseNothingIsKept(t *testing.T) {
	rt := newRuntime(t)
	dir := t.TempDir()
	hand := at(t, rt, serve(t, New(rt)), "hand", runtime.RoleWorker, dir)
	if err := os.WriteFile(filepath.Join(dir, "sales.html"), []byte("<h1>Sales</h1>"), 0o600); err != nil {
		t.Fatal(err)
	}
	fails(t, hand, "artifact", map[string]any{"file": "sales.html"}, "there is none here")
}
