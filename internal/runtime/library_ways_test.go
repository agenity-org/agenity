package runtime

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/skills"
)

// Every program reads how something for a person gets into the Library, whatever the roles of its agent are. One whose model
// takes only a few tools does not get this one, so it does not read about it. Without a Library nobody hears of it.
func TestEveryAgentKnowsTheLibrary(t *testing.T) {
	r, _ := aRepository(t)
	has := func(spec SpawnSpec) bool {
		have, _ := r.skillsOf(spec)
		return slices.ContainsFunc(have, func(one skills.Skill) bool { return one.ID == "for-people" })
	}
	if has(SpawnSpec{Name: "a", AgentSlug: "codex"}) {
		t.Error("there is no Library, and the agent reads about one")
	}
	withLibrary(t, r)
	for _, program := range []string{"claude-code", "codex", "opencode", "gemini-cli", "qwen-code", "copilot"} {
		spec := SpawnSpec{Name: "a", AgentSlug: program}
		spec.skills, _ = r.skillsOf(spec)
		all := ""
		for _, text := range briefingFiles(spec, nil, "", false) {
			all += text
		}
		if !strings.Contains(all, "name: for-people") && !strings.Contains(all, "### skill: for-people\n") || !strings.Contains(all, "`agenity.artifact`") {
			t.Errorf("%s does not read how it puts something into the Library", program)
		}
		short := ""
		for at, text := range briefingFiles(spec, nil, "", true) {
			if !strings.Contains(at, "skills/") {
				short += text
			}
		}
		if program == "opencode" && strings.Contains(short, "artifact") {
			t.Error("one that has only a few tools reads about this one")
		}
	}
	if has(SpawnSpec{Name: "a", AgentSlug: "claude-code", itself: true}) {
		t.Error("Agenity itself has this tool not, and reads about it")
	}
}

// What Claude Code makes for a person comes here, and not on a page in the account of a subscription. Whoever has said
// otherwise in the arguments of an agent is heard.
func TestClaudeCodePutsItsPagesHere(t *testing.T) {
	r, _ := aRepository(t)
	home, file := t.TempDir(), filepath.Join(t.TempDir(), "settings.json")
	set := func(args ...string) any {
		t.Helper()
		if _, err := r.holdSettings(SpawnSpec{Name: "a", AgentSlug: "claude-code"}, append([]string{"claude"}, args...), nil, home, file); err != nil {
			t.Fatal(err)
		}
		var is map[string]any
		if err := json.Unmarshal([]byte(mustRead(t, file)), &is); err != nil {
			t.Fatal(err)
		}
		return is["enableArtifact"]
	}
	if got := set(); got != nil {
		t.Errorf("without a Library it is %v", got)
	}
	withLibrary(t, r)
	if got := set(); got != false {
		t.Errorf("with one it is %v", got)
	}
	if got := set("--settings", `{"enableArtifact":true}`); got != true {
		t.Errorf("the person has said yes, and it is %v", got)
	}
}

// What an automation brings lies in the Library of the project that has its repository, with a place of its own for the files
// of each automation. What it writes for its owner is shown to them, and the next one is a new version of it.
func TestWhatAnAutomationBrings(t *testing.T) {
	r, _ := aRepository(t)
	l := withLibrary(t, r)
	r.mu.Lock()
	address := "https://git.example.org/crew/shop.git"
	r.desired["a-mine"].repo = &address
	r.mu.Unlock()
	repo := r.repoOf(r.desired["a-mine"])
	if repo == "" {
		t.Fatal("the agent has no repository here")
	}
	from := func(by, text string) Brought {
		return Brought{Repo: repo, By: by, From: "reader", Program: "a2a", How: artifacts.ByA2A, Files: []artifacts.Incoming{{Name: "load.html", Content: []byte(report(text))}}}
	}
	a, came, err := r.Brings(t.Context(), from("a2a-1", "Load"))
	if err != nil || came != artifacts.First || a.Team != "shop" || a.How != artifacts.ByA2A || a.From != "reader" || a.Waits() {
		t.Fatalf("%+v, %q, %v", a, came, err)
	}
	if b, came, err := r.Brings(t.Context(), from("a2a-1", "Load of today")); err != nil || came != artifacts.Next || b.ID != a.ID {
		t.Errorf("the next one of the same: %+v, %q, %v", b, came, err)
	}
	if b, came, err := r.Brings(t.Context(), from("a2a-2", "Load of others")); err != nil || came != artifacts.First || b.ID == a.ID {
		t.Errorf("another automation: %+v, %q, %v", b, came, err)
	}
	away := from("a2a-1", "Elsewhere")
	away.Repo = "https://git.example.org/somebody/else.git"
	if _, _, err := r.Brings(t.Context(), away); err == nil {
		t.Error("it lies in a project of others")
	}

	shows := func(run, text string) {
		t.Helper()
		if err := r.AutomationShows("", "mine", "Numbers", "run-"+run, repo, "The week", text); err != nil {
			t.Fatal(err)
		}
	}
	shows("1", "Two peaks.")
	shows("1", "Two peaks.") // Agenity has ended before it could note that it was told
	waits := r.ForYou().Waiting(foryou.Look)
	if len(waits) != 1 || waits[0].Artifact == nil || waits[0].Artifact.Version != 1 || waits[0].Artifact.Title != "The week" || len(waits[0].Files) != 1 {
		t.Fatalf("the owner sees %+v", waits)
	}
	shows("2", "Three peaks.")
	if waits = r.ForYou().Waiting(foryou.Look); len(waits) != 1 || waits[0].Artifact.Version != 2 {
		t.Errorf("after the next run they see %+v", waits)
	}
	if _, err := l.Stays(t.Context(), waits[0].Artifact.ID, "docs/kept/the-week.md", ""); err != nil {
		t.Fatal(err)
	}
	r.ForYou().EndsAll(func(foryou.Item) bool { return true }, foryou.Gone, "", time.Now())
	shows("3", "Four peaks.") // they have said where it stays, so nobody asks them once more
	if waits = r.ForYou().Waiting(foryou.Look); len(waits) != 0 {
		t.Errorf("after they have said it they are asked again: %+v", waits)
	}
	if all, err := l.List(t.Context(), artifacts.Query{Title: "The week"}); err != nil || len(all) != 1 || all[0].Version != 3 {
		t.Errorf("of it lies there %+v, %v", all, err)
	}
}
