// Package microsoft is OneDrive and SharePoint as a place of documents, for Agenity (docs/adr/0050, 0097).
//
// It is the only place that knows Microsoft's words: tenants, scopes, drive items, facets, delta links and the numbers of errors. What is a
// fact about the connector stands in connector.yaml beside this file.
// What it relies on was read in Microsoft's documentation, which the decision record names page by page.
package microsoft

import (
	"cmp"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/sources/port"
	"github.com/agenity-org/agenity/internal/wayout"
)

//go:embed connector.yaml
var file []byte

func init() { port.Register(file, opens) }

// opens is the service where a house has it. The two addresses are for a national cloud of Microsoft.
func opens(version string) (port.Kind, error) {
	return New(os.Getenv("CHEPHERD_MICROSOFT_LOGIN"), os.Getenv("CHEPHERD_MICROSOFT_GRAPH"), version)
}

// Name is the kind, as connections have it. It is the id in connector.yaml.
const Name = "microsoft"

// Client and Tenant are the registration that a release carries, set when it is built:
//
//	-ldflags "-X github.com/agenity-org/agenity/connectors/microsoft.Client=... -X ....Tenant=..."
//
// Or a house sets it where Agenity runs. Without one, whoever runs this Agenity types in their own. Neither is a secret.
var Client, Tenant string

// Microsoft is the service at its addresses.
type Microsoft struct {
	Login string // where people sign in
	Graph string // where their files are asked for
	Agent string // the name and version of this program, by which Microsoft knows whose requests it gets
	HTTP  *http.Client
	now   func() time.Time
}

var _ port.Kind = (*Microsoft)(nil)

// New is the service at the two addresses. "" is the one of the public cloud.
func New(login, graph, version string) (*Microsoft, error) {
	m := &Microsoft{Login: "https://login.microsoftonline.com", Graph: "https://graph.microsoft.com/v1.0", Agent: "NONISV|Agenity|Agenity/" + version, now: time.Now}
	for _, a := range []struct {
		to    *string
		given string
	}{{&m.Login, login}, {&m.Graph, graph}} {
		if a.given == "" {
			continue
		}
		u, err := url.Parse(a.given)
		if err != nil || u.Host == "" || u.Scheme != "https" && !(u.Scheme == "http" && here(u.Hostname())) {
			return nil, fmt.Errorf("%q is no address with https", a.given)
		}
		*a.to = strings.TrimRight(a.given, "/")
	}
	// It follows nobody: a file lies at an address that must not get the token.
	m.HTTP = &http.Client{Transport: wayout.For(Name, m.names), Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return m, nil
}

// filesLie are the domains at which Microsoft keeps the files of OneDrive and SharePoint, in its public cloud and in those of
// states (docs/adr/0091). Graph sends whoever asks for the content of a file to a host there.
var filesLie = []string{
	"sharepoint.com", "microsoftpersonalcontent.com", "files.1drv.com", "onedrive.live.com", "storage.live.com", "livefilestore.com",
	"sharepoint.us", "sharepoint-mil.us", "sharepoint.cn",
}

// names says whether a host is one of the service. Any other that Graph sends to is called directly, as ever.
func (m *Microsoft) names(host string) bool {
	for _, at := range []string{m.Login, m.Graph} {
		if u, err := url.Parse(at); err == nil && strings.EqualFold(u.Hostname(), host) {
			return true
		}
	}
	return slices.ContainsFunc(filesLie, func(domain string) bool { return host == domain || strings.HasSuffix(host, "."+domain) })
}

func here(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }

// At implements port.Kind.
func (m *Microsoft) At() string { return m.Login }

// Abilities implements port.Kind.
func (m *Microsoft) Abilities() port.Abilities {
	return port.Abilities{Registers: true, Sites: true}
}

// Carried implements port.Kind.
func (m *Microsoft) Carried() port.Registration {
	return port.Registration{Client: cmp.Or(os.Getenv("CHEPHERD_MICROSOFT_CLIENT"), Client), Tenant: cmp.Or(os.Getenv("CHEPHERD_MICROSOFT_TENANT"), Tenant)}
}

// What Microsoft gives a program and a house as their numbers, and the name of a domain that it takes for the latter.
var (
	guid   = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)
	tenant = regexp.MustCompile(`^([a-zA-Z0-9-]+\.)+[a-zA-Z]{2,}$|^(common|organizations|consumers)$`)
)

// Checks implements port.Kind. Both become a part of an address.
func (m *Microsoft) Checks(r port.Registration) (field, why string) {
	switch {
	case r.Client != "" && !guid.MatchString(r.Client):
		return "client", "The ID of the application has 32 letters and digits with four dashes between them."
	case r.Tenant != "" && !guid.MatchString(r.Tenant) && !tenant.MatchString(r.Tenant):
		return "tenant", "The ID of the directory looks like the one of the application, or it is the name of your domain."
	}
	return "", ""
}

