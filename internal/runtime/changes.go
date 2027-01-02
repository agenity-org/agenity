package runtime

import (
	"bytes"
	"cmp"
	"context"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"
)

// What an agent changed in its repository, for a person who looks at it in the browser.
//
// The repository and its settings belong to the agent, and git starts programs that settings
// name. So the daemon never runs git on it as itself. The script runs where the agent runs
// and with its rights: in its container, or as a process like the agent. It also leaves the
// settings of the repository out (changes.sh). What comes back is read like the word of a
// stranger, and never as "nothing changed" when something went wrong.

//go:embed changes.sh
var changesScript string

var (
	// ErrNoPlace says that the container of the agent does not run. Nobody looks into its
	// folder from outside.
	ErrNoPlace = errors.New("the agent does not run. Start it to see its changes")
	// ErrSlowLook says that git was not ready in time and was stopped.
	ErrSlowLook = errors.New("git took too long and was stopped")
	// ErrNoSuchFile says that a file was asked for that no list had.
	ErrNoSuchFile = errors.New("there is no such file")
)

// How much one look may take. Only tests change lookTime.
var lookTime = 20 * time.Second

const (
	mostFiles   = 500
	mostLines   = 4000 // of the difference of one file
	mostOfALine = 2000 // bytes
	mostAnswer  = 4 << 20
)

// looks bounds how many people, or pages, make git work at the same time.
var looks = make(chan struct{}, 4)

// Changes is what differs from the last commit, and what is not sent yet.
type Changes struct {
	Repository bool          `json:"repository"`
	Branch     string        `json:"branch,omitempty"`
	NoCommit   bool          `json:"no_commit,omitempty"` // nobody made a commit yet
	Files      []ChangedFile `json:"files"`
	MoreFiles  int           `json:"more_files,omitempty"` // changed too, but not in Files
	Lying      []LyingFile   `json:"lying"`                // all that lie in the folder now
	MoreLying  int           `json:"more_lying,omitempty"` // lie there too, but not in Lying
	Remote     bool          `json:"remote"`               // there is a place to send commits to
	Unsent     int           `json:"unsent"`               // more than 1000 when it is 1001
	Commits    []Commit      `json:"commits"`              // the newest of the unsent
	// NotNoted: this copy does not note what was sent on its branch, as one that was made
	// with a single other branch. Then the unsent ones may have been sent.
	NotNoted   bool `json:"not_noted,omitempty"`
	NotCounted bool `json:"not_counted,omitempty"` // git could not say what is unsent
	// Agents are all that work in this repository, by name.
	Agents []string `json:"agents"`

	// Own: there is no repository, and the folder is one that Agenity made for the agent. Lying is
	// what the agent made there, and Files are the repositories that lie in it.
	Own bool `json:"own,omitempty"`
}

// ChangedFile is one file that differs. ID is its exact name, Path how a person reads it.
type ChangedFile struct {
	ID     string `json:"id"`
	Path   string `json:"path"`
	Is     string `json:"is"`               // new, changed or gone
	Folder bool   `json:"folder,omitempty"` // a new folder with a repository of its own
}

// LyingFile is one that is there, changed or not. ID and Path are as in ChangedFile.
type LyingFile struct {
	ID   string `json:"id"`
	Path string `json:"path"`
}

// Commit is one that was not sent yet.
type Commit struct {
	ID      string `json:"id"`
	At      int64  `json:"at"` // seconds since 1970
	Subject string `json:"subject"`
}

// Difference is what changed in one file. All of it is empty when nothing did.
type Difference struct {
	Parts  []Part `json:"parts"`
	Cut    bool   `json:"cut,omitempty"`    // there is more
	Binary bool   `json:"binary,omitempty"` // no text, or over 1 MB
	Link   bool   `json:"link,omitempty"`   // it is or was a link; the lines say where to
	Rights bool   `json:"rights,omitempty"` // whether it is a program changed
	Empty  bool   `json:"empty,omitempty"`  // it came or went, and has no line
}

// Part is some lines that follow each other. Each begins with "+", "-" or " ".
type Part struct {
	From  int      `json:"from"` // the number of the first line, in the file as it is now
	Lines []string `json:"lines"`
}

