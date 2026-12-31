package runtime

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/agenity-org/agenity/internal/drive"
	"github.com/agenity-org/agenity/internal/drive/drivetest"
	"github.com/agenity-org/agenity/internal/persistence"
)

// keeper is an installation with a cluster, in which ada works on OpenCode: the real one of the agent image, or one that is made up and knows
// of its conversations no more than the lines that it has kept.
type keeper struct {
	*movers
	real string // where the real one lies, "" without it

	mu    sync.Mutex
	asked []string // what the model of the real one was asked, each time with the whole conversation
	often map[string]int
}

// keptOpenCode takes and forgets a conversation as the real one: it refuses one that it has. The first line of a copy is its ID.
const keptOpenCode = `#!/bin/sh
made="$HOME/made"
if [ "$1" = acp ]; then
	mkdir -p "$made"
	echo "$made" > BIN/at
	exec env MADE=1 DIR="$made" EXE
fi
[ "$1 $2" = "--standalone session" ] || exec sleep 1000
echo "$3" >> BIN/did
case $3 in
import)
	[ ! -e BIN/refuses ] || { echo "Error: Bad Request" >&2; exit 1; }
	id=$(head -n 1 "$4")
	[ ! -e "$made/$id.kept" ] || { echo "Session already exists"; exit 0; }
	mkdir -p "$made" && tail -n +2 "$4" > "$made/$id.kept" ;;
delete) rm "$made/$4.kept" ;;
esac
`

func newKeeper(t *testing.T, real string) *keeper {
	t.Helper()
	k := &keeper{movers: newMovers(t), real: real, often: map[string]int{}}
	exe, err := os.Executable()
	ok(t, err)
	was := farProgram
	farProgram = exe
	t.Cleanup(func() { farProgram = was })
	if k.real != "" {
		k.program("opencode", "#!/bin/sh\nexec "+filepath.Join(real, "opencode")+` "$@"`+"\n")
		k.there.guest, k.there.fresh = nil, true // Agenity names it the folder, and the real one looks whether that is there
	} else {
		k.program("opencode", strings.NewReplacer("BIN", k.bin, "EXE", exe, "MADE", asMadeUp, "DIR", drivetest.Dir).Replace(keptOpenCode))
	}
	homes := filepath.Dir(t.TempDir())
	t.Cleanup(func() {
		if t.Failed() && k.real != "" { // what the real one says of it, it says there
			said, _ := exec.Command("sh", "-c", `find "$0" -path "*opencode/log/*" -type f | while read -r f; do echo "== $f"; grep -v "level=INFO" "$f" | tail -n 25 | cut -c1-900; done`, homes).CombinedOutput()
			t.Logf("%s", said)
		}
	})
	door := httptest.NewServer(http.HandlerFunc(k.serves))
	t.Cleanup(door.Close)
	t.Setenv("CHEPHERD_AGENT_MCP_URL", "ws"+strings.TrimPrefix(door.URL, "http")+"/mcp/ws")
	k.tools = k.serves
	k.r.TalkOverACP(Spoken{Log: k.store.Conversations()})
	k.r.SetVault(&fakeVault{creds: map[string]fakeCred{"k1": {meta: VaultCredMeta{ID: "k1", Provider: "deepseek-api", Label: "mine"}, value: "made-up"}}})
	return k
}

