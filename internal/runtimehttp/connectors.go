package runtimehttp

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/agenity-org/agenity/internal/automations"
	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/memory"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/texts"
	"github.com/agenity-org/agenity/internal/trouble"
	"github.com/agenity-org/agenity/internal/vault"
)

// The page Connectors (docs/adr/0077): the services that this Agenity works with, by kind, each with its accounts. A person
// adds one, tries it, changes it and takes it away here. Everybody reads the page and connects accounts of their own. What
// holds for everybody here only somebody changes who may change this Agenity, see inWhich.
//
//	GET    /api/v1/connectors                 all of them, and the kinds
//	GET    /api/v1/connectors/{id}/picture    its sign
//	GET    /api/v1/connectors/{id}/uses       what works with it, or with one service of it: ?kind=&gift=
//	POST   /api/v1/connectors/{id}/try        calls each of its services once
//	POST   /api/v1/connectors/{id}/account    connects an account: {"ask", "values", "name", "to"}, or lets one of who asks
//	                                          go on to the hosts of now: {"ask", "account", "to"}
//	PUT    /api/v1/connectors/{id}            {"kind", "gift", "on"}, {"values"}, or where it is used: {"project", "on"} or
//	                                          {"everywhere", "on"}, see connector_used.go
//	PUT    /api/v1/connectors/jobs/{job}      who does a job that one tool at a time does: {"by", "project", "part"}, see connector_does.go
//	GET    /api/v1/connectors/jobs/place      who starts the containers of agents on this computer, and who could
//	GET    /api/v1/connectors/jobs/git-server who is the built-in Git server, and who could be
//	POST   /api/v1/connectors/{id}/ask-again  a tool that was allowed in a project asks again: {"project", "server", "tool"}
//	POST   /api/v1/connectors/{id}/tell-again what it did not take of what happened here is sent once more
//	DELETE /api/v1/connectors/{id}            takes one away that a person has added, with its accounts
//	POST   /api/v1/connectors/read            reads a folder that a person brings: {"address"} or {"files": {path: base64}}
//	POST   /api/v1/connectors/trial           tries what was read: {"sum", "values", "accounts"}
//	POST   /api/v1/connectors                 the yes to what was read: the same
//
// How a person signs in at a service is in there.go.

func (s *Server) connectorsRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/connectors", s.connectorsAll)
	mux.HandleFunc("GET /api/v1/connectors/{id}/picture", s.connectorPicture)
	mux.HandleFunc("GET /api/v1/connectors/{id}/uses", s.connectorUses)
	mux.HandleFunc("POST /api/v1/connectors/{id}/try", s.connectorTry)
	mux.HandleFunc("POST /api/v1/connectors/{id}/account", s.connectorAccount)
	mux.HandleFunc("PUT /api/v1/connectors/{id}", s.connectorChange)
	mux.HandleFunc("PUT /api/v1/connectors/jobs/{job}", s.connectorDoes)
	mux.HandleFunc("GET /api/v1/connectors/jobs/place", s.connectorStartsHere)
	mux.HandleFunc("GET /api/v1/connectors/jobs/git-server", s.connectorGitServer)
	mux.HandleFunc("DELETE /api/v1/connectors/{id}", s.connectorRemove)
	mux.HandleFunc("POST /api/v1/connectors/{id}/ask-again", s.connectorAsks)
	mux.HandleFunc("POST /api/v1/connectors/{id}/tell-again", s.connectorTellsAgain)
	mux.HandleFunc("POST /api/v1/connectors/read", s.connectorRead)
	mux.HandleFunc("POST /api/v1/connectors/trial", s.connectorTrial)
	mux.HandleFunc("POST /api/v1/connectors", s.connectorAdd)
	s.thereRoutes(mux)
}

// shownConnector is a connector as the page gets it.
type shownConnector struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	About   string            `json:"about"`
	Page    string            `json:"page,omitempty"`
	Release string            `json:"release,omitempty"`
	Sign    bool              `json:"sign,omitempty"`
	Origin  connectors.Origin `json:"origin"`
	Ready   bool              `json:"ready,omitempty"` // the installation has connected it from the start
	Given   bool              `json:"given,omitempty"` // its settings say all that it needs, so nobody types anything here
	Set     bool              `json:"set,omitempty"`   // what somebody typed is enough: no secret has to come with it
	From    string            `json:"from,omitempty"`
	By      string            `json:"by,omitempty"`
	At      *time.Time        `json:"at,omitempty"`
	Gives   []shownGift       `json:"gives"`
	Asks    []shownAsk        `json:"asks"`
	// Talks are the hosts that it and its adapter talk with. Adapter: a program of its own speaks for it. Does are sentences
	// for all else that its file says.
	Talks    []string          `json:"talks"`
	Adapter  bool              `json:"adapter,omitempty"`
	Does     []string          `json:"does"`
	Values   map[string]string `json:"values,omitempty"`
	Accounts []shownAccount    `json:"accounts"`
	Stands   string            `json:"stands"` // comes back with an account, see connectors.Item.Stands
	Trouble  string            `json:"trouble,omitempty"`
	Used     *shownUsed        `json:"used,omitempty"`
}

type shownGift struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about,omitempty"`
	Form  string `json:"form,omitempty"`
	Part  string `json:"part,omitempty"` // of its kind that it does, see job.Parts
	Ask   string `json:"ask,omitempty"`  // the account that it works with
	On    bool   `json:"on"`
	Card  string `json:"card,omitempty"` // of an agent: by this address an automation names it
	// PerUse: each answer of these models costs something, and no subscription holds them.
	PerUse bool `json:"per_use,omitempty"`
	Fixed  bool `json:"fixed,omitempty"`  // it cannot be switched: it is there for the accounts that somebody connects
	InUse  bool `json:"in_use,omitempty"` // people sign in here with it
	Signs  bool `json:"signs,omitempty"`  // people can sign in here with it
	World  bool `json:"world,omitempty"`  // anybody in the world can have an account there
	// Each person signs in there for their own documents, see sources.go. Its accounts here are those of who asks, and nobody hears of others.
	Each bool `json:"each,omitempty"`
}

