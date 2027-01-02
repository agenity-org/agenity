// Package standin is a made-up service with tools that wants a sign-in, and who signs people in for it, both for the tests
// (docs/adr/0090). It is strict: it takes nothing that the protocol does not allow. A test can let it lie, see Does.
package standin

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors/toolstest"
)

// Does is how it behaves. The functions change what it says at the last moment.
type Does struct {
	Lasts    time.Duration     // a key, as it says. Zero: it says nothing
	Scopes   []string          // what it wants to be allowed with the first 401
	Needs    map[string]string // by the name of a tool: what has to be allowed for it
	NoRenew  bool              // it gives nothing that renews a key
	Silent   bool              // nobody answers where people sign in
	Secrets  bool              // a program that makes itself known gets a secret
	Header   func(says string) string
	About    func(map[string]any) // what the service says about itself
	Login    func(map[string]any) // what the sign-in says about itself
	Register func(map[string]any) // its answer to a program that makes itself known
	Key      func(map[string]any) // its answer with a key
}

// Service is both of them.
type Service struct {
	Tools *toolstest.Server // behind the sign-in. Its tools are for the test to choose
	// At is the address of the service, and Login where people sign in for it.
	At, Login string

	mu      sync.Mutex
	does    Does
	clients map[string]*client
	codes   map[string]code
	keys    map[string]given // that open the service
	renews  map[string]given // that renew a key
	spent   map[string]string
	heard   []string
	shown   []string
}

type client struct {
	secret, shows string
	backs         []string
}

type code struct {
	given
	back, challenge string
}

// given is what a person has allowed a client. family is their sign-in with all that came of it.
type given struct {
	client, family string
	scopes         []string
	ends           time.Time
}

// New starts one on this computer that ends with the test.
func New(t *testing.T) *Service {
	t.Helper()
	s := &Service{Tools: toolstest.New(t), clients: map[string]*client{}, codes: map[string]code{}, keys: map[string]given{}, renews: map[string]given{}, spent: map[string]string{}}
	s.does = Does{Lasts: time.Hour, Scopes: []string{"boats:read"}}
	tools, login := httptest.NewServer(http.HandlerFunc(s.service)), httptest.NewServer(http.HandlerFunc(s.login))
	t.Cleanup(tools.Close)
	t.Cleanup(login.Close)
	s.At, s.Login = tools.URL+"/mcp", login.URL
	return s
}

// Set changes how it behaves from now on.
func (s *Service) Set(do func(*Does)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	do(&s.does)
}

func (s *Service) now() Does {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.does
}

// Heard are the questions that the sign-in got, each as its path, without those that only read what it says about itself.
func (s *Service) Heard() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.heard)
}

// Shown are the keys that the service was shown, in their order.
func (s *Service) Shown() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.shown)
}

// Secrets are all that it has given out and that nobody may read anywhere: keys, secrets and codes.
func (s *Service) Secrets() (all []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.clients {
		if c.secret != "" {
			all = append(all, c.secret)
		}
	}
	all = slices.AppendSeq(all, maps.Keys(s.codes))
	all = slices.AppendSeq(all, maps.Keys(s.keys))
	all = slices.AppendSeq(all, maps.Keys(s.renews))
	return slices.AppendSeq(all, maps.Keys(s.spent))
}

// Live counts the keys that open the service now.
func (s *Service) Live() (n int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, k := range s.keys {
		if k.ends.IsZero() || time.Now().Before(k.ends) {
			n++
		}
	}
	return n
}

// KeysEnd lets every key that opens the service end now. What renews one stays good.
func (s *Service) KeysEnd() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
}

func (s *Service) expire() {
	for k := range s.keys {
		s.spent[k] = ""
	}
	clear(s.keys)
}

// Ends ends every sign-in, as its person or its company can do there.
func (s *Service) Ends() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.expire()
	clear(s.renews)
}

// Knows is a program that somebody has made known there by hand.
func (s *Service) Knows(id, secret, back string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	shows := "none"
	if secret != "" {
		shows = "client_secret_basic"
	}
	s.clients[id] = &client{secret, shows, []string{back}}
}

// Yes is a person who signs in at this address and agrees. back is where their browser goes then.
func (s *Service) Yes(t *testing.T, address string) (back *url.URL) {
	t.Helper()
	return s.person(t, address, "yes")
}

// No is one who does not agree.
func (s *Service) No(t *testing.T, address string) (back *url.URL) {
	t.Helper()
	return s.person(t, address, "no")
}

func (s *Service) person(t *testing.T, address, says string) *url.URL {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	s.login(w, httptest.NewRequest(http.MethodGet, u.RequestURI()+"&says="+says, nil))
	if w.Code != http.StatusSeeOther {
		t.Fatalf("the sign-in does not take the browser: %d %s", w.Code, w.Body)
	}
	back, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	return back
}

