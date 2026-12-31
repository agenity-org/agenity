package runtime

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/discovery"
)

// somebody listens at an address that is not its own, and notes the logins that come there.
type somebody struct {
	t      *testing.T
	server *http.Server
	mu     sync.Mutex
	logins []string
	asked  int
}

func somebodyAt(t *testing.T, address string, says int) *somebody {
	t.Helper()
	var ln net.Listener
	for end := time.Now().Add(10 * time.Second); ln == nil; time.Sleep(10 * time.Millisecond) {
		var err error
		if ln, err = net.Listen("tcp", strings.TrimPrefix(address, "http://")); err != nil && time.Now().After(end) {
			t.Fatal(err)
		}
	}
	s := &somebody{t: t}
	s.server = &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.asked++
		if r.Header.Get("Authorization") != "" {
			s.logins = append(s.logins, r.Method+" "+r.URL.Path)
		}
		if says == http.StatusUnauthorized {
			w.Header().Set("WWW-Authenticate", `Basic realm="Gitea"`)
		}
		w.WriteHeader(says)
	})}
	go s.server.Serve(ln)
	t.Cleanup(s.leaves)
	return s
}

func (s *somebody) leaves() {
	s.t.Helper()
	if s.server.Close(); s.asked == 0 {
		s.t.Error("nobody asked it anything, so this shows nothing")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.logins {
		s.t.Errorf("somebody else gets a login with %s", one)
	}
	s.logins = nil
}

// While the built-in Git server does not run, anybody on the computer can listen at its port, an agent
// too. On none of the ways on which Agenity uses a login, or hands it out for this server, one goes there.
// When the server is back all goes on, and nobody has to do anything.
func TestSomebodyElseGetsNoLogin(t *testing.T) {
	withStandInGitea(t)
	noLoginForSomebodyElse(t)
}

func TestSomebodyElseGetsNoLoginOfTheRealProgram(t *testing.T) {
	withRealGitea(t)
	noLoginForSomebodyElse(t)
}

func noLoginForSomebodyElse(t *testing.T) {
	withGrace(t, 0)
	r, _ := bareRuntime(t)
	t.Cleanup(r.endBuiltInGit)
	info := must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
	base, address := info.CloneURLBase, info.CloneURLForRepo("shop")
	ada, _ := inAProject(t, r, "ada", "embedded-shop", origin(address))
	user, token, err := giteaLoginAt(r.stateDir, address)
	if err != nil {
		t.Fatal(err)
	}
	afar := &farRun{Repo: address, Account: r.farAccount(SpawnSpec{RepoURL: address})}
	ways := []struct {
		name string
		do   func() error
	}{
		{"Agenity asks as the administrator", func() error { return theAdmin(t, r).ask(t.Context(), http.MethodGet, "/user", nil, nil) }},
		{"Agenity makes a project", func() error { _, err := ensureGiteaRepo(theAdmin(t, r), "bank"); return err }},
		{"Agenity makes the logins", func() error { return settleGitea(t.Context(), r.stateDir) }},
		{"git of Agenity", func() error { return gitFrom(address, user, token, "", gitReply, "ls-remote", "--", address) }},
		{"git of an agent", func() error { _, _, err := r.GitLoginFor(ada, base); return err }},
		{"git of an agent on another computer", func() error {
			w := httptest.NewRecorder()
			r.serveRepository(w, httptest.NewRequest(http.MethodGet, farRepository+"/info/refs?service=git-upload-pack", nil), afar)
			if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "# service=git-upload-pack") {
				return fmt.Errorf("%d %s", w.Code, w.Body)
			}
			return nil
		}},
	}
	all := func(when string, works bool) {
		t.Helper()
		for _, way := range ways {
			if err := way.do(); (err == nil) != works {
				t.Errorf("%s, %s: %v", when, way.name, err)
			}
		}
	}
	all("it runs", true)
	for _, says := range []int{http.StatusUnauthorized, http.StatusOK} {
		r.endBuiltInGit()
		other := somebodyAt(t, base, says)
		when := fmt.Sprintf("somebody else says %d to all", says)
		all(when, false)
		if _, err := r.saves(&SessionInfo{}, saveOrder{Address: address, User: user, Password: token, Branches: []string{"agenity/ada"}}); !errors.Is(err, discovery.ErrNotOwn) {
			t.Errorf("%s, the work of an agent is saved: %v", when, err)
		}
		_, err := EnsureEmbeddedGitea(r.stateDir, "shop")
		if err == nil || !strings.Contains(err.Error(), "address already in use") {
			t.Errorf("%s, a person reads %v", when, err)
		}
		other.leaves()
		must1(EnsureEmbeddedGitea(r.stateDir, "shop"))(t)
		all("then it is back", true)
	}
	if left := must1(filepath.Glob(filepath.Join(giteaDir(r.stateDir), "custom", "public", "assets", "agenity-*")))(t); len(left) != 1 {
		t.Errorf("it keeps %d of the texts that it has shown", len(left))
	} else if is := must1(os.Stat(left[0]))(t); is.Mode().Perm() != 0o600 {
		t.Errorf("others can read its text: %v", is.Mode())
	}
}
