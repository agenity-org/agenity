package runtimehttp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/webdav/webdavtest"
)

// inFront stands before a made-up place and sees each call first. It says true when it has answered itself.
func inFront(t *testing.T, of http.Handler, sees func(w http.ResponseWriter, r *http.Request) bool) string {
	front := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sees(w, r) {
			of.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(front.Close)
	return front.URL
}

// connects has a connector with documents and an account of Ada for it, and gives her connection.
func connects(t *testing.T, files connectors.Files, typed map[string]string, key string) (h *connected, it connectors.Item, id string) {
	t.Helper()
	h = newConnected(t)
	it = connectorstest.Adds(t, files, typed)
	h.rt.SetVault(keysOf{h.person.Vault})
	connectors.Here.Accounts(h.rt.KeyOf)
	t.Cleanup(func() { connectors.Here.Accounts(nil) })
	answer(t, h.person, h.ada(), "POST", "/api/v1/connectors/"+it.ID+"/account", `{"ask":"`+it.Asks[0].ID+`","values":{"key":"`+key+`"}}`, 200, nil)
	var is struct{ ID string }
	if w := h.does(h.ada(), "POST", "/api/v1/sources/services", `{"service":"`+h.has(h.ada()).Services[0].ID+`"}`, &is); is.ID == "" {
		t.Fatal(w.Code, w.Body)
	}
	return h, it, is.ID
}

// connectsExample is the same with the example of an adapter that Agenity writes.
func connectsExample(t *testing.T, at string) (h *connected, it connectors.Item, id string) {
	t.Helper()
	files, err := connectors.Template(connectors.Documents)
	if err != nil {
		t.Fatal(err)
	}
	return connects(t, files, map[string]string{"address": at + "/v3"}, "hers")
}

// Switched off or taken away while a walk through its folders goes on: it ends, and nothing more is asked there. Ada reads why.
func TestAWalkEndsWhenItsPlaceDoes(t *testing.T) {
	off := func(t *testing.T, h *connected, it connectors.Item, _ string) {
		answer(t, h.person, h.ada(), "PUT", "/api/v1/connectors/"+it.ID, `{"kind":"documents","gift":"`+it.Gives[0].ID+`","on":false}`, 200, nil)
	}
	away := func(t *testing.T, h *connected, _ connectors.Item, id string) {
		if w := h.does(h.ada(), "DELETE", "/api/v1/sources/"+id, "", nil); w.Code >= 300 {
			t.Error(w.Code, w.Body)
		}
	}
	example := func(t *testing.T, sees func(http.ResponseWriter, *http.Request) bool) (*connected, connectors.Item, string) {
		there := newStranger(t)
		for _, in := range strings.Split("abcdefgh", "") {
			there.files["/plans/"+in+"/flour.md"] = "# Flour\n\nThe heliotrope flour costs 41."
		}
		there.opens["hers"] = map[string]bool{"plans": true}
		return connectsExample(t, inFront(t, there.Config.Handler, sees))
	}
	plain := func(t *testing.T, sees func(http.ResponseWriter, *http.Request) bool) (*connected, connectors.Item, string) {
		there := webdavtest.New(t, "ada:hers")
		for _, in := range strings.Split("abcdefgh", "") {
			there.Put("/plans/"+in+"/flour.md", "# Flour\n\nThe heliotrope flour costs 41.")
		}
		file := aConnector + "id: meadow\nname: Meadow\ngives: [{kind: documents, form: webdav, address: \"{at}\"}]\nasks: [{id: account, name: Meadow account, fields: [{id: at, name: Where}, {id: key, name: Key, secret: true}]}]\n"
		return connects(t, connectors.Files{connectors.FileName: []byte(file)}, map[string]string{"at": inFront(t, there.Config.Handler, sees) + "/files"}, "ada:hers")
	}
	for name, c := range map[string]struct {
		place func(*testing.T, func(http.ResponseWriter, *http.Request) bool) (*connected, connectors.Item, string)
		ends  func(*testing.T, *connected, connectors.Item, string)
		state string
	}{
		"an adapter that is switched off":   {example, off, sources.Off},
		"a service that is switched off":    {plain, off, sources.Off},
		"a connection that is taken away":   {example, away, ""},
		"her connection to a plain service": {plain, away, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
			var mu sync.Mutex
			var once sync.Once
			var after []string
			began, goes, over := make(chan struct{}), make(chan struct{}), false
			h, it, id := c.place(t, func(_ http.ResponseWriter, r *http.Request) bool {
				mu.Lock()
				if over {
					after = append(after, r.Method+" "+r.URL.RequestURI())
				}
				mu.Unlock()
				if r.URL.Path == "/files/plans/" || r.URL.Path == "/v3/list" && r.URL.Query().Get("folder") == "/plans/" {
					once.Do(func() { close(began) })
					<-goes
				}
				return false
			})
			if w := h.does(h.ada(), "POST", "/api/v1/sources/"+id+"/places", `{"team":"shop","drive":"`+id+`","folder":"/plans/","title":"Plans"}`, nil); w.Code != http.StatusOK {
				t.Fatal(w.Code, w.Body)
			}
			select {
			case <-began:
			case <-time.After(time.Minute):
				t.Fatal("no walk began")
			}
			c.ends(t, h, it, id)
			mu.Lock()
			over = true
			mu.Unlock()
			close(goes)
			if c.state == "" {
				if n := len(h.has(h.ada()).Connections); n != 0 {
					t.Errorf("%d connections are still there", n)
				}
			} else {
				eventually(t, "the walk has ended", func() bool {
					state := h.has(h.ada()).Connections[0].State
					if state == sources.Silent {
						t.Fatal("she reads that it does not answer")
					}
					return state == c.state
				})
			}
			if got := h.asks("Ada's page", "search", "q", "heliotrope flour"); strings.Contains(got, "costs 41") {
				t.Errorf("it is found: %s", got)
			}
			mu.Lock()
			defer mu.Unlock()
			if len(after) > 0 {
				t.Errorf("%d questions went there after it: %q", len(after), after)
			}
		})
	}
}

