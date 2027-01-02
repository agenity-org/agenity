// Package forge is what Agenity needs of a Git service: where its repositories lie, with their tickets and pull requests
// (docs/adr/0087). It knows no service. Each one is a folder in connectors/: what is a fact about it stands in its
// connector.yaml, and what it does in its own way is its code there. A connector of a person can bring one too, as an
// adapter. Everybody else asks here, and never for a name.
package forge

import (
	"cmp"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Kind is the form in which a service answers. It stands in the store, so it stays as it is.
type Kind string

// Facts are what differs from one service to another without any code. They stand in connector.yaml, under "service".
type Facts struct {
	// Hosts are the public servers that answer in this form. An address there tells the kind without an account. The
	// first one is that of the service itself: its name alone says which server it is.
	Hosts []string `yaml:"hosts"`
	// WholeHost says that it never lies in a folder of its address.
	WholeHost bool `yaml:"whole_host"`
	// Nested says that a repository can lie in groups of groups.
	Nested bool `yaml:"nested"`

	// Scheme is the word before the key in the header Authorization, "Bearer" when it is empty.
	Scheme string `yaml:"scheme"`
	// Pair says that an account can be a name and a secret.
	Pair bool `yaml:"pair"`
	// Named says that a token counts there only together with the name of its account.
	Named bool `yaml:"named"`
	// Headers go with each request.
	Headers map[string]string `yaml:"headers"`
	// Unchanged says that it counts no question which it answers with "nothing has changed" (304).
	Unchanged bool `yaml:"unchanged"`

	// Rights are what a token needs for tickets, in the words of the service.
	Rights string `yaml:"rights"`
	// NoTickets says that it has none, in one sentence. The Board cannot show a repository there.
	NoTickets string `yaml:"no_tickets"`
	// Undated says that it does not tell when a ticket got a label.
	Undated bool `yaml:"undated"`
	// Apart says that tickets and pull requests are counted each for themselves.
	Apart bool `yaml:"apart"`
	// Words are how many characters the sentence of a status may have, 140 when it is 0.
	Words int `yaml:"words"`

	// Tokens are the variables in which the programs of an agent look for the token.
	Tokens []string `yaml:"tokens"`
	// Public is the variable whose token is for the first of Hosts and for no other server, by the word of the service.
	Public string `yaml:"public"`
	// Looks is how one of its tokens begins.
	Looks *regexp.Regexp `yaml:"looks"`

	// SSH is a second name under which the first of Hosts answers ssh.
	SSH string `yaml:"ssh"`
	// Files are the entries of a repository that are there for the service.
	Files []string `yaml:"files"`
	// Links say where a browser finds the things of a repository.
	Links Links `yaml:"links"`
	// Registry is where it keeps images beside the first of Hosts.
	Registry Registry `yaml:"registry"`
	// Workflow is what the server runs by itself, nil where Agenity can write nothing for it.
	Workflow *Workflow `yaml:"workflow"`

	// NewToken is how a person makes a token there.
	NewToken NewToken `yaml:"new_token"`
	// SignIn is how a person signs in there without making a token (OAuth 2), nil where Agenity cannot do that.
	SignIn *SignIn `yaml:"sign_in"`
}

// NewToken is the page of a server on which a person makes a token, as it comes behind the address of the server, and what to
// choose there, in the words of the service. A page that can be told ticks already what agents use. That is the code, tickets,
// pull requests and builds, and new projects, and nothing that destroys something. Such a token has no end, because agents
// would stop on the day that it has one (#265).
type NewToken struct {
	Page string `yaml:"page"`
	Help string `yaml:"help"`
}

// Registry is the host of a registry for images, and in one sentence which key it takes for pushing one.
type Registry struct {
	Address string `yaml:"address"`
	Key     string `yaml:"key"`
}

// Links are what comes behind the address of a repository. {number}, {commit} and {path} stand for what is meant.
type Links struct {
	Change string `yaml:"change"` // a pull request
	Commit string `yaml:"commit"`
	File   string `yaml:"file"`   // as it was at a commit, HEAD for the newest one
	Newest string `yaml:"newest"` // the file as it is now, where that has an address of its own
	Lines  string `yaml:"lines"`  // in the file, behind a #: {from} and {to}
}

// Workflow is the file with which the server runs something by itself.
type Workflow struct {
	// At is the file that Agenity writes, and Text what stands in it. {runner} is the program that runs the commands of a project there (package
	// kits), {runner_version} its version, {runner_file} the file with the commands, and {run check} how it is called for one of them.
	// {fetch_runner <folder>} on a line of its own brings it into a folder, where it lies in {runner_bin}, and {runner_trusts} is the variable
	// with the folder whose commands it may run. {none} is the code of "there is none yet".
	At   string `yaml:"at"`
	Text string `yaml:"text"`
	// Reads are the files of a repository that say what runs there.
	Reads *regexp.Regexp `yaml:"reads"`
}

// SignIn are two pages of a server, and what Agenity asks for there.
type SignIn struct {
	Consent string `yaml:"consent"`
	Token   string `yaml:"token"`
	Scopes  string `yaml:"scopes"`
}

// Entry is a service that Agenity knows.
type Entry struct {
	Kind Kind
	Name string // as a person calls it
	Facts
	Service Service
	// Address is that of the server for which an account is when its person types none, "" when they have to.
	Address string
	// Way is how its requests go, nil for the common way. Those to an adapter do not leave this computer.
	Way http.RoundTripper
	// Mark stands for the program that speaks for it and for where that one goes, "" for a service of ours. A person gives an
	// account for one Mark, and it goes to no other. Goes are the hosts to which it goes then, as a person reads them.
	Mark string
	Goes []string
}

// Given is an account as it goes to this service, with the mark for which its person gave it.
func (e Entry) Given(account, mark string) string {
	if e.Way == nil || account == "" {
		return account
	}
	return mark + " " + account
}

// InShell is a name as it stands in a command that somebody is to run: in quotes, unless a shell reads nothing but a name in it.
func InShell(name string) string {
	if plainName.MatchString(name) {
		return name
	}
	return "'" + strings.ReplaceAll(name, "'", `'\''`) + "'"
}

var plainName = regexp.MustCompile(`^[\pL\pN_./@+=,%][\pL\pM\pN_./@+=,%-]*$`)

// Taken is what Given made of an account, read from the header of a request.
func Taken(header string) (account, mark string) {
	in, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(header, "Bearer "))
	if err != nil {
		return "", ""
	}
	mark, account, _ = strings.Cut(string(in), " ")
	return account, mark
}

