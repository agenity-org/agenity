package runtime

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/speech"
)

func sumOf(body string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(body))) }

// earFrom is a register with an ear in the page whose two files come from this address.
func earFrom(t *testing.T, address string, files map[string]string) {
	t.Helper()
	list := ""
	for _, name := range []string{"voices", "model"} {
		list += fmt.Sprintf("\n      - {name: %s, sha256: %s, bytes: %d", name, sumOf(files[name]), len(files[name]))
		if name == "model" {
			list += ", languages: [en, tr]"
		}
		list += "}"
	}
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "device.yaml"), `version: agenity.org/v1
kind: voice
id: device
name: This device
about: Private.
listens: {languages: [en, tr]}
at:
  - place: device
    from: `+address+`/
    files:`+list+"\n")
	register.Changed()
}

func TestTheModelForThePageIsFetchedOnceAndOnlyTheRightOne(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	good := map[string]string{"voices": "finds speech", "model": "knows English"}
	var calls, now, most atomic.Int32
	var mu sync.Mutex
	does := func(w http.ResponseWriter, name string) { fmt.Fprint(w, good[name]) }
	change := func(f func(http.ResponseWriter, string)) { mu.Lock(); does = f; mu.Unlock() }
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if n := now.Add(1); n > most.Load() {
			most.Store(n)
		}
		defer now.Add(-1)
		time.Sleep(20 * time.Millisecond)
		mu.Lock()
		f := does
		mu.Unlock()
		f(w, strings.TrimPrefix(r.URL.Path, "/"))
	}))
	defer source.Close()
	earFrom(t, source.URL, good)
	model, voices := sumOf(good["model"]), sumOf(good["voices"])
	at := func(sum string) string { return filepath.Join(r.stateDir, "ear", sum) }
	get := func(sum string) error {
		t.Helper()
		path, err := r.VoiceFile(t.Context(), sum)
		if err == nil && path != at(sum) {
			t.Errorf("it lies at %s", path)
		}
		return err
	}
	kept := func() (names []string) {
		all, _ := os.ReadDir(filepath.Join(r.stateDir, "ear"))
		for _, f := range all {
			names = append(names, f.Name())
		}
		return names
	}
	host := strings.TrimPrefix(source.URL, "http://")

	if err := get(sumOf("another")); !errors.Is(err, ErrNoVoiceFile) || calls.Load() != 0 {
		t.Errorf("a file of nobody: %v, %d calls", err, calls.Load())
	}
	for _, c := range []struct {
		what, want string
		does       func(http.ResponseWriter, string)
	}{
		{"another file of the same length", "is not the file that Agenity expects", func(w http.ResponseWriter, name string) { fmt.Fprint(w, strings.ToUpper(good[name])) }},
		{"a longer one", "is not the file that Agenity expects", func(w http.ResponseWriter, name string) { fmt.Fprint(w, good[name]+"!") }},
		{"a shorter one", "is not the file that Agenity expects", func(w http.ResponseWriter, name string) { fmt.Fprint(w, good[name][:3]) }},
		{"it breaks off", "this Agenity does not reach " + host, func(w http.ResponseWriter, name string) {
			w.Header().Set("Content-Length", fmt.Sprint(len(good[name])))
			fmt.Fprint(w, good[name][:3])
		}},
		{"nobody has it", host + " answers with 404", func(w http.ResponseWriter, _ string) { http.Error(w, "gone", 404) }},
		{"it sends on to a service of this machine", host + " answers with 302", func(w http.ResponseWriter, _ string) {
			w.Header().Set("Location", source.URL+"/voices")
			w.WriteHeader(302)
		}},
	} {
		change(c.does)
		before := calls.Load()
		if err := get(model); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", c.what, err, c.want)
		}
		if calls.Load() != before+1 {
			t.Errorf("%s: asked %d times", c.what, calls.Load()-before)
		}
		if k := kept(); len(k) != 0 {
			t.Errorf("%s: it keeps %v", c.what, k)
		}
	}

	// Many pages ask at once, and one of them goes away.
	change(func(w http.ResponseWriter, name string) { fmt.Fprint(w, good[name]) })
	write(t, at(sumOf("the model of last year")), "old")
	before := calls.Load()
	most.Store(0)
	gone, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := r.VoiceFile(gone, model); !errors.Is(err, context.Canceled) {
		t.Errorf("who has gone away: %v", err)
	}
	var all sync.WaitGroup
	for range 5 {
		for _, sum := range []string{model, voices} {
			all.Go(func() {
				if _, err := r.VoiceFile(t.Context(), sum); err != nil {
					t.Error(err)
				}
			})
		}
	}
	all.Wait()
	if got := calls.Load() - before; got != 2 || most.Load() != 1 {
		t.Errorf("two files with %d calls, %d at once", got, most.Load())
	}
	if k := strings.Join(kept(), " "); len(kept()) != 2 || !strings.Contains(k, model) || !strings.Contains(k, voices) {
		t.Errorf("it keeps %s, want the two and not the old one", k)
	}
	if got := mustRead(t, at(model)); got != good["model"] {
		t.Errorf("it is %q", got)
	}
	source.Close()
	if err := get(model); err != nil {
		t.Errorf("without a network, and it is there: %v", err)
	}
	if err := os.Remove(at(model)); err != nil {
		t.Fatal(err)
	}
	if err := get(model); err == nil || err.Error() != "what it needs to listen cannot be fetched: this Agenity does not reach "+host {
		t.Errorf("without a network: %v", err)
	}
}

