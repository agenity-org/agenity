package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// withDashboard are the arguments for go build that embed these pages, as if npm
// had built them into web/dist. "" is a page that is missing.
func withDashboard(t *testing.T, pages map[string]string) []string {
	t.Helper()
	dir, replace := t.TempDir(), map[string]string{}
	for name, text := range pages {
		file := ""
		if text != "" {
			file = filepath.Join(dir, strings.ReplaceAll(name, "/", "-"))
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		replace[filepath.Join(repository(t), "web/dist", name)] = file
	}
	overlay, _ := json.Marshal(map[string]any{"Replace": replace})
	file := filepath.Join(dir, "overlay.json")
	if err := os.WriteFile(file, overlay, 0o600); err != nil {
		t.Fatal(err)
	}
	return []string{"-tags", "dashboard", "-overlay", file}
}

func (d *startedDaemon) page(path string) (code int, text string) {
	d.t.Helper()
	d.serves(d.http, "/healthz")
	resp, err := http.Get("http://" + d.http + path)
	if err != nil {
		d.t.Fatalf("%v\n%s", err, d.output())
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		d.t.Fatal(err)
	}
	return resp.StatusCode, string(b)
}

func TestAReleaseContainsTheDashboard(t *testing.T) {
	bin, err := build(t, withDashboard(t, map[string]string{
		"index.html":       "the first page in the program",
		"app/index.html":   "the dashboard in the program",
		"_astro/a.Dk3x.js": "the code in the program",
	})...)
	if err != nil {
		t.Fatal(err)
	}

	d := startDaemon(t, bin, t.TempDir(), nil)
	for path, want := range map[string]string{
		"/":                 "the dashboard in the program", // not the public page of the website
		"/app/":             "the dashboard in the program",
		"/_astro/a.Dk3x.js": "the code in the program",
	} {
		if code, text := d.page(path); code != http.StatusOK || text != want {
			t.Errorf("%s answers %d %q, want %q", path, code, text, want)
		}
	}
	d.shows("Dashboard: http://" + d.http + "/app/")
	for program, says := range map[string]string{bin: "dashboard:  in this program", buildDaemon(t): "dashboard:  not in this program"} {
		if out, err := exec.Command(program, "version").Output(); err != nil || !strings.Contains(string(out), says) {
			t.Errorf("agenity version does not say %q: %v %s", says, err, out)
		}
	}

	folder := t.TempDir()
	mkdir(t, filepath.Join(folder, "app"))
	if err := os.WriteFile(filepath.Join(folder, "app/index.html"), []byte("the dashboard in the folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	d = startDaemon(t, bin, t.TempDir(), nil, "--web-dir", folder)
	if code, text := d.page("/app/"); code != http.StatusOK || text != "the dashboard in the folder" {
		t.Errorf("with --web-dir, /app/ answers %d %q", code, text)
	}
	if code, text := d.page("/_astro/a.Dk3x.js"); code != http.StatusNotFound {
		t.Errorf("with --web-dir, a page that only the program has answers %d %q", code, text)
	}
}

func TestNoReleaseWithoutThePageOfTheDashboard(t *testing.T) {
	for _, missing := range []string{"index.html", "app/index.html"} {
		pages := map[string]string{"index.html": "a page", "app/index.html": "a page", "logo.svg": "<svg/>"}
		pages[missing] = ""
		if _, err := build(t, withDashboard(t, pages)...); err == nil || !strings.Contains(err.Error(), "dist/"+missing) {
			t.Errorf("without %s: %v", missing, err)
		}
	}
}
