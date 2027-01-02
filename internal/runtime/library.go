package runtime

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/artifacts"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/own"
)

// What agents make for persons (docs/adr/0068) comes from here into the library: an agent hands it in (Makes), or the net
// finds it after a step. Who has made it, for whom, for which ticket and with which program is decided here, and nothing of
// it comes from what an agent sends.

// Artifacts is what agents have made here, nil without a database.
func (r *Runtime) Artifacts() *artifacts.Library { return r.library }

// OnArtifacts connects the pages: they hear when something has changed.
func (r *Runtime) OnArtifacts(news func()) { r.libraryNews.Store(&news) }

func (r *Runtime) opensLibrary(state string) {
	r.library = artifacts.Open(state, r.store.Library(), forOne{r}, func() {
		if news := r.libraryNews.Load(); news != nil {
			(*news)()
		}
	})
	r.library.Limits, r.library.PDF = r.Limit, r.PDFTool
}

// libraryFollows tells the library what has changed about a project or a person. What goes wrong there changes nothing of that.
func (r *Runtime) libraryFollows(what string, how func(context.Context, *artifacts.Library) error) {
	if r.library == nil {
		return
	}
	if err := how(context.Background(), r.library); err != nil {
		fmt.Fprintf(os.Stderr, "[artifacts] %s: %v\n", what, err)
	}
}

// Made is what an agent hands in.
type Made struct {
	Files    []string // as it names them, from where it works
	Title    string
	Kind     artifacts.Kind
	Ticket   int // 0 for the one at which it works
	Says     string
	Replaces string // the ID or the title of what this is a new version of
	Asked    bool   // a person has asked for it
	Message  string // the ID of the one with which it came
	How      artifacts.How
}

var ErrNoLibrary = errors.New("artifacts are kept in the database, and there is none here")

// Makes takes something in that an agent has made. not are the files that did not come, each with the reason.
func (r *Runtime) Makes(ctx context.Context, agent string, m Made) (a artifacts.Artifact, came artifacts.Came, not []string, err error) {
	if r.library == nil {
		return a, "", nil, ErrNoLibrary
	}
	ctx, cancel := context.WithTimeout(ctx, showTime)
	defer cancel()
	files, not, err := r.brings(ctx, agent, m.Files)
	if err != nil || len(files) == 0 {
		return a, "", not, cmp.Or(err, artifacts.ErrNothing)
	}
	if len(files) == 1 {
		files = r.withWhatItNeeds(ctx, agent, files)
	}
	n := r.madeBy(agent)
	n.How, n.Title, n.Kind, n.Says, n.Replaces, n.Asked, n.Message = cmp.Or(m.How, artifacts.ByTool), m.Title, m.Kind, m.Says, m.Replaces, m.Asked, m.Message
	n.Ticket, n.Path, n.Files = cmp.Or(m.Ticket, n.Ticket), files[0].Name, files
	a, came, err = r.adds(ctx, agent, n)
	return a, came, not, err
}

// ErrOthersRead is for an agent that has read what the person for whom it works may not open.
var ErrOthersRead = errors.New("you have read documents that the person you work for may not open, so nothing that you make goes into the Library")

// adds puts it into the Library. No program sees whether the words of a document that not everybody may open are in it, so what an
// agent with the mark of only.go hands in is seen by its person alone until they say where it stays, and the net takes nothing of it.
func (r *Runtime) adds(ctx context.Context, agent string, n artifacts.New) (a artifacts.Artifact, came artifacts.Came, err error) {
	if persons, only := r.OnlyFor(agent); only {
		switch {
		case n.How == artifacts.ByNet:
			return a, artifacts.Known, nil
		case !slices.Contains(persons, n.Person):
			return a, "", ErrOthersRead
		}
		n.Closed = true
	}
	return r.library.Add(ctx, n)
}

