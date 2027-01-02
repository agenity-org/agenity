package connectors

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/wayout"
)

// Fetch gets the folder of a connector out of a repository that everybody may read. The address is that of the page on
// which a person sees the folder, or that of the repository, with "#" and the folder when it is not the whole of it.
// Nothing in the repository is started.
func Fetch(ctx context.Context, address string) (Files, error) {
	repo, ref, folder, err := repository(address)
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "agenity-connector-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	ctx, cancel := context.WithTimeoutCause(ctx, 2*time.Minute, errors.New("it takes too long"))
	defer cancel()
	ctx, tooBig := context.WithCancelCause(ctx)
	defer tooBig(nil)
	go func() { // what a repository has in it nobody knows before
		for tick := time.NewTicker(500 * time.Millisecond); ; {
			select {
			case <-ctx.Done():
				tick.Stop()
				return
			case <-tick.C:
				if bytesIn(dir) > 4*mostBytes {
					tooBig(errors.New("it is too big"))
				}
			}
		}
	}()
	args := []string{"-c", "core.hooksPath=/dev/null", "-c", "core.symlinks=false", "-c", "credential.helper=", "-c", "http.followRedirects=false", "-c", "protocol.allow=never", "-c", "protocol." + protocol + ".allow=always",
		"clone", "--quiet", "--depth", "1", "--single-branch", "--no-tags", "--no-recurse-submodules", "--template="}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	cmd := exec.CommandContext(ctx, "git", append(args, "--", repo, filepath.Join(dir, "it"))...)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_TERMINAL_PROMPT=0", "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=" + os.DevNull, "LC_ALL=C"}
	for _, k := range fromOutside {
		if v := os.Getenv(k); v != "" {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	out, ends, err := wayout.Beside("git", HostOf(repo))
	defer ends()
	if err != nil {
		return nil, err
	}
	cmd.Env = append(cmd.Env, out...)
	says := &most{left: 8 << 10}
	cmd.Stderr, cmd.WaitDelay = says, time.Second
	if err := cmd.Run(); err != nil {
		switch why := context.Cause(ctx); {
		case why != nil:
			return nil, fmt.Errorf("%s cannot be fetched: %w", repo, why)
		case bytes.Contains(says.Bytes(), []byte("could not read Username")), bytes.Contains(says.Bytes(), []byte("not found")):
			return nil, fmt.Errorf("there is no repository at %s that everybody may read. Upload the folder instead", repo)
		}
		return nil, fmt.Errorf("%s cannot be fetched: %s", repo, lastLine(says.String()))
	}
	at := filepath.Join(dir, "it", filepath.FromSlash(folder))
	if info, err := os.Lstat(at); err != nil || !info.IsDir() {
		return nil, fmt.Errorf("there is no folder %s in this repository", folder)
	}
	files, err := FilesOf(os.DirFS(at))
	if err == nil && len(files[FileName]) == 0 {
		err = fmt.Errorf("there is no file %s in it. Name the folder that has one", FileName)
	}
	return files, err
}

// protocol is the only one by which a repository is fetched. A test has another one.
var protocol = "https"

// repository reads an address as a person copies it: that of a repository, or that of the page of a folder in it.
func repository(address string) (repo, ref, folder string, err error) {
	u, err := url.Parse(strings.TrimSpace(address))
	no := fmt.Errorf("%q is no address of a repository, such as https://git.example.com/anna/my-connector", address)
	if err != nil || u.Scheme != protocol || u.User != nil || u.RawQuery != "" || protocol == "https" && (u.Host == "" || onThisComputer(u.Hostname())) {
		return "", "", "", no
	}
	folder, u.Fragment = u.Fragment, ""
	// The pages of a folder: …/tree/<branch>/<folder>, …/-/tree/…, …/src/branch/…, and …/src/<branch>/….
	for _, in := range []string{"/-/tree/", "/tree/", "/src/branch/", "/src/"} {
		if before, after, is := strings.Cut(u.Path, in); is && strings.Count(before, "/") >= 2 {
			u.Path = before
			ref, folder, _ = strings.Cut(after, "/")
			break
		}
	}
	u.RawPath = ""
	u.Path, folder = strings.TrimRight(u.Path, "/"), strings.Trim(folder, "/")
	if folder == "" {
		folder = "."
	}
	if u.Path == "" || strings.HasPrefix(ref, "-") || !fs.ValidPath(folder) {
		return "", "", "", no
	}
	return u.String(), ref, folder, nil
}

// onThisComputer is a host that is this computer, or the one beside it that knows the keys of a cloud. A Git server in the
// network here is none of them. A name can lead there too, but no such service has a certificate for it.
func onThisComputer(host string) bool {
	host = strings.ToLower(strings.TrimRight(host, "."))
	if ip, err := netip.ParseAddr(host); err == nil {
		return !ip.Unmap().IsGlobalUnicast()
	}
	last := host[strings.LastIndexByte(host, '.')+1:]
	_, err := strconv.ParseUint(last, 0, 64) // 2130706433, 127.1 and 0x7f.1 are other ways to write 127.0.0.1
	return err == nil || last == "localhost"
}

func bytesIn(dir string) (all int) {
	_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				all += int(info.Size())
			}
		}
		return nil
	})
	return all
}
