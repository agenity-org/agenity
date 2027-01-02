// Package there is a sign-in at a service, in the open form of MCP authorization (docs/adr/0090): the service answers 401 and says
// who signs people in for it, a person says yes there, and Agenity gets a key for this service alone. It knows the protocol and
// nothing of Agenity, and it keeps nothing.
//
// Whatever a service says here is a stranger's word. Every address in it is looked at before anything goes there, see Way.may, and
// an error never holds words, an address with a query, a code or a key of theirs.
package there

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"golang.org/x/net/publicsuffix"
)

// Place is where a host is, seen from this installation.
type Place int

const (
	Outside Place = iota
	Both          // its name leads outside and to this computer or its network
	Here          // on this computer or in its network
	Never         // what nobody is ever sent to: the address at which a cloud gives its keys, and the like
)

// Way is how all that is asked here goes out.
type Way struct {
	// Client makes the calls to an address. It follows nobody to another one.
	Client func(address string) *http.Client
	// Where says where a host is.
	Where func(ctx context.Context, host string) Place
}

const (
	most     = 256 << 10 // of an answer
	patience = 10 * time.Second
	mostWord = 200 // signs of a name, of one thing that is allowed
	mostKey  = 16 << 10
	mostAsks = 60 // things that a service wants to be allowed
)

// No is why there is no sign-in, in a sentence for a person. It has no words of the service but the name of a host.
type No string

func (n No) Error() string { return string(n) }

// ErrNone says that the service names nobody who signs people in for it.
var ErrNone = errors.New("the service says nothing about a sign-in")

// Asks is what a service said with a 401 or a 403.
type Asks struct {
	Bearer   bool     // it takes a key of this form
	Metadata string   // where it says who signs people in, "" where it did not say that
	Scopes   []string // what it wants to be allowed now
	More     bool     // the key is good, and is not allowed this
}

// Heard reads the header WWW-Authenticate. One that names only other ways in gives an Asks without Bearer, and an answer without
// any leaves it open: then the service is asked what it says about itself.
func Heard(h http.Header) (a Asks) {
	rest := strings.Join(h.Values("WWW-Authenticate"), ", ")
	if len(rest) > mostKey {
		return a
	}
	a.Bearer = strings.TrimSpace(rest) == ""
	ours := false
	for rest != "" {
		rest = strings.TrimLeft(rest, " \t,")
		n := strings.IndexAny(rest, " \t,=")
		if n < 0 {
			n = len(rest)
		}
		word := rest[:n]
		rest = strings.TrimLeft(rest[n:], " \t")
		if !strings.HasPrefix(rest, "=") { // the name of a way in
			if ours = strings.EqualFold(word, "bearer"); ours {
				a.Bearer = true
			}
			continue
		}
		var is string
		is, rest = value(strings.TrimLeft(strings.TrimLeft(rest, "="), " \t"))
		if !ours {
			continue
		}
		switch strings.ToLower(word) {
		case "resource_metadata":
			a.Metadata = is
		case "scope":
			a.Scopes = scopes(strings.Fields(is))
		case "error":
			a.More = is == "insufficient_scope"
		}
	}
	return a
}

// value is the one at the beginning, with or without the marks around it.
func value(s string) (is, rest string) {
	if !strings.HasPrefix(s, `"`) {
		if n := strings.IndexAny(s, " \t,"); n >= 0 {
			return s[:n], s[n:]
		}
		return s, ""
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch {
		case s[i] == '"':
			return b.String(), s[i+1:]
		case s[i] == '\\' && i+1 < len(s):
			i++
		}
		b.WriteByte(s[i])
	}
	return b.String(), ""
}

// scopes are those that are written as the protocol has them, each once.
func scopes(all []string) (is []string) {
	for _, one := range all {
		plain := one != "" && len(one) <= mostWord && !strings.ContainsFunc(one, func(r rune) bool { return r <= ' ' || r > '~' || r == '"' || r == '\\' })
		if plain && !slices.Contains(is, one) && len(is) < mostAsks {
			is = append(is, one)
		}
	}
	return is
}

// Door is where a person signs in for a service. Nothing was sent to find it, and a page shows it before anything is.
type Door struct {
	Service   string // as the service names itself. What comes of a sign-in is for it alone
	Issuer    string // who signs people in
	Authorize string // where the browser goes
	Token     string // where a code and a renewal go
	Register  string // where a program makes itself known, "" where that is not possible
	Revoke    string // where a key is ended, "" where that is not possible
	Scopes    []string
	Shows     []string // how a program can show its secret
	Document  bool     // it takes the address of a document for a program
	Says      bool     // it names itself on the way back
}

// Host is where the person signs in, with its port where that is not the usual one.
func (d Door) Host() string { return hostOf(d.Authorize) }

// Goes are the addresses to which Agenity itself sends something.
func (d Door) Goes() (all []string) {
	for _, at := range []string{d.Token, d.Register, d.Revoke} {
		if at != "" {
			all = append(all, at)
		}
	}
	return all
}

