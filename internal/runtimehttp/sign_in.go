package runtimehttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/signin"
	"github.com/agenity-org/agenity/internal/trouble"
)

// People come in by a sign-in service that the first person has connected (docs/adr/0084, internal/signin). Nobody is signed in on
// the first four of these routes. What they take proves itself: that it began in this browser, and what the service has signed.
//
//	GET    /api/v1/sign-in            whether there is one, and its name
//	POST   /api/v1/sign-in/begin      where to go to sign in
//	GET    /api/v1/sign-in/callback   where the service sends the browser
//	POST   /api/v1/sign-in/session    the page takes the session, once
//	GET    /api/v1/sign-in/about      how it is connected, as far as it is the affair of who asks
//	POST   /api/v1/sign-in/join       somebody who is here already signs in with it from now on
//	POST   /api/v1/sign-in/try        {"connector", "values"}: signs in once through one that is not in use
//	POST   /api/v1/sign-in/use        {"trial", "anybody"}: puts it into use
//	PUT    /api/v1/sign-in            {"anybody"}: who may come in
//	DELETE /api/v1/sign-in            takes it away
//	POST   /api/v1/sign-in/push       a key with which the service sends its users by itself, see scim.go
//	DELETE /api/v1/sign-in/push       takes that key away
//
// With a gate in front of Agenity there is no service here, and each of them says so.

const signInAt = "/api/v1/sign-in"

func (s *Server) signInRoutes(mux router) {
	handle := func(route string, do func(w http.ResponseWriter, r *http.Request) error) {
		mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			if err := do(w, r); err != nil {
				no := whyNoSignIn(err)
				writeJSON(w, no.status, map[string]any{"error": no.why})
			}
		})
	}
	handle("GET "+signInAt, s.signInIs)
	handle("POST "+signInAt+"/begin", s.signInBegins)
	mux.HandleFunc("GET "+signin.Back, s.signInReturns)
	handle("POST "+signInAt+"/session", s.signInTakes)
	handle("GET "+signInAt+"/about", s.signInAbout)
	handle("POST "+signInAt+"/join", s.signInJoins)
	handle("POST "+signInAt+"/try", s.signInTries)
	handle("POST "+signInAt+"/use", s.signInUses)
	handle("PUT "+signInAt, s.signInOpens)
	handle("DELETE "+signInAt, s.signInEnds)
	handle("POST "+signInAt+"/push", s.signInPushes)
	handle("DELETE "+signInAt+"/push", s.signInPushesNoMore)
	if s.Company == nil {
		mux.HandleFunc("/scim/", s.scimCalled)
	}
}

// whyNoSignIn is an error as an answer. What nobody can do anything about stands in the log.
func whyNoSignIn(err error) refused {
	no := refused{http.StatusConflict, err.Error()}
	switch {
	case errors.As(err, &no):
	case errors.Is(err, signin.ErrWaits), errors.Is(err, signin.ErrTrial):
		no.status = http.StatusGone
	case errors.Is(err, signin.ErrNone), errors.Is(err, signin.ErrHome), errors.Is(err, signin.ErrChanged), errors.Is(err, signin.ErrNoPush), errors.Is(err, people.ErrOut), errors.Is(err, people.ErrOther):
	case errors.Is(err, signin.ErrAway):
		no.status = http.StatusServiceUnavailable
	case errors.Is(err, signin.ErrAddress):
		no = refused{http.StatusBadRequest, signin.ErrAddress.Error()}
	case errors.Is(err, auth.ErrIssuerAway):
		fmt.Fprintf(os.Stderr, "[sign-in] %v\n", err)
		no = refused{http.StatusBadGateway, "The sign-in service does not answer as one. " + trouble.InTheLog}
	default:
		fmt.Fprintf(os.Stderr, "[sign-in] %v\n", err)
		no = refused{http.StatusInternalServerError, trouble.Says("This did not work.", err)}
	}
	return no
}

var (
	errGate  = refused{http.StatusConflict, "Your installation has set how people sign in here. It cannot be changed on this page."}
	errNoKey = refused{http.StatusServiceUnavailable, "No sign-in service can be connected: the store for keys is closed. " + trouble.InTheLog}
)

// signs is the keeper of the sign-in, where there can be one.
func (s *Server) signs() (*signin.Keeper, error) {
	switch {
	case s.Company != nil:
		return nil, errGate
	case s.People == nil:
		return nil, errPeopleOff
	case s.AuthToken == "":
		return nil, errAlone
	case s.SignIn == nil:
		return nil, errNoKey
	}
	return s.SignIn, nil
}

