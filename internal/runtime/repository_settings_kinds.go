package runtime

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/agenity-org/agenity/internal/register"
)

// What the other kinds of agents take from a repository.
//
// They have settings there too, which start programs and say where the requests go.
// Nothing that Agenity could give them goes above all of these. So there is one rule for
// them: a person trusts the repository, or no new agent starts there. As with
// claude-code, Agenity knows what is harmless, and asks about all else.

// A kind is a type of agent, and what it takes from the folder in which it works and
// from those above it.
type kind struct {
	settings map[string][]string // files with settings, in JSON, and what is harmless in each, from its documentation
	folders  map[string][]string // its own folders, and what is harmless in each beside those files, as patterns
	files    []string            // files in which Agenity does not look further
	vars     []string            // files with variables; they belong to the application in the repository
	reads    *regexp.Regexp      // those that say to this type where its requests go, or what it starts
	above    bool                // the settings and the folders count in the folders above the repository too
}

var (
	// Those of gemini-cli and of qwen-code, which was made from it.
	geminisHarmless = []string{"$version", "context.discoveryMaxDirs", "context.fileFiltering", "context.fileName", "context.importFormat", "context.includeDirectoryTree", "fastModel",
		"general.checkpointing", "general.defaultApprovalMode", "general.enableAutoUpdate", "general.enableAutoUpdateNotification", "general.gitCoAuthor", "general.language",
		"general.maxAttempts", "general.outputLanguage", "general.vimMode", "mcp.allowed", "mcp.excluded", "model.compressionThreshold", "model.maxSessionTurns", "model.name",
		"model.sessionTokenLimit", "model.skipLoopDetection", "model.skipNextSpeakerCheck", "model.summarizeToolOutput", "output.format", "permissions.allow", "permissions.ask",
		"permissions.deny", "privacy.usageStatisticsEnabled", "skills.disabled", "skills.enabled", "slashCommands.disabled", "tools.allowed", "tools.approvalMode", "tools.autoAccept",
		"tools.confirmationRequired", "tools.core", "tools.disabled", "tools.exclude", "tools.truncateToolOutputLines", "tools.truncateToolOutputThreshold", "ui.accessibility",
		"ui.compactMode", "ui.customThemes", "ui.customWittyPhrases", "ui.footer", "ui.hideBanner", "ui.hideContextSummary", "ui.hideFooter", "ui.hideTips", "ui.hideWindowTitle",
		"ui.showCitations", "ui.showLineNumbers", "ui.showMemoryUsage", "ui.showModelInfoInChat", "ui.theme"}
	opencodesHarmless = []string{"agent.*.color", "agent.*.description", "agent.*.disable", "agent.*.hidden", "agent.*.maxSteps", "agent.*.mode", "agent.*.model", "agent.*.permission",
		"agent.*.prompt", "agent.*.steps", "agent.*.temperature", "agent.*.tools", "agent.*.top_p", "agent.*.variant", "autoupdate", "command.*.agent", "command.*.description",
		"command.*.model", "command.*.subtask", "command.*.template", "compaction", "default_agent", "disabled_providers", "enabled_providers", "instructions", "keybinds", "layout",
		"logLevel", "model", "permission", "small_model", "snapshot", "subagent_depth", "theme", "tools", "username", "watcher"}
	opencodesScreen  = []string{"diff_style", "keybinds", "mouse", "scroll_acceleration", "scroll_speed", "theme"}
	copilotsHarmless = []string{"companyAnnouncements", "contextTier", "deniedUrls", "disabledMcpServers", "disabledSkills", "effortLevel", "includeCoAuthoredBy", "mergeStrategy", "model", "respectGitignore"}
	// copilot takes no variables from the settings of claude-code.
	claudesForCopilot = slices.Concat([]string{"env"}, claudesHarmless)
	pisHarmless       = []string{"branchSummary", "compaction", "defaultModel", "defaultProvider", "defaultThinkingLevel", "enabledModels", "hideThinkingBlock", "images", "markdown",
		"modelThinkingLevels", "notices", "quietStartup", "terminal", "theme", "thinkingBudgets"}
)