// Changes looks at the repository in which the agent works.
func (r *Runtime) Changes(ctx context.Context, name string) (*Changes, error) {
	_, info := r.Get(name)
	if info == nil {
		return nil, ErrNoPlace
	}
	answer, err := r.look(ctx, info, "all", "")
	if err != nil {
		return nil, err
	}
	c, up, err := readChanges(answer)
	if err != nil {
		return nil, err
	}
	c.Agents = []string{info.Name}
	if c.Repository || c.Own {
		c.Agents = r.workingIn(info, up)
	}
	return c, nil
}

// Difference looks at one file of the repository in which the agent works. id comes from
// the list of its changes.
func (r *Runtime) Difference(ctx context.Context, name, id string) (*Difference, error) {
	return r.oneFile(ctx, name, id, "one")
}

// Whole is Difference with every line of the file, as if it were new.
func (r *Runtime) Whole(ctx context.Context, name, id string) (*Difference, error) {
	return r.oneFile(ctx, name, id, "whole")
}

// theFile is the name that an ID of a list stands for.
func theFile(id string) (string, error) {
	file, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil || len(file) > 4096 || !filepath.IsLocal(string(file)) || bytes.IndexByte(file, 0) >= 0 {
		return "", ErrNoSuchFile
	}
	return string(file), nil
}

func (r *Runtime) oneFile(ctx context.Context, name, id, what string) (*Difference, error) {
	file, err := theFile(id)
	if err != nil {
		return nil, err
	}
	_, info := r.Get(name)
	if info == nil {
		return nil, ErrNoPlace
	}
	answer, err := r.look(ctx, info, what, file)
	if err != nil {
		return nil, err
	}
	text, ok := answer["text"]
	if !ok {
		return nil, errOddAnswer
	}
	return readDifference(string(text.bytes), text.cut), nil
}

var errOddAnswer = errors.New("git gave an answer that cannot be read")

// look runs the script in the place of the agent and returns its answers by name.
func (r *Runtime) look(ctx context.Context, info *SessionInfo, what, file string) (map[string]frame, error) {
	return r.lookFor(ctx, info, what, file, lookTime)
}

func (r *Runtime) lookFor(ctx context.Context, info *SessionInfo, what, file string, long time.Duration) (map[string]frame, error) {
	out := &firstBytes{most: mostAnswer}
	if err := r.inItsPlace(ctx, info, what, file, looks, long, out); err != nil {
		return nil, err
	}
	return readAnswer(out.kept)
}

// readAnswer is readFrames, and an error when the script says that git failed.
func readAnswer(out []byte) (map[string]frame, error) {
	answer, err := readFrames(out)
	if err != nil {
		return nil, err
	}
	if e, failed := answer["error"]; failed {
		return nil, fmt.Errorf("git says: %s", visible(strings.Join(strings.Fields(string(e.bytes)), " ")))
	}
	return answer, nil
}

// inItsPlace runs the script in the place of the agent. It waits until one of the places in
// line is free, and lets the script work for as long as length says.
func (r *Runtime) inItsPlace(ctx context.Context, info *SessionInfo, what, file string, line chan struct{}, length time.Duration, out io.Writer) error {
	far := cmp.Or(info.run, r.farOf(info.ID))
	contained := !r.sharedHome() && far == nil
	if info.Exited && (contained || info.Where != "") || info.Where != "" && far == nil {
		return ErrNoPlace
	}
	// In a container a timer in there ends the script, because nothing there ends with the
	// client out here, and the client waits a little longer.
	limit := length
	if contained {
		limit += 5 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	if contained {
		r.awaitPlace(ctx, info)
	}
	select {
	case line <- struct{}{}:
		defer func() { <-line }()
	case <-ctx.Done():
		return ErrSlowLook
	}

	run := []string{"/bin/sh", "-c", changesScriptHere(), "sh", what, r.ownPlace(info)}
	if far != nil {
		return r.inFarPlace(ctx, far, append(run, farHome), file, length, out)
	}
	if contained {
		seconds := strconv.FormatFloat(length.Seconds(), 'f', -1, 64)
		command := podmanArgs()
		if r.containerRuntime.Name() == "docker" {
			command = []string{"docker"}
		}
		run = slices.Concat(command, []string{"exec", "-i", containerNamePrefix(r.instanceUUID) + cmp.Or(info.container, info.Name),
			"timeout", "-k", "2", seconds}, run)
	}
	cmd := exec.CommandContext(ctx, run[0], run[1:]...)
	words := &firstBytes{most: 2000}
	cmd.Stdin, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = strings.NewReader(file), out, words, 2*time.Second
	if !contained {
		if err := info.folder.still(); err != nil {
			return err
		}
		cmd.Dir = info.Cwd
		cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
			name, _, _ := strings.Cut(kv, "=")
			return !inherits(name, nil, false)
		})
		if r.anew() {
			if err := r.gitOfAnAgent(info.Cwd); (what == "pack" || what == "files") && errors.As(err, &noGitThere{}) {
				cmd.Env = append(cmd.Env, "AGENITY_NO_GIT=1") // its files go along all the same
			} else if err != nil {
				return err
			}
			cmd.Env = append(cmd.Env, "AGENITY_BESIDE=1") // for changes.sh
		}
		// git is a child of the script, and both have to end.
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	}
	err := cmd.Run()
	if ctx.Err() != nil {
		if !contained && cmd.Process != nil {
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		}
		return ErrSlowLook
	}
	if err != nil {
		if code := cmd.ProcessState.ExitCode(); contained && (code == 124 || code == 137) {
			return ErrSlowLook
		}
		if contained {
			if runs, _, asked := r.containerRuntime.ProbeContainerRunning(cmp.Or(info.container, info.Name)); !runs && asked == nil {
				return ErrNoPlace
			}
		}
		failed := "git could not be asked"
		if what == "take" || what == "show" || what == "there" {
			failed = "the files could not be packed"
		}
		return fmt.Errorf("%s: %w (%s)", failed, err, visible(strings.TrimSpace(string(words.kept))))
	}
	return nil
}

