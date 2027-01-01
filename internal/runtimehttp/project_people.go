package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The people of a project, for the page: who is in it with which right, letting somebody in and letting them go (docs/adr/0062).
// Who may call what stands in inWhich.

func (s *Server) projectPeopleRoutes(mux router) {
	handle := func(route string, do func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			err := error(refused{http.StatusConflict, "Agenity asks nobody here who they are, so all projects are yours."})
			if s.People != nil && s.rt != nil && s.rt.Rights() != nil {
				err = do(w, r)
			}
			if err != nil {
				refuse(w, s.lacking(r.Context(), err), "")
			}
		})
	}
	const at = "/api/v1/teams/{name}/people"
	handle("GET "+at, s.peopleOf)
	handle("POST "+at, s.letsIn)
	handle("DELETE "+at, s.letsGo)
	handle("POST /api/v1/teams/{name}/open", s.looksInto)
	handle("POST /api/v1/sessions/{name}/take-over", func(w http.ResponseWriter, r *http.Request) error {
		names, waits, err := s.rt.TakesOver(s.doer(r.Context()), s.who(r.Context()), r.PathValue("name"))
		if err != nil {
			return err
		}
		s.tellsWaiting(waits)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "agents": append([]string{}, names...)})
		return nil
	})
}

// inTheProject is one of its people as the page shows them.
type inTheProject struct {
	ID      string        `json:"id"`
	Name    string        `json:"name"`
	Mail    string        `json:"mail,omitempty"`
	May     rights.Set    `json:"may"`
	Can     rights.Can    `json:"can"` // all that they have there, and also where it comes from besides May
	Also    []rights.Also `json:"also,omitempty"`
	Since   time.Time     `json:"since"`
	By      string        `json:"by,omitempty"` // who has let them in
	You     bool          `json:"you,omitempty"`
	Gone    bool          `json:"gone,omitempty"`    // they do not use this Agenity any more
	Awaited bool          `json:"awaited,omitempty"` // or not yet: then Gone is false
}

// lookedInto is one time that somebody has looked into it who is not in it.
type lookedInto struct {
	Name string `json:"name"`
	rights.Look
}

// changedThere is one time that somebody has got another right in it.
type changedThere struct {
	Name string `json:"name"`
	Who  string `json:"who"` // has changed it, "" for Agenity itself
	rights.Change
}

// peopleOf also names those who can be let in. How that is done here is "address" or "choose".
func (s *Server) peopleOf(w http.ResponseWriter, r *http.Request) error {
	ctx, project, book := r.Context(), r.PathValue("name"), s.rt.Rights()
	if !s.rt.Exists(project) {
		return refused{http.StatusNotFound, "There is no such project."}
	}
	may := s.right(ctx, project)
	in, asked, others, looks := []inTheProject{}, []inTheProject{}, []inTheProject{}, []lookedInto{}
	for _, who := range book.People(project) {
		one := inTheProject{Mail: who.Mail, May: who.May, Can: who.Can, Also: who.Also, Since: who.Since}
		if who.By != rights.Nobody {
			one.By = s.nameOf(who.By)
		}
		if who.Mail != "" {
			asked = append(asked, one)
			continue
		}
		is, _ := s.People.Get(who.Person)
		one.ID, one.Name, one.Mail = is.ID, s.nameOf(who.Person), is.Mail
		one.You, one.Gone, one.Awaited = who.Person == s.who(ctx), !is.Awaited && !s.isHere(who.Person), is.Awaited
		in = append(in, one)
	}
	answer := map[string]any{"may": book.Set(project, s.who(ctx)), "can": may, "people": in, "asked": asked, "how": "choose"}
	if s.Company != nil {
		answer["how"] = "address"
	}
	if s.who(ctx) == "" {
		answer["pass_on"] = s.nobodysNow(project)
	}
	if may.Has(rights.ChangePeople) {
		for _, one := range s.People.List() {
			if s.People.IsHere(one.ID) && book.Set(project, s.whoIs(one.ID, time.Time{})) == rights.None {
				others = append(others, inTheProject{ID: one.ID, Name: s.nameOf(one.ID), Mail: one.Mail, You: one.ID == s.me(ctx)})
			}
		}
		looked, err := book.Looked(project)
		changes, other := book.Changes(project)
		if err = errors.Join(err, other); err != nil {
			return err
		}
		then := func(id string, at time.Time) string {
			if id == rights.Nobody {
				return ""
			}
			return s.nameOf(s.whoIs(id, at))
		}
		for _, l := range looked {
			looks = append(looks, lookedInto{then(l.Person, l.At), l})
		}
		changed := []changedThere{}
		for _, c := range changes {
			changed = append(changed, changedThere{cmp.Or(c.Mail, c.Group, then(c.Person, c.At)), then(c.By, c.At), c})
		}
		answer["others"], answer["looks"], answer["changes"] = others, looks, changed
	}
	writeJSON(w, http.StatusOK, answer)
	return nil
}

