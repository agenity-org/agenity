package drive

import (
	"os"
	"path/filepath"
	"slices"
)

// ForPerson is whether only a person may allow what a program asks for (docs/adr/0065): it wants to delete something outside of the
// folder dir in which its agent works, or does not say where. In its own folder it may do all, for there the history of the project
// brings back what is gone. Agenity and the carrier both ask here, so nobody says yes while Agenity is away either. Neither does for an
// agent in a container of its own: that is the limit (docs/adr/0098).
func ForPerson(t ToolData, dir string) bool {
	if t.Kind != "delete" {
		return false
	}
	return len(t.Paths) == 0 || slices.ContainsFunc(t.Paths, func(p string) bool { return !lies(p, dir) && !lies(p, os.TempDir()) })
}

// lies is whether a path is below a folder and not the folder itself, by its name and also by where links lead.
func lies(path, dir string) bool {
	if dir == "" {
		return false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	below := func(path, dir string) bool {
		rel, err := filepath.Rel(dir, path)
		return err == nil && rel != "." && filepath.IsLocal(rel)
	}
	real, err := filepath.EvalSymlinks(filepath.Dir(path)) // a link itself is deleted, and not what it leads to
	if err != nil {                                        // it is on another computer
		return below(path, dir)
	}
	in, err := filepath.EvalSymlinks(dir)
	return err == nil && below(filepath.Join(real, filepath.Base(path)), in)
}
