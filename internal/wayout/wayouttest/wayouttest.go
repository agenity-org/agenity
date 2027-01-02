// Package wayouttest has a way out for the tests of whoever calls over one.
package wayouttest

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Opens makes one that is the way out of this Agenity until the test ends. Whatever host is asked for, it leads to the address
// to, and to "" it opens nothing. It returns what was asked for so far, each once: "<connector> <host>:<port>".
func Opens(t *testing.T, to string) (asked func() []string) {
	t.Helper()
	var (
		mu  sync.Mutex
		all []string
	)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || r.Header.Get("Proxy-Authorization") != "Bearer good" {
			w.Header().Set("Agenity-Verdict", "stranger")
			w.WriteHeader(http.StatusProxyAuthRequired)
			return
		}
		mu.Lock()
		if one := r.Header.Get("Agenity-For") + " " + r.Host; !slices.Contains(all, one) {
			all = append(all, one)
		}
		mu.Unlock()
		there, err := net.Dial("tcp", to)
		if to == "" || err != nil {
			w.Header().Set("Agenity-Verdict", "silent")
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		defer there.Close()
		here, rest, err := http.NewResponseController(w).Hijack()
		if err != nil {
			return
		}
		defer here.Close()
		fmt.Fprint(here, "HTTP/1.1 200 OK\r\n\r\n")
		go func() { defer there.Close(); _, _ = io.Copy(there, rest) }()
		_, _ = io.Copy(here, there)
	}))
	t.Cleanup(s.Close)
	token := filepath.Join(t.TempDir(), "token")
	if err := os.WriteFile(token, []byte("good"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHEPHERD_AGENTS_APART", "1") // without it Agenity does not take it
	t.Setenv("CHEPHERD_WAY_OUT", strings.TrimPrefix(s.URL, "http://"))
	t.Setenv("CHEPHERD_WAY_OUT_TOKEN_FILE", token)
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(all)
	}
}
