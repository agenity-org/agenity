package board

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"

	"github.com/agenity-org/agenity/internal/discovery"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Refusal is a sentence for a person about what the board could not do. Its status is
// never 401: at that the page asks a person to sign in to Agenity again.
type Refusal struct {
	Status int
	Words  string
}

func (e Refusal) Error() string { return e.Words }

// key is an account that may see a repository.
type key struct {
	token, account string
	user           string // its name at the server, where it is known
	short          bool   // it is a login of an App, for this repository
	login          string // as the server calls the account, where that was asked
}

// server is where the API of a repository answers, and the accounts to ask with, that of
// the project first.
type server struct {
	kind discovery.Kind
	name string // as Board.Server
	root string // https://api.github.com
	api  string // of the repository: https://api.github.com/repos/owner/name
	keys []key
	// writes are the accounts for all but reading, nil where they are the same (runtime.GitAccountsToWrite).
	writes []key
	// judge is the one of Agenity itself at the built-in Git server, see judge.go.
	judge key
	// ours says whether Agenity runs this server itself. There it merges, and nobody else.
	ours bool
	// lacks says why an account that is connected could not be asked with, "" when all could.
	lacks string
	// trouble says why it does not answer, when Agenity runs it itself and knows that.
	trouble func() string
}

const whereAccounts = "under Connectors"

// reviews says how a server of this form is asked for what persons have said about a pull request: size is how many it gives at once, 0 where that
// can be fewer than it was asked for, and counts whether the word of its author counts there. counts is nil where a server does not say for which
// commit somebody has agreed. https://docs.github.com/en/rest/pulls/reviews, https://gitea.com/swagger.v1.json, PullReview
func (s server) reviews() (size int, many string, counts func(hubReview) bool) {
	switch s.kind {
	case discovery.KindGitHub:
		return 100, "per_page=100", func(v hubReview) bool { return slices.Contains([]string{"OWNER", "MEMBER", "COLLABORATOR"}, v.Place) }
	case discovery.KindGitea:
		return 0, "limit=50", func(v hubReview) bool { return v.Official }
	}
	return 0, "", nil
}

// known are the servers whose kind their address tells. A repository there can be public,
// so it may be seen without an account.
var known = map[string]discovery.Kind{
	"github.com": discovery.KindGitHub, "gitlab.com": discovery.KindGitLab, "bitbucket.org": discovery.KindBitbucket,
	"codeberg.org": discovery.KindGitea, "gitea.com": discovery.KindGitea,
}

// Open is the board of the repository with this address. It asks its Git server with the
// accounts that a person has connected there, and an account is used for no other server. The
// built-in one it reads with the login of the project, and writes there as Agenity itself, with a login
// for this project alone.
func Open(stateDir, address string) (*Board, error) {
	b, err := OpenForAgent(stateDir, address)
	if err != nil {
		return nil, err
	}
	accounts, err := runtime.GitAccountsToWrite(stateDir, address)
	var refusal *runtime.GitRefusal
	if errors.As(err, &refusal) { // no other one takes its place, and reading may go on
		b.at.writes, b.at.lacks, b.at.ours = []key{}, refusal.Words, refusal.At == ""
	} else if err != nil {
		return nil, notRead(err)
	}
	for _, a := range accounts {
		b.at.writes = append(b.at.writes, keyOf(a))
		if b.at.ours = a.Short == nil; b.at.ours { // an App writes for Agenity too, at a server that is not Agenity's
			b.at.judge = keyOf(a)
		}
	}
	return b, nil
}

// notRead is for a person. What is wrong with the list goes to the log.
func notRead(err error) error {
	fmt.Fprintf(os.Stderr, "board: the connected accounts: %v\n", err)
	return Refusal{http.StatusInternalServerError, "The connected accounts could not be read. " + trouble.Later}
}

func keyOf(a *runtime.GitProvider) key {
	k := key{a.Token, cmp.Or(a.CommitName, a.DisplayName), a.User, a.Short != nil, a.Login}
	if a.User != "" && discovery.Kind(a.Kind) == discovery.KindGitea {
		k.token = a.User + ":" + a.Token
	}
	return k
}

