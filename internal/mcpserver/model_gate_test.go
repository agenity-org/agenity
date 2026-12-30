package mcpserver

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

const realKey = "the-key-of-the-account"

// maker is a made-up maker of models. It keeps the last call and answers as told.
type maker struct {
	path, body string
	headers    http.Header
	answer     func(w http.ResponseWriter)
	door       *Server // through which the agents reach it
}

func (m *maker) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	m.path, m.body, m.headers = r.URL.String(), string(b), r.Header
	m.answer(w)
}

func stream(lines ...string) func(http.ResponseWriter) {
	return func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "text/event-stream")
		for _, l := range lines {
			fmt.Fprintf(w, "data: %s\n\n", l)
			w.(http.Flusher).Flush()
		}
	}
}

// gate starts a server with a source of models "house" that offers the interface, and gives a
// function that starts an agent for a model of it. programs are more entries of the register.
func gate(t *testing.T, via string, programs ...string) (*maker, *runtime.Runtime, string, func(name, model string, most float64) string) {
	t.Helper()
	m := &maker{}
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	t.Setenv("HOUSE_KEY", realKey)
	for name, text := range map[string]string{
		"house.yaml": "version: agenity.org/v1\nkind: provider\nid: house\nname: House\naccount: house-api\nenv: HOUSE_KEY\noffers: {" + via + ": \"" + srv.URL + "/base\"}\n" +
			"models: [{id: big/model, price: {in: 1, cached: 0.1, out: 10}}, {id: free}]\n",
		"coder.yaml": "version: agenity.org/v1\nkind: program\nid: coder\nname: Coder\nspeaks: [" + via + "]\nany_source: true\n" +
			"command: {binary: /bin/sh, args: [-c, 'printf %s \"$CHEPHERD_TOKEN\" > part; mv part credential; exec cat > /dev/null']}\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for n, text := range programs {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("more-%d.yaml", n)), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	rt := newRuntime(t)
	m.door = New(rt)
	base := serve(t, m.door)
	return m, rt, base, func(name, model string, most float64) string {
		t.Helper()
		work := t.TempDir()
		if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: name, AgentSlug: "coder", Team: "x", Cwd: work, StatSheet: runtime.AgentStatSheet{ModelTier: model, TokenBudgetUSD: most}}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = rt.Stop(name) })
		return credentialIn(t, work)
	}
}

