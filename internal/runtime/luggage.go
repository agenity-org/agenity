package runtime

import (
	"bufio"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

// The luggage of an agent that goes on in another place: what it has that no server has, above all the
// files that are in no commit. It goes over Agenity's own line and never to the Git server. Nobody can
// tell a key from its name for sure, and what is on a server once has to count as read. The Git server
// gets the commits of the agent, because it made those to be sent.
//
// The place of the agent packs it (changes.sh, "pack", and "folder" for one that works in no repository). Agenity
// keeps it in a file, which the row of the agent names before the old place goes away. The new place lays it
// into the fresh clone (lay.sh), and gets it again when its container is lost and the branch is still where it was.

//go:embed lay.sh
var layScript string

// luggage is that of one agent. Its file lies in the folder luggage of the state folder.
type luggage struct {
	File   string    `json:"file,omitempty"` // "" when all of its work is at the Git server
	At     time.Time `json:"at"`
	Files  []string  `json:"files,omitempty"`  // what is in no commit, for a person who takes the agent away
	Made   []string  `json:"made,omitempty"`   // what programs make again, and what did not come along
	Talk   string    `json:"talk,omitempty"`   // the ID of the conversation with which it goes on, see keeps_work.go
	Record string    `json:"record,omitempty"` // the file of that, beside File
}

func (r *Runtime) luggageDir() string { return filepath.Join(r.stateDir, "luggage") }

func (r *Runtime) luggageAt(k *luggage) string {
	return filepath.Join(r.luggageDir(), filepath.Base(k.File))
}

func (r *Runtime) recordIn(k *luggage) string {
	return filepath.Join(r.luggageDir(), filepath.Base(k.Record))
}

// staysError is a reason why nothing can be packed that does not go away by itself: the agent has to do
// something first.
type staysError struct {
	error
	all string // what the person reads once for all to whom that happens, "" for a line about this one
}

func (e staysError) Unwrap() error { return e.error }

// packOrder is what changes.sh gets to pack.
type packOrder struct {
	ends  bool   // the place is gone after that, so all has to come along
	whole bool   // it works in no repository that Agenity knows
	look  bool   // nothing is packed: files are those that are in no commit
	stood bool   // the agent does not run and its folder stays: what is too large stays there, because nobody can make room
	files bool   // without git: its files go along as they lie there
	alone bool   // nobody else works in this folder
	most  int64  // KB
	notes string // the folder of what Claude Code noted for itself, "" when the script finds it
}

const mostLuggage = 256 << 10 // KB

// packed is what the script says about it.
type packed struct {
	kept       *luggage // nil when there is nothing
	head       string
	unfinished bool     // something is in no commit
	refs       bool     // branches, tags or stashes go along
	filesOnly  bool     // no git runs in its folder, so all goes along as files and no commit does
	files      []string // in no commit
	left       []string // files that stay
	made       []string // that programs make again
}

// packs gets the luggage of an agent out of its place. Nothing changes there.
func (r *Runtime) packs(info *SessionInfo, o packOrder) (p packed, err error) {
	word := func(is bool, word string) string {
		if is {
			return word
		}
		return "no"
	}
	if strings.ContainsAny(o.notes, "\n\r") {
		o.notes = ""
	}
	what := "pack"
	if o.whole {
		what = "folder"
	} else if o.files {
		what = "files"
	}
	how := word(o.ends, "ends")
	if o.look {
		how = "look"
	} else if o.stood {
		how = "stood"
	}
	order := strings.Join([]string{how, word(o.alone, "alone"), strconv.FormatInt(o.most, 10), o.notes}, "\n") + "\n"
	ctx, cancel := context.WithCancel(context.Background())
	from, to := io.Pipe()
	over := make(chan struct{})
	go func() {
		defer close(over)
		_ = to.CloseWithError(r.inItsPlace(ctx, info, what, order, takes, saveTime, to))
	}()
	defer func() {
		cancel()
		_ = from.Close()
		<-over
	}()
	in := bufio.NewReader(from)
	head, follows, err := readHead(in)
	if err != nil {
		return p, fmt.Errorf("its work could not be packed: %w", err)
	}
	answer, err := readAnswer(head)
	if err != nil {
		return p, fmt.Errorf("its work could not be packed: %w", err)
	} else if why, stays := answer["stays"]; stays {
		return p, staysError{error: errors.New(visible(string(why.bytes)))}
	}
	for line := range strings.Lines(string(answer["facts"].bytes)) {
		switch word, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " "); word {
		case "none":
			return p, errors.New("it does not work in a repository")
		case "head":
			p.head = value
		case "unfinished":
			p.unfinished = true
		case "refs":
			p.refs = true
		case "files-only":
			p.filesOnly = true
		}
	}
	p.left, p.made, p.files = namesIn(answer["left"]), namesIn(answer["made"]), namesIn(answer["files"])
	if follows {
		if p.kept, err = r.keepsLuggage(in); err != nil {
			return p, fmt.Errorf("its work could not be packed: %w", err)
		}
		p.kept.Files, p.kept.Made = p.files, p.made
	}
	return p, nil
}

