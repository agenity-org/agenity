package sources

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/persistence"
)

// A round has two halves. The first follows the changes of each library and writes down what lies in the chosen folders now, in one step
// with the new mark. The second reads the files whose fingerprint is another one than the one in the memory. What it does not come to
// stands in the table, so the next round goes on there.

const (
	every    = 5 * time.Minute // No service that Agenity knows names a pace for a small number of libraries, and a question with a mark is the cheapest one there is.
	complete = 24 * time.Hour  // "no more than once per day"
	// A folder can lose so many documents in one round, or this part of them, before the person is asked.
	fewGo, partGoes = 5, 20
	mostItems       = 500_000 // of one library
	together        = 4       // files that are fetched at once
	step            = 40      // files that are looked up at once
	inARow          = 5       // so many files that do not open, and none between them that does, are the trouble of the source
)

// Follow goes through all connections again and again until ctx ends.
func (k *Keeper) Follow(ctx context.Context) {
	tick := time.NewTicker(every)
	defer tick.Stop()
	all := func() {
		connections, err := k.all(ctx)
		k.log("of all", err)
		for _, c := range connections {
			go k.log(c.ID, k.Round(ctx, c.ID))
		}
	}
	all()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			all()
		case id := <-k.wake:
			go k.log(id, k.Round(ctx, id))
		}
	}
}

// Soon lets a connection be gone through now. It does not wait.
func (k *Keeper) Soon(id string) {
	select {
	case k.wake <- id:
	default: // the next tick does it
	}
}

// Look is Soon for a person. What it asked to wait for it still waits for.
func (k *Keeper) Look(ctx context.Context, person, id string) error {
	c, err := k.theirs(ctx, person, id)
	if err != nil {
		return err
	}
	if c.anew("") {
		if err := k.change(ctx, c.ID, func(c *Connection) error { c.anew(""); return nil }); err != nil {
			return err
		}
	}
	if f, is := k.of(c).files.(interface{ Anew() }); is { // it goes by the time, and not by what it is told
		f.Anew()
	}
	k.Soon(c.ID)
	return nil
}

// Round goes through one connection. When a round of it runs already, it waits for that one.
func (k *Keeper) Round(ctx context.Context, id string) error {
	c, err := k.get(ctx, id)
	if errors.Is(err, ErrNotTheirs) { // it was taken away meanwhile
		return nil
	}
	if err != nil {
		return err
	}
	l := k.of(c)
	l.round.Lock()
	defer l.round.Unlock()
	ctx, end := context.WithCancel(ctx)
	defer end()
	l.mu.Lock()
	l.end = end
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.end = nil
		l.mu.Unlock()
	}()

	person, here := k.o.Owners.Whose(id)
	if !here { // they were taken out, and with them ends what they had open
		_, err := k.ends(ctx, id)
		return err
	}
	if c, err = k.get(ctx, id); err != nil || l.files == nil || c.State == SignedOut || k.o.Now().Before(c.Until) || k.o.Rests() {
		if errors.Is(err, ErrNotTheirs) {
			err = nil
		}
		return err
	}
	if person != c.Person || c.Rules != memory.ReadingRules() { // all is read again, for whom they are now and as it is read now
		if err := k.again(ctx, c, person); err != nil {
			return err
		}
	}
	var drives []string
	for _, p := range c.Places {
		if !slices.Contains(drives, p.Drive) {
			drives = append(drives, p.Drive)
		}
	}
	asked := false
	for _, d := range drives {
		was, e := k.follows(ctx, l, id, d)
		if err = e; err != nil {
			break
		}
		asked = asked || was
	}
	if err == nil {
		err = k.reads(ctx, l, id)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil && k.o.Rests() { // since a moment
		return nil
	}
	t := &Trouble{}
	if err != nil && !errors.As(err, &t) { // the fault is here and not at the source
		return err
	}
	if t.State == SignedOut || t.State == Registered {
		return k.signedOut(ctx, id, err)
	}
	if e := k.change(ctx, id, func(c *Connection) error {
		if c.State, c.Until = t.State, t.Until; asked {
			c.Read = k.o.Now()
		}
		return nil
	}); e != nil {
		return e
	}
	return err
}

