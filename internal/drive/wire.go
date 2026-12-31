package drive

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// What Agenity needs of the Agent Client Protocol, version 1. Nothing outside of this file and of
// acp.go knows it.

// message is each line that a program says: a call, news, or the answer to a call of ours.
type message struct {
	ID     json.RawMessage `json:"id"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
	Result json.RawMessage `json:"result"`
	Error  *wireError      `json:"error"`
}

type wireError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// call is what Agenity asks. Its ID is a word of ours, so an answer finds its question also after
// a restart of Agenity.
func call(id, method string, params any) []byte {
	return line(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
}

func news(method string, params any) []byte {
	return line(map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func reply(id json.RawMessage, result any) []byte {
	return line(map[string]any{"jsonrpc": "2.0", "id": id, "result": result})
}

func refuse(id json.RawMessage, method string) []byte {
	return line(map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": noSuchMethod, "message": "Method not found: " + method}})
}

func line(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil { // only maps and strings of ours get here
		panic(err)
	}
	return b
}

func textBlock(text string) []any { return []any{map[string]any{"type": "text", "text": text}} }

type initialized struct {
	Version      int `json:"protocolVersion"`
	Capabilities struct {
		Load    bool `json:"loadSession"`
		Session struct {
			Resume *struct{} `json:"resume"`
		} `json:"sessionCapabilities"`
	} `json:"agentCapabilities"`
	Agent struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"agentInfo"`
	Meta struct {
		Steering struct {
			Supported bool `json:"supported"`
		} `json:"steering"`
	} `json:"_meta"`
}

type opened struct {
	Session string `json:"sessionId"`
	Options []struct {
		ID       string `json:"id"`
		Category string `json:"category"`
		Current  any    `json:"currentValue"`
	} `json:"configOptions"`
}

type prompted struct {
	Reason string `json:"stopReason"`
	Usage  *struct {
		In      int64 `json:"inputTokens"`
		Out     int64 `json:"outputTokens"`
		Cached  int64 `json:"cachedReadTokens"`
		Thought int64 `json:"thoughtTokens"`
		Total   int64 `json:"totalTokens"`
	} `json:"usage"`
}

type updated struct {
	Session string `json:"sessionId"`
	Update  update `json:"update"`
}

type update struct {
	Kind      string          `json:"sessionUpdate"`
	Message   string          `json:"messageId"`
	Content   json.RawMessage `json:"content"`
	Call      string          `json:"toolCallId"`
	Name      string          `json:"name"`
	Title     string          `json:"title"`
	Tool      string          `json:"kind"`
	Status    string          `json:"status"`
	Input     json.RawMessage `json:"rawInput"`
	Output    json.RawMessage `json:"rawOutput"`
	Locations []struct {
		Path string `json:"path"`
	} `json:"locations"`
	Entries []struct {
		Content string `json:"content"`
		Status  string `json:"status"`
	} `json:"entries"`
	Used int64 `json:"used"`
	Size int64 `json:"size"`
	Cost struct {
		Amount float64 `json:"amount"`
	} `json:"cost"`
	Meta map[string]json.RawMessage `json:"_meta"`
}

type permission struct {
	Session string    `json:"sessionId"`
	Tool    update    `json:"toolCall"`
	Options []offered `json:"options"`
}

