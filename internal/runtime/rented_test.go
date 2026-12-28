package runtime

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/speech"
)

// grid is a stand-in for ioGrid's interface for programs, as docs/contracts/programs-v1.md in its
// repository says it.
type grid struct {
	mu       sync.Mutex
	key      string
	off      bool
	lose     bool   // it takes the next order, and no answer about that one arrives
	lost     string // the Idempotency-Key of that one
	programs []*rentedProgram
	runs     func(p *rentedProgram) http.Handler // what answers for one that is ready
	*httptest.Server
}

type rentedProgram struct {
	ID     string         `json:"id"`
	Name   string         `json:"name"`
	State  string         `json:"state"`
	Reason string         `json:"reason,omitempty"`
	Order  map[string]any `json:"-"`
	key    string
	does   http.Handler
	stop   func()
}

func newRentingGrid(t *testing.T) *grid {
	g := &grid{key: "grid-key", runs: func(*rentedProgram) http.Handler { return http.HandlerFunc(listensAndSpeaks) }}
	g.Server = httptest.NewServer(g)
	t.Cleanup(g.Close)
	return g
}

func (g *grid) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	no := func(status int, code string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"error": code, "message": code})
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.off {
		no(503, "programs_off")
		return
	}
	if r.Header.Get("X-Iogrid-Api-Key") != g.key && r.Header.Get("Authorization") != "Bearer "+g.key {
		no(401, "invalid_api_key")
		return
	}
	id, path, _ := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(r.URL.Path, "/v1/programs"), "/"), "/http")
	i := slices.IndexFunc(g.programs, func(p *rentedProgram) bool { return p.ID == id })
	switch {
	case id == "" && r.Method == http.MethodGet:
		_ = json.NewEncoder(w).Encode(map[string]any{"programs": g.programs})
	case id == "" && r.Method == http.MethodPost:
		key := r.Header.Get("Idempotency-Key")
		if g.lose {
			g.lose, g.lost = false, key
		}
		if had := slices.IndexFunc(g.programs, func(p *rentedProgram) bool { return p.key == key }); had >= 0 && g.lost != key {
			_ = json.NewEncoder(w).Encode(g.programs[had])
			return
		} else if had >= 0 {
			panic(http.ErrAbortHandler)
		}
		p := &rentedProgram{ID: fmt.Sprintf("p%d", len(g.programs)+1), key: key, State: "waiting", Reason: "No computer is free now."}
		_ = json.NewDecoder(r.Body).Decode(&p.Order)
		p.Name, _ = p.Order["name"].(string)
		p.does = g.runs(p)
		g.programs = append(g.programs, p)
		if g.lost == key {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(201)
		_ = json.NewEncoder(w).Encode(p)
	case i < 0:
		no(404, "not_found")
	case path != "":
		p := g.programs[i]
		if p.State != "ready" {
			no(503, "not_ready")
			return
		}
		r.URL.Path = path
		g.mu.Unlock()
		p.does.ServeHTTP(w, r)
		g.mu.Lock()
	case r.Method == http.MethodDelete:
		p := g.programs[i]
		if p.stop != nil {
			p.stop()
		}
		p.State, p.Reason = "stopped", ""
		w.WriteHeader(202)
		_ = json.NewEncoder(w).Encode(p)
	default:
		_ = json.NewEncoder(w).Encode(g.programs[i])
	}
}

// is lists the programs that are not over, such as "agenity-voice-card-speaks-0000: ready".
func (g *grid) is() (all []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range g.programs {
		if p.State != "stopped" && p.State != "failed" {
			all = append(all, p.Name+": "+p.State)
		}
	}
	slices.Sort(all)
	return all
}

func (g *grid) all(state, reason string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range g.programs {
		if p.State != "stopped" && p.State != "failed" {
			p.State, p.Reason = state, reason
		}
	}
}

func (g *grid) set(f func()) { g.mu.Lock(); defer g.mu.Unlock(); f() }

const cardOrder = `{image: "voice:1", args: [--port, "{port}", --host, "{host}", --threads, "{cores}"], env: {HOME: /tmp}, path: /v1, ready: /health, fetches_mib: 5, memory_mib: 8192, cores: 4, card_memory_mib: 4096}`