func (s *Server) signInCookie(name, value string, lasts time.Duration, same http.SameSite) *http.Cookie {
	c := &http.Cookie{Name: "agenity-" + name, Value: value, Path: "/", MaxAge: int(lasts.Seconds()), HttpOnly: true, SameSite: same}
	if s.SignIn != nil && strings.HasPrefix(s.SignIn.Home(), "https:") { // a browser takes such a name over https only
		c.Name, c.Secure = "__Host-"+c.Name, true
	}
	return c
}

const (
	carriesCookie = "sign-in"         // what a browser brings back from the service
	waitsCookie   = "sign-in-session" // under what its page gets the session
)

func (s *Server) cookieOf(r *http.Request, name string) string {
	if c, _ := r.Cookie(s.signInCookie(name, "", 0, 0).Name); c != nil {
		return c.Value
	}
	return ""
}

// signInIs is for whoever is not signed in. They read the name of the service and nothing else.
func (s *Server) signInIs(w http.ResponseWriter, _ *http.Request) error {
	name := ""
	if k, err := s.signs(); err == nil {
		is, _ := k.Now()
		name = is.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{"service": name})
	return nil
}

// goesThere answers with the address of the service. The browser keeps what it has to bring back.
func (s *Server) goesThere(w http.ResponseWriter, r *http.Request, begins func(*signin.Keeper) (address, carries string, err error)) error {
	k, err := s.signs()
	if err != nil {
		return err
	}
	if at := r.Header.Get("Origin"); k.Home() != "" && at != "" && at != k.Home() {
		return refused{http.StatusConflict, "The sign-in service sends you back to " + k.Home() + ", and you are at another address. Open Agenity there."}
	}
	address, carries, err := begins(k)
	if err != nil {
		return err
	}
	http.SetCookie(w, s.signInCookie(carriesCookie, carries, signin.BeginLasts, http.SameSiteLaxMode))
	writeJSON(w, http.StatusOK, map[string]any{"address": address})
	return nil
}

func (s *Server) signInBegins(w http.ResponseWriter, r *http.Request) error {
	return s.goesThere(w, r, func(k *signin.Keeper) (string, string, error) { return k.Begin(r.Context()) })
}

func (s *Server) signInJoins(w http.ResponseWriter, r *http.Request) error {
	return s.goesThere(w, r, func(k *signin.Keeper) (string, string, error) { return k.Joins(r.Context(), s.me(r.Context())) })
}

