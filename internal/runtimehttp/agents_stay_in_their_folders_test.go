package runtimehttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/mcpserver"
	"github.com/agenity-org/agenity/internal/own"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/runtime"
)

// An agent reaches the daemon through its tools, also from inside a container.
// A person uses the HTTP API. These tests play both on one daemon that has a
// home like a person's, with the state folder in it, and look at what each
// container is given.

const secret = "the-sign-in-token"

type household struct {
	with               persistence.Store
	t                  *testing.T
	home, state, repos string
	started            string            // where the stand-in for podman leaves its arguments
	own                map[string]string // the credentials of the agents that call as themselves, see itsOwn
	card               string            // what came with the last answer of a tool: what the agent has to know about the person
	rt                 *runtime.Runtime
	person             *Server
	tools              string
}

func newHousehold(t *testing.T) *household { return newHouseholdWith(t, nil) }

// newHouseholdWith gives the daemon a database, as the program does.
func newHouseholdWith(t *testing.T, store persistence.Store) *household {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	h := &household{
		with: store,
		t:    t, home: home, state: filepath.Join(home, ".local/state/chepherd"), repos: filepath.Join(home, "repos"),
		started: filepath.Join(bin, "started"),
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "") // else what belongs into their home lies in the one of whoever runs the tests
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	h.write(filepath.Join(h.state, "auth.printed"), secret)
	h.write(filepath.Join(h.state, "vault.key"), secret)
	for _, dir := range []string{"repos/a/sub", "repos/b", "repos/never", ".local/state/chepherd/workspaces/clone", ".local/state/chepherd/workspaces/other"} {
		h.mkdir(filepath.Join(home, dir))
	}
	// Each agent only waits. Its credential lies under its name: another one may start at the same time.
	h.write(filepath.Join(bin, "podman"), "#!/bin/sh\ncase \"$*\" in *'auth login') ;; *)"+asClaude+";; esac\ncase \"$1\" in\nrun) for a; do [ \"$was\" != --name ] || own='"+h.started+".own.'${a#chepherd-agent-*-}; was=$a; done; printf %s \"$CHEPHERD_TOKEN\" > \"$own.part\"; mv \"$own.part\" \"$own\"; printf '%s\\0' \"$@\" > '"+h.started+".part'; mv '"+h.started+".part' '"+h.started+"'; exec sleep 60 ;;\n"+
		"inspect) printf 'running\\t\\n' ;;\nesac\n")
	if err := os.Chmod(filepath.Join(bin, "podman"), 0o700); err != nil {
		t.Fatal(err)
	}
	h.startDaemon()
	return h
}

func (h *household) startDaemon() {
	h.t.Helper()
	rt, err := runtime.NewWithStore(h.state, h.with)
	if err != nil {
		h.t.Fatal(err)
	}
	tools := mcpserver.New(rt)
	tools.SetAuthToken("person") // with it, a call counts for the agent that it names
	if err := tools.StartHTTP("127.0.0.1:0"); err != nil {
		h.t.Fatal(err)
	}
	if err := tools.AddHTTPListener("127.0.0.1:0"); err != nil {
		h.t.Fatal(err)
	}
	rt.KeepOwn(own.Open(h.state, own.Places(h.state, "", func(string) bool { return false })))
	h.rt, h.person, h.tools = rt, New(rt), "http://"+tools.ExtraListenerAddrs()[0]+"/mcp?token=person"
	h.t.Cleanup(func() {
		tools.Stop()
		for _, info := range rt.List() {
			_ = rt.Stop(info.Name)
		}
		rt.Close()
	})
}

func (h *household) mkdir(path string) {
	h.t.Helper()
	if err := os.MkdirAll(path, 0o700); err != nil {
		h.t.Fatal(err)
	}
}

func (h *household) write(path, body string) {
	h.t.Helper()
	h.mkdir(filepath.Dir(path))
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func (h *household) link(to, path string) {
	h.t.Helper()
	h.mkdir(filepath.Dir(path))
	if err := os.Symlink(to, path); err != nil {
		h.t.Fatal(err)
	}
}

func (h *household) read(path string) string {
	h.t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		h.t.Fatal(err)
	}
	return string(b)
}

// itsOwn lets an agent that was started call the tools with its own credential, as in the program. All
// others call with the token of the person, who may do more.
func (h *household) itsOwn(name string) {
	h.t.Helper()
	if h.own == nil {
		h.own = map[string]string{}
	}
	at := h.started + ".own." + name
	eventually(h.t, name+" starts", func() bool { _, err := os.Stat(at); return err == nil })
	h.own[name] = h.read(at)
	_ = os.Remove(at) // the next time it gets another one
}

// call uses a tool as an agent.
func (h *household) call(agent, tool string, args map[string]any) (answer string, refused bool) {
	h.t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "agenity." + tool, "arguments": args}})
	req, err := http.NewRequest(http.MethodPost, h.tools, bytes.NewReader(b))
	if err != nil {
		h.t.Fatal(err)
	}
	req.Header.Set("X-Chepherd-Agent", agent)
	if own := h.own[agent]; own != "" {
		req.Header.Set("Authorization", "Bearer "+own)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		h.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	var a struct {
		Result struct {
			Content []struct{ Text string }
			IsError bool
		}
	}
	if err != nil || json.Unmarshal(body, &a) != nil || len(a.Result.Content) == 0 {
		h.t.Fatalf("%s: not the answer of a tool (%v): %.300s", tool, err, body)
	}
	h.card = ""
	for _, more := range a.Result.Content[1:] {
		h.card += more.Text
	}
	return a.Result.Content[0].Text, a.Result.IsError
}

