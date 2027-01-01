package delivery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
)

// The browser that the tests of a project drive. Agenity fetches it, in the version that the lock file names, and a
// round reads it. docs/adr/0058-a-browser-for-the-checks.md

// browser is that of one round. It has no version where the project drives none.
type browser struct {
	version string // of Playwright
	folder  string // "" when it could not be had, and why says it
	why     string
	help    string // what helps then
	boxed   bool   // the round has a container of its own
}

// browserOf looks which one the files of a commit want, and waits until it is here. It never ends a round: a project can
// have Playwright and still not need its browser now, see lacks.
func (r *Rounds) browserOf(ctx context.Context, tree, processor string, log io.Writer) (b browser) {
	if r.Browsers == nil {
		return b
	}
	names, err := r.git(ctx, tree, append([]string{"ls-files", "-z", "--"}, browsers.LockFiles...)...)
	if err != nil {
		return b
	}
	if b.version = wantedIn(tree, names); b.version != "" {
		b.comes(ctx, r.Browsers, processor, log)
	}
	return b
}

// wantedIn is the version of Playwright that one of these lock files names, "" for none.
func wantedIn(tree, names string) string {
	root, err := os.OpenRoot(tree)
	if err != nil || names == "" {
		return ""
	}
	defer root.Close()
	const most = 50 // of a repository with many parts
	for i, name := range strings.Split(strings.TrimSuffix(names, "\x00"), "\x00") {
		if version := browsers.Wanted(name, []byte(place{root}.read(name))); version != "" || i == most {
			return version
		}
	}
	return ""
}

// comes waits until the browser is here.
func (b *browser) comes(ctx context.Context, kept *browsers.Kept, processor string, log io.Writer) {
	if _, here := kept.Folder(b.version, processor); !here {
		_, _ = fmt.Fprintf(log, "[Chromium for Playwright %s is fetched now, which the lock file names]\n", b.version)
	}
	var err error
	if b.folder, err = kept.Playwright(ctx, b.version, processor); err != nil {
		b.help = helpBrowser
		if no := (*browsers.NoRoom)(nil); errors.As(err, &no) {
			b.help = helpRoom
		}
		b.folder, b.why = "", strings.TrimSuffix(inOneLine(strings.Split(err.Error(), "\n")), ".")
		_, _ = fmt.Fprintf(log, "[Chromium for Playwright %s is not here: %s]\n", b.version, b.why)
	}
}

// browses lays the browser of the project into a box, which reaches none of the hosts it comes from. The box unpacks it
// before anything of the change runs, and each step can only read it.
func (c *container) browses(ctx context.Context, r *Rounds, tree string) error {
	c.browser = r.browserOf(ctx, tree, c.processor, c.log)
	c.browser.boxed = true
	if c.browser.folder == "" {
		return nil
	}
	began, name := time.Now(), filepath.Base(c.browser.folder)
	out, in := io.Pipe()
	go func() { _ = in.CloseWithError(pack(filepath.Dir(c.browser.folder), in, name)) }()
	defer out.Close() // a box that has gone reads no more
	if _, err := c.asks(ctx, out, boxStock); err != nil {
		return fmt.Errorf("the browser for its tests does not get into the box: %w", err)
	}
	c.browser.folder = "{box}/" + name
	_, _ = fmt.Fprintf(c.log, "[Chromium for Playwright %s was laid in, in %s]\n", c.browser.version, inWords(time.Since(began)))
	return nil
}

// goesInto tells a step of it: it reads the folder, and a check, a walk and the new tests alone get a display.
func (b browser) goesInto(spec *Spec, step string) {
	if b.folder == "" {
		return
	}
	spec.Env = append(spec.Env, b.env()...)
	spec.Read = append(spec.Read, b.folder)
	spec.Screen = step == stepCheck || step == stepWalk || step == stepTests || step == stepIts
}

// env tells Playwright where its browsers are, and that it need not fetch them once more.
func (b browser) env() []string {
	return []string{"PLAYWRIGHT_BROWSERS_PATH=" + b.folder, "PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1"}
}

const (
	helpBrowser     = "Look whether the computer on which Agenity runs reaches " + browsers.Hosts + ". Agenity tries it again by itself."
	helpRoom        = "It helps to make the disk larger on which Agenity keeps its state, or to take away from it what nobody needs. One browser serves all projects that name the same version of Playwright. Agenity tries it again by itself."
	helpLibraries   = "Whoever looks after that computer runs `npx playwright install-deps chromium` there: it names what is missing and installs it."
	helpScreen      = "Whoever looks after that computer installs Xvfb, a display that nobody sees. The package is called xvfb."
	helpNoBrowserIn = "Agenity's own image for agents has them since this version. Where another image is set, whoever makes it puts Xvfb and the libraries of Chromium into it."
	helpSockets     = "It needs Linux 5.14 or newer, and rights for that where Agenity runs in a container (seccomp)."
)

// What a browser and Playwright write when they do not start.
var (
	noBrowser   = regexp.MustCompile(`Executable doesn't exist at|npx playwright install`)
	noLibrary   = regexp.MustCompile(`Host system is missing dependencies|error while loading shared libraries: lib`)
	noScreen    = regexp.MustCompile(`Missing X server or \$DISPLAY|without having a XServer running`)
	noSocket    = regexp.MustCompile(`socket\(\) failed: Permission denied`)
	anotherKind = regexp.MustCompile(`Executable doesn't exist at \S*/(firefox|webkit)-\d+/`)
)

// lacks says what a step missed whose browser did not start, when that is not the fault of the change. Some of it only
// the change says, and it may lie: it gains nothing, because nobody knows then whether it is good.
func (b browser) lacks(step, said string) (words, help string) {
	where, libraries, display := "on the computer on which Agenity runs", helpLibraries, helpScreen
	if b.boxed {
		where, libraries, display = "in the container of the check", helpNoBrowserIn, helpNoBrowserIn
	}
	switch {
	case b.version == "":
	case b.folder == "" && noBrowser.MatchString(said):
		return fmt.Sprintf("%s needs a browser, and Chromium for Playwright %s could not be fetched: %s", step, b.version, b.why), b.help
	case noLibrary.MatchString(said):
		return step + " needs a browser, and none starts " + where + ", because libraries of the system are missing", libraries
	case noScreen.MatchString(said):
		return step + " opens the window of a browser, and there is no display for it " + where, display
	case noSocket.MatchString(said):
		return step + " needs a browser, and none starts beside Agenity on this computer, because the walls around a check let it open no socket of its own", helpSockets
	}
	return "", ""
}

// other is the browser that the tests want and Agenity does not have, "" for none.
func (b browser) other(said string) string {
	if is := anotherKind.FindStringSubmatch(said); is != nil && b.folder != "" {
		return map[string]string{"firefox": "Firefox", "webkit": "WebKit"}[is[1]]
	}
	return ""
}
