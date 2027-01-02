// Package webdavtest is a server of files for the tests. It answers with the handler of golang.org/x/net, so that Agenity does not only
// understand what it takes for WebDAV itself.
package webdavtest

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"strings"
	"sync"
	"testing"

	"golang.org/x/net/webdav"
)

// Server has files that everybody with an account may open, but for those that were hidden.
type Server struct {
	*httptest.Server
	t testing.TB
	// Address is the folder at the top.
	Address string

	mu       sync.Mutex
	files    webdav.FileSystem
	accounts []string // "user:password"
	hidden   map[string][]string
	instead  int // answers this to everything, 0 for what it is
	asked    map[string]int
}

// New has nothing in it. Without an account anybody comes in.
func New(t testing.TB, accounts ...string) *Server {
	s := &Server{t: t, files: webdav.NewMemFS(), accounts: accounts, hidden: map[string][]string{}, asked: map[string]int{}}
	s.Server = httptest.NewServer(http.HandlerFunc(s.answer))
	t.Cleanup(s.Close)
	s.Address = s.URL + "/files"
	return s
}

func (s *Server) answer(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.asked[r.Method]++
	user, password, _ := r.BasicAuth()
	knows, instead := len(s.accounts) == 0, s.instead
	for _, a := range s.accounts {
		knows = knows || a == user+":"+password
	}
	hides := false
	for _, p := range s.hidden[user] {
		hides = hides || strings.HasPrefix(r.URL.Path+"/", "/files"+strings.TrimSuffix(p, "/")+"/")
	}
	s.mu.Unlock()
	switch {
	case instead != 0:
		w.WriteHeader(instead)
	case !knows:
		w.WriteHeader(http.StatusUnauthorized)
	case hides:
		w.WriteHeader(http.StatusForbidden)
	case r.Method != "PROPFIND" && r.Method != http.MethodGet && r.Method != http.MethodHead: // Agenity changes nothing
		s.t.Errorf("a %s came: %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusMethodNotAllowed)
	default:
		(&webdav.Handler{Prefix: "/files", FileSystem: s.files, LockSystem: webdav.NewMemLS()}).ServeHTTP(w, r)
	}
}

func (s *Server) must(err error) {
	s.t.Helper()
	if err != nil {
		s.t.Fatal(err)
	}
}

// Put writes a file, with the folders above it. A name that ends with a "/" is a folder.
func (s *Server) Put(name, content string) {
	s.t.Helper()
	at := ""
	for part := range strings.SplitSeq(strings.Trim(path.Dir(name+"x"), "/"), "/") {
		if at += "/" + part; part != "" {
			if err := s.files.Mkdir(context.Background(), at, 0o755); err != nil && !os.IsExist(err) {
				s.t.Fatal(err)
			}
		}
	}
	if strings.HasSuffix(name, "/") {
		return
	}
	f, err := s.files.OpenFile(context.Background(), name, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o644)
	s.must(err)
	_, err = f.Write([]byte(content))
	s.must(err)
	s.must(f.Close())
}

// Move gives a file or a folder another path.
func (s *Server) Move(from, to string) {
	s.t.Helper()
	s.must(s.files.Rename(context.Background(), from, to))
}

// Remove takes a file away, or a folder with all that is in it.
func (s *Server) Remove(name string) {
	s.t.Helper()
	s.must(s.files.RemoveAll(context.Background(), name))
}

// Hide answers a user with 403 for what lies there, "" for who comes without an account.
func (s *Server) Hide(user, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hidden[user] = append(s.hidden[user], name)
}

// Accounts are those that it knows from now on.
func (s *Server) Accounts(all ...string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts = all
}

// Answers this to everything from now on, 0 for what it has.
func (s *Server) Answers(code int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.instead = code
}

// Count is how many calls of a method came since the last time that it was asked for them.
func (s *Server) Count(method string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := s.asked[method]
	s.asked[method] = 0
	return n
}
