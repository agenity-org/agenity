package runtime

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// When the plugin hands a conversation over, and what it does when nobody takes it. The real OpenCode calls it in internal/e2e.
func TestThePluginOfOpenCodeHandsOverItsConversation(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("there is no node to run it with")
	}
	plugin := filepath.Join(t.TempDir(), "index.mjs")
	write(t, plugin, openCodePlugin)
	for _, c := range []struct {
		what, talk string // talk is what the program goes on with
		answers    []any
		does       string
		want       string // each with the number of its messages
	}{
		{"before each step, and at the end of a turn", "", []any{204}, "step waits says step waits says idle", "ses_ada 1 204|ses_ada 2 204|ses_ada 3 204"},
		{"faster than they go out", "", []any{204}, "step says step says idle", "ses_ada 1 204|ses_ada 3 204"},
		{"at its start, before anybody says something", "ses_ada", []any{204}, "waits", "ses_ada 1 204"},
		{"a new one", "", []any{204}, "waits", ""},
		{"a helper works", "", []any{204}, "helper waits", ""},
		{"Agenity is away for a while", "", []any{"away", 503, 204}, "idle says waits waits", "ses_ada 1 away|ses_ada 1 503|ses_ada 1 204"},
		{"and there is a newer one by then", "", []any{"away", 204}, "idle says step waits", "ses_ada 1 away|ses_ada 2 204"},
		{"Agenity does not want it", "", []any{403}, "idle waits", "ses_ada 1 403"},
		{"it is too long, and the next one may not be", "", []any{413, 204}, "idle waits says step waits", "ses_ada 1 413|ses_ada 2 204"},
	} {
		in, err := json.Marshal(map[string]any{"answers": c.answers, "does": strings.Fields(c.does)})
		ok(t, err)
		cmd := exec.CommandContext(t.Context(), node, "testdata/opencode_keeps.mjs", plugin)
		cmd.Stdin, cmd.Env = bytes.NewReader(in), append(os.Environ(), "CHEPHERD_TOKEN=its-own", "AGENITY_OVER_ACP=1", goesOnWith+"="+c.talk)
		out, err := cmd.Output()
		var got []struct {
			URL, Method, Sign, ID, Answer string
			Messages                      int
		}
		if err != nil || json.Unmarshal(out, &got) != nil {
			t.Fatalf("%s: %v, %s", c.what, err, out)
		}
		var all []string
		for _, one := range got {
			all = append(all, fmt.Sprintf("%s %d %s", one.ID, one.Messages, one.Answer))
			if one.URL != "http://agenity/talk?id=ses_ada" || one.Method != "PUT" || one.Sign != "Bearer its-own" {
				t.Errorf("%s: it goes to %+v", c.what, one)
			}
		}
		if is := strings.Join(all, "|"); is != c.want {
			t.Errorf("%s: it hands over %q, want %q", c.what, is, c.want)
		}
	}
}
