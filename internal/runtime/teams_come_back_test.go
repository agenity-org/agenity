package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/persistence"
)

// next is a daemon that has read what is saved. It starts nobody by itself.
func (p *place) next() *Runtime {
	p.t.Helper()
	r := p.daemon()
	if err := r.LoadAgents(context.Background(), false); err != nil {
		p.t.Fatal(err)
	}
	return r
}

// teams are the teams of a daemon, each with its members.
func teams(r *Runtime) map[string]string {
	all := map[string]string{}
	for _, t := range r.ListTeams() {
		all[t.Name] = string(t.Topology) + ":" + in(r, "", t.Name)
	}
	return all
}

// in is what an agent is in its teams, or who is in a team as what.
func in(r *Runtime, agent, team string) string {
	var all []string
	for _, m := range r.ListMemberships(agent, team) {
		all = append(all, strings.TrimSpace(fmt.Sprintf("%s %s %s", cmp.Or(map[bool]string{true: m.TeamName}[team == ""], m.AgentName), m.Role, m.BriefOverride)))
	}
	slices.Sort(all)
	return strings.Join(all, ", ")
}

func (p *place) same(r *Runtime, want map[string]string) {
	p.t.Helper()
	if got := teams(r); fmt.Sprint(got) != fmt.Sprint(want) {
		p.t.Errorf("the teams are\n%v, want\n%v", got, want)
	}
}

func join(t *testing.T, r *Runtime, name, team string, role MembershipRole, brief string) {
	t.Helper()
	if _, err := r.JoinTeam(name, team, role, brief); err != nil {
		t.Fatal(err)
	}
}

// A team is the same after a restart: how it is arranged, where its text lies, who
// is in it and as what. The state folder can lie somewhere else by then.
func TestTheTeamsComeBack(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	text := filepath.Join(p.folder, "crew.md")
	if team, _, err := newPlace(t).daemon().CreateTeam("here", "here.md", ""); err != nil || !filepath.IsAbs(team.CanonPath) {
		t.Errorf("the next daemon may look elsewhere for the text: %+v, %v", team, err)
	}
	for name, topology := range map[string]Topology{"crew": TopologyMesh, "empty": "custom", "usual": "", "gone": TopologyMesh, "old": TopologyMesh} {
		if _, _, err := first.CreateTeam(name, map[string]string{"crew": text}[name], topology); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"a", "b"} {
		p.start(first, SpawnSpec{Name: name, Team: "crew"})
	}
	join(t, first, "a", "crew", RoleMemberOrchestrator, "")
	join(t, first, "a", "crew", RoleMemberOrchestrator, "keep it short") // the same role, and now a text
	join(t, first, "a", "crew", RoleMemberOrchestrator, "")
	join(t, first, "b", "crew", "tester", "")
	join(t, first, "a", "old", "reviewer", "look twice")
	join(t, first, "b", "old", "guest", "")
	join(t, first, "b", "gone", "guest", "")
	join(t, first, "b", "made by joining", "guest", "")
	if err := errors.Join(first.UpdateTeam("old", "new", ""), first.UpdateTeam("usual", "", TopologyMesh), first.DeleteTeam("", "gone")); err != nil {
		t.Fatal(err)
	}
	if err := first.UpdateTeam("usual", "crew", TopologyHub); err == nil {
		t.Error("two teams are called crew")
	}
	if !first.LeaveTeam("b", "new") {
		t.Error("b was not in it")
	}
	want := map[string]string{
		"crew":  "mesh:a orchestrator keep it short, b tester",
		"empty": "custom:", "usual": "mesh:", "new": "mesh:a reviewer look twice", "made by joining": "hub:b guest",
	}
	p.same(first, want)
	before := map[string]Team{}
	for _, team := range first.ListTeams() {
		before[team.Name] = *team
	}
	joined := first.ListMemberships("a", "new")[0].JoinedAt
	first.Shutdown(10 * time.Second)

	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(p.state, moved); err != nil {
		t.Fatal(err)
	}
	was := p.state
	p.state = moved
	second := p.next()
	p.same(second, want)
	for _, team := range second.ListTeams() {
		b := before[team.Name]
		if at := strings.Replace(b.CanonPath, was, moved, 1); team.CanonPath != at || !team.CreatedAt.Equal(b.CreatedAt) {
			t.Errorf("%+v, was %+v", team, b)
		}
	}
	if at := second.ListMemberships("a", "new")[0].JoinedAt; !at.Equal(joined) {
		t.Errorf("a joined at %s, was %s", at, joined)
	}

	// They wait, and are members all the same.
	join(t, second, "a", "crew", "scribe", "")
	if !second.LeaveTeam("b", "crew") {
		t.Error("b was not in it")
	}
	want["crew"] = "mesh:a scribe"
	p.same(second, want)
	third := p.next()
	p.same(third, want)
	comeBack(t, p.daemon(), 2)
	p.same(p.next(), want)
}

