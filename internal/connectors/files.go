package connectors

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// Files are those of a folder, by their path in it.
type Files map[string][]byte

// What a folder may come to. An adapter is a small program.
const (
	mostFiles = 300
	mostBytes = 50 << 20
)

// FilesOf reads a folder. Only plain files are taken: a link would lead out of it.
func FilesOf(folder fs.FS) (Files, error) {
	all, bytes := Files{}, 0
	err := fs.WalkDir(folder, ".", func(p string, d fs.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == ".git":
			return fs.SkipDir
		case d.IsDir():
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("%s is no plain file", p)
		}
		b, err := fs.ReadFile(folder, p)
		if err != nil {
			return err
		}
		all[p], bytes = b, bytes+len(b)
		return room(len(all), bytes)
	})
	return all, err
}

func room(files, bytes int) error {
	if files > mostFiles || bytes > mostBytes {
		return fmt.Errorf("the folder has more than %d files or %d MB", mostFiles, mostBytes>>20)
	}
	return nil
}

// Check says what is wrong with files that came over the net.
func (f Files) Check() error {
	bytes := 0
	for p, b := range f {
		if !fs.ValidPath(p) || p == "." || strings.Contains(p, "\\") || !filepath.IsLocal(p) {
			return fmt.Errorf("%q is no path in a folder", p)
		}
		bytes += len(b)
	}
	return room(len(f), bytes)
}

// Sum is the same for the same files and for no others.
func (f Files) Sum() string {
	h := sha256.New()
	for _, p := range slices.Sorted(maps.Keys(f)) {
		for _, part := range [][]byte{[]byte(p), f[p]} {
			_ = binary.Write(h, binary.BigEndian, uint64(len(part)))
			h.Write(part)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Write lays the files into a folder that is not there yet. The adapter can be started, the rest only read.
func (f Files) Write(dir, adapter string) error {
	if err := f.Check(); err != nil {
		return err
	}
	for p, b := range f {
		to := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		mode := fs.FileMode(0o600)
		if p == adapter {
			mode = 0o700
		}
		if err := os.WriteFile(to, b, mode); err != nil {
			return err
		}
	}
	return nil
}

// AtTop are the files from the folder in which the file of a connector lies: a browser and a repository put their own folder
// around it.
func (f Files) AtTop() Files {
	at := ""
	for p := range f {
		if dir, file := path.Split(p); file == FileName && (at == "" || len(p) < len(at)) {
			at = path.Join(dir, file)
		}
	}
	return f.Below(path.Dir(at))
}

// Below are the files of a folder in the folder, with paths from there.
func (f Files) Below(dir string) Files {
	if dir = path.Clean("/" + dir)[1:]; dir == "" {
		return f
	}
	all := Files{}
	for p, b := range f {
		if rest, is := strings.CutPrefix(p, dir+"/"); is {
			all[rest] = bytes.Clone(b)
		}
	}
	return all
}
