package e2e

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// moor is a made-up store for the meaning, and a made-up model for it, as docs/PLUGINS.md has their calls.
type moor struct {
	*httptest.Server
	mu    sync.Mutex
	upTo  map[string]int64
	holds map[string]map[[2]string]moorSource // of each index, by project and address
	takes int
	texts []string // that the model was given
}

type moorSource struct {
	Project, Address, Kind string
	Source, Set            int64
	Passages               []struct {
		ID      int64
		Numbers []float64
	}
}

func newMoor(t *testing.T) *moor {
	m := &moor{upTo: map[string]int64{}, holds: map[string]map[[2]string]moorSource{}}
	m.Server = httptest.NewServer(m)
	t.Cleanup(m.Close)
	return m
}

func (m *moor) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var q struct {
		Index     string
		UpTo      int64 `json:"up_to"`
		Put, Gone []moorSource
		Project   string
		Numbers   []float64
		Readers   struct{ Sets, Sources, Without []int64 }
		Limit     int
		Kinds     []string
		Model     string
		Input     []string
	}
	b, _ := io.ReadAll(r.Body)
	if err := json.Unmarshal(b, &q); err != nil || r.Method != http.MethodPost {
		http.Error(w, "what?", http.StatusBadRequest)
		return
	}
	says := func(is any) { w.Header().Set("Content-Type", "application/json"); _ = json.NewEncoder(w).Encode(is) }
	switch r.URL.Path {
	case "/store/begin":
		if m.holds[q.Index] == nil {
			m.holds[q.Index] = map[[2]string]moorSource{}
		}
		says(map[string]any{"up_to": m.upTo[q.Index]})
	case "/store/take":
		m.takes++
		for _, one := range q.Put {
			m.holds[q.Index][[2]string{one.Project, one.Address}] = one
		}
		for _, one := range q.Gone {
			delete(m.holds[q.Index], [2]string{one.Project, one.Address})
		}
		m.upTo[q.Index] = max(m.upTo[q.Index], q.UpTo)
		says(map[string]any{})
	case "/store/drop":
		delete(m.holds, q.Index)
		delete(m.upTo, q.Index)
		says(map[string]any{})
	case "/store/near":
		near := []map[string]any{}
		for _, one := range m.holds[q.Index] {
			if one.Project != q.Project || !slices.Contains(q.Kinds, one.Kind) || !slices.Contains(q.Readers.Sets, one.Set) {
				continue
			}
			for _, p := range one.Passages {
				how := 0.0
				for i, n := range p.Numbers {
					how += n * q.Numbers[i]
				}
				near = append(near, map[string]any{"source": one.Source, "id": p.ID, "near": how})
			}
		}
		slices.SortFunc(near, func(a, b map[string]any) int { return int(1e6 * (b["near"].(float64) - a["near"].(float64))) })
		says(map[string]any{"passages": near[:min(len(near), q.Limit)]})
	case "/model/embeddings":
		data := []map[string]any{}
		for i, text := range q.Input {
			m.texts = append(m.texts, text)
			has := func(words ...string) float64 {
				if slices.ContainsFunc(words, func(word string) bool { return strings.Contains(strings.ToLower(text), word) }) {
					return 1
				}
				return 0
			}
			data = append(data, map[string]any{"index": i, "embedding": []float64{has("roof", "dach"), has("repair", "reparier"), 0.1, 2 * has("flour", "mehl")}})
		}
		says(map[string]any{"model": q.Model, "data": data})
	default:
		http.NotFound(w, r)
	}
}

// has says how many sources it has of a repository, how often it was given some, and whether its model has read a word.
func (m *moor) has(repository, word string) (sources, takes int, read bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, all := range m.holds {
		for of := range all {
			if strings.Contains(of[0], repository) {
				sources++
			}
		}
	}
	return sources, m.takes, slices.ContainsFunc(m.texts, func(text string) bool { return strings.Contains(text, word) })
}