// ask uses the HTTP API as the person.
func (h *household) ask(handler http.HandlerFunc, method, path string, body any) *httptest.ResponseRecorder {
	h.t.Helper()
	b, _ := json.Marshal(body)
	rec, r := httptest.NewRecorder(), httptest.NewRequest(method, path, bytes.NewReader(b))
	if h.person.People != nil {
		r = r.WithContext(h.person.inNameOf(r.Context(), ""))
	}
	handler(rec, r)
	return rec
}

// starts lets the person start an agent and returns what its container is given.
func (h *household) starts(name, role, folder string) []string {
	h.t.Helper()
	rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": name, "agent": "sovereign-shell", "team": "crew", "role": role, "roles": []string{"finance-manager"}, "cwd": folder})
	if rec.Code != http.StatusCreated {
		h.t.Fatalf("the person cannot start %s in %s: %d %s", name, folder, rec.Code, rec.Body)
	}
	return h.container()
}

// container is the command line of the container that was started last.
func (h *household) container() []string {
	h.t.Helper()
	for limit := time.Now().Add(10 * time.Second); time.Now().Before(limit); time.Sleep(5 * time.Millisecond) {
		if b, err := os.ReadFile(h.started); err == nil {
			_ = os.Remove(h.started)
			return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
		}
	}
	h.t.Fatal("no container was started")
	return nil
}

// noContainer fails when one was started.
func (h *household) noContainer(why string) {
	h.t.Helper()
	time.Sleep(20 * time.Millisecond)
	if b, err := os.ReadFile(h.started); err == nil {
		_ = os.Remove(h.started)
		h.t.Errorf("%s: a container was started: %q", why, b)
	}
}

// behind is the file on the machine that a container sees at path, or "".
func behind(container []string, path string) string {
	at, from := "", ""
	for i, a := range container {
		if a != "-v" {
			continue
		}
		m := strings.Split(container[i+1], ":")
		if rel, err := filepath.Rel(m[1], path); err == nil && filepath.IsLocal(rel) && len(m[1]) > len(at) {
			at, from = m[1], filepath.Join(m[0], rel)
		}
	}
	return from
}

// mounts gives what a container shows of the machine: where the agent sees it, the
// place on the machine, and the rights.
func mounts(container []string) map[string][2]string {
	all := map[string][2]string{}
	for i, a := range container {
		if a == "-v" {
			m := strings.Split(container[i+1], ":")
			all[m[1]] = [2]string{m[0], strings.Join(m[2:], ":")}
		}
	}
	return all
}

// seesNoSecret looks for the files with the secret in a container.
func (h *household) seesNoSecret(why string, container []string) {
	h.t.Helper()
	var hidden []string
	_ = filepath.WalkDir(h.home, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() && h.read(path) == secret {
			hidden = append(hidden, path)
		}
		return nil
	})
	for i, a := range container {
		if a != "-v" {
			continue
		}
		m := strings.Split(container[i+1], ":")
		from, err := filepath.EvalSymlinks(m[0])
		if err != nil {
			continue // a volume of the engine
		}
		for _, path := range hidden {
			rel, err := filepath.Rel(from, path)
			if err != nil || !filepath.IsLocal(rel) {
				continue
			}
			if b, _ := os.ReadFile(behind(container, filepath.Join(m[1], rel))); string(b) == secret {
				h.t.Errorf("%s: the container sees %s", why, path)
			}
		}
	}
}

func TestAnAgentReachesNoFileThroughATeam(t *testing.T) {
	h := newHousehold(t)
	h.starts("worker", "worker", filepath.Join(h.repos, "a"))
	token := filepath.Join(h.state, "auth.printed")
	h.link(token, filepath.Join(h.state, "teams/a-linked-text/CLAUDE.md"))
	h.write(filepath.Join(h.home, "elsewhere/CLAUDE.md"), secret)
	h.link(filepath.Join(h.home, "elsewhere"), filepath.Join(h.state, "teams/a-linked-folder"))

	for _, key := range []string{"canonPath", "CanonPath", "CANONPATH", "canon_path"} {
		answer, refused := h.call("worker", "create_team", map[string]any{"name": "team-" + key, key: token})
		if !refused || !strings.Contains(answer, "a person") {
			t.Errorf("%s: a path from an agent is not refused with the reason: %s", key, answer)
		}
	}
	for _, team := range []string{"team-canonPath", "team-CanonPath", "team-CANONPATH", "team-canon_path", "a-linked-text", "a-linked-folder", "plain"} {
		h.call("worker", "create_team", map[string]any{"name": team})
		if text, _ := h.call("worker", "read_canon", map[string]any{"team": team}); strings.Contains(text, secret) {
			t.Errorf("read_canon of %s gives the agent the token", team)
		}
		if answer, refused := h.call("worker", "join_team", map[string]any{"agent": "worker", "team": team, "role": "worker"}); refused {
			t.Errorf("join_team %s: %s", team, answer)
		}
	}
	h.rt.Close() // all texts are written
	for _, file := range []string{token, filepath.Join(h.home, "elsewhere/CLAUDE.md")} {
		if got := h.read(file); got != secret {
			t.Errorf("%s was overwritten: %.60q", file, got)
		}
	}
	if text, _ := h.call("worker", "read_canon", map[string]any{"team": "plain"}); !strings.Contains(text, "`worker`") {
		t.Errorf("the text of a team made by an agent does not work: %s", text)
	}
}

