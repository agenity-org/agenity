package cmd

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync/atomic"
	"time"

	"github.com/agenity-org/agenity/internal/board"
	"github.com/agenity-org/agenity/internal/buildings"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/delivery"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/ledger"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/runtimehttp"
	"github.com/agenity-org/agenity/internal/safety"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/vault"
)

// openSteps opens the steps that need a key (docs/adr/0059). It is nil where there are no rounds, because their boxes are
// what a step runs in, or when the state cannot be read. signsIn is whether people show here who they are.
func openSteps(rt *runtime.Runtime, rounds *delivery.Rounds, keys *stepKeys, tell func(agent, text string) error, known *people.People, clusters *buildings.Buildings, stateDir string, signsIn bool, out *releases) *steps.Steps {
	if rounds == nil {
		return nil
	}
	asks := runtimehttp.StepAsks{Rt: rt, Known: known, Vault: keys.vault.Load, Between: rounds.Between, Cluster: func(id string) string { return runtimehttp.ClusterCalled(clusters, id) }}
	var all *steps.Steps
	all, err := steps.Open(steps.Options{
		Limits: rt.LimitAt, MayAsk: rt.MayAskAt,
		Dir: filepath.Join(stateDir, "steps"), Key: keys.get, Alone: rt.StaysAlone, Main: rounds.GreenMain, People: runtimehttp.StepPeople{Known: known, Rt: rt}, World: stepWorld{rt, tell, &all, stateDir, asks, out},
		Boxes: delivery.StepBoxes{Rounds: rounds, Programs: &safety.Programs{Dir: filepath.Join(stateDir, "safety", "programs"), From: os.Getenv("CHEPHERD_SAFE_PROGRAMS")}, Tool: rt.StepTool},
		Tools: rt.StepTools,
		Off: func() string {
			if !signsIn {
				return "No step with a key can run here, because Agenity asks nobody who they are: an agent could say yes in your name. Start it without AGENITY_AUTH_MODE=none."
			}
			return ""
		},
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "warning: no step with a key can run: %v\n", err)
		return nil
	}
	rt.WhenSaid(steps.Follows, all.Said)
	return all
}

// ─── the keys ────────────────────────────────────────────────────

// stepKeys brings a key at the moment in which a program gets it.
type stepKeys struct {
	rt       *runtime.Runtime
	stateDir string
	mounted  string // a folder that the installation brings, "" for none
	vault    atomic.Pointer[vault.Vault]
}

var aKeyFile = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)

func (k *stepKeys) get(_ context.Context, repo string, from steps.Source) ([]byte, error) {
	switch from.Kind {
	case steps.FromVault:
		v := k.vault.Load()
		if v == nil {
			return nil, errors.New("the vault is not open")
		} else if !v.IsStepKey(from.ID) { // the others can be there for agents
			return nil, errors.New("it was taken out of the vault")
		}
		is, err := v.GetValue(from.ID, connectors.InHand())
		return []byte(is), err
	case steps.FromMounted:
		if k.mounted == "" || !aKeyFile.MatchString(from.ID) {
			return nil, errors.New("this installation brings no such file")
		}
		f, err := os.Open(filepath.Join(k.mounted, from.ID))
		if err != nil {
			return nil, errors.New("the installation does not bring this file any more")
		}
		defer f.Close()
		return io.ReadAll(io.LimitReader(f, 64<<10))
	case steps.FromGit:
		account, err := k.rt.RepositoryAccess(repo, "") // only the first person gives a step a sign-in at a Git server, and answers for it
		if err != nil {
			return nil, err
		} else if account == nil {
			return nil, errors.New("Agenity has no sign-in at the Git server of this project")
		} else if err := account.Fresh(k.stateDir); err != nil {
			return nil, err
		} else if account.Token == "" {
			return nil, errors.New("Agenity has no sign-in at the Git server of this project")
		}
		return []byte(account.Token), nil
	}
	return nil, errors.New("nobody knows where it comes from")
}

// names are the keys that the installation brings as files.
func (k *stepKeys) names() (all []string) {
	if k.mounted == "" {
		return nil
	}
	found, _ := os.ReadDir(k.mounted)
	for _, one := range found {
		if is, err := os.Stat(filepath.Join(k.mounted, one.Name())); err == nil && is.Mode().IsRegular() && aKeyFile.MatchString(one.Name()) {
			all = append(all, one.Name())
		}
	}
	return all
}

// kept says whether there is a key that no agent may read, see runtime.KeepsFromAgents.
func (k *stepKeys) kept() runtime.Kept {
	if len(k.names()) == 0 && !k.holds(vault.StepKey) {
		return runtime.Kept{}
	}
	return runtime.Kept{What: "the keys of steps", Then: "As long as it is there, no step with a key runs."}
}

