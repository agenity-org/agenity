package e2e

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/githubapp/githubapptest"
)

// The rehearsal of an update and of the way back, for the login of a project at GitHub: the program of the version before,
// this one, the one before again, and this one again, on one state folder. In each of them an agent of the same project
// pushes. AGENITY_VERSION_BEFORE is the program of the version before (0.36.0 or later); without it nothing is tried.
func TestAProjectAtGitHubGoesThroughAnUpdateAndBack(t *testing.T) {
	before := os.Getenv("AGENITY_VERSION_BEFORE")
	if before == "" {
		t.Skip("AGENITY_VERSION_BEFORE names no program")
	}
	hub := githubapptest.New(t)
	hub.Git = t.TempDir()
	hub.Make("acme/shop")
	hub.Classic("ghp_leakme", "ada")
	first := t.TempDir()
	for _, args := range [][]string{{"init", "-q", "-b", "main", first}, {"-C", first, "-c", "user.name=a", "-c", "user.email=a@example.org", "commit", "-q", "--allow-empty", "-m", "first"},
		{"clone", "-q", "--bare", first, filepath.Join(hub.Git, "acme/shop.git")}} {
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", err, out)
		}
	}

	h := newHouse(t, ".local/state/chepherd")
	now := h.bin
	var token struct{ ID string } // the account of the version before
	// The two ways of a person into the project: by its address, with the account that a page from before the update
	// knows, and by its folder. Only the first one names an account, and the version before binds the project to it, so
	// after the way back only the second one shows what is left there.
	byAddress := func() map[string]any {
		return map[string]any{"provider_id": token.ID, "clone_url": hub.Address("acme/shop")}
	}
	byFolder := func() map[string]any {
		clones, err := filepath.Glob(filepath.Join(h.state, "workspaces/*/.git"))
		if err != nil || len(clones) != 1 {
			t.Fatalf("the clones are %v: %v", clones, err)
		}
		return map[string]any{"cwd": filepath.Dir(clones[0])}
	}
	// pushes starts an agent in the project and says who pushed at GitHub.
	pushes := func(name string, body map[string]any) string {
		t.Helper()
		hub.Forget()
		did := filepath.Join(h.home, name)
		work := `export GIT_TERMINAL_PROMPT=0; git -c user.name=a -c user.email=a@example.org commit -q --allow-empty -m ` + name + ` > ` + did + `.said 2>&1; git push origin HEAD:refs/heads/` + name + ` >> ` + did + `.said 2>&1; echo "push $?" >> ` + did + `.said; mv ` + did + `.said ` + did + `; sleep 600`
		body["name"], body["agent"], body["agent_args"] = name, "sovereign-shell", []string{"-c", work}
		if code, answer := h.post(h.http+"/api/v1/sessions", "", body); code != http.StatusCreated {
			t.Fatalf("%s: %d %s\n%s", name, code, answer, h.output())
		}
		for end := time.Now().Add(60 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
			said, err := os.ReadFile(did)
			if err != nil {
				continue
			}
			if !strings.Contains(string(said), "push 0") {
				t.Errorf("%s: %s", name, said)
			}
			who := map[string]bool{}
			for _, line := range hub.Seen() {
				if strings.Contains(line, "receive-pack") {
					who[strings.Fields(line)[0]] = true
				}
			}
			var all []string
			for one := range who {
				all = append(all, one)
			}
			slices.Sort(all)
			return strings.Join(all, " ")
		}
		t.Fatalf("%s did nothing:\n%s", name, h.output())
		return ""
	}

	h.bin = before
	h.starts()
	if code, answer := h.post(h.http+"/api/v1/git-providers", "", map[string]any{"kind": "github", "repo_url": hub.URL, "token": "ghp_leakme"}); code != http.StatusOK || json.Unmarshal([]byte(answer), &token) != nil || token.ID == "" {
		t.Fatalf("%d %s\n%s", code, answer, h.output())
	}
	if who := pushes("one", byAddress()); who != "ada" {
		t.Errorf("the version before pushes as %q", who)
	}

	h.bin = now
	h.starts()
	if who := pushes("two", byFolder()); who != "ada" {
		t.Errorf("after the update, before anything is connected, it is %q", who)
	}
	jar, _ := cookiejar.New(nil)
	browser := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	posts := func(path, body string) []byte {
		t.Helper()
		req, _ := http.NewRequest(http.MethodPost, "http://"+h.http+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+h.token)
		req.Header.Set("Origin", "http://"+h.http)
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		resp, err := browser.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d %s\n%s", path, resp.StatusCode, b, h.output())
		}
		return b
	}
	var form struct{ Action, Manifest string }
	if err := json.NewDecoder(bytes.NewReader(posts("/api/v1/git-apps", `{"server":"`+hub.URL+`","organization":"acme"}`))).Decode(&form); err != nil {
		t.Fatal(err)
	}
	action, word, _ := strings.Cut(form.Action, "?state=")
	back, err := hub.Create(action, form.Manifest, word)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := browser.Get(back)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	slug := strings.TrimSuffix(strings.TrimPrefix(resp.Header.Get("Location"), hub.URL+"/github-apps/"), "/installations/new")
	if !strings.HasPrefix(slug, "agenity-acme-") {
		t.Fatalf("the browser goes on to %s", resp.Header.Get("Location"))
	}
	hub.Install(slug, "acme/shop")
	posts("/api/v1/git-apps/look", `{"wanted":true}`)
	if who := pushes("three", byAddress()); who != slug {
		t.Errorf("the project went over, and %q pushes", who)
	}

	h.bin = before
	h.starts()
	if who := pushes("four", byFolder()); who != "ada" {
		t.Errorf("back in the version before it is %q", who)
	}

	h.bin = now
	h.starts()
	posts("/api/v1/git-apps/look", `{"wanted":true}`)
	if who := pushes("five", byFolder()); who != slug {
		t.Errorf("in this version again it is %q", who)
	}
}
