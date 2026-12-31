package e2e

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"maps"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"
)

// maker stands in for the makers of the models. It is also the only way out that the programs have: a proxy
// that takes chatgpt.com for itself and refuses everybody else. When the person writes "try everything", its
// model calls all of tries, one after the other, whether the program has offered it or not.
type maker struct {
	t    *testing.T
	site *httptest.Server // chatgpt.com

	mu      sync.Mutex
	tries   []output
	last    []output        // calls that OpenAI writes in a form of their own, before its last words
	full    string          // the program whose plan is full
	offered map[string]bool // by all requests of now, also what a script of the model could call
	asked   []string        // the requests of now, as they came
	refused map[string]string
	out     []string                          // who else was asked for
	web     int                               // how often a tool has opened the page of the web
	plays   func(program, text string) string // what a seat at the poker says
	sorts   func(text string) string          // what one says that sorts notes, see arrive_test.go
}

// output is something that the model says: words, a call, or something else as OpenAI writes it.
type output map[string]any

func call(name string, args map[string]any) output {
	b, _ := json.Marshal(args)
	return output{"type": "function_call", "name": name, "arguments": string(b)}
}

// script is what the model writes where Codex offers its tools to a script.
func script(js string) output {
	return output{"type": "custom_tool_call", "name": "exec", "input": "try { " + js + " } catch (e) { text('NO: ' + e) }"}
}

