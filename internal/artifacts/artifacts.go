// Package artifacts is the library of what agents have made for people (docs/adr/0068): a page, a picture, a document, a
// table, a drawing, each with its versions, and with who made it, for which ticket, and how it came here.
//
// Agents are foreign to it: what they give is stored and never run. Whose something is decides who sees it, and that is
// asked in one place, see Query.For and internal/runtimehttp/artifacts.go.
package artifacts

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/credential"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/pdf"
	"github.com/agenity-org/agenity/internal/persistence"
)

// How something came here.
type How string

const (
	ByTool How = "tool"  // the agent has handed it in
	ByNet  How = "net"   // Agenity has found it after a step, see net.go
	ByA2A  How = "a2a"   // it came with an answer over A2A
	Shown  How = "shown" // it came with a message to a person
)

// Level is who has it.
type Level string

const (
	Mine         Level = "me"
	Project      Level = "project"
	Organization Level = "org"
)

const (
	MostFiles = 12
	MostOne   = 10 << 20
	MostAll   = 30 << 20

	mostTitle = 120
	mostSays  = 2000

	// Of one project. A library that is full says so, and nothing is thrown out for it.
	mostArtifacts = 2000
	mostBytes     = 2 << 30
)

var (
	ErrNotThere = errors.New("this is not in the library")
	ErrFull     = fmt.Errorf("the library of this project is full: it holds %d things or %d GB. Somebody has to take something out first", mostArtifacts, mostBytes>>30)
	ErrNothing  = errors.New("there is no file in it")
	// ErrNewer says that a yes was meant for another version than the one that it would give away.
	ErrNewer = errors.New("this is not the version that is there now")
)

// Secret says that something in a file looks like a password. Nothing of it was stored.
type Secret struct{ In string }

func (s Secret) Error() string {
	return "something in " + s.In + " looks like a password, a key or the number of a card"
}

// File is one of a version.
type File struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// Version is an artifact as it was at one time.
type Version struct {
	N       int       `json:"n"`
	At      time.Time `json:"at"`
	By      string    `json:"by,omitempty"` // the lasting ID of the agent
	From    string    `json:"from"`         // its name then
	Program string    `json:"program"`      // claude-code, codex, opencode, …
	How     How       `json:"how"`
	Path    string    `json:"path,omitempty"` // where its first file lay at the agent
	Says    string    `json:"says,omitempty"` // what the agent said about it
	Message string    `json:"message,omitempty"`
	Ticket  int       `json:"ticket,omitempty"`
	Kind    Kind      `json:"kind"`
	Files   []File    `json:"files"`
	Look    Look      `json:"look"`
}

// Wants is that somebody wants it to go up.
type Wants struct {
	To     Level     `json:"to"`
	Person string    `json:"person,omitempty"`
	At     time.Time `json:"at"`
	// Version is the one that shall go to everybody in place of the one that they have, 0 while they have none.
	Version int `json:"version,omitempty"`
}

// Artifact is one thing with all its versions. What stands here of a version is that of the current one.
type Artifact struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Kind     Kind      `json:"kind"`
	Level    Level     `json:"level"`
	Team     string    `json:"team"`             // what its project is called
	Repo     string    `json:"repo,omitempty"`   // and its repository
	Person   string    `json:"person,omitempty"` // whose it is, or who had it made, "" for the first person
	Ticket   int       `json:"ticket,omitempty"`
	By       string    `json:"by,omitempty"`
	From     string    `json:"from"`
	Program  string    `json:"program"`
	How      How       `json:"how"`
	Asked    bool      `json:"asked"`            // a person has asked for it, and is told
	Closed   bool      `json:"closed,omitempty"` // as in New, until its person says where it stays
	Stays    string    `json:"stays"`            // "" as long as nobody has said it
	Version  int       `json:"version"`
	Versions int       `json:"versions"`
	Last     int       `json:"last"` // the number of the newest one: a number comes only once
	Made     time.Time `json:"made"`
	Changed  time.Time `json:"changed"`
	Where    string    `json:"where,omitempty"` // in its repository, once it was kept for the project
	Link     string    `json:"link,omitempty"`
	Wants    *Wants    `json:"wants,omitempty"`
	Away     bool      `json:"away,omitempty"`   // put away by its person: a search still finds it
	Sorted   string    `json:"sorted,omitempty"` // the last yes that has moved it, see Yes
	Look     Look      `json:"look"`

	bytes int64
	path  string
	left  time.Time
}

