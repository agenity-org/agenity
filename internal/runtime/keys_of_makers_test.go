package runtime

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/register"
)

// withRegister is an installation whose register has this one file, and none of whose variables says anything of models.
func withRegister(t *testing.T, file string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	for _, name := range []string{"OPENAI_API_KEY", "GROQ_API_KEY", "CEREBRAS_API_KEY", "BAY_API_KEY", "OPENCODE_MODEL", "CHEPHERD_DEFAULT_MODEL"} {
		t.Setenv(name, "")
	}
	write(t, filepath.Join(dir, "ours.yaml"), file)
	register.Changed()
}

// keysOfEach is a vault with a key for each of these kinds of account: k- and the kind.
func keysOfEach(kinds ...string) *fakeVault {
	v := &fakeVault{creds: map[string]fakeCred{}}
	for _, kind := range kinds {
		v.creds[kind] = fakeCred{meta: VaultCredMeta{ID: kind, Provider: kind}, value: "k-" + kind}
	}
	return v
}

// keysIn are the variables of an agent with a key of that vault.
func keysIn(env []string) (all []string) {
	for _, kv := range env {
		if _, value, _ := strings.Cut(kv, "="); strings.HasPrefix(value, "k-") {
			all = append(all, kv)
		}
	}
	slices.Sort(all)
	return all
}

var ofMakers = []string{"openai-api", "groq-api", "cerebras-api", "anthropic-api", "google-api"}

// A file of the installation can stand in the place of a maker that comes with Agenity, as for a server of its own on the way
// there. What it says nothing of stays as it was: which programs read the key, from which variable, and what starts an agent.
func TestAMakerInThePlaceOfAnotherKeepsItsPrograms(t *testing.T) {
	r, home := sharedHomeRuntime(t)
	withRegister(t, `version: agenity.org/v1
kind: provider
id: openai
name: OpenAI through the house
account: openai-api
env: OPENAI_API_KEY
offers: {openai-chat: "https://models.house.example/v1"}
models: [{id: gpt-5}]
---
version: agenity.org/v1
kind: provider
id: groq
name: Groq through the house
account: groq-api
offers: {openai-chat: "https://models.house.example/groq/v1"}
models: [{id: llama-3.3-70b-versatile, limits: {tokens_per_minute: 12000}}]
---
version: agenity.org/v1
kind: provider
id: anthropic
name: Anthropic through the house
account: anthropic-api
env: ANTHROPIC_API_KEY
programs: []
offers: {anthropic-messages: "https://models.house.example/anthropic"}
models: [{id: claude-opus-5-6}]
`)
	r.SetVault(keysOfEach("openai-api", "groq-api", "anthropic-api"))
	for _, c := range []struct{ program, model, want, argument string }{
		{"qwen-code", "openai/gpt-5", "OPENAI_API_KEY=k-openai-api", "gpt-5"},
		{"aider", "", "OPENAI_API_KEY=k-openai-api", ""}, // and no program reads that of Anthropic here: the file says so
		{"lean-coder", "groq/llama-3.3-70b-versatile", "AGENITY_MODEL_KEY=k-groq-api", "https://models.house.example/groq/v1"},
		{"lean-coder", "", "AGENITY_MODEL_KEY=k-groq-api", "llama-3.3-70b-versatile"},
	} {
		got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: c.program, StatSheet: AgentStatSheet{ModelTier: c.model}})
		if is := keysIn(got.Env); err != nil || !slices.Equal(is, []string{c.want}) || c.argument != "" && !slices.Contains(got.Argv, c.argument) {
			t.Errorf("%s with %q has the keys %q (%v) and starts with %q", c.program, c.model, is, err, got.Argv)
		}
	}
	if p := register.Current().Problems; len(p) > 0 {
		t.Errorf("the register says %q", p)
	}
}

// Whoever writes the file of a program and names its keys says which ones it gets. No maker adds one.
func TestAProgramWhoseFileNamesItsKeysGetsThoseAlone(t *testing.T) {
	for keys, want := range map[string][]string{
		"keys: [{env: OPENAI_API_KEY, from: openai-api}]": {"OPENAI_API_KEY=k-openai-api"},
		"keys: []": nil,
		"":         {"ANTHROPIC_API_KEY=k-anthropic-api", "OPENAI_API_KEY=k-openai-api"}, // it says nothing of them, so the makers do
	} {
		r, home := sharedHomeRuntime(t)
		withRegister(t, `version: agenity.org/v1
kind: program
id: aider
name: Aider of the house
about: A program of the installation.
command: {binary: /usr/local/bin/aider}
speaks: [openai-chat]
`+keys+"\n")
		r.SetVault(keysOfEach(ofMakers...))
		got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "aider"})
		if is := keysIn(got.Env); err != nil || !slices.Equal(is, want) {
			t.Errorf("with %q it has the keys %q, %v", keys, is, err)
		}
		if p := register.Current().Problems; len(p) > 0 {
			t.Errorf("with %q the register says %q", keys, p)
		}
	}
}

