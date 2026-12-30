package runtime

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/register"
)

// home gives this process a new, empty home.
func (p *place) home() string {
	p.t.Helper()
	home, err := filepath.EvalSymlinks(p.t.TempDir())
	ok(p.t, err)
	p.t.Setenv("HOME", home)
	return home
}

// container is a new container of the workspace image: the home is new with it, the state folder
// is a volume, and agents run beside Agenity.
func (p *place) container() (r *Runtime, home string) {
	p.t.Helper()
	home = p.home()
	p.mounts(mountedAt{"/", "overlay"}, mountedAt{p.realState(), "ext4"})
	return p.beside(), home
}

func (p *place) realState() string {
	state, err := filepath.EvalSymlinks(p.state)
	ok(p.t, err)
	return state
}

func (p *place) mounts(all ...mountedAt) {
	was := mountsNow
	mountsNow = func() ([]mountedAt, bool) { return all, false }
	p.t.Cleanup(func() { mountsNow = was })
}

// beside is a daemon whose agents run beside it. Each writes its settings into the home, as
// programs do, and a file into the folder where it works.
func (p *place) beside() *Runtime {
	p.t.Helper()
	r := p.daemon()
	r.containerRuntime = &beside{}
	r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}
	r.KeepWork(WorkHooks{Tell: func(string, string) error { return nil }})
	program := filepath.Join(p.bin, "claude")
	write(p.t, program, strings.Replace(got(p.t, program), asClaude, asClaude+`mkdir -p "$HOME/.config/program" && echo key > "$HOME/.config/program/auth"
echo made > "made by $CHEPHERD_AGENT_NAME"
`, 1))
	return r
}

// alone starts an agent for a person, without a repository and without a folder.
func (p *place) alone(r *Runtime, name string) *SessionInfo {
	p.t.Helper()
	return p.starting(r, SpawnSpec{Name: name})
}

func (p *place) starting(r *Runtime, spec SpawnSpec) *SessionInfo {
	p.t.Helper()
	spec.AgentSlug, spec.ByPerson, spec.ClaudeTokenID = "claude-code", true, "work"
	info, s, err := r.Spawn(spec)
	ok(p.t, err)
	until(p.t, spec.Name+" is ready", func() bool { return strings.Contains(string(s.RingSnapshot()), "ready") })
	return info
}

func (p *place) now(r *Runtime, name string) *SessionInfo {
	p.t.Helper()
	_, info := r.Get(name)
	if info == nil {
		p.t.Fatalf("%s does not run", name)
	}
	return info
}

// inThere are all files below dir, without the folders.
func inThere(t *testing.T, dir string) (all []string) {
	t.Helper()
	ok(t, filepath.WalkDir(dir, func(path string, e os.DirEntry, err error) error {
		if err == nil && !e.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			all = append(all, rel)
		}
		return err
	}))
	return all
}

// The report: an agent without a repository made files, the installation was updated, and all of
// them were gone. Agenity starts here on one state folder with an empty home the second time, and
// the third time, in a container and on a person's own computer.
func TestTheFilesOfAnAgentWithoutARepositoryOutliveTheHome(t *testing.T) {
	for where, next := range map[string]func(p *place) *Runtime{
		"in the workspace image": func(p *place) *Runtime { r, _ := p.container(); return r },
		"with containers":        func(p *place) *Runtime { p.home(); return p.daemon() },
		"on an own computer":     func(p *place) *Runtime { p.home(); p.mounts(mountedAt{"/", "ext4"}); return p.beside() },
	} {
		t.Run(where, func(t *testing.T) {
			p := newPlace(t)
			r := next(p)
			loop(t, r)
			ben := p.alone(r, "ben")
			p.talked(ben)
			if want := filepath.Join(p.realState(), "workspaces/ben.files"); ben.Cwd != want || !p.now(r, "ben").OwnFolder {
				t.Fatalf("he works in %s, want %s", ben.Cwd, want)
			}
			write(t, filepath.Join(ben.Cwd, "report/one.md"), "his work\n")

			for n := 2; n <= 3; n++ {
				r.Shutdown(10 * time.Second)
				r = next(p)
				comeBack(t, r, 1)
				again := p.now(r, "ben")
				if again.Cwd != ben.Cwd || got(t, filepath.Join(again.Cwd, "report/one.md")) != "his work\n" {
					t.Errorf("start %d: he works in %s and finds %q", n, again.Cwd, inThere(t, again.Cwd))
				}
				if !again.Resumed || strings.Contains(again.Note, "folder") {
					t.Errorf("start %d: resumed %v, and the person reads %q", n, again.Resumed, again.Note)
				}
			}
		})
	}
}