// nobodysNow says whether all who own a project are gone. Then the first person makes somebody else its owner.
func (s *Server) nobodysNow(project string) bool {
	return !slices.ContainsFunc(s.rt.Rights().Owners(project), s.isHere)
}

// letsIn gives somebody a right in a project: by their address when a company says whose that is, and else somebody who is
// already here. Whoever has one gets another.
func (s *Server) letsIn(w http.ResponseWriter, r *http.Request) error {
	var a struct{ Who, Mail, May string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a) != nil {
		return refused{http.StatusBadRequest, "This cannot be read."}
	}
	ctx, project, book := r.Context(), r.PathValue("name"), s.rt.Rights()
	may, known := rights.Named(a.May)
	switch {
	case !known:
		return refused{http.StatusBadRequest, "Say what they may do there: look and comment, order work, or own it."}
	case !s.rt.Exists(project):
		return refused{http.StatusNotFound, "There is no such project."}
	}
	decides := func() error { // whether they say here who is in it
		switch {
		case book.In(project, s.who(ctx)).Has(rights.ChangePeople):
		case !s.nobodysNow(project): // the first person, who does not own it, or somebody who owned it until now
			return *noOwner(s, project)
		case s.who(ctx) != "" || !may.Can().Has(rights.ChangePeople):
			return refused{http.StatusConflict, "Nobody who is here owns this project. Make somebody its owner first."}
		}
		return nil
	}
	if err := decides(); err != nil {
		return err
	}
	who := rights.Who{Mail: rights.Address(a.Mail), May: may, By: s.who(ctx)}
	if who.Mail != "" {
		if a.Who != "" {
			return refused{http.StatusBadRequest, "Give an address or a person, and not both."}
		}
		if err := s.address(&who); err != nil {
			return err
		}
	} else {
		one, there := s.People.Get(a.Who)
		if a.Who == "" || !there || !s.People.IsHere(a.Who) {
			return refused{http.StatusNotFound, "They are not here (any more). Load the page again."}
		}
		who.Person = s.whoIs(one.ID, time.Time{})
	}
	was := rights.None
	if who.Mail == "" {
		was = book.Set(project, who.Person)
	}
	err := book.Let(project, who, func() error {
		if err := decides(); err != nil {
			return err
		}
		more := may.Can()
		if who.Mail == "" {
			more &^= book.Set(project, who.Person).Can()
		}
		switch {
		case more == 0, s.who(ctx) == "" && s.nobodysNow(project): // the first person passes on what is nobody's
			return nil
		case who.Mail == "" && who.Person == s.who(ctx):
			return refused{http.StatusForbidden, rights.ErrSelf.Error()}
		}
		return book.MayGive(s.who(ctx), more, project)
	})
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	name := cmp.Or(who.Mail, s.nameOf(who.Person))
	if who.Mail == "" && was != may {
		if who.Person != s.who(ctx) {
			s.saysRight(who.Person, project, s.nameOf(s.me(ctx)), was == rights.None)
		}
		if !book.In(project, who.Person).Has(rights.OrderWork) {
			s.ordersNoMore(project, who.Person)
		} else {
			s.rt.CameToProject()
		}
	}
	if was != may {
		s.record(ctx, runtime.Event{Kind: "project_people", Body: fmt.Sprintf("%s %s in the project %s now", name, mays[may], project), Meta: map[string]any{"team": project}})
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": name, "waits": who.Mail != ""})
	return nil
}

// mays is a right in the words that somebody reads: "Grace orders work in the project alpha now".
var mays = map[rights.Set]string{rights.Looks: "looks and comments", rights.Orders: "orders work", rights.Owns: "is an owner"}

// address makes of an address the person who has it, when the company has said here that it is theirs. Else it waits for them.
func (s *Server) address(who *rights.Who) error {
	switch {
	case s.Company == nil:
		return refused{http.StatusConflict, "Nobody signs in with an address here. Let them into this Agenity first, and choose them then."}
	case !people.IsAddress(who.Mail):
		return refused{http.StatusBadRequest, "This is no address."}
	}
	one, known := s.People.ByAddress(who.Mail)
	if !known {
		return nil
	}
	if !s.People.IsHere(one.ID) {
		return refused{http.StatusConflict, s.nameOf(one.ID) + " has no access to this Agenity any more. Whoever runs it lets them back in first."}
	}
	who.Person, who.Mail = s.whoIs(one.ID, time.Time{}), ""
	return nil
}

// noOwner is for the first person, who can only look into a project that somebody else owns.
func noOwner(s *Server, project string) *refused {
	var names []string
	for _, id := range s.rt.Rights().Owners(project) {
		if s.isHere(id) {
			names = append(names, s.nameOf(id))
		}
	}
	return &refused{http.StatusForbidden, "Only " + strings.Join(names, " or ") + " can do that. When none of them uses this Agenity any more, you make somebody else the owner."}
}

// letsGo takes somebody out of a project, or takes back that an address was asked in. What they have open there ends at once.
func (s *Server) letsGo(w http.ResponseWriter, r *http.Request) error {
	ctx, project, book := r.Context(), r.PathValue("name"), s.rt.Rights()
	id, mail := r.URL.Query().Get("who"), r.URL.Query().Get("mail")
	person, name := "", mail
	if id != "" {
		one, known := s.People.Get(id)
		if !known {
			return rights.ErrNotIn
		}
		person, name, mail = s.whoIs(one.ID, time.Time{}), s.nameOf(one.ID), ""
	} else if mail == "" {
		return refused{http.StatusBadRequest, "Say who."}
	}
	err := book.LetGo(project, person, mail, s.who(ctx), func() error {
		if id != s.me(ctx) && !book.In(project, s.who(ctx)).Has(rights.ChangePeople) {
			return *noOwner(s, project)
		}
		return nil
	})
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return err
	}
	says := name + " is not in the project " + project + " any more"
	if mail != "" {
		says = name + " is not asked into the project " + project + " any more"
	}
	s.record(ctx, runtime.Event{Kind: "project_people", Body: says, Meta: map[string]any{"team": project}})
	if left := book.In(project, person); mail == "" {
		if !left.Has(rights.OrderWork) {
			s.ordersNoMore(project, person)
		}
		switch {
		case id == s.me(ctx):
		case left.Has(rights.SeeProject): // they have a role there in another way too
			s.saysRight(person, project, "", false)
		default:
			s.notes(person, "You are not in the project "+project+" any more.")
		}
	}
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// ordersNoMore tells the agents of a project that somebody they have asked something answers nothing there any more.
func (s *Server) ordersNoMore(project, person string) {
	s.tellsWaiting(s.rt.LeftProject(project, person))
}

func (s *Server) tellsWaiting(all []runtime.Unanswered) {
	for _, one := range all {
		if to := s.rt.NameNow(one.Agent); to != "" {
			if err := s.fromItself(context.Background(), to, one.Text, forEverybody); err != nil {
				fmt.Fprintf(os.Stderr, "[people] %s does not hear that nobody answers it any more: %v\n", to, err)
			}
		}
	}
}

// notes is a line of the program in the conversation of one person with Agenity: no message, and no answer to theirs.
func (s *Server) notes(person, text string) { s.rt.ItselfTells(person, "["+passed+"] "+text) }

// saysRight tells somebody what they may do in a project from now on. isNew is for somebody who had nothing there.
func (s *Server) saysRight(person, project, by string, isNew bool) {
	can, does := s.rt.Rights().In(project, person), "You see it."
	switch {
	case can.Has(rights.InProject):
		does = "It is yours too: you order work there and let others in."
	case can.Has(rights.OrderWork):
		does = "You can order work there. It runs on what you have connected yourself."
	case can.Has(rights.CommentProject):
		does = "You see all of it and can comment."
	}
	if isNew {
		s.notes(person, fmt.Sprintf("%s has let you into the project %s. %s", cmp.Or(by, "Somebody"), project, does))
		return
	}
	s.notes(person, fmt.Sprintf("In the project %s something has changed for you. %s", project, does))
}

// looksInto lets somebody who may open projects look into one that they are not in, for a while. Those who own it hear of it.
func (s *Server) looksInto(w http.ResponseWriter, r *http.Request) error {
	var a struct{ Why string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<14)).Decode(&a) != nil {
		return refused{http.StatusBadRequest, "This cannot be read."}
	}
	ctx, project, book := r.Context(), r.PathValue("name"), s.rt.Rights()
	a.Why = strings.Join(strings.Fields(a.Why), " ")
	switch {
	case !s.rt.Exists(project):
		return refused{http.StatusNotFound, "There is no such project."}
	case book.In(project, s.who(ctx)).Has(rights.Reading):
		return rights.ErrIn
	case a.Why == "":
		return refused{http.StatusBadRequest, "Say why. Those who own the project read it."}
	case len(a.Why) > 1000:
		return refused{http.StatusBadRequest, "Say it shorter."}
	}
	l, err := book.Look(project, s.who(ctx), a.Why)
	if err != nil {
		return err
	}
	name := s.nameOf(s.me(ctx))
	if s.who(ctx) == "" {
		name += ", whose Agenity this is,"
	}
	s.record(ctx, runtime.Event{Kind: "project_looked", Body: fmt.Sprintf("looks into the project %s: %s", project, a.Why), Meta: map[string]any{"team": project}})
	for _, id := range book.Owners(project) {
		if s.isHere(id) {
			s.notes(id, fmt.Sprintf("%s looks into your project %s for an hour. Why: %s", name, project, a.Why))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "until": l.Until})
	return nil
}

// came gives somebody who signs in the projects into which their address was asked, and tells them.
func (s *Server) came(v people.Visit, mail string) error {
	if s.rt == nil || s.rt.Rights() == nil {
		return nil
	}
	if one, _ := s.People.ByAddress(mail); one.ID != v.Person { // it is somebody else's since then
		return nil
	}
	person := s.whoIs(v.Person, time.Time{})
	into, err := s.rt.Rights().Came(person, mail)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[rights] somebody was asked into a project, and it cannot be written down: %v\n", err)
		return refused{http.StatusServiceUnavailable, trouble.Says("Agenity cannot write down that you are in a project now.", err)}
	}
	if len(into) > 0 {
		s.rt.CameToProject()
	}
	for _, project := range into {
		by := ""
		if at := slices.IndexFunc(s.rt.Rights().People(project), func(one rights.Who) bool { return one.Mail == "" && one.Person == person }); at >= 0 {
			by = s.nameOf(s.rt.Rights().People(project)[at].By)
		}
		s.saysRight(person, project, by, true)
	}
	return nil
}
