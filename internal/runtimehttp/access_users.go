package runtimehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
)

// Users, for the page Users (docs/adr/0076): a new one with all that they begin with, and what comes of what somebody has.

// saysInProject writes into the records of a project what whoever asks has done about the people there.
func (s *Server) saysInProject(ctx context.Context, project, says string) {
	s.record(ctx, runtime.Event{Kind: "project_people", Body: says, Meta: map[string]any{"team": project}})
	s.rt.Keeps(s.nameOf(s.me(ctx)), history.Act{Kind: history.OfPeople, Who: history.ByPerson(s.who(ctx)), Team: project, Does: says})
}

// writtenDown sees to it that what is given for everything counts in each of these projects: in one that nobody has written down it does not.
func (s *Server) writtenDown(projects []string) error {
	before := map[string][]string{}
	for _, project := range projects {
		before[project] = nil
	}
	return s.rt.Rights().FromBefore(before)
}

// newUser prepares somebody with their roles and groups. Without the sign-in of a company they come in by a link, and are in the list from now
// on. With one, all of it waits for their address.
func (s *Server) newUser(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Name, Mail string
		Grants     []struct {
			Role, Scope, Project string
			Until                time.Time
		}
		Groups []string
	}
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	ctx, book, projects := r.Context(), s.rt.Rights(), s.projectsHere()
	kind, who, person, shown := rights.ToPerson, "", rights.Nobody, "somebody who has not signed in yet"
	switch {
	case s.Company != nil:
		is := rights.Who{Mail: rights.Address(a.Mail)}
		if err := s.address(&is); err != nil {
			return err
		}
		if is.Mail == "" {
			return refused{http.StatusConflict, s.nameOf(is.Person) + " is here already. Open them to change what they may do."}
		}
		if len(a.Grants) == 0 {
			return refused{http.StatusBadRequest, "Say what they may do. Without a role there is nothing that could wait for them."}
		}
		kind, who = rights.ToMail, is.Mail
	case s.AuthToken == "":
		return errAlone
	default:
		one, err := s.People.Prepare(a.Name, a.Mail)
		if err != nil {
			return refused{http.StatusConflict, err.Error()}
		}
		who, person, shown = one.ID, one.ID, s.nameOf(one.ID)
	}
	// Nothing of them stays when they cannot have all of it.
	undo := func(err error) error {
		if person == rights.Nobody {
			return err
		}
		return errors.Join(err, s.People.TakeOut(person))
	}
	var give []rights.Grant
	for _, one := range a.Grants {
		give = append(give, rights.Grant{Kind: kind, Who: who, Role: one.Role, Scope: one.Scope, Project: one.Project, Until: one.Until})
	}
	if slices.ContainsFunc(give, func(one rights.Grant) bool { return one.Scope == rights.ForAll }) {
		if err := s.writtenDown(projects); err != nil {
			return undo(err)
		}
	}
	answer := map[string]any{"id": who}
	if person != rights.Nobody {
		code, l, err := s.People.Invite(person, askedBy(ctx).Person)
		if err != nil {
			return undo(refused{http.StatusConflict, err.Error()})
		}
		answer["code"], answer["link"], answer["until"] = code, l.ID, l.Until
	}
	give, err := book.Starts(person, give, a.Groups, s.who(ctx), projects, s.changesUsers(ctx))
	if err != nil {
		return undo(err)
	}
	says := []string{}
	for _, one := range give {
		if one.Scope == rights.ForProject {
			s.saysInProject(ctx, one.Project, fmt.Sprintf("has given %s %s", shown, s.saysGrant(one)))
		} else {
			says = append(says, s.saysGrant(one))
		}
	}
	for _, id := range a.Groups {
		group, _ := book.GroupOf(id)
		says = append(says, "a place in the group "+group.Name)
	}
	hasDone(ctx, strings.TrimSuffix("has made a user of "+shown+", with "+andSo(says), ", with "))
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, answer)
	return nil
}

var errAlone error = refused{http.StatusConflict, "Agenity asks nobody here who they are, so it cannot tell people apart. Start it without AGENITY_AUTH_MODE=none, and then you can let somebody in."}

