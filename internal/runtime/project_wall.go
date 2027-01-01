package runtime

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/agenity-org/agenity/internal/rights"
)

// Several projects run at the same time, and the agents of one know nothing of the others: they
// are not in each other's lists, and nobody writes to, looks at, moves or stops an agent of
// another project (docs/adr/0014). What one has to know from the other goes over the person.
//
// A project is what hangs together: a lead with everybody below it, and everybody who is in a
// team with one of them. A person can open a channel from one team to another.
//
// Behind each agent is a person, who ordered its work. What that one may not look at (docs/adr/0062) no agent of theirs
// sees either, also not one that looks after all projects.
//
// It is a wall for the tools. What an agent can read on the disk is a question of where it
// runs, see the places in the register.

// Reach is whom an agent may see and write to. The zero value is nobody.
type Reach struct {
	all        bool                  // a person, and who looks after all of them for a person
	may        map[string]rights.Can // what the person behind it may there, where that is not all, named as in known
	see, write map[string]bool
	teams      map[string]bool // its own; and that it may look at
	known      map[string]bool // every agent, and "team "+name where somebody is in it
}

// Everybody is the reach of the program itself, which works for all projects.
func Everybody() Reach { return Reach{all: true} }

// Sees says whether it may know of that agent, and Writes whether it may write to it or change
// it. A name that nobody has is no secret: the tool itself says so.
func (r Reach) Sees(name string) bool {
	return r.Allows(name, rights.SeeProject) && (r.all || r.see[name] || !r.known[name])
}
func (r Reach) Writes(name string) bool {
	return r.Allows(name, rights.OrderWork) && (r.all || r.write[name] || !r.known[name])
}

// Reads says whether it may read what that agent says and does.
func (r Reach) Reads(name string) bool { return r.Sees(name) && r.Allows(name, rights.ReadHistory) }

// OnlyLooks says whether the person behind it sees that agent and orders no work there.
func (r Reach) OnlyLooks(name string) bool { return r.Sees(name) && !r.Allows(name, rights.OrderWork) }

// Allows says whether the person behind it has a permission with that agent, or in the project "team "+name.
func (r Reach) Allows(name string, needs rights.Can) bool {
	can, less := r.may[name]
	return !less || can.Has(needs)
}

// SeesTeam is the same for a team. One in which nobody is belongs to no project yet.
func (r Reach) SeesTeam(name string) bool {
	return r.Allows("team "+name, rights.SeeProject) && (r.all || r.teams[name] || !r.known["team "+name])
}

// ReachOfPerson is the reach of a person: the projects that they may look at.
func (r *Runtime) ReachOfPerson(person string) Reach {
	several := r.several()
	r.mu.Lock()
	defer r.mu.Unlock()
	return Reach{all: true, may: r.lessLocked(Asker{Person: person, Looks: true}, several, "")}
}

// Asker is who wants to know or to do something: a person, or an agent.
type Asker struct {
	Person string // as in SpawnSpec.For
	Looks  bool   // they look themselves, so what they have opened to look at counts too: that is for their own eyes
	Agent  string // the name of an agent. Then the two above say nothing
}

// RightOver is what somebody may do with an agent, and false when there is none of this name or ID.
func (r *Runtime) RightOver(agent string, by Asker) (may rights.Can, known bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	agent = r.anyIDLocked(agent)
	if _, known := r.standingLocked(agent); !known {
		return 0, false
	}
	return r.rightOverLocked(agent, by), true
}

// RightIn is what somebody may do in a project.
func (r *Runtime) RightIn(project string, by Asker) rights.Can {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.rightInLocked([]string{project}, NoPerson, by)
}

// anyIDLocked is the name of an agent that is named by one of its IDs, which it answers to as well.
func (r *Runtime) anyIDLocked(agent string) string {
	if d := r.desired[agent]; d != nil {
		return d.spec.Name
	}
	if info := r.info[agent]; info != nil {
		return info.Name
	}
	return agent
}