// serves is the tool server, as far as this needs it: the door for conversations as internal/mcpserver has it, and the model.
func (k *keeper) serves(w http.ResponseWriter, req *http.Request) {
	switch {
	case req.URL.Path == TalkPath:
		talkDoor(k.r, w, req)
	case strings.HasSuffix(req.URL.Path, "/chat/completions"):
		b, _ := io.ReadAll(req.Body)
		var q struct{ Tools []json.RawMessage }
		_ = json.Unmarshal(b, &q)
		if len(q.Tools) > 0 { // else it is for a title
			k.mu.Lock()
			k.asked = append(k.asked, string(b))
			k.mu.Unlock()
		}
		w.Header().Set("Content-Type", "text/event-stream")
		for _, choice := range []string{`{"index":0,"delta":{"role":"assistant","content":"noted"}}`, `{"index":0,"delta":{},"finish_reason":"stop"}`} {
			fmt.Fprintf(w, `data: {"id":"r","object":"chat.completion.chunk","created":1,"model":"m","choices":[%s],"usage":{"prompt_tokens":10,"completion_tokens":5,"total_tokens":15}}`+"\n\n", choice)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	default:
		http.NotFound(w, req)
	}
}

func talkDoor(r *Runtime, w http.ResponseWriter, req *http.Request) {
	by, is := r.AgentWith(strings.TrimPrefix(req.Header.Get("Authorization"), "Bearer "), "")
	if !is {
		http.Error(w, "who are you?", http.StatusUnauthorized)
		return
	}
	if req.Method == http.MethodPut {
		if err := r.KeepsTalk(by, req.URL.Query().Get("id"), req.Body); err != nil {
			http.Error(w, err.Error(), http.StatusForbidden)
		}
		return
	}
	talk := r.KeptTalk(by)
	if talk == nil {
		http.NotFound(w, req)
		return
	}
	defer talk.Close()
	_, _ = io.Copy(w, talk)
}

func (k *keeper) open(name string) (o *spoke) {
	k.t.Helper()
	k.looks(name+" takes messages", func() bool {
		s, _ := k.r.Get(name)
		if s == nil {
			return false
		}
		if o = k.r.overOf(s.ID); o == nil {
			return false
		}
		select {
		case <-o.ready: // the log says of the same conversation that it was open before
			return k.r.spoken.acp.Now(o.conv).Open
		default:
			return false
		}
	})
	return o
}

// tells says something to an agent and waits until it has done that and Agenity has the conversation with it.
func (k *keeper) tells(name, says string) {
	k.t.Helper()
	o, id := k.open(name), uuid.NewString()
	does := "say 2"
	over, err := k.r.tells(o.session, drive.Message{ID: id, From: "lead", Text: wholeMessage(id, "lead", "", says) + "\n" + does, Says: says})
	if ok(k.t, err); !over {
		k.t.Fatal("it is in its terminal")
	}
	until(k.t, "it has done that", func() bool {
		rows, err := k.store.Conversations().Read(k.t.Context(), string(o.conv), 0, 100000)
		ok(k.t, err)
		return slices.ContainsFunc(rows, func(e persistence.ConversationEvent) bool { return e.Kind == drive.TurnEnded && e.Turn == id })
	})
	if k.real == "" {
		k.handsOver(name)
	}
	until(k.t, "Agenity has what was said", func() bool { return strings.Contains(k.copy(name), says) })
}

// handsOver is what our plugin does.
func (k *keeper) handsOver(name string) {
	k.t.Helper()
	at, err := os.ReadFile(filepath.Join(k.bin, "at"))
	ok(k.t, err)
	id := k.talk(name)
	kept, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(at)), id+".kept"))
	ok(k.t, err)
	ok(k.t, k.r.KeepsTalk(Caller{ID: k.one(name).id, Name: name}, id, bytes.NewReader(inGzip(k.t, id+"\n"+string(kept)))))
}

func inGzip(t *testing.T, text string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write([]byte(text))
	ok(t, errors.Join(err, w.Close()))
	return b.Bytes()
}

// talk is the conversation of an agent, as OpenCode calls it.
func (k *keeper) talk(name string) string { return k.r.spoken.acp.Session(k.open(name).conv) }

// copy is what Agenity has of it.
func (k *keeper) copy(name string) string {
	k.t.Helper()
	talk := k.r.KeptTalk(Caller{ID: k.one(name).id})
	if talk == nil {
		return ""
	}
	defer talk.Close()
	plain, err := gzip.NewReader(talk)
	ok(k.t, err)
	b, err := io.ReadAll(plain)
	ok(k.t, err)
	return string(b)
}

// knows checks that the program has all that was said, as often as it had it when it was asked first. The real one gives its model a message
// twice, one right behind the other, when that came in the middle of a turn that did not read it (docs/adr/0041).
func (k *keeper) knows(name, when string, said ...string) {
	k.t.Helper()
	text := ""
	if k.real != "" {
		k.tells(name, "What do you know "+when+"?")
		k.mu.Lock()
		text = k.asked[len(k.asked)-1]
		k.mu.Unlock()
	} else {
		k.open(name)
		at, _ := os.ReadFile(filepath.Join(k.bin, "at"))
		for _, one := range drivetest.KeptBy(filepath.Join(strings.TrimSpace(string(at)), k.talk(name)+".kept")) {
			if one.Kind == "user" {
				text += one.Text + "\n"
			}
		}
	}
	for _, one := range said {
		n, was := strings.Count(text, one), k.often[one]
		if was == 0 && (n == 1 || n == 2 && k.real != "") {
			k.often[one] = n
		} else if n == 0 || n != was {
			k.t.Errorf("%s: it has %q %d times, and had it %d times", when, one, n, was)
		}
	}
	rows, err := k.store.Conversations().Of(k.t.Context(), k.one(name).id)
	ok(k.t, err)
	if len(rows) != 1 {
		k.t.Errorf("%s: it has %d conversations in the log", when, len(rows))
	}
	for _, line := range k.heard() {
		if strings.Contains(line, "conversation") {
			k.t.Errorf("%s: the person reads %q", when, line)
		}
	}
}

