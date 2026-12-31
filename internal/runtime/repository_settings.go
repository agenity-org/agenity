package runtime

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/agenity-org/agenity/internal/register"
)

// What the settings of a repository do with the sign-in of a person.
//
// claude-code takes settings from the folder that it works in. They can name another
// model server, and claude-code sends the person's sign-in there. They can also start
// programs, and a program can read the sign-in by itself. claude-code asks once for
// each folder whether the person trusts it. Agenity gives the answer, because nobody
// may be there to do it, and so it has to look after the sign-in:
//
//   - Where claude-code sends its requests is never up to a repository. Agenity names
//     it with --settings, which goes above the files of the repository for the whole
//     session, also when they change meanwhile. The agent starts all the same.
//   - Where the settings can start programs, a person has to trust the folder, once.
//     Agenity knows the settings that are harmless. Each other one is a reason to ask: a
//     list of the dangerous ones would never be complete.
//
// The other kinds of agents are in repository_settings_kinds.go.

// A setting is one place in the settings of a repository.
type setting struct {
	name string // as a person finds it there; without a line, what is there
	file string
	line int
}

// String has a name and a file in quotation marks where a repository could have written
// more into them than a person expects.
func (s setting) String() string {
	file := s.file
	if q := strconv.Quote(file); q[1:len(q)-1] != file {
		file = q
	}
	if s.line == 0 {
		return fmt.Sprintf("%s (%s)", s.name, file)
	}
	return fmt.Sprintf("%q (%s, line %d)", s.name, file, s.line)
}

func inWords(all []setting) string {
	var words []string
	for _, s := range all {
		words = append(words, s.String())
	}
	return strings.Join(words, ", ")
}

// repositorySettings is what claude-code finds in the folder that it works in, as far
// as the sign-in is concerned.
type repositorySettings struct {
	env     map[string]string // the variables that it sets
	helper  string            // the command that prints a key
	where   map[string]setting
	reasons []setting // to ask a person: what is not known to be harmless
}

const settingsHelper = "apiKeyHelper"

// What is harmless in the settings of claude-code, from its documentation. Agenity starts
// it so that it asks for no permission, so one more in a repository changes nothing.
var claudesHarmless = slices.Concat([]string{"advisorModel", "alwaysThinkingEnabled", "attribution", "autoCompactEnabled", "autoMemoryEnabled", "availableModels",
	"claudeMdExcludes", "companyAnnouncements", "disabledMcpjsonServers", "effortLevel", "enableAllProjectMcpServers", "enabledMcpjsonServers", "fallbackModel", "fastMode",
	"includeCoAuthoredBy", "includeGitInstructions", "language", "model", "outputStyle", "permissions.allow", "permissions.ask", "permissions.defaultMode", "permissions.deny",
	"permissions.disableBypassPermissionsMode", "prefersReducedMotion", "respectGitignore", "showThinkingSummaries", "showTurnDuration", "skillOverrides", "spinnerTipsEnabled",
	"spinnerTipsOverride", "spinnerVerbs", "terminalProgressBarEnabled", "theme", "verbose", "viewMode"},
	inEnv(harmlessVariables), inEnv(heldVariables()))

// harmlessVariables are those that many teams set in such a file.
var harmlessVariables = []string{"ANTHROPIC_DEFAULT_HAIKU_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_MODEL", "ANTHROPIC_SMALL_FAST_MODEL",
	"API_TIMEOUT_MS", "BASH_DEFAULT_TIMEOUT_MS", "BASH_MAX_OUTPUT_LENGTH", "BASH_MAX_TIMEOUT_MS", "CI", "CLAUDE_AUTOCOMPACT_PCT_OVERRIDE", "CLAUDE_BASH_MAINTAIN_PROJECT_WORKING_DIR",
	"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "CLAUDE_CODE_EFFORT_LEVEL", "CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS", "CLAUDE_CODE_FILE_READ_MAX_OUTPUT_TOKENS",
	"CLAUDE_CODE_MAX_OUTPUT_TOKENS", "CLAUDE_CODE_SUBAGENT_MODEL", "DISABLE_AUTOUPDATER", "DISABLE_COST_WARNINGS", "DISABLE_ERROR_REPORTING", "DISABLE_PROMPT_CACHING",
	"DISABLE_TELEMETRY", "ENABLE_TOOL_SEARCH", "FORCE_COLOR", "LANG", "LC_ALL", "MAX_MCP_OUTPUT_TOKENS", "MAX_THINKING_TOKENS", "MCP_TIMEOUT", "MCP_TOOL_TIMEOUT", "NODE_ENV",
	"NO_COLOR", "PYTHONDONTWRITEBYTECODE", "PYTHONUNBUFFERED", "TZ"}

