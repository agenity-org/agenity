package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The people who use this Agenity, for the page (internal/people). whoMay says who may call what.

const comeInAt = "/api/v1/people/come-in"

func (s *Server) peopleRoutes(mux router) {
	handle := func(route string, do func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			err := errPeopleOff
			if s.People != nil {
				err = do(w, r)
			}
			if err == nil {
				return
			}
			no := refused{http.StatusConflict, err.Error()}
			switch {
			case errors.As(err, &no):
			case errors.Is(err, people.ErrNobody):
				no.status = http.StatusNotFound
			case errors.Is(err, people.ErrLink):
				no.status = http.StatusGone
			case errors.As(err, new(*os.PathError)), errors.As(err, new(*os.LinkError)):
				fmt.Fprintf(os.Stderr, "[people] this cannot be written down: %v\n", err)
				no = refused{http.StatusInternalServerError, trouble.NotKept(err)}
			}
			writeJSON(w, no.status, map[string]any{"error": no.why})
		})
	}
	const at = "/api/v1/people"
	handle("GET "+at, s.peopleList)
	handle("POST "+comeInAt, s.comeIn)
	handle("PATCH "+at+"/me", s.aboutMe)
	handle("POST "+at+"/sign-out", func(w http.ResponseWriter, r *http.Request) error {
		is := askedBy(r.Context())
		if is.Session != "" {
			if err := s.People.SignOut(is.Session); err != nil {
				return err
			}
		}
		// The sign-in token of the first person goes on working: it has no session.
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})
	handle("POST "+at+"/links", s.letIn)
	handle("DELETE "+at+"/links/{id}", func(w http.ResponseWriter, r *http.Request) error {
		id := r.PathValue("id")
		if !slices.ContainsFunc(s.People.Links(), func(l people.Link) bool { return l.ID == id && s.mayLink(r.Context(), l.For) }) {
			return people.ErrNobody
		}
		if was, err := s.People.TakeBack(id); err != nil {
			return err
		} else if !was {
			return refused{http.StatusNotFound, "This link does not wait any more."}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})
	handle("DELETE "+at+"/browsers/{id}", func(w http.ResponseWriter, r *http.Request) error {
		if err := s.People.EndsBrowser(askedBy(r.Context()).Person, r.PathValue("id")); err != nil {
			return refused{http.StatusNotFound, "This browser is not signed in as you any more."}
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})
	handle("DELETE "+at+"/{id}", s.takeOut)
	handle("POST "+at+"/{id}/block", s.block)
	handle("POST "+at+"/{id}/back", s.letsBack)
}

// letsBack lets somebody in again. Who was taken out has nothing any more that was given to them, but for what a version before this one
// has kept of them: that is given to them anew, so it takes the right to give it. Who was blocked had it all the time.
func (s *Server) letsBack(w http.ResponseWriter, r *http.Request) error {
	ctx := r.Context()
	was, _ := s.People.Get(r.PathValue("id"))
	back := func() error { return s.People.LetBack(was.ID) }
	if s.rt != nil && s.rt.Rights() != nil && !was.Blocked {
		their := back
		back = func() error {
			return s.plainly(ctx, s.rt.Rights().AsThem(s.whoIs(was.ID, time.Time{}), s.who(ctx), s.projectsHere(), their, s.changesUsers(ctx)))
		}
	}
	if err := back(); err != nil {
		return err
	}
	hasDone(ctx, fmt.Sprintf("has let %s in again, who was %s", s.nameOf(was.ID), isOut(was)))
	if s.rt != nil {
		s.rt.TriesWaiting() // their work goes on
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// isOut is in which way somebody is not here, in the words of the records.
func isOut(one people.Person) string {
	switch {
	case !one.Blocked:
		return "taken out"
	case one.Until.IsZero():
		return "blocked"
	}
	return "blocked until " + one.Until.Local().Format("2 January 2006, 15:04")
}

var errPeopleOff error = refused{http.StatusServiceUnavailable, "Agenity does not know its people. " + trouble.InTheLog}

// seenPerson is a person as the page shows them.
type seenPerson struct {
	people.Person
	Shown string `json:"shown"` // what the others call them
	First bool   `json:"first"`
	Me    bool   `json:"me"`
	Out   bool   `json:"out"`
	There bool   `json:"there,omitempty"` // they sign in with the connected service, which also says their name
}

func (s *Server) seen(is visitor, one people.Person) seenPerson {
	one.Issuer, one.Subject, one.Checked, one.MailChecked, one.MailAt, one.Sent, one.Called = "", "", time.Time{}, false, time.Time{}, nil, "" // it says nothing to a person
	return seenPerson{Person: one, There: s.People.SignsIn(one.ID), Shown: s.People.NameOf(one.ID), First: one.ID == s.People.First(), Me: one.ID == is.Person, Out: !one.Out.IsZero()}
}

// peopleList also says how somebody signs in here: "alone" when Agenity asks nobody, "link" and "company". service is the name of
// the sign-in service that is connected beside the links.
func (s *Server) peopleList(w http.ResponseWriter, r *http.Request) error {
	is, all := askedBy(r.Context()), []seenPerson{}
	me, _ := s.People.Get(is.Person)
	how := "link"
	switch {
	case s.Company != nil:
		how = "company"
	case s.AuthToken == "":
		how = "alone"
	}
	for _, one := range s.People.List() {
		all = append(all, s.seen(is, one))
	}
	links := []seenLink{}
	for _, l := range s.People.Links() {
		if s.mayLink(r.Context(), l.For) {
			links = append(links, seenLink{l.ID, l.For, l.Until, s.byLink(l, func() error { return nil }) != nil})
		}
	}
	answers := map[string]any{
		"how": how, "me": s.seen(is, me), "people": all, "links": links, "address": s.PublicURL,
		"found": s.People.Found(is.Person), // see people.People.Found
		"token": is.Session == "" && how == "link",
		// They may make a link for somebody who has not come yet, and see which one waits.
		"lets_in": how == "link" && (is.first || s.rightHere(r.Context()).Has(rights.ChangeUsers)),
		// Where they are signed in themselves. A company knows that better, and a link lets nobody in there.
		"browsers": s.browsers(is, how),
	}
	if k, err := s.signs(); err == nil {
		if now, connected := k.Now(); connected {
			answers["service"] = now.Name
		}
	}
	writeJSON(w, http.StatusOK, answers)
	return nil
}

// seenLink is one that waits for somebody.
type seenLink struct {
	ID    string    `json:"id"`
	For   string    `json:"for,omitempty"`
	Until time.Time `json:"until"`
	Stale bool      `json:"stale,omitempty"` // it lets nobody in any more, see byLink
}

// seenBrowser is one of the browsers of who asks.
type seenBrowser struct {
	people.Browser
	By string `json:"by,omitempty"` // the name of somebody else who has made the link
}

func (s *Server) browsers(is visitor, how string) []seenBrowser {
	all := []seenBrowser{}
	if how != "link" {
		return all
	}
	for _, b := range s.People.Browsers(is.Person, is.Session) {
		by := ""
		if b.By != "" {
			by = s.People.NameOf(b.By)
		}
		all = append(all, seenBrowser{b, by})
	}
	return all
}

// calledBrowser is what a browser calls itself, in words that its person knows: "Firefox on Windows". It is only a hint:
// a program can call itself as it likes.
func calledBrowser(agent string) string {
	first := func(of ...[2]string) string {
		for _, one := range of {
			if strings.Contains(agent, one[0]) {
				return one[1]
			}
		}
		return ""
	}
	name := first([2]string{"Edg", "Edge"}, [2]string{"OPR/", "Opera"}, [2]string{"SamsungBrowser/", "Samsung Internet"}, [2]string{"Firefox/", "Firefox"},
		[2]string{"FxiOS/", "Firefox"}, [2]string{"Chrome/", "Chrome"}, [2]string{"CriOS/", "Chrome"}, [2]string{"Safari/", "Safari"})
	on := first([2]string{"iPhone", "an iPhone"}, [2]string{"iPad", "an iPad"}, [2]string{"Android", "Android"}, [2]string{"Windows", "Windows"},
		[2]string{"CrOS", "a Chromebook"}, [2]string{"Macintosh", "a Mac"}, [2]string{"Linux", "Linux"})
	switch {
	case name != "" && on != "":
		return name + " on " + on
	case name != "":
		return name
	}
	return "a program that is no usual browser"
}

// comeIn takes the code of a link and answers with a session. Nobody is signed in there yet.
func (s *Server) comeIn(w http.ResponseWriter, r *http.Request) error {
	var a struct{ Code, Name string }
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a) != nil {
		return refused{http.StatusBadRequest, "This cannot be read."}
	}
	if s.Company != nil || s.AuthToken == "" {
		return people.ErrLink // none was made
	}
	l, known := s.People.LinkOf(a.Code)
	if !known {
		return people.ErrLink
	}
	var token, person string
	tried := false
	err := s.byLink(l, func() (err error) {
		tried = true
		token, person, err = s.People.ComeIn(a.Code, a.Name, calledBrowser(r.UserAgent()))
		return err
	})
	if err != nil && !tried {
		if _, err := s.People.TakeBack(l.ID); err != nil {
			fmt.Fprintf(os.Stderr, "[people] a link that lets nobody in any more cannot be taken back: %v\n", err)
		}
		return people.ErrLink // why, is nothing for whoever holds it
	}
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "id": person})
	return nil
}

