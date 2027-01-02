// Package own is what Agenity knows about a person, and what they have kept for themselves
// (docs/adr/0042). It is theirs alone: encrypted under a key of their own, in no database and in no Git,
// found by an index that is only in memory, and gone when they say so.
//
// Whoever calls says for which person. An ID comes from who signed in, or from who ordered the work of an
// agent, and never from what a request or an agent names. "" is the first person (docs/adr/0029).
package own

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/keychain"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/pdf"
)

// Kind is what a thing is.
type Kind string

const (
	Said Kind = "said" // a sentence of the person that holds longer than the moment
	Kept Kind = "kept" // something that an agent has shown, and that they kept for themselves
)

// Thing is one of what a person has here.
type Thing struct {
	ID      string    `json:"id"`
	Kind    Kind      `json:"kind"`
	Text    string    `json:"text"`              // their words, or what the agent said about what it has shown
	Project string    `json:"project,omitempty"` // the address of its repository. Of a sentence: where it holds, "" is everywhere
	Team    string    `json:"team,omitempty"`    // what that project is called here
	Ticket  int       `json:"ticket,omitempty"`
	Message string    `json:"message,omitempty"` // the ID of the one in which it was said or shown
	By      string    `json:"by,omitempty"`      // the lasting ID of the agent to whom it was said, or who has shown it
	From    string    `json:"from,omitempty"`    // what that agent was called then
	At      time.Time `json:"at"`                // when it was said or shown
	Noted   time.Time `json:"noted"`
	Changed time.Time `json:"changed,omitzero"` // by the person, on the page
	Here    time.Time `json:"here,omitzero"`    // when it came under the ID that its person has now, see Settles
	Files   []File    `json:"files,omitempty"`
	Only    string    `json:"only,omitempty"` // who finds it, when it is not as usual: Nobody, Me

	// Artifact is what the library of artifacts knows about something that an agent has made (docs/adr/0068). Nothing here reads it.
	Artifact json.RawMessage `json:"artifact,omitempty"`

	number string // of its file
}

// Nobody finds a draft: it is in no search, and opens on its own page alone. Me is for something that the person finds and no agent of theirs.
const (
	Nobody = "nobody"
	Me     = "me"
)

// File is one that was kept, under its name with its folders.
type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Old  bool   `json:"old,omitempty"` // of an earlier version: no search finds it
}

// Own is what all persons of this Agenity have.
type Own struct {
	// PDF says who reads the PDF files of a project, see memory.PDFs. It is set before anybody keeps something.
	PDF func(team string) (pdf.Reader, error)

	dir    string
	fixed  []Secrets
	stores keychain.All

	mu   sync.Mutex
	open map[string]*vault
	find *index

	changes atomic.Uint64
}

// Changes is another number whenever something was noted, changed or forgotten.
func (o *Own) Changes() uint64 { return o.changes.Load() + 1 }

// Open is for the state folder of an Agenity. It opens nothing of anybody yet.
func Open(state string, places []Secrets) *Own {
	return &Own{dir: filepath.Join(state, "own"), fixed: places, open: map[string]*vault{}, find: &index{}}
}

// Stores lets the stores of connectors keep the secrets too. It is called before anything is opened.
func (o *Own) Stores(all keychain.All) *Own { o.stores = all; return o }

// places are all of them now, the best first.
func (o *Own) places() []Secrets { return with(o.fixed, o.stores.Now()) }

// Chosen is called when somebody has chosen another store. Each key goes there as soon as somebody needs it.
func (o *Own) Chosen() {
	o.mu.Lock()
	defer o.mu.Unlock()
	clear(o.open)
}

// ErrNotThere is for a thing that is not there, in the same words also when somebody else has it.
var ErrNotThere = errors.New("there is nothing of this number")

// ErrTakenBack is for a sentence that the person took back. It is not noted again from the same words.
var ErrTakenBack = errors.New("the person has taken this back")

func folderOf(person string) string {
	if person == "" {
		return "first"
	}
	sum := sha256.Sum256([]byte(person)) // an ID may be anything, and leads nowhere
	return hex.EncodeToString(sum[:12])
}