func (k *keeper) spawns(name string) {
	k.t.Helper()
	_, _, err := k.r.Spawn(SpawnSpec{Name: name, AgentSlug: "opencode", Cwd: k.clones(name), RepoURL: k.git, ClaudeTokenID: "k1", ByPerson: true, StatSheet: AgentStatSheet{ModelTier: "deepseek/deepseek-v4-pro"}})
	ok(k.t, err)
	k.open(name)
}

// ada goes from here into a container of her own, that container ends for its memory, and she comes back, where her program has the state from
// before all that. She is in one conversation, knows what was said in each place, and writes no note for it.
func TestAnAgentOnOpenCodeTakesItsConversationAlong(t *testing.T) {
	for name, real := range map[string]string{"made up": "", "the real one": os.Getenv("AGENITY_REAL_PROGRAMS")} {
		t.Run(name, func(t *testing.T) {
			if name != "made up" && real == "" {
				t.Skip("AGENITY_REAL_PROGRAMS names no folder with opencode")
			}
			k := newKeeper(t, real)
			k.spawns("ada")
			k.tells("ada", "My dog is called Rufus.")
			k.knows("ada", "at the beginning", "My dog is called Rufus.")
			first := k.talk("ada")
			same := func(when string) {
				t.Helper()
				if now := k.talk("ada"); now != first {
					t.Errorf("%s it is in %s, and was in %s", when, now, first)
				}
			}

			ok(t, k.r.MoveTo("ada", "kubernetes"))
			k.looks("it has moved", k.settled("ada", "kubernetes"))
			same("in its container")
			k.tells("ada", "My cat is called Mitzi.")
			k.knows("ada", "in its container", "My dog is called Rufus.", "My cat is called Mitzi.")

			run := k.run("ada")
			k.there.usesUp(run.at)
			k.looks("it has a new container", func() bool { now := k.run("ada"); return now.id != "" && now.id != run.id })
			same("in its next container")
			k.tells("ada", "My fish is called Otto.")
			k.knows("ada", "in its next container", "My dog is called Rufus.", "My cat is called Mitzi.", "My fish is called Otto.")

			ok(t, k.r.MoveTo("ada", "here"))
			k.looks("it is back", k.settled("ada", ""))
			same("back here")
			k.knows("ada", "back here", "My dog is called Rufus.", "My cat is called Mitzi.", "My fish is called Otto.")
			if d := k.one("ada"); d.moves.OpenCode == nil || d.moves.OpenCode.At != d.spec.Cwd {
				t.Errorf("its copy is %+v, and it works in %s", d.moves.OpenCode, d.spec.Cwd)
			}

			// Here nothing goes away any more: what it has is never deleted for the copy.
			did := func() string { b, _ := os.ReadFile(filepath.Join(k.bin, "did")); return string(b) }
			was := strings.Count(did(), "delete")
			_, err := k.r.restart(itDoes, "ada", true, false, false)
			ok(t, err)
			same("after a restart")
			k.knows("ada", "after a restart", "My dog is called Rufus.", "My cat is called Mitzi.", "My fish is called Otto.")
			if n := strings.Count(did(), "delete"); real == "" && (was != 1 || n != was) {
				t.Errorf("OpenCode was told %d times to delete a conversation, and %d times after a restart in its place", was, n)
			}
		})
	}
}

// emptyHomes is an engine for containers on this machine, each with a home that is empty.
type emptyHomes struct {
	fakeContainerRuntime
	in string
	n  int
}

func (e *emptyHomes) SpawnArgs(name, home, secrets, cwd string, mounts []Mount, argv, env []string) ([]string, []string) {
	argv, env = e.fakeContainerRuntime.SpawnArgs(name, home, secrets, cwd, mounts, argv, env)
	e.n++
	at := filepath.Join(e.in, fmt.Sprintf("home-%d", e.n))
	_ = os.MkdirAll(at, 0o700)
	return argv, append(env, "HOME="+at, "PATH="+os.Getenv("PATH"))
}

