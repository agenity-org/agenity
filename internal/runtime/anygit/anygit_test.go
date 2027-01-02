// Package anygit_test has two Git servers that run beside Agenity and that it does not know. Each brings itself, as the one that comes
// along does, in a program of its own, so that no other test has them. See
// docs/adr/0106-the-git-server-that-comes-along-is-a-connector-too.md.
package anygit_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/gitserver"
)

const hamlet = `version: agenity.org/v1
kind: connector
id: hamlet
name: Hamlet
about: Keeps the projects of whoever has no Git server.
gives:
  - kind: git-server
    form: image
`

const orchard = `version: agenity.org/v1
kind: connector
id: orchard
name: Orchard
about: Keeps the projects of whoever has no Git server.
gives:
  - kind: git-server
    form: image
`

func init() {
	for id, file := range map[string]string{"hamlet": hamlet, "orchard": orchard} {
		gitserver.Bring([]byte(file), func(in gitserver.In) gitserver.Server { return village{id, in} })
	}
}

// village is one of them, for one Agenity. What it has lies in its folder, and what runs is the barn.
type village struct {
	id string
	in gitserver.In
}

// barn is what runs of it. In one process it goes on over the end of an Agenity, as a container does.
type barn struct {
	sync.Mutex
	at             *httptest.Server
	open           bool
	starts, rested int
	shut           error // why it does not start
}

var barns = struct {
	sync.Mutex
	of map[string]*barn
}{of: map[string]*barn{}}

func (v village) dir() string { return filepath.Join(v.in.State, v.id) }
func (v village) barn() *barn { return barnOf(v.id, v.in.State) }

func barnOf(id, state string) *barn {
	barns.Lock()
	defer barns.Unlock()
	b := barns.of[id+" "+state]
	if b == nil {
		b = &barn{}
		barns.of[id+" "+state] = b
	}
	return b
}

func (v village) Kind() forge.Kind { return forge.Kind(v.id) }
func (village) Here(bool) bool     { return true }

func (v village) Admin() gitserver.Admin {
	at, err := os.ReadFile(filepath.Join(v.dir(), "address"))
	if err != nil {
		return gitserver.Admin{}
	}
	return gitserver.Admin{Address: string(at), User: "mayor", Password: made("mayor")}
}

func (v village) Runs() error {
	b := v.barn()
	b.Lock()
	defer b.Unlock()
	if b.open {
		return v.in.Went(nil)
	}
	v.in.Begins()
	b.starts++
	if b.shut != nil {
		return v.in.Went(b.shut)
	}
	if b.at == nil {
		b.at = httptest.NewServer(v)
	}
	err := os.MkdirAll(v.dir(), 0o700)
	if err == nil {
		err = os.WriteFile(filepath.Join(v.dir(), "address"), []byte(b.at.URL), 0o600)
	}
	b.open = err == nil
	return v.in.Went(err)
}

// ServeHTTP is git over HTTP, for whoever has the login of the repository.
func (v village) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b := v.barn()
	b.Lock()
	open := b.open
	b.Unlock()
	path, _, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), ".git")
	user, password, _ := r.BasicAuth()
	switch {
	case !open:
		w.WriteHeader(http.StatusServiceUnavailable)
	case password != made(user) || !slices.Contains([]string{"mayor", "hands-" + path, "clerk-" + path}, user):
		w.Header().Set("WWW-Authenticate", `Basic realm="made up"`)
		w.WriteHeader(http.StatusUnauthorized)
	default:
		git, _ := exec.LookPath("git")
		(&cgi.Handler{Path: git, Args: []string{"http-backend"}, Env: []string{"GIT_PROJECT_ROOT=" + v.dir(), "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=" + user}}).ServeHTTP(w, r)
	}
}

func made(user string) string { return fmt.Sprintf("made-up-%x", sha256.Sum256([]byte(user)))[:24] }

func (v village) Make(name string) (address string, isNew bool, err error) {
	address, at := v.Admin().Address+"/people/"+name+".git", filepath.Join(v.dir(), "people", name+".git")
	if _, err := os.Stat(at); err == nil {
		return address, false, nil
	}
	if out, err := exec.Command("git", "init", "-q", "--bare", "-b", "main", at).CombinedOutput(); err != nil {
		return "", false, fmt.Errorf("%w: %s", err, out)
	}
	words := "of the " + v.id
	first := exec.Command("git", "--git-dir="+at, "fast-import", "--quiet")
	first.Stdin = strings.NewReader(fmt.Sprintf("commit refs/heads/main\ncommitter Mayor <mayor@example.org> 1700000000 +0000\ndata 5\nbegin\nM 100644 inline README.md\ndata %d\n%s\n", len(words), words))
	if out, err := first.CombinedOutput(); err != nil {
		return "", false, fmt.Errorf("%w: %s", err, out)
	}
	return address, true, nil
}

func (v village) Login(path string, itself bool) (user, token string, err error) {
	if _, err := os.Stat(filepath.Join(v.dir(), path+".git")); err != nil {
		return "", "", gitserver.ErrNone
	}
	user = "hands-" + path
	if itself {
		user = "clerk-" + path
	}
	return user, made(user), nil
}

func (v village) Repositories(context.Context) (names []string, err error) {
	all, err := os.ReadDir(filepath.Join(v.dir(), "people"))
	for _, one := range all {
		names = append(names, "people/"+strings.TrimSuffix(one.Name(), ".git"))
	}
	return names, err
}

func (village) Ours(owner string) bool             { return owner == "people" }
func (village) Settle(context.Context, bool) error { return nil }
func (village) Aside(string) string                { return "" }
func (village) Before() (version, folder string)   { return "", "" }
func (village) Ends()                              {}

func (v village) Rests() error {
	b := v.barn()
	b.Lock()
	defer b.Unlock()
	b.open = false
	b.rested++
	return nil
}

func (b *barn) is() (open bool, starts, rested int) {
	b.Lock()
	defer b.Unlock()
	return b.open, b.starts, b.rested
}

// shuts says why it does not start, until the test is over.
func (b *barn) shuts(t *testing.T, why string) {
	b.Lock()
	defer b.Unlock()
	b.shut = errors.New(why)
	t.Cleanup(func() { b.Lock(); defer b.Unlock(); b.shut = nil })
}
