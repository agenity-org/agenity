package delivery

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// A real browser with a real window and an extension of its own, inside the walls of a round. It needs
// what the page of Agenity needs for its own tests: web/node_modules and the browsers of its Playwright.
// Where they are not, nothing is proven and the test says so.
func TestABrowserInTheWalls(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("there is no node")
	}
	if node, err = filepath.EvalSymlinks(node); err != nil {
		t.Fatal(err)
	}
	modules, err := filepath.Abs("../../web/node_modules")
	if err != nil {
		t.Fatal(err)
	}
	browsers := os.Getenv("PLAYWRIGHT_BROWSERS_PATH")
	for _, needed := range []string{filepath.Join(modules, "playwright"), browsers} {
		if _, err := os.Stat(needed); err != nil {
			t.Skip("npm ci in web and PLAYWRIGHT_BROWSERS_PATH are needed: ", err)
		}
	}
	for _, c := range []struct {
		name string
		own  bool
		run  []string
	}{
		{"beside small", false, []string{"env", "WINDOW=small", node, "walk.mjs"}},
		{"beside no window", false, []string{"env", "WINDOW=no", node, "walk.mjs"}},
		{"beside window", false, []string{node, "walk.mjs"}},
		{"in a box small", true, []string{"env", "WINDOW=small", node, "walk.mjs"}},
		{"in a box no window", true, []string{"env", "WINDOW=no", node, "walk.mjs"}},
		{"in a box window", true, []string{node, "walk.mjs"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			own := t.TempDir()
			tree, home, tmp := filepath.Join(own, "tree"), filepath.Join(own, "home"), filepath.Join(own, "tmp")
			for _, dir := range []string{home, tmp} {
				if err := os.Mkdir(dir, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.CopyFS(tree, os.DirFS("testdata/browser")); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(modules, filepath.Join(tree, "node_modules")); err != nil {
				t.Fatal(err)
			}
			if c.run[0], err = exec.LookPath(c.run[0]); err != nil {
				t.Fatal(err)
			}
			spec := Spec{Run: c.run, Dir: tree, Env: append(boxEnv(home, tmp, filepath.Join(own, "cache")), "PLAYWRIGHT_BROWSERS_PATH="+browsers),
				Write: []string{own, tmp}, Screen: true, Read: []string{filepath.Dir(filepath.Dir(node)), modules, browsers}}
			if c.own { // as in a container, which has its own /tmp
				spec.Folder, spec.Most = own, 4<<30
			}
			ctx, cancel := context.WithTimeout(t.Context(), 4*time.Minute) // far more than it takes, on a full computer too
			defer cancel()
			var said bytes.Buffer
			e, err := runBox(ctx, []string{os.Args[0]}, spec, &said)
			t.Logf("%+v %v\n%s", e, err, said.Bytes()[max(0, said.Len()-1800):])
			if err != nil || e.Code != 0 {
				t.Fail()
			}
		})
	}
}
