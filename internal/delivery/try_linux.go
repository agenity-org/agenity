package delivery

import (
	"errors"
	"io"
	"os"
	"path/filepath"
)

// keeps writes a file for a step of our own into the box, into a folder that no code of the project can write. An older one of that name
// goes away.
func keeps(box string, args []string, in io.Reader) error {
	if len(args) != 1 || args[0] != filepath.Base(args[0]) {
		return errors.New("keep <name>")
	}
	for _, name := range []string{"in", "tree"} {
		if err := os.MkdirAll(filepath.Join(box, name), 0o700); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(filepath.Join(box, "in", args[0]), os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, in)
	return errors.Join(err, f.Close())
}
