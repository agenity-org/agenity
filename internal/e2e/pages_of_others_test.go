package e2e

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
)

// Somebody adds a tool of their own that reads PDF files and the pages that are pictures, and chooses it (docs/adr/0099). No line of the
// program knows it. One project has it, another one has nobody, and an agent reads in one sentence why it knows only the name of a file.
func TestAToolOfSomebodyElseReadsTheDocuments(t *testing.T) {
	var picture bytes.Buffer
	if err := png.Encode(&picture, image.NewGray(image.Rect(0, 0, 60, 80))); err != nil {
		t.Fatal(err)
	}
	page := func(says string) string {
		words := []string{}
		for i, one := range strings.Fields(says) {
			words = append(words, fmt.Sprintf(`{"text":%q,"left":%d,"right":%d,"base":90,"size":12}`, one, 72+60*i, 128+60*i))
		}
		return `"width":595,"height":842,"words":[` + strings.Join(words, ",") + `]`
	}
	var read, seen atomic.Int32
	moor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		b, _ := io.ReadAll(r.Body)
		switch r.URL.Path {
		case "/pages/read":
			read.Add(1)
			if strings.Contains(string(b), base64.StdEncoding.EncodeToString([]byte("%PDF-1.7 bread"))) {
				_, _ = fmt.Fprintf(w, `{"pages":[{%s}]}`, page("The samphire is delivered before seven."))
				return
			}
			_, _ = fmt.Fprint(w, `{"pages":[{"width":595,"height":842,"pictures":1,"drawn":1}]}`)
		case "/pages/draw":
			_, _ = fmt.Fprintf(w, `{"picture":%q,"width":595,"height":842}`, base64.StdEncoding.EncodeToString(picture.Bytes()))
		case "/scans/read":
			seen.Add(1)
			_, _ = fmt.Fprintf(w, `{%s}`, page("The lovage hangs behind the oven."))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer moor.Close()

	program, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	at := t.TempDir()
	server := httptest.NewServer(&cgi.Handler{Path: program, Args: []string{"http-backend"}, Root: "/", Env: []string{"GIT_PROJECT_ROOT=" + at, "GIT_HTTP_EXPORT_ALL=1"}})
	defer server.Close()
	git := func(args ...string) {
		t.Helper()
		c := exec.Command(program, append([]string{"-c", "user.name=Ada", "-c", "user.email=ada@example.org", "-c", "commit.gpgsign=false"}, args...)...)
		c.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null")
		if out, err := c.CombinedOutput(); err != nil {
			t.Fatalf("%v: %v %s", args, err, out)
		}
	}
	h := newHouse(t, ".local/state/chepherd", "repos")
	for _, name := range []string{"shop", "mill"} {
		first, dir := filepath.Join(at, "ada", name), filepath.Join(h.home, "repos", name)
		git("init", "-q", "-b", "main", first)
		for file, says := range map[string]string{"bread.pdf": "%PDF-1.7 bread", "old.pdf": "%PDF-1.7 a picture"} {
			if err := os.WriteFile(filepath.Join(first, file), []byte(says), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		git("-C", first, "add", "bread.pdf", "old.pdf")
		git("-C", first, "commit", "-q", "-m", "docs: papers of the "+name)
		git("clone", "-q", "--bare", first, first+".git")
		git("clone", "-q", first+".git", dir)
		git("-C", dir, "remote", "set-url", "origin", server.URL+"/ada/"+name+".git")
	}
	h.starts()

	code, answer := h.post(h.http+"/api/v1/connectors/read", "", map[string]any{"files": map[string][]byte{"moor/connector.yaml": []byte(
		"version: agenity.org/v1\nkind: connector\nid: moor\nname: Moor\nabout: A made-up tool.\n" +
			"gives: [{kind: pdf, address: \"" + moor.URL + "/pages\"}, {kind: scans, address: \"" + moor.URL + "/scans\"}]\n")}})
	var file struct{ Sum string }
	if err := json.Unmarshal([]byte(answer), &file); err != nil || code != http.StatusOK {
		t.Fatalf("%d %s", code, answer)
	}
	if code, says := h.post(h.http+"/api/v1/connectors", "", map[string]any{"sum": file.Sum}); code != http.StatusOK {
		t.Fatalf("%d %s", code, says)
	}
	lets := func(by, project string) {
		t.Helper()
		for _, job := range []string{connectors.PDF, connectors.Scans} {
			if code, says := h.send(http.MethodPut, "/api/v1/connectors/jobs/"+job, map[string]any{"by": by, "project": project}); code != http.StatusOK {
				t.Errorf("%s by %s in %q: %d %s", job, by, project, code, says)
			}
		}
	}
	hears := func(agent, file string, want func(answer string) bool) {
		t.Helper()
		answer := ""
		for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if _, answer = h.post(h.mcp+"/mcp", agent, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
				"name": "agenity.fetch", "arguments": map[string]any{"id": "file:" + file}}}); want(answer) {
				return
			}
		}
		t.Errorf("%s hears of %s: %s\n%s", agent, file, answer, h.output())
	}
	says := func(part string) func(string) bool {
		return func(answer string) bool { return strings.Contains(answer, part) }
	}
	for _, name := range []string{"shop", "mill"} {
		if code, says := h.post(h.http+"/api/v1/sessions", "", map[string]any{"name": name, "agent": "sovereign-shell", "team": name, "cwd": filepath.Join(h.home, "repos", name)}); code != http.StatusCreated {
			t.Fatalf("%d %s", code, says)
		}
		hears(name, "bread.pdf", func(answer string) bool { return !strings.Contains(answer, "no repository at a Git server") })
	}
	lets("nobody", "") // and the memory looks again at once
	for _, name := range []string{"shop", "mill"} {
		hears(name, "bread.pdf", says("Nobody reads PDF files for this project, so only the name of this one is known: it is switched off."))
	}
	lets("moor", "shop")
	hears("shop", "bread.pdf", says("samphire is delivered"))
	hears("shop", "old.pdf", says("lovage hangs behind"))
	hears("mill", "bread.pdf", says("it is switched off"))
	if r, s := read.Load(), seen.Load(); r != 3 || s != 1 { // the scan comes once more when its pages are read
		t.Errorf("it was asked for %d files and %d pictures: it gets those of one project", r, s)
	}
}
