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
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/forge/gitapp"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/rights"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/speech"
	"github.com/agenity-org/agenity/internal/vault"
)

// The first steps of a person: an account for the models, a Git account, the places where
// agents run, and the voice. Nothing here is a second store of them. The setup says what is
// there and what is missing, and keeps only what a person chose (runtime.Setup).

func (s *Server) setupRoutes(mux router) {
	mux.HandleFunc("GET /api/v1/setup", s.setup)
	mux.HandleFunc("PUT /api/v1/setup", s.changeSetup)
	mux.HandleFunc("POST /api/v1/setup/models", s.addModels)
	mux.HandleFunc("DELETE /api/v1/setup/models/{id}", s.removeModels)
	mux.HandleFunc("GET /api/v1/repositories", s.repositories)
	mux.HandleFunc("POST /api/v1/repositories", s.newRepository)
	mux.HandleFunc("POST /api/v1/git-accounts/sign-in", s.beginGitSignIn)
	mux.HandleFunc("GET "+gitSignInBack, s.endGitSignIn)
	mux.HandleFunc("GET /api/v1/git-apps", s.theGitApps)
	mux.HandleFunc("POST /api/v1/git-apps", s.beginGitApp)
	mux.HandleFunc("PATCH /api/v1/git-apps", s.changeGitApp)
	mux.HandleFunc("POST /api/v1/git-apps/look", s.lookAtGitApps)
	mux.HandleFunc("GET /api/v1/people/{id}/git", s.gitOfPerson)
	mux.HandleFunc("GET "+gitAppMade, s.madeGitApp)
	mux.HandleFunc("GET "+gitAppSeen, s.seenGitApp)
	s.sourceRoutes(mux)
}

// brought says of an entry that the installation brings it. The page marks it.
type brought struct {
	Installation bool `json:"installation,omitempty"`
}

type setupModels struct {
	brought
	ID    string `json:"id"`
	Name  string `json:"name"`            // of the source
	Label string `json:"label"`           // of the account
	Ended bool   `json:"ended,omitempty"` // it needs a new sign-in
}

type setupGit struct {
	brought
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Login   string `json:"login,omitempty"`
	Address string `json:"address,omitempty"`
	SignIn  bool   `json:"sign_in,omitempty"` // a person can sign in at this server, or did
	Ended   bool   `json:"ended,omitempty"`   // the account needs a new sign-in
	Trouble string `json:"trouble,omitempty"` // why the server does not run, which only the built-in one says
	App     bool   `json:"app,omitempty"`     // it is an App: GET /api/v1/git-apps says more
	New     string `json:"new,omitempty"`     // the page on which the person makes a repository, where Agenity makes none
	Rests   string `json:"rests,omitempty"`   // why nobody gets it now, see runtime.GitProvider.Rests
}

// setupService is a Git service at which a person can have an account, with what its form on the page needs to know.
type setupService struct {
	Kind    string `json:"kind"`
	Name    string `json:"name"`
	Address string `json:"address,omitempty"` // of the server that it is when a person types none
	Others  bool   `json:"others,omitempty"`  // they can type another one
	Page    string `json:"page,omitempty"`    // behind the address: where they make a token
	Help    string `json:"help,omitempty"`    // what they choose there
	App     bool   `json:"app,omitempty"`     // it is connected with a few clicks and without a token, see internal/forge/gitapp
	// Where a token goes, for a service for which the program of a connector speaks: what a person reads of that program, and
	// the hosts. Stands comes back with the token, so that their yes is for this and for nothing that came later.
	Program string   `json:"program,omitempty"`
	Goes    []string `json:"goes,omitempty"`
	Stands  string   `json:"stands,omitempty"`
}

func setupServices() []setupService {
	all := []setupService{}
	for _, its := range forge.All() {
		one := setupService{Kind: string(its.Kind), Name: its.Name, Address: its.Address, Others: its.Others(), Page: its.NewToken.Page, Help: its.NewToken.Help, Goes: its.Goes, Stands: its.Mark}
		if its.Mark != "" {
			one.Program = connectors.SpeaksForIt
		}
		_, one.App = gitapp.At(its.Kind)
		all = append(all, one)
	}
	return all
}