// The short way out would be a home in the state folder. Then the settings and keys of programs
// would lie among the work of the agent, and all such agents would share one folder.
func TestTheWorkOfAnAgentAndTheSettingsOfProgramsStayApart(t *testing.T) {
	p := newPlace(t)
	r, home := p.container()
	loop(t, r)
	ann, ben := p.alone(r, "ann"), p.alone(r, "ben")
	for _, info := range []*SessionInfo{ann, ben} {
		file := "made by " + info.Name
		until(t, info.Name+" has made it", func() bool { return exists(filepath.Join(info.Cwd, file)) })
		for _, name := range inThere(t, info.Cwd) {
			if name != file && name != ".mcp.json" {
				t.Errorf("in the folder of %s lies %s", info.Name, name)
			}
		}
	}
	if ann.Cwd == ben.Cwd {
		t.Errorf("both work in %s", ann.Cwd)
	}
	if got(t, filepath.Join(home, ".config/program/auth")) != "key\n" {
		t.Error("their programs have another home")
	}
	if inside(ann.Cwd, home) || inside(home, p.realState()) {
		t.Errorf("the home is %s, and she works in %s", home, ann.Cwd)
	}
}

// Whoever had the home of an own computer as its folder keeps it, with all that lies there. A new
// one without a folder gets its own, and one for which a person names the home gets that.
func TestOnAnOwnComputerAnEarlierAgentKeepsTheHome(t *testing.T) {
	p := newPlace(t)
	home := p.home()
	p.mounts(mountedAt{"/", "overlay"}, mountedAt{filepath.Dir(home), "ext4"}, mountedAt{p.realState(), "ext4"})
	write(t, filepath.Join(home, "letter.txt"), "mine\n")
	r := p.beside()
	loop(t, r)
	p.talked(p.starting(r, SpawnSpec{Name: "old", Cwd: home}))
	r.Shutdown(10 * time.Second)

	r = p.beside()
	comeBack(t, r, 1)
	if old := p.now(r, "old"); old.Cwd != home || old.Note != "" || old.OwnFolder {
		t.Errorf("he works in %s now, and the person reads %q", old.Cwd, old.Note)
	}
	if ben := p.alone(r, "ben"); inside(ben.Cwd, home) || exists(filepath.Join(ben.Cwd, "letter.txt")) {
		t.Errorf("a new one works in %s, among what is there: %q", ben.Cwd, inThere(t, ben.Cwd))
	}
	if exists(filepath.Join(p.realState(), "workspaces/old.files")) {
		t.Error("there is a second folder for the one that kept its own")
	}
}

// earlier are the agents that an Agenity before this one started without a folder: in the home.
func (p *place) earlier(home string, agents ...SpawnSpec) {
	p.t.Helper()
	p.mounts(mountedAt{"/", "ext4"}) // as nobody asked for that
	r := p.beside()
	loop(p.t, r)
	for _, spec := range agents {
		spec.Cwd = home
		info := p.starting(r, spec)
		p.talked(info)
		write(p.t, filepath.Join(talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0], "memory/MEMORY.md"), "it noted that\n")
	}
	r.Shutdown(10 * time.Second)
}

