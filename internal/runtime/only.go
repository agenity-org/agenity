package runtime

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/a2a"
)

// An agent that has got the words of documents which not everybody may open can say them in every sentence that follows, and no
// program sees in which. So it has a mark from then on: the persons who may open all that it has got. What it says is read by them
// alone (docs/adr/0029, 6d). Whoever gets words of it has the same mark, and so has the agent that goes on with its work. The mark
// stays as long as the agent does: a new agent begins without one.
//
// The mark is a list of persons, "" for the first one, and nil while everybody reads it.

func onlyOf(only *[]string) string {
	if only == nil {
		return a2a.ForEverybody
	}
	return a2a.OnlyFor(*only)
}

// PrivateOf is the Private of what an agent says now, "" when everybody reads it.
func (r *Runtime) PrivateOf(agent string) string {
	if persons, only := r.OnlyFor(agent); only {
		return a2a.OnlyFor(persons)
	}
	return ""
}

func mayRead(only *[]string, person string) bool {
	return only == nil || slices.Contains(*only, person)
}

// both is what holds for something that is made of two things.
func both(a, b *[]string) *[]string {
	if a == nil || b == nil {
		return cmp.Or(a, b)
	}
	all := slices.DeleteFunc(slices.Clone(*a), func(p string) bool { return !slices.Contains(*b, p) })
	return &all
}

// OnlyFor are the persons who read what an agent says. only is false when that is everybody.
func (r *Runtime) OnlyFor(agent string) (persons []string, only bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if d := r.wantedLocked(agent); d != nil && d.only != nil {
		return slices.Clone(*d.only), true
	}
	return nil, false
}

// Opens notes that an agent gets words that only these persons may read, before it has them. With an error it must not get them:
// after the next start nobody would know it.
func (r *Runtime) Opens(by Caller, persons []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	d := r.desired[by.ID]
	if d == nil {
		return errors.New("there is no such agent any more")
	}
	return r.opensLocked(d, &persons)
}

func (r *Runtime) opensLocked(d *desired, only *[]string) error {
	was := d.only
	if d.only = both(was, only); d.only == nil || was != nil && len(*was) == len(*d.only) {
		return nil
	}
	err := r.saveLocked(d)
	if err != nil {
		d.only = was // it does not get them, and the next one that it asks for is noted again
	}
	r.pasts.isOnlyFor(d)
	return err
}

// ItselfOpens is Opens for the conversation that Agenity itself has now. The next one begins without it, see begins.
func (r *Runtime) ItselfOpens(persons []string) {
	r.itself.mu.Lock()
	defer r.itself.mu.Unlock()
	r.itself.only = both(r.itself.only, &persons)
}

// ItselfGives is HearsFrom for what Agenity itself writes to an agent out of the conversation that it has now, with the Private of
// that message.
func (r *Runtime) ItselfGives(name string) (private string, err error) {
	r.itself.mu.Lock()
	only := r.itself.only
	r.itself.mu.Unlock()
	if only == nil {
		return a2a.ForEverybody, nil
	}
	r.mu.Lock()
	to := Caller{Name: name}
	if d := r.wantedLocked(name); d != nil {
		to.ID = d.id
	}
	r.mu.Unlock()
	if r.othersRead(to, *only) {
		return "", fmt.Errorf("this conversation has words of documents that only %s may open, and others read what %s says. So nothing was passed on. Open the chat with %[2]s for the person with connect, and tell them why they write it there themselves", r.namesOf(*only), name)
	}
	return a2a.OnlyFor(*only), r.Opens(to, *only)
}

// othersRead says whether somebody reads what an agent says who is none of these persons.
func (r *Runtime) othersRead(to Caller, persons []string) bool {
	read, only := r.OnlyFor(to.Name)
	if !only {
		if read = r.ReadAlong(to); len(read) == 0 {
			return true // it gets what everybody may read, as the agent of an automation does
		}
	}
	return slices.ContainsFunc(read, func(p string) bool { return !slices.Contains(persons, p) })
}

// HearsFrom is Opens for an agent that gets words of another one, with all that this one has got. With an error it must not get
// them: they would close its conversation to somebody who reads it.
func (r *Runtime) HearsFrom(to Caller, from string) error {
	persons, only := r.OnlyFor(from)
	if !only {
		return nil
	}
	r.mu.Lock()
	d, one := r.desired[to.ID], r.wantedLocked(from)
	if d == nil || one == nil || d == one {
		r.mu.Unlock()
		return nil
	}
	to.Name = d.spec.Name
	r.mu.Unlock()
	if r.othersRead(to, persons) {
		return fmt.Errorf("%s has read documents that only %s may open, and others read what %s says. So %[3]s gets no words of %[1]s. %[2]s can say there what matters", from, r.namesOf(persons), to.Name)
	}
	return r.Opens(to, persons)
}

// marks is HearsFrom for a message on its way, and gives it its Private. Agenity itself carries words from one project to another,
// so it gets none of such an agent.
func (r *Runtime) marks(msg *a2a.Message) error {
	persons, only := r.OnlyFor(msg.From)
	if !only || IsPerson(msg.From) {
		return nil
	}
	if msg.ContextID == Itself {
		return fmt.Errorf("you have read documents that only %s may open, so nothing that you write goes to another project, also not through Agenity. Tell them with agenity.send_to_session to operator, and they decide what goes there", r.namesOf(persons))
	}
	msg.Private = a2a.OnlyFor(persons)
	r.mu.Lock()
	to := Caller{Name: msg.ContextID}
	if info := r.info[msg.ContextID]; info != nil {
		to.Name = info.Name
	}
	if d := r.wantedLocked(to.Name); d != nil {
		to.ID = d.id
	}
	r.mu.Unlock()
	return r.HearsFrom(to, msg.From)
}

func (r *Runtime) namesOf(persons []string) string {
	r.itself.mu.Lock()
	p := r.itself.people
	r.itself.mu.Unlock()
	var names []string
	for _, id := range persons {
		if p != nil && r.isHere(id) {
			names = append(names, p.NameOf(id))
		}
	}
	slices.Sort(names)
	return cmp.Or(strings.Join(names, " and "), "whoever has connected them")
}
