package runtimehttp

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/vault"
)

// outside is a folder that no name leads to. paths are texts that would lead
// there as a part of a path. The first one does from everywhere: it has more ".."
// than there are folders. The path has only small letters, which a role was once
// turned into.
type outside struct {
	h      *household
	dir    string
	paths  []string
	before map[string]string
}

func newOutside(h *household) *outside {
	h.t.Helper()
	dir, err := os.MkdirTemp("", "outside-")
	if err == nil {
		h.t.Cleanup(func() { _ = os.RemoveAll(dir) })
		dir, err = filepath.EvalSymlinks(dir)
	}
	if err != nil {
		h.t.Fatal(err)
	}
	for _, name := range []string{"x.json", "x.default_skills.json", "x.override.json", "x/apply.json", "x/home/.claude/.credentials.json"} {
		h.write(filepath.Join(dir, name), `{"id":"x","name":"`+secret+`","claudeAiOauth":{"accessToken":"`+secret+`"}}`)
	}
	for _, name := range []string{"x.yaml", "x/CLAUDE.md", "x/SKILL.md", "x/.mcp.json"} {
		h.write(filepath.Join(dir, name), "name: "+secret+"\n")
	}
	o := &outside{h: h, dir: dir, paths: []string{"x" + strings.Repeat("/..", 40) + dir + "/x", dir + "/x", dir + "/x/CLAUDE.md"}}
	o.before = o.files()
	return o
}

func (o *outside) files() map[string]string {
	all := map[string]string{}
	_ = filepath.WalkDir(o.dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil {
			all[path] = ""
			if d.Type().IsRegular() {
				all[path] = o.h.read(path)
			}
		}
		return nil
	})
	return all
}

// untouched looks for what was written there, and for the path itself among the
// names of the files in the home.
func (o *outside) untouched(why string) {
	o.h.t.Helper()
	now := o.files()
	for path, body := range now {
		if was, is := o.before[path]; !is || body != was {
			o.h.t.Errorf("%s: %s was written: %.80q", why, path, body)
		}
	}
	for path := range o.before {
		if _, is := now[path]; !is {
			o.h.t.Errorf("%s: %s is gone", why, path)
		}
	}
	_ = filepath.WalkDir(o.h.home, func(path string, d fs.DirEntry, err error) error {
		if strings.Contains(path, filepath.Base(o.dir)) {
			o.h.t.Errorf("%s: %s has the text in its name", why, path)
			return fs.SkipDir
		}
		return nil
	})
	o.before = now
}

// restarts writes everything again that the daemon writes for an agent.
func (h *household) restarts(name string) {
	h.t.Helper()
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/"+name+"/restart", nil); rec.Code != http.StatusOK {
		h.t.Fatalf("the restart of %s: %d %s", name, rec.Code, rec.Body)
	}
	h.container()
}

