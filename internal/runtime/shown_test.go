package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
)

// An agent names its files as it sees them, and no way leads out of its repository or into .git.
func TestWhatAnAgentShowsIsOnlyFromItsRepository(t *testing.T) {
	r, dir := aRepository(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "key"), "secret")
	write(t, filepath.Join(dir, "web/new page/-x.html"), "<h1>")
	write(t, filepath.Join(dir, "web/ignored.png"), "p")
	write(t, filepath.Join(dir, ".gitignore"), "*.png\n")
	for from, to := range map[string]string{"away": outside, "key": filepath.Join(outside, "key"), "web/up": ".."} {
		if err := os.Symlink(to, filepath.Join(dir, from)); err != nil {
			t.Fatal(err)
		}
	}
	worksIn(r, "deep", filepath.Join(dir, "web"))
	for _, c := range []struct{ who, path, want string }{
		{"mine", "a.txt", "a.txt"},
		{"mine", "./web/../a.txt", "a.txt"},
		{"mine", "web/new page/-x.html", "web/new page/-x.html"},
		{"mine", "web/ignored.png", "web/ignored.png"}, // a picture is often not in Git
		{"mine", filepath.Join(dir, "a.txt"), "a.txt"},
		{"mine", "web/up/a.txt", "a.txt"},
		{"deep", "new page/-x.html", "web/new page/-x.html"},
		{"deep", "web/new page/-x.html", "web/new page/-x.html"}, // from the top, as Git names it
		{"deep", "../a.txt", "a.txt"},
		{"mine", "", ""},
		{"mine", "web", ""},
		{"mine", "nothing", ""},
		{"mine", "a.txt\nb.txt", ""},
		{"mine", "-x.html", ""},
		{"mine", ".git/config", ""},
		{"mine", filepath.Join(dir, ".git/HEAD"), ""},
		{"mine", "../demo/.git/HEAD", ""},
		{"mine", filepath.Join(outside, "key"), ""},
		{"mine", "../../../../../../../../../etc/hostname", ""},
		{"mine", "away/key", ""},
		{"mine", "key", ""},
		{"mine", "$(echo a.txt)", ""},
	} {
		i, not, err := r.Shows(t.Context(), c.who, "Look.", 0, []string{c.path})
		if err != nil {
			t.Fatal(err)
		}
		if c.want == "" {
			if len(i.Files) != 0 || !slices.Equal(not, []string{c.path + ": there is no such file in your folder"}) {
				t.Errorf("%s shows %q: %v, %q", c.who, c.path, i.Files, not)
			}
			if _, err := os.Stat(r.ForYou().Folder(i.ID)); err == nil {
				t.Errorf("%q left a folder behind", c.path)
			}
			continue
		}
		is, err := os.ReadFile(filepath.Join(dir, c.want))
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(filepath.Join(r.ForYou().Folder(i.ID), "0"))
		if err != nil || string(b) != string(is) || !slices.Equal(i.Files, []foryou.File{{Name: c.want, Size: int64(len(is))}}) || len(not) != 0 {
			t.Errorf("%s shows %q: %v, %q, %v", c.who, c.path, i.Files, not, err)
		}
	}
}

// What is too big or too much stays away, the rest comes, and the agent hears of it.
func TestTooMuchIsNotShown(t *testing.T) {
	r, dir := aRepository(t)
	write(t, filepath.Join(dir, "empty.txt"), "")
	big := filepath.Join(dir, "big.bin")
	write(t, big, "b")
	if err := os.Truncate(big, artifacts.MostOne+1); err != nil {
		t.Fatal(err)
	}
	for n := range 4 {
		name := filepath.Join(dir, fmt.Sprintf("ten%d.bin", n))
		write(t, name, "t")
		if err := os.Truncate(name, artifacts.MostOne); err != nil {
			t.Fatal(err)
		}
	}
	i, not, err := r.Shows(t.Context(), "mine", "Look.", 0, []string{"big.bin", "a.txt", "ten0.bin", "ten1.bin", "ten2.bin", "ten3.bin", "empty.txt"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for n, f := range i.Files {
		names = append(names, f.Name)
		if is, err := os.Stat(filepath.Join(r.ForYou().Folder(i.ID), fmt.Sprint(n))); err != nil || is.Size() != f.Size {
			t.Errorf("%s: %v", f.Name, err)
		}
	}
	if !slices.Equal(names, []string{"a.txt", "ten0.bin", "ten1.bin", "empty.txt"}) { // 30 MB and one byte is too much
		t.Errorf("it shows %q", names)
	}
	if len(not) != 3 || !strings.HasPrefix(not[0], "big.bin: too big, one file has at most 10 MB") {
		t.Errorf("the agent hears %q", not)
	}
	there, err := os.ReadDir(r.ForYou().Folder(i.ID))
	if err != nil || len(there) != len(i.Files) {
		t.Errorf("%d files lie there, %v", len(there), err)
	}

	many := slices.Repeat([]string{"a.txt"}, artifacts.MostFiles+3)
	if i, not, err = r.Shows(t.Context(), "mine", "Look.", 0, many); err != nil || len(i.Files) != artifacts.MostFiles || len(not) != 1 || !strings.Contains(not[0], "at most 12 files") {
		t.Errorf("%d files, %q, %v", len(i.Files), not, err)
	}
	if _, not, _ = r.Shows(t.Context(), "nobody", "Look.", 0, []string{"a.txt"}); len(not) != 1 {
		t.Errorf("an agent that is not there: %q", not)
	}
}
