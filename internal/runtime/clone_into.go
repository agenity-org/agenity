package runtime

import (
	"fmt"
	"os"
	"path/filepath"
)

// cloneInto lets clone fill a new folder and then puts it at dir, in the place of
// an empty folder or of none. Agents may work in dir already. While git runs there
// they could write settings for it that name programs, and it would start them. So
// it runs where no agent comes: none gets a folder whose name begins with a dot.
func cloneInto(dir string, mode os.FileMode, clone func(fresh string) error) error {
	if err := os.MkdirAll(filepath.Dir(dir), 0o700); err != nil { // closed, see CleanState
		return err
	}
	fresh, err := os.MkdirTemp(filepath.Dir(dir), ".new-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(fresh)
	if err := os.Chmod(fresh, mode); err != nil {
		return err
	}
	if err := clone(fresh); err != nil {
		return err
	}
	_ = os.Remove(dir) // only an empty one goes
	if err := os.Rename(fresh, dir); err != nil {
		return fmt.Errorf("the clone cannot take its place, where files without a repository may lie: %w", err)
	}
	return nil
}