// IDNow is the lasting ID of the agent that has this name now, or the name when there is none.
func (r *Runtime) IDNow(agent string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	agent = r.anyIDLocked(agent)
	if d := r.wantedLocked(agent); d != nil {
		return d.id
	}
	return cmp.Or(r.byName[agent], agent)
}

// RightThen is RightOver for what was written down at that time. The agent that had the name then can be gone since, or have
// another name or be in another project, and another project can have one of that name now. A name says nothing of the time
// before the agent had it there: that was another agent, and it is false as for one that nobody knows.
func (r *Runtime) RightThen(agent string, by Asker, at time.Time) (may rights.Can, known bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, one := range r.gone[agent] {
		if !at.After(one.until) {
			if at.Before(one.since) {
				return 0, false
			}
			return r.rightInLocked(one.teams, one.by, by), true
		}
	}
	name := r.anyIDLocked(agent)
	last := len(r.gone[agent]) - 1
	if _, here := r.standingLocked(name); !here && last >= 0 { // written down in the moment after it was gone
		return r.rightInLocked(r.gone[agent][last].teams, r.gone[agent][last].by, by), true
	} else if !here {
		return 0, false
	}
	if d := r.wantedLocked(name); d != nil && at.Before(d.hereSince()) {
		return 0, false
	}
	return r.rightOverLocked(name, by), true
}

// nameSince is since when d has its name. What was said to or by one of that name before is of another agent.
func (d *desired) nameSince() time.Time {
	since := d.created
	if !d.named.IsZero() {
		since = d.named
	}
	return since.Truncate(time.Millisecond) // the time of a message is kept less exactly
}

// hereSince is since when d has its name in the projects that it is in now.
func (d *desired) hereSince() time.Time {
	if d.moved.After(d.nameSince()) {
		return d.moved.Truncate(time.Millisecond)
	}
	return d.nameSince()
}

// movesAwayLocked notes where an agent was until now. It is in other projects from now on, and whoever reads there does not read
// what it has said here.
func (r *Runtime) movesAwayLocked(name string) {
	r.isGoneLocked(name)
	if d := r.wantedLocked(name); d != nil {
		d.moved = time.Now().UTC()
	}
}

// wasThere is where an agent was until it was gone, got another name or went to another project.
type wasThere struct {
	teams []string
	by    string // who had ordered its work
	since time.Time
	until time.Time
}

// mostGone is how many of them are remembered under one name. The list of events, which asks for them, is short too, and
// neither outlives the daemon.
const mostGone = 20

func (r *Runtime) isGoneLocked(name string) {
	s, known := r.standingLocked(name)
	if !known {
		return
	}
	one := wasThere{teams: s.Teams, until: time.Now()}
	if d := r.wantedLocked(name); d != nil {
		one.by, one.since = d.spec.order().Person, d.hereSince()
	}
	if r.gone == nil {
		r.gone = map[string][]wasThere{}
	}
	all := append(r.gone[name], one)
	r.gone[name] = all[max(0, len(all)-mostGone):]
}

// rightOverLocked is what somebody may do with an agent: what they may in each project that it is in. One that is in none is of
// whoever ordered it, and of the first person.
func (r *Runtime) rightOverLocked(name string, by Asker) rights.Can {
	s, _ := r.standingLocked(name)
	orderer := ""
	if d := r.wantedLocked(name); d != nil {
		orderer = d.spec.order().Person
	}
	return r.rightInLocked(s.Teams, orderer, by)
}

