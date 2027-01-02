package own

import (
	"archive/zip"
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/memory"
)

const (
	shop = "https://git.example.org/ada/shop"
	bank = "https://git.example.org/ada/bank"
)

// fakeRing is a keyring in this test.
type fakeRing struct {
	is     map[string]string
	broken error
	hangs  chan struct{}
}

func (f *fakeRing) Set(k, v string) error {
	if f.hangs != nil {
		<-f.hangs
	}
	if f.broken == nil {
		f.is[k] = v
	}
	return f.broken
}
func (f *fakeRing) Get(k string) (string, error) {
	if f.broken != nil {
		return "", f.broken
	}
	if v, is := f.is[k]; is {
		return v, nil
	}
	return "", keychain.ErrNotFound
}
func (f *fakeRing) Delete(k string) error { delete(f.is, k); return f.broken }

func aRing() (*fakeRing, ring) {
	f := &fakeRing{is: map[string]string{}}
	return f, ring{f, "a keyring", Keyring, time.Second}
}

func must[T any](t testing.TB) func(is T, err error) T {
	return func(is T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return is
	}
}

func (o *Own) finds(t testing.TB, w Who, words string) (ids []string) {
	t.Helper()
	for _, h := range must[*memory.Answer](t)(o.Search(t.Context(), w, memory.Question{Words: words, Limit: 20})).Results {
		a, _ := memory.ParseAddress(h.ID)
		if !slices.Contains(ids, a.Name) {
			ids = append(ids, a.Name)
		}
	}
	return ids
}

// onDisk are the files of a folder in which one of these stands.
func onDisk(t testing.TB, dir string, what ...[]byte) (in []string) {
	t.Helper()
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		for _, w := range what {
			if bytes.Contains(text, w) || strings.Contains(path, string(w)) {
				in = append(in, path)
			}
		}
		return err
	})
	return in
}

func files(t testing.TB, dir string) map[string][]byte {
	all := map[string][]byte{}
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			all[path], err = os.ReadFile(path)
		}
		return err
	})
	return all
}

// What a person said is there after a restart, for them and for nobody else, and the disk shows nothing.
func TestOnePersonHasItAndNobodyElse(t *testing.T) {
	const her = "ada.of.the.bakery" // nothing that a key can hold by chance, as it can "ada"
	state := t.TempDir()
	_, keys := aRing()
	o := Open(state, []Secrets{keys})
	at := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	cents := must[Thing](t)(o.Note(her, Thing{Text: "Amounts without cents, please.", At: at, Message: "m-1", By: "a1"}))
	kept := Thing{ID: "k-1", Text: "The page for narrow telephones", Project: shop, Message: "k-1", From: "ann", At: at, Files: []File{{Name: "order.html"}, {Name: "loaf.png"}}}
	his := must[Thing](t)(o.Note("carl", Thing{Text: "Cents are fine, and so is sesame.", At: at}))
	picture := []byte("\x89PNG a loaf with marzipan \xff")
	if err := o.Keep(her, kept, [][]byte{[]byte("<h1>Order</h1><p hidden>secret</p><p>Simit with sesame.</p>"), picture}); err != nil {
		t.Fatal(err)
	}

	for _, again := range []bool{false, true} {
		if again {
			o = Open(state, []Secrets{keys})
		}
		ada := Who{Person: her}
		if is := must[[]Thing](t)(o.All(her)); len(is) != 2 || !slices.ContainsFunc(is, func(x Thing) bool { return x.ID == cents.ID && x.Text == cents.Text && x.At.Equal(at) }) {
			t.Errorf("again %v: she has %+v", again, is)
		}
		if is := o.finds(t, ada, "cents in amounts"); !slices.Equal(is, []string{cents.ID}) {
			t.Errorf("again %v: her words find %v", again, is)
		}
		if is := o.finds(t, ada, "simit with sesame"); !slices.Equal(is, []string{"k-1"}) {
			t.Errorf("again %v: what she kept is found as %v", again, is)
		}
		if name, content, err := o.File(her, "k-1", 1); name != "loaf.png" || !bytes.Equal(content, picture) || err != nil {
			t.Errorf("again %v: her picture: %s, %q, %v", again, name, content, err)
		}
		if is := o.finds(t, Who{Person: "carl"}, "cents"); !slices.Equal(is, []string{his.ID}) {
			t.Errorf("again %v: who has something himself finds %v", again, is)
		}
		// Somebody else asks in every way.
		for _, bob := range []string{"", "bob", her + " ", "own/" + her, "../" + her, "me"} {
			who := Who{Person: bob}
			if is, err := o.All(bob); len(is) != 0 || err != nil {
				t.Errorf("%q sees %v, %v", bob, is, err)
			}
			if is := o.finds(t, who, "cents simit sesame telephones"); len(is) != 0 {
				t.Errorf("%q finds %v", bob, is)
			}
			_, _, one := o.Read(t.Context(), who, memory.ItemAddress(cents.ID))
			_, _, none := o.Read(t.Context(), who, memory.ItemAddress("nothing"))
			if !errors.Is(one, ErrNotThere) || one.Error() != none.Error() {
				t.Errorf("%q opens it: %v, and what is not there: %v", bob, one, none)
			}
			_, _, one = o.File(bob, "k-1", 0)
			_, two := o.Forget(bob, "k-1")
			three := func() error { _, err := o.Change(bob, cents.ID, new(string), nil, nil); return err }()
			if !errors.Is(one, ErrNotThere) || !errors.Is(two, ErrNotThere) || !errors.Is(three, ErrNotThere) {
				t.Errorf("%q: %v, %v, %v", bob, one, two, three)
			}
			if is, err := o.Card(who); is != "" || err != nil {
				t.Errorf("%q gets the card %q, %v", bob, is, err)
			}
			if place, err := o.State(bob); place != "" || err != nil {
				t.Errorf("%q has the place %q, %v", bob, place, err)
			}
		}
	}
	if in := onDisk(t, state, []byte("cents"), []byte("sesame"), []byte("marzipan"), []byte("telephones"), []byte("loaf"), []byte(her), []byte("k-1"), []byte("example.org"), []byte("\x89PNG")); len(in) != 0 {
		t.Errorf("it stands in the clear in %v", in)
	}
}