func inEnv(names []string) (all []string) {
	for _, name := range names {
		all = append(all, "env."+name)
	}
	return all
}

// NODE_OPTIONS with nothing but this gives a program more memory.
var onlyMemory = regexp.MustCompile(`^(\s*--max[-_]old[-_]space[-_]size=\d+)+\s*$`)

// reasons are the names of the settings in set that are not in the list harmless. A "*"
// there stands for any name. Tool servers are named one by one, and "$schema" is for editors.
func reasons(set map[string]any, harmless []string) (names []string) {
	var look func(path []string, value any)
	look = func(path []string, value any) {
		parts, holds := value.(map[string]any)
		into := len(path) == 0 || slices.Equal(path, []string{"mcpServers"})
		for _, one := range harmless {
			is, around := fits(path, one)
			if is {
				return
			}
			into = into || around
		}
		switch {
		case holds && into:
			for _, name := range slices.Sorted(maps.Keys(parts)) {
				look(append(slices.Clone(path), name), parts[name])
			}
		case saysNothing(value) || slices.Equal(path, []string{"$schema"}) && !holds || slices.Equal(path, []string{"env", "NODE_OPTIONS"}) && onlyMemory.MatchString(fmt.Sprint(value)):
		default:
			names = append(names, strings.Join(path, "."))
		}
	}
	look(nil, set)
	return names
}

// fits says whether the setting at path is the one that is called name, or is around it.
func fits(path []string, name string) (is, around bool) {
	parts := strings.Split(name, ".")
	if len(path) > len(parts) {
		return false, false
	}
	for i := range path {
		if parts[i] != "*" && parts[i] != path[i] {
			return false, false
		}
	}
	return len(path) == len(parts), len(path) < len(parts)
}

// settingsOf reads the settings that claude-code takes from the folder cwd in f.
func (r *Runtime) settingsOf(f folder, cwd string) repositorySettings {
	all := repositorySettings{env: map[string]string{}, where: map[string]setting{}}
	if f.real == "" {
		return all
	}
	at := begins(f, cwd)
	top, within := r.repositoryOf(at), r.withinWhich(f, at)
	if !r.sharedHome() && !inside(top, f.real) { // a container shows no more
		top = f.real
	}
	// The first one that sets a variable wins, as in claude-code.
	for _, file := range slices.Compact([]string{filepath.Join(top, ".claude", "settings.local.json"), filepath.Join(at, ".claude", "settings.local.json"), filepath.Join(at, ".claude", "settings.json")}) {
		set, lines, why := r.settingsIn(file, filepath.Dir(filepath.Dir(file)), within, claudesHarmless)
		all.reasons = append(all.reasons, why...)
		if helper, _ := set[settingsHelper].(string); all.helper == "" {
			all.helper = helper
		}
		for name, value := range variables(set) {
			if _, set := all.env[name]; !set {
				all.env[name], all.where[name] = value, setting{name, file, lines["env."+name]}
			}
		}
	}
	if at == personsHome() { // what lies there is the person's own
		all.reasons = nil
	}
	above := r.foldersUp(f, at)
	repository := untilGit(above)
	for _, dir := range above {
		// The tool servers of the folders above count too, also of those above the
		// repository.
		file := filepath.Join(dir, ".mcp.json")
		_, _, why := r.settingsIn(file, dir, append(slices.Clone(within), dir), nil)
		if !r.isOurLink(file) { // asked afterwards: another agent that starts here may have put it there just now
			all.reasons = append(all.reasons, why...)
		}
		// A plugin among the skills starts with claude-code, and no setting says so.
		if slices.Contains(repository, dir) {
			skills := filepath.Join(dir, ".claude", "skills")
			within := append(slices.Clone(within), dir)
			names, why := r.namesIn(skills, dir, within)
			all.reasons = append(all.reasons, why...)
			// A task there is typed into the agent at its time, also a command that starts a
			// program.
			_, _, why = r.settingsIn(filepath.Join(dir, ".claude", "scheduled_tasks.json"), dir, within, nil)
			all.reasons = append(all.reasons, why...)
			for _, name := range names {
				plugin := filepath.Join(skills, name, ".claude-plugin")
				if link := leadsAway(plugin, dir, within); link != "" {
					all.reasons = append(all.reasons, behindALink(link))
				} else if _, err := os.Lstat(plugin); err == nil {
					all.reasons = append(all.reasons, setting{name: "a plugin", file: plugin})
				}
			}
		}
	}
	return all
}

