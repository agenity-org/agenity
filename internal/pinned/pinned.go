// Package pinned brings files that are no part of the program, because they are large and only some need them: models, and the
// engine that reads scans. Each is taken only with its checksum.
package pinned

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// File is one of them.
type File struct {
	Name string
	Size int64
	Sum  string // sha256
	From string // its address at its maker, "" when there is none
}

// Is says whether this is what the file has to have.
func (f File) Is(content []byte) bool {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:]) == f.Sum
}

// Open opens a file in a folder when it is the right one. It is not kept in the memory.
func (f File) Open(dir string) (*os.File, error) {
	is, err := os.Open(filepath.Join(dir, f.Name))
	if err != nil {
		return nil, err
	}
	sum := sha256.New()
	if _, err = io.Copy(sum, is); err == nil && hex.EncodeToString(sum.Sum(nil)) != f.Sum {
		err = fmt.Errorf("%s: it has the checksum %x and not %s", f.Name, sum.Sum(nil), f.Sum)
	}
	if err == nil {
		_, err = is.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = is.Close()
		return nil, err
	}
	return is, nil
}

// Size is how much all of them take, in bytes.
func Size(files []File) (n int64) {
	for _, f := range files {
		n += f.Size
	}
	return n
}

// Here says whether the files lie in a folder. Whether they are the right ones is looked at when they are opened.
func Here(files []File, dir string) bool {
	for _, f := range files {
		if is, err := os.Stat(filepath.Join(dir, f.Name)); err != nil || is.Size() != f.Size {
			return false
		}
	}
	return true
}

// Fetch brings the files that are not in the folder yet. from gives the address of one, and came hears how many bytes of
// all of them are here.
func Fetch(ctx context.Context, files []File, dir string, from func(File) string, came func(int64)) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var n int64
	for _, f := range files {
		at := filepath.Join(dir, f.Name)
		if b, err := os.ReadFile(at); err != nil || !f.Is(b) {
			if err == nil && from(f) == "" {
				return fmt.Errorf("%s: it has the checksum %x and not %s", f.Name, sha256.Sum256(b), f.Sum)
			}
			if err := f.fetch(ctx, from(f), at, func(more int64) { came(n + more) }); err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
		}
		n += f.Size
		came(n)
	}
	return nil
}

func (f File) fetch(ctx context.Context, from, to string, came func(int64)) error {
	if from == "" {
		return errors.New("it is not here, and has no address")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, from, nil)
	if err != nil {
		return err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("the server said %s", res.Status)
	}
	var b bytes.Buffer
	for b.Len() <= int(f.Size) { // one byte more is another file
		n, err := io.CopyN(&b, res.Body, min(1<<20, f.Size+1-int64(b.Len())))
		if came(int64(b.Len())); errors.Is(err, io.EOF) || n == 0 {
			break
		}
		if err != nil {
			return err
		}
	}
	if !f.Is(b.Bytes()) {
		return errors.New("what came has another checksum, so it was thrown away")
	}
	part, err := os.CreateTemp(filepath.Dir(to), ".part-")
	if err != nil {
		return err
	}
	defer os.Remove(part.Name()) // it is not there any more when all went well
	_, err = part.Write(b.Bytes())
	if err = errors.Join(err, part.Chmod(0o644), part.Close()); err != nil {
		return err
	}
	return os.Rename(part.Name(), to)
}
