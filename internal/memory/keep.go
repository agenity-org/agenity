// Package memory is what a project knows, found with its source (docs/adr/0036).
//
// The truth stays where it is made: texts and commits in the repository, tickets at the Git server. A
// Keeper reads them into an index that can be deleted. Who asks gets passages with their address and
// never a summary, and "nothing" when no text has it.
//
//	address.go, words.go, read.go, relate.go   functions of a text alone
//	repository.go, keep.go                     where the texts come from
//	search.go, open.go, ways.go                what is asked, always for a Reader
//	walk.go, homes.go                          relations over several steps, and the stores beside this one
package memory

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"iter"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/stores"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Options are what a Keeper needs.
type Options struct {
	Store persistence.MemoryRepository
	// Mirror brings the copy of a repository up to date that only the daemon writes to, and says which
	// commit is the newest of the main branch.
	Mirror func(ctx context.Context, project string) (dir, commit string, err error)
	// Server is the kind of Git server of a project (forge.Kind), for the links.
	Server func(project string) string
	// Starts says whether the Git server of a project starts at this moment. It is not asked then, and
	// whoever knows that it stands calls Soon.
	Starts func(project string) bool
	// AskTickets has the tickets of a project asked for soon, when none of them were ever read. It does not wait.
	AskTickets func(project string)
	// PDF says who reads the PDF files of a project, see PDFs. nil is the tool that is part of the image, for all of them.
	PDF func(project string) (pdf.Reader, error)
	// Scans are what it takes to read pages that are a picture.
	Scans ScanFiles
	// Stores says who gets a copy of the relations now, and who finds what means nearly the same with the numbers that a model gives a
	// text. nil is nobody: then only the words are looked for. It is asked again and again, see Keeper.Fill.
	Stores func() stores.Now
}

// Keeper reads the sources of the projects, and answers.
type Keeper struct {
	o Options
	*all
}

// all is what every view of one Keeper has in common, see behind.
type all struct {
	mu    sync.Mutex
	known map[string]*known
	soon  chan struct{}
	wake  chan struct{} // for who reads the scans
	fetch fetches
	tight bool // there is no room in the memory to read a scan now

	rights atomic.Pointer[Rights] // see Behind

	meshes        meshes                 // for who follows relations, see own
	ways, meaning atomic.Pointer[filled] // other stores, see homes.go
	me            string                 // one Agenity at a time fills them, see persistence.MemoryOutbox.Waiting
}

// Soon lets the repositories be read again at once, because something new lies there. It does not wait.
func (k *Keeper) Soon() {
	select {
	case k.soon <- struct{}{}:
	default: // it is said already
	}
}

// known is what the Keeper knows of a project without asking the database.
type known struct {
	reading sync.Mutex // held while the repository is read

	mu      sync.Mutex
	project Project // its files
	commit  string  // of them
	dir     string
	rung    bool            // somebody looked for what was never read, and it was asked for
	waits   map[string]bool // what could not be read because the server starts: Repository, Tickets
}

// Waits notes that a source of a project could not be read, because its Git server starts. Until it is
// read the next time, whoever asks hears that it starts.
func (k *Keeper) Waits(project, source string) {
	n := k.of(project)
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.waits == nil {
		n.waits = map[string]bool{}
	}
	n.waits[source] = true
}

func (k *Keeper) waited(project, source string) {
	n := k.of(project)
	n.mu.Lock()
	defer n.mu.Unlock()
	delete(n.waits, source)
}

// starts says whether the Git server of a project starts, or stands and is not read yet since.
func (k *Keeper) starts(project string) bool {
	if k.o.Starts != nil && k.o.Starts(project) {
		return true
	}
	n := k.of(project)
	n.mu.Lock()
	defer n.mu.Unlock()
	return len(n.waits) > 0
}

