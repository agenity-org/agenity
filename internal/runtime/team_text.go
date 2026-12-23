package runtime

import (
	"errors"
	"os"
	"path/filepath"
)

// The text of a team, its CLAUDE.md, lies in the daemon's folder for these
// texts, or in a file that a person chose through the HTTP API. No agent writes
// in the first, but one of an older version could have, so no link leads out of
// it. Agents may be able to write around the second, so it is opened as every file
// of theirs; see links.go.

// teamTextPath is where the text of a team lies unless a person chose a file.
func (r *Runtime) teamTextPath(team string) string {
	return filepath.Join(r.stateDir, "teams", team, "CLAUDE.md")
}

func (r *Runtime) openTeamText(t Team) (in tree, name string, err error) {
	usual := filepath.Join(r.stateDir, "teams")
	name, err = filepath.Rel(usual, t.CanonPath)
	if err != nil || !filepath.IsLocal(name) {
		return r.within(t.CanonPath)
	}
	if err := os.MkdirAll(usual, 0o755); err != nil {
		return nil, "", err
	}
	root, err := os.OpenRoot(usual)
	if err != nil {
		return nil, "", err
	}
	return root, name, nil
}

func (r *Runtime) readTeamText(t Team) (string, error) {
	in, name, err := r.openTeamText(t)
	if err != nil {
		return "", err
	}
	defer in.Close()
	f, err := openIn(in, name, os.O_RDONLY, 0)
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := readAll(f, t.CanonPath, mostOfAFile)
	return string(b), err
}

// writeTeamText leaves the rights of a file as they are.
func (r *Runtime) writeTeamText(t Team, text string, dirPerm, perm os.FileMode) error {
	in, name, err := r.openTeamText(t)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := in.MkdirAll(filepath.Dir(name), dirPerm); err != nil {
		return err
	}
	f, err := openIn(in, name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	return errors.Join(err, f.Close())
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
