package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/apart"
)

// A mirror is a copy of the main branch of a repository, with its history, for the memory of a
// project (docs/adr/0036). Only the daemon writes there. The folders of the agents would not do: they
// have one commit, and what an agent writes into the settings of Git there would run as the daemon.

const mirrorBranch = "refs/heads/main" // however the branch is called at the server

// headOf is the line of ls-remote with the commit of the main branch.
var headOf = regexp.MustCompile(`(?m)^([0-9a-f]{40}|[0-9a-f]{64})\s+HEAD$`)

// mirrorDir is a folder for an address. Two addresses can look the same as names of folders.
func (r *Runtime) mirrorDir(address string) string {
	_, path, _ := strings.Cut(address, "://")
	sum := sha256.Sum256([]byte(address))
	return filepath.Join(r.stateDir, "memory", SanitizeID(path)+"-"+hex.EncodeToString(sum[:4])+".git")
}

// Mirror brings the copy of a repository up to date and returns its folder and the newest commit, ""
// for a repository that has none yet.
func (r *Runtime) Mirror(ctx context.Context, address string) (dir, commit string, err error) {
	address = RepoAddress(address)
	if address == "" {
		return "", "", errors.New("this project has no address at a Git server")
	}
	if err := ctx.Err(); err != nil {
		return "", "", err
	}
	var said, user, token string
	if err := r.withAccount(address, func(u, p string) (err error) {
		user, token = u, p
		said, err = gitWith(address, u, p, "", gitReply, "ls-remote", "--", address, "HEAD").withoutTheirs(r.forOthers(address, "")).answer(address, p)
		return err
	}); err != nil {
		return "", "", err
	}
	head := headOf.FindStringSubmatch(said)
	if head == nil {
		return "", "", nil
	}
	dir, commit = r.mirrorDir(address), head[1]
	here := func(args ...string) error {
		out, err := gitInCopy(ctx, dir, args...).CombinedOutput()
		if err != nil {
			err = fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
		}
		return err
	}
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", "", mirrorRefusal(address, err)
		}
		if err := here("init", "--quiet", "--bare", "--initial-branch=main"); err != nil {
			return "", "", mirrorRefusal(address, err)
		}
	}
	if here("cat-file", "-e", commit+"^{commit}") != nil {
		limit := time.Duration(0)
		if end, is := ctx.Deadline(); is {
			limit = time.Until(end)
		}
		// Its own clean-up runs before it ends, so that nothing works on the copy when it is read.
		err := gitWith(address, user, token, dir, limit, "-C", dir, "-c", "core.hooksPath="+os.DevNull, "-c", "core.fsmonitor=false", "-c", "gc.autoDetach=false", "-c", "maintenance.autoDetach=false", "fetch", "--progress", "--no-tags", "--force", "--no-write-fetch-head", "--", address, "+HEAD:"+mirrorBranch).
			withoutTheirs(r.forOthers(address, "")).at(address, token)
		if err != nil {
			return "", "", err
		}
	}
	// Between the two questions somebody can have pushed. What was fetched counts then.
	if here("cat-file", "-e", commit+"^{commit}") != nil {
		out, err := gitInCopy(ctx, dir, "rev-parse", mirrorBranch).Output()
		if err != nil {
			return "", "", mirrorRefusal(address, err)
		}
		commit = strings.TrimSpace(string(out))
	}
	return dir, commit, nil
}

// gitInCopy is git in such a copy. Nothing that somebody has laid into it starts there.
func gitInCopy(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}, args...)...)
	if apart.Only() {
		cmd.Env = append(os.Environ(), apart.Quiet()...)
	}
	return cmd
}

// mirrorRefusal has plain words for a copy that could not be made here. The log has the rest.
func mirrorRefusal(address string, err error) error {
	fmt.Fprintf(os.Stderr, "runtime: the copy of %s for the memory: %v\n", WithoutUser(address), err)
	return gitRefusal(address, err.Error(), err, false)
}