// An agent gets what holds everywhere and what is of its own project. No number says that there is more.
func TestAnAgentSeesOnlyItsProject(t *testing.T) {
	_, keys := aRing()
	o := Open(t.TempDir(), []Secrets{keys})
	everywhere := must[Thing](t)(o.Note("", Thing{Text: "Write amounts without cents.", At: time.Now()}))
	inShop := must[Thing](t)(o.Note("", Thing{Text: "Write amounts in lira.", Project: shop, At: time.Now()}))
	inBank := must[Thing](t)(o.Note("", Thing{Text: "Write amounts with heliotrope ink.", Project: bank, At: time.Now()}))
	for id, project := range map[string]string{"k-shop": shop, "k-bank": bank, "k-none": ""} {
		if err := o.Keep("", Thing{ID: id, Text: "Amounts drawn for " + id, Project: project}, nil); err != nil {
			t.Fatal(err)
		}
	}
	agent := Who{Agent: true, In: shop}
	if is := o.finds(t, agent, "write amounts"); !same(is, everywhere.ID, inShop.ID) {
		t.Errorf("the agent of the shop finds %v", is)
	}
	if is := o.finds(t, agent, "amounts drawn"); !same(is, "k-shop") {
		t.Errorf("of what was kept it finds %v", is)
	}
	// Without the bank's things the answer is the same, letter by letter: there is nothing to count.
	hidden := must[*memory.Answer](t)(o.Search(t.Context(), agent, memory.Question{Words: "heliotrope ink"}))
	never := must[*memory.Answer](t)(o.Search(t.Context(), agent, memory.Question{Words: "heliotrape ink"}))
	if len(hidden.Results)+len(hidden.Near) != 0 || len(hidden.Unknown) != len(never.Unknown) {
		t.Errorf("what is hidden: %+v, what was never there: %+v", hidden, never)
	}
	for _, id := range []string{inBank.ID, "k-bank", "k-none"} {
		if _, _, err := o.Read(t.Context(), agent, memory.ItemAddress(id)); !errors.Is(err, ErrNotThere) {
			t.Errorf("the agent of the shop opens %s: %v", id, err)
		}
	}
	card := must[string](t)(o.Card(agent))
	if !strings.Contains(card, "without cents") || !strings.Contains(card, "in lira") || strings.Contains(card, "heliotrope") || strings.Contains(card, "more") || strings.Contains(card, "drawn") {
		t.Errorf("its card:\n%s", card)
	}
	nowhere := Who{Agent: true}
	if is := o.finds(t, nowhere, "write amounts"); !same(is, everywhere.ID) {
		t.Errorf("an agent without a project finds %v", is)
	}
	if is := o.finds(t, Who{}, "amounts"); len(is) != 6 {
		t.Errorf("the person finds %v", is)
	}
}

func same(is []string, want ...string) bool {
	slices.Sort(is)
	slices.Sort(want)
	return slices.Equal(is, want)
}

func TestTheCardIsShortAndInTheirWords(t *testing.T) {
	_, keys := aRing()
	o := Open(t.TempDir(), []Secrets{keys})
	for i := range 20 {
		must[Thing](t)(o.Note("", Thing{Text: fmt.Sprintf("Wish number %d: %s", i, strings.Repeat("çok ", 10)), At: time.Date(2026, 12, 1+i, 0, 0, 0, 0, time.UTC)}))
	}
	long := must[Thing](t)(o.Note("", Thing{Text: "Long\n\nand " + strings.Repeat("ş", 5000), At: time.Now()}))
	card := must[string](t)(o.Card(Who{Agent: true}))
	if n := strings.Count(card, "\n- "); n > 11 || len([]rune(card)) > mostLetters+60 || !strings.HasPrefix(card, "- “Long and ş") || !strings.Contains(card, " more: search") {
		t.Errorf("%d letters:\n%s", len([]rune(card)), card)
	}
	if _, err := o.Forget("", long.ID); err != nil {
		t.Fatal(err)
	}
	if card = must[string](t)(o.Card(Who{Agent: true})); strings.Contains(card, "Long and") || !strings.Contains(card, "Wish number 19") {
		t.Errorf("after it was forgotten:\n%s", card)
	}
}

