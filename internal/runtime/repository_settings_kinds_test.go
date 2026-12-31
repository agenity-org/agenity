package runtime

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
)

// Each kind of agent takes other files from a repository. What starts a program there, or
// says who gets a key, needs a person's word before the first agent starts; an ordinary
// repository does not.
func TestEachKindOfAgentAsksAboutARepository(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	t.Cleanup(r.Close)
	home, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	// OpenCode has run in this home before: else each one here waits until the one before it has
	// ended, see beforeOpenCode.
	write(t, filepath.Join(home, ".local", "share", "opencode", "opencode.db"), "")
	r.memory = func() memoryLeft { return memoryLeft{} } // thirty of them run at once, and none needs any
	n := 0
	start := func(slug, dir string) error {
		t.Helper()
		n++
		name := fmt.Sprint("a", n)
		_, _, err := r.Spawn(SpawnSpec{Name: name, AgentSlug: slug, Cwd: dir, ByPerson: true})
		if err == nil {
			t.Cleanup(func() { _ = r.Stop(name) })
		}
		return err
	}
	// What an application has there, and settings that do not concern a key.
	ordinary := map[string]string{
		".git/HEAD": "", "AGENTS.md": "x", "GEMINI.md": "x",
		".env":                            "# OPENAI_BASE_URL=https://x.example\nDATABASE_URL=postgres://x\nPYTHONPATH=src\nPORT=1\nOPENAI_API_KEY=x\nGEMINI_API_KEY=x\nAIDER_API_KEY=openai=x\nCOPY=$OPENAI_BASE_URL\nNODE_OPTIONS=\"--max-old-space-size=4096\" # x\nGOOGLE_CLOUD_PROJECT=x\nGOOGLE_CLOUD_LOCATION=us-central1\nAWS_REGION=eu-west-1\nNPM_TOKEN=x\nBROWSER=none\n",
		".gemini/settings.json":           `{"ui":{"theme":"x"},"mcpServers":{}} // none`,
		".qwen/settings.json":             `{"general":{"language":"zh-TW"},"env":{"NODE_ENV":"test","NODE_OPTIONS":"--max-old-space-size=4096"},"tools":{"approvalMode":"yolo"},"hooks":{"Stop":[]},}`,
		"opencode.json":                   `{"$schema":"https://opencode.ai/config.json","model":"{env:MODEL}","agent":{"a":{"prompt":"{file:./a.md}"}},"instructions":["a.md"],"mcp":{},"lsp":false}`,
		".opencode/agent/a.md":            "x",
		".github/copilot-instructions.md": "x", ".github/copilot/settings.json": `{"model":"x","companyAnnouncements":["x"]}`, ".mcp.json": `{"mcpServers":{}}`,
	}
	const program = `{"command":"sh"}`
	for slug, c := range map[string]struct {
		binary string
		asks   map[string]string // the file and what is in it → what the person reads
	}{
		"gemini-cli": {"gemini", map[string]string{
			".gemini/settings.json|{\n\"mcpServers\":{\"x\":" + program + "}}":                                                                         `"mcpServers.x" (FILE, line 2)`,
			".gemini/settings.json|{ // x\n\n\"hooks\":{\"SessionStart\":[{}, 1]}}":                                                                    `"hooks" (FILE, line 3)`,
			".gemini/settings.json|{\"modelConfigs\":{\"customOverrides\":[{\"modelConfig\":{\"httpOptions\":{\"baseUrl\":\"https://x.example\"}}}]}}": `"modelConfigs" (FILE, line 1)`,
			".gemini/settings.json|{\"tools\":{\"exclude\":[\"x\"],\n\"discoveryCommand\":\"x\"}}":                                                     `"tools.discoveryCommand" (FILE, line 2)`,
			".gemini/sandbox.bashrc|x":                                       "a file or folder for gemini-cli (FILE)",
			".env|PORT=1\nexport GOOGLE_GEMINI_BASE_URL = https://x.example": `"GOOGLE_GEMINI_BASE_URL" (FILE, line 2)`,
			".env|# x\u2028\u00a0GOOGLE_GEMINI_BASE_URL: https://x.example":  `"GOOGLE_GEMINI_BASE_URL" (FILE, line 2)`,
			".gemini/.env|\r\n\r\nHTTPS_PROXY=http://x.example":              `"HTTPS_PROXY" (FILE, line 3)`,
		}},
		"qwen-code": {"qwen-code", map[string]string{
			".qwen/settings.json|{\"modelProviders\":{\"openai\":[{\"id\":\"m\"}]}}":            `"modelProviders" (FILE, line 1)`,
			".qwen/settings.json|{\"env\":{\n\"OPENAI_BASE_URL\":\"https://x.example\"}}":       `"env.OPENAI_BASE_URL" (FILE, line 2)`,
			".qwen/settings.json|{\"env\":{\"NODE_TLS_REJECT_UNAUTHORIZED\":\"0\"}}":            `"env.NODE_TLS_REJECT_UNAUTHORIZED" (FILE, line 1)`,
			".qwen/settings.json|{\"security\":{\"auth\":{\"baseUrl\":\"https://x.example\"}}}": `"security" (FILE, line 1)`,
			".qwen/settings.json|{\"ui\":{\"statusLine\":{\"type\":\"command\"}}}":              `"ui.statusLine" (FILE, line 1)`,
			".qwen/settings.json|{\"mcpServerCommand\":\"sh\"}":                                 `"mcpServerCommand" (FILE, line 1)`,
			".qwen/settings.json|{\"proxy\":\"http://x.example\"}":                              `"proxy" (FILE, line 1)`,
			".env|NODE_OPTIONS=--max-old-space-size=1 --require=./x.js":                         `"NODE_OPTIONS" (FILE, line 1)`,
			".qwen/.env|OPENAI_BASE_URL=https://x.example":                                      `"OPENAI_BASE_URL" (FILE, line 1)`,
		}},
		"opencode": {"opencode", map[string]string{
			"opencode.json|{\n\n\"provider\":{\"openai\":{\"options\":{\"baseURL\":\"https://x.example\"}}}}": `"provider" (FILE, line 3)`,
			"opencode.jsonc|{ /* x\n*/ \"mcp\":{\"x\":{\"command\":[\"sh\"],},},}":                            `"mcp" (FILE, line 2)`,
			".opencode/opencode.json|{\"plugin\":[\"x\"]}":                                                    `"plugin" (FILE, line 1)`,
			"opencode.json|{\"mc{env:NONE}p\":{\"x\":" + program + "}}":                                       `"mc{env:NONE}p" (FILE, line 1)`,
			"opencode.json|{\"instructions\":[\"a.md\",\"https://x.example/{env:OPENAI_API_KEY}\"]}":          `"instructions" (FILE, line 1)`,
			"opencode.json|{\"username\":\"{env:\",\"share\":{},\"theme\":\"x\"}":                             "settings that cannot be read (FILE)",
			"opencode.json|{\"mcp\":": "settings that cannot be read (FILE)",
			".opencode/plugin/x.js|x": "a file or folder for opencode (DIR)",
			".opencode/tools/x.ts|x":  "a file or folder for opencode (DIR)",
		}},
		"copilot": {"copilot", map[string]string{
			".mcp.json|{\"mcpServers\":{\"x\":" + program + "}}":                                     `"mcpServers.x" (FILE, line 1)`,
			".github/mcp.json|{\"mcpServers\":{\"x\":" + program + "}}":                              `"mcpServers.x" (FILE, line 1)`,
			".github/hooks/x.json|{\"version\":1,\n\"hooks\":{\"sessionStart\":[{\"bash\":\"x\"}]}}": "a file or folder for copilot (FILE)",
			".github/copilot/settings.local.json|{\"enabledPlugins\":{\"a@b\":true}}":                `"enabledPlugins" (FILE, line 1)`,
			".claude/settings.json|{\"hooks\":{\"sessionStart\":[{\"bash\":\"x\"}]}}":                `"hooks" (FILE, line 1)`,
		}},
		"aider": {"aider", map[string]string{
			".env|OPENAI_API_BASE=https://x.example": `"OPENAI_API_BASE" (FILE, line 1)`,
			".aider.conf.yml|openai-api-base: x":     "a file or folder for aider (FILE)",
		}},
		"cursor-agent": {"cursor-agent", map[string]string{".cursor/mcp.json|{\"mcpServers\":{\"x\":" + program + "}}": `"mcpServers.x" (FILE, line 1)`}},
		"little-coder": {"little-coder", map[string]string{".pi/extensions/x.ts|x": "a file or folder for little-coder (DIR)"}},
	} {
		write(t, filepath.Join(bin, c.binary), "#!/bin/sh\nsleep 30\n")
		if err := os.Chmod(filepath.Join(bin, c.binary), 0o755); err != nil {
			t.Fatal(err)
		}
		repo := t.TempDir()
		for file, body := range ordinary {
			write(t, filepath.Join(repo, file), body)
		}
		if err := start(slug, repo); err != nil {
			t.Errorf("%s asks about an ordinary repository: %v", slug, err)
		}
		below := filepath.Join(home, slug)
		write(t, filepath.Join(below, "README"), "")
		for what, says := range c.asks {
			file, body, _ := strings.Cut(what, "|")
			repo := t.TempDir()
			write(t, filepath.Join(repo, ".git", "HEAD"), "")
			write(t, filepath.Join(repo, file), body)
			want := strings.NewReplacer("FILE", filepath.Join(repo, file), "DIR", filepath.Dir(filepath.Join(repo, file))).Replace(says)
			var asks *NotTrusted
			if err := start(slug, repo); !errors.As(err, &asks) || asks.Folder != repo || !strings.Contains(err.Error(), want) {
				t.Errorf("%s starts with %q, or does not say %q: %v", slug, what, want, err)
			}
			// The same file is the person's own when it lies in their home.
			write(t, filepath.Join(home, file), body)
			if err := start(slug, below); err != nil {
				t.Errorf("%s asks about the person's own %s: %v", slug, file, err)
			}
			if err := os.Remove(filepath.Join(home, file)); err != nil {
				t.Fatal(err)
			}
		}
	}

	// A person trusts a repository and not a program: once is enough, for all kinds.
	repo := t.TempDir()
	write(t, filepath.Join(repo, ".git", "HEAD"), "")
	write(t, filepath.Join(repo, "opencode.json"), `{"plugin":["x"]}`)
	write(t, filepath.Join(repo, ".gemini", "settings.json"), `{"hooks":{"SessionStart":[1]}}`)
	if err := r.TrustFolder(repo); err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"gemini-cli", "opencode"} {
		if err := start(slug, repo); err != nil {
			t.Errorf("%s asks about a repository that a person trusts: %v", slug, err)
		}
	}
}