// call asks for an answer and says the code and the text of it.
func call(t *testing.T, url, header, key, body string) (int, string) {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	if key != "" {
		req.Header.Set(header, key)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", "a=b")
	req.Header.Set("X-Forwarded-For", "10.1.2.3")
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(r.Body)
	return r.StatusCode, string(b)
}

func spent(t *testing.T, rt *runtime.Runtime, name string) runtime.Spent {
	t.Helper()
	_, info := rt.Get(name)
	if info == nil || info.Spent == nil {
		return runtime.Spent{}
	}
	return *info.Spent
}

// Each interface: the call reaches the maker with the key of the account in the place where
// that maker looks for it, the answer comes back unchanged, and what it says is counted.
func TestAnAgentReachesItsModel(t *testing.T) {
	const ask = `{"model":"big/model","stream":true,"messages":[]}`
	for _, c := range []struct {
		via, header, path, body  string
		wantPath, wantKey, value string
		answer                   []string
		want                     runtime.Spent
	}{
		{"openai-chat", "Authorization", "/chat/completions", ask, "/base/chat/completions", "Authorization", "Bearer " + realKey,
			[]string{`{"choices":[{"delta":{"content":"hello"}}]}`, `{"choices":[],"usage":{"prompt_tokens":1000,"completion_tokens":50,"prompt_tokens_details":{"cached_tokens":400}}}`, `[DONE]`},
			runtime.Spent{Calls: 1, In: 1000, Cached: 400, Out: 50, USD: 0.00114}},
		{"anthropic-messages", "X-Api-Key", "/messages", ask, "/base/v1/messages", "X-Api-Key", realKey,
			[]string{`{"type":"message_start","message":{"usage":{"input_tokens":100,"cache_read_input_tokens":800,"cache_creation_input_tokens":100,"output_tokens":1}}}`, `{"type":"message_delta","usage":{"output_tokens":50}}`},
			runtime.Spent{Calls: 1, In: 1000, Cached: 800, Written: 100, Out: 50, USD: 0.000805}},
		{"gemini", "X-Goog-Api-Key", "/models/big/model:streamGenerateContent?alt=sse&key=mine", `{"contents":[]}`, "/base/v1beta/models/big/model:streamGenerateContent?alt=sse", "X-Goog-Api-Key", realKey,
			[]string{`{"usageMetadata":{"promptTokenCount":1000,"candidatesTokenCount":10}}`, `{"usageMetadata":{"promptTokenCount":1000,"cachedContentTokenCount":400,"candidatesTokenCount":30,"thoughtsTokenCount":20}}`},
			runtime.Spent{Calls: 1, In: 1000, Cached: 400, Out: 50, USD: 0.00114}},
	} {
		t.Run(c.via, func(t *testing.T) {
			m, rt, base, agent := gate(t, c.via)
			key := agent("ada", "house/big/model", 0)
			m.answer = stream(c.answer...)
			key = strings.TrimSpace(key)
			if c.header == "Authorization" {
				key = "Bearer " + key
			}
			code, got := call(t, base+"/model/house"+c.path, c.header, key, c.body)
			if want := "data: " + strings.Join(c.answer, "\n\ndata: ") + "\n\n"; code != 200 || got != want {
				t.Fatalf("the agent gets %d %q", code, got)
			}
			if m.path != c.wantPath || m.headers.Get(c.wantKey) != c.value {
				t.Errorf("the maker is asked for %s with %s", m.path, m.headers.Get(c.wantKey))
			}
			for name, v := range m.headers {
				if name == "Cookie" || strings.HasPrefix(name, "X-Forwarded") || strings.Contains(strings.Join(v, " "), strings.TrimPrefix(key, "Bearer ")) {
					t.Errorf("the maker hears %s", name)
				}
			}
			if c.via == "openai-chat" && !strings.Contains(m.body, `"include_usage":true`) {
				t.Errorf("nobody asked how much it was: %s", m.body)
			}
			if s := spent(t, rt, "ada"); math.Abs(s.USD-c.want.USD) > 1e-9 {
				t.Errorf("it cost %v, want %v", s.USD, c.want.USD)
			} else if s.USD = c.want.USD; s != c.want {
				t.Errorf("counted %+v, want %+v", s, c.want)
			}
		})
	}
}

// The key of the account opens more than one model. An agent gets answers of the model that
// it was started with, and nothing else.
func TestAnAgentReachesNothingElse(t *testing.T) {
	m, rt, base, agent := gate(t, "openai-chat")
	ada, bob := agent("ada", "house/free", 0), agent("bob", "", 0)
	m.answer = func(w http.ResponseWriter) { fmt.Fprint(w, `{}`) }
	const free = `{"model":"free"}`
	for _, c := range []struct {
		what, path, key, body string
		code                  int
	}{
		{"nobody", "house/chat/completions", "", free, 401},
		{"another key", "house/chat/completions", "Bearer wrong", free, 401},
		{"another model", "house/chat/completions", "Bearer " + ada, `{"model":"big/model"}`, 403},
		{"another path", "house/user/balance", "Bearer " + ada, free, 403},
		{"a path that leads out", "house/chat/completions/../../files", "Bearer " + ada, free, 403},
		{"another source", "deepseek/chat/completions", "Bearer " + ada, `{"model":"deepseek-flash"}`, 403},
		{"no JSON", "house/chat/completions", "Bearer " + ada, `x`, 403},
		{"an agent without a model of a source", "house/chat/completions", "Bearer " + bob, free, 403},
	} {
		m.path = ""
		req, _ := http.NewRequest(http.MethodPost, base+"/model/"+c.path, strings.NewReader(c.body))
		req.URL.Opaque = strings.TrimPrefix(base, "http:") + "/model/" + c.path // as it stands, not tidied up
		if c.key != "" {
			req.Header.Set("Authorization", c.key)
		}
		client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != c.code && r.StatusCode/100 != 3 || m.path != "" || strings.Contains(string(b), realKey) {
			t.Errorf("%s: %d %s, and the maker is asked for %q", c.what, r.StatusCode, b, m.path)
		}
	}
	if r, err := http.Get(base + "/model/house/chat/completions?token=" + ada); err != nil || r.StatusCode != 403 || m.path != "" {
		t.Errorf("a GET: %v %v", r, err)
	}
	if s := spent(t, rt, "ada"); s.Calls != 0 {
		t.Errorf("a refused call is counted: %+v", s)
	}
}

// When its money is used up an agent hears so, in words that its program shows, and the maker
// is not asked any more. A person can give it more, and it goes on.
func TestTheMoneyOfAnAgent(t *testing.T) {
	m, rt, base, agent := gate(t, "openai-chat")
	key := "Bearer " + agent("ada", "house/big/model", 0.02)
	m.answer = func(w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"usage":{"prompt_tokens":1000,"completion_tokens":1000}}`) // 1.1 cents
	}
	ask := func() (int, string) {
		m.path = ""
		return call(t, base+"/model/house/chat/completions", "Authorization", key, `{"model":"big/model"}`)
	}
	for i := range 2 {
		if code, got := ask(); code != 200 {
			t.Fatalf("call %d: %d %s", i, code, got)
		}
	}
	if code, got := ask(); code != 402 || m.path != "" || !strings.Contains(got, "$0.02 of $0.02") || !strings.Contains(got, `"message"`) {
		t.Errorf("after its money: %d %s, the maker is asked for %q", code, got, m.path)
	}
	if err := rt.UpdateStatSheet("ada", runtime.AgentStatSheet{TokenBudgetUSD: 1}); err != nil {
		t.Fatal(err)
	}
	if code, got := ask(); code != 200 {
		t.Errorf("with more money: %d %s", code, got)
	}
}

// What a maker says when it refuses reaches the agent and costs nothing. An answer without a
// count, or one that breaks off, is guessed from its length.
func TestAnswersThatSayNotHowMuch(t *testing.T) {
	m, rt, base, agent := gate(t, "openai-chat")
	key := "Bearer " + agent("ada", "house/free", 0)
	body := `{"model":"free","stream":true,"messages":[{"content":"` + strings.Repeat("x", 4000) + `"}]}`
	m.answer = func(w http.ResponseWriter) { w.WriteHeader(429); fmt.Fprint(w, `{"error":{"message":"slower"}}`) }
	if code, got := call(t, base+"/model/house/chat/completions", "Authorization", key, body); code != 429 || !strings.Contains(got, "slower") {
		t.Errorf("a refusal: %d %s", code, got)
	}
	if s := spent(t, rt, "ada"); s.Calls != 0 {
		t.Errorf("a refusal is counted: %+v", s)
	}
	m.answer = func(w http.ResponseWriter) {
		stream(`{"choices":[{"delta":{"content":"` + strings.Repeat("y", 4000) + `"}}]}`)(w)
		panic(http.ErrAbortHandler)
	}
	req, _ := http.NewRequest(http.MethodPost, base+"/model/house/chat/completions", strings.NewReader(body))
	req.Header.Set("Authorization", key)
	if r, err := http.DefaultClient.Do(req); err == nil {
		_, _ = io.ReadAll(r.Body)
		r.Body.Close()
	}
	var s runtime.Spent
	for end := time.Now().Add(5 * time.Second); s.Calls == 0 && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		s = spent(t, rt, "ada")
	}
	if s.Calls != 1 || s.Guessed != 1 || s.NoPrice != 1 || s.In < 1000 || s.Out < 1000 {
		t.Errorf("counted %+v", s)
	}
}