// byLink lets then use a link. Whoever holds it is the person it is for, so it is asked when it is used whether its maker could make it
// now: the first person can make any, everybody one for themselves, and whoever may change the users one for somebody who has not come yet
// and has nothing that they could not give them.
func (s *Server) byLink(l people.Link, then func() error) error {
	by := s.whoIs(l.By, time.Time{})
	switch {
	case by == "", l.For == l.By:
		return then()
	case s.rt == nil || s.rt.Rights() == nil || !s.People.Awaits(l.For):
		return people.ErrLink
	}
	book := s.rt.Rights()
	return book.AsThem(s.whoIs(l.For, time.Time{}), by, s.projectsHere(), then, func() error {
		if !book.Here(by).Has(rights.ChangeUsers) {
			return people.ErrLink
		}
		return nil
	})
}

func (s *Server) aboutMe(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Name string
		Read bool // that all from before belongs to them

		Browsers bool // they have read which of their browsers are new
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a) != nil {
		return refused{http.StatusBadRequest, "This cannot be read."}
	}
	is := askedBy(r.Context())
	if a.Name != "" {
		if err := s.People.Rename(is.Person, a.Name); err != nil {
			return err
		}
	}
	if a.Read && s.People.Found(is.Person) {
		if err := s.People.HasReadIt(); err != nil {
			return err
		}
	}
	if a.Browsers && is.Session != "" {
		if err := s.People.HasReadOf(is.Session); err != nil {
			return err
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// mayLink says whether a link for this person is the affair of whoever asks. The first person makes one for everybody, the others for
// themselves, and whoever may change the users for somebody who has not come in yet.
func (s *Server) mayLink(ctx context.Context, whom string) bool {
	is := askedBy(ctx)
	return is.first || whom == is.Person || s.People.Awaits(whom) && s.rightHere(ctx).Has(rights.ChangeUsers)
}

// letIn makes a link: for somebody new, or for one more browser of a person, see mayLink.
func (s *Server) letIn(w http.ResponseWriter, r *http.Request) error {
	var a struct{ For string } // the ID of a person, "me", or "" for somebody new
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a) != nil {
		return refused{http.StatusBadRequest, "This cannot be read."}
	}
	is := askedBy(r.Context())
	if a.For == "me" {
		a.For = is.Person
	}
	switch {
	case s.Company != nil:
		return refused{http.StatusConflict, "Whoever may sign in with your company comes in. There is no link here."}
	case s.AuthToken == "":
		return errAlone
	case !s.mayLink(r.Context(), a.For):
		return refused{http.StatusForbidden, "Only the person whose Agenity this is can let somebody in."}
	}
	invite := s.People.Invite
	if !is.first && a.For != is.Person { // they may have come in since the question above
		invite = s.invitesAwaited(r.Context())
	}
	code, l, err := invite(a.For, is.Person)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "id": l.ID, "until": l.Until})
	return nil
}

