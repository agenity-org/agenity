package connectors

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/register"
)

// A Git service that Agenity has never heard of: a gift of kind code for which the adapter speaks (docs/adr/0087). On the
// shelf it is a service of internal/forge like any other, so a project begins there, its tickets stand on the Board and
// agents push to it. git itself goes to its address with the account from Agenity's own store, and never through the adapter.

// knowGit tells internal/forge which Git services have an adapter here, and which have none any more. The caller holds mu.
func (s *Shelf) knowGit() {
	now := map[forge.Kind]bool{}
	for _, it := range s.items {
		for _, g := range it.Gives {
			if g.Code == nil || g.By != ByAdapter || !it.Is(g) {
				continue
			}
			at, err := fill(g.Address, it.Values)
			if err != nil { // nobody has typed it yet
				continue
			}
			kind := forge.Kind(g.ID)
			if _, taken := forge.Of(kind); taken && !s.git[kind] {
				s.wrong = append(s.wrong, fmt.Sprintf("%s: there is a Git service %s already", it.ID, kind))
				continue
			}
			forge.Add(s.gitOf(it, g, at))
			now[kind] = true
		}
	}
	for kind := range s.git {
		if !now[kind] {
			forge.Drop(kind)
		}
	}
	s.git = now
}

// GitKinds are the Git services for which the adapter of this connector speaks.
func (it Item) GitKinds() (all []forge.Kind) {
	for _, g := range it.Gives {
		if g.Code != nil && g.By == ByAdapter {
			all = append(all, forge.Kind(g.ID))
		}
	}
	return all
}

// GitServices are those that take this account, and whether something else takes it too. Agenity keeps the account of a Git
// service with its server and with the name that it has there, so it is connected as one.
func (it Item) GitServices(account string) (git []Gift, others bool) {
	for _, g := range it.Gives {
		if g.Account == account && g.Kind == Code {
			git = append(git, g)
		} else if g.Account == account {
			others = true
		}
	}
	return git, others || len(git) == 0
}

// gitOf is a service of a connector at this address, as internal/forge knows it.
func (s *Shelf) gitOf(it Item, g Gift, address string) forge.Entry {
	to := it.goal(address)
	e := forge.Entry{Kind: forge.Kind(g.ID), Name: g.Name, Facts: g.Facts, Way: gitWay{s, it.ID, g.ID}, Mark: markOf(to), Goes: to.and(address).hosts()}
	e.Address = e.Home(address)
	e.Service = byOthers{name: g.Name, home: e.Address, api: AdapterAddress(it.ID, g), facts: g.Facts}
	return e
}

// markOf stands for where an account goes, with the program of a person's connector among it. So an account that was given to
// one goes to no other that somebody adds later under the same name.
func markOf(to To) string {
	all := slices.Clone(to.origins())
	slices.Sort(all)
	sum := sha256.Sum256([]byte(strings.Join(slices.Compact(all), "\n")))
	return hex.EncodeToString(sum[:12])
}

// gitWay is the one to an adapter that speaks for a Git service. It looks up what the connector is at each call.
type gitWay struct {
	s               *Shelf
	connector, gift string
}

func (w gitWay) RoundTrip(req *http.Request) (*http.Response, error) {
	it, ok := w.s.Get(w.connector)
	g, is := it.gift(Code, w.gift)
	if !ok || !is || !it.Is(g) {
		return nil, errOff
	}
	address, err := fill(g.Address, it.Values)
	if err != nil {
		return nil, &Misbehaved{says: "The address of " + it.Name + " is missing. Enter it under Connectors."}
	}
	to := it.goal(address)
	account, mark := forge.Taken(req.Header.Get("Authorization"))
	if account != "" && mark != markOf(to) {
		return nil, &Misbehaved{says: "The connector " + it.Name + " is another one than when this account was connected, or it goes elsewhere. Connect the account again under Connectors."}
	}
	return (&way{s: w.s, it: it, g: g, address: address, to: to, account: account}).git(req)
}

// git is a call about a repository, or about the account.
func (w *way) git(req *http.Request) (*http.Response, error) {
	base, err := url.Parse(AdapterAddress(w.it.ID, w.g))
	if err != nil {
		return nil, err
	}
	rest, is := strings.CutPrefix(req.URL.EscapedPath(), base.Path)
	if req.URL.Host != base.Host || !is || rest != "" && rest[0] != '/' {
		return nil, errors.New("this way leads to one service only")
	}
	if in, is := strings.CutPrefix(rest, inRepository); is {
		name, after, _ := strings.Cut(in, "/")
		if w.repository, err = url.PathUnescape(name); err != nil {
			return nil, err
		}
		rest = "/" + after
	}
	a, err := w.calls(req, rest)
	if err != nil || a.StatusCode < 300 {
		return a, err
	}
	said, _ := io.ReadAll(io.LimitReader(a.Body, mostRefusal))
	a.Body, a.ContentLength = io.NopCloser(bytes.NewReader(said)), int64(len(said))
	return a, nil
}

const (
	inRepository = "/repos/"
	mostRefusal  = 4 << 10 // of an answer that is no good one
)

var (
	isVariable = regexp.MustCompile(`^[A-Z][A-Z0-9_]{0,59}$`)
	isEntry    = regexp.MustCompile(`^\.[A-Za-z0-9_-][A-Za-z0-9._-]{0,59}$`)
)

