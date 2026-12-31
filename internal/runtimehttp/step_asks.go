package runtimehttp

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/a2a"
	"github.com/agenity-org/agenity/internal/buildings"
	"github.com/agenity-org/agenity/internal/foryou"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/steps"
	"github.com/agenity-org/agenity/internal/vault"
)

// StepAsks lays what somebody says yes or no to before a run into their Inbox, as every other approval (docs/adr/0059, 5; 0065).
type StepAsks struct {
	Rt      *runtime.Runtime
	Known   *people.People
	Vault   func() *vault.Vault
	Cluster func(id string) string                                                      // what a person calls it
	Between func(ctx context.Context, repo, from, to string) (some []string, count int) // which commits the second has and the first has not
}

// Asks is the ID of what lies there now. It lies there for whoever has accepted the step, and for nobody else.
func (a StepAsks) Asks(all *steps.Steps, r steps.Run, step steps.Step) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	around := steps.Around{Key: func(id string) string { return a.key(r.Person, id) }, Cluster: a.Cluster, In: a.Rt.PersonsClock(r.Person).Location()}
	if a.Between != nil {
		around.Commits = func(repo, from, to string) ([]string, int) { return a.Between(ctx, repo, from, to) }
	}
	is := all.Approval(r, step, around)
	if at, _ := a.Rt.Standing(r.Agent); at.Team != "" { // else they work at this repository from another project
		if book := a.Rt.Rights(); book == nil || book.In(at.Team, r.Person).Has(rights.SeeProject) {
			is.Team = at.Team
		}
	}
	if is.Why != "" {
		is.Private = a.Rt.PrivateOf(r.Agent)
		if readers, only := a2a.WhoReads(is.Private); only && !slices.Contains(readers, r.Person) {
			is.Why, is.Private = r.Agent+" gives a reason, and it can be read only by those who read what "+r.Agent+" writes.", ""
		}
	}
	is, _ = a.Rt.Puts(is)
	if is.Person != r.Person {
		a.Rt.ForYou().End(is.ID, foryou.Gone, "Only whoever has accepted the step can answer this.", time.Now())
		return "", errors.New("whoever has accepted this step cannot be asked now. Somebody who orders work here has to read it and accept it once more")
	}
	return is.ID, nil
}

// key is what this person calls a key of the vault, "" when it is not theirs.
func (a StepAsks) key(person, id string) string {
	whose := a.Known.OwnerOf(people.Subscription, id)
	if whose == a.Known.First() { // that one is "" everywhere
		whose = ""
	}
	if v := a.Vault(); v != nil && whose == person {
		for _, one := range v.ListByProvider(vault.StepKey) {
			if one.ID == id {
				return one.Label
			}
		}
	}
	return ""
}

// ClusterCalled is what a person calls the cluster in which a step runs, "" for the place that is Agenity's own.
func ClusterCalled(all *buildings.Buildings, id string) string {
	if all != nil && id != "" {
		for _, one := range all.List() {
			if one.ID == id {
				return one.Name
			}
		}
	}
	return id
}