type shownAsk struct {
	ID      string                `json:"id"`
	Name    string                `json:"name"`
	With    string                `json:"with"`
	GetKey  string                `json:"get_key,omitempty"`
	Fields  []connectors.Field    `json:"fields,omitempty"`
	Waiting *runtime.VoiceConnect `json:"waiting,omitempty"`    // a sign-in that who asks has begun
	To      []string              `json:"to,omitempty"`         // the hosts for which who connects one gives it
	SignsIn bool                  `json:"signs_in,omitempty"`   // it is typed where the sign-in of people is tried, and nowhere else
	Implied bool                  `json:"implied,omitempty"`    // its file says nothing of it, and nobody knows before a try whether it is needed
	ForAll  bool                  `json:"for_all,omitempty"`    // one account is used for everybody, so only who may change this Agenity signs in there
	Agents  bool                  `json:"agents_use,omitempty"` // and all agents work with it, so the same holds for a key that somebody types
}

type shownAccount struct {
	ID    string   `json:"id"`
	Ask   string   `json:"ask,omitempty"`
	Name  string   `json:"name"`
	Kept  string   `json:"kept"` // key, program, git, there or documents: how it is changed
	Owner string   `json:"owner,omitempty"`
	Mine  bool     `json:"mine,omitempty"`
	Left  bool     `json:"left,omitempty"` // who asks may take it away nevertheless
	More  string   `json:"more,omitempty"` // its plan, or the address of its server
	Used  *float64 `json:"used,omitempty"` // per cent of its fullest limit
	Works int      `json:"works,omitempty"`
	Ended bool     `json:"ended,omitempty"`
	Rests []string `json:"rests,omitempty"` // its connector goes to these hosts now: nothing gets it before its person says yes
	At    string   `json:"at,omitempty"`    // of a sign-in there: the host, and what it did not allow and the service asked for
	Wants []string `json:"wants,omitempty"`
	// ForAll: of those that a service with a sign-in there takes, this is the one that is used for everybody now.
	ForAll bool `json:"for_all,omitempty"`
}

// included is a service that is no connector: it is a part of Agenity, or the installation brings it in its register.
type included struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	About string `json:"about,omitempty"`
}

func (s *Server) connectorsAll(w http.ResponseWriter, r *http.Request) {
	all := []shownConnector{}
	accounts := s.accountsByAsk(r.Context())
	items := connectors.Here.All()
	for _, it := range items {
		c := s.shownItem(r.Context(), it)
		for _, a := range it.Asks {
			to, all := it.ForAll(a.ID)
			now := ""
			if all && slices.ContainsFunc(accounts[a.ID], func(one shownAccount) bool { return one.Kept == "there" }) {
				now = s.rt.AccountForAll(a.ID, to)
			}
			for _, one := range accounts[a.ID] {
				one.ForAll = now != "" && one.ID == now
				c.Accounts = append(c.Accounts, one)
			}
		}
		all = append(all, c)
	}
	git, err := s.rt.GitAccountsOf(s.who(r.Context()))
	if err != nil {
		fmt.Fprintf(os.Stderr, "http: connectors: the Git accounts cannot be read: %v\n", err)
	}
	for _, g := range git {
		if i := gitConnector(items, g); i >= 0 {
			all[i].Accounts = append(all[i].Accounts, shownAccount{ID: g.ID, Name: g.Name(), Kept: "git", Mine: true, More: runtime.GitServer(g.RepoURL), Ended: g.SignIn.Ended, Rests: either(g.Rests(), items[i].Calls(), nil)})
		}
	}
	for _, v := range s.theirDocuments(r.Context()) {
		if i := slices.IndexFunc(items, func(it connectors.Item) bool { return it.ID == v.Kind }); i >= 0 {
			all[i].Accounts = append(all[i].Accounts, shownAccount{ID: v.ID, Name: v.Account, Kept: connectors.Documents, Mine: true, Ended: sources.NeedsSignIn(v.State)})
		}
	}
	kinds := []string{}
	for _, k := range connectors.Kinds {
		if connectors.CanBring(k.ID) {
			kinds = append(kinds, k.ID)
		}
	}
	besides := withoutConnector(items)
	if s.Company != nil {
		besides = append(besides, included{connectors.SignIn, "gate", hostOf(s.Company.Issuer()), "Your installation has set it. It cannot be changed here."})
	}
	stores := []memory.HomeState{}
	if s.Memory != nil {
		stores = s.Memory.Homes()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"connectors": all, "included": besides, "kinds": kinds, "jobs": s.jobsNow(r.Context(), stores), "problems": either(s.mayConnect(r.Context()), connectors.Here.Problems(), nil),
		"proposed":   either(s.mayConnect(r.Context()), connectors.Here.Proposals(), nil),
		"may_change": s.mayConnect(r.Context()), "may_account": s.Vault != nil,
		"asks": s.rt.TextFor("", texts.Connector, nil), // what the person wants goes in at {what}
	})
}

// theirDocuments are the connections of who asks to places where documents lie. Those of anybody else are said nowhere.
func (s *Server) theirDocuments(ctx context.Context) []sources.View {
	if s.Sources == nil {
		return nil
	}
	all, err := s.Sources.Theirs(ctx, s.sourcePerson(ctx), "")
	if err != nil {
		fmt.Fprintf(os.Stderr, "http: connectors: what lies elsewhere cannot be read: %v\n", err)
	}
	return all
}

