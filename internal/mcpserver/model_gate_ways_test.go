package mcpserver

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
)

const askBig = `{"model":"big/model","stream":true,"messages":[]}`

func counted(t *testing.T, rt *runtime.Runtime, name string) runtime.Spent {
	t.Helper()
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if s := spent(t, rt, name); s.Calls > 0 {
			return s
		}
	}
	return spent(t, rt, name)
}

// broken makes a call and ends it after the first line that contains until ("" = before any answer).
func broken(t *testing.T, url, key, body, until string, arrived <-chan struct{}) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("X-Api-Key", key)
	req.Header.Set("Content-Type", "application/json")
	if until == "" {
		go func() { <-arrived; cancel() }()
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		if until != "" {
			t.Fatal(err)
		}
		return
	}
	defer r.Body.Close()
	for s := bufio.NewScanner(r.Body); s.Scan(); {
		if strings.Contains(s.Text(), until) {
			return
		}
	}
}

// TestAnAnswerLeftBeforeItsEndIsPaid: An agent reads all of the answer and leaves just before the event that says how much it was.
func TestAnAnswerLeftBeforeItsEndIsPaid(t *testing.T) {
	m, rt, base, agent := gate(t, "anthropic-messages")
	key := strings.TrimSpace(agent("ada", "house/big/model", 1))
	text := strings.Repeat("word ", 40000) // about 50,000 tokens = $0.50
	held := make(chan struct{})
	m.answer = func(w http.ResponseWriter) {
		stream(`{"type":"message_start","message":{"usage":{"input_tokens":10,"output_tokens":1}}}`,
			`{"type":"content_block_delta","delta":{"text":"`+text+`"}}`, `{"type":"content_block_stop"}`)(w)
		<-held
	}
	req, _ := http.NewRequest(http.MethodPost, base+"/model/house/messages", strings.NewReader(askBig))
	req.Header.Set("X-Api-Key", key)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b := bufio.NewReader(r.Body)
	got := 0
	for {
		line, err := b.ReadString('\n')
		got += len(line)
		if err != nil || strings.Contains(line, "content_block_stop") {
			break
		}
	}
	r.Body.Close()
	time.Sleep(100 * time.Millisecond)
	close(held)
	s := counted(t, rt, "ada")
	t.Logf("the agent has read %d bytes, counted: %+v", got, s)
	if s.Out < int64(got/8) {
		t.Errorf("%d bytes of answer are counted as %d tokens, $%f", got, s.Out, s.USD)
	}
}

// TestACallLeftBeforeItsAnswerIsPaid: The maker has the call and may take money for it.
func TestACallLeftBeforeItsAnswerIsPaid(t *testing.T) {
	m, rt, base, agent := gate(t, "anthropic-messages")
	key := strings.TrimSpace(agent("ada", "house/big/model", 1))
	arrived, held := make(chan struct{}), make(chan struct{})
	m.answer = func(w http.ResponseWriter) { close(arrived); <-held }
	broken(t, base+"/model/house/messages", key, `{"model":"big/model","messages":[{"role":"user","content":"`+strings.Repeat("x", 400000)+`"}]}`, "", arrived)
	time.Sleep(200 * time.Millisecond)
	close(held)
	time.Sleep(200 * time.Millisecond)
	if s := spent(t, rt, "ada"); s.Calls == 0 {
		t.Errorf("a call of 400,000 bytes that reached the maker is not counted: %+v", s)
	}
}

