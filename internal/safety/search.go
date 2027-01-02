package safety

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// Place is where a tool has the files and runs its program: the box of a round, or a folder beside Agenity. What it gets lies there below Folder.
type Place interface {
	// Lay unpacks a .tar.zst there. All names in it begin with Folder.
	Lay(ctx context.Context, pack io.Reader) error
	// Processor is the kind that it has, as Go calls it, and "" for this very computer, where the programs need not be laid anywhere.
	Processor() string
	// Run runs a program and gives back its exit code and what it has written into the file Out.
	// The error is ErrMemory where there was too little, and the cause of ctx where that ended.
	Run(ctx context.Context, c Command) (code int, text []byte, err error)
}

// Command starts a program. {safe} stands for Folder in Args and Env.
type Command struct {
	Program   string // its name
	At        string // the file, "" for the one that was laid into BinFolder
	Env, Args []string
	Out       string   // the file in Folder/out with its answer
	Sees      []string // folders outside of Folder of which it has to read the list
}

// Folder is that of the programs, and BinFolder has them.
const (
	Folder    = "safe"
	BinFolder = Folder + "/bin"
)

// ErrMemory: the box had not enough memory or disk for a program.
var ErrMemory = errors.New("there was not enough memory or disk")

// The reasons why something was not looked at, as the log has them (ledger.WhyNoProgram and so on).
const (
	NoProgram = "no_program"
	NoData    = "no_data"
	OldData   = "old_data"
	TooLong   = "took_too_long"
	TooSmall  = "too_little_space"
	Broken    = "broke"
	Nothing   = "nothing_here"
	NoTool    = "no_tool"
)

// Search looks projects through.
type Search struct {
	Home *Home
	// By says who looks for a part in a repository. The error is one sentence that says why nobody does.
	By     func(repo, part string) (Doer, error)
	Limits limits.Reads // of the work, for all projects
}

// EachDay is after how long somebody looks for a newer list of what is known of libraries.
const EachDay = 20 * time.Hour

// NoCommit is the base of a change with which a project begins: all of it is new.
const NoCommit = "4b825dc642cb6eb9a060e54bf8d69288fbee4904" // git's tree without a file

// Ask is what one search is about. All are commits.
type Ask struct {
	Of   string // the repository, by which somebody chooses who looks
	Repo Repo
	Tree string // what is looked at
	// Base is what is not new: the main branch as it is before the change, or NoCommit. With "" nobody asks what is new.
	Base string
	// Branch is the newest commit of the change: what stood in one of its commits since Base is there for everybody who reads it.
	Branch string
	// History wants all commits before Tree too.
	History bool
	// Fresh waits for the data of today. Without it a copy of yesterday is good enough, and somebody waits less.
	Fresh  bool
	Memory *Memory
	// Jobs is how many files one tool looks at at once.
	Jobs int
}

// Job is a search that was begun. Prepare reads all that it needs of git, so that nobody asks git again once code of the change runs.
type Job struct {
	s     *Search
	ask   Ask
	doers map[string]Doer // by the part: who looks, without those for which nobody does

	now, base, older []File
	laid             map[string]File  // by the name in the box
	sums             map[string]lines // of what is laid, by the blob
	locks            map[string]*lock // by the key of the file
	aside            []aside
	badLines         []string // of the file with what is set aside
	pack             string   // what the box gets, "" for nothing
	cut              bool     // not all older commits were looked at yet
	code             int      // files that are looked at for insecure code

	day    time.Time // of what is known of libraries
	copied string    // the list, or the day and who was asked, by which a lock file was read
	noData []string  // kinds of libraries without any

	mu      sync.Mutex
	gaps    map[string]string // by the part: why nobody has looked
	errs    map[string]error
	servers map[string]string // and what was not reached
	Says    []string          // for the log of the round
}

// lock is a lock file.
type lock struct {
	File
	kind, called string
	text         []byte
	only         map[string]bool // the libraries whose version is pinned, nil for all
	is           *locked         // what is known of it, nil until somebody has looked
}