// ownPlace is the folder that Agenity made for the agent, as the script sees it there, "" when it
// works in another one.
func (r *Runtime) ownPlace(info *SessionInfo) string {
	dir, own := r.ownFolder(info.folder.real)
	switch {
	case !own || info.Where != "":
		return ""
	case r.sharedHome():
		return dir
	}
	return info.folder.at
}

// placeTakes is how long after the start of an agent its container may still be made.
const placeTakes = 15 * time.Second

// awaitPlace returns when the container of an agent that was started just now runs. The
// program of an agent runs a moment before that, and the page asks at once.
func (r *Runtime) awaitPlace(ctx context.Context, info *SessionInfo) {
	for time.Since(info.CreatedAt) < placeTakes {
		if runs, _, err := r.containerRuntime.ProbeContainerRunning(cmp.Or(info.container, info.Name)); err == nil && runs {
			return
		}
		if _, now := r.Get(info.Name); now == nil || now.Exited {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// firstBytes keeps the first bytes that it gets and lets the writer go on.
type firstBytes struct {
	most int
	kept []byte
}

func (f *firstBytes) Write(p []byte) (int, error) {
	f.kept = append(f.kept, p[:min(len(p), f.most-len(f.kept))]...)
	return len(p), nil
}

var _ io.Writer = (*firstBytes)(nil)

// frame is one answer of the script; cut says that there was more.
type frame struct {
	bytes []byte
	cut   bool
}

func readFrames(out []byte) (map[string]frame, error) {
	answer := map[string]frame{}
	for len(out) > 0 {
		line, rest, ok := bytes.Cut(out, []byte("\n"))
		head := strings.Split(string(line), " ")
		if !ok || len(head) != 3 {
			return nil, errOddAnswer
		}
		sent, err := strconv.ParseUint(head[1], 10, 31)
		size, err2 := strconv.ParseUint(head[2], 10, 63)
		if err != nil || err2 != nil || sent > size || sent > uint64(len(rest)) {
			return nil, errOddAnswer
		}
		answer[head[0]] = frame{bytes: rest[:sent], cut: sent < size}
		out = rest[sent:]
	}
	return answer, nil
}

// pieces are the parts of the answer that end with a NUL. One that was cut is left out.
func (f frame) pieces() []string {
	all := strings.Split(string(f.bytes), "\x00")
	return all[:len(all)-1]
}

// readChanges also returns how many folders the repository begins above the agent's own.
func readChanges(answer map[string]frame) (c *Changes, up int, err error) {
	c = &Changes{Files: []ChangedFile{}, Lying: []LyingFile{}, Commits: []Commit{}}
	facts, ok := answer["facts"]
	if !ok {
		return nil, 0, errOddAnswer
	}
	noted, counted, total, isThere, lying := false, false, 0, false, 0
	for line := range strings.Lines(string(facts.bytes)) {
		word, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		number, _ := strconv.Atoi(value)
		switch number = max(number, 0); word {
		case "none":
			return c, 0, nil
		case "own":
			c.Own = true
		case "up":
			up, isThere = number, true
		case "branch":
			c.Branch = visible(value)
		case "no-commit":
			c.NoCommit = true
		case "changed", "new":
			total += number
		case "lying":
			lying = number
		case "remote":
			c.Remote = true
		case "noted":
			noted = true
		case "unsent":
			c.Unsent, counted = number, true
		}
	}
	changed, ok1 := answer["changed"]
	added, ok2 := answer["new"]
	if !isThere || !ok1 || !ok2 {
		return nil, 0, errOddAnswer
	}
	c.Repository = !c.Own
	c.NotNoted = c.Remote && !noted && !c.NoCommit
	c.NotCounted = c.Remote && !counted && !c.NoCommit

	is, read := map[string]string{}, 0
	for pair := range slices.Chunk(changed.pieces(), 2) {
		if len(pair) < 2 {
			break
		}
		read++
		switch path := pair[1]; {
		case pair[0] == "A":
			is[path] = "new"
		case pair[0] == "D" && is[path] == "":
			is[path] = "gone"
		default:
			is[path] = "changed"
		}
	}
	for _, path := range added.pieces() {
		read++
		if is[path] == "" {
			is[path] = "new"
		} else {
			is[path] = "changed" // git forgot it, but the file is there
		}
	}
	for path, how := range is {
		c.Files = append(c.Files, ChangedFile{
			ID: base64.RawURLEncoding.EncodeToString([]byte(path)), Path: visible(path), Is: how, Folder: strings.HasSuffix(path, "/"),
		})
	}
	slices.SortFunc(c.Files, func(a, b ChangedFile) int { return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.ID, b.ID)) })
	// A file that two sides of a merge changed is named more than once.
	names := answer["lying"].pieces()
	came := len(names)
	slices.Sort(names)
	for _, path := range slices.Compact(names) {
		if is[path] != "gone" && !strings.HasSuffix(path, "/") {
			c.Lying = append(c.Lying, LyingFile{ID: base64.RawURLEncoding.EncodeToString([]byte(path)), Path: visible(path)})
		}
	}
	c.MoreLying = max(lying-came, 0)
	if over := len(c.Lying) - mostFiles; over > 0 {
		c.Lying, c.MoreLying = c.Lying[:mostFiles], c.MoreLying+over
	}
	c.MoreFiles = max(total-read, 0)
	if over := len(c.Files) - mostFiles; over > 0 {
		c.Files, c.MoreFiles = c.Files[:mostFiles], c.MoreFiles+over
	}

	for _, piece := range answer["commits"].pieces() {
		if part := strings.SplitN(piece, "\t", 3); len(part) == 3 {
			at, _ := strconv.ParseInt(part[1], 10, 64)
			c.Commits = append(c.Commits, Commit{ID: visible(part[0]), At: at, Subject: visible(shortened(part[2]))})
		}
	}
	return c, up, nil
}

// readDifference reads what `git diff` prints for one file. A file that became a link, or
// the other way round, comes as two: gone and new.
func readDifference(text string, cut bool) *Difference {
	d := &Difference{Parts: []Part{}, Cut: cut}
	old, now, count, returns := 0, 0, 0, 0 // the first two: lines that the part still has
	for line := range strings.Lines(text) {
		whole := strings.HasSuffix(line, "\n")
		line = strings.TrimSuffix(line, "\n")
		if old <= 0 && now <= 0 {
			switch {
			case strings.HasPrefix(line, "@@ "):
				var from int
				old, from, now = readPlace(line)
				d.Parts = append(d.Parts, Part{From: max(from, 1), Lines: []string{}})
			case strings.HasPrefix(line, "Binary files "):
				d.Binary = true
			case strings.HasPrefix(line, "new file mode "), strings.HasPrefix(line, "deleted file mode "):
				d.Empty = true
				d.Link = d.Link || strings.HasSuffix(line, " 120000")
			case strings.HasPrefix(line, "index ") && strings.HasSuffix(line, " 120000"):
				d.Link = true
			case strings.HasPrefix(line, "new mode "):
				d.Rights = true
			}
			continue
		}
		switch line[:min(len(line), 1)] {
		case "+":
			now--
		case "-":
			old--
		case " ":
			old, now = old-1, now-1
		default: // "\ No newline at end of file"
			continue
		}
		if count == mostLines || !whole && cut {
			d.Cut = true
			break
		}
		count++
		if strings.HasSuffix(line, "\r") {
			returns++
		}
		short := shortened(line)
		d.Cut = d.Cut || len(short) < len(line)
		last := &d.Parts[len(d.Parts)-1]
		last.Lines = append(last.Lines, short)
	}
	d.Empty = d.Empty && len(d.Parts) == 0 && !d.Binary
	for _, part := range d.Parts {
		for i, line := range part.Lines {
			if returns >= count { // so this file ends its lines, and it is no change
				line = strings.TrimSuffix(line, "\r")
			}
			part.Lines[i] = visible(line)
		}
	}
	return d
}

// readPlace reads "@@ -12,3 +14,5 @@": how many lines were there, and where how many are now.
func readPlace(line string) (old, from, now int) {
	field := append(strings.Fields(line), "", "", "")
	_, was, several := strings.Cut(field[1], ",")
	if old, _ = strconv.Atoi(was); !several {
		old = 1
	}
	first, are, several := strings.Cut(strings.TrimPrefix(field[2], "+"), ",")
	if now, _ = strconv.Atoi(are); !several {
		now = 1
	}
	from, _ = strconv.Atoi(first)
	return old, from, now
}

// shortened is the beginning of a very long line, with no half letter at its end.
func shortened(line string) string {
	if len(line) <= mostOfALine {
		return line
	}
	end := mostOfALine
	for end > mostOfALine-utf8.UTFMax && !utf8.RuneStart(line[end]) {
		end--
	}
	return line[:end]
}

// visible shows what would not be seen, or would make the rest look like something else: a
// name with a line end in it, or a sign that turns the direction of the text.
func visible(s string) string {
	return strings.Map(func(c rune) rune {
		switch {
		case c == '\t':
			return c
		case c < ' ':
			return '\u2400' + c
		case c == 0x7f:
			return '\u2421'
		case c >= 0x80 && c < 0xa0, unicode.Is(unicode.Bidi_Control, c):
			return utf8.RuneError
		}
		return c
	}, s)
}

// workingIn names the agents that work in the same repository. It begins up folders above
// the one of this agent.
func (r *Runtime) workingIn(info *SessionInfo, up int) []string {
	names := []string{info.Name}
	top := r.workplace(info)
	if top == "" {
		return names
	}
	for ; up > 0 && filepath.Dir(top) != top; up-- {
		top = filepath.Dir(top)
	}
	// The number comes from the container, which has no more of the machine than the folder.
	if !r.sharedHome() && !inside(top, info.folder.real) {
		top = info.folder.real
	}
	r.mu.Lock()
	var others []*SessionInfo
	for _, other := range r.info {
		if other.Name != info.Name && !other.Exited {
			others = append(others, copyOf(other))
		}
	}
	r.mu.Unlock()
	for _, other := range others {
		if at := r.workplace(other); at != "" && inside(at, top) {
			names = append(names, other.Name)
		}
	}
	slices.Sort(names)
	return names
}

// workplace is where the agent's folder lies on this machine, without a link, or "".
func (r *Runtime) workplace(info *SessionInfo) string {
	at := info.Cwd
	if !r.sharedHome() || info.folder.real != "" {
		rel, err := filepath.Rel(info.folder.at, info.Cwd)
		if err != nil || info.folder.real == "" || !filepath.IsLocal(rel) {
			return ""
		}
		at = filepath.Join(info.folder.real, rel)
	}
	if at == "" {
		return ""
	}
	at, err := filepath.EvalSymlinks(at)
	if err != nil {
		return ""
	}
	return at
}

// withoutVersions says to an agent what lies in its folder, which is no repository.
func (c *Changes) withoutVersions() string {
	text := "It has no repository."
	if c == nil || !c.Own {
		return text
	}
	var files, repositories []string
	for _, f := range c.Lying[:min(len(c.Lying), mostNamed)] {
		files = append(files, "`"+f.Path+"`")
	}
	for _, f := range c.Files[:min(len(c.Files), mostNamed)] {
		repositories = append(repositories, "`"+f.Path+"`")
	}
	n := len(c.Lying) + c.MoreLying
	if n == 0 && len(repositories) == 0 {
		return text + " Nothing lies in it yet."
	}
	if more := n - len(files); more > 0 {
		files = append(files, fmt.Sprintf("%d more", more))
	}
	if n > 0 {
		text += " " + manyOf(n, "file lies", "files lie") + " in it: " + strings.Join(files, ", ") + "."
	}
	if len(repositories) > 0 {
		text += " " + strings.Join(repositories, ", ") + ": a repository of its own. Look there at `git status` and `git log`."
	}
	return text
}
