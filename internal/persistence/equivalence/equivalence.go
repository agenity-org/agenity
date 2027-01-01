// Package equivalence runs the chepherd v0.9.2 persistence test suite
// against any persistence.Store implementation. The same assertions
// run against the SQLite + PostgreSQL backends, so a divergence in
// driver semantics surfaces immediately as a test failure on the
// non-conforming backend.
//
// Backends invoke this from their _test.go files via:
//
//	func TestEquivalence(t *testing.T) {
//	    store := openMyBackend(t)
//	    equivalence.RunAll(t, store)
//	}
//
// Refs #208.
package equivalence

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

// RunAll executes the full equivalence suite against the given Store.
// Each Repository contract is exercised with the same assertions; a
// backend that diverges from SQLite's behavior fails here.
func RunAll(t *testing.T, store persistence.Store) {
	t.Helper()
	t.Run("Sessions", func(t *testing.T) { sessions(t, store.Sessions()) })
	t.Run("Keychain", func(t *testing.T) { keychain(t, store.Keychain()) })
	t.Run("AuthSecrets", func(t *testing.T) { authSecrets(t, store.AuthSecrets()) })
	t.Run("Events", func(t *testing.T) { events(t, store.Events()) })
	t.Run("Accounts", func(t *testing.T) { accounts(t, store.Accounts()) })
	t.Run("Templates", func(t *testing.T) { templates(t, store.Templates()) })
	t.Run("Grants", func(t *testing.T) { grants(t, store.Grants()) })
	t.Run("Tasks", func(t *testing.T) { tasks(t, store.Tasks()) })
	t.Run("PushConfigs", func(t *testing.T) { pushConfigs(t, store.PushConfigs()) })
	t.Run("AgentCards", func(t *testing.T) { agentCards(t, store.AgentCards()) })
	t.Run("Skills", func(t *testing.T) { skills(t, store.Skills()) })
	t.Run("Agents", func(t *testing.T) { agents(t, store.Agents()) })
	t.Run("Canon", func(t *testing.T) { canon(t, store.Canon()) })
	t.Run("DesiredAgents", func(t *testing.T) { desiredAgents(t, store.DesiredAgents()) })
	t.Run("Answers", func(t *testing.T) { answers(t, store.Channels()) })
	t.Run("Ledger", func(t *testing.T) { ledger(t, store.Ledger()) })
	t.Run("Automations", func(t *testing.T) { automations(t, store.Automations()) })
	t.Run("Plans", func(t *testing.T) { plans(t, store.Plans()) })
	t.Run("Rules", func(t *testing.T) { rules(t, store.Rules()) })
	t.Run("Tellings", func(t *testing.T) { tellings(t, store.Ledger(), store.Tellings()) })
	t.Run("Inbox", func(t *testing.T) { inbox(t, store.Inbox()) })
	t.Run("Library", func(t *testing.T) { library(t, store.Library()) })
	t.Run("ProjectPeople", func(t *testing.T) { projectPeople(t, store.ProjectPeople()) })
	t.Run("Memory", func(t *testing.T) { memory(t, store.Memory()) })
	t.Run("Conversations", func(t *testing.T) { talks(t, store.Conversations()) })
	t.Run("Outbox", func(t *testing.T) { outbox(t, store.Memory()) })
	t.Run("Steps", func(t *testing.T) { steps(t, store.Memory()) })
	t.Run("Sources", func(t *testing.T) { sources(t, store.Sources()) })
	t.Run("History", func(t *testing.T) { history(t, store.History(), store.Ledger()) })
}

func sessions(t *testing.T, r persistence.SessionRepository) {
	ctx := context.Background()
	got, _ := r.Get(ctx, "sess-eq")
	if len(got) != 0 {
		t.Errorf("Get missing = %v, want empty", got)
	}
	want := map[string]any{"band": "trusted", "count": float64(7)}
	if err := r.Save(ctx, "sess-eq", want); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, _ = r.Get(ctx, "sess-eq")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Get = %v, want %v", got, want)
	}
	ids, _ := r.List(ctx)
	if len(ids) != 1 || ids[0] != "sess-eq" {
		t.Errorf("List = %v, want [sess-eq]", ids)
	}
	_ = r.Delete(ctx, "sess-eq")
}

