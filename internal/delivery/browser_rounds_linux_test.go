package delivery

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/browsers/browserstest"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// namesItsBrowser is the file of a project whose tests drive one.
var namesItsBrowser = browserstest.Lock("1.62.1")

const lineWithWalk = scriptLine + "[tasks.walk]\nrun = \"sh tasks/walk\"\n"

// hasBrowsers gives the rounds a store of browsers and a tool that knows them, which stand in for the real ones.
func (b *bench) hasBrowsers() *browserstest.Store {
	store := browserstest.New(b.t)
	b.browser, b.tests = store.Kept(filepath.Join(b.t.TempDir(), "browsers")), store.Chosen("")
	return store
}

// A project that names its browser has it in the round, in a folder that it only reads, and a
// display that nobody sees. It is fetched once.
func TestABrowserForTheChecks(t *testing.T) {
	for name, box := range map[string]bool{"beside Agenity": false, "in a box": true} {
		t.Run(name, func(t *testing.T) { hasItsBrowser(t, box) })
	}
}

func hasItsBrowser(t *testing.T, box bool) {
	if walls := WallsHere(); !box && (!walls.Files || !walls.Sockets) {
		t.Skip("no walls here")
	}
	b := newBench(t)
	store := b.hasBrowsers()
	if box {
		defer b.nothingLeft(b.boxed())
	}
	b.run()
	looks := honest + `
set -- "$HERON_BROWSERS"/` + browserstest.Program + `
[ -x "$1" ] && "$1" || { echo "there is no browser: $1"; exit 1; }
if echo x 2>/dev/null > "$HERON_BROWSERS/mine" || rm "$1" 2>/dev/null; then echo "it can be changed"; exit 1; fi
[ "$HERON_FETCHES" = no ] || { echo "it would be fetched again"; exit 1; }
`
	if _, err := os.Stat(screenProgram); err == nil || os.Getenv("AGENITY_TEST_PODMAN") != "" {
		looks += `[ -n "$DISPLAY" ] && [ -S "/tmp/.X11-unix/X${DISPLAY#:}" ] && [ -r "$XAUTHORITY" ] || { echo "there is no display: $DISPLAY"; exit 1; }` + "\necho \"display $DISPLAY\"\n"
	}
	// Somewhere in the repository, and not at its top.
	first := b.ends(b.push("feat/a", "a (#7)", map[string]string{"page/" + browserstest.LockFile: namesItsBrowser, toRun.File: lineWithWalk, "tasks/check": looks, "tasks/walk": looks}), Green)
	log := read(t, b.rounds.LogFile(first.ID))
	if !strings.Contains(log, "[Kestrel for Heron 1.62.1 is fetched now, which a file of the project names]") || box != strings.Contains(log, "[Kestrel for Heron 1.62.1 was laid in, in ") {
		t.Error(log)
	}
	asked := store.Asked.Load()
	second := b.ends(b.push("feat/a", "b (#7)", map[string]string{"news": "x\n"}), Green)
	if store.Asked.Load() != asked || strings.Contains(read(t, b.rounds.LogFile(second.ID)), "is fetched now") {
		t.Errorf("it was fetched again: %d and %d", asked, store.Asked.Load())
	}
	// Nothing of a display stays.
	for line := range strings.Lines(log) {
		if number, is := strings.CutPrefix(strings.TrimSpace(line), "display :"); is {
			if _, err := os.Lstat("/tmp/.X11-unix/X" + number); err == nil {
				t.Errorf("the display %s is still there", number)
			}
		}
	}
}

