package delivery

import (
	"context"
	"io"
	"os/exec"
	"runtime"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/kits"
)

// ByHand is what somebody needs who runs the commands of a project in its folder, an agent before it pushes or a person
// with the program that runs them: the same browser that a round has, see browser.go. args are those of that program. who says who has the
// browsers, and is asked only where one may be wanted. at are the places where a browser can lie already, and into the last one
// it is fetched. window says that it may want a display.
func ByHand(ctx context.Context, dir string, args, env []string, who func() browsers.Choice, at []*browsers.Kept, log io.Writer) (more []string, window bool) {
	if runtime.GOOS != "linux" || len(args) == 0 { // elsewhere a browser has other files
		return nil, false
	}
	its := kits.All().Starts
	if its == nil {
		return nil, false
	}
	command, starts := its.By(args)
	if !starts && !command {
		return nil, false
	}
	// The top of the repository, and also a file that is not in a commit yet.
	if top, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel").Output(); err == nil {
		dir = strings.TrimSuffix(string(top), "\n")
	}
	var b browser
	b.by, b.version, b.why = who().Wants(func(k browsers.Known) string {
		names, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--"}, k.Patterns()...)...).Output()
		if err != nil {
			return ""
		}
		return wantedIn(dir, string(names), k)
	})
	if b.version == "" {
		return nil, false
	}
	for name, is := range b.by.Sets {
		if strings.Contains(is, "{folder}") && valueOf(env, name) != "" {
			return nil, false // whoever names a folder means it
		}
	}
	for _, step := range []string{stepSetup, stepCheck, stepWalk} { // the others start no browser, and wait for none
		starts = starts || slices.Contains(args, step)
	}
	if b.why != "" {
		if starts {
			b.nobody(log)
		}
		return nil, false
	}
	for i, kept := range at {
		if _, here := kept.Folder(b.by, b.version, runtime.GOARCH); here || starts && i == len(at)-1 {
			if b.comes(ctx, kept, runtime.GOARCH, log); b.folder != "" {
				return b.by.Env(b.folder), !slices.Contains(args, stepSetup)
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
