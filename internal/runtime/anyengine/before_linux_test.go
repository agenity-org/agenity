package anyengine_test

// What an engine has from before, and what is stored from before: no start of Agenity waits for the one, and none puts an agent beside Agenity
// because of the other.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/runtime"
)

// A person leaves an engine because it hangs. Agenity begins with the other one all the same, and asks the one of before again later.
func TestAnEngineOfBeforeThatHangsHoldsUpNothing(t *testing.T) {
	for what, does := range map[string]string{
		"it does not even say what it has": "exec sleep 40",
		"it removes nothing":               "case \"$2\" in ps) echo \"${5#name=}old\" ;; *) exec sleep 40 ;; esac",
	} {
		t.Run(what, func(t *testing.T) {
			yard := program(t, "shipyard")
			program(t, "harbour")
			shut["harbour"] = ""
			t.Cleanup(func() { shut["harbour"] = usuallyShut })
			i := installed(t)
			r := i.begins()
			if by := r.StartedBy(); by != "shipyard" {
				t.Fatalf("first: %q", by)
			}
			r.Close()
			i.chooses("harbour")

			replies := places.Replies
			places.Replies = time.Second
			t.Cleanup(func() { places.Replies = replies })
			if err := os.WriteFile(filepath.Join(string(yard), "shipyard"), []byte("#!/bin/sh\n"+does+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			began := time.Now()
			if by := i.begins().StartedBy(); by != "harbour" {
				t.Errorf("then: %q", by)
			}
			if took := time.Since(began); took > 20*time.Second {
				t.Errorf("each call of an engine has a second here, and Agenity began only after %s", took.Round(time.Second))
			}
			if is, _ := os.ReadFile(filepath.Join(i.dir, "started-by")); !strings.Contains(string(is), "shipyard") {
				t.Errorf("nobody asks it again: %q", is)
			}
		})
	}
}

// The first start after the update finds containers of before, and their engine starts nothing just then. The person chooses the other one.
func TestWhatWasLeftBeforeTheUpdateIsRemovedToo(t *testing.T) {
	yard := program(t, "shipyard")
	program(t, "harbour")
	nobodyElse(t)
	shut["shipyard"] = "the yard is shut"
	t.Cleanup(func() { shut["shipyard"], shut["harbour"] = "", usuallyShut })
	yard.leaves("old") // it began before there was a file with who started it
	i := installed(t)
	r := i.begins()
	if by := r.StartedBy(); by != "" {
		t.Fatalf("first: %q", by)
	}
	r.Close()
	shut["shipyard"], shut["harbour"] = "", ""
	i.chooses("harbour")
	r = i.begins()
	if by := r.StartedBy(); by != "harbour" {
		t.Fatalf("then: %q", by)
	}
	if said := yard.calls(); !strings.Contains(said, "-old\n") {
		t.Errorf("the container of before the update still runs in the other engine, and its agent comes back a second time. That engine was asked for:\n%q", said)
	}
}

// The same when it does not answer at all at that start: it is written down, and one that is not on this computer is not.
func TestWhoDoesNotAnswerAtTheFirstStartIsAskedAtTheNext(t *testing.T) {
	yard := program(t, "shipyard")
	shut["shipyard"] = "the yard is shut"
	t.Cleanup(func() { shut["shipyard"], shut["harbour"] = "", usuallyShut })
	good, err := os.ReadFile(filepath.Join(string(yard), "shipyard"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(string(yard), "shipyard"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	i := installed(t)
	i.begins().Close()
	if is, _ := os.ReadFile(filepath.Join(i.dir, "started-by")); !strings.Contains(string(is), "shipyard") || strings.Contains(string(is), "harbour") {
		t.Errorf("who may still have something: %q", is)
	}
	program(t, "harbour")
	yard.leaves("old")
	if err := os.WriteFile(filepath.Join(string(yard), "shipyard"), good, 0o755); err != nil {
		t.Fatal(err)
	}
	shut["shipyard"], shut["harbour"] = "", ""
	i.chooses("harbour")
	i.begins()
	if said := yard.calls(); !strings.Contains(said, "-old\n") {
		t.Errorf("its container still runs, and it was asked for\n%q", said)
	}
}

// Old rows, whatever place they name, and every way in which the choice can fail.
func TestNoRowOfBeforeBeginsBesideAgenity(t *testing.T) {
	rows := map[string]string{"none": "", "here": "here", "yard": "shipyard", "pod": "podman", "dock": "docker", "kube": "kubernetes", "gone": "far-away"}
	ada := runtime.Doer{Actor: "person", Person: "ada"}
	for what, c := range map[string]struct {
		chosen, harbour, cluster string
		off, runs, beside        bool
	}{
		"control: it can":                {chosen: "", runs: true},
		"control: who runs it lets them": {chosen: "harbour", harbour: "the harbour is shut", beside: true},
		"it cannot":                      {chosen: "harbour", harbour: "the harbour is shut"},
		"switched off":                   {chosen: "harbour", off: true},
		"nobody":                         {chosen: builtin.Nobody},
		"gone":                           {chosen: builtin.Gone},
		"not in this image":              {chosen: "dry-dock"},
		"the cluster is chosen":          {chosen: "kubernetes"},
		"in a cluster without one":       {chosen: "harbour", harbour: "the harbour is shut", cluster: "10.0.0.1"},
	} {
		t.Run(what, func(t *testing.T) {
			yard, port := program(t, "shipyard"), program(t, "harbour")
			shut["harbour"] = ""
			t.Cleanup(func() { shut["harbour"] = usuallyShut })
			i := installed(t)
			r := i.begins()
			if err := r.LoadAgents(t.Context(), true); err != nil {
				t.Fatal(err)
			}
			if _, _, err := r.Spawn(runtime.SpawnSpec{Name: "none", AgentSlug: "sovereign-shell"}); err != nil {
				t.Fatal(err)
			}
			yard.wait(t, "--fast run ")
			r.Shutdown(3 * time.Second)
			r.Close()
			i.copies(rows)

			yard.forgets()
			port.forgets()
			shut["harbour"] = c.harbour
			t.Setenv("KUBERNETES_SERVICE_HOST", c.cluster)
			if c.chosen != "" {
				i.chooses(c.chosen)
			}
			if c.off {
				if err := connectors.Here.Switch("harbour", connectors.Place, "harbour", false); err != nil {
					t.Fatal(err)
				}
			}
			r = i.begins()
			if c.beside {
				t.Setenv("CHEPHERD_AGENTS_BESIDE", "1")
			}
			if err := r.LoadAgents(t.Context(), true); err != nil {
				t.Fatal(err)
			}
			ctx, end := context.WithCancel(t.Context())
			ended := make(chan struct{})
			go func() { defer close(ended); r.BringBack(ctx) }()
			seen := map[string]bool{}
			look := func(when string) {
				for name := range rows {
					if s, info := r.Get(name); s != nil && info != nil && !info.Exited && info.PID != 0 && !c.runs {
						if seen[when+" "+name] = true; c.beside {
							continue
						}
						t.Errorf("%s: %q runs, pid %d, where %q", when, name, info.PID, info.Where)
					}
				}
			}
			for range 20 {
				time.Sleep(100 * time.Millisecond)
				look("brought back")
			}
			for name := range rows {
				_, _ = r.Start(name)
				look("started by a person")
				_, _ = r.StartNow(ada, name, false, true, runtime.LetsRead)
				look("begun anew")
				_ = r.MoveTo(name, "here", runtime.LetsRead)
				look("moved here")
				_, _ = r.Restart(ada, name)
				look("restarted")
			}
			_, _, err := r.Spawn(runtime.SpawnSpec{Name: "new", AgentSlug: "sovereign-shell", Where: "here", Lets: runtime.LetsRead, Anyway: true, ByPerson: true})
			if (err == nil) != (c.runs || c.beside) {
				t.Errorf("a new one: %v", err)
			}
			for range 10 {
				time.Sleep(100 * time.Millisecond)
				look("later")
			}
			said := yard.calls() + port.calls()
			if strings.Contains(said, " run ") != c.runs {
				t.Errorf("the engines were asked for\n%s", said)
			}
			if c.beside && len(seen) == 0 {
				t.Error("this test does not see who runs beside Agenity")
			}
			end()
			<-ended
			r.Shutdown(3 * time.Second)
		})
	}
}

// copies makes of the row of "none" one for each place.
func (i *installation) copies(rows map[string]string) {
	i.t.Helper()
	all, err := i.store.DesiredAgents().List(i.t.Context())
	if err != nil || len(all) != 1 {
		i.t.Fatalf("%d rows: %v", len(all), err)
	}
	var change persistence.DesiredChange
	n := 0
	for name, where := range rows {
		if name == "none" {
			continue
		}
		n++
		spec := map[string]any{}
		if err := json.Unmarshal(all[0].Spec, &spec); err != nil {
			i.t.Fatal(err)
		}
		spec["where"] = where
		delete(spec, "home")
		b, _ := json.Marshal(spec)
		one := *all[0]
		one.AgentID, one.Name, one.Spec = "00000000-0000-4000-8000-00000000000"+string(rune('0'+n)), name, b
		change.SaveAgents = append(change.SaveAgents, &one)
	}
	if err := i.store.DesiredAgents().Change(i.t.Context(), change); err != nil {
		i.t.Fatal(err)
	}
}

// What an earlier engine has of others stays there, whatever its filter gives.
func TestContainersOfOthersStay(t *testing.T) {
	yard := program(t, "shipyard")
	program(t, "harbour")
	shut["harbour"] = ""
	t.Cleanup(func() { shut["harbour"] = usuallyShut })
	i := installed(t)
	i.begins().Close()
	i.chooses("harbour")
	yard.forgets()
	if err := os.WriteFile(filepath.Join(string(yard), "shipyard"), []byte("#!/bin/sh\necho \"$@\" >> '"+string(yard)+"/calls'\ntest \"$2\" = ps && printf 'somebodys-database\\nchepherd-agent-00000000-ann\\nchepherd-agent-old\\n'\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	i.begins()
	if said := yard.calls(); !strings.Contains(said, " ps ") || strings.Contains(said, " rm ") || strings.Contains(said, " stop ") {
		t.Errorf("it was asked for\n%s", said)
	}
}

// The same with a crash between the choice and the removal, and an engine that removes nothing now: it is asked again.
func TestOneThatRemovesNothingIsAskedAgain(t *testing.T) {
	yard := program(t, "shipyard")
	program(t, "harbour")
	shut["harbour"] = ""
	t.Cleanup(func() { shut["harbour"] = usuallyShut })
	i := installed(t)
	i.begins().Close()
	i.chooses("harbour")
	good, _ := os.ReadFile(filepath.Join(string(yard), "shipyard"))
	if err := os.WriteFile(filepath.Join(string(yard), "shipyard"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	i.begins().Close()
	i.begins().Close()
	yard.leaves("old")
	if err := os.WriteFile(filepath.Join(string(yard), "shipyard"), good, 0o755); err != nil {
		t.Fatal(err)
	}
	i.begins()
	if said := yard.calls(); !strings.Contains(said, "-old\n") {
		t.Errorf("it was asked for\n%s", said)
	}
}
