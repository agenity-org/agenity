package runtime

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/fit"
	"github.com/agenity-org/agenity/internal/ptyhost/agentcatalog"
	"github.com/agenity-org/agenity/internal/register"
)

// An agent in a container writes in its home and in its folder, and the daemon
// reads and writes files there. So a link that the agent put there may lead to
// any file of the person's.

// withContainers is a daemon whose agents run in containers that only wait.
func withContainers(t *testing.T) *Runtime {
	t.Helper()
	bin := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1") // look for no podman
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	write(t, filepath.Join(bin, "podman"), "#!/bin/sh\ncase \"$1\" in\nrun) exec sleep 60 ;;\ninspect) printf 'running\\t\\n' ;;\nesac\n")
	if err := os.Chmod(filepath.Join(bin, "podman"), 0o755); err != nil {
		t.Fatal(err)
	}
	r, err := New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	r.containerRuntime = &PodmanRuntime{}
	r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}
	return r
}

func link(t *testing.T, to, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, path); err != nil {
		t.Fatal(err)
	}
}

// files are the files below dir with what is in them.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if rel, _ := filepath.Rel(dir, path); !d.IsDir() {
			all[rel] = mustRead(t, path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// leftOut are the texts of the events that name a file the agent does not get.
func leftOut(r *Runtime, agent string) string {
	var all []string
	for _, e := range r.Events(0) {
		if e.Kind == "file_left_out" && e.Meta["name"] == agent {
			all = append(all, e.Body)
		}
	}
	return strings.Join(all, "\n")
}

// For every program: each file that the daemon writes into the home of an agent,
// with a link at each place on the way to it.
func TestNothingIsWrittenThroughALinkInAnAgentsHome(t *testing.T) {
	r := withContainers(t)
	give := func(slug, name string) (home string) {
		home, err := r.containerRuntime.AgentHomeDir(name, r.stateDir)
		if err != nil {
			t.Fatal(err)
		}
		spec := SpawnSpec{Name: name, AgentSlug: slug, Team: "crew", Role: RoleWorker}
		if slug == register.Codex {
			spec.claudeHome = home // see settleCodex
		}
		r.writeBriefing(withSkills(r, spec), home, nil)
		r.writeFlavorMCPConfig(spec, home)
		return home
	}
	for _, slug := range agentcatalog.AllSlugs() {
		t.Run(slug, func(t *testing.T) {
			usual := files(t, give(slug, "usual-"+slug))
			if len(usual) == 0 {
				t.Fatal("the agent gets no file at all")
			}
			tried := map[string]bool{}
			for file := range usual {
				for place := file; place != "."; place = filepath.Dir(place) {
					if tried[place] {
						continue
					}
					tried[place] = true
					for _, relative := range []bool{false, true} {
						name := strings.NewReplacer("/", "-", ".", "-").Replace("x" + slug + place)
						if relative {
							name += "-relative"
						}
						outside := t.TempDir()
						write(t, filepath.Join(outside, "own"), ownText)
						to := outside
						if place == file {
							to = filepath.Join(outside, "own")
						}
						at := filepath.Join(r.stateDir, "agents", name, "home", place)
						if relative {
							to, _ = filepath.Rel(filepath.Dir(at), to)
						}
						link(t, to, at)
						home := give(slug, name)
						if got := files(t, outside); len(got) != 1 || got["own"] != ownText {
							t.Errorf("a link at %s: files outside the home were written: %.60q", place, got)
						}
						if !strings.Contains(leftOut(r, name), file) {
							t.Errorf("a link at %s: no event says that %s was left out", place, file)
						}
						for other := range usual {
							if !inHere(other, place) && !isThere(filepath.Join(home, other)) {
								t.Errorf("a link at %s: the agent does not get %s", place, other)
							}
						}
					}
				}
			}
		})
	}
}

func inHere(path, dir string) bool { return path == dir || strings.HasPrefix(path, dir+"/") }

func isThere(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// An agent may keep its settings elsewhere in its home.
func TestALinkInsideAnAgentsHomeGoesOnWorking(t *testing.T) {
	for how, to := range map[string]string{
		"relative":                    "../kept",
		"absolute, as the agent sees": "/home/agent/kept",
		"absolute, on the machine":    "",
	} {
		t.Run(how, func(t *testing.T) {
			r := withContainers(t)
			home := filepath.Join(r.stateDir, "agents/a/home")
			if to == "" {
				to = filepath.Join(home, "kept")
			}
			write(t, filepath.Join(home, "kept/CLAUDE.md"), "old")
			write(t, filepath.Join(home, "kept/skills/own/SKILL.md"), "its own")
			link(t, filepath.Join(to, "skills"), filepath.Join(home, ".claude/skills"))
			link(t, filepath.Join(to, "CLAUDE.md"), filepath.Join(home, ".claude/CLAUDE.md"))
			r.writeBriefing(withSkills(r, SpawnSpec{Name: "a", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker}), home, nil)
			if got := mustRead(t, filepath.Join(home, "kept/CLAUDE.md")); !strings.Contains(got, "worker briefing") {
				t.Errorf("the briefing is not where the link leads: %.60q", got)
			}
			if !isThere(filepath.Join(home, "kept/skills/tdd/SKILL.md")) || !isThere(filepath.Join(home, "kept/skills/own/SKILL.md")) {
				t.Error("the skills are not where the link leads")
			}
			if is, err := os.Lstat(filepath.Join(home, ".claude/CLAUDE.md")); err != nil || is.Mode()&fs.ModeSymlink == 0 {
				t.Errorf("the link is gone: %v", err)
			}
			if got := leftOut(r, "a"); got != "" {
				t.Errorf("a file was left out: %s", got)
			}
		})
	}
}

// Without containers the home is the person's. A link in it leads where the person
// wants, also out of it. A file that is a link itself is replaced, and the link
// is kept beside it.
func TestAPersonsLinksGoOnWorkingWithoutContainers(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	dotfiles := t.TempDir()
	folders := map[string]string{"gemini-cli": ".gemini", "qwen-code": ".qwen", "copilot": ".copilot"}
	for _, dir := range folders {
		if err := os.Mkdir(filepath.Join(dotfiles, dir), 0o700); err != nil {
			t.Fatal(err)
		}
		link(t, filepath.Join(dotfiles, dir), filepath.Join(home, dir))
	}
	settings := filepath.Join(home, ".config/opencode/opencode.json")
	write(t, filepath.Join(dotfiles, "opencode.json"), `{"theme":"mine"}`)
	link(t, filepath.Join(dotfiles, "opencode.json"), settings)
	if _, _, err := r.Spawn(SpawnSpec{Name: "a", AgentSlug: "sovereign-shell", Cwd: home, ByPerson: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Stop("a") })
	for _, slug := range agentcatalog.AllSlugs() {
		spec := SpawnSpec{Name: "b", AgentSlug: slug, Team: "crew", Role: RoleWorker}
		if slug == register.Codex {
			spec.claudeHome = t.TempDir() // see settleCodex
		}
		r.writeBriefing(withSkills(r, spec), home, nil)
		r.writeFlavorMCPConfig(spec, home)
	}
	for slug, dir := range folders {
		if got := files(t, filepath.Join(dotfiles, dir)); len(got) < 2 {
			t.Errorf("%s: %d files were written where the person's link leads: %.300q", slug, len(got), got)
		}
	}
	if got := mustRead(t, settings); !strings.Contains(got, `"mine"`) || !strings.Contains(got, `"mcp"`) {
		t.Errorf("the settings were not added to the person's: %.300q", got)
	}
	if got := mustRead(t, filepath.Join(dotfiles, "opencode.json")); got != `{"theme":"mine"}` {
		t.Errorf("the person's file was changed: %.300q", got)
	}
	if out := leftOut(r, "a") + leftOut(r, "b"); out != "" {
		t.Errorf("a file was left out: %s", out)
	}
}

// A handoff copies a conversation from one home to the other.
func TestAHandoffFollowsNoLinkOutOfAHome(t *testing.T) {
	for _, where := range []string{"the conversation", "its folder", "the place for the copy", "the folder for the copy", "nowhere"} {
		t.Run(where, func(t *testing.T) {
			r, folder, outside := withContainers(t), t.TempDir(), t.TempDir()
			info := map[string]*SessionInfo{}
			for _, name := range []string{"from", "to"} {
				i, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Team: "crew", Role: RoleWorker, Cwd: folder})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = r.Stop(name) })
				r.mu.Lock()
				r.info[i.ID].ClaudeUUID = "talk-from"
				r.mu.Unlock()
				info[name] = i
			}
			original, copied := conversation(info["from"], "from"), conversation(info["to"], "from")
			file := filepath.Join(outside, "talk-from.jsonl")
			write(t, file, ownText)
			talk := "{}\n"
			switch where {
			case "the conversation":
				link(t, file, original)
			case "its folder":
				link(t, outside, filepath.Dir(original))
			case "the place for the copy":
				write(t, original, talk)
				link(t, file, copied)
			case "the folder for the copy":
				write(t, original, talk)
				link(t, outside, filepath.Dir(copied))
			default:
				write(t, original, talk)
			}
			now, err := r.Handoff(Doer{}, "from", "to")
			if got := mustRead(t, file); got != ownText {
				t.Errorf("the file outside was overwritten: %q", got)
			}
			if where == "nowhere" {
				if err != nil || mustRead(t, copied) != talk || now.Name != "to" {
					t.Errorf("a handoff without any link: %v", err)
				}
				return
			}
			if err == nil {
				t.Error("the handoff was done")
			}
			if b, _ := os.ReadFile(copied); string(b) == ownText && where != "the place for the copy" && where != "the folder for the copy" {
				t.Error("the other agent has the file from outside in its home")
			}
			for name, i := range info {
				if _, is := r.Get(name); is == nil || is.ID != i.ID || is.Exited {
					t.Errorf("%s was stopped for a handoff that was not done", name)
				}
			}
		})
	}
}

