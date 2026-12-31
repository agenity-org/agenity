package board

import (
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtime/giteatest"
)

// The agents are in the network of the built-in Git server. One of them listens at its port while it does
// not run: neither a page, nor the log, nor a round sends a login there, whatever it answers.
func TestSomebodyElseGetsNoLoginOfAPage(t *testing.T) {
	for _, says := range []int{http.StatusUnauthorized, http.StatusOK} {
		accounts := giteatest.Open("", "ada", "made-up-admin")
		accounts.Make("ada/bank", true)
		srv := giteatest.Serve(accounts)
		state, address := connected(t), srv.URL+"/ada/bank"
		writeFile(t, filepath.Join(state, "embedded-gitea", "credentials.json"), fmt.Sprintf(`{"clone_url_base":%q,"admin_user":"ada","admin_pass":"made-up-admin"}`, srv.URL), 0o600)
		if all, err := runtime.GitAccounts(state, address); err != nil || len(all) == 0 {
			t.Fatalf("the project has %d logins: %v", len(all), err)
		}
		opened, err := Open(state, address)
		if err != nil {
			t.Fatal(err)
		}
		srv.Close()

		var ln net.Listener
		for end := time.Now().Add(5 * time.Second); ln == nil; time.Sleep(time.Millisecond) {
			if ln, err = net.Listen("tcp", strings.TrimPrefix(srv.URL, "http://")); err != nil && time.Now().After(end) {
				t.Fatal(err)
			}
		}
		var mu sync.Mutex
		asked := 0
		other := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			asked++
			if user, word, ok := r.BasicAuth(); ok || r.Header.Get("Authorization") != "" {
				t.Errorf("who says %d gets a login that may %q at the bank, with %s %s", says, accounts.May(user, word, "ada/bank"), r.Method, r.URL.Path)
			}
			w.WriteHeader(says)
			_, _ = w.Write([]byte("[]"))
		})}
		go other.Serve(ln)
		for what, open := range map[string]func(state, address string) (*Board, error){"a person": Open, "an agent": OpenForAgent, "a page that was open": func(string, string) (*Board, error) { return opened, nil }} {
			b, err := open(state, address)
			if err != nil {
				t.Fatalf("%s: %v", what, err)
			}
			if _, _, err := b.List(t.Context(), ""); err == nil {
				t.Errorf("%s reads tickets of somebody who says %d", what, says)
			}
			if _, _, err := b.Keep(t.Context(), "docs/a.md", []byte("a"), "keep"); err == nil {
				t.Errorf("%s keeps a page at somebody who says %d", what, says)
			}
		}
		if err := (Rounds{state}).Say(t.Context(), address, strings.Repeat("a", 40), "success", "x"); err == nil {
			t.Errorf("a round tells somebody who says %d what it found", says)
		}
		other.Close()
		mu.Lock()
		if asked == 0 {
			t.Error("nobody asked it anything, so this shows nothing")
		}
		mu.Unlock()
	}
}
