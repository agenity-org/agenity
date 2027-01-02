package runtimehttp

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/runtime"
	"github.com/agenity-org/agenity/internal/speech"
	"github.com/agenity-org/agenity/internal/vault"
)

// mill is a made-up provider, and an installation has voices of it in files of its own.
const mill = "version: agenity.org/v1\nkind: connector\nid: mill\nname: Mill\nabout: A made-up provider.\ngives: [{kind: tools, address: \"http://127.0.0.1:1\"}]\n"

// noVoiceOutside is a register in which no test asks a service outside of this machine.
func noVoiceOutside(t *testing.T) string {
	t.Helper()
	connectorstest.Brings(t, mill)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "better.yaml"), []byte("version: agenity.org/v1\nkind: voice\nid: better\nname: Natural voice\nabout: Better.\nspeaks: {model: mouth, voices: [anna]}\nat: [{place: mill, address: \"http://127.0.0.1:1\", account: mill-api}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	program := `{image: "voice:1", memory_mib: 1, cores: 1}`
	if err := os.WriteFile(filepath.Join(dir, "card.yaml"), []byte("version: agenity.org/v1\nkind: voice\nid: card\nname: The rented voice\nabout: Better.\nspeaks: {model: mouth, voices: [anna]}\nat: [{place: mill, address: \"http://127.0.0.1:1\", account: mill-api, speaks: "+program+"}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

type keysOf struct{ v *vault.Vault }

func (k keysOf) ListByProvider(kind string) (all []runtime.VaultCredMeta) {
	for _, c := range k.v.ForUse(kind) {
		all = append(all, runtime.VaultCredMeta{ID: c.ID, Provider: c.Provider, Label: c.Label})
	}
	return all
}
func (k keysOf) GetValue(id string, to connectors.To) (string, error) { return k.v.GetValue(id, to) }
func (k keysOf) IsOneOf(kind, value string) bool                      { return k.v.IsOneOf(kind, value) }
func (k keysOf) Delete(id string) error                               { return k.v.Delete(id) }

// A person chooses who listens and who speaks, apart from each other, and switches both off.
// The key for a service of their own goes to its address and to no other, and never back.
func TestAPersonChoosesTheVoice(t *testing.T) {
	const key = "the-key-of-my-service"
	var mu sync.Mutex
	keys := map[string][]string{} // that came to each service
	service := func(name string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			keys[name] = append(keys[name], r.Header.Get("Authorization"))
			mu.Unlock()
			if r.URL.Path == speech.Listens {
				_, _ = io.WriteString(w, `{"text":"from `+name+`"}`)
				return
			}
			_, _ = w.Write(speech.Silence)
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	first, second := service("first"), service("second")
	h := newHousehold(t)
	t.Setenv("CHEPHERD_REGISTER_DIR", noVoiceOutside(t))
	connectorstest.ComesWith(t, connectorstest.NearVoice, connectorstest.PageVoice)
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	h.person.Vault = v
	h.rt.SetVault(keysOf{v})
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	call := func(method, path, body string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest(method, door.URL+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+h.person.AuthToken)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if strings.Contains(string(b), key) {
			t.Errorf("%s %s gives the key away", method, path)
		}
		return r.StatusCode, strings.TrimSpace(string(b))
	}
	state := func(body string) (st runtime.VoiceState) {
		t.Helper()
		if err := json.Unmarshal([]byte(body), &st); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		return st
	}
	if _, got := call("GET", "/api/v1/voice", ""); state(got).Chosen || state(got).Listen.State != "ready" || len(state(got).Voices) != 6 {
		t.Errorf("at first: %s", got)
	}

	mine := func(address, more string) string {
		return `{"listen":{"voice":"own","place":"service"},"speak":{"voice":"browser","place":"browser"},"own":{"address":"` + address + `","listen":"ear"` + more + `}}`
	}
	for body, why := range map[string]string{
		"{": "This is no choice of a voice.",
		`{"listen":{"voice":"own","place":"service"}}`:                                               "The address of the service is missing.",
		`{"speak":{"voice":"own","place":"service"},"own":{"address":"` + first + `","speak":"mo"}}`: "The model that speaks or its voice is missing.",
		`{"speak":{"voice":"better","place":"mill"}}`:                                                "Natural voice cannot be used yet: Mill does not answer.",
		mine("javascript:alert(1)", ""):                                                              `"javascript:alert(1)" is no address, such as https://voice.example.com/v1.`,
		`{"listen":{"voice":"small","place":"moon"}}`:                                                `There is no voice "small" at "moon" for this.`,
	} {
		var said struct{ Error string }
		code, got := call("PUT", "/api/v1/voice", body)
		_ = json.Unmarshal([]byte(got), &said)
		if code != 400 || said.Error != why {
			t.Errorf("%s: %d %s, want %s", body, code, got, why)
		}
	}
	if len(v.List()) > 0 {
		t.Error("the key of a choice that was refused is stored")
	}

	code, got := call("PUT", "/api/v1/voice", mine(first+"/", `,"key":" `+key+` "`))
	if st := state(got); code != 200 || !st.Chosen || st.Listen.Name != "Your own service" || st.Listen.State != "ready" || st.Speak.Name != "" || st.Own.Address != first || st.Own.KeyID == "" {
		t.Errorf("a service of one's own: %d %s", code, got)
	}
	if _, got := call("POST", "/api/v1/speech/listen", "a sound"); got != `{"text":"from first"}` {
		t.Error(got)
	}
	if code, _ := call("POST", "/api/v1/speech/say", `{"text":"x"}`); code != 404 {
		t.Errorf("the browser speaks: %d", code)
	}
	call("PUT", "/api/v1/voice", mine(first, `,"speak":"mouth","voice":"anna"`)) // without the key: it is there
	if _, got := call("POST", "/api/v1/speech/listen", "a sound"); got != `{"text":"from first"}` {
		t.Error(got)
	}
	call("PUT", "/api/v1/voice", mine(second, ""))
	if _, got := call("POST", "/api/v1/speech/listen", "a sound"); got != `{"text":"from second"}` {
		t.Error(got)
	}
	mu.Lock()
	for name, want := range map[string]string{"first": "Bearer " + key, "second": ""} {
		for i, got := range keys[name] {
			if got != want {
				t.Errorf("call %d to the %s address comes with %q", i, name, got)
			}
		}
	}
	mu.Unlock()
	if env, _ := v.EnvFor(nil); len(env) > 0 {
		t.Errorf("agents get it: %v", env)
	}

	if _, got := call("PUT", "/api/v1/voice", `{}`); state(got).Listen.State != "off" || state(got).Speak.State != "off" || !state(got).Chosen || state(got).Own == nil {
		t.Errorf("off: %s", got)
	}
	if code, _ := call("POST", "/api/v1/speech/listen", "a sound"); code != 404 {
		t.Errorf("off, and it listens: %d", code)
	}
}

// The page hears that a voice is not ready, and takes the browser.
func TestAVoiceThatIsNotReady(t *testing.T) {
	h := newHousehold(t) // its podman never comes back from a start
	t.Setenv("CHEPHERD_REGISTER_DIR", noVoiceOutside(t))
	connectorstest.ComesWith(t, connectorstest.NearVoice, connectorstest.PageVoice)
	if err := h.rt.ChooseVoice(runtime.VoiceChoice{Listen: runtime.VoicePick{Voice: "small", Place: "here"}}); err != nil {
		t.Fatal(err)
	}
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	req, _ := http.NewRequest("POST", door.URL+"/api/v1/speech/listen", strings.NewReader("a sound"))
	req.Header.Set("Authorization", "Bearer "+h.person.AuthToken)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if b, _ := io.ReadAll(r.Body); r.StatusCode != 502 || !strings.Contains(string(b), "Private voice is not ready. ") {
		t.Errorf("%d %s", r.StatusCode, b)
	}
}

// The account of a provider is connected with a yes there: twice, and still one key is kept. The page
// never gets it.
func TestAPersonConnectsTheAccountForTheVoice(t *testing.T) {
	var given atomic.Int32
	grid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/device/code" {
			_, _ = io.WriteString(w, `{"device_code":"d","user_code":"ABCD","verification_uri":"https://grid.example/yes","expires_in":60,"interval":1}`)
			return
		}
		_, _ = fmt.Fprintf(w, `{"access_token":"grid-key-%d"}`, given.Add(1))
	}))
	defer grid.Close()
	h, dir := newHousehold(t), t.TempDir()
	connectorstest.Brings(t, mill)
	if err := os.WriteFile(filepath.Join(dir, "better.yaml"), []byte("version: agenity.org/v1\nkind: voice\nid: better\nname: Natural voice\nabout: Better.\nspeaks: {model: mouth, voices: [anna]}\nat: [{place: mill, address: \""+grid.URL+"\", account: mill-api, connect: \""+grid.URL+"/device\", scope: ai}]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CHEPHERD_REGISTER_DIR", dir)
	v, err := vault.Open(filepath.Join(t.TempDir(), "vault.json"))
	if err != nil {
		t.Fatal(err)
	}
	h.person.Vault = v
	h.rt.SetVault(keysOf{v})
	door := httptest.NewServer(h.person.Handler())
	defer door.Close()
	connect := func(body string) (int, string) {
		t.Helper()
		req, _ := http.NewRequest("POST", door.URL+"/api/v1/voice/connect", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+h.person.AuthToken)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, strings.TrimSpace(string(b))
	}
	for n := int32(1); n <= 2; n++ {
		if code, said := connect(`{"voice":"better","place":"mill"}`); code != 200 || said != `{"url":"https://grid.example/yes","code":"ABCD"}` {
			t.Fatalf("%d %s", code, said)
		}
		want := fmt.Sprintf("grid-key-%d", n)
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(20 * time.Millisecond) {
			if all := v.ListByProvider("mill-api"); len(all) == 1 {
				if key, _ := v.GetValue(all[0].ID, connectors.InHand()); key == want && all[0].Label == "Mill" {
					break
				}
			}
			if time.Now().After(end) {
				t.Fatalf("no %s: %+v", want, v.ListByProvider("mill-api"))
			}
		}
	}
	if code, said := connect(`{"voice":"browser","place":"browser"}`); code != 502 || !strings.Contains(said, "There is no account to connect for this voice.") {
		t.Errorf("the voice of the browser: %d %s", code, said)
	}
	if code, _ := connect(`x`); code != 400 {
		t.Errorf("no voice: %d", code)
	}
}
