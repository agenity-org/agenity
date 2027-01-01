package foryou

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHowFilesAreCalledWhenTheyAreKept(t *testing.T) {
	for _, c := range []struct{ are, want string }{
		{"a.png", "a.png"},
		{"design/a.png", "a.png"},
		{"design/new/order.html design/new/img/cake.png", "order.html img/cake.png"},
		{"a/x.png b/x.png", "a/x.png b/x.png"},
		{"../../etc/passwd", "passwd"},
		{"/home/ann/.ssh/id", "id"},
		{".hidden", "hidden"},
		{"تصميم/زر.png", "زر.png"},
		{"a/b.png a/b.png a/B.png", "b.png b-2.png B-3.png"},
		{"...", "file-1"},
		{strings.Repeat("x", 200) + ".png", strings.Repeat("x", 76) + ".png"},
	} {
		var files []File
		for _, name := range strings.Fields(c.are) {
			files = append(files, File{Name: name})
		}
		if got := Names(files); !slices.Equal(got, strings.Fields(c.want)) {
			t.Errorf("%s: %q, want %s", c.are, got, c.want)
		}
	}
	if got := Names([]File{{Name: "a b\n'c'\"?.png"}}); got[0] != "a-bc-.png" {
		t.Errorf("%q", got)
	}
	for text, want := range map[string]string{"The new **order page**!": "the-new-order-page", "?!": "note", "Zwei Farben für die Kuchen, und noch eine dazu": "zwei-farben-für-die-kuchen-und-noch"} {
		if got := Called(text); got != want {
			t.Errorf("%q: %q, want %q", text, got, want)
		}
	}
}

// The copies go when the message is forgotten, and not before.
func TestTheFilesGoWithTheirMessage(t *testing.T) {
	l := In(t.TempDir(), nil)
	now := time.Now()
	for _, id := range []string{"msg-1", "msg-2", "msg-3"} {
		if err := os.MkdirAll(l.Folder(id), 0o700); err != nil {
			t.Fatal(err)
		}
		old := now.Add(-2 * time.Hour)
		if id != "msg-3" { // it is being copied
			if err := os.Chtimes(l.Folder(id), old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	l.Add(Item{ID: "msg-1", Kind: Look, At: now})
	l.Sweep(now)
	for id, there := range map[string]bool{"msg-1": true, "msg-2": false, "msg-3": true} {
		if _, err := os.Stat(l.Folder(id)); (err == nil) != there {
			t.Errorf("%s is there: %v", id, err == nil)
		}
	}
	for _, id := range []string{"", "..", "a/b", "."} {
		if filepath.Base(l.Folder(id)) != "none" {
			t.Errorf("%q leads to %s", id, l.Folder(id))
		}
	}
}
