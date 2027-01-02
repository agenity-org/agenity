package openbao

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/keychain"
)

// bao answers as OpenBao does for its store of keys and values.
func bao(t *testing.T) keychain.Store {
	all := map[string]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Vault-Token") != "s3cret" {
			http.Error(w, `{"errors":["permission denied"]}`, http.StatusForbidden)
			return
		}
		part, key, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/v1/secret/"), "/")
		value, there := all[key]
		switch {
		case r.Method == http.MethodPost && part == "data":
			var is struct{ Data map[string]string }
			_ = json.NewDecoder(r.Body).Decode(&is)
			all[key] = is.Data["value"]
		case r.Method == http.MethodGet && part == "data" && there:
			_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"data": map[string]string{"value": value}}})
		case r.Method == http.MethodDelete && part == "metadata":
			delete(all, key)
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(s.Close)
	return tool{}.Opens(s.URL+"/", "s3cret", s.Client())
}

func keeps(t *testing.T, in keychain.Store) {
	t.Helper()
	const key = "automation/0190-a/call" // as Agenity calls them
	for _, value := range []string{"one", "two"} {
		if err := in.Set(key, value); err != nil {
			t.Fatal(err)
		}
		if is, err := in.Get(key); err != nil || is != value {
			t.Errorf("it has %q (%v), want %q", is, err, value)
		}
	}
	if err := in.Delete(key); err != nil {
		t.Error(err)
	}
	if _, err := in.Get(key); !errors.Is(err, keychain.ErrNotFound) {
		t.Errorf("after it was taken away: %v", err)
	}
	if err := in.Delete(key); err != nil && !errors.Is(err, keychain.ErrNotFound) {
		t.Errorf("once more: %v", err)
	}
	if err := in.Set("", "x"); err == nil {
		t.Error("it kept one without a name")
	}
}

func TestItKeepsSecrets(t *testing.T) { keeps(t, bao(t)) }

// Each fault is a sentence for a person, and none of them has the token in it.
func TestWhatItSays(t *testing.T) {
	status := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	in := tool{}.Opens(s.URL, "s3cret", s.Client())
	says := func(err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), want) || strings.Contains(err.Error(), "s3cret") || errors.Is(err, keychain.ErrNotFound) {
			t.Errorf("it says %v, want %q", err, want)
		}
	}
	status = http.StatusForbidden
	_, err := in.Get("a")
	says(err, "does not let this token in")
	status = http.StatusNotFound
	says(in.Set("a", "b"), `no store of keys and values at the path "secret"`)
	status = http.StatusServiceUnavailable
	says(in.Delete("a"), "answers with an error (503)")
	status = http.StatusOK
	_, err = in.Get("a")
	says(err, "answers something else")
	s.Close()
	_, err = in.Get("a")
	says(err, "does not answer")
}

// The real program, with a token that may do no more than the page asks for. AGENITY_TRY_BAO=1 runs it against the one at BAO_ADDR.
func TestTheRealOne(t *testing.T) {
	if os.Getenv("AGENITY_TRY_BAO") == "" {
		t.Skip("AGENITY_TRY_BAO is not set")
	}
	at, root := os.Getenv("BAO_ADDR"), os.Getenv("BAO_TOKEN")
	if at == "" || root == "" {
		t.Fatal("there is no BAO_ADDR or BAO_TOKEN")
	}
	asks := func(path string, body, into any) {
		t.Helper()
		b, _ := json.Marshal(body)
		r, err := http.NewRequest(http.MethodPost, at+path, strings.NewReader(string(b)))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("X-Vault-Token", root)
		a, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = a.Body.Close() }()
		if a.StatusCode/100 != 2 || into != nil && json.NewDecoder(a.Body).Decode(into) != nil {
			t.Fatalf("%s: %d", path, a.StatusCode)
		}
	}
	asks("/v1/sys/policies/acl/agenity", map[string]string{"policy": `path "secret/data/*" { capabilities = ["create", "read", "update", "delete"] }
path "secret/metadata/*" { capabilities = ["create", "read", "update", "delete"] }`}, nil)
	var is struct {
		Auth struct {
			Token string `json:"client_token"`
		}
	}
	asks("/v1/auth/token/create", map[string]any{"policies": []string{"agenity"}, "ttl": "5m"}, &is)
	client := &http.Client{Timeout: 10 * time.Second}
	keeps(t, tool{}.Opens(at, is.Auth.Token, client))
	if err := (tool{}).Opens(at, "another", client).Set("a", "b"); err == nil || !strings.Contains(err.Error(), "does not let this token in") {
		t.Errorf("with a wrong token: %v", err)
	}
}