// Forgotten is forgotten: the page, the search, the card, the disk, and an agent that hears it again.
func TestForgettingIsReal(t *testing.T) {
	state := t.TempDir()
	_, keys := aRing()
	o := Open(state, []Secrets{keys})
	stays := must[Thing](t)(o.Note("", Thing{Text: "Call me Leyla.", At: time.Now()}))
	was := files(t, state)
	goes := must[Thing](t)(o.Note("", Thing{Text: "I have an allergy to sesame.", Message: "m-7", By: "a1", At: time.Now()}))
	if err := o.Keep("", Thing{ID: "k", Text: "Sesame", Message: "k", Files: []File{{Name: "a.md"}, {Name: "b.md"}}}, [][]byte{[]byte("sesame"), []byte("more sesame")}); err != nil {
		t.Fatal(err)
	}
	if is := o.finds(t, Who{}, "sesame"); len(is) != 2 {
		t.Fatalf("before: %v", is)
	}
	var sealed [][]byte // what stood there encrypted, in pieces
	for path, text := range files(t, state) {
		if was[path] == nil {
			sealed = append(sealed, text[:min(len(text), 32)], text[len(text)-16:])
		}
	}
	if len(sealed) != 8 {
		t.Fatalf("%d pieces", len(sealed))
	}
	r := must[*Receipt](t)(o.Forget("", goes.ID))
	if r.Things != 1 || !slices.Equal(r.Stays, []string{InConversation, AtMaker, InCopies}) {
		t.Errorf("the receipt: %+v", r)
	}
	if r = must[*Receipt](t)(o.Forget("", "k")); r.Files != 2 {
		t.Errorf("the receipt of the files: %+v", r)
	}
	for _, again := range []bool{false, true} {
		if again {
			o = Open(state, []Secrets{keys})
		}
		a := must[*memory.Answer](t)(o.Search(t.Context(), Who{}, memory.Question{Words: "allergy sesame"}))
		if len(a.Results)+len(a.Near) != 0 || len(a.Unknown) != 2 {
			t.Errorf("again %v: it is found: %+v", again, a)
		}
		if card := must[string](t)(o.Card(Who{Agent: true})); strings.Contains(card, "sesame") || !strings.Contains(card, "Leyla") {
			t.Errorf("again %v: the card: %s", again, card)
		}
		if _, err := o.Forget("", goes.ID); !errors.Is(err, ErrNotThere) {
			t.Errorf("again %v: it is forgotten twice: %v", again, err)
		}
		// An agent that finds the old message notes it again, in other letters: no. The person can.
		if _, err := o.Note("", Thing{Text: "i have an ALLERGY to sesame", Message: "m-7", By: "a2", At: time.Now()}); !errors.Is(err, ErrTakenBack) {
			t.Errorf("again %v: an agent notes it again: %v", again, err)
		}
	}
	if in := onDisk(t, state, sealed...); len(in) != 0 {
		t.Errorf("what was forgotten is still in %v", in)
	}
	if is := must[[]Thing](t)(o.All("")); len(is) != 1 || is[0].ID != stays.ID {
		t.Errorf("what stays: %v", is)
	}
	if _, err := o.Note("", Thing{Text: "I have an allergy to sesame.", At: time.Now()}); err != nil {
		t.Errorf("the person themselves writes it again: %v", err)
	}
}

// "Forget all about me" takes the secret, so that a copy from before opens nothing.
func TestForgetMeShutsTheCopies(t *testing.T) {
	for _, place := range []Place{Keyring, Folder, Mounted, Beside} {
		t.Run(string(place), func(t *testing.T) {
			state, settings := t.TempDir(), t.TempDir()
			var secrets Secrets
			stays := InSealedCopies
			switch place {
			case Keyring:
				_, secrets = aRing()
			case Folder:
				secrets = folder{settings, Folder}
			case Mounted:
				secrets, stays = mountedFile(filepath.Join(settings, "secret")), InCopies
				write(t, filepath.Join(settings, "secret"), strings.Repeat("x", 40))
			case Beside:
				secrets, stays = folder{filepath.Join(state, "own-secret"), Beside}, InCopies
			}
			o := Open(state, []Secrets{secrets})
			must[Thing](t)(o.Note("ada", Thing{Text: "Mine.", At: time.Now()}))
			must[Thing](t)(o.Note("bob", Thing{Text: "His.", At: time.Now()}))
			if is := o.finds(t, Who{Person: "ada"}, "mine"); len(is) != 1 {
				t.Errorf("she finds %v", is)
			}
			copied := t.TempDir()
			if err := os.CopyFS(copied, os.DirFS(state)); err != nil {
				t.Fatal(err)
			}
			if r := must[*Receipt](t)(o.ForgetAll("ada")); r.Things != 1 || !slices.Contains(r.Stays, stays) {
				t.Errorf("the receipt: %+v", r)
			}
			if is := must[[]Thing](t)(o.All("ada")); len(is) != 0 {
				t.Errorf("she still has %v", is)
			}
			if is := must[[]Thing](t)(o.All("bob")); len(is) != 1 {
				t.Errorf("he has %v", is)
			}
			must[Thing](t)(o.Note("ada", Thing{Text: "Something new.", At: time.Now()}))
			if is := o.finds(t, Who{Person: "ada"}, "mine"); len(is) != 0 {
				t.Errorf("she begins anew, and finds the old: %v", is)
			}
			must[*Receipt](t)(o.ForgetAll("ada"))
			if _, err := o.ForgetAll("ada"); !errors.Is(err, ErrNotThere) {
				t.Errorf("a second time: %v", err)
			}
			if place == Beside {
				return // the copy has its secret with it: the receipt says so
			}
			is, err := Open(copied, []Secrets{secrets}).All("ada")
			if opens := err == nil && len(is) == 1; opens != (stays == InCopies) {
				t.Errorf("the copy: %v, %v, and the receipt says %q", is, err, stays)
			}
			must[Thing](t)(o.Note("ada", Thing{Text: "Again.", At: time.Now()}))
		})
	}
}

