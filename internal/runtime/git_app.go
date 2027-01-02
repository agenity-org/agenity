package runtime

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/forge/gitapp"
	"github.com/agenity-org/agenity/internal/trouble"
)

// The Apps of this Agenity (docs/adr/0053). Each belongs to one account of a Git service and is a Git
// account here, one that gives a login for one repository, for an hour at most (git_short.go). Its
// private key is in a file of its own and goes nowhere but into signatures; the logins are in the
// memory of the daemon alone.

// gitApp is one of them, as it is stored.
type gitApp struct {
	Kind         GitProviderKind `json:"kind,omitempty"` // "" from before there was more than one service with Apps
	Server       string          `json:"server"`
	Number       int64           `json:"number"`
	Slug         string          `json:"slug"`
	Page         string          `json:"page"`
	Owner        string          `json:"owner"`
	OwnerNumber  int64           `json:"owner_number"`
	Organization bool            `json:"organization,omitzero"`
	KeyCipher    string          `json:"key_cipher"`
	key          string
	Person       string `json:"person,omitempty"` // who has connected it, as GitProvider.Person

	Made time.Time `json:"made"`
	// Workflows says that the person lets agents change what the service runs by itself.
	Workflows bool `json:"workflows,omitzero"`
	// Name and Email are as whom the person commits who connected it, where it is an App of their own account, and
	// Commits as whom others do who had a token here (commitsFor).
	Name    string                `json:"name,omitempty"`
	Email   string                `json:"email,omitempty"`
	Commits map[string]commitName `json:"commits,omitempty"`

	// What the service said when Agenity last looked.
	Looked time.Time             `json:"looked,omitzero"`
	Rights gitapp.Rights         `json:"rights,omitempty"`
	Places []gitapp.Installation `json:"places,omitempty"`

	// Meant are the numbers of the repositories that a person works on, by their address: a name can
	// go to another repository, a number does not.
	Meant map[string]int64 `json:"meant,omitempty"`
	// Took are the addresses of the repositories that went over to it though no project here has them: agents work on
	// them on other computers alone. With a project the list of projects says it.
	Took map[string]bool `json:"took,omitempty"`
}

func (a *gitApp) id() string { return appID(a.Server, a.Slug) }

func appID(server, slug string) string { return "app:" + server + "#" + slug }

func isApp(id string) bool { return strings.HasPrefix(id, "app:") }

func (a *gitApp) host() string { _, host, _ := strings.Cut(a.Server, "://"); return host }

func (a *gitApp) kind() GitProviderKind { return cmp.Or(a.Kind, gitapp.Usual()) }

// its is what the service of the App does.
func (a *gitApp) its() gitapp.Service { return gitapp.Of(a.kind()) }

func (a *gitApp) app() gitapp.App {
	return gitapp.App{Kind: a.kind(), Server: a.Server, ID: a.Number, Slug: a.Slug, Page: a.Page, Owner: a.Owner, OwnerID: a.OwnerNumber, Organization: a.Organization, Key: a.key}
}

// account is the App as a Git account.
func (a *gitApp) account(stateDir string) *GitProvider {
	return &GitProvider{
		ID: a.id(), Kind: a.kind(), RepoURL: a.Server, User: a.its().User(), Login: a.Slug + "[bot]", DisplayName: a.Owner + " at " + a.host(),
		CommitName: cmp.Or(a.Name, nobody.name), CommitEmail: cmp.Or(a.Email, nobody.email), RegisteredAt: a.Made, Person: a.Person, Short: appLogins{stateDir, a},
	}
}

// find is the repository that is meant with an address, and where the App is installed for it.
func (a *gitApp) find(address string) (repo gitapp.Repository, at gitapp.Installation, other, found bool) {
	if GitServer(address) != GitServer(a.Server) {
		return repo, at, false, false
	}
	number, path := a.Meant[plainAddress(address)], pathOfRepository(address)
	for _, in := range a.Places {
		for _, r := range in.Repositories {
			named := strings.EqualFold(r.Path, path)
			if number == 0 && named || number != 0 && r.ID == number {
				return r, in, false, true
			}
			other = other || named
		}
	}
	return repo, at, other, false
}

