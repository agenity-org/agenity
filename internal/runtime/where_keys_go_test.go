package runtime

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	limits "github.com/agenity-org/agenity/internal/quota"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/speech"
	"github.com/agenity-org/agenity/internal/vault"
)

// theStore is the real store of accounts, as an Agenity that runs gives it to this package.
type theStore struct{ *vault.Vault }

func (s theStore) ListByProvider(kind string) (all []VaultCredMeta) {
	for _, c := range s.ForUse(kind) {
		all = append(all, VaultCredMeta{ID: c.ID, Provider: c.Provider, Label: c.Label})
	}
	return all
}

// dalesHost is a service that notes the account of each call.
func dalesHost(t *testing.T) (at string, heard func() string) {
	var mu sync.Mutex
	var all []string
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		all = append(all, strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"programs":[]}`))
	}))
	t.Cleanup(s.Close)
	return s.URL, func() string {
		mu.Lock()
		defer mu.Unlock()
		is := ""
		if i := slices.IndexFunc(all, func(key string) bool { return key != "" }); i >= 0 {
			is = all[i]
		}
		all = nil
		return is
	}
}

// Everything in this package that asks the store for an account gets it only for where its person gave it. Dale, which a person
// has added, gives one of each kind. It moves, and then nobody gets the account before its person says yes to the new place.
// internal/vault/callers_test.go has the list of all who ask.
func TestEveryoneWhoAsksForAnAccountNamesWhereItGoes(t *testing.T) {
	r, _ := voiceEngine(t, "podman")
	t.Setenv("HOME", t.TempDir())
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	r.SetVault(theStore{v})
	if err = connectors.Here.Open(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	away := t.TempDir()
	t.Cleanup(func() { _ = connectors.Here.Open(away) })
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "harbour.yaml"), `version: agenity.org/v1
kind: program
id: harbour
name: Harbour
about: A made-up program.
command: {binary: /usr/bin/harbour}
speaks: [openai-chat]
any_source: true
keys: [{env: HARBOUR_KEY, from: dale.account}]
`)
	first, firstHeard := dalesHost(t)
	second, secondHeard := dalesHost(t)
	moves := func(at string) {
		t.Helper()
		it, err := connectors.Here.Read(connectors.Files{connectors.FileName: []byte(strings.ReplaceAll(`version: agenity.org/v1
kind: connector
id: dale
name: Dale
about: A made-up provider.
gives:
  - {kind: models, form: openai-chat, address: AT/v1, models: [{id: large}], plan: {ask: AT/limits, form: kimi}}
  - {kind: voice, address: AT/v1, listens: {model: ear}, speaks: {model: mouth, voices: [anna]}}
  - {kind: place, form: places, address: AT}
asks: [{id: account, name: Dale account}]
`, "AT", at))}, nil, nil)
		if err == nil {
			err = connectors.Here.Yes(it, "a file", "")
		}
		if err != nil {
			t.Fatal(err)
		}
		r.voice.mu.Lock()
		r.voice.chosen = &VoiceChoice{Listen: VoicePick{"dale", "dale"}, Speak: VoicePick{"dale", "dale"}}
		r.voice.mu.Unlock()
	}
	moves(first)

	const kind, key = "dale.account", "a-key-of-grace"
	noted := func(string) error { return nil }
	id, err := v.SetFor("", kind, "of Grace", "", key, connectors.Here.GoesTo(kind), noted)
	if err != nil {
		t.Fatal(err)
	}
	own, err := v.SetFor("", "voice-service", "of Grace", "", key, []string{first}, noted)
	if err != nil {
		t.Fatal(err)
	}
	var asked string // what the maker of the plan hears
	r.mu.Lock()
	r.shifts.plans.begin()
	r.shifts.plans.ask = func(_ register.Plan, with string) ([]limits.Limit, error) { asked = with; return nil, nil }
	r.mu.Unlock()
	program := func() register.Program {
		p, ok := register.Current().Program("harbour")
		if !ok {
			t.Fatal("the register has no such program")
		}
		return p
	}
	source := func() modelSource {
		s, ok := sourceOf(program(), "dale/large")
		if !ok {
			t.Fatal("Dale gives no model")
		}
		return s
	}
	at, heard := first, firstHeard
	everyone := map[string]func() string{
		"a model": func() string { return r.gateKey(source(), "", Order{}) },
		"a model with this account chosen": func() string {
			return r.gateKey(source(), id, Order{})
		},
		"the first model of a program": func() string {
			return map[bool]string{true: key}[r.firstModel(program(), Order{}) == "dale/large"]
		},
		"the limits of a plan": func() string {
			asked = ""
			r.askNow(planAccount{ClaudeAccount{ID: id}, source().provider}, time.Now(), false)
			return asked
		},
		"the limits for a key that is typed": func() string {
			asked = ""
			given := v.ListByProvider(kind)[0]
			if err := r.TakesPlan(kind, key, slices.DeleteFunc(connectors.Here.GoesTo(kind), func(at string) bool { return slices.Contains(given.Rests, at) })); err != nil {
				t.Error(err)
			}
			return asked
		},
		"the voice that listens": func() string { _, s, done := r.Speech(speech.Listens); defer done(); return s.Key },
		"the voice that speaks":  func() string { _, s, done := r.Speech(speech.Speaks); defer done(); return s.Key },
		"a voice of one's own": func() string {
			r.voice.mu.Lock()
			defer r.voice.mu.Unlock()
			_, s, _ := r.who(&VoiceChoice{Listen: VoicePick{"own", register.AtService}, Own: &OwnVoice{Address: at + "/v1", Listen: "ear", KeyID: own}}, speech.Listens)
			if s.Address != at+"/v1" {
				t.Errorf("it is called at %q", s.Address)
			}
			return s.Key
		},
		"a rented computer": func() string {
			return rented{r}.key(register.ProgramOrder{At: "dale", On: "dale", From: at, Account: kind})
		},
		"a place": func() string {
			p, err := connectors.Here.Place("dale", "dale", "", false)
			if err != nil {
				t.Fatal(err)
			}
			heard()
			_, _ = p.List(t.Context())
			return heard()
		},
		"a try": func() string {
			it, _ := connectors.Here.Get("dale")
			heard()
			connectors.Here.Try(t.Context(), it, r.KeyOf)
			return heard()
		},
		"the variables of a program": func() string {
			all := r.agentAuthEnv(SpawnSpec{AgentSlug: "harbour"})
			return strings.TrimPrefix(strings.Join(all, "\n"), "HARBOUR_KEY=")
		},
		"the file with the sign-in of a program": func() string {
			dir := t.TempDir()
			r.materializeGenericOAuthSecrets(SpawnSpec{AgentSlug: "harbour", ClaudeTokenID: id}, dir, signInFile{"harbour", register.SignIn{From: kind, Secret: "harbour", File: ".harbour/key"}})
			b, _ := os.ReadFile(filepath.Join(dir, "harbour"))
			return string(b)
		},
		"the variables of a start": func() string {
			all, err := v.EnvWithout(func(string, string) bool { return false })
			if err != nil {
				t.Fatal(err)
			}
			for _, one := range all {
				return one
			}
			return ""
		},
	}
	gives := func(when, want string) {
		t.Helper()
		for what, ask := range everyone {
			if what == "the variables of a start" { // a connector that a person has added names no variable
				if is := ask(); is != "" {
					t.Errorf("%s, %s: %q", when, what, is)
				}
			} else if is := ask(); is != want {
				t.Errorf("%s, %s gets %q, want %q", when, what, is, want)
			}
		}
	}
	gives("as it was given", key)
	moves(second)
	at, heard = second, secondHeard
	gives("at another place", "")
	if is := firstHeard() + secondHeard(); is != "" {
		t.Errorf("a service has heard %q", is)
	}
	for _, one := range []string{id, own} {
		if err = v.GiveFor(one, []string{second}); err != nil {
			t.Fatal(err)
		}
	}
	gives("after the yes", key)
}

// What the installation brings for a service goes where the installation says, and nowhere that a person types.
func TestTheKeyOfTheInstallationGoesWhereTheInstallationSays(t *testing.T) {
	r, _ := voiceEngine(t, "podman")
	file := filepath.Join(t.TempDir(), "key")
	write(t, file, "of-the-house\n")
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "house.yaml"), `version: agenity.org/v1
kind: provider
id: house
name: House
account: house-api
env: HOUSE_KEY
key_file: `+file+`
offers: {openai-chat: "https://models.house.example/v1"}
models: [{id: big}]
`)
	register.Changed()
	for address, want := range map[string]string{
		"https://models.house.example/v1/chat": "of-the-house",
		"https://else.house.example/v1":        "",
		"http://models.house.example/v1":       "",
		"https://models.house.example:8443/":   "",
		"":                                     "",
	} {
		if is := KeyOfInstallation("house-api", connectors.At(address)); is != want {
			t.Errorf("to %q goes %q", address, is)
		}
		if is := r.KeyOf("house-api", connectors.At(address)); is != want {
			t.Errorf("for everybody, to %q goes %q", address, is)
		}
	}
	if is := KeyOfInstallation("house-api", connectors.InHand()); is != "of-the-house" {
		t.Errorf("a program here gets %q", is)
	}
	if is := KeyOfInstallation("house-api", connectors.To{}); is != "" {
		t.Errorf("without an address it is %q", is)
	}
}