func write(t testing.TB, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A secret that is gone, that does not fit or that does not answer shuts the place. It destroys nothing.
func TestAShutPlaceStaysAsItIs(t *testing.T) {
	state := t.TempDir()
	f, keys := aRing()
	here := folder{filepath.Join(t.TempDir(), "s"), Folder}
	o := Open(state, []Secrets{keys, here})
	must[Thing](t)(o.Note("", Thing{Text: "Mine.", At: time.Now()}))
	was := files(t, state)
	good := map[string]string{}
	for k, v := range f.is {
		good[k] = v
	}
	try := func(name string, places []Secrets) {
		t.Helper()
		o := Open(state, places)
		var closed *Closed
		if _, err := o.All(""); !errors.As(err, &closed) || closed.Place != Keyring {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := o.Note("", Thing{Text: "More.", At: time.Now()}); !errors.As(err, &closed) {
			t.Errorf("%s: it writes: %v", name, err)
		}
		if a, err := o.Search(t.Context(), Who{}, memory.Question{Words: "mine"}); len(a.Results) != 0 || err == nil {
			t.Errorf("%s: it finds %v, %v", name, a, err)
		}
		now := files(t, state)
		for path := range was {
			if !bytes.Equal(was[path], now[path]) || len(was) != len(now) {
				t.Errorf("%s: %s is not as it was", name, path)
			}
		}
	}
	try("no keyring", []Secrets{here})
	f.broken = errors.New("it is locked")
	try("a locked one", []Secrets{keys, here})
	f.broken = nil
	for k := range f.is {
		f.is[k] = strings.Repeat("ab", secretSize)
	}
	try("another secret", []Secrets{keys, here})
	clear(f.is)
	try("a secret that is gone", []Secrets{keys, here})
	f.is = good
	if is := must[[]Thing](t)(Open(state, []Secrets{keys, here}).All("")); len(is) != 1 {
		t.Errorf("with its secret again: %v", is)
	}

	// Without the file with the key nothing new begins over what lies there.
	if err := os.Remove(filepath.Join(state, "own", "first", lockFile)); err != nil {
		t.Fatal(err)
	}
	var closed *Closed
	if _, err := Open(state, []Secrets{keys}).Note("", Thing{Text: "More.", At: time.Now()}); !errors.As(err, &closed) {
		t.Errorf("without the locked key it begins anew: %v", err)
	}
}

func TestAKeyringThatAsksDoesNotStopTheStart(t *testing.T) {
	f, keys := aRing()
	f.hangs = make(chan struct{})
	defer close(f.hangs)
	keys.wait = 50 * time.Millisecond
	state, settings := t.TempDir(), t.TempDir()
	o := Open(state, []Secrets{keys, folder{settings, Folder}})
	begun := time.Now()
	must[Thing](t)(o.Note("", Thing{Text: "Mine.", At: time.Now()}))
	if place, err := o.State(""); place != Folder || err != nil || time.Since(begun) > 5*time.Second {
		t.Errorf("the key lies in %q, %v, after %s", place, err, time.Since(begun))
	}
}

// A better place takes the key over, and nothing else is written again.
func TestTheKeyMovesToABetterPlace(t *testing.T) {
	state, outside := t.TempDir(), t.TempDir()
	beside := folder{filepath.Join(state, "own-secret"), Beside}
	_, keys := aRing()
	mounted := mountedFile(filepath.Join(outside, "secret"))
	write(t, string(mounted), "  "+strings.Repeat("k", 32)+"\n")
	o := Open(state, []Secrets{beside})
	must[Thing](t)(o.Note("", Thing{Text: "Mine.", At: time.Now()}))
	was := files(t, filepath.Join(state, "own"))
	step := func(places []Secrets, want Place) {
		t.Helper()
		o := Open(state, places)
		if is, err := o.All(""); len(is) != 1 || err != nil {
			t.Fatalf("%s: %v, %v", want, is, err)
		}
		if place, _ := o.State(""); place != want {
			t.Errorf("it lies in %q and not in %q", place, want)
		}
	}
	step([]Secrets{folder{outside, Folder}, beside}, Folder)
	if in, _ := os.ReadDir(beside.dir); len(in) != 0 {
		t.Errorf("the old secret is still there: %v", in)
	}
	step([]Secrets{keys, folder{outside, Folder}, beside}, Folder) // a keyring is not there each time
	step([]Secrets{mounted, keys, folder{outside, Folder}, beside}, Mounted)
	for path, text := range files(t, filepath.Join(state, "own")) {
		if filepath.Base(path) != lockFile && !bytes.Equal(text, was[path]) {
			t.Errorf("%s was written again", path)
		}
	}
	// A named file that is not there is a fault to say, and no reason to use another place.
	o = Open(t.TempDir(), []Secrets{mountedFile(filepath.Join(outside, "none")), keys})
	var closed *Closed
	if _, err := o.Note("", Thing{Text: "Mine.", At: time.Now()}); !errors.As(err, &closed) || closed.Place != Mounted {
		t.Errorf("without the named file: %v", err)
	}
	write(t, filepath.Join(outside, "short"), "secret")
	if _, err := mountedFile(filepath.Join(outside, "short")).Get(""); err == nil {
		t.Error("a short secret is taken")
	}
}

// A file under another name, or in the folder of somebody else, opens nothing.
func TestNothingCanBePutInThePlaceOfAnother(t *testing.T) {
	state := t.TempDir()
	_, keys := aRing()
	o := Open(state, []Secrets{keys})
	one := must[Thing](t)(o.Note("", Thing{Text: "One.", At: time.Now()}))
	two := must[Thing](t)(o.Note("", Thing{Text: "Two.", At: time.Now()}))
	dir := filepath.Join(state, "own", "first")
	numbers := map[string]string{}
	for _, x := range o.open[""].things {
		numbers[x.ID] = x.number
	}
	text, err := os.ReadFile(filepath.Join(dir, numbers[one.ID]))
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, numbers[two.ID]), string(text))
	if is := must[[]Thing](t)(Open(state, []Secrets{keys}).All("")); len(is) != 1 || is[0].ID != one.ID {
		t.Errorf("a file in the place of another is read: %+v", is)
	}
}

