// Package folders reads the documents that lie in the folders of a connected service (docs/adr/0086). To the Library it is a source like
// the others, and this package stands between the two: what such a server cannot tell is settled here.
//
// A file there has no other name than its path, and the server tells nobody what has changed. So the folders that somebody chose are
// gone through, the less often the longer that takes. The path stays with those who may read the file: in the Library it has an ID of its
// own, see source.named.
package folders

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base32"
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
	mostNames   = 64 << 20         // bytes of all their paths, likewise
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
	no, ours, not := webdav.Status{}, (*sources.Trouble)(nil), (*connectors.NotIn)(nil)
	switch {
	case err == nil || ctx.Err() != nil || errors.As(err, &ours):
		return err
	case errors.Is(err, connectors.ErrNotOn): // since this question began
		return &sources.Trouble{State: sources.Off}
	case errors.As(err, &not) && not.Again:
		return &sources.Trouble{State: sources.NoAccount, Says: not.Says}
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
			if above := at.Each(ctx, webdav.Entry{Path: p}.In(), func(webdav.Entry) error { return nil }); above == nil {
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
	if _, err := f.way(); err != nil {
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
	items, err := f.walk(ctx, folders)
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
	case slices.Contains([]string{sources.NoAccount, sources.Off, sources.Resting}, sources.StateOf(err)):
		rests = 0 // that can be over at any time. Until then way says so, and nobody asks there
	}
	f.next = f.s.now().Add(rests)
	return nil, err
}

// hidden is what the people there do not see either: a waste basket, old versions, the files of a program.
func hidden(e webdav.Entry) bool { return strings.HasPrefix(e.Name(), ".") }

// room counts what one walk has taken, for all who go through its folders at once. Each thing is counted before it is kept, so nothing
// beyond a limit is.
type room struct {
	mu                    sync.Mutex
	folders, items, bytes int
}

func (r *room) takes(e webdav.Entry) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bytes += len(e.Path)
	if r.items++; e.Folder {
		r.folders++
	}
	switch {
	case r.folders > mostFolders:
		return &sources.Trouble{State: sources.TooMany, Says: "so many folders"}
	case r.items > mostItems:
		return &sources.Trouble{State: sources.TooMany, Says: "so many files"}
	case r.bytes > mostNames:
		return &sources.Trouble{State: sources.TooMany, Says: "names of such a length"}
	}
	return nil
}

// walk is all that lies in the folders, and each of them that is there itself.
func (f *source) walk(ctx context.Context, folders []string) (items []sources.Item, err error) {
	all := &room{}
	var level []string
	for _, p := range folders { // one that lies in another one comes with it
		if !slices.ContainsFunc(folders, func(o string) bool { return o != p && strings.HasPrefix(p, o) }) {
			level = append(level, p)
			if err := all.takes(webdav.Entry{Path: p, Folder: true}); err != nil {
				return nil, err
			}
		}
	}
	for len(level) > 0 {
		in, err := f.lists(ctx, level, all)
		if err != nil {
			return nil, err
		}
		var deeper []string
		for i, p := range level {
			if in[i].there {
				items = append(append(items, folder(p)), in[i].files...)
				deeper = append(deeper, in[i].folders...)
			}
		}
		level = deeper
	}
	return items, nil
}

// listed is what lies in a folder. One that is not there, or not for this person, is not there.
type listed struct {
	there   bool
	files   []sources.Item
	folders []string
}

// lists asks for what lies in each of these folders. As soon as all together is too much, nobody asks for more. Going through them can take
// hours, so each one asks for the way again: when the service is off or the account is gone, the walk ends.
func (f *source) lists(ctx context.Context, folders []string, all *room) ([]listed, error) {
	in := make([]listed, len(folders))
	return in, each(ctx, len(folders), func(ctx context.Context, i int) error {
		at, err := f.way()
		if err != nil {
			return err
		}
		is := listed{there: true}
		err = at.Each(ctx, folders[i], func(e webdav.Entry) error {
			if hidden(e) {
				return nil
			}
			if err := all.takes(e); err != nil {
				return err
			}
			if e.Folder {
				is.folders = append(is.folders, e.Path)
			} else {
				is.files = append(is.files, f.file(folders[i], e))
			}
			return nil
		})
		if err = f.trouble(ctx, at, folders[i], err); err == nil {
			in[i] = is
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

// named is the ID of a file. It stands wherever somebody names the document, also where others read along, so it does not say where the
// file lies or what it is called. The same path has the same one, as long as the connection lasts.
func (f *source) named(p string) string {
	s := sha256.Sum256([]byte(f.drive + "\x00" + p))
	return strings.ToLower(base32.StdEncoding.EncodeToString(s[:10]))
}

// folder is one as the Library has it. Nobody but its person sees more of it than its title, so its path is its ID.
func folder(p string) sources.Item {
	if p == sources.Top { // it has the name of the service, and the person knows that
		return sources.Item{ID: p, Folder: true}
	}
	e := webdav.Entry{Path: p}
	return sources.Item{ID: p, Parent: e.In(), Name: e.Name(), Folder: true}
}

// file is one that lies in a folder: both together are its path, see pathOf.
func (f *source) file(in string, e webdav.Entry) sources.Item {
	return sources.Item{ID: f.named(e.Path), Parent: in, Name: e.Name(), Size: e.Size, Changed: e.Changed,
		Sum: sum(cmp.Or(e.Tag, e.Changed.UTC().Format(time.RFC3339)+" "+strconv.FormatInt(e.Size, 10)))} // what a server says of the content, else what it has to say of every file
}

// pathOf is where a file lies. One of which nobody knows where it lies has none, and no path leads to it.
func pathOf(r sources.Ref) string { return r.In + r.Name }

// Open implements sources.Source.
func (f *source) Open(ctx context.Context, r sources.Ref, most int64) ([]byte, error) {
	if r.Drive != f.drive {
		return nil, &sources.Trouble{State: sources.Vanished}
	}
	at, err := f.way()
	if err != nil {
		return nil, err
	}
	content, err := at.Read(ctx, pathOf(r), most)
	return content, f.trouble(ctx, at, pathOf(r), err)
}

// MayRead implements sources.Source. The service itself is asked, with the account of the person, and nothing is taken for known.
func (f *source) MayRead(ctx context.Context, items []sources.Ref) ([]bool, error) {
	may := make([]bool, len(items))
	err := each(ctx, len(items), func(ctx context.Context, i int) error {
		if items[i].Drive != f.drive {
			return nil
		}
		at, err := f.way()
		if err != nil {
			return err
		}
		err = f.trouble(ctx, at, pathOf(items[i]), at.Opens(ctx, pathOf(items[i])))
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