// madeBy is all that Agenity knows itself about what this agent makes now.
func (r *Runtime) madeBy(agent string) artifacts.New {
	is, _ := r.Standing(agent)
	n := artifacts.New{Team: is.Team, Repo: r.TicketRepo(is), Person: r.forWhom(agent), By: is.id, From: agent, Ticket: r.TicketNow(agent)}
	r.mu.Lock()
	if d := r.wantedLocked(agent); d != nil {
		n.Program = d.spec.AgentSlug
	}
	r.mu.Unlock()
	return n
}

// TakesIn takes files in that a service has given this agent.
func (r *Runtime) TakesIn(ctx context.Context, agent, title, says string, files []artifacts.Incoming) (a artifacts.Artifact, err error) {
	if r.library == nil {
		return a, ErrNoLibrary
	}
	n := r.madeBy(agent)
	n.How, n.Title, n.Says, n.Path, n.Files = artifacts.ByTool, title, says, files[0].Name, files
	a, _, err = r.adds(ctx, agent, n)
	return a, err
}

// Brought is what an automation has got from an agent that Agenity has not started, or has written itself.
type Brought struct {
	Repo, Person      string // of the automation
	By, From, Program string // By is the same for all that one automation brings: a file with the same name is the next version
	How               artifacts.How
	Title, Says       string
	Message           string
	Asked             bool
	Files             []artifacts.Incoming
}

// Brings takes it into the library of the project that has this repository.
func (r *Runtime) Brings(ctx context.Context, b Brought) (a artifacts.Artifact, came artifacts.Came, err error) {
	team := r.projectAt(b.Repo)
	switch {
	case r.library == nil:
		return a, "", ErrNoLibrary
	case team == "":
		return a, "", errors.New("nobody works in this project now, so nobody would find it")
	case len(b.Files) == 0:
		return a, "", artifacts.ErrNothing
	}
	return r.library.Add(ctx, artifacts.New{Team: team, Repo: b.Repo, Person: b.Person, By: b.By, From: b.From, Program: b.Program, How: b.How, Title: b.Title, Says: b.Says, Message: b.Message, Asked: b.Asked, Path: b.Files[0].Name, Files: b.Files})
}

// projectAt is the project whose agents work in a repository, "" when none do.
func (r *Runtime) projectAt(repo string) string {
	r.mu.Lock()
	all := slices.Collect(maps.Values(r.desired))
	r.mu.Unlock()
	slices.SortFunc(all, func(a, b *desired) int { return strings.Compare(a.id, b.id) })
	for _, d := range all {
		if at := r.repoOf(d); at != "" && d.spec.Team != "" && RepoAddress(at) == RepoAddress(repo) {
			return d.spec.Team
		}
	}
	return ""
}

// brings copies files of an agent, as many as go into one version. not are the ones that did not come, each with the reason.
func (r *Runtime) brings(ctx context.Context, agent string, paths []string) (files []artifacts.Incoming, not []string, err error) {
	var all int64
	for n, at := range paths {
		if n == artifacts.MostFiles {
			not = append(not, fmt.Sprintf("%s and what comes after it: at most %d files go together", at, artifacts.MostFiles))
			break
		}
		f, err := r.bringsOne(ctx, agent, at, artifacts.MostAll-all)
		switch {
		case errors.Is(err, ErrNoSuchFile):
			not = append(not, at+": there is no such file in your folder")
		case errors.Is(err, ErrTooBig):
			not = append(not, fmt.Sprintf("%s: too big, one file has at most %d MB and all together %d MB", at, artifacts.MostOne>>20, artifacts.MostAll>>20))
		case err != nil:
			not = append(not, fmt.Sprintf("%s: %v", at, err))
		default:
			files, all = append(files, f), all+int64(len(f.Content))
		}
	}
	return files, not, ctx.Err()
}

func (r *Runtime) bringsOne(ctx context.Context, agent, file string, room int64) (artifacts.Incoming, error) {
	return r.bringsFrom(ctx, agent, "show", file, room)
}