func TestChangeAndOnlyHere(t *testing.T) {
	_, keys := aRing()
	o := Open(t.TempDir(), []Secrets{keys})
	is := must[Thing](t)(o.Note("", Thing{Text: "Write in Turkish.", At: time.Now()}))
	if again := must[Thing](t)(o.Note("", Thing{Text: "write in turkish", Project: shop, By: "a1", At: time.Now()})); again.ID != is.ID {
		t.Errorf("the same words are two things: %+v", again)
	}
	o.finds(t, Who{}, "turkish")
	text, project, team := "Write in Arabic.", shop, "shop"
	if now := must[Thing](t)(o.Change("", is.ID, &text, &project, &team)); now.Text != text || now.Project != shop || now.Changed.IsZero() {
		t.Errorf("it is now %+v", now)
	}
	if got := o.finds(t, Who{}, "turkish"); len(got) != 0 {
		t.Errorf("the old words find %v", got)
	}
	if got := o.finds(t, Who{Agent: true, In: bank}, "arabic"); len(got) != 0 {
		t.Errorf("only here, and the bank finds %v", got)
	}
	if got := o.finds(t, Who{Agent: true, In: shop}, "arabic"); len(got) != 1 {
		t.Errorf("the shop finds %v", got)
	}
	empty := " "
	if _, err := o.Change("", is.ID, &empty, nil, nil); err == nil {
		t.Error("it has no words now")
	}
}

// What a version before has kept in the clear moves in, and nothing of it stays in the clear.
// asBefore is for a store in which everybody has the ID that they had.
func asBefore(id string, _ time.Time) string { return id }

func TestWhatWasKeptInTheClearMovesIn(t *testing.T) {
	state := t.TempDir()
	old := filepath.Join(state, "kept-for-me")
	about := `{"id":"%s","text":"The **order** page","from":"ann","team":"shop","ticket":2,"repo":"https://git.example.org/ada/shop.git","at":"2026-12-30T10:00:00Z","kept":"2026-12-30T11:00:00Z","files":[%s]%s}`
	lay := func(id, files, more string, content map[string]string) {
		write(t, filepath.Join(old, id, "about.json"), fmt.Sprintf(about, id, files, more))
		for name, text := range content {
			write(t, filepath.Join(old, id, "files", name), text)
		}
	}
	lay("0190-a", `{"name":"order/order.html","size":9},{"name":"loaf.png","size":3}`, "", map[string]string{"order/order.html": "<p>Simit with sesame</p>", "loaf.png": "\x89\x00P"})
	lay("0190-b", "", `,"person":"bob"`, nil)
	lay("0190-f", `{"name":"till.md","size":9}`, `,"person":"cleo"`, map[string]string{"till.md": "The password is sunflower."})
	lay("0190-c", `{"name":"gone.md","size":9}`, "", nil)
	lay("0190-d", `{"name":"../../0190-c/about.json","size":9}`, "", nil)
	write(t, filepath.Join(old, "0190-e.part", "about.json"), "{}")
	f, keys := aRing()
	address := func(repo string) string { return strings.TrimSuffix(repo, ".git") }

	// A place that does not open takes nothing in and takes nothing away.
	was := files(t, old)
	f.broken = errors.New("it is locked")
	if n, err := Open(state, []Secrets{keys}).TakeIn(old, address, asBefore); n != 0 || err == nil || len(files(t, old)) != len(was) {
		t.Errorf("into a shut place: %d, %v, %d of %d files are left", n, err, len(files(t, old)), len(was))
	}
	f.broken = nil

	o := Open(state, []Secrets{keys})
	n, err := o.TakeIn(old, address, func(id string, at time.Time) string {
		if id == "bob" && at.Hour() == 11 {
			return "p-9" // his ID was another one when he kept it
		}
		return id
	})
	if n != 3 || err == nil || !strings.Contains(err.Error(), "0190-c") || !strings.Contains(err.Error(), "0190-d") {
		t.Errorf("%d moved, %v", n, err)
	}
	mine := must[[]Thing](t)(o.All(""))
	if len(mine) != 1 || mine[0].Text != "The **order** page" || mine[0].Project != shop || mine[0].Ticket != 2 || mine[0].Message != "0190-a" || mine[0].Noted.Hour() != 11 {
		t.Errorf("she has %+v", mine)
	}
	if name, text, err := o.File("", "0190-a", 0); name != "order/order.html" || string(text) != "<p>Simit with sesame</p>" || err != nil {
		t.Errorf("its page: %s %q %v", name, text, err)
	}
	if his := must[[]Thing](t)(o.All("p-9")); len(his) != 1 || his[0].ID != "0190-b" {
		t.Errorf("he has %+v", his)
	}
	// It was theirs before anybody looked for passwords in it, and it is not lost.
	if _, text, err := o.File("cleo", "0190-f", 0); string(text) != "The password is sunflower." || err != nil {
		t.Errorf("her page: %q %v", text, err)
	}
	if in := onDisk(t, state, []byte("sesame"), []byte("sunflower"), []byte("0190-a"), []byte("0190-b")); len(in) != 0 {
		t.Errorf("it is still in the clear in %v", in)
	}
	if left, _ := os.ReadDir(old); len(left) != 3 {
		t.Errorf("what could not be moved: %v", left)
	}
	if n, err := o.TakeIn(filepath.Join(state, "none"), address, asBefore); n != 0 || err != nil {
		t.Errorf("without such a folder: %d, %v", n, err)
	}
}