// In the workspace image an agent moves out of the home, with what was made there and without the
// settings of programs, and with its conversation. Those of a team go together, others apart.
func TestAnAgentLeavesTheHomeOfAContainer(t *testing.T) {
	p := newPlace(t)
	home := p.home()
	p.earlier(home, SpawnSpec{Name: "ann", Team: "crew"}, SpawnSpec{Name: "bob", Team: "crew"}, SpawnSpec{Name: "cid"}, SpawnSpec{Name: "dan"})
	work := map[string]string{"report.md": "r\n", "site/index.html": "<p>\n", "site/.cache/x": "x\n", ".gitignore": "x\n", ".github/workflows/a.yml": "a\n", ".env.test": "A=1\n"}
	settings := []string{".ssh/id", ".config/opencode/auth.json", ".claude.json", ".gitconfig", ".npmrc", ".netrc", ".local/share/opencode/log", ".envoy", ".bash_history"}
	for name, text := range work {
		write(t, filepath.Join(home, name), text)
	}
	for _, name := range settings {
		write(t, filepath.Join(home, name), "secret\n")
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	ok(t, os.Chmod(filepath.Join(home, "report.md"), 0o740), os.Chtimes(filepath.Join(home, "report.md"), old, old))
	ok(t, os.Symlink(filepath.Join(home, "report.md"), filepath.Join(home, "newest")), os.Symlink(filepath.Join(home, ".ssh/id"), filepath.Join(home, "key")))

	p.mounts(mountedAt{"/", "overlay"}, mountedAt{p.realState(), "ext4"})
	before := inThere(t, home)
	r := p.beside()
	comeBack(t, r, 4)
	folders := map[string]string{}
	for _, name := range []string{"ann", "bob", "cid", "dan"} {
		info := p.now(r, name)
		folders[name] = info.Cwd
		if dir, own := r.ownFolder(info.Cwd); !own || dir != info.Cwd {
			t.Fatalf("%s works in %s", name, info.Cwd)
		}
		if !info.Resumed || !strings.Contains(info.Note, "Its folder is "+info.Cwd+" now, and what it had made came along.") {
			t.Errorf("%s: resumed %v, and the person reads %q", name, info.Resumed, info.Note)
		}
		// Claude Code looks only there, under the name of the folder.
		talk := talkDirs(info.AgentHomeDir, info.Cwd, info.folder)[0]
		if got(t, filepath.Join(talk, info.ClaudeUUID+".jsonl")) != "{}\n" || got(t, filepath.Join(talk, "memory/MEMORY.md")) != "it noted that\n" {
			t.Errorf("the conversation of %s, or what it noted, is not in %s", name, talk)
		}
		for file, text := range work {
			if is := got(t, filepath.Join(info.Cwd, file)); is != text {
				t.Errorf("%s finds %q in %s", name, is, file)
			}
		}
		all := inThere(t, info.Cwd)
		for _, file := range settings {
			if slices.Contains(all, file) {
				t.Errorf("%s has the settings %s in its folder", name, file)
			}
		}
		is, err := os.Stat(filepath.Join(info.Cwd, "report.md"))
		ok(t, err)
		if is.Mode().Perm() != 0o740 || !is.ModTime().Equal(old) {
			t.Errorf("the report of %s has %s and %s", name, is.Mode(), is.ModTime())
		}
		if to, _ := os.Readlink(filepath.Join(info.Cwd, "newest")); to != filepath.Join(info.Cwd, "report.md") {
			t.Errorf("the link of %s leads to %s", name, to)
		}
		if to, _ := os.Readlink(filepath.Join(info.Cwd, "key")); to != filepath.Join(home, ".ssh/id") {
			t.Errorf("the link of %s to a key leads to %s", name, to)
		}
	}
	if folders["ann"] != folders["bob"] || folders["ann"] == folders["cid"] || folders["cid"] == folders["dan"] || folders["ann"] == folders["dan"] {
		t.Errorf("they work in %v", folders)
	}
	if missing := slices.DeleteFunc(before, func(name string) bool { return exists(filepath.Join(home, name)) }); len(missing) > 0 {
		t.Errorf("the home has lost %q", missing)
	}

	// Once: the next container finds them there, and says nothing any more.
	p.told(r)
	write(t, filepath.Join(folders["cid"], "later.md"), "l\n")
	r.Shutdown(10 * time.Second)
	r, _ = p.container()
	comeBack(t, r, 4)
	for name, dir := range folders {
		if info := p.now(r, name); info.Cwd != dir || !info.Resumed || info.Note != "" {
			t.Errorf("%s works in %s after that, resumed %v, and the person reads %q", name, info.Cwd, info.Resumed, info.Note)
		}
	}
	for n, start := range p.starts("cid", 3) {
		if moved := strings.Contains(start, "What you had made there lies in `"+folders["cid"]+"` now"); moved != (n > 0) || strings.Contains(start, "is not there any more") {
			t.Errorf("start %d: his briefing says that his files are in another folder: %v\n%s", n+1, moved, start)
		}
	}
	if got(t, filepath.Join(folders["cid"], "later.md")) != "l\n" {
		t.Error("what he made since is gone")
	}
}

// After an update of the installation the home is already a new one. Nothing can come along, and
// nobody says that it did.
func TestAnAgentWhoseHomeIsGoneHasANewFolder(t *testing.T) {
	p := newPlace(t)
	home := p.home()
	p.earlier(home, SpawnSpec{Name: "ann"})
	r, home := p.container()
	p.savedIn("ann", home) // in the image the home has one path, in each container
	comeBack(t, r, 1)
	info := p.now(r, "ann")
	if dir, own := r.ownFolder(info.Cwd); !own || dir != info.Cwd || !strings.Contains(info.Note, "Its folder is a new one, and nothing lies in it: what was in the old one is gone.") {
		t.Errorf("she works in %s, and the person reads %q", info.Cwd, info.Note)
	}
	p.told(r)
	r.Shutdown(10 * time.Second)
	r, _ = p.container()
	comeBack(t, r, 1)
	if again := p.now(r, "ann"); again.Cwd != info.Cwd || again.Note != "" {
		t.Errorf("after that she works in %s, and the person reads %q", again.Cwd, again.Note)
	}
	for n, start := range p.starts("ann", 3) {
		gone := strings.Contains(start, "is not there any more") && strings.Contains(start, "do not search for it, make again what your order still needs, or ask whoever gave you the order for it") &&
			strings.Contains(start, "What you make in `"+info.Cwd+"` is kept.")
		if gone != (n > 0) {
			t.Errorf("start %d: her briefing says that her files are gone: %v\n%s", n+1, gone, start)
		}
	}
}

// told waits until nobody has to be told any more what became of its folder.
func (p *place) told(r *Runtime) {
	p.t.Helper()
	until(p.t, "all know of their folders", func() bool {
		r.mu.Lock()
		defer r.mu.Unlock()
		for _, d := range r.desired {
			if d.folderIs() != "" {
				return false
			}
		}
		return true
	})
}

// savedIn writes into the row of an agent that it works in dir.
func (p *place) savedIn(name, dir string) {
	p.t.Helper()
	rows, _ := p.saved()
	for _, row := range rows {
		if row.Name != name {
			continue
		}
		var spec map[string]any
		ok(p.t, json.Unmarshal(row.Spec, &spec))
		spec["cwd"], spec["folder_at"], spec["folder_real"] = dir, dir, dir
		var err error
		row.Spec, err = json.Marshal(spec)
		ok(p.t, err, p.store.DesiredAgents().Change(p.t.Context(), persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{row}}))
	}
}

