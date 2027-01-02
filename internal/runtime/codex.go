package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/places"
	limits "github.com/agenity-org/agenity/internal/quota"
	"github.com/agenity-org/agenity/internal/register"
)

// Codex, on a ChatGPT subscription. Tried with 0.180.0.
//
// Each agent has a folder of its own (CODEX_HOME) with its settings and conversations, in which
// auth.json is a link to the sign-in of its account.

const codexHomeEnv = "CODEX_HOME"

// codexAlways stands in every settings file that Agenity writes for Codex: a sign-in with
// ChatGPT and never a key, and nothing of the apps and plugins that a person has connected to
// ChatGPT. An agent gets tools from Agenity only: a skill in a repository could name a tool server, and
// Codex would start its command without a question.
const (
	codexSignsIn = `cli_auth_credentials_store = "file"
forced_login_method = "chatgpt"
check_for_update_on_startup = false
analytics = { enabled = false }
`
	codexNoApps = `apps = false, plugins = false, remote_plugin = false, recommended_plugins = false, plugin_discovery_prefetch = false, skill_mcp_dependency_install = false`
	codexAlways = codexSignsIn + "features = { " + codexNoApps + " }\n"
)

// settleCodex gives an agent its folder for Codex, and returns what leads it there and to its
// account.
func (r *Runtime) settleCodex(d *desired, spec *SpawnSpec, home string) (env []string, mounts []Mount, err error) {
	if err := r.signInIsHere(spec.plan); err != nil {
		return nil, nil, err
	}
	at := ""
	if r.sharedHome() {
		at = filepath.Join("agents", d.home, "home")
	}
	r.mu.Lock()
	d.claudeHome = at // saved with the start, see willStart
	r.mu.Unlock()
	spec.claudeHome = r.claudeHome(d, home)
	if err := r.ownOnly(*spec); err != nil {
		return nil, nil, err
	}

	dir, signIn := filepath.Join(spec.claudeHome, codexSigns.folder), r.signInFolder(spec.plan)
	sees := dir
	if !r.sharedHome() {
		mounts, sees, signIn = []Mount{{signIn, signInAt, "rw"}}, "/home/agent/"+codexSigns.folder, signInAt
	}
	if err := r.putLink(dir, codexSigns.file, filepath.Join(signIn, codexSigns.file)); err != nil {
		return nil, nil, err
	}
	return []string{codexHomeEnv + "=" + sees}, mounts, nil
}

// codexSettings are those of an agent. servers are its tool servers as Claude Code writes them.
func codexSettings(cwd string, servers map[string]any) string {
	return codexFile("features = { "+codexNoApps+" }\napproval_policy = \"never\"\nsandbox_mode = \"danger-full-access\"\n", cwd, servers)
}

// codexFile is such a file. may is what the agent may do.
//
// What the daemon types is as fast as a paste, and Codex would take the Enter after it for a new
// line of the text; so it does not look for that.
//
// The folder counts as one that nobody trusts. Codex then leaves out what a repository brings
// for it, which could run commands, so no person has to be asked about that. It says so at the
// start and waits for Enter (asks in the register). It looks for the entry under the real path.
func codexFile(may, cwd string, servers map[string]any) string {
	var b strings.Builder
	b.WriteString("# Agenity writes this at every start.\n" + codexSignsIn + may + "tui = { show_tooltips = false, disable_paste_burst = true }\n")
	folders := []string{filepath.Clean(cwd)}
	if real, err := filepath.EvalSymlinks(cwd); err == nil && real != folders[0] {
		folders = append(folders, real)
	}
	for _, at := range folders {
		fmt.Fprintf(&b, "\n[projects.%s]\ntrust_level = \"untrusted\"\n", inTOML(at))
	}
	for _, name := range slices.Sorted(maps.Keys(servers)) {
		one, _ := servers[name].(map[string]any)
		fmt.Fprintf(&b, "\n[mcp_servers.%s]\ndefault_tools_approval_mode = \"approve\"\n", inTOML(name))
		if name == "agenity" { // else the model has to look for them first, at every message
			b.WriteString("omit_tools_from = [\"deferred\"]\n")
		}
		for _, key := range slices.Sorted(maps.Keys(one)) {
			fmt.Fprintf(&b, "%s = %s\n", key, inTOML(one[key]))
		}
	}
	// At the end of each turn Codex calls the tool that Claude Code calls (last_words.go), and
	// names its conversation.
	b.WriteString("\n[[hooks.Stop]]\n[[hooks.Stop.hooks]]\ntype = \"mcp_tool\"\nserver = \"agenity\"\ntool = \"agenity.said\"\ntimeout = 20\n" +
		"input = { text = \"${last_assistant_message}\", talk = \"${session_id}\" }\n")
	return b.String()
}