// Prepare finds out what nobody has looked at yet, and packs it into a file in a folder of the caller.
func (s *Search) Prepare(ctx context.Context, ask Ask, folder string) (j *Job, err error) {
	j = &Job{s: s, ask: ask, doers: map[string]Doer{}, servers: map[string]string{}, laid: map[string]File{}, sums: map[string]lines{}, locks: map[string]*lock{}, gaps: map[string]string{}, errs: map[string]error{}}
	now := map[string]string{}
	for _, part := range Parts {
		if d, no := s.By(ask.Of, part); no != nil {
			j.gaps[part], j.errs[part] = NoTool, no
		} else {
			j.doers[part], now[part] = d, d.Stamp()
		}
	}
	ask.Memory.by(now)
	if j.now, err = ask.Repo.List(ctx, ask.Tree); err != nil {
		return nil, err
	}
	if ask.Base != "" && ask.Base != NoCommit {
		if j.base, err = ask.Repo.List(ctx, ask.Base); err != nil {
			return nil, err
		}
	}
	if ask.Branch != "" && ask.Branch != ask.Base {
		if j.older, err = ask.Repo.Older(ctx, strings.TrimPrefix(ask.Base, NoCommit), ask.Branch); err != nil {
			return nil, err
		}
	}
	if ask.History {
		if j.older, err = ask.Repo.Older(ctx, "", ask.Tree); err != nil {
			return nil, err
		}
	}
	there := map[string]bool{}
	for _, f := range j.now {
		there[f.key()] = true
	}
	j.older = slices.DeleteFunc(j.older, func(f File) bool { return there[f.key()] })
	if err := j.readLocks(ctx); err != nil {
		return nil, err
	}
	return j, j.packs(ctx, folder)
}

func (j *Job) readLocks(ctx context.Context) error {
	byBlob := map[string][]*lock{}
	for _, f := range slices.Concat(j.now, j.base) {
		if kind, called := lockOf(f.Path); kind != "" && j.locks[f.key()] == nil {
			one := &lock{File: f, kind: kind, called: called}
			j.locks[f.key()], byBlob[f.Blob] = one, append(byBlob[f.Blob], one)
		}
	}
	var some []string
	for _, one := range j.locks {
		some = append(some, one.kind)
	}
	slices.Sort(some)
	if by, does := j.doers[Library]; does && len(some) > 0 {
		j.day = j.s.Home.Time()
		j.copied = j.day.UTC().Format(time.DateOnly) + " " + by.Stamp()
		if its, has := by.Tool.(Lists); has {
			wait, end := context.WithTimeout(ctx, j.s.Home.patience())
			defer end()
			var err error
			if j.day, j.noData, err = its.Wants(wait, j.s.Home, slices.Compact(some), j.ask.Fresh); len(j.noData) > 0 {
				j.Says = append(j.Says, fmt.Sprintf("What is known of %s libraries is not here: %v", strings.Join(j.noData, ", "), err))
			}
			if j.copied = ""; !j.day.IsZero() { // there can be two on one day
				j.copied = j.day.UTC().Format(time.RFC3339)
			}
			j.servers[Library] = its.Server()
		}
	}
	const mostLock = 32 << 20
	err := j.ask.Repo.Read(ctx, slices.Sorted(maps.Keys(byBlob)), mostLock, func(blob string, text []byte) error {
		for _, one := range byBlob[blob] {
			one.text = text
		}
		return nil
	})
	if err != nil {
		return err
	}
	j.ask.Memory.locks(j.locks, j.copied)
	for _, one := range j.locks {
		if one.text == nil {
			j.Says, one.is = append(j.Says, "The lock file "+one.Path+" is too large to be read."), &locked{}
		}
		one.only = pinned(one)
	}
	at := slices.IndexFunc(j.base, func(f File) bool { return f.Path == AsideFile })
	if at < 0 {
		return nil
	}
	return j.ask.Repo.Read(ctx, []string{j.base[at].Blob}, mostText, func(_ string, text []byte) error {
		j.aside, j.badLines = readAside(string(text), j.s.now(), j.s.Limits)
		return nil
	})
}

func (s *Search) now() time.Time { return s.Home.Time() }

// dayWord is the day of the data, "" without any.
func (j *Job) dayWord() string {
	if j.day.IsZero() {
		return ""
	}
	return j.day.UTC().Format(time.DateOnly)
}

