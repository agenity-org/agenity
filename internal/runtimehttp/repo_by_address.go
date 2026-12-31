package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// notAnAddress says in one sentence why no repository can be copied from what a
// person typed. meant is the address that belongs to it, if there is one.
type notAnAddress struct{ words, meant string }

func (e *notAnAddress) Error() string {
	if e.meant == "" {
		return e.words
	}
	return e.words + " " + e.meant
}

// sshAddress is git@host:owner/name.git, with or without the user.
var sshAddress = regexp.MustCompile(`^(?:[A-Za-z0-9_][\w.-]*@)?([\w-][\w.-]*):([^:\s]+)$`)

// repoAddress turns what a person typed into the address of a repository. Only
// https is one. The address of a page on a well-known server becomes that of its
// repository, as the account there would name it, so both have the same folder.
func repoAddress(typed string) (string, error) {
	typed = strings.TrimSpace(typed)
	refuse := func(words, meant string) (string, error) {
		if meant != "" {
			if good, err := repoAddress(meant); err == nil {
				return "", &notAnAddress{words, good}
			}
		}
		return "", &notAnAddress{words: words}
	}
	const no = "This is not the address of a repository. It begins with https://, as in the address line of the browser."
	if typed == "" || strings.HasPrefix(typed, "-") || strings.ContainsFunc(typed, func(c rune) bool { return c <= ' ' || c == 0x7f || c == '\\' }) {
		return refuse(no, "")
	}
	const ssh = "This address needs an ssh key, which Agenity does not have. Take the https address of the same repository."
	scheme, rest, found := strings.Cut(typed, "://")
	if !found {
		if m := sshAddress.FindStringSubmatch(typed); m != nil {
			return refuse(ssh, "https://"+withoutSSH(m[1])+"/"+strings.TrimLeft(m[2], "/"))
		}
		if host, _, _ := strings.Cut(typed, "/"); strings.Contains(strings.Trim(host, "."), ".") {
			return refuse("The https:// at the beginning is missing.", "https://"+typed)
		}
		return refuse(no, "")
	}
	switch strings.ToLower(scheme) {
	case "https":
	case "ssh", "git+ssh", "ssh+git":
		host, path, _ := strings.Cut(rest[strings.LastIndex(rest, "@")+1:], "/")
		host, _, _ = strings.Cut(host, ":") // the port is that of ssh
		return refuse(ssh, "https://"+withoutSSH(host)+"/"+path)
	case "http", "git":
		return refuse("Agenity copies a repository only over https.", "https://"+runtime.WithoutUser("https://" + rest)[len("https://"):])
	default:
		return refuse(no, "")
	}
	clean, _, password := runtime.CutUserPart(typed)
	if password != "" {
		return refuse("There is a password or a token in this address. Take the address without it. A private repository needs a connected account.", clean)
	}
	u, err := url.Parse(clean)
	if err != nil || u.User != nil || u.Hostname() == "" {
		return refuse(no, "")
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if ofThisMachine(host) {
		return refuse("This is an address of the computer itself. Agenity copies repositories only from a git server.", "")
	}
	path := strings.Trim(u.EscapedPath(), "/")
	path, _, _ = strings.Cut(path, "/-/") // a page of GitLab
	host = strings.TrimPrefix(host, "www.")
	switch host {
	case "github.com", "bitbucket.org", "codeberg.org", "gitlab.com":
		parts := strings.Split(path, "/")
		if len(parts) < 2 {
			path = ""
			break
		}
		if host != "gitlab.com" { // which has groups in groups
			parts = parts[:2]
		}
		path = strings.TrimSuffix(strings.Join(parts, "/"), ".git") + ".git"
	default:
		host = strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	}
	if path == "" {
		return refuse("This is the address of a server, not of a repository on it. Open the repository in the browser and copy its address from there.", "")
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := u.Port(); port != "" && port != "443" {
		host += ":" + port
	}
	return "https://" + host + "/" + path, nil
}

// withoutSSH: GitHub answers ssh under a second name.
func withoutSSH(host string) string {
	if strings.EqualFold(host, "ssh.github.com") {
		return "github.com"
	}
	return host
}

// ofThisMachine says whether a name or a number is always the machine itself, or
// one that only its own services use.
func ofThisMachine(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	if ip := net.ParseIP(host); ip != nil {
		return ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast()
	}
	// 127.1, 2130706433 and 0x7f000001 are 127.0.0.1 too.
	last := host[strings.LastIndex(host, ".")+1:]
	return last == "" || strings.Trim(last, "0123456789") == "" || strings.HasPrefix(last, "0x")
}

// leadsHere: the name of a server may be one for this machine.
func leadsHere(ctx context.Context, address string) error {
	u, err := url.Parse(address)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	found, _ := net.DefaultResolver.LookupIPAddr(ctx, u.Hostname()) // git says it if there is none
	for _, a := range found {
		if ofThisMachine(a.IP.String()) {
			return &notAnAddress{words: "This is an address of the computer itself. Agenity copies repositories only from a git server."}
		}
	}
	return nil
}

// atAServer is asked before a repository is copied with an account. The account says where its server is. Any other address is one
// that somebody typed, as in byAddress. What leads into the folders of this computer, or to a server with the key of its ssh, is
// for whoever may name those.
func (s *Server) atAServer(ctx context.Context, address string, account *runtime.GitProvider) error {
	if server := runtime.GitServer(address); server != "" && server == runtime.GitServer(account.RepoURL) || s.rightHere(ctx).Has(rights.UseMachine) {
		return nil
	}
	if _, err := repoAddress(address); err != nil {
		return err
	}
	return leadsHere(ctx, address)
}

// repoByAddress says whether a repository can be had at an address that a person
// typed. The address is in the body: a password in it must not get into a log.
func (s *Server) repoByAddress(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var req struct{ Address string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "the address cannot be read"})
		return
	}
	address, err := repoAddress(req.Address)
	var not *notAnAddress
	if errors.As(err, &not) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": not.words, "meant": not.meant})
		return
	}
	if err = leadsHere(r.Context(), address); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	account, err := s.rt.RepositoryAccess(address, s.who(r.Context()))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": err.Error()})
		return
	}
	id := ""
	if account != nil {
		id = account.ID
	}
	writeJSON(w, http.StatusOK, map[string]any{"address": address, "provider_id": id})
}

// byAddress clones a repository that no account was chosen for, unless it is there.
func (s *Server) byAddress(ctx context.Context, typed string, may mayWork) (string, error) {
	address, err := repoAddress(typed)
	if err != nil {
		return "", err
	}
	dir, err := s.rt.RepositoryDir(runtime.WorkspaceDir(s.rt.StateDir(), address), address)
	if err != nil {
		return "", err
	}
	if err := may(dir, address); err != nil {
		return dir, err
	}
	person := s.who(ctx)
	return dir, s.cloneOnce(ctx, dir, func() error {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return s.rt.CloneRepository(person, dir, address, "", "", false)
		}
		if err := leadsHere(context.Background(), address); err != nil {
			return err
		}
		account, err := s.rt.RepositoryAccess(address, person)
		if err != nil {
			return err
		}
		if account != nil && account.AsksEachTime() {
			return s.rt.CloneSignedIn(person, dir, address, account)
		} else if account != nil {
			return s.rt.CloneRepository(person, dir, address, account.User, account.Token, true)
		}
		return s.rt.CloneRepository(person, dir, address, "", "", false)
	})
}
