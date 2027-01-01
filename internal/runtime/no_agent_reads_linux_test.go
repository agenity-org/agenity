package runtime

import (
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// keeping says that Agenity keeps something that no agent may read, until it is told that it does not.
func (m *movers) keeping() *atomic.Bool {
	is := &atomic.Bool{}
	is.Store(true)
	m.r.KeepsFromAgents(func() Kept {
		if !is.Load() {
			return Kept{}
		}
		return Kept{What: "the keys of the house", Then: "Then nobody gets in."}
	})
	return is
}

// far starts an agent in the cluster.
func (m *movers) far(name string) *SessionInfo {
	m.t.Helper()
	info, s, err := m.r.Spawn(SpawnSpec{Name: name, AgentSlug: "claude-code", Where: "kubernetes", RepoURL: m.git, ClaudeTokenID: "work", Team: "crew", ByPerson: true})
	if err != nil {
		m.t.Fatal(err)
	}
	m.shows(s, "bypass permissions on")
	return info
}

// refused says that err is this question, and that name did not start.
func (m *movers) refused(how string, err error, name string, now bool) {
	m.t.Helper()
	no := (*CouldRead)(nil)
	if !errors.As(err, &no) || no.Now != now {
		m.t.Errorf("%s: %v", how, err)
	}
	if info := infoOf(m.r, name); info != nil && info.Where == "" && !info.Exited {
		m.t.Errorf("%s: %s runs beside Agenity", how, name)
	}
}

// An installation in one container, with a cluster. While Agenity keeps something that no agent may read, no agent gets
// another one beside Agenity, whatever it says. A person does, after they have read what it can read there. While Agenity
// uses it nobody does, and Agenity does not use it while one is there.
func TestNoAgentStartsOneThatCouldReadWhatNoneMay(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	boss := m.far("boss")
	keeps := m.keeping()
	by := Caller{ID: boss.AgentID, Name: "boss"}
	for how, spec := range map[string]SpawnSpec{
		"it says here": {Where: here, ClaudeTokenID: "work"},
		"with a subscription nobody signed in there":  {ClaudeTokenID: "newest"},
		"it says that a person wants it and reads it": {Where: here, ClaudeTokenID: "work", ByPerson: true, Anyway: true, Lets: LetsRead},
	} {
		spec.Name, spec.AgentSlug, spec.Team = "eve", "claude-code", "crew"
		_, _, err := m.r.SpawnFor(by, spec)
		m.refused(how, err, "eve", false)
	}
	if info, s, err := m.r.SpawnFor(by, SpawnSpec{Name: "ann", AgentSlug: "claude-code", Team: "crew", ClaudeTokenID: "work"}); err != nil || info.Where != "kubernetes" {
		t.Fatalf("a helper with a container of its own: %+v, %v", info, err)
	} else {
		m.shows(s, "bypass permissions on")
	}
	if err := m.r.begin(usedModel{program: "claude-code"}, nil); err == nil || !strings.Contains(err.Error(), "the keys of the house") {
		t.Errorf("agents that measure a skill work here: %v", err)
	}

	persons := SpawnSpec{Name: "bob", AgentSlug: "claude-code", Team: "crew", Cwd: m.clones("bob"), ClaudeTokenID: "work", ByPerson: true, Anyway: true}
	_, _, err := m.r.Spawn(persons)
	m.refused("a person who has not read it", err, "bob", false)
	if no := (*CouldRead)(nil); errors.As(err, &no) {
		if says := no.ForPerson(); !strings.Contains(says, "it could read what Agenity keeps there: the keys of the house.") || !strings.HasSuffix(says, "You can start it here all the same. Then nobody gets in.") {
			t.Errorf("they read %q", says)
		}
	}

	over, err := m.r.StaysAlone()
	if err != nil {
		t.Fatal(err)
	}
	persons.Lets = LetsRead
	_, _, err = m.r.Spawn(persons)
	m.refused("while Agenity uses it", err, "bob", true)
	keeps.Store(false) // what it uses is not on the disk any more, and still in its memory
	_, _, err = m.r.Spawn(persons)
	m.refused("while Agenity uses the last one", err, "bob", true)
	keeps.Store(true)
	over()
	over() // counts once
	_, s, err := m.r.Spawn(persons)
	if err != nil {
		t.Fatalf("a person who has read it: %v", err)
	}
	m.shows(s, "bypass permissions on")
	if over, err := m.r.StaysAlone(); err == nil || !strings.Contains(err.Error(), "bob") {
		over()
		t.Errorf("Agenity uses it beside bob: %v", err)
	}
	if m.r.AgentsAreContained() {
		t.Error("bob is contained")
	}
	if err := m.r.StopNow(itDoes, "bob", true); err != nil {
		t.Fatal(err)
	}
	until(t, "bob is gone", func() bool { return infoOf(m.r, "bob") == nil })
	_, err = m.r.StartNow(itDoes, "bob", true, true)
	m.refused("the yes was for one start", err, "bob", false)

	keeps.Store(false)
	if _, s, err := m.r.SpawnFor(by, SpawnSpec{Name: "eve", AgentSlug: "claude-code", Team: "crew", Where: here, ClaudeTokenID: "work"}); err != nil {
		t.Errorf("nothing is kept any more: %v", err)
	} else {
		m.shows(s, "bypass permissions on")
	}
}

// Who ran beside Agenity stays when somebody starts it anew without having read that, and waits after a start of Agenity.
// It comes back when a person has read it, or when nothing is kept any more.
func TestWhoRanThereWaitsAfterAStartOfAgenity(t *testing.T) {
	m := newMovers(t)
	m.works("ada", m.clones("ada"))
	m.works("bob", m.clones("bob"))
	m.keeping()
	was := infoOf(m.r, "ada").ID
	for how, err := range map[string]error{
		"a new start": errOf(m.r.Restart(itDoes, "ada")),
		"a hand-off":  errOf(m.r.Handoff(itDoes, "bob", "ada")),
	} {
		if !errors.As(err, new(*CouldRead)) {
			t.Errorf("%s: %v", how, err)
		}
	}
	if now := infoOf(m.r, "ada"); now == nil || now.ID != was || now.Exited || infoOf(m.r, "bob") == nil {
		t.Fatalf("they do not run on: %+v", now)
	}
	info, err := m.r.RestartNow(itDoes, "ada", true, LetsRead)
	if err != nil || info.ID == was {
		t.Fatalf("a person who has read it: %v", err)
	}

	m.r.Shutdown(5 * time.Second)
	m.starts(false)
	keeps := m.keeping()
	bring(t, m.r)
	waits := func(name string) func() bool {
		return func() bool {
			is := waiting(m.r, name)
			return is != nil && strings.Contains(is.Reason, "the keys of the house")
		}
	}
	until(t, "ada waits and says why", waits("ada"))
	until(t, "bob waits and says why", waits("bob"))
	if over, err := m.r.StaysAlone(); err == nil { // they come back by themselves, so they count
		over()
		t.Error("Agenity uses it, and two wait to come back")
	}
	if _, err := m.r.StartNow(itDoes, "ada", true, false, LetsRead); err != nil {
		t.Fatal(err)
	}
	s, _ := m.r.Get("ada")
	m.shows(s, "bypass permissions on")
	if !waits("bob")() {
		t.Error("a yes to ada counts for bob")
	}
	keeps.Store(false)
	m.r.TriesWaiting()
	until(t, "bob is back", func() bool { return infoOf(m.r, "bob") != nil })
}

// One in the cluster comes back beside Agenity when a person has read what it can read there, and else not: not by a choice
// of theirs without that, and not by itself because its subscription is used up.
func TestNobodyComesBackBesideAgenityByItself(t *testing.T) {
	m := newMovers(t)
	m.signsIn(m.r, "work", "max")
	m.far("ada")
	m.says("ada", "remember pear", "noted")
	keeps := m.keeping()
	was := m.one("ada").id

	err := m.r.MoveTo("ada", here)
	m.refused("a person who has not read it", err, "ada", false)
	if _, err := m.r.HandOverNow("work"); !errors.As(err, new(*CouldRead)) {
		t.Errorf("it hands over: %v", err)
	}
	all := m.r.rooms(time.Now())
	m.r.mu.Lock()
	goes := m.r.handsOverLocked(m.r.wantedLocked("ada"), all, false)
	m.r.mu.Unlock()
	if goes != nil {
		t.Errorf("a full subscription brings it back: %+v", goes.To)
	}
	for range 5 {
		m.look()
	}
	if d := m.one("ada"); d.id != was || d.shift != nil || d.spec.Where != "kubernetes" || d.state != stateRuns {
		t.Fatalf("it does not work on there: %+v in %q", d.shift, d.spec.Where)
	}

	// Something is kept only now that it is on its way. What runs goes on, and the way ends.
	keeps.Store(false)
	if err := m.r.MoveTo("ada", here); err != nil {
		t.Fatal(err)
	}
	keeps.Store(true)
	m.looks("it stays where it is", func() bool { return m.one("ada").shift == nil })
	if d := m.one("ada"); d.spec.Where != "kubernetes" || infoOf(m.r, "ada") == nil {
		t.Fatalf("it is in %q", d.spec.Where)
	}

	if err := m.r.MoveTo("ada", here, LetsRead); err != nil {
		t.Fatal(err)
	}
	m.looks("it is back", m.settled("ada", ""))
	m.says("ada", "what do you know", "ada knows [pear]")
	if err := m.r.ContinueWith("ada", Onto{Choice{"claude-code", haiku}, "work"}, false); !errors.As(err, new(*CouldRead)) || m.one("ada").shift != nil {
		t.Errorf("the next one with another model starts beside Agenity: %v", err)
	}
}

func errOf[T any](_ T, err error) error { return err }