// Offered is the version that a yes to everybody is about.
func (a Artifact) Offered() int {
	if a.Wants != nil && a.Wants.Version > 0 {
		return a.Wants.Version
	}
	return a.Version
}

// Waits says that a person was told about it and has not said yet where it shall stay. Until then nobody else sees it.
func (a Artifact) Waits() bool { return a.Asked && a.Stays == "" && a.Level == Project }

// Incoming is a file that comes.
type Incoming struct {
	Name    string
	Content []byte
}

// New is what somebody gives.
type New struct {
	Team, Repo string
	Person     string // for whom its maker works
	Ticket     int
	By, From   string
	Program    string
	How        How
	Title      string
	Kind       Kind
	Says       string
	Message    string
	Path       string
	Asked      bool
	// Closed says that its maker has read what not everybody may open (docs/adr/0029, 6d). So it waits for its person, also when
	// nobody has asked for it, and it is never a version of something that others read.
	Closed   bool
	Replaces string // the ID or the title of the one of which this is a new version
	Files    []Incoming
}

// Came is what became of it.
type Came string

const (
	First Came = "new"
	Next  Came = "version"
	Known Came = "known" // it lies here already, or a person has taken it out
)

// Query picks artifacts, see persistence.LibraryQuery.
type Query = persistence.LibraryQuery

// Private is where something lies that a person has for themselves alone.
type Private interface {
	// Takes keeps one more version. A version that is there already is no error.
	Takes(person string, a Artifact, v Version, files [][]byte) error
}

// Library is all of it.
type Library struct {
	dir     string
	store   persistence.LibraryRepository
	private Private
	news    func()
	now     func() time.Time
	Limits  limits.Reads                          // of the work. It is set before anybody uses the library
	PDF     func(team string) (pdf.Reader, error) // who reads PDF files, see memory.PDFs. It is set then too

	mu sync.Mutex // one change at a time
}

func (l *Library) pdfs(team string) memory.PDFs {
	if l.PDF == nil {
		return nil
	}
	return func() (pdf.Reader, error) { return l.PDF(team) }
}

// Open gives the library of a state folder. news is called after each change.
func Open(state string, store persistence.LibraryRepository, private Private, news func()) *Library {
	if news == nil {
		news = func() {}
	}
	return &Library{dir: filepath.Join(state, "library"), store: store, private: private, news: news, now: time.Now}
}

func (l *Library) folder(id string, n int) string {
	return filepath.Join(l.dir, id, strconv.Itoa(n))
}