// bob works in a container of his own on this machine, as podman and docker make them. The next one has his conversation all the same.
func TestAnAgentOnOpenCodeInAContainerOfThisMachine(t *testing.T) {
	h := newSpokenHouse(t)
	door := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) { talkDoor(h.r, w, req) }))
	t.Cleanup(door.Close)
	t.Setenv("CHEPHERD_AGENT_MCP_URL", "ws"+strings.TrimPrefix(door.URL, "http")+"/mcp/ws")
	engine := &emptyHomes{in: t.TempDir()}
	h.r.containerRuntime, h.r.spawner = engine, &LocalRuntimeSpawner{cr: engine}
	exe, err := os.Executable()
	ok(t, err)
	write(t, filepath.Join(h.bin, "opencode"), strings.NewReplacer("BIN", h.bin, "EXE", exe, "MADE", asMadeUp, "DIR", drivetest.Dir).Replace(keptOpenCode))
	o := h.bob()
	defer h.tells(o)
	if h.r.sharedHome() || o.program != "opencode" {
		t.Fatalf("%s runs in the home of the person", o.program)
	}
	before := h.says("lead", "bob", "say 2", false)
	h.ended(o, before)
	id := h.r.spoken.acp.Session(o.conv)
	keeps := func() string {
		at, err := os.ReadFile(filepath.Join(h.bin, "at"))
		ok(t, err)
		return filepath.Join(strings.TrimSpace(string(at)), id+".kept")
	}
	first := keeps()
	kept, err := os.ReadFile(first)
	ok(t, err)
	ok(t, h.r.KeepsTalk(h.as("bob"), id, bytes.NewReader(inGzip(t, id+"\n"+string(kept)))))

	_, err = h.r.restart(itDoes, "bob", true, false, false)
	ok(t, err)
	o = h.open("bob")
	after := h.says("lead", "bob", "say 2", false)
	h.ended(o, after)
	if now := h.r.spoken.acp.Session(o.conv); now != id {
		t.Errorf("he is in %s, and was in %s", now, id)
	}
	var got []string
	for _, one := range drivetest.KeptBy(keeps()) {
		if one.Kind == "user" {
			got = append(got, one.Text)
		}
	}
	if len(got) != 2 || !strings.Contains(got[0], before) || !strings.Contains(got[1], after) || keeps() == first {
		t.Errorf("he knows %q, in %s", got, keeps())
	}
}

// Its program in the new place does not take the conversation. It begins a new one there, hears its orders again, and the person reads that.
func TestAnAgentOnOpenCodeThatCannotTakeItsConversationAlong(t *testing.T) {
	k := newKeeper(t, "")
	k.spawns("ada")
	k.tells("ada", "My dog is called Rufus.")
	first := k.talk("ada")
	write(t, filepath.Join(k.bin, "refuses"), "")
	ok(t, k.r.MoveTo("ada", "kubernetes"))
	k.looks("it has moved", k.settled("ada", "kubernetes"))
	if k.talk("ada") == first {
		t.Error("it is in the same conversation, and its program does not know that")
	}
	k.looks("the person reads that", func() bool { return k.chat("Its conversation did not come along.") == 1 })
	until(t, "the copy of a conversation that nobody goes on with is forgotten", func() bool { return k.one("ada").moves.OpenCode == nil })
}