// changesUser gives somebody another name or address, where no sign-in of a company says it.
func (s *Server) changesUser(w http.ResponseWriter, r *http.Request) error {
	var a struct{ Name, Mail *string }
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	ctx := r.Context()
	was, known := s.People.Get(r.PathValue("id"))
	switch {
	case !known || !was.Out.IsZero() && !was.Blocked && !was.Awaited:
		return people.ErrNobody
	case was.ID == s.People.First() && !askedBy(ctx).first:
		return refused{http.StatusConflict, "This Agenity belongs to them, so only they change that."}
	}
	before := s.nameOf(was.ID)
	var wrong error
	says := func() error {
		wrong = s.People.Describe(was.ID, a.Name, a.Mail)
		return wrong
	}
	may := says
	if a.Mail != nil && was.Awaited && s.rt != nil && s.rt.Rights() != nil { // whoever signs in somewhere with this address becomes them
		may = func() error {
			return s.rt.Rights().AsThem(s.whoIs(was.ID, time.Time{}), s.who(ctx), s.projectsHere(), says, s.changesUsers(ctx))
		}
	}
	switch err := may(); {
	case errors.Is(wrong, people.ErrNobody):
		return wrong
	case wrong != nil:
		return refused{http.StatusConflict, wrong.Error()}
	case err != nil:
		return s.plainly(ctx, err)
	}
	is, _ := s.People.Get(was.ID)
	did := "has changed the address of " + before // which one, no record says
	if is.Name != was.Name {
		did = fmt.Sprintf("has given %s the name %s", before, is.Name)
	}
	hasDone(ctx, did)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// forgetsAddress takes back what waits for an address whose owner has not signed in.
func (s *Server) forgetsAddress(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	was, err := s.rt.Rights().Forgets(r.PathValue("mail"), s.who(ctx), s.changesUsers(ctx))
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	for _, one := range was {
		if one.Scope == rights.ForProject {
			s.saysInProject(ctx, one.Project, fmt.Sprintf("has taken %s from %s", s.saysGrant(one), s.whoHas(one)))
		}
	}
	hasDone(ctx, "has taken back all that waited for somebody who has not signed in yet")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// ─── what comes of it ────────────────────────────────────────────

// device is where somebody is signed in.
type device struct {
	What  string    `json:"what,omitempty"` // as it calls itself
	Phone bool      `json:"phone,omitempty"`
	Since time.Time `json:"since"`
	Seen  time.Time `json:"seen,omitzero"`
}

func (s *Server) devicesOf(id string) []device {
	all := []device{}
	for _, b := range s.People.Browsers(id, "") {
		all = append(all, device{What: b.What, Since: b.Since, Seen: b.Seen})
	}
	if s.Phones != nil {
		theirs := s.People.Of(people.Phone, id)
		for _, one := range s.Phones.List() {
			if slices.Contains(theirs, one.ID) || id == s.People.First() && s.whose(people.Phone, one.ID) == "" {
				all = append(all, device{What: one.Name, Phone: true, Since: one.Added, Seen: one.Seen})
			}
		}
	}
	return all
}

// comesOf says what a user, a group or an address has by all that is given to them, and where a user is signed in. Whoever may change the
// users asks for everybody, and everybody for themselves and their groups.
func (s *Server) comesOf(w http.ResponseWriter, r *http.Request) error {
	ctx, book, q := r.Context(), s.rt.Rights(), r.URL.Query()
	kind, who, mine, id := q.Get("kind"), q.Get("who"), false, ""
	switch kind {
	case rights.ToPerson:
		one, known := s.People.Get(who)
		if mine = who != "" && one.ID == s.me(ctx); known && who != "" {
			who = s.whoIs(one.ID, time.Time{})
		} else {
			who = rights.Nobody
		}
		id = one.ID
	case rights.ToGroup:
		group, _ := book.GroupOf(who)
		mine = slices.ContainsFunc(group.Members, func(m rights.Member) bool { return m.Person == s.who(ctx) })
	case rights.ToMail:
		who = rights.Address(who)
	default:
		return refused{http.StatusBadRequest, "Say whom you mean: a user or a group."}
	}
	if !mine && !s.rightHere(ctx).Has(rights.ChangeUsers) {
		return refused{http.StatusForbidden, onlyWho}
	}
	if who == rights.Nobody {
		return people.ErrNobody
	}
	type there struct {
		Name string     `json:"name"`
		Can  rights.Can `json:"can"`
	}
	projects, others := s.projectsHere(), 0
	here, in := book.Comes(kind, who, projects)
	all := []there{}
	for _, project := range projects {
		if can := in[project]; can == 0 {
			continue
		} else if s.who(ctx) == "" || s.sees(ctx, project) || mine {
			all = append(all, there{project, can})
		} else {
			others++
		}
	}
	answer := map[string]any{"can": here, "projects": all, "others": others}
	if id != "" {
		answer["devices"] = s.devicesOf(id)
	}
	writeJSON(w, http.StatusOK, answer)
	return nil
}

// invitesAwaited makes a link for somebody who has not come yet. Whoever holds it is them, so it takes the right to give all that they have.
func (s *Server) invitesAwaited(ctx context.Context) func(id, by string) (string, people.Link, error) {
	return func(id, by string) (code string, l people.Link, err error) {
		err = s.rt.Rights().AsThem(s.whoIs(id, time.Time{}), s.who(ctx), s.projectsHere(), func() (err error) {
			code, l, err = s.People.InviteAwaited(id, by)
			return err
		}, s.changesUsers(ctx))
		return code, l, s.plainly(ctx, err)
	}
}
