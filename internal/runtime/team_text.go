package runtime

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The text of a team, its CLAUDE.md, lies in the daemon's folder for these
// texts, or in a file that a person chose through the HTTP API. No agent writes
// in the first, but one of an older version could have, so no link leads out of
// it. Agents may be able to write around the second, so it is opened as every file
// of theirs; see links.go.

// teamTextPathLocked is where the text of a team lies unless a person chose a file.
// When a team gets a new name, its text stays where it lies. So for another team with
// the old name there is a second place.
func (r *Runtime) teamTextPathLocked(team string) string {
	dir := filepath.Join(r.stateDir, "teams", team)
	path := filepath.Join(dir, "CLAUDE.md")
	for n := 2; r.textOfATeamLocked(path); n++ {
		path = filepath.Join(dir, strconv.Itoa(n), "CLAUDE.md")
	}
	return path
}

// textOfATeamLocked says whether the text of a team lies there.
func (r *Runtime) textOfATeamLocked(path string) bool {
	for _, t := range r.teams {
		if t.CanonPath == path {
			return true
		}
	}
	return false
}

// usualTeamText are the places that teamTextPathLocked gives.
var usualTeamText = regexp.MustCompile(`^[^/]+(/[0-9]+)?/CLAUDE\.md$`)

// putAside takes the text of a team that is deleted out of the way, so that the next
// team of this name does not get it. One that a person wrote stays beside it, and a
// file that a person chose is not touched. The caller holds teamTexts.
func (r *Runtime) putAside(path string) error {
	name, err := filepath.Rel(filepath.Join(r.stateDir, "teams"), path)
	if err != nil || !filepath.IsLocal(name) || !usualTeamText.MatchString(name) {
		return nil
	}
	t := Team{CanonPath: path}
	text, err := r.readTeamText(t)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	in, name, wrong := r.openTeamText(t, false)
	if wrong != nil {
		return wrong
	}
	defer in.Close()
	if err == nil && ownTeamText(text) {
		return in.Remove(name)
	}
	return in.Rename(name, name+".until-"+time.Now().UTC().Format("20060102-150405.000"))
}

// ownTeamText says whether Agenity wrote a text, or nobody did.
func ownTeamText(text string) bool {
	return text == "" || strings.HasSuffix(strings.TrimSpace(text), teamTextEnd)
}

// openTeamText makes the folder for these texts only for somebody who writes one.
func (r *Runtime) openTeamText(t Team, toWrite bool) (in tree, name string, err error) {
	usual := filepath.Join(r.stateDir, "teams")
	name, err = filepath.Rel(usual, t.CanonPath)
	if err != nil || !filepath.IsLocal(name) {
		return r.within(t.CanonPath)
	}
	if toWrite {
		if err := os.MkdirAll(usual, 0o755); err != nil {
			return nil, "", err
		}
	}
	root, err := os.OpenRoot(usual)
	if err != nil {
		return nil, "", err
	}
	return root, name, nil
}

func (r *Runtime) readTeamText(t Team) (string, error) {
	in, name, err := r.openTeamText(t, false)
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
	in, name, err := r.openTeamText(t, true)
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
	return Team{Name: team, CanonPath: r.teamTextPathLocked(team)}, CheckName(team)
}

// TeamText returns the text of a team and its path.
func (r *Runtime) TeamText(team string) (path, text string, err error) {
	r.teamTexts.Lock() // a text that is being written is empty for a moment
	defer r.teamTexts.Unlock()
	t, err := r.teamForText(team)
	if err != nil {
		return "", "", err
	}
	text, err = r.readTeamText(t)
	return t.CanonPath, text, err
}

// SetTeamText replaces the text of a team by one that a person wrote. That may be
// Agenity's own with a change, and is not replaced any more.
func (r *Runtime) SetTeamText(team, text string) error {
	r.teamTexts.Lock()
	defer r.teamTexts.Unlock()
	t, err := r.teamForText(team)
	if err != nil {
		return err
	}
	if own, ok := strings.CutSuffix(strings.TrimSpace(text), teamTextEnd); ok {
		text = own
	}
	err = r.writeTeamText(t, text, 0o700, 0o600)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.arrangedLocked(r.teams[team])
	return err
}