func cardAt(address string) string {
	return "version: agenity.org/v1\nkind: voice\nid: card\nname: The rented voice\nabout: Better.\nlistens: {model: ear}\nspeaks: {model: mouth, voices: [anna]}\nat: [{place: iogrid, address: \"" + address +
		"\", account: iogrid-api, listens: " + cardOrder + ", speaks: " + cardOrder + "}]\n"
}

var (
	onCard   = VoicePick{"card", register.OnIoGrid}
	bothCard = VoiceChoice{Listen: onCard, Speak: onCard}
)

func gridVault(key string) *fakeVault {
	return &fakeVault{creds: map[string]fakeCred{"k": {meta: VaultCredMeta{ID: "k", Provider: "iogrid-api"}, value: key}}}
}

// rentedAs is the name of a rented program of r.
func rentedAs(t *testing.T, r *Runtime, half string) string {
	t.Helper()
	name, err := rented{r}.name("voice-card-" + half)
	if err != nil {
		t.Fatal(err)
	}
	return name
}

// rents is a runtime whose rented voice is at the stand-in.
func rents(t *testing.T) (*Runtime, *grid) {
	r, _ := voiceEngine(t, "podman")
	g := newRentingGrid(t)
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "card.yaml"), cardAt(g.URL))
	time.Sleep(1100 * time.Millisecond) // a change of the register counts after a second
	r.SetVault(gridVault("grid-key"))
	t.Cleanup(r.endVoice) // before the stand-in goes
	return r, g
}

func comesTrue(t *testing.T, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(20 * time.Second); !is(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("not so within 20 s: " + what)
		}
	}
}

// Whether a person can rent a card for the voice is measured when they look.
func TestTheRentedVoiceToChoose(t *testing.T) {
	r, g := rents(t)
	is := func(what, missing, needs string) {
		t.Helper()
		clear(r.voice.asked)
		if o, _ := option(t, r, "card", register.OnIoGrid); o.Missing != missing || o.NeedsKey != needs {
			t.Errorf("%s: missing %q, needs a key %q", what, o.Missing, o.NeedsKey)
		}
	}
	is("with a key", "", "")
	r.SetVault(gridVault("wrong"))
	is("with a wrong key", "ioGrid does not know this key (any more). Paste a new one.", "iogrid-api")
	r.SetVault(&fakeVault{})
	is("without a key", "", "iogrid-api")
	if err := r.ChooseVoice(bothCard); err == nil || !strings.Contains(err.Error(), "your key for ioGrid") {
		t.Errorf("without a key: %v", err)
	}
	g.set(func() { g.off = true })
	is("switched off there", "ioGrid does not rent out computers yet.", "")
	g.Close()
	is("not there", "ioGrid does not answer.", "")
}