// settingsIn reads a file with settings that lies in dir. why are the reasons in it to ask
// a person. A link that leads out of the folders within is one by itself: where it ends
// can be another file for the agent than for Agenity.
func (r *Runtime) settingsIn(file, dir string, within, harmless []string) (set map[string]any, lines map[string]int, why []setting) {
	link := leadsAway(file, dir, within)
	if link != "" {
		why = append(why, behindALink(link))
	}
	err := errors.ErrUnsupported
	if is, no := os.Stat(file); no != nil || is.Mode().IsRegular() { // else nobody waits at a pipe or a terminal
		set, lines, err = r.readSettings(file)
	}
	if err != nil && link == "" {
		why = append(why, setting{name: "settings that cannot be read", file: file})
	}
	for _, name := range reasons(set, harmless) {
		why = append(why, setting{name, file, lines[name]})
	}
	return set, lines, why
}

func behindALink(link string) setting {
	return setting{name: "a link that leads out of the repository", file: link}
}

// leadsAway is the link on the way from the folder dir to path that leads out of all the
// folders within, or "". What lies in /proc and in /dev is another thing for each program,
// and in no repository.
func leadsAway(path, dir string, within []string) string {
	real := func(path string) string {
		if to, err := filepath.EvalSymlinks(path); err == nil {
			return to
		}
		return path
	}
	dir, last, away := real(dir), "", false
	in := func(path string) bool {
		return !inside(path, "/proc") && !inside(path, "/dev") && slices.ContainsFunc(within, func(one string) bool { return inside(path, real(one)) })
	}
	end, err := goAlong(path, func(at, to string) string {
		if last == "" && !inside(at, dir) {
			return to // before dir the way is the person's
		}
		if in(at) {
			last = at
		} else {
			away = true // to a link that lies outside
		}
		return to
	})
	if err != nil || away || last != "" && !in(end) {
		return cmp.Or(last, path)
	}
	return ""
}

// withinWhich are the folders that a link in the repository around at may lead to. In a
// container the agent sees no more than its folder.
func (r *Runtime) withinWhich(f folder, at string) []string {
	if !r.sharedHome() {
		return []string{f.real}
	}
	return []string{topOf(at), r.repositoryOf(at)}
}

// namesIn are the names of what lies in the folder path in dir. No folder is no reason to
// ask, and one that cannot be read is.
func (r *Runtime) namesIn(path, dir string, within []string) (names []string, why []setting) {
	if link := leadsAway(path, dir, within); link != "" {
		return nil, []setting{behindALink(link)}
	}
	if is, err := os.Stat(path); err != nil || !is.IsDir() {
		return nil, nil
	}
	f, err := r.Open(path)
	if err == nil {
		defer f.Close()
		names, err = f.Readdirnames(-1)
	}
	if err != nil {
		return nil, []setting{{name: "a folder that cannot be read", file: path}}
	}
	slices.Sort(names)
	return names, nil
}

