package runtime

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// Agenity itself has four tools and nothing else: no file, no shell, no web (docs/adr/0019). So it
// runs only on a program that can be held to that. Claude Code is held by its arguments (itselfArgs),
// Codex and OpenCode by the settings below. TestTheRealProgramsAreHeld proves it with the real ones:
// there a model calls everything else that they have, offered or not.

const openCode = "opencode" // its adapter

// itsTools are the tools that it has, as internal/mcpserver/itself.go has them.
var itsTools = []string{"projects", "pass_on", "new_project", "connect"}

// canBeHeld says whether Agenity itself can run on this program here, beside Claude Code. The images
// have the versions that were tried. On a computer of a person there can be any.
func (r *Runtime) canBeHeld(p register.Program) bool {
	adapter := register.Adapter(p.ID)
	if held[adapter] == nil || !r.installed(p) {
		return false
	}
	return !r.sharedHome() || !isThereAny(forAll[adapter]) && r.versions.are(filepath.Base(p.Command.Binary), held[adapter])
}

// forAll is where a company has settings for everybody on a computer, which can count more than ours.
var forAll = map[string][]string{
	register.Codex: {"/etc/codex"},
	openCode:       {"/etc/opencode", "/Library/Application Support/opencode"},
}

func isThereAny(paths []string) bool {
	return slices.ContainsFunc(paths, func(p string) bool { _, err := os.Lstat(p); return err == nil })
}

// held says of which versions of a program it is known that it can be held. Codex is held by switches
// for what it has, and the next version can have more. OpenCode is held by a rule for all tools.
var held = map[string]func(v [3]int) bool{
	register.Codex: func(v [3]int) bool { return v[0] == 0 && v[1] == 180 },
	openCode:       func(v [3]int) bool { return v[0] == 2 && slices.Compare(v[:], []int{2, 6, 7}) >= 0 },
}

// programVersions is what the programs of a computer have said about their version.
type programVersions struct {
	mu    sync.Mutex
	asked map[string]time.Time
	good  map[string]bool
}

var versionIn = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

func (p *programVersions) are(binary string, good func([3]int) bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if at, known := p.asked[binary]; known && time.Since(at) < askVersionAgain {
		return p.good[binary]
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	ask := exec.CommandContext(ctx, binary, "--version")
	ask.WaitDelay = time.Second // what it started may hold the output open
	said, err := ask.Output()
	var v [3]int
	parts := versionIn.FindStringSubmatch(string(said))
	for i := range v {
		if parts != nil {
			v[i], _ = strconv.Atoi(parts[i+1])
		}
	}
	if p.asked == nil {
		p.asked, p.good = map[string]time.Time{}, map[string]bool{}
	}
	p.asked[binary], p.good[binary] = time.Now(), err == nil && parts != nil && good(v)
	return p.good[binary]
}

// mayAllOfCodex is what mayAll is for Claude Code.
const mayAllOfCodex = "--dangerously-bypass-approvals-and-sandbox"

// itselfEnv are the variables with which its program starts, beside those of every agent.
func (r *Runtime) itselfEnv(spec SpawnSpec) []string {
	switch register.Adapter(spec.AgentSlug) {
	case register.ClaudeCode: // a person waits for each answer: rather soon the reason why there is none
		return []string{"CLAUDE_CODE_MAX_RETRIES=2"}
	case openCode:
		env := []string{"OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_CLAUDE_CODE=1", "OPENCODE_DISABLE_AUTOUPDATE=1", "OPENCODE_DISABLE_MODELS_FETCH=1"}
		if r.sharedHome() { // nothing counts of what a person has set for OpenCode, as with Claude Code
			env = append(env, "XDG_CONFIG_HOME="+filepath.Join(r.stateDir, "sessions", spec.place, "none"))
		}
		return append(env, r.openCodeAlone(spec)...)
	}
	return nil
}

// onlyOurs takes out what a person has set for these programs in the environment of the daemon: it could
// bring other settings. What was set for this start stays, and so does the way to a server of a company.
func onlyOurs(env []string, set map[string]string) []string {
	return slices.DeleteFunc(env, func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		_, ours := set[name]
		return !ours && name != "CODEX_CA_CERTIFICATE" && (strings.HasPrefix(name, "OPENCODE_") || strings.HasPrefix(name, "CODEX_"))
	})
}

