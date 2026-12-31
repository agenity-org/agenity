package equivalence

import (
	"context"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/agenity-org/agenity/internal/persistence"
)

func talks(t *testing.T, r persistence.ConversationRepository) {
	ctx := context.Background()
	at := time.Date(2027, 1, 10, 16, 0, 0, 123456000, time.UTC)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	event := func(id, about, text string) persistence.ConversationEvent {
		return persistence.ConversationEvent{ID: id, At: at.In(time.FixedZone("", 4*3600)), Kind: "said", Turn: "t1", About: about, Who: []byte(`{"agent": "ada"}`), Text: text, Data: []byte(`{"from": 0}`)}
	}
	add := func(id, state string, events ...persistence.ConversationEvent) []persistence.ConversationEvent {
		t.Helper()
		added, err := r.Append(ctx, id, []byte(state), events)
		must(err)
		return added
	}
	if c, err := r.Get(ctx, "c1"); c != nil || err != nil {
		t.Errorf("one that is not there: %v, %v", c, err)
	}
	if _, err := r.Append(ctx, "c1", nil, nil); err == nil {
		t.Error("events were added to a conversation that is not there")
	}
	for i, id := range []string{"c2", "c1", "other"} {
		c := persistence.Conversation{ID: id, Agent: "ada", Program: "opencode", Began: at.Add(time.Duration(-i) * time.Hour)}
		if id == "other" {
			c.Agent = "bob"
		}
		must(r.Begin(ctx, c))
	}
	add("c1", `{"kept": 7}`, event("a", "m1", "héllo"), event("b", "m1", " you"), event("c", "m2", "x"))
	must(r.Begin(ctx, persistence.Conversation{ID: "c1", Agent: "eve", Program: "codex", Began: at})) // it is there
	all, err := r.Of(ctx, "ada")
	must(err)
	if len(all) != 2 || all[0].ID != "c1" || all[1].ID != "c2" {
		t.Fatalf("the conversations of an agent, the oldest first: %+v", all)
	}
	if c := all[0]; c.Program != "opencode" || !c.Began.Equal(at.Add(-time.Hour)) || c.Last != 3 || c.Heard != 0 || string(c.State) != `{"kept": 7}` {
		t.Errorf("a conversation that comes back: %+v", c)
	}

	// It goes to another agent as it is, and back.
	must(r.Goes(ctx, "c1", "eve"))
	if of, err := r.Of(ctx, "eve"); err != nil || len(of) != 1 || of[0].ID != "c1" || of[0].Last != 3 || string(of[0].State) != `{"kept": 7}` {
		t.Errorf("the conversation of another agent: %+v, %v", of, err)
	}
	if of, err := r.Of(ctx, "ada"); err != nil || len(of) != 1 || of[0].ID != "c2" {
		t.Errorf("what the first one still has: %+v, %v", of, err)
	}
	must(r.Goes(ctx, "c1", "ada"))

	// The same thing twice is there once, and takes no number.
	added := add("c1", `{"kept": 9}`, event("b", "m1", "something else"), event("d", "m2", "yz"))
	if len(added) != 1 || added[0].ID != "d" || added[0].N != 4 || added[0].Conversation != "c1" {
		t.Errorf("what was not there yet: %+v", added)
	}
	read, err := r.Read(ctx, "c1", 1, 2)
	must(err)
	if len(read) != 2 || read[0].N != 2 || read[1].N != 3 {
		t.Fatalf("two events after the first one: %+v", read)
	}
	if e := read[0]; e.ID != "b" || !e.At.Equal(at) || e.Kind != "said" || e.Turn != "t1" || e.About != "m1" || e.Text != " you" || e.Conversation != "c1" {
		t.Errorf("an event that comes back: %+v", e)
	} else {
		assertJSONEqual(t, e.Who, []byte(`{"agent": "ada"}`), "who")
		assertJSONEqual(t, e.Data, []byte(`{"from": 0}`), "data")
	}
	if e, err := r.Find(ctx, "c1", "d"); err != nil || e == nil || e.N != 4 || e.Text != "yz" {
		t.Errorf("an event by its ID: %+v, %v", e, err)
	}
	if e, err := r.Find(ctx, "c2", "d"); err != nil || e != nil {
		t.Errorf("one of another conversation: %+v, %v", e, err)
	}
	sizes, err := r.Sizes(ctx, "c1", "said", "thought")
	must(err)
	if len(sizes) != 2 || sizes["m1"] != int64(len("héllo you")) || sizes["m2"] != 3 {
		t.Errorf("how much was said: %v", sizes)
	}

	// Only where it stands changed, and what was done never goes back.
	add("c1", `{"kept": 11}`)
	must(r.Heard(ctx, "c1", 3))
	must(r.Heard(ctx, "c1", 2))
	if c, err := r.Get(ctx, "c1"); err != nil || c.Last != 4 || c.Heard != 3 || string(c.State) != `{"kept": 11}` {
		t.Errorf("where it stands: %+v, %v", c, err)
	}

	// All or nothing.
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := r.Append(canceled, "c1", []byte(`{"kept": 12}`), []persistence.ConversationEvent{event("e", "", "")}); err == nil {
		t.Error("nothing was added, and nobody says so")
	}
	if c, _ := r.Get(ctx, "c1"); string(c.State) != `{"kept": 11}` {
		t.Errorf("a part of a step stays: %s", c.State)
	}

	// Two that write at the same time get numbers without a hole and without a double.
	var wg sync.WaitGroup
	for w := range 4 {
		wg.Go(func() {
			for i := range 10 {
				if _, err := r.Append(ctx, "c2", nil, []persistence.ConversationEvent{event(fmt.Sprint(w, "-", i), "", "x"), event(fmt.Sprint("same-", i), "", "x")}); err != nil {
					t.Error(err)
				}
			}
		})
	}
	wg.Wait()
	read, err = r.Read(ctx, "c2", 0, 0)
	must(err)
	var ns []int64
	for _, e := range read {
		ns = append(ns, e.N)
	}
	if len(ns) != 50 || ns[0] != 1 || ns[49] != 50 || !slices.IsSorted(ns) {
		t.Errorf("the numbers of four that write: %v", ns)
	}
}