func sumOf(files []Incoming) string {
	h := sha256.New()
	for _, f := range files {
		is := sha256.Sum256(f.Content)
		fmt.Fprintf(h, "%s\x00%x\x00", filepath.Base(f.Name), is)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// holdsSecret looks at the words of a file as the search reads them, and at the rest of it, as the scripts of a page, for keys.
// A key is found by its letters however the rest is written: without its zeros a text in UTF-16 has the letters of one in UTF-8.
func holdsSecret(ctx context.Context, by memory.PDFs, name string, content []byte) bool {
	if memory.HasSecret(ctx, by, name, content) {
		return true
	}
	bare := string(bytes.ReplaceAll(content, []byte{0}, nil))
	if credential.Key(bare) {
		return true
	}
	wide := bytes.HasPrefix(content, []byte{0xff, 0xfe}) || bytes.HasPrefix(content, []byte{0xfe, 0xff})
	text := wide || len(bare) == len(content) && isText(content)
	return text && !(utf8.Valid(content) && memory.Readable(name, int64(len(content)))) && credential.Written(bare)
}

// isText is whether these are the letters of some alphabet and not a picture or an archive: nothing in it steers a terminal.
func isText(content []byte) bool {
	return !bytes.ContainsFunc(content, func(r rune) bool { return r < ' ' && r != '\n' && r != '\r' && r != '\t' && r != '\f' })
}

// Add stores what somebody gives: something new, or a new version of what it replaces. The same files come in once.
func (l *Library) Add(ctx context.Context, n New) (a Artifact, came Came, err error) {
	if len(n.Files) == 0 {
		return a, "", ErrNothing
	}
	n.Asked = n.Asked || n.Closed
	n.Title, n.Says = short(plain(n.Title), mostTitle), short(strings.TrimSpace(n.Says), mostSays)
	if credential.Written(n.Title + "\n" + n.Says) {
		return a, "", Secret{"what you said about it"}
	}
	files := make([]File, len(n.Files))
	for i, f := range n.Files {
		files[i] = File{Name: f.Name, Size: int64(len(f.Content))}
	}
	names := foryou.Names(shown(files))
	if slices.ContainsFunc(names, credential.Key) {
		return a, "", Secret{"the name of a file"}
	}
	for i, f := range n.Files {
		if holdsSecret(ctx, l.pdfs(n.Team), names[i], f.Content) {
			if err := ctx.Err(); err != nil { // nobody could look in time
				return a, "", err
			}
			return a, "", Secret{names[i]}
		}
		files[i].Name = names[i]
	}
	if !slices.Contains(Kinds, n.Kind) {
		n.Kind = cmp.Or(KindOf(names[0]), Document)
	}

	title, look, small := looks(ctx, l.pdfs(n.Team), n.Kind, names[0], n.Files[0].Content)

	l.mu.Lock()
	defer l.mu.Unlock()
	sum, now := sumOf(n.Files), l.now().UTC()
	if v, there, err := l.store.SameFiles(ctx, n.Team, sum); err != nil {
		return a, "", err
	} else if there {
		a, err = l.one(ctx, v.Artifact)
		switch {
		case err != nil:
			return a, "", err
		case a.isOfAnother(n.Person):
			if n.How == ByNet {
				return Artifact{}, Known, nil
			}
		case !a.left.IsZero() && n.How != ByNet: // a person has taken it out, and now somebody gives it again: it is a new thing
		case !a.left.IsZero(), n.Closed && !a.isOnly(n.Person), !n.again(&a):
			return a, Known, nil
		default: // it was found, and now its agent says what it is
			return a, Known, l.writes(ctx, a)
		}
	}
	if a, err = l.replaces(ctx, n, title); errors.Is(err, errOfAnother) {
		return Artifact{}, Known, nil
	} else if err != nil {
		return a, "", err
	}
	if n.Closed && !a.isOnly(n.Person) {
		a = Artifact{}
	}
	v := Version{At: now, By: n.By, From: n.From, Program: n.Program, How: n.How, Path: n.Path, Says: n.Says, Message: n.Message, Ticket: n.Ticket, Kind: n.Kind, Files: files, Look: look}
	if err := l.hasRoom(ctx, n, a.ID == ""); err != nil {
		return a, "", err
	}
	if a.ID == "" {
		id, err := uuid.NewV7()
		if err != nil {
			return a, "", err
		}
		a = Artifact{ID: "art-" + id.String(), Title: n.Title, Level: Project, Team: n.Team, Repo: n.Repo, Person: n.Person, Made: now}
		if a.Title == "" {
			a.Title = short(cmp.Or(plain(title), called(names[0])), mostTitle)
		}
		came = First
	} else {
		if came = Next; n.Title != "" && a.Level != Organization {
			a.Title = n.Title
		}
		if !a.left.IsZero() {
			return a, Known, nil
		}
	}
	a.Last++
	v.N = a.Last
	if a.Level == Mine {
		return a, came, l.toPrivate(ctx, a, v, n.Files, sum)
	}
	if n.Asked && !a.Asked {
		a.Asked, a.Person = true, n.Person
	}
	a.Closed = a.Waits() && (a.Closed || n.Closed)
	a.Repo, a.Ticket, a.Away = cmp.Or(a.Repo, n.Repo), cmp.Or(n.Ticket, a.Ticket), false // somebody works on it again
	a.Versions++
	if a.Level == Organization { // everybody goes on with the one that they have, until the owner has seen this one too
		a.Wants = &Wants{To: Organization, Person: n.Person, At: now, Version: v.N}
	} else {
		a.shows(v)
		a.Changed = now
	}
	for _, f := range files {
		a.bytes += f.Size
	}
	if err := l.lays(a.ID, v.N, n.Files, small); err != nil {
		return a, "", err
	}
	change := persistence.LibraryChange{Versions: []persistence.LibraryVersionRow{{Artifact: a.ID, N: v.N, Sum: sum, Body: inJSON(v)}}}
	oldest := 0
	if a.Versions > l.Limits.Of("", limits.Versions) {
		if oldest, err = l.makesRoom(ctx, &a, &change); err != nil {
			return a, "", err
		}
	}
	change.Artifacts = []persistence.LibraryRow{a.row()}
	if err := l.store.Change(ctx, change); err != nil {
		_ = os.RemoveAll(l.folder(a.ID, v.N))
		return a, "", err
	}
	if oldest > 0 {
		_ = os.RemoveAll(l.folder(a.ID, oldest))
	}
	l.news()
	return a, came, nil
}

func shown(files []File) []foryou.File {
	all := make([]foryou.File, len(files))
	for i, f := range files {
		all[i] = foryou.File(f)
	}
	return all
}

// again takes over what is new about something that lies here already, and says whether there is any.
func (n New) again(a *Artifact) (changed bool) {
	if n.How == ByNet || a.Level == Mine {
		return false
	}
	if n.Title != "" && n.Title != a.Title && a.Level != Organization {
		a.Title, changed = n.Title, true
	}
	if n.Asked && !a.Asked {
		a.Asked, a.Person, changed = true, n.Person, true
	}
	if a.Away {
		a.Away, changed = false, true
	}
	if n.Ticket > 0 && n.Ticket != a.Ticket {
		a.Ticket, changed = n.Ticket, true
	}
	return changed
}

// shows makes this version the current one.
func (a *Artifact) shows(v Version) {
	a.Version, a.Kind, a.Look, a.By, a.From, a.Program, a.How, a.path = v.N, v.Kind, v.Look, v.By, v.From, v.Program, v.How, v.Path
}

// replaces finds the one of which this is a new version, an empty one when it is something new.
//
// What waits for somebody else, or is theirs, gets no version from an agent of another person, and that agent does not learn
// that it is there. What the net finds of it stays out: the same folder would show it to everybody.
func (l *Library) replaces(ctx context.Context, n New, title string) (a Artifact, err error) {
	if n.Replaces != "" {
		for _, q := range []Query{{ID: n.Replaces, Any: true}, {Exactly: n.Replaces, Agent: n.By}, {Exactly: n.Replaces}} { // its own first
			q.Teams, q.Limit = []string{n.Team}, 1
			if all, err := l.store.Artifacts(ctx, q); err != nil {
				return a, err
			} else if len(all) > 0 {
				if a, err := ofRow(all[0]); err != nil || !a.isOfAnother(n.Person) {
					return a, err
				}
			}
		}
		return a, ErrNotThere
	}
	if n.Path == "" {
		return a, nil
	}
	for _, path := range []string{n.Path, hidden(n.Path)} {
		all, err := l.store.Artifacts(ctx, Query{Path: path, Teams: []string{n.Team}, Any: n.How == ByNet, Limit: 20})
		if err != nil {
			return a, err
		}
		for _, row := range all { // two agents can each have a report.html, unless both work on one ticket
			if row.Agent != n.By && (n.Ticket == 0 || row.Ticket != n.Ticket) {
				continue
			}
			if a, err := ofRow(row); err != nil || !a.isOfAnother(n.Person) {
				return a, err
			} else if n.How == ByNet {
				return Artifact{}, errOfAnother
			}
		}
	}
	// Agents write report-2.html beside report.html. What the net finds from one agent with the title it had before is the same thing.
	if title = short(plain(title), mostTitle); n.How == ByNet && title != "" && n.By != "" {
		if all, err := l.store.Artifacts(ctx, Query{Exactly: title, Agent: n.By, Kind: string(n.Kind), Teams: []string{n.Team}, Any: true, Limit: 1}); err != nil || len(all) > 0 {
			if err != nil {
				return a, err
			}
			if a, err := ofRow(all[0]); err != nil || !a.isOfAnother(n.Person) {
				return a, err
			}
			return Artifact{}, errOfAnother
		}
	}
	return a, nil
}

var errOfAnother = errors.New("it waits for somebody else, or is theirs")

func (a Artifact) isOfAnother(person string) bool {
	return (a.Level == Mine || a.Waits()) && a.Person != person
}

// isOnly says that this person sees it and nobody else.
func (a Artifact) isOnly(person string) bool {
	return (a.Level == Mine || a.Waits()) && a.Person == person
}

// hasRoom counts what comes too, whether it is a new thing or one more version.
func (l *Library) hasRoom(ctx context.Context, n New, isNew bool) error {
	counts, err := l.store.Tally(ctx, Query{Teams: []string{n.Team}})
	if err != nil {
		return err
	}
	things, size := 0, int64(0)
	for _, c := range counts {
		things, size = things+c.Count, size+c.Bytes
	}
	for _, f := range n.Files {
		size += int64(len(f.Content))
	}
	if isNew && things >= mostArtifacts || size > mostBytes {
		return ErrFull
	}
	return nil
}

// makesRoom lets the oldest version go that is neither the first nor the one of now.
func (l *Library) makesRoom(ctx context.Context, a *Artifact, c *persistence.LibraryChange) (n int, err error) {
	all, err := l.Versions(ctx, a.ID)
	if err != nil {
		return 0, err
	}
	for _, v := range all[min(1, len(all)):] {
		if v.N != a.Version {
			c.Forget = append(c.Forget, persistence.LibraryVersionRow{Artifact: a.ID, N: v.N})
			a.Versions--
			for _, f := range v.Files {
				a.bytes -= f.Size
			}
			return v.N, nil
		}
	}
	return 0, nil
}

// lays writes the files of a version: all of them, or none.
func (l *Library) lays(id string, n int, files []Incoming, small []byte) (err error) {
	to := l.folder(id, n)
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	in, err := os.MkdirTemp(l.dir, ".comes-")
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(in)
		}
	}()
	for i, f := range files {
		if err := os.WriteFile(filepath.Join(in, strconv.Itoa(i)), f.Content, 0o600); err != nil {
			return err
		}
	}
	if small != nil {
		if err := os.WriteFile(filepath.Join(in, "small"), small, 0o600); err != nil {
			return err
		}
	}
	_ = os.RemoveAll(to) // of a write that was cut off: no row knows it
	return os.Rename(in, to)
}

