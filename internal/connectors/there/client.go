package there

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// Client is as whom Agenity comes to a door.
type Client struct {
	ID     string
	Secret string    // "" for one that has none
	Shows  string    // how it shows its secret: none, basic or post
	Typed  bool      // a person has typed it
	Ends   time.Time // of the secret, zero for one that stays
}

const (
	none  = "none"
	basic = "client_secret_basic"
	post  = "client_secret_post"
)

// shows is how a secret goes to this door, in a way that Agenity knows.
func (d Door) shows(secret bool) string {
	if !secret {
		return none
	}
	if slices.Contains(d.Shows, post) && !slices.Contains(d.Shows, basic) {
		return post
	}
	return basic // what holds where a service says nothing
}

// TypedClient is the one that a person has got there themselves.
func (d Door) TypedClient(id, secret string) (Client, error) {
	id, secret = strings.TrimSpace(id), strings.TrimSpace(secret)
	if !plain(id) || secret != "" && !plain(secret) {
		return Client{}, No("That is no client ID of " + d.Host() + ".")
	}
	return Client{ID: id, Secret: secret, Shows: d.shows(secret != ""), Typed: true}, nil
}

// plain is a word that can stand in a header and in a form as it is.
func plain(s string) bool {
	return s != "" && len(s) <= mostKey && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r > '~' })
}

// Describes is Agenity as a program in the words of the protocol, for who signs in from back. id is the address of this document, "" in
// a registration.
func Describes(id, back string, shows string) map[string]any {
	is := map[string]any{
		"client_name": "Agenity", "redirect_uris": []string{back}, "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"}, "token_endpoint_auth_method": shows,
	}
	if strings.HasPrefix(back, "http://") { // OpenID Connect lets only such a program come back to the computer of a person
		is["application_type"] = "native"
	}
	if id != "" {
		is["client_id"] = id
	}
	return is
}

// Registers makes Agenity known there (RFC 7591).
func (w Way) Registers(ctx context.Context, d Door, back string) (c Client, err error) {
	shows := none
	if len(d.Shows) == 0 || !slices.Contains(d.Shows, none) {
		shows = d.shows(true)
	}
	as := Describes("", back, shows)
	as["client_name"] = "Agenity for " + hostOf(d.Service) // whoever is asked for a yes reads where the key will go
	if len(d.Scopes) > 0 {
		as["scope"] = strings.Join(d.Scopes, " ")
	}
	body, err := json.Marshal(as)
	if err != nil {
		return c, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.Register, bytes.NewReader(body))
	if err != nil {
		return c, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	status, b, err := w.asks(req)
	if err != nil {
		return c, err
	}
	var is struct {
		ID     string   `json:"client_id"`
		Secret string   `json:"client_secret"`
		Ends   int64    `json:"client_secret_expires_at"`
		Backs  []string `json:"redirect_uris"`
		Shows  string   `json:"token_endpoint_auth_method"`
	}
	switch {
	case status >= 500:
		return c, silent(req)
	case status/100 != 2 || json.Unmarshal(b, &is) != nil || !plain(is.ID) || is.Secret != "" && !plain(is.Secret):
		return c, No(req.URL.Host + " does not take Agenity as a program that people sign in with.")
	case len(is.Backs) > 0 && !slices.Equal(is.Backs, []string{back}):
		return c, No(req.URL.Host + " wants to send you to another address after the sign-in than to this Agenity. Nothing was signed in.")
	}
	c = Client{ID: is.ID, Secret: is.Secret, Shows: cmp.Or(is.Shows, shows)}
	switch {
	case c.Secret == "" && c.Shows != none && is.Shows != "", !slices.Contains([]string{none, basic, post}, c.Shows):
		return Client{}, No(req.URL.Host + " wants Agenity to show itself in a way that it does not know.")
	case c.Secret == "":
		c.Shows = none
	case is.Ends > 0:
		c.Ends = time.Unix(is.Ends, 0)
	}
	return c, nil
}

// Begun is a sign-in that is under way. Only the browser that began it may end it.
type Begun struct {
	Door            Door
	Client          Client
	Back            string
	State, Verifier string
}

// Begins gives the address to which the browser goes.
func (d Door) Begins(c Client, back string) (address string, one Begun, err error) {
	u, err := url.Parse(d.Authorize)
	if err != nil {
		return "", one, err
	}
	one = Begun{d, c, back, rand.Text(), rand.Text() + rand.Text()}
	sum := sha256.Sum256([]byte(one.Verifier))
	q := u.Query()
	for k, v := range map[string]string{
		"response_type": "code", "client_id": c.ID, "redirect_uri": back, "state": one.State, "resource": d.Service,
		"code_challenge": base64.RawURLEncoding.EncodeToString(sum[:]), "code_challenge_method": "S256",
	} {
		q.Set(k, v)
	}
	if len(d.Scopes) > 0 {
		q.Set("scope", strings.Join(d.Scopes, " "))
	}
	if slices.Contains(d.Scopes, stays) { // OpenID Connect gives it only after a yes that it has asked for
		q.Set("prompt", "consent")
	}
	u.RawQuery = q.Encode()
	return u.String(), one, nil
}

// Key is what came of a sign-in or of a renewal.
type Key struct {
	Opens  string    // the service, and nothing else
	Renews string    // "" where there is nothing that does
	Ends   time.Time // zero where nobody says it
	Scopes []string  // what it is allowed
}

var (
	// ErrStranger says that what came back belongs to no sign-in of this browser, or that somebody else has sent it.
	ErrStranger = errors.New("this is not the answer to the sign-in that began here")
	// ErrNo says that the person has said no there.
	ErrNo = errors.New("the person has not agreed")
	// ErrEnded says that the service does not renew this sign-in any more.
	ErrEnded = errors.New("the service has ended the sign-in")
)

// Takes turns what the browser brought back into a key.
func (w Way) Takes(ctx context.Context, one Begun, back url.Values) (k Key, err error) {
	if one.State == "" || subtle.ConstantTimeCompare([]byte(one.State), []byte(back.Get("state"))) != 1 {
		return k, ErrStranger
	}
	if iss := back.Get("iss"); iss != one.Door.Issuer && (iss != "" || one.Door.Says) { // RFC 9207
		return k, ErrStranger
	}
	switch back.Get("error") {
	case "":
	case "access_denied":
		return k, ErrNo
	default:
		return k, No(one.Door.Host() + " has not signed you in.")
	}
	if code := back.Get("code"); code == "" || len(code) > mostKey {
		return k, No(one.Door.Host() + " has not signed you in.")
	}
	k, err = w.key(ctx, one.Door, one.Client, url.Values{"grant_type": {"authorization_code"}, "code": {back.Get("code")}, "redirect_uri": {one.Back}, "code_verifier": {one.Verifier}})
	if errors.Is(err, ErrEnded) {
		err = No(one.Door.Host() + " does not take its own answer back. Sign in once more.")
	}
	return k, err
}

// Renews asks for a new key. With ErrEnded there will be none any more.
func (w Way) Renews(ctx context.Context, d Door, c Client, renews string) (Key, error) {
	k, err := w.key(ctx, d, c, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {renews}})
	if err == nil && k.Renews == "" {
		k.Renews = renews
	}
	return k, err
}