// OpenForAgent is Open for what an agent asks for: at the built-in Git server it writes too with the
// login of its agents, not with that of Agenity, which administers it.
func OpenForAgent(stateDir, address string) (*Board, error) {
	u, err := url.Parse(runtime.RepoAddress(address))
	if err != nil || u.Host == "" {
		return nil, Refusal{http.StatusBadRequest, "The Board shows the issues of a repository on a git server. This is not the address of one."}
	}
	u.Host = strings.ToLower(u.Host)
	kind := known[strings.TrimPrefix(u.Host, "www.")]
	if kind != "" {
		u.Scheme, u.Host = "https", strings.TrimPrefix(u.Host, "www.")
	}
	home := u.Scheme + "://" + u.Host
	whole, path := home+u.Path, strings.TrimPrefix(u.Path, "/")

	accounts, err := runtime.GitAccounts(stateDir, u.String())
	var keys []key
	lacks := ""
	var refusal *runtime.GitRefusal
	if errors.As(err, &refusal) { // the server gives no login for this project now
		kind, lacks = cmp.Or(kind, discovery.Kind(refusal.At), discovery.KindGitea), refusal.Words
	} else if err != nil {
		return nil, notRead(err)
	}
	for _, a := range accounts {
		at := discovery.Home(discovery.Kind(a.Kind), a.RepoURL)
		// A server can live in a folder of its address, and what comes after that is the repository.
		inside, there := strings.CutPrefix(whole, at+"/")
		if at == "" || !there || kind != "" && kind != discovery.Kind(a.Kind) || len(keys) > 0 && at != home {
			continue
		}
		kind, home, path = discovery.Kind(a.Kind), at, inside
		if err := a.Fresh(stateDir); err != nil {
			lacks = cmp.Or(lacks, err.Error())
			continue
		}
		keys = append(keys, keyOf(a))
	}
	// A project with a login of its own goes with no token that sees others.
	short := refusal != nil || slices.ContainsFunc(accounts, func(a *runtime.GitProvider) bool { return a.Short != nil })
	if token := os.Getenv("GITHUB_TOKEN"); u.Host == "github.com" && token != "" && !short {
		keys = append(keys, key{token: token})
	}

	s := &server{kind: kind, name: discovery.Name(kind), root: discovery.API(kind, home), keys: keys, lacks: lacks}
	s.trouble = func() string {
		return cmp.Or(runtime.BuiltInGitTrouble(stateDir, home), runtime.BuiltInGitSilent(home))
	}
	if known[u.Host] != kind || u.Host == "codeberg.org" {
		s.name += " at " + u.Host
	}
	parts := strings.Split(path, "/")
	switch {
	case kind == "":
		return nil, Refusal{http.StatusUnprocessableEntity, "To see the issues of this repository, connect your account at " + u.Host + " " + whereAccounts + "."}
	case kind == discovery.KindBitbucket:
		return nil, Refusal{http.StatusUnprocessableEntity, "The Board cannot show the issues of Bitbucket. It works with repositories on GitHub, GitLab and Gitea."}
	case slices.ContainsFunc(parts, func(p string) bool { return p == "" || p == "." || p == ".." }), len(parts) < 2, len(parts) > 2 && kind != discovery.KindGitLab, s.root == "":
		return nil, Refusal{http.StatusBadRequest, "This is not the address of a repository on " + s.name + "."}
	}
	b := &Board{Server: s.name, at: s}
	switch kind {
	case discovery.KindGitLab: // a project can lie in groups of groups
		s.api = s.root + "/projects/" + url.PathEscape(path)
		b.issues = gitlab{s}
	case discovery.KindGitea:
		s.api = s.root + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1])
		b.issues = gitea{github{s}}
	default:
		s.api = s.root + "/repos/" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[1])
		b.issues = github{s}
	}
	return b, nil
}

// ask sends a request about the repository, see askAt.
func (s *server) ask(ctx context.Context, method, path string, body, out any) error {
	return s.askAt(ctx, method, s.api+path, body, out)
}

// askAt sends a request with one account after the other until the server accepts it. A
// public repository can be read without one.
func (s *server) askAt(ctx context.Context, method, address string, body, out any) error {
	keys := s.keys
	if method == http.MethodGet {
		keys = append(slices.Clone(keys), key{})
	} else if keys = s.writes; keys == nil {
		keys = s.keys
	}
	if len(keys) == 0 && s.lacks != "" {
		return Refusal{http.StatusUnprocessableEntity, s.lacks}
	} else if len(keys) == 0 {
		return &discovery.HTTPError{Kind: s.kind, Status: http.StatusUnauthorized, Path: address, Said: "no account"}
	}
	var refused error
	for _, k := range keys {
		var send io.Reader
		if body != nil {
			text, err := json.Marshal(body)
			if err != nil {
				return err
			}
			send = bytes.NewReader(text)
		}
		err := discovery.Ask(ctx, s.kind, method, address, k.token, send, out)
		if err == nil || !slices.Contains([]int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusTooManyRequests}, status(err)) {
			return err
		}
		refused = cmp.Or(refused, err)
	}
	return refused
}

// status is that of a refusal of the server, 0 for another error.
func status(err error) int {
	var said *discovery.HTTPError
	if errors.As(err, &said) {
		return said.Status
	}
	return 0
}

// unlessGone is nil when there was nothing to take away.
func unlessGone(err error) error {
	if status(err) == http.StatusNotFound {
		return nil
	}
	return err
}

