package safety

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
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/limits"
)

// Place is where the programs run: the box of a round, or a folder beside Agenity. What they get lies there below Folder.
type Place interface {
	// Lay unpacks a .tar.zst there. All names in it begin with Folder.
	Lay(ctx context.Context, pack io.Reader) error
	// Processor is the kind that it has, as Go calls it, and "" for this very computer, where the programs need not be laid anywhere.
	Processor() string
	// Run runs one of the three programs: the file at, or the one that was laid into BinFolder when that is "". It gives back its exit code and what it has written into the file out. {safe} stands for Folder in all of them.
	// The error is ErrMemory where there was too little, and the cause of ctx where that ended.
	Run(ctx context.Context, program, at string, env, args []string, out string) (code int, text []byte, err error)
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
)

// Search looks projects through.
type Search struct {
	Programs *Programs
	Data     *Data
	// Patience is how long a search waits for the data and for a program while they are fetched for the first time, 2 minutes when it is 0.
	Patience time.Duration
	Limits   limits.Reads // of the work, for all projects
}

func (s *Search) patience() time.Duration { return cmp.Or(s.Patience, 2*time.Minute) }

// NoCommit is the base of a change with which a project begins: all of it is new.
const NoCommit = "4b825dc642cb6eb9a060e54bf8d69288fbee4904" // git's tree without a file

// Ask is what one search is about. All are commits.
type Ask struct {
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
	// Jobs is how many files are looked at for insecure code at once.
	Jobs int
}

// Job is a search that was begun. Prepare reads all that it needs of git, so that nobody asks git again once code of the change runs.
type Job struct {
	s   *Search
	ask Ask

	now, base, older []File
	laid             map[string]File  // by the name in the box
	sums             map[string]lines // of what is laid, by the blob
	locks            map[string]*lock // by the key of the file
	aside            []aside
	badLines         []string // of the file with what is set aside
	pack             string   // what the box gets, "" for nothing
	cut              bool     // not all older commits were looked at yet
	code             int      // files that are looked at for insecure code

	day    time.Time // of the data
	noData []string  // kinds of libraries without any

	mu   sync.Mutex
	gaps map[string]string // by the program: why it said nothing
	errs map[string]error
	Says []string // for the log of the round
}

// lock is a lock file.
type lock struct {
	File
	kind, called string
	text         []byte
	is           *locked // what is known of it, nil until somebody has looked
}

