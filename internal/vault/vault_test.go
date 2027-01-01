package vault_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/vault"
)

// filled makes a vault with one value and returns its two files and the id.
func filled(t *testing.T) (values, key, id string) {
	t.Helper()
	dir := t.TempDir()
	values, key = filepath.Join(dir, "vault.json"), filepath.Join(dir, "vault.key")
	return values, key, set(t, open(t, values), "kept")
}

func open(t *testing.T, values string) *vault.Vault {
	t.Helper()
	v, err := vault.Open(values)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func set(t *testing.T, v *vault.Vault, value string) string {
	t.Helper()
	id, err := v.Set("", "custom", "a value", "SOME_VALUE", value)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path string, b []byte) {
	t.Helper()
	must(t, os.WriteFile(path, b, 0o600))
}

// folder describes every file of dir, so that two moments can be compared.
func folder(t *testing.T, dir string) string {
	t.Helper()
	files, err := os.ReadDir(dir)
	must(t, err)
	var all strings.Builder
	for _, f := range files {
		fi, err := f.Info()
		must(t, err)
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		fmt.Fprintf(&all, "%s %v %d %x %v\n", f.Name(), fi.Mode(), fi.ModTime().UnixNano(), b, err != nil)
	}
	return all.String()
}

// staysClosed opens the vault, wants an error that names its folder, and wants
// every file of it as it was.
func staysClosed(t *testing.T, values string) string {
	t.Helper()
	dir := filepath.Dir(values)
	before := folder(t, dir)
	_, err := vault.Open(values)
	if folder(t, dir) != before {
		t.Error("a file was changed")
	}
	if err == nil {
		t.Error("the vault opened")
		return ""
	}
	if !strings.Contains(err.Error(), dir) {
		t.Errorf("the error does not name the folder: %v", err)
	}
	return err.Error()
}

// log returns what do prints for the person who reads the log.
func log(t *testing.T, do func()) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), "log"))
	must(t, err)
	defer func(old *os.File) { os.Stderr = old; _ = f.Close() }(os.Stderr)
	os.Stderr = f
	do()
	return string(read(t, f.Name()))
}

// flipped is a key of the right size with one wrong bit.
func flipped(key []byte) []byte {
	b := bytes.Clone(key)
	b[0] ^= 1
	return b
}

// damages are the ways a key can be no use, each with what puts it right.
var damages = map[string]struct {
	damage func(t *testing.T, key string)
	repair func(b []byte) []byte
	needs  bool // needs a user who cannot read everything
}{
	"a line end too many": {
		damage: func(t *testing.T, key string) { write(t, key, append(read(t, key), '\n')) },
		repair: func(b []byte) []byte { return b[:32] },
	},
	"one wrong bit": {
		damage: func(t *testing.T, key string) { write(t, key, flipped(read(t, key))) },
		repair: flipped,
	},
	"no right to read": {
		damage: func(t *testing.T, key string) { must(t, os.Chmod(key, 0)) },
		repair: func(b []byte) []byte { return b },
		needs:  true,
	},
}

// Without its key every stored value is lost, so with values stored neither
// file is touched, whatever is wrong with the key.
func TestAVaultWithoutItsKeyStaysClosed(t *testing.T) {
	cases := map[string]func(t *testing.T, key string){
		"too short": func(t *testing.T, key string) { write(t, key, []byte("half a key")) },
		"empty":     func(t *testing.T, key string) { write(t, key, nil) },
		"missing":   func(t *testing.T, key string) { must(t, os.Remove(key)) },
		"a folder":  func(t *testing.T, key string) { must(t, os.Remove(key)); must(t, os.Mkdir(key, 0o700)) },
		"a link to nothing": func(t *testing.T, key string) {
			must(t, os.Remove(key))
			must(t, os.Symlink(key+".gone", key))
		},
	}
	for name, d := range damages {
		if !d.needs || os.Getuid() != 0 {
			cases[name] = d.damage
		}
	}
	for name, damage := range cases {
		t.Run(name, func(t *testing.T) {
			values, key, id := filled(t)
			right := read(t, key)
			damage(t, key)
			says := staysClosed(t, values)
			for _, want := range []string{key, "vault.json and vault.key", "together"} {
				if !strings.Contains(says, want) {
					t.Errorf("the message does not say %q: %s", want, says)
				}
			}
			// The first way back: the right key.
			must(t, os.RemoveAll(key))
			write(t, key, right)
			if got, err := open(t, values).GetValue(id, connectors.InHand()); err != nil || got != "kept" {
				t.Errorf("the value is %q (%v), want it back", got, err)
			}
		})
	}
}

