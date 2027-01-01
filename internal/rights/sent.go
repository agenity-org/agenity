package rights

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
)

// A sign-in service can say by itself which groups there are and who is in them (docs/adr/0084), so that a group can have a role before
// anybody of it has signed in. They are groups of the sign-in as those that come with each sign-in, and nobody changes them here. Where
// there is one of them, only they count: what a sign-in names besides is an older word of the same service.

var (
	// ErrSent is for a group that the service has not sent.
	ErrSent = errors.New("The sign-in service has sent no such group.")
	// ErrSentName is for two groups of the service with one name.
	ErrSentName = errors.New("The sign-in service has sent another group with this name already.")
)

// bySignIn says whether a group comes with each sign-in alone.
func (g Group) bySignIn() bool { return g.Source == GroupSignIn && g.Sent == "" }

// SendsGroup takes over what the service says of a group by itself: of one that it has sent before, or without an ID of another one. as is
// the ID that it has there. Who is not known here is left out. A group that a sign-in has named goes on as this one, with its roles.
func (b *Book) SendsGroup(id, as, name string, members []string) (was, is Group, err error) {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	now, at, issuer := b.access.clone(), time.Now().UTC(), b.From()
	if id != "" {
		if was = now.groups[id]; was.Sent == "" || was.Issuer != issuer {
			return was, was, ErrSent
		}
	}
	if len(namesOfSignIn([]string{name})) == 0 {
		return was, was, fmt.Errorf("A group needs a name of at most %d letters.", mostLetters)
	}
	for _, one := range now.groups {
		switch {
		case one.Source != GroupSignIn || one.Issuer != issuer || one.Name != name || one.ID == id:
		case one.Sent != "":
			return was, was, ErrSentName
		case id == "":
			was = one
		default: // the service has given another group this name: that group is the one that is meant by it from now on
			delete(now.groups, one.ID)
			for grant, to := range now.grants {
				if to.Kind == ToGroup && to.Who == one.ID {
					to.Who = id
					now.grants[grant] = to
				}
			}
		}
	}
	if is = was; is.ID == "" {
		if now.manyGroups(GroupSignIn) {
			return was, was, fmt.Errorf("There are %d groups of the sign-in already.", mostGroups)
		}
		is = Group{ID: "g-" + uuid.NewString(), Source: GroupSignIn, Issuer: issuer, By: Nobody, Since: at}
	}
	is.Name, is.Sent = name, cmp.Or(as, name)
	is.Members = slices.DeleteFunc(slices.Clone(is.Members), func(one Member) bool { return !slices.Contains(members, one.Person) })
	for _, person := range members {
		if person != Nobody && !is.has(person) && !b.gone(person) {
			is.Members = append(is.Members, Member{person, Nobody, at})
		}
	}
	if is.sameAs(was) {
		return was, is, b.catchesUp()
	}
	now.groups[is.ID] = is
	now.counts()
	lost = less(b.access, now)
	return was, is, b.gives(now, nil, Nobody, sentIt, len(lost) > 0)
}

func (g Group) sameAs(was Group) bool {
	return g.ID == was.ID && g.Name == was.Name && g.Sent == was.Sent && slices.Equal(g.Members, was.Members)
}

// SendsNoGroup takes over that a group is not there any more. Nobody is in it then, and it stays as long as somebody here has given it a
// role: it may come again.
func (b *Book) SendsNoGroup(id string) (was Group, err error) {
	err = b.unsent(func(one Group) (Group, bool) {
		if one.ID != id {
			return one, false
		}
		was, one.Sent, one.Members = one, "", nil
		return one, true
	}, ErrSent)
	return was, err
}

// NoneSent is for a service that says nothing by itself any more: its groups are as those that come with each sign-in from now on, and the
// next one of each person says in which they are.
func (b *Book) NoneSent() error {
	return b.unsent(func(one Group) (Group, bool) {
		one.Sent = ""
		return one, true
	}, nil)
}

// unsent changes groups that the service has sent. none is what it says when there is no such one.
func (b *Book) unsent(change func(Group) (Group, bool), none error) error {
	var lost []string
	defer func() { b.after(lost) }()
	b.change.Lock()
	defer b.change.Unlock()
	now, some := b.access.clone(), false
	for id, one := range now.groups {
		if one.Sent == "" {
			continue
		}
		if is, changed := change(one); changed {
			now.groups[id], some = is, true
		}
	}
	if !some {
		return none
	}
	now.counts()
	lost = less(b.access, now)
	return b.gives(now, nil, Nobody, sentIt, len(lost) > 0)
}