// Where the files lie: those with code that is looked at in a folder of their own, and lock files beside both.
const (
	LookFolder = Folder + "/look"
	CodeFolder = LookFolder + "/c"
	restFolder = LookFolder + "/o"
	lockFolder = Folder + "/locks"
)

// packs writes the pack with all files that nobody has looked at yet.
func (j *Job) packs(ctx context.Context, folder string) error {
	byBlob, has := map[string][]File{}, map[string]bool{}
	for _, f := range j.now {
		j.code += btoi(isCode(f.Path))
	}
	var older []string // their blobs, the newest first
	for i, all := range [][]File{j.now, j.base, j.older} {
		for _, f := range all {
			if f.Size > mostText || has[f.key()] {
				continue
			}
			has[f.key()] = true
			if j.ask.Memory.knows(f, j.looksAt(f)) {
				continue
			}
			if i == 2 && byBlob[f.Blob] == nil {
				older = append(older, f.Blob)
			}
			byBlob[f.Blob] = append(byBlob[f.Blob], f)
		}
	}
	_, does := j.doers[Library]
	asks := func(one *lock) bool { return does && one.is == nil && !slices.Contains(j.noData, one.kind) }
	unknown := false
	for _, one := range j.locks {
		unknown = unknown || asks(one)
	}
	if len(byBlob) == 0 && !unknown {
		return nil
	}
	file, err := os.CreateTemp(folder, "look-*.tar.zst")
	if err != nil {
		return err
	}
	defer file.Close()
	pack, err := NewPack(file)
	if err != nil {
		return err
	}
	add := func(name string, text []byte) error {
		return pack.Add(name, 0o644, int64(len(text)), bytes.NewReader(text))
	}
	err = errors.Join(add(Folder+"/out/.keep", nil), add(Folder+"/home/.keep", nil))
	n := 0
	for _, one := range j.locks {
		if asks(one) && one.text != nil {
			n++
			name := fmt.Sprintf("%s/%d/%s", lockFolder, n, one.called)
			j.laid[name] = one.File
			err = errors.Join(err, add(name, one.text))
		}
	}
	if err != nil {
		return err
	}
	versions := map[string]int{} // of a name, without its large letters: some disks do not tell them apart
	lays := func(blob string, text []byte) error {
		if text == nil || isBinary(text) {
			for _, f := range byBlob[blob] {
				for _, part := range j.looksAt(f) {
					j.ask.Memory.learns(f, part, nil)
				}
			}
			return nil
		}
		j.sums[blob] = linesOf(text)
		for _, f := range byBlob[blob] {
			under, lower := restFolder, strings.ToLower(f.Path)
			if isCode(f.Path) && f.Commit == "" {
				under = CodeFolder
			}
			name := fmt.Sprintf("%s/%d/%s", under, versions[lower], f.Path)
			versions[lower]++
			j.laid[name] = f
			if err := add(name, text); err != nil {
				return err
			}
		}
		return nil
	}
	last := map[string]bool{}
	for _, blob := range older {
		last[blob] = true
	}
	first := slices.DeleteFunc(slices.Sorted(maps.Keys(byBlob)), func(blob string) bool { return last[blob] })
	err = j.ask.Repo.Read(ctx, first, mostText, lays)
	if err == nil {
		// A long history is looked at piece by piece, one with each search.
		left := mostOlder
		err = j.ask.Repo.Read(ctx, older, mostText, func(blob string, text []byte) error {
			if left -= len(text); left < 0 {
				return errEnough
			}
			return lays(blob, text)
		})
		if j.cut = errors.Is(err, errEnough); j.cut {
			err = nil
		}
	}
	if err = errors.Join(err, pack.Close()); err != nil {
		return err
	}
	j.pack = file.Name()
	return nil
}

// mostOlder is how many bytes of older commits one search looks at. Tests change it.
var mostOlder = 100 << 20

var errEnough = errors.New("that is enough for one search")

// looksAt are the parts for which somebody looks at a file, but for libraries.
func (j *Job) looksAt(f File) (parts []string) {
	if _, does := j.doers[Secret]; does {
		parts = append(parts, Secret)
	}
	if _, does := j.doers[Insecure]; does && isCode(f.Path) && f.Commit == "" {
		parts = append(parts, Insecure)
	}
	return parts
}

