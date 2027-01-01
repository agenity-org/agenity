// Package folders reads the documents that lie in the folders of a connected service (docs/adr/0086). To the Library it is a source like
// the others, and this package stands between the two: what such a server cannot tell is settled here.
//
// A file there has no other name than its path, and the server tells nobody what has changed. So the folders that somebody chose are
// gone through, the less often the longer that takes.
package folders

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/webdav"
)

const (
	together    = 5                // questions to one service at once
	share       = 20               // one part of so many of the time is spent with going through the folders
	soonest     = 4 * time.Minute  // so that the next round does it, and not the one after it
	latest      = 24 * time.Hour   // however long it takes
	refusedFor  = 30 * time.Minute // an account that was refused is not shown again so long: some servers lock it after a few times
	waits       = 5 * time.Minute  // when a service asks to wait and does not say how long
	mostFolders = 20_000           // that one person has chosen at one service, with all in them
	mostItems   = 200_000          // likewise
)

// Services are those that are connected.
type Services struct {
	On func() []connectors.DocumentServer
	// Way is the one to a service with the account that a person has given for it, and with no other.
	Way func(service, person string) (webdav.Server, error)
	Now func() time.Time // for tests
}

var _ sources.Services = Services{}

func (s Services) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// All implements sources.Services.
func (s Services) All(person string) (all []sources.Service) {
	for _, is := range s.On() {
		_, err := s.Way(is.ID, person)
		all = append(all, sources.Service{ID: is.ID, Connector: is.Connector, Name: is.Name, Account: !errors.Is(err, connectors.ErrNoAccount)})
	}
	return all
}

// As implements sources.Services.
func (s Services) As(service, connection string, person func() (string, error)) sources.Source {
	return &source{s: s, service: service, drive: connection, person: person}
}

// source is a service as one person sees it. All that they chose there is one library, and it has the name of their connection: another
// person can find another file at the same path, so nobody reads what was read for somebody else.
type source struct {
	s              Services
	service, drive string
	person         func() (string, error)

	mu      sync.Mutex
	next    time.Time // when the folders are gone through again
	failed  error     // why the last time did not come to its end, until then
	of      []string  // the folders of that time
	refused string    // the account that the service did not take
	until   time.Time // it is not shown again
}

// Anew lets the next round go through all, also with an account that was refused.
func (f *source) Anew() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next, f.until = time.Time{}, time.Time{}
}

func sum(of ...string) string {
	s := sha256.Sum256([]byte(strings.Join(of, "\x00")))
	return hex.EncodeToString(s[:16])
}