func (s *Server) mayConnect(ctx context.Context) bool {
	return s.rightHere(ctx).Has(rights.ChangeInstallation)
}

func (s *Server) shownItem(ctx context.Context, it connectors.Item) shownConnector {
	sign, _ := it.Sign()
	c := shownConnector{
		ID: it.ID, Name: it.Name, About: it.About, Page: it.Page, Release: it.Release, Sign: len(sign) > 0, Origin: it.Origin, Ready: it.Ready, Given: it.Given, Set: it.IsSet(), From: it.From,
		Talks: append([]string{}, it.Calls()...), Adapter: it.Adapter != "", Does: it.Told(), Values: it.Shown(), Trouble: connectors.Here.Trouble(it.ID), Accounts: []shownAccount{}, Stands: it.Stands(), Used: s.usedOf(ctx, it),
	}
	if it.Origin == connectors.Own && !it.At.IsZero() {
		at := it.At
		c.At, c.By = &at, s.nameOf(it.By)
	}
	for _, g := range it.Gives {
		_, part, _ := strings.Cut(g.Job(), "/")
		c.Gives = append(c.Gives, shownGift{Part: part, Kind: g.Kind, ID: g.ID, Name: g.Name, About: g.About, Form: formOf(g), Ask: g.Account, On: it.Is(g), Card: it.CardOf(g), PerUse: g.Models != nil && g.Models.Plan == nil && g.Form != connectors.FormProgram, Fixed: g.Kind == connectors.SignIn || g.Kind == connectors.Code && it.Origin == connectors.BuiltIn, InUse: g.Kind == connectors.SignIn && s.signsInBy(it.ID), Signs: g.LetsIn(), World: g.SignIn != nil && g.SignIn.World, Each: g.ByPerson()})
	}
	for _, a := range it.Asks {
		shown := shownAsk{ID: a.ID, Name: a.Name, With: a.With, GetKey: a.GetKey, Fields: a.Fields, To: connectors.Here.GoesTo(a.ID), SignsIn: it.OnlySignsIn(a.ID), Implied: a.Implied}
		_, shown.ForAll = it.ForAll(a.ID)
		shown.Agents = it.AgentsUse(a.ID)
		if a.With == connectors.WithBrowser {
			shown.Waiting = s.rt.Connecting(a.Address, a.ID, s.who(ctx))
		}
		c.Asks = append(c.Asks, shown)
	}
	return c
}

// accountsByAsk are the accounts that are connected here, by the kind of account that a connector asks for.
func (s *Server) accountsByAsk(ctx context.Context) map[string][]shownAccount {
	all := map[string][]shownAccount{}
	whose := func(a *shownAccount) {
		a.Owner = s.notMe(ctx, s.ownerOf(people.Subscription, a.ID))
		a.Mine, a.Left = a.Owner == "", a.Owner != "" && s.mayRemove(ctx, a.ID)
	}
	plans, _ := s.rt.Subscriptions()
	seen := map[string]bool{}
	for _, one := range plans {
		a := shownAccount{ID: one.ID, Ask: runtime.AccountOf(one), Name: cmp.Or(one.Name, one.Label, one.Email), Kept: "program", More: one.Plan, Ended: one.Ended || one.Barred}
		for _, full := range []*runtime.FullOf{one.Five, one.Week} {
			if full != nil && (a.Used == nil || full.Used > *a.Used) {
				used := full.Used
				a.Used = &used
			}
		}
		for _, name := range one.Agents {
			if s.seesAgent(ctx, name) {
				a.Works++
			}
		}
		if !one.SignIn && one.Maker != "" {
			a.Kept = "key"
		}
		whose(&a)
		seen[a.ID] = true
		all[a.Ask] = append(all[a.Ask], a)
	}
	if s.Vault == nil {
		return all
	}
	for _, k := range s.Vault.List() {
		if seen[k.ID] || runtime.SignsIn(k.Provider) {
			continue
		}
		a := shownAccount{ID: k.ID, Ask: k.Provider, Name: k.Label, Kept: "key", Rests: k.Rests}
		s.shownThere(k, &a)
		whose(&a)
		all[a.Ask] = append(all[a.Ask], a)
	}
	return all
}

// formOf is how a service speaks. A Git service for which an adapter speaks is a kind of its own.
func formOf(g connectors.Gift) string {
	if g.Code != nil && g.By == connectors.ByAdapter {
		return g.ID
	}
	return g.Form
}

// gitConnector is the one of a Git account: first that whose server it is, then that of the same form, such as for a server
// of one's own.
func gitConnector(items []connectors.Item, g *runtime.GitProvider) int {
	server, form := runtime.GitServer(g.RepoURL), -1
	for i, it := range items {
		for _, one := range it.EntriesOf(connectors.Code, "").Git {
			if runtime.GitServer(one.Address) == server {
				return i
			}
		}
		if it.Origin == connectors.BuiltIn && form < 0 && slices.ContainsFunc(it.Gives, func(one connectors.Gift) bool { return one.Kind == connectors.Code && one.Form == string(g.Kind) }) {
			form = i
		}
	}
	return form
}

