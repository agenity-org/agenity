package cmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/vault"
)

// How a step ended hears whoever asked for it, also under another name, and nobody of another project who has its name by now.
func TestTheEndOfAStepGoesToWhoeverAsked(t *testing.T) {
	t.Setenv("CHEPHERD_FORCE_BAREEXEC", "1")
	t.Setenv("HOME", t.TempDir())
	rt, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rt.Close)
	starts := func(name, repo string) string {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "clone")
		for _, args := range [][]string{{"init", "-q", dir}, {"-C", dir, "remote", "add", "origin", repo}} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %s", args, out)
			}
		}
		info, _, err := rt.Spawn(runtime.SpawnSpec{Name: name, AgentSlug: "sovereign-shell", Team: "crew", Cwd: dir, ByPerson: true})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = rt.Stop(name) })
		return info.AgentID
	}
	const shop, bank = "https://git.example.org/ada/shop", "https://git.example.org/ada/bank"
	w, r := stepWorld{rt: rt}, steps.Run{Repo: shop, Agent: "otto", AgentID: starts("otto", shop)}
	if err := rt.Rename(runtime.Doer{Actor: "operator"}, "otto", "emil"); err != nil {
		t.Fatal(err)
	}
	if is := w.asker(r); is != "emil" {
		t.Errorf("under its new name %q hears it", is)
	}
	_ = rt.Stop("emil")
	starts("otto", bank)
	if is := w.asker(r); is != "" {
		t.Errorf("%q of another project hears it", is)
	}
	_ = rt.Stop("otto")
	starts("otto", shop) // as after a hand-over: it goes on with that work
	if is := w.asker(r); is != "otto" {
		t.Errorf("whoever goes on under its name in the project is %q", is)
	}
}

// The sign-ins of people elsewhere are kept from agents as soon as there are two people: where documents lie, and at a service.
func TestTheSignInsOfPeopleAreKeptFromAgents(t *testing.T) {
	for kind, then := range map[string]string{sources.TokenKind: "no documents from elsewhere are read", vault.ThereKey: ""} {
		dir := t.TempDir()
		v, err := vault.Open(filepath.Join(dir, "vault.json"))
		if err != nil {
			t.Fatal(err)
		}
		known, err := people.Open(dir, "")
		if err != nil {
			t.Fatal(err)
		}
		k := &stepKeys{stateDir: dir}
		k.vault.Store(v)
		has := func(want bool, when string) {
			t.Helper()
			if is := k.keptOfPeople(known)(); (is.What != "") != want || want && (is.Then == "") != (then == "") || !strings.Contains(is.Then, then) && want {
				t.Errorf("%s, %s: %+v", kind, when, is)
			}
		}
		if _, err := v.Set("", kind, "Lake", "", "made-up-0123456789"); err != nil {
			t.Fatal(err)
		}
		has(false, "for one person alone")
		code, _, err := known.Invite("", "")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := known.ComeIn(code, "Grace", "a browser"); err != nil {
			t.Fatal(err)
		}
		has(true, "for two")
		for _, one := range v.ListByProvider(kind) {
			if err := v.Delete(one.ID); err != nil {
				t.Fatal(err)
			}
		}
		has(false, "when it is gone")
	}
}

// There is a key that no agent may read as long as the vault or the installation has one for steps, also while nobody can
// open the vault.
func TestTheKeysOfStepsAreKeptFromAgents(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	at := filepath.Join(dir, "vault.json")
	k := &stepKeys{stateDir: dir}
	has := func(want bool, when string) {
		t.Helper()
		if is := k.kept(); (is.What != "") != want || want && !strings.Contains(is.Then, "no step with a key runs") {
			t.Errorf("%s: %+v", when, is)
		}
	}
	has(false, "without a vault")
	v, err := vault.Open(at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Set("", "custom", "for agents", "X", "made-up-0123456789"); err != nil {
		t.Fatal(err)
	}
	has(false, "with a key for agents")
	id, err := v.Set("", vault.StepKey, "Releases", "", "made-up-9876543210")
	if err != nil {
		t.Fatal(err)
	}
	has(true, "before the vault is open")
	k.vault.Store(v)
	has(true, "with a key of a step")
	if err := v.Delete(id); err != nil {
		t.Fatal(err)
	}
	has(false, "when it is gone")

	k.mounted = folder
	has(false, "with an empty folder of the installation")
	if err := os.WriteFile(filepath.Join(folder, "chart-key"), []byte("made-up"), 0o600); err != nil {
		t.Fatal(err)
	}
	has(true, "with a file of the installation")
	if names := k.names(); !slices.Equal(names, []string{"chart-key"}) {
		t.Errorf("%v", names)
	}
	k = &stepKeys{stateDir: dir}
	if err := os.WriteFile(at, []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	has(true, "with a vault that nobody can read")
}
