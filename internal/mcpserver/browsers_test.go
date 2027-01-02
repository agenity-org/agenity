package mcpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/browsers/browserstest"
	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/rules"
	"github.com/agenity-org/agenity/internal/runtime"
)

// An agent hears who has the browsers of its own project, and gets their files from a tool that only the daemon can ask. Nobody else does.
func TestAnAgentAsksWhoHasTheBrowsers(t *testing.T) {
	rt := newRuntime(t)
	book, err := rules.Open(t.Context(), noRows{})
	if err != nil {
		t.Fatal(err)
	}
	rt.KeepRules(book)
	store := browserstest.Plain(t)
	connectorstest.Adds(t, connectors.Files{connectors.FileName: []byte(browserstest.Connector(store.Tool(), store.URL+"/"))}, nil)
	for project, tool := range map[string]string{"": browserstest.ID, "bob-team": builtin.Nobody} {
		if err := book.LetDo(t.Context(), "anna", project, connectors.Browser, tool); err != nil {
			t.Fatal(err)
		}
	}
	s := New(rt)
	s.SetAuthToken("the-token-of-the-person")
	base := serve(t, s)
	alice, _ := startIn(t, rt, "alice", runtime.RoleWorker)
	bob, _ := startIn(t, rt, "bob", runtime.RoleWorker)
	asks := func(token, query string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, base+runtime.BrowsersPath+query, nil)
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		said, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(said)
	}
	for _, token := range []string{"", "the-token-of-the-person", "made-up"} {
		if code, said := asks(token, ""); code != http.StatusUnauthorized {
			t.Errorf("%q gets %d %s", token, code, said)
		}
	}
	const files = "?version=1.62.1&processor=amd64"
	var c browsers.Choice
	if code, said := asks(alice, ""); code != http.StatusOK || json.Unmarshal([]byte(said), &c) != nil || c.By.ID != browserstest.ID || c.By.Mark == "" || c.Why != "" ||
		c.By.Wanted(browserstest.LockFile, []byte(browserstest.Lock("2.1"))) != "2.1" || strings.Contains(said, store.Tool()) {
		t.Errorf("alice hears %d %s", code, said)
	}
	if code, said := asks(alice, files); code != http.StatusOK || strings.Count(said, `"folder":`) != len(browserstest.Parts) || store.Told.Load() != 1 {
		t.Errorf("alice gets the files %d %s, and the tool was asked %d times", code, said, store.Told.Load())
	}
	c = browsers.Choice{}
	if code, said := asks(bob, ""); code != http.StatusOK || json.Unmarshal([]byte(said), &c) != nil || c.Why != "it is switched off" || c.By.ID != "" || len(c.Others) == 0 {
		t.Errorf("bob hears %d %s", code, said)
	}
	if code, said := asks(bob, files); code != http.StatusNotFound || store.Told.Load() != 1 {
		t.Errorf("bob gets the files %d %s", code, said)
	}
}
