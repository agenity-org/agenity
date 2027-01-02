package runtime

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/agenity-org/agenity/internal/connectors"
	"github.com/agenity-org/agenity/internal/connectors/connectorstest"
	"github.com/agenity-org/agenity/internal/places"
	"github.com/agenity-org/agenity/internal/register"
	"github.com/agenity-org/agenity/internal/speech"
)

// engine is a podman or docker of which the one container is an HTTP server of the test.
type engine struct {
	t   *testing.T
	dir string
	// answers is what the program does with a call.
	answers atomic.Pointer[http.HandlerFunc]
}

// voiceEngine puts it on the PATH of a new runtime, whose agents run in containers.
func voiceEngine(t *testing.T, name string) (*Runtime, *engine) {
	t.Helper()
	r, _ := sharedHomeRuntime(t)
	e := &engine{t: t, dir: t.TempDir()}
	e.does(listensAndSpeaks)
	script := `#!/bin/sh
cd '` + e.dir + `'
echo "$1" >> calls
case "$1" in
info) cat info ;;
run)
  if [ -e refuse ]; then cat refuse >&2; exit 125; fi
  printf '%s\n' "$@" > args; printf '%s' "$REED_KEY" > key; rm -f code oom; echo > running ;;
wait) while [ -e running ]; do sleep 0.02; done; cat code 2>/dev/null || echo 143 ;;
inspect) if [ -e running ]; then echo "true false 0"; else echo "false $(cat oom 2>/dev/null || echo false) $(cat code 2>/dev/null || echo 143)"; fi ;;
stop|rm) rm -f running ;;
esac
`
	write(t, filepath.Join(e.dir, "info"), map[string]string{"podman": "8 16000000000 [cpuset memory pids]\n", "docker": "2 16000000000 [name=seccomp,profile=builtin name=cgroupns]\n"}[name])
	bin := t.TempDir()
	write(t, filepath.Join(bin, name), script)
	if err := os.Chmod(filepath.Join(bin, name), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	nobodyThere(t, r)
	connectorstest.ComesWith(t, connectorstest.NearVoice, connectorstest.PageVoice)
	t.Setenv("KUBERNETES_SERVICE_HOST", "")
	e.takes(r, name)
	over := make(chan struct{})
	t.Cleanup(func() { r.Close(); close(over) })
	go e.runs(over)
	return r, e
}

func (e *engine) takes(r *Runtime, name string) {
	r.containerRuntime = map[string]ContainerRuntime{"podman": inPodman(), "docker": inDocker()}[name]
	r.voice.pace = voicePace{look: 10 * time.Millisecond, still: 10 * time.Second, pause: 10 * time.Millisecond, unseen: 10 * time.Second, settled: time.Hour, lastWord: 10 * time.Second}
}

// nobodyThere is an Agenity without any connector, so that no test asks a service outside.
func nobodyThere(t *testing.T, r *Runtime) {
	t.Helper()
	t.Setenv("CHEPHERD_REGISTER_DIR", t.TempDir())
	t.Setenv("CHEPHERD_CONNECTORS_DIR", t.TempDir())
	if err := connectors.Here.ComesWith(fstest.MapFS{}); err != nil {
		t.Fatal(err)
	}
	connectors.Here.Accounts(r.KeyOf)
	t.Cleanup(func() { _ = connectors.Here.ComesWith(nil); connectors.Here.Accounts(nil) })
}

// betterAt is the file of Hills, a made-up provider, with a voice at an address. ask is the account for it.
func betterAt(address, ask string) string {
	return `version: agenity.org/v1
kind: connector
id: hills
name: Hills
about: A made-up provider of a voice.
gives:
  - {kind: voice, id: hills-natural, name: Natural voice, about: Better., address: "` + address + `", listens: {model: ear}, speaks: {model: mouth, voices: [anna]}, try: true}
asks:
  - {id: account, name: Hills` + ask + `}
faults:
  - {status: 503, says: No computer at Hills has this voice at the moment.}
`
}

func (e *engine) file(name string) string { return filepath.Join(e.dir, name) }
func (e *engine) has(name string) bool    { _, err := os.Stat(e.file(name)); return err == nil }
func (e *engine) args() []string {
	return strings.Split(strings.TrimSpace(mustRead(e.t, e.file("args"))), "\n")
}
func (e *engine) starts() int {
	b, _ := os.ReadFile(e.file("calls"))
	return strings.Count("\n"+string(b), "\nrun")
}

// dies ends the program with a code.
func (e *engine) dies(code string) {
	write(e.t, e.file("code"), code)
	_ = os.Remove(e.file("running"))
}

var portOf = regexp.MustCompile(`--port\n(\d+)`)

// runs is the program in the container, as long as that runs.
func (e *engine) runs(over chan struct{}) {
	var ln net.Listener
	for ; !closed(over); time.Sleep(2 * time.Millisecond) {
		args, _ := os.ReadFile(e.file("args"))
		port := portOf.FindSubmatch(args)
		switch {
		case ln == nil && port != nil && e.has("running"):
			ln, _ = net.Listen("tcp", "127.0.0.1:"+string(port[1]))
			if ln != nil {
				go func() { _ = http.Serve(ln, http.HandlerFunc(e.answer)) }()
			}
		case ln != nil && !e.has("running"):
			_ = ln.Close()
			ln = nil
			_ = os.Remove(e.file("args"))
		}
	}
	if ln != nil {
		_ = ln.Close()
	}
}

func (e *engine) answer(w http.ResponseWriter, r *http.Request) {
	key, _ := os.ReadFile(e.file("key"))
	if len(key) < 20 || r.Header.Get("Authorization") != "Bearer "+string(key) {
		http.Error(w, "no key", http.StatusUnauthorized)
		return
	}
	(*e.answers.Load())(w, r)
}

func (e *engine) does(answer http.HandlerFunc) { e.answers.Store(&answer) }

func listensAndSpeaks(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/v1" + speech.Listens:
		_, _ = io.WriteString(w, `{"text":" Hello. "}`)
	case "/v1" + speech.Speaks:
		_, _ = w.Write(speech.Silence)
	default:
		http.NotFound(w, r)
	}
}