// The new tests run alone too, without the change and with a broken program (docs/adr/0049). One that opens a window has its display there as well:
// without it each of them would be red, and it would look as if it noticed something.
func TestTheNewTestsHaveTheDisplayToo(t *testing.T) {
	kitstest.Needs(t, kits.Starts, "python")
	if walls := WallsHere(); !walls.Files || !walls.Sockets {
		t.Skip("no walls here")
	}
	if _, err := os.Stat(screenProgram); err != nil {
		t.Skip("no Xvfb here")
	}
	b := newBench(t)
	b.strict, b.limit = true, 4*time.Minute // a third of it is for the new tests, on a full computer too
	if err := os.WriteFile(b.mise, []byte("#!/bin/sh\ncase $1 in run) exec sh \"tasks/$2\" ;; exec) shift 2; exec \"$@\" ;; esac\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	b.hasBrowsers()
	b.push("main", "a shop (#1)", map[string]string{browserstest.LockFile: namesItsBrowser, "tasks/check": honest + "[ -z \"$ALL\" ] || sh tools/pytest -q\n", "shop.py": "price = 3\n",
		"tools/pytest": "[ -n \"$DISPLAY\" ] || { echo 'FAILED test_shop.py::test_price - no display'; echo 'FAILED test_shop.py::test_lazy - no display'; exit 1; }\n" + shopTests})
	b.run()
	tests := "from shop import price\n\ndef test_price():\n    assert price == 3\n\ndef test_lazy():\n    assert True\n"
	one := b.ends(b.change("feat/7-a", "tests (#7)", map[string]string{"test_shop.py": tests}), Red)
	if len(one.Changes) != 1 || one.First != `the test "test_lazy" of test_shop.py was never red, not even with a broken program` {
		t.Errorf("it says %q: %+v\n%s", one.First, one.Changes, read(t, b.rounds.LogFile(one.ID)))
	}
}

// The display is there for as long as its step, also when that takes minutes.
func TestTheDisplayStays(t *testing.T) {
	if _, err := os.Stat(screenProgram); err != nil {
		t.Skip("no Xvfb here")
	}
	s, err := opensScreen(self(t)[0], Spec{Env: []string{"TMPDIR=" + t.TempDir()}})
	if err != nil {
		t.Fatal(err)
	}
	for range 5 { // Go does that by itself every two minutes
		runtime.GC()
		time.Sleep(100 * time.Millisecond)
	}
	if line, err := net.Dial("unix", s.socket); err != nil {
		t.Error(err)
	} else {
		_ = line.Close()
	}
	s.close()
	if _, err := os.Lstat(s.socket); err == nil {
		t.Error("its socket is still there")
	}
}

// A project that names none gets nothing, and nobody asks for it.
func TestNoBrowserWhereNobodyWantsOne(t *testing.T) {
	b := newBench(t)
	store := b.hasBrowsers()
	b.run()
	b.ends(b.push("feat/a", "a (#7)", map[string]string{browserstest.LockFile: "plover 1.3.0\n",
		"tasks/check": honest + "[ -z \"$HERON_BROWSERS$DISPLAY\" ] || { echo for nothing; exit 1; }\n"}), Green)
	if n := store.Asked.Load(); n != 0 {
		t.Errorf("asked %d times", n)
	}
}

// Whoever cannot have the browser hears why and what helps, and not that their change is bad. A project whose tests do
// not start it now does not hear of it at all.
func TestTheBrowserCannotBeHad(t *testing.T) {
	b := newBench(t)
	store := b.hasBrowsers()
	host := strings.TrimPrefix(store.URL, "https://")
	store.Spoil = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, ".zip") {
			http.Error(w, "", http.StatusForbidden)
			return true
		}
		return false
	}
	b.run()
	files := map[string]string{browserstest.LockFile: namesItsBrowser, "tasks/check": honest, toRun.File: lineWithWalk, "tasks/walk": "echo opened\n"}
	b.ends(b.push("feat/a", "a (#7)", files), Green)

	files["tasks/walk"] = "echo \"" + browserstest.Misses + "\"; exit 1\n"
	one := b.ends(b.push("feat/a", "b (#7)", files), Broke)
	if !strings.HasPrefix(one.Words, "Walk needs a browser, and Kestrel for Heron 1.62.1 could not be fetched: kestrel-77: ") || !strings.Contains(one.Words, "403 Forbidden") ||
		!strings.Contains(one.Help, " reaches "+host+". ") || strings.Contains(one.Words, "\n") {
		t.Errorf("%q %q", one.Words, one.Help)
	}
	if said := strings.Join(b.toPerson(), "\n"); !strings.Contains(said, "could not be fetched") || !strings.Contains(said, host) {
		t.Errorf("the person: %q", said)
	}
}

// A box somewhere else can have another processor than this computer. A browser for this one does not start there.
func TestTheBrowserIsForTheProcessorOfTheBox(t *testing.T) {
	other := map[string]string{"amd64": "arm64", "arm64": "amd64"}[runtime.GOARCH]
	if other == "" {
		t.Skip("there are browsers for two kinds of processors")
	}
	b := newBench(t)
	b.hasBrowsers()
	at := b.inBuilding("AGENITY_TEST_PROCESSOR=" + other)
	b.run()
	b.choose("cellar")
	b.ends(b.push("feat/a", "a (#7)", map[string]string{browserstest.LockFile: namesItsBrowser,
		"tasks/check": honest + "case $HERON_BROWSERS in *-" + other + ") ;; *) echo \"it is $HERON_BROWSERS\"; exit 1 ;; esac\n"}), Green)
	b.nothingLeft(at)
}

// In a box somebody else can help than beside Agenity: whoever makes its image.
func TestTheImageOfTheBoxHasNoDisplay(t *testing.T) {
	b := newBench(t)
	b.hasBrowsers()
	defer b.nothingLeft(b.boxed())
	b.run()
	one := b.ends(b.push("feat/a", "a (#7)", map[string]string{browserstest.LockFile: namesItsBrowser, "tasks/check": "echo 'ERROR: Missing X server or $DISPLAY'\nexit 1\n"}), Broke)
	if want := "Check opens the window of a browser, and there is no display for it in the container of the check."; one.Words != want || one.Help != fmt.Sprintf(helpNoBrowserIn, browserstest.Has) {
		t.Errorf("%q %q", one.Words, one.Help)
	}
}

