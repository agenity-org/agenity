package mcpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/runtime"
)

// maxModelCall is the longest call of a model that is passed on. A long conversation with
// pictures has some megabytes.
const maxModelCall = 64 << 20

// mostModelCalls is how many calls an agent can have under way at the same time. When its
// money is used up, those still end, so they must not be any number.
const mostModelCalls = 32

// handleModel passes the calls of an agent on to its model: /model/<provider>/<path>. The
// agent shows its own credential; the key of the account is put in here. Only the calls that
// ask a model for an answer go through, because the key opens more than that.
func (s *Server) handleModel(w http.ResponseWriter, r *http.Request) {
	for _, h := range []string{"X-Api-Key", "X-Goog-Api-Key"} { // where the kits of the makers put it
		if key := r.Header.Get(h); key != "" && r.Header.Get("Authorization") == "" {
			r.Header.Set("Authorization", "Bearer "+key)
		}
	}
	by, ok := s.caller(r, "")
	if !ok || !by.agent {
		refuseModel(w, http.StatusUnauthorized, "no_agent", errNoCaller)
		return
	}
	n, _ := s.modelCalls.LoadOrStore(by.ID, new(atomic.Int32))
	underWay := n.(*atomic.Int32)
	defer underWay.Add(-1)
	if underWay.Add(1) > mostModelCalls {
		refuseModel(w, http.StatusTooManyRequests, "too_many_calls", fmt.Sprintf("%d calls are under way already. Try it again when one of them has ended", mostModelCalls))
		return
	}
	// All of the call first: the money is looked at when it goes on, not when it was begun.
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxModelCall))
	if err != nil {
		refuseModel(w, http.StatusRequestEntityTooLarge, "too_long", "the call is too long: "+err.Error())
		return
	}
	provider, rest, _ := strings.Cut(strings.TrimPrefix(r.URL.Path, "/model/"), "/")
	call, err := s.rt.ModelFor(by.Caller, provider)
	switch {
	case errors.Is(err, runtime.ErrSpent):
		refuseModel(w, http.StatusPaymentRequired, "money_used_up", err.Error())
		return
	case err != nil:
		refuseModel(w, http.StatusForbidden, "not_allowed", err.Error())
		return
	}
	long := len(body)
	streamed := r.URL.Query().Get("alt") == "sse" // Gemini's word for it
	if body, err = askedOf(call, r.Method, rest, streamed, body); err != nil {
		refuseModel(w, http.StatusForbidden, "not_allowed", err.Error())
		return
	}
	to, err := url.Parse(call.Address)
	if err != nil {
		refuseModel(w, http.StatusBadGateway, "no_address", "the address of the source of models cannot be read")
		return
	}
	to.Path = strings.TrimRight(to.Path, "/") + "/" + rest
	if streamed {
		to.RawQuery = "alt=sse"
	}
	var arrived atomic.Bool // the maker has the whole call, and may take money for it
	r = r.WithContext(httptrace.WithClientTrace(r.Context(), &httptrace.ClientTrace{WroteRequest: func(i httptrace.WroteRequestInfo) { arrived.Store(i.Err == nil) }}))
	(&httputil.ReverseProxy{
		FlushInterval: -1,
		Rewrite: func(p *httputil.ProxyRequest) {
			p.Out.URL, p.Out.Host = to, to.Host
			p.Out.Header = http.Header{}
			for _, h := range []string{"Content-Type", "Accept", "User-Agent", "Anthropic-Version", "Anthropic-Beta"} {
				if v := p.In.Header.Values(h); len(v) > 0 {
					p.Out.Header[h] = v
				}
			}
			switch call.Via {
			case register.AnthropicMessages:
				p.Out.Header.Set("X-Api-Key", call.Key)
			case register.Gemini:
				p.Out.Header.Set("X-Goog-Api-Key", call.Key)
			default:
				p.Out.Header.Set("Authorization", "Bearer "+call.Key)
			}
			p.Out.Body, p.Out.ContentLength = io.NopCloser(bytes.NewReader(body)), int64(len(body))
		},
		ModifyResponse: func(a *http.Response) error {
			a.Header.Del("Set-Cookie")
			a.Header.Del("Location")
			for _, values := range a.Header {
				for i := range values {
					values[i] = withoutKey(values[i], call.Key)
				}
			}
			if a.StatusCode < 300 {
				a.Body = &meter{from: a.Body, stream: strings.Contains(a.Header.Get("Content-Type"), "event-stream"), asked: long, done: func(used runtime.Spent) { s.rt.CountModel(call, used) }}
				return nil
			}
			why, _ := io.ReadAll(io.LimitReader(a.Body, 1<<20)) // some repeat the key that they do not take
			_ = a.Body.Close()
			answered := a.StatusCode
			if status := call.Means(answered, why); status != answered {
				a.StatusCode, a.Status = status, strconv.Itoa(status)+" "+http.StatusText(status)
			}
			if a.StatusCode == http.StatusTooManyRequests {
				s.rt.PlanIsFull(by.ID)
			}
			if goesBack := s.rt.RefusedModel(by.ID, a.StatusCode); !goesBack && (a.StatusCode == http.StatusUnauthorized || a.StatusCode == http.StatusForbidden) {
				s.rt.KeyRefused(call, answered)
			}
			told := withoutKey(string(why), call.Key)
			a.Body, a.ContentLength = io.NopCloser(strings.NewReader(told)), int64(len(told))
			a.Header.Set("Content-Length", strconv.Itoa(len(told)))
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			if arrived.Load() {
				s.rt.CountModel(call, runtime.Spent{In: int64(long / 4), Guessed: 1})
			}
			refuseModel(w, http.StatusBadGateway, "no_answer", "the source of models does not answer: "+withoutKey(err.Error(), call.Key))
		},
	}).ServeHTTP(w, r)
}

