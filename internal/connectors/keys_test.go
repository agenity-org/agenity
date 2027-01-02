package connectors

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/builtin"
	"github.com/agenity-org/agenity/internal/keychain"
)

// moorKeys is a safe in the form that Agenity speaks.
func moorKeys(t *testing.T) (string, map[string]string) {
	all := map[string]string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, is := strings.CutPrefix(r.URL.Path, "/keys/")
		value, there := all[key]
		switch {
		case r.Header.Get("Authorization") != "Bearer s3cret" || !is:
			w.WriteHeader(http.StatusUnauthorized)
		case r.Method == http.MethodPut:
			var a struct{ Value string }
			_ = json.NewDecoder(r.Body).Decode(&a)
			all[key] = a.Value
		case !there:
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodGet:
			_ = json.NewEncoder(w).Encode(map[string]string{"value": value})
		case r.Method == http.MethodDelete:
			delete(all, key)
			w.WriteHeader(http.StatusNoContent)
		}
	}))
	t.Cleanup(s.Close)
	return s.URL, all
}

// A safe of somebody else does the job once it is chosen, and no line of the program knows it. Before that, and after, what lies there is found.
func TestASafeOfSomebodyElse(t *testing.T) {
	alone(t)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	at, lies := moorKeys(t)
	accounts := map[string]string{"hills.account": "s3cret"}
	s, _ := added(t, hills("{kind: keys, address: \""+at+"\"}", hillsKey), accounts)
	chosen := "hills"
	all := keychain.All(func() keychain.Elsewhere { return s.Keeps(chosen) })
	const key = "automation/0190-a/call"
	if err := all.Set(key, "opens"); err != nil || lies[key] != "opens" {
		t.Fatalf("it has %v (%v)", lies, err)
	}
	for _, chosen = range []string{"", builtin.Nobody, "hills"} {
		if is, err := all.Get(key); err != nil || is != "opens" {
			t.Errorf("with %q chosen: %q %v", chosen, is, err)
		}
	}
	it, _ := s.Get("hills")
	if says, err := s.try(t.Context(), it, it.Gives[0]); err != nil || says != "It kept a secret, gave it back and took it away." || len(lies) != 1 {
		t.Errorf("tried: %q %v, and it has %v", says, err, lies)
	}

	why := func(want string) {
		t.Helper()
		if now := s.Keeps("hills"); now.Chosen.Store != nil || now.Why == nil || now.Why.Error() != want {
			t.Errorf("it says %v, want %q", now.Why, want)
		}
	}
	accounts["hills.account"] = ""
	if why("Hills has no account"); len(s.Keeps("").Others) != 0 {
		t.Error("nobody has connected it, and it is asked")
	}
	accounts["hills.account"] = "s3cret"
	if err := s.Switch("hills", Keys, "hills", false); err != nil {
		t.Fatal(err)
	}
	if why("Hills is switched off"); len(s.Keeps("").Others) != 0 {
		t.Error("it is switched off, and asked")
	}
	if now := s.Keeps(builtin.Gone); now.Why == nil {
		t.Error("who was chosen was taken away, and nobody says it")
	}
}

// One with a form of its own needs a folder with an adapter.
func TestASafeThroughAnAdapter(t *testing.T) {
	alone(t)
	f := hills("{kind: keys}", adapted)
	f["run"] = []byte(`#!/bin/bash
[ "$AGENITY_ACCOUNT" = s3cret ] || { printf 'Status: 401\n\n'; exit; }
case "$REQUEST_METHOD $PATH_INFO" in
"GET /keys/a/b") printf 'Content-Type: application/json\n\n{"value":"opens"}' ;;
*) printf 'Status: 404\n\n' ;;
esac
`)
	s, _ := added(t, f, map[string]string{"hills.account": "s3cret"})
	s.Boxes(&stage{t: t})
	now := s.Keeps("hills")
	if now.Why != nil || now.Chosen.Name != "Hills" {
		t.Fatalf("%+v", now)
	}
	if is, err := now.Chosen.Get("a/b"); err != nil || is != "opens" {
		t.Errorf("%q %v", is, err)
	}
	if _, err := now.Chosen.Get("other"); !errors.Is(err, keychain.ErrNotFound) {
		t.Errorf("one that is not there: %v", err)
	}
	if err := now.Chosen.Set("other", "x"); err == nil || errors.Is(err, keychain.ErrNotFound) {
		t.Errorf("it kept nothing, and that is %v", err)
	}
}

// The places of Agenity itself have names in the same list, and nobody else runs in the image.
func TestASafeThatCannotBe(t *testing.T) {
	alone(t)
	s := &Shelf{}
	if err := s.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	address := "{kind: keys, address: \"https://keys.example.com\"}"
	for _, id := range keychain.Taken {
		f := hills(address, "")
		f[FileName] = []byte(strings.Replace(string(f[FileName]), "id: hills", "id: "+id, 1))
		if _, err := s.Read(f, nil, nil); err == nil || !strings.Contains(err.Error(), "a place of Agenity itself") {
			t.Errorf("%s: %v", id, err)
		}
	}
	if _, err := s.Read(hills("{kind: keys, form: image}", ""), nil, nil); err == nil || !strings.Contains(err.Error(), "image") {
		t.Errorf("one of a person in the image: %v", err)
	}
	if !OneDoes(Keys) || !Itself(Keys) || Itself(Map) {
		t.Error("without a choice this computer keeps the secrets, and nobody draws the map")
	}
	for _, it := range s.CanDo(Keys) { // and no tool of the image is taken by itself
		if now := s.Keeps(""); now.Chosen.Store != nil || slices.ContainsFunc(now.Others, func(p keychain.Place) bool { return p.ID == it.ID }) {
			t.Errorf("nobody has connected %s, and it is asked", it.Name)
		}
	}
}
