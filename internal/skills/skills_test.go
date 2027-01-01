package skills

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTheSkillsThatAgenityBrings(t *testing.T) {
	want := []string{"tdd", "code-review", "debugging", "security-review", "planning", "spec-driven", "api-design", "e2e-testing", "token-economy", "for-people"}
	all := Shipped()
	if got := slices.Collect(func(yield func(string) bool) {
		for _, one := range all {
			if !yield(one.ID) {
				return
			}
		}
	}); !slices.Equal(got, want) {
		t.Fatalf("they are %v", got)
	}
	for _, one := range all {
		if !one.ReadOnly || one.EffectiveBody() == "" || one.Description == "" || one.UpstreamSource == "" {
			t.Errorf("%s lacks something: %+v", one.ID, one)
		}
	}
}

// No text uses the words that the repository bans.
func TestNoBannedVocab(t *testing.T) {
	for _, one := range Shipped() {
		all := strings.ToLower(strings.Join([]string{one.ID, one.Name, one.Description, one.PromptOverride, one.Asks, one.Light, strings.Join(one.Tags, " "), one.Icon, one.UpstreamSource}, " "))
		for _, word := range []string{"shepherd", "stack trio", "stack-trio", "stack_trio", "raci"} {
			if strings.Contains(all, word) {
				t.Errorf("%q stands in the skill %s", word, one.ID)
			}
		}
	}
}

// What persons had written before is found once: their own skills, and their text for one that Agenity brings.
func TestWhatWasThereBefore(t *testing.T) {
	dir := t.TempDir()
	if own, texts, err := Before(dir); err != nil || len(own)+len(texts) != 0 || Taken(dir) != nil {
		t.Fatalf("out of nothing it has read %v and %v: %v", own, texts, err)
	}
	folder := filepath.Join(dir, "skills-registry")
	if err := os.Mkdir(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"user-1.json":        `{"id":"user-1","name":"Accounts","description":"Money","prompt_override":"Count twice.","default_tools":["x"]}`,
		"user-2.json":        `{"id":"user-2","name":"Fish","prompt_override":"Old.","org_override_body":"New."}`,
		"user-3.json":        `{"id":"user-3","name":"No text"}`,
		"broken.json":        `{`,
		"tdd.override.json":  `{"override_body":"Our way."}`,
		"plan.override.json": `{"override_body":""}`,
		"notes.txt":          `not one of them`,
	} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	own, texts, err := Before(dir)
	if err != nil || len(own) != 2 || own[0].Name != "Accounts" || own[1].EffectiveBody() != "New." || len(texts) != 1 || texts["tdd"] != "Our way." {
		t.Fatalf("it has read %+v and %v: %v", own, texts, err)
	}
	if err := Taken(dir); err != nil {
		t.Fatal(err)
	}
	if own, texts, err = Before(dir); err != nil || len(own)+len(texts) != 0 {
		t.Errorf("it is read again: %v and %v, %v", own, texts, err)
	}
	if _, err := os.Stat(filepath.Join(folder+".taken", "user-1.json")); err != nil {
		t.Error("the files are gone")
	}
}