// rightInLocked is the least of what somebody may in these projects. In its own an agent may what whoever ordered its work may.
// What it finds in another one all hear who read its own, and what it asks for there one of them can have told it: so there it
// may what each of them may.
func (r *Runtime) rightInLocked(teams []string, orderer string, by Asker) rights.Can {
	if by.Agent == "" {
		in := (*rights.Book).In
		if by.Looks {
			in = (*rights.Book).Of
		}
		return r.personIn(teams, orderer, by.Person, in)
	}
	d := r.wantedLocked(by.Agent)
	if d == nil {
		return 0
	}
	its, _ := r.standingLocked(d.spec.Name)
	person := d.spec.order().Person
	may := r.personIn(teams, orderer, person, (*rights.Book).In)
	others := slices.DeleteFunc(slices.Clone(teams), func(team string) bool { return slices.Contains(its.Teams, team) })
	if len(teams) > 0 && len(others) == 0 {
		return may
	}
	for _, team := range its.Teams {
		for _, one := range r.readers(team, person) {
			may &= r.personIn(others, orderer, one, (*rights.Book).In)
		}
	}
	return may
}

// personIn is that of a person. in is what they may in one project.
func (r *Runtime) personIn(teams []string, by, person string, in func(book *rights.Book, project, person string) rights.Can) rights.Can {
	if person == NoPerson {
		return 0
	}
	may, book := rights.InProject, r.rights.Load()
	least := func(one rights.Can) { may &= one }
	noProject := func() {
		if person != "" && by != person {
			least(0)
		} else if book != nil && book.StartsNothing(person) { // the book says it of each project
			least(^rights.OrderWork)
		}
	}
	if len(teams) == 0 {
		noProject()
	}
	for _, team := range teams {
		switch {
		case team == "default" || team == trialTeam:
			noProject()
		case book != nil:
			least(in(book, team, person))
		case person != "":
			least(0)
		}
	}
	return may
}

// OwnsProject says whether somebody may open a project to others.
func (r *Runtime) OwnsProject(project, person string) bool {
	book := r.rights.Load()
	return book == nil || !r.several() || book.Of(project, person).Has(rights.ChangePeople)
}

// lessLocked is what somebody may with the agents and in the teams where they may not all. The agent me is not among them: it
// knows itself.
func (r *Runtime) lessLocked(by Asker, several bool, me string) map[string]rights.Can {
	book, less := r.rights.Load(), map[string]rights.Can{}
	if book == nil || !several {
		return less
	}
	note := func(name string, can rights.Can) {
		if name != "" && !can.Has(rights.InProject) {
			less[name] = can
		}
	}
	project := func(team string) {
		if team != "default" && team != trialTeam {
			note("team "+team, r.rightInLocked([]string{team}, NoPerson, by))
		}
	}
	for name := range r.teams {
		project(name)
	}
	for _, d := range r.desired {
		name := d.spec.Name
		s, _ := r.standingLocked(name)
		for _, team := range s.Teams {
			project(team)
		}
		if name == me {
			continue
		}
		can := r.rightOverLocked(name, by)
		for _, id := range []string{name, d.id, r.byName[name]} {
			note(id, can)
		}
	}
	return less
}

// ReachOf is the reach of a caller at this moment.
func (r *Runtime) ReachOf(by Caller) Reach {
	several, speaksFor := r.several(), r.ItselfSpeaksFor()
	r.mu.Lock()
	defer r.mu.Unlock()
	name := r.nowLocked(by)
	me, _ := r.standingLocked(name)
	if me.id == itselfID {
		return Reach{all: true, may: r.lessLocked(Asker{Person: speaksFor}, several, name)}
	}
	may := r.lessLocked(Asker{Agent: name}, several, name)
	for _, id := range []string{Itself, itselfID, r.byName[Itself]} { // each agent writes to it, whoever has ordered its work, see itself.go
		if can, less := may[id]; less {
			may[id] = can | rights.OrderWork
		}
	}
	if me.Is(RoleMemberShepherd) { // only a person makes one, to look after all their teams
		return Reach{all: true, may: may}
	}
	type agent struct {
		name, top string
		teams     []string
	}
	var all []agent
	reach := Reach{may: may, see: map[string]bool{name: true}, write: map[string]bool{name: true}, teams: map[string]bool{}, known: map[string]bool{}}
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
