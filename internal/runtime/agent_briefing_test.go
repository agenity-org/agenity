package runtime

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/browsers/browserstest"
	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/kits"
	"github.com/agenity-org/agenity/internal/kits/kitstest"
	"github.com/agenity-org/agenity/internal/roles"
	"github.com/agenity-org/agenity/internal/skills"
	"github.com/agenity-org/agenity/internal/texts"
)

func briefingOf(t *testing.T, spec SpawnSpec, peers ...PeerBrief) string {
	t.Helper()
	home := t.TempDir()
	materializeAgentBriefing(spec, home, peers)
	b, err := os.ReadFile(filepath.Join(home, ".claude", "CLAUDE.md"))
	ok(t, err)
	return string(b)
}

func says(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, one := range want {
		if !strings.Contains(text, one) {
			t.Errorf("it does not say %q:\n%s", one, text)
		}
	}
}

// What an agent cannot know by itself stands in its briefing, on every model: who it is, who
// the others are, that the names of the tools are no commands of a shell (#413), and what to
// do when somebody knocks (#475). It goes with every answer of the agent, so it stays short.
func TestABriefingSaysWhatNoModelKnows(t *testing.T) {
	spec := SpawnSpec{Name: "test-worker", Role: "worker", Team: "test-team", AgentSlug: "claude-code"}
	peers := []PeerBrief{
		{Name: "z-peer", Role: "worker", AgentSlug: "claude-code", Team: "test-team"},
		{Name: "a-peer", Role: "worker", AgentSlug: "opencode", Team: "test-team", Roles: []string{"Backend Developer", "QA Engineer"}},
		{Name: "m-peer", Role: "qa", AgentSlug: "claude-code", Team: "test-team"},
	}
	text := briefingOf(t, spec, peers...)
	says(t, text, "test-worker", "- **Team**: `test-team`", "not commands of a shell", "[agenity-knock taskID=<uuid> from=<name>]",
		"`agenity.get_task`", "`agenity.send_to_session`", "Nothing waits for the person here.", "`agenity.list`", "Backend Developer, QA Engineer, on `opencode`")
	if a, m, z := strings.Index(text, "`a-peer`"), strings.Index(text, "`m-peer`"), strings.Index(text, "`z-peer`"); a > m || m > z {
		t.Errorf("the others are not in order: %d %d %d", a, m, z)
	}
	if text != briefingOf(t, spec, peers[2], peers[0], peers[1]) {
		t.Error("the same agents in another order make another briefing")
	}
	if len(text) > 4500 {
		t.Errorf("the briefing of a helper without a role has %d characters", len(text))
	}
	if is, _ := isGeneratedBriefing(text); !is {
		t.Error("Agenity does not know its own briefing again")
	}
	says(t, briefingOf(t, spec), "you're the first")
	// Where the person has switched their questions on, it says when to ask one.
	spec.asksOwn = true
	says(t, briefingOf(t, spec), "Only a `question` calls the person.")
}

// Whoever carries roles reads them, and only they do.
func TestABriefingHasTheRolesOfTheAgent(t *testing.T) {
	all := roles.Shipped()
	spec := SpawnSpec{Name: "a", Role: "worker", Team: "t", AgentSlug: "claude-code"}
	if text := briefingOf(t, spec); strings.Contains(text, "What you answer for") {
		t.Error("an agent without a role reads about roles")
	}
	for _, one := range all {
		spec.roles = []roles.Role{one}
		text := briefingOf(t, spec)
		says(t, text, "## What you answer for", "**"+one.Name+"**", strings.TrimSpace(one.PrimaryPrompt))
	}
	// a lead reads in full only what it does itself while nobody else has it
	spec.roles, spec.Goal = all, "Build a shop."
	text := briefingOf(t, spec)
	for _, one := range all {
		full := strings.Contains(text, strings.TrimSpace(one.PrimaryPrompt))
		if own := one.ID == "tech-lead" || one.ID == "product-owner" || one.ID == "scrum-master" || one.ID == "finance-manager"; full != own {
			t.Errorf("a lead reads the whole text of %s: %v", one.ID, full)
		}
		says(t, text, one.Name)
	}
}

