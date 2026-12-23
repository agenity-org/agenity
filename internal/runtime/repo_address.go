package runtime

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

// CutUserPart takes the user part out of the address of a repository:
// https://user:password@host/path becomes https://host/path. An address for ssh
// keeps its user, which is no secret there (git@host:path, ssh://git@host/path).
// A token that stands in the place of the name is the password. The text may hold
// more than the address, such as "github:https://…".
func CutUserPart(address string) (clean, user, password string) {
	before, rest, found := strings.Cut(address, "://")
	if !found {
		return address, "", ""
	}
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	at := strings.LastIndexByte(rest[:end], '@')
	if host, port, _ := strings.Cut(rest[:end], ":"); at < 0 && !strings.HasPrefix(host, "[") && strings.Trim(port, "0123456789") != "" {
		// No port is like that: it is a password with one of these three in it.
		at = strings.LastIndexByte(rest, '@')
	}
	if at < 0 {
		return address, "", ""
	}
	user, password, _ = strings.Cut(rest[:at], ":")
	if scheme := strings.ToLower(before); strings.HasSuffix(scheme, "ssh") || strings.HasSuffix(scheme, "ssh+git") {
		return before + "://" + user + rest[at:], "", ""
	}
	if len(user) >= 40 && (password == "" || password == "x-oauth-basic") {
		// https://TOKEN@host. Those of GitHub and Gitea have 40 characters or more,
		// a name at GitHub has 39 at most.
		user, password = "", user
	}
	return before + "://" + rest[at+1:], unescape(user), unescape(password)
}

func unescape(s string) string {
	if plain, err := url.PathUnescape(s); err == nil {
		return plain
	}
	return s
}

// WithoutUser is the address without its user part, for everything that is
// shown, stored or handed on.
func WithoutUser(address string) string {
	clean, _, _ := CutUserPart(address)
	return clean
}

// CleanAddress takes the user part out of what a person typed for a git server.
// Its password becomes the token, which is stored encrypted, unless there is one.
func (p *GitProvider) CleanAddress() (changed bool) {
	was := *p
	var user, password string
	p.RepoURL, user, password = CutUserPart(p.RepoURL)
	p.ID, p.DisplayName = WithoutUser(p.ID), WithoutUser(p.DisplayName)
	p.User = cmp.Or(p.User, user)
	if p.Token == "" && p.TokenCipher == "" {
		p.Token = password
	}
	return *p != was
}

// SanitizeID makes a name for a folder out of an address or a name.
func SanitizeID(id string) string {
	var b strings.Builder
	for _, c := range id {
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' {
			b.WriteRune(c)
		} else {
			b.WriteRune('-')
		}
	}
	return b.String()
}

// WorkspaceDir is the folder of the clone of a repository.
func WorkspaceDir(stateDir, address string) string {
	return filepath.Join(stateDir, "workspaces", SanitizeID(address))
}

// CleanStateCommand runs CleanState as a program of its own. `run` sets it.
var CleanStateCommand []string