// withoutConnector are the entries of the registers that no connector gives.
func withoutConnector(items []connectors.Item) (all []included) {
	all = []included{}
	given := map[string]bool{}
	for _, it := range items {
		e := it.EntriesOf("", "")
		for _, p := range e.Providers {
			given[connectors.Models+p.ID] = true
		}
		for _, v := range e.Voices {
			given[connectors.Voice+v.ID] = true
		}
		for _, p := range e.Places {
			given[connectors.Place+p.ID] = true
		}
		for _, g := range e.Git {
			given[connectors.Code+g.ID] = true
		}
	}
	add := func(kind, id, name, about string) {
		if !given[kind+id] {
			all = append(all, included{kind, id, name, about})
		}
	}
	now := register.Current()
	for _, p := range now.Providers {
		add(connectors.Models, p.ID, p.Name, p.About)
	}
	for _, v := range now.Voices {
		add(connectors.Voice, v.ID, v.Name, v.About)
	}
	for _, p := range now.Places {
		add(connectors.Place, p.ID, p.Name, p.About)
	}
	for _, g := range now.Git {
		add(connectors.Code, g.ID, g.Name, "")
	}
	return all
}

func (s *Server) connectorPicture(w http.ResponseWriter, r *http.Request) {
	it, ok := connectors.Here.Get(r.PathValue("id"))
	b, mime := it.Sign()
	if !ok || len(b) == 0 {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	picture(w, b, mime)
}

// picture answers with one that somebody else drew. It can do nothing: an SVG can hold a program.
func picture(w http.ResponseWriter, b []byte, mime string) {
	h := w.Header()
	h.Set("Content-Type", mime)
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'; style-src 'unsafe-inline'")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=60")
	_, _ = w.Write(b)
}

func refuses(w http.ResponseWriter, code int, why string) {
	writeJSON(w, code, map[string]any{"error": why})
}

// connector finds the one in the address, and answers when there is none.
func connector(w http.ResponseWriter, r *http.Request) (connectors.Item, bool) {
	it, ok := connectors.Here.Get(r.PathValue("id"))
	if !ok {
		refuses(w, http.StatusNotFound, "There is no such connector any more.")
	}
	return it, ok
}

// readsInto takes in what the page sent. The folder of a connector is the longest of it.
func readsInto(w http.ResponseWriter, r *http.Request, into any, most int64) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, most)).Decode(into); err != nil {
		var long *http.MaxBytesError
		if errors.As(err, &long) {
			refuses(w, http.StatusRequestEntityTooLarge, "This folder is too big.")
		} else {
			refuses(w, http.StatusBadRequest, "This cannot be read.")
		}
		return false
	}
	return true
}

func (s *Server) connectorUses(w http.ResponseWriter, r *http.Request) {
	it, ok := connector(w, r)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"uses": s.usesOf(r.Context(), it, r.URL.Query().Get("kind"), r.URL.Query().Get("gift"))})
}

// usesOf are what works with a connector. What somebody may not see has no name for them.
func (s *Server) usesOf(ctx context.Context, it connectors.Item, kind, gift string) []runtime.ConnectorUse {
	all := []runtime.ConnectorUse{}
	for _, u := range s.rt.UsesOf(it.EntriesOf(kind, gift)) {
		if u.Agent() != "" && !s.seesAgent(ctx, u.Agent()) {
			u.What = "An agent of somebody else"
		} else if u.Agent() == "" && u.Project() != "" && !s.sees(ctx, u.Project()) {
			u.What = "A project of somebody else"
		}
		all = append(all, u)
	}
	return append(all, slices.Concat(s.automationUses(ctx, it, kind, gift), s.folderUses(ctx, it, kind, gift), s.jobUses(ctx, it, kind))...) // never null: nobody is an empty list
}

// folderUses are the folders of a connector that persons have connected to the Library. That somebody else has some is said without
// a name.
func (s *Server) folderUses(ctx context.Context, it connectors.Item, kind, gift string) (all []runtime.ConnectorUse) {
	if s.Sources == nil || kind != "" && kind != connectors.Documents {
		return nil
	}
	persons, err := s.Sources.With(ctx, it.DocumentsIn(gift)...)
	if err != nil {
		return nil
	}
	signed, err := s.Sources.SignedIn(ctx, it.ID, it.DocumentsByPerson(gift)...)
	if err != nil {
		return nil
	}
	persons = append(persons, signed...)
	slices.Sort(persons)
	persons = slices.Compact(persons)
	why := "what was read there is found again when it is switched on again."
	if kind == "" {
		why = "what was read there goes out of the Library."
	}
	own := slices.Index(persons, s.sourcePerson(ctx))
	if own >= 0 {
		all = append(all, runtime.ConnectorUse{Kind: connectors.Documents, What: "Your folders in the Library", Why: why})
	}
	if len(persons) > len(all) {
		all = append(all, runtime.ConnectorUse{Kind: connectors.Documents, What: "Folders of somebody else in the Library", Why: why})
	}
	return all
}

// automationUses are the automations that give their work to an agent of this connector.
func (s *Server) automationUses(ctx context.Context, it connectors.Item, kind, gift string) (all []runtime.ConnectorUse) {
	if s.Automations == nil {
		return nil
	}
	on, err := s.Automations.List(ctx, "", automations.Who{Person: s.who(ctx)})
	if err != nil {
		return nil
	}
	for _, g := range it.Gives {
		if g.Kind != connectors.Agents || kind != "" && (g.Kind != kind || g.ID != gift) {
			continue
		}
		for _, a := range on {
			if !a.Active || a.On.Agent == nil || !connectors.IsCard(it.CardOf(g), a.On.Agent.Card) {
				continue
			}
			u := runtime.ConnectorUse{Kind: connectors.Agents, What: a.Name, Why: "Its runs fail until this agent is connected again."}
			if at, _ := s.rightAt(ctx, a.Project); !a.Mine && !at.Has(rights.ReadHistory) {
				u.What = "An automation of somebody else"
			}
			all = append(all, u)
		}
	}
	return all
}

