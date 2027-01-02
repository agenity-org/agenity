package own

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/keychain"
)

// vault is what one person has, open. On the disk it is a folder:
//
//	key.json     the key of this person, locked with a secret that lies elsewhere
//	<number>     a thing, encrypted
//	<number>.<n> a file of it, encrypted
//	forgotten    sums of what the person took back, encrypted
//	off          when they spoke off the record, encrypted
//	refused      which messages had a secret in them, encrypted
//
// A name says nothing about what is in it, and is bound to it: under another name, or in the folder of
// another person, nothing opens.
type vault struct {
	dir    string
	person string
	place  Place
	key    cipher.AEAD
	raw    []byte // the key itself, for the sums
	things map[string]Thing
	gone   map[string]bool // the sums
	off    []span
	not    []refusal
}

// lock is key.json. Nothing in it is secret.
type lock struct {
	Version int    `json:"version"`
	Place   Place  `json:"place"`
	Name    string `json:"name"` // of the secret, there
	Salt    string `json:"salt"`
	Key     string `json:"key"` // locked
}

const (
	lockFile = "key.json"
	goneFile = "forgotten"
	version  = 1
)

// Closed is why the things of a person cannot be opened now. They are all still there.
type Closed struct {
	Place Place
	Err   error
}

func (c *Closed) Error() string {
	return fmt.Sprintf("the key cannot be opened (%s): %v", c.Place, c.Err)
}
func (c *Closed) Unwrap() error { return c.Err }

func sealer(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	if err != nil {
		panic(err) // the size is ours
	}
	seal, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		panic(err)
	}
	return seal
}

func fromSecret(secret, salt []byte, person string) cipher.AEAD {
	key, err := hkdf.Key(sha256.New, secret, salt, "agenity: the key of "+person, 32)
	if err != nil {
		panic(err) // only for a size that nobody can have
	}
	return sealer(key)
}

// openVault opens the folder of a person, nil when there is none.
func openVault(dir, person string, places []Secrets) (*vault, error) {
	text, err := os.ReadFile(filepath.Join(dir, lockFile))
	if errors.Is(err, fs.ErrNotExist) {
		if left, _ := os.ReadDir(dir); len(left) > 0 { // a new key would shut away what lies there
			return nil, &Closed{"", errors.New("the file with the key is not there any more")}
		}
		return nil, nil
	}
	var l lock
	if err == nil {
		err = json.Unmarshal(text, &l)
	}
	if err == nil && l.Version != version {
		err = fmt.Errorf("it is of version %d", l.Version)
	}
	if err != nil {
		return nil, &Closed{l.Place, err}
	}
	i := slices.IndexFunc(places, func(s Secrets) bool { return s.Place() == l.Place })
	if i < 0 {
		return nil, &Closed{l.Place, errors.New("this place is not there now")}
	}
	secret, err := places[i].Get(l.Name)
	_, ends := places[i].(ending)
	if ends && errors.Is(err, errNone) { // it went with a container, and nothing brings it back
		return nil, putsAside(dir)
	}
	if err != nil {
		return nil, &Closed{l.Place, err}
	}
	salt, err1 := hex.DecodeString(l.Salt)
	locked, err2 := hex.DecodeString(l.Key)
	raw, err3 := fromSecret(secret, salt, person).Open(nil, nil, locked, []byte(person))
	if err := errors.Join(err1, err2, err3); err != nil || len(raw) != 32 {
		return nil, &Closed{l.Place, errors.New("the secret does not fit")}
	}
	v := &vault{dir: dir, person: person, place: l.Place, key: sealer(raw), raw: raw, things: map[string]Thing{}, gone: map[string]bool{}}
	if err := v.load(); err != nil {
		return nil, err
	}
	// A better place takes over when nothing protects the key now, when the installation or a person has named one, or when they have chosen
	// this computer again. A keyring does not by itself: it is not there each time that Agenity starts, and a file for the user is.
	better := places[:i]
	if was, _ := places[i].(left); l.Place != Beside && !ends && !was.goes {
		better = slices.DeleteFunc(slices.Clone(better), func(s Secrets) bool { _, is := s.(chosen); return !is && s.Place() != Mounted })
	}
	if len(better) > 0 {
		if err := v.locks(better); err != nil {
			fmt.Fprintf(os.Stderr, "[own] a key stays where it is (%s): %v\n", l.Place, err)
		} else if err := places[i].Destroy(l.Name); err != nil && !errors.Is(err, errShared) {
			fmt.Fprintf(os.Stderr, "[own] an old secret stays there (%s): %v\n", l.Place, err)
		}
	}
	return v, nil
}

// aside stands in the name of a folder whose key is lost, before the moment when that was found out.
const (
	aside     = ".closed-"
	asideTime = "20060102T150405Z"
)

