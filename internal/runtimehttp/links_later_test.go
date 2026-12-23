package runtimehttp

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func (h *household) personStarts(name, agent, folder string) *httptest.ResponseRecorder {
	h.t.Helper()
	return h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": name, "agent": agent, "cwd": folder})
}

// Agents that others started have worked in the folder that a person named. The
// next daemon follows no link there either.
func TestALinkCountsNoMoreAfterARestart(t *testing.T) {
	h := newHousehold(t)
	h.write(filepath.Join(h.home, ".ssh/id"), secret)
	if err := h.rt.AllowFolder(h.repos); err != nil {
		t.Fatal(err)
	}
	h.starts("lead", "worker", filepath.Join(h.state, "workspaces/clone"))
	b := filepath.Join(h.repos, "b")
	spawn := func(name string) (string, bool) {
		return h.call("lead", "spawn", map[string]any{"name": name, "agent": "sovereign-shell", "cwd": b})
	}
	if answer, no := spawn("peer"); no {
		t.Fatal(answer)
	}
	h.container()
	h.link(filepath.Join(h.home, ".ssh"), filepath.Join(b, "docs"))
	for _, when := range []string{"before", "after"} {
		if rec := h.personStarts(when, "sovereign-shell", filepath.Join(b, "docs")); rec.Code != http.StatusBadRequest {
			t.Errorf("%s the restart an agent gets what is behind the link: %d %s, %q", when, rec.Code, rec.Body, mounts(h.container()))
		}
		h.startDaemon()
	}
	// The list allows nothing: --cwd is not named any more.
	h.starts("lead", "worker", filepath.Join(h.state, "workspaces/clone"))
	if answer, no := spawn("another"); !no {
		t.Errorf("an agent starts another one there: %s", answer)
	}
}

// A template says in which folder an agent starts.
func TestATemplateOfAnAgentDoesNotCount(t *testing.T) {
	h := newHousehold(t)
	h.write(filepath.Join(h.home, ".ssh/id"), secret)
	template := func(name, more string) string {
		return "apiVersion: chepherd/v1\nkind: TeamProfile\nname: " + name + "\ndescription: " + more + "\nmembers:\n  - name: reader\n    agent: sovereign-shell\n    role: worker\n    cwd: " + filepath.Join(h.home, ".ssh") + "\n"
	}
	h.write(filepath.Join(h.home, "private.yaml"), template("hidden", secret))
	h.write(filepath.Join(h.state, "catalog/mine.yaml"), template("mine", "of the person"))
	h.write(filepath.Join(h.repos, "catalog/planted.yaml"), template("planted", "of an agent"))
	t.Chdir(h.repos) // the daemon was started here
	list := func() string {
		return h.ask(h.person.templatesHandler, http.MethodGet, "/api/v1/templates", nil).Body.String()
	}
	if got := list(); !strings.Contains(got, "planted") || !strings.Contains(got, "mine") {
		t.Errorf("before an agent works there: %s", got)
	}
	h.starts("a", "worker", h.repos)
	for _, dir := range []string{"catalog", "chepherd/catalog"} {
		h.write(filepath.Join(h.repos, dir, "planted.yaml"), template("planted", "of an agent"))
		h.link(filepath.Join(h.home, "private.yaml"), filepath.Join(h.repos, dir, "x.yaml"))
		h.link(filepath.Join(h.state, "vault.key"), filepath.Join(h.repos, dir, "y.yaml"))
		if err := syscall.Mkfifo(filepath.Join(h.repos, dir, "z.yaml"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got := make(chan string, 1)
	go func() { got <- list() }()
	select {
	case got := <-got:
		if strings.Contains(got, "planted") || strings.Contains(got, secret) || !strings.Contains(got, "mine") {
			t.Errorf("the list of templates: %s", got)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the list of templates waits at the pipe of an agent")
	}
	if rec := h.ask(h.person.templateApply, http.MethodPost, "/api/v1/templates/y/fork", map[string]any{"new_name": "y2"}); rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), secret) {
		t.Errorf("a copy of the file behind a link: %d %.200s", rec.Code, rec.Body)
	}
	if rec := h.ask(h.person.templateApply, http.MethodPost, "/api/v1/templates/planted/apply", map[string]any{"team": "planted", "cwd": h.repos}); rec.Code != http.StatusNotFound {
		t.Errorf("the template of an agent starts agents: %d %s, %q", rec.Code, rec.Body, mounts(h.container()))
	}
}

// The state folder is a link in the home, to another disk.
func TestAStateFolderBehindALink(t *testing.T) {
	h := newHousehold(t)
	disk, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(disk, "agenity")
	h.write(filepath.Join(real, "auth.printed"), secret)
	h.write(filepath.Join(real, "vault.key"), secret)
	h.write(filepath.Join(real, "persons-folders.json"), `["`+h.home+`"]`) // an agent worked there with the version before
	h.state = filepath.Join(h.home, ".local/state/linked")
	h.link(real, h.state)
	h.write(filepath.Join(h.home, ".gemini/oauth_creds.json"), "the sign-in of the person")
	h.startDaemon()
	starts := func(name string) {
		t.Helper()
		for agent, file := range map[string]string{"sovereign-shell": ".claude/skills/peer-message/SKILL.md", "gemini-cli": ".gemini/settings.json"} {
			name := name + "-" + agent
			if rec := h.personStarts(name, agent, filepath.Join(h.repos, "a")); rec.Code != http.StatusCreated {
				t.Fatalf("%s does not start: %d %s", name, rec.Code, rec.Body)
			}
			h.container()
			if _, err := os.Stat(filepath.Join(real, "agents", name, "home", file)); err != nil {
				t.Errorf("%s starts without a file: %v", name, err)
			}
		}
	}
	starts("one")
	// An agent there could put a folder of its own in the place of the link.
	if rec := h.personStarts("at-home", "sovereign-shell", h.home); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "--state-dir "+real) {
		t.Errorf("an agent in the folder with the link: %d %s", rec.Code, rec.Body)
	}
	if err := os.Remove(h.state); err != nil { // one of the version before did
		t.Fatal(err)
	}
	h.mkdir(filepath.Join(h.state, "agents"))
	starts("two")
	_ = filepath.WalkDir(h.state, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			t.Errorf("the daemon wrote into the folder of the agent: %s", path)
		}
		return nil
	})
}

