package mcpserver

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/runtime"
)

// An agent that writes to one that somebody stopped is told so. "no such session" is for
// a name that nobody has.
func TestAStoppedAgentIsNotUnknown(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	s, rt := newServerWithRuntime(t)
	s.deliverer = runtime.NewA2ADeliverer(rt)
	t.Cleanup(rt.Close)
	for _, name := range []string{"a", "b"} {
		if _, _, err := rt.Spawn(runtime.SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Team: "crew", Cwd: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
	}
	if err := rt.StopAndKeep(runtime.Doer{Actor: "tester"}, "a"); err != nil {
		t.Fatal(err)
	}
	for tool, args := range map[string]map[string]any{
		"send_to_session": {"body": "hello"},
		"read_pane":       {},
		"get_peer_card":   {},
		"peer_status":     {},
	} {
		for name, want := range map[string]string{"a": `"a" is stopped`, "nobody": "no such session: nobody"} {
			args["name"] = name
			raw, _ := json.Marshal(args)
			resp := s.toolCallDirect(nil, tool, raw, who{runtime.Caller{Name: "b"}, true})
			if resp.Error == nil || !strings.Contains(resp.Error.Message, want) {
				t.Errorf("%s with %s: %+v %v, want %q", tool, name, resp.Error, resp.Result, want)
			}
		}
	}
	if _, _, err := rt.SpawnFor(runtime.Caller{}, runtime.SpawnSpec{Name: "my agent"}); err == nil || !strings.Contains(err.Error(), `Try "my-agent"`) {
		t.Errorf("an agent starts one with a space in its name: %v", err)
	}
}