// isVariable is the whole of a value that is one variable, as Claude Code writes it.
var isVariable = regexp.MustCompile(`^(Bearer )?\$\{([A-Za-z_][A-Za-z0-9_]*)\}$`)

// codexServer writes a tool server of Claude Code as Codex wants it. Codex puts no variables
// into values: it takes the names of the variables.
func codexServer(one map[string]any) map[string]any {
	if address, _ := one["url"].(string); address != "" {
		out, fixed, fromEnv := map[string]any{"url": address}, map[string]any{}, map[string]any{}
		headers, _ := one["headers"].(map[string]any)
		for name, value := range headers {
			text, _ := value.(string)
			switch v := isVariable.FindStringSubmatch(text); {
			case v == nil:
				fixed[name] = text
			case v[1] != "" && strings.EqualFold(name, "Authorization"):
				out["bearer_token_env_var"] = v[2]
			case v[1] == "":
				fromEnv[name] = v[2]
			}
		}
		if len(fixed) > 0 {
			out["http_headers"] = fixed
		}
		if len(fromEnv) > 0 {
			out["env_http_headers"] = fromEnv
		}
		return out
	}
	out, fixed, fromEnv := map[string]any{"command": one["command"]}, map[string]any{}, []any{}
	if args, ok := one["args"]; ok {
		out["args"] = args
	}
	env, _ := one["env"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(env)) {
		text, _ := env[name].(string)
		if v := isVariable.FindStringSubmatch(text); v != nil && v[1] == "" && v[2] == name {
			fromEnv = append(fromEnv, name)
		} else {
			fixed[name] = text
		}
	}
	if len(fixed) > 0 {
		out["env"] = fixed
	}
	if len(fromEnv) > 0 {
		out["env_vars"] = fromEnv
	}
	return out
}

// inTOML is a value as TOML has it: texts, numbers and lists are as in JSON there, and a map
// is a table in one line.
func inTOML(v any) string {
	m, is := v.(map[string]any)
	if !is {
		b, _ := json.Marshal(v)
		return string(b)
	}
	var all []string
	for _, key := range slices.Sorted(maps.Keys(m)) {
		all = append(all, inTOML(key)+" = "+inTOML(m[key]))
	}
	return "{ " + strings.Join(all, ", ") + " }"
}

// ─── its conversation ────────────────────────────────────────────

// NotesTalk notes the conversation that Codex names at the end of a turn, so that a later start
// goes on with it. An agent could call this too: it only gets a conversation that lies in its
// own folder, see codexTalk. That of one on another computer goes away with its container.
func (r *Runtime) NotesTalk(by Caller, talk string) {
	id, err := uuid.Parse(talk)
	if err != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[by.ID]
	if d == nil || d.far != nil || signerFor(d.spec.AgentSlug) != codexSigns || d.conversation == id.String() || r.talksLocked(id.String(), d) != nil {
		return
	}
	d.conversation = id.String()
	_ = r.saveLocked(d)
}