// A folder belongs to the one that it was made for, also when that one is removed and a new one
// gets its name. What the first one made stays where it is.
func TestTwoAgentsNeverShareSuchAFolder(t *testing.T) {
	p := newPlace(t)
	r, _ := p.container()
	loop(t, r)
	first := p.alone(r, "ben")
	write(t, filepath.Join(first.Cwd, "report.md"), "of the first\n")
	ok(t, r.Stop("ben"))
	second := p.alone(r, "ben")
	if second.Cwd == first.Cwd || exists(filepath.Join(second.Cwd, "report.md")) {
		t.Errorf("the second one works in %s, among %q", second.Cwd, inThere(t, second.Cwd))
	}
	if got(t, filepath.Join(first.Cwd, "report.md")) != "of the first\n" {
		t.Error("what the first one made is gone")
	}
	ok(t, r.Stop("ben"))
	if third := p.alone(r, "ben"); third.Cwd == first.Cwd || third.Cwd == second.Cwd {
		t.Errorf("the third one works in %s", third.Cwd)
	}

	// A clone called like that is no folder of an agent, and the other way round.
	clone := filepath.Join(p.realState(), "workspaces", SanitizeID("https://git.example.org/ann/ben.files"))
	if _, own := r.ownFolder(clone); own {
		t.Errorf("%s counts as the folder of an agent", clone)
	}
}

