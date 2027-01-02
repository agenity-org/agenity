package runtime

import (
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/agenity-org/agenity/internal/connectors"
)

// What an agent gets of the environment in which somebody started the daemon.
//
// An agent can work on something that nobody trusts, and that environment can hold
// the keys of a person. So an agent in a container gets only the names below, and
// those in AGENITY_AGENT_ENV. Without containers the agent is the same user as the
// daemon and works as the person does; there only the daemon's own secrets and the
// person's terminal are taken out. An agent whose project has a login of its own at
// a Git service gets nothing else that signs in there, in neither case (withoutSignIns).

// daemonSecrets go to no agent, whatever AGENITY_AGENT_ENV says. The settings of
// Agenity are there under both of its names, see internal/envalias.
var daemonSecrets = []string{
	"CHEPHERD_TOKEN", "AGENITY_TOKEN", // the person's, for `agenity mcp` and `agenity doctor`
	"CHEPHERD_HUB_TURN_SECRET", "AGENITY_HUB_TURN_SECRET",
	"CHEPHERD_TURN_SERVERS", "AGENITY_TURN_SERVERS", // with the password of the relay
	"CHEPHERD_WAY_OUT", "AGENITY_WAY_OUT", "CHEPHERD_WAY_OUT_TOKEN_FILE", "AGENITY_WAY_OUT_TOKEN_FILE", // no agent takes it
}

// secret says that a variable goes to no agent. The connectors name those of their services.
func secret(name string) bool {
	return slices.Contains(daemonSecrets, name) || slices.Contains(connectors.Here.Settings().Hides, name)
}

// containerInherits are the names that an agent in a container needs: the
// language, the time zone, the way to the network and to the tool server, the
// names of the models, and what the person does not want to be sent anywhere.
// LC_* belongs to them, and modelServers below.
var containerInherits = []string{
	"LANG", "LANGUAGE", "TZ",
	"HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY", "http_proxy", "https_proxy", "all_proxy", "no_proxy",
	"CHEPHERD_AGENT_MCP_URL",
	"ANTHROPIC_MODEL", "ANTHROPIC_DEFAULT_OPUS_MODEL", "ANTHROPIC_DEFAULT_SONNET_MODEL", "ANTHROPIC_DEFAULT_HAIKU_MODEL",
	"ANTHROPIC_SMALL_FAST_MODEL", "CLAUDE_CODE_SUBAGENT_MODEL", "GEMINI_MODEL", "LLM_MODEL", "OPENAI_MODEL", "OPENCODE_MODEL", "AWS_REGION",
	"CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC", "DISABLE_ERROR_REPORTING", "DISABLE_TELEMETRY", "DO_NOT_TRACK",
}

// A modelServer is another place for the models of a program: the variables that
// can hold its address, and the one with the key for it.
type modelServer struct {
	addresses []string
	key       string
}

// In a container an agent gets the address of a model server only together with
// its key, and only when nothing of the two was chosen for this agent otherwise. A
// program sends to the address whatever it can sign in with, see keylessGateway.
// An address and a key belong together when both are the daemon's, or both were
// chosen for the agent: nobody knows whether a key from elsewhere is for there.
var modelServers = []modelServer{
	{[]string{"ANTHROPIC_BASE_URL"}, "ANTHROPIC_AUTH_TOKEN"},
	{[]string{"CLAUDE_CODE_USE_BEDROCK"}, "AWS_BEARER_TOKEN_BEDROCK"},
	{[]string{"GOOGLE_GEMINI_BASE_URL"}, "GEMINI_API_KEY"},
	{[]string{"LLM_BASE_URL"}, "LLM_API_KEY"},
	{[]string{"OPENAI_API_BASE", "OPENAI_BASE_URL"}, "OPENAI_API_KEY"},
}

// goes says whether an agent gets the address and its key; set is what was chosen
// for this agent.
func (m modelServer) goes(set map[string]string) bool {
	chosen := func(name string) bool { _, ours := set[name]; return ours }
	if chosen(m.key) || slices.ContainsFunc(m.addresses, chosen) {
		return false
	}
	if m.key == "ANTHROPIC_AUTH_TOKEN" && set["ANTHROPIC_API_KEY"] != "" {
		return false // a key for the maker itself, which opencode would send there
	}
	return os.Getenv(m.key) != "" && slices.ContainsFunc(m.addresses, func(name string) bool { return os.Getenv(name) != "" })
}

