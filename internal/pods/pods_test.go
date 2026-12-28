package pods

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path"
	"sync"
	"testing"

	"github.com/agenity-org/agenity/internal/places"
)

// slowly is a cluster that takes each Pod at once, but agenity-a when the test says so.
type slowly struct {
	came chan bool // agenity-a is asked for
	says chan int  // what the answer to that is
	mu   sync.Mutex
	has  map[string]object
}

func (s *slowly) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	name, asked := path.Base(r.URL.Path), object{}
	if r.Method == http.MethodPost {
		_ = json.NewDecoder(r.Body).Decode(&asked)
		name = asked["metadata"].(object)["name"].(string)
		if name == "agenity-a" {
			s.came <- true
			select {
			case code := <-s.says:
				if code != http.StatusCreated {
					w.WriteHeader(code)
					return
				}
			case <-r.Context().Done(): // the test is over
				return
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if r.Method == http.MethodPost {
		if s.has[name] != nil {
			w.WriteHeader(http.StatusConflict)
			return
		}
		s.has[name] = asked
	}
	_ = json.NewEncoder(w).Encode(s.has[name])
}

// The most Pods is the most also while the cluster still takes one: what is on its way counts.
func TestTheMostPodsAtOnce(t *testing.T) {
	cluster := &slowly{came: make(chan bool, 9), says: make(chan int, 9), has: map[string]object{}}
	srv := httptest.NewServer(cluster)
	t.Cleanup(srv.Close)
	p := New(&Cluster{Address: srv.URL, Client: srv.Client()}, Settings{Namespace: "agents", Owner: "agenity", AgentImage: "example.org/agent:1", Pods: 1})
	p.synced, p.owner = true, object{}
	start := func(id string) error {
		_, err := p.Start(t.Context(), places.Order{ID: id, CPUs: 1, MemoryMiB: 512, Stays: true})
		return err
	}
	a := func() <-chan error { // on its way
		done := make(chan error, 1)
		go func() { done <- start("a") }()
		<-cluster.came
		return done
	}

	// One that the cluster does not take makes room again.
	one := a()
	if err := start("b"); places.CodeOf(err) != places.TooMany {
		t.Fatalf("a second one at the same moment: %v", err)
	}
	cluster.says <- http.StatusInternalServerError
	if err := <-one; places.CodeOf(err) != places.NotReached {
		t.Fatalf("a cluster that fails: %v", err)
	}

	// The same order is one Pod, however often it comes, and also when no other has room.
	one, again := a(), a()
	cluster.says <- http.StatusCreated
	cluster.says <- http.StatusCreated
	for _, done := range []<-chan error{one, again} {
		if err := <-done; err != nil {
			t.Errorf("the same order twice: %v", err)
		}
	}
	cluster.says <- http.StatusCreated
	if err := start("a"); err != nil {
		t.Errorf("the same order when there is no room: %v", err)
	}
	if err := start("b"); places.CodeOf(err) != places.TooMany {
		t.Errorf("one more than the most: %v", err)
	}

	p.mu.Lock()
	p.awayLocked("a")
	delete(p.known, "a")
	p.mu.Unlock()
	if err := start("b"); err != nil {
		t.Errorf("when the first one is gone: %v", err)
	}
}
