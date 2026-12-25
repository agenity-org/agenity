package runtimehttp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The dashboard asks the person about a repository whose settings start programs, once.
func TestThePersonTrustsAFolder(t *testing.T) {
	s, home := signInServer(t, "sleep 60")
	repo := t.TempDir()
	for path, body := range map[string]string{
		filepath.Join(home, ".claude", ".credentials.json"): `{"claudeAiOauth":{"accessToken":"x","expiresAt":4102444800000}}`,
		filepath.Join(repo, ".claude", "settings.json"):     `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"x"}]}]}}`,
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	as := func(token, path string, body map[string]string) (int, map[string]any) {
		t.Helper()
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(string(b)))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, req)
		var got map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &got)
		return rec.Code, got
	}
	s.AuthToken = "the-persons"
	start := map[string]string{"name": "a", "agent": "claude-code", "cwd": repo}
	code, got := as("the-persons", "/api/v1/sessions", start)
	if says, _ := got["error"].(string); code != http.StatusBadRequest || got["trust"] != repo || !strings.Contains(says, filepath.Join(repo, ".claude", "settings.json")+", line 1") {
		t.Fatalf("the start says %d %v", code, got)
	}
	trust := map[string]string{"folder": repo}
	if code, got := as("of-an-agent", "/api/v1/folders/trusted", trust); code != http.StatusUnauthorized {
		t.Errorf("somebody else trusts the folder: %d %v", code, got)
	}
	for _, folder := range []string{"", "part", filepath.Join(repo, "none")} {
		if code, got := as("the-persons", "/api/v1/folders/trusted", map[string]string{"folder": folder}); code != http.StatusBadRequest {
			t.Errorf("%q is trusted: %d %v", folder, code, got)
		}
	}
	if code, _ := as("the-persons", "/api/v1/sessions", start); code != http.StatusBadRequest {
		t.Fatalf("it starts before the person said that they trust the folder: %d", code)
	}
	if code, got := as("the-persons", "/api/v1/folders/trusted", trust); code != http.StatusOK {
		t.Fatalf("the person trusts the folder: %d %v", code, got)
	}
	if code, got := as("the-persons", "/api/v1/sessions", start); code != http.StatusCreated {
		t.Fatalf("then the start says %d %v", code, got)
	}
	t.Cleanup(func() { _ = s.rt.Stop("a") })
}