// codexTalk is what the next start of an agent on Codex does about its conversation.
func codexTalk(d *desired, home string, again bool) talk {
	t := talk{args: d.spec.AgentArgs, keep: d.spec.AgentArgs}
	if !again {
		return t
	}
	id, err := uuid.Parse(d.conversation)
	if err != nil {
		t.note = "It began anew: its earlier conversation is not known."
		return t
	}
	found, _ := filepath.Glob(filepath.Join(home, codexSigns.folder, "sessions", "*", "*", "*", "*"+id.String()+"*"))
	if len(found) == 0 {
		t.note = "It began anew: nothing of an earlier conversation was found."
		return t
	}
	t.id, t.goes, t.args = id.String(), true, append(slices.Clone(t.args), "resume", id.String())
	return t
}

// ─── who is signed in, and how full it is ────────────────────────

// What Codex's server for programs is asked, by the number of the question.
const (
	codexHello = iota + 1
	codexWho
	codexHowFull
)

// endedSignIn is in what it says when it cannot renew a sign-in, or its maker refuses it.
var endedSignIn = regexp.MustCompile(`(?i)sign in again|authentication required|\b401\b|unauthorized`)

type codexAnswer struct {
	ID     int             `json:"id"`
	Method string          `json:"method"`
	Result json.RawMessage `json:"result"`
	Error  *struct{ Message string }
}