func inJSON(v any) []byte {
	b, _ := json.Marshal(v) // there is nothing in it that has no JSON
	return b
}

func (a Artifact) row() persistence.LibraryRow {
	r := persistence.LibraryRow{ID: a.ID, Team: a.Team, Level: string(a.Level), Person: a.Person, Waits: a.Waits(), Ticket: a.Ticket, Agent: a.By, Program: a.Program,
		Kind: string(a.Kind), Title: a.Title, Path: a.path, Changed: a.Changed.UnixNano(), Bytes: a.bytes, Body: inJSON(a)}
	if a.Wants != nil {
		r.Wants = string(a.Wants.To)
	}
	if !a.left.IsZero() {
		r.Left = a.left.UnixNano()
	}
	r.Away = a.Away
	return r
}

func ofRow(r persistence.LibraryRow) (a Artifact, err error) {
	if err := json.Unmarshal(r.Body, &a); err != nil {
		return a, fmt.Errorf("the artifact %s cannot be read: %w", r.ID, err)
	}
	a.bytes, a.path = r.Bytes, r.Path
	if r.Left > 0 {
		a.left = time.Unix(0, r.Left).UTC()
	}
	return a, nil
}

func (l *Library) writes(ctx context.Context, a Artifact) error {
	err := l.store.Change(ctx, persistence.LibraryChange{Artifacts: []persistence.LibraryRow{a.row()}})
	if err == nil {
		l.news()
	}
	return err
}