// signInReturns is where the service sends the browser. Whatever comes, the browser goes on to the page, at an address that says in
// one word how it was, and has no code in it.
func (s *Server) signInReturns(w http.ResponseWriter, r *http.Request) {
	how, waits := signin.Again, ""
	if k, err := s.signs(); err == nil {
		how, waits = k.Returns(context.WithoutCancel(r.Context()), s.cookieOf(r, carriesCookie), r.URL.Query())
	}
	if how != signin.Again { // it is good once. What began in another tab can still come back
		http.SetCookie(w, s.signInCookie(carriesCookie, "", -time.Second, http.SameSiteLaxMode))
	}
	if waits != "" {
		http.SetCookie(w, s.signInCookie(waitsCookie, waits, time.Minute, http.SameSiteStrictMode))
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	http.Redirect(w, r, "/app/?signed="+url.QueryEscape(how), http.StatusSeeOther)
}

// signInTakes gives the page its session. The cookie that proves it is one that no page can read, and no other page can send.
func (s *Server) signInTakes(w http.ResponseWriter, r *http.Request) error {
	k, err := s.signs()
	if err != nil {
		return err
	}
	token, person, err := k.Takes(s.cookieOf(r, waitsCookie), calledBrowser(r.UserAgent()))
	if err != nil {
		return err
	}
	http.SetCookie(w, s.signInCookie(waitsCookie, "", -time.Second, http.SameSiteStrictMode))
	writeJSON(w, http.StatusCreated, map[string]any{"token": token, "id": person})
	return nil
}

// signInAbout is for the page. Who may not change it reads the name of the service, and whether they come in by it.
func (s *Server) signInAbout(w http.ResponseWriter, r *http.Request) error {
	is := askedBy(r.Context())
	about := map[string]any{"may_change": false}
	if s.Company != nil {
		about["gate"] = hostOf(s.Company.Issuer())
		writeJSON(w, http.StatusOK, about)
		return nil
	}
	k, err := s.signs()
	if err != nil {
		about["why_not"] = err.Error()
		writeJSON(w, http.StatusOK, about)
		return nil
	}
	// How long somebody who is taken out there is still in here: with the page open in minutes, and with only a phone in hours.
	about["asked"] = int(limits.Reads(s.rt.Limit).Long("", limits.SignInAsked).Minutes())
	about["phone"] = max(1, int(s.phoneLasts().Hours()))
	now, connected := k.Now()
	if connected {
		about["service"], about["mine"], about["renews"] = now.Name, s.People.SignsIn(is.Person), now.Renews
		about["come"] = comeFrom(now, is.first, k.Home()+scimAt)
	}
	if is.first {
		about["may_change"], about["token_at"] = true, s.TokenAt
		if k.Home() == "" {
			about["why_not"] = signin.ErrHome.Error()
		} else {
			about["back"] = k.Home() + signin.Back
		}
		if trial, has := k.Trial(); has {
			about["trial"] = trial
		}
		if connected {
			about["connector"], about["issuer"], about["client"], about["anybody"], about["since"], about["values"], about["stands"] = now.Connector, now.Issuer, now.Client, now.Anybody, now.Since, now.Values, now.Stands()
		}
		about["out"] = s.comesOnlyBy(now.Issuer)
		about["beside"] = s.rt.AgentsBeside() // what "everybody there" means then, the page says
	}
	writeJSON(w, http.StatusOK, about)
	return nil
}

// comes says how the users of the service come here. When it sends them by itself, and what one has to know for that, is for the first
// person alone.
type comes struct {
	Push    bool      `json:"push,omitempty"`    // it can send them
	Sends   bool      `json:"sends,omitempty"`   // it has a key for it
	Brought bool      `json:"brought,omitempty"` // it has sent some: of those who are new only whom it sends comes in
	Page    string    `json:"page,omitempty"`    // where one adds them by hand
	Hint    string    `json:"hint,omitempty"`
	At      string    `json:"at,omitempty"` // the address that one enters there, with the key
	Since   time.Time `json:"since,omitzero"`
	Heard   time.Time `json:"heard,omitzero"`
}

func comeFrom(now signin.Service, first bool, at string) (is comes) {
	is = comes{Push: now.Ways.Push, Sends: now.Push != nil, Page: now.Ways.Page}
	if now.Push == nil {
		now.Push = &signin.Push{}
	}
	if is.Brought = now.Push.Brings; first && is.Push {
		is.At = at
	}
	if first {
		is.Hint, is.Since, is.Heard = now.Ways.Hint, now.Push.Since, now.Push.Heard
	}
	return is
}

// comesOnlyBy are those who come in by this service and have no other way.
func (s *Server) comesOnlyBy(issuer string) []string {
	all := []string{}
	for _, one := range s.People.List() {
		if issuer != "" && one.Issuer == issuer && one.Subject != "" && one.Out.IsZero() && one.ID != s.People.First() {
			all = append(all, s.People.NameOf(one.ID))
		}
	}
	return all
}

func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return u.Host
}

func (s *Server) signInTries(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Connector, Stands string // as it stood when the page was opened, see connectors.Item.Stands
		Values            map[string]string
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&a) != nil {
		return refused{http.StatusBadRequest, "This cannot be read."}
	}
	return s.goesThere(w, r, func(k *signin.Keeper) (string, string, error) {
		service, secret, err := s.signInOf(a.Connector, a.Stands, a.Values)
		if err != nil {
			return "", "", err
		}
		return k.Tries(r.Context(), service, secret)
	})
}

// signInOf is the service that a connector describes, with what the first person has typed for it. None of that is written into the
// connector: others may change one, and nobody but the first person says at which address people sign in.
func (s *Server) signInOf(connector, stands string, all map[string]string) (is signin.Service, secret string, err error) {
	it, known := connectors.Here.Get(connector)
	if !known {
		return is, "", refused{http.StatusNotFound, "There is no such connector any more."}
	}
	gift := slices.IndexFunc(it.Gives, func(g connectors.Gift) bool { return g.Kind == connectors.SignIn })
	if gift < 0 {
		return is, "", refused{http.StatusBadRequest, "Nobody signs in at " + it.Name + "."}
	}
	// What is typed goes to the address that the page has shown, and the secret of the client with it.
	changed := refused{http.StatusConflict, it.Name + " has changed since this page was opened. Look at it once more, then try it."}
	if stands != "" && stands != it.Stands() {
		return is, "", changed
	}
	values, now, needs := map[string]string{}, signin.Service{}, ""
	if s.signsInBy(it.ID) {
		now, _ = s.SignIn.Now()
	}
	if i := slices.IndexFunc(it.Asks, func(one connectors.Ask) bool { return one.ID == it.Gives[gift].Account }); i >= 0 {
		ask, why := it.Asks[i], ""
		if asksForNo(ask, all) {
			return is, "", changed
		}
		ask.Fields = slices.Clone(ask.Fields)
		for j, f := range ask.Fields {
			if f.Secret && !f.Optional && now.Secret != "" { // nobody can read it here, so nobody has to type it again
				ask.Fields[j].Optional, needs = true, f.Name
			}
		}
		if secret, values, why = typed(ask, all); why != "" {
			return is, "", refused{http.StatusBadRequest, why}
		}
	}
	at, err := it.SignsIn(values)
	if err != nil {
		return is, "", refused{http.StatusBadRequest, sentence(err)}
	}
	if needs != "" && secret == "" && (at.Address != now.Issuer || at.Client != now.Client) {
		return is, "", refused{http.StatusBadRequest, needs + " is missing. The one from before is for another address or client."}
	}
	come := it.PeopleOf(values)
	return signin.Service{Connector: it.ID, Name: at.Name, Issuer: at.Address, Client: at.Client, Scopes: at.Scopes, With: at.With, Values: values,
		Ways: signin.Ways{Push: come.Push, ID: come.ID, Page: come.Page, Hint: come.Hint}}, secret, nil
}

