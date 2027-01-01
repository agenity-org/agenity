package runtimehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
)

// Groups, for the page Users (docs/adr/0076): those that are kept here, and those that the sign-in names.

// seenGroup is a group as far as whoever asks may know it. Who is in it knows whoever may change the users.
type seenGroup struct {
	rights.Group
	By      string       `json:"by,omitempty"`
	Members []seenMember `json:"members,omitempty"`
	Count   int          `json:"count"`
	Mine    bool         `json:"mine,omitempty"` // whoever asks is in it
	Away    bool         `json:"away,omitempty"` // the sign-in service that has named it is not connected now
}

type seenMember struct {
	Person string    `json:"person"`
	Since  time.Time `json:"since"`
}

func (s *Server) seenGroup(ctx context.Context, one rights.Group, whole bool) seenGroup {
	is := seenGroup{Group: one, Count: len(one.Members), Away: one.Source == rights.GroupSignIn && one.Issuer != s.rt.Rights().From()}
	if one.By != rights.Nobody {
		is.By = s.nameOf(one.By)
	}
	for _, m := range one.Members {
		is.Mine = is.Mine || m.Person == s.who(ctx)
		if who, known := s.People.Get(m.Person); whole && known { // the page knows the first person by their ID too
			is.Members = append(is.Members, seenMember{who.ID, m.Since})
		}
	}
	return is
}

// seenGroups are all groups for whoever may change the users. Everybody else sees those that they are in, and those that have a
// role in a project that they see.
func (s *Server) seenGroups(ctx context.Context, grants []seenGrant) []seenGroup {
	all, changes := []seenGroup{}, s.rightHere(ctx).Has(rights.ChangeUsers)
	for _, one := range s.rt.Rights().Groups() {
		is := s.seenGroup(ctx, one, changes)
		if changes || is.Mine || slices.ContainsFunc(grants, func(g seenGrant) bool { return g.Kind == rights.ToGroup && g.Who == one.ID }) {
			all = append(all, is)
		}
	}
	return all
}

// inGroups takes over in which groups the checked sign-in of a person says they are. from is the connected service that has said it, "" for
// a gate in front.
func (s *Server) inGroups(v people.Visit, from string, is *auth.Identity) {
	if s.rt == nil || s.rt.Rights() == nil {
		return
	}
	changed, err := s.rt.Rights().SignedIn(s.whoIs(v.Person, time.Time{}), from, is.Groups, is.Made)
	if err != nil { // it holds, and the next sign-in says it again
		fmt.Fprintf(os.Stderr, "[rights] in which groups somebody is cannot be written down: %v\n", err)
	}
	if changed {
		s.rt.CameToProject()
	}
}

// persons are those that a request names, as the book knows them.
func (s *Server) persons(ids []string) (all []string, err error) {
	for _, id := range ids {
		one, known := s.People.Get(id)
		if id == "" || !known {
			return nil, rights.ErrAway
		}
		all = append(all, s.whoIs(one.ID, time.Time{}))
	}
	return all, nil
}

// namesAll are persons in a sentence.
func (s *Server) namesAll(persons []string) string {
	var all []string
	for _, person := range persons {
		all = append(all, s.nameOf(person))
	}
	return andSo(all)
}

// notIn are the members of a group who are not in the other one.
func notIn(is, other rights.Group) (all []string) {
	for _, m := range is.Members {
		if !slices.ContainsFunc(other.Members, func(o rights.Member) bool { return o.Person == m.Person }) {
			all = append(all, m.Person)
		}
	}
	return all
}

func (s *Server) makesGroup(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Name    string
		Members []string
	}
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	ctx := r.Context()
	members, err := s.persons(a.Members)
	if err != nil {
		return err
	}
	is, err := s.rt.Rights().MakeGroup(a.Name, members, s.who(ctx), s.changesUsers(ctx))
	if err != nil {
		return err
	}
	says := "has made the group " + is.Name
	if len(is.Members) > 0 {
		says += " with " + s.namesAll(notIn(is, rights.Group{}))
	}
	hasDone(ctx, says)
	writeJSON(w, http.StatusCreated, s.seenGroup(ctx, is, true))
	return nil
}

func (s *Server) changesGroup(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Name    *string
		In, Out []string
	}
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	ctx := r.Context()
	in, err := s.persons(a.In)
	if err != nil {
		return err
	}
	out, err := s.persons(a.Out)
	if err != nil {
		return err
	}
	was, is, err := s.rt.Rights().ChangeGroup(r.PathValue("id"), a.Name, in, out, s.who(ctx), s.projectsHere(), s.changesUsers(ctx))
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	in, out = notIn(is, was), notIn(was, is)
	var did []string
	if is.Name != was.Name {
		did = append(did, fmt.Sprintf("has renamed the group %s to %s", was.Name, is.Name))
	}
	if len(in) > 0 {
		did = append(did, fmt.Sprintf("has put %s into the group %s", s.namesAll(in), is.Name))
	}
	if len(out) > 0 {
		did = append(did, fmt.Sprintf("has taken %s out of the group %s", s.namesAll(out), is.Name))
	}
	if len(did) == 0 {
		did = []string{"has changed nothing in the group " + is.Name}
	}
	hasDone(ctx, strings.Join(did, ", and "))
	s.rt.CameToProject()
	s.saysGroup(ctx, in, "%s has put you into the group "+is.Name+". You have all that it has.")
	s.saysGroup(ctx, out, "%s has taken you out of the group "+is.Name+".")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, s.seenGroup(ctx, is, true))
	return nil
}

// saysGroup tells persons what somebody else has done with a group of theirs.
func (s *Server) saysGroup(ctx context.Context, persons []string, says string) {
	for _, person := range persons {
		if person != s.who(ctx) {
			s.notes(person, strings.Replace(says, "%s", s.nameOf(s.me(ctx)), 1))
		}
	}
}

func (s *Server) removesGroup(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	was, err := s.rt.Rights().EndGroup(r.PathValue("id"), s.who(ctx), s.changesUsers(ctx))
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	hasDone(ctx, "has removed the group "+was.Name)
	s.saysGroup(ctx, notIn(was, rights.Group{}), "%s has removed the group "+was.Name+", in which you were.")
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}