// afterwards ends what a person who was taken out has here, beside their sessions: their phones, where they have signed in
// at a service, and what Agenity was about to do on their word. What they wrote stays. Their subscriptions and the keys
// that they typed stay connected until the first person removes them, and nothing of theirs runs on a subscription any more.
func (s *Server) afterwards(id string) {
	for _, phone := range s.People.Of(people.Phone, id) {
		if s.Phones != nil {
			if _, err := s.Phones.Remove(phone); err != nil {
				fmt.Fprintf(os.Stderr, "[phones] one is out, but it cannot be noted: %v\n", err)
				continue // whose it was stays written down, and that lets it in nowhere
			}
		}
		s.People.Disown(people.Phone, phone)
	}
	s.endsThere(id)
	if s.rt != nil {
		s.tellsWaiting(s.rt.PersonLeft(id))
		s.points.forget(s.rt.StateDir(), s.whoIs, id)
		if err := runtime.ForgetGitAppsBegun(s.rt.StateDir(), func(person string) bool { return s.whoIs(person, time.Time{}) == s.whoIs(id, time.Time{}) }); err != nil {
			fmt.Fprintf(os.Stderr, "[people] one is out, and the App that they began to make is still noted: %v\n", err)
		}
	}
}

// goes lets somebody in no more: for good, or stays is set and they are blocked. owners are who owns the projects that are theirs
// alone, by project, each by the ID that the page has. kept is why it cannot be written down that they are out: they are all the
// same. Else nothing has changed.
func (s *Server) goes(ctx context.Context, id string, stays bool, owners map[string]string, out func(id string) error) (kept, err error) {
	one, known := s.People.Get(id)
	switch {
	case id == "" || !known:
		return nil, people.ErrNobody
	case one.ID == s.People.First():
		return nil, people.ErrFirst
	case one.ID == s.me(ctx):
		return nil, refused{http.StatusConflict, "That is you. Ask somebody else who may change the users."}
	}
	leaves := func() error {
		err := out(one.ID)
		if errors.Is(err, people.ErrNobody) || errors.Is(err, people.ErrFirst) || errors.Is(err, people.ErrAwaited) || errors.Is(err, people.ErrBefore) {
			return err
		}
		kept = err
		return nil
	}
	if s.rt == nil || s.rt.Rights() == nil {
		err := leaves()
		return kept, err
	}
	book, projects, now := s.rt.Rights(), s.projectsHere(), time.Time{}
	sees := func(project, person string) bool { return book.In(project, person).Has(rights.SeeProject) }
	saw := map[[2]string]bool{}
	for project, owner := range owners {
		saw[[2]string{project, owner}] = sees(project, s.whoIs(owner, now))
	}
	heirs, err := book.Leaves(s.whoIs(one.ID, now), s.who(ctx), stays, projects, func(project string) string {
		owner, known := s.People.Get(owners[project])
		if owners[project] == "" || !known {
			return rights.Nobody
		}
		return s.whoIs(owner.ID, now)
	}, leaves, s.changesUsers(ctx))
	if err != nil && !errors.Is(err, rights.ErrNotKept) {
		return nil, s.onlyOwner(ctx, err)
	}
	by := s.nameOf(s.me(ctx))
	for project, owner := range heirs {
		says := fmt.Sprintf("has given %s the role Owner in the project %s", s.nameOf(owner), project)
		s.saysInProject(ctx, project, says)
		if owner != s.who(ctx) {
			s.saysRight(owner, project, by, !saw[[2]string{project, owners[project]}])
		}
	}
	return errors.Join(kept, err), nil
}

