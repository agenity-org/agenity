package meaning

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAModelBehindAGateway(t *testing.T) {
	token := filepath.Join(t.TempDir(), "bearer")
	write := func(is string) {
		t.Helper()
		if err := os.WriteFile(token, []byte(is), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("one\n")
	key := func() (string, error) {
		b, err := os.ReadFile(token)
		return strings.TrimSpace(string(b)), err
	}
	staysThere := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	valid, serves, size, asked := "one", "small", 4, 0
	var answer func(w http.ResponseWriter) bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		var q struct {
			Model string   `json:"model"`
			Input []string `json:"input"`
		}
		if err := json.NewDecoder(r.Body).Decode(&q); err != nil || r.Method != http.MethodPost || r.URL.Path != "/v1/embeddings" || len(q.Input) == 0 || len(q.Input) > atOnce {
			t.Errorf("%s %s: %+v, %v", r.Method, r.URL, q, err)
		}
		if answer != nil && answer(w) {
			return
		}
		if r.Header.Get("Authorization") != "Bearer "+valid {
			http.Error(w, `{"error":{"code":"invalid_token","message":"no"}}`, http.StatusUnauthorized)
			return
		}
		if q.Model != "embed-default" {
			http.Error(w, `{"error":{"code":"model_not_found","message":"`+q.Input[0]+`"}}`, http.StatusNotFound)
			return
		}
		data := []map[string]any{}
		for i := len(q.Input) - 1; i >= 0; i-- { // the order is the index, not how they come
			like := make([]float32, size)
			_, _ = fmt.Sscanf(q.Input[i], "text %f", &like[1])
			like[0] = 3 * min(1, like[1])
			data = append(data, map[string]any{"index": i, "embedding": like})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "model": serves, "data": data})
	}))
	defer srv.Close()
	g, err := NewGateway(srv.URL+"/v1/", "embed-default", key, staysThere)
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	name := func(want string) {
		t.Helper()
		if is, err := g.Name(ctx); err != nil || is != want {
			t.Errorf("%q %v, want %q", is, err, want)
		}
	}
	name("embed-default small 4")
	name("embed-default small 4")
	if asked != 1 {
		t.Errorf("the name took %d questions", asked)
	}

	var texts []string
	for i := range 2*atOnce + 3 {
		texts = append(texts, fmt.Sprintf("text %d", i))
	}
	all, err := g.Of(ctx, texts)
	if err != nil || len(all) != len(texts) || asked != 4 {
		t.Fatalf("%d rows in %d questions: %v", len(all), asked, err)
	}
	if all[0] != nil {
		t.Errorf("a text that says nothing: %v", all[0])
	}
	for i, row := range all[1:] {
		long := math.Hypot(3, float64(i+1))
		if len(row) != 4 || math.Abs(float64(row[0])-3/long) > 1e-6 || math.Abs(float64(row[1])-float64(i+1)/long) > 1e-6 {
			t.Errorf("text %d: %v", i+1, row)
		}
	}

	// The token is another one every hour, and Agenity runs on.
	valid = "two"
	if _, err := g.Of(ctx, texts[:1]); err == nil || !strings.Contains(err.Error(), "401 invalid_token") {
		t.Errorf("an old token: %v", err)
	}
	write("two")
	if _, err := g.Of(ctx, texts[:1]); err != nil {
		t.Errorf("the new token: %v", err)
	}

	// Another model behind the same name: its numbers are never beside those of the first one.
	serves = "large"
	if all, err := g.Of(ctx, texts[:1]); err == nil || all != nil {
		t.Errorf("another model answers, and nobody says so: %v", all)
	}
	name("embed-default large 4")
	if _, err := g.Of(ctx, texts[:1]); err != nil {
		t.Error(err)
	}

	// What is no answer. The texts are in no sentence of it.
	for what, is := range map[string]string{"nothing": ``, "less": `{"data":[]}`, "a wrong place": `{"data":[{"index":1,"embedding":[1]}]}`, "no numbers": `{"data":[{"index":0,"embedding":[]}]}`} {
		answer = func(w http.ResponseWriter) bool { _, _ = w.Write([]byte(is)); return true }
		if _, err := g.Of(ctx, texts[:1]); err == nil {
			t.Errorf("%s is an answer", what)
		}
	}
	answer = func(w http.ResponseWriter) bool {
		w.Header().Set("Location", "https://elsewhere.example.com/v1/embeddings")
		w.WriteHeader(http.StatusTemporaryRedirect)
		return true
	}
	if _, err := g.Of(ctx, texts[:1]); err == nil || !strings.Contains(err.Error(), "307") {
		t.Errorf("the token goes elsewhere: %v", err)
	}
	answer = nil
	other, err := NewGateway(srv.URL+"/v1", "nobody-has-it", key, staysThere)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Name(ctx); err == nil || !strings.HasSuffix(err.Error(), "nobody-has-it answers 404 model_not_found") {
		t.Errorf("a model that is not there: %v", err)
	}
	ended, end := context.WithCancel(ctx)
	end()
	if _, err := g.Of(ended, texts[:1]); !errors.Is(err, context.Canceled) {
		t.Errorf("who does not wait any more: %v", err)
	}
	if err := os.Remove(token); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Of(ctx, texts[:1]); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("without a token: %v", err)
	}

	for _, wrong := range []string{"", "gateway/v1", "ftp://gateway/v1", "http://ada:hidden@gateway/v1", "http://gateway/v1?key=hidden"} {
		if _, err := NewGateway(wrong, "m", key, staysThere); err == nil || strings.Contains(err.Error(), "hidden") {
			t.Errorf("%q: %v", wrong, err)
		}
	}
	if _, err := NewGateway("http://gateway/v1", "", key, staysThere); err == nil {
		t.Error("a model without a name")
	}
}
