package safety

import (
	"archive/tar"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/agenity-org/agenity/internal/builtin"
)

// Somebody else looks, and Agenity judges: what a tool finds is compared, set aside and counted here, whoever the tool is
// (docs/adr/0101-who-looks-for-what-is-not-safe-is-a-connector.md).

// Parts are what somebody looks for, each of them alone. They have the names of the kinds of findings.
var Parts = []string{Library, Secret, Insecure}

// LooksFor says what each part is, for a person: somebody looks for it.
var LooksFor = map[string]string{Library: "known vulnerabilities", Secret: "secrets", Insecure: "insecure code"}

// Built are the tools in the image, by the part.
var Built = map[string]*builtin.Tools[Tool]{Library: {}, Secret: {}, Insecure: {}}

// Tool looks for one of the parts.
type Tool interface {
	// Version is the release that answers, and rules what else decides what it says, "" for nothing. As long as both stay the same nobody looks at a file twice.
	Version() (release, rules string)
	// Look looks through the files of w. An error says that it has not looked: then nobody says that all is well.
	Look(ctx context.Context, w *Work) (Answer, error)
}

// Lists is a tool for libraries with a list of its own of what is known. Of one without it an answer counts for a day.
type Lists interface {
	// Wants makes sure that there is a list for each of these kinds of library, and returns the day of the oldest one. It waits for one that is not there as long as ctx
	// lasts, and with fresh also for that of today. none are the kinds without any.
	Wants(ctx context.Context, h *Home, kinds []string, fresh bool) (day time.Time, none []string, err error)
	// Server is where the lists come from, for a person who looks why there is none.
	Server() string
}

// Explains is a tool that knows the words of its rules, so that nobody has to keep them beside each finding.
type Explains interface {
	Explain(rule string) (words, repair string)
}

// Doer is who looks for a part.
type Doer struct {
	ID, Name string // of the connector
	Tool     Tool
}

const by = " by "

// Stamp is another one as soon as somebody else looks, or with other rules.
func (d Doer) Stamp() string {
	release, rules := d.Tool.Version()
	return strings.TrimSpace(rules+" "+release) + by + d.ID
}

// Answer is what a tool has to say. A tool of somebody else says it in these words, see docs/PLUGINS.md.
type Answer struct {
	Found []Hit `json:"found"`
	// Libraries are all that stand in the lock files, whether something is known of them or not.
	Libraries []Named `json:"libraries"`
	// Unread are files that it could not read, or not wholly, and why.
	Unread map[string]string `json:"unread"`
}

// Hit is something that a tool has found.
type Hit struct {
	File string `json:"file"` // by the name with which it was given
	Line int    `json:"line"`
	End  int    `json:"end"`  // the last line of it, 0 for the same
	Rule string `json:"rule"` // or the name of a vulnerability
	// Level is critical, high, medium or low. A secret of low is a guess: it counts only where a password is meant to stand.
	Level  string `json:"level"`
	Words  string `json:"words"`  // what is wrong, in one line
	Repair string `json:"repair"` // what repairs it

	// Of a vulnerability:
	Library string   `json:"library"`
	Version string   `json:"version"`
	Also    []string `json:"also"`  // its other names
	Fixed   string   `json:"fixed"` // the first version without it
	Evil    bool     `json:"evil"`  // the library itself is made to do harm
}