// wanted has a project read at once that was never read, because somebody looks at it now.
func (k *Keeper) wanted(project string, origins []persistence.MemoryOrigin) {
	was := func(origin string) bool {
		return slices.ContainsFunc(origins, func(o persistence.MemoryOrigin) bool { return o.Origin == origin })
	}
	if was(Repository) && was(Tickets) || k.starts(project) {
		return
	}
	n := k.of(project)
	n.mu.Lock()
	again := n.rung
	n.rung = true
	n.mu.Unlock()
	if again {
		return
	}
	k.Soon()
	if k.o.AskTickets != nil {
		k.o.AskTickets(project)
	}
}

const (
	eachTime     = 5 * time.Minute
	longest      = 10 * time.Minute // for one repository
	atOnce       = 40               // sources in one step of the database
	mostCommits  = 5000             // whose words are read
	mostHistory  = 30000            // that are looked at for the dates of the files
	mostChanged  = 40               // files of a commit; one that changes more says nothing about each
	largestFiles = 200000
)

// rulesNow counts up when a text is read in another way than before. Then all are read again.
const rulesNow = "12"

// Where sources come from.
const (
	Repository = "repository"
	Tickets    = "tickets"
)

func New(o Options) *Keeper {
	k := &Keeper{o: o, all: &all{known: map[string]*known{}, soon: make(chan struct{}, 1), wake: make(chan struct{}, 1), me: rand.Text()}}
	k.ways.Store(k.readies(Relations))
	k.meaning.Store(k.readies(Meaning))
	return k
}

// git are the facts of the Git server of a project.
func (k *Keeper) git(project string) forge.Facts {
	if k.o.Server == nil {
		return forge.Facts{}
	}
	its, _ := forge.Of(forge.Kind(k.o.Server(project)))
	return its.Facts
}

func (k *Keeper) project(address string, files []string) Project {
	p := NewProject(address, files)
	p.apart = k.git(address).Apart
	return p
}

func (k *Keeper) of(project string) *known {
	k.mu.Lock()
	n := k.known[project]
	k.mu.Unlock()
	if n != nil {
		return n
	}
	first := &known{project: k.project(project, nil)}
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.known[project] == nil {
		k.known[project] = first
	}
	return k.known[project]
}

func (n *known) now() (p Project, dir, commit string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.project, n.dir, n.commit
}

// Follow reads the repositories again and again until ctx ends.
func (k *Keeper) Follow(ctx context.Context, projects func() []string) {
	for {
		for _, project := range projects() {
			one, end := context.WithTimeout(ctx, longest)
			if err := k.Read(one, project); err != nil {
				fmt.Fprintf(os.Stderr, "memory: %s could not be read: %v\n", project, err)
			}
			end()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(eachTime):
		case <-k.soon:
		}
	}
}

// everything is for the Keeper itself, which writes what others may read.
func (k *Keeper) everything(ctx context.Context, project string) (ids []int64, err error) {
	sets, err := k.o.Store.Sets(ctx, project)
	for _, s := range sets {
		ids = append(ids, s.ID)
	}
	return ids, err
}

func (k *Keeper) origin(ctx context.Context, project, of string) (persistence.MemoryOrigin, error) {
	all, err := k.o.Store.Origins(ctx, project)
	for _, o := range all {
		if o.Origin == of {
			return o, err
		}
	}
	return persistence.MemoryOrigin{Origin: of}, err
}