// askCodex asks who is signed in to the account in the folders in, and how full its limits
// are. `codex login status` says neither the address nor the limits.
func (r *Runtime) askCodex(in claudeFolders) (is signInState, understood bool, err error) {
	s, stop, err := r.startClaude(in, "app-server")
	if err != nil {
		return is, false, err
	}
	defer stop()
	say := func(id int, method string, params any) {
		q := map[string]any{"method": method}
		if id > 0 {
			q["id"] = id
		}
		if params != nil {
			q["params"] = params
		}
		b, _ := json.Marshal(q)
		_, _ = s.Inject(append(b, '\n'))
	}
	end, hello, asked := time.Now().Add(claudeCommandTime), time.Time{}, false
	for {
		all := codexAnswers(string(s.RingSnapshot()))
		who, full := all[codexWho], all[codexHowFull]
		switch {
		case who != nil && full != nil:
			return readCodex(who, full)
		case asked:
		case all[codexHello] != nil:
			asked = true
			say(0, "initialized", nil)
			say(codexWho, "account/read", map[string]any{"refreshToken": false})
			say(codexHowFull, "account/rateLimits/read", nil)
		case time.Since(hello) > 3*time.Second: // a container that still starts loses what is typed
			hello = time.Now()
			say(codexHello, "initialize", map[string]any{"clientInfo": map[string]any{"name": "agenity", "title": "Agenity", "version": "1"}})
		}
		if time.Now().After(end) {
			return is, false, fmt.Errorf("`codex app-server`: %w after %s", places.ErrNoReply, claudeCommandTime)
		}
		select {
		case <-s.Done():
			return is, false, errors.New("`codex app-server` ended without an answer")
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// codexAnswers finds them between the questions, which the terminal repeats, and what else is
// said there.
func codexAnswers(said string) map[int]*codexAnswer {
	all := map[int]*codexAnswer{}
	for line := range strings.Lines(said) {
		var one codexAnswer
		if line = strings.TrimSpace(line); strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &one) == nil && one.ID > 0 && one.Method == "" {
			all[one.ID] = &one
		}
	}
	return all
}

// codexSaysWho is who is signed in, in what its server said to somebody who asked nothing else (codexThere).
func codexSaysWho(said string) (is signInState, understood bool) {
	who := codexAnswers(said)[codexWho]
	if who == nil {
		return is, false
	}
	is, err := readWho(who)
	return is, err == nil
}

func readWho(who *codexAnswer) (is signInState, err error) {
	var answer struct {
		Account *struct{ Type, Email, PlanType string }
	}
	if who.Error != nil {
		return is, errors.New(who.Error.Message)
	} else if err := json.Unmarshal(who.Result, &answer); err != nil {
		return is, err
	}
	if a := answer.Account; a != nil && a.Type == "chatgpt" {
		is.signedIn, is.email, is.plan = true, a.Email, a.PlanType
	}
	return is, nil
}

func readCodex(who, full *codexAnswer) (is signInState, understood bool, err error) {
	if is, err = readWho(who); err != nil {
		return is, false, err
	}
	switch {
	case !is.signedIn:
	case full.Error != nil && endedSignIn.MatchString(full.Error.Message):
		is.signedIn = false
	case full.Error != nil:
		is.noLimits = errors.New(full.Error.Message)
	default:
		is.limits, is.noLimits = limits.OfCodex(full.Result)
	}
	return is, true, nil
}

// limitsOf asks a program that signs in itself how full a subscription is.
func (r *Runtime) limitsOf(account string) ([]limits.Limit, error) {
	defer r.claude.turn(account)()
	in, done, err := r.foldersFor(account)
	defer done()
	is := r.askState(account, in, err)
	switch {
	case is.unsure:
		return nil, errors.New("its program gives no answer")
	case !is.signedIn:
		return nil, fmt.Errorf("%w: its sign-in has ended", limits.ErrRefused)
	}
	return is.limits, is.noLimits
}

// chatGPTAccounts are the ones that somebody connected, the oldest first.
func (r *Runtime) chatGPTAccounts() (all []ClaudeAccount) {
	for _, a := range r.signedInAccounts() {
		if signerOf(a.ID) != codexSigns {
			continue
		}
		is, known := r.lastState(a.ID)
		a.Plan, a.Ended = codexSigns.maker, known && !is.signedIn
		if is.plan != "" {
			a.Plan += " " + strings.ToUpper(is.plan[:1]) + is.plan[1:]
		}
		a.Label = a.Name
		if a.Label == "" {
			a.Label = a.Email
		}
		if a.Label == "" {
			a.Label = "ChatGPT account"
		}
		all = append(all, a)
	}
	return all
}

// codexHalt says why the agents on an account of ChatGPT do not answer, nil when they can.
func (r *Runtime) codexHalt(account string) *Halt {
	if is, known := r.lastState(account); known && !is.signedIn {
		return &Halt{Kind: HaltSignIn, at: is.since}
	}
	now := time.Now()
	r.mu.Lock()
	defer r.mu.Unlock()
	if used, reset, _ := r.shifts.meterOf(account).used(now); used >= 100 && reset.After(now) {
		return &Halt{Kind: HaltLimit, Until: &reset}
	}
	return nil
}

// codexIsBack is what the agents on an account hear whose sign-in had ended.
const codexIsBack = "ChatGPT is connected again. Answer the messages above that have no answer yet, and go on with your work."

// tellCodex says that to them. Nobody told Agenity which of them had been refused.
func (r *Runtime) tellCodex(account string) {
	r.mu.Lock()
	_, had := r.shifts.plans.refused[account]
	delete(r.shifts.plans.refused, account)
	var ids []string
	for _, d := range r.desired {
		if had && d.state == stateRuns && d.spec.ClaudeAccount == account && signerFor(d.spec.AgentSlug) == codexSigns {
			ids = append(ids, r.byName[d.spec.Name])
		}
	}
	r.mu.Unlock()
	for _, id := range ids {
		r.typeTo(id, codexIsBack)
	}
}

// ownPlan is the subscription of the maker of a program that signs in to it itself and can say
// how full it is. Claude Code says that another way, see shift_meter.go.
func ownPlan(p register.Program) (register.Provider, bool) {
	for _, s := range register.Current().Providers {
		if s.Plan != nil && register.Fits(p, s) == register.Own {
			return s, true
		}
	}
	return register.Provider{}, false
}

// putLink puts a link into a folder in which an agent writes, in the place of what is there.
func (r *Runtime) putLink(dir, name, to string) error {
	in, at, err := r.within(dir)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := in.MkdirAll(at, 0o700); err != nil {
		return err
	}
	name = filepath.Join(at, name)
	if err := in.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return in.Symlink(to, name)
}

// writeQuestionSettings are the settings of the commands that Agenity itself runs.
func (in claudeFolders) writeQuestionSettings() error {
	return os.WriteFile(filepath.Join(in.home, in.of.folder, "config.toml"), []byte(codexAlways), 0o600)
}