// TestTheCallOfAStoppedHelperIsPaid: A lead stops its helper while an answer is under way. The lead pays for
// it, so that nobody gets answers for nothing with one helper after the other.
func TestTheCallOfAStoppedHelperIsPaid(t *testing.T) {
	m, rt, base, agent := gate(t, "openai-chat")
	agent("lead", "house/big/model", 1)
	_, info := rt.Get("lead")
	helper := func(name string) (key string) {
		t.Helper()
		work := filepath.Join(info.Cwd, name)
		if err := os.Mkdir(work, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, _, err := rt.SpawnFor(runtime.Caller{ID: info.AgentID, Name: "lead"}, runtime.SpawnSpec{Name: name, AgentSlug: "coder", Cwd: work, StatSheet: runtime.AgentStatSheet{ModelTier: "house/big/model"}}); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = rt.Stop(name) })
		return "Bearer " + strings.TrimSpace(credentialIn(t, work))
	}
	key := helper("one")
	arrived, held := make(chan struct{}), make(chan struct{})
	m.answer = func(w http.ResponseWriter) {
		stream(`{"choices":[{"delta":{"content":"hello"}}]}`)(w)
		close(arrived)
		<-held
		stream(`{"choices":[],"usage":{"prompt_tokens":0,"completion_tokens":500000}}`, `[DONE]`)(w) // $5
	}
	var got string
	var wg sync.WaitGroup
	wg.Go(func() { _, got = call(t, base+"/model/house/chat/completions", "Authorization", key, askBig) })
	<-arrived
	if err := rt.StopFor(runtime.Doer{Actor: "lead"}, "one"); err != nil {
		t.Fatal(err)
	}
	close(held)
	wg.Wait()
	if !strings.Contains(got, "[DONE]") {
		t.Fatalf("the answer did not come through: %q", got)
	}
	m.answer = stream(`[DONE]`)
	code, end := 0, time.Now().Add(5*time.Second)
	for key = helper("two"); code != 402 && time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		code, got = call(t, base+"/model/house/chat/completions", "Authorization", key, askBig)
	}
	if _, info := rt.Get("lead"); code != 402 || info.SpentBelow == nil || info.SpentBelow.USD < 5 {
		t.Errorf("the next helper gets %d %s, and below the lead is counted %+v", code, got, info.SpentBelow)
	}
}

// TestACallBegunBeforeTheLimit: Calls that are begun before the money is used up, and get their text after it.
func TestACallBegunBeforeTheLimit(t *testing.T) {
	m, rt, base, agent := gate(t, "openai-chat")
	key := strings.TrimSpace(agent("ada", "house/big/model", 1))
	m.answer = stream(`{"choices":[],"usage":{"prompt_tokens":0,"completion_tokens":500000}}`, `[DONE]`) // $5
	const kept = 5
	var ends []*io.PipeWriter
	codes := make(chan int, kept)
	for range kept {
		text, end := io.Pipe()
		ends = append(ends, end)
		go func() {
			req, _ := http.NewRequest(http.MethodPost, base+"/model/house/chat/completions", text)
			req.Header.Set("Authorization", "Bearer "+key)
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				codes <- 0
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			r.Body.Close()
			codes <- r.StatusCode
		}()
	}
	time.Sleep(300 * time.Millisecond)
	if code, got := call(t, base+"/model/house/chat/completions", "Authorization", "Bearer "+key, askBig); code != 200 {
		t.Fatalf("%d %s", code, got)
	}
	time.Sleep(100 * time.Millisecond)
	if code, _ := call(t, base+"/model/house/chat/completions", "Authorization", "Bearer "+key, askBig); code != 402 {
		t.Fatalf("the limit does not hold: %d", code)
	}
	passed := 0
	for _, end := range ends { // one after another, after the limit
		_, _ = io.WriteString(end, askBig)
		end.Close()
		if <-codes == 200 {
			passed++
		}
	}
	time.Sleep(100 * time.Millisecond)
	if passed > 0 {
		t.Errorf("after the 402, %d of %d kept calls reached the maker one after another; %+v of $1", passed, kept, spent(t, rt, "ada"))
	}
}

