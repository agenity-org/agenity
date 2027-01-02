package runtime

import (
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

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/limits"
	"github.com/agenity-org/agenity/internal/register"
)

// Setup is what a person chose in the first steps. The rest of the setup is not stored:
// whether a step is done shows in what there is, so an installation that has it all, by an
// update or from its own settings, is ready without a word of a person.
type Setup struct {
	Places     []string `json:"places,omitempty"`      // where agents may run; none: nobody chose yet
	GitAccount string   `json:"git_account,omitempty"` // the account that is offered first
	Finished   bool     `json:"finished,omitempty"`
	// Together and AskFirst are of a version before these two were limits. LimitsOfBefore gives them to the rules.
	Together int  `json:"together,omitempty"`
	AskFirst bool `json:"ask_first,omitempty"`
	// About is of a version before that was a text among the rules. TextsOfBefore gives it to them.
	About string `json:"about,omitempty"`
	// NoSkillChecks: a person does not want that a new model is measured by itself, see skill_fit.go.
	NoSkillChecks bool `json:"no_skill_checks,omitempty"`
	// Itself is on what Agenity itself answers, nil while nobody has chosen. See itself_choice.go.
	Itself *Choice `json:"itself,omitempty"`
	// ItselfOf is the same for each of the others: it answers each person on what is theirs.
	ItselfOf map[string]Choice `json:"itself_of,omitempty"`
	// StarsOf are the projects that each person wants at the top of the page, see stars.go.
	StarsOf map[string][]string `json:"stars_of,omitempty"`

	apart bool // no agent runs in this installation itself, whatever was chosen, see apart.go
}

// SetupRefusal is a choice that cannot be. Its text is for a person.
type SetupRefusal string

func (e SetupRefusal) Error() string { return string(e) }

var setupMu sync.Mutex

func setupPath(stateDir string) string { return filepath.Join(stateDir, "setup.json") }

func readSetup(stateDir string) (s Setup, err error) {
	b, err := os.ReadFile(setupPath(stateDir))
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &s)
	}
	return s, err
}

// ChangeSetup stores what a person chose. What is not in a change stays: nil for the
// places and for the others.
func (r *Runtime) ChangeSetup(places *[]string, gitAccount *string, finished *bool) error {
	return r.changeSetup(func(s *Setup) error { return r.setupWith(s, places, gitAccount, finished) })
}

// LimitsOfBefore are the limits that persons have set here before there were rules for them. take gets them once: when it has them,
// they are here no more.
func (r *Runtime) LimitsOfBefore(take func(map[limits.ID]int) error) error {
	s, err := readSetup(r.stateDir)
	if err != nil || s.Together == 0 && !s.AskFirst {
		return err
	}
	set := map[limits.ID]int{}
	if s.Together > 0 {
		set[limits.Together] = s.Together
	}
	if s.AskFirst {
		set[limits.AskFirst] = 1
	}
	if err := take(set); err != nil {
		return err
	}
	return r.changeSetup(func(s *Setup) error { s.Together, s.AskFirst = 0, false; return nil })
}

// CheckSkills says whether a new model is measured by itself.
func (r *Runtime) CheckSkills(on bool) error {
	return r.changeSetup(func(s *Setup) error { s.NoSkillChecks = !on; return nil })
}

func (r *Runtime) setupWith(s *Setup, places *[]string, gitAccount *string, finished *bool) error {
	if places != nil {
		s.Places = []string{}
		for _, id := range *places {
			if id == here && r.apart() {
				return SetupRefusal(r.besideNobody("") + ".")
			}
			i := slices.IndexFunc(register.Current().Places, func(p register.Place) bool { return p.ID == id })
			if i < 0 {
				return SetupRefusal(fmt.Sprintf("There is no place %q for agents.", id))
			}
			if p := register.Current().Places[i]; !p.Ready {
				return SetupRefusal(fmt.Sprintf("No agent runs at %s yet.", p.Name))
			}
			if !slices.Contains(s.Places, id) {
				s.Places = append(s.Places, id)
			}
		}
		if len(s.Places) == 0 {
			return SetupRefusal("One place has to stay ticked, because an agent has to run somewhere. To leave this one, tick another one first.")
		}
	}
	if gitAccount != nil {
		if !slices.ContainsFunc(gitLogins(r.stateDir), func(l gitLogin) bool { return l.id == *gitAccount }) && *gitAccount != string(GitProviderEmbedded) {
			return SetupRefusal("This Git account is not connected any more.")
		}
		s.GitAccount = *gitAccount
	}
	if finished != nil {
		s.Finished = *finished
	}
	return nil
}

func (r *Runtime) changeSetup(change func(*Setup) error) error {
	setupMu.Lock()
	defer setupMu.Unlock()
	s, err := readSetup(r.stateDir)
	if err != nil {
		return err
	}
	if err := change(&s); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	path := setupPath(r.stateDir)
	if err := os.WriteFile(path+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(path+".tmp", path)
}

// Setup reads what a person chose.
func (r *Runtime) Setup() Setup {
	s, err := readSetup(r.stateDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "runtime: what was chosen in the setup cannot be read: %v\n", err)
	}
	s.apart = r.apart()
	return s
}