func TestTakeItAlong(t *testing.T) {
	_, keys := aRing()
	o := Open(t.TempDir(), []Secrets{keys})
	must[Thing](t)(o.Note("", Thing{Text: "Amounts without\ncents.", At: time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)}))
	if err := o.Keep("", Thing{ID: "k", Text: "The page", From: "ann", Files: []File{{Name: "../../order/a.html"}}}, [][]byte{[]byte("<p>Simit</p>")}); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := o.Along("", &b); err != nil {
		t.Fatal(err)
	}
	z := must[*zip.Reader](t)(zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len())))
	has := map[string]string{}
	for _, f := range z.File {
		r := must[io.ReadCloser](t)(f.Open())
		has[f.Name] = string(must[[]byte](t)(io.ReadAll(r)))
	}
	if len(has) != 3 || has["files/k/order/a.html"] != "<p>Simit</p>" || !strings.Contains(has["mine.md"], "“Amounts without cents.” (30 December 2026, everywhere)") || !strings.Contains(has["mine.json"], `"text": "The page"`) {
		t.Errorf("it has %q", has)
	}
}

// Somebody else became the first person (docs/adr/0029): what was the first one's goes along with them.
func TestItGoesAlongWhenTheFirstPersonChanges(t *testing.T) {
	state := t.TempDir()
	f, keys := aRing()
	o := Open(state, []Secrets{keys})
	must[Thing](t)(o.Note("", Thing{Text: "Mine.", At: time.Now()}))
	if err := o.Keep("", Thing{ID: "k", Text: "The page", Files: []File{{Name: "a.md"}}}, [][]byte{[]byte("simit")}); err != nil {
		t.Fatal(err)
	}
	o.finds(t, Who{}, "simit")
	if err := o.Settles([]string{""}, func(id string, _ time.Time) string { return cmp.Or(id, "ada") }); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if first, ada := must[[]Thing](t)(o.All("")), must[[]Thing](t)(o.All("ada")); len(first) != 0 || len(ada) != 2 {
			t.Errorf("the first person has %v, and she %v", first, ada)
		}
		if a, b := o.finds(t, Who{}, "simit"), o.finds(t, Who{Person: "ada"}, "simit"); len(a) != 0 || len(b) != 1 {
			t.Errorf("the first person finds %v, and she %v", a, b)
		}
		o = Open(state, []Secrets{keys})
	}
	if len(f.is) != 1 {
		t.Errorf("there are %d secrets", len(f.is))
	}
}

func TestWhereTheSecretLies(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	ends, now := false, keychain.Elsewhere{}
	places := func(state, mounted string) (all []Place) {
		for _, s := range with(Places(state, mounted, func(string) bool { return ends }), now) {
			all = append(all, s.Place())
		}
		return all
	}
	if is := places(filepath.Join(home, ".local/state/agenity"), ""); !slices.Equal(is, []Place{Folder, Beside}) {
		t.Errorf("on a computer: %v", is)
	}
	ends = true
	if is := places(filepath.Join(home, ".local/state/agenity"), ""); !slices.Equal(is, []Place{Beside, Folder}) {
		t.Errorf("in a container whose home is gone with it: %v", is)
	}
	ends = false
	if is := places(home, ""); !slices.Equal(is, []Place{Beside}) { // the only disk of a Pod is the state
		t.Errorf("when the settings lie in the state: %v", is)
	}
	if err := os.Symlink(home, home+"-link"); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(home + "-link")
	if is := places(home+"-link", "/run/secret"); !slices.Equal(is, []Place{Mounted, Beside}) {
		t.Errorf("with a file and by a link: %v", is)
	}
	f, _ := aRing()
	now = keychain.Elsewhere{Chosen: keychain.Place{ID: "moor", Name: "Moor", Store: f}, Others: []keychain.Place{{ID: "hills", Name: "Hills", Store: f}}}
	if is := places(home, "/run/secret"); !slices.Equal(is, []Place{Mounted, "moor", Beside, "hills"}) {
		t.Errorf("with a store that was chosen, and one that is only connected: %v", is)
	}
}