// again lets every document of a connection be read once more.
func (k *Keeper) again(ctx context.Context, c *Connection, person string) error {
	var changes []persistence.SourceChange
	for _, p := range c.Places {
		items, err := k.o.Store.Items(ctx, p.ID)
		if err != nil {
			return err
		}
		for i := range items {
			items[i].Learned = ""
		}
		changes = append(changes, persistence.SourceChange{Place: p.ID, Put: items})
	}
	return k.change(ctx, c.ID, func(c *Connection) error { c.Person, c.Rules = person, memory.ReadingRules(); return nil }, changes...)
}

// errEarly says that a library was not asked, see Changes.
var errEarly = errors.New("it is not time yet")

// follows brings what is known of a library up to date. asked is false when it is not time for it yet.
func (k *Keeper) follows(ctx context.Context, l *live, id, drive string) (asked bool, err error) {
	c, err := k.get(ctx, id)
	if err != nil {
		return false, err
	}
	var places []*Place
	var folders []string
	for _, p := range c.Places {
		if p.Drive == drive {
			places = append(places, p)
			if !slices.Contains(folders, p.Folder) { // it can be there for several projects
				folders = append(folders, p.Folder)
			}
		}
	}
	if len(places) > 0 && !slices.ContainsFunc(places, func(p *Place) bool { return p.State != TooMany }) {
		return false, nil // it stays so until the person chooses something else or wants it looked at, see anew
	}
	feed := Feed{}
	if f := c.Feeds[drive]; f != nil {
		feed = *f
	}
	if k.o.Now().Sub(feed.Complete) >= complete || slices.ContainsFunc(places, func(p *Place) bool { return p.New || p.Agreed }) {
		feed.Mark = ""
	}
	for {
		seen, mark, whole, err := k.collects(ctx, l, drive, folders, feed.Mark)
		if errors.Is(err, errEarly) {
			return false, nil
		}
		if s := StateOf(err); err != nil && (s == Vanished || s == Admin || s == TooMany) { // this library, and not the source
			return true, k.change(ctx, id, func(c *Connection) error {
				for _, p := range places {
					if is := c.place(p.ID); is != nil {
						is.State, is.New = s, true // go through all when it is there again
					}
				}
				return nil
			})
		}
		if err != nil {
			return false, err
		}
		if whole {
			feed.Complete = k.o.Now()
		}
		feed.Mark = mark
		found, sure := make([]*finding, len(places)), true
		for i, p := range places {
			was, err := k.o.Store.Items(ctx, p.ID)
			if err != nil {
				return false, err
			}
			if found[i] = compares(p, was, seen, whole); found[i].unsure {
				sure = false
			}
		}
		if !sure && !whole { // the feed does not say enough: a complete round does
			feed.Mark = ""
			continue
		}
		var changes []persistence.SourceChange
		for i, p := range places {
			f := found[i]
			if _, err := k.forgets(ctx, c, p, f.gone); err != nil { // before they are out of the table, so that it can be done again
				return false, err
			}
			change := persistence.SourceChange{Place: p.ID, Put: f.put}
			for _, g := range f.gone {
				change.Gone = append(change.Gone, g.ID)
			}
			changes = append(changes, change)
		}
		return true, k.change(ctx, id, func(c *Connection) error {
			if c.Feeds == nil {
				c.Feeds = map[string]*Feed{}
			}
			c.Feeds[drive] = &feed
			for i, p := range places {
				is, f := c.place(p.ID), found[i]
				if is == nil {
					continue
				}
				if f.over {
					c.Places = slices.DeleteFunc(c.Places, func(o *Place) bool { return o == is })
					continue
				}
				is.Top = cmp.Or(f.top, is.Top)
				is.Title, is.URL = cmp.Or(f.title, is.Title), cmp.Or(f.url, is.URL)
				if whole {
					is.State, is.Goes, is.Of, is.New, is.Agreed = f.state, f.goes, f.of, false, false
				} else if f.state != "" {
					is.State, is.Goes, is.Of = f.state, f.goes, f.of
				}
			}
			return nil
		}, changes...)
	}
}

