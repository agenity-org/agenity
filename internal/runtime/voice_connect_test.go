package runtime

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
)

// A person connects ioGrid with one click and a yes on its page. No key is typed, and the page of
// Agenity gets none.
func TestAnAccountForTheVoiceIsConnected(t *testing.T) {
	r, _ := voiceEngine(t, "podman")
	var offered atomic.Bool
	var answer atomic.Value // of the person: pending, access_denied or yes
	answer.Store("authorization_pending")
	grid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		body, _ := io.ReadAll(q.Body)
		switch {
		case strings.HasPrefix(q.URL.Path, "/v1/audio/"):
			if q.Header.Get("Authorization") != "Bearer of-ada" {
				http.Error(w, "who are you?", http.StatusUnauthorized)
			} else if string(body) == "{}" {
				http.Error(w, "the model is missing", http.StatusBadRequest)
			} else {
				listensAndSpeaks(w, q)
			}
		case !offered.Load():
			http.NotFound(w, q)
		case q.Method == http.MethodGet:
			w.WriteHeader(http.StatusMethodNotAllowed)
		case q.URL.Path == "/v1/device/code":
			_, _ = io.WriteString(w, `{"device_code":"d","user_code":"ABCD","verification_uri_complete":"https://grid.example/yes?code=ABCD","expires_in":600,"interval":1}`)
		case answer.Load() == "yes":
			_, _ = io.WriteString(w, `{"access_token":"of-ada"}`)
		default:
			w.WriteHeader(http.StatusBadRequest)
			_, _ = io.WriteString(w, `{"error":"`+answer.Load().(string)+`"}`)
		}
	}))
	t.Cleanup(grid.Close)
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "better.yaml"), strings.Replace(betterAt(grid.URL+"/v1"), "account: iogrid-api", "account: iogrid-api, connect: \""+grid.URL+"/v1/device\", scope: ai", 1))
	time.Sleep(1100 * time.Millisecond) // a change of the register counts after a second
	better := VoicePick{"better", register.OnIoGrid}
	keys := &fakeVault{creds: map[string]fakeCred{}}
	keep := func(kind, label, key string) error {
		keys.creds["k"] = fakeCred{meta: VaultCredMeta{ID: "k", Provider: kind, Label: label}, value: key}
		return nil
	}
	now := func() VoicePlaceOption { t.Helper(); o, _ := option(t, r, "better", register.OnIoGrid); return o }

	if o := now(); o.Missing != "ioGrid does not connect accounts so far." || o.NeedsKey != "" || o.Connecting != nil {
		t.Errorf("before ioGrid offers it: %+v", o)
	}
	if _, err := r.ConnectVoice(t.Context(), better, keep); err == nil || err.Error() != "ioGrid does not connect accounts so far." {
		t.Errorf("before ioGrid offers it: %v", err)
	}
	offered.Store(true)
	clear(r.voice.asked)
	if o := now(); o.Missing != "" || o.NeedsKey != "iogrid-api" || o.Connecting == nil || *o.Connecting != (VoiceConnect{}) {
		t.Errorf("to be connected: %+v", o)
	}

	answer.Store("access_denied")
	c, err := r.ConnectVoice(t.Context(), better, keep)
	if err != nil || c != (VoiceConnect{URL: "https://grid.example/yes?code=ABCD", Code: "ABCD"}) {
		t.Fatalf("%+v, %v", c, err)
	}
	if o := now(); o.Connecting == nil || o.Connecting.URL != c.URL {
		t.Errorf("while it waits: %+v", o)
	}
	comesTrue(t, "the person said no", func() bool {
		o := now()
		return o.Connecting != nil && o.Connecting.Reason == "The answer at ioGrid was no."
	})

	answer.Store("authorization_pending")
	if _, err := r.ConnectVoice(t.Context(), better, keep); err != nil {
		t.Fatal(err)
	}
	if _, err := r.ConnectVoice(t.Context(), better, keep); err != nil { // a second click
		t.Fatal(err)
	}
	r.SetVault(keys)
	answer.Store("yes")
	comesTrue(t, "it is connected", func() bool { o := now(); return o.NeedsKey == "" && o.Missing == "" && o.Connecting == nil })
	takeVoice(t, r, VoiceChoice{Listen: better, Speak: better})
	comesTrue(t, "it speaks", func() bool { return r.Voice().Speak.State == VoiceReady })
	if b, err := json.Marshal(r.Voice()); err != nil || strings.Contains(string(b), "of-ada") {
		t.Errorf("the page gets the key: %s, %v", b, err)
	}
	if _, err := r.ConnectVoice(t.Context(), inBrowser, keep); err == nil {
		t.Error("there is an account for the voice of the browser")
	}

	answer.Store("authorization_pending")
	if _, err := r.ConnectVoice(t.Context(), better, keep); err != nil {
		t.Fatal(err)
	}
	ended := make(chan struct{})
	go func() { defer close(ended); r.endVoice() }()
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Error("Agenity waits for the person when it ends")
	}
}