// Somebody chooses a store on the page, then another one, and then this computer again. The key goes along each time, and what was noted
// opens. While the store is switched off nothing opens, nothing is lost, and it opens when it is there again.
func TestAKeyGoesWhereSomebodyChooses(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	moor, hills := &fakeRing{is: map[string]string{}}, &fakeRing{is: map[string]string{}}
	atMoor, atHills, now := keychain.Place{ID: "moor", Name: "Moor", Store: moor}, keychain.Place{ID: "hills", Name: "Hills", Store: hills}, keychain.Elsewhere{}
	state := t.TempDir()
	fixed := Places(state, "", func(string) bool { return false })
	stores := func() keychain.Elsewhere { return now }
	o := Open(state, fixed).Stores(stores)
	must[Thing](t)(o.Note("", Thing{Text: "No cents.", At: time.Now()}))
	lies := func(what string, want Place, inMoor, inHills int) {
		t.Helper()
		for range 2 { // and after a start
			if is := must[[]Thing](t)(o.All("")); len(is) != 1 || is[0].Text != "No cents." {
				t.Errorf("%s: she has %v", what, is)
			}
			if place := must[Place](t)(o.State("")); place != want || len(moor.is) != inMoor || len(hills.is) != inHills {
				t.Errorf("%s: the key lies in %s, Moor has %d and Hills %d", what, place, len(moor.is), len(hills.is))
			}
			o = Open(state, fixed).Stores(stores)
		}
	}
	lies("before", Folder, 0, 0)
	now = keychain.Elsewhere{Chosen: atMoor}
	o.Chosen()
	lies("Moor was chosen", "moor", 1, 0)
	now = keychain.Elsewhere{Chosen: atHills, Others: []keychain.Place{atMoor}}
	o.Chosen()
	lies("Hills was chosen", "hills", 0, 1)

	now = keychain.Elsewhere{Why: errors.New("Hills is switched off"), Others: []keychain.Place{atMoor}}
	o.Chosen()
	if closed := (*Closed)(nil); !errors.As(second(o.All("")), &closed) || closed.Place != "hills" || len(hills.is) != 1 || !o.Lost("").IsZero() {
		t.Errorf("while it is switched off: %v, and Hills has %d", closed, len(hills.is))
	}
	none := func(what string) {
		t.Helper()
		err := second(o.Note("ben", Thing{Text: "Tea.", At: time.Now()}))
		if place, _ := o.State("ben"); !errors.As(err, new(keychain.NotKept)) || place != "" {
			t.Errorf("%s: his first key lies in %q, %v", what, place, err)
		}
	}
	none("Hills is switched off")
	hills.broken = errors.New("it does not answer")
	now = keychain.Elsewhere{Others: []keychain.Place{atHills}}
	if closed := (*Closed)(nil); !errors.As(second(o.All("")), &closed) || len(hills.is) != 1 {
		t.Errorf("while it does not answer: %v, and it has %d", closed, len(hills.is))
	}
	hills.broken = nil
	lies("this computer was chosen again", Folder, 0, 0)

	// The next one does not answer: the key stays where it is, and is gone nowhere.
	moor.broken = errors.New("it does not answer")
	now = keychain.Elsewhere{Chosen: atMoor}
	o.Chosen()
	lies("Moor does not answer", Folder, 0, 0)
	none("Moor does not answer")
	moor.broken = nil
	must[Thing](t)(o.Note("ben", Thing{Text: "Tea.", At: time.Now()}))
	if place := must[Place](t)(o.State("ben")); place != "moor" {
		t.Errorf("when it answers again his key lies in %s", place)
	}
}

// A version before put the key into the home of a container. While it is still there it moves beside the state. Once
// it is gone the old things cannot be opened again, so the person can note anew, reads when that was, and nothing is deleted.
func TestAKeyThatWentWithTheContainer(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	before := func(state string) *Own { return Open(state, Places(state, "", func(string) bool { return false })) }
	now := func(state string) *Own { return Open(state, Places(state, "", func(string) bool { return true })) }
	say := func(o *Own, text string) {
		t.Helper()
		must[Thing](t)(o.Note("", Thing{Text: text, At: time.Now()}))
	}
	texts := func(o *Own) (all []string) {
		t.Helper()
		for _, x := range must[[]Thing](t)(o.All("")) {
			all = append(all, x.Text)
		}
		return all
	}

	// The program starts anew in the same container: the key is there, and moves.
	state := t.TempDir()
	say(before(state), "No cents.")
	o := now(state)
	if is := texts(o); !slices.Equal(is, []string{"No cents."}) {
		t.Fatalf("with the key still there: %v", is)
	}
	if err := os.RemoveAll(filepath.Join(home, ".config")); err != nil { // a new container
		t.Fatal(err)
	}
	o = now(state)
	if is := texts(o); !slices.Equal(is, []string{"No cents."}) || !o.Lost("").IsZero() {
		t.Fatalf("after a new container: %v, lost %v", is, o.Lost(""))
	}

	// The container was gone before this version came.
	state = t.TempDir()
	say(before(state), "No cents.")
	was := files(t, state)
	if err := os.RemoveAll(filepath.Join(home, ".config")); err != nil {
		t.Fatal(err)
	}
	o = now(state)
	if is := texts(o); len(is) != 0 {
		t.Fatalf("without its key: %v", is)
	}
	if at := o.Lost(""); time.Since(at) > time.Minute || !o.Lost("somebody else").IsZero() {
		t.Errorf("lost at %v", at)
	}
	have := map[string]bool{}
	for _, b := range files(t, state) {
		have[string(b)] = true
	}
	for path, b := range was {
		if !have[string(b)] {
			t.Errorf("%s is gone", path)
		}
	}
	say(o, "Prices with tax.")
	for range 2 { // and it holds at each new container
		if is := texts(now(state)); !slices.Equal(is, []string{"Prices with tax."}) {
			t.Fatalf("what is noted from now on: %v", is)
		}
	}
	if _, err := now(state).ForgetAll(""); err != nil {
		t.Fatal(err)
	}
	if left := must[[]os.DirEntry](t)(os.ReadDir(filepath.Join(state, "own"))); len(left) != 0 {
		t.Errorf("after forgetting all: %v", left)
	}
}

