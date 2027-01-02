package discovery

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/agenity-org/agenity/internal/forge"
)

// At some hosts a person can sign in instead of making a token there: OAuth 2,
// authorization code with PKCE (RFC 6749 and 7636). The code that comes back through the
// browser is of no use without the verifier, which stays in the daemon.

// ErrSignInEnded is the refusal of a git host that does not change when it is asked again:
// the person has to sign in once more.
var ErrSignInEnded = errors.New("the git host does not accept this sign-in")

// Client is Agenity as a git host knows it.
type Client struct {
	Kind    Kind
	Address string // of the host
	ID      string
	Secret  string // "" for a public client
	Back    string // where the host sends the browser when the person has agreed
}

// Pair is what a sign-in brings: a token as others are, only short, and one that renews it.
type Pair struct {
	Token, Refresh string
	Ends           time.Time // of the token, zero when it does not end
}

// signIn is how one signs in at such a host: its pages, and what Agenity asks for, as a token that a person makes for it.
func signIn(kind Kind) forge.SignIn {
	if e, _ := forge.Of(kind); e.SignIn != nil {
		return *e.SignIn
	}
	return forge.SignIn{}
}

// CanSignIn says whether Agenity knows how one signs in at such a host.
func CanSignIn(kind Kind) bool { return signIn(kind).Consent != "" }

// NewVerifier makes the secret half of one sign-in.
func NewVerifier() string { return rand.Text() + rand.Text() } // PKCE wants 43 characters or more

// Consent is the page at which the host asks the person whether they agree.
func (c Client) Consent(state, verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return Home(c.Kind, c.Address) + signIn(c.Kind).Consent + "?" + url.Values{
		"response_type":         {"code"},
		"client_id":             {c.ID},
		"redirect_uri":          {c.Back},
		"scope":                 {signIn(c.Kind).Scopes},
		"state":                 {state},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}.Encode()
}

// Exchange turns the code of a consent into the tokens.
func (c Client) Exchange(code, verifier string) (Pair, error) {
	return c.ask(url.Values{"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}})
}

// Renew gets a new pair. Most hosts accept a refresh token once only, so the new pair has to
// be stored before it is used.
func (c Client) Renew(refresh string) (Pair, error) {
	p, err := c.ask(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refresh}})
	p.Refresh = cmp.Or(p.Refresh, refresh)
	return p, err
}

// ask has no context of a caller: the host may have used up the old token already when the
// caller goes away.
func (c Client) ask(form url.Values) (Pair, error) {
	form.Set("client_id", c.ID)
	form.Set("redirect_uri", c.Back)
	if c.Secret != "" {
		form.Set("client_secret", c.Secret)
	}
	req, err := http.NewRequest(http.MethodPost, Home(c.Kind, c.Address)+signIn(c.Kind).Token, strings.NewReader(form.Encode()))
	if err != nil {
		return Pair{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	began := time.Now()
	resp, err := NewClient().Do(req)
	if err != nil {
		return Pair{}, err
	}
	defer resp.Body.Close()
	var said struct {
		Token   string `json:"access_token"`
		Refresh string `json:"refresh_token"`
		Seconds int64  `json:"expires_in"`
		Error   string `json:"error"`
		Words   string `json:"error_description"`
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&said)
	switch {
	case resp.StatusCode/100 == 4 && (said.Error == "invalid_grant" || said.Error == "unauthorized_client"): // one of them has the second word
		return Pair{}, fmt.Errorf("%w: %s: %q", ErrSignInEnded, said.Error, said.Words)
	case resp.StatusCode != http.StatusOK:
		return Pair{}, &HTTPError{Kind: c.Kind, Status: resp.StatusCode, Path: req.URL.Path, Said: fmt.Sprintf("%s: %q", said.Error, said.Words)}
	case err != nil || said.Token == "":
		return Pair{}, fmt.Errorf("%w: it has no token", ErrNoAnswer)
	}
	p := Pair{Token: said.Token, Refresh: said.Refresh}
	if said.Seconds > 0 {
		p.Ends = began.Add(time.Duration(said.Seconds) * time.Second).UTC().Truncate(time.Second)
	}
	return p, nil
}