// Each half gets a program on a computer that ioGrid has checked, with a card and no files. The
// page says what it waits for. Nothing goes on once nobody wants it.
func TestTheRentedVoice(t *testing.T) {
	r, g := rents(t)
	takeVoice(t, r, bothCard)
	name := func(half string) string { return rentedAs(t, r, half) }
	comesTrue(t, "both are ordered", func() bool {
		return slices.Equal(g.is(), []string{name("listens") + ": waiting", name("speaks") + ": waiting"})
	})
	want := `{"arguments":["--port","8080","--host","0.0.0.0","--threads","4"],"card_memory_mib":4096,"checked":true,"cpus":4,"image":"voice:1","internet":true,"memory_mib":8192,"name":"` +
		name("listens") + `","port":8080,"processor":"amd64","ready":"/health","settings":{"HOME":"/tmp"},"stays":true}`
	g.set(func() {
		i := slices.IndexFunc(g.programs, func(p *rentedProgram) bool { return p.Name == name("listens") })
		if is, _ := json.Marshal(g.programs[i].Order); string(is) != want {
			t.Errorf("the order is\n%s, want\n%s", is, want)
		}
	})
	says := func(words string) {
		t.Helper()
		comesTrue(t, words, func() bool { st := r.Voice(); return st.Speak.State == VoiceStarting && st.Speak.Reason == words })
	}
	says("It waits for a computer with a graphics card at ioGrid. No computer is free now.")
	g.all("fetching", "")
	says("A computer at ioGrid fetches the program. That takes some minutes.")
	g.all("starting", "")
	says("It has a computer at ioGrid. It fetches its models there and starts.")
	g.all("ready", "")
	comesTrue(t, "ready", func() bool { return how(r) == "ready ready" })
	_, ear, done := r.Speech(speech.Listens)
	if words, err := ear.WriteDown(t.Context(), speech.Silence, "en"); err != nil || strings.TrimSpace(words) != "Hello." {
		t.Errorf("it hears %q, %v", words, err)
	}
	done()

	takeVoice(t, r, VoiceChoice{Listen: inBrowser, Speak: onCard})
	comesTrue(t, "only the one that speaks goes on", func() bool { return slices.Equal(g.is(), []string{name("speaks") + ": ready"}) })
	if how(r) != "ready ready" {
		t.Errorf("the other one is %s", how(r))
	}
	r.SetVault(&fakeVault{}) // the key is taken out while it runs
	r.endVoice()
	if left := g.is(); len(left) > 0 {
		t.Errorf("the daemon has ended and leaves %v", left)
	}
}

// ioGrid ends a program, for example because the credit is used up: the choice says why.
func TestARentedVoiceThatEnds(t *testing.T) {
	r, g := rents(t)
	takeVoice(t, r, VoiceChoice{Speak: onCard})
	for range voiceStarts {
		comesTrue(t, "it is ordered", func() bool { return len(g.is()) == 1 })
		g.all("failed", "Your GRID are used up.")
	}
	comesTrue(t, "it gives up", func() bool { return r.Voice().Speak.State == VoiceFailed })
	if st := r.Voice(); st.Speak.Reason != "Your GRID are used up." || len(g.is()) > 0 {
		t.Errorf("%+v, %v", st.Speak, g.is())
	}
}

// What costs is never forgotten: an order whose answer got lost, and what a killed daemon left.
func TestNothingRentedIsForgotten(t *testing.T) {
	r, g := rents(t)
	left := func(name string) {
		g.programs = append(g.programs, &rentedProgram{ID: fmt.Sprintf("left%d", len(g.programs)), Name: name, State: "ready"})
	}
	mine := func(half string) string { return rentedAs(t, r, half) }
	other := &Runtime{stateDir: t.TempDir(), instanceUUID: r.instanceUUID} // on another computer, in a folder of the same name
	if a, b := mine("speaks"), rentedAs(t, other, "speaks"); a == b || a != mine("speaks") {
		t.Errorf("two Agenities call their programs %s and %s", a, b)
	}
	g.set(func() {
		left(mine("listens"))
		left(mine("speaks"))
		left("agenity-voice-card-speaks-another")
		left("shop")
	})
	r.StartVoice()
	comesTrue(t, "only what belongs to others goes on", func() bool {
		return slices.Equal(g.is(), []string{"agenity-voice-card-speaks-another: ready", "shop: ready"})
	})
	g.set(func() { g.lose = true; left(mine("speaks")) })
	takeVoice(t, r, VoiceChoice{Speak: onCard})
	want := []string{mine("speaks") + ": waiting", "agenity-voice-card-speaks-another: ready", "shop: ready"}
	slices.Sort(want)
	var is []string
	for end := time.Now().Add(20 * time.Second); !slices.Equal(is, want); time.Sleep(10 * time.Millisecond) {
		if is = g.is(); time.Now().After(end) {
			t.Fatalf("%v run, want %v", is, want)
		}
	}
	g.set(func() {
		if lost := slices.IndexFunc(g.programs, func(p *rentedProgram) bool { return p.key != "" && p.key == g.lost }); lost < 0 || g.programs[lost].State != "stopped" {
			t.Errorf("the order whose answer got lost: %d", lost)
		}
	})
}