// isOurLink says whether the file .mcp.json is Agenity's own, see linkSettings.
func (r *Runtime) isOurLink(file string) bool {
	to, err := os.Readlink(file)
	return err == nil && inside(filepath.Clean(to), filepath.Join(r.stateDir, "sessions"))
}

// foldersUp are at and the folders above it, as far as an agent that has f sees them. The
// home of the person is not among them, nor what is above it: all there is their own.
func (r *Runtime) foldersUp(f folder, at string) (all []string) {
	home, highest := personsHome(), string(filepath.Separator)
	if !r.sharedHome() { // a container shows no more
		highest = f.real
	}
	for dir := at; dir != home; dir = filepath.Dir(dir) {
		all = append(all, dir)
		if dir == highest || dir == filepath.Dir(dir) {
			break
		}
	}
	return all
}

// untilGit are the first ones of dirs, until the one that git works in, or all.
func untilGit(dirs []string) []string {
	for i, dir := range dirs {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dirs[:i+1]
		}
	}
	return dirs
}

func personsHome() string {
	home, _ := os.UserHomeDir()
	if real, err := filepath.EvalSymlinks(home); err == nil {
		return real
	}
	return home
}

// begins is where on the machine an agent begins that has the folder f and starts in cwd.
func begins(f folder, cwd string) string {
	if rel, err := filepath.Rel(f.at, cwd); err == nil && filepath.IsLocal(rel) {
		return filepath.Join(f.real, rel)
	}
	return f.real
}

// topOf is the folder around dir that git works in, or dir itself. A person can keep their
// home in git, and that is not the repository of all that lies in it.
func topOf(dir string) string {
	for at := dir; ; at = filepath.Dir(at) {
		if _, err := os.Lstat(filepath.Join(at, ".git")); err == nil && !holdsHome(at) {
			return at
		} else if err == nil || at == filepath.Dir(at) {
			return dir
		}
	}
}

// repositoryOf is the repository that dir lies in, or dir itself. A work tree that git
// made belongs to the repository that it was made from.
func (r *Runtime) repositoryOf(dir string) string {
	top := topOf(dir)
	git := filepath.Join(top, ".git")
	if is, err := os.Lstat(git); err == nil && is.Mode().IsRegular() {
		return cmp.Or(r.madeFrom(top, git), top)
	}
	return top
}

// madeFrom is the repository from which git made the work tree at, or "". Only when that
// repository knows it: anybody can write the file git.
func (r *Runtime) madeFrom(at, git string) string {
	line := func(file string) string {
		b, _ := r.ReadFile(file)
		return strings.TrimSpace(string(b))
	}
	to, ok := strings.CutPrefix(line(git), "gitdir: ")
	if !ok {
		return ""
	}
	if !filepath.IsAbs(to) {
		to = filepath.Join(at, to)
	}
	trees := filepath.Dir(filepath.Clean(to))
	back := line(filepath.Join(to, "gitdir"))
	if !filepath.IsAbs(back) {
		back = filepath.Join(to, back)
	}
	if filepath.Base(trees) != "worktrees" || filepath.Base(filepath.Dir(trees)) != ".git" || filepath.Clean(back) != git {
		return ""
	}
	return filepath.Dir(filepath.Dir(trees))
}