// What an agent is in its teams goes with it.
func TestTheMembershipsGoWithTheAgent(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	for _, name := range []string{"stopped", "left", "source", "target"} {
		spec := SpawnSpec{Name: name, Team: "crew"}
		if name == "left" {
			spec.AgentArgs = []string{"a task"} // else it is only stopped at its end
		}
		p.start(r, spec)
		join(t, r, name, "crew", "tester", "")
		join(t, r, name, "others", "tester", "")
	}
	_, source := r.Get("source")
	p.talked(source)
	if err := r.Stop("stopped"); err != nil {
		t.Fatal(err)
	}
	types(t, r, "left", "/exit")
	until(t, "left has left", func() bool { return p.attempts("left") == -1 })
	if _, err := r.Handoff(Doer{}, "source", "target"); err != nil {
		t.Fatal(err)
	}
	const only = "crew tester, others tester"
	for _, name := range []string{"stopped", "left", "source"} {
		if got := in(r, name, ""); got != "" {
			t.Errorf("%s is gone and still %s", name, got)
		}
		p.start(r, SpawnSpec{Name: name, Team: "crew"})
		if got := in(r, name, ""); got != "" {
			t.Errorf("a new agent called %s is %s", name, got)
		}
	}
	if _, err := r.Restart(Doer{}, "target"); err != nil {
		t.Fatal(err)
	}
	if got := in(r, "target", ""); got != only {
		t.Errorf("target is %q", got)
	}

	// A daemon that brings nobody back lists them, and a new agent can take the name
	// of one. When it does not start, the listed one is there again as it was.
	second := p.next()
	if _, _, err := second.Spawn(SpawnSpec{Name: "target", AgentSlug: "no-such-type", Cwd: p.folder}); err == nil {
		t.Fatal("it started")
	}
	if got := in(second, "target", ""); got != only {
		t.Errorf("after a start that failed, target is %q", got)
	}
	third := p.next()
	if got := in(third, "target", ""); got != only {
		t.Errorf("after a start that failed and a restart, target is %q", got)
	}
	p.start(third, SpawnSpec{Name: "target", Team: "crew"})
	for _, r := range []*Runtime{third, p.next()} {
		if got := in(r, "target", ""); got != "" {
			t.Errorf("the new target is %q", got)
		}
	}
}

// What cannot be saved counts until the next start, and an event says so.
func TestATeamThatIsNotSaved(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a", Team: "crew"})
	join(t, r, "a", "crew", RoleMemberOrchestrator, "")
	r.mu.Lock()
	good := r.desiredRepo
	r.desiredRepo = full{good}
	r.mu.Unlock()
	join(t, r, "a", "unsaved", "tester", "")
	if err := r.UpdateTeam("crew", "", TopologyMesh); err != nil {
		t.Fatal(err)
	}
	p.same(r, map[string]string{"crew": "mesh:a orchestrator", "unsaved": "hub:a tester"})
	said := ""
	for _, e := range r.Events(100) {
		if e.Kind == "agent_not_saved" {
			said += e.Body
		}
	}
	for _, what := range []string{"a and the team unsaved", "the team crew", "disk is full"} {
		if !strings.Contains(said, what) {
			t.Errorf("nobody hears of %q: %s", what, said)
		}
	}
	// A stop that is not saved leaves the agent in the list, with its teams: so it is
	// at the next start.
	if err := r.Stop("a"); !errors.Is(err, ErrNotSaved) {
		t.Errorf("the stop says %v", err)
	}
	if got := in(r, "a", ""); got != "crew orchestrator, unsaved tester" {
		t.Errorf("a is listed as %q", got)
	}
	p.same(p.next(), map[string]string{"crew": "hub:a orchestrator"})
	r.mu.Lock()
	r.desiredRepo = good
	r.mu.Unlock()
	if err := r.Stop("a"); err != nil {
		t.Fatal(err)
	}
	if got := in(r, "a", "") + in(p.next(), "a", ""); got != "" {
		t.Errorf("a was stopped and is %q", got)
	}
}

