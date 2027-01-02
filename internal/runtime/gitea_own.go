package runtime

import (
	"context"
	"crypto/rand"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
)

// How the built-in Git server shows that it is the one of this Agenity (docs/adr/0043): it answers with
// files of its own folder, which no agent can read.

// giteaIsOwn says that Agenity runs the server at an address itself. Whoever has its address from the
// file with the login of the administrator has said it.
func giteaIsOwn(stateDir, address string) {
	discovery.Own(address, stateDir, func(ctx context.Context) (path, text string, err error) {
		name, text := "agenity-"+strings.ToLower(rand.Text()), rand.Text()
		if giteaProgram() != "" {
			err = giteaShowsFile(giteaDir(stateDir), name, text)
		} else {
			err = giteaShowsInContainer(ctx, name, text)
		}
		return "/assets/" + name, text, err
	})
}

// giteaShowsFile lays the text into the folder of the program. The one before goes: each is for one time.
func giteaShowsFile(dir, name, text string) error {
	if _, err := os.Stat(dir); err != nil {
		return err
	}
	dir = filepath.Join(dir, "custom", "public", "assets")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	before, _ := filepath.Glob(filepath.Join(dir, "agenity-*"))
	for _, one := range before {
		_ = os.Remove(one)
	}
	return os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600)
}

// giteaShowsInContainer does the same in the container, as the user of the server there, whose folder it
// is. The text goes there as input: everybody who sees the processes of the computer reads their arguments.
func giteaShowsInContainer(ctx context.Context, name, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	const lay = `mkdir -p "$1" && rm -f "$1"/agenity-* && cat > "$1/$2"`
	call := giteaCall("exec", "--interactive", "--user", "git", giteaContainerName, "sh", "-c", lay, "sh", "/data/gitea/public/assets", name)
	cmd := exec.CommandContext(ctx, call.Args[0], call.Args[1:]...)
	cmd.Stdin = strings.NewReader(text)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%w (%s)", err, lastLine(string(out)))
	}
	return nil
}