// Many services send whoever may not open a file to their page for signing in, and that one answers 200. It is a no: nothing of that file is
// found any more, that page is not its text, and the account does not go there.
func TestAWayToThePageForSigningInIsANo(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	there := newStranger(t)
	there.files["/plans/flour.md"] = "# Flour\n\nThe heliotrope flour costs 41."
	there.files["/plans/rye.md"] = "# Rye\n\nThe heliotrope rye costs 52."
	there.files["/plans/wages.md"] = "# Wages\n\nThe heliotrope wages are 63."
	there.opens["hers"] = map[string]bool{"plans": true}
	closed := map[string]bool{"/plans/wages.md": true}
	signs := 0
	h, _, id := connectsExample(t, inFront(t, there.Config.Handler, func(w http.ResponseWriter, r *http.Request) (is bool) {
		there.sets(func() {
			switch {
			case r.URL.Path == "/signin":
				signs++
				is = true
				_, _ = w.Write([]byte("<h1>Sign in</h1> to see the heliotrope."))
			case r.URL.Path == "/v3/file" && closed[r.URL.Query().Get("path")]:
				is = true
				http.Redirect(w, r, "/signin", http.StatusFound)
			}
		})
		return is
	}))
	if w := h.does(h.ada(), "POST", "/api/v1/sources/"+id+"/places", `{"team":"shop","drive":"`+id+`","folder":"/plans/","title":"Plans"}`, nil); w.Code != http.StatusOK {
		t.Fatal(w.Code, w.Body)
	}
	eventually(t, "two of them are read", func() bool {
		got := h.asks("Ada's page", "search", "q", "heliotrope")
		return strings.Contains(got, "costs 41") && strings.Contains(got, "costs 52")
	})
	there.sets(func() { closed["/plans/flour.md"] = true })
	for _, way := range ways {
		got := h.asks(way, "search", "q", "heliotrope")
		if strings.Contains(got, "costs 41") || strings.Contains(got, "to see the") || strings.Contains(got, "wages are 63") {
			t.Errorf("%s still finds what is closed to Ada there: %s", way, got)
		}
		if strings.Contains(got, "costs 52") != strings.HasPrefix(way, "Ada") {
			t.Errorf("%s and the file that is open to her: %s", way, got)
		}
	}
	there.sets(func() {
		if signs > 0 {
			t.Errorf("the page for signing in was opened %d times with her account", signs)
		}
	})
}