// onlyOwner says of which projects they are the only owner, as far as whoever asks sees them. The first person knows all names.
func (s *Server) onlyOwner(ctx context.Context, err error) error {
	only := (*rights.OnlyOwner)(nil)
	if !errors.As(err, &only) {
		return s.plainly(ctx, err)
	}
	return refused{http.StatusConflict, "They are the only owner of " + s.theseProjects(ctx, only.Projects) + ". Say who owns it from now on."}
}

// block lets somebody in no more until a time, or until somebody lets them in again. All that is given to them stays.
func (s *Server) block(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Until  time.Time
		Owners map[string]string
	}
	if err := readsBody(w, r, &a); err != nil {
		return err
	}
	kept, err := s.goes(r.Context(), r.PathValue("id"), true, a.Owners, func(id string) error { return s.People.Block(id, a.Until) })
	if err != nil {
		return err
	}
	is, _ := s.People.Get(r.PathValue("id"))
	hasDone(r.Context(), "has "+strings.Replace(isOut(is), "blocked", "blocked "+s.nameOf(is.ID), 1))
	if s.rt != nil {
		s.tellsWaiting(s.rt.PersonPauses(s.whoIs(is.ID, time.Time{})))
	}
	if kept != nil {
		fmt.Fprintf(os.Stderr, "[people] one is blocked, but it cannot be written down: %v\n", kept)
		return refused{http.StatusInternalServerError, "They are blocked, but only until Agenity starts again. " + trouble.NotKept(kept)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// AreBack is for those whose block has ended by itself: their work goes on.
func (s *Server) AreBack(ids []string) {
	if s.rt == nil {
		return
	}
	for _, id := range ids {
		s.rt.Keeps("", history.Act{Kind: history.OfPeople, Does: "The block of " + s.nameOf(id) + " is over"})
	}
	s.rt.TriesWaiting()
}

func (s *Server) takeOut(w http.ResponseWriter, r *http.Request) error {
	var req struct{ Git, Owners map[string]string }
	if err := readsBody(w, r, &req); err != nil {
		return err
	}
	id := r.PathValue("id")
	err, no := s.goes(r.Context(), id, false, req.Owners, s.People.TakeOut)
	if no != nil {
		return no
	}
	if !askedBy(r.Context()).first { // what stays here is the first person's then, so only they choose it
		req.Git = nil
	}
	left := s.leavesGit(id, req.Git)
	if s.rt != nil {
		if no := s.rt.VoiceWithout(id); no != nil {
			fmt.Fprintf(os.Stderr, "[people] one is out, and the voice that they gave cannot be taken away: %v\n", no)
		}
	}
	s.afterwards(id)
	if err == nil && left != nil {
		fmt.Fprintf(os.Stderr, "[people] one is out, and their Git accounts are not settled: %v\n", left)
		return refused{http.StatusInternalServerError, "They are out. But what they connected at a Git server is still here: take it out under Connectors. " + trouble.NotKept(left)}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[people] one is out, but it cannot be written down: %v\n", err)
		return refused{http.StatusInternalServerError, "They are out, but only until Agenity starts again. " + trouble.NotKept(err)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}
