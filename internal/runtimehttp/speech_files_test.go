package runtimehttp

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
)

// The model with which the page listens itself comes from the daemon, and only for who has signed in.
func TestThePageGetsItsEar(t *testing.T) {
	var calls atomic.Int32
	works := atomic.Bool{}
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "" || r.Header.Get("Cookie") != "" {
			t.Errorf("the source gets %v", r.Header)
		}
		if !works.Load() {
			http.Error(w, "closed", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("a model"))
	}))
	defer source.Close()
	h := newHousehold(t)
	h.person.AuthToken = "the-sign-in"
	dir, sum := t.TempDir(), fmt.Sprintf("%x", sha256.Sum256([]byte("a model")))
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	entry := `version: agenity.org/v1
kind: voice
id: device
name: This device
about: Private.
listens: {languages: [en]}
at: [{place: device, from: "` + source.URL + `/", files: [{name: en.gz, sha256: ` + sum + `, bytes: 7, languages: [en]}]}]
`
	if err := os.WriteFile(filepath.Join(dir, "device.yaml"), []byte(entry), 0o600); err != nil {
		t.Fatal(err)
	}
	connectorstest.ComesWith(t, connectorstest.PageVoice) // its program is that of the connector
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	call := func(method, path, body, token string) (int, string, http.Header) {
		t.Helper()
		req, _ := http.NewRequest(method, door.URL+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, strings.TrimSpace(string(b)), r.Header
	}
	const files = "/api/v1/speech/files/"
	person := h.person.AuthToken
	for _, token := range []string{"", "somebody"} {
		if code, got, _ := call("GET", files+sum, "", token); code != 401 || calls.Load() != 0 {
			t.Errorf("with the token %q: %d %s, %d calls", token, code, got, calls.Load())
		}
	}
	for other, want := range map[string]int{strings.Repeat("0", 64): 404, "device.yaml": 404, "..%2Fvoice.json": 400} {
		if code, got, _ := call("GET", files+other, "", person); code != want || calls.Load() != 0 {
			t.Errorf("%s: %d %s", other, code, got)
		}
	}
	if code, got, head := call("GET", files+sum, "", person); code != 502 || !strings.Contains(got, `"error":"What it needs to listen cannot be fetched: `) || strings.Contains(head.Get("Cache-Control"), "immutable") {
		t.Errorf("while the source is closed: %d %s %v", code, got, head)
	}
	works.Store(true)
	for range 2 {
		if code, got, head := call("GET", files+sum, "", person); code != 200 || got != "a model" || head.Get("Content-Type") != "application/octet-stream" || head.Get("Cache-Control") != "private, max-age=31536000, immutable" {
			t.Errorf("the file: %d %s %v", code, got, head)
		}
	}
	if calls.Load() != 2 {
		t.Errorf("%d calls, want one that failed and one", calls.Load())
	}

	browser := `{"voice":"browser","place":"browser"}`
	if code, got, _ := call("PUT", "/api/v1/voice", `{"listen":{"voice":"device","place":"device"},"speak":`+browser+`}`, person); code != 200 {
		t.Fatalf("the choice: %d %s", code, got)
	}
	want := `{"listen":{"voice":"device","place":"device","name":"This device","languages":["en"],"state":"ready","files":[{"sha256":"` + sum + `","bytes":7,"languages":["en"]}],"by":"pond"},`
	if _, got, _ := call("GET", "/api/v1/speech", "", person); !strings.HasPrefix(got, want) || strings.Contains(got, source.URL) {
		t.Errorf("who listens: %s", got)
	}
	if code, got, _ := call("POST", "/api/v1/speech/listen", "a sound", person); code != 404 {
		t.Errorf("the page sends a sound all the same: %d %s", code, got)
	}
}
