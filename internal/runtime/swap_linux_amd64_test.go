package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const private = "the secret of the person"

// exchanged puts two names in each other's place again and again until stop is
// called. Each change is one step (renameat2), so neither is missing at any moment.
func exchanged(t *testing.T, a, b string) (stop func() (times int)) {
	t.Helper()
	pa, _ := syscall.BytePtrFromString(a)
	pb, _ := syscall.BytePtrFromString(b)
	const here, exchange = -100, 2
	cwd := here
	swap := func() syscall.Errno {
		_, _, no := syscall.Syscall6(316, uintptr(cwd), uintptr(unsafe.Pointer(pa)), uintptr(cwd), uintptr(unsafe.Pointer(pb)), exchange, 0)
		return no
	}
	if no := swap(); no != 0 {
		t.Skipf("this system does not exchange two names: %v", no)
	}
	times, quit, done := 1, make(chan bool), make(chan bool)
	go func() {
		defer close(done)
		for {
			select {
			case <-quit:
				if times%2 == 1 {
					swap()
				}
				return
			default:
				swap()
				times++
			}
		}
	}()
	return func() int { close(quit); <-done; return times }
}

// The folder that a code graph is made of changes places with a link while the
// daemon opens it.
func TestNoSwapLeadsAGraphOut(t *testing.T) {
	r, outside := withContainers(t), t.TempDir()
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := r.worksIn(work); err != nil {
		t.Fatal(err)
	}
	dir, aside := filepath.Join(work, "repo"), filepath.Join(work, "aside")
	for in, text := range map[string]string{dir: "own", outside: private} {
		write(t, filepath.Join(in, "f"), text)
		write(t, filepath.Join(in, ".git/HEAD"), "")
	}
	link(t, outside, aside)
	stop := exchanged(t, dir, aside)
	tries, own, out := 0, 0, 0
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); tries++ {
		_, files, err := r.OpenGraphFolder(dir)
		if err != nil {
			continue
		}
		switch b, _ := files.ReadFile("f"); string(b) {
		case "own":
			own++
		case private:
			out++
		}
		_ = files.Close()
	}
	if times := stop(); own == 0 || out > 0 {
		t.Errorf("%d rounds, %d exchanges: %d times the repository, %d times the folder outside", tries, times, own, out)
	}
}

// A link and a folder change places while the daemon reads and writes.
func TestNoSwapLeadsOut(t *testing.T) {
	r, outside := withContainers(t), t.TempDir()
	work, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	narrow := filepath.Join(work, "mid/narrow")
	for _, dir := range []string{work, narrow} {
		if err := r.worksIn(dir); err != nil {
			t.Fatal(err)
		}
	}
	text := filepath.Join(narrow, "docs/f")
	write(t, text, "own")
	for _, f := range []string{"f", "docs/f", "narrow/docs/f"} {
		write(t, filepath.Join(outside, f), private)
	}
	if _, _, err := r.CreateTeam("crew", text, ""); err != nil {
		t.Fatal(err)
	}
	before := files(t, outside)
	for name, p := range map[string][2]string{
		"the file":          {text, filepath.Join(outside, "f")},
		"its folder":        {filepath.Dir(text), outside},
		"the narrow folder": {narrow, filepath.Join(outside, "narrow")},
		"above the narrow":  {filepath.Join(work, "mid"), outside},
	} {
		aside := filepath.Join(work, "aside")
		_ = os.Remove(aside)
		link(t, p[1], aside)
		stop := exchanged(t, p[0], aside)
		tries, read, out := 0, 0, map[string]int{}
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); tries++ {
			b, err := r.ReadFile(text)
			if err == nil {
				read++
			}
			if strings.Contains(string(b), private) {
				out["read"]++
			}
			if _, team, _ := r.TeamText("crew"); strings.Contains(team, private) {
				out["read as the text of a team"]++
			}
			_ = r.writeFile(text, []byte("own"), 0o755, 0o644)
			_ = r.SetTeamText("crew", "own")
			r.linkSettings("a", narrow, "/nowhere")
		}
		times := stop()
		after := files(t, outside)
		for f := range after {
			if before[f] != after[f] {
				out["changed: "+f]++
				write(t, filepath.Join(outside, f), private)
			}
		}
		if _, err := os.Lstat(filepath.Join(outside, ".mcp.json")); err == nil {
			out["a link was made outside"]++
			_ = os.Remove(filepath.Join(outside, ".mcp.json"))
		}
		if read == 0 {
			t.Errorf("%s: nothing was read in %d rounds, so this shows nothing", name, tries)
		}
		if len(out) > 0 {
			t.Errorf("%s: %d rounds, %d exchanges, and the daemon was led out: %v", name, tries, times, out)
		}
	}
}