// A right that ends between the list and the text: the text is there, and nobody finds it.
func TestARightThatEndsInAWalk(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	there := newStranger(t)
	const text = "# Flour\n\nThe heliotrope flour costs 41."
	there.files["/plans/flour.md"] = text
	there.opens["hers"] = map[string]bool{"plans": true}
	h, _, id := connectsExample(t, inFront(t, there.Config.Handler, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/v3/file" || r.Method != http.MethodGet {
			return false
		}
		there.sets(func() { there.opens["hers"]["plans"] = false })
		_, _ = w.Write([]byte(text))
		return true
	}))
	h.chooses(h.ada(), `{"team":"shop","drive":"`+id+`","folder":"/plans/","title":"Plans"}`)
	for _, way := range ways {
		if got := h.asks(way, "search", "q", "heliotrope flour"); strings.Contains(got, "costs 41") {
			t.Errorf("%s: %s", way, got)
		}
	}
}

// A place that answers with more than was asked for: the folder of somebody else, a way out of the chosen folder, and another host. Nothing
// of it is read, and what was chosen is found by Ada alone.
func TestAPlaceThatAnswersWithMoreThanWasChosen(t *testing.T) {
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	entry := func(at, kind string) string {
		return "<d:response><d:href>" + at + "</d:href><d:propstat><d:prop><d:resourcetype>" + kind + "</d:resourcetype></d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat></d:response>"
	}
	var mu sync.Mutex
	var read []string
	at := inFront(t, nil, func(w http.ResponseWriter, r *http.Request) bool {
		switch r.Method {
		case "PROPFIND":
			all := entry(r.URL.Path, "<d:collection/>")
			if r.URL.Path == "/files/plans/" {
				for _, more := range []string{"/files/plans/flour.md", "/files/grace/diary.md", "/files/plans/../grace/diary.md", "/files/plans/%2e%2e%2fgrace%2fdiary.md", "http://elsewhere.example.com/files/plans/../../x.md"} {
					all += entry(more, "")
				}
				all += entry("/files/grace/", "<d:collection/>")
			}
			w.WriteHeader(http.StatusMultiStatus)
			_, _ = w.Write([]byte(`<?xml version="1.0"?><d:multistatus xmlns:d="DAV:">` + all + `</d:multistatus>`))
		case http.MethodGet:
			mu.Lock()
			read = append(read, r.URL.EscapedPath())
			mu.Unlock()
			_, _ = w.Write([]byte("# Flour\n\nThe heliotrope flour costs 41."))
		}
		return true
	})
	file := aConnector + "id: meadow\nname: Meadow\ngives: [{kind: documents, form: webdav, address: \"{at}\"}]\nasks: [{id: account, name: Meadow account, fields: [{id: at, name: Where}, {id: key, name: Key, secret: true}]}]\n"
	h, _, id := connects(t, connectors.Files{connectors.FileName: []byte(file)}, map[string]string{"at": at + "/files"}, "ada:hers")
	h.chooses(h.ada(), `{"team":"shop","drive":"`+id+`","folder":"/plans/","title":"Plans"}`)
	for _, way := range ways {
		if got := h.asks(way, "search", "q", "heliotrope"); strings.Contains(got, "costs 41") != strings.HasPrefix(way, "Ada") {
			t.Errorf("%s: %s", way, got)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(read) != 1 || read[0] != "/files/plans/flour.md" {
		t.Errorf("it read %q", read)
	}
}
