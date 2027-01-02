package mcpserver

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/runtime"
)

func TestToolName(t *testing.T) {
	for name, want := range map[string]string{
		"agenity.list":           "list",
		"chepherd.list":          "list",
		"chepherd.list_sessions": "list",
		"agenity.get_task":       "get_task",
		"openova.get_task":       "",
		"list":                   "",
	} {
		got, ok := toolName(name)
		if got != want || ok != (want != "") {
			t.Errorf("toolName(%q) = %q, %v, want %q", name, got, ok, want)
		}
	}
}

// Every tool is listed under the new name, and a call reaches it under the old
// name too: both give the same answer, never "unknown tool".
func TestToolsAnswerToBothNames(t *testing.T) {
	for _, tool := range New(nil).toolList() {
		name, _ := tool["name"].(string)
		if !strings.HasPrefix(name, "agenity.") {
			t.Errorf("tool %q is not listed as agenity.<tool>", name)
		}
	}
	for _, name := range []string{"agenity.no_such_tool", "chepherd.no_such_tool"} {
		params, _ := json.Marshal(map[string]any{"name": name, "arguments": map[string]any{}})
		resp := New(nil).toolCall(&rpcReq{JSONRPC: "2.0", ID: 1, Method: "tools/call", Params: params}, who{runtime.Caller{Name: "alice"}, true})
		if resp.Error != nil {
			t.Errorf("%s: refused by its prefix: %s", name, resp.Error.Message)
		}
	}
}

// The texts agents are given name only tools that exist. They named
// list_sessions, spawn_session and list_reviews for months; none of them did.
func TestAgentTextsNameOnlyRealTools(t *testing.T) {
	real := map[string]bool{}
	for _, tool := range append(New(nil).toolList(), itsTools()...) {
		real[strings.TrimPrefix(tool["name"].(string), "agenity.")] = true
	}
	real["said"] = true // Claude Code calls it, and no agent hears of it
	real[history.Door] = true
	real["report"] = true // only an agent with one task sees it, see toolsOf
	mention := regexp.MustCompile("(?:agenity|chepherd)\\.([a-z]+(?:_[a-z]+)*)\\b")
	notATool := map[string]bool{ // files, hosts and keys that start with the name
		"io": true, "org": true, "db": true, "log": true, "service": true, "svc": true, "yaml": true,
		"local": true, "claude": true, "openova": true, "rc": true, "test": true, "chepherd": true, "box": true, "md": true,
	}
	root := filepath.Join("..", "..")
	for _, dir := range []string{"internal/prompts", "internal/skills", "internal/runtime", "internal/runtimehttp", "internal/mcpserver", "internal/federation", "catalog", "cmd", "scripts", "web/src"} {
		err := filepath.WalkDir(filepath.Join(root, dir), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasSuffix(path, "_test.go") || strings.Contains(path, "testdata") || filepath.Base(path) == "tool_name.go" {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for n, line := range strings.Split(string(b), "\n") {
				for _, m := range mention.FindAllStringSubmatch(line, -1) {
					if !real[m[1]] && !notATool[m[1]] {
						t.Errorf("%s:%d names the tool %q, which does not exist", path, n+1, m[1])
					}
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