// A start that fails leaves nothing behind.
func TestAFailedStartLeavesNoFolder(t *testing.T) {
	p := newPlace(t)
	r, _ := p.container()
	loop(t, r)
	if _, _, err := r.Spawn(SpawnSpec{Name: "ben", AgentSlug: "no-such-program", ByPerson: true}); err == nil {
		t.Fatal("it started")
	}
	p.alone(r, "ann")
	if _, _, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", ByPerson: true}); err == nil {
		t.Fatal("two of one name")
	}
	all, err := os.ReadDir(filepath.Join(p.state, "workspaces"))
	ok(t, err)
	if len(all) != 1 || all[0].Name() != "ann.files" {
		t.Errorf("in workspaces: %v", all)
	}
}

// Whoever goes on with the work goes on in the folder: after a restart, a fresh start, and as
// another model on another subscription, a helper and the lead.
func TestWhoeverGoesOnKeepsTheFolder(t *testing.T) {
	h := &shiftHouse{place: newPlace(t), now: time.Now()}
	h.folder = "" // nobody names one
	h.r = h.daemon()
	loop(t, h.r)
	lead := h.start(h.r, SpawnSpec{Name: "lead", Team: "crew", Role: Role(RoleMemberOrchestrator), Goal: "Make a page", ByPerson: true, ClaudeTokenID: "work"})
	_, _, err := h.r.SpawnFor(Caller{ID: lead.AgentID, Name: "lead"}, SpawnSpec{Name: "helper", AgentSlug: "claude-code", Team: "crew", Role: RoleWorker, ClaudeTokenID: "work"})
	ok(t, err)
	until(t, "the helper is ready", func() bool { return len(h.lines("starts", "helper", "|")) == 1 && !h.starting("helper") })
	h.connects()
	dir := lead.Cwd
	if _, own := h.r.ownFolder(dir); !own {
		t.Fatalf("the lead works in %s", dir)
	}
	write(t, filepath.Join(dir, "page.html"), "<p>\n")
	check := func(after string) {
		t.Helper()
		for _, name := range []string{"lead", "helper"} {
			if d := h.one(name); d.spec.Cwd != dir || d.spec.folder.real != dir || d.folderChange != nil {
				t.Errorf("%s the %s works in %s (%s) %+v", after, name, d.spec.Cwd, d.spec.folder.real, d.folderChange)
			}
		}
	}
	check("at first")
	for _, name := range []string{"lead", "helper"} {
		_, err := h.r.Restart(name)
		ok(t, err)
		until(t, name+" runs", func() bool { return !h.starting(name) })
		_, err = h.r.StartFresh(name)
		ok(t, err)
		until(t, name+" runs", func() bool { return !h.starting(name) })
	}
	check("after a restart and a fresh start")
	to := onto("claude-code", haiku, "newest")
	h.continues("helper", to)
	h.goesOn("helper", to)
	to = onto("opencode", "kimi-plan/k3.1-pro", "kimi")
	h.continues("lead", to)
	h.goesOn("lead", to)
	check("with other models")
	if got(t, filepath.Join(dir, "page.html")) != "<p>\n" {
		t.Error("the page is gone")
	}
}

// Another agent does not get into such a folder. The one whose it is can start others there.
func TestNoOtherAgentIsStartedInSuchAFolder(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	loop(t, r)
	ann, ben := p.alone(r, "ann"), p.alone(r, "ben")
	start := func(by *SessionInfo, name, dir string) error {
		_, _, err := r.SpawnFor(Caller{ID: by.AgentID, Name: by.Name}, SpawnSpec{Name: name, AgentSlug: "claude-code", Role: RoleWorker, Cwd: dir})
		return err
	}
	if err := start(ann, "one", ben.Cwd); err == nil || !strings.Contains(err.Error(), "it is not allowed") {
		t.Errorf("she starts one among his files: %v", err)
	}
	for n, dir := range []string{ben.Cwd, ""} {
		name := []string{"two", "three"}[n]
		if err := start(ben, name, dir); err != nil {
			t.Errorf("he cannot start one in %q: %v", dir, err)
		} else if info := p.now(r, name); info.Cwd != ben.Cwd {
			t.Errorf("started in %q it works in %s", dir, info.Cwd)
		}
	}
	// That a person started somebody there opens it to nobody.
	p.starting(r, SpawnSpec{Name: "four", Cwd: ben.Cwd})
	if err := start(ann, "five", ben.Cwd); err == nil || !strings.Contains(err.Error(), "it is not allowed") {
		t.Errorf("after a person did so, she starts one among his files: %v", err)
	}
}

