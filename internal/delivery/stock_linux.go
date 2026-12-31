package delivery

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"

	"github.com/klauspost/compress/zstd"
)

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

// unpack is the other way. What comes has been made by code of the main branch, so nothing of it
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