// The second way back: move both files away, start empty, and later return to
// the old ones. The person may take the steps in any order, or only one of
// them, and start the program after each. In the end he has to do no more than
// put right the key, or one that the last message names. What he stored in the
// meantime is then still in the two files that the message had him move away.
func TestFollowingTheAdviceLosesNothing(t *testing.T) {
	both, turned := []string{"vault.json", "vault.key"}, []string{"vault.key", "vault.json"}
	orders := []struct{ away, back []string }{
		{both, both}, {both, turned}, {turned, both}, {turned, turned},
		{both[:1], both[:1]}, {both[1:], both[1:]},
	}
	for name, d := range damages {
		if d.needs && os.Getuid() == 0 {
			continue
		}
		for _, o := range orders {
			t.Run(fmt.Sprintf("%s/away %v back %v", name, o.away, o.back), func(t *testing.T) {
				values, key, id := filled(t)
				dir, aside := filepath.Dir(values), t.TempDir()
				d.damage(t, key)
				advice := staysClosed(t, values)

				start := func() (v *vault.Vault, says string) {
					log(t, func() {
						var err error
						if v, err = vault.Open(values); err != nil {
							says = err.Error()
						}
					})
					return v, says
				}
				for _, f := range o.away {
					must(t, os.Rename(filepath.Join(dir, f), filepath.Join(aside, f)))
					start()
				}
				between, later := "", t.TempDir()
				if v, says := start(); v != nil {
					between = set(t, v, "in between")
				} else if len(o.away) == 2 {
					t.Fatalf("both files were moved away and the vault does not open: %s", says)
				}
				if len(o.away) == 2 && strings.Contains(advice, "move the two files that are there now away together") {
					for _, f := range o.away {
						must(t, os.Rename(filepath.Join(dir, f), filepath.Join(later, f)))
						start()
					}
				}
				var says string
				for _, f := range o.back {
					must(t, os.Rename(filepath.Join(aside, f), filepath.Join(dir, f)))
					_, says = start()
				}

				keys, err := filepath.Glob(key + "*")
				must(t, err)
				for _, k := range keys {
					if k != key && !strings.Contains(says, filepath.Base(k)) {
						continue
					}
					must(t, os.Chmod(k, 0o600))
					write(t, key, d.repair(read(t, k)))
					if v, _ := start(); v != nil {
						if got, err := v.GetValue(id, connectors.InHand()); err != nil || got != "kept" {
							continue
						}
						if len(o.away) == 2 {
							if got, err := open(t, filepath.Join(later, "vault.json")).GetValue(between, connectors.InHand()); err != nil || got != "in between" {
								t.Errorf("the value stored in the meantime is %q (%v)", got, err)
							}
						}
						return
					}
				}
				t.Errorf("the stored value is lost. The folder holds %v, the last message was: %s", keys, says)
			})
		}
	}
}