// What is so for the clone of a repository is not so here: there is no ticket, no login and no news,
// and a repository further up, as of a person who keeps the home in git, is not the agent's.
func TestSuchAFolderIsNoClone(t *testing.T) {
	r, dir := anOwnFolder(t, true)
	worksIn(r, "mine", dir)
	if remote := r.GitRemote(dir); remote != "" {
		t.Errorf("its repository is %s", remote)
	}
	if out, err := asAgent(dir, "rev-parse", "--show-toplevel"); err != nil {
		t.Fatalf("the test has no repository above: %s", out)
	}
	for _, kv := range r.prepareWorkspace(dir) {
		name, value, _ := strings.Cut(kv, "=")
		t.Setenv(name, value)
	}
	if out, err := asAgent(dir, "rev-parse", "--show-toplevel"); err == nil {
		t.Errorf("for its git it works in %s", out)
	}
	if _, err := r.GraphFolder(dir); err == nil {
		t.Error("it has a code graph")
	}
	git(t, dir, "init", "-q") // what it makes itself counts
	git(t, dir, "remote", "add", "origin", thePage)
	if remote := r.GitRemote(dir); remote == "" {
		t.Error("its own repository does not count")
	}
	r.prepareWorkspace(dir)
	servers, err := readCloneServers(r.stateDir)
	ok(t, err)
	if all := servers[filepath.Base(dir)]; len(all) != 0 {
		t.Errorf("an address that the agent wrote down itself gets the logins for %q", all)
	}
}

// anOwnFolder is the folder of an agent with a report in it. With above, the home around the state
// folder is a repository.
func anOwnFolder(t *testing.T, above bool) (*Runtime, string) {
	t.Helper()
	r, home := sharedHomeRuntime(t)
	t.Setenv("TMPDIR", t.TempDir()) // to see what stays there
	r.stateDir = filepath.Join(home, "state")
	ok(t, os.MkdirAll(r.stateDir, 0o700))
	if above {
		write(t, filepath.Join(home, "letter.txt"), "mine\n")
		git(t, home, "init", "-q")
		git(t, home, "add", "letter.txt")
		git(t, home, "commit", "-q", "-m", "first")
		git(t, home, "remote", "add", "origin", thePage)
	}
	dir, err := r.makeOwnFolder("mine")
	ok(t, err)
	return r, dir
}