// counting notes each change that is saved.
type counting struct {
	persistence.DesiredAgentRepository
	all *[]persistence.DesiredChange
}

func (c counting) Change(ctx context.Context, change persistence.DesiredChange) error {
	*c.all = append(*c.all, change)
	return c.DesiredAgentRepository.Change(ctx, change)
}

// What belongs together is saved in one step: whatever ends the daemon, no agent is
// in a team that is not there, or in none.
func TestATeamChangesInOneStep(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	for _, name := range []string{"a", "b"} {
		p.start(r, SpawnSpec{Name: name, Team: "crew"})
	}
	var all []persistence.DesiredChange
	r.mu.Lock()
	r.desiredRepo = counting{r.desiredRepo, &all}
	r.mu.Unlock()
	saved := func(what, want string, do func() error) {
		t.Helper()
		r.mu.Lock()
		all = nil
		r.mu.Unlock()
		if err := do(); err != nil {
			t.Fatal(err)
		}
		r.mu.Lock()
		defer r.mu.Unlock()
		got := ""
		for _, c := range all {
			got += fmt.Sprintf("%d agents %d teams, away %v;", len(c.SaveAgents), len(c.SaveTeams), c.RemoveTeams)
		}
		if got != want {
			t.Errorf("%s: %s, want %s", what, got, want)
		}
	}
	member := func(name, team string) func() error {
		return func() error { _, err := r.JoinTeam(name, team, "guest", ""); return err }
	}
	saved("the first one joins", "1 agents 1 teams, away [];", member("a", "crew"))
	saved("another one", "1 agents 0 teams, away [];", member("b", "crew"))
	saved("once more", "", member("b", "crew"))
	saved("a guest", "1 agents 1 teams, away [];", member("b", "others"))
	saved("a new name", "2 agents 1 teams, away [crew];", func() error { return r.UpdateTeam("crew", "crew 2", "") })
	saved("a new name for the team of a guest", "1 agents 1 teams, away [others];", func() error { return r.UpdateTeam("others", "others 2", "") })
	p.same(p.next(), map[string]string{"crew 2": "hub:a guest, b guest", "others 2": "hub:b guest"})
	saved("deleted", "1 agents 0 teams, away [others 2];", func() error { return r.DeleteTeam("", "others 2") })
	saved("the agent gets a new name", "1 agents 0 teams, away [];", func() error { return r.Rename(Doer{}, "a", "c") })
	p.same(p.next(), map[string]string{"crew 2": "hub:b guest, c guest"})
}

// The version before this one saved no teams, and of the memberships only the role
// in the agent's own team. Both read what the other wrote.
func TestTheTeamsOfTheVersionBefore(t *testing.T) {
	p := newPlace(t)
	at := time.Now().Add(-time.Hour).UTC().Truncate(time.Second)
	row := func(name, spec string) *persistence.DesiredAgent {
		return &persistence.DesiredAgent{AgentID: uuid.NewString(), Name: name, Spec: []byte(spec), CreatedAt: at}
	}
	if err := p.store.DesiredAgents().Change(context.Background(), persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{
		row("a", `{"agent":"claude-code","team":"crew","role":"worker","member":"orchestrator","home":"a"}`),
		row("b", `{"agent":"claude-code","team":"crew","role":"worker","home":"b"}`),
	}}); err != nil {
		t.Fatal(err)
	}
	for _, r := range []*Runtime{p.next(), p.next()} {
		p.same(r, map[string]string{"crew": "hub:a orchestrator"})
		if m := r.ListMemberships("a", "")[0]; !m.JoinedAt.Equal(at) {
			t.Errorf("a joined at %s", m.JoinedAt)
		}
	}
	r := p.next()
	join(t, r, "b", "crew", "tester", "")
	join(t, r, "b", "others", "guest", "")
	rows, err := p.store.DesiredAgents().List(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if want := map[string]string{"a": `"member":"orchestrator"`, "b": `"member":"tester"`}[row.Name]; !strings.Contains(string(row.Spec), want) {
			t.Errorf("the version before reads %s, want %s", row.Spec, want)
		}
	}
}

