package runtimehttp

import (
	"cmp"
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

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/people"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/sources/port"
	"github.com/agenity-org/agenity/internal/trouble"
	"github.com/agenity-org/agenity/internal/vault"
)

// The documents of a person that lie elsewhere (docs/adr/0050, 0097), for the pages Library and Connectors. Each route is for the connections
// of whoever asks: that somebody else has one is said nowhere, not even by another status.

// sourcesBack is where a service sends the browser of a person who has signed in. A registration names exactly this address, and it is the
// same for every service: which one it was stands with the sign-in that the person has begun.
const sourcesBack = "/api/v1/sources/callback"

func (s *Server) sourceRoutes(mux router) {
	few := fewFromPrograms(s.AuthToken == "") // for what asks a service with the key of a person
	mux.HandleFunc("GET /api/v1/sources", s.withSources(s.theirSources))
	mux.HandleFunc("PUT /api/v1/sources/registration", s.withSources(s.registerSource))
	mux.HandleFunc("POST /api/v1/sources/sign-in", s.withSources(s.beginSourceSignIn))
	mux.HandleFunc("GET "+sourcesBack, s.withSources(s.endSourceSignIn))
	mux.HandleFunc("POST /api/v1/sources/code", s.withSources(s.beginSourceCode))
	mux.HandleFunc("GET /api/v1/sources/code", s.withSources(s.sourceCode))
	mux.HandleFunc("POST /api/v1/sources/services", few(s.withSources(s.connectSourceService)))
	mux.HandleFunc("GET /api/v1/sources/{id}/drives", few(s.withSources(s.sourceDrives)))
	mux.HandleFunc("GET /api/v1/sources/{id}/folders", few(s.withSources(s.sourceFolders)))
	mux.HandleFunc("POST /api/v1/sources/{id}/places", s.withSources(s.chooseSourcePlace))
	mux.HandleFunc("DELETE /api/v1/sources/{id}/places/{place}", s.withSources(s.leaveSourcePlace))
	mux.HandleFunc("POST /api/v1/sources/{id}/places/{place}/answer", s.withSources(s.answerSourcePlace))
	mux.HandleFunc("POST /api/v1/sources/{id}/read", s.withSources(s.lookAtSource))
	mux.HandleFunc("DELETE /api/v1/sources/{id}", s.withSources(s.disconnectSource))
}

func (s *Server) withSources(do http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.Sources == nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "This Agenity cannot keep a sign-in, so nothing can be connected."})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		do(w, r)
	}
}

// SourcePerson is how the documents that lie elsewhere know a person: by the ID that they have now.
func SourcePerson(id string) string { return cmp.Or(id, "me") }

// ReadersOf are the persons who read what an agent writes, as the documents that lie elsewhere know them, with a space between.
func ReadersOf(rt *runtime.Runtime, known *people.People) func(runtime.Caller) string {
	return func(by runtime.Caller) string {
		var all []string
		for _, id := range rt.ReadAlong(by) { // nobody for one that is no agent here
			if known != nil {
				id = cmp.Or(known.WhoIs(id, time.Time{}), known.First())
			}
			all = append(all, SourcePerson(id))
		}
		slices.Sort(all)
		return strings.Join(slices.Compact(all), " ")
	}
}

// OpensFor notes that an agent gets the words of documents that only these persons may open, see runtime.Opens.
func OpensFor(rt *runtime.Runtime, known *people.People) func(runtime.Caller, []string) error {
	return func(by runtime.Caller, persons []string) error {
		ids := []string{}
		for _, id := range persons {
			if id == SourcePerson("") || known != nil && id == known.First() {
				id = ""
			}
			ids = append(ids, id)
		}
		return rt.Opens(by, ids)
	}
}

// SourceOwners are the persons to whom the connections belong (docs/adr/0050).
func SourceOwners(known *people.People) sources.Owners { return sourceOwners{known} }

type sourceOwners struct{ known *people.People }

func (o sourceOwners) Own(id, person string) error { return o.known.Own(people.Source, id, person) }
func (o sourceOwners) Whose(id string) (string, bool) {
	return o.known.Whose(people.Source, id)
}
func (o sourceOwners) Disown(id string) { o.known.Disown(people.Source, id) }

// SourcesRest says whether the sign-ins of persons rest: several are here, and an agent of one can read what Agenity itself keeps.
func SourcesRest(rt *runtime.Runtime, known *people.People) func() bool {
	return func() bool { return known.Several() && !rt.AgentsAreContained() }
}