// keylessGateway says whether claude-code with these variables finds its models at
// a server that is not its maker's and has no ANTHROPIC_AUTH_TOKEN for it. Then it
// sends ANTHROPIC_API_KEY there if somebody said that it may use that, and else
// the person's sign-in for claude.ai.
func keylessGateway(env map[string]string) bool {
	return foreign(env["ANTHROPIC_BASE_URL"]) && env["ANTHROPIC_AUTH_TOKEN"] == ""
}

// hostOf returns the host in the address of a model server, "" when there is no address,
// and "?" when it cannot be read: a program may read it in another way.
func hostOf(address string) string {
	if address = strings.TrimSpace(address); address == "" {
		return ""
	}
	if !strings.Contains(address, "://") {
		address = "//" + address
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" {
		return "?"
	}
	return strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
}

// foreign says whether the address of a model server of claude-code is not its maker's own.
func foreign(address string) bool {
	h := hostOf(address)
	return h != "" && h != "anthropic.com" && !strings.HasSuffix(h, ".anthropic.com")
}

// apiKey is the ANTHROPIC_API_KEY of a claude-code agent, and whether it may use it.
type apiKey struct {
	value string
	use   bool
}

// keepSignIn is the last look at the variables of a claude-code agent, now that
// those of the daemon and those that were set for it are together. In a container
// it takes the address of a server without a key out, unless the person named it in
// AGENITY_AGENT_ENV: only an address from the dashboard can still be alone here. It
// says what it did, or where the sign-in goes.
//
// The key is for the server when the address comes from the daemon's environment as
// well. An ANTHROPIC_API_KEY of the dashboard never reaches claude-code.
//
// persons says that it works with the person's own ~/.claude.json, see claudeHome.
func (r *Runtime) keepSignIn(env []string, set map[string]string, persons bool) (kept []string, key apiKey, says string) {
	has := envSliceToMap(env)
	key.value = has["ANTHROPIC_API_KEY"]
	if !keylessGateway(has) {
		return env, key, ""
	}
	if _, stored := set["ANTHROPIC_BASE_URL"]; !stored {
		key.use = true
		return env, key, ""
	}
	const repair = "Store the key of that server in the dashboard too, under the name ANTHROPIC_AUTH_TOKEN"
	if r.sharedHome() || slices.Contains(alsoInherits(), "ANTHROPIC_BASE_URL") {
		sends, and := "your sign-in for Claude", ""
		if persons && key.value != "" { // Agenity does not write into the person's ~/.claude.json
			sends += ", or your ANTHROPIC_API_KEY if Claude Code was ever told that it may use that key,"
			and = ", and unset ANTHROPIC_API_KEY: after a Yes it goes beside that one too"
		}
		return env, key, "it sends " + sends + " to the server in the ANTHROPIC_BASE_URL that is stored in the dashboard, because it has no key for it. " + repair + and
	}
	env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "ANTHROPIC_BASE_URL=") })
	return env, key, "it does not get the ANTHROPIC_BASE_URL that is stored in the dashboard: without a key it would send your sign-in for Claude there. " + repair +
		", or name ANTHROPIC_BASE_URL in AGENITY_AGENT_ENV if that server may get your sign-in"
}

// alsoInherits are the names in AGENITY_AGENT_ENV.
func alsoInherits() []string {
	return strings.FieldsFunc(os.Getenv("CHEPHERD_AGENT_ENV"), func(c rune) bool { return c == ',' || unicode.IsSpace(c) })
}

// inherits says whether an agent gets the variable when the daemon has it. set is
// what was chosen for this agent.
func inherits(name string, set map[string]string, inContainer bool) bool {
	if secret(name) {
		return false
	}
	if slices.Contains(alsoInherits(), name) {
		return true
	}
	if inContainer {
		return slices.Contains(containerInherits, name) || strings.HasPrefix(name, "LC_") && name != "LC_TERMINAL" ||
			slices.ContainsFunc(modelServers, func(m modelServer) bool {
				return (m.key == name || slices.Contains(m.addresses, name)) && m.goes(set)
			})
	}
	return !slices.Contains(personsTerminal, name)
}

// inherited returns env, which begins with the daemon's own environment, without
// what the agent does not get. What was set for this agent stays.
func (r *Runtime) inherited(env []string, set map[string]string) []string {
	for _, m := range modelServers {
		for _, address := range m.addresses {
			if os.Getenv(address) != "" && m.goes(nil) && !inherits(address, set, !r.sharedHome()) {
				fmt.Fprintf(os.Stderr, "[chepherd-spawn-env] %s: it does not get the %s of the daemon, because it has an address or a key of its own, which can be for another place. "+
					"If they belong together, store both in the dashboard\n", set["CHEPHERD_AGENT_NAME"], address)
			}
		}
	}
	return slices.DeleteFunc(env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		_, ours := set[name]
		return !ours && !inherits(name, set, !r.sharedHome())
	})
}

