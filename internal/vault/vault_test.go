package vault_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/vault"
)

// filled makes a vault with one value and returns its two files and the id.
func filled(t *testing.T) (values, key, id string) {
	t.Helper()
	dir := t.TempDir()
	values, key = filepath.Join(dir, "vault.json"), filepath.Join(dir, "vault.key")
	v, err := vault.Open(values)
	if err != nil {
		t.Fatal(err)
	}
	if id, err = v.Set("", "custom", "a value", "SOME_VALUE", "kept"); err != nil {
		t.Fatal(err)
	}
	return values, key, id
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func remove(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
}

// Without its key every stored value is lost, so the key is never replaced
// while there are values.
func TestTheKeyOfStoredValuesIsNeverReplaced(t *testing.T) {
	for name, damage := range map[string]func(t *testing.T, key string){
		"too short": func(t *testing.T, key string) { write(t, key, []byte("half a key")) },
		"too long":  func(t *testing.T, key string) { write(t, key, append(read(t, key), '\n')) },
		"empty":     func(t *testing.T, key string) { write(t, key, nil) },
		"missing":   remove,
		"unreadable": func(t *testing.T, key string) {
			remove(t, key)
			if err := os.Mkdir(key, 0o700); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			values, key, id := filled(t)
			goodKey, stored := read(t, key), read(t, values)
			damage(t, key)
			damaged, damagedErr := os.ReadFile(key)

			_, err := vault.Open(values)
			if err == nil {
				t.Error("the vault opened with a key that cannot be its own")
			} else if !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "vault.json") {
				t.Errorf("the error does not name the files: %v", err)
			}
			if now, nowErr := os.ReadFile(key); !bytes.Equal(now, damaged) || (nowErr == nil) != (damagedErr == nil) {
				t.Error("the key file was changed")
			}
			if !bytes.Equal(read(t, values), stored) {
				t.Error("the stored values were changed")
			}

			// The way back that the error names: the right file.
			if err := os.RemoveAll(key); err != nil {
				t.Fatal(err)
			}
			write(t, key, goodKey)
			v, err := vault.Open(values)
			if err != nil {
				t.Fatal(err)
			}
			if got, err := v.GetValue(id); err != nil || got != "kept" {
				t.Errorf("the value is %q (%v), want it back", got, err)
			}
		})
	}
}

// Values that cannot be read may still be there.
func TestTheKeyIsKeptWhenTheValuesCannotBeRead(t *testing.T) {
	values, key, _ := filled(t)
	write(t, values, read(t, values)[:20])
	write(t, key, []byte("half a key"))
	if _, err := vault.Open(values); err == nil || !strings.Contains(err.Error(), values) {
		t.Errorf("error %v, want one that names %s", err, values)
	}
	if got := read(t, key); string(got) != "half a key" {
		t.Error("the key file was replaced")
	}
}

// With nothing stored there is nothing to lose. Moving vault.json away is the
// other way back that the error names.
func TestANewKeyIsMadeWhenNothingIsStored(t *testing.T) {
	for name, empty := range map[string]func(t *testing.T, values, id string){
		"no file": func(t *testing.T, values, _ string) { remove(t, values) },
		"no values": func(t *testing.T, values, id string) {
			v, err := vault.Open(values)
			if err != nil {
				t.Fatal(err)
			}
			if err := v.Delete(id); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			values, key, id := filled(t)
			empty(t, values, id)
			write(t, key, []byte("half a key"))
			v, err := vault.Open(values)
			if err != nil {
				t.Fatal(err)
			}
			if n := len(read(t, key)); n != 32 {
				t.Fatalf("the new key has %d bytes, want 32", n)
			}
			id, err = v.Set("", "custom", "a value", "SOME_VALUE", "new")
			if err != nil {
				t.Fatal(err)
			}
			if v, err = vault.Open(values); err != nil {
				t.Fatal(err)
			}
			if got, err := v.GetValue(id); err != nil || got != "new" {
				t.Errorf("the value is %q (%v) after opening again", got, err)
			}
		})
	}
}

// A file written in place is half a file after a crash. A second name for the
// old file shows that a write puts a new one in its place.
func TestTheFilesAreReplacedInOneStep(t *testing.T) {
	values, key, id := filled(t)
	old := filepath.Join(t.TempDir(), "old")
	check := func(path string, change func()) {
		t.Helper()
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		before := read(t, path)
		if err := os.Link(path, old); err != nil {
			t.Fatal(err)
		}
		change()
		if bytes.Equal(read(t, path), before) {
			t.Errorf("%s did not change", filepath.Base(path))
		}
		if !bytes.Equal(read(t, old), before) {
			t.Errorf("%s was written in place", filepath.Base(path))
		}
		if fi, err := os.Stat(path); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v (%v), want 0600", filepath.Base(path), fi.Mode().Perm(), err)
		}
		remove(t, old)
	}
	v, err := vault.Open(values)
	if err != nil {
		t.Fatal(err)
	}
	check(values, func() {
		if err := v.UpdateValue(id, "changed"); err != nil {
			t.Fatal(err)
		}
	})
	if err := v.Delete(id); err != nil {
		t.Fatal(err)
	}
	write(t, key, []byte("half a key"))
	check(key, func() {
		if _, err := vault.Open(values); err != nil {
			t.Fatal(err)
		}
	})
	left, err := os.ReadDir(filepath.Dir(values))
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 2 {
		t.Errorf("the folder holds %v, want only the two files", left)
	}
}