// TestCallsUnderWay: After the money is used up those under way still end, so they have a highest number.
func TestCallsUnderWay(t *testing.T) {
	m, rt, base, agent := gate(t, "openai-chat")
	key := strings.TrimSpace(agent("ada", "house/big/model", 0))
	other := strings.TrimSpace(agent("bob", "house/big/model", 0))
	m.answer = stream(`[DONE]`)
	var ends []*io.PipeWriter
	codes := make(chan int, mostModelCalls)
	for range mostModelCalls {
		text, end := io.Pipe()
		ends = append(ends, end)
		t.Cleanup(func() { _ = end.Close() })
		go func() {
			req, _ := http.NewRequest(http.MethodPost, base+"/model/house/chat/completions", text)
			req.Header.Set("Authorization", "Bearer "+key)
			r, err := http.DefaultClient.Do(req)
			if err != nil {
				codes <- 0
				return
			}
			_, _ = io.Copy(io.Discard, r.Body)
			r.Body.Close()
			codes <- r.StatusCode
		}()
	}
	ask := func(key string) int {
		code, _ := call(t, base+"/model/house/chat/completions", "Authorization", "Bearer "+key, askBig)
		return code
	}
	_, info := rt.Get("ada")
	underWay := func(want int32) {
		t.Helper()
		var is int32
		for end := time.Now().Add(20 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if n, ok := m.door.modelCalls.Load(info.AgentID); ok {
				if is = n.(*atomic.Int32).Load(); is == want {
					return
				}
			}
		}
		t.Fatalf("%d calls are under way, want %d", is, want)
	}
	underWay(mostModelCalls)
	if code := ask(key); code != 429 {
		t.Errorf("one more call gets %d", code)
	}
	if code := ask(other); code != 200 {
		t.Errorf("another agent gets %d", code)
	}
	for _, end := range ends {
		_, _ = io.WriteString(end, askBig)
		end.Close()
		if code := <-codes; code != 200 {
			t.Fatalf("one that was under way: %d", code)
		}
	}
	underWay(0)
	if code := ask(key); code != 200 {
		t.Errorf("afterwards: %d", code)
	}
}

func TestACallWithNullOptions(t *testing.T) {
	m, _, base, agent := gate(t, "openai-chat")
	key := strings.TrimSpace(agent("ada", "house/big/model", 0))
	m.answer = stream(`[DONE]`)
	req, _ := http.NewRequest(http.MethodPost, base+"/model/house/chat/completions", strings.NewReader(`{"model":"big/model","stream":true,"stream_options":null}`))
	req.Header.Set("Authorization", "Bearer "+key)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Errorf("the connection is cut: %v", err)
		return
	}
	r.Body.Close()
}

// TestNoOtherModelInTheCall: A maker can take the first of two equal fields, or a field in capitals.
func TestNoOtherModelInTheCall(t *testing.T) {
	for _, via := range []string{"openai-chat", "anthropic-messages"} {
		m, _, base, agent := gate(t, via)
		key := strings.TrimSpace(agent("ada", "house/big/model", 0))
		path := map[string]string{"openai-chat": "/chat/completions", "anthropic-messages": "/messages"}[via]
		m.answer = stream(`[DONE]`)
		for what, body := range map[string]string{
			"twice":            `{"model":"dear/model","model":"big/model","messages":[]}`,
			"in another case":  `{"model":"big/model","Model":"dear/model","messages":[]}`,
			"twice, streamed":  `{"model":"dear/model","model":"big/model","stream":true,"messages":[]}`,
			"models, streamed": `{"model":"big/model","models":["dear/model"],"stream":true,"messages":[]}`,
			"models":           `{"model":"big/model","models":["dear/model"],"messages":[]}`,
			"escaped":          `{"model":"dear/model","mod\u0065l":"big/model","messages":[]}`,
			"stream as text":   `{"model":"big/model","stream":"true","messages":[]}`,
			"service_tier":     `{"model":"big/model","service_tier":"priority","messages":[]}`,
		} {
			m.body = ""
			code, _ := call(t, base+"/model/house"+path, "Authorization", "Bearer "+key, body)
			if strings.Contains(m.body, "dear/model") || strings.Contains(m.body, `"true"`) || strings.Contains(m.body, "priority") {
				t.Errorf("%s, %s: %d, goes on as %s", via, what, code, m.body)
			}
		}
	}
}

// TestGeminiAnswersInAStream: Without alt=sse Gemini answers with one list, and nobody would read along in it.
func TestGeminiAnswersInAStream(t *testing.T) {
	m, rt, base, agent := gate(t, "gemini")
	key := strings.TrimSpace(agent("ada", "house/big/model", 0))
	m.answer = stream(`{"candidates":[],"usageMetadata":{"promptTokenCount":900,"toolUsePromptTokenCount":100,"candidatesTokenCount":10,"thoughtsTokenCount":60000}}`)
	if code, got := call(t, base+"/model/house/models/big/model:streamGenerateContent", "Authorization", "Bearer "+key, `{"contents":[]}`); code != 403 || m.path != "" {
		t.Errorf("without alt=sse: %d %s, the maker is asked for %q", code, got, m.path)
	}
	call(t, base+"/model/house/models/big/model:streamGenerateContent?alt=sse", "Authorization", "Bearer "+key, `{"contents":[],"model":"models/dear"}`)
	if s := counted(t, rt, "ada"); s.Out != 60010 || s.In != 1000 || strings.Contains(m.body, "dear") {
		t.Errorf("counted %+v, and the maker gets %s", s, m.body)
	}
}

