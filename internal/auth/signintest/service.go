// Package signintest is a small sign-in service for tests: OpenID Connect with real signatures, a page on which one says who one
// is, and the list of its people. It can also do what no good service does. Nothing of Agenity itself uses it.
//
// The program in service/ runs it as a process of its own.
package signintest

import (
	"bytes"
	"cmp"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// The client that Agenity is there.
const (
	Client = "agenity"
	Secret = "not-a-secret-of-anybody"
)

// User is somebody who can sign in there.
type User struct {
	ID        string         `json:"id"` // sub
	Name      string         `json:"name"`
	Mail      string         `json:"mail"`
	Unchecked bool           `json:"unchecked"` // the service does not say that the address is theirs
	Groups    []string       `json:"groups"`
	Gone      bool           `json:"gone"`
	Also      map[string]any `json:"also"` // what else an ID token says of them
}

type code struct {
	user, nonce, challenge, back, client string
}

// Service is an http.Handler. All its fields are for a test, and are set before somebody asks or with Set.
type Service struct {
	URL string // where it is, as it calls itself
	// Public says that the client has no secret.
	Public bool
	// NoRefresh gives no refresh token, NoIDToken no ID token with a renewal.
	NoRefresh, NoIDToken bool
	Lasts                time.Duration // of an ID token, 0 is five minutes
	Away                 bool          // it answers nothing
	NoKeys               bool          // its keys cannot be had
	Changes              map[string]any
	// Gives is where it says that it gives tokens, "" for its own address.
	Gives string
	// Asked is how often somebody has asked for tokens, by grant_type.
	Asked map[string]int
	// Pushes is where it tells of changes, as a service with SCIM does, and Bearer what it shows there.
	Pushes, Bearer string

	mu    sync.Mutex
	key   *rsa.PrivateKey
	users []User
	codes map[string]code
	fresh map[string]string // refresh token → user
	ids   map[string]string // user or group → the ID that Agenity has given them in a push
	mux   *http.ServeMux
}

// New makes one that calls itself at.
func New(at string) *Service {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	s := &Service{URL: at, key: key, codes: map[string]code{}, fresh: map[string]string{}, ids: map[string]string{}, Asked: map[string]int{}, mux: http.NewServeMux()}
	s.mux.HandleFunc("GET /.well-known/openid-configuration", s.discovery)
	s.mux.HandleFunc("GET /keys", s.keys)
	s.mux.HandleFunc("GET /in", s.asks)
	s.mux.HandleFunc("GET /in/as", s.signsIn)
	s.mux.HandleFunc("POST /token", s.tokens)
	s.mux.HandleFunc("GET /scim/Users", s.list)
	s.mux.HandleFunc("POST /scim/Users", s.creates)
	s.mux.HandleFunc("PATCH /scim/Users/{id}", s.patches)
	return s
}

// Set changes something while it runs.
func (s *Service) Set(change func(*Service)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	change(s)
}

// Has puts somebody there, or changes them.
func (s *Service) Has(u User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := slices.IndexFunc(s.users, func(o User) bool { return o.ID == u.ID }); i >= 0 {
		s.users[i] = u
		return
	}
	s.users = append(s.users, u)
}

// Loses removes somebody: no refresh token of theirs counts any more.
func (s *Service) Loses(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.users {
		if s.users[i].ID == id {
			s.users[i].Gone = true
		}
	}
	maps.DeleteFunc(s.fresh, func(_, user string) bool { return user == id })
}

func (s *Service) user(id string) (User, bool) {
	i := slices.IndexFunc(s.users, func(u User) bool { return u.ID == id && !u.Gone })
	if i < 0 {
		return User{}, false
	}
	return s.users[i], true
}

// Users are all of them.
func (s *Service) Users() []User {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.users)
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	away := s.Away
	s.mu.Unlock()
	if away {
		http.Error(w, "away", http.StatusBadGateway)
		return
	}
	s.mux.ServeHTTP(w, r)
}

func says(w http.ResponseWriter, status int, what any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(what)
}

func (s *Service) discovery(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	gives := cmp.Or(s.Gives, s.URL+"/token")
	s.mu.Unlock()
	says(w, http.StatusOK, map[string]any{
		"issuer": s.URL, "authorization_endpoint": s.URL + "/in", "token_endpoint": gives, "jwks_uri": s.URL + "/keys",
		"response_types_supported": []string{"code"}, "code_challenge_methods_supported": []string{"S256"},
	})
}

func (s *Service) keys(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	none := s.NoKeys
	s.mu.Unlock()
	if none {
		http.Error(w, "no keys", http.StatusServiceUnavailable)
		return
	}
	b64 := base64.RawURLEncoding.EncodeToString
	says(w, http.StatusOK, map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "one", "alg": "RS256", "use": "sig", "n": b64(s.key.N.Bytes()), "e": b64(big.NewInt(int64(s.key.E)).Bytes())}}})
}

