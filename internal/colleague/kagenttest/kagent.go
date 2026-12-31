// Package kagenttest is a stand-in for the A2A gateway of kagent, for tests. It does what the source of kagent v1.1.1
// does (go/core/internal/a2agateway and docs/architecture/a2a-transports.md): the card below the address of the agent,
// A2A 1.0 and nothing else, one task for one messageId however often it comes, and a refusal when the words are others.
package kagenttest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Kagent has one agent, "team/reader".
type Kagent struct {
	URL string // of the agent
	Key string // its bearer token, "" for the insecure mode that is the usual one

	mu        sync.Mutex
	answers   func(text string) (state, words string) // state "" lets it work on
	tasks     []*Task
	NotTaken  int    // so many sends are not accepted yet
	Silent    int    // so many are accepted, and whoever sent them does not hear it
	PublicURL string // what the card says, when that is another one
	Brings    []any  // artifacts that come with the words of a task that is done
}

// Task is one that it has.
type Task struct {
	ID, Message, Text, State, Words string
	Sent                            int // how often it came
}

const path = "/agents/team/reader"

// New is one whose agent answers with these words, or works on while the state is "".
func New(t *testing.T, answers func(text string) (state, words string)) *Kagent {
	k := &Kagent{answers: answers}
	srv := httptest.NewServer(k)
	t.Cleanup(srv.Close)
	k.URL = srv.URL + path
	return k
}

// Tasks are all that it has.
func (k *Kagent) Tasks() (all []Task) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, t := range k.tasks {
		all = append(all, *t)
	}
	return all
}

// Answers changes what it answers from now on, also to a task that it works on.
func (k *Kagent) Answers(how func(text string) (state, words string)) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.answers = how
}

func (k *Kagent) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.Key != "" && r.Header.Get("Authorization") != "Bearer "+k.Key {
		http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	switch {
	case r.Method == http.MethodGet && r.URL.Path == path+"/.well-known/agent-card.json":
		at := k.URL
		if k.PublicURL != "" {
			at = k.PublicURL
		}
		fmt.Fprintf(w, `{"name":"reader","description":"reader","version":"1","capabilities":{"streaming":true,"pushNotifications":true},"defaultInputModes":["text"],"defaultOutputModes":["text"],"skills":[],
			"supportedInterfaces":[{"url":%q,"protocolBinding":"JSONRPC","protocolVersion":"1.0"},{"url":"kagent:8083","protocolBinding":"GRPC","tenant":"team/reader","protocolVersion":"1.0"}]}`, at)
	case r.Method == http.MethodPost && strings.TrimSuffix(r.URL.Path, "/") == path:
		k.rpc(w, r)
	default:
		http.NotFound(w, r)
	}
}

func (k *Kagent) rpc(w http.ResponseWriter, r *http.Request) {
	var q struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      json.RawMessage `json:"id"`
		Method  string          `json:"method"`
		Params  struct {
			ID            string `json:"id"`
			HistoryLength *int   `json:"historyLength"`
			Message       *struct {
				ID    string              `json:"messageId"`
				Role  string              `json:"role"`
				Parts []map[string]string `json:"parts"`
			} `json:"message"`
			Configuration *struct {
				ReturnImmediately   bool     `json:"returnImmediately"`
				AcceptedOutputModes []string `json:"acceptedOutputModes"`
			} `json:"configuration"`
		} `json:"params"`
	}
	says := func(result any) {
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "result": result})
	}
	no := func(code int, words, reason string) {
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": q.ID, "error": map[string]any{"code": code, "message": words,
			"data": []any{map[string]any{"@type": "type.googleapis.com/google.rpc.ErrorInfo", "reason": reason, "domain": "kagent.dev", "metadata": map[string]string{"reason": reason}}}}})
	}
	from := json.NewDecoder(r.Body)
	from.DisallowUnknownFields()
	if err := from.Decode(&q); err != nil || q.JSONRPC != "2.0" {
		no(-32600, fmt.Sprintf("invalid request: %v", err), "INVALID_REQUEST")
		return
	}
	if r.Header.Get("A2A-Version") != "1.0" {
		no(-32009, "version not supported", "VERSION_NOT_SUPPORTED")
		return
	}
	var is *Task
	for _, t := range k.tasks {
		if t.ID == q.Params.ID {
			is = t
		}
	}
	switch m := q.Params.Message; {
	case q.Method == "SendMessage" && (m == nil || m.ID == "" || m.Role != "ROLE_USER" || len(m.Parts) != 1 || m.Parts[0]["text"] == ""):
		no(-32602, "invalid params", "INVALID_PARAMS")
		return
	case q.Method == "SendMessage" && k.NotTaken > 0:
		k.NotTaken--
		no(-32603, "the session is busy", "KAGENT_SEND_NOT_ACCEPTED")
		return
	case q.Method == "SendMessage":
		for _, t := range k.tasks {
			if t.Message == m.ID {
				is = t
			}
		}
		if is == nil {
			is = &Task{ID: fmt.Sprintf("task-%d", len(k.tasks)+1), Message: m.ID, Text: m.Parts[0]["text"], State: "WORKING"}
			k.tasks = append(k.tasks, is)
		} else if is.Text != m.Parts[0]["text"] {
			no(-32600, "messageId was used with different content", "INVALID_REQUEST")
			return
		}
		is.Sent++
		if k.Silent > 0 {
			k.Silent--
			k.mu.Unlock()
			<-r.Context().Done()
			k.mu.Lock()
			return
		}
	case is == nil:
		no(-32001, "task not found", "TASK_NOT_FOUND")
		return
	case q.Method == "CancelTask":
		is.State = "CANCELED"
	case q.Method != "GetTask":
		no(-32601, "method not found", "METHOD_NOT_FOUND")
		return
	}
	if state, words := k.answers(is.Text); is.State == "WORKING" && state != "" && q.Method == "GetTask" {
		is.State, is.Words = state, words
	}
	task := map[string]any{"id": is.ID, "contextId": "session-" + is.ID, "status": map[string]any{"state": "TASK_STATE_" + is.State}}
	part := []map[string]any{{"text": is.Words}}
	switch {
	case is.Words == "":
	case is.State == "COMPLETED":
		task["artifacts"] = append([]any{map[string]any{"artifactId": "a", "parts": part}}, k.Brings...)
	default:
		task["status"] = map[string]any{"state": "TASK_STATE_" + is.State, "message": map[string]any{"messageId": "m", "role": "ROLE_AGENT", "parts": part}}
	}
	if q.Method == "SendMessage" {
		says(map[string]any{"task": task})
		return
	}
	says(task)
}