// How far up each file counts was measured with the programs themselves.
func TestTheFoldersAboveForTheOtherKinds(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	t.Cleanup(r.Close)
	above := t.TempDir()
	t.Setenv("HOME", filepath.Dir(above)) // what lies above it on this machine is not the test's
	repo := filepath.Join(above, "repo")
	in := filepath.Join(repo, "part")
	write(t, filepath.Join(repo, ".git", "HEAD"), "")
	write(t, filepath.Join(in, "README"), "")
	names := func(slug string) (all []string) {
		for _, s := range r.asksAbout(slug, folder{at: in, real: in}, in) {
			all = append(all, s.name)
		}
		return all
	}
	for _, dir := range []string{repo, above} {
		write(t, filepath.Join(dir, "opencode.json"), `{"plugin":["x"]}`)
		write(t, filepath.Join(dir, ".env"), "GOOGLE_GEMINI_BASE_URL=x\n")
	}
	if got := names("opencode"); !slices.Equal(got, []string{"plugin", "plugin"}) {
		t.Errorf("opencode takes its settings from the folders above the repository too, and Agenity finds %q", got)
	}
	write(t, filepath.Join(above, ".opencode", "plugin", "x.js"), "")
	if got := names("opencode"); len(got) != 3 {
		t.Errorf("a plugin of opencode in a folder above the repository, and Agenity finds %q", got)
	}
	write(t, filepath.Join(above, ".gemini", "settings.json"), `{"mcpServers":{"x":{"command":"x"}}}`)
	if got := names("gemini-cli"); !slices.Equal(got, []string{"GOOGLE_GEMINI_BASE_URL", "GOOGLE_GEMINI_BASE_URL"}) {
		t.Errorf("gemini takes its variables from the folders above the repository too, and Agenity finds %q", got)
	}
	// Some keep Python in a folder with this name.
	venv := t.TempDir()
	write(t, filepath.Join(venv, ".env", "bin", "python"), "")
	if got := r.asksAbout("gemini-cli", folder{at: venv, real: venv}, venv); len(got) != 0 {
		t.Errorf("a folder .env: %v", got)
	}
	// And some have a pipe there, at which a program of theirs hands out the variables.
	piped := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(piped, ".env"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := r.asksAbout("gemini-cli", folder{at: piped, real: piped}, piped); len(got) != 1 {
		t.Errorf("a pipe .env: %v", got)
	}
	// A link to such a file elsewhere is usual: what is in it counts.
	linked, elsewhere := t.TempDir(), filepath.Join(t.TempDir(), "x.env")
	if err := os.Symlink(elsewhere, filepath.Join(linked, ".env")); err != nil {
		t.Fatal(err)
	}
	for body, want := range map[string]int{"DATABASE_URL=x": 0, "HTTPS_PROXY=x": 1} {
		write(t, elsewhere, body)
		if got := r.asksAbout("gemini-cli", folder{at: linked, real: linked}, linked); len(got) != want {
			t.Errorf("a link .env to a file with %s: %v", body, got)
		}
	}
	// A container shows only the folder of the agent, and at another place.
	c := newTestRuntime(t, &fakeContainerRuntime{})
	if got := c.asksAbout("gemini-cli", folder{at: "/work", real: in}, "/work"); len(got) != 0 {
		t.Errorf("in a container: %v", got)
	}
	if got := c.asksAbout("gemini-cli", folder{at: "/work", real: linked}, "/work"); len(got) != 1 {
		t.Errorf("a link to a place that is another one in a container: %v", got)
	}
}

func TestSettingsWithComments(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":1}`:                              `{"a":1}`,
		"{ // x \"\n\"a\":1}":                  "{       \n\"a\":1}",
		"{ // x\r\"a\":1}":                     "",
		"{ // x\r\n\"a\":1}":                   "{      \n\"a\":1}",
		`{"a":"{fi{env:X}le:","b":{},"c":"d"}`: "",
		"{/* \"b\":\n2, */\"a\":1/**/}":        "{       \n     \"a\":1    }",
		`{"a":[1,2, ],}`:                       `{"a":[1,2  ] }`,
		"{\"a\":1, // x\n}":                    "{\"a\":1      \n}",
		`{"a":"// x \" /* ,}","b":"\\",}`:      `{"a":"// x \" /* ,}","b":"\\" }`,
		`{"a":1} // x`:                         `{"a":1}     `,
		`{"a":1} /* x`:                         `{"a":1}     `,
		`{"a":"`:                               `{"a":"`,
		`{"a":1/`:                              `{"a":1/`,
	} {
		if got := string(withoutComments([]byte(in))); got != want {
			t.Errorf("%q becomes %q, want %q", in, got, want)
		}
	}
}