// Read brings the index of a repository up to date. It reads only what is new.
func (k *Keeper) Read(ctx context.Context, project string) error {
	if k.o.Starts != nil && k.o.Starts(project) {
		k.Waits(project, Repository)
		return nil
	}
	defer k.waited(project, Repository)
	n := k.of(project)
	n.reading.Lock()
	defer n.reading.Unlock()
	was, err := k.origin(ctx, project, Repository)
	if err != nil {
		return err
	}
	dir, commit, err := k.o.Mirror(ctx, project)
	silent := err != nil
	if err == nil && commit != "" { // a repository without a commit has nothing to read
		err = k.read(ctx, n, project, dir, was.Version, commit)
	}
	now := persistence.MemoryOrigin{Origin: Repository, Version: rulesNow + ":" + commit, Learned: time.Now()}
	if err != nil {
		if ctx.Err() != nil && context.Cause(ctx) == context.Canceled { // Agenity ends
			return err
		}
		now = was
		now.Said = "It could not be read. " + trouble.InTheLog
		if silent {
			now.Said = err.Error()
		}
	}
	if err := k.o.Store.SetOrigin(context.WithoutCancel(ctx), project, now); err != nil {
		return err
	}
	k.scansCame() // from now on its pages can be read, also those that waited when Agenity ended
	return err
}

func (k *Keeper) read(ctx context.Context, n *known, project, dir, was, commit string) error {
	from := repository{dir}
	files, err := from.files(ctx, commit)
	if err != nil {
		return err
	}
	if len(files) > largestFiles {
		files = files[:largestFiles]
	}
	names := make([]string, len(files))
	for i, f := range files {
		names[i] = f.name
	}
	p := k.project(project, names)
	set := func() {
		n.mu.Lock()
		n.project, n.dir, n.commit = p, dir, commit
		n.mu.Unlock()
	}
	version, since, _ := strings.Cut(was, ":")
	again, err := k.canRead(ctx, project)
	if err != nil {
		return err
	}
	if version == rulesNow && since == commit && !again {
		set()
		return nil
	}
	if version != rulesNow || since != "" && !from.has(ctx, since, commit) {
		since = ""
	}
	commits, err := from.history(ctx, since, commit, mostHistory)
	if err != nil {
		return err
	}
	last := map[string]stamp{} // that changed a file
	for _, c := range commits {
		for _, f := range c.files {
			if _, is := last[f]; !is {
				last[f] = stamp{shortHash(c.hash), c.at}
			}
		}
	}
	rest := stamp{shortHash(commit), time.Now()} // of a file that only a merge has changed
	if len(commits) > 0 {
		rest.at = commits[0].at
		if since == "" {
			rest = stamp{shortHash(commits[len(commits)-1].hash), commits[len(commits)-1].at}
		}
	}

	all, err := k.everything(ctx, project)
	if err != nil {
		return err
	}
	there, err := k.o.Store.Sources(ctx, all, persistence.MemorySourceQuery{Kinds: fileKinds})
	if err != nil {
		return err
	}
	has, known := map[string]persistence.MemorySource{}, map[string]string{} // what was read, and of which file
	for _, s := range there {
		if has[s.Address] = s; !strings.HasPrefix(s.Kind, Unread) {
			known[s.Address] = s.Sum
		}
	}
	var news, pictures []entry
	waited := map[string]stamp{} // for somebody who reads PDF files
	for _, f := range files {
		kind, is := isText(f.name)
		if !is || f.size > mostOf(f.name) && !isDocument(f.name) && !strings.HasPrefix(kind, Unread) {
			continue
		}
		address := Address{Kind: File, Name: f.name}.Now()
		if isPhoto(f.name) && kind != Unread+"large" { // what it is, the texts say
			pictures = append(pictures, f)
			delete(has, address)
			continue
		}
		s, is := has[address]
		if again && s.Kind == Unread+Nobody && s.Sum == f.sum {
			waited[f.name] = stamp{s.Version, s.Changed}
		}
		if _, waits := waited[f.name]; !is || waits || version != rulesNow || s.Sum != f.sum || s.Kind != kind && !(isDocument(f.name) && strings.HasPrefix(s.Kind, Unread)) {
			news = append(news, f)
		}
		delete(has, address)
	}
	stampOf := func(f entry) stamp {
		if at, is := last[f.name]; is {
			return at
		}
		if at, is := waited[f.name]; is {
			return at
		}
		return rest
	}
	by := k.pdfs(project)
	for some := range inSteps(news) {
		var sums []string
		var of []entry
		var sources []persistence.MemorySource
		for _, f := range some {
			why, at := unreadable(f.name), stampOf(f)
			if why == "" && f.size > mostOf(f.name) {
				why = "large"
			}
			if why != "" {
				s := notRead(p, f.name, at.hash, at.at, why)
				s.Sum = f.sum
				sources = append(sources, s)
				continue
			}
			sums, of = append(sums, f.sum), append(of, f)
		}
		var fails error
		err := from.read(ctx, sums, func(i int, content []byte) {
			f := of[i]
			at := stampOf(f)
			s, is, err := k.learn(ctx, by, project, p, f, at.hash, at.at, content, nil)
			if s.Kind == Unread+Nobody {
				by = noPDFs                    // whoever does not answer is asked again in the next round
				is = known[s.Address] != f.sum // what was read of the same file before stays
			}
			if fails = errors.Join(fails, err); is && err == nil {
				sources = append(sources, s)
			}
		})
		if err = errors.Join(err, fails); err != nil {
			return err
		}
		if err := k.o.Store.Put(ctx, project, sources); err != nil {
			return err
		}
	}
	if err := k.readPictures(ctx, project, p, pictures, there, version != rulesNow, stampOf); err != nil {
		return err
	}
	gone := make([]string, 0, len(has)) // what the main branch does not have any more
	for address := range has {
		if strings.HasPrefix(address, File+":") {
			gone = append(gone, address)
		}
	}
	slices.Sort(gone)
	if err := k.o.Store.Remove(ctx, project, gone); err != nil {
		return err
	}
	if err := k.o.Store.DropScans(ctx, project); err != nil {
		return err
	}
	for some := range slices.Chunk(commits[:min(len(commits), mostCommits)], atOnce*4) {
		var sources []persistence.MemorySource
		for _, c := range slices.Backward(some) { // so that the newest has the highest number
			sources = append(sources, commitSource(p, c))
		}
		if err := k.o.Store.Put(ctx, project, sources); err != nil {
			return err
		}
	}
	set()
	return nil
}