// Named lets the two answer at other names, such as https://tools.example/mcp. What goes through gets to them there and to nobody else,
// and went are the places that were asked.
func (s *Service) Named(at, login string) (through http.RoundTripper, went func() []string) {
	tools, _ := url.Parse(s.At)
	door, _ := url.Parse(s.Login)
	s.At, s.Login = at, login
	hosts := map[string]*url.URL{}
	for is, to := range map[string]*url.URL{at: tools, login: door} {
		u, _ := url.Parse(is)
		hosts[u.Host] = to
	}
	w := &world{hosts: hosts}
	return w, w.all
}

type world struct {
	hosts map[string]*url.URL
	mu    sync.Mutex
	went  []string
}

func (w *world) all() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.went)
}

func (w *world) RoundTrip(r *http.Request) (*http.Response, error) {
	w.mu.Lock()
	w.went = append(w.went, r.Method+" "+r.URL.Scheme+"://"+r.URL.Host+r.URL.Path)
	w.mu.Unlock()
	to := w.hosts[r.URL.Host]
	if to == nil {
		return nil, fmt.Errorf("nobody is at %s", r.URL.Host)
	}
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = to.Scheme, to.Host
	return http.DefaultTransport.RoundTrip(r)
}

func says(w http.ResponseWriter, status int, is any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(is)
}

func changed(is map[string]any, by func(map[string]any)) map[string]any {
	if by != nil {
		by(is)
	}
	return is
}

const about = "/.well-known/oauth-protected-resource"

func (s *Service) root() string {
	u, _ := url.Parse(s.At)
	return u.Scheme + "://" + u.Host
}

// service is the one with the tools.
func (s *Service) service(w http.ResponseWriter, r *http.Request) {
	does := s.now()
	if r.URL.Path == about+"/mcp" {
		says(w, http.StatusOK, changed(map[string]any{"resource": s.At, "authorization_servers": []string{s.Login}, "scopes_supported": []string{"boats:read", "boats:rent"}, "bearer_methods_supported": []string{"header"}}, does.About))
		return
	}
	if r.URL.Path != "/mcp" {
		http.NotFound(w, r)
		return
	}
	key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	s.mu.Lock()
	if key != "" {
		s.shown = append(s.shown, key)
	}
	is, good := s.keys[key]
	s.mu.Unlock()
	no := func(status int, more string) {
		header := fmt.Sprintf(`Bearer resource_metadata="%s%s/mcp"%s`, s.root(), about, more)
		if does.Header != nil {
			header = does.Header(header)
		}
		if header != "" {
			w.Header().Set("WWW-Authenticate", header)
		}
		w.WriteHeader(status)
	}
	if !good || !is.ends.IsZero() && time.Now().After(is.ends) {
		more := ""
		if len(does.Scopes) > 0 {
			more = `, scope="` + strings.Join(does.Scopes, " ") + `"`
		}
		if key != "" {
			more += `, error="invalid_token"`
		}
		no(http.StatusUnauthorized, more)
		return
	}
	body, err := readAgain(r)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if needs := does.Needs[body.Params.Name]; needs != "" && body.Method == "tools/call" && !slices.Contains(is.scopes, needs) {
		no(http.StatusForbidden, `, error="insufficient_scope", scope="`+needs+`"`)
		return
	}
	r.Header.Set("Authorization", "Bearer "+toolstest.Key)
	s.Tools.Config.Handler.ServeHTTP(w, r)
}

