package discovery

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

// GitLab as its documentation says it: other addresses and scopes than Gitea, and the way back
// is asked for at a renewal too. The whole way with Gitea is in internal/runtimehttp and cmd.
func TestSigningInAtAGitLab(t *testing.T) {
	needs(t, KindGitLab)
	const back = "https://agents.example.com/api/v1/git-accounts/callback"
	var challenge string
	answer := func(w http.ResponseWriter, status int, text string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, text)
	}
	host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		switch {
		case r.Method != http.MethodPost || r.URL.Path != "/oauth/token" || r.URL.RawQuery != "":
			answer(w, http.StatusNotFound, `{"error":"404 Not Found"}`)
		case r.FormValue("client_id") != "agenity" || r.FormValue("client_secret") != "made-up" || r.FormValue("redirect_uri") != back:
			answer(w, http.StatusUnauthorized, `{"error":"invalid_client","error_description":"Client authentication failed"}`)
		case r.FormValue("grant_type") == "authorization_code" && r.FormValue("code") == "one" && base64.RawURLEncoding.EncodeToString(sum[:]) == challenge:
			answer(w, http.StatusOK, `{"access_token":"a1","token_type":"Bearer","expires_in":7200,"refresh_token":"r1","scope":"api write_repository","created_at":1}`)
		case r.FormValue("grant_type") == "refresh_token" && r.FormValue("refresh_token") == "r1":
			answer(w, http.StatusOK, `{"access_token":"a2","token_type":"Bearer","expires_in":7200,"refresh_token":"r2"}`)
		default:
			answer(w, http.StatusBadRequest, `{"error":"invalid_grant","error_description":"The provided authorization grant is invalid"}`)
		}
	}))
	defer host.Close()
	c, verifier := Client{Kind: KindGitLab, Address: host.URL + "/", ID: "agenity", Secret: "made-up", Back: back}, NewVerifier()

	page, err := url.Parse(c.Consent("the-state", verifier))
	if err != nil {
		t.Fatal(err)
	}
	q := page.Query()
	challenge = q.Get("code_challenge")
	if page.Path != "/oauth/authorize" || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("state") != "the-state" ||
		q.Get("scope") != "api write_repository" || q.Get("redirect_uri") != back || len(verifier) < 43 {
		t.Errorf("the page is %s", page)
	}
	if _, err := c.Exchange("one", NewVerifier()); !errors.Is(err, ErrSignInEnded) {
		t.Errorf("another verifier: %v", err)
	}
	pair, err := c.Exchange("one", verifier)
	if lasts := time.Until(pair.Ends); err != nil || pair.Token != "a1" || pair.Refresh != "r1" || lasts > 2*time.Hour || lasts < 119*time.Minute {
		t.Errorf("the first pair is %+v, %v", pair, err)
	}
	if pair, err = c.Renew("r1"); err != nil || pair.Token != "a2" || pair.Refresh != "r2" {
		t.Errorf("the next pair is %+v, %v", pair, err)
	}
	if _, err := c.Renew("r0"); !errors.Is(err, ErrSignInEnded) {
		t.Errorf("an old refresh token: %v", err)
	}
	c.Secret = "wrong"
	if _, err := c.Renew("r2"); err == nil || errors.Is(err, ErrSignInEnded) {
		t.Errorf("a wrong secret is a fault of the installation, and ends no sign-in of a person: %v", err)
	}
}