// A key that cannot be read is never replaced, not even when nothing is
// stored here: it may be put right, and its values may only be elsewhere now.
func TestAnUnreadableKeyIsNeverReplaced(t *testing.T) {
	for name, damage := range map[string]func(t *testing.T, key string){
		"no right to read": func(t *testing.T, key string) {
			if os.Getuid() == 0 {
				t.Skip("root reads everything")
			}
			must(t, os.Chmod(key, 0))
		},
		"a folder": func(t *testing.T, key string) { must(t, os.Remove(key)); must(t, os.Mkdir(key, 0o700)) },
	} {
		for _, stored := range []string{"", "{}", "null", `{"creds":null}`, `{"creds":[]}`} {
			t.Run(name+"/"+stored, func(t *testing.T) {
				values, key, _ := filled(t)
				must(t, os.Remove(values))
				if stored != "" {
					write(t, values, []byte(stored))
				}
				damage(t, key)
				staysClosed(t, values)
			})
		}
	}
}

// Values that cannot be read may still be there.
func TestTheKeyIsKeptWhenTheValuesCannotBeRead(t *testing.T) {
	values, key, _ := filled(t)
	write(t, values, read(t, values)[:20])
	write(t, key, []byte("half a key"))
	if says := staysClosed(t, values); !strings.Contains(says, values) {
		t.Errorf("the message does not name %s: %s", values, says)
	}
}

// With nothing stored a key of the wrong size makes way for a new one, under a
// name that the log gives.
func TestAKeyOfTheWrongSizeIsSetAsideWhenNothingIsStored(t *testing.T) {
	for name, empty := range map[string]func(t *testing.T, values, id string){
		"no file":   func(t *testing.T, values, _ string) { must(t, os.Remove(values)) },
		"no values": func(t *testing.T, values, id string) { must(t, open(t, values).Delete(id)) },
	} {
		t.Run(name, func(t *testing.T) {
			values, key, id := filled(t)
			empty(t, values, id)
			for round, damaged := range []string{"half a key", "", strings.Repeat("x", 33)} {
				write(t, key, []byte(damaged))
				var v *vault.Vault
				says := log(t, func() { v = open(t, values) })
				if n := len(read(t, key)); n != 32 {
					t.Fatalf("the new key has %d bytes, want 32", n)
				}
				names, err := filepath.Glob(key + ".old-*")
				must(t, err)
				if len(names) != round+1 {
					t.Fatalf("set aside are %v, want %d files", names, round+1)
				}
				found := false
				for _, n := range names {
					found = found || strings.Contains(says, filepath.Base(n)) && string(read(t, n)) == damaged
				}
				if !found {
					t.Errorf("the log names no file that holds the old key: %q", says)
				}
				id := set(t, v, "new")
				if got, err := open(t, values).GetValue(id, connectors.InHand()); err != nil || got != "new" {
					t.Errorf("the value is %q (%v) after opening again", got, err)
				}
				must(t, v.Delete(id))
			}
		})
	}
}

// One value that the key does not open is no reason to lock the others up.
func TestAKeyThatOpensSomeValuesOpensTheVaultAndTheLogNamesTheRest(t *testing.T) {
	values, key, id := filled(t)
	right := read(t, key)
	stored := read(t, values)
	must(t, os.Remove(values))
	write(t, key, flipped(right))
	other := set(t, open(t, values), "of another key")
	var a, b struct {
		Creds []json.RawMessage `json:"creds"`
	}
	must(t, json.Unmarshal(stored, &a))
	must(t, json.Unmarshal(read(t, values), &b))
	a.Creds = append(a.Creds, b.Creds...)
	both, err := json.Marshal(a)
	must(t, err)
	write(t, values, both)
	write(t, key, right)

	var v *vault.Vault
	says := log(t, func() { v = open(t, values) })
	if got, err := v.GetValue(id, connectors.InHand()); err != nil || got != "kept" {
		t.Errorf("the value is %q (%v)", got, err)
	}
	if !strings.Contains(says, other) || strings.Contains(says, id) {
		t.Errorf("the log names the wrong ids, want only %s: %q", other, says)
	}
	if strings.Contains(says, "kept") || strings.Contains(says, "of another key") {
		t.Errorf("the log holds a value: %q", says)
	}
	if says := log(t, func() { _, _, _ = filled(t) }); says != "" {
		t.Errorf("a healthy vault logs %q", says)
	}
}

