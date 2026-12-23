package runtime

import (
	"fmt"
	"os"
	"path/filepath"
)

// The text of a team, its CLAUDE.md, lies in the daemon's folder for these
// texts, or in a file that a person chose through the HTTP API. Agents may be
// able to write around that file. So no link counts that leads out of the folder
// the text is in, neither for reading nor for writing.

// teamTextPath is where the text of a team lies unless a person chose a file.
func (r *Runtime) teamTextPath(team string) string {
	return filepath.Join(r.stateDir, "teams", team, "CLAUDE.md")
}

// resolved is path without any link, also when its end does not exist yet.
func resolved(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	dir := filepath.Dir(path)
	if dir == path {
		return path
	}
	return filepath.Join(resolved(dir), filepath.Base(path))
}

// openTeamText opens the folder that the team's text must stay in. name is the
// path of the text in it. With create, a folder that is missing is made.
func (r *Runtime) openTeamText(t Team, create bool) (in *os.Root, name string, err error) {
	dir := filepath.Join(r.stateDir, "teams")
	name, err = filepath.Rel(dir, t.CanonPath)
	own := err != nil || !filepath.IsLocal(name)
	if own {
		dir, name = filepath.Dir(t.ownText), filepath.Base(t.ownText)
	}
	moved := func() error {
		if now := resolved(dir); own && now != dir {
			return fmt.Errorf("the folder %s was replaced by a link to %s", dir, now)
		}
		return nil
	}
	if err := moved(); err != nil {
		return nil, "", err
	}
	if create {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, "", err
		}
	}
	if in, err = os.OpenRoot(dir); err != nil {
		return nil, "", err
	}
	is, err := in.Stat(name)
	if err == nil && !is.Mode().IsRegular() {
		err = fmt.Errorf("%s is not a file", t.CanonPath)
	} else {
		err = moved() // what is wrong with the file itself, its reader or writer says
	}
	if err != nil {
		_ = in.Close()
		return nil, "", err
	}
	return in, name, nil
}

func (r *Runtime) readTeamText(t Team) (string, error) {
	in, name, err := r.openTeamText(t, false)
	if err != nil {
		return "", err
	}
	defer in.Close()
	b, err := in.ReadFile(name)
	return string(b), err
}

func (r *Runtime) writeTeamText(t Team, text string, dirPerm, perm os.FileMode) error {
	in, name, err := r.openTeamText(t, true)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := in.MkdirAll(filepath.Dir(name), dirPerm); err != nil {
		return err
	}
	return in.WriteFile(name, []byte(text), perm)
}

// teamForText is the team, or one with the usual place for its text when the
// runtime does not have it (yet).
func (r *Runtime) teamForText(team string) (Team, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.teams[team]; ok {
		return *t, nil
	}
	return Team{Name: team, CanonPath: r.teamTextPath(team)}, CheckName(team)
}

// TeamText returns the text of a team and its path.
func (r *Runtime) TeamText(team string) (path, text string, err error) {
	t, err := r.teamForText(team)
	if err != nil {
		return "", "", err
	}
	text, err = r.readTeamText(t)
	return t.CanonPath, text, err
}

// SetTeamText replaces the text of a team.
func (r *Runtime) SetTeamText(team, text string) error {
	t, err := r.teamForText(team)
	if err != nil {
		return err
	}
	return r.writeTeamText(t, text, 0o700, 0o600)
}
