package runtime

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/forge/forgetest"
)

// inheritedBy returns the variables of an agent for which set was chosen.
func inheritedBy(rt *Runtime, set map[string]string) map[string]string {
	env := os.Environ()
	for name, value := range set {
		env = slices.DeleteFunc(env, func(kv string) bool { return strings.HasPrefix(kv, name+"=") })
		env = append(env, name+"="+value)
	}
	return envSliceToMap(rt.inherited(env, set))
}

// A program sends to the address of a model server whatever it can sign in with.
// claude-code 2.1.357 with ANTHROPIC_BASE_URL and no key sends the person's sign-in
// for claude.ai to a gateway; with ANTHROPIC_API_KEY it asks first whether it may
// use that, and sends the sign-in after a "No". So an agent has the address and
// the key for it, or neither.
func TestTheAddressOfAModelServerGoesOnlyWithItsKey(t *testing.T) {
	inContainer, bare := &Runtime{containerRuntime: &PodmanRuntime{}}, &Runtime{containerRuntime: &BareExecRuntime{}}
	for _, c := range []struct {
		address, key, otherKey string
	}{
		{"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"},
		{"CLAUDE_CODE_USE_BEDROCK", "AWS_BEARER_TOKEN_BEDROCK", ""},
		{"GOOGLE_GEMINI_BASE_URL", "GEMINI_API_KEY", ""},
		{"LLM_BASE_URL", "LLM_API_KEY", ""},
		{"OPENAI_API_BASE", "OPENAI_API_KEY", ""},
		{"OPENAI_BASE_URL", "OPENAI_API_KEY", ""},
	} {
		t.Run(c.address, func(t *testing.T) {
			for _, name := range []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY", "OPENAI_API_BASE", "OPENAI_BASE_URL", "OPENAI_API_KEY", "CHEPHERD_AGENT_ENV"} {
				t.Setenv(name, "")
			}
			check := func(when string, rt *Runtime, set map[string]string, address, key string) {
				t.Helper()
				if got := inheritedBy(rt, set); got[c.address] != address || got[c.key] != key {
					t.Errorf("%s: the agent has the address %q and the key %q, want %q and %q", when, got[c.address], got[c.key], address, key)
				}
			}
			t.Setenv(c.address, "the-address")
			t.Setenv(c.key, "")
			check("no key", inContainer, nil, "", "")
			check("no key, without containers", bare, nil, "the-address", "")
			t.Setenv("CHEPHERD_AGENT_ENV", c.address)
			check("no key, but the person names the address", inContainer, nil, "the-address", "")
			t.Setenv("CHEPHERD_AGENT_ENV", "")

			t.Setenv(c.key, "its-key")
			check("both", inContainer, nil, "the-address", "its-key")
			check("the agent has another key", inContainer, map[string]string{c.key: "of-the-agent"}, "", "of-the-agent")
			check("the agent has another address", inContainer, map[string]string{c.address: "of-the-agent"}, "of-the-agent", "")
			if c.otherKey != "" {
				t.Setenv(c.otherKey, "x")
				if _, got := inheritedBy(inContainer, nil)[c.otherKey]; got {
					t.Errorf("the agent gets %s beside the key", c.otherKey)
				}
				check("the agent has another key of another name", inContainer, map[string]string{c.otherKey: "of-the-agent"}, "", "")
			}
			if other := map[string]string{"OPENAI_API_BASE": "OPENAI_BASE_URL", "OPENAI_BASE_URL": "OPENAI_API_BASE"}[c.address]; other != "" {
				check("the agent has another address of another name", inContainer, map[string]string{other: "of-the-agent"}, "", "")
			}
			t.Setenv(c.address, "")
			check("a key alone", inContainer, nil, "", "")
		})
	}
}

