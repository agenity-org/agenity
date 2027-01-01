package own

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/memory"
)

// Something that changes later is there once, also when the computer goes off between the new one and the old one.
func TestWhatChangesIsThereOnce(t *testing.T) {
	dir := t.TempDir()
	_, keys := aRing()
	o := Open(dir, []Secrets{keys})
	first := Thing{ID: "k", Text: "What you brought", Files: []File{{Name: "draft"}, {Name: "one.md"}}}
	if err := o.Holds("ada", first, [][]byte{[]byte("1"), []byte("old words")}); err != nil {
		t.Fatal(err)
	}
	if err := o.Rewrites("ada", "k", 0, []byte("2")); err != nil {
		t.Fatal(err)
	}
	for _, no := range []error{o.Rewrites("ada", "k", 2, nil), o.Rewrites("ada", "x", 0, nil), o.Rewrites("bob", "k", 0, nil)} {
		if !errors.Is(no, ErrNotThere) {
			t.Errorf("what is not there gets another content: %v", no)
		}
	}
	reads := func(o *Own, n int, want string) {
		t.Helper()
		if _, b, err := o.File("ada", "k", n); err != nil || string(b) != want {
			t.Errorf("file %d has %q, %v, and not %q", n, b, err, want)
		}
	}
	reads(o, 0, "2")
	reads(o, 1, "old words")

	before := files(t, dir)
	second := Thing{ID: "k", Text: "What you brought", Files: []File{{Name: "draft"}, {Name: "one.md"}, {Name: "two.md"}}}
	if err := o.Holds("ada", second, [][]byte{[]byte("3"), []byte("new words"), []byte("more")}); err != nil {
		t.Fatal(err)
	}
	reads(o, 0, "3")
	after := files(t, dir)
	if len(after) != len(before)+1 {
		t.Errorf("there were %d files, and now there are %d", len(before), len(after))
	}
	for at, b := range before { // as if it had ended before the old one went
		if _, there := after[at]; !there {
			if err := os.WriteFile(at, b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	again := Open(dir, []Secrets{keys})
	reads(again, 0, "3")
	reads(again, 2, "more")
	if now := files(t, dir); !maps.EqualFunc(now, after, bytes.Equal) {
		t.Errorf("the old one is still there: %d files in %s", len(now), filepath.Base(dir))
	}
	if _, err := again.Forget("ada", "k"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := again.File("ada", "k", 0); !errors.Is(err, ErrNotThere) {
		t.Errorf("it is still there: %v", err)
	}
}

// A draft is in no search, neither when it comes before the first question nor after it, and stays so when it changes. What the person keeps for
// themselves alone they find, and no agent of theirs.
func TestWhoFindsADraft(t *testing.T) {
	for _, late := range []bool{false, true} {
		_, keys := aRing()
		o := Open(t.TempDir(), []Secrets{keys})
		const project = "https://git.example.org/ada/kettle"
		finds := func(agent bool) (n int) {
			t.Helper()
			a, err := o.Search(context.Background(), Who{Person: "ada", Agent: agent, In: project}, memory.Question{Words: "whistles", Limit: 5})
			if err != nil {
				t.Fatal(err)
			}
			return len(a.Results)
		}
		holds := func(only string) {
			t.Helper()
			thing := Thing{ID: "draft", Text: "What you brought", Project: project, Only: only, Files: []File{{Name: "one.md"}}}
			if err := o.Holds("ada", thing, [][]byte{[]byte("The kettle whistles at night.\n")}); err != nil {
				t.Fatal(err)
			}
		}
		if late {
			if err := o.Holds("ada", Thing{ID: "x", Text: "Something else"}, nil); err != nil {
				t.Fatal(err)
			}
			finds(false)
		}
		holds(Nobody)
		if finds(false) != 0 || finds(true) != 0 {
			t.Errorf("late %v: a draft is found", late)
		}
		for _, w := range []Who{{Person: "ada"}, {Person: "ada", Agent: true, In: project}} {
			if _, _, err := o.Read(context.Background(), w, memory.Address{Kind: memory.Own, Name: "draft"}.String()); err == nil {
				t.Errorf("a draft opens for %+v", w)
			}
		}
		var out bytes.Buffer
		if err := o.Along("ada", &out); err != nil {
			t.Fatal(err)
		}
		z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range z.File {
			if strings.HasSuffix(f.Name, "one.md") {
				t.Errorf("the draft goes along as %s", f.Name)
			}
		}
		if holds(Me); finds(false) == 0 || finds(true) != 0 {
			t.Errorf("late %v: what is for her alone: she finds %d, her agent %d", late, finds(false), finds(true))
		}
		if holds(""); finds(true) == 0 {
			t.Errorf("late %v: what stays in the project is not found by her agent", late)
		}
		if holds(Nobody); finds(false) != 0 {
			t.Errorf("late %v: it is a draft again, and is found", late)
		}
	}
}
