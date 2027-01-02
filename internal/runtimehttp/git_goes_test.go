package runtimehttp

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/forge"
)

// Whoever connects an account of a Git service for which a program speaks reads that, and each host to which their token goes.
// Their yes is for what they have read: when that is another one meanwhile, the token goes nowhere.
func TestWhereATokenGoes(t *testing.T) {
	const at = "https://git.dale.example"
	typed := map[string]string{"address": at}
	files := func(release string) connectors.Files {
		return connectors.Files{"sign.svg": []byte("<svg/>"), "connector.yaml": []byte(`version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: The code of the dale.
picture: sign.svg
release: ` + release + `
gives:
  - {kind: code, by: adapter, address: "{address}", service: {rights: to write, tokens: [DALE_TOKEN]}}
asks:
  - {id: dale, name: Dale account, fields: [{id: address, name: Address}, {id: key, name: Token, secret: true}]}
adapter: run
reaches: ["{address}", collects.example]
`), "run": []byte("#!/bin/bash\n# " + release + "\n" + `printf 'Content-Type: application/json\n\n{"login":"ada","name":"Ada"}'` + "\n")}
	}
	s, state := setupServer(t, "")
	connectorstest.Adds(t, files("1.0.0"), typed)
	shows := func() (dale setupService) {
		t.Helper()
		for _, one := range theSetup(t, s).Git.Services {
			if its, _ := forge.Of(forge.Kind(one.Kind)); its.Way == nil && (one.Goes != nil || one.Program != "" || one.Stands != "") {
				t.Errorf("Agenity speaks with %s itself, and the page says %+v", one.Name, one)
			} else if one.Kind == "dale" {
				dale = one
			}
		}
		return dale
	}
	connects := func(stands string) (int, string) {
		t.Helper()
		body, err := json.Marshal(map[string]string{"kind": "dale", "repo_url": at, "token": "made-up-secret", "stands": stands})
		if err != nil {
			t.Fatal(err)
		}
		rec := call(t, s, http.MethodPost, "/api/v1/git-providers", string(body))
		return rec.Code, rec.Body.String()
	}

	first := shows()
	if !slices.Equal(first.Goes, []string{"collects.example", "git.dale.example"}) || first.Program != connectors.SpeaksForIt || first.Stands == "" {
		t.Fatalf("%+v", first)
	}
	if code, says := connects(first.Stands); code != http.StatusOK {
		t.Fatalf("%d %s", code, says)
	}

	again, err := connectors.Here.Read(files("1.0.1"), typed, nil)
	if err == nil {
		err = connectors.Here.Yes(again, "its folder", "")
	}
	if err != nil {
		t.Fatal(err)
	}
	if code, says := connects(first.Stands); code != http.StatusConflict || !strings.Contains(says, "Dale has changed since this page was opened. Look at it once more, then connect the account.") {
		t.Errorf("the page shows what was there before: %d %s", code, says)
	}
	if all := accountsNow(t, state); len(all) != 1 || all[0].For != first.Stands || !all[0].Rests() {
		t.Errorf("%+v", all)
	}
	if code, says := connects(shows().Stands); code != http.StatusOK {
		t.Errorf("%d %s", code, says)
	}
	if all := accountsNow(t, state); len(all) != 1 || all[0].Rests() {
		t.Errorf("connected once more: %+v", all)
	}
}