// Of two starts at once on a new folder both must use the key that stays, or
// what one of them stores is lost.
func TestStartsAtOnceUseOneKey(t *testing.T) {
	for range 50 {
		values := filepath.Join(t.TempDir(), "vault.json")
		vaults := make([]*vault.Vault, 4)
		var all sync.WaitGroup
		for i := range vaults {
			all.Add(1)
			go func() {
				defer all.Done()
				vaults[i], _ = vault.Open(values)
			}()
		}
		all.Wait()
		for i, v := range vaults {
			if v == nil {
				t.Fatalf("start %d has no vault", i)
			}
			id := set(t, v, "kept")
			if got, err := open(t, values).GetValue(id, connectors.InHand()); err != nil || got != "kept" {
				t.Fatalf("what start %d stored is %q (%v)", i, got, err)
			}
		}
	}
}

// A file written in place is half a file after a crash. A second name for the
// old file shows that a write puts a new one in its place.
func TestTheFilesAreReplacedInOneStep(t *testing.T) {
	values, _, id := filled(t)
	old := filepath.Join(t.TempDir(), "old")
	must(t, os.Chmod(values, 0o644))
	before := read(t, values)
	must(t, os.Link(values, old))
	must(t, open(t, values).Delete(id))
	if bytes.Equal(read(t, values), before) {
		t.Error("vault.json did not change")
	}
	if !bytes.Equal(read(t, old), before) {
		t.Error("vault.json was written in place")
	}
	for _, f := range []string{"vault.json", "vault.key"} {
		fi, err := os.Stat(filepath.Join(filepath.Dir(values), f))
		must(t, err)
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("%s has mode %v, want 0600", f, fi.Mode().Perm())
		}
	}
	left, err := os.ReadDir(filepath.Dir(values))
	must(t, err)
	if len(left) != 2 {
		t.Errorf("the folder holds %v, want only the two files", left)
	}
}

