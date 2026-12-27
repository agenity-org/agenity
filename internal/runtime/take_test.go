package runtime

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"errors"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// taken is what a person gets, with the name that it comes under.
func taken(t *testing.T, r *Runtime, file string) (name string, size int64, content []byte, err error) {
	t.Helper()
	id, times := "", 0
	if file != "" {
		id = base64.RawURLEncoding.EncodeToString([]byte(file))
	}
	var got bytes.Buffer
	err = r.Take(t.Context(), "mine", id, func(n string, s int64) io.Writer {
		times++
		name, size = n, s
		return &got
	})
	if times > 1 || err != nil && times != 0 || err == nil && times != 1 {
		t.Errorf("%q began %d times, %v", file, times, err)
	}
	return name, size, got.Bytes(), err
}

// allOf are the files in a zip with what is in them.
func allOf(t *testing.T, content []byte) map[string]string {
	t.Helper()
	in, err := zip.NewReader(bytes.NewReader(content), int64(len(content)))
	if err != nil {
		t.Fatal(err)
	}
	all := map[string]string{}
	for _, f := range in.File {
		open, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		text, err := io.ReadAll(open)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if _, twice := all[f.Name]; twice {
			t.Errorf("%s is in it twice", f.Name)
		}
		all[f.Name] = string(text)
	}
	return all
}

func TestAPersonTakesTheFilesOfAnAgent(t *testing.T) {
	r, dir := aRepository(t) // a.txt and b.txt are committed
	picture := string([]byte{0, 255, 13, 10, 26}) + strings.Repeat("p", 3<<20)
	write(t, filepath.Join(dir, "a.txt"), "changed\n")
	write(t, filepath.Join(dir, "b.txt"), "")
	write(t, filepath.Join(dir, "out", "picture.png"), picture)
	write(t, filepath.Join(dir, "gone.txt"), "x\n")
	write(t, filepath.Join(dir, ".gitignore"), "secret\n")
	write(t, filepath.Join(dir, "secret"), "s\n")
	write(t, filepath.Join(dir, "run.sh"), "echo\n")
	if err := os.Chmod(filepath.Join(dir, "run.sh"), 0o700); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "all of it")
	outside := filepath.Join(t.TempDir(), "outside")
	write(t, outside, "not here\n")
	if err := errors.Join(os.Remove(filepath.Join(dir, "gone.txt")), os.Symlink(outside, filepath.Join(dir, "way out"))); err != nil {
		t.Fatal(err)
	}
	odd := []string{"-T", "@a.txt", "--checkpoint-action=exec=touch x", "$(touch x) 'q", "line\nend", "grün", `back\slash`}
	for _, name := range odd {
		write(t, filepath.Join(dir, name), name)
	}
	write(t, filepath.Join(dir, "below", "z"), "z\n")
	git(t, filepath.Join(dir, "below"), "init", "-q")

	c := changes(t, r)
	var lying []string
	for _, f := range c.Lying {
		lying = append(lying, f.Path)
	}
	want := []string{visible("line\nend"), "way out", "a.txt", "b.txt", "out/picture.png", ".gitignore", "run.sh"}
	for _, name := range odd {
		if name != "line\nend" {
			want = append(want, name)
		}
	}
	slices.Sort(want)
	slices.Sort(lying)
	same(t, "what lies there", lying, want)

	for file, text := range map[string]string{"a.txt": "changed\n", "b.txt": "", "out/picture.png": picture, "-T": "-T", "@a.txt": "@a.txt", "line\nend": "line\nend"} {
		name, size, content, err := taken(t, r, file)
		if err != nil || string(content) != text || size != int64(len(text)) || name != filepath.Base(file) {
			t.Errorf("%q: %q, %d bytes, %d came, %v", file, name, size, len(content), err)
		}
	}
	for _, file := range []string{"gone.txt", "never", "way out", "below", "below/", "."} {
		if _, _, _, err := taken(t, r, file); !errors.Is(err, ErrNoSuchFile) {
			t.Errorf("%q: %v", file, err)
		}
	}

	name, size, content, err := taken(t, r, "")
	if err != nil || name != "mine.zip" || size != -1 {
		t.Fatalf("%q %d %v", name, size, err)
	}
	all := allOf(t, content)
	missing := all["mine/"+notPacked]
	delete(all, "mine/"+notPacked)
	wanted := map[string]string{"mine/a.txt": "changed\n", "mine/b.txt": "", "mine/out/picture.png": picture, "mine/.gitignore": "secret\n", "mine/run.sh": "echo\n"}
	for _, name := range odd {
		wanted["mine/"+name] = name
	}
	if !maps.Equal(all, wanted) {
		t.Errorf("in the zip: %q", slices.Sorted(maps.Keys(all)))
	}
	if missing != "below: a folder with a repository of its own\r\nway out: a link to "+outside+"\r\n" {
		t.Errorf("missing: %q", missing)
	}
	if exists(filepath.Join(dir, "x")) {
		t.Error("a name was run")
	}
	if left, _ := os.ReadDir(os.Getenv("TMPDIR")); len(left) != 0 {
		t.Errorf("it left %s behind", left[0].Name())
	}
	if len(takes) != 0 {
		t.Error("a place stays taken")
	}
}

