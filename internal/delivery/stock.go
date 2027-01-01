package delivery

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/klauspost/compress/zstd"
)

// The stock of a project is what its main branch needs: tools and packages, fetched once, in one
// file that Agenity holds and never opens. Each box gets a copy. It is made in a box of its own from
// the main branch alone, so no other branch can leave something there for the next round. There is one for
// each kind of processor: a program for another one does not start, and a cluster somewhere else, or one
// computer of a cluster, can have another one than this computer. See
// docs/adr/0039-each-round-has-a-box-of-its-own.md, point 7.

func (r *Rounds) stockOf(repo, processor string) string {
	return filepath.Join(r.folderOf(repo), "stock-"+filepath.Base(processor)+".tar.zst") // the box has said it
}

// lockFiles name what is fetched. When none of them has changed on the main branch, the stock is
// still the right one.
var lockFiles = strings.Fields("mise.toml mise.lock package-lock.json npm-shrinkwrap.json pnpm-lock.yaml yarn.lock bun.lock go.sum go.work.sum uv.lock poetry.lock Pipfile.lock requirements.txt Cargo.lock composer.lock Gemfile.lock")

// stockKey is of what the main branch in the mirror needs, "" when nobody knows or it needs nothing.
func (r *Rounds) stockKey(ctx context.Context, repo, main string) string {
	out, err := r.git(ctx, r.mirrorOf(repo), "ls-tree", "-r", "-z", "refs/heads/"+main)
	if err != nil {
		return ""
	}
	sum, commands := sha256.New(), false
	for entry := range strings.SplitSeq(out, "\x00") {
		if _, name, _ := strings.Cut(entry, "\t"); slices.Contains(lockFiles, path.Base(name)) {
			_, _ = io.WriteString(sum, entry+"\x00")
			commands = commands || name == CommandsFile
		}
	}
	if !commands { // the main branch of a new project
		return ""
	}
	return hex.EncodeToString(sum.Sum(nil)[:8])
}

// mostStock is how much a stock may have, packed.
const mostStock = 4 << 30

var errGivesWay = errors.New("a round waits for its room")

// makesStock fetches what the main branch of a project needs and keeps it for the next rounds. It says for
// which processor that is.
func (r *Rounds) makesStock(ctx context.Context, repo, main, key string, where Where) (processor string, err error) {
	job := &Round{ID: "stock-" + key, Repo: repo, Branch: main}
	own := filepath.Join(r.folderOf(repo), atWork+job.ID)
	w := workplace{mirror: r.mirrorOf(repo), tree: filepath.Join(own, "tree"), home: filepath.Join(own, "home"), tmp: filepath.Join(own, "tmp")}
	sweep(own)
	defer sweep(own)
	if err := os.MkdirAll(w.tmp, 0o700); err != nil {
		return "", err
	}
	commit, err := r.git(ctx, w.mirror, "rev-parse", "refs/heads/"+main)
	if err != nil {
		return "", err
	}
	job.Commit = strings.TrimSpace(commit)
	if _, err := r.merge(ctx, w, job, main); err != nil { // onto itself: only its files
		return "", err
	}
	text, _ := r.lies(ctx, w.tree)
	opens, end := context.WithTimeoutCause(ctx, where.limit, errLimit)
	defer end()
	where.called = "the tools for the checks"
	b, err := r.open(opens, job, w, where, main, false, io.Discard) // from nothing: else it grows for ever
	if err != nil {
		return "", err
	}
	defer b.close()
	c, is := b.(*container)
	if !is {
		return "", errors.New("only a box has a stock")
	}
	ctx, end = lasts(ctx, 2*where.limit, c.gate.came.Load)
	defer end()
	for _, step := range []string{stepTools, stepSetup} {
		args := []string{"install"}
		if step == stepSetup {
			if args = []string{"run", step}; !hasTask(text, step) {
				continue
			}
		}
		e, said, err := c.run(ctx, step, args...)
		if err == nil && (e.Code != 0 && e.Code != None || e.Limit != "") {
			first, _ := firstError(said)
			err = fmt.Errorf("%s of the main branch ended with %d: %s", step, e.Code, first)
		}
		if err != nil {
			return "", err
		}
	}
	part, err := os.CreateTemp(r.folderOf(repo), ".stock-")
	if err != nil {
		return "", err
	}
	defer os.Remove(part.Name()) // it is not there any more when all went well
	code, said, err := c.call(ctx, nil, &upTo{to: part, left: mostStock}, boxPack)
	if err == nil && code != 0 {
		_, err = readEnding(code, said)
		if err == nil {
			err = fmt.Errorf("pack ended with %d", code)
		}
	}
	if err = errors.Join(err, part.Close()); err != nil {
		return "", err
	}
	_ = os.Remove(filepath.Join(r.folderOf(repo), "stock.tar.zst")) // of an Agenity that had one for all processors
	return c.processor, os.Rename(part.Name(), r.stockOf(repo, c.processor))
}

