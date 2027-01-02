package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Where no gate stands in front, Agenity itself is the client of a sign-in service (docs/adr/0084): authorization code with PKCE,
// and a renewal by refresh token. What the service says about somebody goes through the one check that there is, Validate.

// ErrRefused is when the service itself says no: to a code, or to going on with a sign-in.
var ErrRefused = errors.New("the sign-in service says no")

// ErrNotBegun is a way back that does not belong to the sign-in that this browser has begun.
var ErrNotBegun = errors.New("this is not the sign-in that began in this browser")

// RenewAtLatest is how long what a service has said counts before it is asked again.
const RenewAtLatest = 15 * time.Minute

// Kept is something secret that is kept elsewhere. It is asked for with the address to which the very next call goes, and whoever keeps it
// may say no to that address.
type Kept func(at string) (string, error)

// Registration is as whom Agenity comes to a service, and where the service sends the browser back to.
type Registration struct {
	Issuer string
	Client string
	Secret Kept // nil for a client that has none
	Back   string
	Scopes []string          // beside openid, profile and email
	With   map[string]string // what this service wants to hear besides, when somebody is sent there
	Way    http.RoundTripper // to the service, nil for the usual one
}

// Client signs people in at one service.
type Client struct {
	as    Registration
	check *OIDCProvider

	mu   sync.Mutex // held while the service is asked where its doors are: everybody else waits for that answer
	is   doors
	no   error
	till time.Time // so long that answer counts
}

// Begun is what Agenity keeps of a sign-in until the browser comes back. It is for that browser alone.
type Begun struct {
	State, Nonce, Verifier string
}

// Signed is what the service has said.
type Signed struct {
	Who     *Identity // nil: it goes on, and the service has said nothing new about them
	Refresh string    // with which it is asked again, "" when there is none, or when the one from before goes on
	Until   time.Time // so long it counts when nobody asks again
	From    string    // the address that has said it
}

// taken are the words of the question that no file of a connector can set.
var taken = []string{"response_type", "response_mode", "client_id", "client_secret", "redirect_uri", "scope", "state", "nonce", "code_challenge", "code_challenge_method", "request", "request_uri"}

// NewClient makes one. It asks the service nothing yet.
func NewClient(as Registration) (*Client, error) {
	if as.Client == "" || as.Back == "" {
		return nil, errors.New("a sign-in needs the name of a client, and an address to come back to")
	}
	if err := safeAddress(as.Issuer, false); err != nil {
		return nil, err
	}
	if err := safeAddress(as.Back, false); err != nil {
		return nil, err
	}
	for name := range as.With {
		if slices.Contains(taken, name) {
			return nil, fmt.Errorf("%s is for Agenity to say", name)
		}
	}
	check, err := NewOIDCProvider(as.Issuer, as.Client, "")
	if err != nil {
		return nil, err
	}
	check.client.Transport = as.Way
	check.says, check.elsewhere = "The address of the sign-in", !onThisComputer(as.Issuer)
	return &Client{as: as, check: check}, nil
}

func (c *Client) doors(ctx context.Context) (doors, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if now := c.check.now(); now.Before(c.till) {
		return c.is, c.no
	}
	c.is, c.no = c.seeks(context.WithoutCancel(ctx)) // whoever began to ask may have left, and the others have not
	c.till = c.check.now().Add(10 * time.Minute)
	if c.no != nil { // anybody can begin a sign-in, and that is no way to ask a service as often as they like
		c.till = c.check.now().Add(3 * time.Second)
	}
	return c.is, c.no
}

func (c *Client) seeks(ctx context.Context) (doors, error) {
	is, err := c.check.discover(ctx)
	if err != nil {
		return is, fmt.Errorf("%w: %w", ErrIssuerAway, err)
	}
	asks, _, _ := strings.Cut(is.Asks, "?") // it may have a question of its own
	for _, one := range []string{asks, is.Gives} {
		if err := c.check.mayName(one); err != nil {
			return is, fmt.Errorf("the sign-in service names no good address: %w", err)
		}
	}
	return is, nil
}

// Begin is where the browser goes.
func (c *Client) Begin(ctx context.Context) (address string, one Begun, err error) {
	is, err := c.doors(ctx)
	if err != nil {
		return "", one, err
	}
	u, err := url.Parse(is.Asks)
	if err != nil {
		return "", one, err
	}
	one = Begun{State: unguessable(), Nonce: unguessable(), Verifier: unguessable()}
	sum := sha256.Sum256([]byte(one.Verifier))
	q := u.Query()
	for name, says := range c.as.With {
		q.Set(name, says)
	}
	q.Set("response_type", "code")
	q.Set("client_id", c.as.Client)
	q.Set("redirect_uri", c.as.Back)
	q.Set("scope", strings.Join(append([]string{"openid", "profile", "email"}, c.as.Scopes...), " "))
	q.Set("state", one.State)
	q.Set("nonce", one.Nonce)
	q.Set("code_challenge", base64.RawURLEncoding.EncodeToString(sum[:]))
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), one, nil
}

func unguessable() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails
	return base64.RawURLEncoding.EncodeToString(b)
}