func (s *Server) signInUses(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Trial   string
		Anybody *bool // nobody is let in because somebody forgot to say who comes in
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a) != nil {
		return refused{http.StatusBadRequest, "This cannot be read."}
	}
	k, err := s.signs()
	if err != nil {
		return err
	}
	if a.Anybody == nil {
		return refused{http.StatusBadRequest, "Say first who may come in: everybody who can sign in there, or only whom you add."}
	}
	is, err := k.Uses(a.Trial, *a.Anybody)
	if err != nil {
		return err
	}
	hasDone(r.Context(), "has put the sign-in with "+is.Name+" into use, for "+comesIn(is.Anybody))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

func comesIn(anybody bool) string {
	return either(anybody, "everybody who can sign in there", "those who are known here")
}

func (s *Server) signInOpens(w http.ResponseWriter, r *http.Request) error {
	var a struct {
		Anybody *bool
		Stands  string // as the page has shown it, see signin.Service.Stands
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&a) != nil || a.Anybody == nil {
		return refused{http.StatusBadRequest, "This cannot be read."}
	}
	k, err := s.signs()
	if err != nil {
		return err
	}
	if err := k.Opens(a.Stands, *a.Anybody); err != nil {
		return err
	}
	hasDone(r.Context(), "has opened the sign-in for "+comesIn(*a.Anybody))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// asShown is the keeper, and how the service stood that the page has shown to whoever says yes.
func (s *Server) asShown(w http.ResponseWriter, r *http.Request) (k *signin.Keeper, stands string, err error) {
	var a struct{ Stands string }
	if err := readsBody(w, r, &a); err != nil {
		return nil, "", err
	}
	k, err = s.signs()
	return k, a.Stands, err
}

func (s *Server) signInEnds(w http.ResponseWriter, r *http.Request) error {
	k, stands, err := s.asShown(w, r)
	if err != nil {
		return err
	}
	now, _ := k.Now()
	if err := k.Ends(stands); err != nil {
		return err
	}
	hasDone(r.Context(), "has taken the sign-in with "+now.Name+" away")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	return nil
}

// goesOnThere asks the service, when it is time, whether the session that somebody shows goes on.
func (s *Server) goesOnThere(shows string) error {
	err := s.SignIn.GoesOn(shows)
	switch {
	case err == nil, errors.Is(err, people.ErrOut): // what the session says is said where it is looked at
		return nil
	case errors.Is(err, signin.ErrAway):
		return refused{http.StatusServiceUnavailable, err.Error()}
	}
	fmt.Fprintf(os.Stderr, "[people] what the sign-in service says of somebody cannot be written down: %v\n", err)
	return refused{http.StatusServiceUnavailable, trouble.Says("Agenity cannot write down who you are now.", err)}
}

// signsInBy says whether people sign in here with what this connector describes.
func (s *Server) signsInBy(connector string) bool {
	k, err := s.signs()
	if err != nil {
		return false
	}
	now, is := k.Now()
	return is && now.Connector == connector
}

// ─── what the keeper hands on ────────────────────────────────────

// HeardOf takes over what the service says of somebody beside their name: what was prepared for their address, when the service has
// checked it, and in which groups they are.
func (s *Server) HeardOf(person string, is *auth.Identity) error {
	v := people.Visit{Person: person}
	if is.Extra["mail_is_theirs"] != "" {
		if err := s.came(v, is.Extra["mail"]); err != nil {
			return err
		}
	}
	s.inGroups(v, is.Issuer, is)
	return nil
}

// DidSignIn writes down what has happened to somebody by their sign-in, and by no request of theirs.
func (s *Server) DidSignIn(person, did string) {
	if s.rt != nil {
		s.rt.Keeps(s.nameOf(person), history.Act{Kind: history.OfPeople, Who: history.ByPerson(s.whoIs(person, time.Time{})), Does: did})
	}
}