// Besides are the hosts of Goes at which nobody signs in.
func (d Door) Besides() (all []string) {
	for _, at := range d.Goes() {
		if host := hostOf(at); host != d.Host() && !slices.Contains(all, host) {
			all = append(all, host)
		}
	}
	return all
}

// And is the same door for somebody who wants to be allowed more.
func (d Door) And(more []string) Door {
	d.Scopes = scopes(append(slices.Clone(d.Scopes), more...))
	return d
}

// Stands is another one as soon as anything here is another. A page sends it back with the click.
func (d Door) Stands() string {
	b, _ := json.Marshal(d)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:12])
}

// Find finds the door of a service at this address, of which a person has said that Agenity may call it.
func (w Way) Find(ctx context.Context, service string, asks Asks) (*Door, error) {
	at, err := url.Parse(service)
	if err != nil || at.Host == "" {
		return nil, ErrNone
	}
	if !asks.Bearer {
		return nil, ErrNone
	}
	near := w.Where(ctx, at.Hostname()) == Here // one that is outside too could say so of itself
	is, err := w.service(ctx, at, asks.Metadata)
	if err != nil {
		return nil, err
	}
	d := &Door{Service: is.Resource, Scopes: asks.Scopes}
	if len(d.Scopes) == 0 {
		d.Scopes = scopes(is.Scopes)
	}
	if len(is.By) == 0 {
		return nil, No(at.Host + " does not say where one signs in.")
	}
	d.Issuer = is.By[0]
	if err := w.may(ctx, at, near, d.Issuer); err != nil {
		return nil, err
	}
	if err := w.issuer(ctx, d); err != nil {
		return nil, err
	}
	for _, one := range []string{d.Authorize, d.Token, d.Register, d.Revoke} {
		if one == "" {
			continue
		}
		if err := w.may(ctx, at, near, one); err != nil {
			return nil, err
		}
	}
	// Who signs people in does that at home. Another one's page would ask for an account there, and the key would go to who named it.
	if who, page := hostOf(d.Issuer), d.Host(); site(d.Issuer) != site(d.Authorize) {
		return nil, No(who + " sends you to " + page + " to sign in, and that is not its own address. " + who + " could get a key to your account at " + page + ". Agenity does not sign in there.")
	}
	return d, nil
}

// site is the domain that somebody has registered for this address, and where there is none its host with the port.
func site(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	host := strings.ToLower(strings.TrimRight(u.Hostname(), "."))
	if _, err := netip.ParseAddr(host); err != nil {
		if is, err := publicsuffix.EffectiveTLDPlusOne(host); err == nil {
			return is
		}
	}
	return hostOf(address)
}

// says is what a service says about itself (RFC 9728).
type says struct {
	Resource string   `json:"resource"`
	By       []string `json:"authorization_servers"`
	Scopes   []string `json:"scopes_supported"`
}

// service reads what the service at says about itself. It says that at its own host, and about itself.
func (w Way) service(ctx context.Context, at *url.URL, named string) (is says, err error) {
	var tries []string
	if named != "" {
		to, err := url.Parse(named)
		if err != nil || origin(to) != origin(at) || to.User != nil {
			return is, No(at.Host + " names another host for what it says about itself. Agenity does not go there.")
		}
		tries = []string{named}
	} else {
		root := url.URL{Scheme: at.Scheme, Host: at.Host, Path: "/.well-known/oauth-protected-resource"}
		if p := strings.TrimRight(at.EscapedPath(), "/"); p != "" {
			tries = append(tries, root.String()+p)
		}
		tries = append(tries, root.String())
	}
	found := false
	for _, one := range tries {
		if found, err = w.reads(ctx, one, &is); err != nil || found {
			break
		}
	}
	if err != nil {
		return is, err
	}
	if !found {
		return is, ErrNone
	}
	to, err := url.Parse(is.Resource)
	if err != nil || origin(to) != origin(at) || to.User != nil || to.Fragment != "" || !within(to.Path, at.Path) {
		return is, No(at.Host + " describes the sign-in of another service, and not its own.")
	}
	return is, nil
}

// within says whether the service at this path is the one that names itself by the first, or a part of it.
func within(names, is string) bool {
	names, is = strings.TrimRight(path.Clean("/"+names), "/"), strings.TrimRight(path.Clean("/"+is), "/")
	return is == names || strings.HasPrefix(is, names+"/")
}

