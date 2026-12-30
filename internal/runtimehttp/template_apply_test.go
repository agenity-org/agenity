package runtimehttp

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The agents of a saved team work without asking. When their folder cannot be
// made, none may start, and least of all in the home of the person.
func TestSavedTeamNeedsItsFolder(t *testing.T) {
	s, _, state := bareServer(t)
	other := filepath.Join(state, "workspaces", "embedded-other")
	for _, d := range []string{other, filepath.Join(state, "catalog")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for path, text := range map[string]string{
		filepath.Join(other, "note.txt"):             "mine",
		filepath.Join(state, "catalog", "pair.yaml"): "apiVersion: chepherd/v1\nkind: TeamProfile\nname: pair\ndescription: x\ntopology: hub\nmembers:\n  - name: one\n    agent: sovereign-shell\n    role: worker\n  - name: two\n    agent: sovereign-shell\n    role: worker\n",
	} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	apply := func(name string) (int, string) {
		rec := call(t, s, http.MethodPost, "/api/v1/templates/pair/apply", `{"team":"pair","provider_id":"embedded","cwd":"`+wizardCwd+name+`"}`)
		return rec.Code, rec.Body.String()
	}
	t.Cleanup(func() {
		for _, info := range s.rt.List() {
			_ = s.rt.Stop(info.Name)
		}
	})

	if code, body := apply("other"); code != http.StatusBadRequest || !strings.Contains(body, other) {
		t.Errorf("a folder that holds other files: %d %s, want 400 and the name of the folder", code, body)
	}
	for _, info := range s.rt.List() {
		t.Errorf("%s runs in %s", info.Name, info.Cwd)
		_ = s.rt.Stop(info.Name)
	}
	for _, team := range s.rt.ListTeams() {
		if team.Name == "pair" {
			t.Error("the team was made, although no agent of it can start")
		}
	}

	if code, body := apply("good"); code != http.StatusCreated {
		t.Fatalf("a folder that can be made: %d %s", code, body)
	}
	for _, name := range []string{"one", "two"} {
		if _, info := s.rt.Get(name); info == nil || info.Cwd != sandboxDir(state, "good") {
			t.Errorf("%s: %+v, want it in the sandbox", name, info)
		}
	}
}

// The agents of a team for which nobody named a folder work in one of their own, together, and the
// saved team names it. When none of them starts, there is no folder.
func TestATeamWithoutAFolderGetsOne(t *testing.T) {
	s, home, state := bareServer(t)
	state, err := filepath.EvalSymlinks(state)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, agent string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(state, "catalog"), 0o755); err != nil {
			t.Fatal(err)
		}
		text := "apiVersion: chepherd/v1\nkind: TeamProfile\nname: " + name + "\ndescription: x\ntopology: hub\nmembers:\n  - name: " + name + "-one\n    agent: " + agent + "\n    role: worker\n  - name: " + name + "-two\n    agent: " + agent + "\n    role: worker\n"
		if err := os.WriteFile(filepath.Join(state, "catalog", name+".yaml"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("pair", "sovereign-shell")
	write("none", "no-such-program")
	t.Cleanup(func() {
		for _, info := range s.rt.List() {
			_ = s.rt.Stop(info.Name)
		}
	})

	if rec := call(t, s, http.MethodPost, "/api/v1/templates/pair/apply", `{"team":"crew"}`); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	want := filepath.Join(state, "workspaces/crew.files")
	for _, name := range []string{"pair-one", "pair-two"} {
		if _, info := s.rt.Get(name); info == nil || info.Cwd != want {
			t.Errorf("%s: %+v, want it in %s and not in the home %s", name, info, want, home)
		}
	}
	if saved, err := os.ReadFile(filepath.Join(state, "teams/crew/apply.json")); err != nil || !strings.Contains(string(saved), want) {
		t.Errorf("the saved team: %s, %v", saved, err)
	}

	call(t, s, http.MethodPost, "/api/v1/templates/none/apply", `{"team":"nobody"}`)
	if _, err := os.Stat(filepath.Join(state, "workspaces/nobody.files")); err == nil {
		t.Error("nobody started, and the folder is there")
	}
}