// bringsFrom asks the script for one file: "show" for one of its folder, "there" for one that lies beside the work.
func (r *Runtime) bringsFrom(ctx context.Context, agent, what, file string, room int64) (f artifacts.Incoming, err error) {
	if file == "" || len(file) > 4096 || strings.ContainsRune(file, 0) {
		return f, ErrNoSuchFile
	}
	var b bytes.Buffer
	err = r.give(ctx, agent, what, file, func(called string, size int64) io.Writer {
		if f.Name = called; size > artifacts.MostOne || size > room {
			return tooBig{}
		}
		return &b
	})
	f.Content = b.Bytes()
	return f, err
}

// withWhatItNeeds adds to a page the pictures and styles that lie beside it, as far as they are there.
func (r *Runtime) withWhatItNeeds(ctx context.Context, agent string, files []artifacts.Incoming) []artifacts.Incoming {
	page := files[0]
	if artifacts.KindOf(page.Name) != artifacts.Page {
		return files
	}
	room := artifacts.MostAll - int64(len(page.Content))
	for _, at := range artifacts.Beside(page.Name, page.Content) {
		if f, err := r.bringsOne(ctx, agent, at, room); err == nil && f.Name == at {
			files, room = append(files, f), room-int64(len(f.Content))
		}
	}
	return files
}

// ─── the net ─────────────────────────────────────────────────────

const (
	netTime = 2 * time.Minute
	netLate = 5 * time.Second // the note that a turn has begun can come a moment after its first file
)

// besideWork stands before the name of a file that lies in one of the folders for what an agent makes, and not in its own.
const besideWork = "beside:"

// castsLocked looks after a turn at what is new in the folder of the agent. It is only for what nobody has handed in, so
// nothing waits for it and nobody hears of it. The caller holds mu.
func (r *Runtime) castsLocked(d *desired, since time.Time) {
	if r.library == nil || d.spec.Team == trialTeam || d.spec.itself || d.spec.seat != nil || d.spec.AgentSlug == "" || d.spec.AgentSlug == "bash" || r.info[r.byName[d.spec.Name]] == nil {
		return
	}
	go r.casts(d.spec.Name, since.Add(-netLate))
}

func (r *Runtime) casts(agent string, since time.Time) (took []artifacts.Artifact) {
	r.netLine <- struct{}{}
	defer func() { <-r.netLine }()
	ctx, cancel := context.WithTimeout(context.Background(), netTime)
	defer cancel()
	all, err := r.newFiles(ctx, agent, since, !r.sharedHome())
	if err != nil {
		return nil // the agent is gone, or its folder is: what it has made for somebody it can hand in
	}
	for _, file := range artifacts.ByName(all) {
		what, name := "show", file
		if at, is := strings.CutPrefix(file, besideWork); is {
			what, name = "there", at
		}
		f, err := r.bringsFrom(ctx, agent, what, name, artifacts.MostAll)
		if err != nil || !artifacts.ByContent(file, f.Content, since) {
			continue
		}
		n := r.madeBy(agent)
		n.How, n.Path = artifacts.ByNet, f.Name
		if what == "there" {
			n.Path, n.Files = file, []artifacts.Incoming{f}
		} else {
			n.Files = r.withWhatItNeeds(ctx, agent, []artifacts.Incoming{f})
		}
		a, came, err := r.adds(ctx, agent, n)
		var secret artifacts.Secret
		switch {
		case errors.As(err, &secret), errors.Is(err, artifacts.ErrFull):
		case err != nil:
			fmt.Fprintf(os.Stderr, "[artifacts] a file that was found after a step was not kept: %v\n", err)
		case came != artifacts.Known:
			took = append(took, a)
			if !a.Waits() {
				continue
			}
			if files, is, err := r.ofArtifact(ctx, a); err == nil { // else the message shows the version before
				r.forYou.Follows(files, *is)
			}
		}
	}
	return took
}