var all = struct {
	sync.RWMutex
	of map[Kind]Entry
}{of: map[Kind]Entry{}}

// Register is for a service that comes with Agenity. file is its connector.yaml. It is called before the program begins, and a
// file that says nothing of a Git service is a mistake in the program.
func Register(file []byte, s Service) {
	var is struct {
		ID    string `yaml:"id"`
		Name  string `yaml:"name"`
		Gives []struct {
			Kind    string `yaml:"kind"`
			Form    Kind   `yaml:"form"`
			Address string `yaml:"address"`
			Service Facts  `yaml:"service"`
		} `yaml:"gives"`
	}
	if err := yaml.Unmarshal(file, &is); err != nil {
		panic(fmt.Sprintf("forge: the file of a connector: %v", err))
	}
	for _, g := range is.Gives {
		if g.Kind == "code" {
			e := Entry{Kind: g.Form, Name: is.Name, Facts: g.Service, Service: s}
			e.Address = e.Home(g.Address) // one with a field in it has to be typed
			Add(e)
			return
		}
	}
	panic("forge: the connector " + is.ID + " gives no code")
}

// Add makes a service known, in the place of the one of this kind that was there.
func Add(e Entry) {
	all.Lock()
	defer all.Unlock()
	all.of[e.Kind] = e
}