// asks shows who can sign in, as links.
func (s *Service) asks(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("response_type") != "code" || q.Get("client_id") != Client || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" || q.Get("redirect_uri") == "" || !slices.Contains(strings.Fields(q.Get("scope")), "openid") {
		http.Error(w, "this is no good question", http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = io.WriteString(w, `<!doctype html><html lang="en"><meta name="viewport" content="width=device-width"><title>Sign in</title><body style="font-family:sans-serif;max-width:24rem;margin:4rem auto"><h1>Who are you?</h1><ul>`)
	for _, u := range s.Users() {
		if !u.Gone {
			q.Set("as", u.ID)
			_, _ = fmt.Fprintf(w, `<li style="margin:1rem 0"><a href="/in/as?%s">%s</a></li>`, html.EscapeString(q.Encode()), html.EscapeString(u.Name))
		}
	}
	q.Set("as", "")
	_, _ = fmt.Fprintf(w, `</ul><p><a href="/in/as?%s">Not now</a></p></body></html>`, html.EscapeString(q.Encode()))
}

// signsIn sends the browser back with a code.
func (s *Service) signsIn(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	back, err := url.Parse(q.Get("redirect_uri"))
	if err != nil {
		http.Error(w, "no way back", http.StatusBadRequest)
		return
	}
	a := url.Values{"state": {q.Get("state")}}
	if who := q.Get("as"); who == "" {
		a.Set("error", "access_denied")
	} else {
		a.Set("code", s.Code(who, q))
	}
	back.RawQuery = a.Encode()
	http.Redirect(w, r, back.String(), http.StatusSeeOther)
}

// Code is what somebody gets who signs in with this question, as the browser carries it back.
func (s *Service) Code(who string, q url.Values) string {
	one := rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.codes[one] = code{who, q.Get("nonce"), q.Get("code_challenge"), q.Get("redirect_uri"), q.Get("client_id")}
	return one
}

func (s *Service) isClient(r *http.Request) bool {
	id, secret, basic := r.BasicAuth()
	if basic {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostFormValue("client_id"), r.PostFormValue("client_secret")
	}
	return id == Client && (s.Public && secret == "" || !s.Public && subtle.ConstantTimeCompare([]byte(secret), []byte(Secret)) == 1)
}

func (s *Service) tokens(w http.ResponseWriter, r *http.Request) {
	no := func(why string) { says(w, http.StatusBadRequest, map[string]any{"error": why}) }
	if r.ParseForm() != nil {
		no("invalid_request")
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Asked[r.PostFormValue("grant_type")]++
	if !s.isClient(r) {
		says(w, http.StatusUnauthorized, map[string]any{"error": "invalid_client"})
		return
	}
	var who, nonce string
	switch r.PostFormValue("grant_type") {
	case "authorization_code":
		one, is := s.codes[r.PostFormValue("code")]
		delete(s.codes, r.PostFormValue("code"))
		sum := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
		if !is || one.back != r.PostFormValue("redirect_uri") || one.challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
			no("invalid_grant")
			return
		}
		who, nonce = one.user, one.nonce
	case "refresh_token":
		was := r.PostFormValue("refresh_token")
		who = s.fresh[was]
		delete(s.fresh, was)
	}
	u, is := s.user(who)
	if !is {
		no("invalid_grant")
		return
	}
	answer := map[string]any{"access_token": rand.Text(), "token_type": "Bearer", "expires_in": int(s.lasts().Seconds())}
	if !s.NoIDToken || nonce != "" {
		answer["id_token"] = s.Token(u, nonce)
	}
	if !s.NoRefresh {
		next := rand.Text()
		s.fresh[next], answer["refresh_token"] = u.ID, next
	}
	says(w, http.StatusOK, answer)
}

func (s *Service) lasts() time.Duration {
	if s.Lasts == 0 {
		return 5 * time.Minute
	}
	return s.Lasts
}

// Token is an ID token about somebody, with the Changes: a nil takes one away.
func (s *Service) Token(u User, nonce string) string {
	now := time.Now()
	claims := map[string]any{"iss": s.URL, "aud": Client, "sub": u.ID, "name": u.Name, "iat": now.Unix(), "exp": now.Add(s.lasts()).Unix()}
	if u.Mail != "" {
		claims["email"], claims["email_verified"] = u.Mail, !u.Unchecked
	}
	if nonce != "" {
		claims["nonce"] = nonce
	}
	for name, is := range u.Also {
		claims[name] = is
	}
	if u.Groups != nil {
		claims["groups"] = u.Groups
	}
	maps.Copy(claims, s.Changes)
	maps.DeleteFunc(claims, func(_ string, v any) bool { return v == nil })
	part := func(what any) string {
		b, _ := json.Marshal(what)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	text := part(map[string]any{"alg": "RS256", "kid": "one", "typ": "JWT"}) + "." + part(claims)
	sum := sha256.Sum256([]byte(text))
	signature, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	if err != nil {
		panic(err)
	}
	return text + "." + base64.RawURLEncoding.EncodeToString(signature)
}

// ─── the list, and new and removed there ─────────────────────────

// AsSCIM is somebody in the words of SCIM.
func (u User) AsSCIM() map[string]any {
	return map[string]any{
		"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:User"}, "id": u.ID, "externalId": u.ID, "userName": u.Mail, "displayName": u.Name,
		"emails": []any{map[string]any{"value": u.Mail, "primary": true}}, "active": !u.Gone, "groups": groupsOf(u.Groups),
	}
}

func groupsOf(names []string) (all []any) {
	for _, name := range names {
		all = append(all, map[string]any{"value": name, "display": name})
	}
	return all
}

func (s *Service) may(w http.ResponseWriter, r *http.Request) bool {
	if r.Header.Get("Authorization") != "Bearer "+Secret {
		w.WriteHeader(http.StatusUnauthorized)
		return false
	}
	return true
}

func (s *Service) list(w http.ResponseWriter, r *http.Request) {
	if !s.may(w, r) {
		return
	}
	all := []any{}
	for _, u := range s.Users() {
		if !u.Gone {
			all = append(all, u.AsSCIM())
		}
	}
	says(w, http.StatusOK, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:ListResponse"}, "totalResults": len(all), "startIndex": 1, "itemsPerPage": len(all), "Resources": all})
}

func (s *Service) creates(w http.ResponseWriter, r *http.Request) {
	if !s.may(w, r) {
		return
	}
	var a struct {
		UserName    string `json:"userName"`
		DisplayName string `json:"displayName"`
	}
	if json.NewDecoder(r.Body).Decode(&a) != nil || a.UserName == "" {
		says(w, http.StatusBadRequest, map[string]any{"detail": "no userName"})
		return
	}
	if slices.ContainsFunc(s.Users(), func(u User) bool { return strings.EqualFold(u.Mail, a.UserName) && !u.Gone }) {
		says(w, http.StatusConflict, map[string]any{"detail": "There is somebody with this address."})
		return
	}
	u := User{ID: "u-" + rand.Text()[:8], Name: a.DisplayName, Mail: a.UserName}
	s.Has(u)
	says(w, http.StatusCreated, u.AsSCIM())
}

func (s *Service) patches(w http.ResponseWriter, r *http.Request) {
	if !s.may(w, r) {
		return
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if bytes.Contains(b, []byte(`"active"`)) && bytes.Contains(b, []byte("false")) {
		s.Loses(r.PathValue("id"))
	}
	w.WriteHeader(http.StatusNoContent)
}

// ─── what it tells Agenity ───────────────────────────────────────

// Push tells Agenity of somebody: new, changed, or gone. It is how a service with SCIM does it.
func (s *Service) Push(ctx context.Context, id string) error {
	s.mu.Lock()
	i := slices.IndexFunc(s.users, func(u User) bool { return u.ID == id })
	if i < 0 {
		s.mu.Unlock()
		return errors.New("nobody")
	}
	u, known := s.users[i], s.ids["user "+id]
	s.mu.Unlock()
	method, at := http.MethodPost, "/Users"
	if known != "" {
		method, at = http.MethodPut, "/Users/"+known
	}
	is := u.AsSCIM()
	delete(is, "id")
	delete(is, "groups")
	got, err := s.sends(ctx, method, at, is)
	if err != nil {
		return err
	}
	s.mu.Lock()
	if known == "" {
		s.ids["user "+id] = got
	}
	s.mu.Unlock()
	return s.pushGroups(ctx)
}

func (s *Service) pushGroups(ctx context.Context) error {
	s.mu.Lock()
	in := map[string][]any{}
	for _, u := range s.users {
		if at := s.ids["user "+u.ID]; at != "" && !u.Gone {
			for _, g := range u.Groups {
				in[g] = append(in[g], map[string]any{"value": at})
			}
		}
	}
	ids := maps.Clone(s.ids)
	s.mu.Unlock()
	for name, members := range in {
		method, at, known := http.MethodPost, "/Groups", ids["group "+name]
		if known != "" {
			method, at = http.MethodPut, "/Groups/"+known
		}
		got, err := s.sends(ctx, method, at, map[string]any{"schemas": []string{"urn:ietf:params:scim:schemas:core:2.0:Group"}, "displayName": name, "externalId": name, "members": members})
		if err != nil {
			return err
		}
		if known == "" {
			s.mu.Lock()
			s.ids["group "+name] = got
			s.mu.Unlock()
		}
	}
	return nil
}

func (s *Service) sends(ctx context.Context, method, at string, what any) (id string, err error) {
	s.mu.Lock()
	to, bearer := s.Pushes, s.Bearer
	s.mu.Unlock()
	b, err := json.Marshal(what)
	if err != nil {
		return "", err
	}
	r, err := http.NewRequestWithContext(ctx, method, to+at, bytes.NewReader(b))
	if err != nil {
		return "", err
	}
	r.Header.Set("Authorization", "Bearer "+bearer)
	r.Header.Set("Content-Type", "application/scim+json")
	resp, err := http.DefaultClient.Do(r)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		said, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<10))
		return "", fmt.Errorf("%s %s answers %d: %s", method, at, resp.StatusCode, said)
	}
	var is struct{ ID string }
	_ = json.NewDecoder(resp.Body).Decode(&is)
	return is.ID, nil
}