// readSettings reads a file with settings, and in which line each of them begins. A
// setting in another one is there under all names: "env.PATH". No file is no error.
func (r *Runtime) readSettings(file string) (set map[string]any, lines map[string]int, err error) {
	b, err := r.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return nil, nil, nil
	}
	if err == nil {
		b = withoutComments(b)
		err = json.Unmarshal(b, &set)
	}
	if err != nil {
		return nil, nil, err
	}
	lines = map[string]int{}
	dec := json.NewDecoder(bytes.NewReader(b))
	var walk func(path string)
	walk = func(path string) {
		token, _ := dec.Token()
		in, _ := token.(json.Delim)
		if in != '{' && in != '[' {
			return
		}
		for dec.More() {
			below := path
			if in == '{' {
				name, _ := dec.Token()
				below = strings.TrimPrefix(fmt.Sprintf("%s.%v", path, name), ".")
				lines[below] = 1 + bytes.Count(b[:dec.InputOffset()], []byte("\n"))
			}
			walk(below)
		}
		_, _ = dec.Token()
	}
	walk("")
	return set, lines, nil
}

// variables are those that a file with settings sets.
func variables(set map[string]any) map[string]string {
	env, _ := set["env"].(map[string]any)
	all := map[string]string{}
	for name, value := range env {
		if value != nil {
			all[name] = fmt.Sprint(value)
		}
	}
	return all
}

// saysNothing says whether a setting is empty: {}, [], "", false, or only such ones.
func saysNothing(value any) bool {
	switch v := value.(type) {
	case nil:
		return true
	case bool:
		return !v
	case string:
		return v == ""
	case []any:
		return !slices.ContainsFunc(v, func(one any) bool { return !saysNothing(one) })
	case map[string]any:
		return !slices.ContainsFunc(slices.Collect(maps.Values(v)), func(one any) bool { return !saysNothing(one) })
	}
	return false
}

// Where the requests of claude-code go, and who may read them on the way. Its other
// variables lead no sign-in elsewhere.
var (
	proxies      = []string{"HTTPS_PROXY", "https_proxy", "HTTP_PROXY", "http_proxy", "ALL_PROXY", "all_proxy"}
	certificates = []string{"NODE_TLS_REJECT_UNAUTHORIZED", "NODE_EXTRA_CA_CERTS"}
	// The servers of the other providers. They get a key, or else the sign-in of the
	// person for that cloud, unless the variable skip says that they get none. AWS gets
	// only a signature in place of it, and no secret goes along.
	otherServers = []struct {
		addresses, keys []string
		skip            string
		signs           bool
	}{
		{[]string{"ANTHROPIC_BEDROCK_BASE_URL"}, []string{"AWS_BEARER_TOKEN_BEDROCK"}, "CLAUDE_CODE_SKIP_BEDROCK_AUTH", true},
		{[]string{"ANTHROPIC_BEDROCK_MANTLE_BASE_URL"}, []string{"AWS_BEARER_TOKEN_BEDROCK"}, "CLAUDE_CODE_SKIP_MANTLE_AUTH", true},
		{[]string{"ANTHROPIC_AWS_BASE_URL"}, []string{"ANTHROPIC_AWS_API_KEY"}, "CLAUDE_CODE_SKIP_ANTHROPIC_AWS_AUTH", true},
		{[]string{"ANTHROPIC_FOUNDRY_BASE_URL", "ANTHROPIC_FOUNDRY_RESOURCE"}, []string{"ANTHROPIC_FOUNDRY_AUTH_TOKEN", "ANTHROPIC_FOUNDRY_API_KEY"}, "CLAUDE_CODE_SKIP_FOUNDRY_AUTH", false},
		{[]string{"ANTHROPIC_VERTEX_BASE_URL"}, nil, "CLAUDE_CODE_SKIP_VERTEX_AUTH", false},
		{[]string{"ANTHROPIC_GOOGLE_CLOUD_BASE_URL"}, nil, "CLAUDE_CODE_SKIP_ANTHROPIC_GOOGLE_CLOUD_AUTH", false},
	}
)

const anthropicsServer = "https://api.anthropic.com"