// The fields come from the tools' own description, so a new one is tried too.
func TestNoTextFromAToolBecomesAPath(t *testing.T) {
	h := newHousehold(t)
	a := filepath.Join(h.repos, "a")
	h.starts("lead", "shepherd", a)
	h.starts("worker", "worker", a)
	out := newOutside(h)

	resp, err := http.Post(h.tools, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var list struct {
		Result struct {
			Tools []struct {
				Name        string
				InputSchema struct {
					Properties map[string]struct{ Type string }
				}
			}
		}
	}
	if err := json.NewDecoder(resp.Body).Decode(&list); err != nil {
		t.Fatal(err)
	}
	n := 0
	// Values with which a call does something.
	works := func(tool, field, kind string) any {
		switch {
		case kind == "boolean":
			return false
		case kind != "string":
			return 5
		case field == "name" && strings.Contains("spawn spawn_worker create_team", tool):
			n++
			return "new-" + strings.Repeat("i", n)
		case field == "agent" && strings.Contains("spawn spawn_worker", tool):
			return "sovereign-shell"
		}
		if v, ok := map[string]string{"team": "crew", "from_team": "crew", "to_team": "crew", "cwd": a, "role": "worker", "topology": "mesh", "verdict": "coach", "kind": "stuck"}[field]; ok {
			return v
		}
		return "worker"
	}
	var tried []string
	for _, tool := range list.Result.Tools {
		name := strings.TrimPrefix(tool.Name, "agenity.")
		for field, is := range tool.InputSchema.Properties {
			if is.Type != "string" {
				continue
			}
			tried = append(tried, name+"."+field)
			accepted := false
			for _, path := range out.paths {
				args := map[string]any{}
				for other, is := range tool.InputSchema.Properties {
					args[other] = works(name, other, is.Type)
				}
				args[field] = path
				args[strings.ReplaceAll(field, "_", "")] = path // some fields are read under this name
				answer, no := h.call("lead", name, args)
				if strings.Contains(answer, secret) {
					t.Errorf("%s.%s gives a file from outside: %s", name, field, answer)
				}
				accepted = accepted || !no
			}
			if accepted {
				h.restarts("worker")
			}
			out.untouched(name + "." + field)
		}
	}
	for _, field := range []string{"spawn.role", "spawn.cwd", "assign.role", "join_team.role", "create_team.name", "read_canon.team", "graph_explain.node"} {
		if !slices.Contains(tried, field) {
			t.Errorf("%s was not tried; the fields are %q", field, tried)
		}
	}
	h.rt.Close() // everything is written
	out.untouched("at the end")
}

// The same for the names in the addresses and in the bodies of the API.
func TestNoTextFromTheAPIBecomesAPath(t *testing.T) {
	h := newHousehold(t)
	a := filepath.Join(h.repos, "a")
	h.starts("worker", "worker", a)
	h.write(filepath.Join(h.state, "catalog/good.yaml"), "apiVersion: chepherd.io/v1\nkind: TeamProfile\nname: good\ntopology: mesh\nmembers:\n  - name: member-1\n    agent: sovereign-shell\n    role: worker\n")
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	h.person.Vault = v
	out := newOutside(h)
	door := h.person.Handler()
	ask := func(method, address string, body map[string]any) *httptest.ResponseRecorder {
		t.Helper()
		b, _ := json.Marshal(body)
		rec := httptest.NewRecorder()
		door.ServeHTTP(rec, httptest.NewRequest(method, address, bytes.NewReader(b)))
		if strings.Contains(rec.Body.String(), secret) {
			t.Errorf("%s %s gives a file from outside: %.300s", method, address, rec.Body)
		}
		return rec
	}
	for _, place := range []string{"agents", "claude-accounts", "claude-logins", "git-providers", "grants", "inbox", "peers", "prompts", "reviews", "roles", "sessions", "skills", "tasks", "team-templates", "teams", "templates", "vault", "workspaces"} {
		for _, path := range out.paths {
			for _, more := range []string{"", "/apply", "/canon", "/fork", "/handoff", "/override", "/rename", "/restart", "/resurrect", "/visibility"} {
				for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
					ask(method, "/api/v1/"+place+"/"+url.PathEscape(path)+more, map[string]any{"name": "n", "body": "b", "primary_prompt": "p", "default_skills": []string{"a"}, "description": "d"})
				}
			}
		}
		out.untouched(place)
	}

	for _, path := range out.paths {
		for address, body := range map[string]map[string]any{
			"sessions":             {"name": path, "agent": "sovereign-shell", "cwd": a},
			"sessions?agent":       {"name": "p1", "agent": path, "cwd": a},
			"sessions?team":        {"name": "p2", "agent": "sovereign-shell", "team": path, "cwd": a},
			"sessions?role":        {"name": "p3", "agent": "sovereign-shell", "role": path, "cwd": a},
			"memberships":          {"agent": "worker", "team": "crew", "role": path},
			"templates/good/fork":  {"new_name": path},
			"templates/good/apply": {"team": path, "cwd": a},
			"claude-logins":        {"account": path},
		} {
			want := http.StatusBadRequest
			if address == "claude-logins" {
				want = http.StatusNotFound
			}
			if rec := ask(http.MethodPost, "/api/v1/"+address, body); rec.Code != want && address != "sessions?agent" {
				t.Errorf("%s with %.20q is not refused: %d %.200s", address, path, rec.Code, rec.Body)
				_ = os.Remove(h.started)
			}
			out.untouched(address)
		}
		for address, body := range map[string]map[string]any{
			"roles":          {"id": path, "name": path, "primary_prompt": "p", "icon": path, "category": path, "default_skills": []string{path}},
			"skills":         {"id": path, "name": path, "description": "d", "body": "b", "category": path, "slug": path},
			"team-templates": {"id": path, "name": path, "description": "d", "agents": []map[string]any{{"name": path, "role_id": path}}},
			"git-providers":  {"id": path, "kind": "github", "name": path, "repo_url": "https://example.org/" + path},
			"vault":          {"id": path, "kind": path, "label": path, "value": "v"},
			"inbox":          {"id": path, "kind": path, "body": path},
		} {
			ask(http.MethodPost, "/api/v1/"+address, body)
			out.untouched("body of " + address)
		}
	}
	h.restarts("worker")
	h.rt.Close()
	out.untouched("at the end")
}