// A person may keep the text of a team in a file of their own. Agents work in
// the folder where it lies, so a link that one of them puts there does not count.
func TestAPersonChoosesTheFileOfATeam(t *testing.T) {
	h := newHousehold(t)
	h.starts("worker", "worker", filepath.Join(h.repos, "a"))
	own := filepath.Join(h.repos, "a/docs/TEAM.md")
	if rec := h.ask(h.person.teamsHandler, http.MethodPost, "/api/v1/teams", map[string]any{"name": "own", "canonPath": own}); rec.Code != http.StatusCreated {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	canon := func(method string, body any) *httptest.ResponseRecorder {
		return h.ask(h.person.teamByName, method, "/api/v1/teams/own/canon", body)
	}
	works := func(when string) {
		t.Helper()
		text := "the charter " + when
		if rec := canon(http.MethodPut, map[string]any{"body": text}); rec.Code != http.StatusOK {
			t.Errorf("%s: PUT %d %s", when, rec.Code, rec.Body)
		}
		if got := h.read(own); got != text {
			t.Errorf("%s: the person's file holds %q", when, got)
		}
		if rec := canon(http.MethodGet, nil); !strings.Contains(rec.Body.String(), text) || !strings.Contains(rec.Body.String(), own) {
			t.Errorf("%s: GET %s", when, rec.Body)
		}
		if got, _ := h.call("worker", "read_canon", map[string]any{"team": "own"}); !strings.Contains(got, text) {
			t.Errorf("%s: read_canon %s", when, got)
		}
	}
	works("at first")
	if err := os.Remove(own); err != nil {
		t.Fatal(err)
	}
	h.link("AGENTS.md", own)
	h.write(filepath.Join(h.repos, "a/docs/AGENTS.md"), "")
	works("with a link in the same folder")

	token := filepath.Join(h.state, "auth.printed")
	leadsOut := func(what string) {
		t.Helper()
		if got, _ := h.call("worker", "read_canon", map[string]any{"team": "own"}); strings.Contains(got, secret) {
			t.Errorf("%s: read_canon follows it", what)
		}
		if rec := canon(http.MethodPut, map[string]any{"body": "x"}); rec.Code == http.StatusOK {
			t.Errorf("%s: PUT follows it", what)
		}
		if got := h.read(token); got != secret {
			t.Errorf("%s: the token was overwritten: %.60q", what, got)
			h.write(token, secret)
		}
	}
	_ = os.Remove(own)
	h.link(token, own)
	leadsOut("a link to the token")
	if err := os.RemoveAll(filepath.Dir(own)); err != nil {
		t.Fatal(err)
	}
	h.link(filepath.Join(h.home, "elsewhere"), filepath.Dir(own))
	h.link(token, filepath.Join(h.home, "elsewhere/TEAM.md"))
	leadsOut("a link in place of the folder")
	other := filepath.Join(h.home, "elsewhere/TEAM.md")
	if err := os.Remove(other); err != nil {
		t.Fatal(err)
	}
	h.write(other, secret)
	leadsOut("a link in place of the folder, to one with such a file")
	if got := h.read(other); got != secret {
		t.Errorf("the file in the other folder was overwritten: %.60q", got)
	}
}

func TestWhereAnAgentMayStartAnother(t *testing.T) {
	h := newHousehold(t)
	a, b, clone := filepath.Join(h.repos, "a"), filepath.Join(h.repos, "b"), filepath.Join(h.state, "workspaces/clone")
	h.write(filepath.Join(h.home, ".ssh/id"), secret)
	h.link(h.state, filepath.Join(a, "to-the-state"))
	h.link(h.home, filepath.Join(a, "to-the-home"))
	h.link(filepath.Join(h.repos, "never"), filepath.Join(a, "to-never"))
	h.link(h.state, filepath.Join(clone, "out"))
	h.mkdir(b + "/sub")
	h.starts("worker", "worker", a)
	h.starts("lead", "shepherd", a)
	h.starts("somebody", "worker", b)
	if err := h.rt.Stop("somebody"); err != nil {
		t.Fatal(err)
	}

	n := 0
	start := func(tool, folder string) (string, bool) {
		n++
		agent := map[string]string{"spawn": "worker", "spawn_worker": "lead"}[tool]
		return h.call(agent, tool, map[string]any{"name": fmt.Sprintf("peer-%d", n), "agent": "sovereign-shell", "cwd": folder})
	}
	refused := []string{
		h.state, h.state + "/", h.state + "//", h.state + "/.", h.state + "/workspaces/..", clone + "/../..", clone + "/out", clone + "/out/",
		h.home + "/repos/../.local/state/chepherd", a + "/to-the-state", a + "/to-the-state/", a + "/sub/../to-the-state", "to-the-state", "../../.local/state/chepherd",
		filepath.Join(h.state, "agents"), filepath.Join(h.state, "sessions"), filepath.Join(h.state, "workspaces"), filepath.Join(h.state, "workspaces") + "/",
		filepath.Dir(h.state), filepath.Join(h.home, ".local"), h.home, h.home + "/", "/", a + "/to-the-home", a + "/../..",
		h.repos, a + "/..", filepath.Join(h.repos, "never"), a + "/to-never", a + "/../never", filepath.Join(h.home, ".ssh"), a + "/to-the-home/.ssh", "/etc", filepath.Join(h.home, "not-there"), a + "/not-there",
	}
	allowed := map[string]string{ // the folder asked for, the one it works in
		"": a, a: a, a + "/": a, b + "/../a": a, a + "/sub": a + "/sub", "sub": a + "/sub", b: b, b + "/": b, b + "/sub": b + "/sub", clone: clone, clone + "/": clone,
	}
	check := func(when string) {
		t.Helper()
		for _, tool := range []string{"spawn", "spawn_worker"} {
			for _, folder := range refused {
				why := fmt.Sprintf("%s, %s in %q", when, tool, folder)
				answer, no := start(tool, folder)
				if !no {
					t.Errorf("%s: not refused: %s", why, answer)
					h.seesNoSecret(why, h.container())
					continue
				}
				if !strings.Contains(answer, strings.TrimRight(folder, "/")) || !strings.Contains(answer, "a person") {
					t.Errorf("%s: the refusal does not name the folder and the way out: %s", why, answer)
				}
				h.noContainer(why)
			}
			for folder, works := range allowed {
				why := fmt.Sprintf("%s, %s in %q", when, tool, folder)
				if answer, no := start(tool, folder); no {
					t.Errorf("%s: refused: %s", why, answer)
					continue
				}
				c := h.container()
				if i := slices.Index(c, "--workdir"); i < 0 || c[i+1] != works || behind(c, works) != works {
					t.Errorf("%s: it does not work in %s: %q", why, works, c)
				}
				// An agent in the folder above could put a link in its place.
				if whole, is := strings.CutSuffix(works, "/sub"); is && (mounts(c)[works][0] != "" || mounts(c)[whole][0] != whole) {
					t.Errorf("%s: a folder in the one of another agent is mounted by itself: %q", why, c)
				}
				h.seesNoSecret(why, c)
			}
		}
	}
	check("at first")
	there, _ := start("spawn", a+"/to-never")
	missing, _ := start("spawn", a+"/not-there")
	if strings.ReplaceAll(there, "to-never", "") != strings.ReplaceAll(missing, "not-there", "") {
		t.Errorf("the refusal tells whether there is something behind a link: %s and %s", there, missing)
	}
	for _, dir := range []string{h.state, h.home, filepath.Join(h.repos, "never")} {
		if _, err := os.Lstat(filepath.Join(dir, ".mcp.json")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("a refused start left something in %s", dir)
		}
	}

	// What a person permitted once stays permitted.
	for _, info := range h.rt.List() {
		_ = h.rt.Stop(info.Name)
	}
	h.startDaemon()
	h.starts("worker", "worker", a)
	h.starts("lead", "shepherd", a)
	check("after a restart of the daemon")
}

// An agent whose folder holds the folder of another one can put a link in its
// place. No later start of that other agent follows it.
func TestALinkPutThereLaterMovesNobody(t *testing.T) {
	h := newHousehold(t)
	a, never := filepath.Join(h.repos, "a"), filepath.Join(h.repos, "never")
	h.write(filepath.Join(never, "private"), secret)
	h.starts("wide", "worker", h.repos)
	h.starts("narrow", "worker", a)
	h.starts("other", "worker", filepath.Join(h.repos, "b"))
	if answer, no := h.call("narrow", "spawn", map[string]any{"name": "peer", "agent": "sovereign-shell", "cwd": a + "/sub"}); no {
		t.Fatal(answer)
	}
	h.container()
	if err := os.Rename(a, a+"-moved"); err != nil {
		t.Fatal(err)
	}
	h.link(never, a)
	h.mkdir(filepath.Join(never, "sub"))

	for _, folder := range []string{"", a, a + "/sub"} {
		if answer, no := h.call("narrow", "spawn", map[string]any{"name": "next" + filepath.Base(folder), "agent": "sovereign-shell", "cwd": folder}); !no {
			t.Errorf("a start in %q is not refused: %s", folder, answer)
			h.seesNoSecret(folder, h.container())
		}
	}
	for _, name := range []string{"narrow", "peer"} {
		if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/"+name+"/restart", nil); rec.Code == http.StatusOK {
			t.Errorf("%s is restarted in the other folder", name)
			h.seesNoSecret(name, h.container())
		}
		if _, info := h.rt.Get(name); info == nil {
			t.Errorf("%s is gone after the refused restart", name)
		}
	}
	stay := func(what string, names ...string) {
		t.Helper()
		h.noContainer(what)
		for _, name := range names {
			if sess, _ := h.rt.Get(name); sess == nil {
				t.Errorf("%s: %s was stopped", what, name)
			}
		}
	}
	_, info := h.rt.Get("other")
	talks := *info
	talks.ClaudeUUID = "the-talk"
	h.rt.UpsertSessionInfoForTest(&talks)
	h.write(filepath.Join(h.state, "agents/other/home/.claude/projects", "-"+strings.ReplaceAll(a, "/", "-"), "the-talk.jsonl"), "{}")
	if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/other/handoff", map[string]any{"target": "narrow"}); rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), "replaced by a link") {
		t.Errorf("a handoff into the other folder: %d %s", rec.Code, rec.Body)
	}
	stay("handoff", "other", "narrow")
	sess, _ := h.rt.Get("narrow")
	go func() { // it tries again until the shepherd is gone
		_, _, _ = h.rt.ReplaceShepherd("narrow", sess)
	}()
	waits := func(e runtime.Event) bool { return e.Kind == "shepherd_respawn_failed" }
	for limit := time.Now().Add(4 * time.Second); !slices.ContainsFunc(h.rt.Events(0), waits); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(limit) {
			t.Error("a shepherd is replaced in the other folder")
			break
		}
	}
	stay("replacement of a shepherd", "narrow")

	// Once the folder is back, everything goes on.
	_ = os.Remove(a)
	if err := os.Rename(a+"-moved", a); err != nil {
		t.Fatal(err)
	}
	for name, works := range map[string]string{"narrow": a, "peer": a + "/sub"} {
		if rec := h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/"+name+"/restart", nil); rec.Code != http.StatusOK {
			t.Fatalf("the restart of %s: %d %s", name, rec.Code, rec.Body)
		}
		if c := h.container(); behind(c, works) != works {
			t.Errorf("%s does not work in %s any more: %q", name, works, c)
		}
	}
}