// Prepare finds out what nobody has looked at yet, and packs it into a file in a folder of the caller.
func (s *Search) Prepare(ctx context.Context, ask Ask, folder string) (j *Job, err error) {
	j = &Job{s: s, ask: ask, laid: map[string]File{}, sums: map[string]lines{}, locks: map[string]*lock{}, gaps: map[string]string{}, errs: map[string]error{}}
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
	if len(some) > 0 {
		wait, end := context.WithTimeout(ctx, j.s.patience())
		defer end()
		var err error
		if j.day, j.noData, err = j.s.Data.Wants(wait, slices.Compact(some), j.ask.Fresh); len(j.noData) > 0 {
			j.Says = append(j.Says, fmt.Sprintf("What is known of %s libraries is not here: %v", strings.Join(j.noData, ", "), err))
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
	j.ask.Memory.locks(j.locks, j.copyOf())
	for _, one := range j.locks {
		if one.text == nil {
			j.Says, one.is = append(j.Says, "The lock file "+one.Path+" is too large to be read."), &locked{}
		}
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

func (s *Search) now() time.Time { return s.Data.now() }

// copyOf is the copy of the data by which a lock file was read. There can be two on one day.
func (j *Job) copyOf() string {
	if j.day.IsZero() {
		return ""
	}
	return j.day.UTC().Format(time.RFC3339)
}

// dayWord is the day of the data, "" without any.
func (j *Job) dayWord() string {
	if j.day.IsZero() {
		return ""
	}
	return j.day.UTC().Format(time.DateOnly)
}

// where files lie for the programs: those with code that is looked at in a folder of their own.
const (
	lookFolder = Folder + "/look"
	codeFolder = lookFolder + "/c"
	restFolder = lookFolder + "/o"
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
			if j.ask.Memory.knows(f) {
				continue
			}
			if i == 2 && byBlob[f.Blob] == nil {
				older = append(older, f.Blob)
			}
			byBlob[f.Blob] = append(byBlob[f.Blob], f)
		}
	}
	unknown := false
	for _, one := range j.locks {
		unknown = unknown || one.is == nil && !slices.Contains(j.noData, one.kind)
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
	err = errors.Join(add(Folder+"/none.toml", nil), add(Folder+"/out/.keep", nil), add(Folder+"/home/.keep", nil),
		add(codeFolder+"/.semgrepignore", nil)) // without one opengrep leaves some folders out by itself
	for name, text := range rulesOf().files {
		err = errors.Join(err, add(Folder+"/rules/"+name, text))
	}
	n := 0
	for _, one := range j.locks {
		if one.is == nil && one.text != nil && !slices.Contains(j.noData, one.kind) {
			n++
			name := fmt.Sprintf("%s/locks/%d/%s", Folder, n, one.called)
			j.laid[name] = one.File
			err = errors.Join(err, add(name, one.text))
		}
	}
	for _, kind := range slices.Compact(slices.Sorted(maps.Values(kinds))) {
		err = errors.Join(err, add(Folder+"/none/osv-scalibr/"+kind+"/all.zip", empty()))
	}
	if err != nil {
		return err
	}
	versions := map[string]int{} // of a name, without its large letters: some disks do not tell them apart
	lays := func(blob string, text []byte) error {
		if text == nil || isBinary(text) {
			for _, f := range byBlob[blob] {
				j.ask.Memory.learns(f, Leaks, nil)
				j.ask.Memory.learns(f, Code, nil)
			}
			return nil
		}
		j.sums[blob] = linesOf(text)
		for _, f := range byBlob[blob] {
			under, lower := restFolder, strings.ToLower(f.Path)
			if isCode(f.Path) && f.Commit == "" {
				under = codeFolder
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

// Idle says that all of it was looked at before, so that no program has to run.
func (j *Job) Idle() bool { return j.pack == "" }

// Look runs the programs. What went wrong with one of them stands in the Result.
func (j *Job) Look(ctx context.Context, at Place) {
	if j.Idle() {
		return
	}
	failed := func(program string, err error) {
		j.mu.Lock()
		defer j.mu.Unlock()
		j.errs[program], j.gaps[program] = err, Broken
		switch {
		case errors.As(err, new(noProgram)):
			j.gaps[program] = NoProgram
		case errors.Is(err, ErrMemory):
			j.gaps[program] = TooSmall
		case ctx.Err() != nil:
			j.gaps[program] = TooLong
		}
	}
	file, err := os.Open(j.pack)
	if err == nil {
		err = at.Lay(ctx, file)
		_ = file.Close()
	}
	if err != nil {
		for _, one := range []string{Libraries, Leaks, Code} {
			failed(one, err)
		}
		return
	}
	var all sync.WaitGroup
	for program, look := range map[string]func(context.Context, Place) error{Libraries: j.libraries, Leaks: j.leaks, Code: j.insecure} {
		all.Go(func() {
			if err := look(ctx, at); err != nil {
				failed(program, err)
			}
		})
	}
	all.Wait()
	j.ask.Memory.keep(j.s.now())
}

// noProgram: it could not be fetched.
type noProgram struct{ error }

// brings makes a program ready and says where it lies, "" for BinFolder.
func (j *Job) brings(ctx context.Context, at Place, program string) (string, error) {
	wait, end := context.WithTimeout(ctx, j.s.patience())
	defer end()
	processor := at.Processor()
	if processor == "" {
		file, err := j.s.Programs.Here(wait, program)
		if err != nil {
			return "", noProgram{err}
		}
		return file, nil
	}
	packed, err := j.s.Programs.Packed(wait, program, processor)
	if err != nil {
		return "", noProgram{err}
	}
	file, err := os.Open(packed)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return "", at.Lay(ctx, file)
}

// laidIn are the files in one of the folders.
func (j *Job) laidIn(folders ...string) (some []File) {
	for name, f := range j.laid {
		if slices.ContainsFunc(folders, func(folder string) bool { return strings.HasPrefix(name, folder+"/") }) {
			some = append(some, f)
		}
	}
	return some
}

// fileAt is the file that a program calls so.
func (j *Job) fileAt(name string) (File, bool) {
	_, name, is := strings.Cut(filepath.ToSlash(name), "/look/")
	f, known := j.laid[lookFolder+"/"+name]
	return f, is && known
}

func (j *Job) leaks(ctx context.Context, at Place) error {
	some := j.laidIn(codeFolder, restFolder)
	if len(some) == 0 {
		return nil
	}
	file, err := j.brings(ctx, at, Leaks)
	if err != nil {
		return err
	}
	// It writes no secret into its report, takes no setting from the files and believes no comment in them.
	code, text, err := at.Run(ctx, Leaks, file, nil, []string{"dir", "{safe}/look", "--no-banner", "--no-color", "--log-level", "error", "--redact=100", "--ignore-gitleaks-allow",
		"--gitleaks-ignore-path", "{safe}/none", "--max-archive-depth", "0", "--report-format", "json", "--report-path", "{safe}/out/leaks.json"}, "leaks.json")
	if err != nil {
		return err
	}
	var said []struct {
		RuleID     string
		File       string
		StartLine  int
		EndLine    int
		Attributes map[string]string
	}
	if err := json.Unmarshal(text, &said); err != nil || code > 1 {
		return fmt.Errorf("%s ended with %d: %w", Leaks, code, cmp.Or(err, errors.New("that is a fault")))
	}
	found := map[string][]spot{}
	for _, one := range said {
		f, known := j.fileAt(one.File)
		if !known {
			return fmt.Errorf("%s names a file that nobody gave it", Leaks)
		}
		level := cmp.Or(one.Attributes["confidence"], Medium)
		found[f.key()] = append(found[f.key()], spot{Rule: one.RuleID, Line: one.StartLine, Sum: j.sums[f.Blob].of(one.RuleID, one.StartLine, one.EndLine), Level: level})
	}
	for _, f := range some {
		j.ask.Memory.learns(f, Leaks, found[f.key()])
	}
	return nil
}

func (j *Job) insecure(ctx context.Context, at Place) error {
	some := j.laidIn(codeFolder)
	if len(some) == 0 {
		return nil
	}
	file, err := j.brings(ctx, at, Code)
	if err != nil {
		return err
	}
	code, text, err := at.Run(ctx, Code, file, []string{"SEMGREP_SEND_METRICS=off", "SEMGREP_ENABLE_VERSION_CHECK=0"}, []string{"scan", "--config", "{safe}/rules", "--json", "--json-output={safe}/out/code.json", "--quiet",
		"--disable-nosem", "--no-git-ignore", "--no-rewrite-rule-ids", "--project-root={safe}/look/c", "--jobs", strconv.Itoa(max(j.ask.Jobs, 1)), "--timeout", "5", "{safe}/look/c"}, "code.json")
	if err != nil {
		return err
	}
	var said struct {
		Results []struct {
			ID         string `json:"check_id"`
			Path       string
			Start, End struct{ Line int }
		}
		Errors []struct {
			Level, Message string
			Type           any
			Path           string
		}
		Paths struct{ Scanned []string }
	}
	if err := json.Unmarshal(text, &said); err != nil || code > 1 {
		return fmt.Errorf("%s ended with %d: %w", Code, code, cmp.Or(err, errors.New("that is a fault")))
	}
	found, rules := map[string][]spot{}, rulesOf().rules
	for _, one := range said.Results {
		f, known := j.fileAt(one.Path)
		its, is := rules[one.ID]
		if !known {
			return fmt.Errorf("%s names a file that nobody gave it", Code)
		} else if !is { // it counts for nothing
			continue
		}
		new := spot{Rule: one.ID, Line: one.Start.Line, Sum: j.sums[f.Blob].of(one.ID, one.Start.Line, one.End.Line), Level: its.level}
		// Several rules can say the same of a line. The worst speaks for them, and one is enough.
		at := slices.IndexFunc(found[f.key()], func(s spot) bool { return s.Line == new.Line })
		if at < 0 {
			found[f.key()] = append(found[f.key()], new)
		} else if ranks[new.Level] > ranks[found[f.key()][at].Level] {
			found[f.key()][at] = new
		}
	}
	unread := map[string]bool{}
	for _, one := range said.Errors {
		if f, known := j.fileAt(one.Path); known {
			unread[f.Path] = true
		}
	}
	if len(unread) > 0 {
		names := slices.Sorted(maps.Keys(unread))
		j.says("%d files were not read wholly for insecure code, such as %s", len(names), names[0])
	}
	for _, f := range some {
		j.ask.Memory.learns(f, Code, found[f.key()])
	}
	return nil
}

func (j *Job) says(form string, with ...any) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.Says = append(j.Says, fmt.Sprintf(form, with...))
}

// ─── libraries ───────────────────────────────────────────────────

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

func (f fault) library() string { return f.Kind + " " + keyOf(f.Kind, f.Name) }

// osvSays is what osv-scanner writes.
type osvSays struct {
	Results []struct {
		Source   struct{ Path string }
		Packages []struct {
			Package         struct{ Name, Version, Ecosystem string }
			Vulnerabilities []osvRecord
			Groups          []struct {
				IDs      []string
				Aliases  []string
				Severity string `json:"max_severity"`
			}
		}
	}
}

type osvRecord struct {
	ID, Summary, Details string
	Affected             []struct {
		Package struct{ Name, Ecosystem string }
		Ranges  []struct {
			Type   string
			Events []map[string]string
		}
	}
	Specific map[string]any `json:"database_specific"`
}

var lockAt = regexp.MustCompile(`/locks/(\d+)/[^/]+$`)

func (j *Job) libraries(ctx context.Context, at Place) error {
	of := map[string]*lock{} // by the number of the folder
	for name, f := range j.laid {
		if m := lockAt.FindStringSubmatch(name); m != nil {
			of[m[1]] = j.locks[f.key()]
		}
	}
	if len(of) == 0 {
		return nil
	}
	file, err := j.brings(ctx, at, Libraries)
	if err != nil {
		return err
	}
	asks := func(ctx context.Context, data string, some map[string]*lock) (said osvSays, err error) {
		args := []string{"scan", "source", "--offline", "--offline-vulnerabilities", "--config", "{safe}/none.toml", "--no-call-analysis=all", "--all-vulns", "--all-packages",
			"--verbosity", "error", "--format", "json", "--output-file", "{safe}/out/libraries.json"}
		for _, n := range slices.Sorted(maps.Keys(some)) {
			args = append(args, "--lockfile", some[n].called+":{safe}/locks/"+n+"/"+some[n].called)
		}
		code, text, err := at.Run(ctx, Libraries, file, []string{"OSV_SCANNER_LOCAL_DB_CACHE_DIRECTORY={safe}/" + data}, args, "libraries.json")
		if err != nil {
			return said, err
		}
		if code > 1 {
			return said, fmt.Errorf("%s ended with %d", Libraries, code)
		}
		return said, json.Unmarshal(text, &said)
	}
	// First only what stands in the lock files, by the program that knows their forms.
	there, err := asks(ctx, "none", of)
	if err != nil && ctx.Err() == nil && !errors.Is(err, ErrMemory) && len(of) > 0 { // one that nobody can read keeps no other from being looked at
		there, err = osvSays{}, nil
		for n, one := range of {
			said, no := asks(ctx, "none", map[string]*lock{n: one})
			if no != nil {
				j.says("The lock file %s cannot be read: %v", one.Path, no)
				err = no
				delete(of, n)
				continue
			}
			there.Results = append(there.Results, said.Results...)
		}
		if len(of) > 0 {
			err = nil
		}
	}
	if err != nil {
		return err
	}
	names, counts := map[string][]string{}, map[string]map[string]bool{}
	for _, one := range there.Results {
		n := lockAt.FindStringSubmatch(one.Source.Path)
		if n == nil || of[n[1]] == nil {
			return fmt.Errorf("%s names a file that nobody gave it", Libraries)
		}
		its, only := of[n[1]], pinned(of[n[1]])
		for _, p := range one.Packages {
			if !counted(p.Package.Name, its.kind, only) {
				continue
			}
			if counts[n[1]] == nil {
				counts[n[1]] = map[string]bool{}
			}
			counts[n[1]][keyOf(its.kind, p.Package.Name)+" "+p.Package.Version] = true
			names[its.kind] = append(names[its.kind], p.Package.Name)
		}
	}
	// Then what is known of these, and of no others.
	var pack bytes.Buffer
	into, err := NewPack(&pack)
	if err != nil {
		return err
	}
	records := 0
	for _, kind := range slices.Compact(slices.Sorted(maps.Values(kinds))) {
		zip := bytes.NewBuffer(empty())
		if len(names[kind]) > 0 {
			zip.Reset()
			n, err := j.s.Data.Records(kind, names[kind], zip)
			if err != nil {
				return err
			}
			records += n
		}
		if err := into.Add(Folder+"/data/osv-scalibr/"+kind+"/all.zip", 0o644, int64(zip.Len()), zip); err != nil {
			return err
		}
	}
	found := map[string][]fault{}
	if err := into.Close(); err != nil {
		return err
	} else if records > 0 {
		if err := at.Lay(ctx, &pack); err != nil {
			return err
		}
		said, err := asks(ctx, "data", of)
		if err != nil {
			return err
		}
		for _, one := range said.Results {
			n := lockAt.FindStringSubmatch(one.Source.Path)
			if n == nil || of[n[1]] == nil {
				return fmt.Errorf("%s names a file that nobody gave it", Libraries)
			}
			its, only := of[n[1]], pinned(of[n[1]])
			for _, p := range one.Packages {
				if !counted(p.Package.Name, its.kind, only) {
					continue
				}
				for _, g := range p.Groups {
					new := fault{Kind: its.kind, Name: p.Package.Name, Version: p.Package.Version, IDs: slices.Clone(g.IDs), Level: levelOf(g.Severity)}
					new.reads(p.Vulnerabilities, g.Aliases)
					found[n[1]] = append(found[n[1]], new)
				}
			}
		}
	}
	for n, one := range of {
		slices.SortFunc(found[n], func(a, b fault) int {
			return cmp.Or(ranks[b.Level]-ranks[a.Level], strings.Compare(a.Name, b.Name), strings.Compare(a.IDs[0], b.IDs[0]))
		})
		one.is = &locked{Day: j.copyOf(), Libraries: slices.Sorted(maps.Keys(counts[n])), Found: found[n]}
		j.ask.Memory.learnsLock(one)
	}
	return nil
}

// ranks are the severities by how bad they are.
var ranks = map[string]int{Critical: 5, High: 4, Medium: 3, Low: 2, Unrated: 1}

// levelOf is the severity of a number of CVSS, by the scale of its makers.
func levelOf(score string) string {
	n, err := strconv.ParseFloat(score, 64)
	switch {
	case err != nil || n <= 0:
		return Unrated
	case n >= 9:
		return Critical
	case n >= 7:
		return High
	case n >= 4:
		return Medium
	}
	return Low
}

// reads takes out of the records what a person needs of a fault.
func (f *fault) reads(records []osvRecord, aliases []string) {
	for _, one := range records {
		if !slices.Contains(f.IDs, one.ID) {
			continue
		}
		if strings.HasPrefix(one.ID, "MAL-") {
			f.Evil, f.Level = true, Critical
		}
		if word, _ := one.Specific["severity"].(string); f.Level == Unrated {
			f.Level = cmp.Or(map[string]string{"CRITICAL": Critical, "HIGH": High, "MODERATE": Medium, "MEDIUM": Medium, "LOW": Low}[strings.ToUpper(word)], Unrated)
		}
		if f.Words == "" {
			f.Words = inOneLine(one.Summary)
		}
		for _, its := range one.Affected {
			if keyOf(f.Kind, its.Package.Name) != keyOf(f.Kind, f.Name) {
				continue
			}
			for _, r := range its.Ranges {
				for _, e := range r.Events {
					if v := e["fixed"]; v != "" && r.Type != "GIT" && olderThan(f.Version, v) && (f.Fixed == "" || olderThan(v, f.Fixed)) {
						f.Fixed = v
					}
				}
			}
		}
	}
	for _, one := range aliases {
		if !slices.Contains(f.IDs, one) {
			f.IDs = append(f.IDs, one)
		}
	}
	first := func(id string) int { // people look up a GHSA or a CVE, and it says more
		return slices.IndexFunc([]string{"MAL-", "GHSA-", "CVE-", ""}, func(p string) bool { return strings.HasPrefix(id, p) })
	}
	slices.SortStableFunc(f.IDs, func(a, b string) int { return first(a) - first(b) })
	if runes := []rune(f.Words); len(runes) > 160 {
		f.Words = string(runes[:159]) + "…"
	}
}

var numbers = regexp.MustCompile(`\d+|[A-Za-z]+`)

// olderThan compares two versions number by number. It chooses the one that a person reads; whether a version has a fault osv-scanner says.
func olderThan(a, b string) bool {
	as, bs := numbers.FindAllString(strings.TrimPrefix(a, "v"), -1), numbers.FindAllString(strings.TrimPrefix(b, "v"), -1)
	for i := range max(len(as), len(bs)) {
		x, y := "0", "0"
		if i < len(as) {
			x = as[i]
		}
		if i < len(bs) {
			y = bs[i]
		}
		n, no := strconv.Atoi(x)
		m, nor := strconv.Atoi(y)
		switch {
		case no == nil && nor == nil && n != m:
			return n < m
		case no != nil && nor == nil: // "rc" stands before a number
			return true
		case no == nil && nor != nil:
			return false
		case no != nil && x != y:
			return x < y
		}
	}
	return false
}

// counted says whether a library in a lock file is looked at. The standard library of Go is not one of the file: which one builds the program
// stands in mise.lock. only are those of which the version is pinned, nil for all.
func counted(name, kind string, only map[string]bool) bool {
	return !(kind == "Go" && (name == "stdlib" || name == "toolchain")) && (only == nil || only[keyOf(kind, name)])
}

var aPin = regexp.MustCompile(`(?m)^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[[^\]]*\])?\s*===?\s*[^\s;#,]+\s*(?:$|[;#\\]|--hash)`)

// pinned are the libraries of a requirements file whose version stands there. "requests>=2.0" says nothing about which one is taken.
func pinned(l *lock) map[string]bool {
	if l.called != "requirements.txt" {
		return nil
	}
	some := map[string]bool{}
	for _, m := range aPin.FindAllSubmatch(l.text, -1) {
		some[keyOf("PyPI", string(m[1]))] = true
	}
	return some
}

// lineOf is where a library stands in its lock file, 0 when nobody finds it.
func (l *lock) lineOf(f fault) int {
	wants, first := keyOf(l.kind, f.Name), 0
	n := 0
	for line := range bytes.Lines(l.text) {
		n++
		text := keyOf(l.kind, string(line))
		at := strings.Index(text, wants)
		if at < 0 || !apart(text, at, len(wants)) {
			continue
		}
		if strings.Contains(text, keyOf(l.kind, f.Version)) {
			return n
		}
		first = cmp.Or(first, n)
	}
	return first
}

// apart says that a word is a whole one: "react" does not stand in "react-dom".
func apart(text string, at, length int) bool {
	part := func(c byte) bool {
		return c == '-' || c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z'
	}
	return (at == 0 || !part(text[at-1])) && (at+length >= len(text) || !part(text[at+length]))
}

func slashDir(name string) string { return path.Dir(name) }