// cleanOldState runs CleanState when the daemon starts.
func (r *Runtime) cleanOldState() {
	err := CleanState(r.stateDir)
	if errors.Is(err, fs.ErrPermission) && r.containerRuntime.Name() == "podman" && len(CleanStateCommand) > 0 {
		// Clones that belong to the agents' user: do it as cleanupStaleSecretsDirs does.
		args := append(append([]string{"unshare"}, CleanStateCommand...), r.stateDir)
		var out []byte
		if out, err = exec.Command("podman", args...).CombinedOutput(); err != nil {
			err = fmt.Errorf("podman unshare: %w (%s)", err, strings.TrimSpace(string(out)))
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: a password in the address of an old clone may still be in %s: %v\n", r.stateDir, err)
	}
	workspaces, how := filepath.Join(r.stateDir, "workspaces"), ""
	if r.containerRuntime.Name() == "podman" {
		how = " with `podman unshare rm -r <folder>`, because it belongs to the agents' user"
	}
	clones, _ := os.ReadDir(workspaces)
	for _, e := range clones {
		address, end := namedAfterPassword(filepath.Join(workspaces, e.Name()))
		if address == "" {
			continue
		}
		body := fmt.Sprintf("The folder of a clone of %s has the password of its address in its name; an earlier version named it so. "+
			"The password stood there in clear, in the dashboard and in the log: replace it at the git server. "+
			"An agent that is started again goes on in this folder. A new clone of the repository gets another one, so what is not pushed is only in the old one. "+
			"Start an agent in it and let it push, for git in your own terminal gets no password there. Then delete it%s: it is in %s, and its name ends in %s.",
			address, how, toHostPath(workspaces), end)
		fmt.Fprintln(os.Stderr, "runtime: "+body)
		r.RecordEvent(Event{Kind: "password_in_folder_name", Actor: "runtime", Body: body})
	}
}

// namedAfterPassword returns the address of a clone, and the end of its folder's
// name, if the name holds a password. Until 0.9.5 the folder was named after the
// address as it was typed, until 0.9.2 with the kind of the git server before it.
// The name alone does not tell where the password is, but the address does, which
// has none any more.
func namedAfterPassword(dir string) (address, end string) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return "", ""
	}
	defer root.Close()
	config, _, _ := readSettings(root, ".git/config")
	_, addresses := urlsIn(config)
	for _, address := range addresses {
		if clean, _, password := CutUserPart(address); password != "" {
			address = clean
		} // else it is only a name, and the folder has it too
		scheme, rest, _ := strings.Cut(address, "://")
		name, end := filepath.Base(dir), "-"+SanitizeID(rest)
		for _, kind := range []GitProviderKind{"", GitProviderGitHub + ":", GitProviderGitLab + ":", GitProviderGitea + ":", GitProviderBitbucket + ":"} {
			begin := SanitizeID(string(kind) + scheme + "://")
			if len(name) > len(begin)+len(end) && strings.HasPrefix(name, begin) && strings.HasSuffix(name, end) {
				return address, end
			}
		}
	}
	return "", ""
}

// CleanState takes the passwords out of the addresses that earlier versions left
// in the state folder: in the list of git servers, in the settings of the clones
// and in the session files. A folder keeps its name (see namedAfterPassword).
//
// It also opens each clone for reading, and closes the folder that they are in
// for the other users of the machine. With podman a clone belongs to the agents'
// user after the first start, and the daemon still reads its address and branch.
func CleanState(stateDir string) error {
	_, err := LoadGitProviders(stateDir)
	errs := []error{err}
	closed := os.Chmod(filepath.Join(stateDir, "workspaces"), 0o700) == nil
	workspaces, _ := os.ReadDir(filepath.Join(stateDir, "workspaces"))
	for _, e := range workspaces {
		if !e.IsDir() {
			continue
		}
		dir := filepath.Join(stateDir, "workspaces", e.Name())
		fi, err := e.Info()
		if mode := fs.FileMode(0o055); err == nil && closed && fi.Mode()&mode != mode {
			err = withoutPath(os.Chmod(dir, fi.Mode().Perm()|mode))
		}
		if err == nil {
			_, err = prepareClone(stateDir, dir)
		}
		if !noRepository(err) {
			errs = append(errs, err)
		}
	}
	sessions, _ := filepath.Glob(filepath.Join(stateDir, "sessions", "*.json"))
	for _, path := range sessions {
		errs = append(errs, cleanRecord(path))
	}
	return errors.Join(errs...)
}

var addressInRecord = regexp.MustCompile(`"(?:github_url|repo_url)":\s*"(?:[^"\\]|\\.)*"`)

// cleanRecord takes the passwords out of a JSON file and leaves the rest as it is.
func cleanRecord(path string) error {
	before, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	after := addressInRecord.ReplaceAllFunc(before, func(field []byte) []byte {
		return []byte(WithoutUser(string(field)))
	})
	if bytes.Equal(before, after) {
		return nil
	}
	if err := os.WriteFile(path+".tmp", after, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}