func TestNamesThatWouldBePathsAreRefused(t *testing.T) {
	h := newHousehold(t)
	a := filepath.Join(h.repos, "a")
	h.starts("worker", "worker", a)
	h.starts("lead", "shepherd", a)
	h.write(filepath.Join(h.state, "catalog/bad.yaml"), "apiVersion: chepherd.io/v1\nkind: TeamProfile\nname: bad\ntopology: mesh\nmembers:\n  - name: ../../../out-member\n    agent: sovereign-shell\n    role: worker\n")
	h.write(filepath.Join(h.state, "catalog/bad-role.yaml"), "apiVersion: chepherd.io/v1\nkind: TeamProfile\nname: bad-role\ntopology: mesh\nmembers:\n  - name: member-1\n    agent: sovereign-shell\n    role: worker\n  - name: member-2\n    agent: sovereign-shell\n    role: x/../../y\n")
	h.write(filepath.Join(h.state, "catalog/good.yaml"), "apiVersion: chepherd.io/v1\nkind: TeamProfile\nname: good\ntopology: mesh\nmembers:\n  - name: member-1\n    agent: sovereign-shell\n    role: worker\n")
	tree := func() string {
		var all []string
		_ = filepath.WalkDir(h.home, func(path string, d fs.DirEntry, err error) error {
			if err == nil && !strings.HasPrefix(path, filepath.Join(h.state, "teams")+"/") {
				all = append(all, path)
			}
			return nil
		})
		return strings.Join(all, "\n")
	}
	before := tree()

	for _, bad := range []string{"../../../out", "a/b", `a\b`, "..", "x..y", ".hidden", "-v", "a\nb", "a\x1bb", strings.Repeat("n", 300)} {
		for tool, args := range map[string]map[string]any{
			"spawn":        {"name": bad, "agent": "sovereign-shell", "cwd": a},
			"spawn/team":   {"name": "peer", "agent": "sovereign-shell", "team": bad, "cwd": a},
			"spawn_worker": {"name": bad, "agent": "sovereign-shell", "cwd": a},
			"create_team":  {"name": bad},
			"join_team":    {"agent": "worker", "team": bad, "role": "worker"},
			"assign":       {"name": "worker", "team": bad, "role": "worker"},
			"spawn/role":   {"name": "peer", "agent": "sovereign-shell", "role": bad, "cwd": a},
			"join_team/2":  {"agent": "worker", "team": "crew", "role": bad},
			"assign/role":  {"name": "worker", "team": "crew", "role": bad},
		} {
			name, _, _ := strings.Cut(tool, "/")
			who := map[bool]string{true: "lead", false: "worker"}[name == "spawn_worker"]
			if answer, no := h.call(who, name, args); !no || !strings.Contains(answer, "name") {
				t.Errorf("%s with the name %.20q is not refused with the reason: %.200s", tool, bad, answer)
			}
			h.noContainer(tool)
		}
		for what, rec := range map[string]*httptest.ResponseRecorder{
			"start":          h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": bad, "agent": "sovereign-shell", "cwd": a}),
			"start in team":  h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": "peer", "agent": "sovereign-shell", "team": bad, "cwd": a}),
			"start in role":  h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": "peer", "agent": "sovereign-shell", "role": bad, "cwd": a}),
			"role in a team": h.ask(h.person.membershipsHandler, http.MethodPost, "/api/v1/memberships", map[string]any{"agent": "worker", "team": "crew", "role": bad}),
			"team":           h.ask(h.person.teamsHandler, http.MethodPost, "/api/v1/teams", map[string]any{"name": bad}),
			"membership":     h.ask(h.person.membershipsHandler, http.MethodPost, "/api/v1/memberships", map[string]any{"agent": "worker", "team": bad, "role": "worker"}),
			"rename":         h.ask(h.person.sessionByName, http.MethodPost, "/api/v1/sessions/worker/rename", map[string]any{"new_name": bad}),
			"rename of team": h.ask(h.person.teamByName, http.MethodPatch, "/api/v1/teams/crew", map[string]any{"new_name": bad}),
			"template":       h.ask(h.person.templateApply, http.MethodPost, "/api/v1/templates/good/apply", map[string]any{"team": bad, "cwd": a}),
		} {
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "name") {
				t.Errorf("%s with the name %.20q: %d %.200s", what, bad, rec.Code, rec.Body)
			}
			h.noContainer(what)
		}
	}
	if rec := h.ask(h.person.templateApply, http.MethodPost, "/api/v1/templates/bad/apply", map[string]any{"team": "from-template", "cwd": a}); !strings.Contains(rec.Body.String(), "out-member") || !strings.Contains(rec.Body.String(), "Err") {
		t.Errorf("a template with such a member: %d %s", rec.Code, rec.Body)
	}
	h.noContainer("a template")
	if rec := h.ask(h.person.templateApply, http.MethodPost, "/api/v1/templates/bad-role/apply", map[string]any{"team": "from-template", "cwd": a}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "role") {
		t.Errorf("a template with a role that is a path: %d %s", rec.Code, rec.Body)
	}
	h.noContainer("a template with such a role")
	if after := tree(); after != before {
		t.Errorf("a refused name left files:\n%s\nbefore:\n%s", after, before)
	}

	for _, role := range []string{"", "worker", "shepherd", "orchestrator", "reviewer", "reviewer-discipline", "reviewer-architect", "reviewer-economics", "tester", "architect", "qa", "scrum-master"} {
		if answer, no := h.call("worker", "join_team", map[string]any{"agent": "worker", "team": "crew", "role": role}); no {
			t.Errorf("the role %q is refused: %s", role, answer)
		}
	}
	for _, good := range []string{"iogrid-1", "Scrum Team", "solo-(supervised)", "v0.9_x", "ekip-çalışma", "团队", "🐑", "a:b", "@x", "#1"} {
		if answer, no := h.call("worker", "create_team", map[string]any{"name": good}); no {
			t.Errorf("the name %q is refused: %s", good, answer)
		}
		if answer, no := h.call("worker", "assign", map[string]any{"name": "worker", "team": "crew", "role": good}); no {
			t.Errorf("the role %q is refused: %s", good, answer)
		}
	}
}

