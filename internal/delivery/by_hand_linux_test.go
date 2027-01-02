package delivery

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/browsers/browserstest"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
)

// Whoever runs the commands of a project in its folder has the browser of its tests too, in the version of the lock file,
// also while that is in no commit yet.
func TestByHand(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	dir, store := t.TempDir(), browserstest.New(t)
	gitIn(t, dir, "init", "-q")
	put(t, dir, map[string]string{".gitignore": "node_modules\n", "node_modules/a/" + browserstest.LockFile: browserstest.Lock("1.50.0"), "page/x": "x\n"})
	daemons, own, chosen := store.Kept(t.TempDir()), store.Kept(t.TempDir()), store.Chosen("")
	var said strings.Builder
	hand := func(in string, env []string, args ...string) (string, bool) {
		t.Helper()
		more, window := ByHand(t.Context(), in, args, env, func() browsers.Choice { return chosen }, []*browsers.Kept{daemons, own}, &said)
		if len(more) > 0 && !slices.Contains(more, "HERON_FETCHES=no") {
			t.Errorf("%q", more)
		}
		return valueOf(more, browserstest.Folder), window
	}
	at := func(k *browsers.Kept) string {
		folder, _ := k.Folder(chosen.By, "1.62.1", runtime.GOARCH)
		return folder
	}
	is := func(when, got string, window bool, want string, wants bool) {
		t.Helper()
		if got != want || window != wants {
			t.Errorf("%s: %q %v, want %q %v", when, got, window, want, wants)
		}
	}
	got, window := hand(dir, nil, "run", "walk")
	is("no lock file", got, window, "", false)
	put(t, dir, map[string]string{"page/" + browserstest.LockFile: namesItsBrowser})
	for _, args := range [][]string{{"run", "build"}, {"--version"}, {"install"}, nil} {
		got, window = hand(dir, nil, args...)
		is("nothing that starts a browser", got, window, "", false)
	}
	got, window = hand(dir, []string{browserstest.Folder + "=/mine"}, "run", "walk")
	is("they have their own", got, window, "", false)
	if n := store.Asked.Load(); n != 0 {
		t.Errorf("asked %d times for nothing", n)
	}
	got, window = hand(filepath.Join(dir, "page"), nil, "run", "walk")
	is("a walk, from a folder below", got, window, at(own), true)
	if _, here := daemons.Folder(chosen.By, "1.62.1", runtime.GOARCH); here {
		t.Error("it was fetched into the folder of the daemon")
	}
	got, window = hand(dir, nil, "run", "build")
	is("it is here now", got, window, at(own), true)
	got, window = hand(dir, nil, "run", "setup")
	is("the setup opens no window", got, window, at(own), false)
	if _, err := daemons.Get(t.Context(), chosen.By, "1.62.1", runtime.GOARCH); err != nil {
		t.Fatal(err)
	}
	asked := store.Asked.Load()
	got, window = hand(dir, nil, toRun.Exec(".", "heron", "test")...)
	is("the daemon has it", got, window, at(daemons), true)
	if store.Asked.Load() != asked {
		t.Error("it was fetched once more")
	}
	// Somebody has switched it off for this project.
	said.Reset()
	chosen = browsers.Choice{Why: "it is switched off", Others: []browsers.By{chosen.By}}
	got, window = hand(dir, nil, "run", "build")
	is("off, and nothing starts a browser", got, window, "", false)
	if said.String() != "" {
		t.Errorf("it says %q", said.String())
	}
	got, window = hand(dir, nil, "run", "walk")
	is("off", got, window, "", false)
	if said.String() != "[Kestrel for Heron 1.62.1 is not brought: it is switched off]\n" {
		t.Errorf("it says %q", said.String())
	}
}

// The display is there for as long as the program runs, and what the program says at its end is said on.
func TestWithScreen(t *testing.T) {
	if _, err := os.Stat(screenProgram); err != nil {
		t.Skip("no Xvfb here")
	}
	seen := filepath.Join(t.TempDir(), "seen")
	code, err := WithScreen(self(t)[0], "/bin/sh", []string{"sh", "-c", `[ -S "/tmp/.X11-unix/X${DISPLAY#:}" ] && [ -r "$XAUTHORITY" ] && printf %s "${DISPLAY#:}" > "$SEEN"; exit 3`}, []string{"PATH=/usr/bin:/bin", "SEEN=" + seen}, os.Stderr)
	number, _ := os.ReadFile(seen)
	if err != nil || code != 3 || len(number) == 0 {
		t.Fatalf("%d %v, display %q", code, err, number)
	}
	if _, err := os.Lstat(filepath.Join(screenSockets, "X"+string(number))); err == nil {
		t.Errorf("the display %s is still there", number)
	}
}