// Page implements port.Kind.
func (m *Microsoft) Page(back string) port.Page {
	steps := func(sites string) []port.Step {
		all := []port.Step{{Does: "Open Microsoft Entra, “App registrations”, and make a new one. Any name will do."}}
		if back != "" {
			all = append(all, port.Step{Does: "Under “Authentication”, add the platform “Mobile and desktop applications” with this address:", Code: back})
		}
		return append(all,
			port.Step{Does: "Under “Authentication”, set “Allow public client flows” to “Yes”. Then a sign-in with a code works."},
			port.Step{Does: "Under “API permissions”, add these of Microsoft Graph, all of them “delegated”: Files.Read, " + sites + ", offline_access, openid and profile."},
			port.Step{Does: "Enter the two IDs of its overview here. It needs no secret."})
	}
	return port.Page{
		Permissions: "https://myapps.microsoft.com",
		Registers:   "https://entra.microsoft.com/#view/Microsoft_AAD_RegisteredApps/ApplicationsListBlade",
		Client:      port.Typed{Name: "Application (client) ID"},
		Tenant:      port.Typed{Name: "Directory (tenant) ID", Why: "Or a domain of your organization. Empty: people of every organization can sign in, if the application allows it."},
		Some:        steps("Sites.Selected"), All: steps("Sites.Read.All"),
	}
}

// scopes are the smallest rights with which it can be done.
func scopes(a port.Ask) string {
	all := "openid profile offline_access Files.Read"
	switch {
	case a.Sites && a.All:
		all += " Sites.Read.All"
	case a.Sites:
		all += " Sites.Selected"
	}
	return all
}

func (m *Microsoft) at(a port.Ask, what string) string {
	tenant := a.Tenant
	if tenant == "" {
		tenant = "common"
	}
	return m.Login + "/" + url.PathEscape(tenant) + "/oauth2/v2.0/" + what
}

// Browser implements port.Kind.
func (m *Microsoft) Browser(a port.Ask, back, state, verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return m.at(a, "authorize") + "?" + url.Values{
		"client_id": {a.Client}, "response_type": {"code"}, "response_mode": {"query"}, "redirect_uri": {back}, "scope": {scopes(a)}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "prompt": {"select_account"},
	}.Encode()
}

// Redeem implements port.Kind.
func (m *Microsoft) Redeem(ctx context.Context, a port.Ask, back, code, verifier string) (*port.Grant, error) {
	return m.token(ctx, a, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {back}, "code_verifier": {verifier}}, true)
}

// Renew implements port.Kind.
func (m *Microsoft) Renew(ctx context.Context, a port.Ask, renewal string) (*port.Grant, error) {
	return m.token(ctx, a, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {renewal}}, false)
}

// Code implements port.Kind.
func (m *Microsoft) Code(ctx context.Context, a port.Ask) (*port.Code, error) {
	var is struct {
		Device  string `json:"device_code"`
		User    string `json:"user_code"`
		At      string `json:"verification_uri"`
		Expires int    `json:"expires_in"`
		Every   int    `json:"interval"`
	}
	if err := m.form(ctx, m.at(a, "devicecode"), url.Values{"client_id": {a.Client}, "scope": {scopes(a)}}, &is); err != nil {
		return nil, err
	}
	if u, err := url.Parse(is.At); err != nil || u.Scheme != "https" && !here(u.Hostname()) || is.Device == "" || is.User == "" { // the page makes a link of it
		return nil, &port.Trouble{State: port.Silent, Says: "it gave no code"}
	}
	return &port.Code{Device: is.Device, User: is.User, At: is.At, Every: time.Duration(max(is.Every, 1)) * time.Second, Ends: m.now().Add(time.Duration(is.Expires) * time.Second)}, nil
}

// Poll implements port.Kind.
func (m *Microsoft) Poll(ctx context.Context, a port.Ask, c *port.Code) (*port.Grant, error) {
	if !m.now().Before(c.Ends) {
		return nil, port.ErrLate
	}
	return m.token(ctx, a, url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {c.Device}}, true)
}

func (m *Microsoft) token(ctx context.Context, a port.Ask, v url.Values, first bool) (*port.Grant, error) {
	var is struct {
		Access  string `json:"access_token"`
		Renewal string `json:"refresh_token"`
		Expires int    `json:"expires_in"`
		ID      string `json:"id_token"`
	}
	v.Set("client_id", a.Client)
	v.Set("scope", scopes(a))
	if err := m.form(ctx, m.at(a, "token"), v, &is); err != nil {
		return nil, err
	}
	if is.Access == "" || is.Renewal == "" {
		return nil, &port.Trouble{State: port.Silent, Says: "its answer has no sign-in that can be renewed"}
	}
	g := &port.Grant{Access: is.Access, Renewal: is.Renewal, Ends: m.now().Add(time.Duration(is.Expires) * time.Second)}
	if first {
		var err error
		if g.Account, err = accountOf(is.ID, a.Client); err != nil {
			return nil, err
		}
	}
	return g, nil
}

