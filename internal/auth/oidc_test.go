package auth_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/auth"
	"github.com/agenity-org/agenity/internal/auth/issuertest"
)

func company(t *testing.T, is *issuertest.Issuer) *auth.OIDCProvider {
	t.Helper()
	p, err := auth.NewOIDCProvider(is.URL, issuertest.Client, "")
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestATokenOfTheCompanySaysWhoSomebodyIs(t *testing.T) {
	issuer, first := issuertest.New(t)
	keys := []issuertest.Key{first, issuertest.NewKey(t, "PS256", "two"), issuertest.NewKey(t, "ES256", "three"), issuertest.NewKey(t, "EdDSA", "four")}
	for _, k := range keys[1:] {
		issuer.Add(k)
	}
	p := company(t, issuer)
	for _, k := range keys {
		is, err := p.Validate(t.Context(), k.Sign(t, nil, issuer.Says("ada", nil)))
		if err != nil {
			t.Errorf("%s: %v", k.Alg, err)
			continue
		}
		if is.Subject != "ada" || is.Issuer != issuer.URL || is.Extra["name"] != "Person ada" || is.Extra["mail"] != "ada@example.org" || is.Extra["mail_is_theirs"] == "" {
			t.Errorf("%s: %+v", k.Alg, is)
		}
	}
	if n := issuer.Asked(); n != 1 {
		t.Errorf("the keys were fetched %d times for four tokens", n)
	}
	// What an issuer may leave out, or says in another way.
	for what, claims := range map[string]map[string]any{
		"several audiences, and who asked": {"aud": []string{"another", issuertest.Client}},
		"no azp and no typ":                {"azp": nil, "typ": nil},
		"a clock that is a little ahead":   {"iat": time.Now().Add(20 * time.Second).Unix()},
	} {
		if _, err := p.Validate(t.Context(), first.Sign(t, map[string]any{"typ": nil}, issuer.Says("ada", claims))); err != nil {
			t.Errorf("%s: %v", what, err)
		}
	}
	// Its groups are a list of names, or one name. Whatever else stands there names none.
	for _, c := range []struct {
		says any
		want []string
	}{{[]string{"/eng", "/all"}, []string{"/eng", "/all"}}, {"eng", []string{"eng"}}, {nil, nil}, {[]any{"/eng", 1}, nil}, {map[string]any{"eng": true}, nil}, {true, nil}} {
		is, err := p.Validate(t.Context(), first.Sign(t, nil, issuer.Says("ada", map[string]any{"groups": c.says, "roles": []string{"admin"}})))
		if err != nil || !slices.Equal(is.Groups, c.want) {
			t.Errorf("groups %v: %+v, %v", c.says, is, err)
		}
	}
	// An address that the issuer has not checked is not theirs, whatever it says instead of true.
	for _, not := range []any{false, "true", nil} {
		is, err := p.Validate(t.Context(), first.Sign(t, nil, issuer.Says("ada", map[string]any{"email_verified": not})))
		if err != nil || is.Extra["mail_is_theirs"] != "" {
			t.Errorf("email_verified %v: %+v, %v", not, is, err)
		}
	}
}

// Everything that looks like a sign-in, and is none.
func TestATokenThatDoesNotCount(t *testing.T) {
	issuer, key := issuertest.New(t)
	other, theirs := issuertest.New(t)
	stranger := issuertest.NewKey(t, "RS256", key.ID) // with the name of the right key
	p := company(t, issuer)
	good := key.Sign(t, nil, issuer.Says("ada", nil))
	if _, err := p.Validate(t.Context(), good); err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(good, ".")
	says := func(changes map[string]any) string { return key.Sign(t, nil, issuer.Says("ada", changes)) }
	ago := func(d time.Duration) int64 { return time.Now().Add(-d).Unix() }
	none := issuertest.Part(t, map[string]any{"alg": "none"}) + "." + parts[1] + "."
	// A server that takes the public key for a shared secret can be told that anything is signed.
	text := issuertest.Part(t, map[string]any{"alg": "HS256", "kid": key.ID}) + "." + parts[1]
	mac := hmac.New(sha256.New, []byte(key.Public()["n"].(string)))
	mac.Write([]byte(text))

	for what, token := range map[string]string{
		"nothing":                             "",
		"no token":                            "abc",
		"without a signature":                 parts[0] + "." + parts[1] + ".",
		"alg none":                            none,
		"alg None":                            issuertest.Part(t, map[string]any{"alg": "None", "kid": key.ID}) + "." + parts[1] + ".",
		"no alg":                              key.Sign(t, map[string]any{"alg": nil}, issuer.Says("ada", nil)),
		"signed with the public key":          text + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil)),
		"another algorithm than the key's":    key.Sign(t, map[string]any{"alg": "PS256"}, issuer.Says("ada", nil)),
		"another person under this signature": parts[0] + "." + issuertest.Part(t, issuer.Says("eve", nil)) + "." + parts[2],
		"a key that only has the same name":   stranger.Sign(t, nil, issuer.Says("ada", nil)),
		"a key that the issuer does not have": issuertest.NewKey(t, "RS256", "nine").Sign(t, nil, issuer.Says("ada", nil)),
		"a key without a name":                stranger.Sign(t, map[string]any{"kid": nil}, issuer.Says("ada", nil)),
		"the key comes along":                 stranger.Sign(t, map[string]any{"jwk": stranger.Public()}, issuer.Says("ada", nil)),
		"another issuer, with its own key":    theirs.Sign(t, nil, other.Says("ada", nil)),
		"another issuer says it is this one":  theirs.Sign(t, nil, issuer.Says("ada", nil)),
		"another issuer in the text":          says(map[string]any{"iss": other.URL}),
		"no issuer":                           says(map[string]any{"iss": nil}),
		"the issuer with a / more":            says(map[string]any{"iss": issuer.URL + "/"}),
		"another audience":                    says(map[string]any{"aud": "another"}),
		"no audience":                         says(map[string]any{"aud": nil}),
		"somebody else asked for it":          says(map[string]any{"azp": "another"}),
		"several audiences, nobody asked":     says(map[string]any{"aud": []string{issuertest.Client, "another"}, "azp": nil}),
		"it ran out":                          says(map[string]any{"exp": ago(time.Minute), "iat": ago(time.Hour)}),
		"it never runs out":                   says(map[string]any{"exp": nil}),
		"it runs out at a word":               says(map[string]any{"exp": "tomorrow"}),
		"nobody knows since when":             says(map[string]any{"iat": nil}),
		"made tomorrow":                       says(map[string]any{"iat": ago(-24 * time.Hour), "exp": ago(-48 * time.Hour)}),
		"it holds later":                      says(map[string]any{"nbf": ago(-time.Hour)}),
		"it is about nobody":                  says(map[string]any{"sub": nil}),
		"it is about a number":                says(map[string]any{"sub": 7}),
		"the name of a claim in capitals":     says(map[string]any{"sub": nil, "SUB": "ada"}),
		"a token for other servers":           says(map[string]any{"typ": "Bearer"}),
		"a token to refresh with":             says(map[string]any{"typ": "Refresh"}),
		"a note that somebody signed out":     says(map[string]any{"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}}}),
		"the head says it is something else":  key.Sign(t, map[string]any{"typ": "at+jwt"}, issuer.Says("ada", nil)),
		"the head asks for something unknown": key.Sign(t, map[string]any{"crit": []string{"b64"}, "b64": false}, issuer.Says("ada", nil)),
		"far too long":                        says(map[string]any{"more": strings.Repeat("x", 20<<10)}),
	} {
		if is, err := p.Validate(t.Context(), token); !errors.Is(err, auth.ErrInvalidToken) {
			t.Errorf("%s: %+v, %v", what, is, err)
		}
	}
}

// Whoever makes tokens up cannot make Agenity ask the issuer without end, and an issuer may change its keys.
func TestTheKeysOfTheIssuer(t *testing.T) {
	issuer, key := issuertest.New(t)
	p := company(t, issuer)
	clock := time.Now()
	auth.SetClock(p, func() time.Time { return clock })
	token := func(k issuertest.Key) string {
		return k.Sign(t, nil, issuer.Says("ada", map[string]any{"iat": clock.Unix(), "exp": clock.Add(5 * time.Minute).Unix()}))
	}
	good := func(k issuertest.Key, want bool, when string) {
		t.Helper()
		if _, err := p.Validate(t.Context(), token(k)); (err == nil) != want {
			t.Errorf("%s: %v", when, err)
		}
	}
	good(key, true, "at first")
	next := issuertest.NewKey(t, "RS256", "two")
	issuer.Add(next)
	good(next, true, "the issuer has a new key, right after its keys were fetched")
	stranger := issuertest.NewKey(t, "RS256", "nine")
	for range 20 {
		good(stranger, false, "a key that nobody knows")
	}
	if n := issuer.Asked(); n != 2 {
		t.Errorf("%d fetches", n)
	}
	clock = clock.Add(time.Minute)
	for range 20 {
		good(stranger, false, "a key that nobody knows, a minute later")
	}
	if n := issuer.Asked(); n != 3 {
		t.Errorf("%d fetches", n)
	}
	issuer.Only(next)
	good(key, true, "the old key, before the keys are fetched again")
	clock = clock.Add(2 * time.Hour)
	good(next, true, "two hours later")
	good(key, false, "a key that the issuer has taken away")

	// It is away: who is known by a key goes on, for a day.
	issuer.Away(true)
	clock = clock.Add(2 * time.Hour)
	good(next, true, "the issuer is away")
	clock = clock.Add(25 * time.Hour)
	if _, err := p.Validate(t.Context(), token(next)); !errors.Is(err, auth.ErrIssuerAway) {
		t.Errorf("the issuer is away for a day: %v", err)
	}
	issuer.Away(false)
	clock = clock.Add(time.Minute)
	good(next, true, "it is back")
}

// Many people open the page at once, and the issuer is slow, or away. They wait together, not one after the other.
func TestManyWaitForTheKeysTogether(t *testing.T) {
	const slow, many = 300 * time.Millisecond, 20
	for _, away := range []bool{false, true} {
		issuer, key := issuertest.New(t)
		issuer.Slow(slow)
		issuer.Away(away)
		p, token := company(t, issuer), key.Sign(t, nil, issuer.Says("ada", nil))
		since, said := time.Now(), make(chan error, many)
		for range many {
			go func() { _, err := p.Validate(context.Background(), token); said <- err }()
		}
		for range many {
			if err := <-said; away != errors.Is(err, auth.ErrIssuerAway) || !away && err != nil {
				t.Errorf("away %v: %v", away, err)
			}
		}
		if took := time.Since(since); took > 4*slow {
			t.Errorf("away %v: the last one has waited %v", away, took)
		}
	}
}

func TestAnIssuerThatCallsItselfSomethingElse(t *testing.T) {
	issuer, key := issuertest.New(t)
	issuer.CallsItself("https://somebody.example.org")
	if is, err := company(t, issuer).Validate(t.Context(), key.Sign(t, nil, issuer.Says("ada", nil))); !errors.Is(err, auth.ErrIssuerAway) {
		t.Errorf("%+v, %v", is, err)
	}
	// The installation can say where the keys are. Then nobody is asked for that.
	p, err := auth.NewOIDCProvider(issuer.URL, issuertest.Client, issuer.URL+"/keys")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Validate(t.Context(), key.Sign(t, nil, issuer.Says("ada", nil))); err != nil {
		t.Error(err)
	}
}

func TestTheAddressesOfTheIssuer(t *testing.T) {
	for _, c := range []struct {
		issuer, audience, keys string
		good                   bool
	}{
		{"https://id.example.org/realm", "gate", "", true},
		{"https://id.example.org/realm", "gate", "http://id.auth.svc.cluster.local/realm/keys", true},
		{"https://id.example.org/realm", "gate", "http://id.auth.svc:8080/keys", true},
		{"http://127.0.0.1:9999", "gate", "", true},
		{"", "gate", "", false},
		{"https://id.example.org/realm", "", "", false},
		{"http://id.example.org/realm", "gate", "", false},
		{"http://id.auth.svc.cluster.local/realm", "gate", "", false},
		{"https://id.example.org/realm", "gate", "http://id.example.org/keys", false},
		{"https://id.example.org/realm", "gate", "http://svc.cluster.local.example.org/keys", false},
		{"id.example.org", "gate", "", false},
	} {
		if _, err := auth.NewOIDCProvider(c.issuer, c.audience, c.keys); (err == nil) != c.good {
			t.Errorf("%+v: %v", c, err)
		}
	}
}

// A token that was good ends by itself: nothing remembers that it was.
func TestATokenEnds(t *testing.T) {
	issuer, key := issuertest.New(t)
	p := company(t, issuer)
	soon := key.Sign(t, nil, issuer.Says("ada", nil))
	for after, want := range map[time.Duration]bool{0: true, 4 * time.Minute: true, 6 * time.Minute: false} {
		auth.SetClock(p, func() time.Time { return time.Now().Add(after) })
		if _, err := p.Validate(t.Context(), soon); (err == nil) != want {
			t.Errorf("after %s: %v", after, err)
		}
	}
}
