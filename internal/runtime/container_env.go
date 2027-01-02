package runtime

import (
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/register"
)

// How an agent's variables get into its container.
//
// `-e NAME=VALUE` would show every key in the process list of the machine and
// in each log line that prints the command. The engines also take
// `-e NAME`: the client reads the value from its own environment and sends it
// to the engine, also when that listens on a socket (places.Engine.Command).
//
// But the client runs on that environment as well, so PATH, the address of its engine or
// HTTPS_PROXY of an agent may not simply be put there. Only names that no
// client reads go in as they are. Any other travels as _AGENT_ENV_<NAME>, and
// a shell in the container gives it its own name before the agent starts.

const envCarrier = "_AGENT_ENV_"

// containerFixedEnv are the variables that SpawnArgs sets itself, as
// NAME=VALUE. The agent's own value for them is left out.
var containerFixedEnv = map[string]bool{
	"HOME":                true,
	"TERM":                true,
	"COLORTERM":           true,
	"DISABLE_AUTOUPDATER": true,
	"COPILOT_AUTO_UPDATE": true,
	"COPILOT_ALLOW_ALL":   true,
}

// agentOnlyEnv are names that Agenity hands to agents and that mean nothing to
// the engines, as those of the Git services (ofGit). Another name still reaches the agent, except a few that
// bash keeps for itself, such as UID; `env` in its container shows it with
// the prefix. The names for keys of the makers of models stand in the register.
var agentOnlyEnv = map[string]bool{
	"NEW_API_KEY":     true,
	"OPENAI_API_KEY":  true,
	"OPENAI_BASE_URL": true,
	"OPENCODE_MODEL":  true,

	"CLAUDE_CODE_RESUME_THRESHOLD_MINUTES": true,
	configFolderEnv:                        true,
	signInFolderEnv:                        true,
}

// agentOnly says whether a name means nothing to the engines. A connector names the variable of its key itself, and
// only an ending that no client has for a setting of its own is believed.
func agentOnly(name string) bool {
	if agentOnlyEnv[name] || ofGit(name) || strings.HasPrefix(name, "CHEPHERD_") || strings.HasPrefix(name, "AGENITY_") {
		return true
	}
	return strings.HasSuffix(name, "_API_KEY") && slices.ContainsFunc(register.Current().Providers, func(p register.Provider) bool { return p.Env == name })
}

var shellName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// containerEnv returns the -e arguments for the agent's variables (names
// only), the command to run in the container, and the environment for the
// client of an engine. cut are the characters that this client removes in
// front of a name. A variable that is left out is named in the log.
func containerEnv(agentName string, env, argv []string, cut string) (flags, command, clientEnv []string) {
	clientEnv = os.Environ()
	own := envSliceToMap(clientEnv)
	vars := make(map[string]string, len(env))
	for _, kv := range env {
		if name, value, ok := strings.Cut(kv, "="); ok {
			vars[strings.TrimLeft(name, cut)] = value // the last one wins, as with -e
		}
	}
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)

	rename := ""
	for _, name := range names {
		value := vars[name]
		ownValue, inherited := own[name]
		inherited = inherited && ownValue == value
		leftOut := ""
		switch {
		case containerFixedEnv[name]:
			if inherited {
				continue // the daemon's own, never meant for the container
			}
			leftOut = "the container has its own value"
		case name == "":
			leftOut = "it has no name"
		case strings.HasSuffix(name, "*"):
			leftOut = "what starts the container takes such a name for a pattern over its whole environment"
		case inherited:
			// The client has it already.
		case agentOnly(name):
			clientEnv = append(clientEnv, name+"="+value)
		case strings.HasPrefix(name, "BASH_FUNC_"):
			leftOut = "it would be a function in an engine that is a shell script"
		case !shellName.MatchString(name):
			// A shell cannot set it, and no client has a setting like that.
			clientEnv = append(clientEnv, name+"="+value)
		default:
			carrier := envCarrier + name
			rename += `export ` + name + `="$` + carrier + `"; unset ` + carrier + `; `
			clientEnv = append(clientEnv, carrier+"="+value)
			name = carrier
		}
		if leftOut != "" {
			fmt.Fprintf(os.Stderr, "[chepherd-spawn-env] %s: the variable %q is left out: %s\n", agentName, name, leftOut)
			continue
		}
		flags = append(flags, "-e", name)
	}
	if rename == "" {
		return flags, argv, clientEnv
	}
	// bash, as in the image's entrypoint: dash drops names like "with.dot".
	return flags, append([]string{"/bin/bash", "-c", rename + `exec "$@"`, "bash"}, argv...), clientEnv
}

// ofGit says whether the programs of an agent look into this variable for the token of a Git service.
func ofGit(name string) bool {
	return slices.ContainsFunc(forge.All(), func(its forge.Entry) bool { return slices.Contains(its.Tokens, name) })
}
