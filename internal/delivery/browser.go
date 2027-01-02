package delivery

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/browsers"
)

// The browser that the tests of a project drive. Agenity fetches it, in the version that a file of the project names, and a
// round reads it. docs/adr/0058-a-browser-for-the-checks.md, and docs/adr/0104 for who says which files it is.

// browser is that of one round. It has no version where the project drives none.
type browser struct {
	by      browsers.By // for whom the tests are made
	version string      // as the files of the project name it
	folder  string      // "" when it could not be had, and why says it
	why     string
	none    bool   // nobody was to bring it, and why says it
	help    string // what helps then
	boxed   bool   // the round has a container of its own
}

// browserOf looks which one the files of a commit want, and waits until it is here. It never ends a round: a project can
// name one and still not need it now, see lacks.
func (r *Rounds) browserOf(ctx context.Context, repo, tree, processor string, log io.Writer) (b browser) {
	if r.Browsers == nil || r.BrowsersBy == nil {
		return b
	}
	b.by, b.version, b.why = r.BrowsersBy(repo).Wants(func(k browsers.Known) string {
		names, err := r.git(ctx, tree, append([]string{"ls-files", "-z", "--"}, k.Patterns()...)...)
		if err != nil {
			return ""
		}
		return wantedIn(tree, names, k)
	})
	switch {
	case b.version == "":
	case b.why != "":
		b.nobody(log)
	default:
		b.comes(ctx, r.Browsers, processor, log)
	}
	return b
}

// wantedIn is the version that one of these files names, "" for none.
func wantedIn(tree, names string, known browsers.Known) string {
	root, err := os.OpenRoot(tree)
	if err != nil || names == "" {
		return ""
	}
	defer root.Close()
	const most = 50 // of a repository with many parts
	for i, name := range strings.Split(strings.TrimSuffix(names, "\x00"), "\x00") {
		if version := known.Wanted(name, []byte(place{root}.read(name))); version != "" || i == most {
			return version
		}
	}
	return ""
}

// nobody says that none comes. The project can have one of its own.
func (b *browser) nobody(log io.Writer) {
	b.none, b.help = true, helpNobody
	_, _ = fmt.Fprintf(log, "[%s is not brought: %s]\n", b.by.Called(b.version), b.why)
}

// comes waits until the browser is here.
func (b *browser) comes(ctx context.Context, kept *browsers.Kept, processor string, log io.Writer) {
	if _, here := kept.Folder(b.by, b.version, processor); !here {
		_, _ = fmt.Fprintf(log, "[%s is fetched now, which a file of the project names]\n", b.by.Called(b.version))
	}
	var err error
	if b.folder, err = kept.Get(ctx, b.by, b.version, processor); err != nil {
		b.help = fmt.Sprintf(helpBrowser, hostsOf(b.by.From))
		if no := (*browsers.NoRoom)(nil); errors.As(err, &no) {
			b.help = fmt.Sprintf(helpRoom, b.by.Name)
		}
		b.folder, b.why = "", strings.TrimSuffix(inOneLine(strings.Split(err.Error(), "\n")), ".")
		_, _ = fmt.Fprintf(log, "[%s is not here: %s]\n", b.by.Called(b.version), b.why)
	}
}

func hostsOf(addresses []string) string {
	var all []string
	for _, one := range addresses {
		if at, err := url.Parse(one); err == nil && !slices.Contains(all, at.Host) {
			all = append(all, at.Host)
		}
	}
	return inOneLine(all)
}

// browses lays the browser of the project into a box, which reaches none of the hosts it comes from. The box unpacks it
// before anything of the change runs, and each step can only read it.
func (c *container) browses(ctx context.Context, r *Rounds, repo, tree string) error {
	c.browser = r.browserOf(ctx, repo, tree, c.processor, c.log)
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
	_, _ = fmt.Fprintf(c.log, "[%s was laid in, in %s]\n", c.browser.by.Called(c.browser.version), inWords(time.Since(began)))
	return nil
}

// goesInto tells a step of it: it reads the folder, and a check, a walk and the new tests alone get a display.
func (b browser) goesInto(spec *Spec, step string) {
	if b.folder == "" {
		return
	}
	spec.Env = append(spec.Env, b.by.Env(b.folder)...)
	spec.Read = append(spec.Read, b.folder)
	spec.Screen = step == stepCheck || step == stepWalk || step == stepTests || step == stepIts
}

const (
	helpBrowser     = "Look whether the computer on which Agenity runs reaches %s. Agenity tries it again by itself."
	helpRoom        = "It helps to make the disk larger on which Agenity keeps its state, or to take away from it what nobody needs. One browser serves all projects that name the same version of %s. Agenity tries it again by itself."
	helpNobody      = "“Browser for tests” on the page Connectors says who brings it. A project can also bring one of its own."
	helpLibraries   = "Whoever looks after that computer runs `%s` there: it names what is missing and installs it."
	helpSomeLibrary = "Whoever looks after that computer installs the libraries there that %s needs."
	helpScreen      = "Whoever looks after that computer installs Xvfb, a display that nobody sees. The package is called xvfb."
	helpNoBrowserIn = "Agenity's own image for agents has them since this version. Where another image is set, whoever makes it puts Xvfb and the libraries of %s into it."
	helpSockets     = "It needs Linux 5.14 or newer, and rights for that where Agenity runs in a container (seccomp)."
)

// What each browser on Linux writes when it does not start. What the tests write then stands in the connector of their tool.
var (
	noLibrary = regexp.MustCompile(`error while loading shared libraries: lib`)
	noScreen  = regexp.MustCompile(`Missing X server or \$DISPLAY`)
	noSocket  = regexp.MustCompile(`socket\(\) failed: Permission denied`)
)

// lacks says what a step missed whose browser did not start, when that is not the fault of the change. Some of it only
// the change says, and it may lie: it gains nothing, because nobody knows then whether it is good.
func (b browser) lacks(step, said string) (words, help string) {
	where, libraries, display := "on the computer on which Agenity runs", fmt.Sprintf(helpSomeLibrary, b.by.Has), helpScreen
	if b.by.Libraries != "" {
		libraries = fmt.Sprintf(helpLibraries, b.by.Libraries)
	}
	if b.boxed {
		where = "in the container of the check"
		libraries = fmt.Sprintf(helpNoBrowserIn, b.by.Has)
		display = libraries
	}
	switch {
	case b.version == "":
	case b.none && b.by.Lacks.Browser.In(said):
		return fmt.Sprintf("%s needs a browser, and nobody brings %s: %s", step, b.by.Called(b.version), b.why), b.help
	case b.folder == "" && b.by.Lacks.Browser.In(said):
		return fmt.Sprintf("%s needs a browser, and %s could not be fetched: %s", step, b.by.Called(b.version), b.why), b.help
	case noLibrary.MatchString(said) || b.by.Lacks.Libraries.In(said):
		return step + " needs a browser, and none starts " + where + ", because libraries of the system are missing", libraries
	case noScreen.MatchString(said) || b.by.Lacks.Display.In(said):
		return step + " opens the window of a browser, and there is no display for it " + where, display
	case noSocket.MatchString(said):
		return step + " needs a browser, and none starts beside Agenity on this computer, because the walls around a check let it open no socket of its own", helpSockets
	}
	return "", ""
}

// other says it when the tests want another browser than the one that is brought, "" when they do not.
func (b browser) other(said string) string {
	if b.folder == "" {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(b.by.Others)) {
		if b.by.Others[name].In(said) {
			return "the tests want " + name + ", and Agenity has " + b.by.Has + " for them"
		}
	}
	return ""
}