// accountOf reads who signed in. The token came straight from Microsoft over TLS, so it needs no look at its signature
// (OpenID Connect Core 3.1.3.7, 6). It is the only one that is made for this program; an access token is for Graph, and nobody reads it here.
func accountOf(token, client string) (a port.Account, err error) {
	bad := &port.Trouble{State: port.Silent, Says: "it did not say who signed in"}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return a, bad
	}
	body, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return a, bad
	}
	var is struct{ Aud, Tid, Oid, Sub, Name, Preferred_username string } //nolint:revive // the name in the token
	if json.Unmarshal(body, &is) != nil || is.Aud != client || is.Oid+is.Sub == "" {
		return a, bad
	}
	key := is.Oid
	if key == "" {
		key = is.Sub
	}
	name := is.Preferred_username
	if name == "" {
		name = is.Name
	}
	return port.Account{Key: is.Tid + "/" + key, Name: name}, nil
}

// form sends a form and reads the answer, or the trouble that the service names.
func (m *Microsoft) form(ctx context.Context, at string, v url.Values, into any) error {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, at, strings.NewReader(v.Encode()))
	if err != nil {
		return err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("User-Agent", m.Agent)
	answer, err := m.HTTP.Do(r)
	if err != nil {
		return silent(err)
	}
	defer answer.Body.Close()
	body, err := io.ReadAll(io.LimitReader(answer.Body, 1<<20))
	if err != nil {
		return silent(err)
	}
	if answer.StatusCode == http.StatusOK {
		if json.Unmarshal(body, into) != nil {
			return &port.Trouble{State: port.Silent, Says: "its answer to a sign-in cannot be read"}
		}
		return nil
	}
	if t := busy(answer.StatusCode, answer.Header, m.now()); t != nil {
		return t
	}
	var no struct {
		Error       string `json:"error"`
		Description string `json:"error_description"`
		Codes       []int  `json:"error_codes"`
	}
	_ = json.Unmarshal(body, &no) // one without words has a status
	return said(no.Error, no.Description, no.Codes...)
}

// Said implements port.Kind. The browser brings the same words back as an answer has.
func (m *Microsoft) Said(code, description string) error { return said(code, description) }

// said is the trouble that an answer of the sign-in service stands for.
func said(code, description string, numbers ...int) error {
	has := func(number int) bool {
		for _, n := range numbers {
			if n == number {
				return true
			}
		}
		return strings.Contains(description, fmt.Sprintf("AADSTS%d", number))
	}
	t := &port.Trouble{State: port.Silent, Says: code}
	for _, n := range numbers {
		t.Says += fmt.Sprintf(" AADSTS%d", n)
	}
	switch {
	case code == "authorization_pending":
		return port.ErrNotYet
	case code == "slow_down":
		return port.ErrNotYet
	case code == "expired_token", code == "bad_verification_code":
		return port.ErrLate
	case has(90094), has(90093), has(65001), code == "consent_required": // nobody has allowed it, or only an administrator can
		t.State = port.Admin
	case code == "access_denied", code == "authorization_declined":
		t.State = port.Refused
	case code == "invalid_client", code == "unauthorized_client", code == "invalid_request", code == "invalid_scope", has(700016), has(50011), has(7000218), has(90002):
		t.State = port.Registered
	case code == "invalid_grant", code == "interaction_required", code == "login_required":
		t.State = port.SignedOut
	}
	return t
}

// busy reads whether the service asks to wait, and until when.
func busy(status int, h http.Header, now time.Time) error {
	if status != http.StatusTooManyRequests && status != http.StatusServiceUnavailable {
		return nil
	}
	wait, err := time.ParseDuration(h.Get("Retry-After") + "s")
	if err != nil || wait <= 0 {
		wait = time.Minute // it named no time. Asking at once makes it longer.
	}
	return &port.Trouble{State: port.Busy, Until: now.Add(min(wait, 24*time.Hour)), Says: fmt.Sprint(status)}
}

// silent is an error of the line. The address in it can have a token of a file, so it is left out.
func silent(err error) error {
	if u, is := err.(*url.Error); is { //nolint:errorlint // the client wraps it exactly once
		err = u.Err
	}
	return &port.Trouble{State: port.Silent, Says: err.Error()}
}