// Somebody adds a store and a model of their own for the search by meaning, and chooses them (docs/adr/0100). No line of the program knows
// one of them, and whoever goes without reads one sentence. A project can go without while another one has it.
func TestToolsOfSomebodyElseFindTheMeaning(t *testing.T) {
	m := newMoor(t)
	h := newHouse(t, ".local/state/chepherd", "repos", "served")
	h.t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	git := func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-c", "user.name=Ada", "-c", "user.email=ada@example.com", "-c", "init.defaultBranch=main"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	program, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	served := httptest.NewServer(&cgi.Handler{Path: program, Args: []string{"http-backend"}, Root: "/", Env: []string{"GIT_PROJECT_ROOT=" + filepath.Join(h.home, "served"), "GIT_HTTP_EXPORT_ALL=1"}})
	defer served.Close()
	for name, who := range map[string]string{"shop": "landlord", "mill": "miller"} {
		bare, clone := filepath.Join(h.home, "served/ada", name+".git"), filepath.Join(h.home, "repos", name)
		git("init", "-q", "--bare", bare)
		git("init", "-q", clone)
		if err := os.MkdirAll(filepath.Join(clone, "docs"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(clone, "docs/lease.md"), []byte("# Lease\n\nThe "+who+" repairs the roof at his own cost, and nobody else touches it.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		git("-C", clone, "add", "docs")
		git("-C", clone, "commit", "-q", "-m", "docs: a lease")
		git("-C", clone, "push", "-q", bare, "HEAD:main")
		git("-C", clone, "remote", "add", "origin", served.URL+"/ada/"+name+".git")
	}
	agents := func() {
		t.Helper()
		for _, name := range []string{"shop", "mill"} {
			if code, says := h.post(h.http+"/api/v1/sessions", "", map[string]any{"name": name, "agent": "sovereign-shell", "team": name, "cwd": filepath.Join(h.home, "repos", name)}); code != http.StatusCreated {
				t.Fatalf("%d %s", code, says)
			}
		}
	}
	h.starts()
	agents()
	ask := func(agent, words string) string {
		_, answer := h.post(h.mcp+"/mcp", agent, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{
			"name": "agenity.search", "arguments": map[string]any{"query": words}}})
		return answer
	}
	hears := func(agent, words, want string) {
		t.Helper()
		answer := ""
		for end := time.Now().Add(2 * time.Minute); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
			if answer = ask(agent, words); strings.Contains(answer, want) {
				if strings.Contains(answer, `"isError":true`) {
					t.Errorf("%s hears an error: %s", agent, answer)
				}
				return
			}
		}
		t.Fatalf("%s hears %s, want %q\n%s", agent, answer, want, h.output())
	}
	const german, alone = "Wer repariert das Dach?", "Only words are compared here"

	// Nobody does it: the words are there, and what is said in others is not.
	hears("shop", "roof", "landlord repairs the roof")
	hears("mill", "roof", "miller repairs the roof")
	hears("shop", german, alone)

	for id, gives := range map[string]string{
		"moor": `{kind: meaning, address: "` + m.URL + `/store"}`,
		"ear":  `{kind: meaning-model, address: "` + m.URL + `/model", model: ear-1}`,
	} {
		code, says := h.post(h.http+"/api/v1/connectors/read", "", map[string]any{"files": map[string][]byte{id + "/connector.yaml": []byte(
			"version: agenity.org/v1\nkind: connector\nid: " + id + "\nname: " + strings.ToUpper(id[:1]) + id[1:] + "\nabout: A made-up tool.\ngives: [" + gives + "]\n")}})
		var read struct{ Sum string }
		if err := json.Unmarshal([]byte(says), &read); err != nil || code != http.StatusOK {
			t.Fatalf("%d %s", code, says)
		}
		if code, says := h.post(h.http+"/api/v1/connectors", "", map[string]any{"sum": read.Sum}); code != http.StatusOK {
			t.Fatalf("%d %s", code, says)
		}
	}
	lets := func(job, by, project string, want int) {
		t.Helper()
		if code, says := h.send(http.MethodPut, "/api/v1/connectors/jobs/"+job, map[string]any{"by": by, "project": project}); code != want {
			t.Errorf("%s does %s in %q: %d %s", by, job, project, code, says)
		}
	}
	lets("meaning", "nobody", "mill", http.StatusOK)
	lets("meaning-model", "ear", "", http.StatusOK)
	if _, takes, read := m.has("", ""); takes != 0 || read {
		t.Errorf("nobody has chosen the store, and it was given something %d times, its model: %v", takes, read)
	}
	lets("meaning", "moor", "", http.StatusOK)
	hears("shop", german, "landlord repairs the roof")
	hears("mill", german, alone)
	if n, _, read := m.has("mill", "miller"); n != 0 || read {
		t.Errorf("the mill goes without, and the store has %d of its texts, its model: %v", n, read)
	}
	lets("meaning", "valley", "", http.StatusNotFound)
	lets("meaning", "moor", "mill", http.StatusConflict) // it is for all, or not for one
	lets("meaning-model", "nobody", "mill", http.StatusConflict)

	// The other way round.
	lets("meaning", "", "mill", http.StatusOK)
	lets("meaning", "nobody", "shop", http.StatusOK)
	hears("mill", german, "miller repairs the roof")
	hears("shop", german, alone)
	until := func(what string, is func() bool) {
		t.Helper()
		for end := time.Now().Add(time.Minute); !is(); time.Sleep(50 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s\n%s", what, h.output())
			}
		}
	}
	until("the store keeps the shop", func() bool { n, _, _ := m.has("shop", ""); return n == 0 })

	// The choice is there after a start, and nothing is filled anew.
	_, takes, _ := m.has("", "")
	h.starts()
	agents()
	hears("mill", german, "miller repairs the roof")
	if _, now, _ := m.has("", ""); now != takes {
		t.Errorf("after a start it was filled again: %d times, then %d", takes, now)
	}
	is := h.get("/api/v1/connectors")
	for _, want := range []string{`{"id":"meaning","now":{"":"moor","shop":"nobody"},"for_all":true}`, `{"id":"meaning-model","now":{"":"ear"},"of":"meaning"}`} {
		if !strings.Contains(is, want) {
			t.Errorf("the page does not get %s: %s", want, is[max(0, strings.Index(is, `"jobs"`)):])
		}
	}

	// It ends with the connector, and nothing takes its place by itself.
	if code, says := h.send(http.MethodDelete, "/api/v1/connectors/moor", nil); code != http.StatusOK {
		t.Errorf("%d %s", code, says)
	}
	hears("mill", german, alone)
	hears("mill", "roof", "miller repairs the roof")
	if is := h.get("/api/v1/connectors"); !strings.Contains(is, `"now":{"":"gone","shop":"nobody"}`) {
		t.Errorf("what the page gets: %s", is[max(0, strings.Index(is, `"jobs"`)):])
	}
}