// A team that was saved under a name that is refused today does not disappear.
func TestASavedTeamWithAnOldNameComesBack(t *testing.T) {
	h := newHousehold(t)
	a := filepath.Join(h.repos, "a")
	h.write(filepath.Join(h.state, "teams/-crew/apply.json"), fmt.Sprintf(`{"template":"one","team":"-crew","cwd":%q,"topology":"mesh","members":[
		{"name":"web/api","agent":"sovereign-shell","role":"worker"},{"name":"web-api","agent":"sovereign-shell","role":"ui/ux"},{"name":"../../../out","agent":"sovereign-shell","role":"worker"}]}`, a))
	rec := h.ask(h.person.teamByName, http.MethodPost, "/api/v1/teams/-crew/resurrect", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var names []string
	for _, info := range h.rt.List() {
		names = append(names, info.Team+": "+info.Name)
	}
	slices.Sort(names)
	if got := strings.Join(names, ", "); got != "crew: out, crew: web-api, crew: web-api-2" {
		t.Errorf("came back: %s\n%s", got, rec.Body)
	}
	if got := h.ask(h.person.membershipsHandler, http.MethodGet, "/api/v1/memberships?agent=web-api", nil).Body.String(); !strings.Contains(got, `"ui-ux"`) {
		t.Errorf("the one with a role that is refused now is in no team: %s", got)
	}
	if _, err := os.Stat(filepath.Join(h.home, "out")); err == nil {
		t.Error("the old name was used as a path")
	}
	saved := h.ask(h.person.savedTeamsHandler, http.MethodGet, "/api/v1/teams/saved", nil).Body.String()
	if !strings.Contains(saved, `"live":true`) || strings.Contains(saved, `"name":"-crew"`) {
		t.Errorf("the saved teams: %s", saved)
	}
}

// An agent that a person started in the home has all of it but the state folder.
// Another one that it starts there gets the same.
func TestAnAgentInTheHomeStartsOthersThere(t *testing.T) {
	h := newHousehold(t)
	h.starts("lead", "shepherd", h.home)
	h.starts("cloned", "worker", filepath.Join(h.state, "workspaces/clone"))
	n := 0
	start := func(who, tool, folder string) (string, bool) {
		n++
		return h.call(who, tool, map[string]any{"name": fmt.Sprintf("peer-%d", n), "agent": "sovereign-shell", "cwd": folder})
	}
	for _, tool := range []string{"spawn", "spawn_worker"} {
		for folder, works := range map[string]string{
			"": h.home, ".": h.home, h.home: h.home, h.home + "/": h.home, "repos/b": filepath.Join(h.repos, "b"), ".local": filepath.Join(h.home, ".local"),
		} {
			why := fmt.Sprintf("%s in %q", tool, folder)
			if answer, no := start("lead", tool, folder); no {
				t.Errorf("%s: refused: %s", why, answer)
				continue
			}
			c := h.container()
			h.seesNoSecret(why, c)
			m := mounts(c)
			if i := slices.Index(c, "--workdir"); i < 0 || c[i+1] != works || m[h.home] != [2]string{h.home, "rw"} {
				t.Errorf("%s: it does not work in %s: %q", why, works, c)
			}
			if m[h.state][1] != "ro" || inside(m[h.state][0], h.state+"/agents") != nil {
				t.Errorf("%s: what covers the state folder can be written: %q", why, m[h.state])
			}
			// Else the agent moves the folder away from under the cover.
			for _, dir := range []string{filepath.Join(h.home, ".local"), filepath.Join(h.home, ".local/state")} {
				if m[dir] != [2]string{dir, "rw"} {
					t.Errorf("%s: %s is no mount of its own: %q", why, dir, m[dir])
				}
			}
		}
		for _, folder := range []string{h.state, ".local/state/chepherd", h.state + "/agents", h.state + "/workspaces", "repos/../.local/state/chepherd/sessions"} {
			if answer, no := start("lead", tool, folder); !no {
				t.Errorf("%s in %s is not refused: %s", tool, folder, answer)
			}
			h.noContainer(folder)
		}
	}
	// The person let one agent have the home. That is no leave for all others.
	for _, folder := range []string{h.home, h.repos, filepath.Join(h.repos, "b")} {
		if answer, no := start("cloned", "spawn", folder); !no {
			t.Errorf("an agent in a clone starts one in %s: %s", folder, answer)
		}
		h.noContainer(folder)
	}
}

// An agent that works in the wide folder can put a link in the place of the narrow
// one at any moment. So nobody else gets the narrow one by itself.
func TestOfTwoAllowedFoldersTheWideOneIsMounted(t *testing.T) {
	h := newHousehold(t)
	b := filepath.Join(h.repos, "b")
	h.starts("lead", "worker", filepath.Join(h.state, "workspaces/clone"))
	h.starts("once", "worker", b)
	if err := h.rt.AllowFolder(h.repos); err != nil {
		t.Fatal(err)
	}
	if answer, no := h.call("lead", "spawn", map[string]any{"name": "peer", "agent": "sovereign-shell", "cwd": b}); no {
		t.Fatal(answer)
	}
	c := h.container()
	if m, i := mounts(c), slices.Index(c, "--workdir"); m[h.repos] != [2]string{h.repos, "rw"} || m[b][0] != "" || c[i+1] != b {
		t.Errorf("it does not get the whole folder and begin in the one that was asked for: %q", c)
	}
}

func inside(path, dir string) error {
	if rel, err := filepath.Rel(dir, path); err != nil || !filepath.IsLocal(rel) {
		return fmt.Errorf("%s does not lie in %s", path, dir)
	}
	return nil
}

func TestAPersonStartsNobodyInTheStateFolder(t *testing.T) {
	h := newHousehold(t)
	h.link(h.state, filepath.Join(h.repos, "a/to-the-state"))
	for _, folder := range []string{h.state, h.state + "/agents", filepath.Join(h.repos, "a/to-the-state"), filepath.Join(h.repos, "not-there")} {
		if rec := h.ask(h.person.sessionsRoot, http.MethodPost, "/api/v1/sessions", map[string]any{"name": "x", "agent": "sovereign-shell", "cwd": folder}); rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), folder) {
			t.Errorf("a start in %s: %d %s", folder, rec.Code, rec.Body)
		}
		h.noContainer(folder)
	}
}