// The shipped voice with the real server of llama.cpp and the real models, on processors:
// AGENITY_TRY_VOICE names a folder with llama-server of the build that the register names.
func TestTheRealRentedVoice(t *testing.T) {
	server := os.Getenv("AGENITY_TRY_VOICE")
	if !filepath.IsAbs(server) {
		t.Skip("AGENITY_TRY_VOICE names no folder with llama-server")
	}
	r, _ := voiceEngine(t, "podman")
	r.voice.pace = usualVoicePace
	g := newRentingGrid(t)
	dir := t.TempDir()
	g.runs = func(p *rentedProgram) http.Handler {
		port, err := freePort()
		if err != nil {
			t.Fatal(err)
		}
		args := []string{}
		for _, a := range p.Order["arguments"].([]any) {
			args = append(args, strings.NewReplacer("0.0.0.0", "127.0.0.1", "8080", fmt.Sprint(port)).Replace(a.(string)))
		}
		log, _ := os.Create(filepath.Join(dir, p.ID))
		cmd := exec.Command(filepath.Join(server, "llama-server"), args...)
		cmd.Env, cmd.Stdout, cmd.Stderr = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "LLAMA_CACHE=" + dir + "/models", "LD_LIBRARY_PATH=" + server}, log, log
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		p.State, p.stop = "starting", sync.OnceFunc(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
		t.Cleanup(p.stop)
		at, _ := url.Parse(fmt.Sprintf("http://127.0.0.1:%d", port))
		go func() {
			for t.Context().Err() == nil {
				if a, err := http.Get(at.String() + p.Order["ready"].(string)); err == nil {
					_ = a.Body.Close()
					if a.StatusCode == http.StatusOK {
						g.set(func() { p.State = "ready" })
						return
					}
				}
				time.Sleep(100 * time.Millisecond)
			}
		}()
		return httputil.NewSingleHostReverseProxy(at)
	}
	shipped, err := os.ReadFile("../register/shipped/voices.yaml")
	if err != nil {
		t.Fatal(err)
	}
	entries := strings.Split(string(shipped), "\n---\n")
	i := slices.IndexFunc(entries, func(e string) bool { return strings.Contains(e, "\nid: card\n") })
	write(t, filepath.Join(os.Getenv("CHEPHERD_REGISTER_DIR"), "card.yaml"), strings.Replace(entries[i], "https://build.iogrid.org", g.URL, 1))
	time.Sleep(1100 * time.Millisecond)
	r.SetVault(gridVault("grid-key"))
	began := time.Now()
	takeVoice(t, r, bothCard)
	for how(r) != "ready ready" {
		if st := r.Voice(); st.Speak.State == VoiceFailed || st.Listen.State == VoiceFailed || time.Since(began) > 8*time.Minute {
			for _, p := range g.programs {
				b, _ := os.ReadFile(filepath.Join(dir, p.ID))
				t.Logf("%s:\n%s", p.Name, b[max(0, len(b)-3000):])
			}
			t.Fatalf("%+v\n%+v", st.Listen, st.Speak)
		}
		time.Sleep(200 * time.Millisecond)
	}
	fmt.Printf("%5.1f s: ready\n", time.Since(began).Seconds())
	const sentence = "Open the settings and rename the second button to save."
	_, mouth, done := r.Speech(speech.Speaks)
	defer done()
	at := time.Now()
	sound, kind, err := mouth.ReadOut(t.Context(), sentence)
	if err != nil {
		t.Fatal(err)
	}
	defer sound.Close()
	wav, err := io.ReadAll(sound)
	fmt.Printf("it speaks %q: %d bytes of %s in %s\n", sentence, len(wav), kind, time.Since(at).Round(time.Millisecond))
	if err != nil || !strings.HasPrefix(string(wav), "RIFF") {
		t.Fatalf("%v %s", err, kind)
	}
	_, ear, done := r.Speech(speech.Listens)
	defer done()
	at = time.Now()
	words, err := ear.WriteDown(t.Context(), wav, "en")
	fmt.Printf("it hears %q in %s (%v)\n", words, time.Since(at).Round(time.Millisecond), err)
	if !strings.EqualFold(strings.Trim(words, " ."), strings.Trim(sentence, ".")) {
		t.Errorf("it hears %q", words)
	}
}