// Agenity keeps its own text for a team up to date, and leaves one alone that a
// person wrote or changed.
func TestTheTextOfATeam(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	p.start(r, SpawnSpec{Name: "a", Team: "crew"})
	join(t, r, "a", "crew", "tester", "")
	r.Close() // the first daemon writes no more
	second := p.next()
	text := func() string {
		t.Helper()
		second.materializeTeamCanon("crew")
		_, text, err := second.TeamText("crew")
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	own := text()
	if !strings.Contains(own, "claude-code") || !strings.Contains(own, "tester") {
		t.Errorf("who waits is not named in full: %s", own)
	}
	join(t, second, "a", "crew", "scribe", "")
	if now := text(); !strings.Contains(now, "scribe") {
		t.Errorf("not up to date: %s", now)
	}
	// Who reads it while Agenity writes it gets all of it.
	var writes sync.WaitGroup
	writes.Go(func() {
		for range 300 {
			second.materializeTeamCanon("crew")
		}
	})
	for range 300 {
		if _, now, err := second.TeamText("crew"); err != nil || !strings.HasSuffix(now, teamTextEnd+"\n") {
			t.Errorf("somebody reads %q, %v", now, err)
			break
		}
	}
	writes.Wait()
	for _, theirs := range []string{"Be kind.\n", "Be kind.\n\n" + own} {
		if err := second.SetTeamText("crew", theirs); err != nil {
			t.Fatal(err)
		}
		if now := text(); !strings.HasPrefix(now, "Be kind.") {
			t.Errorf("a person wrote %q, and now it is %q", theirs, now)
		}
	}
	// Also when she writes it while Agenity replaces its own.
	for range 100 {
		if err := second.SetTeamText("crew", ""); err != nil {
			t.Fatal(err)
		}
		var all sync.WaitGroup
		for range 4 {
			all.Go(func() { second.materializeTeamCanon("crew") })
		}
		if err := second.SetTeamText("crew", "Be kind."); err != nil {
			t.Fatal(err)
		}
		all.Wait()
		if _, now, err := second.TeamText("crew"); err != nil || now != "Be kind." {
			t.Fatalf("it is %q, %v", now, err)
		}
	}
	if err := second.SetTeamText("crew", ""); err != nil {
		t.Fatal(err)
	}
	if now := text(); !strings.Contains(now, "scribe") {
		t.Errorf("after the person's text is gone: %q", now)
	}
}

// notes writes what claude-code would, when it is in the conversation named to.
func (p *place) notes(r *Runtime, info *SessionInfo, to string) {
	p.t.Helper()
	r.mu.Lock()
	d := r.desired[info.AgentID]
	start := d.start
	r.mu.Unlock()
	p.links(info, start+"/"+to)
}

func (p *place) links(info *SessionInfo, to string) {
	p.t.Helper()
	at := filepath.Join(info.AgentHomeDir, ".agenity", info.AgentID)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		p.t.Fatal(err)
	}
	_ = os.Remove(at)
	if err := os.Symlink(to, at); err != nil {
		p.t.Fatal(err)
	}
}

func talkOf(r *Runtime, name string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.wantedLocked(name).conversation
}