// readPictures learns the pictures among the documents. One that a text shows belongs to that text, and what stands on it is
// not read. Every other one is the page of a document.
func (k *Keeper) readPictures(ctx context.Context, project string, p Project, pictures []entry, there []persistence.MemorySource, anew bool, stampOf func(entry) stamp) error {
	if len(pictures) == 0 {
		return nil
	}
	ids, err := k.everything(ctx, project)
	if err != nil {
		return err
	}
	addresses := make([]string, len(pictures))
	for i, f := range pictures {
		addresses[i] = Address{Kind: File, Name: f.name}.Now()
	}
	says, err := k.o.Store.Relations(ctx, ids, persistence.MemoryRelationQuery{To: addresses, Kinds: []string{Refers}})
	if err != nil {
		return err
	}
	shown, was := map[string]bool{}, map[string]persistence.MemorySource{}
	for _, r := range says {
		shown[r.Target] = shown[r.Target] || r.MadeBy == "rule:"+pictured
	}
	for _, s := range there {
		was[s.Address] = s
	}
	var sources []persistence.MemorySource
	for i, f := range pictures {
		is, figure := was[addresses[i]], Unread+"figure"
		if !anew && is.Sum == f.sum && (is.Kind == figure) == shown[addresses[i]] {
			continue
		}
		at := stampOf(f)
		if shown[addresses[i]] {
			s := notRead(p, f.name, at.hash, at.at, "figure")
			s.Sum = f.sum
			sources = append(sources, s)
			continue
		}
		s, learned, err := k.learn(ctx, nil, project, p, f, at.hash, at.at, nil, nil)
		if err != nil {
			return err
		}
		if learned {
			sources = append(sources, s)
		}
	}
	for some := range slices.Chunk(sources, atOnce) {
		if err := k.o.Store.Put(ctx, project, some); err != nil {
			return err
		}
	}
	return nil
}

