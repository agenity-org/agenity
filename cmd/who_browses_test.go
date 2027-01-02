package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/browsers/browserstest"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/runtime"
)

// An agent hears from the daemon who has the browsers of its project. A person in a folder of their own has the tool that is part of
// Agenity, and so has an agent whose daemon does not say it.
func TestWhoHasTheBrowserOfAProject(t *testing.T) {
	its := connectors.Here.Browsers("")
	c := browsers.Choice{By: browsers.By{ID: browserstest.ID, Name: browserstest.Name, Mark: "abc", Known: browserstest.Known("https://files.example.com/")}}
	code := http.StatusOK
	daemon := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != runtime.BrowsersPath || r.Header.Get("Authorization") != "Bearer of-the-agent" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(code)
		if about := r.URL.Query(); about.Has("version") {
			_, _ = w.Write([]byte(`{"files":[{"folder":"` + about.Get("version") + "-" + about.Get("processor") + `","from":["https://files.example.com/a.zip"]}]}`))
			return
		}
		_ = json.NewEncoder(w).Encode(c)
	}))
	defer daemon.Close()
	t.Setenv("CHEPHERD_TOKEN", "of-the-agent")
	for name, at := range map[string]string{"a person": "", "an agent without an answer": "ws://127.0.0.1:1/mcp/ws", "an address that is none": "::"} {
		t.Setenv("CHEPHERD_MCP_URL", at)
		if is := whoBrowses(t.Context()); is.By.ID != its.By.ID || is.Why != its.Why {
			t.Errorf("%s: %+v, want %+v", name, is, its)
		}
	}
	t.Setenv("CHEPHERD_MCP_URL", "ws"+strings.TrimPrefix(daemon.URL, "http")+"/mcp/ws")
	is := whoBrowses(t.Context())
	if is.By.ID != browserstest.ID || is.By.Tool == nil {
		t.Fatalf("%+v", is)
	}
	files, err := is.By.Tool.Files(t.Context(), nil, "1.2", "arm64")
	if err != nil || len(files) != 1 || files[0].Folder != "1.2-arm64" {
		t.Errorf("%+v %v", files, err)
	}
	code = http.StatusBadGateway
	if files, err := is.By.Tool.Files(t.Context(), nil, "1.2", "arm64"); err == nil {
		t.Errorf("with an error: %+v", files)
	}
	if is := whoBrowses(t.Context()); is.By.ID != its.By.ID {
		t.Errorf("with an error: %+v", is)
	}
	code, c = http.StatusOK, browsers.Choice{Why: "it is switched off", Others: []browsers.By{c.By}}
	if is := whoBrowses(t.Context()); is.Why != c.Why || is.By.Tool != nil || len(is.Others) != 1 {
		t.Errorf("with nobody: %+v", is)
	}
	if its.Why == "" { // the tool of the image comes without a word of the daemon about its files
		c = browsers.Choice{By: browsers.By{ID: its.By.ID, Name: its.By.Name, Known: its.By.Known}}
		if is := whoBrowses(t.Context()); is.By.ID != its.By.ID || is.By.Tool == nil {
			t.Errorf("with the one of the image: %+v", is)
		}
	}
}