type setupPlace struct {
	brought
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	About     string  `json:"about,omitempty"`
	Trust     string  `json:"trust"`
	PerHour   float64 `json:"usd_per_hour,omitempty"`
	Ready     bool    `json:"ready"`
	Connected bool    `json:"connected"` // it needs no account, or has one
	Chosen    bool    `json:"chosen"`
}

type setupView struct {
	Waits         string   `json:"waits,omitempty"` // why this person begins nothing here yet, whatever they set up
	Done          bool     `json:"done"`            // a lead can begin
	Finished      bool     `json:"finished"`        // the person went through the steps
	Tools         []string `json:"tools"`           // the tool servers of the place, beside ours
	Missing       []string `json:"missing"`         // the steps without which no lead can begin
	Subscriptions struct {
		Done     bool          `json:"done"`
		Accounts []setupModels `json:"accounts"`
	} `json:"subscriptions"`
	Git struct {
		Done     bool           `json:"done"`
		Accounts []setupGit     `json:"accounts"`
		Servers  []setupGit     `json:"servers"` // of the installation, without an account yet
		Services []setupService `json:"services"`
		Default  string         `json:"default"`
		// Beside: agents have no container of their own, so they can read the files of Agenity, the keys too.
		Beside bool `json:"beside,omitempty"`
	} `json:"git"`
	Places struct {
		Done bool         `json:"done"`
		All  []setupPlace `json:"all"`
		// SignIns are the accounts that need a sign-in in the cluster too.
		SignIns []runtime.SignInThere `json:"sign_ins,omitempty"`
		// Moves is how many agents share the one container of this installation, and whether they get
		// their own by themselves.
		Moves *runtime.MovesNow `json:"moves,omitempty"`
	} `json:"places"`
	Voice struct {
		Listen runtime.VoiceNow `json:"listen"`
		Speak  runtime.VoiceNow `json:"speak"`
	} `json:"voice"`
}

// setupNow is what is there for one person: the subscriptions are theirs.
func (s *Server) setupNow(who string) (v setupView, err error) {
	chosen, choices := s.rt.Setup(), s.rt.Choices(runtime.Order{Person: who})
	can := choices.ForAgents()
	v.Finished, v.Missing = chosen.Finished, []string{}
	_, v.Tools = s.rt.EnvironmentOf()
	v.Git.Beside = s.rt.AgentsBeside()
	if book := s.rt.Rights(); book != nil && book.StartsNothing(who) {
		v.Waits = rights.ErrNotLetIn.Error()
	}

	v.Subscriptions.Accounts = []setupModels{}
	ended := map[string]bool{}
	all, _ := s.rt.Subscriptions()
	for _, a := range all {
		ended[a.ID] = a.Ended
	}
	for _, p := range choices.Providers {
		if p.Speech != nil && len(p.Models) == 0 {
			continue // it is for the voice
		}
		for _, a := range p.Accounts {
			v.Subscriptions.Accounts = append(v.Subscriptions.Accounts, setupModels{
				brought{a.OfInstallation()}, a.ID, p.Name, a.Label, ended[a.ID]})
		}
	}
	v.Subscriptions.Done = len(can.Programs) > 0

	accounts, err := s.rt.GitAccountsOf(who)
	if err != nil {
		return v, err
	}
	apps, err := runtime.GitApps(s.rt.StateDir(), who)
	if err != nil {
		return v, err
	}
	v.Git.Accounts, v.Git.Servers, v.Git.Services = []setupGit{}, []setupGit{}, setupServices()
	builtin := reachesEmbeddedGiteaFn(s.rt)
	if builtin {
		v.Git.Accounts = append(v.Git.Accounts, setupGit{brought: brought{true}, ID: string(runtime.GitProviderEmbedded), Kind: string(runtime.GitProviderEmbedded),
			Name: "The built-in Git server", Trouble: runtime.BuiltInGitTrouble(s.rt.StateDir(), s.rt.BuiltInGit())})
	}
	for _, p := range accounts {
		if p.Connected() && p.Kind != runtime.GitProviderEmbedded {
			one := setupGit{brought{p.OfInstallation()}, p.ID, string(p.Kind), p.Name(), p.Login, p.RepoURL, p.SignedIn(), p.SignIn.Ended, "", p.Short != nil, "", p.WhyRests()}
			if i := slices.IndexFunc(apps, func(a runtime.AppSeen) bool { return a.ID == p.ID }); i >= 0 {
				one.New = apps[i].Create
			}
			v.Git.Accounts = append(v.Git.Accounts, one)
		}
	}
	for _, g := range register.Current().Git {
		if g.KeyFile == "" {
			v.Git.Servers = append(v.Git.Servers, setupGit{brought{true}, g.ID, g.Server, cmp.Or(g.Name, g.Address), "", g.Address, s.canSignIn(g), false, "", false, "", ""})
		}
	}
	v.Git.Done, v.Git.Default = len(v.Git.Accounts) > 0, s.rt.DefaultGitAccount(builtin, who)

	v.Places.All = []setupPlace{}
	for _, p := range choices.Places {
		v.Places.All = append(v.Places.All, setupPlace{
			brought{p.Brought}, p.ID, p.Name, p.About, p.Trust, p.PerHour, p.Ready, p.Account == "" || len(p.Accounts) > 0, p.Ready && chosen.MayRunIn(p.Place)})
	}
	v.Places.Done, v.Places.SignIns, v.Places.Moves = len(can.Places) > 0, s.rt.SignInsThere(who), s.rt.MovesNow()

	for half, now := range map[string]*runtime.VoiceNow{speech.Listens: &v.Voice.Listen, speech.Speaks: &v.Voice.Speak} {
		voice, _, done := s.rt.Speech(half)
		done()
		*now = voice
	}
	for step, done := range map[string]bool{"subscriptions": v.Subscriptions.Done, "git": v.Git.Done, "places": v.Places.Done} {
		if !done {
			v.Missing = append(v.Missing, step)
		}
	}
	slices.SortFunc(v.Missing, func(a, b string) int {
		return strings.Index("subscriptions git places", a) - strings.Index("subscriptions git places", b)
	})
	v.Done = len(v.Missing) == 0
	return v, nil
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	v, err := s.setupNow(s.who(r.Context()))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	writeJSON(w, http.StatusOK, v)
}