// login is who signs people in.
func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	does := s.now()
	if does.Silent {
		panic(http.ErrAbortHandler)
	}
	if r.URL.Path == "/.well-known/oauth-authorization-server" {
		says(w, http.StatusOK, changed(map[string]any{
			"issuer": s.Login, "authorization_endpoint": s.Login + "/authorize", "token_endpoint": s.Login + "/token", "registration_endpoint": s.Login + "/register",
			"revocation_endpoint": s.Login + "/revoke", "response_types_supported": []string{"code"}, "grant_types_supported": []string{"authorization_code", "refresh_token"},
			"code_challenge_methods_supported": []string{"S256"}, "token_endpoint_auth_methods_supported": []string{"none", "client_secret_basic"}, "authorization_response_iss_parameter_supported": true,
		}, does.Login))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.heard = append(s.heard, r.URL.Path)
	no := func(why string) { says(w, http.StatusBadRequest, map[string]string{"error": why}) }
	switch r.Method + " " + r.URL.Path {
	case "POST /register":
		var as struct {
			Backs []string `json:"redirect_uris"`
			Shows string   `json:"token_endpoint_auth_method"`
			Gives []string `json:"grant_types"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&as) != nil || len(as.Backs) != 1 || !slices.Contains(as.Gives, "authorization_code") {
			no("invalid_client_metadata")
			return
		}
		c := &client{shows: as.Shows, backs: as.Backs}
		if does.Secrets {
			c.shows = "client_secret_basic"
		}
		if c.shows != "none" {
			c.secret = "secret-" + rand.Text()
		}
		id := "client-" + rand.Text()
		s.clients[id] = c
		is := map[string]any{"client_id": id, "redirect_uris": as.Backs, "token_endpoint_auth_method": c.shows}
		if c.secret != "" {
			is["client_secret"], is["client_secret_expires_at"] = c.secret, 0
		}
		says(w, http.StatusCreated, changed(is, does.Register))
	case "GET /authorize":
		q := r.URL.Query()
		c := s.clients[q.Get("client_id")]
		if c == nil || !slices.Contains(c.backs, q.Get("redirect_uri")) { // it may send the browser nowhere then
			http.Error(w, "this program is not known here, or comes from somewhere else", http.StatusBadRequest)
			return
		}
		to, _ := url.Parse(q.Get("redirect_uri"))
		back := url.Values{"state": {q.Get("state")}, "iss": {s.Login}}
		switch {
		case q.Get("response_type") != "code", q.Get("code_challenge") == "", q.Get("code_challenge_method") != "S256", q.Get("state") == "":
			back.Set("error", "invalid_request")
		case q.Get("resource") != s.At:
			back.Set("error", "invalid_target")
		case q.Get("says") == "no":
			back.Set("error", "access_denied")
		default:
			one := "code-" + rand.Text()
			s.codes[one] = code{given{q.Get("client_id"), rand.Text(), strings.Fields(q.Get("scope")), time.Now().Add(time.Minute)}, q.Get("redirect_uri"), q.Get("code_challenge")}
			back.Set("code", one)
		}
		to.RawQuery = back.Encode()
		http.Redirect(w, r, to.String(), http.StatusSeeOther)
	case "POST /token":
		id, ok := s.who(r)
		if !ok {
			says(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
			return
		}
		if r.Form.Get("resource") != s.At {
			no("invalid_target")
			return
		}
		var is given
		switch r.Form.Get("grant_type") {
		case "authorization_code":
			one, ok := s.codes[r.Form.Get("code")]
			delete(s.codes, r.Form.Get("code")) // once, whatever comes of it
			s.spent[r.Form.Get("code")] = ""
			sum := sha256.Sum256([]byte(r.Form.Get("code_verifier")))
			if !ok || one.client != id || time.Now().After(one.ends) || one.back != r.Form.Get("redirect_uri") || one.challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
				no("invalid_grant")
				return
			}
			is = one.given
		case "refresh_token":
			was := r.Form.Get("refresh_token")
			one, ok := s.renews[was]
			if family := s.spent[was]; family != "" { // somebody has an old one: that sign-in ends for everybody
				maps.DeleteFunc(s.renews, func(_ string, g given) bool { return g.family == family })
				maps.DeleteFunc(s.keys, func(_ string, g given) bool { return g.family == family })
			}
			if !ok || one.client != id {
				no("invalid_grant")
				return
			}
			delete(s.renews, was)
			s.spent[was] = one.family
			is = one
		default:
			no("unsupported_grant_type")
			return
		}
		key := "opens-" + rand.Text()
		is.ends = time.Time{}
		answer := map[string]any{"access_token": key, "token_type": "Bearer", "scope": strings.Join(is.scopes, " ")}
		if !does.NoRenew {
			renews := "renews-" + rand.Text()
			s.renews[renews] = is
			answer["refresh_token"] = renews
		}
		if does.Lasts > 0 {
			is.ends = time.Now().Add(does.Lasts)
			answer["expires_in"] = int(does.Lasts.Seconds())
		}
		s.keys[key] = is
		says(w, http.StatusOK, changed(answer, does.Key))
	case "POST /revoke":
		if _, ok := s.who(r); !ok {
			says(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
			return
		}
		one := r.Form.Get("token")
		family := cmpFamily(s.renews[one], s.keys[one])
		if family != "" {
			maps.DeleteFunc(s.renews, func(_ string, g given) bool { return g.family == family })
			maps.DeleteFunc(s.keys, func(_ string, g given) bool { return g.family == family })
		}
		w.WriteHeader(http.StatusOK)
	default:
		http.NotFound(w, r)
	}
}

func cmpFamily(a, b given) string {
	if a.family != "" {
		return a.family
	}
	return b.family
}

// who is the program that asks. One with a secret has to show it as it was told to.
func (s *Service) who(r *http.Request) (id string, ok bool) {
	if r.ParseForm() != nil || r.URL.RawQuery != "" {
		return "", false
	}
	user, secret, with := r.BasicAuth()
	if id = r.Form.Get("client_id"); with {
		id, _ = url.QueryUnescape(user)
		secret, _ = url.QueryUnescape(secret)
	}
	c := s.clients[id]
	return id, c != nil && with == (c.shows == "client_secret_basic") && secret == c.secret
}