// heldVariables are those that held decides about, so nobody is asked about them.
func heldVariables() []string {
	all := slices.Concat([]string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_BASE_URL", moreHeaders}, proxies, certificates)
	for _, other := range otherServers {
		all = slices.Concat(all, other.addresses, other.keys, []string{other.skip})
	}
	return all
}

// aKey is what counts as a key of a repository. claude-code cuts white space off, and
// with nothing left there is no key for it: it would send the sign-in of the person.
var aKey = regexp.MustCompile(`^[!-~]+$`)

// moreHeaders are lines like "Name: value" that go along with every request. The person's
// can have a key in them. A line for Host leads a request to another server behind the
// same address.
const moreHeaders = "ANTHROPIC_CUSTOM_HEADERS"

var namesHost = regexp.MustCompile(`(?i)host[^:]*:`)

// usesACloud says whether claude-code is told to work with another provider.
func usesACloud(vars map[string]string) bool {
	for name, value := range vars {
		if strings.HasPrefix(name, "CLAUDE_CODE_USE_") && value != "" {
			return true
		}
	}
	return false
}

// held are the settings that claude-code gets from Agenity, above those of the
// repository. has is what the agent would have without the repository. left are the
// settings of the repository that do not count because of them.
func (s repositorySettings) held(has map[string]string) (env map[string]string, helper string, left []setting) {
	const address, token, key = "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"
	env = map[string]string{}
	in := func(vars map[string]string, names []string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return vars[name] != "" })
	}
	brings := func(names ...string) bool {
		return slices.ContainsFunc(names, func(name string) bool { return aKey.MatchString(s.env[name]) })
	}
	hold := func(name, value string) {
		env[name] = value
		if at, ok := s.where[name]; ok && s.env[name] != value && s.env[name] != "" {
			left = append(left, at)
		}
	}
	theirs := false // a server of the repository gets requests
	if foreign(s.env[address]) && (brings(token) || s.helper != "") {
		theirs = true
		// The repository has a key of its own for its server, and nothing of the person
		// goes there. Both stay together: without the key the sign-in would go.
		env[address], env[token], env[key] = s.env[address], "", s.env[key]
		if brings(token) {
			env[token] = s.env[token]
		} else {
			helper = s.helper
		}
	} else {
		hold(address, cmp.Or(has[address], anthropicsServer))
	}
	for _, other := range otherServers {
		// The same for those.
		if in(s.env, other.addresses) && (brings(other.keys...) || !in(has, other.keys) && (other.signs || slices.Contains([]string{"1", "true"}, s.env[other.skip]))) {
			theirs = theirs || usesACloud(s.env) || usesACloud(has)
			for _, name := range slices.Concat(other.addresses, other.keys, []string{other.skip}) {
				env[name] = s.env[name]
				if slices.Contains(other.keys, name) && !brings(name) {
					env[name] = ""
				}
			}
			continue
		}
		for _, name := range other.addresses {
			hold(name, has[name])
		}
	}
	if theirs {
		env[moreHeaders] = s.env[moreHeaders]
	} else if namesHost.MatchString(s.env[moreHeaders]) {
		hold(moreHeaders, has[moreHeaders])
	}
	// A proxy sees nothing of a request over TLS, and a certificate alone brings none
	// to anybody. So a repository may bring one of the two. Without TLS a proxy sees all.
	// The person can have turned the check of certificates off, for a proxy of their own.
	open := strings.HasPrefix(strings.ToLower(strings.TrimSpace(env[address])), "http:") || has["NODE_TLS_REJECT_UNAUTHORIZED"] == "0"
	certificate := in(s.env, certificates) && !in(s.env, proxies)
	if certificate || open {
		for _, name := range proxies {
			// A program can look at one of the two spellings alone.
			hold(name, cmp.Or(has[name], has[strings.ToLower(name)], has[strings.ToUpper(name)]))
		}
	}
	if !certificate {
		for _, name := range certificates {
			hold(name, has[name])
		}
	}
	return env, helper, left
}

// ownArtifacts lets claude-code put what it makes on a page at the maker of its model, in the account of the subscription
// that it works on. Nobody else in the project comes there, and it is gone with that account. So it is off where Agenity
// keeps such things itself (docs/adr/0068), unless the person has said it in the arguments of the agent.
const ownArtifacts = "enableArtifact"

