package scrummaster

import (
	"os"
	"path/filepath"
	"testing"
)

// The transcript is found for any folder on any machine. It used to be looked
// up under one fixed home folder.
func TestFindJSONLFollowsTheFolderOfTheSession(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	dir := filepath.Join(home, ".claude", "projects", "-Users-ann-code-my-app-v2-0")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(dir, "3b1f0a52-0000-4000-8000-000000000001.jsonl")
	if err := os.WriteFile(want, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cwd := "/Users/ann/code/my_app.v2.0"
	if got := findJSONL(cwd, "3b1f0a52-0000-4000-8000-000000000001"); got != want {
		t.Errorf("by uuid: %q, want %q", got, want)
	}
	if got := findJSONL(cwd, ""); got != want {
		t.Errorf("newest: %q, want %q", got, want)
	}
	if got := findJSONL("/Users/ann/code/other", ""); got != "" {
		t.Errorf("another folder gave %q", got)
	}
}
