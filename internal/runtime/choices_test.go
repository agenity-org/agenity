package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The tests of the page answer /api/v1/register with a file. It is what the daemon says for
// an installation without accounts.
//
//	go test ./internal/runtime -run TestThePagesRegister -update
func TestThePagesRegister(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	r.containerRuntime = &PodmanRuntime{} // whose image has every program
	b, err := json.MarshalIndent(r.Choices(Order{}), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join("..", "..", "web", "tests", "register.json")
	if *updateGolden {
		write(t, path, string(b)+"\n")
		fmt.Printf("GOLDEN %s\n%s\nGOLDEN-END\n", path, b)
		return
	}
	if want := mustRead(t, path); want != string(b)+"\n" {
		t.Errorf("%s is not what the daemon says any more; run this test with -update", path)
	}
}

// What an agent hears is what works now: no source without an account, no program that is not
// here, no place that is not ready, and no key.
func TestWhatAnAgentCanChoose(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	bin := t.TempDir()
	write(t, filepath.Join(bin, "opencode"), "#!/bin/sh\n")
	if err := os.Chmod(filepath.Join(bin, "opencode"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	if c := r.Choices(Order{}).ForAgents(); len(c.Programs)+len(c.Providers) > 0 || len(c.Places) != 1 {
		t.Errorf("without an account: %+v", c)
	}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{
		"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "the-key"},
		"k2": {meta: VaultCredMeta{ID: "k2", Provider: "iogrid-api", Label: "grid"}, value: "the-key"},
	}})
	c := r.Choices(Order{}).ForAgents()
	if len(c.Programs) != 1 || c.Programs[0].ID != "opencode" || len(c.Providers) != 1 || c.Providers[0].Accounts[0].Label != "mine" || c.Providers[0].Models[0].Price == nil {
		t.Errorf("with a key for DeepSeek: %+v", c)
	}
	if len(c.Places) != 1 || c.Places[0].ID != "here" {
		t.Errorf("places: %+v", c.Places)
	}
	if b, _ := json.Marshal(c); strings.Contains(string(b), "the-key") || strings.Contains(string(b), "https://") {
		t.Errorf("it hears too much: %s", b)
	}
}