func (s *Server) connectorTry(w http.ResponseWriter, r *http.Request) {
	if it, ok := connector(w, r); ok {
		writesWhenThere(w, stillComes, func() any {
			return map[string]any{"found": s.found(r.Context(), it, connectors.Here.Try(r.Context(), it, s.accountsOf(r.Context())))}
		})
	}
}

// accountsOf gives the accounts of who asks, and else what the installation itself brings: nobody tries a connector with an
// account of somebody else.
func (s *Server) accountsOf(ctx context.Context) func(kind string, to connectors.To) string {
	return func(kind string, to connectors.To) string {
		if s.Vault != nil {
			for _, k := range slices.Backward(s.Vault.ForUse(kind)) {
				if !s.mayChange(ctx, k.ID) {
					continue
				}
				if key, err := s.Vault.GetValue(k.ID, to); err == nil && key != "" {
					return strings.TrimSpace(key)
				}
			}
		}
		return runtime.KeyOfInstallation(kind, to)
	}
}

// goesOn lets what works with some services go on without them. It answers itself when that takes a while, or does not go.
func (s *Server) goesOn(w http.ResponseWriter, r *http.Request, it connectors.Item, kind, gift string) bool {
	waits, err := s.rt.GoOnWithout(r.Context(), it.EntriesOf(kind, gift))
	switch {
	case err != nil:
		refuses(w, http.StatusConflict, sentence(err))
		return false
	case len(waits) > 0:
		for i, name := range waits {
			if !s.seesAgent(r.Context(), name) {
				waits[i] = "an agent of somebody else"
			}
		}
		// It is no deed yet: nothing was switched off. Whoever asks again when they are done finds nobody there any more.
		writeJSON(w, http.StatusConflict, map[string]any{"waits": waits, "error": "They finish their step first and go on with the next one: " + strings.Join(waits, ", ") + "."})
		return false
	}
	return true
}