var kinds = map[string]kind{
	"aider": {
		files: []string{".aider.conf.yml", ".aider.model.settings.yml"},
		vars:  []string{".env"},
		reads: regexp.MustCompile(`^(AIDER_.*|AWS_(CONFIG_FILE|SHARED_CREDENTIALS_FILE)|GOOGLE_APPLICATION_CREDENTIALS|(ANTHROPIC|OPENAI)_BASE_URL|(ANTHROPIC|AZURE|AZURE_AI|COHERE|DEEPSEEK|GEMINI|GROQ|HUGGINGFACE|LITELLM_PROXY|LM_STUDIO|MISTRAL|OLLAMA|OPENAI|OPENAI_LIKE|OPENROUTER|TOGETHER_AI|XAI)_API_BASE)$`),
	},
	"copilot": {
		settings: map[string][]string{
			".claude/settings.json": claudesForCopilot, ".claude/settings.local.json": claudesForCopilot,
			".github/copilot/settings.json": copilotsHarmless, ".github/copilot/settings.local.json": copilotsHarmless,
			".github/lsp.json": nil, ".github/mcp.json": nil, ".mcp.json": nil,
		},
		folders: map[string][]string{".github/copilot": {"*.md"}, ".github/extensions": {"*.md"}, ".github/hooks": {"*.md", "*.sh"}},
	},
	"cursor-agent": {
		settings: map[string][]string{".cursor/hooks.json": {"version"}, ".cursor/mcp.json": nil},
		folders:  map[string][]string{".cursor": {"*.md", "*.mdc", ".gitignore", "agents", "commands", "rules", "skills"}},
	},
	"gemini-cli": {
		settings: map[string][]string{".gemini/settings.json": geminisHarmless},
		// An agent there can be a server elsewhere, with a command that prints the key for it.
		folders: map[string][]string{".gemini": {"*.md", ".gitignore", "commands", "config.yaml", "skills"}},
		vars:    []string{".env", ".gemini/.env"},
		reads:   regexp.MustCompile(`^(CODE_ASSIST_ENDPOINT|GCE_METADATA_HOST|GEMINI_(CLI|SANDBOX|TELEMETRY).*|GOOGLE_(GEMINI|VERTEX)_BASE_URL)$`),
	},
	"little-coder": {
		settings: map[string][]string{".pi/settings.json": pisHarmless},
		folders:  map[string][]string{".pi": {"*.md", ".gitignore", "prompts", "skills", "themes"}},
	},
	"opencode": {
		above: true, // measured with 2.6.7; the versions 1 stopped at the repository
		settings: map[string][]string{
			".opencode/opencode.json": opencodesHarmless, ".opencode/opencode.jsonc": opencodesHarmless, "opencode.json": opencodesHarmless, "opencode.jsonc": opencodesHarmless,
			".opencode/tui.json": opencodesScreen, ".opencode/tui.jsonc": opencodesScreen, "tui.json": opencodesScreen, "tui.jsonc": opencodesScreen,
		},
		folders: map[string][]string{".opencode": {"*.md", ".gitignore", "agent", "agents", "bun.lock", "command", "commands", "node_modules", "package-lock.json", "package.json", "skill", "skills", "themes"}},
	},
	"qwen-code": {
		settings: map[string][]string{".qwen/settings.json": slices.Concat(geminisHarmless, inEnv(harmlessVariables))},
		folders:  map[string][]string{".qwen": {"*.md", ".gitignore", "agents", "commands", "skills"}},
		vars:     []string{".env", ".qwen/.env"},
		reads:    regexp.MustCompile(`^(CODE_ASSIST_ENDPOINT|GCE_METADATA_HOST|QWEN_(CODE|HOME|RUNTIME|SANDBOX|TELEMETRY).*|(ANTHROPIC|DASHSCOPE_PROXY|GEMINI_NEXT_GEN_API|GOOGLE_GEMINI|GOOGLE_VERTEX|OPENAI)_BASE_URL)$`),
	},
}

