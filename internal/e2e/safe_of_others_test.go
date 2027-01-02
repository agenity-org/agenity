package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/board/boardtest"
)

// Somebody adds a safe of their own and chooses it (docs/adr/0102). No line of the program knows it. What was noted before opens as it did,
// the secrets lie there, and while it is switched off one sentence says so and nothing is lost. Then this computer keeps them again.
func TestASafeOfSomebodyElseKeepsTheSecrets(t *testing.T) {
	var turn sync.Mutex
	lies := map[string]string{}
	moor := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		turn.Lock()
		defer turn.Unlock()
		key, is := strings.CutPrefix(r.URL.Path, "/keys/")
		value, there := lies[key]
		switch {
		case !is:
			w.WriteHeader(http.StatusTeapot)
		case r.Method == http.MethodPut:
			var a struct{ Value string }
			_ = json.NewDecoder(r.Body).Decode(&a)
			lies[key] = a.Value
		case !there:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodDelete:
			delete(lies, key)
		default:
			_ = json.NewEncoder(w).Encode(map[string]string{"value": value})
		}
	}))
	defer moor.Close()

	h := newHouse(t, ".local/state/chepherd", "repos/shop/.git")
	h.starts()
	does := func(method, path string, body any, want int) string {
		t.Helper()
		code, says := h.send(method, "/api/v1"+path, body)
		if code != want {
			t.Errorf("%s %s: %d %s, want %d", method, path, code, says, want)
		}
		return says
	}
	// seen is what she reads on her page, and how many secrets the safe has.
	seen := func(what, place string, n int) {
		t.Helper()
		var is struct {
			Things      []struct{ Text string }
			Place, Safe string
		}
		says := does(http.MethodGet, "/mine", nil, http.StatusOK)
		if err := json.Unmarshal([]byte(says), &is); err != nil || len(is.Things) != 1 || is.Things[0].Text != "No cents." || (is.Place == "moor") != (place == "Moor") || is.Safe != place {
			t.Errorf("%s: %s", what, says)
		}
		turn.Lock()
		defer turn.Unlock()
		if len(lies) != n {
			t.Errorf("%s: the safe has %d secrets, want %d", what, len(lies), n)
		}
	}
	does(http.MethodPost, "/mine", map[string]any{"text": "No cents."}, http.StatusCreated)
	seen("before", "", 0)
	git := boardtest.New(t, "gitea")
	does(http.MethodPost, "/git-providers", map[string]any{"kind": "gitea", "repo_url": git.URL, "token": git.Token}, http.StatusOK)
	var made struct{ ID string }
	if err := json.Unmarshal([]byte(does(http.MethodPost, "/automations", map[string]any{"project": git.Repo(), "name": "Counts", "does": "Count the loaves.", "when": map[string]any{"call": true, "zone": "UTC"}, "may": []string{"ticket"}}, http.StatusOK)), &made); err != nil || made.ID == "" {
		t.Fatalf("%v %v", made, err)
	}

	var read struct{ Sum string }
	if err := json.Unmarshal([]byte(does(http.MethodPost, "/connectors/read", map[string]any{"files": map[string][]byte{"moor/connector.yaml": []byte(
		"version: agenity.org/v1\nkind: connector\nid: moor\nname: Moor\nabout: A made-up safe.\ngives: [{kind: keys, address: \"" + moor.URL + "\"}]\n")}}, http.StatusOK)), &read); err != nil {
		t.Fatal(err)
	}
	does(http.MethodPost, "/connectors", map[string]any{"sum": read.Sum}, http.StatusOK)
	h.starts()
	seen("nobody has chosen it", "", 0)

	by := func(who string) map[string]any { return map[string]any{"by": who} }
	does(http.MethodPut, "/connectors/jobs/keys", map[string]any{"by": "moor", "project": "shop"}, http.StatusBadRequest)
	does(http.MethodPut, "/connectors/jobs/keys", by("moor"), http.StatusOK)
	seen("it was chosen", "Moor", 1)
	secret := "/automations/" + made.ID + "/secret"
	does(http.MethodPost, secret, nil, http.StatusOK)
	h.starts()
	seen("after a start", "Moor", 2)

	on := func(is bool) map[string]any { return map[string]any{"kind": "keys", "gift": "moor", "on": is} }
	does(http.MethodPut, "/connectors/moor", on(false), http.StatusOK)
	h.starts()
	for want, says := range map[string]string{
		"its key lies in Moor and cannot be opened now":      does(http.MethodGet, "/mine", nil, http.StatusServiceUnavailable),
		"The secret was not kept. Moor is switched off.":     does(http.MethodPost, secret, nil, http.StatusServiceUnavailable),
		`"why":"Moor is switched off. No new secret is kept`: does(http.MethodGet, "/connectors", nil, http.StatusOK),
	} {
		if !strings.Contains(says, want) {
			t.Errorf("while it is switched off it says %s, want %q", says[max(0, strings.Index(says, `"jobs"`)):], want)
		}
	}
	does(http.MethodPut, "/connectors/moor", on(true), http.StatusOK)
	seen("it is there again", "Moor", 2)

	does(http.MethodPut, "/connectors/jobs/keys", by("nobody"), http.StatusOK)
	seen("this computer keeps them again", "", 1) // the secret of the automation stays, and is found there
	does(http.MethodPost, secret, nil, http.StatusOK)
	seen("there is a new one", "", 0)
	if t.Failed() {
		fmt.Println(h.output())
	}
}