// Idle says that all of it was looked at before, so that nobody has to look now.
func (j *Job) Idle() bool { return j.pack == "" }

// Look lets everybody look, all at once. What went wrong with one of them stands in the Result.
func (j *Job) Look(ctx context.Context, at Place) {
	if j.Idle() {
		return
	}
	failed := func(part string, err error) {
		j.mu.Lock()
		defer j.mu.Unlock()
		j.errs[part], j.gaps[part] = err, Broken
		var away NotHere
		switch {
		case errors.As(err, &away):
			j.gaps[part], j.servers[part] = NoProgram, away.Server
		case errors.Is(err, ErrMemory):
			j.gaps[part] = TooSmall
		case ctx.Err() != nil:
			j.gaps[part] = TooLong
		}
	}
	file, err := os.Open(j.pack)
	if err == nil {
		err = at.Lay(ctx, file)
		_ = file.Close()
	}
	var all sync.WaitGroup
	for part, by := range j.doers {
		if err != nil {
			failed(part, err)
			continue
		}
		some := j.given(part)
		if len(some) == 0 {
			continue
		}
		all.Go(func() {
			said, err := by.Tool.Look(ctx, &Work{Place: at, Home: j.s.Home, Files: some, Jobs: max(j.ask.Jobs, 1), pack: j.pack})
			if err == nil {
				learns := j.learnsFiles
				if part == Library {
					learns = j.learnsLibraries
				}
				if err = learns(part, some, said); err != nil {
					err = fmt.Errorf("%s: %w", by.Name, err)
				}
			}
			if err != nil {
				failed(part, err)
			}
		})
	}
	all.Wait()
	j.ask.Memory.keep(j.s.now())
}

// given are the files for a part, in the order of their names.
func (j *Job) given(part string) (some []Given) {
	folder := map[string]string{Library: lockFolder, Secret: LookFolder, Insecure: CodeFolder}[part] + "/"
	for _, name := range slices.Sorted(maps.Keys(j.laid)) {
		if !strings.HasPrefix(name, folder) {
			continue
		}
		one := Given{Name: name, Path: j.laid[name].Path}
		if part == Library {
			its := j.locks[j.laid[name].key()]
			one.Kind, one.counts = its.kind, its.counts
		}
		some = append(some, one)
	}
	return some
}

var errNotGiven = errors.New("it names a file that nobody gave it")

// learnsFiles keeps what was said of files: where something stands, and how bad it is.
func (j *Job) learnsFiles(part string, some []Given, said Answer) error {
	found, explains := map[string][]spot{}, false
	_, explains = j.doers[part].Tool.(Explains)
	for _, one := range said.Found {
		f, known := j.laid[one.File]
		if !known || !slices.ContainsFunc(some, func(g Given) bool { return g.Name == one.File }) {
			return errNotGiven
		}
		new := spot{Rule: one.Rule, Line: one.Line, Sum: j.sums[f.Blob].of(one.Rule, one.Line, one.End), Level: one.Level}
		if ranks[new.Level] <= ranks[Unrated] {
			new.Level = Medium
		}
		if part == Insecure && !explains {
			new.Words, new.Repair = inALine(one.Words), inALine(one.Repair)
		}
		// Several rules can say the same of a line of code. The worst speaks for them, and one is enough.
		at := slices.IndexFunc(found[f.key()], func(s spot) bool { return part == Insecure && s.Line == new.Line })
		if at < 0 {
			found[f.key()] = append(found[f.key()], new)
		} else if ranks[new.Level] > ranks[found[f.key()][at].Level] {
			found[f.key()][at] = new
		}
	}
	unread := map[string]bool{}
	for name := range said.Unread {
		if f, known := j.laid[name]; known {
			unread[f.Path] = true
		}
	}
	if len(unread) > 0 {
		names := slices.Sorted(maps.Keys(unread))
		j.says("%d files were not read wholly for %s, such as %s", len(names), map[string]string{Secret: "secrets", Insecure: "insecure code"}[part], names[0])
	}
	for _, one := range some {
		f := j.laid[one.Name]
		j.ask.Memory.learns(f, part, found[f.key()])
	}
	return nil
}