// After /clear an agent is in a new conversation. The next daemon goes on with that
// one, and so does the target of a handoff.
func TestTheConversationAfterClear(t *testing.T) {
	p := newPlace(t)
	first := p.daemon()
	agents := map[string]*SessionInfo{}
	for _, name := range []string{"killed", "restarted", "empty", "from", "to"} {
		agents[name] = p.start(first, SpawnSpec{Name: name})
		p.talked(agents[name])
	}
	now := map[string]string{}
	clear := func(r *Runtime, name string) {
		t.Helper()
		now[name] = uuid.NewString()
		p.notes(r, agents[name], now[name])
		if name != "empty" {
			after := *agents[name]
			after.ClaudeUUID = now[name]
			p.talked(&after)
		}
	}
	for name := range agents {
		clear(first, name)
	}
	for _, info := range first.List() {
		if info.ClaudeUUID != now[info.Name] {
			t.Errorf("the dashboard shows %s in %s, want %s", info.Name, info.ClaudeUUID, now[info.Name])
		}
	}
	before := now["killed"]
	clear(first, "killed")
	if !first.InConversation(now["killed"]) || first.InConversation(before) {
		t.Error("nobody knows who is in the new conversation")
	}
	again, err := first.StartFresh("restarted") // begins a new one, and /clear another
	if err != nil || again.Resumed || again.ClaudeUUID == now["restarted"] {
		t.Fatalf("restarted goes on with %+v, %v", again, err)
	}
	agents["restarted"] = again
	clear(first, "restarted")
	clear(first, "from")
	taken, err := first.Handoff(Doer{}, "from", "to")
	if err != nil || taken.ClaudeUUID != now["from"] {
		t.Fatalf("to goes on with %+v, %v", taken, err)
	}
	// Nothing of it was seen by the daemon that ends.
	clear(first, "killed")
	agents["to"] = taken
	clear(first, "to")

	second := p.daemon()
	comeBack(t, second, 4)
	for name, want := range map[string]string{"killed": now["killed"], "restarted": now["restarted"], "to": now["to"]} {
		starts := p.starts(name, map[string]int{"killed": 2}[name]+map[string]int{"restarted": 3, "to": 3}[name])
		if last := starts[len(starts)-1]; !strings.Contains(last, "--resume "+want) {
			t.Errorf("%s was started with %s, want %s", name, last, want)
		}
	}
	// Not the one before it: it was cleared.
	starts := p.starts("empty", 2)
	if last := starts[len(starts)-1]; strings.Contains(last, "--resume") || strings.Contains(last, agents["empty"].ClaudeUUID) {
		t.Errorf("empty was started with %s", last)
	}
}

// An agent can write into its note what it likes. It gets nothing with that but
// another conversation of its own.
func TestANoteThatIsForged(t *testing.T) {
	p := newPlace(t)
	r := p.daemon()
	a := p.start(r, SpawnSpec{Name: "a"})
	b := p.start(r, SpawnSpec{Name: "b"})
	p.talked(a)
	p.talked(b)
	r.mu.Lock()
	start, startOfB := r.desired[a.AgentID].start, r.desired[b.AgentID].start
	r.mu.Unlock()
	if start == "" || start == startOfB {
		t.Fatalf("the starts are %q and %q", start, startOfB)
	}
	for what, to := range map[string]string{
		"the conversation of b": start + "/" + b.ClaudeUUID,
		"the start of b":        startOfB + "/" + uuid.NewString(),
		"no start":              uuid.NewString(),
		"no ID":                 start + "/latest",
		"a way out":             start + "/../../../../b/.claude/projects/x/" + uuid.NewString(),
		"itself":                a.AgentID,
	} {
		p.links(a, to)
		r.followTalks()
		if got := talkOf(r, "a"); got != a.ClaudeUUID {
			t.Errorf("%s: a is in %s", what, got)
		}
	}
	// A folder that leads into the home of b, where b's own note lies.
	p.notes(r, b, b.ClaudeUUID)
	if err := errors.Join(os.RemoveAll(filepath.Join(a.AgentHomeDir, ".agenity")), os.Symlink(filepath.Join(b.AgentHomeDir, ".agenity"), filepath.Join(a.AgentHomeDir, ".agenity"))); err != nil {
		t.Fatal(err)
	}
	r.followTalks()
	if got := talkOf(r, "a"); got != a.ClaudeUUID {
		t.Errorf("through the folder of b, a is in %s", got)
	}
	// One that nobody has: it is looked for in the home of a only.
	stranger := uuid.NewString()
	after := *b
	after.ClaudeUUID = stranger
	p.talked(&after)
	if err := os.Remove(filepath.Join(a.AgentHomeDir, ".agenity")); err != nil {
		t.Fatal(err)
	}
	p.notes(r, a, stranger)
	second := p.daemon()
	comeBack(t, second, 2)
	starts := p.starts("a", 2)
	if last := starts[len(starts)-1]; strings.Contains(last, "--resume") {
		t.Errorf("a was started with %s", last)
	}
}