// TestAKeyThatTheMakerRepeats: What a maker says in an error, a header or an address.
func TestAKeyThatTheMakerRepeats(t *testing.T) {
	m, _, base, agent := gate(t, "openai-chat")
	key := strings.TrimSpace(agent("ada", "house/big/model", 0))
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for what, answer := range map[string]func(w http.ResponseWriter){
		"error text": func(w http.ResponseWriter) {
			w.WriteHeader(401)
			fmt.Fprintf(w, `{"error":{"message":"Incorrect API key provided: %s"}}`, m.headers.Get("Authorization"))
		},
		"header": func(w http.ResponseWriter) { w.Header().Set("X-Request", m.headers.Get("Authorization")) },
		"redirect": func(w http.ResponseWriter) {
			w.Header().Set("Location", "/base/chat/completions?key="+realKey)
			w.WriteHeader(307)
		},
	} {
		m.answer = answer
		req, _ := http.NewRequest(http.MethodPost, base+"/model/house/chat/completions", strings.NewReader(askBig))
		req.Header.Set("Authorization", "Bearer "+key)
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if strings.Contains(string(b)+fmt.Sprint(r.Header), realKey) {
			t.Errorf("%s: %d %v %s", what, r.StatusCode, r.Header, b)
		}
	}
}

// TestTheMakerRefusesTheKey: the person hears it once, in the chat of the agent, and never the key.
func TestTheMakerRefusesTheKey(t *testing.T) {
	m, rt, base, agent := gate(t, "openai-chat")
	key := strings.TrimSpace(agent("ada", "house/big/model", 0))
	m.answer = func(w http.ResponseWriter) { w.WriteHeader(401) }
	for range 3 {
		if code, _ := call(t, base+"/model/house/chat/completions", "Authorization", "Bearer "+key, askBig); code != 401 {
			t.Errorf("the agent gets %d", code)
		}
	}
	var said []string
	for _, e := range rt.Inbox() {
		said = append(said, e.From+": "+e.Body)
	}
	if len(said) != 1 || !strings.HasPrefix(said[0], "ada: [shift] House does not accept its key (it answered 401)") || strings.Contains(said[0], realKey) {
		t.Errorf("the person reads %q", said)
	}
}

// TestTheMakerRefusesAModelThatAPersonHasJustChosen: the agent goes back to what it ran on, and the
// person reads why, once.
func TestTheMakerRefusesAModelThatAPersonHasJustChosen(t *testing.T) {
	m, rt, base, agent := gate(t, "openai-chat")
	agent("ada", "house/free", 0)
	_, was := rt.Get("ada")
	go rt.FollowShifts(t.Context())
	to := runtime.Onto{Choice: runtime.Choice{Program: "coder", Model: "house/big/model"}}
	if err := rt.ContinueWith("ada", to, false); err != nil {
		t.Fatal(err)
	}
	for limit := time.Now().Add(20 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		if err := rt.HandOver(runtime.Caller{ID: was.AgentID, Name: "ada"}, "Go on in page.go."); err == nil {
			break
		} else if time.Now().After(limit) {
			t.Fatal(err)
		}
	}
	runsOn := func(model string, not string) *runtime.SessionInfo {
		t.Helper()
		for limit := time.Now().Add(20 * time.Second); time.Now().Before(limit); time.Sleep(20 * time.Millisecond) {
			if _, info := rt.Get("ada"); info != nil && info.ID != not && !info.Exited && info.StatSheet.ModelTier == model {
				return info
			}
		}
		t.Fatalf("it does not run on %s", model)
		return nil
	}
	next := runsOn("house/big/model", was.ID)
	m.answer = func(w http.ResponseWriter) { w.WriteHeader(401) }
	if code, _ := call(t, base+"/model/house/chat/completions", "Authorization", "Bearer "+strings.TrimSpace(credentialIn(t, next.Cwd)), askBig); code != 401 {
		t.Errorf("the agent gets %d", code)
	}
	runsOn("house/free", next.ID)
	var said []string
	for _, e := range rt.Inbox() {
		said = append(said, e.From+": "+e.Body)
	}
	if len(said) != 2 || !strings.HasPrefix(said[0], "ada: [shift] Goes on as big/model now. This model costs per use.") ||
		said[1] != "ada: [shift] big/model did not start: its source does not let Agenity in any more. It goes on as before, on free." {
		t.Errorf("the person reads %q", said)
	}
}