func TestASourceThatSaysNothingIsLeft(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	r.ear.silence = 50 * time.Millisecond
	over := make(chan struct{})
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprint(w, "knows")
		w.(http.Flusher).Flush()
		<-over
	}))
	defer source.Close()
	defer close(over)
	earFrom(t, source.URL, map[string]string{"voices": "finds speech", "model": "knows English"})
	if _, err := r.VoiceFile(t.Context(), sumOf("knows English")); err == nil || !strings.Contains(err.Error(), "does not reach") {
		t.Errorf("%v", err)
	}
}

// The page listens itself, so nothing is asked of a service, and nothing has to run.
func TestAVoiceThatListensInThePage(t *testing.T) {
	r, _ := sharedHomeRuntime(t)
	t.Setenv("CHEPHERD_REGISTER_DIR", nobodyThere(t))
	earFrom(t, "http://127.0.0.1:1", map[string]string{"voices": "finds speech", "model": "knows English"})
	device, browser := VoicePick{"device", register.OnDevice}, VoicePick{register.InBrowser, register.InBrowser}
	if now, _, done := r.Speech(speech.Listens); now.VoicePick != browser || now.Files != nil {
		t.Errorf("before anybody has chosen: %+v", now)
	} else {
		done()
	}
	if err := r.ChooseVoice(VoiceChoice{Listen: device, Speak: device}); err == nil {
		t.Error("it speaks")
	}
	if err := r.ChooseVoice(VoiceChoice{Listen: device, Speak: browser}); err != nil {
		t.Fatal(err)
	}
	st := r.Voice()
	if n := st.Listen; n.Name != "This device" || n.State != VoiceReady || n.Reason != "" || strings.Join(n.Languages, " ") != "en tr" || len(n.Files) != 2 {
		t.Errorf("who listens: %+v", n)
	}
	if st.Speak.VoicePick != browser || st.Speak.State != VoiceReady {
		t.Errorf("who speaks: %+v", st.Speak)
	}
	if o, _ := option(t, r, "device", register.OnDevice); o.Missing != "" || o.NeedsKey != "" || len(o.Files) != 2 {
		t.Errorf("the choice: %+v", o)
	}
	if len(r.voice.programs) != 0 {
		t.Error("a program runs for it")
	}
}
