package runtime

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
)

// The files that an agent shows the person (docs/adr/0031). Its place gives them out with its rights,
// as for a download (take.go), and only those of the folder in which it works. They are copied at
// once, because an agent changes its files, and its folder goes with it. They go into the library (library.go).

const showTime = time.Minute

// showsFiles is Shows without a database, and so without a library: they lie with their message.
func (r *Runtime) showsFiles(ctx context.Context, agent string, i foryou.Item, paths []string) (_ foryou.Item, not []string, err error) {
	ctx, cancel := context.WithTimeout(ctx, showTime)
	defer cancel()
	folder := r.forYou.Folder(i.ID)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return i, nil, fmt.Errorf("the files could not be copied: %w", err)
	}
	files, not, err := r.brings(ctx, agent, paths)
	for n, f := range files {
		if err = errors.Join(err, os.WriteFile(filepath.Join(folder, strconv.Itoa(n)), f.Content, 0o600)); err == nil {
			i.Files = append(i.Files, foryou.File{Name: f.Name, Size: int64(len(f.Content))})
		}
	}
	if len(i.Files) == 0 {
		_ = os.RemoveAll(folder)
	}
	return i, not, err
}

// tooBig takes nothing.
type tooBig struct{}

func (tooBig) Write([]byte) (int, error) { return 0, ErrTooBig }
