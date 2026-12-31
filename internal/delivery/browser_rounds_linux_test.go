package delivery

import (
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
)

const lockOfPlaywright = `{"lockfileVersion":3,"packages":{"node_modules/playwright-core":{"version":"1.62.1"}}}`

const lineWithWalk = scriptLine + "[tasks.walk]\nrun = \"sh tasks/walk\"\n"

// hasBrowsers gives the rounds a store of browsers, which stands in for the real ones.
func (b *bench) hasBrowsers() *browserstest.Store {
	store := browserstest.New(b.t)
	b.browser = &browsers.Kept{Dir: filepath.Join(b.t.TempDir(), "browsers"), From: store.Sources()}
	return store
}

// A project whose lock file names Playwright has its Chromium in the round, in a folder that it only reads, and a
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
set -- "$PLAYWRIGHT_BROWSERS_PATH"/chromium-77/chrome-linux*/program
[ -x "$1" ] && "$1" || { echo "there is no browser: $1"; exit 1; }
if echo x 2>/dev/null > "$PLAYWRIGHT_BROWSERS_PATH/mine" || rm "$1" 2>/dev/null; then echo "it can be changed"; exit 1; fi
[ "$PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD" = 1 ] || { echo "it would be fetched again"; exit 1; }
`
	if _, err := os.Stat(screenProgram); err == nil || os.Getenv("AGENITY_TEST_PODMAN") != "" {
		looks += `[ -n "$DISPLAY" ] && [ -S "/tmp/.X11-unix/X${DISPLAY#:}" ] && [ -r "$XAUTHORITY" ] || { echo "there is no display: $DISPLAY"; exit 1; }` + "\necho \"display $DISPLAY\"\n"
	}
	// Somewhere in the repository, and not at its top.
	first := b.ends(b.push("feat/a", "a (#7)", map[string]string{"page/package-lock.json": lockOfPlaywright, CommandsFile: lineWithWalk, "tasks/check": looks, "tasks/walk": looks}), Green)
	log := read(t, b.rounds.LogFile(first.ID))
	if !strings.Contains(log, "[Chromium for Playwright 1.62.1 is fetched now, which the lock file names]") || box != strings.Contains(log, "[Chromium for Playwright 1.62.1 was laid in, in ") {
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

// A project without Playwright gets nothing, and nobody asks for it.
func TestNoBrowserWhereNobodyWantsOne(t *testing.T) {
	b := newBench(t)
	store := b.hasBrowsers()
	b.run()
	b.ends(b.push("feat/a", "a (#7)", map[string]string{"package-lock.json": `{"packages":{"node_modules/left-pad":{"version":"1.3.0"}}}`,
		"tasks/check": honest + "[ -z \"$PLAYWRIGHT_BROWSERS_PATH$DISPLAY\" ] || { echo for nothing; exit 1; }\n"}), Green)
	if n := store.Asked.Load(); n != 0 {
		t.Errorf("asked %d times", n)
	}
}

// Whoever cannot have the browser hears why and what helps, and not that their change is bad. A project whose tests do
// not start it now does not hear of it at all.
func TestTheBrowserCannotBeHad(t *testing.T) {
	b := newBench(t)
	store := b.hasBrowsers()
	store.Spoil = func(w http.ResponseWriter, r *http.Request) bool {
		if strings.HasSuffix(r.URL.Path, ".zip") {
			http.Error(w, "", http.StatusForbidden)
			return true
		}
		return false
	}
	b.run()
	files := map[string]string{"package-lock.json": lockOfPlaywright, "tasks/check": honest, CommandsFile: lineWithWalk, "tasks/walk": "echo opened\n"}
	b.ends(b.push("feat/a", "a (#7)", files), Green)

	files["tasks/walk"] = "echo \"browserType.launch: Executable doesn't exist at /x/chromium-77/chrome-linux64/chrome\"; exit 1\n"
	one := b.ends(b.push("feat/a", "b (#7)", files), Broke)
	if !strings.HasPrefix(one.Words, "Walk needs a browser, and Chromium for Playwright 1.62.1 could not be fetched: chromium-77: ") || !strings.Contains(one.Words, "403 Forbidden") ||
		!strings.Contains(one.Help, "storage.googleapis.com") || strings.Contains(one.Words, "\n") {
		t.Errorf("%q %q", one.Words, one.Help)
	}
	if said := strings.Join(b.toPerson(), "\n"); !strings.Contains(said, "could not be fetched") || !strings.Contains(said, "storage.googleapis.com") {
		t.Errorf("the person: %q", said)
	}
}

// In a box somebody else can help than beside Agenity: whoever makes its image.
func TestTheImageOfTheBoxHasNoDisplay(t *testing.T) {
	b := newBench(t)
	b.hasBrowsers()
	defer b.nothingLeft(b.boxed())
	b.run()
	one := b.ends(b.push("feat/a", "a (#7)", map[string]string{"package-lock.json": lockOfPlaywright, "tasks/check": "echo 'ERROR: Missing X server or $DISPLAY'\nexit 1\n"}), Broke)
	if want := "Check opens the window of a browser, and there is no display for it in the container of the check."; one.Words != want || one.Help != helpNoBrowserIn {
		t.Errorf("%q %q", one.Words, one.Help)
	}
}

// What of the computer a browser misses is not the fault of the change either. Another browser than Chromium is.
func TestTheBrowserDoesNotStart(t *testing.T) {
	b := newBench(t)
	b.hasBrowsers()
	b.run()
	for said, want := range map[string]string{
		"Host system is missing dependencies to run browsers.":                                                 "libraries of the system are missing",
		"/x/chrome: error while loading shared libraries: libnss3.so: cannot open shared object file":          "libraries of the system are missing",
		"[err] ERROR:ozone_platform_x11.cc:259] Missing X server or $DISPLAY":                                  "there is no display for it",
		"FATAL:process_singleton_posix.cc:297] Check failed: . socket() failed: Permission denied (13)":        "no socket of its own",
		"browserType.launch: Executable doesn't exist at /home/x/ms-playwright/firefox-5/firefox/firefox\nx y": "The tests want Firefox, and Agenity has Chromium for them.",
	} {
		state := Broke
		if strings.Contains(want, "Firefox") {
			state = Red
		}
		one := b.ends(b.push("feat/a", said+" (#7)", map[string]string{"package-lock.json": lockOfPlaywright, "said": said + "\n", "tasks/check": "cat said\nexit 1\n"}), state)
		if !strings.Contains(one.Words, want) || state == Broke && one.Help == "" {
			t.Errorf("%s: %q %q", said, one.Words, one.Help)
		}
	}
}