// MayRunIn says whether agents may run in a place. Until a person chose, they may in this
// installation, and in those that it brings and trusts as itself.
func (s Setup) MayRunIn(p register.Place) bool {
	if s.apart {
		if p.ID == here {
			return false
		}
		if slices.Equal(s.Places, []string{here}) { // who wanted them nowhere else has chosen nothing that there is
			s.Places = nil
		}
	}
	if len(s.Places) > 0 {
		return slices.Contains(s.Places, p.ID)
	}
	return p.ID == "here" || p.Brought && p.Trust == "own"
}

// OfInstallation says whether the installation brings the account.
func (p *GitProvider) OfInstallation() bool { return strings.HasPrefix(p.ID, ofInstallation("")) }

// OfInstallation says whether the installation brings the key.
func (a AccountChoice) OfInstallation() bool { return strings.HasPrefix(a.ID, ofInstallation("")) }

// withInstallation adds the Git accounts that the installation brings to those that are
// stored. The token stays in the file of the installation, which can change it at any time;
// what is stored is only who the account is.
func withInstallation(stored []*GitProvider) []*GitProvider {
	brought := map[string]bool{}
	for _, g := range register.Current().Git {
		if g.KeyFile == "" {
			continue
		}
		b, err := os.ReadFile(g.KeyFile)
		token := strings.TrimSpace(string(b))
		if token == "" {
			fmt.Fprintf(os.Stderr, "[agenity-register] %s: no token in %s (%v)\n", g.ID, g.KeyFile, err)
		}
		id := ofInstallation(g.ID)
		brought[id] = true
		p := &GitProvider{ID: id}
		if i := slices.IndexFunc(stored, func(q *GitProvider) bool { return q.ID == id }); i >= 0 && stored[i].RepoURL == g.Address {
			p = stored[i]
		} else if i >= 0 {
			stored[i] = p
		} else {
			stored = append(stored, p)
		}
		p.Kind, p.RepoURL, p.Token, p.DisplayName = GitProviderKind(g.Server), g.Address, token, g.Name
		its, _ := forge.Of(p.Kind)
		p.For = its.Mark // both are the installation's to say
		if p.RegisteredAt.IsZero() {
			p.RegisteredAt = time.Unix(0, 0).UTC() // the account of a person is newer
		}
	}
	return slices.DeleteFunc(stored, func(p *GitProvider) bool { return p.OfInstallation() && !brought[p.ID] })
}

// EmbeddedGitea is the built-in Git server as an account: its address, and the name and
// password that Agenity itself asks it with, as its administrator. The address is empty until somebody used it.
func (r *Runtime) EmbeddedGitea() (address, login string) {
	g, err := loadGiteaCredsFromState(r.stateDir)
	if err != nil || g.AdminPass == "" {
		return "", ""
	}
	return g.CloneURLBase, g.AdminUser + ":" + g.AdminPass
}

// DefaultGitAccount is the account that is offered first: the one that the person chose, else
// the one that the installation brings, else the newest of their own, else the built-in Git
// server, when builtin says that there is one: who connects an account means that one.
func (r *Runtime) DefaultGitAccount(builtin bool, person string) string {
	accounts, err := r.GitAccountsOf(person)
	if err != nil {
		return ""
	}
	accounts = slices.DeleteFunc(accounts, func(p *GitProvider) bool { return !p.Connected() || p.Kind == GitProviderEmbedded })
	chosen := r.Setup().GitAccount
	if chosen != "" && (builtin && chosen == string(GitProviderEmbedded) || slices.ContainsFunc(accounts, func(p *GitProvider) bool { return p.ID == chosen })) {
		return chosen
	}
	slices.SortStableFunc(accounts, func(a, b *GitProvider) int { return b.RegisteredAt.Compare(a.RegisteredAt) })
	if i := slices.IndexFunc(accounts, (*GitProvider).OfInstallation); i >= 0 {
		return accounts[i].ID
	}
	if len(accounts) > 0 {
		return accounts[0].ID
	}
	if builtin {
		return string(GitProviderEmbedded)
	}
	return ""
}

// ownModels is the folder for the sources of models that people add on the page.
func ownModels(stateDir string) string { return filepath.Join(stateDir, "register") }

// AddModels makes a source of models out of an address of the person's own: an entry of the
// register, as a file of the installation would be.
func (r *Runtime) AddModels(p register.Provider) error {
	if err := p.Check(); err != nil {
		return err
	}
	entry, err := p.YAML()
	if err != nil {
		return err
	}
	dir := ownModels(r.stateDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	path := filepath.Join(dir, p.ID+".yaml")
	if err := os.WriteFile(path+".tmp", entry, 0o600); err != nil {
		return err
	}
	defer register.Changed()
	return os.Rename(path+".tmp", path)
}

// RemoveModels takes such a source out again. It says whether there was one.
func (r *Runtime) RemoveModels(id string) (bool, error) {
	if id != filepath.Base(id) || !strings.HasPrefix(id, OwnModels) {
		return false, nil
	}
	defer register.Changed()
	err := os.Remove(filepath.Join(ownModels(r.stateDir), id+".yaml"))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

// OwnModels begins the ID of a source of models that a person added.
const OwnModels = "own-"