// putsAside makes room for a new folder. The old one stays as it is, until the person forgets all.
func putsAside(dir string) error {
	to := dir + aside + time.Now().UTC().Format(asideTime)
	if err := os.Rename(dir, to); err != nil {
		return err
	}
	fmt.Fprintf(os.Stderr, "[own] what lies in %s cannot be opened any more: its key went with a container. It stays there, and a new folder begins.\n", filepath.Base(to))
	return syncs(filepath.Dir(dir))
}

// asides are the folders of a person that were put aside, the oldest first.
func (o *Own) asides(person string) (all []string) {
	there, _ := os.ReadDir(o.dir)
	for _, d := range there {
		if strings.HasPrefix(d.Name(), folderOf(person)+aside) {
			all = append(all, filepath.Join(o.dir, d.Name()))
		}
	}
	return all
}

// Lost says when the key of what a person had here was found to be gone the last time, zero when it never was.
func (o *Own) Lost(person string) time.Time {
	o.mu.Lock()
	defer o.mu.Unlock()
	all := o.asides(person)
	if len(all) == 0 {
		return time.Time{}
	}
	_, when, _ := strings.Cut(filepath.Base(all[len(all)-1]), aside)
	at, _ := time.Parse(asideTime, when)
	return at
}

func newVault(dir, person string, places []Secrets) (*vault, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	raw := random(32)
	v := &vault{dir: dir, person: person, key: sealer(raw), raw: raw, things: map[string]Thing{}, gone: map[string]bool{}}
	return v, v.locks(places)
}

// locks writes the key down, locked with a secret at the first of these places that takes one. When the
// installation has named a file and it is not there, or the store that somebody has chosen takes nothing, no other place takes it: that would hide a fault.
func (v *vault) locks(places []Secrets) (err error) {
	for _, s := range places {
		name := "agenity.own." + hex.EncodeToString(random(12))
		secret, no := s.Make(name)
		if no != nil {
			err = errors.Join(err, fmt.Errorf("%s: %w", s.Place(), no))
			if s.Place() == Mounted || errors.As(no, new(keychain.NotKept)) {
				return &Closed{s.Place(), no}
			}
			continue
		}
		salt := random(32)
		l := lock{version, s.Place(), name, hex.EncodeToString(salt), hex.EncodeToString(fromSecret(secret, salt, v.person).Seal(nil, nil, v.raw, []byte(v.person)))}
		text, _ := json.MarshalIndent(l, "", "  ")
		if no := writeWhole(filepath.Join(v.dir, lockFile), append(text, '\n')); no != nil {
			return no
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "[own] a key is locked by %s: %v\n", s.Place(), err)
		}
		v.place = s.Place()
		return nil
	}
	return &Closed{"", err}
}

func (v *vault) load() error {
	files, err := os.ReadDir(v.dir)
	if err != nil {
		return err
	}
	for _, f := range files {
		switch name := f.Name(); {
		case name == goneFile:
			b, err := v.read(name)
			if err != nil {
				return err
			}
			for _, sum := range strings.Fields(string(b)) {
				v.gone[sum] = true
			}
		case name == offFile:
			b, err := v.read(name)
			if err == nil {
				err = json.Unmarshal(b, &v.off)
			}
			if err != nil {
				return err
			}
		case name == notFile:
			b, err := v.read(name)
			if err == nil {
				err = json.Unmarshal(b, &v.not)
			}
			if err != nil {
				return err
			}
		case isNumber(name):
			b, err := v.read(name)
			var t Thing
			if err == nil {
				err = json.Unmarshal(b, &t)
			}
			if err != nil { // one damaged file takes nothing else away
				fmt.Fprintf(os.Stderr, "[own] a thing cannot be opened: %s: %v\n", name, err)
				continue
			}
			t.number = name
			if other, there := v.things[t.ID]; there { // it was put in place of the other one, and that did not come to its end
				if other.Noted.After(t.Noted) {
					t, other = other, t
				}
				if err := v.removes(other); err != nil {
					return err
				}
			}
			v.things[t.ID] = t
		}
	}
	return nil
}

func isNumber(name string) bool {
	b, err := hex.DecodeString(name)
	return err == nil && len(b) == 12
}

func (v *vault) read(name string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(v.dir, name))
	if err != nil {
		return nil, err
	}
	is, err := v.key.Open(nil, nil, b, []byte(v.person+"/"+name))
	if err != nil {
		return nil, errors.New("it is damaged, or it does not belong here")
	}
	return is, nil
}

func (v *vault) write(name string, text []byte) error {
	return writeWhole(filepath.Join(v.dir, name), v.key.Seal(nil, nil, text, []byte(v.person+"/"+name)))
}

// writeWhole puts a file there whole or not at all, and it is on the disk when it returns.
func writeWhole(path string, text []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".part-*") // for this user alone
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(text)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	return syncs(filepath.Dir(path))
}

func syncs(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}