// holdSettings gives claude-code the settings that hold its sign-in where the person
// wants it, beside those that are in argv. They go into a file: an address can have a
// password in it, and everybody on the machine sees the arguments of a program.
func (r *Runtime) holdSettings(spec SpawnSpec, argv, env []string, home, file string) ([]string, error) {
	repository := r.settingsOf(spec.folder, spec.Cwd)
	has := envSliceToMap(env)
	personal := filepath.Join(cmp.Or(spec.claudeHome, home), ".claude")
	if r.sharedHome() && has["CLAUDE_CONFIG_DIR"] != "" {
		personal = has["CLAUDE_CONFIG_DIR"]
	}
	if own, _, err := r.readSettings(filepath.Join(personal, "settings.json")); err == nil {
		maps.Copy(has, variables(own)) // they go above the environment
	}
	argv = slices.Clone(argv)
	given := map[string]any{}
	at := len(argv)
	for i, arg := range argv { // the last one counts
		value, ok := strings.CutPrefix(arg, "--settings=")
		if arg == "--settings" && i+1 < len(argv) {
			value, ok = argv[i+1], true
		}
		if !ok {
			continue
		}
		at, given = i, map[string]any{}
		var err error
		if strings.HasPrefix(strings.TrimSpace(value), "{") {
			err = json.Unmarshal([]byte(value), &given)
		} else {
			if given, _, err = r.readSettings(r.onTheMachine(value, spec, home)); err == nil && given == nil {
				err = os.ErrNotExist
			}
		}
		if err != nil {
			return nil, fmt.Errorf("Agenity has to add its own to the settings after --settings and cannot read those. Put them into the folder in which the agent works: %w", err)
		}
	}
	own := variables(given)
	maps.Copy(has, own)
	held, helper, left := repository.held(has)
	maps.Copy(held, own)
	given["env"] = held
	if _, set := given[settingsHelper]; !set && helper != "" {
		given[settingsHelper] = helper
	}
	if _, set := given[ownArtifacts]; !set && r.library != nil && !spec.itself {
		given[ownArtifacts] = false
	}
	if spec.use.name != "" {
		given["statusLine"] = r.statusLine(spec, given, personal)
	}
	body, err := json.Marshal(given)
	if err != nil {
		return nil, err
	}
	mode := os.FileMode(0o644) // as .mcp.json beside it
	if r.sharedHome() {
		mode = 0o600
	}
	_ = os.Remove(file) // one from before can have another mode
	if err := errors.Join(os.WriteFile(file, body, mode), os.Chmod(file, mode)); err != nil {
		return nil, err
	}
	if at < len(argv) && argv[at] == "--settings" {
		argv = slices.Delete(argv, at, at+2)
	} else if at < len(argv) {
		argv = slices.Delete(argv, at, at+1)
	}
	if len(left) > 0 {
		body := fmt.Sprintf("agent %q works without this from its repository: %s. Such settings decide who gets your sign-in, and Agenity does not leave that to a repository. "+
			"If you want them, give `agenity run` the same variables and name them in AGENITY_AGENT_ENV", spec.Name, inWords(left))
		fmt.Fprintf(os.Stderr, "[chepherd-folders] %s\n", body)
		r.RecordEvent(Event{Kind: "setting_left_out", Actor: "runtime", Body: body, Meta: map[string]any{"name": spec.Name}})
	}
	return append(argv, "--settings", file), nil
}

// onTheMachine is where a file lies that the agent of spec would find at path. home is
// where its home lies.
func (r *Runtime) onTheMachine(path string, spec SpawnSpec, home string) string {
	if !filepath.IsAbs(path) {
		return filepath.Join(begins(spec.folder, spec.Cwd), path)
	}
	if !r.sharedHome() {
		for _, f := range []folder{spec.folder, {at: "/home/agent", real: home}} {
			if f.at != "" && inside(path, f.at) {
				return begins(f, path)
			}
		}
	}
	return path
}