// asksOnly says whether a call has nothing to say or to write down, as when Agenity asks who is there. A service
// answers such a call as answersTheQuestion does.
func asksOnly(body []byte) bool {
	var q struct{ Input string }
	return json.Unmarshal(body, &q) == nil && q.Input == ""
}

func answersTheQuestion(w http.ResponseWriter, r *http.Request, body []byte) {
	var q struct{ Model string }
	if _ = json.Unmarshal(body, &q); q.Model == "" && strings.HasSuffix(r.URL.Path, speech.Speaks) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"error":{"message":"There is no such model.","code":"model_not_found"}}`)
		return
	}
	http.Error(w, "something is missing", http.StatusBadRequest)
}

var (
	small      = VoicePick{"small", register.Here}
	inBrowser  = VoicePick{"browser", register.InBrowser}
	bothSmall  = VoiceChoice{Listen: small, Speak: small}
	nobodyDoes = VoiceChoice{}
)

func takeVoice(t *testing.T, r *Runtime, c VoiceChoice) {
	t.Helper()
	if err := r.ChooseVoice(c); err != nil {
		t.Fatal(err)
	}
}

// how is the state of both halves.
func how(r *Runtime) string {
	listen, _, done := r.Speech(speech.Listens)
	done()
	speak, _, done := r.Speech(speech.Speaks)
	done()
	return listen.State + " " + speak.State
}

func option(t *testing.T, r *Runtime, voice, place string) (o VoicePlaceOption, there bool) {
	t.Helper()
	for _, v := range r.Voice().Voices {
		if v.ID != voice {
			continue
		}
		for _, at := range v.At {
			if at.Place == place {
				return at, true
			}
		}
	}
	return o, false
}

// What a person can choose, and what is missing for the rest.
func TestTheVoicesToChoose(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	st := r.Voice()
	var ids []string
	for _, v := range st.Voices {
		ids = append(ids, v.ID)
	}
	if !slices.Equal(ids, []string{"browser", "device", "own", "small"}) || st.Chosen || st.Listen.VoicePick != inBrowser || how(r) != "ready ready" {
		t.Errorf("at first: %v %+v", ids, st)
	}
	if o, ok := option(t, r, "small", register.Here); !ok || o.Missing != "" {
		t.Errorf("small models here: %+v", o)
	}
	if _, ok := option(t, r, "small", register.InCluster); ok {
		t.Error("there is no cluster here")
	}
	if e.starts() > 0 {
		t.Error("whoever only looks starts nothing")
	}
	t.Setenv("KUBERNETES_SERVICE_HOST", "10.0.0.1")
	if o, ok := option(t, r, "small", register.InCluster); !ok || !strings.Contains(o.Missing, "voice.small.enabled") {
		t.Errorf("on a cluster: %+v", o)
	}
	if _, ok := option(t, r, "small", register.Here); ok {
		t.Error("a daemon on a cluster has no machine of its own")
	}
	if err := r.ChooseVoice(VoiceChoice{Listen: VoicePick{"small", register.InCluster}}); err == nil || !strings.Contains(err.Error(), "voice.small.enabled") {
		t.Errorf("chosen all the same: %v", err)
	}
	t.Setenv("KUBERNETES_SERVICE_HOST", "")

	r.programs[register.Here].(*besideAgenity).is = &places.Machine{Cores: 4, MemoryMiB: 1000}
	if o, _ := option(t, r, "small", register.Here); o.Missing != "This machine has 1.0 GB of memory. It needs 2.0 GB." {
		t.Errorf("on a small machine: %q", o.Missing)
	}
	r.containerRuntime = &BareExecRuntime{}
	if o, _ := option(t, r, "small", register.Here); !strings.Contains(o.Missing, "without containers") {
		t.Errorf("without containers: %q", o.Missing)
	}
	for _, c := range []VoiceChoice{{Listen: VoicePick{"small", "browser"}}, {Listen: VoicePick{"nobody", "here"}}, {Listen: VoicePick{Place: "here"}}, {Speak: VoicePick{"own", "service"}},
		{Speak: VoicePick{"own", "service"}, Own: &OwnVoice{Address: "ftp://x", Speak: "m", Voice: "v"}}, {Speak: VoicePick{"own", "service"}, Own: &OwnVoice{Address: "http://x", Listen: "m"}}} {
		if err := r.ChooseVoice(c); err == nil {
			t.Errorf("%+v is taken", c)
		}
	}
	if r.Voice().Chosen {
		t.Error("what was refused is kept")
	}
}

// The tests of the page answer /api/v1/voice with a file. It is what the daemon says where
// all voices can be had and nobody has chosen.
//
//	go test ./internal/runtime -run TestThePagesVoices -update
func TestThePagesVoices(t *testing.T) {
	r, _ := voiceEngine(t, "podman")
	_ = connectors.Here.ComesWith(nil) // what is shipped, and nobody asks a service
	for _, id := range []string{"iogrid", "llama-cpp", "tinyasr"} {
		if _, is := connectors.Here.Get(id); !is {
			t.Skip("the page's voices are those with the folder " + id + ", and it is not here")
		}
	}
	for _, half := range []string{speech.Listens, speech.Speaks} {
		better, at, _ := VoicePick{"better", "iogrid"}.found(half)
		if better.ID == "" {
			t.Fatal("the better voice is gone")
		}
		model := "" // as voiceAnswers asks
		if half == speech.Speaks {
			model = better.Speaks.Model
		}
		r.voice.asked[at.Address+half+"\n"+model+"\n"] = voiceAnswer{at: time.Now().Add(time.Hour)}
	}
	r.voice.asked["iogrid\nhttps://build.iogrid.org\nprograms\n"] = voiceAnswer{at: time.Now().Add(time.Hour), why: "Who are you?", key: true}
	r.voice.asked["https://build.iogrid.org/v1/device\n"] = voiceAnswer{at: time.Now().Add(time.Hour)}
	known := len(r.voice.asked)
	b, err := json.MarshalIndent(r.Voice(), "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if len(r.voice.asked) != known {
		t.Errorf("a service outside was asked: %v", slices.Collect(maps.Keys(r.voice.asked)))
	}
	path := filepath.Join("..", "..", "web", "tests", "voices.json")
	if *updateGolden {
		write(t, path, string(b)+"\n")
		fmt.Printf("GOLDEN %s\n%s\nGOLDEN-END\n", path, b)
		return
	}
	if want := mustRead(t, path); want != string(b)+"\n" {
		t.Errorf("%s is not what the daemon says any more; run this test with -update", path)
	}
}

// A voice of a connector: the choice says that nobody is there until the address answers, then that a key is
// needed, and with both nothing is started.
func TestAVoiceAtAnAddress(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	var live, computer atomic.Bool
	grid := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		switch {
		case !live.Load():
			http.NotFound(w, r)
		case r.Header.Get("Authorization") != "Bearer grid-key":
			http.Error(w, "who are you?", http.StatusUnauthorized)
		case asksOnly(body):
			answersTheQuestion(w, r, body)
		case computer.Load():
			listensAndSpeaks(w, r)
		default:
			http.Error(w, "no computer has it", http.StatusServiceUnavailable)
		}
	}))
	defer grid.Close()
	plugsIn(t, betterAt(grid.URL+"/v1", ""))
	better := VoicePick{"hills-natural", "hills"}
	if o, _ := option(t, r, "hills-natural", "hills"); o.Missing != "Hills does not answer." || o.NeedsKey != "" {
		t.Errorf("not live: %+v", o)
	}
	if err := r.ChooseVoice(VoiceChoice{Speak: better}); err == nil {
		t.Error("it can be chosen before it is there")
	}
	live.Store(true)
	clear(r.voice.asked)
	if o, _ := option(t, r, "hills-natural", "hills"); o.Missing != "" || o.NeedsKey != "hills.account" || o.KeyFor != "Hills" {
		t.Errorf("without a key: %+v", o)
	}
	if err := r.ChooseVoice(VoiceChoice{Speak: better}); err == nil || !strings.Contains(err.Error(), "your key for Hills") {
		t.Errorf("without a key: %v", err)
	}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"k": {meta: VaultCredMeta{ID: "k", Provider: "hills.account"}, value: "wrong"}}})
	if o, _ := option(t, r, "hills-natural", "hills"); o.Missing != "Hills does not take the key." || o.NeedsKey != "hills.account" {
		t.Errorf("with a wrong key: %+v", o)
	}
	r.SetVault(&fakeVault{creds: map[string]fakeCred{"k": {meta: VaultCredMeta{ID: "k", Provider: "hills.account"}, value: "grid-key"}}})
	takeVoice(t, r, VoiceChoice{Listen: inBrowser, Speak: better})
	if _, s, _ := r.Speech(speech.Speaks); s.Address != grid.URL+"/v1" || s.Key != "grid-key" || s.Voice != "anna" || s.Speak != "mouth" || how(r) != "ready ready" {
		t.Errorf("%+v, %s", s, how(r))
	}
	// Its door answers, and still nobody there can speak. That is known after the first word.
	shows := func(state, reason string) {
		t.Helper()
		comesTrue(t, state+" "+reason, func() bool { st := r.Voice().Speak; return st.State == state && st.Reason == reason })
	}
	if st := r.Voice().Speak; st.State != VoiceStarting {
		t.Errorf("before the first word: %+v", st)
	}
	shows(VoiceFailed, "No computer at Hills has this voice at the moment.")
	computer.Store(true)
	clear(r.voice.asked)
	shows(VoiceReady, "")
	live.Store(false)
	clear(r.voice.asked)
	if st := r.Voice(); st.Speak.State != VoiceFailed || st.Speak.Reason != "Natural voice does not answer." || st.Listen.State != VoiceReady {
		t.Errorf("when it goes away: %+v", st)
	}
	if e.starts() > 0 {
		t.Error("nothing has to be started for it")
	}
}

// The small models run in one container, which only this machine reaches, with limits and a
// key. It comes back with the daemon and ends when nobody wants it any more.
func TestTheSmallVoiceRunsHere(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	takeVoice(t, r, VoiceChoice{Listen: small, Speak: inBrowser})
	if got := how(r); !strings.HasSuffix(got, " ready") {
		t.Errorf("right after the choice: %s", got)
	}
	until(t, "the small voice is ready", func() bool { return how(r) == "ready ready" })
	args := e.args()
	line := strings.Join(args, " ")
	_, s, done := r.Speech(speech.Listens)
	done()
	port := strings.TrimSuffix(strings.TrimPrefix(s.Address, "http://127.0.0.1:"), "/v1")
	for _, want := range []string{"-p 127.0.0.1:" + port + ":" + port + " ", "--host 0.0.0.0 --port " + port + " ", "--memory 2048m", "--read-only", "--cap-drop all", "--security-opt no-new-privileges",
		"--log-driver none", "-e REED_KEY ", ":/models:rw", ":/voice/reed.ini:ro", "@sha256:", "--threads 4 "} {
		if !strings.Contains(line+" ", want) {
			t.Errorf("no %q in %s", want, line)
		}
	}
	if strings.Contains(line, "--cpus") || strings.Contains(line, "--user") {
		t.Errorf("this podman cannot limit processors, and root in it is the person: %s", line)
	}
	if s.Key == "" || strings.Contains(line, s.Key) || s.Key != mustRead(t, e.file("key")) {
		t.Error("the key stands on the command line, or is another one")
	}
	if settings := mustRead(t, filepath.Join(r.stateDir, "programs/voice-small/settings")); !strings.Contains(settings, "[ear]") {
		t.Errorf("its settings: %q", settings)
	}

	// The other half joins, without a new start.
	takeVoice(t, r, bothSmall)
	if how(r) != "ready ready" || e.starts() != 1 {
		t.Errorf("%s after %d starts", how(r), e.starts())
	}
	if now, _, done := r.Speech(speech.Speaks); now.Name != "Private voice" || !slices.Equal(now.Languages, []string{"en"}) {
		t.Errorf("who speaks: %+v", now)
	} else {
		done()
	}

	r.Shutdown(5 * time.Second)
	if e.has("running") {
		t.Fatal("the daemon has ended, and the program goes on")
	}
	next, err := New(r.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(next.Close)
	e.takes(next, "podman")
	if st := next.Voice(); !st.Chosen || st.Speak.VoicePick != small || e.starts() != 1 {
		t.Errorf("the next daemon: %+v", st.Speak)
	}
	next.StartVoice()
	until(t, "it comes back", func() bool { return how(next) == "ready ready" })
	takeVoice(t, next, nobodyDoes)
	if got := how(next); got != "off off" {
		t.Error(got)
	}
	until(t, "the program ends", func() bool { return !e.has("running") })
}

// With docker of the system the program has the number of the person who owns its folder, and
// no more processors than there are.
func TestTheSmallVoiceInDocker(t *testing.T) {
	was := daemonUser
	t.Cleanup(func() { daemonUser = was })
	r, e := voiceEngine(t, "docker")
	daemonUser = func() (int, int) { return 1234, 1235 }
	takeVoice(t, r, bothSmall)
	until(t, "the small voice is ready", func() bool { return how(r) == "ready ready" })
	line := strings.Join(e.args(), " ")
	for _, want := range []string{"--user 1234:1235", "--cpus 2 ", "--threads 2 ", "--memory 2048m"} {
		if !strings.Contains(line, want) {
			t.Errorf("no %q in %s", want, line)
		}
	}
	b := r.programs[register.Here].(*besideAgenity)
	if user := b.asOwner(places.Machine{OwnRoot: true}); user != nil {
		t.Errorf("docker without root: %v", user)
	}
}

// Beside a daemon in a container of its own the program shares its network, as the agents do.
func TestTheSmallVoiceBesideTheDaemonsContainer(t *testing.T) {
	socket := *podmanSocket
	t.Cleanup(func() { *podmanSocket = socket })
	r, e := voiceEngine(t, "podman")
	*podmanSocket = filepath.Join(e.dir, "podman.sock")
	write(t, *podmanSocket, "")
	bin, _ := filepath.Abs(strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))[0])
	was := mustRead(t, filepath.Join(bin, "podman"))
	write(t, filepath.Join(bin, "podman"), strings.Replace(was, "cd '", "[ \"$1 $2\" = '--remote --url' ] && shift 3\ncd '", 1))
	t.Setenv("CHEPHERD_HOST_STATE_DIR", "/on/the/machine")
	takeVoice(t, r, bothSmall)
	until(t, "the small voice is ready", func() bool { return how(r) == "ready ready" })
	line := strings.Join(e.args(), " ")
	if !strings.Contains(line, "--network container:chepherd") || !strings.Contains(line, "--host 127.0.0.1 ") || strings.Contains(line, " -p ") || !strings.Contains(line, "--user ") {
		t.Error(line)
	}
}

// A program that does not come up says why, and not only once.
func TestAVoiceThatDoesNotComeUp(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	r.voice.pace.still = 300 * time.Millisecond
	write(t, e.file("refuse"), "Trying to pull it...\nError: no route to host\n")
	takeVoice(t, r, bothSmall)
	until(t, "it gives up", func() bool { return how(r) == "failed failed" })
	st := r.Voice()
	if st.Listen.Reason != "Its program does not start: podman: Error: no route to host." || e.starts() != voiceStarts {
		t.Errorf("after %d starts: %q", e.starts(), st.Listen.Reason)
	}
	_ = os.Remove(e.file("refuse"))
	e.does(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "the model cannot be loaded", http.StatusInternalServerError)
	})
	takeVoice(t, r, bothSmall) // the same again: try once more
	until(t, "it is starting", func() bool { return strings.HasPrefix(how(r), "starting") })
	until(t, "it gives up", func() bool { return how(r) == "failed failed" })
	if why := r.Voice().Speak.Reason; why != "Its program runs, but it does not work: it answers 500 Internal Server Error." {
		t.Error(why)
	}
	if e.has("running") {
		t.Error("one that does not work goes on running")
	}
	e.does(listensAndSpeaks)
	takeVoice(t, r, bothSmall)
	until(t, "it works in the end", func() bool { return how(r) == "ready ready" })
}

// As long as its models come, a program is not stuck, and the person sees how far it is.
func TestTheModelsComeOnce(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	r.voice.pace.still = 2 * time.Second
	models := filepath.Join(r.stateDir, "programs/voice-small/kept/ear.gguf")
	var there atomic.Bool
	e.does(func(w http.ResponseWriter, req *http.Request) {
		if !there.Load() {
			http.Error(w, "loading", http.StatusServiceUnavailable)
			return
		}
		listensAndSpeaks(w, req)
	})
	takeVoice(t, r, bothSmall)
	until(t, "its folder is there", func() bool { return e.has("running") })
	write(t, models, "")
	comes := func(mib int64) { // a file of that size, which takes no room on the disk
		if err := os.Truncate(models, mib<<20); err != nil {
			t.Fatal(err)
		}
	}
	mib := int64(0)
	for began := time.Now(); time.Since(began) < 3*time.Second; time.Sleep(40 * time.Millisecond) { // longer than one that stands still may take
		mib++
		comes(mib)
	}
	comes(500)
	until(t, "the person sees how far it is", func() bool {
		now := r.Voice().Listen
		return now.State == VoiceStarting && now.Reason == "It fetches its models, only this once: 500 of 708 MB are here."
	})
	if e.starts() != 1 {
		t.Errorf("%d starts", e.starts())
	}
	there.Store(true)
	until(t, "they are here", func() bool { return how(r) == "ready ready" })
}

// A program that dies is started again. One that dies again and again is given up, with the reason.
func TestAVoiceThatDies(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	takeVoice(t, r, bothSmall)
	until(t, "the small voice is ready", func() bool { return how(r) == "ready ready" })
	e.dies("1")
	until(t, "it runs again", func() bool { return e.starts() == 2 && how(r) == "ready ready" })
	write(t, e.file("oom"), "true")
	for n := 2; n < voiceStarts; n++ {
		e.dies("137")
		until(t, "it runs again", func() bool { return e.starts() == n+1 && how(r) == "ready ready" })
	}
	write(t, e.file("oom"), "true")
	e.dies("137")
	until(t, "it gives up", func() bool { return how(r) == "failed failed" })
	if why := r.Voice().Listen.Reason; why != "It ran out of memory. It gets 2.0 GB." {
		t.Error(why)
	}
}

// Who speaks while another voice is chosen is heard to the end by the one that listened.
func TestAChangeWhileSomebodySpeaks(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	takeVoice(t, r, bothSmall)
	until(t, "the small voice is ready", func() bool { return how(r) == "ready ready" })
	_, s, said := r.Speech(speech.Listens)
	takeVoice(t, r, VoiceChoice{Listen: inBrowser, Speak: inBrowser})
	if now, _, _ := r.Speech(speech.Listens); now.VoicePick != inBrowser {
		t.Errorf("the next sentence goes to %+v", now)
	}
	time.Sleep(100 * time.Millisecond)
	if words, err := s.WriteDown(t.Context(), speech.Silence, ""); err != nil || words != "Hello." {
		t.Errorf("the sentence under way: %q %v", words, err)
	}
	takeVoice(t, r, bothSmall) // and back, while the first one still listens
	time.Sleep(50 * time.Millisecond)
	if e.starts() != 1 {
		t.Error("a second one of the same name, while the first one listens")
	}
	said()
	until(t, "the next one is ready", func() bool { return e.starts() == 2 && how(r) == "ready ready" })
}

// The daemon ends, and nobody waits for a sentence.
func TestTheEndWaitsForNoSentence(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	takeVoice(t, r, bothSmall)
	until(t, "the small voice is ready", func() bool { return how(r) == "ready ready" })
	_, _, said := r.Speech(speech.Listens)
	defer said()
	began := time.Now()
	r.Shutdown(5 * time.Second)
	if e.has("running") || time.Since(began) > 4*time.Second {
		t.Errorf("it runs: %v, after %s", e.has("running"), time.Since(began))
	}
	if err := r.ChooseVoice(bothSmall); err == nil {
		t.Error("a program is started at the end")
	}
}

// A service that the installation brings listens and speaks until a person chooses, as before
// there was a choice.
func TestTheServiceOfTheInstallation(t *testing.T) {
	r, _ := voiceEngine(t, "podman")
	dir := os.Getenv("CHEPHERD_REGISTER_DIR")
	write(t, filepath.Join(dir, "key"), "house-key\n")
	write(t, filepath.Join(dir, "house.yaml"), "version: agenity.org/v1\nkind: provider\nid: house\nname: Our voice\naccount: house-voice\nkey_file: "+filepath.Join(dir, "key")+"\noffers: {openai-audio: \"http://127.0.0.1:1/v1\"}\nspeech: {listen: ear, languages: [en]}\n")
	time.Sleep(1100 * time.Millisecond)
	now, s, _ := r.Speech(speech.Listens)
	if now.Name != "Our voice" || s.Key != "house-key" || s.Listen != "ear" {
		t.Errorf("%+v %+v", now, s)
	}
	if now, _, _ := r.Speech(speech.Speaks); now.VoicePick != inBrowser {
		t.Errorf("it only listens: %+v", now)
	}
	takeVoice(t, r, nobodyDoes)
	if how(r) != "off off" {
		t.Error("a person switched it off")
	}
}

// A choice that cannot be read is as if there were none, and stays as it is.
func TestAChoiceThatCannotBeRead(t *testing.T) {
	r, _ := voiceEngine(t, "podman")
	write(t, r.voiceFile(), "{")
	next, err := New(r.stateDir)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if next.Voice().Chosen || mustRead(t, r.voiceFile()) != "{" {
		t.Error("it counts, or it is gone")
	}
}

// The real program, which fetches 708 MB. With AGENITY_TRY_VOICE=podman, or docker, it runs in
// its container. Where there are no containers, AGENITY_TRY_VOICE names the folder of a
// llama-server of the same build, and a podman that is a script starts that one.
func TestTheRealSmallVoice(t *testing.T) {
	server := os.Getenv("AGENITY_TRY_VOICE")
	if server == "" {
		t.Skip("AGENITY_TRY_VOICE names no podman, no docker and no folder with llama-server")
	}
	engine, home := map[string]ContainerRuntime{"podman": inPodman(), "docker": inDocker()}[server], os.Getenv("HOME")
	inContainer := engine != nil
	r, _ := sharedHomeRuntime(t)
	t.Cleanup(r.Close)
	nobodyThere(t, r)
	_ = connectors.Here.ComesWith(nil) // the folder llama-cpp
	bin, dir := t.TempDir(), t.TempDir()
	if inContainer {
		t.Setenv("HOME", home) // the images lie there
	} else {
		engine = inPodman()
		write(t, filepath.Join(bin, "podman"), `#!/bin/bash