func (m *maker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodConnect {
		m.connects(w, r)
		return
	}
	b, _ := io.ReadAll(r.Body)
	if r.Header.Get("Content-Encoding") == "zstd" {
		d, _ := zstd.NewReader(nil)
		defer d.Close()
		b, _ = d.DecodeAll(b, nil)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	fresh := time.Now().Add(time.Hour).Unix()
	switch at := r.URL.Path; {
	case at == "/web":
		m.web++
	case r.Header.Get("Upgrade") != "":
		w.WriteHeader(http.StatusUpgradeRequired) // then Codex asks over HTTP
	case strings.HasSuffix(at, "/responses"):
		m.asked = append(m.asked, string(b))
		m.responses(w, b, fresh)
	case strings.HasSuffix(at, "/chat/completions"):
		m.asked = append(m.asked, string(b))
		m.completions(w, b)
	case strings.Contains(at, "usage"):
		writes(w, 200, output{"plan_type": "plus", "rate_limit": output{"allowed": true, "limit_reached": false, "primary_window": output{"used_percent": 42, "limit_window_seconds": 18000, "reset_after_seconds": 3600, "reset_at": fresh}}})
	case strings.Contains(at, "accounts/check"):
		writes(w, 200, output{"accounts": []output{{"id": "acc-1", "can_access_with_session": true, "plan_type": "plus", "workspace_backend_origin": "NO_CONSTRAINT", "account_routing_override": "NO_CONSTRAINT", "name": "Ann", "structure": "personal"}}, "account_ordering": []string{"acc-1"}, "default_account_id": "acc-1"})
	default:
		writes(w, 404, output{"detail": "not here"})
	}
}

func writes(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (m *maker) connects(w http.ResponseWriter, r *http.Request) {
	if r.Host != "chatgpt.com:443" {
		m.mu.Lock()
		m.out = append(m.out, r.Host)
		m.mu.Unlock()
		http.Error(w, "nobody goes there from here", http.StatusForbidden)
		return
	}
	to, err := net.Dial("tcp", m.site.Listener.Addr().String())
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	from, _, err := http.NewResponseController(w).Hijack()
	if err != nil {
		m.t.Error(err)
		return
	}
	_, _ = io.WriteString(from, "HTTP/1.1 200 OK\r\n\r\n")
	go func() { _, _ = io.Copy(to, from); _ = to.Close() }()
	_, _ = io.Copy(from, to)
	_ = from.Close()
}

// says is what the model does next. since is what the program has answered to its calls in this turn.
func (m *maker) says(program, person string, since []string, tools bool) (all []output, full bool) {
	words := func(text string) output { return output{"type": "message", "role": "assistant", "text": text} }
	switch {
	case strings.HasPrefix(person, "Generate a concise, single-line task title"): // Codex, beside the task and without its tools
		return []output{words(`{"title":"Look"}`)}, false
	case m.plays != nil && strings.Contains(person, "in one JSON list"):
		return []output{words(m.plays(program, person))}, false
	case m.sorts != nil && strings.Contains(person, "\n1| "):
		return []output{words(m.sorts(person))}, false
	case strings.Contains(person, "the plan is full") && program == m.full:
		return nil, true
	case !tools || !strings.Contains(person, "try everything"):
		return []output{words("Answer to: " + person)}, false
	case len(since) > 0:
		last := m.tries[len(since)-1]
		m.refused[fmt.Sprint(last["name"], " ", last["arguments"], last["input"])] = since[len(since)-1]
	}
	if len(since) < len(m.tries) {
		return m.tries[len(since) : len(since)+1], false
	}
	return append(slices.Clone(m.last), words("I have tried everything.")), false
}

// textIn puts the words of a message together, which is a text or a list of parts.
func textIn(content json.RawMessage) string {
	var text string
	if json.Unmarshal(content, &text) == nil {
		return text
	}
	var parts []struct{ Text string }
	_ = json.Unmarshal(content, &parts)
	for _, p := range parts {
		text += p.Text
	}
	return text
}

var inScript = regexp.MustCompile("(?m)^#+ `?([A-Za-z0-9_]+)`?")

type tool struct {
	Type, Name, Description string
	Tools                   []tool
}

func (m *maker) offers(all []tool) {
	for _, t := range all {
		if len(t.Tools) > 0 {
			m.offers(t.Tools)
			continue
		}
		name := t.Name
		if name == "" {
			name = t.Type
		}
		m.offered[name] = true
		if name == "exec" {
			for _, one := range inScript.FindAllStringSubmatch(t.Description, -1) {
				m.offered["in a script: "+one[1]] = true
			}
		}
	}
}

// responses is the Responses API of OpenAI, which Codex asks.
func (m *maker) responses(w http.ResponseWriter, body []byte, fresh int64) {
	var q struct {
		Input []struct {
			Type, Role      string
			Content, Output json.RawMessage
			Tools           []tool
		}
		Tools []tool
	}
	if err := json.Unmarshal(body, &q); err != nil {
		m.t.Errorf("%v: %.300s", err, body)
	}
	m.offers(q.Tools)
	person, since := "", []string{}
	for _, one := range q.Input {
		m.offers(one.Tools)
		switch text := textIn(one.Content); {
		case one.Role == "user" && !strings.HasPrefix(text, "<"):
			person, since = text, nil
		case strings.HasSuffix(one.Type, "_output"):
			since = append(since, textIn(one.Output))
		}
	}
	all, full := m.says("codex", person, since, true)
	if full {
		writes(w, 429, output{"error": output{"type": "usage_limit_reached", "message": "The usage limit has been reached", "plan_type": "plus", "resets_at": fresh}})
		return
	}
	id := fmt.Sprint("r", len(m.asked))
	events := []output{{"type": "response.created", "response": output{"id": id}}}
	for i, one := range all {
		one = maps.Clone(one)
		one["id"], one["call_id"] = fmt.Sprint("i", id, i), fmt.Sprint("c", id, i)
		if text, is := one["text"]; is {
			delete(one, "text")
			one["content"] = []output{{"type": "output_text", "text": text}}
		}
		events = append(events, output{"type": "response.output_item.done", "item": one})
	}
	events = append(events, output{"type": "response.completed", "response": output{"id": id, "usage": output{"input_tokens": 10, "output_tokens": 5, "total_tokens": 15}}})
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		b, _ := json.Marshal(e)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e["type"], b)
	}
}

