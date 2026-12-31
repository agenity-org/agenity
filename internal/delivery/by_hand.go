package delivery

import (
	"context"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/browsers"
)

// ByHand is what somebody needs who runs the commands of a project in its folder, an agent before it pushes or a person
// (`agenity mise run walk`): the same browser that a round has, see browser.go. args are those of mise. at are the places
// where a browser can lie already, and into the last one it is fetched. window says that it may want a display.
func ByHand(ctx context.Context, dir string, args, env []string, at []*browsers.Kept, log io.Writer) (more []string, window bool) {
	if runtime.GOOS != "linux" || valueOf(env, "PLAYWRIGHT_BROWSERS_PATH") != "" || len(args) == 0 {
		return nil, false // elsewhere Playwright has other files, and whoever names a folder means it
	}
	starts := slices.Contains([]string{"exec", "x"}, args[0])
	if !starts && !slices.Contains([]string{"run", "r"}, args[0]) {
		return nil, false
	}
	// The top of the repository, and also a lock file that is not in a commit yet.
	if top, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel").Output(); err == nil {
		dir = strings.TrimSuffix(string(top), "\n")
	}
	names, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}, browsers.LockFiles...)...).Output()
	if err != nil {
		return nil, false
	}
	b := browser{version: wantedIn(dir, string(names))}
	if b.version == "" {
		return nil, false
	}
	for _, step := range []string{stepSetup, stepCheck, stepWalk} { // the others start no browser, and wait for none
		starts = starts || slices.Contains(args, step)
	}
	for i, kept := range at {
		if _, here := kept.Folder(b.version, runtime.GOARCH); here || starts && i == len(at)-1 {
			if b.comes(ctx, kept, runtime.GOARCH, log); b.folder != "" {
				return b.env(), !slices.Contains(args, stepSetup)
			}
		}
	}
	return nil, false
}

func valueOf(env []string, name string) (value string) {
	for _, kv := range env {
		if v, is := strings.CutPrefix(kv, name+"="); is {
			value = v
		}
	}
	return value
}
