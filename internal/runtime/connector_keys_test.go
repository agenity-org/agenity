package runtime

import (
	"errors"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/register"
)

const ofDale = "version: agenity.org/v1\nkind: connector\nid: dale\nname: Dale\nabout: A made-up provider.\n" +
	"gives: [{kind: models, form: openai-chat, address: \"https://models.dale.example/v1\"MORE, models: [{id: large}]}]\nasks: [{id: account, name: Dale account}]\n"

// addsDale adds it as a person does. more are other fields of its models.
func addsDale(t *testing.T, more string) error {
	t.Helper()
	connectorstest.Brings(t)
	it, err := connectors.Here.Read(connectors.Files{connectors.FileName: []byte(strings.Replace(ofDale, "MORE", more, 1))}, nil, nil)
	if err == nil {
		err = connectors.Here.Yes(it, "a folder", "anna")
	}
	register.Changed()
	return err
}

// callsDale is the call of an agent that works with its models.
func callsDale(r *Runtime) (ModelCall, error) {
	r.mu.Lock()
	r.desired["a"] = &desired{id: "a", runsOn: "dale/large", spec: SpawnSpec{Name: "a", AgentSlug: "opencode"}}
	r.mu.Unlock()
	return r.ModelFor(Caller{ID: "a", Name: "a"}, "dale")
}

// What the installation has in its variables is for the connectors that it brings. One that a person has added gets the
// account that somebody connects for it, and nothing else.
func TestAConnectorOfAPersonGetsNoVariableOfAgenity(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	t.Setenv("LLM_BASE_URL", "https://models.house.example/v1")
	variables := []string{"LLM_API_KEY", "DEEPSEEK_API_KEY", "GITHUB_TOKEN", "AGENITY_MODEL_KEY"}
	for _, name := range variables {
		t.Setenv(name, "made-up-key-of-the-house")
		if err := addsDale(t, ", env: "+name); err == nil || !strings.Contains(err.Error(), "env is for") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := addsDale(t, ""); err != nil {
		t.Fatal(err)
	}
	for _, containers := range []bool{false, true} {
		if containers {
			r.containerRuntime = nil
		}
		if call, err := callsDale(r); !errors.Is(err, ErrNoKey) {
			t.Errorf("in containers %v: nobody has given Dale an account, and the call has the key %q (%v)", containers, call.Key, err)
		}
	}
	// The same models, brought by the installation.
	connectorstest.Brings(t, strings.Replace(ofDale, "MORE", ", env: LLM_API_KEY", 1))
	if call, err := callsDale(r); err != nil || call.Key != "made-up-key-of-the-house" {
		t.Errorf("the installation has a key for its own connector, and the call has %q (%v)", call.Key, err)
	}
}