// TestNoWayAroundTheCall: Paths, hosts, an upgrade, methods: none reaches the maker, or only as the one call.
func TestNoWayAroundTheCall(t *testing.T) {
	m, _, base, agent := gate(t, "openai-chat")
	key := strings.TrimSpace(agent("ada", "house/big/model", 0))
	m.answer = stream(`[DONE]`)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, c := range []struct{ method, path string }{
		{"POST", "/model/house/../models"}, {"POST", "/model/house/%2e%2e/models"}, {"POST", "/model/house/chat%2f..%2f..%2fmodels"},
		{"POST", "/model/house/chat/completions/../../files"}, {"POST", "/model/house//chat/completions"}, {"POST", "/model/house/chat/completions%3fx=1"},
		{"POST", "/model/house%2fchat/completions"}, {"POST", "/model/openai/chat/completions"}, {"POST", "/model//chat/completions"},
		{"GET", "/model/house/chat/completions"}, {"DELETE", "/model/house/chat/completions"}, {"CONNECT", "/model/house/chat/completions"},
		{"POST", "/model/house/chat/completions?key=1&alt=sse&alt=x"}, {"POST", "/model/house/chat/completions"},
	} {
		m.path, m.headers = "", nil
		req, err := http.NewRequest(c.method, base+c.path, strings.NewReader(askBig))
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "evil.example"
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Connection", "Upgrade")
		req.Header.Set("Upgrade", "websocket")
		req.Header.Set("X-HTTP-Method-Override", "GET")
		req.Header.Set("Content-Encoding", "gzip")
		r, err := client.Do(req)
		code := 0
		if err == nil {
			code = r.StatusCode
			r.Body.Close()
		}
		t.Logf("%s %s: %d %v, the maker sees %q %v", c.method, c.path, code, err, m.path, m.headers)
		if m.path != "" && m.path != "/base/chat/completions" && m.path != "/base/chat/completions?alt=sse" {
			t.Errorf("%s %s reaches %s", c.method, c.path, m.path)
		}
		if m.headers.Get("Upgrade") != "" || m.headers.Get("X-Http-Method-Override") != "" || m.headers.Get("Content-Encoding") != "" {
			t.Errorf("headers go on: %v", m.headers)
		}
	}
}

func TestManyCallsAtOnce(t *testing.T) {
	_, rt, base, agent := gate(t, "openai-chat")
	// A maker without fields of its own, so that a race is one of the daemon.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		stream(`{"choices":[{"delta":{"content":"hello"}}]}`, `{"choices":[],"usage":{"prompt_tokens":3,"completion_tokens":10}}`, `[DONE]`)(w)
	}))
	t.Cleanup(srv.Close)
	house := "version: agenity.org/v1\nkind: provider\nid: house\nname: House\naccount: house-api\nenv: HOUSE_KEY\noffers: {openai-chat: \"" + srv.URL + "/base\"}\nmodels: [{id: big/model, price: {in: 1, cached: 0.1, out: 10}}]\n"
	if err := os.WriteFile(filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "house.yaml"), []byte(house), 0o600); err != nil {
		t.Fatal(err)
	}
	register.Changed()
	key := strings.TrimSpace(agent("ada", "house/big/model", 0))
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 5 {
				if code, got := call(t, base+"/model/house/chat/completions", "Authorization", "Bearer "+key, askBig); code != 200 {
					t.Errorf("%d %s", code, got)
				}
				for _, info := range rt.List() {
					_ = fmt.Sprintf("%+v", info.Spent)
				}
			}
		})
	}
	wg.Wait()
	time.Sleep(200 * time.Millisecond)
	if s := spent(t, rt, "ada"); s.Calls != 40 || s.Out != 400 {
		t.Errorf("40 calls at once are counted as %+v", s)
	}
}