// aName is what the name of a variable looks like.
var aName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// EnvironmentNotes are for the person who starts the daemon: which variables the
// agents do not get and may miss, what in AGENITY_AGENT_ENV does nothing, and
// whether the sign-in for Claude goes to somebody else. They hold names and never a
// value: an address can have a password in it.
func (r *Runtime) EnvironmentNotes() (notes []string) {
	add := func(format string, a ...any) { notes = append(notes, fmt.Sprintf(format, a...)) }
	noNames := slices.ContainsFunc(alsoInherits(), func(name string) bool { return !aName.MatchString(name) })
	if noNames { // and what stands there can be a value, so it is not repeated
		add("AGENITY_AGENT_ENV takes only names of variables, with a comma between them. Values and patterns do nothing there.")
	}
	for _, name := range alsoInherits() {
		if secret(name) {
			add("AGENITY_AGENT_ENV names %s. That is a secret of Agenity's own, and no agent gets it.", name)
		} else if _, set := os.LookupEnv(name); !set && !noNames {
			add("AGENITY_AGENT_ENV names %s, which is not set here.", name)
		}
	}
	if has := envSliceToMap(r.inherited(os.Environ(), nil)); keylessGateway(has) {
		if has["ANTHROPIC_API_KEY"] == "" {
			add("Claude Code agents send your sign-in for Claude to the server in ANTHROPIC_BASE_URL, because ANTHROPIC_AUTH_TOKEN is not set here. " +
				"Claude Code does the same when you start it yourself. If ANTHROPIC_AUTH_TOKEN is stored in the dashboard, they send that instead.")
		} else {
			earlier := ""
			if r.sharedHome() { // for the others the note has the answer, see apiKey.answer
				earlier = " But an agent from before version 0.18 works with your ~/.claude.json, which keeps an earlier answer about that key, under customApiKeyResponses: after a No they send your sign-in for Claude in its place, " +
					"and after a Yes that key in any case. To be sure, set ANTHROPIC_AUTH_TOKEN to the key of that server and unset ANTHROPIC_API_KEY."
			}
			add("Claude Code agents use ANTHROPIC_API_KEY for the server in ANTHROPIC_BASE_URL, unless ANTHROPIC_AUTH_TOKEN is stored in the dashboard.%s", earlier)
		}
	}
	if r.sharedHome() {
		return notes // there the agents get all of it
	}
	var others []string
	for _, kv := range os.Environ() {
		name, value, _ := strings.Cut(kv, "=")
		if value == "" || !missed(name) || inherits(name, nil, true) {
			continue
		}
		anthropics := name == "ANTHROPIC_BASE_URL" && !foreign(value)
		if anthropics && hostOf(value) == "api.anthropic.com" {
			continue // they find that one without it
		}
		if i := slices.IndexFunc(modelServers, func(m modelServer) bool { return slices.Contains(m.addresses, name) }); i >= 0 && !anthropics {
			add("Your agents do not get %s: its key is not set here (%s). Without the key a program can send such a server the sign-in "+
				"that it has for another one. If the key is stored in the dashboard, store the address there too. "+
				"If the server needs no key, or another one, name all that it needs in AGENITY_AGENT_ENV.", name, modelServers[i].key)
			continue
		}
		others = append(others, name)
	}
	if slices.Sort(others); len(others) > 0 {
		add("Your agents do not get %s. If they need it, name it in AGENITY_AGENT_ENV.", strings.Join(others, ", "))
	}
	return notes
}

// missed says whether an agent can miss the variable: a program finds its models
// with it, signs in to them, or pushes to a repository.
func missed(name string) bool {
	if strings.HasPrefix(name, "CHEPHERD_") || strings.HasPrefix(name, "AGENITY_") {
		return false // a setting of the daemon
	}
	for _, begin := range []string{"ANTHROPIC_", "AWS_", "CLAUDE_CODE_", "GEMINI_", "GOOGLE_GEMINI_", "LLM_", "OPENAI_"} {
		if strings.HasPrefix(name, begin) {
			return !slices.Contains(personsTerminal, name)
		}
	}
	others := []string{"API_TIMEOUT_MS", "CLOUD_ML_REGION"}
	return strings.HasSuffix(name, "_API_KEY") || strings.HasSuffix(name, "_MODEL") || slices.Contains(others, name) || ofGit(name)
}
