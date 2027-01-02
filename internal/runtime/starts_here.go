package runtime

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/persistence"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/rules"
)

// Which connector starts the containers of agents on this computer (docs/adr/0105). A person chooses it, or Agenity takes the first that
// can. It is settled once, when Agenity begins: a container belongs to the engine that made it, and no other one finds it. What was chosen
// and cannot start one gives way to nobody: then no agent starts here, and why stands beside the place (apart.go).

const (
	again       = " and start Agenity again"
	chooseThere = " on the page Connectors, under Agents run on,"
	startedFile = "started-by" // the engines that may still have containers of this Agenity, one in a line
)

// chosenHere has the connector that a person chose for a job that is settled at the start, "" while nobody did.
func chosenHere(store persistence.Store) (func(job string) string, error) {
	if store == nil {
		return func(string) string { return "" }, nil
	}
	book, err := rules.Open(context.Background(), store.Rules())
	if err != nil {
		return nil, fmt.Errorf("who starts the agents and the Git server on this computer: %w", err)
	}
	return func(job string) string { return book.DoneBy(job, "") }, nil
}

// mayStart are the engines that persons let start containers: the one that was chosen, or each that is switched on. Where there is none,
// why says what helps.
func mayStart(chosen string) (all []places.Brought, why string) {
	var off []string
	for _, e := range places.Engines() {
		switch {
		case chosen != "" && e.ID != chosen:
		case connectors.Here.IsOff(connectors.Place, e.ID):
			off = append(off, e.Name)
		default:
			all = append(all, e)
		}
	}
	switch {
	case len(all) > 0:
		return all, ""
	case len(off) > 0:
		return nil, strings.Join(off, " and ") + either(len(off) > 1, " are", " is") + " switched off on the page Connectors. Switch it on there" + again
	case chosen != "":
		return nil, "what was chosen to start them is not there any more. Choose" + chooseThere + " who starts them," + again
	}
	return nil, noEngine(nil)
}

func either(is bool, yes, no string) string {
	if is {
		return yes
	}
	return no
}

// engineHere is the first of them that can start a container of an agent on this computer. Where none can, why says what a person does: what
// the first one needs whose program is there. say hears why the others cannot.
func engineHere(chosen string, say func(string)) (engine places.Brought, why string) {
	all, none := mayStart(chosen)
	for _, e := range all {
		help, err := e.Can(agentImage)
		if err == nil {
			return e, ""
		}
		say(fmt.Sprintf("%s starts no containers: %v", e.Name, err))
		why = cmp.Or(why, help)
	}
	why = cmp.Or(why, none, noEngine(all))
	if chosen != "" && len(all) > 0 {
		why += ". It was chosen" + chooseThere + " and there you can choose another one"
	}
	return engine, why
}

// clusterOff is the name of the connector that starts agents in the cluster of Agenity, where somebody has switched it off.
func clusterOff() string {
	for _, it := range connectors.Here.CanDo(connectors.Place) {
		if places.IsCluster(it.ID) && connectors.Here.IsOff(connectors.Place, it.ID) {
			return it.Name
		}
	}
	return ""
}

// StartsHere is who starts the containers of agents on this computer, and who could.
type StartsHere struct {
	By     string       `json:"by"`             // the connector that does it since this Agenity began, "" where none does
	Chosen string       `json:"chosen"`         // by a person, "" for the first that can
	Next   *string      `json:"next,omitempty"` // who does it from the next start on, where that is another one
	Can    []CouldStart `json:"can"`
	Idle   []string     `json:"idle"` // connectors that start containers elsewhere than where this Agenity runs
}

// CouldStart is one of those that there are. Missing is why it cannot now, and Off that somebody switched it off.
type CouldStart struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Missing string `json:"missing,omitempty"`
	Off     bool   `json:"off,omitempty"`
}

// StartedBy is the connector whose engine starts the containers of agents on this computer, "" where none does.
func (r *Runtime) StartedBy() string {
	if c, is := r.containerRuntime.(*Containers); is {
		return c.engine.ID
	}
	return ""
}

// StartsHere asks each of them, so it takes a moment. In a cluster there is nothing to choose: its own connector starts all.
func (r *Runtime) StartsHere() StartsHere {
	is := StartsHere{By: r.StartedBy(), Chosen: r.Rules().DoneBy(connectors.Place, ""), Can: []CouldStart{}, Idle: []string{}}
	for _, it := range connectors.Here.CanDo(connectors.Place) {
		if places.Has(it.ID) && places.IsCluster(it.ID) != places.InCluster() {
			is.Idle = append(is.Idle, it.ID)
		}
	}
	if places.InCluster() {
		return is
	}
	next := ""
	for _, e := range places.Engines() {
		one := CouldStart{ID: e.ID, Name: e.Name, Off: connectors.Here.IsOff(connectors.Place, e.ID)}
		if help, err := e.Can(agentImage); err != nil {
			one.Missing = cmp.Or(help, noEngine([]places.Brought{e}))
		} else if next == "" && !one.Off && (is.Chosen == "" || is.Chosen == e.ID) {
			next = e.ID
		}
		is.Can = append(is.Can, one)
	}
	if next != is.By {
		is.Next = &next
	}
	return is
}

// removesOfBefore removes what engines that start no agents any more still have of this Agenity: nobody else finds it, and an agent that
// comes back would be there twice. An engine that does not answer now is asked at the next start again. Where nothing is written down yet,
// each engine of this computer may have something from before there was this file.
func (r *Runtime) removesOfBefore() {
	path := filepath.Join(r.stateDir, startedFile)
	b, err := os.ReadFile(path)
	unknown := err != nil && !places.InCluster()
	mayHave := func(e places.Brought) bool {
		if unknown {
			_, err := exec.LookPath(e.Command()[0])
			return err == nil
		}
		return slices.Contains(strings.Fields(string(b)), e.ID)
	}
	now := r.StartedBy()
	left := []string{}
	for _, e := range places.Engines() {
		if e.ID == now || !mayHave(e) {
			continue
		}
		if _, all := r.reapsFrom(&Containers{engine: e, instanceUUID: r.instanceUUID}); !all {
			left = append(left, e.ID)
		}
	}
	if now != "" {
		left = append(left, now)
	}
	is := strings.Join(left, "\n")
	if is == strings.TrimSpace(string(b)) {
		return
	}
	if err := os.WriteFile(path, []byte(is+"\n"), 0o600); err != nil {
		fmt.Fprintf(os.Stderr, "[chepherd-runtime-detect] who starts the agents could not be written down: %v\n", err)
	}
}
