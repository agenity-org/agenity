package own

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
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

// Place is where the secret lies with which the key of a person is locked. It stands beside the
// locked key, so that the same place is asked again. All but these (keychain.Taken) are the ID of a connector.
type Place string

const (
	Mounted Place = "mounted" // a file that the installation brings, one for all persons
	Keyring Place = "keyring" // of the system
	Folder  Place = "folder"  // for the settings of the user, on the same computer
	Beside  Place = "beside"  // in the state folder: this protects nothing, and the page says so
)

// Secrets is one such place. A secret has a name that nobody else uses.
type Secrets interface {
	Place() Place
	Get(name string) ([]byte, error)  // errNone when it has none
	Make(name string) ([]byte, error) // a new one, or the one that is for all
	Destroy(name string) error        // errShared when it is for all
}

var (
	errNone   = errors.New("there is no secret of this name")
	errShared = errors.New("this secret is for everybody here")
)

const secretSize = 32

// Places are those that there are for an Agenity with this state folder, the best first. mounted is the
// file that the installation names, "" for none. ends says whether a folder is gone with this container
// while the state is kept: a secret there would be gone at the next start, and all that it opens with it.
func Places(state, mounted string, ends func(folder string) bool) (all []Secrets) {
	if mounted != "" {
		all = append(all, mountedFile(mounted))
	}
	switch b := keychain.Computer(); b.Name() {
	case "macos-security", "linux-secret-tool":
		all = append(all, ring{b, b.Name(), Keyring, askFor})
	}
	beside := folder{filepath.Join(state, "own-secret"), Beside}
	if settings, err := os.UserConfigDir(); err == nil && !within(state, settings) {
		is := folder{filepath.Join(settings, "agenity", "own"), Folder}
		if ends(is.dir) {
			return append(all, beside, ending{is})
		}
		all = append(all, is)
	}
	return append(all, beside)
}

// chosen is the store of a connector that somebody has chosen, and left is one that is only connected: it opens what was locked there, and
// nothing new comes in. away says why the chosen one cannot be asked. goes says that this computer keeps the secrets now, so what is there goes to it.
type (
	chosen struct {
		ring
		away error
	}
	left struct {
		ring
		goes bool
	}
)

func (left) Make(string) ([]byte, error) { return nil, errors.New("it was not chosen") }

func (c chosen) Get(name string) ([]byte, error) {
	if c.away != nil {
		return nil, c.away
	}
	return c.ring.Get(name)
}

// Make says with keychain.NotKept that it has none, and then no other place takes it.
func (c chosen) Make(name string) ([]byte, error) {
	if c.away != nil {
		return nil, keychain.NotKept{Why: c.away}
	}
	is, err := c.ring.Make(name)
	if err != nil {
		return nil, keychain.NotKept{Why: err}
	}
	return is, nil
}

func (c chosen) Destroy(name string) error {
	if c.away != nil {
		return c.away
	}
	return c.ring.Destroy(name)
}

// with puts the stores of connectors among the places: the one that was chosen behind a file that the installation brings, and the others
// at the end.
func with(places []Secrets, now keychain.Elsewhere) []Secrets {
	at := func(p keychain.Place) ring { return ring{p.Store, p.Name, Place(p.ID), askFor} }
	first := 0
	for first < len(places) && places[first].Place() == Mounted {
		first++
	}
	all := slices.Clone(places[:first])
	if now.Chosen.Store != nil || now.Why != nil {
		all = append(all, chosen{at(now.Chosen), now.Why})
	}
	all = append(all, places[first:]...)
	for _, p := range now.Others {
		all = append(all, left{at(p), now.Chosen.Store == nil && now.Why == nil})
	}
	return all
}