// collects reads the pages of a feed to their end. Of an item that comes more than once the last word counts. whole says that this is all there is.
func (k *Keeper) collects(ctx context.Context, l *live, drive string, folders []string, from string) (seen map[string]Item, mark string, whole bool, err error) {
	seen, whole = map[string]Item{}, from == ""
	next, anew := from, 0
	for {
		page, err := l.files.Changes(ctx, drive, folders, next)
		if err != nil {
			return nil, "", false, err
		}
		if page.Early {
			return nil, "", false, errEarly
		}
		if page.Again { // what came before does not count
			if anew++; anew > 2 {
				return nil, "", false, &Trouble{State: Silent, Says: "it calls each mark too old"}
			}
			clear(seen)
			whole, next = true, page.Next
			continue
		}
		for _, i := range page.Items {
			seen[i.ID] = i
		}
		if len(seen) > mostItems {
			return nil, "", false, &Trouble{State: TooMany}
		}
		if page.Next == "" {
			return seen, page.Mark, whole, nil
		}
		if page.Next == next {
			return nil, "", false, &Trouble{State: Silent, Says: "a page names itself as the next one"}
		}
		next = page.Next
	}
}

// finding is what a round found out about one place.
type finding struct {
	put             []persistence.SourceItem
	gone            []persistence.SourceItem
	unsure          bool   // the feed does not say enough
	over            bool   // the folder is gone, and the person has said so
	state           string // Vanished or Many
	goes, of        int
	top, title, url string
}

// compares says what lies in a place now. was is what is known of it, and seen what the source said: all there is, or what has changed.
//
// Nothing is gone because it was not seen. In a complete round to its end it is gone when it is not there. In a feed it is gone when
// the feed says so of it, or of a folder above it that lies elsewhere now.
func compares(p *Place, was []persistence.SourceItem, seen map[string]Item, whole bool) *finding {
	f := &finding{}
	known := map[string]persistence.SourceItem{}
	for _, i := range was {
		if known[i.ID] = i; !i.Folder {
			f.of++
		}
	}
	root := p.root()
	if p.Folder == "" {
		for _, i := range seen {
			if i.Top {
				root, f.top = i.ID, i.ID
			}
		}
	}
	at, there := seen[root]
	if !there && whole || at.Gone { // the folder itself. All in it is the question, however few they are.
		if f.state, f.goes = Vanished, f.of; p.Agreed {
			f.over, f.gone = true, was
		}
		return f
	}
	if there && p.Folder != "" {
		f.title, f.url = at.Name, at.URL
	}

	const (
		in     = 1
		out    = 2
		broken = 3 // a folder above it is not known
	)
	lies := map[string]int{root: in}
	var where func(id string) int
	where = func(id string) int {
		if w, done := lies[id]; done {
			return w
		}
		lies[id] = broken // a circle has no root
		w := broken
		i, now := seen[id]
		old, before := known[id]
		switch {
		case now && i.Gone:
			w = out
			if !whole && i.ID != "" && before && old.Folder {
				w = broken // what lay in it can lie elsewhere now
			}
		case now && i.Top:
			w = out // another top than the root
		case now:
			_, told := seen[i.Parent]
			_, was := known[i.Parent]
			if w = where(i.Parent); w == broken && !told && (whole || !was) {
				w = out // it says itself that it lies in a folder that is not one of ours
			}
		case before && !whole:
			w = where(old.Parent)
		}
		lies[id] = w
		return w
	}

	children := map[string]int{}
	var fresh []Item                                 // folders that were not here before
	arrived := map[string][]persistence.SourceItem{} // files that were not, by their name
	for _, i := range slices.SortedFunc(maps.Values(seen), func(a, b Item) int { return cmp.Compare(a.ID, b.ID) }) {
		if i.ID == root || i.Gone || where(i.ID) != in {
			continue
		}
		old, before := known[i.ID]
		n := persistence.SourceItem{Drive: p.Drive, ID: i.ID, Parent: i.Parent, Name: i.Name, URL: i.URL, Sum: i.Sum, Size: i.Size, Changed: i.Changed, Folder: i.Folder}
		if i.Folder {
			if n.Sum = ""; !before {
				fresh = append(fresh, i)
			}
		} else if n.Learned = old.Learned; old.Name != i.Name || old.URL != i.URL {
			n.Learned = "" // its title or its link in the memory is another one
		}
		if !i.Folder && !before {
			arrived[i.Name] = append(arrived[i.Name], n)
		}
		if n.Changed = n.Changed.UTC().Truncate(time.Millisecond); !before || old != n {
			f.put = append(f.put, n)
		}
		children[i.Parent]++
	}
	// Where a path is the only name of a file, one that was moved has another name now. It is read there again, and nobody is asked
	// whether it is gone.
	moved := func(i persistence.SourceItem) bool {
		at := slices.IndexFunc(arrived[i.Name], func(n persistence.SourceItem) bool {
			return n.Size == i.Size && (n.Sum == i.Sum || n.Changed.Equal(i.Changed))
		})
		if at >= 0 {
			arrived[i.Name] = slices.Delete(arrived[i.Name], at, at+1)
		}
		return at >= 0
	}
	goes := 0
	for _, i := range was {
		if now, is := seen[i.ID]; is && !now.Gone && where(i.ID) == in {
			continue
		}
		switch w := where(i.ID); {
		case !whole && seen[i.ID].Gone && !i.Folder, w == out, whole:
			if f.gone = append(f.gone, i); !i.Folder && !moved(i) {
				goes++
			}
		case w == broken:
			if i.Folder && seen[i.ID].Gone && !slices.ContainsFunc(was, func(o persistence.SourceItem) bool { return o.Parent == i.ID && seen[o.ID].ID == "" }) {
				f.gone = append(f.gone, i) // it is empty
				continue
			}
			f.unsure = true
		default:
			children[i.Parent]++
		}
	}
	if !whole {
		for _, i := range fresh { // a folder that was moved here comes without what lies in it
			f.unsure = f.unsure || children[i.ID] < i.Children
		}
	}
	switch {
	case p.State == Many && !whole: // the person has not answered yet
		f.gone = nil
	case goes >= fewGo && goes*partGoes > f.of && !p.Agreed:
		f.gone, f.state, f.goes = nil, Many, goes
	}
	return f
}