// AccountsOfPerson gives the accounts that somebody has given themselves, and no other: what lies at a connected service is for a person
// what they can open there, and not what the account of somebody else opens, or that of this installation.
func AccountsOfPerson(known *people.People, keys *vault.Vault) func(person string) func(kind string, to connectors.To) string {
	return func(person string) func(string, connectors.To) string {
		return func(kind string, to connectors.To) string {
			for _, k := range slices.Backward(keys.ForUse(kind)) {
				if SourcePerson(known.OwnerOf(people.Subscription, k.ID)) != person {
					continue
				}
				if key, err := keys.GetValue(k.ID, to); err == nil && key != "" {
					return strings.TrimSpace(key)
				}
			}
			return ""
		}
	}
}

func (s *Server) sourcePerson(ctx context.Context) string { return SourcePerson(s.me(ctx)) }

// isOfSource says whether a key in the vault is one of these. No list has it, and no route but those here touches it.
func (s *Server) isOfSource(id string) bool {
	return slices.ContainsFunc(s.Vault.ListByProvider(sources.TokenKind), func(k vault.CredMeta) bool { return k.ID == id })
}

// sourceTrouble answers with the state for which the page has its words.
func (s *Server) sourceTrouble(w http.ResponseWriter, err error) {
	t := (*sources.Trouble)(nil)
	switch {
	case errors.Is(err, sources.ErrNotTheirs):
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "You have no such connection."})
	case errors.Is(err, sources.ErrNotRegistered):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Nobody has said as whom Agenity comes to this service.", "state": sources.Registered})
	case errors.Is(err, sources.ErrWhole):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "Choose a folder, and not all that is yours."})
	case sources.StateOf(err) == sources.Off:
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Its connector is switched off, or not there any more.", "state": sources.Off})
	case sources.StateOf(err) == sources.Resting:
		writeJSON(w, http.StatusConflict, map[string]any{"error": "Agents of several people run beside Agenity here and could read this sign-in. Each agent needs a container of its own first.", "state": sources.Resting})
	case errors.As(err, &t):
		fmt.Fprintf(os.Stderr, "runtimehttp: %v\n", t)
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "It did not work at the service where the documents lie.", "state": t.State, "until": t.Until})
	default:
		fmt.Fprintf(os.Stderr, "runtimehttp: sources: %v\n", err)
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": trouble.Says("That could not be done now.", err)})
	}
}

// comesBack is the address to which the browser can come back, "" when it cannot. On a computer of one's own that is localhost, which a
// service takes with every port.
func (s *Server) comesBack(r *http.Request) string {
	if s.PublicURL != "" {
		return s.PublicURL + sourcesBack
	}
	if host, _, _ := strings.Cut(r.Host, ":"); host == "localhost" {
		return "http://" + r.Host + sourcesBack
	}
	return ""
}

// projectOf is the project of a team, "" for one that has no repository. When nobody can tell it now it answers with the reason, and
// ok is false: nobody says then that it has none. Without a team there is no project, and not that of an agent which is in none.
func (s *Server) projectOf(w http.ResponseWriter, team string) (project string, ok bool) {
	if team == "" {
		return "", true
	}
	repo, _, err := s.repoOf(team)
	if repo != "" {
		return runtime.RepoAddress(repo), true
	}
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"error": plain(err)})
	}
	return "", err == nil
}

func (s *Server) theirSources(w http.ResponseWriter, r *http.Request) {
	who := s.sourcePerson(r.Context())
	project, ok := s.projectOf(w, r.URL.Query().Get("team"))
	if !ok {
		return
	}
	all, err := s.Sources.Theirs(r.Context(), who, project)
	if err != nil {
		s.sourceTrouble(w, err)
		return
	}
	signs, err := s.signsInForDocuments(r)
	if err != nil {
		s.sourceTrouble(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"project": project, "connections": all, "services": s.Sources.Services(who), "rests": s.Sources.Rests(), "contained": s.rt.AgentsAreContained(), "signs": signs})
}

// signsIn is a connector at which each person signs in for their documents, as the page shows it.
type signsIn struct {
	Kind         string          `json:"kind"`
	Name         string          `json:"name"`
	Gives        []signsInFor    `json:"gives"`
	Registers    bool            `json:"registers"` // it lets only registered programs in
	Registration shownRegistered `json:"registration"`
	Page         port.Page       `json:"page"`
}

type signsInFor struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Sites bool   `json:"sites"`
	On    bool   `json:"on"`
}

type shownRegistered struct {
	sources.Registration
	Carried bool   `json:"carried"`
	Back    string `json:"back"`
	Browser bool   `json:"browser"` // a browser can come back
	May     bool   `json:"may"`     // who asks can write it down
}

