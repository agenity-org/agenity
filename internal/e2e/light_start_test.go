package e2e

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// lightMaker stands in for the makers of all three programs, and keeps what each agent sends, by its name.
type lightMaker struct {
	*maker            // Codex, and the way out
	t      *testing.T // the one of maker is another one for a program that asks for somebody else
	mu     sync.Mutex
	coders map[string]*coder // OpenCode
	sent   map[string][]string
}

var aName = regexp.MustCompile(`Agenity worker briefing — ([a-z-]+)`)

func (m *lightMaker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if r.Method == http.MethodConnect || !strings.HasSuffix(path, "/chat/completions") && !strings.HasPrefix(path, "/v1/messages") {
		m.maker.ServeHTTP(w, r)
		return
	}
	body, _ := io.ReadAll(r.Body)
	who := ""
	if found := aName.FindSubmatch(body); found != nil {
		who = string(found[1])
	}
	m.mu.Lock()
	c := m.coders[who]
	if c == nil {
		c = &coder{t: m.t, offered: map[string]json.RawMessage{}}
		m.coders[who] = c
	}
	if strings.HasSuffix(path, "/v1/messages") && bytes.Contains(body, []byte(`"tools":[{`)) {
		m.sent[who] = append(m.sent[who], string(body))
	}
	m.mu.Unlock()
	if strings.HasSuffix(path, "/chat/completions") {
		r.Body = io.NopCloser(bytes.NewReader(body))
		c.ServeHTTP(w, r)
		return
	}
	messages(w, strings.HasSuffix(path, "/count_tokens"))
}

// messages is the Messages API, which Claude Code asks. It says one word.
func messages(w http.ResponseWriter, counts bool) {
	if counts {
		writes(w, 200, output{"input_tokens": 10})
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range []output{
		{"type": "message_start", "message": output{"id": "msg_1", "type": "message", "role": "assistant", "model": "m", "content": []output{}, "stop_reason": nil, "stop_sequence": nil, "usage": output{"input_tokens": 10, "output_tokens": 1}}},
		{"type": "content_block_start", "index": 0, "content_block": output{"type": "text", "text": ""}},
		{"type": "content_block_delta", "index": 0, "delta": output{"type": "text_delta", "text": "Good."}},
		{"type": "content_block_stop", "index": 0},
		{"type": "message_delta", "delta": output{"stop_reason": "end_turn", "stop_sequence": nil}, "usage": output{"output_tokens": 2}},
		{"type": "message_stop"},
	} {
		b, _ := json.Marshal(e)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e["type"], b)
	}
}

// of is what an agent has sent until now, each request as it came.
func (m *lightMaker) of(who string) []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.coders[who]; c != nil {
		c.mu.Lock()
		defer c.mu.Unlock()
		if len(c.asked) > 0 {
			return slices.Clone(c.asked)
		}
	}
	if all := m.sent[who]; len(all) > 0 {
		return slices.Clone(all)
	}
	m.maker.mu.Lock()
	defer m.maker.mu.Unlock()
	var all []string
	for _, one := range m.asked {
		if found := aName.FindStringSubmatch(one); found != nil && found[1] == who {
			all = append(all, one)
		}
	}
	return all
}

const aShop = `// The ten goods of the shop. Prices are in cents, weights in grams.
const goods = [
  { name: 'Rye bread', price: 420, weight: 750, stock: 12 },
  { name: 'Butter', price: 289, weight: 250, stock: 40 },
  { name: 'Honey', price: 690, weight: 500, stock: 9 },
  { name: 'Coffee beans', price: 1290, weight: 1000, stock: 15 },
  { name: 'Green tea', price: 550, weight: 100, stock: 22 },
  { name: 'Olive oil', price: 1150, weight: 920, stock: 7 },
  { name: 'Sea salt', price: 190, weight: 500, stock: 60 },
  { name: 'Dark chocolate', price: 249, weight: 100, stock: 80 },
  { name: 'Apple juice', price: 310, weight: 1050, stock: 18 },
  { name: 'Walnuts', price: 780, weight: 400, stock: 11 },
];

module.exports = { goods };
`

const aShopTest = `const test = require('node:test');
const assert = require('node:assert');
const { goods } = require('./shop');

test('there are ten goods', () => {
  assert.strictEqual(goods.length, 10);
});
`