// Name is the name of a document in the memory.
func Name(kind, drive, item string) string {
	return kind + "/" + strings.NewReplacer("%", "%25", "/", "%2F").Replace(drive) + "/" + item
}

func parts(name string) (kind string, r Ref) {
	kind, rest, _ := strings.Cut(name, "/")
	r.Drive, r.ID, _ = strings.Cut(rest, "/")
	r.Drive = strings.NewReplacer("%2F", "/", "%25", "%").Replace(r.Drive)
	return kind, r
}

// beside are the other places of a project that can have the same documents, with the persons whose they are.
func (k *Keeper) beside(ctx context.Context, p *Place) (map[string]string, error) {
	all, err := k.all(ctx)
	if err != nil {
		return nil, err
	}
	who := map[string]string{}
	for _, c := range all {
		person, here := k.o.Owners.Whose(c.ID)
		for _, o := range c.Places {
			if here && o.ID != p.ID && o.Project == p.Project && o.Drive == p.Drive {
				who[o.ID] = person
			}
		}
	}
	return who, nil
}

// forgets takes documents of a place out of the memory. One that lies in the place of somebody else too is read again for them alone.
func (k *Keeper) forgets(ctx context.Context, c *Connection, p *Place, items []persistence.SourceItem) (files int, err error) {
	others, err := k.beside(ctx, p)
	if err != nil {
		return 0, err
	}
	for some := range slices.Chunk(items, step) {
		var names []string
		for _, i := range some {
			if i.Folder {
				continue
			}
			files++
			names = append(names, Name(c.Kind, i.Drive, i.ID))
			if len(others) == 0 {
				continue
			}
			holders, err := k.o.Store.Holders(ctx, i.Drive, i.ID)
			if err != nil {
				return files, err
			}
			for _, h := range holders {
				if _, is := others[h]; is {
					if err := k.o.Store.Learned(ctx, h, i.ID, ""); err != nil {
						return files, err
					}
				}
			}
		}
		if err := k.o.Memory.TakeAway(ctx, p.Project, names...); err != nil {
			return files, err
		}
	}
	return files, nil
}

// reads fetches what has to be read.
func (k *Keeper) reads(ctx context.Context, l *live, id string) error {
	c, err := k.get(ctx, id)
	if err != nil {
		return err
	}
	for _, p := range c.Places {
		if p.State == Vanished || p.State == Admin {
			continue
		}
		var silent atomic.Bool
		for after := ""; ; {
			some, err := k.o.Store.Unread(ctx, p.ID, after, step)
			if err != nil {
				return err
			}
			if len(some) == 0 {
				break
			}
			after = some[len(some)-1].ID
			ctx, stop := context.WithCancelCause(ctx)
			queue := make(chan persistence.SourceItem)
			var workers sync.WaitGroup
			for range together {
				workers.Go(func() {
					for i := range queue {
						if ctx.Err() == nil {
							if err := k.read(ctx, l, c, p, i, &silent); err != nil {
								stop(err)
							}
						}
					}
				})
			}
			for _, i := range some {
				queue <- i
			}
			close(queue)
			workers.Wait()
			err = context.Cause(ctx)
			stop(nil)
			if err != nil {
				return err
			}
		}
	}
	return nil
}

