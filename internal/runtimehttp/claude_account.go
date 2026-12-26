package runtimehttp

import (
	"encoding/json"
	"strings"
	"time"
)

// signedInAs returns the address of the person who is signed in, as claude-code notes it in
// its .claude.json, or "" when that is not known.
func signedInAs(settings []byte, err error) string {
	var c struct {
		Account struct {
			Address string `json:"emailAddress"`
		} `json:"oauthAccount"`
	}
	if err != nil || json.Unmarshal(settings, &c) != nil {
		return ""
	}
	return c.Account.Address
}

const nameless = "oauth-captured-" // how the label of an account begins that nobody named

// keepSignIn puts a new sign-in into the vault: in the place of the account that is connected
// again, or as one more. Without a label it keeps the name that a person gave the account, or
// has the address, which claude-code writes into settings a moment after the sign-in.
func (s *Server) keepSignIn(replaces, label, signIn, settings string) (id, name string, err error) {
	for _, c := range s.Vault.ListByProvider("claude-oauth") {
		if c.ID != replaces {
			continue
		}
		id = c.ID
		if label == "" && !strings.HasPrefix(c.Label, nameless) && !strings.Contains(c.Label, "@") {
			label = c.Label
		}
	}
	for start := time.Now(); label == "" && time.Since(start) < 5*time.Second; time.Sleep(200 * time.Millisecond) {
		label = signedInAs(s.rt.ReadFile(settings))
	}
	if label == "" {
		label = nameless + time.Now().UTC().Format("2006-01-02-15:04")
	}
	id, err = s.Vault.Set(id, "claude-oauth", label, "", signIn)
	return id, label, err
}
