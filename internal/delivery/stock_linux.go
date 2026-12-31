package delivery

import (
	"archive/tar"
	"errors"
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
