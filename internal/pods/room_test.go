package pods

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/agenity-org/agenity/internal/places"
)

// The cluster keeps a part for an agent and lets it use more. Another program has all from the
// beginning: a model that listens lies in its memory.
func TestWhatTheClusterKeeps(t *testing.T) {
	asks := &Settings{AgentImage: "example.org/agent:1", Images: []string{"example.org/speech:1"}, AskMilliCPU: 500, AskMemoryMiB: 1024}
	agent := places.Order{ID: "a", CPUs: 2, MemoryMiB: 4096, Stays: true}
	small, speech := agent, agent
	small.CPUs, small.MemoryMiB = 1, 512
	speech.Image = "example.org/speech:1"
	for name, c := range map[string]struct {
		s           *Settings
		o           places.Order
		cpu, memory string
		says        string
	}{
		"an agent":           {asks, agent, "500m", "1024Mi", "The cluster keeps 1 GB of memory and 0.5 processors for it. It can use up to 4 GB and 2 processors."},
		"never over its end": {asks, small, "500m", "512Mi", "The cluster keeps 512 MB of memory and 0.5 processors for it. It can use up to 512 MB and 1 processor."},
		"another program":    {asks, speech, "500m", "4096Mi", "The cluster keeps 4 GB of memory and 0.5 processors for it. It can use up to 4 GB and 2 processors."},
		"nobody said it":     {&Settings{AgentImage: "example.org/agent:1"}, agent, "500m", "4096Mi", "The cluster keeps 4 GB of memory and 0.5 processors for it. It can use up to 4 GB and 2 processors."},
	} {
		form, err := c.s.form(c.o)
		must(t, err)
		has := form["spec"].(object)["containers"].([]object)[0]["resources"].(object)
		if asked := has["requests"].(object); asked["cpu"] != c.cpu || asked["memory"] != c.memory {
			t.Errorf("%s asks for %v, want %s and %s", name, asked, c.cpu, c.memory)
		}
		if says := c.s.keeps(c.o); says != c.says {
			t.Errorf("%s: %q, want %q", name, says, c.says)
		}
	}
	for amount, want := range map[string]int{"500m": 500, "0.5": 500, "2": 2000, "0": 0, "-1": 0, "0.5m": 0, "half": 0, "": 0, "1e9": 0} {
		if n, err := Millis(amount); n != want || (err == nil) != (want > 0) {
			t.Errorf("%q is %d: %v", amount, n, err)
		}
	}
}

// A cluster whose share for this installation is used up says what is full and who can change it.
// The same order can be taken later, and it has no place meanwhile.
func TestTheClusterIsFull(t *testing.T) {
	const quota = `pods \"agenity-a\" is forbidden: exceeded quota: compute, requested: limits.cpu=2,limits.memory=4Gi, used: limits.cpu=22500m,limits.memory=44Gi, limited: limits.cpu=24,limits.memory=44Gi`
	says := `{"kind":"Status","code":403,"message":"` + quota + `"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if says != "" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(says))
			return
		}
		var asked object
		_ = json.NewDecoder(r.Body).Decode(&asked)
		_ = json.NewEncoder(w).Encode(asked)
	}))
	t.Cleanup(srv.Close)
	p := New(&Cluster{Address: srv.URL, Client: srv.Client()}, Settings{Namespace: "agents", Owner: "agenity", AgentImage: "example.org/agent:1", Pods: 1, AskMilliCPU: 500, AskMemoryMiB: 1024})
	p.synced, p.owner = true, object{}
	handler := &Handler{Pods: p}
	over := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { // as Agenity reads it
		var o places.Order
		_ = json.NewDecoder(r.Body).Decode(&o)
		s, err := p.Start(r.Context(), o)
		handler.answer(w, s, err)
	}))
	t.Cleanup(over.Close)
	token := t.TempDir() + "/token"
	must(t, os.WriteFile(token, []byte("x"), 0o600))
	place := &places.Kubernetes{Address: over.URL, TokenFile: token, Client: over.Client()}
	start := func(id string) (places.Status, *places.Refusal) {
		s, err := place.Start(t.Context(), places.Order{ID: id, CPUs: 2, MemoryMiB: 4096, Stays: true})
		no, _ := err.(*places.Refusal)
		return s, no
	}
	const want = `The share of the cluster that this installation has is full. memory (limits.memory): 44 GB of 44 GB are taken, and this needs 4 GB; ` +
		`processors (limits.cpu): 22.5 processors of 24 processors are taken, and this needs 2 processors. There is room again when an agent ends. Whoever runs the cluster can raise the quota "compute".`
	if _, no := start("a"); no == nil || no.Code != places.NoRoom || !no.Later || no.Message != want || !places.IsFull(no) {
		t.Fatalf("it says %+v, want %s", no, want)
	}
	says = `{"kind":"Status","code":403,"message":"pods \"agenity-a\" is forbidden: maximum memory usage per Container is 2Gi, but limit is 4Gi"}`
	if _, no := start("a"); no == nil || no.Code != places.NotPossible || no.Later || places.IsFull(no) {
		t.Errorf("what the cluster never takes: %+v", no)
	}
	says = ""
	if s, no := start("a"); no != nil || !strings.HasPrefix(s.Keeps, "The cluster keeps 1 GB of memory") {
		t.Errorf("when there is room: %+v, %+v", s, no)
	}
	if _, no := start("b"); no == nil || no.Code != places.TooMany || !no.Later || !places.IsFull(no) || !strings.Contains(no.Message, "(most.pods)") {
		t.Errorf("one more than the settings allow: %+v", no)
	}
	// Whoever reads only the status sees the difference: full (429), away for the moment (503), never (400).
	for code, want := range map[string]int{places.NoRoom: 429, places.TooMany: 429, places.NotReached: 503, places.NotPossible: 400, places.NotThere: 404} {
		rec := httptest.NewRecorder()
		refuse(rec, &places.Refusal{Code: code, Message: "no", Later: want == 429 || want == 503})
		if rec.Code != want {
			t.Errorf("%s is answered with %d, want %d", code, rec.Code, want)
		}
	}
}