// The disk has no room for a browser: nothing is fetched, and whoever reads the check knows what helps.
func TestThereIsNoRoomForTheBrowser(t *testing.T) {
	b := newBench(t)
	store := b.hasBrowsers()
	b.browser.Free = func(string) (int64, error) { return 1<<30 + 1<<29, nil }
	store.Spoil = func(w http.ResponseWriter, r *http.Request) bool { // it says the size of a real one, and hands none out
		if r.Method == http.MethodHead && strings.HasPrefix(r.URL.Path, "/kestrel") {
			w.Header().Set("Content-Length", fmt.Sprint(151<<20))
			return true
		}
		if r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, ".zip") {
			t.Error("somebody fetches " + r.URL.Path)
		}
		return false
	}
	b.run()
	one := b.ends(b.push("feat/a", "a (#7)", map[string]string{browserstest.LockFile: namesItsBrowser,
		"tasks/check": "echo \"" + browserstest.Misses + "\"; exit 1\n"}), Broke)
	if want := "Check needs a browser, and Kestrel for Heron 1.62.1 could not be fetched: the disk has 1.5 GB free, and it needs 0.9 GB. 1.0 GB more stay free for all else."; one.Words != want || one.Help != fmt.Sprintf(helpRoom, browserstest.Name) {
		t.Errorf("%q %q", one.Words, one.Help)
	}
	if left, _ := filepath.Glob(filepath.Join(b.browser.Dir, "*")); len(left) != 0 {
		t.Errorf("it left %q", left)
	}
}

// Nobody brings the browser of this project. Its tests can have one of their own, and when they miss it, whoever reads the check knows who
// could bring it.
func TestNobodyBringsTheBrowser(t *testing.T) {
	b := newBench(t)
	store := b.hasBrowsers()
	heron := b.tests.By
	crane := browsers.By{ID: "crane", Name: "Crane", Known: browsers.Known{Has: "Merlin", Version: []browsers.Names{{Files: []string{"crane.lock"}, Words: "^(.+)$"}}}}
	b.tests = browsers.Choice{Why: "it is switched off", Others: []browsers.By{heron}}
	b.run()
	files := map[string]string{browserstest.LockFile: namesItsBrowser, "tasks/check": honest + "[ -z \"$HERON_BROWSERS$HERON_FETCHES\" ] || { echo for nothing; exit 1; }\n"}
	own := b.ends(b.push("feat/a", "a (#7)", files), Green)
	if log := read(t, b.rounds.LogFile(own.ID)); !strings.Contains(log, "[Kestrel for Heron 1.62.1 is not brought: it is switched off]") {
		t.Error(log)
	}
	files["tasks/check"] = "echo \"" + browserstest.Misses + "\"; exit 1\n"
	one := b.ends(b.push("feat/a", "b (#7)", files), Broke)
	if want := "Check needs a browser, and nobody brings Kestrel for Heron 1.62.1: it is switched off."; one.Words != want || one.Help != helpNobody {
		t.Errorf("%q %q", one.Words, one.Help)
	}
	b.tests = browsers.Choice{By: crane, Others: []browsers.By{heron}}
	one = b.ends(b.push("feat/a", "c (#7)", files), Broke)
	if want := "Check needs a browser, and nobody brings Kestrel for Heron 1.62.1: Crane was chosen for the browsers, and the project needs one of Heron."; one.Words != want || one.Help != helpNobody {
		t.Errorf("%q %q", one.Words, one.Help)
	}
	if n := store.Asked.Load(); n != 0 {
		t.Errorf("asked %d times", n)
	}
}

// What of the computer a browser misses is not the fault of the change either. Another browser than the one that is brought is.
func TestTheBrowserDoesNotStart(t *testing.T) {
	b := newBench(t)
	b.hasBrowsers()
	b.run()
	for said, want := range map[string]string{
		browserstest.NoLibraries: "libraries of the system are missing",
		"Heron sees no display":  "there is no display for it",
		"/x/chrome: error while loading shared libraries: libnss3.so: cannot open shared object file":   "libraries of the system are missing",
		"[err] ERROR:ozone_platform_x11.cc:259] Missing X server or $DISPLAY":                           "there is no display for it",
		"FATAL:process_singleton_posix.cc:297] Check failed: . socket() failed: Permission denied (13)": "no socket of its own",
		browserstest.MissesOther + "\nx y":                                                              "The tests want Osprey, and Agenity has Kestrel for them.",
	} {
		state := Broke
		if strings.Contains(want, "Osprey") {
			state = Red
		}
		one := b.ends(b.push("feat/a", said+" (#7)", map[string]string{browserstest.LockFile: namesItsBrowser, "said": said + "\n", "tasks/check": "cat said\nexit 1\n"}), state)
		if !strings.Contains(one.Words, want) || state == Broke && one.Help == "" {
			t.Errorf("%s: %q %q", said, one.Words, one.Help)
		}
	}
}
