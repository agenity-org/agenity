package pods

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path"
	"sync"
	"testing"
	"time"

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

// The computer of a Pod goes away. The cluster gives the Pod up and marks it, and then nothing comes
// any more: only that computer could say that it has ended. Whoever waits for it hears so all the
// same, but not before the time that a Pod has to end is over. One that ends in time has ended.
func TestAPodWhoseComputerDoesNotAnswer(t *testing.T) {
	const grace = 1 // seconds
	on := func(more string) string {
		return `{"metadata":{"name":"agenity-a","labels":{"agenity.org/order":"a"}` + more + `},"status":{"phase":"Running","containerStatuses":[{"ready":true,"state":{"running":{}}}]}}`
	}
	marked := on(`,"deletionTimestamp":"2026-12-31T00:00:00Z","deletionGracePeriodSeconds":1`)
	for name, c := range map[string]struct {
		stop   bool // we have stopped it ourselves
		ends   bool // its computer answers
		state  places.State
		reason string
	}{
		"its computer is gone":                       {state: places.Gone, reason: "The computer of the cluster went away with it."},
		"we stop it, and its computer is gone":       {stop: true, state: places.Stopped},
		"somebody deletes it, and it ends in time":   {ends: true, state: places.Gone, reason: "Somebody took its Pod away."},
		"we stop it, and it ends as every other one": {stop: true, ends: true, state: places.Stopped},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			gone := make(chan bool)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				say := func(text string) {
					_, _ = w.Write([]byte(text + "\n"))
					w.(http.Flusher).Flush()
				}
				switch {
				case r.Method == http.MethodDelete:
					close(gone)
					say(marked)
				case r.URL.Query().Get("watch") == "":
					say(`{"metadata":{"resourceVersion":"1"},"items":[` + on("") + `]}`)
				default:
					select {
					case <-gone:
					case <-r.Context().Done():
						return
					}
					say(`{"type":"MODIFIED","object":` + marked + `}`)
					say(`{"type":"MODIFIED","object":` + marked + `}`) // the cluster writes it more than once
					if c.ends {
						say(`{"type":"DELETED","object":` + marked + `}`)
					}
					<-r.Context().Done()
				}
			}))
			t.Cleanup(srv.Close)
			p := New(&Cluster{Address: srv.URL, Client: srv.Client()}, Settings{Namespace: "agents", Owner: "agenity", AgentImage: "example.org/agent:1", Pods: 1, Late: 100 * time.Millisecond})
			p.owner = object{}
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			t.Cleanup(cancel) // before the server closes, which waits for the watch
			go p.Run(ctx)
			now, err := p.State(ctx, "a", "", "")
			for errors.Is(err, places.ErrNotThere) || err == nil && now.State != places.Ready {
				now, err = p.State(ctx, "a", now.State, now.Reason)
			}
			must(t, err)
			from := time.Now()
			if c.stop {
				must(t, p.Stop(ctx, "a"))
			} else {
				close(gone)
			}
			for err == nil && !now.State.Over() {
				now, err = p.State(ctx, "a", now.State, now.Reason)
			}
			if err != nil {
				t.Fatalf("nobody hears that it is over: %v; it is %q", err, now.State)
			}
			if now.State != c.state || now.Reason != c.reason {
				t.Errorf("%s, %q, want %s, %q", now.State, now.Reason, c.state, c.reason)
			}
			if took := time.Since(from); !c.ends && took < grace*time.Second {
				t.Errorf("it counts as gone after %s, and it had %d s to end", took, grace)
			}
			if all, _ := p.List(); len(all) != 0 {
				t.Errorf("it still takes the place of another one: %v", all)
			}
		})
	}
}
