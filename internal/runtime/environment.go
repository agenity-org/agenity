package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/browsers"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/texts"
)

// Where an agent works no model can know, so each one is told, on every model: the place, the
// repository, the tool servers, what the installation says about itself, and what the person
// wrote about the place (docs/adr/0014 and 0080).

// environmentFile is where an installation puts what agents have to know about it. Whoever
// builds the image or runs the daemon writes it; AGENITY_ENVIRONMENT_FILE names another place.
const environmentFile = "/etc/agenity/environment.md"

// mostAbout is how long that text can be: every agent reads it at each start.
const mostAbout = 6000

// aboutInstallation is the text of the installation, "" without one.
func aboutInstallation() string {
	path := cmp.Or(os.Getenv("AGENITY_ENVIRONMENT_FILE"), environmentFile)
	text, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			fmt.Fprintf(os.Stderr, "[agenity-environment] agents hear nothing about this installation: %v\n", err)
		}
		return ""
	}
	if len(text) > mostAbout {
		fmt.Fprintf(os.Stderr, "[agenity-environment] %s has %d bytes, and agents read only the first %d\n", path, len(text), mostAbout)
		text = text[:mostAbout]
	}
	return strings.TrimSpace(strings.ToValidUTF8(string(text), ""))
}

// extraServers are the tool servers that the installation gives to every agent beside ours, as
// Claude Code writes them: a command with its arguments and variables, or an address.
func extraServers() map[string]map[string]any {
	cfg := map[string]any{}
	mergeExtraMCPServers(cfg, os.Getenv("CHEPHERD_EXTRA_MCP_JSON"))
	servers, _ := cfg["mcpServers"].(map[string]any)
	all := map[string]map[string]any{}
	for name, one := range servers {
		if entry, ok := one.(map[string]any); ok && name != "agenity" {
			all[name] = entry
		}
	}
	return all
}

// extraServersFor are the same ones as another program writes them.
func extraServersFor(program string) map[string]any {
	all := map[string]any{}
	for name, one := range extraServers() {
		entry := maps.Clone(one)
		command, _ := one["command"].(string)
		address, _ := one["url"].(string)
		switch program {
		case "gemini-cli", "qwen-code":
			if command == "" {
				delete(entry, "url")
				delete(entry, "type")
				entry["httpUrl"] = address
			}
			entry["trust"] = true // else each call waits for a person
		case "copilot":
			entry["type"], entry["tools"] = "local", []string{"*"}
			if command == "" {
				entry["type"] = "http"
			}
		case codexSigns.program:
			entry = codexServer(one)
		case "opencode":
			entry = map[string]any{"type": "remote", "url": address, "enabled": true, "codemode": false}
			if command != "" {
				entry = map[string]any{"type": "local", "command": append([]any{command}, listOf(one["args"])...), "enabled": true, "codemode": false}
			}
			if env, ok := one["env"]; ok && command != "" {
				entry["environment"] = env
			}
			if headers, ok := one["headers"]; ok && command == "" {
				entry["headers"] = headers
			}
		}
		if command != "" || address != "" {
			all[name] = entry
		}
	}
	return all
}

func listOf(v any) []any {
	list, _ := v.([]any)
	return list
}

// withExtraServers adds them to the settings of a program that has its tool servers under key.
func withExtraServers(cfg map[string]any, key, program string) {
	servers, _ := cfg[key].(map[string]any)
	for name, one := range extraServersFor(program) {
		if _, is := servers[name]; !is && servers != nil {
			servers[name] = one
		}
	}
}

// environmentText is the part of a briefing about where the agent works.
func (r *Runtime) environmentText(spec SpawnSpec) string {
	var b strings.Builder
	b.WriteString("## Where you work\n\n")
	switch {
	case spec.Where != "" && spec.Where != "here":
		// farBriefing says it: that computer is another one
	case r.sharedHome() && places.InCluster():
		b.WriteString("- You run in a Pod of a cluster that all agents here share: its processor and memory are for all of you, there is no container engine in it, and you are not root. What stands outside of your folder is gone when the Pod starts anew.\n")
	case r.sharedHome():
		b.WriteString("- You run on the computer of the person, as they do: what is there is theirs. Change nothing outside of your folder.\n")
	default:
		b.WriteString("- You run in a container of your own. Your folder stays; what you install outside of it is gone when you are started anew.\n")
	}
	if spec.folderSays != "" {
		b.WriteString("- " + spec.folderSays + "\n")
	}
	if spec.RepoURL != "" {
		fmt.Fprintf(&b, "- Your folder is a copy of the repository %s.", withoutPassword(spec.RepoURL))
		if spec.GitAccess {
			b.WriteString(" Git is signed in there: never ask for a password or a token.")
		}
		b.WriteString("\n")
	}
	if spec.Cwd != "" {
		tests, version, why := r.Browsers(spec.Team).Wants(func(k browsers.Known) string { return k.Near(spec.Cwd) })
		starts := r.kitsOf(spec.Team).Starts
		if why == "" && starts == nil {
			why = "nobody runs the commands of this project"
		}
		switch {
		case version == "":
		case why != "":
			fmt.Fprintf(&b, "- Tests here drive a browser with %s, and Agenity brings none: %s.\n", tests.Name, why)
		default:
			fmt.Fprintf(&b, "- Tests here drive a browser with %s. Install none: `agenity %s`, or `agenity %s %s`, brings the %s of the version that the project names and a display that nobody sees.\n",
				tests.Name, starts.Calls("walk"), starts.Name, strings.Join(starts.Exec(".", "<any command>"), " "), tests.Has)
		}
	}
	if own := r.BuiltInGit(); own != "" && GitServer(cmp.Or(spec.RepoURL, r.GitRemote(spec.Cwd))) == GitServer(own) {
		b.WriteString("- The repository lies at Agenity's own Git server. No person can open an address there, so give them none. In a message to the person, `[the page](index.html)` opens this file of your folder in Agenity, and `#12` that ticket.\n")
	}
	if names := slices.Sorted(maps.Keys(extraServers())); len(names) > 0 && spec.Where == "" {
		fmt.Fprintf(&b, "- Beside Agenity's tools you have those of the tool server `%s`. What they say of this place is true, also where you remember it otherwise.\n", strings.Join(names, "`, `"))
	}
	if r.UsesTools(spec.Team) {
		b.WriteString("- A person has connected services whose tools you can use: `agenity.find_tools` finds them, `agenity.use_tool` calls one.\n")
	}
	if text := aboutInstallation(); text != "" {
		b.WriteString("\n### About this installation\n\n" + withoutHeadings(text) + "\n")
	}
	if text := r.TextFor("", texts.Place, nil); text != "" {
		b.WriteString("\n### What the person wrote about it\n\n" + withoutHeadings(text) + "\n")
	}
	return b.String() + "\n"
}

// withoutHeadings makes the headings of a text bold lines, so that it stays one part of the
// briefing that it stands in.
func withoutHeadings(text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if rest := strings.TrimLeft(line, "#"); rest != line && strings.HasPrefix(rest, " ") {
			lines[i] = "**" + strings.TrimSpace(rest) + "**"
		}
	}
	return strings.Join(lines, "\n")
}

// EnvironmentOf is what agents hear about this installation, for the page: the text that the
// installation brings, and the names of its tool servers.
func (r *Runtime) EnvironmentOf() (about string, servers []string) {
	servers = slices.Sorted(maps.Keys(extraServers()))
	if servers == nil {
		servers = []string{}
	}
	return aboutInstallation(), servers
}