func (f *source) way() (at webdav.Server, err error) {
	person, err := f.person()
	if err != nil {
		return at, err
	}
	at, err = f.s.Way(f.service, person)
	switch {
	case errors.Is(err, connectors.ErrNoAccount):
		return at, &sources.Trouble{State: sources.NoAccount}
	case errors.Is(err, connectors.ErrNotOn):
		return at, &sources.Trouble{State: sources.Off}
	case err != nil:
		return at, &sources.Trouble{State: sources.Off, Says: err.Error()}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.refused == sum(at.Address, at.Key) && f.s.now().Before(f.until) {
		return at, &sources.Trouble{State: sources.NoAccount, Says: "it was refused a while ago"}
	}
	return at, nil
}

// trouble says in the words of the Library what came of a question about a path.
func (f *source) trouble(ctx context.Context, at webdav.Server, p string, err error) error {
	no := webdav.Status{}
	switch {
	case err == nil || ctx.Err() != nil:
		return err
	case errors.Is(err, webdav.ErrLarge):
		return sources.ErrLarge
	case errors.Is(err, webdav.ErrFile), errors.Is(err, webdav.ErrPath):
		return &sources.Trouble{State: sources.Vanished}
	case !errors.As(err, &no):
		return &sources.Trouble{State: sources.Silent, Says: err.Error()}
	}
	switch no.Code {
	case http.StatusUnauthorized:
		// Some say so of a folder that is not for this person. Then the one above it still opens.
		if p != sources.Top {
			if _, above := at.List(ctx, webdav.Entry{Path: p}.In()); above == nil {
				return &sources.Trouble{State: sources.Vanished}
			} else if is := (webdav.Status{}); !errors.As(above, &is) || is.Code != no.Code {
				return f.trouble(ctx, at, sources.Top, above)
			}
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.refused, f.until = sum(at.Address, at.Key), f.s.now().Add(refusedFor)
		return &sources.Trouble{State: sources.NoAccount, Says: no.Error()}
	case http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return &sources.Trouble{State: sources.Vanished, Says: no.Error()}
	case http.StatusTooManyRequests, http.StatusServiceUnavailable:
		return &sources.Trouble{State: sources.Busy, Until: f.s.now().Add(cmp.Or(no.After, waits)), Says: no.Error()}
	case http.StatusInsufficientStorage:
		return &sources.Trouble{State: sources.TooMany, Says: no.Error()}
	}
	return &sources.Trouble{State: sources.Silent, Says: no.Error()}
}

const walked = "walked" // the mark of one who was there

// Changes implements sources.Source.
func (f *source) Changes(ctx context.Context, drive string, folders []string, mark string) (*sources.Changes, error) {
	if drive != f.drive {
		return nil, &sources.Trouble{State: sources.Vanished}
	}
	at, err := f.way()
	if err != nil {
		return nil, err
	}
	began := f.s.now()
	f.mu.Lock()
	early, failed := began.Before(f.next), f.failed
	if !slices.Equal(f.of, folders) {
		failed = nil
	}
	f.mu.Unlock()
	switch {
	case early && failed != nil:
		return nil, failed
	case early && mark != "":
		return &sources.Changes{Mark: mark, Early: true}, nil
	case mark != "":
		return &sources.Changes{Again: true}, nil
	}
	items, err := f.walk(ctx, at, folders)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	rests := min(f.s.now().Sub(began)*share, latest)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.of, f.failed = slices.Clone(folders), err
	switch {
	case err == nil:
		f.next = f.s.now().Add(max(rests, soonest))
		return &sources.Changes{Items: items, Mark: walked}, nil
	case sources.StateOf(err) == sources.NoAccount: // another one can come at any time, and this one is not shown again
		rests = 0
	}
	f.next = f.s.now().Add(rests)
	return nil, err
}

// hidden is what the people there do not see either: a waste basket, old versions, the files of a program.
func hidden(e webdav.Entry) bool { return strings.HasPrefix(e.Name(), ".") }

// walk is all that lies in the folders, and each of them that is there itself.
func (f *source) walk(ctx context.Context, at webdav.Server, folders []string) (items []sources.Item, err error) {
	var level []webdav.Entry
	for _, p := range folders { // one that lies in another one comes with it
		if !slices.ContainsFunc(folders, func(o string) bool { return o != p && strings.HasPrefix(p, o) }) {
			level = append(level, webdav.Entry{Path: p, Folder: true})
		}
	}
	for n := 0; len(level) > 0; {
		if n += len(level); n > mostFolders {
			return nil, &sources.Trouble{State: sources.TooMany, Says: "so many folders"}
		}
		in, err := f.lists(ctx, at, level)
		if err != nil {
			return nil, err
		}
		var deeper []webdav.Entry
		for i, folder := range level {
			if in[i] == nil { // it is not there, or not for this person
				continue
			}
			items = append(items, item(folder))
			for _, e := range *in[i] {
				switch {
				case hidden(e):
				case e.Folder:
					deeper = append(deeper, e)
				default:
					items = append(items, item(e))
				}
			}
		}
		if len(items)+len(deeper) > mostItems {
			return nil, &sources.Trouble{State: sources.TooMany, Says: "so many files"}
		}
		level = deeper
	}
	return items, nil
}

// lists asks for what lies in each of these folders, nil for one that this person cannot open.
func (f *source) lists(ctx context.Context, at webdav.Server, folders []webdav.Entry) ([]*[]webdav.Entry, error) {
	in := make([]*[]webdav.Entry, len(folders))
	return in, each(ctx, len(folders), func(ctx context.Context, i int) error {
		all, err := at.List(ctx, folders[i].Path)
		if err = f.trouble(ctx, at, folders[i].Path, err); err == nil {
			in[i] = &all
		} else if sources.StateOf(err) == sources.Vanished {
			return nil
		}
		return err
	})
}

// each does something for each of so many things, a few at once, until one does not go.
func each(ctx context.Context, many int, do func(ctx context.Context, i int) error) error {
	ctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	queue := make(chan int)
	var workers sync.WaitGroup
	for range min(together, many) {
		workers.Go(func() {
			for i := range queue {
				if ctx.Err() == nil {
					if err := do(ctx, i); err != nil {
						stop(err)
					}
				}
			}
		})
	}
	for i := range many {
		queue <- i
	}
	close(queue)
	workers.Wait()
	return context.Cause(ctx)
}

func item(e webdav.Entry) sources.Item {
	i := sources.Item{ID: e.Path, Parent: e.In(), Name: e.Name(), Folder: e.Folder}
	if e.Path == sources.Top { // it has the name of the service, and the person knows that
		i.Parent, i.Name = "", ""
	}
	if !e.Folder { // what a server says of the content, else what it has to say of every file
		i.Size, i.Changed, i.Sum = e.Size, e.Changed, sum(cmp.Or(e.Tag, e.Changed.UTC().Format(time.RFC3339)+" "+strconv.FormatInt(e.Size, 10)))
	}
	return i
}

// Open implements sources.Source.
func (f *source) Open(ctx context.Context, drive, item string, most int64) ([]byte, error) {
	if drive != f.drive {
		return nil, &sources.Trouble{State: sources.Vanished}
	}
	at, err := f.way()
	if err != nil {
		return nil, err
	}
	content, err := at.Read(ctx, item, most)
	return content, f.trouble(ctx, at, item, err)
}

// MayRead implements sources.Source. The service itself is asked, with the account of the person, and nothing is taken for known.
func (f *source) MayRead(ctx context.Context, items []sources.Ref) ([]bool, error) {
	at, err := f.way()
	if err != nil {
		return nil, err
	}
	may := make([]bool, len(items))
	err = each(ctx, len(items), func(ctx context.Context, i int) error {
		if items[i].Drive != f.drive {
			return nil
		}
		err := f.trouble(ctx, at, items[i].ID, at.Opens(ctx, items[i].ID))
		if may[i] = err == nil; sources.StateOf(err) == sources.Vanished {
			return nil
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	return may, nil
}

// Drives implements sources.Source: there is one.
func (f *source) Drives(context.Context, string) ([]sources.Drive, error) {
	name := f.service
	for _, is := range f.s.On() {
		if is.ID == f.service {
			name = is.Name
		}
	}
	return []sources.Drive{{ID: f.drive, Title: name}}, nil
}

// Folders implements sources.Source.
func (f *source) Folders(ctx context.Context, drive, in string) ([]sources.Folder, error) {
	if drive != f.drive {
		return nil, &sources.Trouble{State: sources.Vanished}
	}
	at, err := f.way()
	if err != nil {
		return nil, err
	}
	in = cmp.Or(in, sources.Top)
	all, err := at.List(ctx, in)
	if err != nil {
		return nil, f.trouble(ctx, at, in, err)
	}
	folders := []sources.Folder{}
	for _, e := range all {
		if e.Folder && !hidden(e) {
			folders = append(folders, sources.Folder{ID: e.Path, Title: e.Name(), Holds: sources.Unknown})
		}
	}
	slices.SortFunc(folders, func(a, b sources.Folder) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Title), strings.ToLower(b.Title)), cmp.Compare(a.Title, b.Title))
	})
	return folders, nil
}