func TestTakeSaysWhyThereIsNothing(t *testing.T) {
	r, dir := aRepository(t)
	for _, id := range []string{"Li4veA", "L2V0Yy9wYXNzd2Q", "%"} { // ../x and /etc/passwd
		if err := r.Take(t.Context(), "mine", id, nil); !errors.Is(err, ErrNoSuchFile) {
			t.Errorf("%s: %v", id, err)
		}
	}
	if err := r.Take(t.Context(), "nobody", "", nil); !errors.Is(err, ErrNoPlace) {
		t.Errorf("an agent that is not there: %v", err)
	}
	write(t, filepath.Join(dir, ".git", "index"), "no index")
	if _, _, _, err := taken(t, r, ""); err == nil || !strings.HasPrefix(err.Error(), "git says: ") {
		t.Errorf("a broken repository: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := taken(t, r, ""); !errors.Is(err, ErrNoSuchFile) {
		t.Errorf("no repository: %v", err)
	}
	git(t, dir, "init", "-q")
	if err := errors.Join(os.Remove(filepath.Join(dir, "a.txt")), os.Remove(filepath.Join(dir, "b.txt"))); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := taken(t, r, ""); !errors.Is(err, ErrNoSuchFile) {
		t.Errorf("an empty folder: %v", err)
	}
}

func TestTooMuchIsNotTaken(t *testing.T) {
	was := mostTaken
	mostTaken = 1 << 20
	t.Cleanup(func() { mostTaken = was })
	r, dir := aRepository(t)
	write(t, filepath.Join(dir, "k.bin"), strings.Repeat("k", 1<<20+1))
	write(t, filepath.Join(dir, "z.txt"), "z\n")
	if _, _, _, err := taken(t, r, "k.bin"); !errors.Is(err, ErrTooBig) {
		t.Errorf("one file: %v", err)
	}
	git(t, dir, "add", ".") // then the list is sorted
	_, _, content, err := taken(t, r, "")
	if err != nil {
		t.Fatal(err)
	}
	all := allOf(t, content)
	same(t, "what came", slices.Sorted(maps.Keys(all)), []string{"mine/" + notPacked, "mine/a.txt", "mine/b.txt"})
	if is := all["mine/"+notPacked]; is != "k.bin and what comes after it: together over 1 MB\r\n" {
		t.Errorf("it says %q", is)
	}
}

// Who takes something and goes away, or whose line breaks, leaves nothing behind.
func TestADownloadThatBreaksOffEnds(t *testing.T) {
	r, dir := aRepository(t)
	write(t, filepath.Join(dir, "big"), strings.Repeat("0123456789abcdef", 1<<20))
	broken := errors.New("the line is broken")
	for _, id := range []string{"", base64.RawURLEncoding.EncodeToString([]byte("big"))} {
		if err := r.Take(t.Context(), "mine", id, func(string, int64) io.Writer { return noLine{broken} }); !errors.Is(err, broken) {
			t.Errorf("%q: %v", id, err)
		}
	}
	if left, _ := os.ReadDir(os.Getenv("TMPDIR")); len(left) != 0 || len(takes) != 0 {
		t.Errorf("%d folders stay, %d places are taken", len(left), len(takes))
	}
}

// Who has seen enough ends the script, and that may be at its clean-up already.
func TestTheCleanUpIsNotEndedHalfway(t *testing.T) {
	r, dir := aRepository(t)
	if err := os.Symlink("a.txt", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	rm, err := exec.LookPath("rm")
	if err != nil {
		t.Skip(err)
	}
	bin := t.TempDir()
	write(t, filepath.Join(bin, "rm"), "#!/bin/sh\nsleep 0.5\nexec '"+rm+"' \"$@\"\n")
	if err := os.Chmod(filepath.Join(bin, "rm"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if _, _, _, err := taken(t, r, "link"); !errors.Is(err, ErrNoSuchFile) {
		t.Errorf("a link: %v", err)
	}
	if left, _ := os.ReadDir(os.Getenv("TMPDIR")); len(left) != 0 {
		t.Errorf("it left %s behind", left[0].Name())
	}
}

type noLine struct{ err error }

func (n noLine) Write([]byte) (int, error) { return 0, n.err }

func TestTheWholeFileCanBeRead(t *testing.T) {
	r, dir := aRepository(t)
	whole := func(file string) *Difference {
		t.Helper()
		d, err := r.Whole(t.Context(), "mine", base64.RawURLEncoding.EncodeToString([]byte(file)))
		if err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		return d
	}
	same(t, "as in the commit", lines(whole("a.txt")), []string{"+one", "+two", "+three"})
	write(t, filepath.Join(dir, "a.txt"), "one\n2\n")
	write(t, filepath.Join(dir, "new.txt"), "n\n")
	same(t, "changed since", lines(whole("a.txt")), []string{"+one", "+2"})
	same(t, "new", lines(whole("new.txt")), []string{"+n"})
	if d := whole("never"); len(d.Parts) != 0 {
		t.Errorf("a file that is not there: %+v", d)
	}
}