// readsVariable is who takes an account out of this variable, "" when nobody is known that does, but for the service kind itself.
func readsVariable(name string, kind forge.Kind) string {
	if strings.HasPrefix(name, "AGENITY_") || strings.HasPrefix(name, "CHEPHERD_") {
		return "Agenity"
	}
	for _, e := range forge.All() {
		if e.Kind != kind && slices.Contains(e.Tokens, name) {
			return e.Name
		}
	}
	for _, p := range register.Programs() {
		if slices.Contains(p.Needs, name) || slices.ContainsFunc(p.Keys, func(k register.Key) bool { return k.Env == name }) {
			return p.Name
		}
	}
	return ""
}

// sharesVariable says what is wrong when a Git service of one connector and a maker of models of the other name the same
// variable: a program would read the account of the one there and show it to the other.
func (c *Connector) sharesVariable(o *Connector) error {
	for _, pair := range [][2]*Connector{{c, o}, {o, c}} {
		for _, git := range pair[0].Gives {
			for _, maker := range pair[1].Gives {
				if maker.Models != nil && maker.Models.Env != "" && slices.Contains(git.Facts.Tokens, maker.Models.Env) {
					return fmt.Errorf("%q is a variable of %s and of %s, and the account of one would go to the other", maker.Models.Env, maker.Name, git.Name)
				}
			}
		}
	}
	return nil
}

// inHomes are the entries of a home in which programs keep keys, sign-ins and settings.
var inHomes = regexp.MustCompile(`(?i)^\.(ssh|gnupg|password-store|git-credentials|gitconfig|credentials|netrc|pgpass|my\.cnf|npmrc|yarnrc.*|pypirc|aws|azure|kube|docker|terraform\.d|terraformrc|vault-token|config|local|cache|cargo|m2|gradle|gem|bash.*|zsh.*|profile|.*history)$`)

// ofAHome says whether an entry is one of a home and not of a repository. What a Git service names as its own counts as the
// work of an agent, and those do not. Where the coding programs have theirs, the register says.
func ofAHome(name string) bool {
	return inHomes.MatchString(name) || slices.ContainsFunc(register.Programs(), func(p register.Program) bool {
		has := []string{"." + path.Base(p.Command.Binary), p.Briefing, p.Settings}
		if p.SignIn != nil {
			has = append(has, p.SignIn.File)
		}
		return slices.ContainsFunc(has, func(file string) bool {
			first, _, _ := strings.Cut(strings.TrimPrefix(file, "~/"), "/")
			return strings.EqualFold(first, name)
		})
	})
}

// checkGit looks at what a file says of a Git service for which its adapter speaks. Somebody else has written it, so it can
// say how things are there, and nothing that would count anywhere else.
func (c *Connector) checkGit(g *Gift) error {
	if g.Form != "" {
		return fmt.Errorf("form: %s is one that Agenity speaks itself, without an adapter", g.Form)
	}
	if its, there := forge.Of(forge.Kind(g.ID)); there && its.Way == nil {
		return fmt.Errorf("the id %s is that of a Git service which Agenity knows", g.ID)
	}
	f := g.Facts
	for name, is := range map[string]bool{
		"hosts": f.Hosts != nil, "whole_host": f.WholeHost, "scheme": f.Scheme != "", "headers": f.Headers != nil, "unchanged": f.Unchanged,
		"public": f.Public != "", "looks": f.Looks != nil, "ssh": f.SSH != "", "workflow": f.Workflow != nil, "registry": f.Registry != forge.Registry{},
	} {
		if is {
			return fmt.Errorf("service: %s is for a service that Agenity speaks with itself. Here the adapter does", name)
		}
	}
	for name, text := range map[string]string{"rights": f.Rights, "no_tickets": f.NoTickets, "new_token: help": f.NewToken.Help} {
		if err := line("service: "+name, text, 300); err != nil {
			return err
		}
	}
	if f.Words < 0 || f.Words > 1000 {
		return fmt.Errorf("service: words: %d, want how many signs a status may have", f.Words)
	}
	own := strings.ToUpper(strings.ReplaceAll(g.ID, "-", "_")) + "_"
	for _, name := range f.Tokens {
		if !isVariable.MatchString(name) || !strings.HasPrefix(name, own) {
			return fmt.Errorf("service: tokens: %q has to begin with %s, so that it takes the place of no other variable", name, own)
		}
		if !strings.HasSuffix(name, "_TOKEN") && !strings.HasSuffix(name, "_KEY") {
			return fmt.Errorf("service: tokens: %q has to end with _TOKEN or _KEY, so that no program reads something else in it", name)
		}
		if whose := readsVariable(name, forge.Kind(g.ID)); whose != "" {
			return fmt.Errorf("service: tokens: %q is a variable of %s, and the account would go there", name, whose)
		}
	}
	for _, name := range f.Files {
		if !isEntry.MatchString(name) {
			return fmt.Errorf("service: files: %q is no entry of a repository that begins with a dot", name)
		}
		if ofAHome(name) {
			return fmt.Errorf("service: files: %q is where programs keep keys and settings, and no entry of a repository", name)
		}
	}
	paths := map[string]string{"links: change": f.Links.Change, "links: commit": f.Links.Commit, "links: file": f.Links.File, "links: newest": f.Links.Newest, "new_token: page": f.NewToken.Page}
	if f.SignIn != nil {
		maps.Copy(paths, map[string]string{"sign_in: consent": f.SignIn.Consent, "sign_in: token": f.SignIn.Token})
	}
	for name, path := range paths {
		if err := line("service: "+name, path, 200); err != nil {
			return err
		}
		if path != "" && (path[0] != '/' || strings.HasPrefix(path, "//") || strings.Contains(path, "..")) {
			return fmt.Errorf("service: %s: %q is no path. It begins with / and comes behind the address", name, path)
		}
	}
	return line("service: links: lines", f.Links.Lines, 60)
}
