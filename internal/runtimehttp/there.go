package runtimehttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/there"
	"github.com/agenity-org/agenity/internal/history"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/signedin"
	"github.com/agenity-org/agenity/internal/vault"
)

// A person signs in at a service that they connect (docs/adr/0090, internal/signedin). First the page shows where that is and what the
// service is asked for, and the click holds for exactly that.
//
//	POST /api/v1/connectors/{id}/there     {"ask"}: where one signs in for it. Nothing is sent there but questions that anybody can ask
//	POST /api/v1/connectors/{id}/sign-in   {"ask", "stands", "door", "client", "secret"}: where the browser goes
//	GET  /api/v1/connectors/signed-in      where the service sends the browser
//	GET  /api/v1/connectors/client         what Agenity is, for a service that wants to read it

func (s *Server) thereRoutes(mux router) {
	mux.HandleFunc("POST /api/v1/connectors/{id}/there", s.thereLooks)
	mux.HandleFunc("POST /api/v1/connectors/{id}/sign-in", s.thereBegins)
	mux.HandleFunc("GET "+signedin.Back, s.thereReturns)
	mux.HandleFunc("GET "+signedin.Document, s.thereDescribes)
}

// shownDoor is what a person reads before they go there.
type shownDoor struct {
	Ask     string   `json:"ask"`
	Host    string   `json:"host"`              // where they sign in
	Besides []string `json:"besides,omitempty"` // other hosts that take a part in it
	Scopes  []string `json:"scopes,omitempty"`  // in the words of the service
	Door    string   `json:"door"`              // comes back with the click, see there.Door.Stands
	Typed   bool     `json:"typed,omitempty"`   // the service wants a client that a person has registered there
	Back    string   `json:"back,omitempty"`    // and the address that it has to have for it
	Nowhere string   `json:"nowhere,omitempty"` // why nobody can go there now
}

const keysClosed = "The account cannot be kept: the store for keys is closed."

// keeps is the account of who asks that gets another sign-in, "" when they have none that came of one.
func (s *Server) keeps(ctx context.Context, ask string) string {
	if s.There == nil || s.Vault == nil {
		return ""
	}
	id := ""
	for _, k := range s.Vault.ListByProvider(ask) {
		if s.mayChange(ctx, k.ID) && s.cameOfSignIn(k.ID) {
			id = k.ID
		}
	}
	return id
}

func (s *Server) shownDoor(ctx context.Context, it connectors.Item, ask string, d there.Door) shownDoor {
	if s.There == nil {
		return shownDoor{Ask: ask, Host: d.Host(), Nowhere: keysClosed}
	}
	d = s.There.Asks(d, s.keeps(ctx, ask))
	is := shownDoor{Ask: ask, Host: d.Host(), Besides: d.Besides(), Scopes: d.Scopes, Door: d.Stands()}
	if s.There.Home() == "" {
		is.Nowhere = signedin.ErrHome.Error()
	} else if is.Typed = s.There.Types(ctx, it.ID, d); is.Typed {
		is.Back = s.There.Home() + signedin.Back
	}
	return is
}

// foundThere is what came of a try, with the place where one signs in.
type foundThere struct {
	connectors.Found
	There *shownDoor `json:"there,omitempty"`
}

func (s *Server) found(ctx context.Context, it connectors.Item, all []connectors.Found) (shown []foundThere) {
	for _, f := range all {
		one := foundThere{Found: f}
		if i := slices.IndexFunc(it.Gives, func(g connectors.Gift) bool { return g.Kind == f.Kind && g.ID == f.ID }); f.Door != nil && i >= 0 {
			d := s.shownDoor(ctx, it, it.Gives[i].Account, *f.Door)
			one.There = &d
		}
		shown = append(shown, one)
	}
	return shown
}

// signsInThere finds the service of a connector for which who asks can sign in with this account. One that is used for everybody here is
// for whoever may change what holds for all.
func (s *Server) signsInThere(w http.ResponseWriter, r *http.Request, it connectors.Item, ask string) (g connectors.Gift, ok bool) {
	for _, g := range it.Gives {
		if g.Account == ask && ask != "" && connectors.Here.There(it, g) {
			if _, all := it.ForAll(ask); all && !s.mayConnect(r.Context()) {
				refuses(w, http.StatusForbidden, "The sign-in at "+it.Name+" is used for everybody here. Only who may change this Agenity can sign in there.")
				return g, false
			}
			if s.There == nil || s.Vault == nil {
				refuses(w, http.StatusServiceUnavailable, keysClosed)
				return g, false
			}
			return g, true
		}
	}
	refuses(w, http.StatusConflict, "Nobody signs in at "+it.Name+" that way.")
	return g, false
}