func (w Way) key(ctx context.Context, d Door, c Client, form url.Values) (k Key, err error) {
	form.Set("resource", d.Service)
	asked := time.Now()
	status, b, err := w.sends(ctx, d.Token, c, form)
	if err != nil {
		return k, err
	}
	host := hostOf(d.Token)
	var is struct {
		Opens  string  `json:"access_token"`
		Renews string  `json:"refresh_token"`
		Kind   string  `json:"token_type"`
		Lasts  float64 `json:"expires_in"`
		Scope  string  `json:"scope"`
		Error  string  `json:"error"`
	}
	read := json.Unmarshal(b, &is) == nil
	switch {
	case status >= 500 || status == http.StatusTooManyRequests:
		return k, Silent{host}
	case (status == http.StatusBadRequest || status == http.StatusUnauthorized) && plain(is.Error) && is.Error != "temporarily_unavailable" && is.Error != "slow_down":
		return k, ErrEnded // invalid_grant and invalid_client above all, and time heals none of the others
	case status/100 != 2 || !read || !plain(is.Opens) || is.Renews != "" && !plain(is.Renews) || is.Kind != "" && !strings.EqualFold(is.Kind, "bearer"):
		return k, No(host + " answers the sign-in with something that Agenity does not understand.")
	}
	k = Key{Opens: is.Opens, Renews: is.Renews, Scopes: scopes(strings.Fields(is.Scope))}
	if len(k.Scopes) == 0 { // then it is what was asked for
		k.Scopes = d.Scopes
	}
	if is.Lasts > 0 {
		k.Ends = asked.Add(time.Duration(min(is.Lasts, 10*365*24*3600)) * time.Second)
	}
	return k, nil
}

// Ends ends a key there (RFC 7009), where the service has a door for that.
func (w Way) Ends(ctx context.Context, d Door, c Client, key, kind string) error {
	if d.Revoke == "" || key == "" {
		return nil
	}
	_, _, err := w.sends(ctx, d.Revoke, c, url.Values{"token": {key}, "token_type_hint": {kind}})
	return err
}

// What kind of key it is, for Ends.
const (
	ThatOpens  = "access_token"
	ThatRenews = "refresh_token"
)

func (w Way) sends(ctx context.Context, to string, c Client, form url.Values) (int, []byte, error) {
	if c.Shows != basic {
		form.Set("client_id", c.ID)
	}
	if c.Shows == post {
		form.Set("client_secret", c.Secret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, to, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if c.Shows == basic {
		req.SetBasicAuth(url.QueryEscape(c.ID), url.QueryEscape(c.Secret))
	}
	return w.asks(req)
}