func TestTheServerOfSomebodyElseIsKnownByItsHost(t *testing.T) {
	for address, want := range map[string]bool{
		"": false, "https://api.anthropic.com": false, "https://api.anthropic.com/": false, "HTTPS://API.Anthropic.com:443/v1": false,
		"https://api.anthropic.com.": false, " https://api.anthropic.com\n": false, "api.anthropic.com": false,
		"https://gateway.example": true, "gateway.example:4000": true, "http://127.0.0.1:4000/api.anthropic.com": true,
		"https://api.anthropic.com.gateway.example": true, "https://api.anthropic.com@gateway.example": true,
		"https://gateway.example/?of=https://api.anthropic.com": true, "https://api.anthropic.com\t.gateway.example": true, "https://[": true,
		"https://api-eu.anthropic.com/": false, "https://anthropic.com": false, "https://me@api-eu.anthropic.com.:443": false,
		"https://evilanthropic.com": true, "https://anthropic.com.example": true, "https://anthropic.com@gateway.example": true, "https:/api.anthropic.com": true, "https:///gateway.example": true,
		`https://gateway.example\.anthropic.com`: true, "https://gateway.example/.anthropic.com": true,
	} {
		if foreign(address) != want {
			t.Errorf("%q is the server of somebody else: %v", address, !want)
		}
	}
}

// Whole starts of claude-code, which asks whether it may use ANTHROPIC_API_KEY.
// After "Yes" it sends that key, also beside a token and also to Anthropic, which
// takes money for it; after "No" it sends the token, or else the person's sign-in.
// An agent in a container has the answer from its note and is not asked. The
// stand-in asks nevertheless, so that both ways are seen.
func TestWhatClaudeCodeSendsToAnotherServer(t *testing.T) {
	const address, token, key = "ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_API_KEY"
	const there, own, long = "https://ann:secret@gateway.example/v1", "https://API.anthropic.com:443/", "the-key-is-longer-than-twenty-signs"
	const goes, not = "it sends your sign-in for Claude to", "it does not get the ANTHROPIC_BASE_URL"
	type vars map[string]string
	for what, c := range map[string]struct {
		bare          bool
		named         string // in AGENITY_AGENT_ENV
		shell, stored vars
		has           string // the address that the agent gets
		uses          string // the answer about the key
		says          string // the beginning of what the log says about it
	}{
		"without containers: a key for there":                        {true, "", vars{address: there, key: long}, nil, there, "Yes", ""},
		"without containers: a token beside it":                      {true, "", vars{address: there, token: "t", key: long}, nil, there, "No", ""},
		"without containers: Anthropic's own":                        {true, "", vars{address: own, key: long}, nil, own, "No", ""},
		"without containers: no address":                             {true, "", vars{key: long}, nil, "", "No", ""},
		"without containers: one from the dashboard":                 {true, "", nil, vars{address: there}, there, "", goes},
		"without containers: one from the dashboard, and a key here": {true, "", vars{key: long}, vars{address: there}, there, "No", goes},
		"both are named": {false, address + "," + key, vars{address: there, key: long}, nil, there, "Yes", ""},
		"both are named, and a token beside them":             {false, address + "," + key, vars{address: there, token: "t", key: long}, nil, there, "No", ""},
		"both are named, Anthropic's own":                     {false, address + "," + key, vars{address: own, key: long}, nil, own, "No", ""},
		"from the dashboard, the token here":                  {false, "", vars{token: "t"}, vars{address: there}, "", "", not},
		"from the dashboard, no key":                          {false, "", nil, vars{address: there}, "", "", not},
		"from the dashboard, only the key is named":           {false, key, vars{key: long}, vars{address: there}, "", "No", not},
		"from the dashboard, with its token":                  {false, "", nil, vars{address: there, token: "t"}, there, "", ""},
		"from the dashboard, and it is named":                 {false, address, nil, vars{address: there}, there, "", goes},
		"from the dashboard, and it is named with a key here": {false, address + "," + key, vars{key: long}, vars{address: there}, there, "No", goes},
	} {
		t.Run(what, func(t *testing.T) {
			p := newPlace(t)
			r := p.daemon()
			if c.bare {
				machineSignIn(t)
				r.containerRuntime = &BareExecRuntime{}
				r.spawner = &LocalRuntimeSpawner{cr: r.containerRuntime}
			}
			for _, name := range []string{address, token, key} {
				t.Setenv(name, c.shell[name])
			}
			t.Setenv("CHEPHERD_AGENT_ENV", c.named)
			var said bytes.Buffer
			log.SetOutput(&said)
			defer log.SetOutput(os.Stderr)
			r.GitAccess(func(string, []GitProviderKind) (env []string) {
				for name, value := range c.stored {
					env = append(env, name+"="+value)
				}
				return env
			})
			for i, step := range recorded(t, "2.1.357", "api-key") {
				write(t, filepath.Join(p.bin, []string{"question", "yes-is-marked", "ready"}[i]), step[1])
			}
			write(t, filepath.Join(p.bin, "claude"), asClaude+`cd "`+p.bin+`"
echo "$ANTHROPIC_BASE_URL" > address
if [ -n "$ANTHROPIC_API_KEY" ]; then
	stty raw -echo
	cat question
	dd bs=3 count=1 of=first 2> /dev/null
	[ "$(wc -c < first)" -eq 3 ] && { cat yes-is-marked; dd bs=3 count=1 of=second 2> /dev/null; }
fi
cat ready
exec sleep 60
`)
			_, s, err := r.Spawn(SpawnSpec{Name: "ann", AgentSlug: "claude-code", GitAccess: true})
			if err != nil {
				t.Fatal(err)
			}
			if _, says, _ := strings.Cut(said.String(), "[chepherd-spawn-env] ann: "); !strings.HasPrefix(says, c.says) || c.says == "" && says != "" || strings.Contains(says, "secret") {
				t.Errorf("the log says %q, want %q", says, c.says)
			}
			until(t, "claude-code takes messages", func() bool { _, starts := answering.Load(s); return !starts })
			if got := strings.TrimSpace(mustRead(t, filepath.Join(p.bin, "address"))); got != c.has {
				t.Errorf("the agent has the address %q, want %q", got, c.has)
			}
			keys := ""
			for _, file := range []string{"first", "second"} {
				b, _ := os.ReadFile(filepath.Join(p.bin, file))
				keys += string(b)
			}
			if want := map[string]string{"": "", "Yes": down + enter, "No": enter}[c.uses]; keys != want {
				t.Errorf("it hears %q, want %q for %q", keys, want, c.uses)
			}
			// The agent of an earlier start with this name was told the opposite.
			notes, _ := filepath.Glob(filepath.Join(p.state, "agents", "ann", "secrets", "*", "claude-onboarding"))
			if len(notes) != 1 {
				t.Fatalf("%d notes", len(notes))
			}
			end, file := long[len(long)-20:], filepath.Join(t.TempDir(), ".claude.json")
			before := map[string]string{"": `{"approved":["x"],"rejected":[]}`, "Yes": `{"approved":[],"rejected":["` + end + `"]}`, "No": `{"approved":["` + end + `"],"rejected":[]}`}
			write(t, file, `{"customApiKeyResponses":`+before[c.uses]+`}`)
			if err := MergeClaudeNote(notes[0], file); err != nil {
				t.Fatal(err)
			}
			var settings struct{ CustomAPIKeyResponses json.RawMessage }
			if err := json.Unmarshal([]byte(mustRead(t, file)), &settings); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"": before[""], "Yes": before["No"], "No": before["Yes"]}[c.uses]
			if got := string(settings.CustomAPIKeyResponses); got != want {
				t.Errorf("its settings say %s about the key, want %s", got, want)
			}
		})
	}
}