// isHeld reads the settings once more before the program starts. Without them it could do everything.
func (r *Runtime) isHeld(spec SpawnSpec, home string) error {
	program, _ := register.Current().Program(spec.AgentSlug)
	at, want := "", ""
	switch register.Adapter(spec.AgentSlug) {
	case register.Codex:
		at, want = filepath.Join(spec.claudeHome, codexSigns.folder, "config.toml"), codexHeld
	case openCode:
		at, want = cmp.Or(r.ownFile(program, spec.place, program.Settings), filepath.Join(home, program.Settings)), `"*": "deny"`
	default:
		return nil
	}
	b, err := os.ReadFile(at)
	if err == nil && !strings.Contains(string(b), want) {
		err = errors.New("they are other ones")
	}
	if err != nil {
		return fmt.Errorf("%s does not start without the settings that hold it to the four tools: %w", program.Name, err)
	}
	return nil
}

// itselfFlags are the arguments of its program. mayAll and mayAllOfCodex are taken out.
func (r *Runtime) itselfFlags(spec SpawnSpec) []string {
	switch register.Adapter(spec.AgentSlug) {
	case register.ClaudeCode:
		return r.itselfArgs(spec)
	case register.Codex:
		return []string{"--strict-config"} // a switch that it does not know would hold nothing
	}
	return nil
}

// ─── Codex ───────────────────────────────────────────────────────

// codexBriefing is the file with what Agenity itself has to know, beside the settings.
const codexBriefing = "itself.md"

// codexHeld takes the place of what lets an agent do everything (codexFree). Without a shell and with
// a sandbox that only reads, nothing that is left can write a file or reach the web. Some models get
// their tools in a script that they write (code mode): there are then only those of Agenity, and the
// lists of what a tool server has.
const codexHeld = `features = { ` + codexNoApps + `, shell_tool = false, unified_exec = false, view_image = false, multi_agent = false, multi_agent_v2 = { enabled = false, disable_native_tools = true }, goals = false, sleep_tool = false, image_generation = false, memories = false, tool_suggest = false, model_catalog_lookup = false, browser_use = false, browser_use_external = false, computer_use = false, in_app_browser = false, shell_snapshot = false, command_sessions_world_state = false, workspace_dependencies = false, default_mode_request_user_input = false, daemon_auto_start = false, enable_mcp_apps = false, code_mode = { enabled = false, excluded_tool_namespaces = ["codex_tui", "mcp__codex_tui"] } }
approval_policy = "never"
sandbox_mode = "read-only"
web_search = "disabled"
tools = { experimental_request_user_input = { enabled = false }, update_plan = { enabled = false } }
project_doc_max_bytes = 0
model_instructions_file = "` + codexBriefing + `"
include_permissions_instructions = false
include_environment_context = false
include_collaboration_mode_instructions = false
skills = { include_instructions = false, bundled = { enabled = false } }
`

// codexNotes stands behind the briefing: some models have a tool of their maker that shows words in the
// terminal of Codex, and nobody reads those.
const codexNotes = "\nThe person gets only the last words of each of your turns. Say everything there. What you say with send_message_to_user_async reaches nobody.\n"