// Claude Code opens a skill when it needs one, so each is a file with a head of its own (#396).
func TestSkillsAreFilesForClaudeCode(t *testing.T) {
	all := skills.Shipped()
	home := t.TempDir()
	materializeAgentBriefing(SpawnSpec{Name: "a", Role: "worker", Team: "t", AgentSlug: "claude-code", skills: all}, home, nil)
	for _, one := range all {
		b, err := os.ReadFile(filepath.Join(home, ".claude", "skills", one.ID, "SKILL.md"))
		if err != nil {
			t.Error(err)
			continue
		}
		if s := string(b); !strings.HasPrefix(s, "---\n") || !strings.Contains(s, "description:") {
			t.Errorf("%s has no head: %.80q", one.ID, s)
		}
	}
	home = t.TempDir()
	materializeAgentBriefing(SpawnSpec{Name: "a", Role: "worker", Team: "t", AgentSlug: "claude-code"}, home, nil)
	if isThere(filepath.Join(home, ".claude", "skills")) {
		t.Error("an agent without skills has a folder of them")
	}
}

// Where an agent works stands in the briefing of every program, with the text of the
// installation and that of the person.
func TestEveryAgentReadsWhereItWorks(t *testing.T) {
	r, err := New(t.TempDir())
	ok(t, err)
	t.Cleanup(r.Close)
	file := filepath.Join(t.TempDir(), "environment.md")
	ok(t, os.WriteFile(file, []byte("# The platform\n\nData bases come from CloudNativePG.\n"), 0o600))
	t.Setenv("AGENITY_ENVIRONMENT_FILE", file)
	t.Setenv("CHEPHERD_EXTRA_MCP_JSON", `{"openova":{"command":"/usr/local/bin/openova-mcp","args":["serve"],"env":{"A":"b"}}}`)
	about := "Our language is English."
	textIs(t, r, "", texts.Place, about)
	for _, slug := range []string{"claude-code", "opencode", "gemini-cli", "copilot"} {
		spec := SpawnSpec{Name: "a", Role: "worker", Team: "t", AgentSlug: slug, RepoURL: "https://git.example.com/team/shop.git", GitAccess: true}
		spec.environment = r.environmentText(spec)
		home := t.TempDir()
		materializeAgentBriefing(spec, home, nil)
		rel := flavorContextFile(slug)
		if rel == "" {
			rel = ".claude/CLAUDE.md"
		}
		b, err := os.ReadFile(filepath.Join(home, rel))
		ok(t, err)
		says(t, string(b), "## Where you work", "https://git.example.com/team/shop.git", "never ask for a password", "`openova`",
			"**The platform**", "CloudNativePG", about)
	}
}

// Whoever works on a project whose tests drive a browser knows how to get it, or why nobody brings it, and nobody else reads of it.
func TestAnAgentKnowsHowToGetABrowser(t *testing.T) {
	kitstest.Needs(t, kits.Starts)
	r, _ := bareRuntime(t)
	connectorstest.Adds(t, connectors.Files{connectors.FileName: []byte(browserstest.Connector("http://127.0.0.1:1", "https://files.example.com/"))}, nil)
	with, without := t.TempDir(), t.TempDir()
	put(t, filepath.Join(with, browserstest.LockFile), browserstest.Lock("1.62.1"))
	put(t, filepath.Join(without, browserstest.LockFile), "plover 1\n")
	reads := func(project, dir string, want ...string) {
		t.Helper()
		text := r.environmentText(SpawnSpec{Name: "a", Team: project, Cwd: dir})
		if len(want) == 0 && strings.Contains(text, "browser") {
			t.Errorf("%q: the agent reads of a browser\n%s", dir, text)
		}
		for _, one := range want {
			if !strings.Contains(text, one) {
				t.Errorf("%q: the agent does not read %q\n%s", dir, one, text)
			}
		}
	}
	lets := func(project, tool string) {
		t.Helper()
		ok(t, ruled(t, r).LetDo(t.Context(), "anna", project, connectors.Browser, tool))
	}
	lets("", browserstest.ID)
	lets("garden", builtin.Nobody)
	starts := kits.All().Starts
	reads("shop", with, "Tests here drive a browser with Heron. Install none: `agenity "+starts.Calls("walk")+"`, or `agenity "+starts.Name+" ", " <any command>`, brings the Kestrel of the version")
	reads("garden", with, "Tests here drive a browser with Heron, and Agenity brings none: it is switched off.")
	for _, project := range []string{"shop", "garden"} {
		reads(project, without)
		reads(project, "")
	}
	// What would bring it runs the commands of the project too.
	ok(t, ruled(t, r).LetDo(t.Context(), "anna", "shop", connectors.Kit+"/"+kits.Starts, builtin.Nobody))
	reads("shop", with, "Tests here drive a browser with Heron, and Agenity brings none: nobody runs the commands of this project.")
}