// misses are the files of a connection that did not open while this program runs. One of them is passed over, and asked for again later,
// each time after a longer while: it can be locked or damaged there, and what lies beside it is read all the same.
type misses struct {
	of   map[string]miss
	row  int  // since the last one that opened
	long bool // a round ended because of them
}

type miss struct {
	times int
	until time.Time
}

func (l *live) passes(i persistence.SourceItem, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return now.Before(l.misses.of[Name("", i.Drive, i.ID)].until)
}

// opened notes how it went with a file. trouble is that of the source, and not of this file alone.
func (l *live) opened(i persistence.SourceItem, err error, now time.Time) (opens bool, trouble error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	m, name, t := &l.misses, Name("", i.Drive, i.ID), (*Trouble)(nil)
	switch {
	case err == nil:
		if delete(m.of, name); m.long { // the source did not answer at all, so the other ones can open too
			clear(m.of)
		}
		m.row, m.long = 0, false
		return true, nil
	case !errors.As(err, &t) || t.State != Vanished && t.State != Admin && t.State != Silent:
		return false, err
	}
	if m.of == nil {
		m.of = map[string]miss{}
	}
	is := m.of[name]
	is.times++
	is.until = now.Add(min(every<<min(is.times, 10), complete))
	m.of[name] = is
	if t.State != Silent {
		m.row = 0 // it did answer: the file went meanwhile, or this person may not open it. The next round can hear of it
	} else if m.row++; m.row >= inARow {
		m.row, m.long = 0, true
		return false, err
	}
	return false, nil
}

// waits stands behind the fingerprint of a file whose name is in the memory, and nothing else of it, because nobody reads such files now.
// It is no file that was read, so it comes again in each round.
const waits = " waits"

// read brings one file into the memory. silent is set as soon as whoever reads PDF files does not answer: the next round asks again.
func (k *Keeper) read(ctx context.Context, l *live, c *Connection, p *Place, i persistence.SourceItem, silent *atomic.Bool) error {
	d := memory.Elsewhere{Name: Name(c.Kind, i.Drive, i.ID), File: i.Name, Sum: i.Sum, Link: i.URL, Changed: i.Changed}
	most, why := k.o.Memory.Fetched(p.Project, i.Name, i.Size)
	if silent.Load() && why == "" && strings.EqualFold(path.Ext(i.Name), ".pdf") {
		why = memory.Nobody
	}
	if why == memory.Nobody && i.Learned == i.Sum+waits {
		return nil
	}
	if d.Why = why; why == "" {
		if l.passes(i, k.o.Now()) {
			return nil
		}
		var err error
		if d.Content, err = l.files.Open(ctx, Ref{Drive: i.Drive, ID: i.ID, In: i.Parent, Name: i.Name}, most); errors.Is(err, ErrLarge) {
			d.Why, err = "large", nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if opens, trouble := l.opened(i, err, k.o.Now()); !opens {
			return trouble
		}
	}
	as := i.Sum
	for {
		readers, err := k.readers(ctx, c, p, i)
		if err != nil {
			return err
		}
		if slices.Equal(readers, d.Readers) {
			return k.o.Store.Learned(ctx, p.ID, i.ID, as)
		}
		d.Readers = readers // the round of somebody else can find the same file meanwhile: whoever writes last has to write both
		if err := k.o.Memory.Bring(ctx, p.Project, d); errors.Is(err, memory.ErrNobody) {
			as = i.Sum + waits
			silent.Store(true)
		} else if err != nil {
			return err
		}
	}
}

// readers are the persons who have a file now: the one whose place this is, and those who have it in a place of their own.
func (k *Keeper) readers(ctx context.Context, c *Connection, p *Place, i persistence.SourceItem) ([]string, error) {
	others, err := k.beside(ctx, p)
	if err != nil {
		return nil, err
	}
	holders, err := k.o.Store.Holders(ctx, i.Drive, i.ID)
	if err != nil {
		return nil, err
	}
	person, _ := k.o.Owners.Whose(c.ID)
	all := []string{person}
	for _, h := range holders {
		if o, is := others[h]; is {
			all = append(all, o)
		}
	}
	return all, nil
}