func withoutKey(text, key string) string { return strings.ReplaceAll(text, key, "(key)") }

// refuseModel answers in the form in which every kit reads an error.
func refuseModel(w http.ResponseWriter, status int, code, why string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"type": "error", "error": map[string]any{"type": code, "code": code, "message": "Agenity: " + why}})
}

// otherPrice are the fields with which a call gets another model, or the same one at another
// price than that of the register, and usualPrice what may stand there.
var (
	otherPrice = []string{"models", "route", "provider", "plugins", "speed", "service_tier", "serviceTier"}
	usualPrice = []string{`"auto"`, `"default"`, `"standard"`, `"standard_only"`, `"flex"`, `null`}
)

// askedOf is the call as it goes on, or why it does not: it has to ask the model of the agent
// for an answer, at the price that is counted. It is written anew, because a maker can read a
// field that stands there twice in another way than we do. A streamed answer says how much it
// was only when it is asked to.
func askedOf(c runtime.ModelCall, method, rest string, streamed bool, body []byte) ([]byte, error) {
	other := fmt.Errorf("only calls of the model %s go through here", c.Model.ID)
	if method != http.MethodPost || rest != path.Clean(rest) {
		return nil, other
	}
	var asked map[string]json.RawMessage
	if err := json.Unmarshal(body, &asked); err != nil || asked == nil {
		return nil, errors.New("the call is no JSON object")
	}
	for name, value := range asked {
		for _, ours := range []string{"model", "stream"} {
			if name != ours && strings.EqualFold(name, ours) {
				return nil, fmt.Errorf("the field %q of the call is written %q", ours, name)
			}
		}
		if slices.ContainsFunc(otherPrice, func(o string) bool { return strings.EqualFold(o, name) }) && !slices.Contains(usualPrice, string(value)) {
			return nil, fmt.Errorf("the field %q of the call does not go through here: with it the answer can come from another model or cost more", name)
		}
	}
	if c.Via == register.Gemini { // the model stands in the address
		delete(asked, "model")
		switch rest {
		case "models/" + c.Model.ID + ":generateContent":
		case "models/" + c.Model.ID + ":streamGenerateContent":
			if !streamed {
				return nil, errors.New("a streamed answer is asked for with ?alt=sse")
			}
		default:
			return nil, other
		}
		return json.Marshal(asked)
	}
	var model string
	var stream bool
	_ = json.Unmarshal(asked["model"], &model)
	if s := asked["stream"]; s != nil && json.Unmarshal(s, &stream) != nil {
		return nil, errors.New("the field \"stream\" of the call is neither true nor false")
	}
	if want := map[string]string{register.AnthropicMessages: "messages", register.OpenAIChat: "chat/completions"}[c.Via]; rest != want || model != c.Model.ID {
		return nil, other
	}
	if c.Via == register.OpenAIChat && stream {
		var options map[string]any
		_ = json.Unmarshal(asked["stream_options"], &options)
		if options == nil { // also after null
			options = map[string]any{}
		}
		options["include_usage"] = true
		asked["stream_options"], _ = json.Marshal(options)
	}
	return json.Marshal(asked)
}