func keychain(t *testing.T, r persistence.KeychainRepository) {
	ctx := context.Background()
	if err := r.Set(ctx, "EQ_KEY", "val"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	v, _ := r.Get(ctx, "EQ_KEY")
	if v != "val" {
		t.Errorf("Get = %q, want val", v)
	}
	_ = r.Delete(ctx, "EQ_KEY")
}

func authSecrets(t *testing.T, r persistence.AuthSecretRepository) {
	ctx := context.Background()
	if err := r.Save(ctx, "eq-hs256", []byte("k"), "HS256"); err != nil {
		t.Fatalf("Save: %v", err)
	}
	s, err := r.Get(ctx, "eq-hs256")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if s.Algorithm != "HS256" || string(s.Key) != "k" {
		t.Errorf("Get = %v, want HS256/k", s)
	}
}

func events(t *testing.T, r persistence.EventRepository) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	if err := r.Append(ctx, persistence.Event{
		ID: "eq-e1", Kind: "spawn", Actor: "operator", Timestamp: now,
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}
	if err := r.Append(ctx, persistence.Event{
		ID: "eq-e2", Kind: "a2a", Timestamp: now.Add(time.Second),
		A2AMethod: "message/send", CallerOrg: "org-Z",
	}); err != nil {
		t.Fatalf("Append e2: %v", err)
	}
	es, _ := r.List(ctx, persistence.EventListOpts{Kinds: []string{"a2a"}})
	if len(es) != 1 || es[0].A2AMethod != "message/send" || es[0].CallerOrg != "org-Z" {
		t.Errorf("List kind=a2a = %v", es)
	}
}

func accounts(t *testing.T, r persistence.AccountRepository) {
	ctx := context.Background()
	a := &persistence.Account{ID: "eq-acc", Class: "anthropic", Label: "x"}
	if err := r.Save(ctx, a); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := r.Get(ctx, "eq-acc")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Class != "anthropic" || got.Label != "x" {
		t.Errorf("Get = %+v", got)
	}
}

func templates(t *testing.T, r persistence.TemplateRepository) {
	ctx := context.Background()
	tmpl := &persistence.Template{
		ID: "eq-tmpl", Name: "n", Description: "d",
		Body:     []byte("yaml: data"),
		Metadata: []byte(`{"icon":"PlusCircle","slots":[]}`),
	}
	if err := r.Save(ctx, tmpl); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := r.Get(ctx, "eq-tmpl")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Name != "n" || string(got.Body) != "yaml: data" {
		t.Errorf("Get = %+v", got)
	}
	// Metadata round-trips intact (semantic-JSON compare so PostgreSQL
	// JSONB whitespace normalization doesn't false-fail).
	assertJSONEqual(t, got.Metadata, []byte(`{"icon":"PlusCircle","slots":[]}`),
		"Template.Metadata")
}

func grants(t *testing.T, r persistence.RBACGrantRepository) {
	ctx := context.Background()
	g := &persistence.Grant{
		ID:          "eq-grant",
		GranterOrg:  "org-X",
		GranteeOrg:  "org-Y",
		Scope:       persistence.GrantScope{Type: "workspace", WorkspaceID: "ws-1"},
		Permissions: []string{"call_agent", "read_agent_card"},
		RateLimit:   &persistence.GrantRateLimit{CallsPerMinute: 100, CallsPerDay: 10000},
		Accepted:    true,
		CreatedBy:   "operator",
	}
	if err := r.Save(ctx, g); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := r.Get(ctx, "eq-grant")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.GranterOrg != "org-X" || got.Scope.Type != "workspace" ||
		got.RateLimit == nil || got.RateLimit.CallsPerMinute != 100 {
		t.Errorf("Get = %+v", got)
	}
	if !reflect.DeepEqual(got.Permissions, []string{"call_agent", "read_agent_card"}) {
		t.Errorf("permissions = %v", got.Permissions)
	}
}

func tasks(t *testing.T, r persistence.TaskRepository) {
	ctx := context.Background()
	tk := &persistence.Task{
		ID: "eq-task", RunnerSID: "runner-1", State: "WORKING", Method: "message/send",
		InputBlob: []byte(`{"msg":"hi"}`),
	}
	if err := r.Save(ctx, tk); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := r.Get(ctx, "eq-task")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.State != "WORKING" || string(got.InputBlob) != `{"msg":"hi"}` {
		t.Errorf("Get = %+v", got)
	}
	listed, _ := r.List(ctx, persistence.TaskListOpts{RunnerSID: "runner-1"})
	if len(listed) != 1 {
		t.Errorf("List runner = %d, want 1", len(listed))
	}
}

func pushConfigs(t *testing.T, r persistence.PushNotificationConfigRepository) {
	ctx := context.Background()
	c := &persistence.PushNotificationConfig{
		ID: "eq-push", TaskID: "task-1", URL: "https://example/hook",
		SigningKey: []byte("hmac"),
		Filters:    []string{"state:COMPLETED"},
	}
	if err := r.Save(ctx, c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := r.Get(ctx, "eq-push")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.URL != "https://example/hook" || string(got.SigningKey) != "hmac" ||
		len(got.Filters) != 1 || got.Filters[0] != "state:COMPLETED" {
		t.Errorf("Get = %+v", got)
	}
}

func agentCards(t *testing.T, r persistence.AgentCardRepository) {
	ctx := context.Background()
	body := []byte(`{"name":"eq-card","capabilities":{"streaming":true}}`)
	c := &persistence.AgentCard{
		SID: "eq-sid", Name: "eq-card", Body: body, PublicVisibility: true,
		SyncedAt: time.Now().UTC().Truncate(time.Second),
	}
	if err := r.Save(ctx, c); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := r.Get(ctx, "eq-sid")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !got.PublicVisibility || string(got.Body) != string(body) {
		t.Errorf("Get = %+v", got)
	}
	public, _ := r.List(ctx, persistence.AgentCardListOpts{PublicOnly: true})
	if len(public) != 1 {
		t.Errorf("List PublicOnly = %d, want 1", len(public))
	}
}

func skills(t *testing.T, r persistence.SkillRepository) {
	ctx := context.Background()
	s := &persistence.Skill{
		ID: "eq-tdd", Name: "tdd", DefaultBody: "Test first.",
		OverrideBody: "Test first and assert on behavior.",
		ReadOnly:     false, Source: "upstream", Path: "/skills/tdd", SortOrder: 10,
		Metadata: []byte(`{"icon":"Beaker","tags":["test"]}`),
	}
	if err := r.Save(ctx, s); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := r.Get(ctx, "eq-tdd")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.OverrideBody != "Test first and assert on behavior." || got.SortOrder != 10 {
		t.Errorf("Get = %+v", got)
	}
	assertJSONEqual(t, got.Metadata, []byte(`{"icon":"Beaker","tags":["test"]}`),
		"Skill.Metadata")
	all, _ := r.List(ctx, persistence.SkillListOpts{})
	if len(all) != 1 {
		t.Errorf("List = %d, want 1", len(all))
	}
}

func agents(t *testing.T, r persistence.AgentRepository) {
	ctx := context.Background()
	a := &persistence.Agent{
		ID: "eq-agent", Type: "claude-code", Label: "alice",
		RoleID:           "full-stack-developer",
		CreatorAccount:   "acc-1",
		OwnedSkills:      []string{"tdd", "code-review"},
		OwnedSkillsScope: map[string]string{"tdd": "all"},
		Sessions:         []persistence.SessionRef{{SessionID: "s-1", AttachedAt: time.Now().UTC().Truncate(time.Second)}},
		Metadata:         []byte(`{"pvc_handle":"pvc-eq"}`),
	}
	if err := r.Save(ctx, a); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := r.Get(ctx, "eq-agent")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Type != "claude-code" || got.OwnedSkillsScope["tdd"] != "all" ||
		len(got.OwnedSkills) != 2 || len(got.Sessions) != 1 {
		t.Errorf("Get = %+v", got)
	}
	assertJSONEqual(t, got.Metadata, []byte(`{"pvc_handle":"pvc-eq"}`),
		"Agent.Metadata")
}

func canon(t *testing.T, r persistence.CanonRepository) {
	ctx := context.Background()
	// Empty.
	got, err := r.Get(ctx)
	if err != nil {
		t.Fatalf("Get empty: %v", err)
	}
	if got != nil {
		t.Errorf("Get empty = %v, want nil", got)
	}
	// Save v1.
	v1, err := r.Save(ctx, "first body", "operator", "v1")
	if err != nil {
		t.Fatalf("Save v1: %v", err)
	}
	if v1.Version != 1 || v1.Body != "first body" {
		t.Errorf("v1 = %+v", v1)
	}
	// Save v2 — replaces current.
	v2, err := r.Save(ctx, "second body", "operator", "v2")
	if err != nil {
		t.Fatalf("Save v2: %v", err)
	}
	if v2.Version <= v1.Version {
		t.Errorf("v2.Version=%d not > v1.Version=%d", v2.Version, v1.Version)
	}
	got, _ = r.Get(ctx)
	if got.Version != v2.Version || got.Body != "second body" {
		t.Errorf("Get current = %+v", got)
	}
	// History returns v1 only (v2 is current).
	hist, err := r.History(ctx, 10)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(hist) != 1 || hist[0].Version != v1.Version {
		t.Errorf("History = %+v", hist)
	}
	// Rollback to v1.
	rolled, err := r.Rollback(ctx, v1.Version, "operator")
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rolled.Version != v1.Version || rolled.Body != "first body" {
		t.Errorf("Rollback = %+v", rolled)
	}
	// Get now returns v1.
	got, _ = r.Get(ctx)
	if got.Version != v1.Version {
		t.Errorf("Get after Rollback = v%d, want v%d", got.Version, v1.Version)
	}
	// Rollback to missing version → error.
	if _, err := r.Rollback(ctx, 9999, "operator"); err == nil {
		t.Error("Rollback to missing: want error, got nil")
	}
}

// assertJSONEqual asserts that two JSON byte slices are SEMANTICALLY
// equal — i.e. they parse to deeply-equal Go values. SQLite TEXT
// columns round-trip bytes verbatim; PostgreSQL JSONB normalizes
// whitespace on storage (`{"a":1}` may come back as `{"a": 1}`).
// Equivalence assertions on Metadata round-trip must compare DATA,
// not BYTES, so SQLite + PostgreSQL backends both satisfy the same
// contract.
//
// Refs #208.
func assertJSONEqual(t *testing.T, got, want []byte, label string) {
	t.Helper()
	var gotV, wantV any
	if err := json.Unmarshal(got, &gotV); err != nil {
		t.Errorf("%s: got is not valid JSON (%v): %q", label, err, string(got))
		return
	}
	if err := json.Unmarshal(want, &wantV); err != nil {
		t.Errorf("%s: want is not valid JSON (%v): %q", label, err, string(want))
		return
	}
	if !reflect.DeepEqual(gotV, wantV) {
		t.Errorf("%s: semantic JSON mismatch\n  got:  %s\n  want: %s",
			label, string(got), string(want))
	}
}

func desiredAgents(t *testing.T, r persistence.DesiredAgentRepository) {
	ctx := context.Background()
	at := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	agent := func(id, name string, after time.Duration) *persistence.DesiredAgent {
		return &persistence.DesiredAgent{AgentID: id, Name: name, Spec: []byte(`{"agent": "claude-code"}`), CreatedAt: at.Add(after)}
	}
	is := func(want string) {
		t.Helper()
		all, err := r.List(ctx)
		if err != nil {
			t.Fatalf("List: %v", err)
		}
		got := ""
		for _, a := range all {
			var spec map[string]any
			if err := json.Unmarshal(a.Spec, &spec); err != nil || spec["agent"] == nil {
				t.Errorf("spec of %s: %s %v", a.Name, a.Spec, err)
			}
			got += fmt.Sprintf("%s %s %v %s %d %s;", a.AgentID, a.Name, spec["agent"], a.ConversationID, a.Attempts, a.LastError)
			if !a.CreatedAt.After(at) {
				t.Errorf("%s was created %v", a.Name, a.CreatedAt)
			}
		}
		if got != want {
			t.Errorf("List = %q, want %q", got, want)
		}
	}
	changeOf := func(save *persistence.DesiredAgent, remove ...string) persistence.DesiredChange {
		c := persistence.DesiredChange{RemoveAgents: remove}
		if save != nil {
			c.SaveAgents = append(c.SaveAgents, save)
		}
		return c
	}
	change := func(save *persistence.DesiredAgent, remove ...string) {
		t.Helper()
		if err := r.Change(ctx, changeOf(save, remove...)); err != nil {
			t.Fatalf("Change: %v", err)
		}
	}
	is("")
	change(agent("2", "b", 2*time.Hour))
	change(agent("1", "a", time.Hour))
	is("1 a claude-code  0 ;2 b claude-code  0 ;")

	b := agent("2", "c", 9*time.Hour) // when it was created does not change
	b.Spec, b.ConversationID, b.Attempts, b.LastError = []byte(`{"agent": "qwen-code"}`), "talk", 2, "why"
	change(b)
	change(agent("3", "d", 3*time.Hour))
	is("1 a claude-code  0 ;2 c qwen-code talk 2 why;3 d claude-code  0 ;")

	// A name is free once its agent is gone, in one step.
	if err := r.Change(ctx, changeOf(agent("4", "a", 4*time.Hour))); err == nil {
		t.Error("two agents have one name")
	}
	change(agent("4", "a", 4*time.Hour), "1", "3", "nobody")
	is("2 c qwen-code talk 2 why;4 a claude-code  0 ;")

	// Two take each other's names.
	swapped := agent("4", "c", 4*time.Hour)
	c := *b
	c.Name = "a"
	if err := r.Change(ctx, persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{&c, swapped}}); err != nil {
		t.Fatal(err)
	}
	is("2 a qwen-code talk 2 why;4 c claude-code  0 ;")
	swapped.Name = "a"
	if err := r.Change(ctx, persistence.DesiredChange{SaveAgents: []*persistence.DesiredAgent{swapped, b}}); err != nil {
		t.Fatal(err)
	}

	// All of a change happens or nothing.
	if err := r.Change(ctx, changeOf(agent("5", "c", 5*time.Hour), "4")); err == nil {
		t.Error("two agents have one name")
	}
	is("2 c qwen-code talk 2 why;4 a claude-code  0 ;")

	// Teams, and in one step with their agents.
	teams := func(want string) {
		t.Helper()
		all, err := r.Teams(ctx)
		if err != nil {
			t.Fatalf("Teams: %v", err)
		}
		got := ""
		for _, team := range all {
			got += fmt.Sprintf("%s %s %s %s", team.Name, team.Topology, team.CanonPath, team.CreatedAt.UTC().Format("15:04"))
			if team.PausedAt != 0 || team.PausedBy != "" {
				got += fmt.Sprintf(" paused by %q at %d", team.PausedBy, team.PausedAt)
			}
			got += ";"
		}
		if got != want {
			t.Errorf("Teams = %q, want %q", got, want)
		}
	}
	teams("")
	crew := persistence.Team{Name: "crew", Topology: "mesh", CanonPath: "teams/crew/CLAUDE.md", CreatedAt: at}
	other := persistence.Team{Name: "a team", Topology: "hub", CanonPath: "/else/where.md", CreatedAt: at.Add(time.Hour)}
	if err := r.Change(ctx, persistence.DesiredChange{SaveTeams: []*persistence.Team{&crew, &other}}); err != nil {
		t.Fatal(err)
	}
	teams("a team hub /else/where.md 11:00;crew mesh teams/crew/CLAUDE.md 10:00;")
	crew.Topology, crew.CreatedAt = "custom", at.Add(9*time.Hour) // when it was created does not change
	crew.PausedAt, crew.PausedBy = 1_798_000_000_123, "ada"
	renamed := other
	renamed.Name = "b team"
	two := persistence.DesiredChange{
		SaveTeams: []*persistence.Team{&crew, &renamed}, RemoveTeams: []string{"a team", "nobody"},
		SaveAgents: []*persistence.DesiredAgent{agent("6", "e", 6*time.Hour), agent("7", "c", 7*time.Hour)},
	}
	if err := r.Change(ctx, two); err == nil {
		t.Error("two agents have one name")
	}
	teams("a team hub /else/where.md 11:00;crew mesh teams/crew/CLAUDE.md 10:00;")
	is("2 c qwen-code talk 2 why;4 a claude-code  0 ;")
	two.RemoveAgents = []string{"2", "4"}
	if err := r.Change(ctx, two); err != nil {
		t.Fatal(err)
	}
	teams(`b team hub /else/where.md 11:00;crew custom teams/crew/CLAUDE.md 10:00 paused by "ada" at 1798000000123;`)
	crew.PausedAt, crew.PausedBy = 0, ""
	if err := r.Change(ctx, persistence.DesiredChange{SaveTeams: []*persistence.Team{&crew}}); err != nil {
		t.Fatal(err)
	}
	teams("b team hub /else/where.md 11:00;crew custom teams/crew/CLAUDE.md 10:00;")
	is("6 e claude-code  0 ;7 c claude-code  0 ;")
	if err := r.Change(ctx, persistence.DesiredChange{RemoveAgents: []string{"6", "7"}, RemoveTeams: []string{"b team", "crew"}}); err != nil {
		t.Fatal(err)
	}
	teams("")
	is("")
}

// answers of agents stand among the messages of a channel, the newest first, with who wrote
// them. Only they are removed when there are many, and only in their channel.
func answers(t *testing.T, r persistence.ChannelRepository) {
	ctx := context.Background()
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for _, id := range []string{"c1", "c2"} {
		if err := r.Save(ctx, &persistence.Channel{ID: id, Name: "#" + id, Kind: "team", CreatedAt: at, Visibility: "irc"}); err != nil {
			t.Fatal(err)
		}
	}
	for i, m := range []persistence.ChannelMessage{
		{ChannelID: "c1", Author: "operator", Body: "a"},
		{ChannelID: "c1", Author: "ann", AuthorID: "7", Body: "b"},
		{ChannelID: "c2", Author: "ann", AuthorID: "7", Body: "c"},
		{ChannelID: "c1", Author: "bob", AuthorID: "8", Body: "d"},
		{ChannelID: "c1", Author: "operator", Body: "e", Person: "p-1", Private: "answer"},
		{ChannelID: "c1", Author: "ann", AuthorID: "7", Body: "f"},
	} {
		m.ID, m.CreatedAt = fmt.Sprintf("m%d", i), at.Add(time.Duration(i)*time.Second)
		if err := r.SaveMessage(ctx, &m); err != nil {
			t.Fatal(err)
		}
	}
	is := func(channel, want string) {
		t.Helper()
		all, err := r.Messages(ctx, channel, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		for _, m := range all {
			got += m.Author + m.AuthorID + m.Person + m.Private + " " + m.Body + ";"
		}
		if got != want {
			t.Errorf("in %s is %q, want %q", channel, got, want)
		}
	}
	is("c1", "ann7 f;operatorp-1answer e;bob8 d;ann7 b;operator a;")
	for _, n := range []int{5, 2} {
		if err := r.KeepNewestAnswers(ctx, "c1", n); err != nil {
			t.Fatal(err)
		}
	}
	is("c1", "ann7 f;operatorp-1answer e;bob8 d;operator a;")
	is("c2", "ann7 c;")

	// One by its ID: by that a message that comes a second time is known. The same ID is never there twice.
	if m, err := r.Message(ctx, "m4"); err != nil || m == nil || m.Body != "e" || m.Person != "p-1" || m.ChannelID != "c1" || !m.CreatedAt.Equal(at.Add(4*time.Second)) {
		t.Errorf("the message m4 is %+v, %v", m, err)
	}
	if m, err := r.Message(ctx, "none"); m != nil || err != nil {
		t.Errorf("a message that nobody wrote is %+v, %v", m, err)
	}
	if r.SaveMessage(ctx, &persistence.ChannelMessage{ID: "m4", ChannelID: "c1", Author: "operator", Body: "again", CreatedAt: at}) == nil {
		t.Error("two messages have the same ID")
	}
	is("c1", "ann7 f;operatorp-1answer e;bob8 d;operator a;")
}

func ledger(t *testing.T, r persistence.LedgerRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 10, 16, 0, 0, 123456000, time.UTC)
	row := func(id, project string, learned time.Time) persistence.LedgerRow {
		return persistence.LedgerRow{ID: id, At: at, Learned: learned, Project: project, Ticket: 3, Kind: "ticket.sized",
			Who: []byte(`{"agent": "ada"}`), Data: []byte(`{"points": 5}`), Origin: "github"}
	}
	add := func(rows ...persistence.LedgerRow) {
		t.Helper()
		if err := r.Append(ctx, rows); err != nil {
			t.Fatal(err)
		}
	}
	read := func(since time.Time) (ids []string) {
		t.Helper()
		rows, err := r.Read(ctx, "shop", since)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range rows {
			ids = append(ids, e.ID)
		}
		return ids
	}
	add(row("b", "shop", at.Add(time.Hour)), row("a", "shop", at.In(time.FixedZone("", 4*3600))), row("c", "other", at))
	if got := read(time.Time{}); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Errorf("the log of a project, the oldest first: %v", got)
	}
	if got := read(at.Add(time.Microsecond)); !reflect.DeepEqual(got, []string{"b"}) {
		t.Errorf("what was learned since: %v", got)
	}
	rows, _ := r.Read(ctx, "shop", time.Time{})
	want := row("a", "shop", at)
	if len(rows) == 0 || rows[0].At != want.At || rows[0].Learned != want.Learned || rows[0].Ticket != 3 || rows[0].Kind != want.Kind || rows[0].Origin != want.Origin {
		t.Fatalf("a row that comes back: %+v", rows)
	}
	assertJSONEqual(t, rows[0].Who, want.Who, "who")
	assertJSONEqual(t, rows[0].Data, want.Data, "data")

	again := row("a", "shop", at.Add(5*time.Hour))
	again.Data = []byte(`{"points": 8}`)
	add(again, row("d", "shop", at.Add(2*time.Hour))) // the new one beside it is added all the same
	rows, _ = r.Read(ctx, "shop", time.Time{})
	if len(rows) != 3 {
		t.Fatalf("after the same id a second time: %+v", rows)
	}
	assertJSONEqual(t, rows[0].Data, want.Data, "data of the first one")
	broken := row("f", "shop", at)
	broken.Data = nil
	add(broken)
	if rows, _ = r.Read(ctx, "shop", time.Time{}); len(rows) != 4 {
		t.Errorf("a row without data: %+v", rows)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := r.Append(canceled, []persistence.LedgerRow{row("e", "shop", at)}); err == nil {
		t.Error("nothing was added, and nobody says so")
	}
}