type offered struct {
	ID   string `json:"optionId"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

const (
	askingFor = "session/request_permission"
	allowOnce = "allow_once"
)

// replyTo names the answer to a question, so that the carrier gives it once.
func replyTo(question json.RawMessage) string {
	return "reply:" + strings.Join(strings.Fields(string(question)), "_")
}

// answerTo takes one of the options of a question, or none.
func answerTo(question json.RawMessage, option string) []byte {
	outcome := map[string]any{"outcome": "cancelled"}
	if option != "" {
		outcome = map[string]any{"outcome": "selected", "optionId": option}
	}
	return reply(question, map[string]any{"outcome": outcome})
}

// retrying is what OpenCode says while it waits to ask its model again. nil means that it goes on.
type retrying struct {
	At    time.Time `json:"nextRetryAt"`
	Error struct {
		Message string `json:"message"`
		Status  int    `json:"status"`
	} `json:"error"`
}

const retryOfOpenCode = "opencode/retry"

// fits decodes what a program says. A field of another kind than ours is left out, and the rest counts.
func fits(b []byte, v any) bool {
	err := json.Unmarshal(b, v)
	return err == nil || errors.As(err, new(*json.UnmarshalTypeError))
}

// clean is a text as both kinds of databases take it.
func clean(s string) string {
	if strings.IndexByte(s, 0) < 0 && utf8.ValidString(s) {
		return s
	}
	return strings.ReplaceAll(strings.ToValidUTF8(s, "\uFFFD"), "\x00", "\u2400")
}

const (
	mostOutput = 32 << 10 // of what a tool gives out
	mostField  = 4 << 10  // of one text in what it gets
	mostTitle  = 500
)

// blockText is the text of a piece of content. Of a picture and the like it says what it is.
func blockText(raw json.RawMessage) string {
	var b struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		Resource struct {
			Text string `json:"text"`
			URI  string `json:"uri"`
		} `json:"resource"`
		URI string `json:"uri"`
	}
	if !fits(raw, &b) {
		return ""
	}
	switch b.Type {
	case "text", "":
		return clean(b.Text)
	case "resource":
		return clean(b.Resource.Text)
	case "resource_link":
		return clean(b.URI)
	}
	return "[" + clean(b.Type) + "]"
}

// outputText is what a tool gave out: how it begins and ends when it is long, and its whole size.
func outputText(raw json.RawMessage) (text string, size int) {
	var parts []struct {
		Type    string          `json:"type"`
		Content json.RawMessage `json:"content"`
		Path    string          `json:"path"`
	}
	if len(raw) == 0 || !fits(raw, &parts) {
		return "", 0
	}
	var all []string
	for _, p := range parts {
		switch p.Type {
		case "content":
			all = append(all, blockText(p.Content))
		case "diff":
			all = append(all, "changed "+clean(p.Path))
		}
	}
	text = strings.Join(all, "\n")
	return shorten(text, mostOutput), len(text)
}

func shorten(s string, most int) string {
	if len(s) <= most {
		return s
	}
	from, to := most*2/3, len(s)-most/3
	for from > 0 && !utf8.RuneStart(s[from]) {
		from--
	}
	for to < len(s) && !utf8.RuneStart(s[to]) {
		to++
	}
	return fmt.Sprintf("%s\n… %d bytes are left out …\n%s", s[:from], to-from, s[to:])
}

// input is what a tool gets, with its long texts made short.
func input(raw json.RawMessage) json.RawMessage {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) || bytes.Equal(raw, []byte("{}")) {
		return nil
	}
	var v any
	if json.Unmarshal(raw, &v) != nil {
		return nil
	}
	b, err := json.Marshal(shortValue(v))
	if err != nil {
		return nil
	}
	if len(b) > 2*mostOutput { // very many short ones
		b, _ = json.Marshal(shorten(string(b), mostOutput))
	}
	return b
}

func shortValue(v any) any {
	switch v := v.(type) {
	case string:
		return shorten(clean(v), mostField)
	case []any:
		for i := range v {
			v[i] = shortValue(v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = shortValue(v[k])
		}
	}
	return v
}

func (u update) tool() ToolData {
	d := ToolData{Name: clean(u.Name), Kind: clean(u.Tool), Title: shorten(clean(u.Title), mostTitle), Input: input(u.Input)}
	for _, l := range u.Locations {
		if p := clean(l.Path); p != "" && !slices.Contains(d.Paths, p) && len(d.Paths) < 20 {
			d.Paths = append(d.Paths, p)
		}
	}
	return d
}

// with is what is known of a call after the program has said more about it.
func (d ToolData) with(more ToolData) ToolData {
	if more.Name != "" {
		d.Name = more.Name
	}
	if more.Kind != "" {
		d.Kind = more.Kind
	}
	if more.Title != "" {
		d.Title = more.Title
	}
	if more.Input != nil {
		d.Input = more.Input
	}
	if more.Paths != nil {
		d.Paths = more.Paths
	}
	return d
}

// busy is whether the program did not take a message because a turn runs. OpenCode begins one by itself when a helper is done.
func (e *wireError) busy() bool {
	return strings.Contains(e.Message, "already has an active ACP prompt")
}

// Numbers of faults that say what is wrong when the words do not.
const (
	codeSignIn = -32000 // auth_required, of the protocol
	codeQuota  = -32003 // of OpenCode

	noSuchMethod = -32601 // of JSON-RPC
)

// failure says what kind of fault it was.
func (e *wireError) failure() (FailedData, string) {
	var d struct {
		Status  int     `json:"status"`
		After   float64 `json:"retryAfterMs"`
		Name    string  `json:"errorName"`
		Message string  `json:"message"`
	}
	_ = fits(e.Data, &d)
	text := clean(e.Message)
	if d.Message != "" && !strings.Contains(text, d.Message) {
		text += ": " + clean(d.Message)
	}
	class := classOf(d.Status, d.Name+" "+text)
	switch {
	case class != OfUs:
	case e.Code == codeSignIn:
		class = OfSignIn
	case e.Code == codeQuota:
		class = OfLimit
	}
	return FailedData{Class: class, Status: d.Status, After: time.Duration(d.After) * time.Millisecond}, shorten(text, mostField)
}

func classOf(status int, words string) string {
	words = strings.ToLower(words)
	has := func(any ...string) bool {
		return slices.ContainsFunc(any, func(w string) bool { return strings.Contains(words, w) })
	}
	switch {
	case has("context_length", "contextoverflow", "context window", "prompt is too long", "maximum context"):
		return OfRoom
	case status == 429, status == 402, has("rate limit", "ratelimit", "quota", "usage limit", "insufficient balance"):
		return OfLimit
	case status == 401, status == 403, has("unauthorized", "authentication", "auth_required", "providerauth"):
		return OfSignIn
	case status == 404, has("model not found", "modelnotfound", "invalidmodel"):
		return OfModel
	case status >= 500, has("overloaded", "service unavailable", "timeout", "econnreset", "econnrefused", "network"):
		return OfMaker
	}
	return OfUs
}

// reasonOf is the end of a turn in our words.
func reasonOf(stop string) string {
	switch stop {
	case "end_turn":
		return Done
	case "cancelled":
		return Cancelled
	case "refusal":
		return Refused
	case "max_tokens", "max_turn_requests":
		return Longest
	}
	return Done // it has ended, and that is what the word stands for
}