// short says whether the project has a login of its own, which an App gives.
func (s *server) short() bool { return len(s.keys) > 0 && s.keys[0].short }

// mayNot is for what a server left out in silence.
func (s *server) mayNot() error {
	return &discovery.HTTPError{Kind: s.kind, Status: http.StatusForbidden, Path: s.api, Said: "left out in silence"}
}

func (s *server) nobody(name string) error {
	if name == "" {
		return s.mayNot()
	}
	return Refusal{http.StatusUnprocessableEntity, fmt.Sprintf("An issue here cannot be given to “%s”. It has to be the name of somebody at %s who works in this repository.", name, s.name)}
}

// explain says for a person why the Git server did not do it, and what helps. Its own
// answer goes to the log. number is the issue that it is about, 0 for none.
func (b *Board) explain(ctx context.Context, err error, number int, change bool) error {
	var refusal Refusal
	if err == nil || errors.As(err, &refusal) {
		return err
	}
	fmt.Fprintf(os.Stderr, "board: %s: %v\n", b.at.api, err)
	said := status(err)
	if said == http.StatusForbidden || said == http.StatusNotFound || said == http.StatusInternalServerError {
		// The answer is the same for many reasons, and an older Gitea says 500 when there is
		// no such issue. The repository itself tells more.
		var repo struct {
			HasIssues     *bool  `json:"has_issues"`          // GitHub, Gitea
			IssuesEnabled *bool  `json:"issues_enabled"`      // GitLab
			Access        string `json:"issues_access_level"` // GitLab
		}
		if b.at.ask(ctx, http.MethodGet, "", nil, &repo) == nil {
			off := repo.HasIssues != nil && !*repo.HasIssues || repo.IssuesEnabled != nil && !*repo.IssuesEnabled || repo.Access == "disabled"
			if off {
				said = http.StatusGone
			} else if number != 0 && said != http.StatusForbidden {
				if _, err := b.read(ctx, number); status(err) == http.StatusNotFound {
					return Refusal{http.StatusNotFound, fmt.Sprintf("There is no issue #%d in this repository.", number)}
				}
			}
		}
	}
	return b.at.words(err, said, change)
}

func (s *server) words(err error, said int, change bool) Refusal {
	var refused *discovery.HTTPError
	limit := errors.As(err, &refused) && strings.Contains(strings.ToLower(refused.Said), "rate limit")
	need := map[discovery.Kind]string{
		discovery.KindGitHub: "“repo”, or “Issues: read and write”",
		discovery.KindGitLab: "“api”",
		discovery.KindGitea:  "“issue: read and write”",
	}[s.kind]
	switch {
	case said == 0:
		return Refusal{http.StatusBadGateway, cmp.Or(s.trouble(), s.name+" does not answer. Try again in a few minutes.")}
	case said == http.StatusGone:
		return Refusal{http.StatusUnprocessableEntity, "The issues of this repository are switched off on " + s.name + ". Switch them on there, in the settings of the repository."}
	case said >= 500:
		return Refusal{http.StatusBadGateway, s.name + " has a problem at the moment. Try again in a few minutes."}
	case said == http.StatusTooManyRequests || limit:
		return Refusal{http.StatusUnprocessableEntity, s.name + " answers no more questions for the moment. Try again in an hour."}
	case said == http.StatusBadRequest || said == http.StatusConflict || said == http.StatusUnprocessableEntity:
		return Refusal{http.StatusUnprocessableEntity, s.name + " did not accept what was sent. " + trouble.InTheLog}
	case s.short():
		return Refusal{http.StatusUnprocessableEntity, s.name + " does not let Agenity do this in this repository. What it waits for stands " + whereAccounts + "."}
	case len(s.keys) == 0 && s.lacks != "":
		return Refusal{http.StatusUnprocessableEntity, s.lacks}
	case len(s.keys) == 0 && change:
		return Refusal{http.StatusUnprocessableEntity, "To change an issue, connect your account at " + s.name + " " + whereAccounts + "."}
	case len(s.keys) == 0:
		return Refusal{http.StatusUnprocessableEntity, "To see the issues of this repository, connect your account at " + s.name + " " + whereAccounts + "."}
	}
	account := "The connected account at " + s.name
	if name := s.keys[0].account; name != "" {
		account += " (" + name + ")"
	}
	do := "see"
	if change {
		do = "change"
	}
	if said == http.StatusUnauthorized {
		return Refusal{http.StatusUnprocessableEntity, s.name + " does not accept the stored token any more. Connect your account there again " + whereAccounts + "."}
	}
	return Refusal{http.StatusUnprocessableEntity, fmt.Sprintf("%s may not %s the issues of this repository. Connect one that may, with a token for %s, %s.", account, do, need, whereAccounts)}
}