// codexItself are the settings for Agenity itself, or for a seat (seat.go), which has no tools. The model is not told of agenity.said, for that is
// not in the list of its tools: the hook at the end of each turn calls it, and Codex lets a hook call
// only what is allowed here. The second tool server is the one of Codex's own terminal, which can begin
// other conversations.
func codexItself(cwd string, ours map[string]any, tools []string) string {
	ours = codexServer(ours)
	var names []any
	for _, name := range tools {
		names = append(names, "agenity."+name)
	}
	ours["enabled_tools"] = append(names, "agenity.said")
	return codexFile(codexHeld, cwd, map[string]any{"agenity": ours, "codex_tui": map[string]any{"url": "http://127.0.0.1:9/none", "enabled": false}})
}

// codexGaveNoAnswer looks whether a turn of Agenity itself on Codex has ended with a failure. Codex
// has no hook for that, but it writes it into the file of the conversation.
func (r *Runtime) codexGaveNoAnswer(d *desired) {
	r.mu.Lock()
	home := ""
	if info := r.info[r.itselfRunsLocked()]; info != nil && register.Adapter(d.spec.AgentSlug) == register.Codex {
		home = info.claudeHome
	}
	r.itself.mu.Lock()
	since, waits := r.itself.since, len(r.itself.now) > 0 && !r.itself.instead.answers && !r.itself.ends
	r.itself.mu.Unlock()
	r.mu.Unlock()
	if home == "" || !waits {
		return
	}
	files, _ := filepath.Glob(filepath.Join(home, codexSigns.folder, "sessions", "*", "*", "*", "rollout-*.jsonl"))
	if len(files) == 0 {
		return
	}
	f, err := os.Open(slices.Max(files)) // their names begin with the time
	if err != nil {
		return
	}
	defer f.Close()
	reason, shown := "", ""
	lines := bufio.NewReader(f)
	for {
		b, err := lines.ReadBytes('\n')
		if err != nil {
			break
		}
		var line struct {
			Timestamp time.Time `json:"timestamp"`
			Payload   struct {
				Type  string `json:"type"`
				Error *struct {
					Message string          `json:"message"`
					Kind    json.RawMessage `json:"codex_error_info"`
				} `json:"error"`
			} `json:"payload"`
		}
		if json.Unmarshal(b, &line) != nil || line.Payload.Type != "task_complete" || line.Timestamp.Before(since) {
			continue
		}
		reason = ""
		if e := line.Payload.Error; e != nil {
			shown = e.Message
			switch string(e.Kind) {
			case `"usage_limit_exceeded"`:
				reason = "rate_limit"
			case `"unauthorized"`:
				reason = "authentication_failed"
			default:
				reason = "server_error"
			}
		}
	}
	if reason != "" {
		r.PlanIsFull(itselfID) // it is asked how full it is
		r.NoAnswer(Caller{ID: itselfID, Name: Itself}, reason, shown)
	}
}

// ─── OpenCode ────────────────────────────────────────────────────

// onlyWords is a text in the settings of OpenCode, which puts the content of a file or a variable there
// for {file:…} and {env:…}, before it reads the JSON. In the briefing stands what others have said.
type onlyWords string

func (w onlyWords) MarshalJSON() ([]byte, error) {
	b, err := json.Marshal(string(w))
	return bytes.ReplaceAll(b, []byte("{"), []byte(`\u007b`)), err
}

// openCodeItself makes settings of an agent on OpenCode those of Agenity itself. All tools are refused
// but its own, so OpenCode offers no other one to the model, and refuses it when it is called. briefing
// takes the place of what OpenCode tells its models, and says is the folder of openCodeSays.
func openCodeItself(cfg map[string]any, briefing, says string, tools []string) {
	only := map[string]any{"*": "deny"} // the last rule that fits counts, and "*" comes first in JSON
	for _, name := range tools {
		only["agenity_agenity_"+name] = "allow"
	}
	off := map[string]any{"disable": true}
	cfg["permission"], cfg["default_agent"] = only, "itself"
	cfg["agent"] = map[string]any{
		"itself": map[string]any{"mode": "primary", "description": Itself, "prompt": onlyWords(briefing), "permission": only},
		"build":  off, "plan": off, "general": off, "explore": off,
		"title": off, // nobody sees a name of the conversation, and to find one it sends the first message a second time
	}
	cfg["autoupdate"], cfg["snapshot"], cfg["lsp"], cfg["formatter"] = false, false, false, false
	cfg["instructions"], cfg["plugin"] = []string{}, []string{says}
}