// Changes shows what lies there, to read and to download, also when the home above is a repository.
func TestChangesInAFolderWithoutARepository(t *testing.T) {
	for _, above := range []bool{false, true} {
		r, dir := anOwnFolder(t, above)
		sub := filepath.Join(dir, "sub")
		ok(t, os.Mkdir(sub, 0o755))
		worksIn(r, "mine", sub)
		worksIn(r, "other", dir)
		if c := changes(t, r); c.Repository || !c.Own || len(c.Lying) != 0 || len(c.Files) != 0 || !strings.Contains(c.withoutVersions(), "Nothing lies in it yet") {
			t.Errorf("nothing lies there, and it says %+v", c)
		}
		write(t, filepath.Join(dir, "report.md"), "# One\n")
		write(t, filepath.Join(sub, "a b.txt"), "x\n")
		write(t, filepath.Join(dir, "site/index.html"), "<p>\n")
		git(t, filepath.Join(dir, "site"), "init", "-q")
		ok(t, os.Symlink("/nowhere", filepath.Join(dir, ".mcp.json")))

		c := changes(t, r)
		if c.Repository || !c.Own || c.Branch != "" || c.Remote || c.NoCommit {
			t.Errorf("it says %+v", c)
		}
		var lying []string
		for _, f := range c.Lying {
			lying = append(lying, f.Path)
		}
		same(t, "what lies there", lying, []string{"report.md", "sub/a b.txt"})
		if len(c.Files) != 1 || !c.Files[0].Folder {
			t.Errorf("the repository in it: %+v", c.Files)
		}
		same(t, "who works there", c.Agents, []string{"mine", "other"})
		has(t, "the agent", c.withoutVersions(), "It has no repository.", "2 files lie in it: `report.md`, `sub/a b.txt`.", "a repository of its own")

		if _, _, content, err := taken(t, r, "report.md"); err != nil || string(content) != "# One\n" {
			t.Errorf("the report: %q, %v", content, err)
		}
		_, _, content, err := taken(t, r, "")
		ok(t, err)
		all := allOf(t, content)
		delete(all, "mine/"+notPacked)
		if want := map[string]string{"mine/report.md": "# One\n", "mine/sub/a b.txt": "x\n"}; !maps.Equal(all, want) {
			t.Errorf("above %v, in the zip: %q", above, all)
		}
		if left, _ := os.ReadDir(os.Getenv("TMPDIR")); len(left) != 0 {
			t.Errorf("it left %s behind", left[0].Name())
		}
	}

	// A folder that a person named and that has no versions is not looked through.
	r, home := sharedHomeRuntime(t)
	dir := filepath.Join(home, "letters")
	write(t, filepath.Join(dir, "a.txt"), "x\n")
	worksIn(r, "mine", dir)
	if c := changes(t, r); c.Repository || c.Own || len(c.Lying) != 0 {
		t.Errorf("a folder of the person: %+v", c)
	}
}

// chat are the lines of Agenity itself in the chat of the project.
func (h *workHouse) chat() (lines []string) {
	for _, e := range h.r.Inbox() {
		if text, is := strings.CutPrefix(e.Body, "[shift] "); is {
			lines = append(lines, text)
		}
	}
	return lines
}

// "The work goes on where it was" is said only when that is so. Whose folder is gone gets a new one,
// and the person and the agent read it, once.
func TestTheChatSaysWhenAFolderIsANewOne(t *testing.T) {
	h := newWorkHouse(t)
	h.helper("ann", SpawnSpec{})
	h.helper("ben", SpawnSpec{AgentSlug: "opencode"}) // as the one of the report, whose conversation ends too
	dir, err := h.r.makeOwnFolder("ben")
	ok(t, err)
	h.change("ben", func(d *desired) { d.spec.Cwd, d.spec.folder = dir, folder{at: dir, real: dir} })
	h.says("lead", "ann", "Measure the page.", true)
	h.says("lead", "ben", "Write the report.", true)
	write(t, filepath.Join(dir, "report.md"), "# One\n")

	h.again("killed")
	h.settled("lead")
	if lines := h.chat(); len(lines) != 1 || !strings.HasSuffix(lines[0], ". The work goes on where it was.") {
		t.Errorf("nothing is lost, and the person reads %q", lines)
	}
	has(t, "ben", h.hears("ben")[0], "It has no repository. 1 file lies in it: `report.md`.")

	h.forgets()
	h.r.Shutdown(10 * time.Second)
	ok(t, os.RemoveAll(dir))
	h.next()
	h.settled("lead")
	lines := h.chat()
	if len(lines) == 0 {
		t.Fatal("the person reads nothing")
	}
	all := strings.Join(lines, "\n")
	has(t, "the person", all, "ben has a new folder, and nothing lies in it: what was in the old one is gone.")
	hasNot(t, "the person", all, "where it was", "ann has")
	texts := h.hears("ben")
	has(t, "ben", texts[len(texts)-1], "It is a new one, `"+dir+"`, and nothing lies in it", "Do not do again what is done and still there.")
	texts = h.hears("ann")
	hasNot(t, "ann", texts[len(texts)-1], "It is a new one")
	const gone = "is not there any more, because its folder ended with the Agenity of that time: do not search for it, make again what your order still needs, or ask whoever gave you the order for it."
	briefing := func() string {
		program, _ := register.Current().Program("opencode")
		h.r.mu.Lock()
		place := h.r.wantedLocked("ben").place
		h.r.mu.Unlock()
		return got(t, h.r.ownFile(program, place, program.Briefing))
	}
	has(t, "ben, in his briefing,", briefing(), gone, "What you make in `"+dir+"` is kept.")
	// So it does when it is written once more, as after a change of the team, and for a model for which it is a short one.
	for _, short := range []bool{false, true} {
		has(t, "ben, in his next briefing,", renderFlavorBriefing(h.r.asItIs(SpawnSpec{Name: "ben", AgentSlug: "opencode"}), nil, "", short), gone, "What you make in `"+dir+"` is kept.")
	}

	for _, name := range []string{"ann", "ben"} { // else the third time in a few minutes waits
		h.change(name, func(d *desired) { d.work.Told = nil })
	}
	h.forgets()
	h.again("told to stop")
	h.settled("lead")
	hasNot(t, "the person", strings.Join(h.chat(), "\n"), "new folder")
	has(t, "ben, in his briefing after that,", briefing(), gone)
}

