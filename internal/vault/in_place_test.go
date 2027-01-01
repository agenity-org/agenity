package vault

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
)

// A file that is a mount of its own cannot be replaced, and a folder may refuse
// a new file. A value must be stored there all the same: a renewed sign-in that
// is not stored is lost at the next start. A full disk is no such case: there
// the old file must stay.
func TestAFileThatCannotBeReplacedIsWrittenInPlace(t *testing.T) {
	refuse := map[string]func(err error){
		"the new file beside it": func(err error) {
			createTemp = func(dir, _ string) (*os.File, error) {
				return nil, &os.PathError{Op: "open", Path: dir, Err: err}
			}
		},
		"putting it in its place": func(err error) {
			rename = func(from, to string) error {
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: err}
			}
		},
	}
	for _, c := range []struct {
		name    string
		err     error
		inPlace bool
	}{
		{"EBUSY", syscall.EBUSY, true},
		{"EACCES", syscall.EACCES, true},
		{"EPERM", syscall.EPERM, true},
		{"EROFS", syscall.EROFS, true},
		{"ENOSPC", syscall.ENOSPC, false},
	} {
		for what, refuse := range refuse {
			t.Run(c.name+"/"+what, func(t *testing.T) {
				defer func() { createTemp, rename = os.CreateTemp, os.Rename }()
				path := filepath.Join(t.TempDir(), "vault.json")
				v, err := Open(path)
				if err != nil {
					t.Fatal(err)
				}
				id, err := v.Set("", "custom", "a value", "SOME_VALUE", "old")
				if err != nil {
					t.Fatal(err)
				}
				before, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}

				refuse(c.err)
				_, err = v.Set(id, "custom", "a value", "SOME_VALUE", "renewed")
				want := "renewed"
				if !c.inPlace {
					want = "old"
				}
				if (err == nil) != c.inPlace {
					t.Errorf("storing the value answers %v", err)
				}

				after, err := os.Stat(path)
				if err != nil {
					t.Fatal(err)
				}
				if !os.SameFile(before, after) {
					t.Error("the file was replaced")
				}
				again, err := Open(path)
				if err != nil {
					t.Fatal(err)
				}
				if got, err := again.GetValue(id, connectors.InHand()); err != nil || got != want {
					t.Errorf("after a restart the value is %q (%v), want %q", got, err, want)
				}
				if left, err := os.ReadDir(filepath.Dir(path)); err != nil || len(left) != 2 {
					t.Errorf("the folder holds %v (%v), want only the two files", left, err)
				}
			})
		}
	}
}
