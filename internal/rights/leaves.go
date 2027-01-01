package rights

import (
	"slices"
	"time"
)

// OnlyOwner says which projects would have no owner who is here if somebody was gone. It is an ErrLast too.
type OnlyOwner struct{ Projects []string }

func (e *OnlyOwner) Error() string {
	return "They are the only owner of a project. Say who owns it from now on."
}

func (e *OnlyOwner) Is(err error) bool { return err == ErrLast }

// Leaves is for somebody who is taken out of this Agenity, the names of former projects too, or who is blocked and stays what they
// are in all of it. A project that nobody else here owns gets the owner whom heir names, else nothing changes at all. out lets them
// in no more. It is called in the step that writes this down, after every question, so nobody can make them the last owner of
// something in between: it takes no lock of this book. heirs are those who were needed, by project. The caller settles what ran on
// their word.
func (b *Book) Leaves(person, by string, stays bool, projects []string, heir func(project string) string, out func() error, may ...If) (heirs map[string]string, err error) {
	gone := false
	defer func() {
		if gone {
			b.Again()
		}
	}()
	b.change.Lock()
	defer b.change.Unlock()
	if err := asked(may); err != nil {
		return nil, err
	}
	if person == "" || person == Nobody {
		return nil, ErrLast
	}
	next, rows, only := b.access.clone(), map[string][]Who{}, &OnlyOwner{}
	heirs = map[string]string{}
	for _, project := range projects {
		was := b.rows(project)
		i := at(was, person, "")
		if i < 0 {
			continue
		}
		now := was
		if !stays {
			now = without(was, person, "")
		}
		if owns(was[i]) && len(b.hereNow(without(was, person, ""))) == 0 {
			who := heir(project)
			if who == Nobody {
				only.Projects = append(only.Projects, project)
				continue
			}
			if who == person || b.away(who) {
				return nil, ErrAway
			}
			// The first person can name an owner for a project that they are not in, themselves too: else it would be nobody's.
			if by != "" && who == by {
				return nil, ErrSelf
			}
			if by != "" && by != Nobody { // what the sign-in service says nobody here has to be allowed
				if err := b.MayGive(by, Owns.Can(), project); err != nil {
					return nil, err
				}
			}
			heirs[project] = who
			now = append(without(now, who, ""), Who{Person: who, May: Owns, By: by, Since: time.Now().UTC()})
		} else if stays {
			continue
		}
		rows[project] = now
	}
	if len(only.Projects) > 0 {
		return nil, only
	}
	if !stays {
		// The name of a former project needs no heir. When nobody is left who has it, it is the first person's, as all that is nobody's.
		for _, name := range b.former(projects) {
			if was := b.rows(name); at(was, person, "") >= 0 {
				if rows[name] = without(was, person, ""); len(rows[name]) == 0 {
					rows[name] = []Who{{May: Owns, By: Nobody, Since: time.Now().UTC()}}
				}
			}
		}
	}
	if err := out(); err != nil {
		return nil, err
	}
	gone = true
	why := given
	if !stays {
		why = left
		for id, one := range next.grants {
			if one.Kind == ToPerson && one.Who == person {
				delete(next.grants, id)
			}
		}
		for id, one := range next.groups {
			if i := one.at(person); i >= 0 {
				one.Members = slices.Delete(slices.Clone(one.Members), i, i+1)
				next.groups[id] = one
			}
		}
		if made, there := next.signIns[person]; there {
			next.signIns[person] = made.Add(-time.Millisecond) // when they come back, their newest sign-in says anew in which groups they are
		}
	}
	return heirs, b.gives(next, rows, by, why, true)
}