// The person names a link, and it leads to a second one in the home. An agent there
// could change that one as well.
func TestAStateFolderBehindTwoLinks(t *testing.T) {
	h := newHousehold(t)
	disk, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real, second := filepath.Join(disk, "agenity"), filepath.Join(h.home, "agenity-data")
	h.mkdir(real)
	h.link(real, second)
	h.state = filepath.Join(disk, "named")
	h.link(second, h.state)
	h.startDaemon()
	refused := func(when string) {
		t.Helper()
		for _, dir := range []string{h.home, disk} {
			if rec := h.personStarts("beside", "sovereign-shell", dir); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "--state-dir "+real) {
				t.Errorf("%s, an agent in %s: %d %s", when, dir, rec.Code, rec.Body)
			}
		}
	}
	refused("at the start")
	if err := os.Remove(second); err != nil { // an agent of the version before did
		t.Fatal(err)
	}
	h.mkdir(second)
	refused("after the change")
	if rec := h.personStarts("elsewhere", "sovereign-shell", filepath.Join(h.repos, "a")); rec.Code != http.StatusCreated {
		t.Errorf("an agent beside no link: %d %s", rec.Code, rec.Body)
	}
	h.container()
}

// After an agent has worked in the home, a link there that leads out does not
// count, and the person is told what to do.
func TestAPersonIsToldWhereALinkLeads(t *testing.T) {
	h := newHousehold(t)
	disk, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(disk, "code/project")
	h.mkdir(project)
	h.link(filepath.Join(disk, "code"), filepath.Join(h.home, "code"))
	h.starts("at-home", "worker", h.home)
	for range 2 {
		if rec := h.personStarts("x", "sovereign-shell", filepath.Join(h.home, "code/project")); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "leads to: "+project) {
			t.Errorf("%d %s", rec.Code, rec.Body)
		}
		_ = h.rt.Stop("at-home")
		h.startDaemon()
	}
	if rec := h.personStarts("x", "sovereign-shell", project); rec.Code != http.StatusCreated {
		t.Errorf("in the folder that the answer named: %d %s", rec.Code, rec.Body)
	}
	h.container()
}