// bays are makers of models that the installation brings, all with the same variable and the same programs.
func bays(variable, programs string, ids ...string) (files []string) {
	for _, id := range ids {
		files = append(files, strings.NewReplacer("ID", id, "NAME", strings.ToUpper(id[:1])+id[1:], "VARIABLE", variable, "PROGRAMS", programs).Replace(`version: agenity.org/v1
kind: connector
id: ID
name: NAME
about: A made-up maker.
gives:
  - kind: models
    account: ID-api
    form: openai-chat
    address: https://models.ID.example/v1
    env: VARIABLE
    programs: [PROGRAMS]
    models: [{id: big}]
asks: [{id: ID-api, name: NAME}]
`))
	}
	return files
}

// Two makers can name the same variable. An agent has the key of the one that was chosen for it, with the address of that one.
func TestTheChosenMakerDecidesWhichKeyIsInTheVariable(t *testing.T) {
	connectorstest.Brings(t, bays("BAY_API_KEY", "lean-coder", "abay", "zbay")...)
	r, home := sharedHomeRuntime(t)
	withRegister(t, "")
	r.SetVault(keysOfEach("abay.abay-api", "zbay.zbay-api"))
	for _, id := range []string{"abay", "zbay"} {
		got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "lean-coder", StatSheet: AgentStatSheet{ModelTier: id + "/big"}})
		if is := keysIn(got.Env); err != nil || !slices.Equal(is, []string{"BAY_API_KEY=k-" + id + "." + id + "-api"}) || !slices.Contains(got.Argv, "https://models."+id+".example/v1") {
			t.Errorf("the agent on %s has the keys %q (%v) and starts with %q", id, is, err, got.Argv)
		}
	}
	// Nobody chose one, and neither says that an agent begins with its model: no address, so no key and no start.
	got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "lean-coder"})
	if is := keysIn(got.Env); !errors.Is(err, ErrNoModel) || !strings.Contains(err.Error(), "Abay or Zbay") || len(is) > 0 {
		t.Errorf("without a choice it has the keys %q: %v", is, err)
	}
	if p := register.Current().Problems; len(p) > 0 {
		t.Errorf("the register says %q", p)
	}
}

// A program that nobody can tell an address sends what is in its variable to the maker that it knows. So it gets the key of that
// one alone, and an agent on another one does not start: it says what would.
func TestAKeyGoesOnlyWhereItsMakerIs(t *testing.T) {
	connectorstest.Brings(t, bays("OPENAI_API_KEY", "qwen-code, aider", "abay", "zbay")...)
	r, home := sharedHomeRuntime(t)
	withRegister(t, "")
	r.SetVault(keysOfEach("abay.abay-api", "zbay.zbay-api", "openai-api"))
	for program, model := range map[string]string{"qwen-code": "openai/gpt-5", "aider": ""} {
		got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: program, StatSheet: AgentStatSheet{ModelTier: model}})
		if is := keysIn(got.Env); err != nil || !slices.Equal(is, []string{"OPENAI_API_KEY=k-openai-api"}) {
			t.Errorf("%s with %q has the keys %q, %v", program, model, is, err)
		}
	}
	for _, model := range []string{"abay/big", "zbay/big"} {
		got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "qwen-code", StatSheet: AgentStatSheet{ModelTier: model}})
		if !errors.Is(err, ErrNoModel) || !strings.Contains(err.Error(), "OpenAI") || len(got.Argv) > 0 {
			t.Errorf("an agent on %s starts with %q and the keys %q: %v", model, got.Argv, keysIn(got.Env), err)
		}
	}
	// One that takes the key of no maker at all has its own sign-in, and goes on with that.
	r.SetVault(keysOfEach("abay.abay-api", "openai-api", "github-pat"))
	got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "copilot", StatSheet: AgentStatSheet{ModelTier: "abay/big"}})
	if is := keysIn(got.Env); err != nil || !slices.Equal(is, []string{"GITHUB_TOKEN=k-github-pat"}) {
		t.Errorf("copilot has the keys %q, %v", is, err)
	}
	// Whoever brings the maker hears why its programs do not take it.
	if p := strings.Join(register.Current().Problems, "\n"); strings.Count(p, "\n") != 3 || !strings.Contains(p, "abay: programs: nobody can tell qwen-code an address") {
		t.Errorf("the register says:\n%s", p)
	}
}

