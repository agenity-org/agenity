package runtime

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Several projects run at the same time, and the agents of one know nothing of the others: they
// are not in each other's lists, and nobody writes to, looks at, moves or stops an agent of
// another project (docs/adr/0014). What one has to know from the other goes over the person.
//
// A project is what hangs together: a lead with everybody below it, and everybody who is in a
// team with one of them. A person can open a channel from one team to another.
//
// It is a wall for the tools. What an agent can read on the disk is a question of where it
// runs, see the places in the register.

// Reach is whom an agent may see and write to. The zero value is nobody.
type Reach struct {
	all        bool // a person, and who looks after all of them for a person
	see, write map[string]bool
	teams      map[string]bool // its own; and that it may look at
	known      map[string]bool // every agent, and "team "+name where somebody is in it
}

// Everybody is the reach of a person.
func Everybody() Reach { return Reach{all: true} }

// Sees says whether it may know of that agent, and Writes whether it may write to it or change
// it. A name that nobody has is no secret: the tool itself says so.
func (r Reach) Sees(name string) bool   { return r.all || r.see[name] || !r.known[name] }
func (r Reach) Writes(name string) bool { return r.all || r.write[name] || !r.known[name] }

// SeesTeam is the same for a team. One in which nobody is belongs to no project yet.
func (r Reach) SeesTeam(name string) bool { return r.all || r.teams[name] || !r.known["team "+name] }

// ReachOf is the reach of a caller at this moment.
func (r *Runtime) ReachOf(by Caller) Reach {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.nowLocked(by)
	me, _ := r.standingLocked(name)
	if me.id == itselfID || me.Is(RoleMemberShepherd) { // only a person makes one, to look after all teams
		return Everybody()
	}
	type agent struct {
		name, top string
		teams     []string
	}
	var all []agent
	reach := Reach{see: map[string]bool{name: true}, write: map[string]bool{name: true}, teams: map[string]bool{}, known: map[string]bool{}}
	for _, d := range r.desired {
		s, _ := r.standingLocked(d.spec.Name)
		one := agent{d.spec.Name, d.id, s.Teams}
		for _, team := range s.Teams {
			reach.known["team "+team] = true
		}
		if above := d.above(); len(above) > 0 {
			one.top = above[len(above)-1]
		}
		all = append(all, one)
		reach.known[one.name] = true
	}
	tops := map[string]bool{}
	for more := true; more; {
		more = false
		for _, one := range all {
			inTeam := slices.ContainsFunc(one.teams, func(t string) bool { return reach.teams[t] })
			if one.name != name && !tops[one.top] && !inTeam {
				continue
			}
			before := len(tops) + len(reach.teams) + len(reach.write)
			tops[one.top], reach.write[one.name], reach.see[one.name] = true, true, true
			for _, t := range one.teams {
				reach.teams[t] = true
			}
			more = more || len(tops)+len(reach.teams)+len(reach.write) > before
		}
	}
	reach.write[Itself] = true // it carries a word to another project, see itself.go
	own := reach.teams
	reach.teams = map[string]bool{}
	for t := range own {
		reach.teams[t] = true
	}
	for _, g := range r.grants {
		if !own[g.FromTeam] {
			continue
		}
		reach.teams[g.ToTeam] = true
		for _, one := range all {
			if slices.Contains(one.teams, g.ToTeam) {
				reach.see[one.name] = true
				reach.write[one.name] = reach.write[one.name] || g.Scope != "read"
			}
		}
	}
	hidden := map[string]bool{}
	for _, one := range all {
		for _, t := range one.teams {
			hidden[t] = hidden[t] || !reach.see[one.name]
		}
	}
	for t, some := range hidden { // a team of agents that it all sees is no secret either
		reach.teams[t] = reach.teams[t] || !some
	}
	for _, one := range all { // an agent answers to its IDs too
		d := r.wantedLocked(one.name)
		if d == nil {
			continue
		}
		for _, id := range []string{d.id, r.byName[one.name]} {
			if id != "" {
				reach.known[id], reach.see[id], reach.write[id] = true, reach.see[one.name], reach.write[one.name]
			}
		}
	}
	return reach
}

func channelsPath(stateDir string) string { return filepath.Join(stateDir, "channels.json") }

// readChannels are the channels between teams that a person opened.
func readChannels(stateDir string) (all []Grant) {
	b, err := os.ReadFile(channelsPath(stateDir))
	if err == nil {
		err = json.Unmarshal(b, &all)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintf(os.Stderr, "[agenity-projects] the channels between teams cannot be read, so there are none: %v\n", err)
	}
	return all
}

// GrantChannel lets the agents of one team see ("read") those of another one, or write to them
// too ("write", "both").
func (r *Runtime) GrantChannel(fromTeam, toTeam, scope string) error {
	if !slices.Contains([]string{"read", "write", "both"}, scope) {
		return fmt.Errorf("the scope is read, write or both, not %q", scope)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	is := func(g Grant) bool { return g.FromTeam == fromTeam && g.ToTeam == toTeam }
	all := append(slices.DeleteFunc(slices.Clone(r.grants), is), Grant{FromTeam: fromTeam, ToTeam: toTeam, Scope: scope})
	b, err := json.MarshalIndent(all, "", "  ")
	if err != nil {
		return err
	}
	path := channelsPath(r.stateDir)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	if err := os.Rename(path+".tmp", path); err != nil {
		return err
	}
	r.grants = all
	return nil
}