// of is the open vault of a person, nil when they have nothing here yet.
func (o *Own) of(person string) (*vault, error) {
	if v := o.open[person]; v != nil {
		return v, nil
	}
	v, err := openVault(filepath.Join(o.dir, folderOf(person)), person, o.places())
	if v != nil {
		o.open[person] = v
	}
	return v, err
}

// made is the vault of a person, made when there is none.
func (o *Own) made(person string) (*vault, error) {
	v, err := o.of(person)
	if v != nil || err != nil {
		return v, err
	}
	if v, err = newVault(filepath.Join(o.dir, folderOf(person)), person, o.places()); err != nil {
		return nil, err
	}
	o.open[person] = v
	return v, nil
}

// State says where the key of a person lies, "" when they have none yet, and why it does not open.
func (o *Own) State(person string) (Place, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if v == nil {
		return "", err
	}
	return v.place, nil
}

// All are the things of a person, the newest first.
func (o *Own) All(person string) ([]Thing, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if v == nil {
		return nil, err
	}
	return v.all(), nil
}

func (v *vault) all() []Thing {
	all := make([]Thing, 0, len(v.things))
	for _, t := range v.things {
		all = append(all, t)
	}
	slices.SortFunc(all, func(a, b Thing) int { return cmp.Or(b.Noted.Compare(a.Noted), strings.Compare(a.ID, b.ID)) })
	return all
}

