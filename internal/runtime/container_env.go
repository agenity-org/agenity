package runtime

import (
	"os"
	"regexp"
	"sort"
	"strings"
)

// How an agent's variables get into its container.
//
// `-e NAME=VALUE` would show every key in the process list of the machine and
// in each log line that prints the command. podman and docker also take
// `-e NAME`: the client reads the value from its own environment and sends it
// to the engine, also when that listens on a socket (podman --remote).
//
// But the client runs on that environment as well, so PATH, DOCKER_HOST or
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
// podman and docker. A name that is missing here still reaches the agent; it
// is only not visible to `podman exec <agent> env` under its own name.
var agentOnlyEnv = map[string]bool{
	"ANTHROPIC_API_KEY":  true,
	"BITBUCKET_TOKEN":    true,
	"CEREBRAS_API_KEY":   true,
	"DASHSCOPE_API_KEY":  true,
	"GEMINI_API_KEY":     true,
	"GH_TOKEN":           true,
	"GITEA_TOKEN":        true,
	"GITHUB_TOKEN":       true,
	"GITLAB_TOKEN":       true,
	"GROQ_API_KEY":       true,
	"NEW_API_KEY":        true,
	"OPENAI_API_KEY":     true,
	"OPENAI_BASE_URL":    true,
	"OPENCODE_MODEL":     true,
	"OPENROUTER_API_KEY": true,
}

var shellName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// containerEnv returns the -e arguments for the agent's variables (names
// only), the command to run in the container, and the environment for the
// podman or docker client.
func containerEnv(env, argv []string) (flags, command, clientEnv []string) {
	clientEnv = os.Environ()
	own := envSliceToMap(clientEnv)
	vars := envSliceToMap(env)
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)

	rename := ""
	for _, name := range names {
		value := vars[name]
		ownValue, inherited := own[name]
		switch {
		case name == "" || containerFixedEnv[name]:
			continue
		case strings.HasSuffix(name, "*"):
			continue // podman reads it as a pattern over its whole environment
		case inherited && ownValue == value:
			// The client has it already.
		case agentOnlyEnv[name] || strings.HasPrefix(name, "CHEPHERD_") || strings.HasPrefix(name, "AGENITY_"):
			clientEnv = append(clientEnv, name+"="+value)
		case strings.HasPrefix(name, "BASH_FUNC_"):
			continue // a function for a client that is a shell script
		case !shellName.MatchString(name):
			// A shell cannot set it, and no client has a setting like that.
			clientEnv = append(clientEnv, name+"="+value)
		default:
			carrier := envCarrier + name
			rename += `export ` + name + `="$` + carrier + `"; unset ` + carrier + `; `
			clientEnv = append(clientEnv, carrier+"="+value)
			name = carrier
		}
		flags = append(flags, "-e", name)
	}
	if rename == "" {
		return flags, argv, clientEnv
	}
	// bash, as in the image's entrypoint: dash drops names like "with.dot".
	return flags, append([]string{"/bin/bash", "-c", rename + `exec "$@"`, "bash"}, argv...), clientEnv
}