// Podman gives a clone to the user in the container, and nothing else. Where a
// clone lies decides that, not how the path is written.
func TestAClonesFilesBelongToTheAgent(t *testing.T) {
	h := newHousehold(t)
	disk, alike := filepath.Join(h.home, "disk"), filepath.Join(h.home, "old/state/chepherd/workspaces/x")
	h.mkdir(alike)
	rights := func(name, folder string) string {
		t.Helper()
		return mounts(h.starts(name, "worker", folder))[folder][1]
	}
	clone := filepath.Join(h.state, "workspaces/clone")
	if got := rights("one", clone); got != "rw,U" {
		t.Errorf("a clone is mounted with %q", got)
	}
	if got := rights("two", alike); got != "rw" {
		t.Errorf("a folder with such a path is mounted with %q", got)
	}
	if got := rights("three", filepath.Join(h.repos, "a")); got != "rw" {
		t.Errorf("a person's folder is mounted with %q", got)
	}
	for _, info := range h.rt.List() {
		_ = h.rt.Stop(info.Name)
	}
	if err := os.Rename(h.state, disk); err != nil {
		t.Fatal(err)
	}
	h.link(disk, h.state)
	h.startDaemon()
	if got := rights("four", clone); got != "rw,U" {
		t.Errorf("with a state folder that is a link, a clone is mounted with %q", got)
	}
	if answer, no := h.call("four", "spawn", map[string]any{"name": "five", "agent": "sovereign-shell"}); no {
		t.Fatal(answer)
	}
	if got := mounts(h.container())[filepath.Join(disk, "workspaces/clone")][1]; got != "rw,U" {
		t.Errorf("the same for one that an agent started: %q", got)
	}
}