// An address at the built-in Git server leads a person nowhere. So an agent whose repository lies
// there hears it, also when nobody named the repository and only its folder says it.
func TestAnAgentGivesNobodyAnAddressOfTheBuiltInGitServer(t *testing.T) {
	r, state := bareRuntime(t)
	remote := func(name, address string) string {
		return oldClone(t, state, name, "[remote \"origin\"]\n\turl = "+address+"\n")
	}
	const here, line = "http://10.0.0.2:3000/chepherd-admin/shop", "give them none"
	specs := map[string]struct {
		spec SpawnSpec
		want bool
	}{
		"named":             {SpawnSpec{Name: "a", RepoURL: here}, true},
		"only in the clone": {SpawnSpec{Name: "a", Cwd: remote("one", here+".git")}, true},
		"another server":    {SpawnSpec{Name: "a", RepoURL: "https://git.example.com/team/shop.git", Cwd: remote("two", here)}, false},
		"no repository":     {SpawnSpec{Name: "a", Cwd: t.TempDir()}, false},
	}
	for what, c := range specs {
		if strings.Contains(r.environmentText(c.spec), line) {
			t.Errorf("%s: it is said without a built-in server", what)
		}
	}
	put(t, filepath.Join(state, "embedded-gitea", "credentials.json"), `{"clone_url_base":"http://10.0.0.2:3000","admin_pass":"made-up"}`)
	for what, c := range specs {
		if text := r.environmentText(c.spec); strings.Contains(text, line) != c.want || strings.Contains(text, "made-up") {
			t.Errorf("%s: want the line %v, the agent reads\n%s", what, c.want, text)
		}
	}
}

// The tool servers of the installation reach every program, each as it writes them.
func TestExtraToolServersForEachProgram(t *testing.T) {
	t.Setenv("CHEPHERD_EXTRA_MCP_JSON", `{"mcpServers":{"openova":{"command":"/bin/mcp","args":["serve"],"env":{"A":"b"}},"far":{"type":"http","url":"https://tools.example.com/mcp","headers":{"X":"y"}},"agenity":{"command":"/bin/false"}}}`)
	is := func(program, name string) map[string]any {
		t.Helper()
		all := extraServersFor(program)
		if len(all) != 2 {
			t.Fatalf("%s has %v", program, all)
		}
		one, _ := all[name].(map[string]any)
		return one
	}
	if one := is("opencode", "openova"); one["type"] != "local" || len(one["command"].([]any)) != 2 || one["environment"] == nil {
		t.Errorf("opencode: %v", one)
	}
	if one := is("opencode", "far"); one["type"] != "remote" || one["url"] != "https://tools.example.com/mcp" || one["headers"] == nil {
		t.Errorf("opencode: %v", one)
	}
	if one := is("gemini-cli", "far"); one["httpUrl"] != "https://tools.example.com/mcp" || one["url"] != nil || one["trust"] != true {
		t.Errorf("gemini-cli: %v", one)
	}
	if one := is("qwen-code", "openova"); one["command"] != "/bin/mcp" || one["trust"] != true {
		t.Errorf("qwen-code: %v", one)
	}
	if one := is("copilot", "openova"); one["type"] != "local" || one["tools"] == nil {
		t.Errorf("copilot: %v", one)
	}
	if one := is("copilot", "far"); one["type"] != "http" {
		t.Errorf("copilot: %v", one)
	}
	cfg := map[string]any{"mcp": map[string]any{"agenity": 1}}
	withExtraServers(cfg, "mcp", "opencode")
	if all := cfg["mcp"].(map[string]any); all["agenity"] != 1 || len(all) != 3 {
		t.Errorf("our own server beside them: %v", all)
	}
}