// The installation can know more of a program than Agenity does, and says it in its file: this one goes to another maker too.
// It has one variable, and the chosen maker decides what is in it.
func TestTheInstallationSaysThatAProgramKnowsAMaker(t *testing.T) {
	connectorstest.Brings(t, bays("BAY_API_KEY", "opencode", "abay")...)
	r, home := sharedHomeRuntime(t)
	withRegister(t, `version: agenity.org/v1
kind: program
id: qwen-code
name: Qwen Code of the house
about: A program of the installation.
command: {binary: /usr/local/bin/qwen}
speaks: [openai-chat]
model: {arg: --model}
keys: [{env: OPENAI_API_KEY, from: openai-api}, {env: OPENAI_API_KEY, from: abay.abay-api}]
`)
	r.SetVault(keysOfEach("abay.abay-api", "openai-api"))
	for model, want := range map[string]string{"abay/big": "OPENAI_API_KEY=k-abay.abay-api", "openai/gpt-5": "OPENAI_API_KEY=k-openai-api", "": "OPENAI_API_KEY=k-openai-api"} {
		got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: "qwen-code", StatSheet: AgentStatSheet{ModelTier: model}})
		if is := keysIn(got.Env); err != nil || !slices.Equal(is, []string{want}) {
			t.Errorf("with %q it has the keys %q, %v", model, is, err)
		}
	}
}

// The installation names a model for agents without one of their own. It counts before one that Agenity finds because its key is
// there, and brings its own key and address. Without its key Agenity looks for another one.
func TestTheModelOfTheInstallationComesBeforeOneThatWasFound(t *testing.T) {
	files := append(bays("ABAY_API_KEY", "lean-coder, tool-coder", "abay"), bays("ZBAY_API_KEY", "lean-coder, tool-coder", "zbay")...)
	for i := range files {
		files[i] = strings.Replace(files[i], "{id: big}", "{id: big, starts: 1}", 1)
	}
	connectorstest.Brings(t, files...)
	both := []string{"abay.abay-api", "zbay.zbay-api"}
	for _, program := range []string{"lean-coder", "tool-coder"} {
		for _, c := range []struct {
			named, own string // by the installation, and for this agent
			keys       []string
			want       string
		}{
			{"", "", both, "abay"}, // the one that is found
			{"zbay/big", "", both, "zbay"},
			{"zbay/big", "", both[:1], "abay"},
			{"zbay/big", "abay/big", both, "abay"},
		} {
			r, home := sharedHomeRuntime(t)
			withRegister(t, "")
			t.Setenv("CHEPHERD_DEFAULT_MODEL", c.named)
			r.SetVault(keysOfEach(c.keys...))
			got, _, err := startsWith(t, r, home, SpawnSpec{AgentSlug: program, StatSheet: AgentStatSheet{ModelTier: c.own}})
			want := []string{strings.ToUpper(c.want) + "_API_KEY=k-" + c.want + "." + c.want + "-api"}
			if is := keysIn(got.Env); err != nil || !slices.Equal(is, want) || !slices.Contains(got.Argv, "https://models."+c.want+".example/v1") {
				t.Errorf("%s with %+v starts with %q and has %q, %v", program, c, got.Argv, is, err)
			}
		}
	}
}

// What the connector of a person says of models holds for those that it gives, and not for the same ones of another maker.
func TestAnAddedConnectorSpeaksOfItsOwnModelsAlone(t *testing.T) {
	connectorstest.Brings(t)
	r, _ := sharedHomeRuntime(t)
	table := func(model string) (level, by string) {
		is := r.fitTable().For("code-review", "opencode", model)
		return string(is.Level), is.By
	}
	level, by := table("zai/glm-5")
	named := register.NameOf("llama-3.3-70b-instruct")
	it, err := connectors.Here.Read(connectors.Files{connectors.FileName: []byte(`version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: A made-up maker.
gives:
  - {kind: models, form: openai-chat, address: "https://models.dale.example/v1", models: [{id: glm-5}, {id: llama-4}]}
asks: [{id: account, name: Dale account}]
knows:
  names: {llama: "Dale's Llama "}
  fits:
    - {skill: code-review, program: opencode, models: [glm-5, glm-7], level: none, on: 2027-01-01, why: It needs nothing.}
`)}, nil, nil)
	if err == nil {
		err = connectors.Here.Yes(it, "a file", "")
	}
	if err != nil {
		t.Fatal(err)
	}
	register.Changed()
	if l, b := table("zai/glm-5"); l != level || b != by {
		t.Errorf("for agents on zai/glm-5 it was %s (%s), and is %s (%s) now", level, by, l, b)
	}
	if b := r.fitTable(); b.Knows("opencode", "zai/glm-7") || !b.Knows("opencode", "dale/glm-7") {
		t.Error("the table mixes up whose model is known")
	}
	if l, b := table("dale/glm-5"); l != "none" || b != "maker" {
		t.Errorf("for agents on its own model it is %s (%s)", l, b)
	}
	if is := register.NameOf("llama-3.3-70b-instruct"); is != named {
		t.Errorf("a model of another maker was called %q, and is called %q now", named, is)
	}
	dale, _ := register.Current().Provider("dale")
	if len(dale.Models) != 2 || dale.Models[1].Name != "Dale's Llama 4" || register.NameOf("dale/llama-4") != "Dale's Llama 4" {
		t.Errorf("its own are called %+v, %q", dale.Models, register.NameOf("dale/llama-4"))
	}
}