// An agent from before version 0.18 works with the person's own ~/.claude.json, where an answer
// about the key can stand that nobody remembers.
func TestAnEarlierAnswerAboutTheKeyIsNamed(t *testing.T) {
	r := &Runtime{containerRuntime: &BareExecRuntime{}}
	set := map[string]string{"ANTHROPIC_BASE_URL": "https://gateway.example/v1"}
	env := []string{"ANTHROPIC_BASE_URL=https://gateway.example/v1", "ANTHROPIC_API_KEY=made-up"}
	for persons, want := range map[bool]bool{true: true, false: false} {
		_, _, says := r.keepSignIn(env, set, persons)
		if got := strings.HasPrefix(says, "it sends your sign-in for Claude, or your ANTHROPIC_API_KEY") && strings.Contains(says, "unset ANTHROPIC_API_KEY"); got != want {
			t.Errorf("with the person's settings %v it says %q", persons, says)
		}
	}
}

// hidesItsToken is a made-up provider that names the variable with its secret.
const hidesItsToken = `version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: A made-up provider.
gives: [{kind: tools, address: "http://127.0.0.1:1"}]
settings: {hides: [DALE_TOKEN]}
`

func TestTheNamesThatAContainerGets(t *testing.T) {
	connectorstest.Brings(t, hidesItsToken)
	names := strings.Fields(`LANG LANGUAGE LC_ALL LC_CTYPE TZ
		HTTP_PROXY HTTPS_PROXY ALL_PROXY NO_PROXY http_proxy https_proxy all_proxy no_proxy CHEPHERD_AGENT_MCP_URL
		ANTHROPIC_MODEL ANTHROPIC_DEFAULT_OPUS_MODEL ANTHROPIC_DEFAULT_SONNET_MODEL ANTHROPIC_DEFAULT_HAIKU_MODEL ANTHROPIC_SMALL_FAST_MODEL
		CLAUDE_CODE_SUBAGENT_MODEL GEMINI_MODEL LLM_MODEL OPENAI_MODEL OPENCODE_MODEL AWS_REGION
		CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC DISABLE_ERROR_REPORTING DISABLE_TELEMETRY DO_NOT_TRACK`)
	asked := []string{"ONE", "TWO", "THREE", "FOUR"}
	others := strings.Fields(`HOME PATH LC_TERMINAL AWS_ACCESS_KEY_ID AWS_SECRET_ACCESS_KEY GROQ_API_KEY SSH_AUTH_SOCK
		CHEPHERD_TOKEN AGENITY_TOKEN CHEPHERD_HUB_TURN_SECRET AGENITY_HUB_TURN_SECRET CHEPHERD_TURN_SERVERS AGENITY_TURN_SERVERS
		CHEPHERD_WAY_OUT AGENITY_WAY_OUT CHEPHERD_WAY_OUT_TOKEN_FILE AGENITY_WAY_OUT_TOKEN_FILE DALE_TOKEN`)
	for _, name := range slices.Concat(names, asked, others) {
		t.Setenv(name, "x")
	}
	t.Setenv("CHEPHERD_AGENT_ENV", "ONE,TWO THREE,\n FOUR,CHEPHERD_TOKEN,AGENITY_TOKEN,CHEPHERD_HUB_TURN_SECRET,AGENITY_HUB_TURN_SECRET,CHEPHERD_TURN_SERVERS,AGENITY_TURN_SERVERS,CHEPHERD_WAY_OUT,AGENITY_WAY_OUT,DALE_TOKEN")
	got := inheritedBy(&Runtime{containerRuntime: &DockerRuntime{}}, nil)
	for _, name := range slices.Concat(names, asked) {
		if got[name] != "x" {
			t.Errorf("the agent does not get %s", name)
		}
	}
	for _, name := range others {
		if _, set := got[name]; set {
			t.Errorf("the agent gets %s", name)
		}
	}
}