// one is an artifact, also one that has left.
func (l *Library) one(ctx context.Context, id string) (a Artifact, err error) {
	all, err := l.store.Artifacts(ctx, Query{ID: id, Any: true, Limit: 1})
	if err != nil {
		return a, err
	}
	if id == "" || len(all) == 0 {
		return a, ErrNotThere
	}
	return ofRow(all[0])
}

// One is an artifact that is here. What a person has for themselves is not: only their own part has it.
func (l *Library) One(ctx context.Context, id string) (Artifact, error) {
	a, err := l.one(ctx, id)
	if err == nil && (!a.left.IsZero() || a.Level == Mine) {
		return Artifact{}, ErrNotThere
	}
	return a, err
}

// List returns those that the question picks out, the last changed first, without what persons have for themselves.
func (l *Library) List(ctx context.Context, q Query) ([]Artifact, error) {
	all := []Artifact{}
	rows, err := l.store.Artifacts(ctx, notMine(q))
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		a, err := ofRow(r)
		if err != nil {
			return nil, err
		}
		all = append(all, a)
	}
	return all, nil
}

// Tally counts the same ones by kind and program.
func (l *Library) Tally(ctx context.Context, q Query) ([]persistence.LibraryCount, error) {
	return l.store.Tally(ctx, notMine(q))
}