// The daemon can hold more than one path to a clone, and the one of an agent that
// another agent started has no link in it. Both can fetch and push.
func TestAnAgentStartedInACloneGetsItsLogin(t *testing.T) {
	h := newHousehold(t)
	disk := filepath.Join(h.home, "disk")
	if err := os.Rename(h.state, disk); err != nil {
		t.Fatal(err)
	}
	h.link(disk, h.state)
	h.write(filepath.Join(disk, "workspaces/cloned/.git/config"), "[remote \"origin\"]\n\turl = https://git.example.org/o/r.git\n")
	h.startDaemon()
	if err := runtime.SaveGitProviders(h.state, []*runtime.GitProvider{{ID: "p", Kind: "gitea", RepoURL: "https://git.example.org", Token: "made-up"}}); err != nil {
		t.Fatal(err)
	}
	logins := func(container []string) (n int) {
		for _, a := range container {
			if strings.HasPrefix(a, "AGENITY_GIT_") {
				n++
			}
		}
		return n
	}
	if n := logins(h.starts("first", "worker", filepath.Join(h.state, "workspaces/cloned"))); n != 1 {
		t.Errorf("the agent of a person has %d logins, want 1", n)
	}
	if answer, no := h.call("first", "spawn", map[string]any{"name": "next", "agent": "sovereign-shell"}); no {
		t.Fatal(answer)
	}
	if n := logins(h.container()); n != 1 {
		t.Errorf("the agent of an agent has %d logins, want 1", n)
	}
}