// Whose a conversation is says the driver, and not who asks: an agent hands over only the one that Agenity has with it, and gets only its own.
func TestAnAgentKeepsOnlyItsOwnConversation(t *testing.T) {
	k := newKeeper(t, "")
	k.spawns("ada")
	k.spawns("bob")
	ada, bob := Caller{ID: k.one("ada").id, Name: "ada"}, Caller{ID: k.one("bob").id, Name: "bob"}
	hands := func(by Caller, id, text string) error { return k.r.KeepsTalk(by, id, bytes.NewReader(inGzip(t, text))) }
	ok(t, hands(ada, k.talk("ada"), "what ada knows"))
	ok(t, hands(bob, k.talk("bob"), "what bob knows"))

	for what, id := range map[string]string{"that of ada": k.talk("ada"), "no such one": "ses_00000000000000000000000000", "a way out of the folder": "../ses_0000000000", "nothing": ""} {
		if err := hands(bob, id, "bob was here"); !errors.Is(err, ErrNotItsTalk) {
			t.Errorf("bob hands over %s: %v", what, err)
		}
	}
	if err := hands(Caller{ID: "nobody"}, k.talk("ada"), "x"); err == nil {
		t.Error("somebody unknown hands over a conversation")
	}
	if a, b := k.copy("ada"), k.copy("bob"); a != "what ada knows" || b != "what bob knows" {
		t.Errorf("ada gets %q and bob %q", a, b)
	}

	// What comes in half is not taken, and what was there stays.
	half := inGzip(t, strings.Repeat("newer ", 1000))
	if err := k.r.KeepsTalk(ada, k.talk("ada"), bytes.NewReader(half[:len(half)/2])); err == nil {
		t.Error("half of a conversation is one")
	}
	if a := k.copy("ada"); a != "what ada knows" {
		t.Errorf("after half of a newer one ada gets %q", a)
	}
	all, err := os.ReadDir(k.r.openCodeTalks())
	ok(t, err)
	if len(all) != 2 {
		t.Errorf("there lie %v", all)
	}
	for _, e := range all {
		if is, err := e.Info(); err != nil || is.Mode().Perm() != 0o600 {
			t.Errorf("%s has the rights %v: %v", e.Name(), is.Mode(), err)
		}
	}
	if is, err := os.Stat(k.r.openCodeTalks()); err != nil || is.Mode().Perm() != 0o700 {
		t.Errorf("the folder has the rights %v: %v", is.Mode(), err)
	}

	// One that got too long is not kept, and the older state would take the agent back to then. So that goes as well.
	if err := k.r.KeepsTalk(ada, k.talk("ada"), endless()); !errors.Is(err, ErrLongTalk) {
		t.Errorf("one without an end is taken: %v", err)
	}
	if a := k.copy("ada"); a != "" || k.r.hasTalk(k.row("ada")) != "" {
		t.Errorf("ada still gets %q", a)
	}
	if b := k.copy("bob"); b != "what bob knows" {
		t.Errorf("and bob gets %q", b)
	}
}

// endless is a conversation of more than Agenity keeps, in a few bytes.
func endless() io.Reader {
	in, out := io.Pipe()
	go func() {
		w := gzip.NewWriter(out)
		part := make([]byte, 1<<20)
		for range mostAlong>>20 + 2 {
			if _, err := w.Write(part); err != nil {
				return
			}
		}
		_ = w.Close()
		_ = out.Close()
	}()
	return in
}

func (k *keeper) row(name string) *desired {
	k.r.mu.Lock()
	defer k.r.mu.Unlock()
	return k.r.wantedLocked(name)
}

// The copy goes when its agent is deleted for good, or begins anew. As long as a row names it, or one row cannot be read, it stays.
func TestTheCopyOfAConversationGoesWithItsAgent(t *testing.T) {
	k := newKeeper(t, "")
	files := func() (all []string) {
		is, _ := os.ReadDir(k.r.openCodeTalks())
		for _, e := range is {
			all = append(all, strings.TrimSuffix(e.Name(), ".json.gz"))
		}
		slices.Sort(all)
		return all
	}
	later := time.Now().Add(24 * time.Hour)
	k.spawns("ada")
	k.spawns("bob")
	for _, name := range []string{"ada", "bob"} {
		ok(t, k.r.KeepsTalk(Caller{ID: k.one(name).id}, k.talk(name), bytes.NewReader(inGzip(t, name))))
	}
	both := []string{k.talk("ada"), k.talk("bob")}
	slices.Sort(both)
	ok(t, k.r.StopAndKeep(itDoes, "bob"))
	k.r.keepsOnly(later)
	if got := files(); !slices.Equal(got, both) {
		t.Errorf("there lie %q, want %q", got, both)
	}

	_, err := k.r.StartFresh("ada")
	ok(t, err)
	k.r.mu.Lock()
	k.r.desired["eve"] = &desired{id: "eve", unread: true}
	k.r.mu.Unlock()
	k.r.keepsOnly(later)
	if got := files(); !slices.Equal(got, both) {
		t.Errorf("a row cannot be read, and there lie %q", got)
	}
	k.r.mu.Lock()
	delete(k.r.desired, "eve")
	k.r.mu.Unlock()
	k.r.keepsOnly(later)
	if got, want := files(), []string{k.r.spoken.acp.Session(k.row("bob").moves.OpenCode.Conv)}; !slices.Equal(got, want) {
		t.Errorf("ada has begun anew, and there lie %q, want %q", got, want)
	}

	ok(t, k.r.StopFor(itDoes, "bob"))
	if got := files(); len(got) != 0 {
		t.Errorf("bob is deleted, and there lie %q", got)
	}
}