// openCodeSays tells Agenity how each turn has ended, as the hooks of Claude Code do (last_words.go).
// OpenCode calls the code in such a folder. When its model does not answer it would try again for
// minutes, and the person waits: so that ends after the second time.
func openCodeSays(address string) map[string]string {
	at, _ := json.Marshal(address)
	return map[string]string{
		"package.json": `{"name": "agenity-says", "version": "1.0.0", "type": "module", "main": "./index.js", "exports": {".": "./index.js"}}` + "\n",
		"index.js": `// Agenity writes this at every start.
const say = (words) => fetch(` + string(at) + `, {
  method: 'POST',
  headers: { 'content-type': 'application/json', accept: 'application/json, text/event-stream', authorization: 'Bearer ' + process.env.CHEPHERD_TOKEN },
  body: JSON.stringify({ jsonrpc: '2.0', id: 1, method: 'tools/call', params: { name: 'agenity.said', arguments: words } }),
}).catch((e) => console.error('agenity-says', e));
const kind = ({ status, type = '' }) => (status === 401 || status === 403 || /auth/.test(type) ? 'authentication_failed'
  : status === 429 || status === 402 || /limit|quota/.test(type) ? 'rate_limit' : status === 404 ? 'model_not_found' : 'server_error');
const refused = (error = {}) => say({ text: error.message ?? '', refused: kind(error) });
export default {
  id: 'agenity-says',
  setup: (context) => {
    (async () => {
      let message = '', words = [], over = false;
      for await (const { type, data = {} } of context.event.subscribe()) {
        if (type === 'session.execution.started') [message, words, over] = ['', [], false];
        else if (type === 'session.text.ended') {
          if (data.assistantMessageID !== message) [message, words] = [data.assistantMessageID, []];
          words.push(data.text);
        } else if (type === 'session.retry.scheduled' && data.attempt > 1 && !over) {
          over = true;
          await refused(data.error);
          await context.session.interrupt({ sessionID: data.sessionID }).catch(() => {});
        } else if (type === 'session.execution.failed' && !over) await refused(data.error);
        else if (type === 'session.execution.succeeded') await say({ text: words.join('\n\n') });
      }
    })().catch((e) => console.error('agenity-says', e));
  },
};
`,
	}
}

// saysAddress is where an agent finds the tools of Agenity over HTTP.
func (r *Runtime) saysAddress() string {
	if at := os.Getenv("CHEPHERD_AGENT_MCP_URL"); at != "" {
		return at
	}
	at := cmp.Or(os.Getenv("CHEPHERD_MCP_URL"), r.deriveAgentMCPURL())
	return strings.TrimSuffix(strings.Replace(at, "ws", "http", 1), "/ws")
}

// givesOpenCodeSays writes that folder, and returns where the agent finds it.
func (r *Runtime) givesOpenCodeSays(spec SpawnSpec, home string) (string, error) {
	const name = "agenity-says"
	files := openCodeSays(r.saysAddress())
	if !r.sharedHome() {
		in := map[string]string{}
		for file, text := range files {
			in[filepath.Join("."+name, file)] = text
		}
		r.giveFiles("chepherd-mcp-flavor", spec.Name, home, in)
		return "/home/agent/." + name, nil
	}
	at := filepath.Join(r.stateDir, "sessions", spec.place, name)
	if err := os.MkdirAll(at, 0o700); err != nil {
		return "", err
	}
	for file, text := range files {
		if err := os.WriteFile(filepath.Join(at, file), []byte(text), 0o600); err != nil {
			return "", fmt.Errorf("%s: %w", file, err)
		}
	}
	return at, nil
}
