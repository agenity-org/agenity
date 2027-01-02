package runtime

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/agenity-org/agenity/internal/apart"
)

// The built-in Git server goes on beside Agenity where no agent does, and agents that ran there could write in its folder: a setting that names
// a program, a page of their own, a hook of a repository. So before each start of it what Agenity and Gitea themselves write is written anew,
// and the rest goes. The projects, the accounts and the tables stay.

// giteaSecret is what Gitea makes itself. Only this one has to stay: with it Gitea reads what it keeps enciphered. It makes the others anew.
var giteaSecret = regexp.MustCompile(`(?m)^[ \t]*SECRET_KEY[ \t]*=[ \t]*([A-Za-z0-9_.=+/-]{16,200})[ \t]*$`)

// runs says whether this Agenity has started it and it has not ended.
func (c *giteaChild) runs(stateDir string) bool {
	if c == nil || c.stateDir != stateDir {
		return false
	}
	select {
	case <-c.ended:
		return false
	default:
		return true
	}
}

// giteaFolderAnew does that for its folder. The hooks of the repositories are gone after it: giteaHooksAnew lets Gitea write them.
func giteaFolderAnew(dir string) error {
	if is, err := os.Lstat(dir); err != nil {
		return withoutPath(err)
	} else if !is.IsDir() {
		return errors.New("the folder of the built-in Git server was replaced by a link")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return withoutPath(err)
	}
	defer root.Close()
	for _, in := range []string{".", "data", "repositories"} {
		if err := linksGone(root, in); err != nil {
			return err
		}
	}
	// Its pages and what it loads from there, and the homes of Gitea and of its git with their settings.
	for _, gone := range []string{"custom", "home", "data/home", "gitea.log", "app.ini.tmp"} {
		if err := root.RemoveAll(gone); err != nil {
			return withoutPath(err)
		}
	}
	if err := root.Mkdir("home", 0o700); err != nil {
		return withoutPath(err)
	}

	was, err := root.ReadFile("app.ini")
	if err == nil {
		port := giteaPort.FindSubmatch(was)
		if port == nil {
			return errors.New("the settings of the built-in Git server name no port")
		}
		number, err := strconv.ParseUint(string(port[1]), 10, 16)
		if err != nil || number < 1024 {
			return errors.New("the settings of the built-in Git server name no port that it can have")
		}
		now := fmt.Appendf(nil, giteaSettings, dir, number)
		if secret := giteaSecret.FindSubmatch(was); secret != nil {
			now = withSetting(now, "security", "SECRET_KEY = "+string(secret[1]))
		}
		if !bytes.Equal(was, now) {
			if err := root.WriteFile("app.ini.tmp", now, 0o600); err != nil {
				return withoutPath(err)
			}
			if err := root.Rename("app.ini.tmp", "app.ini"); err != nil {
				return withoutPath(err)
			}
		}
	} else if !errors.Is(err, fs.ErrNotExist) { // without it giteaAddress makes a new one
		return withoutPath(err)
	}

	return eachRepository(root, func(name string) error {
		err := root.RemoveAll(name + "/hooks")
		if err == nil && root.Remove(name) == nil {
			return nil // it is empty: Gitea makes such a folder for the hooks of one that lies aside
		} else if err == nil {
			err = apart.ServedFolder(filepath.Join(dir, name), filepath.Join(dir, "repositories"))
		}
		if is := (apart.NotPlain{}); errors.As(err, &is) || errors.Is(err, fs.ErrPermission) {
			err = setAside(root, dir, name, err)
		}
		if err != nil {
			return fmt.Errorf("the repository %s of the built-in Git server: %w", filepath.Base(name), withoutPath(err))
		}
		return nil
	})
}

// giteaAside is the folder for the repositories that are not served: what lies in them is not what git makes there, so no git runs in them.
// Nothing of them is deleted, and all others go on.
const giteaAside = "aside"