// hookOf is the command in the settings that claude-code gets.
func hookOf(t *testing.T, settings string) string {
	t.Helper()
	var s struct {
		Hooks struct {
			SessionStart []struct {
				Hooks []struct {
					Type, Command string
					Timeout       int
				}
			}
		}
	}
	if err := json.Unmarshal([]byte(settings), &s); err != nil || len(s.Hooks.SessionStart) != 1 || len(s.Hooks.SessionStart[0].Hooks) != 1 || s.Hooks.SessionStart[0].Hooks[0].Type != "command" {
		t.Fatalf("%s, %v", settings, err)
	}
	// claude-code waits with the next message until the note is written, and no longer than
	// this. Then it goes on in a conversation that Agenity does not know.
	if limit := s.Hooks.SessionStart[0].Hooks[0].Timeout; limit < 60 {
		t.Errorf("on a machine that is busy the note has only %d seconds", limit)
	}
	return s.Hooks.SessionStart[0].Hooks[0].Command
}

// The command that claude-code runs, as it runs it. With a shared home nothing is
// written into it. An agent with settings of its own keeps those.
func TestClaudeCodeNotesItsConversation(t *testing.T) {
	r, err := New(filepath.Join(t.TempDir(), "it's here"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	r.containerRuntime = &BareExecRuntime{}
	home, d := t.TempDir(), &desired{id: uuid.NewString(), home: "a", spec: SpawnSpec{Name: "a", AgentSlug: "claude-code"}}
	d.start = uuid.NewString()
	r.mu.Lock()
	r.desired = map[string]*desired{d.id: d}
	r.mu.Unlock()
	args := r.notesTalk(d, talk{start: d.start}, home)
	if len(args) != 2 || args[0] != "--settings" {
		t.Fatalf("%q", args)
	}
	for _, line := range []string{
		`{"session_id":"%s","transcript_path":"/x/\"session_id\":\"y\"","source":"startup"}`,
		`{"source": "clear", "session_id": "%s", "cwd": "/tmp/a b"}`,
	} {
		id := uuid.NewString()
		cmd := exec.Command("sh", "-c", hookOf(t, args[1]))
		cmd.Stdin = strings.NewReader(fmt.Sprintf(line, id))
		if out, err := cmd.CombinedOutput(); err != nil || len(out) != 0 {
			t.Fatalf("it says %q, %v", out, err)
		}
		r.followTalks()
		if got := talkOf(r, "a"); got != id {
			t.Errorf("it is in %q, want %s", got, id)
		}
	}
	if left, err := os.ReadDir(home); err != nil || len(left) != 0 {
		t.Errorf("in the home of the person lies %v, %v", left, err)
	}
	for _, own := range [][]string{{"--settings", "x.json"}, {"--settings=x.json"}} {
		if args := r.notesTalk(d, talk{start: d.start, args: own}, home); args != nil {
			t.Errorf("beside %q it gets %q", own, args)
		}
	}
	// Where the note cannot be written, claude-code starts all the same.
	if err := os.RemoveAll(r.stateDir); err != nil {
		t.Fatal(err)
	}
	write(t, r.stateDir, "")
	cmd := exec.Command("sh", "-c", hookOf(t, args[1]))
	cmd.Stdin = strings.NewReader(`{"session_id":"` + uuid.NewString() + `"}`)
	if err := cmd.Run(); err != nil {
		t.Error(err)
	}
}