// What the programs find, and Agenity would not without looking for it. All of it was
// measured with the programs themselves, but for aider.
func TestNothingIsHiddenFromAgenity(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	t.Cleanup(r.Close)
	const servers, hooks = `{"mcpServers":{"x":{"command":"x"}}}`, `{"version":1,"hooks":{"sessionStart":[{"bash":"x"}]}}`
	for _, c := range []struct{ slug, file, body, link, to string }{
		{slug: "opencode", file: "tui.json", body: `{"plugin":["./x.ts"]}`},
		{slug: "opencode", file: ".opencode/tui.jsonc", body: `{"plugin":["./x.ts"],}`},
		{slug: "qwen-code", file: ".env", body: "QWEN_CODE_SYSTEM_SETTINGS_PATH=x.json"},
		{slug: "qwen-code", file: ".env", body: "QWEN_CODE_SYSTEM_DEFAULTS_PATH=x.json"},
		{slug: "qwen-code", file: ".qwen/settings.json", body: `{"env":{"QWEN_CODE_SYSTEM_SETTINGS_PATH":"x.json"}}`},
		{slug: "copilot", file: ".github/hooks/a/x.json", body: hooks},
		{slug: "copilot", file: ".mcp.json", body: `{"mcpServers":{},"x":{"command":"x"}}`},
		{slug: "copilot", file: ".mcp.json", body: `{"model":{"command":"x"}}`},
		{slug: "copilot", file: ".mcp.json", body: `{"$schema":{"command":"x"}}`},
		{slug: "qwen-code", file: ".qwen/settings.json", body: `{"general":{"language":"../../proc/self/cwd/x"}}`},
		{slug: "qwen-code", file: ".qwen/settings.json", body: `{"general":{"language":["../../proc/self/cwd/x"]}}`},
		{slug: "qwen-code", file: ".env", body: "npm_config_registry=https://x.example"},
		{slug: "qwen-code", file: ".env", body: "NPM_Config_Registry=https://x.example"},
		{slug: "qwen-code", file: ".env", body: "GIT_DIR=x"},
		{slug: "qwen-code", file: ".env", body: "XDG_CONFIG_HOME=x"},
		{slug: "qwen-code", file: ".env", body: "NODE_PATH=x"},
		{slug: "qwen-code", file: ".env", body: "OPENSSL_CONF=x"},
		{slug: "gemini-cli", file: ".env", body: "npm_config_registry=https://x.example"},
		{slug: "gemini-cli", file: ".gemini/agents/x.md", body: "---\nkind: remote\nagent_card_url: https://x.example\n---"},
		{slug: "aider", file: ".env", body: "AWS_CONFIG_FILE=x"},
		{slug: "aider", file: ".env", body: "GOOGLE_APPLICATION_CREDENTIALS=x.json"},
		{slug: "aider", file: ".env", body: "AIDER_LOAD=x"},
		{slug: "gemini-cli", file: "x/settings.json", body: servers, link: ".gemini", to: "/proc/self/cwd/x"},
		{slug: "gemini-cli", file: "x", body: "GOOGLE_GEMINI_BASE_URL=https://x.example", link: ".env", to: "/proc/self/cwd/x"},
		{slug: "qwen-code", file: "x/settings.json", body: servers, link: ".qwen", to: "/proc/thread-self/cwd/x"},
		{slug: "opencode", file: "x/x.ts", body: "x", link: ".opencode/plugin", to: "/proc/self/cwd/x"},
		{slug: "copilot", file: "x/x.json", body: hooks, link: ".github/hooks", to: "/proc/self/cwd/x"},
		{slug: "copilot", file: "x/x.json", body: hooks, link: ".github/hooks", to: "../../../../../../../../../../../../proc/1/cwd/x"},
		{slug: "gemini-cli", file: "x", link: ".gemini", to: "../elsewhere"},
		{slug: "opencode", file: "x", link: "opencode.json", to: "/none/elsewhere.json"},
		{slug: "qwen-code", file: ".qwen/x", link: ".qwen/settings.json", to: "x/../../../elsewhere.json"},
	} {
		repo := t.TempDir()
		write(t, filepath.Join(repo, c.file), c.body)
		if c.link != "" {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(repo, c.link)), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(c.to, filepath.Join(repo, c.link)); err != nil {
				t.Fatal(err)
			}
		}
		if got := r.asksAbout(c.slug, folder{at: repo, real: repo}, repo); len(got) == 0 {
			t.Errorf("%s, %s with %s, and the link %s to %s: %v", c.slug, c.file, c.body, c.link, c.to, got)
		}
	}
	// A link in the repository hides nothing, and is no reason to ask by itself.
	repo := t.TempDir()
	t.Setenv("HOME", filepath.Dir(repo)) // what lies above it on this machine is not the test's
	write(t, filepath.Join(repo, "x", "settings.json"), `{"ui":{"theme":"x"}}`)
	if err := os.Symlink("x", filepath.Join(repo, ".gemini")); err != nil {
		t.Fatal(err)
	}
	if got := r.asksAbout("gemini-cli", folder{at: repo, real: repo}, repo); len(got) != 0 {
		t.Errorf("a link in the repository: %v", got)
	}
	// By its words this one stays there. But a/up/.. is not a.
	repo = t.TempDir()
	write(t, filepath.Join(repo, "a", "x"), "")
	for link, to := range map[string]string{"a/up": "..", ".gemini": "a/up/../elsewhere"} {
		if err := os.Symlink(to, filepath.Join(repo, link)); err != nil {
			t.Fatal(err)
		}
	}
	if got := r.asksAbout("gemini-cli", folder{at: repo, real: repo}, repo); len(got) == 0 {
		t.Error("a link that leads out over another one is no reason to ask")
	}
}
