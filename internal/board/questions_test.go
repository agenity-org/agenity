package board

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/board/boardtest"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

// An installation of an App has 5,000 questions in an hour, and a question to which GitHub answers "nothing has changed" is not
// counted. "What was measured" in docs/adr/0053 is made from these numbers: whoever changes one changes the other.
func TestWhatAProjectAsksOfGitHub(t *testing.T) {
	h := boardtest.New(t, "github")
	for i := range 40 {
		h.Add(boardtest.Issue{Title: fmt.Sprintf("Ticket %d", i+1)})
	}
	var counted, free atomic.Int32
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		is := httptest.NewRecorder()
		h.ServeHTTP(is, r)
		tag := fmt.Sprintf(`W/"%x"`, sha256.Sum256(append(is.Body.Bytes(), r.Header.Get("Authorization")...)))
		if is.Code == http.StatusOK && r.Method == http.MethodGet {
			if w.Header().Set("ETag", tag); r.Header.Get("If-None-Match") == tag {
				free.Add(1)
				w.WriteHeader(http.StatusNotModified)
				return
			}
		}
		counted.Add(1)
		w.WriteHeader(is.Code)
		_, _ = w.Write(is.Body.Bytes())
	}))
	t.Cleanup(front.Close)
	h.URL = front.URL
	s := scribe(t, h, nil)
	asks := func(what string, most int32) (news []string) {
		t.Helper()
		counted.Store(0)
		free.Store(0)
		news = s.read()
		t.Logf("%s: %d counted, %d free", what, counted.Load(), free.Load())
		if n := counted.Load(); n > most {
			t.Errorf("%s: %d questions are counted, want %d at most", what, n, most)
		}
		return news
	}
	if news := asks("the first reading", 4); len(news) < 40 {
		t.Errorf("%d in the log", len(news))
	}
	asks("the second one, now it knows from when on", 3)
	asks("a project at rest", 0)
	h.Clock = time.Now
	h.Edit(7, func(i *boardtest.Issue) { i.Labels = append(i.Labels, "status/in-progress") })
	if news := asks("somebody has changed a ticket", 3); len(news) == 0 {
		t.Error("the change was not seen")
	}
	asks("once more, from the new moment on", 3)
	asks("at rest again", 0)
}

// At github.com the token in the environment of the daemon sees more than one repository. A project with an App never
// goes with it, also when the App gives no login: this one has no key, so nothing is asked.
func TestNoOtherTokenForAProjectWithAnApp(t *testing.T) {
	forgetest.Needs(t, "github")
	state := connected(t)
	t.Setenv("GITHUB_TOKEN", "of-the-daemon")
	app := `[{"server":"https://github.com","number":1,"slug":"agenity-x","owner":"acme","owner_number":2,"key_cipher":"","places":[{"id":3,"all":true,"rights":{"contents":"write"},"repositories":[{"id":4,"full_name":"acme/shop"}]}]}]`
	if err := os.WriteFile(filepath.Join(state, "git-apps.json"), []byte(app), 0o600); err != nil {
		t.Fatal(err)
	}
	for address, want := range map[string]int{"https://github.com/acme/shop": 0, "https://github.com/ada/notes": 1} {
		b, err := Open(state, address)
		if err != nil {
			t.Fatal(err)
		}
		if len(b.at.keys) != want {
			t.Errorf("%s is asked for with %d logins, want %d", address, len(b.at.keys), want)
		}
		if b.Merges() || want == 0 && (b.at.writes == nil || len(b.at.writes) != 0) {
			t.Errorf("%s: Agenity merges there for agents: %v, and writes with %d logins", address, b.Merges(), len(b.at.writes))
		}
	}
}