// stamp is a commit and its time.
type stamp struct {
	hash string
	at   time.Time
}

// inSteps are the files that are read together: not many, and never more of them than fit into the memory.
func inSteps(files []entry) iter.Seq[[]entry] {
	return func(yield func([]entry) bool) {
		from, size := 0, 0
		for i, f := range files {
			if size += min(f.size, mostOf(f.name)); i > from && (i-from == atOnce || size > longestBook) {
				if !yield(files[from:i]) {
					return
				}
				from, size = i, min(f.size, mostOf(f.name))
			}
		}
		if from < len(files) {
			yield(files[from:])
		}
	}
}

// file is the source of a file, false when there is nothing to read in it. waits are its pages that are a picture and not
// among those that were read.
func file(ctx context.Context, by PDFs, p Project, name, version string, changed time.Time, content []byte, pages scanned) (s persistence.MemorySource, waits []int, is bool, err error) {
	kind, is := isText(name)
	if !is {
		return s, nil, false, nil
	}
	r, text, err := read(ctx, by, name, content, pages)
	if why, its := whyNot(err); its {
		return notRead(p, name, version, changed, why), r.waits, true, nil
	}
	if err != nil {
		return s, nil, false, err
	}
	if len(r.pieces) == 0 { // a page with nothing to read on it
		return s, nil, false, nil
	}
	s = source(p, Address{Kind: File, Name: name, Version: version}, kind, cmp.Or(r.title, name), "", text, r.pieces, changed, time.Now(), persistence.Everybody)
	if slow(name) {
		if s.Reading, err = pack(withoutSecrets(r.pieces), r.left); err != nil {
			s.Reading = nil // then it is read anew when somebody opens it
		}
	}
	return s, r.waits, true, nil
}

// notRead is the source of a file that nobody can read here. It is found by its name.
func notRead(p Project, name, version string, changed time.Time, why string) persistence.MemorySource {
	return source(p, Address{Kind: File, Name: name, Version: version}, Unread+why, name, "", name, []piece{{body: name}}, changed, time.Now(), persistence.Everybody)
}

func wholeOf(pieces []piece) string {
	all := make([]string, len(pieces))
	for i, p := range pieces {
		all[i] = p.body
	}
	return strings.Join(all, "\n\n")
}

// ShownIn begins the line of a commit that says in which message an agent has shown what the commit
// keeps (docs/adr/0031). The person has kept it, so the way back to that message is kept too.
const ShownIn = "Shown-in: "

var shownIn = regexp.MustCompile(`(?m)^` + ShownIn + `([\w-]{6,64})\s*$`)

// Lines at the end of a message that say who and with what: names and addresses of persons have no
// place in the index.
var trailer = regexp.MustCompile(`(?im)^\s*(?:[a-z-]+-by|co-author|claude-session|change-id|session|signature|shown-in)\s*:.*$|^.*\bGenerated with\b.*$`)

func commitSource(p Project, c commit) persistence.MemorySource {
	text := strings.TrimSpace(trailer.ReplaceAllString(clean(c.message), ""))
	title, _, _ := strings.Cut(text, "\n")
	_, pieces := markdown(text)
	s := source(p, Address{Kind: Commit, Name: shortHash(c.hash)}, Commit, cmp.Or(title, shortHash(c.hash)), "", text, pieces, c.at, time.Now(), persistence.Everybody)
	if m := shownIn.FindStringSubmatch(clean(c.message)); m != nil {
		s.Relations = append(s.Relations, persistence.MemoryRelation{Kind: Shown, Quote: said(text), Target: Address{Kind: Message, Name: m[1]}.Now(), MadeBy: "git", State: Checked})
	}
	if len(c.files) <= mostChanged {
		for _, f := range c.files {
			s.Relations = append(s.Relations, persistence.MemoryRelation{Kind: Changes, Quote: s.Title, Target: Address{Kind: File, Name: f}.Now(), MadeBy: "git", State: Checked})
		}
	}
	return s
}

