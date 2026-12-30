package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/runtime"
)

// Agenity itself on a model that is paid by use: it uses its own tools and no others, says its last
// words, and ends when the money of the day is used up. The key is in no error.
func TestAgenityItselfOnAModelPaidByUse(t *testing.T) {
	var asked []map[string]any
	next, refuses := []string{}, "no room for "+realKey
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Header.Get("Authorization") != "Bearer "+realKey {
			t.Errorf("it asks %s with %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		var q map[string]any
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &q)
		asked = append(asked, q)
		if len(next) == 0 {
			http.Error(w, refuses, http.StatusTooManyRequests)
			return
		}
		fmt.Fprint(w, next[0])
		next = next[1:]
	}))
	defer srv.Close()
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	t.Setenv("HOUSE_KEY", realKey)
	if err := os.WriteFile(filepath.Join(dir, "house.yaml"), []byte("version: agenity.org/v1\nkind: provider\nid: house\nname: House\naccount: house-api\nenv: HOUSE_KEY\nusd_per_day: 1\n"+
		"offers: {openai-chat: \""+srv.URL+"/v1\"}\nmodels: [{id: quick, speaks: true, price: {in: 1, out: 10}}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, n := New(newRuntime(t)), notes{make(chan string, 9)}
	s.SetItself(n)
	says := func(content string, calls ...string) string {
		message := map[string]any{"role": "assistant", "content": content, "reasoning_content": "hm"}
		if content == "" {
			message["content"] = nil
		}
		var all []any
		for i, c := range calls {
			name, args, _ := strings.Cut(c, " ")
			all = append(all, map[string]any{"id": fmt.Sprint("c", i), "type": "function", "function": map[string]any{"name": name, "arguments": args}})
		}
		if all != nil {
			message["tool_calls"] = all
		}
		b, _ := json.Marshal(map[string]any{"choices": []any{map[string]any{"message": message}}, "usage": map[string]any{"prompt_tokens": 1000, "completion_tokens": 100}})
		return string(b)
	}
	answer := func(ctx context.Context) (string, error) {
		return s.AnswersInstead(ctx, "Who you are", "[the person] Tell the shop")
	}

	next = []string{says("", "projects {}", `pass_on {"to":"@ann","text":"Sell socks.","quote":"Tell the shop"}`, `delete_agent {"name":"ann"}`), says("<think>so</think>\nI have told ann.")}
	if words, err := answer(t.Context()); words != "I have told ann." || err != nil {
		t.Fatalf("it says %q, %v", words, err)
	}
	if a, b := <-n.asked, <-n.asked; a != "projects" || b != "pass_on|ann|Sell socks.|Tell the shop" || len(n.asked) != 0 {
		t.Errorf("it has used %s and %s, and %d more", a, b, len(n.asked))
	}
	first, second := asked[0], asked[1]
	talk := first["messages"].([]any)
	if first["model"] != "quick" || len(talk) != 2 || talk[0].(map[string]any)["content"] != "Who you are" || talk[1].(map[string]any)["content"] != "[the person] Tell the shop" {
		t.Errorf("it is asked %v", first)
	}
	var tools []string
	for _, one := range first["tools"].([]any) {
		f := one.(map[string]any)["function"].(map[string]any)
		tools = append(tools, f["name"].(string))
		if must, has := f["parameters"].(map[string]any)["required"]; has && must == nil {
			t.Errorf("the tool %s has null for a list", f["name"])
		}
	}
	if strings.Join(tools, " ") != "projects pass_on new_project connect" {
		t.Errorf("it has the tools %v", tools)
	}
	talk = second["messages"].([]any)
	if len(talk) != 6 || talk[2].(map[string]any)["reasoning_content"] != "hm" || talk[5].(map[string]any)["tool_call_id"] != "c2" || talk[5].(map[string]any)["content"] != "There is no tool delete_agent." {
		t.Errorf("the second step hears %v", talk)
	}

	// What does not work is said, without the key.
	for want, c := range map[string][]string{"it answered 429: no room for (key)": {}, "its answer is empty": {says("")}, "its answer cannot be read": {"<html>"}} {
		next = c
		if words, err := answer(t.Context()); words != "" || err == nil || err.Error() != want {
			t.Errorf("it says %q, %v, want %s", words, err, want)
		}
	}
	var no *runtime.Refusal // by that the log knows what it may not write down
	if _, err := answer(t.Context()); !errors.As(err, &no) || no.Status != http.StatusTooManyRequests {
		t.Errorf("a refusal looks like any other fault: %v", err)
	}
	long := strings.Repeat("x", 290) // the key begins before the end of what is shown, and goes on after it
	refuses = long + realKey
	if _, err := answer(t.Context()); err == nil || err.Error() != "it answered 429: "+long+"(key)" {
		t.Errorf("a part of the key is shown: %v", err)
	}
	gone, cancel := context.WithDeadline(t.Context(), time.Now().Add(-time.Second))
	defer cancel()
	if _, err := answer(gone); err == nil || !strings.Contains(err.Error(), "it took too long") {
		t.Errorf("after its time: %v", err)
	}

	// The money of the day is a limit for it too.
	next = []string{strings.Replace(says("Dear."), `"completion_tokens":100`, `"completion_tokens":200000`, 1)}
	if _, err := answer(t.Context()); err != nil {
		t.Fatal(err)
	}
	before := len(asked)
	if _, err := answer(t.Context()); err == nil || !strings.Contains(err.Error(), "the money is used up") || len(asked) != before {
		t.Errorf("above the limit of the day: %v, %d more calls", err, len(asked)-before)
	}
}