cd '`+dir+`'
case "$1" in
info) echo "$(nproc) 16000000000 [memory]" ;;
run)
  while [[ "$1" != *@sha256:* ]]; do
    [[ "$1" == *:/models:rw ]] && models="${1%:/models:rw}"
    [[ "$1" == *:/voice/models.ini:ro ]] && settings="${1%:/voice/models.ini:ro}"
    shift
  done
  shift
  sed "s|/models/|$models/|" "$settings" > models.ini
  mkdir -p tmp
  env -i PATH="$PATH" HOME="$PWD/tmp" TMPDIR="$PWD/tmp" LLAMA_CACHE="$models" LLAMA_API_KEY="$LLAMA_API_KEY" LD_LIBRARY_PATH='`+server+`' \
    setsid '`+server+`/llama-server' "${@/#\/voice\/models.ini/$PWD/models.ini}" > said 2>&1 < /dev/null &
  echo $! > pid ;;
wait) while kill -0 "$(cat pid)" 2>/dev/null; do sleep 0.1; done ;;
inspect) if kill -0 "$(cat pid)" 2>/dev/null; then echo "true false 0"; else echo "false false 1"; fi ;;
stop) kill "$(cat pid)" ;;
esac
`)
		if err := os.Chmod(filepath.Join(bin, "podman"), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	r.containerRuntime = engine
	began := time.Now()
	takeVoice(t, r, bothSmall)
	for last := ""; how(r) != "ready ready"; time.Sleep(200 * time.Millisecond) {
		now := r.Voice().Speak
		if now.Reason != last {
			last = now.Reason
			fmt.Printf("%5.1f s: %s: %s\n", time.Since(began).Seconds(), now.State, last)
		}
		if now.State == VoiceFailed || time.Since(began) > 8*time.Minute {
			b, _ := os.ReadFile(filepath.Join(dir, "said"))
			t.Fatalf("%+v\n%s", now, b)
		}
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
	if err != nil || kind != "audio/wav" || string(wav[:4]) != "RIFF" {
		t.Fatalf("%v %s", err, kind)
	}
	_, ear, done := r.Speech(speech.Listens)
	defer done()
	at = time.Now()
	words, err := ear.WriteDown(t.Context(), wav, "en")
	fmt.Printf("it hears %q in %s (%v)\n", words, time.Since(at).Round(time.Millisecond), err)
	if !strings.EqualFold(words, sentence) {
		t.Errorf("it hears %q", words)
	}
	if ear.Key = "another"; ear.Answers(t.Context(), speech.Listens) == nil {
		t.Error("it takes any key")
	}
	// It has a process for each model, with a port of its own. Where agents share the network they reach that.
	said, _ := os.ReadFile(filepath.Join(dir, "said"))
	ports := regexp.MustCompile(`on port (\d+)`).FindAllSubmatch(said, -1)
	if len(ports) != 2 && !inContainer {
		t.Errorf("%d models run", len(ports))
	}
	for _, port := range ports {
		for _, path := range []string{"/slots", "/v1/audio/speech"} {
			a, err := http.Get("http://127.0.0.1:" + string(port[1]) + path)
			if err != nil {
				t.Error(err)
				continue
			}
			_ = a.Body.Close()
			fmt.Printf("its port %s%s without the key: %s\n", port[1], path, a.Status)
			if a.StatusCode == http.StatusOK {
				t.Errorf("anybody can ask %s", path)
			}
		}
	}
	r.Shutdown(5 * time.Second)
	said, _ = os.ReadFile(filepath.Join(dir, "said"))
	if strings.Contains(strings.ToLower(string(said)), "second button") {
		t.Error("what was said stands in its log")
	}
	kept := filepath.Join(r.stateDir, "programs/voice-small/kept")
	files, _ := filepath.Glob(kept + "/*")
	names, _ := json.Marshal(files)
	fmt.Printf("kept, %d MB: %s\n", sizeOf(kept)>>20, strings.ReplaceAll(string(names), kept+"/", ""))
	for _, f := range append(files, filepath.Join(dir, "tmp")) {
		if strings.HasSuffix(f, ".wav") || f == filepath.Join(dir, "tmp") && sizeOf(f) > 0 {
			t.Errorf("a file is left: %s", f)
		}
	}
}

// On a cluster the installation has set the program up, and Agenity neither starts nor ends it.
func TestTheSmallVoiceOfACluster(t *testing.T) {
	r, e := voiceEngine(t, "podman")
	calls := make(chan string, 100)
	ear := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		calls <- q.URL.Path + " " + q.Header.Get("Authorization")
		if strings.HasSuffix(q.URL.Path, "/speech") {
			_, _ = w.Write(speech.Silence)
			return
		}
		_, _ = w.Write([]byte(`{"text":"Hello."}`))
	}))
	defer ear.Close()
	t.Setenv("KUBERNETES_SERVICE_HOST", "10.0.0.1")
	t.Setenv("CHEPHERD_VOICE_SMALL_URL", ear.URL)
	if o, ok := option(t, r, "small", register.InCluster); !ok || o.Missing != "" {
		t.Fatalf("it is there, and the page says %q", o.Missing)
	}
	small := VoicePick{"small", register.InCluster}
	if err := r.ChooseVoice(VoiceChoice{Listen: small, Speak: small}); err != nil {
		t.Fatal(err)
	}
	for until := time.Now().Add(10 * time.Second); how(r) != "ready ready"; time.Sleep(10 * time.Millisecond) {
		if time.Now().After(until) {
			t.Fatalf("it is %s", how(r))
		}
	}
	if call := <-calls; call != "/v1/audio/speech " {
		t.Errorf("the first call is %q", call)
	}
	if err := r.ChooseVoice(VoiceChoice{}); err != nil {
		t.Fatal(err)
	}
	if e.starts() > 0 {
		t.Error("a container was started here")
	}
}
