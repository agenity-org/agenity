package safety

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// File is one of a commit.
type File struct {
	Path, Blob string
	Size       int64  // -1 where nobody has said it
	Commit     string // of one that stands in no newest commit any more
}

// key is what is remembered of it: some rules look at the name too.
func (f File) key() string { return f.Blob + " " + f.Path }

// Repo is a repository as git lays it open. No program of the project and no setting of it is in force there.
type Repo struct {
	// Git runs git in it.
	Git func(ctx context.Context, in io.Reader, out io.Writer, args ...string) error
}

func (r Repo) says(ctx context.Context, args ...string) (string, error) {
	var out bytes.Buffer
	err := r.Git(ctx, nil, &out, args...)
	return out.String(), err
}

// List are the files of a commit or a tree. A link is none, and neither is another repository in it.
func (r Repo) List(ctx context.Context, of string) (all []File, err error) {
	said, err := r.says(ctx, "ls-tree", "-r", "-l", "-z", "--full-tree", of)
	if err != nil {
		return nil, err
	}
	for entry := range strings.SplitSeq(said, "\x00") {
		about, name, _ := strings.Cut(entry, "\t")
		if f := strings.Fields(about); len(f) == 4 && f[1] == "blob" && strings.HasPrefix(f[0], "100") {
			size, _ := strconv.ParseInt(f[3], 10, 64)
			all = append(all, File{Path: name, Blob: f[2], Size: size})
		}
	}
	return all, nil
}

// mostCommits is how many of a branch, or of the history of a project, are gone through.
const mostCommits = 20000

// Older are the files that the commits up to one have brought, the newest first, without those of the commits up to but. "" is all.
func (r Repo) Older(ctx context.Context, but, commit string) (all []File, err error) {
	args := []string{"log", "--format=%x01%H", "--raw", "-z", "--no-abbrev", "--no-renames", "-n", strconv.Itoa(mostCommits), commit}
	if but != "" {
		args = append(args, "^"+but)
	}
	said, err := r.says(ctx, args...)
	if err != nil {
		return nil, err
	}
	at, has := "", map[string]bool{}
	fields := strings.Split(said, "\x00")
	for i := 0; i < len(fields); i++ {
		one := strings.TrimLeft(fields[i], "\n")
		if hash, is := strings.CutPrefix(one, "\x01"); is {
			at = strings.TrimSpace(hash)
			continue
		}
		f := strings.Fields(one) // ":100644 100644 <old> <new> M", and the name comes next
		if len(f) != 5 || f[0][0] != ':' || i+1 == len(fields) {
			continue
		}
		i++
		if file := (File{Path: fields[i], Blob: f[3], Size: -1, Commit: at}); strings.HasPrefix(f[1], "100") && !has[file.key()] {
			has[file.key()] = true
			all = append(all, file)
		}
	}
	return all, nil
}

// Read gives each the text of these blobs, nil for one that has more than most bytes.
func (r Repo) Read(ctx context.Context, blobs []string, most int64, each func(blob string, text []byte) error) error {
	if len(blobs) == 0 {
		return nil
	}
	ctx, end := context.WithCancel(ctx)
	defer end()
	from, to := io.Pipe()
	over := make(chan error, 1)
	go func() {
		err := r.Git(ctx, strings.NewReader(strings.Join(blobs, "\n")+"\n"), to, "cat-file", "--batch")
		_ = to.CloseWithError(errors.Join(err, io.EOF))
		over <- err
	}()
	err := func() error {
		all := bufio.NewReaderSize(from, 1<<16)
		for _, blob := range blobs {
			head, err := all.ReadString('\n')
			if err != nil {
				return err
			}
			f := strings.Fields(head)
			if len(f) != 3 {
				return fmt.Errorf("git has no file %s", blob)
			}
			size, err := strconv.ParseInt(f[2], 10, 64)
			if err != nil {
				return err
			}
			var text []byte
			if size <= most {
				text = make([]byte, size)
				_, err = io.ReadFull(all, text)
			} else {
				_, err = io.CopyN(io.Discard, all, size)
			}
			if err == nil {
				_, err = all.Discard(1)
			}
			if err == nil {
				err = each(blob, text)
			}
			if err != nil {
				return err
			}
		}
		return nil
	}()
	end()
	_ = from.Close()
	if ran := <-over; err != nil && ran != nil && ctx.Err() == nil {
		err = errors.Join(err, ran)
	}
	return err
}