// Named is a library in a lock file.
type Named struct {
	File    string `json:"file"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ReadAnswer reads an answer of somebody else. What lacks something is none.
func ReadAnswer(part string, text []byte) (a Answer, err error) {
	if err = json.Unmarshal(text, &a); err != nil {
		return a, err
	}
	switch {
	case a.Found == nil:
		return a, errors.New("it has no list “found”")
	case part == Library && a.Libraries == nil:
		return a, errors.New("it has no list “libraries”, so nobody knows which ones it has looked at")
	}
	for _, one := range a.Found {
		if one.Rule == "" || len(one.Rule) > 200 || InOneLine(one.Rule) != one.Rule || one.Line < 0 || part == Library && (one.Library == "" || one.Version == "") {
			return a, errors.New("something in “found” lacks its rule, its library or its version")
		}
	}
	return a, nil
}

// Given is a file that a tool looks at. For libraries it is a lock file.
type Given struct {
	Name string // in the place, below Folder; that of a file with code lies below CodeFolder
	Path string // in the project
	Kind string // of the libraries in a lock file, see kinds

	counts func(name string) bool
}

// Counts says whether a library in a lock file counts: the standard library of a language does not, and of one whose version is not pinned nobody knows which one it is.
func (g Given) Counts(name string) bool { return g.counts == nil || g.counts(name) }

// Home is what the tools have in the folder of Agenity.
type Home struct {
	Programs *Programs
	// Known has the lists of the tools. From is another address for them, for an installation with a mirror and for tests.
	Known, From string
	// Patience is how long a search waits for a list and for a program while they are fetched for the first time, 2 minutes when it is 0.
	Patience time.Duration
	Now      func() time.Time // for tests
}

func (h *Home) patience() time.Duration { return cmp.Or(h.Patience, 2*time.Minute) }

// Time is now.
func (h *Home) Time() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

// Work is what one tool looks at, and where. The place has the files already.
type Work struct {
	Place
	Home  *Home
	Files []Given
	Jobs  int // that it may run at once

	pack string // all files of the search
}

// File is the one that a program calls so.
func (w *Work) File(at string) (Given, bool) {
	for rest := filepath.ToSlash(at); ; {
		_, after, is := strings.Cut(rest, "/"+Folder+"/")
		if !is {
			return Given{}, false
		}
		if i := slices.IndexFunc(w.Files, func(g Given) bool { return g.Name == Folder+"/"+after }); i >= 0 {
			return w.Files[i], true
		}
		rest = "/" + after
	}
}

// Brings makes a program ready and says where it lies, as Command.At wants it.
func (w *Work) Brings(ctx context.Context, p Program) (at string, err error) {
	wait, end := context.WithTimeout(ctx, w.Home.patience())
	defer end()
	processor := w.Processor()
	if processor == "" {
		if at, err = w.Home.Programs.Here(wait, p); err != nil {
			return "", NotHere{err, p.server()}
		}
		return at, nil
	}
	packed, err := w.Home.Programs.Packed(wait, p, processor)
	if err != nil {
		return "", NotHere{err, p.server()}
	}
	file, err := os.Open(packed)
	if err != nil {
		return "", err
	}
	defer file.Close()
	return "", w.Lay(ctx, file)
}

// NotHere says that nobody could look, because a program or a service was not reached there. It is no answer about the files.
type NotHere struct {
	Err    error
	Server string
}

func (e NotHere) Error() string { return e.Err.Error() }
func (e NotHere) Unwrap() error { return e.Err }

// Lays puts more files below Folder, such as the rules of a tool.
func (w *Work) Lays(ctx context.Context, files map[string][]byte) error {
	var b bytes.Buffer
	pack, err := NewPack(&b)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		err = errors.Join(err, pack.Add(Folder+"/"+name, 0o644, int64(len(files[name])), bytes.NewReader(files[name])))
	}
	if err = errors.Join(err, pack.Close()); err != nil {
		return err
	}
	return w.Lay(ctx, &b)
}

// Texts gives each of the files with what is in it, for a tool that works somewhere else.
func (w *Work) Texts(each func(f Given, text []byte) error) error {
	file, err := os.Open(w.pack)
	if err != nil {
		return err
	}
	defer file.Close()
	plain, err := zstd.NewReader(file)
	if err != nil {
		return err
	}
	defer plain.Close()
	of := map[string]Given{}
	for _, f := range w.Files {
		of[f.Name] = f
	}
	for files := tar.NewReader(plain); ; {
		is, err := files.Next()
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return fmt.Errorf("the files of this search: %w", err)
		}
		f, wanted := of[is.Name]
		if !wanted {
			continue
		}
		text, err := io.ReadAll(files)
		if err != nil {
			return err
		}
		if err := each(f, text); err != nil {
			return err
		}
	}
}