// readHead reads the frames of an answer up to the archive, and says whether one follows.
func readHead(in *bufio.Reader) (head []byte, follows bool, err error) {
	for len(head) < mostAnswer {
		line, err := in.ReadString('\n')
		if err == io.EOF && line == "" {
			return head, false, nil
		} else if err != nil {
			return nil, false, err
		} else if line == "tar 0 0\n" {
			return head, true, nil
		}
		parts := strings.Fields(line)
		if len(parts) != 3 {
			return nil, false, errOddAnswer
		}
		n, err := strconv.ParseUint(parts[1], 10, 22)
		if err != nil {
			return nil, false, errOddAnswer
		}
		bytes := make([]byte, n)
		if _, err := io.ReadFull(in, bytes); err != nil {
			return nil, false, err
		}
		head = append(append(head, line...), bytes...)
	}
	return nil, false, errOddAnswer
}

// namesIn are the files of a list, as a person reads them.
func namesIn(f frame) (all []string) {
	for _, name := range f.pieces() {
		if len(all) == mostLeft {
			return append(all, "and more")
		}
		all = append(all, visible(name))
	}
	return all
}

// keepsLuggage writes it into a file. It is there as a whole or not at all.
func (r *Runtime) keepsLuggage(in io.Reader) (*luggage, error) {
	if err := os.MkdirAll(r.luggageDir(), 0o700); err != nil {
		return nil, err
	}
	k := &luggage{File: uuid.NewString() + ".tar", At: time.Now().UTC()}
	f, err := os.OpenFile(r.luggageAt(k), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = io.Copy(f, in)
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		r.dropsLuggage(k)
		return nil, err
	}
	return k, nil
}

func (r *Runtime) dropsLuggage(k *luggage) {
	if k != nil && k.File != "" {
		_ = os.Remove(r.luggageAt(k))
	}
	if k != nil && k.Record != "" {
		_ = os.Remove(r.recordIn(k))
	}
}

// keepsOnly takes the files away that no row names any more. One that was just packed may stand in no row yet.
// As long as the row of an agent cannot be read nobody knows whose they are, and all of them stay.
func (r *Runtime) keepsOnly(now time.Time) {
	all, _ := os.ReadDir(r.luggageDir())
	r.mu.Lock()
	known := r.knowsAllLocked()
	var named, talks []string
	for _, d := range r.desired {
		talks = append(talks, d.moves.OpenCode.file())
		if d.took != nil && d.took.Back != nil {
			talks = append(talks, d.took.Back.OpenCode.file())
		}
		if k := d.moves.Kept; k != nil {
			named = append(named, k.File, k.Record)
		}
		if d.took != nil && d.took.Back != nil && d.took.Back.Kept != nil {
			named = append(named, d.took.Back.Kept.Record)
		}
	}
	r.mu.Unlock()
	if !known {
		return
	}
	r.keepsOnlyTalks(now, talks)
	for _, e := range all {
		if is, err := e.Info(); err == nil && !slices.Contains(named, e.Name()) && now.Sub(is.ModTime()) > saveTime+10*time.Minute {
			_ = os.Remove(filepath.Join(r.luggageDir(), e.Name()))
		}
	}
}

// besideHere is for what an agent had in its home, in a container of its own: the home here belongs to all.
const besideHere = ".agenity/from-its-container"

// laysHere lays it into a clone of this installation, in which nobody works yet. notes is the folder of
// Claude Code for what it notes there.
func (r *Runtime) laysHere(dir, notes string, k *luggage) error {
	if k == nil || k.File == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), saveTime)
	defer cancel()
	at, err := filepath.Abs(r.luggageAt(k))
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", layScript, "sh", at, filepath.Join(dir, besideHere), notes)
	words := &firstBytes{most: 2000}
	cmd.Dir, cmd.Stdout, cmd.Stderr, cmd.WaitDelay = dir, io.Discard, words, 2*time.Second
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return !inherits(name, nil, false)
	})
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("what it had in no commit could not be laid into its folder here: %w (%s)", err, visible(strings.TrimSpace(string(words.kept))))
	}
	return nil
}

// sendsLuggage gives it to the container that begins. An answer without anything says that there is none.
func (r *Runtime) sendsLuggage(w http.ResponseWriter, run *farRun) {
	if run.brings == nil || run.brings.File == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	f, err := os.Open(r.luggageAt(run.brings))
	var is fs.FileInfo
	if err == nil {
		defer f.Close()
		is, err = f.Stat()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[agenity-moves] what %q had in no commit cannot be read: %v\n", r.farAgent(run), err)
		http.Error(w, "What this agent had in no commit cannot be read.", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/x-tar")
	w.Header().Set("Content-Length", strconv.FormatInt(is.Size(), 10))
	_, _ = io.Copy(w, f)
}