func (s *Server) thereLooks(w http.ResponseWriter, r *http.Request) {
	it, ok := connector(w, r)
	var a struct{ Ask string }
	if !ok || !readsInto(w, r, &a, 4<<10) {
		return
	}
	g, ok := s.signsInThere(w, r, it, a.Ask)
	if !ok {
		return
	}
	d, err := connectors.Here.Door(r.Context(), it, g)
	if err != nil {
		refuses(w, http.StatusBadGateway, sentence(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"there": s.shownDoor(r.Context(), it, a.Ask, *d), "stands": it.Stands()})
}

func (s *Server) thereBegins(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	it, ok := connector(w, r)
	var a struct{ Ask, Stands, Door, Client, Secret string }
	if !ok || !readsInto(w, r, &a, 64<<10) {
		return
	}
	g, ok := s.signsInThere(w, r, it, a.Ask)
	if !ok {
		return
	}
	home := s.There.Home()
	if at := r.Header.Get("Origin"); home != "" && at != "" && at != home {
		refuses(w, http.StatusConflict, "After the sign-in you come back to "+home+", and you are at another address. Open Agenity there.")
		return
	}
	ctx := r.Context()
	d, err := connectors.Here.Door(ctx, it, g)
	if err != nil {
		refuses(w, http.StatusBadGateway, sentence(err))
		return
	}
	account := s.keeps(ctx, a.Ask)
	if *d = s.There.Asks(*d, account); a.Stands != it.Stands() || a.Door != d.Stands() {
		// A service that says something else each time never gets further than to this.
		writeJSON(w, http.StatusConflict, map[string]any{"error": "What you have read here is not the same any more. Read it once more, then sign in.", "there": s.shownDoor(ctx, it, a.Ask, *d), "stands": it.Stands()})
		return
	}
	address, carries, err := s.There.Begins(ctx, signedin.Want{Person: s.who(ctx), Connector: it.ID, Kind: a.Ask, Name: it.Name, Account: account, ID: strings.TrimSpace(a.Client), Secret: strings.TrimSpace(a.Secret)}, *d)
	switch {
	case errors.Is(err, signedin.ErrHome), errors.Is(err, signedin.ErrClient):
		refuses(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		refuses(w, http.StatusBadGateway, sentence(err))
		return
	}
	http.SetCookie(w, s.thereCookie(carries, signedin.BeginLasts))
	writeJSON(w, http.StatusOK, map[string]any{"address": address})
}

func (s *Server) thereCookie(value string, lasts time.Duration) *http.Cookie {
	c := &http.Cookie{Name: "agenity-sign-in-there", Value: value, Path: "/", MaxAge: int(lasts.Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if s.There != nil && strings.HasPrefix(s.There.Home(), "https:") { // a browser takes such a name over https only
		c.Name, c.Secure = "__Host-"+c.Name, true
	}
	return c
}

// thereReturns is where the service sends the browser. Whatever comes, the browser goes on to the page of the connector, at an address
// that says in one word how it was, and has no code in it.
func (s *Server) thereReturns(w http.ResponseWriter, r *http.Request) {
	id, how := "", signedin.Stranger
	if c, _ := r.Cookie(s.thereCookie("", 0).Name); c != nil && s.There != nil {
		id, how = s.There.Returns(context.WithoutCancel(r.Context()), c.Value, r.URL.Query(), func(person string) bool { return s.theirs(r, person) })
	}
	if how != signedin.Stranger { // it is good once. What began in another tab can still come back
		http.SetCookie(w, s.thereCookie("", -time.Second))
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	to := "#/connectors"
	if id != "" {
		to += "/" + url.PathEscape(id)
	}
	http.Redirect(w, r, "/app/?there="+url.QueryEscape(how)+to, http.StatusSeeOther)
}

// thereDescribes says what Agenity is. Anybody can read it, and there is nothing of this installation in it but its address.
func (s *Server) thereDescribes(w http.ResponseWriter, r *http.Request) {
	if s.There != nil {
		if is, here := s.There.Describes(); here {
			w.Header().Set("Cache-Control", "public, max-age=3600")
			writeJSON(w, http.StatusOK, is)
			return
		}
	}
	http.NotFound(w, r)
}

// StoresThere keeps an account that came of a sign-in for the person who has begun it, and RemovesThere takes it away again.
func (s *Server) StoresThere(person, kind, label, value string, hosts []string) (string, error) {
	ctx := s.inNameOf(context.Background(), person)
	id, err := s.storesFor(ctx, "", kind, label, "", value, hosts)
	if err == nil && s.rt != nil {
		s.rt.Keeps(s.nameOf(s.me(ctx)), history.Act{Kind: history.OfSettings, Who: history.ByPerson(s.whoIs(s.me(ctx), time.Time{})), Does: "has connected an account of " + label})
	}
	return id, err
}

func (s *Server) RemovesThere(id string) {
	if err := s.Vault.Delete(id); err != nil {
		fmt.Fprintf(os.Stderr, "[sign-in there] an account cannot be taken away: %v\n", err)
		return
	}
	s.isGone(id)
}

// endsThere takes away the accounts of a person that came of a sign-in, and ends them at the services.
func (s *Server) endsThere(person string) {
	for _, account := range s.People.Of(people.Subscription, person) {
		if s.cameOfSignIn(account) {
			s.RemovesThere(account)
		}
	}
}

func (s *Server) cameOfSignIn(account string) bool {
	if s.There == nil {
		return false
	}
	_, is := s.There.Of(account)
	return is
}

// shownThere is an account that came of a sign-in there, as the page shows it.
func (s *Server) shownThere(k vault.CredMeta, a *shownAccount) {
	if s.There == nil {
		return
	}
	if is, came := s.There.Of(k.ID); came { // what moves to another address needs another sign-in, and no yes
		a.Kept, a.At, a.Wants, a.Ended, a.Rests = "there", is.Host, is.Wants, is.Ended || len(k.Rests) > 0, nil
	}
}
