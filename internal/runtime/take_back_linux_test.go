package runtime

import (
	"bytes"
	"encoding/binary"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

// An agent of an earlier version can have laid links in its folders, or in their place.
// What they lead to keeps its owner. Who changes the owner of a file, also to the same one,
// changes the time that the file system keeps for that (ctime), and this test sees it there.
func TestWhatIsTakenBackEndsAtTheStateFolder(t *testing.T) {
	state, outside := t.TempDir(), t.TempDir()
	for _, path := range []string{"agents/ann/home/.claude/a", "agents/ann/home/b", "agents/ann/secrets/s-1/token", "workspaces/w/.git/config", "workspaces/w/no \xff text/x"} {
		put(t, filepath.Join(state, path), "")
	}
	for _, path := range []string{"key", "folder/deep/key", "eve/home/key", "eve/key"} {
		put(t, filepath.Join(outside, path), "")
	}
	for at, to := range map[string]string{
		"agents/ann/home/file-link":           filepath.Join(outside, "key"),
		"agents/ann/home/.claude/folder-link": filepath.Join(outside, "folder"),
		"agents/ann/home/up":                  "../../../..",
		"workspaces/linked":                   filepath.Join(outside, "folder"), // the folder itself is one
		"agents/eve":                          filepath.Join(outside, "eve"),    // the one above it is
	} {
		if err := os.Symlink(to, filepath.Join(state, at)); err != nil {
			t.Fatal(err)
		}
	}
	changed := func(dir string) map[string]int64 {
		all := map[string]int64{}
		if err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			is, err := os.Lstat(path)
			if err == nil {
				name, _ := filepath.Rel(dir, path)
				all[name] = is.Sys().(*syscall.Stat_t).Ctim.Nano()
			}
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return all
	}
	in, out := changed(state), changed(outside)
	time.Sleep(50 * time.Millisecond) // the clock of a file system is a coarse one
	folders := []string{"agents/ann/home", "agents/ann/secrets/s-1", "workspaces/linked", "workspaces/w"}
	err := takeBackFor(os.Getuid(), os.Getgid(), state, append([]string{"agents/eve/home", "agents/gone/home"}, folders...))
	if err == nil || !strings.Contains(err.Error(), "agents/eve/home") || !strings.Contains(err.Error(), "agents/gone/home") || strings.Count(err.Error(), "\n") != 1 {
		t.Errorf("it says %v", err)
	}
	for name, at := range changed(outside) {
		if at != out[name] {
			t.Errorf("%s lies outside and has a new owner", name)
		}
	}
	for name, at := range changed(state) {
		theirs := false
		for _, folder := range folders {
			theirs = theirs || name == folder || strings.HasPrefix(name, folder+"/")
		}
		if (at != in[name]) != theirs {
			t.Errorf("%q has a new owner: %v, want %v", name, at != in[name], theirs)
		}
	}
}

// A folder that this cannot open stays as it is, the others do not. And a folder comes after
// what is in it, else nothing would find the rest after a cut.
func TestWhatIsTakenBackGoesOnAndTheFolderComesLast(t *testing.T) {
	state := t.TempDir()
	put(t, filepath.Join(state, "home", "a"), "")
	put(t, filepath.Join(state, "home", "b"), "")
	closed := filepath.Join(state, "home", "closed")
	put(t, filepath.Join(closed, "c"), "")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o700) })
	watch, err := syscall.InotifyInit1(syscall.IN_NONBLOCK)
	if err != nil {
		t.Skip(err)
	}
	defer syscall.Close(watch)
	if _, err := syscall.InotifyAddWatch(watch, filepath.Join(state, "home"), syscall.IN_ATTRIB); err != nil {
		t.Fatal(err)
	}
	if err := takeBackFor(os.Getuid(), os.Getgid(), state, []string{"home"}); (err == nil) != (os.Getuid() == 0) {
		t.Errorf("it says %v", err)
	}
	b := make([]byte, 1<<16)
	n, err := syscall.Read(watch, b)
	if err != nil {
		t.Fatal(err)
	}
	var order []string // "" is the folder itself
	for b = b[:n]; len(b) >= syscall.SizeofInotifyEvent; {
		end := syscall.SizeofInotifyEvent + int(binary.NativeEndian.Uint32(b[12:]))
		order = append(order, string(bytes.TrimRight(b[syscall.SizeofInotifyEvent:end], "\x00")))
		b = b[end:]
	}
	if !slices.Contains(order, "a") || !slices.Contains(order, "b") || slices.Index(order, "") != len(order)-1 {
		t.Errorf("the order is %q", order)
	}
}