func (s *Server) signsInForDocuments(r *http.Request) ([]signsIn, error) {
	all := []signsIn{}
	back := s.comesBack(r)
	at, _ := url.Parse(back)
	for _, e := range port.All() {
		kind := s.Sources.Kind(e.Kind)
		if kind == nil {
			continue
		}
		is, carried, err := s.Sources.Registration(r.Context(), e.Kind)
		if err != nil {
			return nil, err
		}
		one := signsIn{Kind: e.Kind, Name: e.Name, Gives: []signsInFor{}, Registers: kind.Abilities().Registers, Page: kind.Page(back), Registration: shownRegistered{
			Registration: is, Carried: carried, Back: back,
			// A release cannot name the address of every Agenity, only the computer of whoever sits at it.
			Browser: back != "" && (!carried || at.Hostname() == "localhost"),
			May:     s.People == nil || askedBy(r.Context()).first,
		}}
		for _, g := range e.Gives {
			_, on := connectors.Here.PeopleSignIn(e.Kind, g.Sites)
			one.Gives = append(one.Gives, signsInFor{ID: g.ID, Name: g.Name, Sites: g.Sites, On: on})
		}
		all = append(all, one)
	}
	return all, nil
}

func (s *Server) registerSource(w http.ResponseWriter, r *http.Request) {
	var is struct {
		Kind string
		sources.Registration
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&is); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	is.Client, is.Tenant = strings.TrimSpace(is.Client), strings.TrimSpace(is.Tenant)
	kind := s.Sources.Kind(is.Kind)
	if kind == nil {
		s.sourceTrouble(w, &sources.Trouble{State: sources.Off})
		return
	}
	if field, why := kind.Checks(is.Registration); why != "" { // it becomes a part of an address
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": why, "field": field})
		return
	}
	if err := s.Sources.Register(r.Context(), is.Kind, is.Registration); err != nil {
		s.sourceTrouble(w, err)
		return
	}
	s.theirSources(w, r)
}

// sourceWant is what the page asks for when somebody connects something.
type sourceWant struct {
	Kind  string `json:"kind"` // the connector
	Sites bool   `json:"sites"`
	Again string `json:"again"` // the connection that gets a new sign-in
	From  string `json:"from"`  // what stood behind /app/, so that they come back to where they were
}

func (s *Server) sourceWants(w http.ResponseWriter, r *http.Request) (is sourceWant, ok bool) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&is); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return is, false
	}
	return is, true
}

func (s *Server) sourceCookie(value string, seconds int, back string) *http.Cookie {
	c := &http.Cookie{Name: "agenity-source-sign-in", Value: value, Path: "/", MaxAge: seconds, HttpOnly: true, SameSite: http.SameSiteLaxMode}
	if strings.HasPrefix(back, "https:") { // a browser takes such a name over https only
		c.Name, c.Secure = "__Host-"+c.Name, true
	}
	return c
}

func (s *Server) beginSourceSignIn(w http.ResponseWriter, r *http.Request) {
	want, ok := s.sourceWants(w, r)
	if !ok {
		return
	}
	back := s.comesBack(r)
	if at := r.Header.Get("Origin"); back == "" || at != "" && at+sourcesBack != back {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "Your browser cannot be sent back to this address. Sign in with a code."})
		return
	}
	address, key, err := s.Sources.Browser(r.Context(), s.sourcePerson(r.Context()), sources.Want{Kind: want.Kind, Sites: want.Sites, Again: want.Again}, back)
	if err != nil {
		s.sourceTrouble(w, err)
		return
	}
	from, _ := url.ParseQuery(strings.TrimPrefix(want.From, "?"))
	http.SetCookie(w, s.sourceCookie(key+"."+want.Kind+"."+url.QueryEscape(from.Encode()), int(sources.SignInLasts.Seconds()), back))
	writeJSON(w, http.StatusOK, map[string]any{"address": address})
}