// newFiles are those that lie at an agent since then, with an ending that the net can take. alone says that its home is its own:
// else others lay their things there too, and nobody knows whose they are.
func (r *Runtime) newFiles(ctx context.Context, agent string, since time.Time, alone bool) (all []artifacts.NewFile, err error) {
	_, info := r.Get(agent)
	if info == nil {
		return nil, ErrNoPlace
	}
	var ends []string
	for _, e := range artifacts.Endings {
		ends = append(ends, e[1:])
	}
	whose := ""
	if alone {
		whose = "alone"
	}
	answer, err := r.look(ctx, info, "made", since.UTC().Format("200601021504.05")+" "+strconv.FormatInt(since.Unix(), 10)+"\n"+strings.Join(ends, "|")+"\n"+whose+"\n")
	if err != nil {
		return nil, err
	}
	for line := range strings.Lines(string(answer["made"].bytes)) {
		how, file, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		switch how {
		case "commit", "new":
			all = append(all, artifacts.NewFile{Path: path.Clean(file), Committed: how == "commit"})
		case "beside":
			all = append(all, artifacts.NewFile{Path: besideWork + file})
		}
	}
	return all, nil
}

// ─── what one person has for themselves ──────────────────────────

// forOne lays it into their own place (docs/adr/0042), where nobody else can open it.
type forOne struct{ r *Runtime }

func (p forOne) Takes(person string, a artifacts.Artifact, v artifacts.Version, contents [][]byte) error {
	o := p.r.Own()
	if o == nil {
		return errors.New("nothing can be kept for one person here")
	}
	files := make([]own.File, len(v.Files))
	for i, f := range v.Files {
		files[i] = own.File{Name: f.Name}
	}
	return o.Adds(person, a.ID, files, contents, func(t *own.Thing) bool {
		held, _ := HeldIn(*t)
		if slices.ContainsFunc(held.All, func(o artifacts.Version) bool { return o.N == v.N }) {
			return false
		}
		if held.Is.ID == "" {
			held.Is = a
		}
		held.All, held.Begins = append(held.All, v), append(held.Begins, len(t.Files))
		held.Is.Title, held.Is.Last, held.Is.Versions = cmp.Or(a.Title, held.Is.Title), max(held.Is.Last, v.N), len(held.All)
		if v.At.After(held.Is.Changed) {
			held.Is.Changed = v.At
		}
		// All of it comes over at once, and another one than the last can be the current one.
		if !held.shows(a.Version) {
			held.shows(v.N)
		}
		held.lies(t)
		return true
	})
}

// Held is how one lies there: with all its versions, and with which file each begins.
type Held struct {
	Is     artifacts.Artifact  `json:"is"`
	All    []artifacts.Version `json:"all"`
	Begins []int               `json:"begins"`
}

// HeldIn reads it out of what a person has kept, false for something that came there before there were artifacts.
func HeldIn(t own.Thing) (h Held, is bool) {
	is = len(t.Artifact) > 0 && json.Unmarshal(t.Artifact, &h) == nil && h.Is.ID == t.ID && len(h.Begins) == len(h.All)
	if !is {
		return Held{}, false
	}
	h.Is.Level, h.Is.Stays = artifacts.Mine, string(artifacts.Mine)
	return h, true
}

func (h *Held) shows(n int) bool {
	at := slices.IndexFunc(h.All, func(v artifacts.Version) bool { return v.N == n })
	if at < 0 {
		return false
	}
	v := h.All[at]
	h.Is.Version, h.Is.Look, h.Is.Kind, h.Is.Program, h.Is.How, h.Is.From, h.Is.By = v.N, v.Look, v.Kind, v.Program, v.How, v.From, v.By
	return true
}

// lies writes it into the thing, whose search finds the current version alone.
func (h *Held) lies(t *own.Thing) {
	a := h.Is
	t.Text, t.Team, t.Ticket, t.By, t.From, t.At, t.Project = a.Title, a.Team, a.Ticket, a.By, a.From, a.Made, ""
	if a.Repo != "" {
		t.Project = RepoAddress(a.Repo)
	}
	for i, v := range h.All {
		for k := range v.Files {
			if n := h.Begins[i] + k; n < len(t.Files) {
				t.Files[n].Old = v.N != a.Version
			}
		}
		if v.N == a.Version {
			t.Message = v.Message
		}
	}
	t.Artifact, _ = json.Marshal(h)
}