func notMine(q Query) Query {
	if q.Level == "" || q.Level == string(Mine) {
		q.NotMine = true
	}
	return q
}

// Versions are those of one, the first one first.
func (l *Library) Versions(ctx context.Context, id string) ([]Version, error) {
	rows, err := l.store.Versions(ctx, id)
	if err != nil {
		return nil, err
	}
	all := make([]Version, len(rows))
	for i, r := range rows {
		if err := json.Unmarshal(r.Body, &all[i]); err != nil {
			return nil, fmt.Errorf("a version of the artifact %s cannot be read: %w", id, err)
		}
	}
	return all, nil
}

// File opens one of a version, with its name.
func (l *Library) File(ctx context.Context, id string, n, k int) (*os.File, string, error) {
	all, err := l.Versions(ctx, id)
	if err != nil {
		return nil, "", err
	}
	i := slices.IndexFunc(all, func(v Version) bool { return v.N == n })
	if i < 0 || k < 0 || k >= len(all[i].Files) {
		return nil, "", fs.ErrNotExist
	}
	f, err := os.Open(filepath.Join(l.folder(id, n), strconv.Itoa(k)))
	return f, all[i].Files[k].Name, err
}

// Small is the small picture of a version.
func (l *Library) Small(ctx context.Context, id string, n int) (*os.File, error) {
	if a, err := l.one(ctx, id); err != nil || !a.left.IsZero() {
		return nil, cmp.Or(err, fs.ErrNotExist)
	}
	return os.Open(filepath.Join(l.folder(id, n), "small"))
}

// Contents are all files of a version.
func (l *Library) Contents(id string, v Version) (all [][]byte, err error) {
	for k := range v.Files {
		content, err := os.ReadFile(filepath.Join(l.folder(id, v.N), strconv.Itoa(k)))
		if err != nil {
			return nil, err
		}
		all = append(all, content)
	}
	return all, nil
}

// changes writes one that is here in another form.
func (l *Library) changes(ctx context.Context, id string, how func(*Artifact) error) (a Artifact, err error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if a, err = l.One(ctx, id); err != nil {
		return a, err
	}
	if err := how(&a); err != nil {
		return a, err
	}
	return a, l.writes(ctx, a)
}

// Stays notes that somebody has said that it stays with the project, and where it lies in its repository, if it does.
func (l *Library) Stays(ctx context.Context, id, where, link string) (Artifact, error) {
	return l.changes(ctx, id, func(a *Artifact) error {
		a.Stays, a.Where, a.Link = string(Project), cmp.Or(where, a.Where), cmp.Or(link, a.Link)
		return nil
	})
}

// Shows makes another version the current one.
func (l *Library) Shows(ctx context.Context, id string, n int) (Artifact, error) {
	return l.changes(ctx, id, func(a *Artifact) error {
		if err := l.turnsTo(ctx, a, n); err != nil {
			return err
		}
		if a.Wants != nil && a.Wants.Version == n {
			a.Wants = nil
		}
		return nil
	})
}