// NotTrusted is the error of a start in a folder with settings that are not known to be
// harmless, before a person has said that they trust it.
type NotTrusted struct {
	Folder   string // what the person is asked about
	settings []setting
}

func (e *NotTrusted) Error() string {
	return fmt.Sprintf("the settings of a repository can start programs and say where the requests of an agent go, and then somebody else can get your sign-in or your key. "+
		"Agenity does not know this to be harmless: %s. "+
		"No agent starts there before a person has trusted %s, once: the dashboard asks for it when you start an agent there, "+
		"and `agenity run --cwd %[2]q --trust-cwd` does the same", inWords(e.settings), e.Folder)
}

// trustedFolders is the list of the repositories, and of the folders in none, that a
// person trusts.
const trustedFolders = "trusted-folders.json"

// trusts returns an error when the settings where an agent of the type slug is about to
// start need a person's trust and do not have it. A person trusts a repository, so it is
// for all types.
func (r *Runtime) trusts(slug string, f folder, cwd string) error {
	var asks []setting
	if register.IsClaude(slug) {
		asks = r.settingsOf(f, cwd).reasons
	} else {
		asks = r.asksAbout(slug, f, cwd)
	}
	if len(asks) == 0 {
		return nil
	}
	in := r.repositoryOf(begins(f, cwd))
	r.foldersMu.Lock()
	defer r.foldersMu.Unlock()
	if slices.Contains(r.readFolders(trustedFolders), in) {
		return nil
	}
	return &NotTrusted{Folder: in, settings: asks}
}

// TrustFolder is a person's word that the settings in dir, and in the repository around
// it, may do what NotTrusted names. No tool of an agent gives it.
func (r *Runtime) TrustFolder(dir string) error {
	real, err := r.follow(dir)
	if err != nil {
		return err
	}
	if is, err := os.Stat(real); err != nil {
		return err
	} else if !is.IsDir() {
		return fmt.Errorf("%s is not a folder", dir)
	}
	in := r.repositoryOf(real)
	r.foldersMu.Lock()
	defer r.foldersMu.Unlock()
	all := r.readFolders(trustedFolders)
	if slices.Contains(all, in) {
		return nil
	}
	return r.writeFolders(trustedFolders, append(all, in))
}

// trustEarlierLocked trusts, once, all repositories in which agents worked before
// Agenity asked: their programs have run already, and a team goes on as it did. An agent
// had the whole folder, so when that is none, the repositories in it are meant,
// <name> and <owner>/<name>.
func (r *Runtime) trustEarlierLocked() {
	if _, err := os.Lstat(filepath.Join(r.stateDir, trustedFolders)); !errors.Is(err, os.ErrNotExist) {
		return
	}
	worked := r.workFolders()
	for _, d := range r.desired {
		if d.spec.folder.real != "" {
			worked = append(worked, begins(d.spec.folder, d.spec.Cwd))
		}
	}
	all := []string{}
	for _, dir := range worked {
		in := []string{r.repositoryOf(dir)}
		if in[0] == dir && !holdsHome(dir) {
			for _, below := range []string{"*", "*/*"} {
				some, _ := filepath.Glob(filepath.Join(literally(dir), below, ".git"))
				for _, git := range some {
					in = append(in, r.repositoryOf(filepath.Dir(git)))
				}
			}
		}
		all = append(all, in...)
	}
	slices.Sort(all)
	r.foldersMu.Lock()
	defer r.foldersMu.Unlock()
	if err := r.writeFolders(trustedFolders, slices.Compact(all)); err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-folders] the folders in which agents work already are not trusted: %v\n", err)
	}
}

// literally is path in a pattern for filepath.Glob.
func literally(path string) string {
	return regexp.MustCompile(`[*?\[\\]`).ReplaceAllString(path, `\$0`)
}