// meter reads along in an answer and says at its end how many tokens it was. When the answer
// did not say it, because it says nothing or somebody left before, that is guessed from the
// text that came, so that it is not free.
type meter struct {
	from   io.ReadCloser
	stream bool
	asked  int // the length of the call
	done   func(runtime.Spent)

	rest []byte // what is not a whole line yet; without a stream all of it
	said int    // the length of the answer
	text int    // that of the words in it
	told bool   // it said how much it was
	used runtime.Spent
}

func (m *meter) Read(p []byte) (int, error) {
	n, err := m.from.Read(p)
	m.said += n
	m.rest = append(m.rest, p[:n]...)
	for m.stream {
		line, rest, whole := bytes.Cut(m.rest, []byte("\n"))
		if !whole {
			break
		}
		m.read(line)
		m.rest = rest
	}
	if len(m.rest) > maxModelCall {
		m.rest = nil
	}
	if err != nil {
		m.end()
	}
	return n, err
}

func (m *meter) Close() error {
	m.end()
	return m.from.Close()
}

func (m *meter) end() {
	if m.done == nil {
		return
	}
	m.read(m.rest)
	if !m.told {
		words := m.text
		if words == 0 {
			words = m.said
		}
		m.used.Out, m.used.Guessed = max(m.used.Out, int64(words/4)), 1
		if m.used.In == 0 {
			m.used.In = int64(m.asked / 4)
		}
	}
	m.done(m.used)
	m.done = nil
}

// used are the words of the three interfaces for the tokens of an answer.
type used struct {
	Prompt     int64 `json:"prompt_tokens"`
	Completion int64 `json:"completion_tokens"`
	Details    struct {
		Cached int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	Hit int64 `json:"prompt_cache_hit_tokens"` // what one maker calls it

	Input      int64 `json:"input_tokens"` // without the next two
	CacheRead  int64 `json:"cache_read_input_tokens"`
	CacheWrite int64 `json:"cache_creation_input_tokens"`
	Output     int64 `json:"output_tokens"`
}

// wordsIn is the length of what a model says in an event: its words, its thoughts, and what
// it writes to its tools.
func wordsIn(event any) (n int) {
	switch e := event.(type) {
	case []any:
		for _, one := range e {
			n += wordsIn(one)
		}
	case map[string]any:
		for name, one := range e {
			if s, ok := one.(string); ok && slices.Contains([]string{"content", "text", "reasoning_content", "reasoning", "thinking", "partial_json", "arguments"}, name) {
				n += len(s)
			} else {
				n += wordsIn(one)
			}
		}
	}
	return n
}

func (m *meter) read(line []byte) {
	line = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(line), []byte("data:")))
	if len(line) == 0 || line[0] != '{' {
		return
	}
	var a struct {
		Usage   *used `json:"usage"`
		Message struct {
			Usage *used `json:"usage"` // the first event of a stream of register.AnthropicMessages
		} `json:"message"`
		Metadata *struct {
			Prompt   int64 `json:"promptTokenCount"`
			Cached   int64 `json:"cachedContentTokenCount"`
			Tools    int64 `json:"toolUsePromptTokenCount"`
			Answer   int64 `json:"candidatesTokenCount"`
			Thoughts int64 `json:"thoughtsTokenCount"`
		} `json:"usageMetadata"`
	}
	var event any
	if json.Unmarshal(line, &a) != nil || json.Unmarshal(line, &event) != nil {
		return
	}
	m.text += wordsIn(event)
	// Each event says how much it is until then, and leaves out what it said before.
	for _, u := range []*used{a.Message.Usage, a.Usage} {
		if u != nil {
			m.used.In = max(m.used.In, u.Prompt, u.Input+u.CacheRead+u.CacheWrite)
			m.used.Cached = max(m.used.Cached, u.Details.Cached, u.Hit, u.CacheRead)
			m.used.Written = max(m.used.Written, u.CacheWrite)
			m.used.Out = max(m.used.Out, u.Completion, u.Output)
		}
	}
	if u := a.Usage; u != nil { // that of the first event says nothing about the answer
		m.told = m.told || u.Completion+u.Output > 0
	}
	if u := a.Metadata; u != nil {
		m.used.In, m.used.Cached, m.used.Out = max(m.used.In, u.Prompt+u.Tools), max(m.used.Cached, u.Cached), max(m.used.Out, u.Answer+u.Thoughts)
		m.told = m.told || u.Answer+u.Thoughts > 0
	}
}