// within says whether a folder lies in another one, also by a link.
func within(outer, inner string) bool {
	real := func(p string) string {
		p, _ = filepath.Abs(p)
		for at, rest := p, ""; ; at, rest = filepath.Dir(at), filepath.Join(filepath.Base(at), rest) {
			if r, err := filepath.EvalSymlinks(at); err == nil {
				return filepath.Join(r, rest)
			}
			if at == filepath.Dir(at) {
				return p
			}
		}
	}
	rel, err := filepath.Rel(real(outer), real(inner))
	return err != nil || filepath.IsLocal(rel)
}

type mountedFile string

func (mountedFile) Place() Place { return Mounted }

func (m mountedFile) Get(string) ([]byte, error) {
	b, err := os.ReadFile(string(m))
	if err != nil {
		return nil, err
	}
	if b = bytes.TrimSpace(b); len(b) < secretSize {
		return nil, fmt.Errorf("%s has %d bytes, and it takes at least %d", string(m), len(b), secretSize)
	}
	return b, nil
}
func (m mountedFile) Make(name string) ([]byte, error) { return m.Get(name) }
func (mountedFile) Destroy(string) error               { return errShared }

// folder has a file for each secret.
type folder struct {
	dir   string
	place Place
}

func (f folder) Place() Place { return f.place }

func (f folder) Get(name string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(f.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errNone
	}
	if err != nil {
		return nil, err
	}
	return unwritten(string(b))
}

func (f folder) Make(name string) ([]byte, error) {
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		return nil, err
	}
	is := random(secretSize)
	return is, writeWhole(filepath.Join(f.dir, name), []byte(hex.EncodeToString(is)+"\n"))
}

func (f folder) Destroy(name string) error {
	if err := os.Remove(filepath.Join(f.dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ending is a folder that is gone with this container. What a version before has put there is read as long
// as it is there, and nothing new comes into it.
type ending struct{ folder }

func (ending) Make(string) ([]byte, error) {
	return nil, errors.New("this folder is gone with the container")
}

// ring is a keyring, or the store of a connector. A keyring can ask the person first, and then a program that starts by
// itself would wait for ever.
type ring struct {
	b     keychain.Store
	name  string
	place Place
	wait  time.Duration
}

const askFor = 15 * time.Second

func (r ring) Place() Place { return r.place }

func (r ring) ask(do func() (string, error)) (string, error) {
	type answer struct {
		is  string
		err error
	}
	got := make(chan answer, 1)
	go func() { is, err := do(); got <- answer{is, err} }()
	select {
	case a := <-got:
		return a.is, a.err
	case <-time.After(r.wait):
		return "", fmt.Errorf("%s did not answer within %s", r.name, r.wait)
	}
}

func (r ring) Get(name string) ([]byte, error) {
	is, err := r.ask(func() (string, error) { return r.b.Get(name) })
	if errors.Is(err, keychain.ErrNotFound) {
		return nil, errNone
	}
	if err != nil {
		return nil, err
	}
	return unwritten(is)
}

func (r ring) Make(name string) ([]byte, error) {
	is := random(secretSize)
	if _, err := r.ask(func() (string, error) { return "", r.b.Set(name, hex.EncodeToString(is)) }); err != nil {
		return nil, err
	}
	// What it says to have kept is asked for once more, before anything depends on it.
	if back, err := r.Get(name); err != nil || !bytes.Equal(back, is) {
		return nil, fmt.Errorf("%s did not keep the secret: %w", r.name, errors.Join(err, errNone))
	}
	return is, nil
}

func (r ring) Destroy(name string) error {
	_, err := r.ask(func() (string, error) { return "", r.b.Delete(name) })
	if errors.Is(err, keychain.ErrNotFound) {
		return nil
	}
	return err
}

func unwritten(text string) ([]byte, error) {
	b, err := hex.DecodeString(strings.TrimSpace(text))
	if err != nil || len(b) != secretSize {
		return nil, errors.New("the secret is damaged")
	}
	return b, nil
}

func random(n int) []byte {
	b := make([]byte, n)
	_, _ = rand.Read(b) // it never fails, see its documentation
	return b
}
