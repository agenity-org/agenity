// Package anyengine_test has an engine for containers that Agenity does not know. It brings itself, as each of them does, in a program of
// its own, so that no other test has it. See docs/adr/0105-where-agents-run-is-a-connector-too.md.
package anyengine_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/runtime"
)

const shipyard = `version: agenity.org/v1
kind: connector
id: shipyard
name: Shipyard
about: Starts each agent in a container of its own on the computer of Agenity.
gives:
  - kind: place
    form: image
`

const harbour = `version: agenity.org/v1
kind: connector
id: harbour
name: Harbour
about: Starts each agent in a container of its own on the computer of Agenity.
gives:
  - kind: place
    form: image
`

func init() {
	places.Bring([]byte(shipyard), func() places.Engine { return yard{"shipyard", -1} })
	places.Bring([]byte(harbour), func() places.Engine { return yard{"harbour", 9} })
}

const usuallyShut = "the harbour is shut"

// shut is what a person does before one of them can start a container, "" when it can.
var shut = map[string]string{"harbour": usuallyShut}

type yard struct {
	program string
	turn    int
}

func (y yard) Ways() places.Ways  { return places.Ways{Turn: y.turn} }
func (y yard) Command() []string  { return []string{y.program, "--fast"} }
func (yard) Beside() bool         { return false }
func (yard) Here(string) string   { return "" }
func (yard) Flags() []string      { return []string{"--deck=2"} }
func (yard) As(_, _ int) []string { return []string{"--crew=person"} }
func (y yard) Can(string) (string, error) {
	if why := shut[y.program]; why != "" {
		return why, errors.New("the yard is shut")
	}
	return "", nil
}
func (yard) Stops(places.Start) error                           { return nil }
func (yard) Ready(string, string, []string, func(string)) error { return nil }
func (yard) Jobs(string, string) places.Jobs                    { return nil }
func (yard) Machine(func(...string) (string, error)) (places.Machine, error) {
	return places.Machine{Cores: 2, MemoryMiB: 4096}, nil
}

// stand is the program of one of them. It writes down how it is called.
type stand string

// program puts one on the PATH.
func program(t *testing.T, name string) stand {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(`#!/bin/sh
echo "$@" >> '`+dir+`/calls'
case "$2" in
run) exec sleep 60 ;;
ps) test ! -f '`+dir+`/left' || echo "${5#name=}$(cat '`+dir+`/left')" ;;
inspect) printf 'running\t\n' ;;
esac
`), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return stand(dir)
}

// nobodyElse keeps the engines that Agenity brings, and that this computer may have, from starting anything.
func nobodyElse(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"docker", "podman"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
}

func (s stand) calls() string {
	all, _ := os.ReadFile(filepath.Join(string(s), "calls"))
	return string(all)
}
func (s stand) forgets() { _ = os.Remove(filepath.Join(string(s), "calls")) }

// leaves says that a container of an agent is still there.
func (s stand) leaves(agent string) {
	_ = os.WriteFile(filepath.Join(string(s), "left"), []byte(agent), 0o600)
}

func (s stand) wait(t *testing.T, text string) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !strings.Contains(s.calls(), text); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("it was not asked for %q, but for\n%s", text, s.calls())
		}
	}
}

// alone: no agent runs beside Agenity, and an engine is looked for.
func alone(t *testing.T) {
	t.Helper()
	for _, unset := range []string{"CHEPHERD_AGENTS_BESIDE", "AGENITY_AGENTS_BESIDE", "CHEPHERD_FORCE_BAREEXEC", "AGENITY_FORCE_BAREEXEC"} {
		t.Setenv(unset, "")
	}
	runtime.QuickForTests()
}

func agenity(t *testing.T) *runtime.Runtime {
	t.Helper()
	alone(t)
	r, err := runtime.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	return r
}

func TestAnEngineOfSomebodyStartsAnAgent(t *testing.T) {
	connectorstest.Brings(t, shipyard) // what it says about itself is right
	yard := program(t, "shipyard")
	if err := places.Works(t.Context(), "shipyard"); err != nil {
		t.Fatal(err)
	}
	if is := runtime.DetectRuntime("").Name(); is != "shipyard" {
		t.Fatalf("the agents start with %s", is)
	}
	r := agenity(t)
	if _, _, err := r.Spawn(runtime.SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell"}); err != nil {
		t.Fatal(err)
	}
	yard.wait(t, "--fast run ")
	said := yard.calls()
	for _, want := range []string{"--fast run --interactive --tty --deck=2 ", "--crew=person", places.AgentImage} {
		if !strings.Contains(said, want) {
			t.Errorf("it was not asked for %q, but for\n%s", want, said)
		}
	}
	if err := r.Stop("ann"); err != nil {
		t.Error(err)
	}
	if said := yard.calls(); !strings.Contains(said, "--fast stop ") && !strings.Contains(said, "--fast rm ") {
		t.Errorf("nobody ends its container:\n%s", said)
	}
}

// Where no engine can, its own words go to the person, and no agent begins beside Agenity.
func TestAnEngineThatCannotStartsNothing(t *testing.T) {
	const notNow = "the yard is shut. Open it, and start Agenity again"
	shut["shipyard"] = notNow
	t.Cleanup(func() { shut["shipyard"] = "" })
	yard := program(t, "shipyard")
	if err := places.Works(t.Context(), "shipyard"); err == nil || err.Error() != notNow {
		t.Errorf("it says %v", err)
	}
	t.Setenv("PATH", t.TempDir()) // the others are not on this computer
	r := agenity(t)
	_, _, err := r.Spawn(runtime.SpawnSpec{Name: "ann", AgentSlug: "sovereign-shell"})
	if err == nil || !strings.Contains(err.Error(), notNow) {
		t.Errorf("the agent starts, or nobody hears why not: %v", err)
	}
	if said := yard.calls(); said != "" {
		t.Errorf("it was asked for\n%s", said)
	}
}
