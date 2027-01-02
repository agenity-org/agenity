package drive

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWhatOnlyAPersonAllows(t *testing.T) {
	dir, else_ := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", filepath.Join(dir, "own")) // the folders of this test lie below the usual one
	for _, err := range []error{os.Mkdir(filepath.Join(dir, "src"), 0o700), os.Symlink(else_, filepath.Join(dir, "out"))} {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		kind  string
		paths []string
		want  bool
	}{
		{"delete", []string{filepath.Join(dir, "src", "a.txt")}, false},
		{"delete", []string{"src/a.txt"}, false},
		{"delete", []string{filepath.Join(dir, "gone", "a.txt")}, false}, // the folder is not there any more
		{"delete", []string{filepath.Join(dir, "out")}, false},           // the link, and not what it leads to
		{"delete", []string{filepath.Join(dir, "own", "a")}, false},
		{"delete", []string{filepath.Join(dir, "out", "a.txt")}, true},
		{"delete", []string{filepath.Join(dir, "src"), filepath.Join(else_, "a.txt")}, true},
		{"delete", []string{"../a.txt"}, true},
		{"delete", []string{dir}, true},
		{"delete", nil, true},
		{"execute", []string{"/etc/a"}, false},
		{"edit", []string{filepath.Join(else_, "a.txt")}, false},
	} {
		if got := ForPerson(ToolData{Kind: c.kind, Paths: c.paths}, dir); got != c.want {
			t.Errorf("%s %v: %v", c.kind, c.paths, got)
		}
	}
}

// While Agenity is away its carrier says yes to what an agent may do, and leaves what only a person allows until somebody can be asked.
// An agent in a container of its own goes on alone also then: the container is the limit.
func TestItsOwnContainerAllowsItAlone(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Rule = nil }, testAlone+"=200ms", testApart+"=1")
	r.tell("m1", "wait 200ms", "ask /srv/shared/old", "say 2")
	r.until("that it begins", is(TurnBegan, "m1"))
	r.goes(false)
	time.Sleep(1500 * time.Millisecond)
	r.comes()
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
	if all := only(r.all(), Answered); len(all) != 1 || !strings.Contains(string(all[0].Data), "Agenity was away") {
		t.Errorf("answers: %+v", all)
	}
}

func TestNobodyAllowsItAlone(t *testing.T) {
	r := newRig(t, func(s *Spec) { s.Rule = nil }, testAlone+"=200ms")
	r.tell("m1", "wait 200ms", "ask c1", "ask /srv/shared/old", "say 2")
	r.until("that it begins", is(TurnBegan, "m1"))
	r.goes(false)
	time.Sleep(1500 * time.Millisecond)
	r.comes()
	asks := r.until("the second question", func(e Event) bool { return e.Kind == Asks && strings.Contains(string(e.Data), "/srv/shared/old") })
	time.Sleep(500 * time.Millisecond)
	if all := only(r.all(), Answered); len(all) != 1 {
		t.Fatalf("answers: %+v", all)
	}
	if err := r.acp.Answer(context.Background(), r.id, strings.TrimPrefix(asks.ID, "asks:"), Answer{Option: "once", By: "ada"}); err != nil {
		t.Fatal(err)
	}
	if got := r.ended("m1"); got != Done {
		t.Errorf("it ended with %q", got)
	}
}