func setAside(root *os.Root, dir, name string, why error) error {
	if err := root.Chmod(name, 0o700); err != nil { // one that is closed cannot be moved
		return err
	}
	to := giteaAside + strings.TrimPrefix(name, "repositories")
	if err := root.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	at := to
	for n := 2; ; n++ {
		if _, err := root.Lstat(at); errors.Is(err, fs.ErrNotExist) {
			break
		} else if err != nil {
			return err
		}
		at = fmt.Sprintf("%s.%d", to, n)
	}
	if err := root.Rename(name, at); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[agenity-git] the repository %s is not served any more: %v. Nothing of it is deleted, it lies in %s now\n",
		strings.TrimPrefix(name, "repositories/"), withoutPath(why), toHostPath(filepath.Join(dir, at)))
	return nil
}

// liesAside says to a person that the repository at path (giteaPath) is not served, and "" when it is.
func liesAside(stateDir, path string) string {
	at := filepath.Join(giteaDir(stateDir), giteaAside, path+".git")
	if !onDisk(at) || onDisk(filepath.Join(giteaDir(stateDir), "repositories", path+".git", "HEAD")) {
		return ""
	}
	return fmt.Sprintf("The built-in Git server does not serve %s any more: in its folder lies something that git does not make there, and Agenity opens no such folder. Nothing of it is deleted. It lies in %s.",
		path, toHostPath(at))
}

// giteaIsAt writes into the login of Agenity there where the server is, when somebody has written another address.
func giteaIsAt(stateDir, base string) error {
	b, err := os.ReadFile(filepath.Join(giteaDir(stateDir), "credentials.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	var info EmbeddedGiteaInfo
	if err == nil {
		err = json.Unmarshal(b, &info)
	}
	if err != nil || info.CloneURLBase == base {
		return err
	}
	info.CloneURLBase = base
	return saveGiteaCredsToState(stateDir, &info)
}

// eachRepository calls do with each folder of a repository there, as a name in root.
func eachRepository(root *os.Root, do func(name string) error) error {
	owners, err := fs.ReadDir(root.FS(), "repositories")
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return withoutPath(err)
	}
	for _, owner := range owners {
		in := "repositories/" + owner.Name()
		if !owner.IsDir() {
			continue
		}
		if err := root.Chmod(in, 0o700); err != nil { // one closed folder does not stop the server of all
			return withoutPath(err)
		}
		if err := linksGone(root, in); err != nil {
			return err
		}
		all, err := fs.ReadDir(root.FS(), in)
		if err != nil {
			return withoutPath(err)
		}
		for _, one := range all {
			if one.IsDir() {
				if err := do(in + "/" + one.Name()); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// linksGone removes each link and each pipe in a folder: neither Agenity nor Gitea makes one there.
func linksGone(root *os.Root, in string) error {
	all, err := fs.ReadDir(root.FS(), in)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	} else if err != nil {
		return withoutPath(err)
	}
	for _, e := range all {
		if !e.IsDir() && !e.Type().IsRegular() {
			if err := root.Remove(filepath.Join(in, e.Name())); err != nil {
				return withoutPath(err)
			}
		}
	}
	return nil
}

// giteaHooksAnew lets Gitea write its hooks into each repository. Without them a push goes past the rules of a project, so the server does not
// start then. After an update its tables can need a change first.
func giteaHooksAnew(program, dir string) error {
	write := func() ([]byte, error) {
		return giteaCommand(program, dir, "admin", "regenerate", "hooks").CombinedOutput()
	}
	out, err := write()
	if err != nil {
		if _, failed := giteaCommand(program, dir, "migrate").CombinedOutput(); failed == nil {
			out, err = write()
		}
	}
	if err != nil {
		_, said := splitGiteaPassword(string(out))
		return fmt.Errorf("the built-in Git server writes no hooks: %w (%s)", err, lastLine(said))
	}
	return nil
}