// Note writes a sentence of the person down, or finds it there: the same words for the same project are
// one thing.
func (o *Own) Note(person string, t Thing) (Thing, error) {
	t.Kind, t.Text, t.Files = Said, strings.TrimSpace(t.Text), nil
	if t.Text == "" {
		return Thing{}, errors.New("there are no words")
	}
	if credential.Said(t.Text) {
		return Thing{}, ErrSecret
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.made(person)
	if err != nil {
		return Thing{}, err
	}
	if v.gone[v.sum(t.Text)] && t.By != "" { // the person themselves may write it again
		return Thing{}, ErrTakenBack
	}
	for _, is := range v.things {
		if is.Kind == Said && sameWords(is.Text, t.Text) && (is.Project == "" || is.Project == t.Project) {
			return is, nil
		}
	}
	t.ID, t.Noted = hex.EncodeToString(random(12)), time.Now().UTC()
	return t, o.put(v, t, nil)
}

// Keep puts something into what the person has kept, with its files. A second time it changes nothing.
func (o *Own) Keep(person string, t Thing, files [][]byte) error {
	if credential.Written(t.Text) {
		return ErrSecret
	}
	var by memory.PDFs
	if o.PDF != nil {
		by = func() (pdf.Reader, error) { return o.PDF(t.Team) }
	}
	for i, f := range t.Files {
		if i < len(files) && memory.HasSecret(context.Background(), by, f.Name, files[i]) {
			return ErrSecret
		}
	}
	return o.keeps(person, t, files)
}

// Holds keeps something that changes later, in place of the one with this number when there is one. What gives a secret away is
// taken out before by who calls this, and what it was made of can still speak of passwords.
func (o *Own) Holds(person string, t Thing, files [][]byte) error {
	if t.ID == "" || len(files) != len(t.Files) {
		return errors.New("a thing that is kept has a number, and each file its content")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.made(person)
	if err != nil {
		return err
	}
	t.Kind, t.Noted, t.number = Kept, time.Now().UTC(), ""
	for i := range files {
		t.Files[i].Size = int64(len(files[i]))
	}
	was, there := v.things[t.ID]
	if err := o.put(v, t, files); err != nil || !there {
		return err
	}
	return v.removes(was) // only now: whatever ends between the two leaves one of them, see load
}

// Rewrites gives one file of something that is kept another content, whole or not at all.
func (o *Own) Rewrites(person, id string, n int, content []byte) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if err != nil {
		return err
	}
	if v == nil || n < 0 || n >= len(v.things[id].Files) {
		return ErrNotThere
	}
	return v.write(v.things[id].number+"."+strconv.Itoa(n), content)
}

func (o *Own) keeps(person string, t Thing, files [][]byte) error {
	if t.ID == "" || len(files) != len(t.Files) {
		return errors.New("a thing that is kept has a number, and each file its content")
	}
	t.Kind = Kept
	if t.Noted.IsZero() {
		t.Noted = time.Now().UTC()
	}
	for i := range files {
		t.Files[i].Size = int64(len(files[i]))
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.made(person)
	if err != nil {
		return err
	}
	if _, there := v.things[t.ID]; there {
		return nil
	}
	return o.put(v, t, files)
}

// Adds changes something that is kept, and lays more files to it, behind those that it has. When it is not there yet, how gets
// an empty one. how says no when nothing is to be written.
func (o *Own) Adds(person, id string, files []File, contents [][]byte, how func(t *Thing) bool) error {
	if id == "" || len(files) != len(contents) {
		return errors.New("a thing that is kept has a number, and each file its content")
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.made(person)
	if err != nil {
		return err
	}
	t, there := v.things[id]
	if !there {
		t = Thing{ID: id, Kind: Kept, Noted: time.Now().UTC()}
	}
	if t.Kind != Kept || !there && len(files) == 0 {
		return ErrNotThere
	}
	t.Files = slices.Clone(t.Files)
	if !how(&t) {
		return nil
	}
	for i, f := range files {
		t.Files = append(t.Files, File{Name: f.Name, Size: int64(len(contents[i]))})
	}
	return o.put(v, t, contents)
}

// Change gives a sentence other words, or another project in which it holds.
func (o *Own) Change(person, id string, text, project, team *string) (Thing, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if err != nil {
		return Thing{}, err
	}
	var t Thing
	if v != nil {
		t = v.things[id]
	}
	if t.Kind != Said {
		return Thing{}, ErrNotThere
	}
	if text != nil {
		if t.Text = strings.TrimSpace(*text); t.Text == "" {
			return Thing{}, errors.New("there are no words")
		}
		if credential.Said(t.Text) {
			return Thing{}, ErrSecret
		}
	}
	if project != nil && team != nil {
		t.Project, t.Team = *project, *team
	}
	t.Changed = time.Now().UTC()
	return t, o.put(v, t, nil)
}

// put writes the files first, which are the last ones of t: a thing that is there has all of them.
func (o *Own) put(v *vault, t Thing, files [][]byte) error {
	if t.number == "" {
		t.number = hex.EncodeToString(random(12))
	}
	first := len(t.Files) - len(files)
	for i, f := range files {
		if err := v.write(t.number+"."+strconv.Itoa(first+i), f); err != nil {
			if _, there := v.things[t.ID]; !there {
				v.removes(t)
			}
			return err
		}
	}
	text, err := json.Marshal(t)
	if err == nil {
		err = v.write(t.number, text)
	}
	if err != nil {
		if _, there := v.things[t.ID]; !there {
			v.removes(t)
		}
		return err
	}
	v.things[t.ID] = t
	o.changes.Add(1)
	return o.find.puts(v, t)
}

// File is one that was kept.
func (o *Own) File(person, id string, n int) (name string, content []byte, err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if err != nil {
		return "", nil, err
	}
	if v == nil || n < 0 || n >= len(v.things[id].Files) {
		return "", nil, ErrNotThere
	}
	t := v.things[id]
	content, err = v.read(t.number + "." + strconv.Itoa(n))
	return t.Files[n].Name, content, err
}

// Receipt says what became of something that was forgotten. What it names has words on the page.
type Receipt struct {
	Things int      `json:"things"`
	Files  int      `json:"files"`
	Stays  []string `json:"stays"` // where it can still be, see the constants
	Of     []Thing  `json:"-"`
}

const (
	InConversation = "conversation" // the message in which it was said
	AtMaker        = "maker"        // of a model that has read it
	InCopies       = "copies"       // of the state folder, and they can be opened with the secret
	InSealedCopies = "sealed"       // of the state folder, and nobody can open them any more
)

func (v *vault) removes(t Thing) (err error) {
	for i := range t.Files {
		err = errors.Join(err, gone(os.Remove(filepath.Join(v.dir, t.number+"."+strconv.Itoa(i)))))
	}
	return errors.Join(err, gone(os.Remove(filepath.Join(v.dir, t.number))), syncs(v.dir))
}

func gone(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// Forget takes one thing away: its files, and the index.
func (o *Own) Forget(person, id string) (*Receipt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	v, err := o.of(person)
	if err != nil {
		return nil, err
	}
	if v == nil || v.things[id].ID == "" {
		return nil, ErrNotThere
	}
	t := v.things[id]
	if t.Kind == Said && t.Message != "" {
		v.gone[v.sum(t.Text)] = true
		if err := v.writeGone(); err != nil {
			return nil, err
		}
	}
	if err := v.removes(t); err != nil {
		return nil, err
	}
	delete(v.things, id)
	o.changes.Add(1)
	r := &Receipt{Things: 1, Files: len(t.Files), Of: []Thing{t}, Stays: []string{}}
	if t.Message != "" {
		r.Stays = append(r.Stays, InConversation)
	}
	r.Stays = append(r.Stays, AtMaker, InCopies)
	return r, o.find.removes(v, t)
}

// ForgetAll takes everything of a person away. The key goes first: from then on no copy opens.
func (o *Own) ForgetAll(person string) (*Receipt, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	dir := filepath.Join(o.dir, folderOf(person))
	v, err := o.of(person)
	lost := o.asides(person)
	if v == nil && err == nil && len(lost) == 0 {
		return nil, ErrNotThere
	}
	r := &Receipt{Stays: []string{InConversation, AtMaker}}
	if v != nil {
		for _, t := range v.things {
			r.Things, r.Files, r.Of = r.Things+1, r.Files+len(t.Files), append(r.Of, t)
		}
	} // else it does not open, and can be thrown away all the same
	copies := InSealedCopies
	var l lock
	if text, err := os.ReadFile(filepath.Join(dir, lockFile)); err != nil || json.Unmarshal(text, &l) != nil {
		copies = InCopies
	}
	places := o.places()
	i := slices.IndexFunc(places, func(s Secrets) bool { return s.Place() == l.Place })
	if i < 0 || l.Place == Beside || places[i].Destroy(l.Name) != nil {
		copies = InCopies // the secret is for all, lies in the same copies, or could not be destroyed
	}
	if i >= 0 && l.Place == Beside {
		_ = places[i].Destroy(l.Name)
	}
	r.Stays = append(r.Stays, copies)
	delete(o.open, person)
	o.changes.Add(1)
	err = errors.Join(gone(os.Remove(filepath.Join(dir, lockFile))), os.RemoveAll(dir), o.find.drops(person))
	for _, l := range lost {
		err = errors.Join(err, os.RemoveAll(l))
	}
	if err == nil && v != nil && v.isOff() { // who speaks off the record goes on doing so
		if v, err = o.made(person); err == nil {
			v.off = []span{{Begin: time.Now().UTC()}}
			err = v.writeOff()
		}
	}
	return r, err
}

// sum is of the words of a sentence. Nobody can go from it to the words without the key.
func (v *vault) sum(text string) string {
	h := hmac.New(sha256.New, v.raw)
	h.Write([]byte(words(text)))
	return hex.EncodeToString(h.Sum(nil)[:16])
}

func (v *vault) writeGone() error {
	all := make([]string, 0, len(v.gone))
	for sum := range v.gone {
		all = append(all, sum)
	}
	slices.Sort(all)
	return v.write(goneFile, []byte(strings.Join(all, "\n")))
}

var apart = regexp.MustCompile(`[^\pL\pN]+`)

// words is a text without what makes no difference: capital letters, signs and spaces.
func words(text string) string {
	return strings.TrimSpace(apart.ReplaceAllString(strings.Map(unicode.ToLower, text), " "))
}

func sameWords(a, b string) bool { return words(a) == words(b) && slices.Equal(Signs(a), Signs(b)) }

// Settles puts each thing under the ID that its person has now: somebody else can have become the first person
// (docs/adr/0029, 4). ids are all under which something can lie, and whoIs says whom one of them meant at a time.
// Twice is as good as once, so a start that breaks off leaves nothing half.
func (o *Own) Settles(ids []string, whoIs func(id string, at time.Time) string) (err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	for _, id := range ids {
		if no := o.settles(id, whoIs); no != nil { // the others go on
			err = errors.Join(err, no)
		}
	}
	return err
}

func (o *Own) settles(id string, whoIs func(id string, at time.Time) string) error {
	was, err := o.of(id)
	if was == nil {
		return err
	}
	goes := map[string][]Thing{}
	for _, t := range was.all() {
		if to := whoIs(id, later(t.Noted, t.Here)); to != id {
			goes[to] = append(goes[to], t)
		}
	}
	for _, s := range was.off {
		if to := whoIs(id, later(s.Begin, s.Here)); to != id && goes[to] == nil {
			goes[to] = []Thing{}
		}
	}
	for _, r := range was.not {
		if to := whoIs(id, later(r.At, r.Here)); to != id && goes[to] == nil {
			goes[to] = []Thing{}
		}
	}
	for to, things := range goes {
		if err := o.gives(was, to, things, func(at, here time.Time) bool { return whoIs(id, later(at, here)) == to }); err != nil {
			return err
		}
	}
	if len(goes) == 0 || len(was.things) > 0 || len(was.off) > 0 || len(was.not) > 0 {
		return nil
	}
	return o.ends(was)
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// gives moves these things of a person, and what is of a time for which hers says so, to another one. They are written
// anew, because each is bound to whose it is.
func (o *Own) gives(was *vault, to string, things []Thing, hers func(at, here time.Time) bool) error {
	is, err := o.made(to)
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	for _, t := range things {
		files := make([][]byte, len(t.Files))
		for i := range files {
			if files[i], err = was.read(t.number + "." + strconv.Itoa(i)); err != nil {
				return err
			}
		}
		old := t
		t.number, t.Here = "", now
		if _, there := is.things[t.ID]; !there {
			if err := o.put(is, t, files); err != nil {
				return err
			}
		}
		if err := errors.Join(was.removes(old), o.find.removes(was, old)); err != nil {
			return err
		}
		delete(was.things, t.ID)
	}
	off := func(s span) bool { return hers(s.Begin, s.Here) }
	if slices.ContainsFunc(was.off, off) {
		for _, s := range was.off {
			if off(s) {
				s.Here = now
				is.off = append(is.off, s)
			}
		}
		slices.SortFunc(is.off, func(a, b span) int { return a.Begin.Compare(b.Begin) })
		if err := is.writeOff(); err != nil {
			return err
		}
		was.off = slices.DeleteFunc(slices.Clone(was.off), off)
		if err := was.writeOff(); err != nil {
			return err
		}
	}
	not := func(r refusal) bool { return hers(r.At, r.Here) }
	if slices.ContainsFunc(was.not, not) {
		for _, r := range was.not {
			if not(r) {
				r.Here = now
				is.not = append(is.not, r)
			}
		}
		if err := is.writeNot(); err != nil {
			return err
		}
		was.not = slices.DeleteFunc(slices.Clone(was.not), not)
		if err := was.writeNot(); err != nil {
			return err
		}
	}
	o.changes.Add(1)
	return nil
}

// ends destroys the place of a person of which nothing is left, with its key.
func (o *Own) ends(was *vault) error {
	delete(o.open, was.person)
	o.changes.Add(1)
	places := o.places()
	if i := slices.IndexFunc(places, func(s Secrets) bool { return s.Place() == was.place }); i >= 0 {
		var l lock
		if text, err := os.ReadFile(filepath.Join(was.dir, lockFile)); err == nil && json.Unmarshal(text, &l) == nil {
			_ = places[i].Destroy(l.Name)
		}
	}
	return errors.Join(os.RemoveAll(was.dir), o.find.drops(was.person))
}

func (t Thing) String() string { return fmt.Sprintf("%s %s", t.Kind, t.ID) } // never its words, in no log