// endSourceSignIn is where a service sends the browser. Whatever comes, it goes on to the page of its connector, at an address that says in one
// word how it was and has no code in it.
func (s *Server) endSourceSignIn(w http.ResponseWriter, r *http.Request) {
	q, back := r.URL.Query(), s.comesBack(r)
	key, kind, from := "", "", ""
	if c, err := r.Cookie(s.sourceCookie("", 0, back).Name); err == nil {
		key, from, _ = strings.Cut(c.Value, ".")
		kind, from, _ = strings.Cut(from, ".")
	}
	how, err := s.Sources.Back(r.Context(), key, sources.Came{State: q.Get("state"), Code: q.Get("code"), Error: q.Get("error"), Description: q.Get("error_description")})
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtimehttp: the sign-in at a place of documents: %v\n", err)
	}
	if key != "" && how != sources.Late { // it can be that of another tab, whose sign-in still runs
		http.SetCookie(w, s.sourceCookie("", -1, back))
	}
	from, _ = url.QueryUnescape(from)
	to, _ := url.ParseQuery(from)
	to.Set("source", how)
	page := "#/connectors"
	if _, there := port.Of(kind); there { // what stands in a cookie is not taken into an address as it is
		page += "/" + kind
	}
	http.Redirect(w, r, "/app/?"+to.Encode()+page, http.StatusSeeOther)
}

func (s *Server) beginSourceCode(w http.ResponseWriter, r *http.Request) {
	want, ok := s.sourceWants(w, r)
	if !ok {
		return
	}
	is, err := s.Sources.WithCode(r.Context(), s.sourcePerson(r.Context()), sources.Want{Kind: want.Kind, Sites: want.Sites, Again: want.Again})
	s.sourceAnswer(w, is, err)
}

func (s *Server) sourceAnswer(w http.ResponseWriter, answer any, err error) {
	if err != nil {
		s.sourceTrouble(w, err)
		return
	}
	writeJSON(w, http.StatusOK, answer)
}

func (s *Server) sourceCode(w http.ResponseWriter, r *http.Request) {
	is, err := s.Sources.Entered(s.sourcePerson(r.Context()), r.URL.Query().Get("id"))
	s.sourceAnswer(w, is, err)
}

// connectSourceService lets a person choose folders at a connected service, with the account that they have given for it.
func (s *Server) connectSourceService(w http.ResponseWriter, r *http.Request) {
	var is struct{ Service string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&is); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	id, err := s.Sources.Add(r.Context(), s.sourcePerson(r.Context()), is.Service)
	s.sourceAnswer(w, map[string]any{"id": id}, err)
}

func (s *Server) sourceDrives(w http.ResponseWriter, r *http.Request) {
	all, err := s.Sources.Drives(r.Context(), s.sourcePerson(r.Context()), r.PathValue("id"), r.URL.Query().Get("site"))
	s.sourceAnswer(w, map[string]any{"drives": all}, err)
}

func (s *Server) sourceFolders(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	all, err := s.Sources.Folders(r.Context(), s.sourcePerson(r.Context()), r.PathValue("id"), q.Get("drive"), q.Get("in"))
	s.sourceAnswer(w, map[string]any{"folders": all}, err)
}

func (s *Server) chooseSourcePlace(w http.ResponseWriter, r *http.Request) {
	var is struct{ Team, Drive, Folder, Title, URL string }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&is); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	project, ok := s.projectOf(w, is.Team)
	if !ok {
		return
	}
	if project == "" {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "This project has no repository at a Git server, so it has no Library."})
		return
	}
	if u, err := url.Parse(is.URL); err != nil || u.Scheme != "https" { // the page makes a link of it
		is.URL = ""
	}
	err := s.Sources.Choose(r.Context(), s.sourcePerson(r.Context()), r.PathValue("id"), sources.Place{Project: project, Drive: is.Drive, Folder: is.Folder, Title: is.Title, URL: is.URL})
	s.sourceAnswer(w, map[string]any{}, err)
}

func (s *Server) leaveSourcePlace(w http.ResponseWriter, r *http.Request) {
	gone, err := s.Sources.Leave(context.WithoutCancel(r.Context()), s.sourcePerson(r.Context()), r.PathValue("id"), r.PathValue("place"))
	s.sourceAnswer(w, map[string]any{"documents": gone}, err)
}

func (s *Server) answerSourcePlace(w http.ResponseWriter, r *http.Request) {
	var is struct{ Gone bool }
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&is); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	s.sourceAnswer(w, map[string]any{}, s.Sources.Answer(r.Context(), s.sourcePerson(r.Context()), r.PathValue("id"), r.PathValue("place"), is.Gone))
}

func (s *Server) lookAtSource(w http.ResponseWriter, r *http.Request) {
	s.sourceAnswer(w, map[string]any{}, s.Sources.Look(r.Context(), s.sourcePerson(r.Context()), r.PathValue("id")))
}

func (s *Server) disconnectSource(w http.ResponseWriter, r *http.Request) {
	receipt, err := s.Sources.Disconnect(context.WithoutCancel(r.Context()), s.sourcePerson(r.Context()), r.PathValue("id"))
	s.sourceAnswer(w, receipt, err)
}