// keptOfPeople is the same for the sign-ins where the documents of people lie (docs/adr/0050) and for those at services (docs/adr/0090),
// while several people are here: an agent of one could read with the sign-in of another one.
func (k *stepKeys) keptOfPeople(known *people.People) func() runtime.Kept {
	return func() runtime.Kept {
		is := runtime.Kept{What: "the sign-ins of people elsewhere"}
		switch {
		case !known.Several():
			return runtime.Kept{}
		case k.holds(sources.TokenKind):
			is.Then = "As long as it is there, no documents from elsewhere are read."
		case !k.holds(vault.ThereKey):
			return runtime.Kept{}
		}
		return is
	}
}

// holds says whether something of this kind lies in the vault.
func (k *stepKeys) holds(kind string) bool {
	if v := k.vault.Load(); v != nil {
		return len(v.ListByProvider(kind)) > 0
	}
	return vault.Holds(filepath.Join(k.stateDir, "vault.json"), kind) // it is not open yet, or nobody can open it
}

// ─── the others ──────────────────────────────────────────────────

// stepWorld lets the person, the agents, the ticket and the log know of a run.
type stepWorld struct {
	rt       *runtime.Runtime
	tell     func(agent, text string) error
	steps    **steps.Steps
	stateDir string
	asks     runtimehttp.StepAsks
	out      *releases // nil where nobody writes what went out
}

func (w stepWorld) Asks(r steps.Run, step steps.Step, _ []steps.Run) (string, error) {
	return w.asks.Asks(*w.steps, r, step)
}

func (w stepWorld) Offers(step steps.Step)    { w.asks.Offers(step) }
func (w stepWorld) Settled(repo, name string) { w.asks.Settled(repo, name) }

func (w stepWorld) Ends(question, why string) {
	w.rt.ForYou().End(question, foryou.Gone, why, time.Now())
}

func (w stepWorld) Waits(question string) bool {
	is, there := w.rt.ForYou().One(question)
	return there && is.Open()
}

func (w stepWorld) Hears(r steps.Run) {
	log := func(by string, kind ledger.Kind, how string) { w.rt.StepWent(r.Repo, r.Ticket, by, kind, r.ID, how) }
	switch r.State {
	case steps.Asked:
		log(r.Agent, ledger.StepAsked, "")
	case steps.Waits:
		if r.Yes != nil && (r.Yes.Itself || r.Yes.Step) {
			log(r.Agent, ledger.StepAsked, "")
			log("", ledger.StepAnswered, "itself")
		} else if r.Words == "" {
			log("", ledger.StepAnswered, "yes")
		}
	case steps.Runs:
		log(r.Agent, ledger.StepBegan, "")
	case steps.Refused:
		log("", ledger.StepAnswered, "no")
		w.hears(r)
	case steps.Done, steps.Failed, steps.Stopped, steps.Unknown, steps.Past:
		log(r.Agent, ledger.StepOver, string(r.State))
		if r.Ticket > 0 && r.Began != nil {
			go w.atTicket(r)
		}
		w.hears(r)
		if r.State == steps.Done && w.out != nil {
			go func() { w.out.ran(r, (*w.steps).Show(context.Background(), r.Repo).Runs) }()
		}
	}
}

func (w stepWorld) atTicket(r steps.Run) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	text := fmt.Sprintf("Agenity ran the step **%s** (%s): %s\n\n%s\n\n%s", r.Step, r.ID, r.How(), r.Does, r.With())
	if err := (board.Rounds{StateDir: w.stateDir}).Comment(ctx, r.Repo, r.Ticket, text); err != nil {
		fmt.Fprintf(os.Stderr, "[steps] the end of %s does not stand at ticket #%d: %v\n", r.ID, r.Ticket, err)
	}
}

// asker is who asked for a run, as it is called now: the same agent, or who goes on under its name in the same project. It is
// "" when it is gone. An agent of another project can have that name by now, and it hears nothing.
func (w stepWorld) asker(r steps.Run) string {
	if name := w.rt.NameNow(r.AgentID); name != "" {
		return name
	} else if is, runs := w.rt.Standing(r.Agent); runs && runtime.RepoAddress(w.rt.TicketRepo(is)) == r.Repo {
		return r.Agent
	}
	return ""
}

// hears tells whoever asked how it ended. When it cannot hear it yet, tellsLater tries it again.
func (w stepWorld) hears(r steps.Run) {
	if r.Agent == "" {
		return
	}
	name := w.asker(r)
	if name == "" { // the page shows the run
		(*w.steps).Heard(r.ID)
		return
	}
	if err := w.tell(name, r.ForAgent((*w.steps).UndoneBy(r.Repo, r.Step))); err != nil {
		fmt.Fprintf(os.Stderr, "[steps] %s does not hear yet how %s ended: %v\n", name, r.ID, err)
		return
	}
	(*w.steps).Heard(r.ID)
}

func tellsLater(ctx context.Context, all *steps.Steps, w stepWorld) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		late := all.NotHeard()
		slices.Reverse(late)
		for _, r := range late[:min(len(late), 20)] {
			w.hears(r)
		}
	}
}
