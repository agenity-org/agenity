// Package buildings keeps the clusters somewhere else that call this Agenity: who they are, whether
// their line stands, and the way to each. Nothing here opens a connection to one of them, and nothing
// of them is kept but a name and the public half of a key.
// See docs/adr/0045-a-cluster-of-your-own-calls-its-agenity.md.
package buildings

import (
	"cmp"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/line"
	"github.com/agenity-org/agenity/internal/places"
)

const (
	// Lasts is how long the command that connects a cluster can be used.
	Lasts = time.Hour
	file  = "buildings.json"
	// most is how many lines of Pods one of them may pass on at once.
	most = 1024
)

// The doors of Agenity for the Pods there. Theirs is what the program beside them passes on.
const (
	ForAgents = line.Beside + "line"
	ForBoxes  = line.Beside + "box"
)

// name is what a person may call one: it stands in sentences, and in a command.
var name = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} ._-]{0,39}$`)

// Building is one cluster.
type Building struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
	Key   string    `json:"key,omitempty"` // the fingerprint of its key, "" until it has called
	// Seen is when its line stood last. Watch writes it down.
	Seen time.Time `json:"seen,omitzero"`
}

// Shown is one as a person sees it.
type Shown struct {
	ID    string    `json:"id"`
	Name  string    `json:"name"`
	State string    `json:"state"` // Here, Silent, Expected or Late
	Since time.Time `json:"since"` // of the state; of Expected it is when the command ends to count
	// Awaited: a command counts for it, and nobody has come with it yet. What is there works on until then.
	Awaited bool `json:"awaited,omitempty"`
	// Version of the program there, once it has said it.
	Version string `json:"version,omitempty"`
	// Refused is why somebody who came as this one was not let in, the last time.
	Refused string `json:"refused,omitempty"`
}

// The states of a cluster.
const (
	Here     = "here"     // its line stands
	Silent   = "silent"   // it was here, and has no line now
	Expected = "expected" // its command counts, and nobody has used it
	Late     = "late"     // it never called, and its command counts no more
)

// Buildings are all of them.
type Buildings struct {
	path string
	host *line.Host
	say  func(string)

	mu      sync.Mutex
	all     []*Building
	until   map[string]time.Time // by the ID, while a command counts
	refused map[string]string
	version map[string]version
	at      map[string]*places.Kubernetes
	doors   map[string]func(net.Conn)
}

// Open reads which clusters are known. key is by what they know this Agenity again. A list that cannot
// be read is an error: with an empty one they would all be turned away, and could not come back.
func Open(dir string, key ed25519.PrivateKey, say func(string)) (*Buildings, error) {
	host, err := line.NewHost(key)
	if err != nil {
		return nil, err
	}
	b := &Buildings{path: filepath.Join(dir, file), host: host, say: say, until: map[string]time.Time{}, refused: map[string]string{}, version: map[string]version{},
		at: map[string]*places.Kubernetes{}, doors: map[string]func(net.Conn){}}
	text, err := os.ReadFile(b.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return nil, err
	default:
		if err := json.Unmarshal(text, &b.all); err != nil {
			return nil, fmt.Errorf("%s cannot be read: %w", b.path, err)
		}
	}
	host.Most = most
	host.Carried = func(_, door string) func(net.Conn) {
		b.mu.Lock()
		defer b.mu.Unlock()
		return b.doors[door]
	}
	host.OnKey = b.came
	host.OnRefused = func(id, why string) {
		b.mu.Lock()
		defer b.mu.Unlock()
		if b.findLocked(id) != nil { // else anybody could fill this with names
			b.refused[id] = why
		}
	}
	return b, nil
}

// LetIn lets those in that have called before. Until then nobody is known at the Host, so whoever
// wants to hear who may come (line.Host.OnGuest) says so first.
func (b *Buildings) LetIn() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, one := range b.all {
		if one.Key != "" {
			b.host.Admit(one.ID, one.Key)
		}
	}
}

// Host is where they call.
func (b *Buildings) Host() *line.Host { return b.host }

// Takes says who takes the lines of Pods at one of the doors (ForAgents, ForBoxes).
func (b *Buildings) Takes(door string, who func(net.Conn)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.doors[strings.TrimPrefix(door, line.Beside)] = who
}

func (b *Buildings) findLocked(id string) *Building {
	for _, one := range b.all {
		if one.ID == id {
			return one
		}
	}
	return nil
}

func (b *Buildings) saveLocked() error {
	text, err := json.MarshalIndent(b.all, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(b.path+".tmp", text, 0o600); err != nil {
		return err
	}
	return os.Rename(b.path+".tmp", b.path)
}

// Wrong is what is wrong with a wish of a person, in words for them.
type Wrong struct{ Why string }

func (w *Wrong) Error() string { return w.Why }

// ErrUnknown says that there is no such cluster.
var ErrUnknown = errors.New("there is no such cluster (any more)")

// Add expects a new cluster under that name. The door is for one use within Lasts, and nobody can read
// it again: it is written down nowhere. to is the address of this Agenity.
func (b *Buildings) Add(called, to string) (Building, line.Door, error) {
	called = strings.TrimSpace(called)
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case !name.MatchString(called):
		return Building{}, line.Door{}, &Wrong{"A name has up to 40 letters, digits, spaces, dots and dashes, and begins with a letter or a digit."}
	case slices.ContainsFunc(b.all, func(one *Building) bool { return strings.EqualFold(one.Name, called) }):
		return Building{}, line.Door{}, &Wrong{"There is a cluster with this name already."}
	}
	one := &Building{ID: "b" + strings.ToLower(rand.Text()[:12]), Name: called, Since: time.Now().UTC()}
	b.all = append(b.all, one)
	if err := b.saveLocked(); err != nil {
		b.all = b.all[:len(b.all)-1]
		return Building{}, line.Door{}, err
	}
	return *one, b.inviteLocked(one.ID, to), nil
}

// Again makes a new door for one that is known: it has never called, or is brought up to date, or was installed
// anew. What has its place so far keeps it until somebody comes with that door.
func (b *Buildings) Again(id, to string) (Building, line.Door, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	one := b.findLocked(id)
	if one == nil {
		return Building{}, line.Door{}, ErrUnknown
	}
	return *one, b.inviteLocked(id, to), nil
}

func (b *Buildings) inviteLocked(id, to string) line.Door {
	delete(b.refused, id)
	b.until[id] = time.Now().Add(Lasts)
	return line.Door{To: to, As: id, Token: b.host.Renew(id, Lasts), Key: b.host.Fingerprint()}
}

// came is told the key of one that has used its token, before its line stands.
func (b *Buildings) came(id, key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	one := b.findLocked(id)
	if one == nil {
		return // taken out in this moment, and Drop has ended it
	}
	one.Key, one.Seen = key, time.Now().UTC()
	delete(b.until, id)
	delete(b.refused, id)
	if err := b.saveLocked(); err != nil {
		b.say(fmt.Sprintf("The cluster %s has called, and that cannot be written down: %v. After the next start of Agenity it has to be connected anew.", one.Name, err))
		return
	}
	b.say(fmt.Sprintf("The cluster %s has called.", one.Name))
}

// Remove takes a cluster out. From this moment it is not let in, and gets no order. What runs there
// loses its line and ends by itself.
func (b *Buildings) Remove(id string) (Building, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	at := slices.IndexFunc(b.all, func(one *Building) bool { return one.ID == id })
	if at < 0 {
		return Building{}, ErrUnknown
	}
	gone := b.all[at]
	was := slices.Clone(b.all)
	b.all = slices.Delete(b.all, at, at+1)
	if err := b.saveLocked(); err != nil {
		b.all = was
		return Building{}, err
	}
	delete(b.until, id)
	delete(b.refused, id)
	delete(b.version, id)
	delete(b.at, id)
	b.host.Drop(id)
	return *gone, nil
}

// The times of Watch. A person reads "silent since", and half a minute is near enough.
var looks, writes = 30 * time.Second, 10 * time.Minute

// Watch notes when each line stood last, until ctx ends. It is written to the disk when a line has
// ended, and now and then while it stands: Agenity can end without a word.
func (b *Buildings) Watch(ctx context.Context) {
	stood, written := map[string]bool{}, time.Now()
	for {
		pause := looks
		b.mu.Lock()
		changed := false
		for _, one := range b.all {
			up, since := b.host.Line(one.ID)
			if up {
				one.Seen = time.Now().UTC()
			}
			if awaited := b.awaitedLocked(one.ID); up && (awaited || !b.version[one.ID].since.Equal(since)) {
				go b.asks(ctx, one.ID, since)
				if awaited { // a person looks at the page until it is there
					pause = looks / 10
				}
			}
			changed = changed || stood[one.ID] && !up
			stood[one.ID] = up
		}
		if changed || time.Since(written) > writes {
			written = time.Now()
			if err := b.saveLocked(); err != nil {
				b.say(fmt.Sprintf("When the clusters were here last cannot be written down: %v", err))
			}
		}
		b.mu.Unlock()
		select {
		case <-ctx.Done():
			return
		case <-time.After(pause):
		}
	}
}

// version is what the program there has said of itself on the line that stands since then.
type version struct {
	is    string
	since time.Time
}

// asks hears which version the program there is. Another one can be there only on another line.
func (b *Buildings) asks(ctx context.Context, id string, since time.Time) {
	at, ok := b.Place(id)
	if !ok {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, looks)
	defer cancel()
	is, err := at.Facts(ctx)
	if err != nil {
		return // the next look asks again
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.findLocked(id) == nil {
		return
	}
	b.version[id] = version{is.Version, since}
	if b.host.Spent(id, is.Door) {
		delete(b.until, id)
	}
}

func (b *Buildings) awaitedLocked(id string) bool {
	until, counts := b.until[id]
	return counts && time.Now().Before(until)
}

// List is what a person sees.
func (b *Buildings) List() []Shown {
	b.mu.Lock()
	defer b.mu.Unlock()
	all := make([]Shown, 0, len(b.all))
	for _, one := range b.all {
		is := Shown{ID: one.ID, Name: one.Name, Refused: b.refused[one.ID]}
		up, since := b.host.Line(one.ID)
		is.Version, is.Awaited = b.version[one.ID].is, b.awaitedLocked(one.ID)
		switch {
		case up:
			is.State, is.Since, is.Refused = Here, since, ""
		case one.Key != "":
			is.State, is.Since = Silent, one.Seen
		case is.Awaited:
			is.State, is.Since = Expected, b.until[one.ID]
		default:
			is.State, is.Since = Late, one.Since
		}
		all = append(all, is)
	}
	slices.SortStableFunc(all, func(a, z Shown) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(z.Name)) })
	return all
}

// Place is the way to a cluster that has called, for whoever starts something there. It is the same
// one each time, also while the line is broken: then it says that nobody answers.
func (b *Buildings) Place(id string) (*places.Kubernetes, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	one := b.findLocked(id)
	if one == nil || one.Key == "" {
		return nil, false
	}
	if b.at[id] == nil {
		b.at[id] = places.Called(one.Name, func(ctx context.Context) (net.Conn, error) { return b.host.Orders(ctx, id) })
	}
	return b.at[id], true
}