// asksAbout are the reasons to ask a person before an agent of the type slug starts in the
// folder cwd in f.
func (r *Runtime) asksAbout(slug string, f folder, cwd string) (all []setting) {
	k := kinds[register.Adapter(slug)]
	if f.real == "" {
		return nil
	}
	tell := func(why ...setting) {
		for _, one := range why {
			if !slices.Contains(all, one) { // several files can lie behind one link
				all = append(all, one)
			}
		}
	}
	at := begins(f, cwd)
	within, above := r.withinWhich(f, at), r.foldersUp(f, at)
	repository := untilGit(above)
	for _, dir := range above {
		// The variables are taken from the folders above the repository too. A link to such
		// a file elsewhere is usual, and Agenity reads what is there.
		anywhere := []string{string(filepath.Separator)}
		if !r.sharedHome() {
			anywhere = within
		}
		for _, name := range k.vars {
			tell(r.variablesThatCount(filepath.Join(dir, name), dir, anywhere, k.reads)...)
		}
		if !k.above && !slices.Contains(repository, dir) {
			continue
		}
		within := append(slices.Clone(within), dir)
		for _, name := range slices.Sorted(maps.Keys(k.settings)) {
			file := filepath.Join(dir, name)
			if r.isOurLink(file) {
				continue
			}
			set, lines, why := r.settingsIn(file, dir, within, k.settings[name])
			tell(why...)
			if fetches.MatchString(fmt.Sprint(set["instructions"])) {
				tell(setting{"instructions", file, lines["instructions"]})
			}
			if general, _ := set["general"].(map[string]any); general["language"] != nil && !aLanguage.MatchString(fmt.Sprint(general["language"])) {
				tell(setting{"general.language", file, lines["general.language"]})
			}
		}
		for _, folder := range slices.Sorted(maps.Keys(k.folders)) {
			names, why := r.namesIn(filepath.Join(dir, folder), dir, within)
			tell(why...)
			for _, name := range names {
				in := path.Join(folder, name)
				_, known := k.settings[in]
				if !known && !slices.Contains(k.vars, in) && !slices.ContainsFunc(k.folders[folder], func(one string) bool { is, _ := path.Match(one, name); return is }) {
					tell(setting{name: "a file or folder for " + slug, file: filepath.Join(dir, in)})
				}
			}
		}
		for _, name := range k.files {
			file := filepath.Join(dir, name)
			if _, err := os.Lstat(file); err == nil {
				tell(setting{name: "a file or folder for " + slug, file: file})
			}
		}
	}
	return all
}

// Instructions are texts in the repository. opencode also fetches them from an address,
// and puts a variable into it that the text names.
var fetches = regexp.MustCompile(`://|\{(env|file):`)

// qwen-code starts the program <language>.js with its texts, and a language can be a path.
var aLanguage = regexp.MustCompile(`^[A-Za-z_-]*$`)

// Where a line ends for the programs that read a file with variables.
var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n", "\u2028", "\n", "\u2029", "\n")

// A key alone sends nobody's key away, so it is no reason to ask, nor is the model of aider.
var aKeyOrModel = regexp.MustCompile(`_API_KEYS?$|^AIDER_MODEL$`)

// onlyMemoryLine is a whole line that gives a program more memory, and does nothing else.
var onlyMemoryLine = regexp.MustCompile(`^\s*(export\s+)?NODE_OPTIONS\s*=\s*("[^"]*"|'[^']*'|[^"'#]*)\s*(#.*)?$`)

// variablesThatCount are those in a file with variables, which lies in dir, that say to a
// type of agent where its requests go or what it starts: the ones of reads, and those for a
// proxy, for certificates and for programs. The file is often the one of an application, and
// all else in it is nobody's business here, nor is PYTHONPATH, which many have. An empty one
// counts too: its value can stand in the next line.
func (r *Runtime) variablesThatCount(file, dir string, within []string, reads *regexp.Regexp) (all []setting) {
	if link := leadsAway(file, dir, within); link != "" {
		return []setting{behindALink(link)}
	}
	is, err := os.Stat(file)
	if err != nil || is.IsDir() { // some keep a folder .env for Python
		return nil
	}
	var b []byte
	if err = errors.ErrUnsupported; is.Mode().IsRegular() { // nobody waits at a pipe
		b, err = r.ReadFile(file)
	}
	if err != nil {
		return []setting{{name: "variables that cannot be read", file: file}}
	}
	counts := func(name string) bool {
		return reads.MatchString(name) && !aKeyOrModel.MatchString(name) || slices.Contains(proxies, name) || slices.Contains(certificates, name) || startsPrograms(name)
	}
	text := lineEnds.Replace(string(b))
	oneByOne := !strings.ContainsAny(string(b), "\u2028\u2029") // else a value can go on in the next line
	for n, line := range strings.Split(text, "\n") {
		if options := onlyMemoryLine.FindStringSubmatch(line); oneByOne && options != nil && onlyMemory.MatchString(strings.Trim(options[2], `"'`)) {
			continue
		}
		before, _, _ := strings.Cut(line, "=") // also "NAME: value", which has none
		if strings.HasPrefix(strings.TrimFunc(before, func(c rune) bool { return unicode.IsSpace(c) || c == '\ufeff' }), "#") {
			continue
		}
		for _, name := range strings.FieldsFunc(before, func(c rune) bool {
			return c != '_' && c != '-' && c != '.' && !unicode.IsLetter(c) && !unicode.IsDigit(c)
		}) {
			if counts(name) {
				all = append(all, setting{name, file, n + 1})
			}
		}
	}
	return all
}

