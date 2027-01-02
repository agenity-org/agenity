package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/agenity-org/agenity/connectors"
	"github.com/agenity-org/agenity/internal/browsers/browserstest"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// Somebody adds a tool of their own that has the browsers for tests, and chooses it (docs/adr/0104). No line of the program knows it. An agent
// runs the walk of its project and gets this browser from it, and in a project that goes without one it reads why in one sentence.
func TestAToolOfSomebodyElseHasTheBrowser(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	starts, store := kits.All().Starts, browserstest.Plain(t)
	h := newHouse(t, ".local/state/chepherd", "repos/shop", "repos/mill")
	program := filepath.Join(t.TempDir(), starts.Name)
	for name, text := range map[string]string{
		program: "#!/bin/sh\nif [ -n \"$" + browserstest.Folder + "\" ]; then exec \"$" + browserstest.Folder + "/" + browserstest.Program + "\"; fi\necho walked without one\n",
		// Each agent of this test is a shell that runs the walk at its start.
		filepath.Join(h.home, ".profile"):                          fmt.Sprintf("[ -f %s ] || return 0\n%s=%s %s %s > walk.part 2>&1\nmv walk.part walked\n", browserstest.LockFile, kitstest.Program, program, h.bin, starts.Calls("walk")),
		filepath.Join(h.home, "repos/shop", browserstest.LockFile): browserstest.Lock("1.66.0"),
		filepath.Join(h.home, "repos/mill", browserstest.LockFile): browserstest.Lock("1.66.0"),
	} {
		if err := os.WriteFile(name, []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for _, project := range []string{"shop", "mill"} { // the files that git knows name the version
		folder := filepath.Join(h.home, "repos", project)
		for _, args := range [][]string{{"init", "-q"}, {"add", browserstest.LockFile}} {
			if out, err := exec.Command("git", append([]string{"-C", folder}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v %s", args, err, out)
			}
		}
	}
	h.starts()

	code, says := h.post(h.http+"/api/v1/connectors/read", "", map[string]any{"files": map[string][]byte{"heron/connector.yaml": []byte(browserstest.Connector(store.Tool(), store.URL+"/"))}})
	var read struct{ Sum string }
	if err := json.Unmarshal([]byte(says), &read); err != nil || code != http.StatusOK {
		t.Fatalf("%d %s", code, says)
	}
	if code, says := h.post(h.http+"/api/v1/connectors", "", map[string]any{"sum": read.Sum}); code != http.StatusOK {
		t.Fatalf("%d %s", code, says)
	}
	lets := func(by, project string, want int) {
		t.Helper()
		if code, says := h.send(http.MethodPut, "/api/v1/connectors/jobs/browser", map[string]any{"by": by, "project": project}); code != want {
			t.Errorf("%s in %q: %d %s", by, project, code, says)
		}
	}
	lets(browserstest.ID, "", http.StatusOK)

	walks := 0
	walk := func(project string, want ...string) {
		t.Helper()
		walks++
		folder := filepath.Join(h.home, "repos", project)
		if code, says := h.post(h.http+"/api/v1/sessions", "", map[string]any{"name": fmt.Sprint(project, walks), "agent": "sovereign-shell", "team": project, "cwd": folder}); code != http.StatusCreated {
			t.Fatalf("%d %s", code, says)
		}
		said, file := "", filepath.Join(folder, "walked")
		for end := time.Now().Add(2 * time.Minute); ; time.Sleep(50 * time.Millisecond) {
			if b, err := os.ReadFile(file); err == nil {
				said = string(b)
				break
			}
			if time.Now().After(end) {
				t.Fatalf("no walk in %s\n%s", project, h.output())
			}
		}
		if err := os.Remove(file); err != nil {
			t.Fatal(err)
		}
		for _, one := range want {
			if !strings.Contains(said, one) {
				t.Errorf("the agent in %s reads %[3]q, without %[2]q", project, one, said)
			}
		}
	}
	walk("shop", "[Kestrel for Heron 1.66.0 is fetched now, which a file of the project names]", "kestrel-linux/program")
	walk("mill", "kestrel-linux/program")
	if told := store.Told.Load(); told != 1 {
		t.Errorf("the tool was asked %d times for one version", told)
	}

	// One project goes without it, and no project has another one than all.
	lets("nobody", "mill", http.StatusOK)
	lets(browserstest.ID, "shop", http.StatusConflict)
	walk("mill", "[Kestrel for Heron 1.66.0 is not brought: it is switched off]", "walked without one")
	walk("shop", "kestrel-linux/program")
	h.starts()
	if is := h.get("/api/v1/connectors"); !strings.Contains(is, `{"id":"browser","now":{"":"heron","mill":"nobody"},"for_all":true}`) {
		t.Errorf("what the page gets: %s", is[max(0, strings.Index(is, `"jobs"`)):])
	}
}