// Drop forgets a service.
func Drop(kind Kind) {
	all.Lock()
	defer all.Unlock()
	delete(all.of, kind)
}

// Of is the service of this kind. Of one that nobody knows the Service is nil, and there is false.
func Of(kind Kind) (e Entry, there bool) {
	all.RLock()
	defer all.RUnlock()
	e, there = all.of[kind]
	return e, there
}

// All are the services that Agenity knows, by their names.
func All() []Entry {
	all.RLock()
	defer all.RUnlock()
	var list []Entry
	for _, e := range all.of {
		list = append(list, e)
	}
	slices.SortFunc(list, func(a, b Entry) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(string(a.Kind), string(b.Kind)))
	})
	return list
}

// At is the kind that the address of a server tells, "" when only its account does.
func At(host string) Kind {
	host = strings.TrimPrefix(strings.ToLower(host), "www.")
	for _, e := range All() {
		if slices.Contains(e.Hosts, host) {
			return e.Kind
		}
	}
	return ""
}

// Tells is the kind that an address tells: that of a public server, or one that has the name of the service in it, as many do
// who run their own. "" when it says nothing.
func Tells(address string) Kind {
	if u, err := url.Parse(address); err == nil {
		if kind := At(u.Host); kind != "" {
			return kind
		}
	}
	for _, e := range All() {
		if e.Way == nil && strings.Contains(address, string(e.Kind)) {
			return e.Kind
		}
	}
	return ""
}

// WithoutSSH is the name of a server that answers ssh under another one.
func WithoutSSH(host string) string {
	for _, e := range All() {
		if e.SSH != "" && strings.EqualFold(host, e.SSH) {
			return e.Hosts[0]
		}
	}
	return host
}

// Name is what a person calls a server of this kind.
func Name(kind Kind) string {
	if e, there := Of(kind); there {
		return e.Name
	}
	return "The git server"
}

// Home is the address of a server without the repository that an account of an earlier version may have there. It can live
// in a folder of its address.
func (e Entry) Home(address string) string {
	u, err := url.Parse(strings.TrimSpace(address))
	if err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return ""
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if e.WholeHost || slices.Contains(e.Hosts, host) {
		return u.Scheme + "://" + host
	}
	return u.Scheme + "://" + strings.ToLower(u.Host) + strings.TrimRight(u.EscapedPath(), "/")
}

// Others says whether a person can have a server of their own. An adapter speaks with one server.
func (e Entry) Others() bool { return e.Way == nil && e.API("https://git.example.org") != "" }

// API is where a server at this address answers. A token goes nowhere else. It is empty where there is no such server.
func (e Entry) API(address string) string {
	if home := e.Home(address); home != "" && e.Service != nil {
		return e.Service.API(home)
	}
	return ""
}

// Authorization is the header with which an account signs in.
func (e Entry) Authorization(account string) (name, value string) {
	if e.Way != nil {
		return "Authorization", "Bearer " + base64Of(account)
	}
	if e.Pair && strings.Contains(account, ":") { // a name and a secret
		return "Authorization", "Basic " + base64Of(account)
	}
	return "Authorization", cmp.Or(e.Scheme, "Bearer") + " " + account
}

// MostWords are how many characters the sentence of a status may have there.
func (f Facts) MostWords() int { return cmp.Or(f.Words, 140) }

// WithTickets names the services that have tickets, for a person: "A, B and C".
func WithTickets() string {
	var names []string
	for _, e := range All() {
		if e.NoTickets == "" {
			names = append(names, e.Name)
		}
	}
	return together(names, " and ")
}

// Kinds are all that there are, in a row: "a, b or c".
func Kinds(last string) string {
	var names []string
	for _, e := range All() {
		names = append(names, string(e.Kind))
	}
	return together(names, last)
}

func together(names []string, before string) string {
	if last := len(names) - 1; last > 0 {
		return strings.Join(names[:last], ", ") + before + names[last]
	}
	return strings.Join(names, "")
}