// ─── which files are what ────────────────────────────────────────

const mostText = 1 << 20 // bytes of a file that somebody looks at

// notOurs is what others have written, or a program.
var notOurs = regexp.MustCompile(`(^|/)(node_modules|vendor|third_party|dist|\.venv|venv|site-packages)/|\.min\.(js|css)$|\.pb\.go$|_pb2(_grpc)?\.py$|(^|/)zz_generated|\.d\.[cm]?ts$`)

// IsOurs says that a file is written in this project, and not by others or by a program.
func IsOurs(name string) bool { return !notOurs.MatchString(name) }

// aTest are files that run only in a check. testdata is what tests are tried on.
var aTest = regexp.MustCompile(`(^|/)(tests?|__tests__|testdata|spec|e2e|fixtures|__mocks__|cypress)/|_test\.(go|py|rs|js|ts)$|\.(test|spec|stories|cy)\.[cm]?[jt]sx?$|(^|/)(test_[^/]*|conftest)\.py$`)

// IsTest says whether a file is one of the tests.
func IsTest(name string) bool { return aTest.MatchString(name) }

// settings are files in which a password is meant to stand, so what looks like one there is no guess. Examples have none.
var (
	settings = regexp.MustCompile(`(^|/)\.env(\.[\w.-]+)?$|\.tfvars$|(^|/)\.(npmrc|pypirc|netrc|pgpass)$|(^|/)credentials(\.json)?$`)
	examples = regexp.MustCompile(`(?i)(example|sample|template|dist|defaults?|test)$`)
)

// codeOf are the files in which the rules know insecure code.
var codeOf = strings.Fields(".go .py .js .jsx .mjs .cjs .ts .tsx .mts .cts")

func isCode(name string) bool {
	return slices.Contains(codeOf, path.Ext(name)) && !notOurs.MatchString(name) && !aTest.MatchString(name)
}

// lockOf is the kind of a lock file and the name under which osv-scanner knows it, "" for another file. In a requirements file only a version
// that is pinned says what is there, see pinned.
func lockOf(name string) (kind, called string) {
	base := path.Base(name)
	if notOurs.MatchString(name) || strings.Contains("/"+name, "/testdata/") {
		return "", ""
	}
	if strings.HasPrefix(base, "requirements") && path.Ext(base) == ".txt" || path.Base(path.Dir(name)) == "requirements" && path.Ext(base) == ".txt" {
		base = "requirements.txt"
	}
	return kinds[base], base
}

func isBinary(text []byte) bool { return bytes.IndexByte(text[:min(len(text), 8000)], 0) >= 0 }

// lines are the sums of the lines of a file, each without its blanks: by them a finding is known again when something else in the file
// has changed, or the file has another name.
type lines []uint64

func linesOf(text []byte) (all lines) {
	for line := range bytes.Lines(text) {
		sum := sha256.Sum256(bytes.Join(bytes.Fields(line), nil))
		all = append(all, binary.BigEndian.Uint64(sum[:]))
	}
	return all
}

// of is the sum of some lines, counted from 1.
func (l lines) of(rule string, from, to int) string {
	sum := sha256.New()
	_, _ = io.WriteString(sum, rule)
	for i := max(from, 1); i <= min(max(to, from), from+9, len(l)); i++ {
		_ = binary.Write(sum, binary.BigEndian, l[i-1])
	}
	return fmt.Sprintf("%x", sum.Sum(nil)[:8])
}