// Since a handoff copies twice, the agents can put a link there in between: what
// podman does here at a stop is done by the agent that is being stopped.
func TestAHandoffFollowsNoLinkThatComesMeanwhile(t *testing.T) {
	for _, where := range []string{"the conversation", "the place for the copy", "the folder for the copy"} {
		t.Run(where, func(t *testing.T) {
			r, folder, outside := withContainers(t), t.TempDir(), t.TempDir()
			info := map[string]*SessionInfo{}
			for _, name := range []string{"from", "to"} {
				i, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Team: "crew", Role: RoleWorker, Cwd: folder})
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = r.Stop(name) })
				r.mu.Lock()
				r.info[i.ID].ClaudeUUID = "talk-from"
				r.mu.Unlock()
				info[name] = i
			}
			original, copied := conversation(info["from"], "from"), conversation(info["to"], "from")
			file, talk := filepath.Join(outside, "talk-from.jsonl"), "{}\n"
			write(t, file, ownText)
			write(t, original, talk)
			does := map[string]string{
				"the conversation":        "rm -f '" + original + "'; ln -s '" + file + "' '" + original + "'",
				"the place for the copy":  "rm -f '" + copied + "'; ln -s '" + file + "' '" + copied + "'",
				"the folder for the copy": "rm -rf '" + filepath.Dir(copied) + "'; ln -s '" + outside + "' '" + filepath.Dir(copied) + "'",
			}[where]
			podman, err := exec.LookPath("podman")
			if err != nil {
				t.Fatal(err)
			}
			// In one step: an agent of a moment ago may not have read its script yet.
			next := podman + "-next"
			write(t, next, "#!/bin/sh\ncase \"$1\" in\nrun) exec sleep 60 ;;\nrm) "+does+" ;;\ninspect) printf 'running\\t\\n' ;;\nesac\n")
			if err := errors.Join(os.Chmod(next, 0o755), os.Rename(next, podman)); err != nil {
				t.Fatal(err)
			}
			if _, err := r.Handoff(Doer{}, "from", "to"); err != nil {
				t.Errorf("the target does not go on: %v", err)
			}
			if got := files(t, outside); len(got) != 1 || got["talk-from.jsonl"] != ownText {
				t.Errorf("outside is now %q", got)
			}
			if where == "the conversation" && mustRead(t, copied) != talk {
				t.Errorf("the target has %q, want what was copied before", mustRead(t, copied))
			}
			if !slices.ContainsFunc(r.Events(0), func(e Event) bool { return e.Kind == "handoff-incomplete" }) {
				t.Error("nobody is told that something is missing")
			}
		})
	}
}