// said is the first paragraph below the title of a commit, or its title.
func said(text string) string {
	title, rest, _ := strings.Cut(text, "\n")
	first, _, _ := strings.Cut(strings.TrimSpace(rest), "\n\n")
	return short(plain(strings.Join(strings.Fields(cmp.Or(first, title)), " ")), mostQuote)
}

// Talk is a ticket or a pull request with what was said to it.
type Talk struct {
	Kind     string // Ticket or Change
	Number   int
	Title    string
	Text     string
	Link     string
	Changed  time.Time
	Version  string // of what the server has; the same is not given again
	Comments []Said
}

// Address is where it is found.
func (t Talk) Address() string { return Address{Kind: t.Kind, Name: fmt.Sprint(t.Number)}.Now() }

// Talks are the versions of the tickets and pull requests that are here, by their address.
func (k *Keeper) Talks(ctx context.Context, project string) (map[string]string, error) {
	ids, err := k.everything(ctx, project)
	if err != nil {
		return nil, err
	}
	all, err := k.o.Store.Sources(ctx, ids, persistence.MemorySourceQuery{Kinds: []string{Ticket, Change}})
	versions := map[string]string{}
	for _, s := range all {
		version, by, _ := strings.Cut(s.Version, readBy)
		if by != rulesNow { // it was read in another way, so it is read again
			version = ""
		}
		versions[s.Address] = version
	}
	return versions, err
}

// readBy stands between the version of a ticket at its server and the rules by which it was read.
const readBy = " by "

// Said is a comment. Its time is its name: a Git server gives the newest ones without a number.
type Said struct {
	At   time.Time
	Text string
}

// Hear takes tickets and pull requests as their Git server has them. said is why it could not be asked.
func (k *Keeper) Hear(ctx context.Context, project string, talks []Talk, said string) error {
	defer k.waited(project, Tickets)
	p, _, _ := k.of(project).now()
	for some := range slices.Chunk(talks, atOnce) {
		var sources []persistence.MemorySource
		for _, t := range some {
			sources = append(sources, talkSource(p, t))
		}
		if err := k.o.Store.Put(ctx, project, sources); err != nil {
			return err
		}
	}
	o, err := k.origin(ctx, project, Tickets)
	if err != nil {
		return err
	}
	if o.Said = said; said == "" {
		o.Learned = time.Now()
	}
	return k.o.Store.SetOrigin(ctx, project, o)
}

// Gone takes away tickets that their Git server does not have any more.
func (k *Keeper) Gone(ctx context.Context, project string, numbers ...int) error {
	var addresses []string
	for _, n := range numbers {
		addresses = append(addresses, Address{Kind: Ticket, Name: fmt.Sprint(n)}.Now())
	}
	return k.o.Store.Remove(ctx, project, addresses)
}

func talkSource(p Project, t Talk) persistence.MemorySource {
	whole := []string{t.Title}
	var pieces []piece
	add := func(place, text string) {
		text = strings.TrimSpace(clean(text))
		whole = append(whole, text)
		_, parts := markdown(text)
		for _, part := range parts {
			part.place, part.line = place, 0
			pieces = append(pieces, part)
		}
	}
	add("text", t.Text)
	for _, c := range t.Comments {
		add("comment-"+c.At.UTC().Format("20060102T150405"), c.Text)
	}
	if len(pieces) == 0 {
		pieces = []piece{{place: "text", body: t.Title}}
	}
	return source(p, Address{Kind: t.Kind, Name: fmt.Sprint(t.Number), Version: t.Version + readBy + rulesNow}, t.Kind, clean(t.Title), t.Link, strings.Join(whole, "\n\n"), pieces, t.Changed, time.Now(), persistence.Everybody)
}