// The window in which a person signs in to Claude is no agent. Of the state folder its container
// has the folder with the sign-in of the account, a home that nobody else has, and the name of
// its user as every container has it.
func TestTheWindowOfASignInHasOneFolder(t *testing.T) {
	h := newHousehold(t)
	h.t.Cleanup(h.rt.EndClaudeLogins)
	login := answered(t, h.person, http.MethodPost, "/api/v1/claude-logins", "{}")
	container := h.container()
	accounts := filepath.Join(h.state, "claude-accounts")
	want := map[string][2]string{
		"/run/claude-login": {filepath.Join(accounts, login["account"].(string), ".claude"), "rw,U"},
	}
	if os.Getuid() != 1000 { // the image has a name for 1000 itself
		want["/etc/passwd"] = [2]string{filepath.Join(h.state, "agents-passwd"), "ro"}
	}
	got := mounts(container)
	maps.DeleteFunc(got, func(_ string, m [2]string) bool { return m == [2]string{os.Args[0], "ro"} }) // the program itself
	home := got["/home/agent"]
	delete(got, "/home/agent")
	if !strings.HasPrefix(home[0], filepath.Join(accounts, ".run-")) || home[1] != "rw,U" {
		t.Errorf("its home is %q", home)
	}
	if !maps.Equal(got, want) {
		t.Errorf("it has %q, want %q", got, want)
	}
	if got := container[len(container)-2:]; !slices.Equal(got, []string{"auth", "login"}) {
		t.Errorf("it runs %q", got)
	}
	h.seesNoSecret("the window of a sign-in", container)
}

// A name that is refused is refused before anything is made for it: no clone, no
// team, and no password goes to a git server.
func TestARefusedNameMakesNoClone(t *testing.T) {
	h := newHousehold(t)
	asked := make(chan string, 99)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.Path
		http.NotFound(w, r)
	}))
	t.Cleanup(server.Close)
	if err := runtime.SaveGitProviders(h.state, []*runtime.GitProvider{{ID: "p", Kind: "gitea", RepoURL: server.URL}}); err != nil {
		t.Fatal(err)
	}
	for template, role := range map[string]string{"good": "worker", "bad": "../../up"} {
		h.write(filepath.Join(h.state, "catalog", template+".yaml"),
			"apiVersion: chepherd/v1\nkind: TeamProfile\nname: "+template+"\ntopology: hub\nmembers:\n  - name: one\n    agent: sovereign-shell\n    role: "+role+"\n")
	}
	clones := func() (n int) { all, _ := os.ReadDir(filepath.Join(h.state, "workspaces")); return len(all) }
	before := clones()
	for what, tc := range map[string]struct {
		handler http.HandlerFunc
		path    string
		body    map[string]any
	}{
		"the name of an agent":   {h.person.sessionsRoot, "/api/v1/sessions", map[string]any{"name": "../up", "agent": "sovereign-shell"}},
		"its team":               {h.person.sessionsRoot, "/api/v1/sessions", map[string]any{"name": "a", "agent": "sovereign-shell", "team": "../up"}},
		"its role":               {h.person.sessionsRoot, "/api/v1/sessions", map[string]any{"name": "a", "agent": "sovereign-shell", "role": "../up"}},
		"the name of a new team": {h.person.templateApply, "/api/v1/templates/good/apply", map[string]any{"team": "../up"}},
		"a role in a template":   {h.person.templateApply, "/api/v1/templates/bad/apply", map[string]any{"team": "crew"}},
	} {
		tc.body["provider_id"], tc.body["clone_url"] = "p", server.URL+"/o/r.git"
		if rec := h.ask(tc.handler, http.MethodPost, tc.path, tc.body); rec.Code != http.StatusBadRequest || strings.Contains(rec.Body.String(), "git clone") {
			t.Errorf("%s: %d %s", what, rec.Code, rec.Body)
		}
		if len(asked) > 0 {
			t.Errorf("%s: the git server was asked for %s", what, <-asked)
		}
	}
	if n := clones(); n != before {
		t.Errorf("%d folders of clones, before it were %d", n, before)
	}
}