const aShopRule = `# The shop
Plain JavaScript, no framework and no package. Run the tests with "node --test".
`

// lightLimits are the most that each part may have, a little above what was measured. Those of the programs themselves go with their versions.
var lightLimits = map[string]struct {
	at   int
	most [lightParts]int
}{
	"help-open":   {0, [lightParts]int{9500, 14500, 10500, 7500, 200, 700}},
	"lead-open":   {1, [lightParts]int{9500, 14500, 16200, 17000, 200, 700}},
	"help-codex":  {2, [lightParts]int{23500, 31000, 9500, 7500, 200, 700}},
	"lead-codex":  {3, [lightParts]int{23500, 31000, 14700, 17000, 200, 700}},
	"help-claude": {4, [lightParts]int{24500, 36500, 1000, 5600, 200, 700}},
	"lead-claude": {5, [lightParts]int{24500, 36500, 1000, 17000, 200, 700}},
}

// TestWhatAnAgentReadsAtItsStart runs where AGENITY_REAL_PROGRAMS names a folder with claude, codex and opencode, of the versions of the
// agent image (Dockerfile.agent). On each of them a lead and a helper begin, and the helper has a ticket. What the maker of the model gets
// with their first request is cut into its parts and counted, and on OpenCode what it gets with the tenth one of that ticket. What stands at the
// beginning goes with every step of every agent, so each part has a limit here (docs/adr/0093).
func TestWhatAnAgentReadsAtItsStart(t *testing.T) {
	programs := os.Getenv("AGENITY_REAL_PROGRAMS")
	if programs == "" {
		t.Skip("AGENITY_REAL_PROGRAMS names no folder with claude, codex and opencode")
	}
	h := newHouse(t, "state", "work", "register", ".claude")
	m := &lightMaker{t: t, maker: &maker{t: t, offered: map[string]bool{}, refused: map[string]string{}}, coders: map[string]*coder{}, sent: map[string][]string{}}
	door := httptest.NewServer(m)
	t.Cleanup(door.Close)
	authority := m.isChatGPT(h)
	git := newForge(t, nil)
	git.Clock = time.Now
	sign := "!f() { echo username=ada; echo password=" + git.Token + "; }; f"
	runs := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	folder := func(name string) string { return filepath.Join(h.home, "work", name) }
	for n, name := range []string{"lead-open", "help-open", "help-codex", "help-claude", "lead-codex", "lead-claude"} {
		runs("-c", "credential.helper="+sign, "clone", "-q", git.Repo()+".git", folder(name))
		runs("-C", folder(name), "config", "credential.helper", sign)
		runs("-C", folder(name), "config", "user.name", name)
		runs("-C", folder(name), "config", "user.email", name+"@example.org")
		if n > 0 {
			continue
		}
		for file, text := range map[string]string{"shop.js": aShop, "shop.test.js": aShopTest, "AGENTS.md": aShopRule, "CLAUDE.md": aShopRule} {
			if err := os.WriteFile(filepath.Join(folder(name), file), []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		runs("-C", folder(name), "add", "shop.js", "shop.test.js", "AGENTS.md", "CLAUDE.md")
		runs("-C", folder(name), "commit", "-q", "-m", "The ten goods of the shop")
		runs("-C", folder(name), "push", "-q", "origin", "HEAD:main")
	}
	for path, body := range map[string]string{
		"key":                       "made-up",
		".claude/.credentials.json": `{"claudeAiOauth":{"accessToken":"made-up","refreshToken":"made-up","expiresAt":4102444800000,"scopes":["user:inference"],"subscriptionType":"max"}}`,
		".claude.json":              `{"hasCompletedOnboarding":true,"theme":"dark","bypassPermissionsModeAccepted":true}`,
		"register/glm.yaml": "version: agenity.org/v1\nkind: provider\nid: glm-plan\nname: GLM Coding Plan\naccount: glm-plan\noffers: {openai-chat: \"" + door.URL + "/glm\"}\nenv: ZAI_API_KEY\n" +
			"key_file: " + filepath.Join(h.home, "key") + "\nmodels: [{id: glm-5.4, name: GLM-5.4}]\n",
	} {
		if err := os.WriteFile(filepath.Join(h.home, path), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	ticket := func(title, text string) step {
		return step{"agenity_agenity_write_ticket", map[string]any{"title": title, "text": text, "proven_when": "its test file is green with node --test, and the other ones too", "type": "story", "points": 2}, `"did"`}
	}
	gives := func(number int, agent string) step {
		return step{"agenity_agenity_write_ticket", map[string]any{"number": number, "agent": agent}, `"did"`}
	}
	tells := func(number int, agent string) step {
		return step{"agenity_agenity_send_to_session", map[string]any{"name": agent, "body": fmt.Sprintf("Ticket #%d is yours. Begin with it, and hand it in when its check is green.", number)}, ""}
	}
	shell := func(what, command string) step {
		return step{"shell", map[string]any{"command": command, "description": what}, ""}
	}
	m.coders["lead-open"] = &coder{t: t, offered: map[string]json.RawMessage{}, says: "The work goes on.", plan: []step{
		{"agenity_agenity_choices", map[string]any{}, ""},
		{"agenity_agenity_tickets", map[string]any{}, ""},
		shell("looks at the shop", "git log --oneline | head; ls; cat shop.js"),
		ticket("Total of a basket", "total(basket) adds price times amount and refuses a good that is not there."),
		ticket("Shipping by weight", "shipping(basket) is 490 cents up to 2 kg, 890 up to 10 kg, 1490 above, and free from 50 euros on."),
		ticket("Discount code", "discount(basket, code) takes 10 percent off with SPRING, 500 cents off with FIVE and never goes below 0. Another code is refused."),
		ticket("The goods by price", "byPrice() gives the goods, the cheapest first, and changes nothing in goods."),
		{"agenity_agenity_list", map[string]any{}, ""},
		gives(1, "help-open"), gives(4, "help-open"), gives(2, "help-codex"), gives(3, "help-claude"),
		tells(1, "help-open"), tells(2, "help-codex"), tells(3, "help-claude"),
	}}
	built := strings.Replace(aShop, "module.exports = { goods };", "function total(basket) {\n  return basket.reduce((sum, [name, amount]) => {\n    const good = goods.find((g) => g.name === name);\n    if (!good) throw new Error(`There is no ${name}`);\n    return sum + good.price * amount;\n  }, 0);\n}\n\nmodule.exports = { goods, total };", 1)
	m.coders["help-open"] = &coder{t: t, offered: map[string]json.RawMessage{}, says: "The ticket is handed in.", plan: []step{
		{"agenity_agenity_ticket", map[string]any{"number": 1}, ""},
		{"agenity_agenity_write_ticket", map[string]any{"number": 1, "column": "in-progress"}, `"did"`},
		shell("looks", "git status; git log --oneline | head; ls"),
		{"read", map[string]any{"path": filepath.Join(folder("help-open"), "shop.js")}, ""},
		{"read", map[string]any{"path": filepath.Join(folder("help-open"), "shop.test.js")}, ""},
		{"write", map[string]any{"path": filepath.Join(folder("help-open"), "shop.js"), "content": built}, ""},
		shell("runs the tests", "node --test"),
		shell("commits and pushes", "git add shop.js && git commit -q -m 'Total of a basket (#1)' && git push -q origin HEAD:total && echo pushed"),
		{"agenity_agenity_write_ticket", map[string]any{"number": 1, "column": "uat"}, `"did"`},
		{"agenity_agenity_tickets", map[string]any{}, ""},
	}}

	h.startedDaemon = startDaemon(t, h.bin, h.state, []string{
		"HOME=" + h.home, "CHEPHERD_AUTH_MODE=none", "CHEPHERD_REGISTER_DIR=" + filepath.Join(h.home, "register"), "CODEX_CA_CERTIFICATE=" + authority,
		"ANTHROPIC_BASE_URL=" + door.URL, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1",
		"HTTPS_PROXY=" + door.URL, "HTTP_PROXY=" + door.URL, "ALL_PROXY=" + door.URL, "NO_PROXY=127.0.0.1,localhost",
		"https_proxy=" + door.URL, "http_proxy=" + door.URL, "all_proxy=" + door.URL, "no_proxy=127.0.0.1,localhost",
		"PATH=" + programs + string(os.PathListSeparator) + os.Getenv("PATH"),
	}, "--no-shepherd", "--cwd", filepath.Join(h.home, "work"))
	h.serves(h.http, "/healthz")
	ask := func(method, path string, body any) string {
		t.Helper()
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(method, "http://"+h.http+"/api/v1"+path, bytes.NewReader(b))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%v\n%s", err, h.output())
		}
		defer resp.Body.Close()
		got, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			t.Fatalf("%s %s: %d %s\n%s", method, path, resp.StatusCode, got, h.output())
		}
		return string(got)
	}
	ask(http.MethodPut, "/setup", output{"finished": true})
	ask(http.MethodPost, "/git-providers", output{"kind": "gitea", "repo_url": git.URL, "token": git.Token})
	models := map[string][2]string{"open": {"opencode", "glm-plan/glm-5.4"}, "codex": {"codex", "gpt-6.3-astra"}, "claude": {"claude-code", ""}}
	begins := func(name string, more output) {
		t.Helper()
		_, on, _ := strings.Cut(name, "-")
		one := output{"name": name, "agent": models[on][0], "cwd": folder(name), "stat_sheet": output{"model_tier": models[on][1]}}
		maps.Copy(one, more)
		ask(http.MethodPost, "/sessions", one)
	}
	const wish = "A small shop in plain JavaScript, one file shop.js with the functions total, shipping and discount, and one test file for each. Make a ticket for each and give them to the helpers."
	for _, name := range []string{"help-open", "help-codex", "help-claude"} {
		begins(name, output{"team": "shop", "roles": []string{"backend-developer"}})
	}
	for _, name := range []string{"lead-open", "lead-codex", "lead-claude"} {
		begins(name, output{"team": map[string]string{"lead-open": "shop"}[name], "goal": wish})
	}
	next := 0 // the request with which its second ticket begins
	for end := time.Now().Add(150 * time.Second); ; time.Sleep(time.Second) {
		missing := ""
		for name, want := range map[string]int{"lead-open": 16, "help-open": 11, "help-codex": 1, "help-claude": 1, "lead-codex": 1, "lead-claude": 1} {
			if n := len(m.of(name)); n < want {
				missing += fmt.Sprintf(" %s has asked %d times of %d.", name, n, want)
			}
		}
		at := slices.IndexFunc(m.of("help-open"), func(one string) bool { return strings.Contains(one, "Your ticket is #4") })
		if at < 0 {
			missing += " help-open has not begun its second ticket."
		}
		if missing == "" {
			next = at
			break
		}
		if time.Now().After(end) {
			t.Fatalf("%s\n%s", missing, h.output())
		}
	}
	names := slices.Collect(maps.Keys(lightLimits))
	slices.SortFunc(names, func(a, b string) int { return cmp.Compare(lightLimits[a].at, lightLimits[b].at) })
	first := map[string]reading{}
	for _, name := range names {
		first[name] = readingOf(t, m.of(name)[0])
	}
	t.Logf("What the maker of the model gets with the first request:\n%s", table(names, first))
	for _, name := range []string{"lead-open", "help-open"} {
		all := m.of(name)
		t.Logf("%s, the tools of Agenity (%d):\n%s", name, len(first[name].tools), listed(byName(first[name].tools)))
		t.Logf("%s, the text of Agenity:\n%s", name, listed(first[name].heads))
		tenth := readingOf(t, all[9])
		t.Logf("%s, the tenth request has %d characters, and since the first came:\n%s", name, tenth.all(), listed(tenth.later))
	}
	t.Logf("help-open, the page of its second ticket: %d characters", readingOf(t, m.of("help-open")[next]).parts[firstMessage])
	for _, name := range names {
		for part, most := range lightLimits[name].most {
			if got := first[name].parts[part]; got == 0 && part != ofRepository {
				t.Errorf("%s: nothing was found of %s, so this test does not see it any more", name, lightNames[part])
			} else if got > most {
				t.Errorf("%s reads %d characters of %s before it has done anything, and %d are the most. Each step of each agent pays for them again: say it shorter, or where it is needed", name, got, lightNames[part], most)
			}
		}
	}
}
