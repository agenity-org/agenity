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
	"github.com/agenity-org/agenity/internal/forge"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/trouble"
)

// Refusal is a sentence for a person about what the board could not do. Its status is
// never 401: at that the page asks a person to sign in to Agenity again.
type Refusal = forge.Refusal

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
	kind    forge.Kind
	service forge.Service
	facts   forge.Facts
	name    string // as Board.Server
	home    string // the address of the server itself
	root    string // where it answers
	path    string // of the repository there: owner/name
	api     string // where that one answers
	keys    []key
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

// there is what the service of this server hears of it.
func (s *server) there() forge.Server {
	nobody := *s
	nobody.keys, nobody.writes, nobody.lacks = nil, nil, ""
	return forge.Server{Asker: s, Anybody: &nobody, Kind: s.kind, Name: s.name, Home: s.home, API: s.root, Path: s.path, Repo: s.api}
}

// dated says whether the server remembers when a ticket got a label.
func (s *server) dated() bool { return !s.facts.Undated }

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
	return Refusal{Status: http.StatusInternalServerError, Words: "The connected accounts could not be read. " + trouble.Later}
}

func keyOf(a *runtime.GitProvider) key {
	k := key{a.Token, cmp.Or(a.CommitName, a.DisplayName), a.User, a.Short != nil, a.Login}
	its, _ := forge.Of(a.Kind)
	if a.User != "" && its.Pair {
		k.token = a.User + ":" + a.Token
	}
	k.token = its.Given(k.token, a.For)
	return k
}

// OpenForAgent is Open for what an agent asks for: at the built-in Git server it writes too with the
// login of its agents, not with that of Agenity, which administers it.
func OpenForAgent(stateDir, address string) (*Board, error) {
	u, err := url.Parse(runtime.RepoAddress(address))
	if err != nil || u.Host == "" {
		return nil, Refusal{Status: http.StatusBadRequest, Words: "The Board shows the issues of a repository on a git server. This is not the address of one."}
	}
	u.Host = strings.ToLower(u.Host)
	kind := forge.At(u.Host) // a repository there can be public, so it may be seen without an account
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
		kind, lacks = cmp.Or(kind, refusal.At, runtime.BuiltInKind(stateDir)), refusal.Words
	} else if err != nil {
		return nil, notRead(err)
	}
	for _, a := range accounts {
		at := discovery.Home(a.Kind, a.RepoURL)
		// A server can live in a folder of its address, and what comes after that is the repository.
		inside, there := strings.CutPrefix(whole, at+"/")
		if at == "" || !there || kind != "" && kind != a.Kind || len(keys) > 0 && at != home {
			continue
		}
		kind, home, path = a.Kind, at, inside
		if err := a.Fresh(stateDir); err != nil {
			lacks = cmp.Or(lacks, err.Error())
			continue
		}
		keys = append(keys, keyOf(a))
	}
	// A project with a login of its own goes with no token that sees others.
	short := refusal != nil || slices.ContainsFunc(accounts, func(a *runtime.GitProvider) bool { return a.Short != nil })
	its, _ := forge.Of(kind)
	if its.Public != "" && u.Host == its.Hosts[0] && !short {
		if token := os.Getenv(its.Public); token != "" {
			keys = append(keys, key{token: token})
		}
	}

	s := &server{kind: kind, service: its.Service, facts: its.Facts, name: discovery.Name(kind), home: home, root: its.API(home), path: path, keys: keys, lacks: lacks}
	s.trouble = func() string {
		return cmp.Or(runtime.BuiltInGitTrouble(stateDir, home), runtime.BuiltInGitSilent(home))
	}
	if len(its.Hosts) == 0 || u.Host != its.Hosts[0] {
		s.name += " at " + u.Host
	}
	parts := strings.Split(path, "/")
	switch {
	case kind == "" && lacks != "": // the server that had it does not run here any more, and nobody knows how it answered
		return nil, Refusal{Status: http.StatusUnprocessableEntity, Words: lacks}
	case kind == "":
		return nil, Refusal{Status: http.StatusUnprocessableEntity, Words: "To see the issues of this repository, connect your account at " + u.Host + " " + whereAccounts + "."}
	case its.Service == nil:
		return nil, Refusal{Status: http.StatusUnprocessableEntity, Words: "Nothing here can speak with the git server at " + u.Host + " any more. Add the connector for it " + whereAccounts + "."}
	case its.NoTickets != "":
		return nil, Refusal{Status: http.StatusUnprocessableEntity, Words: its.NoTickets + " It works with repositories on " + forge.WithTickets() + "."}
	case slices.ContainsFunc(parts, func(p string) bool { return p == "" || p == "." || p == ".." }), len(parts) < 2, len(parts) > 2 && !its.Nested, s.root == "":
		return nil, Refusal{Status: http.StatusBadRequest, Words: "This is not the address of a repository on " + s.name + "."}
	}
	s.api = its.Service.In(s.root, path)
	return s.board(), nil
}

