package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/foryou"
)

// The files that an agent shows the person (docs/adr/0031). Its place gives them out with its rights,
// as for a download (take.go), and only those of the folder in which it works. They are copied at
// once, because an agent changes its files, and its folder goes with it.

const (
	mostShown    = 12
	mostShownOne = 10 << 20
	mostShownAll = 30 << 20
	showTime     = time.Minute
)

// Shows copies these files of an agent and returns the item to which they belong, with its ID. not are
// the ones that did not come, each with the reason.
func (r *Runtime) Shows(ctx context.Context, agent string, paths []string) (i foryou.Item, not []string, err error) {
	ctx, cancel := context.WithTimeout(ctx, showTime)
	defer cancel()
	i.ID = newMessage(time.Now())
	folder := r.forYou.Folder(i.ID)
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return i, nil, fmt.Errorf("the files could not be copied: %w", err)
	}
	var all int64
	for n, path := range paths {
		if n == mostShown {
			not = append(not, fmt.Sprintf("%s and what comes after it: at most %d files go with one message", path, mostShown))
			break
		}
		name, size, err := r.showsOne(ctx, agent, path, filepath.Join(folder, strconv.Itoa(len(i.Files))), mostShownAll-all)
		switch {
		case errors.Is(err, ErrNoSuchFile):
			not = append(not, path+": there is no such file in your folder")
		case errors.Is(err, ErrTooBig):
			not = append(not, fmt.Sprintf("%s: too big, one file has at most %d MB and all together %d MB", path, mostShownOne>>20, mostShownAll>>20))
		case err != nil:
			not = append(not, fmt.Sprintf("%s: %v", path, err))
		default:
			i.Files, all = append(i.Files, foryou.File{Name: name, Size: size}), all+size
		}
	}
	if len(i.Files) == 0 {
		_ = os.RemoveAll(folder)
	}
	return i, not, nil
}

func (r *Runtime) showsOne(ctx context.Context, agent, path, to string, room int64) (name string, size int64, err error) {
	if path == "" || len(path) > 4096 || strings.ContainsRune(path, 0) {
		return "", 0, ErrNoSuchFile
	}
	out, err := os.OpenFile(to, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return "", 0, err
	}
	err = r.give(ctx, agent, "show", path, func(called string, is int64) io.Writer {
		if name, size = called, is; is > mostShownOne || is > room {
			return tooBig{}
		}
		return out
	})
	if err = errors.Join(err, out.Close()); err != nil {
		_ = os.Remove(to)
	}
	return name, size, err
}

// tooBig takes nothing.
type tooBig struct{}

func (tooBig) Write([]byte) (int, error) { return 0, ErrTooBig }