// Hundreds of sentences, or as many as AGENITY_OWN_SIZE says: the first question opens and reads all, the others are quick.
func TestThousandsOfThings(t *testing.T) {
	_, keys := aRing()
	state := t.TempDir()
	o := Open(state, []Secrets{keys})
	v := must[*vault](t)(o.made(""))
	size, _ := strconv.Atoi(cmp.Or(os.Getenv("AGENITY_OWN_SIZE"), "300"))
	for i := range size {
		is := Thing{ID: fmt.Sprintf("t%04d", i), Kind: Said, Text: fmt.Sprintf("For customer c%d I want the bread of oven o%d and nothing else.", i, i%50), At: time.Now(), Noted: time.Now()}
		if err := o.put(v, is, nil); err != nil {
			t.Fatal(err)
		}
	}
	o = Open(state, []Secrets{keys})
	at := time.Now()
	must[[]Thing](t)(o.All(""))
	opened := time.Since(at)
	at = time.Now()
	o.finds(t, Who{}, "bread for customer c7")
	first := time.Since(at)
	var all []time.Duration
	for i := range 200 {
		at = time.Now()
		if is := o.finds(t, Who{Agent: true, In: shop}, fmt.Sprintf("which bread for customer c%d", i)); len(is) == 0 || is[0] != fmt.Sprintf("t%04d", i) {
			t.Fatalf("number %d finds %v", i, is)
		}
		all = append(all, time.Since(at))
	}
	slices.Sort(all)
	t.Logf("%d things: opened in %s, first question %s, then %s in the middle and %s at the 95th of 100", size, opened.Round(time.Millisecond), first.Round(time.Millisecond), all[100].Round(time.Microsecond), all[190].Round(time.Microsecond))
	if all[190] > 300*time.Millisecond {
		t.Error("that is too slow")
	}
}

// Somebody else becomes the first person (docs/adr/0029, 4): what the one before has said goes with them, what the new one had
// under another ID comes, and what they say then stays, however often Agenity starts again.
func TestWhatIsMineComesAlong(t *testing.T) {
	state := t.TempDir()
	_, keys := aRing()
	o := Open(state, []Secrets{keys})
	notes := func(person, text string) {
		t.Helper()
		if _, err := o.Note(person, Thing{Text: text, At: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	notes("", "One of Ada.")
	if err := o.Keep("", Thing{ID: "0190-a", Text: "Kept by Ada.", At: time.Now(), Files: []File{{Name: "a.md"}}}, [][]byte{[]byte("# Simit")}); err != nil {
		t.Fatal(err)
	}
	notes("p-2", "One of Eve.")
	off := func(person string) (then time.Time) {
		t.Helper()
		err := o.OffRecord(person, true)
		time.Sleep(time.Millisecond)
		then = time.Now()
		time.Sleep(time.Millisecond)
		if err := errors.Join(err, o.OffRecord(person, false)); err != nil {
			t.Fatal(err)
		}
		return then
	}
	then, eves := off(""), off("p-2")
	// Ada was the first one until now, and is p-1 from here on. Eve is the first one, and was p-2.
	time.Sleep(time.Millisecond)
	now := time.Now()
	whoIs := func(id string, at time.Time) string {
		switch {
		case id == "p-2" || id == "" && !at.Before(now):
			return ""
		case id == "":
			return "p-1"
		}
		return id
	}
	texts := func(o *Own, person string) string {
		t.Helper()
		all, err := o.All(person)
		if err != nil {
			t.Fatal(err)
		}
		var is []string
		for _, one := range all {
			is = append(is, one.Text)
		}
		slices.Sort(is)
		return strings.Join(is, " ")
	}
	for start := range 3 {
		if err := o.Settles([]string{"", "p-1", "p-2"}, whoIs); err != nil {
			t.Fatal(err)
		}
		if start == 0 {
			notes("", "Another one of Eve.")
		}
		for _, o := range []*Own{o, Open(state, []Secrets{keys})} { // as it is open, and as it lies there
			if ada, eve, gone := texts(o, "p-1"), texts(o, ""), texts(o, "p-2"); ada != "Kept by Ada. One of Ada." || eve != "Another one of Eve. One of Eve." || gone != "" {
				t.Errorf("start %d: Ada has %q, Eve %q, and under the old ID lies %q", start, ada, eve, gone)
			}
			if _, content, err := o.File("p-1", "0190-a", 0); string(content) != "# Simit" || err != nil {
				t.Errorf("start %d: the file of Ada is %q, %v", start, content, err)
			}
			for person, want := range map[string][2]bool{"p-1": {true, false}, "": {false, true}} {
				ofAda, _ := o.Off(person, then)
				ofEve, _ := o.Off(person, eves)
				if is := [2]bool{ofAda, ofEve}; is != want {
					t.Errorf("start %d: off the record for %q: what Ada said and what Eve said %v, want %v", start, person, is, want)
				}
			}
		}
	}
	if _, err := os.Stat(filepath.Join(state, "own", folderOf("p-2"))); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the old place of Eve is still there: %v", err)
	}
	// What somebody finds is theirs then too.
	if found, err := o.Search(t.Context(), Who{Person: ""}, memory.Question{Words: "Ada simit"}); err != nil || len(found.Results) > 0 {
		t.Errorf("Eve finds something of Ada: %+v, %v", found, err)
	}
	// And once more: Bob is the first one now, and Eve is p-2 again, with all that came to the first place while it was hers.
	time.Sleep(time.Millisecond)
	bobs := time.Now()
	if err := o.Settles([]string{"", "p-1", "p-2"}, func(id string, at time.Time) string {
		if id != "" || !at.Before(bobs) {
			return id
		}
		if at.Before(now) {
			return "p-1"
		}
		return "p-2"
	}); err != nil {
		t.Fatal(err)
	}
	if ada, eve, bob := texts(o, "p-1"), texts(o, "p-2"), texts(o, ""); ada != "Kept by Ada. One of Ada." || eve != "Another one of Eve. One of Eve." || bob != "" {
		t.Errorf("Ada has %q, Eve %q, and Bob %q", ada, eve, bob)
	}
	if hers, _ := o.Off("p-2", eves); !hers {
		t.Error("what Eve said off the record is not any more")
	}
}