func (j *Job) says(form string, with ...any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Says = append(j.Says, fmt.Sprintf(form, with...))
}

// fault is a known vulnerability of a library in a lock file.
type fault struct {
	Kind    string   `json:"kind"`
	Name    string   `json:"name"`
	Version string   `json:"version"`
	IDs     []string `json:"ids"` // all names of it, the one that a person looks up first
	Level   string   `json:"level"`
	Words   string   `json:"words"`
	Fixed   string   `json:"fixed,omitempty"` // the version that has it no more
	Evil    bool     `json:"evil,omitempty"`  // the library itself is made to do harm
}

func (f fault) library() string { return f.Kind + " " + KeyOf(f.Kind, f.Name) }

// learnsLibraries keeps what was said of lock files. One that nobody can read keeps no other from being looked at.
func (j *Job) learnsLibraries(_ string, some []Given, said Answer) error {
	of, last := map[string]*lock{}, ""
	for _, one := range some {
		its := j.locks[j.laid[one.Name].key()]
		if why, unread := said.Unread[one.Name]; unread {
			last = inALine(why)
			j.says("The lock file %s cannot be read: %s", its.Path, last)
			continue
		}
		of[one.Name] = its
	}
	if len(of) == 0 {
		return errors.New(last)
	}
	counts, found := map[string]map[string]bool{}, map[string][]fault{}
	counted := func(file, name, version string) (its *lock, is bool, err error) {
		if its = of[file]; its == nil {
			if _, unread := said.Unread[file]; unread {
				return nil, false, nil
			}
			return nil, false, errNotGiven
		}
		if !its.counts(name) {
			return its, false, nil
		}
		if counts[file] == nil {
			counts[file] = map[string]bool{}
		}
		counts[file][KeyOf(its.kind, name)+" "+version] = true
		return its, true, nil
	}
	for _, one := range said.Libraries {
		if _, _, err := counted(one.File, one.Name, one.Version); err != nil {
			return err
		}
	}
	for _, one := range said.Found {
		its, is, err := counted(one.File, one.Library, one.Version)
		if err != nil {
			return err
		} else if !is {
			continue
		}
		new := fault{Kind: its.kind, Name: one.Library, Version: one.Version, IDs: []string{one.Rule}, Level: one.Level, Words: inALine(one.Words), Fixed: one.Fixed, Evil: one.Evil}
		for _, id := range one.Also {
			if !slices.Contains(new.IDs, id) {
				new.IDs = append(new.IDs, id)
			}
		}
		if new.Evil {
			new.Level = Critical
		} else if ranks[new.Level] == 0 {
			new.Level = Unrated
		}
		found[one.File] = append(found[one.File], new)
	}
	for name, one := range of {
		slices.SortFunc(found[name], func(a, b fault) int {
			return cmp.Or(ranks[b.Level]-ranks[a.Level], strings.Compare(a.Name, b.Name), strings.Compare(a.IDs[0], b.IDs[0]))
		})
		one.is = &locked{Day: j.copied, Libraries: slices.Sorted(maps.Keys(counts[name])), Found: found[name]}
		j.ask.Memory.learnsLock(one)
	}
	return nil
}

// The levels of a finding, as the log has them (ledger.Critical and so on), and how bad they are.
const (
	Critical = "critical"
	High     = "high"
	Medium   = "medium"
	Low      = "low"
	Unrated  = "unrated"
)

var ranks = map[string]int{Critical: 5, High: 4, Medium: 3, Low: 2, Unrated: 1}

// InOneLine is a text without its line breaks.
func InOneLine(text string) string { return strings.Join(strings.Fields(text), " ") }

// inALine is what a tool says of a finding, not longer than somebody reads.
func inALine(text string) string {
	text = InOneLine(text)
	if runes := []rune(text); len(runes) > mostWords {
		text = string(runes[:mostWords-1]) + "…"
	}
	return text
}

const mostWords = 400

// counts says whether a library is looked at, see counted.
func (l *lock) counts(name string) bool { return counted(name, l.kind, l.only) }

func slashDir(name string) string { return path.Dir(name) }