func (s *Server) connectorChange(w http.ResponseWriter, r *http.Request) {
	it, ok := connector(w, r)
	var a struct {
		Kind, Gift string
		On         bool
		Values     map[string]string
		Everywhere bool
		Project    string
	}
	if !ok || !readsInto(w, r, &a, 64<<10) {
		return
	}
	if a.Everywhere || a.Project != "" {
		if code, why := s.useIn(r.Context(), it, a.Everywhere, a.Project, a.On); code != 0 {
			refuses(w, code, why)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	var err error
	if a.Values != nil {
		typed := maps.Clone(a.Values)
		maps.DeleteFunc(typed, func(id, is string) bool { return it.Values[id] == strings.TrimSpace(is) })
		if err = connectors.Here.Fill(it.ID, a.Values); err == nil {
			err = s.goOnThere(r.Context(), it.Asks, func(ask string) []string { return it.Typed(ask, typed) })
		}
	} else {
		if !a.On && !s.goesOn(w, r, it, a.Kind, a.Gift) {
			return
		}
		err = connectors.Here.Switch(it.ID, a.Kind, a.Gift, a.On)
	}
	if err != nil {
		refuses(w, http.StatusConflict, trouble.Says(sentence(err), err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) connectorRemove(w http.ResponseWriter, r *http.Request) {
	if was, err := connectors.Here.Refuse(r.PathValue("id")); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It could not be taken away.", err))
		return
	} else if was { // one that an agent has handed in, by its sum
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	it, ok := connector(w, r)
	if !ok {
		return
	}
	if it.Origin != connectors.Own {
		refuses(w, http.StatusConflict, it.Name+" comes with this Agenity. Switch off what you do not want of it.")
		return
	}
	if s.signsInBy(it.ID) {
		refuses(w, http.StatusConflict, "People sign in here with "+it.Name+". End that first, then it can be taken away.")
		return
	}
	if !s.goesOn(w, r, it, "", "") {
		return
	}
	if err := connectors.Here.Remove(it.ID); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It could not be taken away.", err))
		return
	}
	if err := cmp.Or(s.rt.Rules().ConnectorGone(r.Context(), it.ID), s.endsPrograms(r.Context(), it)); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It is away, but where it was used is still written down.", err))
		return
	}
	if err := s.notToldAnyMore(r.Context(), it); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It is away, but what it has yet to hear is still written down.", err))
		return
	}
	if err := s.endFolders(r.Context(), it.ID); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It is away, but what was read there is still in the Library.", err))
		return
	}
	if err := cmp.Or(s.endAccounts(it.ID, nil), runtime.EndGitServices(s.rt.StateDir(), it.GitKinds()...)); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It is away, but an account of it could not be removed.", err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// endFolders ends what persons have connected to the Library at a connector, in any version of it, and takes out what was read there. The
// services that stay, stay.
func (s *Server) endFolders(ctx context.Context, id string, stay ...string) error {
	if s.Sources == nil {
		return nil
	}
	return s.Sources.Gone(context.WithoutCancel(ctx), id, stay...)
}

// endAccounts takes out the accounts that were connected for a connector, in any version of it, and ends the sign-ins that are
// still open. Else the next connector with this name would get them. Those of the asks that stay, stay.
func (s *Server) endAccounts(id string, stay []connectors.Ask) error {
	s.rt.EndConnecting(id + ".")
	if s.Vault == nil {
		return nil
	}
	for _, k := range s.Vault.List() {
		if !strings.HasPrefix(k.Provider, id+".") || slices.ContainsFunc(stay, func(a connectors.Ask) bool { return a.ID == k.Provider }) {
			continue
		}
		if err := s.Vault.Delete(k.ID); err != nil {
			return err
		}
		s.isGone(k.ID)
	}
	return nil
}

// goOnThere gives the accounts of who asks for the addresses that they have named themselves in this very request, and for no
// other: somebody else can have typed one meanwhile. Those of others rest until their person says yes too.
func (s *Server) goOnThere(ctx context.Context, asks []connectors.Ask, named func(ask string) []string) error {
	if s.Vault == nil {
		return nil
	}
	for _, a := range asks {
		for _, k := range s.Vault.ListByProvider(a.ID) {
			if len(k.Rests) == 0 || !s.mayChange(ctx, k.ID) || s.cameOfSignIn(k.ID) { // that one holds for one service
				continue
			}
			if err := s.Vault.GiveFor(k.ID, named(a.ID)); err != nil {
				return err
			}
		}
	}
	return nil
}

// connectorAccount connects an account of who asks.
func (s *Server) connectorAccount(w http.ResponseWriter, r *http.Request) {
	it, ok := connector(w, r)
	var a struct {
		Ask, Name, Account string
		Values             map[string]string
		To                 []string // where the page said that it goes, nil: it said nothing
		Stands             string   // how the connector stood when the page said so, see connectors.Item.Stands
	}
	if !ok || !readsInto(w, r, &a, 64<<10) {
		return
	}
	i := slices.IndexFunc(it.Asks, func(one connectors.Ask) bool { return one.ID == a.Ask })
	if i < 0 {
		refuses(w, http.StatusNotFound, it.Name+" asks for no such account.")
		return
	}
	ask := it.Asks[i]
	if it.Given {
		refuses(w, http.StatusConflict, "Your installation has set it. It cannot be changed here.")
		return
	}
	if it.AgentsUse(ask.ID) && !s.mayConnect(r.Context()) { // as with a sign-in there, see signsInThere
		refuses(w, http.StatusForbidden, "All agents here use the account of "+it.Name+". Only who may change this Agenity can connect it.")
		return
	}
	if it.OnlySignsIn(ask.ID) { // it is kept with the sign-in and nowhere else, see signInOf
		refuses(w, http.StatusConflict, "You sign in once through it with Try it. Then it can be used.")
		return
	}
	if a.Account == "" && (a.Stands != "" && a.Stands != it.Stands() || asksForNo(ask, a.Values)) {
		refuses(w, http.StatusConflict, it.Name+" has changed since this page was opened. Look at it once more, then connect the account.")
		return
	}
	if s.Vault == nil {
		refuses(w, http.StatusServiceUnavailable, "The account cannot be kept: the store for keys is closed.")
		return
	}
	if a.Account != "" {
		if !slices.ContainsFunc(s.Vault.ListByProvider(ask.ID), func(k vault.CredMeta) bool { return k.ID == a.Account }) {
			refuses(w, http.StatusNotFound, "This account is not there any more.")
			return
		}
		if !s.mayChange(r.Context(), a.Account) {
			notTheirs(w)
			return
		}
		if s.cameOfSignIn(a.Account) {
			refuses(w, http.StatusConflict, "This sign-in was for the address before. Sign in there again.")
			return
		}
		if err := s.Vault.GiveFor(a.Account, a.To); err != nil {
			refuses(w, http.StatusInternalServerError, "This could not be stored: "+plain(err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	switch ask.With {
	case connectors.WithThere:
		refuses(w, http.StatusConflict, "You sign in at "+it.Name+" itself. Press Try it.")
		return
	case connectors.WithProgram:
		refuses(w, http.StatusConflict, "Its program signs in itself. Open a window for it.")
		return
	case connectors.WithBrowser:
		c, err := s.rt.ConnectAccount(r.Context(), it.Name, ask.Address, ask.Scope, ask.ID, s.who(r.Context()), func(kind, label, key string, hosts []string) error {
			if a.To != nil {
				hosts = a.To
			}
			_, err := s.keepKey(r.Context(), s.theirNewest(r.Context(), kind), kind, label, key, hosts)
			return err
		})
		if err != nil {
			refuses(w, http.StatusBadGateway, sentence(err))
			return
		}
		writeJSON(w, http.StatusOK, c)
		return
	}
	if a.To == nil {
		a.To = connectors.Here.GoesTo(ask.ID)
	}
	a.To = it.GivenWith(ask.ID, a.To, a.Values) // only what this request types, so before the next lines
	// Who may not change what holds for everybody here still connects an account of their own to it.
	for _, f := range ask.Fields {
		if is := it.Values[f.ID]; !f.Secret && is != "" && strings.TrimSpace(a.Values[f.ID]) == "" {
			if a.Values == nil {
				a.Values = map[string]string{}
			}
			a.Values[f.ID] = is
		}
	}
	key, values, why := typed(ask, a.Values)
	maps.DeleteFunc(values, func(id, is string) bool { return it.Values[id] == is })
	if why != "" {
		refuses(w, http.StatusBadRequest, why)
		return
	}
	if len(values) > 0 {
		if !s.mayConnect(r.Context()) {
			refuses(w, http.StatusForbidden, forAll)
			return
		}
		err := connectors.Here.Fill(it.ID, values)
		if err == nil {
			err = s.goOnThere(r.Context(), it.Asks, func(of string) []string { return it.Typed(of, values) })
		}
		if err != nil {
			refuses(w, http.StatusBadRequest, sentence(err))
			return
		}
	}
	if key != "" {
		if err := s.rt.TakesPlan(ask.ID, key, a.To); err != nil {
			refuses(w, http.StatusBadRequest, sentence(err))
			return
		}
		if _, err := s.keepKey(r.Context(), "", ask.ID, cmp.Or(strings.TrimSpace(a.Name), ask.Name), key, a.To); err != nil {
			refuses(w, http.StatusInternalServerError, "The account could not be stored: "+plain(err))
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// theirNewest is the newest account of a kind that who asks has connected: one that is connected again takes its place.
func (s *Server) theirNewest(ctx context.Context, kind string) (id string) {
	for _, before := range s.Vault.ListByProvider(kind) {
		if s.mayChange(ctx, before.ID) {
			id = before.ID
		}
	}
	return id
}

// asksForNo says whether something is typed into a field that there is not. To leave it out would be to send the account
// somewhere else than its person has typed.
func asksForNo(ask connectors.Ask, all map[string]string) bool {
	for id, is := range all {
		if strings.TrimSpace(is) != "" && !slices.ContainsFunc(ask.Fields, func(f connectors.Field) bool { return f.ID == id }) {
			return true
		}
	}
	return false
}

// typed tells the one secret of an account from what is none.
func typed(ask connectors.Ask, all map[string]string) (key string, values map[string]string, why string) {
	values = map[string]string{}
	for _, f := range ask.Fields {
		v := strings.TrimSpace(all[f.ID])
		switch {
		case v == "" && !f.Optional:
			return "", nil, f.Name + " is missing."
		case v == "":
		case f.Secret:
			key = v
		default:
			values[f.ID] = v
		}
	}
	return key, values, ""
}

// broughtFolders are those that somebody brought and to which nobody has said yes yet. They are kept for an hour.
type broughtFolders struct {
	mu  sync.Mutex
	all map[string]broughtFolder // by person and sum
}

type broughtFolder struct {
	files connectors.Files
	name  string // of the connector
	from  string
	at    time.Time
}

const mostBrought = 5

func (b *broughtFolders) keep(key string, one broughtFolder) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.all == nil {
		b.all = map[string]broughtFolder{}
	}
	maps.DeleteFunc(b.all, func(_ string, o broughtFolder) bool { return time.Since(o.at) > time.Hour })
	for len(b.all) >= mostBrought {
		oldest := ""
		for k, o := range b.all {
			if oldest == "" || o.at.Before(b.all[oldest].at) {
				oldest = k
			}
		}
		delete(b.all, oldest)
	}
	b.all[key] = one
}

func (b *broughtFolders) get(key string) (broughtFolder, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	one, ok := b.all[key]
	return one, ok
}

func (b *broughtFolders) drop(key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.all, key)
}

// fetchTime is shorter than what stands in front of Agenity waits for the head of an answer: this one is good or bad, and
// nobody knows that before the repository is there.
const fetchTime = 25 * time.Second

var errSlow = errors.New("it has not come within 25 seconds. The network where Agenity runs may be closed for it, or it is too big for that. Upload the folder instead")

func (s *Server) connectorRead(w http.ResponseWriter, r *http.Request) {
	var a struct {
		Address  string
		Files    map[string][]byte
		Proposal string // the sum of one that an agent has handed in
	}
	if !readsInto(w, r, &a, 80<<20) { // 50 MB as base64
		return
	}
	files, from := connectors.Files(a.Files).AtTop(), "a folder"
	if a.Address = strings.TrimSpace(a.Address); a.Address != "" {
		ctx, cancel := context.WithTimeoutCause(r.Context(), fetchTime, errSlow)
		defer cancel()
		var err error
		if files, err = connectors.Fetch(ctx, a.Address); err != nil {
			refuses(w, http.StatusUnprocessableEntity, sentence(err))
			return
		}
		from = a.Address
	} else if a.Proposal != "" {
		p, its, err := connectors.Here.Proposed(a.Proposal)
		if err != nil {
			refuses(w, http.StatusGone, sentence(err))
			return
		}
		files, from = its, p.By
	}
	it, err := connectors.Here.Read(files, nil, nil)
	if err != nil {
		refuses(w, http.StatusUnprocessableEntity, sentence(err))
		return
	}
	s.brought.keep(s.who(r.Context())+"\n"+it.Sum(), broughtFolder{files, it.Name, from, time.Now()})
	answer := map[string]any{"sum": it.Sum(), "connector": s.shownItem(r.Context(), it)}
	if b, mime := it.Sign(); len(b) > 0 {
		answer["picture"] = map[string]any{"type": mime, "data": b}
	}
	if before, is := connectors.Here.Get(it.ID); is {
		answer["before"] = map[string]any{"release": before.Release, "same": before.Sum() == it.Sum()}
		answer["more"], answer["gone"] = it.News(before)
	}
	writeJSON(w, http.StatusOK, answer)
}

// theTrial makes what somebody has read a connector again, with what they typed for it: accounts, and the other values.
func (s *Server) theTrial(w http.ResponseWriter, r *http.Request) (it connectors.Item, one broughtFolder, accounts, typed map[string]string, key string, ok bool) {
	var a struct {
		Sum      string
		Accounts map[string]map[string]string // by the account that it asks for, and by field
	}
	if !readsInto(w, r, &a, 64<<10) {
		return it, one, nil, nil, "", false
	}
	key = s.who(r.Context()) + "\n" + a.Sum
	if one, ok = s.brought.get(key); !ok {
		refuses(w, http.StatusGone, "This was read too long ago. Choose it again.")
		return it, one, nil, nil, "", false
	}
	first, err := connectors.Here.Read(one.files, nil, nil)
	accounts, typed = map[string]string{}, map[string]string{}
	for _, ask := range first.Asks {
		if first.OnlySignsIn(ask.ID) { // it is typed where the sign-in is tried
			continue
		}
		for _, f := range ask.Fields {
			if v := strings.TrimSpace(a.Accounts[ask.ID][f.ID]); v != "" && f.Secret {
				accounts[strings.TrimPrefix(ask.ID, first.ID+".")] = v
			} else if v != "" {
				typed[f.ID] = v
			}
		}
	}
	if err == nil {
		it, err = connectors.Here.Read(one.files, maps.Clone(typed), accounts)
	}
	if err != nil {
		refuses(w, http.StatusUnprocessableEntity, sentence(err))
		return it, one, nil, nil, "", false
	}
	return it, one, accounts, typed, key, true
}

// The names for the record of what was done, see deeds.go.

func (s *Server) connectorName(r *http.Request, of func(string) string) string {
	if p, _, err := connectors.Here.Proposed(of("id")); err == nil {
		return p.Name
	}
	it, _ := connectors.Here.Get(of("id"))
	return cmp.Or(it.Name, of("id"))
}

func connectorSwitched(s *Server, r *http.Request, of func(string) string) string {
	name := s.connectorName(r, of)
	if project := either(of("everywhere") == "true", "every project", of("project")); project != "" {
		return either(of("on") == "true", "lets "+project+" use "+name, "does not let "+project+" use "+name+" any more")
	}
	it, _ := connectors.Here.Get(of("id"))
	for _, g := range it.Gives {
		if g.Kind == of("kind") && g.ID == of("gift") {
			return "has switched " + name + " " + either(of("on") == "true", "on", "off") + ": " + g.Name
		}
	}
	return "has changed the connector " + name
}

// toolIn is a tool in a project, such as "shop uses rent_boat of Lake".
func toolIn(s *Server, r *http.Request, of func(string) string) string {
	return of("project") + " uses " + of("tool") + " of " + s.connectorName(r, of)
}

func connectorBrought(s *Server, r *http.Request, of func(string) string) string {
	one, _ := s.brought.get(s.who(r.Context()) + "\n" + of("sum"))
	return one.name
}

func (s *Server) connectorTrial(w http.ResponseWriter, r *http.Request) {
	if it, _, _, _, _, ok := s.theTrial(w, r); ok {
		writesWhenThere(w, stillComes, func() any {
			return map[string]any{"found": s.found(r.Context(), it, connectors.Here.Try(r.Context(), it, nil)), "connector": s.shownItem(r.Context(), it)}
		})
	}
}

func (s *Server) connectorAdd(w http.ResponseWriter, r *http.Request) {
	it, one, accounts, typed, key, ok := s.theTrial(w, r)
	if !ok {
		return
	}
	named := func(ask string) []string { return append(it.Fixed(ask), it.Typed(ask, typed)...) }
	if len(accounts) > 0 && s.Vault == nil {
		refuses(w, http.StatusServiceUnavailable, "The account cannot be kept: the store for keys is closed.")
		return
	}
	was, newer := connectors.Here.Get(it.ID)
	err := error(nil)
	if !newer { // what was left of one that had this name is not for this one
		err = cmp.Or(s.endAccounts(it.ID, nil), s.endFolders(r.Context(), it.ID), runtime.EndGitServices(s.rt.StateDir(), it.GitKinds()...))
	}
	if err == nil {
		err = connectors.Here.Yes(it, one.from, s.me(r.Context()))
	}
	if err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It could not be added.", err))
		return
	}
	if err := s.endFolders(r.Context(), it.ID, it.DocumentsIn("")...); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It is added, but what was read where it does not go any more is still in the Library.", err))
		return
	}
	gone := slices.DeleteFunc(was.GitKinds(), func(k runtime.GitProviderKind) bool { return slices.Contains(it.GitKinds(), k) })
	if err := cmp.Or(s.endAccounts(it.ID, it.Asks), s.goOnThere(r.Context(), it.Asks, named), runtime.EndGitServices(s.rt.StateDir(), gone...),
		runtime.GitServicesGoOn(s.rt.StateDir(), s.who(r.Context()), it.GitKinds()...)); err != nil {
		refuses(w, http.StatusInternalServerError, trouble.Says("It is added, but its accounts could not be brought in order.", err))
		return
	}
	s.brought.drop(key)
	if _, err := connectors.Here.Refuse(it.Sum()); err != nil { // it waits for nobody any more
		fmt.Fprintf(os.Stderr, "http: connectors: what an agent has handed in could not be removed: %v\n", err)
	}
	for _, ask := range it.Asks {
		if v := accounts[strings.TrimPrefix(ask.ID, it.ID+".")]; v != "" {
			git, others := it.GitServices(ask.ID)
			for _, g := range git {
				if status, no := s.gitAccountOf(r.Context(), it, g, v); no != "" {
					refuses(w, status, "It is added, but the account could not be connected: "+no)
					return
				}
			}
			if !others {
				continue
			}
			if _, err := s.keepKey(r.Context(), s.theirNewest(r.Context(), ask.ID), ask.ID, ask.Name, v, named(ask.ID)); err != nil {
				refuses(w, http.StatusInternalServerError, "It is added, but the account could not be stored: "+plain(err))
				return
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"id": it.ID})
}

// gitAccountOf connects the account that a person has typed for a Git service of a connector, as one that they connect by itself.
func (s *Server) gitAccountOf(ctx context.Context, it connectors.Item, g connectors.Gift, token string) (status int, no string) {
	for _, at := range it.EntriesOf(connectors.Code, g.ID).Git {
		p := &runtime.GitProvider{Kind: runtime.GitProviderKind(at.Server), RepoURL: at.Address, Token: token, Person: s.who(ctx)}
		if err := runtime.ConnectGitProvider(ctx, s.rt.StateDir(), p); errors.Is(err, runtime.ErrNotSaved) {
			return http.StatusInternalServerError, plain(err)
		} else if err != nil {
			return gitHostWords(p.Kind, p.RepoURL, err)
		}
		s.discovery.Forget(p.ID)
	}
	return 0, ""
}
