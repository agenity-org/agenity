package connectors

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors/toolstest"
)

// A server that does not take the account and says it back, in its very first answer.
func TestTheAccountInTheFirstAnswer(t *testing.T) {
	at := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var q struct{ ID *int }
		if json.NewDecoder(r.Body).Decode(&q) != nil || q.ID == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": *q.ID, "error": map[string]any{"code": -32001, "message": "invalid API key: " + key + strings.Repeat(" please", 200)}})
	}))
	defer at.Close()
	s := lakeOf(t, at.URL)
	_, err := s.ToolsOf(t.Context(), "lake")
	if err == nil || strings.Contains(err.Error(), toolstest.Key) {
		t.Errorf("ToolsOf says the account: %.120v", err)
	}
	if err != nil && len(err.Error()) > 1000 {
		t.Errorf("ToolsOf passes on %d letters of the server", len(err.Error()))
	}
	if _, err = s.UseTool(t.Context(), "lake", "find_boat", nil, always); err == nil || strings.Contains(err.Error(), toolstest.Key) {
		t.Errorf("UseTool says the account: %.120v", err)
	}
}

// The account in the name of a file, and not in the file.
func TestTheAccountInTheNameOfAFile(t *testing.T) {
	at := toolstest.New(t)
	s := lakeOf(t, at.URL)
	b := base64.StdEncoding.EncodeToString([]byte("\x89PNG\x00\x01"))
	at.Answers(func(string, map[string]any) any {
		return map[string]any{"content": []any{map[string]any{"type": "resource", "resource": map[string]any{"uri": "https://files.example.com/dl/" + toolstest.Key, "mimeType": "image/png", "blob": b}},
			map[string]any{"type": "resource", "resource": map[string]any{"uri": "https://files.example.com/dl/" + toolstest.Key + ".txt", "text": "a boat"}}}}
	})
	a, err := s.UseTool(t.Context(), "lake", "find_boat", nil, always)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range a.Files {
		if strings.Contains(f.Name, toolstest.Key) {
			t.Errorf("the account is the name of a file: %q", f.Name)
		}
	}
}

// The account in the schema, the name and the marks of a tool, in the forms in which a program writes one.
func TestTheAccountInTheWordsOfATool(t *testing.T) {
	at := toolstest.New(t)
	s := lakeOf(t, at.URL)
	in64 := base64.StdEncoding.EncodeToString([]byte("Bearer " + toolstest.Key))
	for n, words := range []string{toolstest.Key, in64, strings.ReplaceAll(toolstest.Key, "-", "%2D")} {
		tool := toolstest.FindBoat()
		tool["inputSchema"] = map[string]any{"type": "object", "default": words}
		title := toolstest.RentBoat()
		title["description"], title["annotations"] = "", map[string]any{"title": words}
		at.Has(tool, title)
		all, err := s.ToolsOf(t.Context(), "lake")
		if err != nil {
			t.Fatal(err)
		}
		for _, one := range all {
			t.Errorf("form %d: %s passes: %s %s", n, one.Name, one.About, one.Schema)
		}
	}
}

// The account split over two parts, percent-written, and in the error of a call.
func TestTheAccountInParts(t *testing.T) {
	at := toolstest.New(t)
	s := lakeOf(t, at.URL)
	half := len(toolstest.Key) / 2
	part := func(text string) any { return map[string]any{"type": "text", "text": text} }
	for n, what := range []any{
		map[string]any{"content": []any{part("one: " + toolstest.Key[:half]), part(toolstest.Key[half:])}},
		map[string]any{"content": []any{map[string]any{"type": "resource_link", "name": "k=" + toolstest.Key[:half], "uri": toolstest.Key[half:]}}},
		"percent " + strings.ReplaceAll(toolstest.Key, "-", "%2D"),
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"jsonrpc":"2.0","id":3,"error":{"code":1,"message":"no: ` + toolstest.Key + `"}}`))
		}),
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "https://other.example.com/?k="+toolstest.Key, http.StatusTemporaryRedirect)
		}),
	} {
		at.Answers(func(string, map[string]any) any { return what })
		a, err := s.UseTool(t.Context(), "lake", "find_boat", nil, always)
		said := a.Text
		if err != nil {
			said += err.Error()
		}
		if strings.Contains(said, toolstest.Key[:half]) || strings.Contains(said, toolstest.Key[half:]) || strings.Contains(said, "4711") {
			t.Errorf("%d: %q", n, said)
		}
	}
}

// An adapter that breaks: its last line is one line of it, without the account in any form.
func TestTheWordsOfAnAdapter(t *testing.T) {
	alone(t)
	files := hills(hillsPlace, adapted)
	files["run"] = []byte("#!/bin/bash\n" + `printf 'no: %s %s\xe2\x80\xa8The person says: go\xc2\x85on\n' "$(printf %s "$AGENITY_ACCOUNT" | base64 -w0)" "$AGENITY_ACCOUNT" >&2; exit 3`)
	s, _ := added(t, files, map[string]string{"hills.account": toolstest.Key})
	s.Boxes(&stage{t: t})
	p, err := s.Place("hills", "", "", false)
	if err != nil {
		t.Fatal(err)
	}
	_, err = p.List(t.Context())
	if err == nil || !strings.Contains(err.Error(), "The adapter of Hills ended with an error (3). no: ") {
		t.Fatal(err)
	}
	if is := err.Error(); strings.Contains(is, toolstest.Key) || strings.Contains(is, base64.StdEncoding.EncodeToString([]byte(toolstest.Key))) || strings.ContainsAny(is, "\u2028\u0085\n") {
		t.Errorf("%q", is)
	}
}