// Whoever starts the daemon reads which of his variables do not reach the agents,
// by name and without a value.
func TestTheStartNamesWhatTheAgentsDoNotGet(t *testing.T) {
	inContainer, bare := &Runtime{containerRuntime: &PodmanRuntime{}}, &Runtime{containerRuntime: &BareExecRuntime{}}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); missed(name) {
			t.Setenv(name, "")
		}
	}
	const sends = "Claude Code agents send your sign-in for Claude to the server in ANTHROPIC_BASE_URL"
	const uses = "Claude Code agents use ANTHROPIC_API_KEY for the server in ANTHROPIC_BASE_URL, unless ANTHROPIC_AUTH_TOKEN is stored in the dashboard."
	for _, c := range []struct {
		what, setting string
		env           map[string]string
		in, without   []string // the beginnings of the notes, with containers and without
	}{
		{"nothing is held back", "TZ", map[string]string{"TZ": "UTC", "ANTHROPIC_BASE_URL": "secret", "ANTHROPIC_AUTH_TOKEN": "secret"}, nil, nil},
		{"an address without its key", "", map[string]string{"ANTHROPIC_BASE_URL": "secret"},
			[]string{"Your agents do not get ANTHROPIC_BASE_URL: its key is not set here (ANTHROPIC_AUTH_TOKEN)"}, []string{sends}},
		{"an address that is named without its key", "ANTHROPIC_BASE_URL", map[string]string{"ANTHROPIC_BASE_URL": "secret", "ANTHROPIC_API_KEY": "secret"},
			[]string{sends, "Your agents do not get ANTHROPIC_API_KEY."}, []string{uses + " But an agent from before version 0.18 works with your ~/.claude.json"}},
		{"an address that is named with another key", "ANTHROPIC_BASE_URL ANTHROPIC_API_KEY", map[string]string{"ANTHROPIC_BASE_URL": "secret", "ANTHROPIC_API_KEY": "secret"},
			[]string{uses}, []string{uses + " But an agent from before version 0.18 works with your ~/.claude.json"}},
		{"Anthropic's own address", "", map[string]string{"ANTHROPIC_BASE_URL": "https://api.anthropic.com/"}, nil, nil},
		{"another one of Anthropic", "", map[string]string{"ANTHROPIC_BASE_URL": "https://api-eu.anthropic.com/"}, []string{"Your agents do not get ANTHROPIC_BASE_URL. If they need it"}, nil},
		{"what else an agent can miss", "", map[string]string{"GITHUB_TOKEN": "secret", "AWS_PROFILE": "secret", "API_TIMEOUT_MS": "secret", "QWEN_MODEL": "secret",
			"CHEPHERD_DEFAULT_MODEL": "secret", "AGENITY_DEFAULT_MODEL": "secret", "CLAUDE_CODE_MAX_OUTPUT_TOKENS": "secret", "CLAUDE_CODE_SSE_PORT": "secret", "GEMINI_MODEL": "secret"},
			[]string{"Your agents do not get API_TIMEOUT_MS, AWS_PROFILE, CLAUDE_CODE_MAX_OUTPUT_TOKENS, GITHUB_TOKEN, QWEN_MODEL."}, nil},
		{"keys alone", "", map[string]string{"GROQ_API_KEY": "secret", "ANTHROPIC_API_KEY": "secret", "CLAUDE_CODE_USE_VERTEX": "secret"},
			[]string{"Your agents do not get ANTHROPIC_API_KEY, CLAUDE_CODE_USE_VERTEX, GROQ_API_KEY."}, nil},
		{"names that do nothing", "GROQ_API_KEY,NOT_THERE, AGENITY_TOKEN", map[string]string{"GROQ_API_KEY": "secret"},
			[]string{"AGENITY_AGENT_ENV names NOT_THERE, which is not set here", "AGENITY_AGENT_ENV names AGENITY_TOKEN. That is a secret"},
			[]string{"AGENITY_AGENT_ENV names NOT_THERE, which is not set here", "AGENITY_AGENT_ENV names AGENITY_TOKEN. That is a secret"}},
		{"a value", "GROQ_API_KEY=secret,secret", nil, []string{"AGENITY_AGENT_ENV takes only names"}, []string{"AGENITY_AGENT_ENV takes only names"}},
		{"a value alone", "sk-secret", nil, []string{"AGENITY_AGENT_ENV takes only names"}, []string{"AGENITY_AGENT_ENV takes only names"}},
		{"a pattern", "AWS_*", nil, []string{"AGENITY_AGENT_ENV takes only names"}, []string{"AGENITY_AGENT_ENV takes only names"}},
	} {
		t.Run(c.what, func(t *testing.T) {
			t.Setenv("CHEPHERD_AGENT_ENV", c.setting)
			if _, its := c.env["GITHUB_TOKEN"]; its {
				forgetest.Needs(t, "github")
			}
			for name, value := range c.env {
				t.Setenv(name, value)
			}
			for rt, want := range map[*Runtime][]string{inContainer: c.in, bare: c.without} {
				got := rt.EnvironmentNotes()
				if !slices.EqualFunc(got, want, strings.HasPrefix) || rt == inContainer && strings.Contains(strings.Join(got, " "), "~/.claude.json") {
					t.Errorf("%s: it says %q, want %q", rt.containerRuntime.Name(), got, want)
				}
				if strings.Contains(strings.ReplaceAll(strings.Join(got, " "), "That is a secret", ""), "secret") {
					t.Errorf("a value is shown: %q", got)
				}
			}
		})
	}
}
