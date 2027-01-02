package discovery

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// What GitHub has answered to one login is not given to another one, also when a server on the way says to
// everybody that nothing has changed. And half an answer is not kept.
func TestALastAnswerIsForItsLoginAlone(t *testing.T) {
	needs(t, KindGitHub)
	half := false
	h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Header.Get("If-None-Match") == `"x"`:
			w.WriteHeader(http.StatusNotModified)
		case r.Header.Get("Authorization") != "Bearer ada":
			w.WriteHeader(http.StatusNotFound)
		default:
			w.Header().Set("ETag", `"x"`)
			if half {
				w.Header().Set("Content-Length", "100")
			}
			_, _ = io.WriteString(w, `["the plan"]`)
		}
	}))
	t.Cleanup(h.Close)
	ask := func(path, token string) (string, error) {
		var said []string
		err := Ask(t.Context(), KindGitHub, http.MethodGet, h.URL+path, token, nil, &said)
		return strings.Join(said, " "), err
	}
	for range 2 {
		if said, err := ask("/a", "ada"); err != nil || said != "the plan" {
			t.Errorf("%q, %v", said, err)
		}
	}
	for _, other := range []string{"mallory", ""} {
		if said, err := ask("/a", other); err == nil {
			t.Errorf("%q reads %q", other, said)
		}
	}
	half = true
	_, _ = ask("/b", "ada")
	half = false
	if said, err := ask("/b", "ada"); err != nil || said != "the plan" {
		t.Errorf("after half an answer: %q, %v", said, err)
	}
	if was := before(KindGitHub, httptest.NewRequest(http.MethodPost, h.URL+"/a", nil), "ada"); was.tag != "" {
		t.Error("a change is no question that can have an answer already")
	}
}
