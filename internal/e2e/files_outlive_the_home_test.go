package e2e

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A person starts an agent without a repository, and it makes files. Then the installation is
// updated: the next Agenity finds the same state folder and an empty home at the same place, as in a
// new container. The files are there, on the page and in the folder where the agent works.
func TestTheFilesOfAnAgentOutliveAnUpdate(t *testing.T) {
	bin := buildDaemon(t)
	state, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(t.TempDir(), "home")
	var d *startedDaemon
	start := func() {
		t.Helper()
		if d != nil {
			d.stop()
		}
		if err := errors.Join(os.RemoveAll(home), os.Mkdir(home, 0o700)); err != nil {
			t.Fatal(err)
		}
		d = startDaemon(t, bin, state, []string{"HOME=" + home, "CHEPHERD_AUTH_MODE=none", "AGENITY_AGENTS_COME_BACK="}, "--no-shepherd")
		d.serves(d.http, "/healthz")
	}
	ask := func(method, path, body string) (int, string) {
		t.Helper()
		req, err := http.NewRequest(method, "http://"+d.http+"/api/v1/sessions"+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%v\n%s", err, d.output())
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp.StatusCode, string(b)
	}
	// worksIn waits until it runs, and is its folder.
	worksIn := func(name string) string {
		t.Helper()
		var got struct {
			Sessions []struct {
				Name, Cwd string
				Live      bool
			}
		}
		for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			_, body := ask(http.MethodGet, "", "")
			if err := json.Unmarshal([]byte(body), &got); err != nil {
				t.Fatal(err)
			}
			for _, s := range got.Sessions {
				if s.Name == name && s.Live {
					return s.Cwd
				}
			}
		}
		t.Fatalf("%s does not run: %+v\n%s", name, got, d.output())
		return ""
	}

	start()
	for _, name := range []string{"ben", "ann"} {
		if code, body := ask(http.MethodPost, "", `{"name":"`+name+`","agent":"sovereign-shell"}`); code != http.StatusCreated {
			t.Fatalf("%s does not start: %d %s", name, code, body)
		}
	}
	folder := worksIn("ben")
	if other := worksIn("ann"); other == folder {
		t.Errorf("both work in %s", folder)
	}
	if err := os.WriteFile(filepath.Join(folder, "report.md"), []byte("his work\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	start()
	again := worksIn("ben")
	if text, err := os.ReadFile(filepath.Join(again, "report.md")); err != nil || string(text) != "his work\n" {
		t.Errorf("after the update he works in %s and finds %q there: %v", again, text, err)
	}
	if code, body := ask(http.MethodGet, "/ben/changes", ""); code != http.StatusOK || !strings.Contains(body, `"report.md"`) {
		t.Errorf("the page shows %d %s", code, body)
	}
	worksIn("ann")
	if code, body := ask(http.MethodGet, "/ann/changes", ""); code != http.StatusOK || strings.Contains(body, `"report.md"`) {
		t.Errorf("of the other one the page shows %d %s", code, body)
	}
}