func (l *Library) turnsTo(ctx context.Context, a *Artifact, n int) error {
	all, err := l.Versions(ctx, a.ID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(all, func(v Version) bool { return v.N == n })
	if i < 0 {
		return ErrNotThere
	}
	a.shows(all[i])
	a.Changed = l.now().UTC()
	return nil
}

// Asks notes that a person wants it to go up. The owner there says yes, see Raises.
func (l *Library) Asks(ctx context.Context, id, person string, to Level) (Artifact, error) {
	return l.changes(ctx, id, func(a *Artifact) error {
		if a.Wants == nil && a.Level != to {
			a.Wants = &Wants{To: to, Person: person, At: l.now().UTC()}
		}
		return nil
	})
}

// Raises gives this version of it to everybody, once somebody wanted that, or says no to that wish. Whoever says yes has seen
// version n: when another one is there meanwhile, it is not given.
func (l *Library) Raises(ctx context.Context, id string, to Level, n int, yes bool) (Artifact, error) {
	return l.changes(ctx, id, func(a *Artifact) error {
		if !yes {
			a.Wants = nil
			return nil
		}
		if n != a.Offered() {
			return ErrNewer
		}
		if a.Level == to {
			if err := l.turnsTo(ctx, a, n); err != nil {
				return err
			}
		}
		a.Wants, a.Level, a.Stays = nil, to, string(Project)
		return nil
	})
}

// Offers asks that everybody gets version n of what they have already.
func (l *Library) Offers(ctx context.Context, id, person string, n int) (Artifact, error) {
	return l.changes(ctx, id, func(a *Artifact) error {
		if there, err := l.Versions(ctx, id); err != nil {
			return err
		} else if !slices.ContainsFunc(there, func(v Version) bool { return v.N == n }) {
			return ErrNotThere
		}
		a.Wants = &Wants{To: Organization, Person: person, At: l.now().UTC(), Version: n}
		return nil
	})
}

// Takes gives it with all its versions to a person for themselves. What stays here is only its ID, so that its next version
// finds the way there.
func (l *Library) Takes(ctx context.Context, id, person string) (a Artifact, err error) {
	if l.private == nil {
		return a, errors.New("nothing can be kept for one person here")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if a, err = l.One(ctx, id); err != nil {
		return a, err
	}
	all, err := l.Versions(ctx, id)
	if err != nil {
		return a, err
	}
	a.Level, a.Person, a.Stays, a.Wants = Mine, person, string(Mine), nil
	for _, v := range all {
		files, err := l.Contents(id, v)
		if err == nil {
			err = l.private.Takes(person, a, v, files)
		}
		if err != nil {
			return a, err
		}
	}
	if err := l.blanks(ctx, a); err != nil {
		return a, err
	}
	l.news()
	return a, os.RemoveAll(filepath.Join(l.dir, id))
}

// blanks takes out of a row and its versions what says what it is. What stays knows the same files again, and the same path.
func (l *Library) blanks(ctx context.Context, a Artifact) error {
	rows, err := l.store.Versions(ctx, a.ID)
	if err != nil {
		return err
	}
	c := persistence.LibraryChange{Artifacts: []persistence.LibraryRow{a.blank().row()}}
	for _, v := range rows {
		c.Versions = append(c.Versions, blankVersion(a.ID, v.N, v.Sum))
	}
	return l.store.Change(ctx, c)
}

func blankVersion(id string, n int, sum string) persistence.LibraryVersionRow {
	return persistence.LibraryVersionRow{Artifact: id, N: n, Sum: sum, Body: inJSON(Version{N: n})}
}

func (a Artifact) blank() Artifact {
	return Artifact{ID: a.ID, Level: a.Level, Team: a.Team, Person: a.Person, By: a.By, Stays: a.Stays, Version: a.Version, Last: a.Last, Changed: a.Changed, path: hidden(a.path), left: a.left}
}

// hidden is a path that nobody can read, and that is the same for the same one.
func hidden(path string) string {
	if path == "" || strings.HasPrefix(path, "#") {
		return path
	}
	sum := sha256.Sum256([]byte(path))
	return "#" + hex.EncodeToString(sum[:12])
}

// Left says that somebody has taken it out.
func (a Artifact) Left() bool { return !a.left.IsZero() }

func (l *Library) toPrivate(ctx context.Context, a Artifact, v Version, files []Incoming, sum string) error {
	contents := make([][]byte, len(files))
	for i, f := range files {
		contents[i] = f.Content
	}
	a.shows(v)
	a.Title, a.Changed = cmp.Or(a.Title, called(v.Files[0].Name)), v.At
	if l.private == nil {
		return ErrNotThere
	}
	if err := l.private.Takes(a.Person, a, v, contents); err != nil {
		return err
	}
	err := l.store.Change(ctx, persistence.LibraryChange{Artifacts: []persistence.LibraryRow{a.blank().row()}, Versions: []persistence.LibraryVersionRow{blankVersion(a.ID, v.N, sum)}})
	if err == nil {
		l.news()
	}
	return err
}

// Leaves takes it out. The net does not bring it back, and its files go some days later.
func (l *Library) Leaves(ctx context.Context, id string) (Artifact, error) {
	return l.changes(ctx, id, func(a *Artifact) error {
		a.left, a.Wants = l.now().UTC(), nil
		return nil
	})
}

// Forgets takes the way to something away that a person had for themselves and has thrown out.
func (l *Library) Forgets(ctx context.Context, id string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	a, err := l.one(ctx, id)
	if errors.Is(err, ErrNotThere) || err == nil && a.Level != Mine {
		return nil
	}
	if err != nil {
		return err
	}
	a.left = l.now().UTC()
	return l.writes(ctx, a)
}

// ProjectEnds takes everything out of a project that is gone, but for what everybody has.
func (l *Library) ProjectEnds(ctx context.Context, team string) error {
	all, err := l.List(ctx, Query{Teams: []string{team}, Level: string(Project)})
	for _, a := range all {
		_, no := l.Leaves(ctx, a.ID)
		err = errors.Join(err, no)
	}
	return err
}

// InNoProject says whether an artifact lies in no project. Then it is only seen by the person for whom it was made.
func (a Artifact) InNoProject() bool { return slices.Contains(persistence.NoProject, a.Team) }

// Teams are the projects of which something is here.
func (l *Library) Teams(ctx context.Context) ([]string, error) { return l.store.Teams(ctx) }

// Renamed gives everything of a project to its new name, also what has left: it does not come back then.
func (l *Library) Renamed(ctx context.Context, from, to string) error {
	return l.all(ctx, Query{Teams: []string{from}, Any: true}, func(a *Artifact) bool { a.Team = to; return true })
}

// Becomes is for a person who has another ID from now on.
func (l *Library) Becomes(ctx context.Context, was, now string) error {
	return l.sorts(ctx, Query{Whose: &was, Any: true}, func(a *Artifact) (changed bool) {
		if a.Person == was {
			a.Person, changed = now, true
		}
		if a.Wants != nil && a.Wants.Person == was {
			a.Wants.Person, changed = now, true
		}
		return changed
	}, func(c *persistence.LibraryChange) error { return l.yesesBecome(ctx, was, now, c) })
}

// NobodySays is for a person who is not in some projects any more. What they were asked about stays with the project, and
// waits for nobody. What only they may read leaves.
func (l *Library) NobodySays(ctx context.Context, person string, in func(team string) bool) error {
	return l.all(ctx, Query{Whose: &person, Waits: true}, func(a *Artifact) bool {
		if a.Person != person || !in(a.Team) {
			return false
		}
		if a.Closed {
			a.left = l.now().UTC()
		}
		a.Asked = false
		return true
	})
}

// all changes those that a question picks out in one step. When they were changed last stays as it is.
func (l *Library) all(ctx context.Context, q Query, how func(*Artifact) bool) error {
	return l.sorts(ctx, q, how, func(*persistence.LibraryChange) error { return nil })
}

// sorts is all with what is written in the same step.
func (l *Library) sorts(ctx context.Context, q Query, how func(*Artifact) bool, also func(*persistence.LibraryChange) error) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	rows, err := l.store.Artifacts(ctx, q)
	if err != nil {
		return err
	}
	var c persistence.LibraryChange
	for _, r := range rows {
		a, err := ofRow(r)
		if err != nil {
			return err
		}
		if how(&a) {
			c.Artifacts = append(c.Artifacts, a.row())
		}
	}
	if err := also(&c); err != nil {
		return err
	}
	if len(c.Artifacts)+len(c.Yeses)+len(c.Undone) == 0 {
		return nil
	}
	if err := l.store.Change(ctx, c); err != nil {
		return err
	}
	l.news()
	return nil
}

// Sweep removes the files of what has left some days ago with what says what it was, and files that no row knows.
func (l *Library) Sweep(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	rows, err := l.store.Artifacts(ctx, Query{Any: true})
	if err != nil {
		return err
	}
	stays := map[string]bool{}
	for _, r := range rows {
		stays[r.ID] = r.Left == 0 || l.now().Sub(time.Unix(0, r.Left)) < l.Limits.Long("", limits.LibraryKept)
		if stays[r.ID] || r.Title == "" {
			continue
		}
		a, err := ofRow(r)
		if err == nil {
			err = l.blanks(ctx, a)
		}
		if err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(l.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	for _, e := range entries {
		if is, no := e.Info(); no == nil && !stays[e.Name()] && l.now().Sub(is.ModTime()) > time.Hour {
			err = errors.Join(err, os.RemoveAll(filepath.Join(l.dir, e.Name())))
		}
	}
	return err
}
