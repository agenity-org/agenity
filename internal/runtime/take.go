package runtime

import (
	"archive/tar"
	"archive/zip"
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// The files of an agent for a person who wants to have them on their own computer: one as it
// is, or all of them in a zip. The agent's place packs them, with the agent's rights
// (changes.sh), so nothing comes out that the agent cannot read itself. A link is not
// followed: it is named, not packed.

// ErrTooBig says that a file is over mostTaken.
var ErrTooBig = errors.New("this file is too big to download here")

const takeTime = 5 * time.Minute

// Only tests change mostTaken: how many bytes one download may have.
var mostTaken int64 = 1 << 30

// takes are the places for downloads. A slow one does not hold up who looks at changes.
var takes = make(chan struct{}, 4)

// notPacked is the file in a zip that says what is missing in it.
const notPacked = "NOT IN THIS DOWNLOAD.txt"

// Take gives out the file with this ID of a list, or with no ID a zip with all of them. It
// calls begin once, when there is something to give, with a name for it and its size, or -1.
// An error before that means that nothing was given, and one after it that a part is missing.
func (r *Runtime) Take(ctx context.Context, name, id string, begin func(name string, size int64) io.Writer) error {
	file := ""
	if id != "" {
		var err error
		if file, err = theFile(id); err != nil {
			return err
		}
	}
	return r.give(ctx, name, "take", file, begin)
}

// give is Take for what the script calls "take", or "show": one file by the name that the agent uses.
// The name for that one has its folders, from the top of the repository.
func (r *Runtime) give(ctx context.Context, name, what, file string, begin func(name string, size int64) io.Writer) error {
	_, info := r.Get(name)
	if info == nil {
		return ErrNoPlace
	}
	ctx, cancel := context.WithCancel(ctx)
	from, to := io.Pipe()
	over := make(chan struct{})
	go func() {
		defer close(over)
		_ = to.CloseWithError(r.inItsPlace(ctx, info, what, file, takes, takeTime, to))
	}()
	defer func() {
		cancel()
		_ = from.Close()
		<-over
	}()

	const follows = "tar 0 0\n"
	in := bufio.NewReader(from)
	if head, _ := in.Peek(len(follows)); string(head) != follows {
		out, err := io.ReadAll(io.LimitReader(in, mostAnswer))
		if err != nil {
			return err
		}
		if _, err := readAnswer(out); err != nil {
			return err
		}
		return ErrNoSuchFile // there is no repository
	}
	_, _ = in.Discard(len(follows))
	files := tar.NewReader(in)
	if file == "" {
		return zipped(files, in, info.Name, begin)
	}

	h, err := files.Next()
	switch {
	case err == io.EOF, err == nil && h.Typeflag != tar.TypeReg:
		return ErrNoSuchFile
	case err != nil:
		return err
	case h.Size > mostTaken:
		return ErrTooBig
	}
	called := filepath.Base(file)
	if what == "show" {
		called = path.Clean(h.Name)
	}
	if _, err := io.Copy(begin(called, h.Size), files); err != nil {
		return err
	}
	return rest(files, in)
}

// rest reads on until the script has ended, and says whether it is content with its work.
func rest(files *tar.Reader, in io.Reader) error {
	if _, err := files.Next(); err != nil && err != io.EOF {
		return err
	}
	_, err := io.Copy(io.Discard, in)
	return err
}

func zipped(files *tar.Reader, in io.Reader, folder string, begin func(string, int64) io.Writer) error {
	var out *zip.Writer
	add := func(name string, h *tar.Header) (io.Writer, error) {
		if out == nil {
			out = zip.NewWriter(begin(folder+".zip", -1))
		}
		entry := &zip.FileHeader{Name: folder + "/" + name, Method: zip.Deflate, Modified: time.Now()}
		entry.SetMode(0o644)
		if h != nil {
			entry.Modified = h.ModTime
			entry.SetMode(0o644 | h.FileInfo().Mode().Perm()&0o111)
		}
		return out.CreateHeader(entry)
	}

	var missing []string
	var size int64
	seen := map[string]bool{}
	for {
		h, err := files.Next()
		if err == io.EOF {
			// What tar complains about at its end, as a file that went away in the meantime.
			if err := rest(files, in); err != nil {
				missing = append(missing, "The packing did not go without a fault, so look whether all is there: "+err.Error())
			}
			break
		}
		if err != nil {
			return err
		}
		name := path.Clean(h.Name)
		if seen[name] || !filepath.IsLocal(name) {
			continue
		}
		seen[name] = true
		why := ""
		switch h.Typeflag {
		case tar.TypeReg:
		case tar.TypeSymlink:
			why = "a link to " + visible(h.Linkname)
		case tar.TypeLink:
			why = "the same file as " + visible(path.Clean(h.Linkname))
		case tar.TypeDir:
			why = "a folder with a repository of its own"
		default:
			why = "not a file"
		}
		if why != "" {
			missing = append(missing, visible(name)+": "+why)
			continue
		}
		if size += h.Size; size > mostTaken {
			missing = append(missing, fmt.Sprintf("%s and what comes after it: together over %d MB", visible(name), mostTaken>>20))
			break
		}
		entry, err := add(name, h)
		if err != nil {
			return err
		}
		if _, err := io.Copy(entry, files); err != nil {
			return err
		}
	}
	if len(missing) > 0 {
		entry, err := add(notPacked, nil)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(entry, strings.Join(missing, "\r\n")+"\r\n"); err != nil {
			return err
		}
	}
	if out == nil {
		return ErrNoSuchFile
	}
	return out.Close()
}