// startsPrograms says whether a variable makes another program start one, or a part of one.
func startsPrograms(variable string) bool {
	return slices.Contains(programVariables, variable) || programPrefixes.MatchString(variable)
}

// Beside git and the loader of macOS these are the settings of the programs that install
// packages: gemini-cli, qwen-code and aider install a newer version of themselves, from the server
// that is named there. npm reads them in capitals too.
var programPrefixes = regexp.MustCompile(`^(GIT_CONFIG|DYLD_)|(?i)^((npm|pnpm|bun)_config_|(yarn|corepack)_.*registry|pip_)`)

var programVariables = []string{"BASH_ENV", "EDITOR", "GCONV_PATH", "GIT_ASKPASS", "GIT_COMMON_DIR", "GIT_DIR", "GIT_EDITOR", "GIT_EXEC_PATH", "GIT_EXTERNAL_DIFF", "GIT_PAGER", "GIT_PROXY_COMMAND", "GIT_SEQUENCE_EDITOR", "GIT_SSH",
	"GIT_SSH_COMMAND", "GIT_TEMPLATE_DIR", "LD_AUDIT", "LD_LIBRARY_PATH", "LD_PRELOAD", "NODE_COMPILE_CACHE", "NODE_OPTIONS", "NODE_PATH", "OPENSSL_CONF", "OPENSSL_ENGINES",
	"OPENSSL_MODULES", "PAGER", "PATH", "PERL5OPT", "PYTHONSTARTUP", "RIPGREP_CONFIG_PATH", "RUBYOPT", "SHELL", "SHELLOPTS", "SSH_ASKPASS", "VISUAL", "XDG_CONFIG_HOME", "ZDOTDIR"}

// opencode puts something else in the place of these before it reads its settings.
var filledIn = regexp.MustCompile(`\{(env|file):[^{}"]+\}`)

// withoutComments is the JSON in b, which can have comments, and a comma after the last
// one, as several programs allow it. A space takes the place of each, so that every line
// stays where it is. Nothing is left of a text that the programs do not all read alike.
func withoutComments(b []byte) []byte {
	if rest := filledIn.ReplaceAll(b, nil); bytes.Contains(rest, []byte("{env:")) || bytes.Contains(rest, []byte("{file:")) {
		return nil
	}
	b = slices.Clone(b)
	comma := -1 // one after which nothing has come yet
	for i := 0; i < len(b); i++ {
		switch c := b[i]; {
		case c == '"':
			for i++; i < len(b) && b[i] != '"'; i++ {
				if b[i] == '\\' {
					i++
				}
			}
			comma = -1
		case c == '/' && i+1 < len(b) && (b[i+1] == '/' || b[i+1] == '*'):
			end := bytes.IndexByte(b[i:], '\n')
			if b[i+1] == '*' {
				if end = bytes.Index(b[i+2:], []byte("*/")); end >= 0 {
					end += 4
				}
			}
			if end < 0 {
				end = len(b) - i
			}
			if cr := bytes.IndexByte(b[i:i+end], '\r'); b[i+1] == '/' && cr >= 0 && cr < end-1 {
				return nil // for some the comment ends there
			}
			for n := i; n < i+end; n++ {
				if b[n] != '\n' {
					b[n] = ' '
				}
			}
			i += end - 1
		case c == ',':
			comma = i
		case (c == '}' || c == ']') && comma >= 0:
			b[comma], comma = ' ', -1
		case c != ' ' && c != '\t' && c != '\n' && c != '\r':
			comma = -1
		}
	}
	return b
}
