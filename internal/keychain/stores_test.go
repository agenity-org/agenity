package keychain

import (
	"errors"
	"maps"
	"testing"
)

// shelf is a store in a test.
type shelf struct {
	is   map[string]string
	away error
}

func (s *shelf) Set(key, value string) error {
	if s.away == nil {
		s.is[key] = value
	}
	return s.away
}

func (s *shelf) Get(key string) (string, error) {
	if s.away != nil {
		return "", s.away
	}
	is, there := s.is[key]
	if !there {
		return "", ErrNotFound
	}
	return is, nil
}

func (s *shelf) Delete(key string) error {
	_, err := s.Get(key)
	delete(s.is, key)
	return err
}

// Somebody chooses another store, and then this computer again. What was kept before is found, the newest one counts, and what is taken away
// is nowhere any more.
func TestWhereTheSecretsLie(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	moor := &shelf{is: map[string]string{}}
	place, now := Place{"moor", "Moor", moor}, Elsewhere{}
	all := All(func() Elsewhere { return now })
	has := func(key, want string) {
		t.Helper()
		if is, err := all.Get(key); is != want || (err != nil) != (want == "") {
			t.Errorf("%s is %q (%v), want %q", key, is, err, want)
		}
	}
	keeps := func(key, value string) {
		t.Helper()
		if err := all.Set(key, value); err != nil {
			t.Fatal(err)
		}
	}
	keeps("a", "from before")
	keeps("b", "from before")

	now = Elsewhere{Chosen: place}
	has("a", "from before")
	keeps("a", "new")
	keeps("c", "new")
	has("a", "new")
	if want := map[string]string{"a": "new", "c": "new"}; !maps.Equal(moor.is, want) {
		t.Errorf("the other store has %v, want %v", moor.is, want)
	}

	now = Elsewhere{Others: []Place{place}}
	has("a", "new") // and not the one from before, which lay on this computer
	has("b", "from before")
	keeps("c", "newest")
	if _, there := moor.is["c"]; there {
		t.Error("an older one stays in the other store")
	}
	if err := all.Delete("a"); err != nil {
		t.Error(err)
	}
	if has("a", ""); len(moor.is) != 0 {
		t.Errorf("what was taken away is there: %v", moor.is)
	}
	if err := all.Delete("a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("once more: %v", err)
	}
}

// Who was chosen does not answer, or is switched off: nothing new is kept anywhere else, and nobody says that a secret is not there.
func TestAStoreThatIsAway(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	if err := All(nil).Set("a", "here"); err != nil {
		t.Fatal(err)
	}
	away := errors.New("Moor does not answer")
	place := Place{"moor", "Moor", &shelf{away: away}}
	for name, now := range map[string]Elsewhere{"it does not answer": {Chosen: place}, "it is switched off": {Why: away}} {
		all := All(func() Elsewhere { return now })
		if err := all.Set("b", "new"); !errors.Is(err, away) || !errors.As(err, new(NotKept)) {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := all.Get("b"); !errors.Is(err, away) {
			t.Errorf("%s: %v", name, err)
		}
		if err := all.Delete("b"); !errors.Is(err, away) {
			t.Errorf("%s: %v", name, err)
		}
	}
	all := All(func() Elsewhere { return Elsewhere{Others: []Place{place}} })
	if is, err := all.Get("a"); err != nil || is != "here" {
		t.Errorf("what this computer has needs nobody else: %q %v", is, err)
	}
	if _, err := all.Get("b"); !errors.Is(err, away) {
		t.Errorf("it may lie there: %v", err)
	}
}