// issuer reads what the one who signs people in says about itself (RFC 8414, or OpenID Connect), and it has to be the one that was asked.
func (w Way) issuer(ctx context.Context, d *Door) error {
	at, err := url.Parse(d.Issuer)
	if err != nil || at.RawQuery != "" {
		return No("The service names no address at which one signs in.")
	}
	root, below := at.Scheme+"://"+at.Host, strings.TrimRight(at.EscapedPath(), "/")
	tries := []string{root + "/.well-known/oauth-authorization-server" + below, root + "/.well-known/openid-configuration" + below}
	if below != "" {
		tries = append(tries, root+below+"/.well-known/openid-configuration")
	}
	var is struct {
		Issuer    string   `json:"issuer"`
		Authorize string   `json:"authorization_endpoint"`
		Token     string   `json:"token_endpoint"`
		Register  string   `json:"registration_endpoint"`
		Revoke    string   `json:"revocation_endpoint"`
		Scopes    []string `json:"scopes_supported"`
		Answers   []string `json:"response_types_supported"`
		Grants    []string `json:"grant_types_supported"`
		PKCE      []string `json:"code_challenge_methods_supported"`
		Shows     []string `json:"token_endpoint_auth_methods_supported"`
		Document  bool     `json:"client_id_metadata_document_supported"`
		Says      bool     `json:"authorization_response_iss_parameter_supported"`
	}
	found := false
	for _, one := range tries {
		if found, err = w.reads(ctx, one, &is); err != nil {
			return err
		} else if found {
			break
		}
	}
	lacks := func(all []string, one string) bool { return len(all) > 0 && !slices.Contains(all, one) }
	switch {
	case !found:
		return No(at.Host + " does not say how one signs in there.")
	case strings.TrimRight(is.Issuer, "/") != strings.TrimRight(d.Issuer, "/"):
		return No(at.Host + " answers in the name of somebody else. Agenity does not sign in there.")
	case is.Authorize == "" || is.Token == "" || lacks(is.Answers, "code") || lacks(is.Grants, "authorization_code"):
		return No(at.Host + " has no sign-in for a program like Agenity.")
	case !slices.Contains(is.PKCE, "S256"):
		return No(at.Host + " does not protect a sign-in as it has to (PKCE with S256). Agenity does not sign in there.")
	}
	d.Issuer, d.Authorize, d.Token, d.Register, d.Revoke = is.Issuer, is.Authorize, is.Token, is.Register, is.Revoke
	d.Shows, d.Document, d.Says = is.Shows, is.Document, is.Says
	if len(d.Scopes) > 0 && slices.Contains(is.Scopes, stays) { // without it some give nothing that renews a sign-in
		d.Scopes = scopes(append(slices.Clone(d.Scopes), stays))
	}
	return nil
}

// stays is what OpenID Connect calls that a sign-in goes on when the person is not there.
const stays = "offline_access"

// may says why Agenity does not go to an address that the service at has named, nil when it does. near: the service is in the network here
// itself, and a person has typed that. One that is outside too may name itself, for there Agenity goes anyway.
func (w Way) may(ctx context.Context, at *url.URL, near bool, address string) error {
	to, err := url.Parse(address)
	if err != nil || to.Hostname() == "" || to.User != nil || to.Fragment != "" || len(address) > 2000 || strings.ContainsFunc(to.Host, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return No("The service names something for the sign-in that is no address.")
	}
	is := w.Where(ctx, to.Hostname())
	switch {
	case is == Never, is == Here && !near, is == Both && !near && origin(to) != origin(at):
		return No("The service names an address in the network here for the sign-in. Agenity does not go there.")
	case to.Scheme == "https", to.Scheme == "http" && at.Scheme == "http" && is == Here:
		return nil
	}
	return No("The way to " + to.Host + " is not encrypted. Agenity does not sign in there.")
}

// reads reads one document. found is false where there is none.
func (w Way) reads(ctx context.Context, address string, into any) (found bool, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return false, No("The service names something for the sign-in that is no address.")
	}
	req.Header.Set("Accept", "application/json")
	status, b, err := w.asks(req)
	switch {
	case err != nil:
		return false, err
	case status >= 500:
		return false, silent(req)
	case status != http.StatusOK:
		return false, nil
	}
	return json.Unmarshal(b, into) == nil, nil // a page for people is no answer either
}

// Silent is that somebody did not answer. What they would have said nobody knows, so nothing ends with it.
type Silent struct{ Host string }

func (s Silent) Error() string { return s.Host + " does not answer." }

func silent(r *http.Request) error { return Silent{r.URL.Host} }

// asks sends one question and reads its answer.
func (w Way) asks(req *http.Request) (status int, body []byte, err error) {
	ctx, cancel := context.WithTimeout(req.Context(), patience)
	defer cancel()
	a, err := w.Client(req.URL.String()).Do(req.WithContext(ctx))
	if err != nil { // its words can have the address in them
		return 0, nil, silent(req)
	}
	defer a.Body.Close()
	body, err = io.ReadAll(io.LimitReader(a.Body, most+1))
	switch {
	case err != nil:
		return 0, nil, silent(req)
	case len(body) > most:
		return 0, nil, No(req.URL.Host + " says more about its sign-in than Agenity reads.")
	}
	return a.StatusCode, body, nil
}

func hostOf(address string) string {
	u, err := url.Parse(address)
	if err != nil {
		return ""
	}
	return strings.TrimSuffix(strings.ToLower(u.Host), ":443")
}

func origin(u *url.URL) string { return u.Scheme + "://" + hostOf(u.String()) }