func (s *Server) changeSetup(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Places     *[]string `json:"places"`
		GitAccount *string   `json:"git_account"`
		Finished   *bool     `json:"finished"`
		Moves      *bool     `json:"moves"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	err := s.rt.ChangeSetup(req.Places, req.GitAccount, req.Finished)
	if err == nil && req.Moves != nil {
		err = s.rt.MoveByThemselves(*req.Moves)
	}
	if refusal := runtime.SetupRefusal(""); errors.As(err, &refusal) {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"error": refusal.Error()})
		return
	} else if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	if req.Finished != nil && *req.Finished && s.rt.DefaultGitAccount(reachesEmbeddedGiteaFn(s.rt), s.who(r.Context())) == string(runtime.GitProviderEmbedded) {
		s.rt.StartBuiltInGit(true) // the lead asks for a project there in a moment
	}
	s.setup(w, r)
}

func (s *Server) repositories(w http.ResponseWriter, r *http.Request) {
	list, err := s.rt.Projects()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
		return
	}
	if !reachesEmbeddedGiteaFn(s.rt) {
		list = slices.DeleteFunc(list, func(p runtime.Project) bool { return p.Account == string(runtime.GitProviderEmbedded) })
	}
	list = slices.DeleteFunc(list, func(p runtime.Project) bool { return !s.seesRepository(r.Context(), p.Address) })
	writeJSON(w, http.StatusOK, map[string]any{"projects": list})
}

// isRepoName is what all Git servers take as the name of a repository.
var isRepoName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

// newRepository makes a repository on an account of the person. The one on the built-in Git
// server is made when the work begins (resolveEmbeddedCwd).
func (s *Server) newRepository(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Account, Name string
		Private       bool
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
		return
	}
	refuse := func(status int, words string) { writeJSON(w, status, map[string]any{"error": words}) }
	if !isRepoName.MatchString(req.Name) || strings.HasSuffix(req.Name, ".git") {
		refuse(http.StatusBadRequest, "The name of a project has letters, digits and hyphens, and no spaces.")
		return
	}
	repo, status, err := s.makeRepository(r.Context(), req.Account, req.Name, req.Private)
	if err != nil {
		refuse(status, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"account": req.Account, "repo": repo})
}

// makeRepository makes a repository on one of the accounts. An error is a sentence for the person.
func (s *Server) makeRepository(ctx context.Context, account, name string, private bool) (*discovery.Repo, int, error) {
	accounts, err := s.rt.GitAccountsOf(s.who(ctx))
	if err != nil {
		return nil, http.StatusInternalServerError, errors.New(plain(err))
	}
	i := slices.IndexFunc(accounts, func(p *runtime.GitProvider) bool { return p.ID == account && p.Connected() })
	if i < 0 {
		return nil, http.StatusUnprocessableEntity, errors.New("This Git account is not connected any more. Connect it again.")
	}
	p := accounts[i]
	if p.Short != nil { // it may make none: see docs/adr/0053
		return nil, http.StatusUnprocessableEntity, errors.New("A new project at " + p.Name() + " is made there: " + discovery.Home(p.Kind, p.RepoURL) + "/new?name=" + url.QueryEscape(name) +
			". Then Agenity is let in there, under Connectors, and the project is chosen in the list.")
	}
	if err := p.Fresh(s.rt.StateDir()); err != nil {
		return nil, http.StatusUnprocessableEntity, err
	}
	repo, err := discovery.Create(ctx, p.Kind, p.RepoURL, p.APIToken(), name, private)
	var refused *discovery.HTTPError
	switch {
	case err == nil:
		s.discovery.Forget(p.ID)
		s.newProject(ctx, repo.CloneURL)
		return &repo, http.StatusCreated, nil
	case errors.Is(err, discovery.ErrNameTaken):
		return nil, http.StatusConflict, errors.New(p.Name() + " has a project " + name + " already. Choose it in the list, or take another name.")
	case errors.As(err, &refused) && (refused.Status == http.StatusForbidden || refused.Status == http.StatusNotFound):
		fmt.Fprintf(os.Stderr, "runtimehttp: a new repository for %s: %v\n", p.ID, err)
		return nil, http.StatusUnprocessableEntity, errors.New(gitHostName(p.Kind) + " does not let the token of this account make a repository. Connect the account again with one that may, or make the repository there and choose it here.")
	}
	status, words := gitHostWords(p.Kind, p.RepoURL, err)
	return nil, status, errors.New(words)
}

// newProject is for a repository that was made just now.
func (s *Server) newProject(ctx context.Context, address string) {
	if s.NewProject != nil {
		s.NewProject(ctx, address)
	}
}

// mostModels is how many models of an address of one's own a lead can choose from. A longer
// list is one of the whole market: then only the one that the person chose is there.
const mostModels = 20

// addModels connects the models at an address of the person's own, such as a server in their
// company, over the interface that nearly all of them have.
func (s *Server) addModels(w http.ResponseWriter, r *http.Request) {
	var req struct{ Name, Address, Key, Model string }
	refuse := func(status int, words string) { writeJSON(w, status, map[string]any{"error": words}) }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		refuse(http.StatusBadRequest, err.Error())
		return
	}
	if s.Vault == nil {
		refuse(http.StatusServiceUnavailable, "Agenity has no place for keys here, so nothing was stored.")
		return
	}
	address := strings.TrimRight(strings.TrimSpace(req.Address), "/")
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.Host == "" || u.User != nil || u.RawQuery != "" {
		refuse(http.StatusBadRequest, "This is not the address of a model server. It begins with https:// or http://, for example https://models.example.com/v1.")
		return
	}
	key := strings.TrimSpace(req.Key)
	models, err := modelsAt(r.Context(), address, key)
	var refused *discovery.HTTPError
	if !strings.HasSuffix(u.Path, "/v1") && (errors.Is(err, discovery.ErrNoAnswer) || errors.As(err, &refused) && refused.Status == http.StatusNotFound) {
		more, err2 := modelsAt(r.Context(), address+"/v1", key)
		// A list, or a refused key: that is where the models are.
		if err2 == nil || errors.As(err2, &refused) && (refused.Status == http.StatusUnauthorized || refused.Status == http.StatusForbidden) {
			address, models, err = address+"/v1", more, err2
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtimehttp: the models at %s: %v\n", address, err)
		refuse(http.StatusUnprocessableEntity, modelWords(u.Host, err))
		return
	}
	chosen := cmp.Or(strings.TrimSpace(req.Model), models[0])
	if req.Model == "" && len(models) > 1 {
		writeJSON(w, http.StatusOK, map[string]any{"models": models}) // the person says which one leads
		return
	}
	if len(models) > mostModels || !slices.Contains(models, chosen) {
		models = []string{chosen}
	}

	name := cmp.Or(strings.TrimSpace(req.Name), u.Host)
	p := register.Provider{ID: s.ownModelsID(name, address), Name: name, Offers: map[string]string{register.OpenAIChat: address}}
	p.Account = p.ID
	for _, m := range models {
		p.Models = append(p.Models, register.Model{ID: m, Leads: m == chosen})
	}
	old := ""
	if have := s.Vault.ListByProvider(p.Account); len(have) > 0 {
		old = have[0].ID
	}
	if old != "" && !s.mayChange(r.Context(), old) {
		notTheirs(w)
		return
	}
	if err := s.rt.AddModels(p); err != nil {
		refuse(http.StatusInternalServerError, plain(err))
		return
	}
	if _, err := s.storesFor(r.Context(), old, p.Account, name, "", cmp.Or(key, "none"), []string{connectors.OriginOf(address)}); err != nil { // a server without a key takes any
		_, _ = s.rt.RemoveModels(p.ID)
		refuse(http.StatusInternalServerError, plain(err))
		return
	}
	s.record(r.Context(), runtime.Event{Kind: "models_added", Body: fmt.Sprintf("connected the models of %s", name)})
	writeJSON(w, http.StatusCreated, map[string]any{"id": p.ID, "model": chosen})
}

// ownModelsID is a free name for the entry of an address, or the one that it has.
func (s *Server) ownModelsID(name, address string) string {
	slug := strings.Trim(strings.ToLower(runtime.SanitizeID(name)), "-_")
	slug = strings.ReplaceAll(slug, "_", "-")
	first := runtime.OwnModels + cmp.Or(slug[:min(len(slug), 28)], "models")
	id := first
	for n := 2; ; n++ {
		p, there := register.Current().Provider(id)
		if !there || p.Offers[register.OpenAIChat] == address {
			return id
		}
		id = fmt.Sprintf("%s-%d", first, n)
	}
}

// modelsAt asks a server for its models.
func modelsAt(ctx context.Context, address, key string) ([]string, error) {
	var list struct{ Data []struct{ ID string } }
	if err := discovery.Ask(ctx, "", http.MethodGet, address+"/models", key, nil, &list); err != nil {
		return nil, err
	}
	var models []string
	for _, m := range list.Data {
		if m.ID != "" && !strings.ContainsAny(m.ID, " \t\n") {
			models = append(models, m.ID)
		}
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("%w: it names no model", discovery.ErrNoAnswer)
	}
	return models, nil
}

func modelWords(host string, err error) string {
	var refused *discovery.HTTPError
	switch {
	case errors.As(err, &refused) && (refused.Status == http.StatusUnauthorized || refused.Status == http.StatusForbidden):
		return host + " does not accept this key. Check it, or leave it empty if the server needs none."
	case errors.As(err, &refused) && refused.Status >= 500:
		return host + " has a problem at the moment. Try again in a few minutes."
	case errors.As(err, &refused), errors.Is(err, discovery.ErrNoAnswer):
		return "There is no list of models at this address. At most servers it ends with /v1, for example https://models.example.com/v1."
	case errors.Is(err, discovery.ErrOtherServer):
		return "This address leads on to another server. Enter the address of that one."
	}
	return "This address does not answer. Check it and try again."
}

// removeModels takes a source out that addModels put there, with its key.
func (s *Server) removeModels(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var keys []vault.CredMeta
	if s.Vault != nil {
		keys = s.Vault.ListByProvider(id)
	}
	if slices.ContainsFunc(keys, func(c vault.CredMeta) bool { return !s.mayRemove(r.Context(), c.ID) }) {
		notTheirs(w)
		return
	}
	there, err := s.rt.RemoveModels(id)
	if err == nil && there {
		for _, c := range keys {
			if err = cmp.Or(err, s.Vault.Delete(c.ID)); err == nil {
				s.isGone(c.ID)
			}
		}
	}
	switch {
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": plain(err)})
	case !there:
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "These models are not connected any more."})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}
