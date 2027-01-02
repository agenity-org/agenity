package memory

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"

	agents "github.com/agenity-org/agenity/internal/apart"
)

// repository reads a copy of a repository that only the daemon writes to. It never looks into the work
// tree of an agent: there the settings of Git can name a program to run.
type repository struct{ dir string }

func (r repository) git(ctx context.Context, in io.Reader, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", r.dir, "-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}, args...)...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	if agents.Only() {
		cmd.Env = append(cmd.Env, agents.Quiet()...)
	}
	cmd.Stdin = in
	cmd.WaitDelay = 5 * time.Second
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", args[0], errors.Join(err, context.Cause(ctx)), strings.TrimSpace(said.String()))
	}
	return out, nil
}

// entry is a file in a commit.
type entry struct {
	name, sum string
	size      int
}

func (r repository) files(ctx context.Context, commit string) (all []entry, err error) {
	out, err := r.git(ctx, nil, "ls-tree", "-r", "-z", "-l", commit)
	if err != nil {
		return nil, err
	}
	for line := range strings.SplitSeq(string(out), "\x00") {
		about, name, _ := strings.Cut(line, "\t")
		parts := strings.Fields(about) // mode, type, sum, size
		if len(parts) != 4 || parts[1] != "blob" || parts[0] == "120000" {
			continue
		}
		size, _ := strconv.Atoi(parts[3])
		all = append(all, entry{name, parts[2], size})
	}
	return all, nil
}

// read gives each of these objects ("sum", or "commit:path") to do. One that is not there comes as nil.
func (r repository) read(ctx context.Context, objects []string, do func(i int, text []byte)) error {
	if len(objects) == 0 {
		return nil
	}
	out, err := r.git(ctx, strings.NewReader(strings.Join(objects, "\n")+"\n"), "cat-file", "--batch")
	if err != nil {
		return err
	}
	from := bufio.NewReader(bytes.NewReader(out))
	for i := range objects {
		line, err := from.ReadString('\n')
		if err != nil {
			return err
		}
		parts := strings.Fields(line)
		if len(parts) != 3 || parts[1] == "missing" {
			do(i, nil)
			continue
		}
		size, err := strconv.Atoi(parts[2])
		if err != nil {
			do(i, nil) // "… ambiguous", "… missing" with a space in the name
			continue
		}
		text := make([]byte, size+1)
		if _, err := io.ReadFull(from, text); err != nil {
			return err
		}
		do(i, text[:size])
	}
	return nil
}

// commit is one with what it says and the files that it changes.
type commit struct {
	hash    string
	at      time.Time
	message string
	files   []string
}

// history returns the commits that lead to one, without merges, the newest first. since is one that
// was read before, "" for none.
func (r repository) history(ctx context.Context, since, until string, most int) (all []commit, err error) {
	of := until
	if since != "" {
		of = since + ".." + until
	}
	out, err := r.git(ctx, nil, "log", "--no-merges", "--no-renames", "--name-only", "-z", "--max-count="+strconv.Itoa(most), "--format=%x01%H%x02%ct%x02%B%x03", of, "--")
	if err != nil {
		return nil, err
	}
	for record := range strings.SplitSeq(string(out), "\x01") {
		about, files, whole := strings.Cut(record, "\x03")
		parts := strings.SplitN(about, "\x02", 3)
		if !whole || len(parts) != 3 {
			continue
		}
		seconds, _ := strconv.ParseInt(parts[1], 10, 64)
		c := commit{hash: parts[0], at: time.Unix(seconds, 0).UTC(), message: strings.TrimSpace(parts[2])}
		for f := range strings.SplitSeq(files, "\x00") {
			if f = strings.TrimPrefix(f, "\n"); f != "" {
				c.files = append(c.files, f)
			}
		}
		all = append(all, c)
	}
	return all, nil
}

// has says whether a commit is there and leads to another one.
func (r repository) has(ctx context.Context, older, newer string) bool {
	_, err := r.git(ctx, nil, "merge-base", "--is-ancestor", older, newer)
	return err == nil
}
