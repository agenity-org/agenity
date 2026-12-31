package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/people"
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
		is, id := askedBy(r.Context()), r.PathValue("id")
		if !is.first && !slices.ContainsFunc(s.People.Links(), func(l people.Link) bool { return l.ID == id && l.For == is.Person }) {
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
	handle("POST "+at+"/{id}/back", func(w http.ResponseWriter, r *http.Request) error {
		if err := s.People.LetBack(r.PathValue("id")); err != nil {
			return err
		}
		if s.rt != nil {
			s.rt.TriesWaiting() // their work goes on
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return nil
	})
}

var errPeopleOff error = refused{http.StatusServiceUnavailable, "Agenity does not know its people. " + trouble.InTheLog}

// seenPerson is a person as the page shows them.
type seenPerson struct {
	people.Person
	Shown string `json:"shown"` // what the others call them
	First bool   `json:"first"`
	Me    bool   `json:"me"`
	Out   bool   `json:"out"`
}

func (s *Server) seen(is visitor, one people.Person) seenPerson {
	one.Issuer, one.Subject, one.Checked, one.MailChecked = "", "", time.Time{}, false // it says nothing to a person
	return seenPerson{Person: one, Shown: s.People.NameOf(one.ID), First: one.ID == s.People.First(), Me: one.ID == is.Person, Out: !one.Out.IsZero()}
}

// peopleList also says how somebody signs in here: "alone" when Agenity asks nobody, "link" and "company".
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
	links := slices.DeleteFunc(s.People.Links(), func(l people.Link) bool { return !is.first && l.For != is.Person })
	writeJSON(w, http.StatusOK, map[string]any{
		"how": how, "me": s.seen(is, me), "people": all, "links": links, "address": s.PublicURL,
		"found": s.People.Found(is.Person), // see people.People.Found
		"token": is.Session == "" && how == "link",
		// Where they are signed in themselves. A company knows that better, and a link lets nobody in there.
		"browsers": s.browsers(is, how),
	})
	return nil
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
	token, person, err := s.People.ComeIn(a.Code, a.Name, calledBrowser(r.UserAgent()))
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "id": person})
	return nil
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

// letIn makes a link: for somebody new, or for one more browser of a person. The first person makes it for
// everybody, the others for themselves.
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
		return refused{http.StatusConflict, "Agenity asks nobody here who they are, so it cannot tell people apart. Start it without AGENITY_AUTH_MODE=none, and then you can let somebody in."}
	case !is.first && a.For != is.Person:
		return refused{http.StatusForbidden, "Only the person whose Agenity this is can let somebody in."}
	}
	code, l, err := s.People.Invite(a.For, is.Person)
	if err != nil {
		return err
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "id": l.ID, "until": l.Until})
	return nil
}

// afterwards ends what a person who was taken out has here, beside their sessions: their phones, and what Agenity
// was about to do on their word. What they wrote stays. Their subscriptions stay connected until the first person
// removes them, and nothing runs on them any more.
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
	if s.rt != nil {
		for _, one := range s.rt.PersonLeft(id) {
			if to := s.rt.NameNow(one.Agent); to != "" {
				if err := s.fromItself(context.Background(), to, one.Text); err != nil {
					fmt.Fprintf(os.Stderr, "[people] %s does not hear that nobody answers it any more: %v\n", to, err)
				}
			}
		}
		s.points.forget(s.rt.StateDir(), s.whoIs, id)
		if err := runtime.ForgetGitAppsBegun(s.rt.StateDir(), func(person string) bool { return s.whoIs(person, time.Time{}) == s.whoIs(id, time.Time{}) }); err != nil {
			fmt.Fprintf(os.Stderr, "[people] one is out, and what they began at GitHub is still noted: %v\n", err)
		}
	}
}

func (s *Server) takeOut(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	var req struct{ Git map[string]string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
		return refused{http.StatusBadRequest, err.Error()}
	}
	err := s.People.TakeOut(id)
	if errors.Is(err, people.ErrNobody) || errors.Is(err, people.ErrFirst) {
		return err
	}
	s.afterwards(id)
	left := s.leavesGit(id, req.Git)
	if err == nil && left != nil {
		fmt.Fprintf(os.Stderr, "[people] one is out, and their Git accounts are not settled: %v\n", left)
		return refused{http.StatusInternalServerError, "They are out. But what they connected at a Git server is still here: take it out under More, Accounts. " + trouble.NotKept(left)}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "[people] one is out, but it cannot be written down: %v\n", err)
		return refused{http.StatusInternalServerError, "They are out, but only until Agenity starts again. " + trouble.NotKept(err)}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}
