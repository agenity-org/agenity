package delivery

import (
	"context"
	"fmt"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/agenity-org/agenity/internal/browsers"
)

// The browser that the tests of a project drive. Agenity fetches it, in the version that the lock file names, and a
// round reads it. docs/adr/0058-a-browser-for-the-checks.md

// browser is that of one round. It has no version where the project drives none.
type browser struct {
	version string // of Playwright
	folder  string // "" when it could not be had, and why says it
	why     string
}

// browserOf looks which one the files of a commit want, and waits until it is here. It never ends a round: a project can
// have Playwright and still not need its browser now, see lacks.
func (r *Rounds) browserOf(ctx context.Context, tree string, log io.Writer) (b browser) {
	if r.Browsers == nil {
		return b
	}
	names, err := r.git(ctx, tree, append([]string{"ls-files", "-z", "--"}, browsers.LockFiles...)...)
	if err != nil || names == "" {
		return b
	}
	root, err := os.OpenRoot(tree)
	if err != nil {
		return b
	}
	defer root.Close()
	const most = 50 // of a repository with many parts
	for i, name := range strings.Split(strings.TrimSuffix(names, "\x00"), "\x00") {
		if b.version = browsers.Wanted(name, []byte(place{root}.read(name))); b.version != "" || i == most {
			break
		}
	}
	if b.version == "" {
		return b
	}
	if _, here := r.Browsers.Folder(b.version); !here {
		_, _ = fmt.Fprintf(log, "[Chromium for Playwright %s is fetched now, which the lock file names]\n", b.version)
	}
	if b.folder, err = r.Browsers.Playwright(ctx, b.version); err != nil {
		b.folder, b.why = "", strings.TrimSuffix(inOneLine(strings.Split(err.Error(), "\n")), ".")
		_, _ = fmt.Fprintf(log, "[Chromium for Playwright %s is not here: %s]\n", b.version, b.why)
	}
	return b
}

// env tells Playwright where its browsers are, and that it need not fetch them once more.
func (b browser) env() []string {
	if b.folder == "" {
		return nil
	}
	return []string{"PLAYWRIGHT_BROWSERS_PATH=" + b.folder, "PLAYWRIGHT_SKIP_BROWSER_DOWNLOAD=1"}
}

const (
	helpBrowser   = "Look whether the computer on which Agenity runs reaches " + browsers.Hosts + ". Agenity tries it again by itself."
	helpLibraries = "Whoever looks after that computer runs `npx playwright install-deps chromium` there: it names what is missing and installs it."
	helpScreen    = "Whoever looks after that computer installs Xvfb, a display that nobody sees. The package is called xvfb."
	helpSockets   = "It needs Linux 5.14 or newer, and rights for that where Agenity runs in a container (seccomp)."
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
	switch {
	case b.version == "":
	case b.folder == "" && noBrowser.MatchString(said):
		return fmt.Sprintf("%s needs a browser, and Chromium for Playwright %s could not be fetched: %s", step, b.version, b.why), helpBrowser
	case noLibrary.MatchString(said):
		return step + " needs a browser, and none starts on the computer on which Agenity runs, because libraries of the system are missing", helpLibraries
	case noScreen.MatchString(said):
		return step + " opens the window of a browser, and there is no display for it on the computer on which Agenity runs", helpScreen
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