func same(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// Finish takes what the browser has brought back to the sign-in that began in it.
func (c *Client) Finish(ctx context.Context, one Begun, back url.Values) (*Signed, error) {
	if !same(one.State, back.Get("state")) || one.Nonce == "" || one.Verifier == "" {
		return nil, ErrNotBegun
	}
	if iss := back.Get("iss"); iss != "" && iss != c.as.Issuer { // RFC 9207: another service has sent the browser
		return nil, ErrNotBegun
	}
	if no := back.Get("error"); no != "" {
		return nil, fmt.Errorf("%w: %s", ErrRefused, word(no))
	}
	if back.Get("code") == "" {
		return nil, fmt.Errorf("%w: it has sent no code", ErrRefused)
	}
	is, err := c.asks(ctx, url.Values{"grant_type": {"authorization_code"}, "code": {back.Get("code")}, "redirect_uri": {c.as.Back}, "code_verifier": {one.Verifier}}, nil)
	if err != nil {
		return nil, err
	}
	if is.Who == nil {
		return nil, fmt.Errorf("%w: the service has sent no ID token", ErrInvalidToken)
	}
	if !same(one.Nonce, is.Who.Says("nonce")) { // it was made for another sign-in
		return nil, fmt.Errorf("%w: it was made for another sign-in", ErrInvalidToken)
	}
	return is, nil
}

// Renew asks the service whether the sign-in of somebody goes on. After ErrIssuerAway what it said last still counts, and no
// longer than it has said then; when something comes with that error, it has the refresh token for the next time. Every other
// error says that it is over.
func (c *Client) Renew(ctx context.Context, refresh Kept, issuer, subject string) (*Signed, error) {
	if refresh == nil || issuer != c.as.Issuer {
		return nil, ErrRefused
	}
	is, err := c.asks(ctx, url.Values{"grant_type": {"refresh_token"}}, refresh)
	if errors.Is(err, ErrIssuerAway) && is != nil && is.Refresh != "" {
		return is, err
	}
	if err != nil {
		return nil, err
	}
	if is.Who != nil && is.Who.Subject != subject {
		return nil, fmt.Errorf("%w: it speaks of somebody else now", ErrRefused)
	}
	return is, nil
}

func (c *Client) asks(ctx context.Context, form url.Values, refresh Kept) (*Signed, error) {
	at, err := c.doors(ctx)
	if err != nil {
		return nil, err
	}
	secret := ""
	if refresh != nil {
		shows, err := refresh(at.Gives)
		if err != nil || shows == "" {
			return nil, fmt.Errorf("%w: there is nothing to ask it with (%v)", ErrRefused, err)
		}
		form.Set("refresh_token", shows)
	}
	if c.as.Secret != nil {
		if secret, err = c.as.Secret(at.Gives); err != nil {
			return nil, fmt.Errorf("the secret of the client: %w", err)
		}
	}
	basic := secret != "" && (len(at.Ways) == 0 || slices.Contains(at.Ways, "client_secret_basic"))
	if !basic {
		form.Set("client_id", c.as.Client)
		if secret != "" {
			form.Set("client_secret", secret)
		}
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, at.Gives, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "application/json")
	if basic {
		r.SetBasicAuth(url.QueryEscape(c.as.Client), url.QueryEscape(secret))
	}
	resp, err := c.check.client.Do(r)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrIssuerAway, plainly(err))
	}
	defer func() { _ = resp.Body.Close() }()
	var says struct {
		ID      string  `json:"id_token"`
		Refresh string  `json:"refresh_token"`
		Lasts   float64 `json:"expires_in"`
		Error   string  `json:"error"`
	}
	read := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&says)
	switch {
	case resp.StatusCode == http.StatusOK && read != nil:
		return nil, fmt.Errorf("%w: its answer cannot be read", ErrIssuerAway)
	case resp.StatusCode == http.StatusOK:
	case resp.StatusCode >= 500 || resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusRequestTimeout || resp.StatusCode < 400:
		return nil, fmt.Errorf("%w: it answers %d", ErrIssuerAway, resp.StatusCode)
	default:
		return nil, fmt.Errorf("%w: it answers %d %s", ErrRefused, resp.StatusCode, word(says.Error))
	}
	is := &Signed{Refresh: says.Refresh, Until: c.check.now().Add(RenewAtLatest), From: at.Gives}
	if says.ID != "" {
		if is.Who, err = c.check.Validate(ctx, says.ID); err != nil {
			return &Signed{Refresh: says.Refresh}, err // the one from before may count no more
		}
		is.Until = is.Who.Expiry
	} else if lasts := time.Duration(says.Lasts * float64(time.Second)); lasts > 0 && lasts < RenewAtLatest {
		is.Until = c.check.now().Add(lasts)
	}
	return is, nil
}

// word is one of the words of the protocol, such as invalid_grant. Whatever else a service or a browser brings stands in no log.
func word(says string) string {
	if len(says) > 60 || strings.ContainsFunc(says, func(c rune) bool { return (c < 'a' || c > 'z') && c != '_' }) {
		return "(something else)"
	}
	return says
}

// plainly is why a call did not arrive, without its address: it can have something in it that is nobody's business.
func plainly(err error) error {
	if u := (*url.Error)(nil); errors.As(err, &u) {
		return u.Err
	}
	return err
}