// gitAppsMu guards a change of the list, from its reading to its writing.
var gitAppsMu sync.Mutex

func gitAppsPath(stateDir string) string { return filepath.Join(stateDir, "git-apps.json") }

func readGitApps(stateDir string) (all []*gitApp, err error) {
	b, err := os.ReadFile(gitAppsPath(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, &all); err != nil {
		return nil, err
	}
	all = slices.DeleteFunc(all, func(a *gitApp) bool { return a == nil })
	if len(all) == 0 {
		return nil, nil
	}
	seal, err := deriveProviderKeyStable(stateDir)
	if err != nil {
		return nil, err
	}
	for _, a := range all {
		if a.key, err = aesDecrypt(seal, a.KeyCipher); err != nil { // then the service is asked with none, and the person hears it
			fmt.Fprintf(os.Stderr, "runtime: the key of the App %s cannot be read: %v\n", a.Slug, err)
		}
	}
	return all, nil
}

// changeGitApps writes the list again when change says so.
func changeGitApps(stateDir string, change func(all []*gitApp) ([]*gitApp, bool)) error {
	gitAppsMu.Lock()
	defer gitAppsMu.Unlock()
	all, err := readGitApps(stateDir)
	if err != nil {
		return err
	}
	all, changed := change(all)
	if !changed {
		return nil
	}
	if all == nil {
		all = []*gitApp{}
	}
	return writeWhole(gitAppsPath(stateDir), all)
}

func oneGitApp(stateDir, id string) (*gitApp, error) {
	all, err := readGitApps(stateDir)
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(all, func(a *gitApp) bool { return a.id() == id })
	if i < 0 {
		return nil, errNoGitApp()
	}
	return all[i], nil
}

// kindOfApp is the service of an App, also of one that is gone.
func kindOfApp(stateDir, id string) GitProviderKind {
	if a, err := oneGitApp(stateDir, id); err == nil {
		return a.kind()
	}
	return gitapp.Usual()
}

// errNoGitApp is what is said about an App that is gone, and to whoever asks for one of somebody else.
func errNoGitApp() error {
	return &GitRefusal{At: gitapp.Usual(), Words: "This account is not connected any more. The person connects it again, under Connectors."}
}

// changeGitApp changes one of them.
func changeGitApp(stateDir, id string, change func(a *gitApp) bool) error {
	return changeGitApps(stateDir, func(all []*gitApp) ([]*gitApp, bool) {
		i := slices.IndexFunc(all, func(a *gitApp) bool { return a.id() == id })
		return all, i >= 0 && change(all[i])
	})
}

// withGitApps adds the Apps to the stored accounts.
func withGitApps(stateDir string, stored []*GitProvider) ([]*GitProvider, error) {
	apps, err := readGitApps(stateDir)
	if err != nil {
		return nil, fmt.Errorf("the Apps: %w", err)
	}
	for _, a := range apps {
		stored = append(stored, a.account(stateDir))
	}
	return stored, nil
}

// ConnectGitApp changes the code that the service sent with the browser into the App of a person, and keeps it. An
// error with gitapp.WhyNot "silent" has not used the code up. still is asked before it is kept, and can refuse it.
func ConnectGitApp(ctx context.Context, stateDir, person string, kind GitProviderKind, server, code string, still func() error) (id string, err error) {
	// The list is written once before: the service gives the key once, and a full disk must not cost it.
	if err := changeGitApps(stateDir, func(all []*gitApp) ([]*gitApp, bool) { return all, true }); err != nil {
		return "", fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	made, err := gitapp.Of(kind).Make(ctx, server, code)
	if err != nil {
		return "", err
	}
	seal, err := deriveProviderKeyStable(stateDir)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	a := &gitApp{Kind: kind, Server: made.Server, Number: made.ID, Slug: made.Slug, Page: made.Page, Owner: made.Owner, OwnerNumber: made.OwnerID, Organization: made.Organization, Person: person, Made: time.Now().UTC()}
	if a.KeyCipher, err = aesEncrypt(seal, made.Key); err != nil {
		return "", fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	if !a.Organization { // with the address that the service gives to people who publish none
		a.Name, a.Email = a.Owner, a.its().Commits(made)
	}
	if a.Meant, err = numbersOf(stateDir, a.Server); err != nil {
		return "", fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	if still != nil {
		if err := still(); err != nil {
			return "", err
		}
	}
	if err := changeGitApps(stateDir, func(all []*gitApp) ([]*gitApp, bool) { return append(all, a), true }); err != nil {
		return "", fmt.Errorf("%w: %w", ErrNotSaved, err)
	}
	return a.id(), followsGitApp(ctx, stateDir, a)
}

// followsGitApp takes out the Apps of the same owner and the same person that the service does not know any more: the new one
// is there instead of them, and the projects go to it when it is looked at.
func followsGitApp(ctx context.Context, stateDir string, a *gitApp) error {
	all, err := readGitApps(stateDir)
	if err != nil {
		return err
	}
	for _, was := range all {
		if was.id() == a.id() || was.Server != a.Server || was.OwnerNumber != a.OwnerNumber || was.Person != a.Person || gitapp.WhyNot(lookAtGitApp(ctx, stateDir, was.id(), true)) != gitapp.Gone {
			continue
		}
		if err := changeGitApp(stateDir, a.id(), func(a *gitApp) bool { a.follows(was); return true }); err != nil {
			return err
		}
		if err := removeGitApp(stateDir, was.id()); err != nil {
			return err
		}
	}
	return nil
}

// What the daemon knows of the Apps and never writes down.
type appKnows struct {
	logins  map[string]gitapp.Login // by whom, for which repository and which rights
	good    map[string]time.Time    // when the service last took each of them
	trouble *gitapp.Trouble         // that of the whole App, nil when it answers
	looked  time.Time               // when it was last tried
}

var (
	appsMu   sync.Mutex
	apps     = map[string]*appKnows{} // by the state folder and the id
	appAsks  singleflight.Group
	appLooks singleflight.Group
)

func knownOf(stateDir, id string) *appKnows { // with appsMu
	k := apps[stateDir+"\n"+id]
	if k == nil {
		k = &appKnows{logins: map[string]gitapp.Login{}, good: map[string]time.Time{}}
		apps[stateDir+"\n"+id] = k
	}
	return k
}

const (
	appRenews   = 10 * time.Minute // before the end of a login
	appAnswers  = 30 * time.Second // the service has for all that one question needs
	appLooksNow = time.Minute      // so often at most, when nobody asked for it
	appSureFor  = 10 * time.Second // so long a login counts as good that the service took
)

// heard keeps the trouble of the App as a whole, or that there is none.
func heard(stateDir, id string, err error) {
	var t *gitapp.Trouble
	appsMu.Lock()
	defer appsMu.Unlock()
	k := knownOf(stateDir, id)
	switch {
	case !errors.As(err, &t):
		k.trouble = nil
	case t.Why == gitapp.Gone || t.Why == gitapp.Limit || t.Why == gitapp.Silent || t.Why == gitapp.Clock || t.Why == gitapp.Strange:
		if k.trouble = t; t.Why == gitapp.Gone {
			clear(k.logins) // they opened nothing any more
		}
	}
}

// LookAtGitApps asks the service about all Apps of a person, and moves the projects that one of
// them reaches now. One that was looked at a moment ago is left out, unless the person wants it.
func LookAtGitApps(ctx context.Context, stateDir, person string, wanted bool) error {
	return looksAt(ctx, stateDir, func(a *gitApp) bool { return a.Person == person }, wanted)
}

func looksAt(ctx context.Context, stateDir string, which func(*gitApp) bool, wanted bool) error {
	all, err := readGitApps(stateDir)
	if err != nil {
		return err
	}
	var each sync.WaitGroup
	for _, a := range all {
		if which(a) {
			each.Go(func() {
				if err := lookAtGitApp(ctx, stateDir, a.id(), wanted); err != nil {
					fmt.Fprintf(os.Stderr, "runtime: the App %s: %v\n", a.Slug, err)
				}
			})
		}
	}
	each.Wait()
	_, _, err = MovesToShort(stateDir)
	return err
}

var errLookedJustNow = errors.New("the service was asked a moment ago")

func lookAtGitApp(ctx context.Context, stateDir, id string, wanted bool) error {
	_, err, _ := appLooks.Do(stateDir+"\n"+id, func() (any, error) {
		appsMu.Lock()
		k := knownOf(stateDir, id)
		due := wanted || time.Since(k.looked) >= appLooksNow
		if due {
			k.looked = time.Now()
		}
		appsMu.Unlock()
		if !due {
			return nil, errLookedJustNow
		}
		a, err := oneGitApp(stateDir, id)
		if err != nil {
			return nil, err
		}
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*appAnswers)
		defer cancel()
		seen, err := a.its().Look(ctx, a.app())
		heard(stateDir, id, err)
		if err != nil {
			return nil, err
		}
		return nil, changeGitApp(stateDir, id, func(a *gitApp) bool {
			for i, now := range seen.Installations {
				if now.Suspended { // The service does not name them then
					for _, was := range a.Places {
						if was.ID == now.ID {
							seen.Installations[i].Repositories = was.Repositories
						}
					}
				}
			}
			a.Looked, a.Rights, a.Places = time.Now().UTC(), seen.Rights, seen.Installations
			return true
		})
	})
	if errors.Is(err, errLookedJustNow) {
		return nil
	}
	return err
}

// appLogins gives the logins of an App.
type appLogins struct {
	stateDir string
	app      *gitApp // as it was when the list was read
}

func (l appLogins) Reaches(address string) bool {
	_, in, _, found := l.app.find(address)
	return found && !in.Suspended
}

// Enough: what they need is what Agenity gives an agent, see gitapp.Agents.
func (l appLogins) Enough(address string) bool {
	_, in, _, found := l.app.find(address)
	return found && !in.Suspended && len(in.Rights.Lacks(l.app.its().Agents(l.app.Workflows))) == 0
}

func (l appLogins) Took(address string) bool { return l.app.Took[plainAddress(address)] }

func (l appLogins) Take(address string) {
	if err := changeGitApp(l.stateDir, l.app.id(), func(a *gitApp) bool {
		if a.Took == nil {
			a.Took = map[string]bool{}
		}
		a.Took[plainAddress(address)] = true
		return true
	}); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: that %s works with an App now could not be kept: %v\n", WithoutUser(address), err)
	}
}

func (l appLogins) Opened(address string) {
	if err := changeGitApp(l.stateDir, l.app.id(), func(a *gitApp) bool {
		was := a.Meant[plainAddress(address)]
		delete(a.Meant, plainAddress(address))
		now, _, _, found := a.find(address)
		if found {
			a.means(address, now.ID)
		}
		return found && now.ID != was
	}); err != nil {
		fmt.Fprintf(os.Stderr, "runtime: which repository of the service a person opened could not be kept: %v\n", err)
	}
}

func (a *gitApp) means(address string, number int64) {
	if a.Meant == nil {
		a.Meant = map[string]int64{}
	}
	a.Meant[plainAddress(address)] = number
}

func (l appLogins) LoginAt(address string, work Work) (user, password string, err error) {
	id := l.app.id()
	a, err := oneGitApp(l.stateDir, id)
	if err != nil {
		return "", "", err
	}
	if err := a.account(l.stateDir).resting(); err != nil { // also before it gives one that it has
		return "", "", err
	}
	login, err := a.login(l.stateDir, address, work)
	switch gitapp.WhyNot(err) { // what the list says may be old
	case gitapp.NotReached, gitapp.Waits, gitapp.Away, gitapp.Suspended:
		before := a.Looked
		if no := lookAtGitApp(context.Background(), l.stateDir, id, false); gitapp.WhyNot(no) != "" {
			err = no
		} else if now, no := oneGitApp(l.stateDir, id); no == nil && now.Looked.After(before) {
			login, err = now.login(l.stateDir, address, work)
		}
		appsMu.Lock()
		if t := knownOf(l.stateDir, id).trouble; err != nil && t != nil && t.Why == gitapp.Gone { // that is why it is nowhere
			err = t
		}
		appsMu.Unlock()
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: no login at %s: %v\n", WithoutUser(address), err)
		return "", "", a.refusal(address, err)
	}
	return a.its().User(), login.Token, nil
}

// login is one that lasts for a while: one that is there, or a new one.
func (a *gitApp) login(stateDir, address string, work Work) (gitapp.Login, error) {
	no := func(why gitapp.Why, words string) (gitapp.Login, error) {
		return gitapp.Login{}, &gitapp.Trouble{Why: why, Err: errors.New(words)}
	}
	repo, in, _, found := a.find(address)
	switch {
	case len(a.Places) == 0:
		return no(gitapp.Away, "the App is not installed")
	case !found && !slices.ContainsFunc(a.Places, func(in gitapp.Installation) bool { return !in.Suspended }), found && in.Suspended:
		return no(gitapp.Suspended, "the installation is suspended")
	case !found:
		return no(gitapp.NotReached, "the App does not see the repository")
	}
	// An App can have fewer rights than a new Agenity asks for, until the person agrees. The work goes on with those.
	want := a.its().Agenitys()
	if work == ByAgent {
		want = a.its().Agents(a.Workflows)
	}
	rights := want.Within(in.Rights)
	if rights["contents"] == "" {
		return no(gitapp.Waits, "the App may not read the code")
	}
	name, err := json.Marshal([]any{in.ID, repo.ID, rights})
	if err != nil {
		return gitapp.Login{}, err
	}
	id := a.id()
	had := func(longer time.Duration) (gitapp.Login, bool) {
		appsMu.Lock()
		defer appsMu.Unlock()
		l, has := knownOf(stateDir, id).logins[string(name)]
		return l, has && time.Until(l.Ends) > longer
	}
	// An agent can end its login at the service, and the others in the project have the same one.
	ended := func(l gitapp.Login) bool {
		appsMu.Lock()
		sure := time.Since(knownOf(stateDir, id).good[string(name)]) < appSureFor
		appsMu.Unlock()
		if sure {
			return false
		}
		over := a.its().Ended(context.Background(), a.app(), l.Token)
		appsMu.Lock()
		defer appsMu.Unlock()
		k := knownOf(stateDir, id)
		if !over {
			k.good[string(name)] = time.Now()
		} else if k.logins[string(name)].Token == l.Token {
			delete(k.logins, string(name))
		}
		return over
	}
	got, err, _ := appAsks.Do(stateDir+"\n"+id+"\n"+string(name), func() (any, error) {
		if l, has := had(appRenews); has && !ended(l) {
			return l, nil
		}
		ctx, cancel := context.WithTimeout(context.Background(), appAnswers)
		defer cancel()
		l, err := a.its().Login(ctx, a.app(), in.ID, repo.ID, rights)
		heard(stateDir, id, err)
		if err != nil {
			return l, err
		}
		appsMu.Lock()
		k := knownOf(stateDir, id)
		for name, old := range k.logins {
			if time.Until(old.Ends) <= 0 {
				delete(k.logins, name)
				delete(k.good, name)
			}
		}
		k.logins[string(name)], k.good[string(name)] = l, time.Now()
		appsMu.Unlock()
		if a.Meant[plainAddress(address)] != repo.ID {
			if err := changeGitApp(stateDir, id, func(a *gitApp) bool { a.means(address, repo.ID); return true }); err != nil {
				fmt.Fprintf(os.Stderr, "runtime: the number of %s could not be kept: %v\n", WithoutUser(address), err)
			}
		}
		return l, nil
	})
	if err != nil {
		if l, has := had(0); has && slices.Contains([]gitapp.Why{gitapp.Silent, gitapp.Limit, gitapp.Clock}, gitapp.WhyNot(err)) {
			return l, nil // it goes on until its end
		}
		return gitapp.Login{}, err
	}
	return got.(gitapp.Login), nil
}

// endLogins makes those that are out worthless, all or those that are not wanted any more.
func endLogins(stateDir string, a *gitApp, which func(name string) bool) {
	appsMu.Lock()
	var out []string
	k := knownOf(stateDir, a.id())
	for name, l := range k.logins {
		if which(name) {
			out = append(out, l.Token)
			delete(k.logins, name)
		}
	}
	appsMu.Unlock()
	go func() {
		for _, token := range out {
			a.its().End(context.Background(), a.app(), token)
		}
	}()
}

// refusal says it in words for whoever asked: a person, or an agent that tells the person.
func (a *gitApp) refusal(address string, err error) error {
	var is *GitRefusal
	if errors.As(err, &is) {
		return is
	}
	var t *gitapp.Trouble
	if !errors.As(err, &t) {
		return &GitRefusal{At: a.kind(), Words: "Agenity could not get a login at " + a.host() + ". " + trouble.InTheLog}
	}
	where, its := " The person finds it under Connectors.", pathOfRepository(address)
	words := map[gitapp.Why]string{
		gitapp.Gone:       forge.Name(a.kind()) + " does not know Agenity's App of " + a.Owner + " any more. The person connects " + a.Owner + " again, under Connectors.",
		gitapp.Away:       "Agenity's App is not installed for " + a.Owner + " at " + a.host() + ", so there is no login for " + its + "." + where,
		gitapp.Suspended:  "Agenity's App is suspended for " + a.Owner + " at " + a.host() + ", so there is no login for " + its + "." + where,
		gitapp.NotReached: "Agenity does not reach " + its + " at " + a.host() + ". The person adds it under Connectors.",
		gitapp.Waits:      a.host() + " waits until the person agrees to what Agenity may do for " + a.Owner + "." + where,
		gitapp.Silent:     a.host() + " does not answer, so there is no new login for " + its + ". Try again in a few minutes.",
		gitapp.Clock:      "The clock of the computer that Agenity runs on is wrong, so it cannot speak with " + a.host() + ". Whoever runs it puts the clock right.",
		gitapp.Strange:    a.host() + " gave an answer that Agenity does not understand, so there is no login for " + its + ". " + trouble.InTheLog,
	}[t.Why]
	if t.Why == gitapp.Limit {
		words = fmt.Sprintf("%s answers no more questions of Agenity until %s UTC. What runs goes on; for %s there is a new login after that.", a.host(), t.Until.UTC().Format("15:04"), its)
	}
	if _, _, other, _ := a.find(address); t.Why == gitapp.NotReached && other {
		words = "Another repository at " + a.host() + " is called " + its + " now, so there is no login for it here. The person opens the project once more, if that one is meant."
	}
	return &GitRefusal{At: a.kind(), Words: words, Private: t.Why == gitapp.NotReached || t.Why == gitapp.Away}
}

// AppTrouble is something at the service that a person should know, for the page.
type AppTrouble struct {
	Kind  string    `json:"kind"` // of gitapp.Why; "asks" when the App itself has fewer rights
	Until time.Time `json:"until,omitzero"`
	Lacks []string  `json:"lacks,omitempty"` // rights, by their names at the service
	Page  string    `json:"page,omitempty"`  // that helps
}

// AppRepository is one that an App reaches, or did.
type AppRepository struct {
	Path    string `json:"path"`
	Page    string `json:"page"`
	Private bool   `json:"private,omitzero"`
	Rules   string `json:"rules,omitempty"`  // where a person makes a rule for its branches
	Project bool   `json:"project,omitzero"` // agents work on it
	Away    bool   `json:"away,omitzero"`    // it is a project here, and the App does not see it any more
}

// AppSeen is an App for the page. Nothing of it is a secret.
type AppSeen struct {
	ID           string          `json:"id"`
	Kind         GitProviderKind `json:"kind"`
	Service      string          `json:"service"` // as a person calls it
	Name         string          `json:"name"`    // as the author of what it writes
	Owner        string          `json:"owner"`
	Server       string          `json:"server"`
	Organization bool            `json:"organization,omitzero"`
	All          bool            `json:"all,omitzero"` // also the repositories to come
	Repositories []AppRepository `json:"repositories"`
	Choose       string          `json:"choose"`               // where the person changes the repositories
	Settings     string          `json:"settings"`             // where the App itself is
	Create       string          `json:"create"`               // where a new repository is made
	NoRules      string          `json:"no_rules,omitempty"`   // why a private repository has none, in the words of the service
	EndTokens    string          `json:"end_tokens,omitempty"` // where the person ends a token
	Workflows    bool            `json:"workflows"`
	Looked       time.Time       `json:"looked,omitzero"`
	Trouble      []AppTrouble    `json:"trouble,omitempty"`
	ClockOff     int             `json:"clock_off,omitzero"` // seconds that the service's clock is ahead of this one
	Tokens       []AppToken      `json:"tokens,omitempty"`   // the person's own tokens at the same server
}

// AppToken is a token beside an App, which projects still work with it, and which agents have it in their
// environment until they start again (Runtime.WithToken).
type AppToken struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Projects []string `json:"projects"`
	Agents   []string `json:"agents,omitempty"`
}

// GitApps are the Apps of a person as the page shows them, from what is known here: nobody is asked.
func GitApps(stateDir, person string) ([]AppSeen, error) {
	all, err := readGitApps(stateDir)
	if err != nil {
		return nil, err
	}
	accounts, err := LoadGitProviders(stateDir)
	if err != nil {
		return nil, err
	}
	projects, err := readProjects(stateDir)
	if err != nil {
		return nil, err
	}
	seen := []AppSeen{}
	for _, a := range all {
		if a.Person != person {
			continue
		}
		app, its := a.app(), a.its()
		s := AppSeen{ID: a.id(), Name: a.Slug + "[bot]", Owner: a.Owner, Server: a.host(), Organization: a.Organization, Repositories: []AppRepository{},
			Kind: a.kind(), Service: forge.Name(a.kind()), EndTokens: its.Tokens(app), Choose: its.Install(app), Settings: its.Settings(app), Create: its.New(app), Workflows: a.Workflows, Looked: a.Looked, ClockOff: int(its.Off(app).Seconds())}
		login := a.account(stateDir).login()
		open := map[string]bool{} // addresses of projects with this account
		for _, p := range projects {
			if p.Address != "" && slices.ContainsFunc(p.Accounts, func(b boundAccount) bool { return b.is(login) }) {
				open[plainAddress(p.Address)] = true
			}
		}
		reached := map[int64]bool{}
		for address := range open {
			if repo, _, _, found := a.find(address); found {
				reached[repo.ID] = true
			} else if len(a.Places) > 0 && !slices.ContainsFunc(a.Places, func(in gitapp.Installation) bool { return in.Suspended }) {
				s.Repositories = append(s.Repositories, AppRepository{Path: pathOfRepository(address), Page: address, Project: true, Away: true})
			}
		}
		for _, in := range a.Places {
			s.All, s.Choose = in.All, in.Page
			for _, r := range in.Repositories {
				s.Repositories = append(s.Repositories, AppRepository{Path: r.Path, Page: a.Server + "/" + r.Path, Rules: its.Rules(a.Server + "/" + r.Path), Private: r.Private, Project: reached[r.ID]})
				if r.Private {
					s.NoRules = its.NoRules(app)
				}
			}
			if in.Suspended {
				s.Trouble = append(s.Trouble, AppTrouble{Kind: string(gitapp.Suspended), Page: in.Page})
			} else if lacks := in.Rights.Lacks(a.Rights); len(lacks) > 0 {
				s.Trouble = append(s.Trouble, AppTrouble{Kind: string(gitapp.Waits), Lacks: lacks, Page: in.Page})
			}
		}
		slices.SortFunc(s.Repositories, func(x, y AppRepository) int {
			rank := func(r AppRepository) int {
				if r.Away {
					return 0
				} else if r.Project {
					return 1
				}
				return 2
			}
			return cmp.Or(cmp.Compare(rank(x), rank(y)), strings.Compare(strings.ToLower(x.Path), strings.ToLower(y.Path)))
		})
		if !a.Looked.IsZero() && len(a.Places) == 0 {
			s.Trouble = append(s.Trouble, AppTrouble{Kind: string(gitapp.Away), Page: its.Install(app)})
		}
		if lacks := a.Rights.Lacks(its.Agenitys()); !a.Looked.IsZero() && len(lacks) > 0 {
			s.Trouble = append(s.Trouble, AppTrouble{Kind: "asks", Lacks: lacks, Page: its.Permissions(app)})
		}
		appsMu.Lock()
		t := knownOf(stateDir, a.id()).trouble
		appsMu.Unlock()
		if t != nil && (t.Why != gitapp.Limit || time.Now().Before(t.Until)) {
			one := AppTrouble{Kind: string(t.Why), Until: t.Until}
			if t.Why == gitapp.Gone { // nothing else counts then
				s.Trouble = nil
			}
			s.Trouble = append([]AppTrouble{one}, s.Trouble...)
		}
		for _, p := range accounts {
			if p.Short != nil || p.Token == "" || GitServer(p.RepoURL) != GitServer(a.Server) || !p.ServesFor(person) {
				continue
			}
			t := AppToken{ID: p.ID, Name: p.Name(), Projects: []string{}}
			for _, one := range projects {
				if !one.Used.IsZero() && slices.ContainsFunc(one.Accounts, func(b boundAccount) bool { return b.is(p.login()) }) {
					t.Projects = append(t.Projects, pathOfRepository(one.Address))
				}
			}
			slices.Sort(t.Projects)
			t.Projects = slices.Compact(t.Projects)
			s.Tokens = append(s.Tokens, t)
		}
		seen = append(seen, s)
	}
	return seen, nil
}

// LetAgentsChangeWorkflows is the word of the person whose App it is. Taken back, the logins that may are ended.
func LetAgentsChangeWorkflows(stateDir, person, id string, may bool) error {
	a, err := oneGitApp(stateDir, id)
	if err != nil {
		return err
	}
	if a.Person != person {
		return errNoGitApp()
	}
	if err := changeGitApp(stateDir, id, func(a *gitApp) bool { was := a.Workflows; a.Workflows = may; return was != may }); err != nil {
		return err
	}
	if !may {
		endLogins(stateDir, a, func(name string) bool { return strings.Contains(name, `"workflows"`) })
	}
	return nil
}

// AgentsMayChangeWorkflows says whether an agent of a project may push what its Git server runs by
// itself. Only an App can say no.
func AgentsMayChangeWorkflows(stateDir, address string) bool {
	accounts, its, err := accountsFor(stateDir, address)
	if err != nil || its == nil {
		return err == nil
	}
	for _, p := range accounts {
		if l, is := p.Short.(appLogins); is && its.is(p.login()) {
			return l.app.Workflows
		}
	}
	return true
}

// removeGitApp forgets an App and its key, ends its logins, and gives its projects the account back
// that they had before.
func removeGitApp(stateDir, id string) error {
	a, err := oneGitApp(stateDir, id)
	if err != nil {
		return nil // it is gone already
	}
	if err := backFromShort(stateDir, a.account(stateDir)); err != nil {
		return err
	}
	if err := changeGitApps(stateDir, func(all []*gitApp) ([]*gitApp, bool) {
		return slices.DeleteFunc(all, func(a *gitApp) bool { return a.id() == id }), true
	}); err != nil {
		return err
	}
	endLogins(stateDir, a, func(string) bool { return true })
	return nil
}

// AppRepositories are what an App reaches, for the choice of a project.
func AppRepositories(ctx context.Context, stateDir, id string) ([]gitapp.Repository, error) {
	if err := looksAt(ctx, stateDir, func(a *gitApp) bool { return a.id() == id }, false); err != nil {
		return nil, err
	}
	a, err := oneGitApp(stateDir, id)
	if err != nil {
		return nil, err
	}
	var all []gitapp.Repository
	for _, in := range a.Places {
		all = append(all, in.Repositories...)
	}
	return all, nil
}
