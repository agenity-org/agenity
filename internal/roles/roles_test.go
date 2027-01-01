package roles

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestBuiltinSetIDs(t *testing.T) {
	want := []string{
		"product-owner", "architect", "tech-lead", "scrum-master", "finance-manager",
		"frontend-developer", "backend-developer", "devops-sre",
		"qa-engineer", "security-engineer", "code-reviewer",
	}
	all := Shipped()
	if len(all) != len(want) {
		t.Fatalf("expected %d builtin Roles, got %d", len(want), len(all))
	}
	for i, w := range want {
		if all[i].ID != w {
			t.Errorf("position %d: got %q, want %q", i, all[i].ID, w)
		}
		if !all[i].ReadOnly {
			t.Errorf("builtin %s must be ReadOnly", all[i].ID)
		}
		if all[i].PrimaryPrompt == "" {
			t.Errorf("builtin %s missing PrimaryPrompt", all[i].ID)
		}
		if all[i].Category == "" {
			t.Errorf("builtin %s missing Category", all[i].ID)
		}
	}
}

func TestNoBannedVocab(t *testing.T) {
	banned := []string{
		"stack trio", "stack-trio", "stack_trio",
		" raci ", "raci ", " raci",
	}
	for _, r := range Shipped() {
		body := strings.ToLower(strings.Join([]string{
			r.ID, r.Name, r.Description, r.PrimaryPrompt,
			strings.Join(r.DefaultSkills, " "), r.Icon, r.Category,
		}, " "))
		for _, b := range banned {
			if strings.Contains(body, b) {
				t.Fatalf("forbidden vocab %q in role %s: %q", b, r.ID, body)
			}
		}
	}
}

// An agent reads the texts of all roles that it carries, so each is short, and says what it
// answers for before anything else.
func TestTheTextsFitBesideEachOther(t *testing.T) {
	sum := 0
	for _, r := range Shipped() {
		sum += len(r.PrimaryPrompt)
		if !strings.HasPrefix(r.PrimaryPrompt, "You answer for ") || len(r.PrimaryPrompt) > 700 {
			t.Errorf("%s (%d characters): %s", r.ID, len(r.PrimaryPrompt), r.PrimaryPrompt)
		}
		if len(r.Description) > 80 {
			t.Errorf("%s: %q", r.ID, r.Description)
		}
	}
	if sum > 6000 {
		t.Errorf("all of them have %d characters", sum)
	}
}

func TestDefaultSkillsResolveToKnownIDs(t *testing.T) {
	// Lock the contract: every role's DefaultSkills entry must be a
	// valid skill ID. This is the cross-package
	// invariant — if either side drifts, this test catches it.
	leanSkillIDs := map[string]bool{
		"tdd": true, "code-review": true, "debugging": true,
		"security-review": true, "planning": true, "spec-driven": true,
		"api-design": true, "e2e-testing": true,
		"token-economy": true,
	}
	for _, r := range Shipped() {
		for _, sk := range r.DefaultSkills {
			if !leanSkillIDs[sk] {
				t.Errorf("role %s references unknown skill %q ",
					r.ID, sk)
			}
		}
	}
}

// What persons had set in the folder is read once.
func TestTheFolderFromBefore(t *testing.T) {
	dir := t.TempDir()
	if own, skills, err := Before(dir); err != nil || len(own)+len(skills) != 0 {
		t.Fatalf("without a folder: %v, %v, %v", own, skills, err)
	}
	if err := Taken(dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(before(dir), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"user-1.json":                   `{"id":"user-1","name":"Cook","primary_prompt":"You cook.","default_skills":["tdd"]}`,
		"architect.default_skills.json": `{"default_skills":["planning"]}`,
		"broken.json":                   `{`,
		"note.txt":                      `x`,
	} {
		if err := os.WriteFile(filepath.Join(before(dir), name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	own, skills, err := Before(dir)
	if err != nil || len(own) != 1 || own[0].Name != "Cook" || len(skills) != 1 || !slices.Equal(skills["architect"], []string{"planning"}) {
		t.Errorf("there are %+v and %v, %v", own, skills, err)
	}
	if err := Taken(dir); err != nil {
		t.Fatal(err)
	}
	if own, skills, err = Before(dir); err != nil || len(own)+len(skills) != 0 {
		t.Errorf("it is read a second time: %+v and %v, %v", own, skills, err)
	}
	if _, err := os.Stat(filepath.Join(before(dir)+".taken", "broken.json")); err != nil {
		t.Errorf("the files are gone: %v", err)
	}
}
