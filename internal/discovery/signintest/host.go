// Package signintest is a stand-in for a Gitea at which a person can sign in, for tests. It is
// as strict as the descriptions allow: a code and a refresh token are good once, PKCE is
// checked, and a renewal ends the token before it.
//
//	https://docs.gitea.com/development/oauth2-provider
//	https://docs.gitlab.com/api/oauth2/
//	RFC 6749 and RFC 7636
package signintest

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Client is the ID of the one client that the host knows.
const Client = "agenity"

// Host is a Gitea with one person, ada, and her private repository ada/demo.
type Host struct {
	URL string

	// Set these before the first request.
	Back   string        // the registered way back
	Secret string        // of the client; "" makes it a public one
	Lasts  time.Duration // of a token, one hour when it is 0
	// First is called with each new token when it is used for the first time.
	First func(token string)

	repo    string
	mu      sync.Mutex
	n       int
	codes   map[string]string    // what the code was made for: the challenge and the way back
	tokens  map[string]time.Time // when each token ends
	refresh map[string]string    // the token that each refresh token came with
	used    map[string]bool
	asked   url.Values // of the last consent
	renewed int
	silent  bool
	slow    time.Duration
}

// New starts a host.
func New(t testing.TB) *Host {
	t.Helper()
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.org", "-c", "commit.gpgsign=false"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	root, first := t.TempDir(), t.TempDir()
	h := &Host{repo: filepath.Join(root, "ada", "demo.git"), codes: map[string]string{}, tokens: map[string]time.Time{}, refresh: map[string]string{}, used: map[string]bool{}}
	git("init", "--quiet", "--initial-branch=main", first)
	git("-C", first, "commit", "--quiet", "--allow-empty", "-m", "first")
	git("clone", "--quiet", "--bare", first, h.repo)
	git("-C", h.repo, "config", "http.receivepack", "true")
	backend := &cgi.Handler{Path: filepath.Join(git("--exec-path"), "git-http-backend"), Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1"}}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /login/oauth/authorize", h.consent)
	mux.HandleFunc("POST /login/oauth/access_token", h.pair)
	mux.HandleFunc("/api/v1/", h.api)
	mux.HandleFunc("/ada/demo.git/", func(w http.ResponseWriter, r *http.Request) {
		if _, password, _ := r.BasicAuth(); !h.good(password) {
			w.Header().Set("WWW-Authenticate", `Basic realm="git"`)
			http.Error(w, "sign in", http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	h.URL = srv.URL
	return h
}

// Repository is the address of ada/demo.
func (h *Host) Repository() string { return h.URL + "/ada/demo.git" }

// Entry is the host in the register of an installation.
func (h *Host) Entry(id, secretFile string) string {
	entry := "version: agenity.org/v1\nkind: git\nid: " + id + "\nname: Our Gitea\nserver: gitea\naddress: " + h.URL + "\nclient_id: " + Client + "\n"
	if secretFile != "" {
		entry += "client_secret_file: " + secretFile + "\n"
	}
	return entry
}

// Agree is ada in her browser, at the page that asks her. It returns where the host sends
// the browser then, and "" with what was wrong when the host shows a page of its own.
func (h *Host) Agree(t testing.TB, page string) (back, wrong string) {
	t.Helper()
	c := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(page)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusSeeOther {
		return "", r.Status
	}
	return r.Header.Get("Location"), ""
}

func (h *Host) consent(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	h.mu.Lock()
	defer h.mu.Unlock()
	h.asked = q
	if q.Get("client_id") != Client || q.Get("redirect_uri") != h.Back || q.Get("response_type") != "code" || q.Get("code_challenge") == "" || q.Get("code_challenge_method") != "S256" {
		http.Error(w, "this is no request of the client", http.StatusBadRequest)
		return
	}
	h.n++
	code := fmt.Sprintf("code-%d", h.n)
	h.codes[code] = q.Get("code_challenge") + " " + q.Get("redirect_uri")
	http.Redirect(w, r, h.Back+"?"+url.Values{"code": {code}, "state": {q.Get("state")}}.Encode(), http.StatusSeeOther)
}

func (h *Host) pair(w http.ResponseWriter, r *http.Request) {
	h.mu.Lock()
	silent, slow := h.silent, h.slow
	h.mu.Unlock()
	time.Sleep(slow)
	if silent {
		panic(http.ErrAbortHandler)
	}
	refuse := func(why string) {
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": why, "error_description": "no"})
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if r.PostFormValue("client_id") != Client || r.PostFormValue("client_secret") != h.Secret {
		refuse("invalid_client")
		return
	}
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		code := r.PostFormValue("code")
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if its := h.codes[code]; its == "" || its != base64.RawURLEncoding.EncodeToString(sum[:])+" "+r.PostFormValue("redirect_uri") {
			refuse("unauthorized_client")
			return
		}
		delete(h.codes, code)
	case "refresh_token":
		old := r.PostFormValue("refresh_token")
		token, known := h.refresh[old]
		if !known || h.used[old] {
			clear(h.refresh) // a stolen one, so nobody gets more
			refuse("invalid_grant")
			return
		}
		h.used[old] = true
		delete(h.tokens, token)
		h.renewed++
	default:
		refuse("unsupported_grant_type")
		return
	}
	h.n++
	lasts := h.Lasts
	if lasts == 0 {
		lasts = time.Hour
	}
	token, refresh := fmt.Sprintf("leakme-token-%d", h.n), fmt.Sprintf("leakme-refresh-%d", h.n)
	h.tokens[token], h.refresh[refresh] = time.Now().Add(lasts), token
	_ = json.NewEncoder(w).Encode(map[string]any{"access_token": token, "token_type": "bearer", "expires_in": int(lasts.Seconds()), "refresh_token": refresh})
}

func (h *Host) api(w http.ResponseWriter, r *http.Request) {
	if !h.good(strings.TrimPrefix(r.Header.Get("Authorization"), "token ")) {
		http.Error(w, `{"message":"no"}`, http.StatusUnauthorized)
		return
	}
	switch what := strings.TrimPrefix(r.URL.Path, "/api/v1"); {
	case what == "/user" || what == "/users/ada":
		_, _ = w.Write([]byte(`{"id":7,"login":"ada","full_name":"Ada Lovelace"}`))
	case what == "/user/repos" && r.Method == http.MethodPost:
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"name":"new","full_name":"ada/new","clone_url":"` + h.URL + `/ada/new.git"}`))
	case what == "/repos/search":
		_, _ = w.Write([]byte(`{"data":[{"name":"demo","full_name":"ada/demo","owner":{"login":"ada"},"clone_url":"` + h.Repository() + `"}]}`))
	case strings.HasPrefix(what, "/repos/ada/demo"), what == "/user/orgs":
		_, _ = w.Write([]byte(`[]`))
	default:
		http.NotFound(w, r)
	}
}

func (h *Host) good(token string) bool {
	h.mu.Lock()
	ends, known := h.tokens[token]
	first := known && !h.used[token]
	if first {
		h.used[token] = true
	}
	h.mu.Unlock()
	if first && h.First != nil {
		h.First(token)
	}
	return known && time.Now().Before(ends)
}

// Asked is what the last consent was asked with.
func (h *Host) Asked() url.Values {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.asked
}

// Renewals is how often a token was renewed.
func (h *Host) Renewals() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.renewed
}

// Silent cuts each request for a token off, and Slow makes it wait.
func (h *Host) Silent(on bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.silent = on
}

// Slow is how long a request for a token takes.
func (h *Host) Slow(d time.Duration) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.slow = d
}

// TakeBack ends the sign-in: ada has taken it back at the host. The tokens end too.
func (h *Host) TakeBack() {
	h.mu.Lock()
	defer h.mu.Unlock()
	clear(h.refresh)
	clear(h.tokens)
}

// Has is the commit of a branch of ada/demo, "" when there is none.
func (h *Host) Has(branch string) string {
	out, _ := exec.Command("git", "-C", h.repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).Output()
	return strings.TrimSpace(string(out))
}