// Agents work in the folder of a clone, also in one that they have emptied. So git
// does not run there: it would start the programs that the settings in it name.
func TestARepositoryIsClonedWhereNoAgentComes(t *testing.T) {
	r, workspaces, calls := withContainers(t), "", filepath.Join(t.TempDir(), "calls")
	workspaces = filepath.Join(r.stateDir, "workspaces")
	podman, err := exec.LookPath("podman")
	if err != nil {
		t.Fatal(err)
	}
	git := filepath.Join(filepath.Dir(podman), "git")
	write(t, git, "#!/bin/sh\nfor last; do :; done\nprintf '%s\\n' \"$PWD $*\" >> '"+calls+"'\nmkdir -p \"$last/.git\"; echo > \"$last/.git/config\"\n")
	if err := os.Chmod(git, 0o755); err != nil {
		t.Fatal(err)
	}
	const address = "https://git.example.org/o/r.git"
	dir := WorkspaceDir(r.stateDir, address)
	for n, password := range []string{"", "typed", "typed"} {
		if err := r.CloneRepository("", dir, address, "ada", password, true); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(filepath.Join(dir, ".git", "config")); err != nil {
			t.Errorf("there is no clone: %v", err)
		}
		if in, _ := os.ReadDir(workspaces); len(in) != 1 {
			t.Errorf("%d folders in workspaces, want 1", len(in))
		}
		if n == 0 {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil { // an agent
			t.Fatal(err)
		}
	}
	lines := strings.Split(strings.TrimSpace(mustRead(t, calls)), "\n")
	for _, call := range lines {
		if strings.Contains(call, dir) {
			t.Errorf("git runs in the folder of agents: %s", call)
		}
	}
	lines = slices.DeleteFunc(lines, func(call string) bool { return !strings.Contains(call, " clone ") })
	if len(lines) != 2 {
		t.Fatalf("%d clones, want 2: %q", len(lines), lines)
	}
	for _, call := range lines {
		words := strings.Fields(call)
		n := len(words)
		if !strings.HasPrefix(words[n-1], filepath.Join(workspaces, ".new-")) {
			t.Errorf("git runs in the folder of agents: %s", call)
		}
		if words[n-2] != address || words[n-3] != "--" {
			t.Errorf("an address could be an option: %s", call)
		}
	}
}

// The place where the agents' own files lie is made before the start, and the
// agent was there before.
func TestNoFolderIsMadeThroughALinkInAnAgentsHome(t *testing.T) {
	for _, engine := range []ContainerRuntime{&PodmanRuntime{}, &DockerRuntime{}} {
		t.Run(engine.Name(), func(t *testing.T) {
			state, outside := t.TempDir(), t.TempDir()
			link(t, outside, filepath.Join(state, "agents/a/home/.claude"))
			home, err := engine.AgentHomeDir("a", state)
			if err != nil || home != filepath.Join(state, "agents/a/home") {
				t.Errorf("the agent cannot start: %q, %v", home, err)
			}
			if in, _ := os.ReadDir(outside); len(in) != 0 {
				t.Errorf("%s was made outside the home", in[0].Name())
			}
		})
	}
}

// A pipe where the daemon expects a file does not hold the daemon up.
func TestAPipeInAnAgentsHomeHoldsNothingUp(t *testing.T) {
	r := withContainers(t)
	home := filepath.Join(r.stateDir, "agents/a/home")
	write(t, filepath.Join(r.accountFolder("work"), "account.json"), "{}")
	for _, pipe := range []string{filepath.Join(home, ".claude/CLAUDE.md"), filepath.Join(r.signInFolder("work"), signInFileName)} {
		if err := errors.Join(os.MkdirAll(filepath.Dir(pipe), 0o755), syscall.Mkfifo(pipe, 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	r.mu.Lock()
	r.info["1"] = &SessionInfo{ID: "1", Name: "a", AgentSlug: "claude-code", ClaudeAccount: "work", AgentHomeDir: home}
	r.mu.Unlock()
	done := make(chan bool)
	go func() {
		r.writeBriefing(withSkills(r, SpawnSpec{Name: "a", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker}), home, nil)
		r.ClaudeAccounts()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon waits for the agent")
	}
	if !isThere(filepath.Join(home, ".claude/skills/tdd/SKILL.md")) {
		t.Error("the agent does not get its other files")
	}
}

// Between the look at a path and its use an agent may put a link there.
func TestALinkPutThereMeanwhileIsNotFollowed(t *testing.T) {
	r, outside := withContainers(t), t.TempDir()
	home, err := r.containerRuntime.AgentHomeDir("a", r.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	stop, done := make(chan bool), make(chan int)
	go func() {
		put, at := 0, filepath.Join(home, ".claude")
		for {
			select {
			case <-stop:
				done <- put
				return
			default:
			}
			_ = os.RemoveAll(at)
			if os.Symlink(outside, at) == nil {
				put++
			}
			_ = os.Remove(at)
			_ = os.MkdirAll(filepath.Join(at, "skills"), 0o755)
		}
	}()
	for range 300 {
		r.writeBriefing(SpawnSpec{Name: "a", AgentSlug: "sovereign-shell", Team: "crew", Role: RoleWorker}, home, nil)
	}
	close(stop)
	if put := <-done; put < 100 {
		t.Errorf("only %d links were put there", put)
	}
	if got, _ := os.ReadDir(outside); len(got) != 0 {
		t.Errorf("%s was written outside the home", got[0].Name())
	}
}

// withSkills gives an agent one of the library, so that a file of it is in its home.
func withSkills(r *Runtime, spec SpawnSpec) SpawnSpec {
	spec.Skills, spec.trial = []string{"tdd"}, fit.Full
	spec.skills, _ = r.skillsOf(spec)
	return spec
}

// What Agenity gave an agent before, and does not give it now, is gone from its home; what is
// its own stays.
func TestAnOldSkillLeavesTheHome(t *testing.T) {
	r := withContainers(t)
	home := filepath.Join(r.stateDir, "agents/a/home")
	for _, id := range []string{"peer-message", "debugging", "own"} {
		write(t, filepath.Join(home, ".claude/skills", id, "SKILL.md"), "from before")
	}
	r.writeBriefing(withSkills(r, SpawnSpec{Name: "a", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker}), home, nil)
	for id, want := range map[string]bool{"peer-message": false, "debugging": false, "own": true, "tdd": true} {
		if got := isThere(filepath.Join(home, ".claude/skills", id, "SKILL.md")); got != want {
			t.Errorf("the skill %s is there: %v", id, got)
		}
	}
}