func (s *server) board() *Board {
	return &Board{Server: s.name, at: s, git: s.service.Repository(s.there())}
}

// ask sends a request about the repository, see AskAt.
func (s *server) ask(ctx context.Context, method, path string, body, out any) error {
	return s.AskAt(ctx, method, s.api+path, body, out)
}

// AskAt sends a request with one account after the other until the server accepts it. A
// public repository can be read without one.
func (s *server) AskAt(ctx context.Context, method, address string, body, out any) error {
	keys := s.keys
	if method == http.MethodGet {
		keys = append(slices.Clone(keys), key{})
	} else if keys = s.writes; keys == nil {
		keys = s.keys
	}
	if len(keys) == 0 && s.lacks != "" {
		return Refusal{Status: http.StatusUnprocessableEntity, Words: s.lacks}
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

// Account says why there is none to work with, nil when there is.
func (s *server) Account() error {
	if len(s.keys) == 0 {
		return Refusal{Status: http.StatusUnprocessableEntity, Words: cmp.Or(s.lacks, "To work on a ticket of this project, connect your account at "+s.name+" "+whereAccounts+".")}
	}
	return nil
}

// status is that of a refusal of the server, 0 for another error.
func status(err error) int { return forge.Status(err) }

// short says whether the project has a login of its own, which an App gives.
func (s *server) short() bool { return len(s.keys) > 0 && s.keys[0].short }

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
		// The answer is the same for many reasons, and an older server can say 500 when there is
		// no such issue. The repository itself tells more.
		if off, no := b.git.TicketsOff(ctx); no == nil {
			if off {
				said = http.StatusGone
			} else if number != 0 && said != http.StatusForbidden {
				if _, err := b.read(ctx, number); status(err) == http.StatusNotFound {
					return Refusal{Status: http.StatusNotFound, Words: fmt.Sprintf("There is no issue #%d in this repository.", number)}
				}
			}
		}
	}
	return b.at.words(err, said, change)
}

func (s *server) words(err error, said int, change bool) Refusal {
	var refused *discovery.HTTPError
	limit := errors.As(err, &refused) && strings.Contains(strings.ToLower(refused.Said), "rate limit")
	switch {
	case said == 0:
		return Refusal{Status: http.StatusBadGateway, Words: cmp.Or(s.trouble(), s.name+" does not answer. Try again in a few minutes.")}
	case said == http.StatusGone:
		return Refusal{Status: http.StatusUnprocessableEntity, Words: "The issues of this repository are switched off on " + s.name + ". Switch them on there, in the settings of the repository."}
	case said >= 500:
		return Refusal{Status: http.StatusBadGateway, Words: s.name + " has a problem at the moment. Try again in a few minutes."}
	case said == http.StatusTooManyRequests || limit:
		return Refusal{Status: http.StatusUnprocessableEntity, Words: s.name + " answers no more questions for the moment. Try again in an hour."}
	case said == http.StatusBadRequest || said == http.StatusConflict || said == http.StatusUnprocessableEntity:
		return Refusal{Status: http.StatusUnprocessableEntity, Words: s.name + " did not accept what was sent. " + trouble.InTheLog}
	case s.short():
		return Refusal{Status: http.StatusUnprocessableEntity, Words: s.name + " does not let Agenity do this in this repository. What it waits for stands " + whereAccounts + "."}
	case len(s.keys) == 0 && s.lacks != "":
		return Refusal{Status: http.StatusUnprocessableEntity, Words: s.lacks}
	case len(s.keys) == 0 && change:
		return Refusal{Status: http.StatusUnprocessableEntity, Words: "To change an issue, connect your account at " + s.name + " " + whereAccounts + "."}
	case len(s.keys) == 0:
		return Refusal{Status: http.StatusUnprocessableEntity, Words: "To see the issues of this repository, connect your account at " + s.name + " " + whereAccounts + "."}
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
		return Refusal{Status: http.StatusUnprocessableEntity, Words: s.name + " does not accept the stored token any more. Connect your account there again " + whereAccounts + "."}
	}
	return Refusal{Status: http.StatusUnprocessableEntity, Words: fmt.Sprintf("%s may not %s the issues of this repository. Connect one that may, with a token for %s, %s.", account, do, s.facts.Rights, whereAccounts)}
}