// ShowsMine makes another version the current one of something that this person has for themselves.
func (r *Runtime) ShowsMine(person, id string, n int) (err error) {
	no := r.own.Adds(person, id, nil, nil, func(t *own.Thing) bool {
		h, is := HeldIn(*t)
		if !is || !h.shows(n) {
			err = own.ErrNotThere
			return false
		}
		h.Is.Changed = time.Now().UTC()
		h.lies(t)
		return true
	})
	return cmp.Or(no, err)
}

// ─── what comes with a message ───────────────────────────────────

// Shows takes these files of an agent into the library and returns the item to which they belong, with its ID. not are the
// ones that did not come, each with the reason.
func (r *Runtime) Shows(ctx context.Context, agent, says string, ticket int, paths []string) (i foryou.Item, not []string, err error) {
	i.ID = newMessage(time.Now())
	if r.library == nil {
		return r.showsFiles(ctx, agent, i, paths)
	}
	a, _, not, err := r.Makes(ctx, agent, Made{Files: paths, Ticket: ticket, Says: says, Asked: true, Message: i.ID, How: artifacts.Shown})
	var secret artifacts.Secret
	switch {
	case errors.Is(err, artifacts.ErrNothing):
		return i, not, nil
	case errors.As(err, &secret), errors.Is(err, artifacts.ErrFull), errors.Is(err, ErrOthersRead):
		return i, append(not, err.Error()), nil
	case err != nil:
		return i, nil, fmt.Errorf("the files could not be copied: %w", err)
	}
	i.Files, i.Artifact, err = r.ofArtifact(ctx, a)
	i.Kind = r.asksWhere(a)
	return i, not, err
}

// asksWhere is how the person hears of it: they are asked where it shall stay, unless they have said it already. An older
// message about the same thing that still waits goes: the new one is about the newest version.
func (r *Runtime) asksWhere(a artifacts.Artifact) foryou.Kind {
	if !a.Waits() {
		return foryou.Answer
	}
	r.forYou.EndsAll(func(o foryou.Item) bool { return o.Artifact != nil && o.Artifact.ID == a.ID }, foryou.Gone, "There is a newer version of it.", time.Now())
	return foryou.Look
}

// ofArtifact is what a message about its current version carries, or about a later one that is offered to everybody.
func (r *Runtime) ofArtifact(ctx context.Context, a artifacts.Artifact) (files []foryou.File, is *foryou.Artifact, err error) {
	if a.Level == artifacts.Mine { // it went on to the person at once
		return nil, &foryou.Artifact{ID: a.ID, Version: a.Last, Title: a.Title, Kind: string(a.Kind)}, nil
	}
	all, err := r.library.Versions(ctx, a.ID)
	for _, v := range all {
		if v.N == a.Offered() {
			for _, f := range v.Files {
				files = append(files, foryou.File(f))
			}
		}
	}
	return files, &foryou.Artifact{ID: a.ID, Version: a.Offered(), Title: a.Title, Kind: string(a.Kind)}, err
}

// TellsOfArtifact tells the person of an agent about something that it has made for them.
func (r *Runtime) TellsOfArtifact(ctx context.Context, agent, says string, a artifacts.Artifact) (foryou.Item, error) {
	files, is, err := r.ofArtifact(ctx, a)
	if err != nil {
		return foryou.Item{}, err
	}
	i := foryou.Item{Text: cmp.Or(says, a.Title), Ticket: a.Ticket, Repo: a.Repo, Files: files, Artifact: is}
	how := r.asksWhere(a)
	if how == foryou.Answer {
		i.Text = cmp.Or(says, "“"+a.Title+"” is there in a new version.")
	}
	return r.TellsPerson(agent, how, i), nil
}