// A team keeps the folder that a person named, but for the home of a container.
func TestTheFolderOfATeam(t *testing.T) {
	p := newPlace(t)
	r, home := p.container()
	named := t.TempDir()
	if dir, _, err := r.FolderForTeam(named, "crew"); err != nil || dir != named {
		t.Errorf("a named one: %s, %v", dir, err)
	}
	for n, want := range []string{"crew.files", "crew-2.files"} {
		dir, unused, err := r.FolderForTeam([]string{home, ""}[n], "crew")
		ok(t, err)
		if dir != filepath.Join(p.realState(), "workspaces", want) {
			t.Errorf("instead of the home, or of none: %s, want %s", dir, want)
		}
		if n == 1 {
			unused()
		} else {
			write(t, filepath.Join(dir, "a.txt"), "a\n")
			unused()
		}
		if exists(dir) != (n == 0) {
			t.Errorf("%s is there: %v", dir, exists(dir))
		}
	}
}

// Agenity finds out where the home ends with the container, from what the system says.
func TestWhereTheHomeEndsWithTheContainer(t *testing.T) {
	const image = `900 800 0:300 / / rw,relatime master:1 - overlay overlay rw,lowerdir=/a
901 900 0:301 / /proc rw - proc proc rw
902 900 8:16 /pod/state /home/me/.local/state/agenity rw - ext4 /dev/sdb rw
903 900 8:16 /pod/state/claude /home/me/.claude rw - ext4 /dev/sdb rw
`
	const computer = "25 1 259:2 / / rw,relatime shared:1 - ext4 /dev/nvme0n1p2 rw\n26 25 0:5 / /dev rw - devtmpfs udev rw\n"
	for name, one := range map[string]struct {
		info, home, state string
		marked, ends      bool
	}{
		"the workspace image":                  {image, "/home/me", "/home/me/.local/state/agenity", false, true},
		"on a file system with another name":   {strings.ReplaceAll(image, "overlay", "btrfs"), "/home/me", "/home/me/.local/state/agenity", true, true},
		"a volume for the whole home":          {image + "904 900 8:32 / /home/me rw - ext4 /dev/sdc rw\n", "/home/me", "/home/me/.local/state/agenity", false, false},
		"a state folder that ends as well":     {image, "/home/me", "/var/lib/agenity", false, false},
		"an own computer":                      {computer, "/home/me", "/home/me/.local/state/agenity", false, false},
		"an own computer with /home by itself": {computer + "30 25 259:3 / /home rw - ext4 /dev/nvme0n1p3 rw\n", "/home/me", "/home/me/.local/state/agenity", false, false},
		"its state folder on another disk":     {computer + "30 25 8:1 / /srv rw - ext4 /dev/sda1 rw\n", "/home/me", "/srv/agenity", false, false},
		"a system that says nothing":           {"", "/home/me", "/home/me/.local/state/agenity", true, false},
	} {
		if ends := endsWithContainer(one.home, one.state, readMounts(one.info), one.marked); ends != one.ends {
			t.Errorf("%s: %v", name, ends)
		}
	}
	if all := readMounts(`1 0 8:1 / /a\040b\134c rw - ext4 /dev/sda1 rw`); len(all) != 1 || all[0].at != `/a b\c` {
		t.Errorf("read: %v", all)
	}
}