// People keep the two files on other storage behind a link. The link stays,
// and the file behind it is replaced in its own folder.
func TestALinkStaysALink(t *testing.T) {
	isLink := func(t *testing.T, path, to string) {
		t.Helper()
		if got, err := os.Readlink(path); err != nil || got != to {
			t.Errorf("%s leads to %q (%v), want %q", filepath.Base(path), got, err, to)
		}
	}
	// root/state/vault.* -> ../store/files/vault.*, and files is a link itself.
	setup := func(t *testing.T) (state, store string) {
		root := t.TempDir()
		state, store = filepath.Join(root, "state"), filepath.Join(root, "real", "deep")
		must(t, os.MkdirAll(state, 0o700))
		must(t, os.MkdirAll(store, 0o700))
		must(t, os.Mkdir(filepath.Join(root, "store"), 0o700))
		must(t, os.Symlink(store, filepath.Join(root, "store", "files")))
		for _, f := range []string{"vault.json", "vault.key"} {
			must(t, os.Symlink("../store/files/"+f, filepath.Join(state, f)))
		}
		return state, store
	}
	t.Run("to files that are not there yet", func(t *testing.T) {
		state, store := setup(t)
		id := set(t, open(t, filepath.Join(state, "vault.json")), "kept")
		isLink(t, filepath.Join(state, "vault.json"), "../store/files/vault.json")
		isLink(t, filepath.Join(state, "vault.key"), "../store/files/vault.key")
		if got, err := open(t, filepath.Join(store, "vault.json")).GetValue(id, connectors.InHand()); err != nil || got != "kept" {
			t.Errorf("the storage holds %q (%v)", got, err)
		}
	})
	t.Run("to files with values", func(t *testing.T) {
		state, store := setup(t)
		id := set(t, open(t, filepath.Join(store, "vault.json")), "kept")
		before, second := read(t, filepath.Join(store, "vault.json")), filepath.Join(t.TempDir(), "second")
		must(t, os.Link(filepath.Join(store, "vault.json"), second))
		_, err := open(t, filepath.Join(state, "vault.json")).Set(id, "custom", "", "", "changed")
		must(t, err)
		isLink(t, filepath.Join(state, "vault.json"), "../store/files/vault.json")
		if got, err := open(t, filepath.Join(store, "vault.json")).GetValue(id, connectors.InHand()); err != nil || got != "changed" {
			t.Errorf("the storage holds %q (%v), want the new value", got, err)
		}
		if !bytes.Equal(read(t, second), before) {
			t.Error("the file behind the link was written in place")
		}
	})
	t.Run("to a folder that refuses new files", func(t *testing.T) {
		if os.Getuid() == 0 {
			t.Skip("root writes everywhere")
		}
		state, store := setup(t)
		id := set(t, open(t, filepath.Join(state, "vault.json")), "kept")
		must(t, os.Chmod(store, 0o500))
		t.Cleanup(func() { _ = os.Chmod(store, 0o700) })
		if _, err := open(t, filepath.Join(state, "vault.json")).Set(id, "custom", "", "", "renewed"); err != nil {
			t.Errorf("storing the value: %v", err)
		}
		isLink(t, filepath.Join(state, "vault.json"), "../store/files/vault.json")
		if got, err := open(t, filepath.Join(state, "vault.json")).GetValue(id, connectors.InHand()); err != nil || got != "renewed" {
			t.Errorf("after a restart the value is %q (%v)", got, err)
		}
	})
	t.Run("to a key of the wrong size", func(t *testing.T) {
		state, store := setup(t)
		write(t, filepath.Join(store, "vault.key"), []byte("half a key"))
		log(t, func() { open(t, filepath.Join(state, "vault.json")) })
		isLink(t, filepath.Join(state, "vault.key"), "../store/files/vault.key")
		if n := len(read(t, filepath.Join(store, "vault.key"))); n != 32 {
			t.Errorf("the key behind the link has %d bytes, want 32", n)
		}
		aside, err := filepath.Glob(filepath.Join(store, "vault.key.old-*"))
		must(t, err)
		if len(aside) != 1 || string(read(t, aside[0])) != "half a key" {
			t.Errorf("the old key is not beside the new one: %v", aside)
		}
	})
}

// Whose a value is, is written down before the value is there: after a stop between the two, nobody has one of somebody else.
func TestWhoseAValueIsComesFirst(t *testing.T) {
	values, _, _ := filled(t)
	v := open(t, values)
	noted := ""
	id, err := v.SetFor("", "custom", "hers", "", "secret", nil, func(id string) error {
		noted = id
		if len(open(t, values).List()) != 1 { // what a start after a stop at this moment finds
			t.Error("it is there before anybody knows whose it is")
		}
		return nil
	})
	if err != nil || id == "" || id != noted {
		t.Fatalf("noted for %q, stored as %q: %v", noted, id, err)
	}
	if _, err := v.SetFor(id, "custom", "hers", "", "another", nil, func(string) error { t.Error("an old one is noted again"); return nil }); err != nil {
		t.Error(err)
	}
	if _, err := v.SetFor("", "custom", "hers", "", "secret", nil, func(string) error { return errors.New("the disk is full") }); err == nil || len(v.List()) != 2 {
		t.Errorf("nobody could write down whose it is, and it is there: %v", err)
	}
	if n := len(open(t, values).List()); n != 2 {
		t.Errorf("%d in the file", n)
	}
	if os.Getuid() == 0 {
		return // root writes everywhere
	}
	must(t, os.Chmod(values, 0o400))
	must(t, os.Chmod(filepath.Dir(values), 0o500))
	defer func() { must(t, os.Chmod(filepath.Dir(values), 0o700)) }()
	if _, err := v.Set("", "custom", "hers", "", "secret"); err == nil || len(v.List()) != 2 {
		t.Errorf("it could not be stored (%v), and %d are there", err, len(v.List()))
	}
}
