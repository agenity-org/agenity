// Package microsoft is OneDrive and SharePoint as a source of documents (docs/adr/0050).
//
// It is the only place that knows Microsoft's words: tenants, scopes, drive items, facets, delta links and the numbers of errors.
// What it relies on was read in Microsoft's documentation, which the decision record names page by page.
package microsoft

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/sources"
	"github.com/agenity-org/agenity/internal/wayout"
)

// Name is the kind, as connections have it.
const Name = "microsoft"

// Client and Tenant are the registration that a release carries, set when it is built. Without one, whoever runs
// this Agenity types in their own.
var Client, Tenant string

// Microsoft is the service at its addresses.
type Microsoft struct {
	Login string // where people sign in
	Graph string // where their files are asked for
	Agent string // the name and version of this program, by which Microsoft knows whose requests it gets
	HTTP  *http.Client
	now   func() time.Time
}

var _ sources.Kind = (*Microsoft)(nil)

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

// At implements sources.Kind.
func (m *Microsoft) At() string { return m.Login }

// Abilities implements sources.Kind.
func (m *Microsoft) Abilities() sources.Abilities {
	return sources.Abilities{Registers: true, Sites: true}
}

// scopes are the smallest rights with which it can be done.
func scopes(a sources.Ask) string {
	all := "openid profile offline_access Files.Read"
	switch {
	case a.Sites && a.All:
		all += " Sites.Read.All"
	case a.Sites:
		all += " Sites.Selected"
	}
	return all
}

func (m *Microsoft) at(a sources.Ask, what string) string {
	tenant := a.Tenant
	if tenant == "" {
		tenant = "common"
	}
	return m.Login + "/" + url.PathEscape(tenant) + "/oauth2/v2.0/" + what
}

// Browser implements sources.Kind.
func (m *Microsoft) Browser(a sources.Ask, back, state, verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return m.at(a, "authorize") + "?" + url.Values{
		"client_id": {a.Client}, "response_type": {"code"}, "response_mode": {"query"}, "redirect_uri": {back}, "scope": {scopes(a)}, "state": {state},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"}, "prompt": {"select_account"},
	}.Encode()
}

// Redeem implements sources.Kind.
func (m *Microsoft) Redeem(ctx context.Context, a sources.Ask, back, code, verifier string) (*sources.Grant, error) {
	return m.token(ctx, a, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {back}, "code_verifier": {verifier}}, true)
}

// Renew implements sources.Kind.
func (m *Microsoft) Renew(ctx context.Context, a sources.Ask, renewal string) (*sources.Grant, error) {
	return m.token(ctx, a, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {renewal}}, false)
}

// Code implements sources.Kind.
func (m *Microsoft) Code(ctx context.Context, a sources.Ask) (*sources.Code, error) {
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
		return nil, &sources.Trouble{State: sources.Silent, Says: "it gave no code"}
	}
	return &sources.Code{Device: is.Device, User: is.User, At: is.At, Every: time.Duration(max(is.Every, 1)) * time.Second, Ends: m.now().Add(time.Duration(is.Expires) * time.Second)}, nil
}

// Poll implements sources.Kind.
func (m *Microsoft) Poll(ctx context.Context, a sources.Ask, c *sources.Code) (*sources.Grant, error) {
	if !m.now().Before(c.Ends) {
		return nil, sources.ErrLate
	}
	return m.token(ctx, a, url.Values{"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}, "device_code": {c.Device}}, true)
}

func (m *Microsoft) token(ctx context.Context, a sources.Ask, v url.Values, first bool) (*sources.Grant, error) {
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
		return nil, &sources.Trouble{State: sources.Silent, Says: "its answer has no sign-in that can be renewed"}
	}
	g := &sources.Grant{Access: is.Access, Renewal: is.Renewal, Ends: m.now().Add(time.Duration(is.Expires) * time.Second)}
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
func accountOf(token, client string) (a sources.Account, err error) {
	bad := &sources.Trouble{State: sources.Silent, Says: "it did not say who signed in"}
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
	return sources.Account{Key: is.Tid + "/" + key, Name: name}, nil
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
			return &sources.Trouble{State: sources.Silent, Says: "its answer to a sign-in cannot be read"}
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
	return Said(no.Error, no.Description, no.Codes...)
}

// Said is the trouble that an answer of the sign-in service stands for. The browser brings the same words back.
func Said(code, description string, numbers ...int) error {
	has := func(number int) bool {
		for _, n := range numbers {
			if n == number {
				return true
			}
		}
		return strings.Contains(description, fmt.Sprintf("AADSTS%d", number))
	}
	t := &sources.Trouble{State: sources.Silent, Says: code}
	for _, n := range numbers {
		t.Says += fmt.Sprintf(" AADSTS%d", n)
	}
	switch {
	case code == "authorization_pending":
		return sources.ErrNotYet
	case code == "slow_down":
		return sources.ErrNotYet
	case code == "expired_token", code == "bad_verification_code":
		return sources.ErrLate
	case has(90094), has(90093), has(65001), code == "consent_required": // nobody has allowed it, or only an administrator can
		t.State = sources.Admin
	case code == "access_denied", code == "authorization_declined":
		t.State = sources.Refused
	case code == "invalid_client", code == "unauthorized_client", code == "invalid_request", code == "invalid_scope", has(700016), has(50011), has(7000218), has(90002):
		t.State = sources.Registered
	case code == "invalid_grant", code == "interaction_required", code == "login_required":
		t.State = sources.SignedOut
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
	return &sources.Trouble{State: sources.Busy, Until: now.Add(min(wait, 24*time.Hour)), Says: fmt.Sprint(status)}
}

// silent is an error of the line. The address in it can have a token of a file, so it is left out.
func silent(err error) error {
	if u, is := err.(*url.Error); is { //nolint:errorlint // the client wraps it exactly once
		err = u.Err
	}
	return &sources.Trouble{State: sources.Silent, Says: err.Error()}
}