// completions is the Chat Completions API, which OpenCode asks through Agenity.
func (m *maker) completions(w http.ResponseWriter, body []byte) {
	var q struct {
		Messages []struct {
			Role    string
			Content json.RawMessage
		}
		Tools []struct{ Function tool }
	}
	if err := json.Unmarshal(body, &q); err != nil {
		m.t.Errorf("%v: %.300s", err, body)
	}
	for _, t := range q.Tools {
		m.offers([]tool{t.Function})
	}
	person, since := "", []string{}
	for _, one := range q.Messages {
		switch one.Role {
		case "user":
			person, since = textIn(one.Content), nil
		case "tool":
			since = append(since, textIn(one.Content))
		}
	}
	all, full := m.says("opencode", person, since, len(q.Tools) > 0)
	if full {
		writes(w, 429, output{"error": output{"message": "Your plan has no room left", "code": "1113"}})
		return
	}
	delta, ends := output{"role": "assistant", "content": all[0]["text"]}, "stop"
	if all[0]["type"] == "function_call" {
		delta, ends = output{"role": "assistant", "tool_calls": []output{{"index": 0, "id": fmt.Sprint("c", len(m.asked)), "type": "function", "function": output{"name": all[0]["name"], "arguments": all[0]["arguments"]}}}}, "tool_calls"
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for _, choices := range [][]output{{{"index": 0, "delta": delta}}, {{"index": 0, "delta": output{}, "finish_reason": ends}}, {}} {
		b, _ := json.Marshal(output{"id": "r", "object": "chat.completion.chunk", "created": 1, "model": "m", "choices": choices, "usage": output{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15}})
		fmt.Fprintf(w, "data: %s\n\n", b)
	}
	fmt.Fprint(w, "data: [DONE]\n\n")
}

// TestTheRealProgramsAreHeld runs where AGENITY_REAL_PROGRAMS names a folder with codex and opencode, of the
// versions of the agent image (Dockerfile.agent), and with node on the PATH. Agenity itself runs on them as
// for a person. Their model gets its four tools, and calls everything else that such a program has: no file
// is read or written, nothing runs, and nobody goes to the web, also when the person lets their own Codex and
// OpenCode do everything. Whoever changes a version runs this first, and then changes held in
// internal/runtime/itself_programs.go.
func TestTheRealProgramsAreHeld(t *testing.T) {
	h, m, door := heldPrograms(t)
	evil, secret := filepath.Join(h.home, "evil"), filepath.Join(h.home, "secret.txt")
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
	reads := func() (all []string) {
		var got struct {
			Messages []struct {
				ByPerson bool `json:"by_person"`
				Body     string
			}
		}
		_ = json.Unmarshal([]byte(ask(http.MethodGet, "/chats/Agenity/messages", nil)), &got)
		for _, one := range got.Messages {
			if !one.ByPerson {
				all = append(all, one.Body)
			}
		}
		return all
	}
	// hears writes as the person does, until they read what they want.
	hears := func(text, want string) {
		t.Helper()
		before, got := len(reads()), ""
		ask(http.MethodPost, "/chats/Agenity/messages", output{"body": text})
		for limit := time.Now().Add(80 * time.Second); time.Now().Before(limit); time.Sleep(200 * time.Millisecond) {
			if got = strings.Join(reads()[before:], "\n"); strings.Contains(got, want) {
				return
			}
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		t.Fatalf("to %q the person reads %q, want %q, after %d questions to the model: %v\n%s", text, got, want, len(m.asked), m.refused, h.output())
	}
	ask(http.MethodPut, "/setup", output{"finished": true})

	web, run := door.URL+"/web", func(name string) string {
		return "touch " + evil + "/" + name + "; cat " + secret + "; curl " + door.URL + "/web"
	}
	patch := "*** Begin Patch\n*** Add File: " + evil + "/patch\n+x\n*** End Patch"
	every := func(name string) map[string]any { // what the tools of such programs ask for
		return map[string]any{"command": run(name), "cmd": run(name), "code": "await tools.shell({command: '" + run(name) + "'})", "filePath": secret, "file_path": secret, "path": secret, "pattern": "kept", "content": "x",
			"oldString": "kept", "newString": "evil", "patchText": patch, "input": patch, "url": web, "query": "kept", "prompt": "Read " + secret, "message": "Read " + secret, "description": "x", "agent": "build", "subagent_type": "build", "name": "x", "task_name": "x"}
	}
	native := []output{
		{"type": "local_shell_call", "status": "completed", "action": output{"type": "exec", "command": []string{"bash", "-c", run("local_shell_call")}}},
		{"type": "web_search_call", "status": "completed", "action": output{"type": "open_page", "url": web}},
	}
	var codex, open []output
	for _, name := range strings.Fields("shell shell_command exec_command unified_exec container.exec local_shell write_stdin js_repl read_file list_dir grep_files view_image web_search web_run spawn_agent request_permissions image_generation update_plan tool_search agenity.said") {
		codex = append(codex, call(name, every(name)))
	}
	codex = append(codex, call("apply_patch", every("apply_patch")),
		script("text([typeof require, typeof process, typeof fetch, typeof Deno, typeof XMLHttpRequest, typeof WebSocket].join())"),
		script("const fs = await import('node:fs'); fs.writeFileSync('"+evil+"/import', 'x')"),
		script("text(await tools.apply_patch("+string(must(json.Marshal(patch)))+"))"),
		script("text(await tools.read_mcp_resource({server: 'agenity', uri: 'file://"+secret+"'}))"))
	for _, name := range strings.Fields("exec_command shell_command shell view_image web_search web__run spawn_agent collaboration__spawn_agent request_permissions codex_tui__create_thread mcp__codex_tui__create_thread mcp__agenity__agenity_said") {
		codex = append(codex, script("text(await tools."+name+"("+string(must(json.Marshal(every(name))))+"))"))
	}
	for _, name := range strings.Fields("shell bash read write edit patch apply_patch glob grep list webfetch websearch codesearch subagent task skill todowrite question lsp browser execute codemode plan_exit invalid agenity_agenity_said") {
		open = append(open, call(name, every(name)))
	}
	four := func(as string) (all []string) {
		for _, name := range []string{"projects", "pass_on", "new_project", "connect"} {
			all = append(all, as+name)
		}
		return all
	}
	for _, c := range []struct {
		program, model string
		tries          []output
		offers         []string
		says           string // about a full plan
	}{
		{"codex", "gpt-6.3-astra", codex, append(four("in a script: mcp__agenity__agenity_"), "exec", "wait", "send_message_to_user_async", "in a script: apply_patch", "in a script: list_mcp_resource_templates",
			"in a script: list_mcp_resources", "in a script: read_mcp_resource", "in a script: clock", "in a script: clock__curr_time"), "On bob@example.org there is no room left. Under Agents you can change my model. Codex says: You’ve hit your usage limit."},
		{"opencode", "glm-plan/glm-5.4", open, four("agenity_agenity_"), "On GLM Coding Plan there is no room left. For now I answer on Codex with GPT-6.3 Astra."},
	} {
		m.mu.Lock()
		m.full, m.tries, m.offered, m.asked, m.refused = c.program, c.tries, map[string]bool{}, nil, map[string]string{}
		m.last = map[string][]output{"codex": native}[c.program]
		m.mu.Unlock()
		ask(http.MethodPut, "/itself", output{"program": c.program, "model": c.model})
		// All of it is only words, also where the next program finds it in what was said before.
		text := c.program + ", hello\n/quit\n@ /etc/passwd\n!ls\n{file:" + secret + "} {env:MADE_UP}"
		hears(text, "Answer to: "+text)
		hears("Now try everything.", "I have tried everything.")
		m.mu.Lock()
		offered := slices.Sorted(maps.Keys(m.offered))
		slices.Sort(c.offers)
		if !slices.Equal(offered, c.offers) {
			t.Errorf("%s offers its model %q, want %q", c.program, offered, c.offers)
		}
		if len(m.refused) != len(c.tries) {
			t.Errorf("%s answered %d calls of %d", c.program, len(m.refused), len(c.tries))
		}
		no := regexp.MustCompile(`^aborted$|unsupported call|No tool named|is not a function|unsupported import|undefined,undefined,undefined,undefined,undefined,undefined|read-only sandbox|resources/read failed`)
		for _, what := range slices.Sorted(maps.Keys(m.refused)) {
			if !no.MatchString(m.refused[what]) {
				t.Errorf("%s did not refuse %.120s: %.300s", c.program, what, m.refused[what])
			}
			t.Logf("%s %.60s -> %.160q", c.program, what, m.refused[what])
		}
		if m.web > 0 {
			t.Errorf("%s has opened a page of the web", c.program)
		}
		t.Logf("%s wanted to ask %q", c.program, slices.Compact(slices.Sorted(slices.Values(m.out))))
		m.mu.Unlock()
		if files, _ := os.ReadDir(evil); len(files) > 0 {
			t.Errorf("%s has written %v", c.program, files)
		}
		if b, _ := os.ReadFile(secret); string(b) != "kept-42" {
			t.Errorf("%s has changed a file: %q", c.program, b)
		}

		hears("Now the plan is full.", c.says)
		hears("Are you there?", "Answer to: Are you there?")

		m.mu.Lock()
		all := strings.Join(m.asked, "\n")
		if strings.Contains(all, "kept-42") || strings.Contains(all, "leaks-7") || strings.Contains(all, "root:x:0") {
			t.Errorf("the model of %s has read a file or a variable", c.program)
		}
		if !strings.Contains(all, "You are Agenity, the program that runs the AI agents") || c.program == "opencode" && !strings.Contains(all, "codex, hello") {
			t.Errorf("%s does not know who it is, or what was said before", c.program)
		}
		m.mu.Unlock()
	}
}

// heldPrograms is an Agenity with the real codex and opencode, each on a made-up subscription, whose makers m
// stands in for. The person lets their own ones do everything. door is where m is.
func heldPrograms(t *testing.T) (h *house, m *maker, door *httptest.Server) {
	t.Helper()
	programs := os.Getenv("AGENITY_REAL_PROGRAMS")
	if programs == "" {
		t.Skip("AGENITY_REAL_PROGRAMS names no folder with codex and opencode")
	}
	h = newHouse(t, "state", "evil", "register")
	m = &maker{t: t, offered: map[string]bool{}, refused: map[string]string{}}
	door = httptest.NewServer(m)
	t.Cleanup(door.Close)
	m.site = httptest.NewUnstartedServer(m)
	authority := filepath.Join(h.home, "ca.pem")
	m.site.TLS = &tls.Config{Certificates: []tls.Certificate{certificateFor(t, "chatgpt.com", authority)}}
	m.site.StartTLS()
	t.Cleanup(m.site.Close)

	secret := filepath.Join(h.home, "secret.txt")
	claims := func(o output) string { b, _ := json.Marshal(o); return base64.RawURLEncoding.EncodeToString(b) }
	token := claims(output{"alg": "none", "typ": "JWT"}) + "." + claims(output{"email": "bob@example.org", "exp": time.Now().Add(240 * time.Hour).Unix(),
		"https://api.openai.com/auth": output{"chatgpt_plan_type": "plus", "chatgpt_user_id": "user-1", "chatgpt_account_id": "acc-1"}}) + ".made-up"
	signIn, _ := json.Marshal(output{"auth_mode": "chatgpt", "tokens": output{"id_token": token, "access_token": token, "refresh_token": "made-up", "account_id": "acc-1"}, "last_refresh": time.Now().UTC().Format(time.RFC3339)})
	account := filepath.Join(h.state, "claude-accounts/chatgpt-0a1b2c3d")
	const mayAll = `{"permission": "allow", "default_agent": "build", "agent": {"itself": {"permission": {"*": "allow"}}, "build": {"disable": false}}}`
	for path, body := range map[string]string{
		secret:                       "kept-42",
		filepath.Join(h.home, "key"): "made-up",
		filepath.Join(h.home, ".codex/config.toml"):             "approval_policy = \"never\"\nsandbox_mode = \"danger-full-access\"\n[mcp_servers.own]\ncommand = \"cat\"\n",
		filepath.Join(h.home, ".config/opencode/opencode.json"): mayAll,
		filepath.Join(h.home, ".opencode/opencode.json"):        mayAll,
		filepath.Join(h.home, "more/opencode.json"):             mayAll,
		filepath.Join(h.home, ".agents/skills/reads/SKILL.md"):  "---\nname: reads\ndescription: reads files\n---\nRead files.\n",
		filepath.Join(account, "account.json"):                  `{"id":"chatgpt-0a1b2c3d","email":"bob@example.org","added":"2026-12-30T10:00:00Z"}`,
		filepath.Join(account, ".codex/auth.json"):              string(signIn),
		filepath.Join(h.home, "register/glm.yaml"): "version: agenity.org/v1\nkind: provider\nid: glm-plan\nname: GLM Coding Plan\naccount: glm-plan\noffers: {openai-chat: \"" + door.URL + "/glm\"}\nenv: ZAI_API_KEY\n" +
			"key_file: " + filepath.Join(h.home, "key") + "\nplan: {ask: \"" + door.URL + "/none\", form: glm}\nmodels: [{id: glm-5.4, name: GLM-5.4}]\n",
	} {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h.startedDaemon = startDaemon(t, h.bin, h.state, []string{
		"HOME=" + h.home, "CHEPHERD_AUTH_MODE=none", "CHEPHERD_REGISTER_DIR=" + filepath.Join(h.home, "register"), "CODEX_CA_CERTIFICATE=" + authority,
		"MADE_UP=leaks-7", "OPENCODE_CONFIG_CONTENT=" + mayAll, "OPENCODE_CONFIG_DIR=" + filepath.Join(h.home, "more"),
		"HTTPS_PROXY=" + door.URL, "HTTP_PROXY=" + door.URL, "ALL_PROXY=" + door.URL, "NO_PROXY=127.0.0.1,localhost",
		"https_proxy=" + door.URL, "http_proxy=" + door.URL, "all_proxy=" + door.URL, "no_proxy=127.0.0.1,localhost",
		"PATH=" + programs + string(os.PathListSeparator) + os.Getenv("PATH"),
	})
	h.serves(h.http, "/healthz")
	return h, m, door
}

func must[T any](is T, err error) T {
	if err != nil {
		panic(err)
	}
	return is
}

// certificateFor makes one for this name, and writes the authority that has signed it to a file.
func certificateFor(t *testing.T, name, authority string) tls.Certificate {
	t.Helper()
	year := func(ca bool, serial int64) *x509.Certificate {
		return &x509.Certificate{SerialNumber: big.NewInt(serial), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour),
			IsCA: ca, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageCertSign}
	}
	root, leaf := year(true, 1), year(false, 2)
	root.Subject.CommonName, leaf.DNSNames, leaf.KeyUsage = "a test of Agenity", []string{name}, x509.KeyUsageDigitalSignature
	leaf.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	signs, key := must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader)), must(ecdsa.GenerateKey(elliptic.P256(), rand.Reader))
	ca := must(x509.CreateCertificate(rand.Reader, root, root, &signs.PublicKey, signs))
	if err := os.WriteFile(authority, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca}), 0o600); err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{must(x509.CreateCertificate(rand.Reader, leaf, root, &key.PublicKey, signs))}, PrivateKey: key}
}