// upTo refuses more than so many bytes.
type upTo struct {
	to   io.Writer
	left int64
}

func (u *upTo) Write(b []byte) (int, error) {
	if u.left -= int64(len(b)); u.left < 0 {
		return 0, errors.New("that is too much to keep")
	}
	return u.to.Write(b)
}

// stocks gives a box its copy. Without one it fetches all itself.
func (c *container) stocks(ctx context.Context, file string) error {
	f, err := os.Open(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	defer f.Close()
	began := time.Now()
	if _, err := c.asks(ctx, f, boxStock); err != nil {
		return fmt.Errorf("the tools and packages of the main branch do not get into the box: %w", err)
	}
	_, _ = fmt.Fprintf(c.log, "[the tools and packages of the main branch were laid in, in %s]\n", inWords(time.Since(began)))
	return nil
}

// pack writes folders of a box to out. A file with several names is packed once.
func pack(box string, out io.Writer, folders ...string) error {
	small, err := zstd.NewWriter(out, zstd.WithEncoderLevel(zstd.SpeedFastest))
	if err != nil {
		return err
	}
	all := tar.NewWriter(small)
	seen := map[uint64]string{}
	for _, folder := range folders {
		err := filepath.WalkDir(filepath.Join(box, folder), func(at string, e fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			about, err := e.Info()
			if err != nil {
				return err
			}
			to := ""
			if about.Mode()&fs.ModeSymlink != 0 {
				if to, err = os.Readlink(at); err != nil {
					return err
				}
			} else if !about.IsDir() && !about.Mode().IsRegular() {
				return nil // a socket or a pipe of a program that has ended
			}
			h, err := tar.FileInfoHeader(about, to)
			if err != nil {
				return err
			}
			if h.Name, err = filepath.Rel(box, at); err != nil {
				return err
			}
			h.Uname, h.Gname, h.Uid, h.Gid = "", "", 0, 0
			if is, ok := about.Sys().(*syscall.Stat_t); ok && about.Mode().IsRegular() && is.Nlink > 1 {
				if first := seen[is.Ino]; first != "" {
					h.Typeflag, h.Linkname, h.Size = tar.TypeLink, first, 0
				} else {
					seen[is.Ino] = h.Name
				}
			}
			if err := all.WriteHeader(h); err != nil || h.Typeflag != tar.TypeReg {
				return err
			}
			f, err := os.Open(at)
			if err != nil {
				return err
			}
			defer f.Close()
			_, err = io.Copy(all, f)
			return err
		})
		if err != nil {
			return err
		}
	}
	return errors.Join(all.Close(), small.Close())
}

// unpack is the other way of pack. What comes can have been made by code of the main branch, so nothing of it
// goes out of the folder, and nothing into one that is a link.
func unpack(box string, in io.Reader) error {
	small, err := zstd.NewReader(in)
	if err != nil {
		return err
	}
	defer small.Close()
	root, err := os.OpenRoot(box)
	if err != nil {
		return err
	}
	defer root.Close()
	for all := tar.NewReader(small); ; {
		h, err := all.Next()
		if errors.Is(err, io.EOF) {
			return nil
		} else if err != nil {
			return err
		}
		mode := h.FileInfo().Mode().Perm()
		switch h.Typeflag {
		case tar.TypeDir:
			if err = root.Mkdir(h.Name, mode|0o700); errors.Is(err, fs.ErrExist) {
				err = nil
			}
		case tar.TypeSymlink:
			err = root.Symlink(h.Linkname, h.Name)
		case tar.TypeLink:
			err = root.Link(h.Linkname, h.Name)
		case tar.TypeReg:
			var f *os.File
			if f, err = root.OpenFile(h.Name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode|0o200); err == nil {
				_, err = io.Copy(f, all)
				err = errors.Join(err, f.Close())
				// Go looks at the time of a file, and so do some package managers.
				err = errors.Join(err, root.Chtimes(h.Name, h.ModTime, h.ModTime))
			}
		}
		if err != nil {
			return fmt.Errorf("%s: %w", h.Name, err)
		}
	}
}
